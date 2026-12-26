// Command eval scores the configured model on the eval cases. With
// ANTHROPIC_API_KEY set it calls the real API, otherwise the mock. With
// EVAL_CLAUDE_CODE=<model> it goes through the local Claude Code program; see
// scripts/eval-subscription.sh. Arguments are case ids; none means all cases.
package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"time"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/config"
	"campaign-composer/internal/db"
	"campaign-composer/internal/eval"
	"campaign-composer/internal/llm"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	ctx := context.Background()
	pool, err := db.Open(ctx, config.DatabaseURL())
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	if err := db.Seed(ctx, pool, 5000); err != nil {
		return err
	}
	cases, err := eval.Cases()
	if err != nil {
		return err
	}
	if want := os.Args[1:]; len(want) > 0 {
		cases = slices.DeleteFunc(cases, func(c eval.Case) bool { return !slices.Contains(want, c.ID) })
		if len(cases) != len(want) {
			return fmt.Errorf("unknown or repeated case id in %v", want)
		}
	}
	model := config.LLM(0)
	if name := config.Get("EVAL_CLAUDE_CODE", ""); name != "" {
		model = llm.ClaudeCode{Model: name}
	}
	fmt.Printf("Model: %s\n\n%-22s %-6s %9s %9s %7s\n", model.Name(), "case", "result", "precision", "recall", "time")
	passed := 0
	for _, c := range cases {
		r := eval.Run(ctx, composer.Composer{LLM: model}, pool, c)
		mark := "FAIL"
		if r.Pass() {
			mark = "pass"
			passed++
		}
		fmt.Printf("%-22s %-6s %9.2f %9.2f %6.1fs\n", c.ID, mark, r.Precision, r.Recall, r.Took.Round(100*time.Millisecond).Seconds())
		for _, p := range r.Problems {
			fmt.Println("    -", p)
		}
	}
	fmt.Printf("\n%d/%d cases passed\n", passed, len(cases))
	if model.Name() == "mock" {
		fmt.Println("The mock LLM is rule-based; this score says nothing about the accuracy of the real Claude.")
	}
	return nil
}
