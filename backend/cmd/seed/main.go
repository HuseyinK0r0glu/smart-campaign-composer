// Command seed prepares a database for trying the app: fake users (the API also
// creates them on its first start) and sample campaigns in different states.
// It always uses the mock LLM, so it costs nothing. Running it again adds only
// what is missing. Run it with `make seed`.
package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"time"

	"campaign-composer/internal/campaign"
	"campaign-composer/internal/composer"
	"campaign-composer/internal/config"
	"campaign-composer/internal/content"
	"campaign-composer/internal/contract"
	"campaign-composer/internal/db"
	"campaign-composer/internal/i18n"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/logging"

	"github.com/jackc/pgx/v5/pgxpool"
)

type sample struct {
	brief, lang string
	daysAgo     int
	mode        contract.LanguageMode
	ab          bool
	approve     bool // the workers then really send it, to the mock provider
}

var samples = []sample{
	{"Remind users in Istanbul who added a product to their cart in the last 30 days but did not make a purchase about our 30% discount. Keep it friendly but short.", i18n.EN, 0, contract.LanguageModeSingle, false, false},
	{"Son 60 günde kozmetik kategorisinden alışveriş yapan kadınlara %15 indirim gönder.", i18n.TR, 2, contract.LanguageModeSingle, false, false},
	{"Tell customers in Ankara that they get 25% off sports products this week.", i18n.EN, 1, contract.LanguageModeRecipient, false, false},
	{"Prepare a nice campaign that will sell a lot.", i18n.EN, 5, contract.LanguageModeSingle, false, false}, // too vague: needs input
	{"Send a thank you message to customers who made at least 2 purchases in the last 6 months.", i18n.EN, 12, contract.LanguageModeSingle, false, true},
	{"60 gündür alışveriş yapmayan müşterilere %20 indirim gönder.", i18n.TR, 3, contract.LanguageModeRecipient, true, true},
	{"Ankara ve İzmir'deki müşterilere sadece SMS ile hafta sonu kampanyamızı duyur.", i18n.TR, 40, contract.LanguageModeSingle, false, true},
}

func main() {
	logging.Setup(os.Stderr, "seed", config.Get("LOG_LEVEL", "info"))
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	pool, err := db.Open(ctx, config.DatabaseURL())
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	if err := db.Seed(ctx, pool, config.Int("SEED_USERS", 5000)); err != nil {
		return err
	}
	for _, s := range slices.Backward(samples) {
		if err := add(ctx, pool, s); err != nil {
			return fmt.Errorf("%q: %w", s.brief, err)
		}
	}
	return summary(ctx, pool)
}

// add prepares a sample the way the API does, unless its brief is already there.
func add(ctx context.Context, pool *pgxpool.Pool, s sample) error {
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM campaigns WHERE brief = $1)`, s.brief).Scan(&exists); err != nil || exists {
		return err
	}
	store, ai := campaign.Store{DB: pool}, composer.Composer{LLM: llm.Mock{}}
	a, err := ai.Analyze(ctx, s.brief, s.lang)
	if err != nil {
		return err
	}
	id, err := store.Create(ctx, campaign.New{Brief: s.brief, LLM: ai.LLM.Name(), LanguageMode: s.mode, ABTest: s.ab})
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `UPDATE campaigns SET created_at = now() - $2::interval WHERE id = $1`, id, time.Duration(s.daysAgo)*24*time.Hour); err != nil {
		return err
	}
	if !a.OK() {
		return store.Finish(ctx, id, campaign.NeedsInput, a.Message, &a)
	}
	plan := campaign.Plan{Mode: s.mode, Language: a.Language}
	if s.ab {
		plan.Test = id
	}
	audience, err := store.Audience(ctx, a.Rule, plan)
	if err != nil {
		return err
	}
	texts, _, err := ai.Write(ctx, s.brief, a, campaign.AllTargets(audience.Groups, a.Channels), composer.Sink{Delta: func(content.Key, string, string) {}, Reset: func() {}})
	if err != nil {
		return err
	}
	if err := store.SaveDraft(ctx, id, a, texts); err != nil || !s.approve {
		return err
	}
	shown, err := store.Reach(ctx, id)
	if err != nil {
		return err
	}
	return store.Approve(ctx, id, 1, shown)
}

func summary(ctx context.Context, pool *pgxpool.Pool) error {
	for _, line := range []struct{ label, query string }{
		{"users", `SELECT count(*) FROM users`},
		{"  allow SMS", `SELECT count(*) FROM users WHERE sms_consent`},
		{"  allow email", `SELECT count(*) FROM users WHERE email_consent`},
		{"  allow neither", `SELECT count(*) FROM users WHERE NOT sms_consent AND NOT email_consent`},
		{"  prefer English", `SELECT count(*) FROM users WHERE preferred_language = 'en'`},
		{"  without a first name", `SELECT count(*) FROM users WHERE trim(first_name) = ''`},
		{"visits, carts and purchases", `SELECT count(*) FROM events`},
		{"campaigns", `SELECT count(*) FROM campaigns`},
	} {
		var n int
		if err := pool.QueryRow(ctx, line.query).Scan(&n); err != nil {
			return err
		}
		fmt.Printf("%-28s %6d\n", line.label, n)
	}
	return nil
}
