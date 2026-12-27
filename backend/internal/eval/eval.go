// Package eval measures how well a model reads briefs and writes copy.
//
// A rule is scored by what it selects, not by how it is written: the expected
// and the produced rule both run against the seeded database and the two
// audiences are compared. Different spellings of the same audience score 1, and
// a small slip in a number costs as much as the people it adds or drops.
package eval

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/i18n"
	"campaign-composer/internal/segment"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed cases.json
var casesJSON []byte

type Case struct {
	ID          string         `json:"id"`
	Brief       string         `json:"brief"`
	Decision    string         `json:"decision"` // default "ok"
	Rule        []segmentGroup `json:"rule"`
	Channels    []string       `json:"channels"`
	Language    string         `json:"language"`     // of the copy; default "en"
	MustContain string         `json:"must_contain"` // must appear in every used channel
	BeyondMock  bool           `json:"beyond_mock"`  // the mock LLM is not expected to manage this one
}

type segmentGroup []segment.Condition

type Result struct {
	Case      Case
	Precision float64 // share of the selected users who should have been selected
	Recall    float64 // share of the wanted users who were selected
	Wanted    int     // size of the expected audience
	Problems  []string
	Took      time.Duration
}

func (r Result) Pass() bool { return len(r.Problems) == 0 }

func Cases() ([]Case, error) {
	var cases []Case
	err := json.Unmarshal(casesJSON, &cases)
	for i := range cases {
		if cases[i].Decision == "" {
			cases[i].Decision = "ok"
		}
		if cases[i].Language == "" {
			cases[i].Language = i18n.EN
		}
	}
	return cases, err
}

// Run scores one case.
func Run(ctx context.Context, c composer.Composer, pool *pgxpool.Pool, tc Case) (r Result) {
	start := time.Now()
	r = Result{Case: tc, Precision: 1, Recall: 1}
	defer func() { r.Took = time.Since(start) }()
	problem := func(format string, a ...any) { r.Problems = append(r.Problems, fmt.Sprintf(format, a...)) }

	a, err := c.Analyze(ctx, tc.Brief, i18n.EN)
	if err != nil {
		problem("analysis: %v", err)
		return r
	}
	if a.Decision != tc.Decision {
		problem("decision %s, want %s", a.Decision, tc.Decision)
		return r
	}
	if !a.OK() {
		return r
	}
	want := segment.Rule{}
	for _, g := range tc.Rule {
		want.AnyOf = append(want.AnyOf, segment.Group{AllOf: g})
	}
	wantIDs, err := selectIDs(ctx, pool, want)
	if err != nil {
		problem("expected rule: %v", err)
		return r
	}
	gotIDs, err := selectIDs(ctx, pool, a.Rule)
	if err != nil {
		problem("produced rule: %v", err)
		return r
	}
	hit := 0
	for id := range gotIDs {
		if wantIDs[id] {
			hit++
		}
	}
	r.Wanted = len(wantIDs)
	r.Precision, r.Recall = ratio(hit, len(gotIDs)), ratio(hit, len(wantIDs))
	if r.Precision < 1 || r.Recall < 1 {
		problem("different audience: selected %d, want %d, in common %d; rule: %v", len(gotIDs), len(wantIDs), hit, a.Rule.Describe(i18n.EN))
	}
	if !slices.Equal(a.Channels, tc.Channels) {
		problem("channels %v, want %v", a.Channels, tc.Channels)
	}
	if a.Language != tc.Language {
		problem("copy language %s, want %s", a.Language, tc.Language)
	}

	// The longest name personalization can produce here.
	longest := content.Vars{FirstName: i18n.NameFallback(a.Language), LastName: "Erdoğan", City: "Afyonkarahisar"}
	d, issues, err := c.Write(ctx, tc.Brief, a, longest, composer.Sink{Delta: func(string, string) {}, Reset: func() {}})
	if err != nil {
		problem("content: %v", err)
		return r
	}
	for _, i := range issues {
		problem("content: %v", i.Message)
	}
	texts := map[string]string{content.SMS: d.SMSBody, content.Email: d.EmailSubject + "\n" + d.EmailBody}
	for _, ch := range a.Channels {
		if !strings.Contains(texts[ch], tc.MustContain) {
			problem("the %s text lacks %q", ch, tc.MustContain)
		}
	}
	return r
}

func selectIDs(ctx context.Context, pool *pgxpool.Pool, rule segment.Rule) (map[int64]bool, error) {
	where, args, err := rule.Compile()
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `SELECT u.id FROM users u WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	set := make(map[int64]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set, err
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 1
	}
	return float64(a) / float64(b)
}
