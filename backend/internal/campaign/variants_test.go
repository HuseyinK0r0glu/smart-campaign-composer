package campaign

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db/dbtest"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// tested is a draft with an A/B test in both languages.
func tested(t *testing.T, pool *pgxpool.Pool, bodyB string, channels ...string) (Store, uuid.UUID) {
	t.Helper()
	s, id := draft(t, pool, everyoneRule, valid, channels...)
	var texts []content.Text
	for _, k := range (Plan{Mode: "recipient", Language: "en", Test: id}).Keys() {
		x := text(k.Language, k.Prefix())
		x.Key, x.EmailBody = k, k.Prefix()
		if k.Variant == "b" {
			x.SMSBody += bodyB
		}
		texts = append(texts, x)
	}
	if _, err := pool.Exec(ctx, `UPDATE campaigns SET language_mode = 'recipient', ab_test = true, texts = $2 WHERE id = $1`, id, texts); err != nil {
		t.Fatal(err)
	}
	return s, id
}

func people(t *testing.T, pool *pgxpool.Pool, n int) {
	t.Helper()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (first_name, last_name, email, phone, city, gender, birth_date, sms_consent, email_consent, preferred_language)
		SELECT 'Ali', 'Kaya', n || '@example.com', n::text, 'Izmir', 'male', '1990-01-01', n % 3 > 0, n % 4 > 0, CASE WHEN n % 2 = 0 THEN 'en' ELSE 'tr' END
		FROM generate_series(1, $1) n`, n); err != nil {
		t.Fatal(err)
	}
}

// The test, the recipients' languages, scheduling and repeated approvals together.
func TestVariantsAreSplitOncePerPerson(t *testing.T) {
	pool := dbtest.New(t)
	people(t, pool, 1000)
	s, id := tested(t, pool, "", "sms", "email")
	c, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	shown, err := s.Audience(ctx, c.Analysis.Rule, c.Plan())
	if err != nil || len(shown.Groups) != 4 {
		t.Fatal(shown, err)
	}
	at := time.Now().Add(time.Hour)
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if err := s.Schedule(ctx, id, 1, seen(s, id), at); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	due(t, pool)
	for range 4 {
		wg.Go(func() { startDue(t, s) })
	}
	wg.Wait()

	if n := count(t, pool, `SELECT count(*) FROM messages`); n != shown.SMS+shown.Email {
		t.Errorf("%d messages, %d on screen", n, shown.SMS+shown.Email)
	}
	if n := count(t, pool, `SELECT count(*) FROM (SELECT 1 FROM messages GROUP BY user_id HAVING count(DISTINCT variant) > 1) t`); n != 0 {
		t.Errorf("%d people got both variants", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM messages m JOIN users u ON u.id = m.user_id WHERE m.body <> m.variant || '_' || u.preferred_language || '_'`); n != 0 {
		t.Errorf("%d messages with the wrong text", n)
	}
	for _, g := range shown.Groups {
		if n := count(t, pool, `SELECT count(*) FROM messages WHERE channel = 'sms' AND language = $1 AND variant = $2`, g.Language, g.Variant); n != g.SMS {
			t.Errorf("%s: %d SMS, %d on screen", g.Prefix(), n, g.SMS)
		}
	}
	p, err := s.Progress(ctx, id)
	if err != nil || len(p.Variants) != 2 {
		t.Fatal(p, err)
	}
	a, b := p.Variants[0], p.Variants[1]
	if all := count(t, pool, `SELECT count(DISTINCT user_id) FROM messages`); a.People+b.People != all || a.People < all*4/10 || b.People < all*4/10 {
		t.Errorf("%d and %d of %d people", a.People, b.People, all)
	}
	if a.Counts["sms"]["queued"]+b.Counts["sms"]["queued"] != p.Counts["sms"]["queued"] || p.Counts["sms"]["queued"] != shown.SMS {
		t.Errorf("%+v", p)
	}

	// Another campaign divides the same people differently.
	s, other := tested(t, pool, "", "sms")
	if err := s.Approve(ctx, other, 1, seen(s, other)); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM messages x JOIN messages y USING (user_id, channel) WHERE x.campaign_id = $1 AND y.campaign_id = $2 AND x.variant <> y.variant`, id, other); n == 0 {
		t.Error("the split must depend on the campaign")
	}
}

func TestBothVariantsMustBeValid(t *testing.T) {
	pool := dbtest.New(t)
	people(t, pool, 100)
	s, id := tested(t, pool, strings.Repeat("x", 160), "sms")
	var invalid InvalidError
	if err := s.Approve(ctx, id, 1, seen(s, id)); !errors.As(err, &invalid) || invalid.Issues[0].Variant != "b" {
		t.Errorf("variant B is too long: %v", err)
	}
	if _, err := s.Edit(ctx, id, 1, []string{"sms"}, []content.Text{text("en", "x"), text("tr", "x")}); !errors.Is(err, ErrTexts) {
		t.Errorf("both variants must be sent back: %v", err)
	}
}
