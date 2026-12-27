package eval

import (
	"context"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/llm"
)

// Runs the eval harness with the mock. This guards the harness, the cases and
// the pipeline; it says nothing about the quality of the real model.
func TestMockPassesItsCases(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	if err := db.Seed(ctx, pool, 5000); err != nil {
		t.Fatal(err)
	}
	cases, err := Cases()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.ID, func(t *testing.T) {
			r := Run(ctx, composer.Composer{LLM: llm.Mock{}}, pool, c)
			if r.Took <= 0 {
				t.Error("the duration was not recorded")
			}
			if c.Decision == "ok" && !c.BeyondMock && r.Wanted == 0 {
				t.Error("nobody matches the expected rule, so the score means nothing")
			}
			if c.BeyondMock {
				t.Skipf("beyond the mock: %v", r.Problems)
			}
			if !r.Pass() {
				t.Errorf("precision %.2f recall %.2f: %v", r.Precision, r.Recall, r.Problems)
			}
		})
	}
}
