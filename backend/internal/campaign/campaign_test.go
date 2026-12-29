package campaign

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/segment"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ctx = context.Background()

func rule(t *testing.T, conds string) segment.Rule {
	t.Helper()
	r, err := segment.Parse([]byte(`{"any_of":[{"all_of":[` + conds + `]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// seen is what the screen would show for the campaign right now.
func seen(s Store, id uuid.UUID) Reach {
	r, _ := s.Reach(ctx, id) // the zero value for a campaign that has no audience
	return r
}

func english(d content.Draft) []content.Text {
	return []content.Text{{Key: content.Key{Language: "en"}, Draft: d}}
}

func draft(t *testing.T, pool *pgxpool.Pool, conds string, d content.Draft, channels ...string) (Store, uuid.UUID) {
	t.Helper()
	s := Store{pool}
	id, err := s.Create(ctx, New{Brief: "test brief", LLM: "mock"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveDraft(ctx, id, composer.Analysis{Decision: "ok", Rule: rule(t, conds), Channels: channels}, english(d)); err != nil {
		t.Fatal(err)
	}
	return s, id
}

func count(t *testing.T, pool *pgxpool.Pool, q string, args ...any) (n int) {
	t.Helper()
	if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

var valid = content.Draft{SMSBody: "Hi {{first_name}}", EmailSubject: "Subject", EmailBody: "Hello {{city}}"}

func TestAudienceSemantics(t *testing.T) {
	pool := dbtest.New(t)
	event := func(u int64, typ, cat string, amount, daysAgo int) {
		if _, err := pool.Exec(ctx, `INSERT INTO events (user_id, type, category, amount, occurred_at)
			VALUES ($1, $2, $3, $4, now() - make_interval(days => $5))`, u, typ, cat, amount, daysAgo); err != nil {
			t.Fatal(err)
		}
	}
	cartOnly := dbtest.User(t, pool, "Ayşe", "Istanbul", true, true)
	event(cartOnly, "add_to_cart", "fashion", 0, 10)
	bought := dbtest.User(t, pool, "Ali", "Istanbul", true, false)
	event(bought, "add_to_cart", "beauty", 0, 10)
	event(bought, "purchase", "beauty", 700, 9)
	oldBuyer := dbtest.User(t, pool, "", "Ankara", false, false)
	event(oldBuyer, "add_to_cart", "books", 0, 20)
	event(oldBuyer, "purchase", "books", 400, 200)
	event(oldBuyer, "purchase", "books", 400, 100)

	const cart30 = `{"type":"event","event":"add_to_cart","performed":true,"within_days":30,"category":null,"min_count":1}`
	const noBuy30 = `{"type":"event","event":"purchase","performed":false,"within_days":30,"category":null,"min_count":1}`
	for name, c := range map[string]struct {
		conds string
		want  int
	}{
		"everyone":              {`{"type":"everyone"}`, 3},
		"cart, no purchase":     {cart30 + "," + noBuy30, 2},
		"same, only Istanbul":   {cart30 + "," + noBuy30 + `,{"type":"city","op":"in","values":["istanbul"]}`, 1},
		"not Istanbul":          {`{"type":"city","op":"not_in","values":["Istanbul"]}`, 1},
		"never purchased":       {`{"type":"event","event":"purchase","performed":false,"within_days":null,"category":null,"min_count":1}`, 1},
		"two purchases":         {`{"type":"event","event":"purchase","performed":true,"within_days":null,"category":"books","min_count":2}`, 1},
		"spent 700+":            {`{"type":"total_spend","min":700,"max":null,"within_days":null}`, 2},
		"spent 700+ in 30 days": {`{"type":"total_spend","min":700,"max":null,"within_days":30}`, 1},
		"spent at most 0":       {`{"type":"total_spend","min":null,"max":0,"within_days":null}`, 1},
		"exactly 30 years old":  {`{"type":"age","min":30,"max":30}`, 3},
		"over 30":               {`{"type":"age","min":31,"max":null}`, 0},
		"men":                   {`{"type":"gender","value":"male"}`, 0},
		"new members":           {`{"type":"signup","min_days_ago":null,"max_days_ago":7}`, 3},
		"old members":           {`{"type":"signup","min_days_ago":7,"max_days_ago":null}`, 0},
	} {
		a, err := Store{pool}.Audience(ctx, rule(t, c.conds), Plan{Language: "en"})
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if a.Matched != c.want {
			t.Errorf("%s: matched %d, want %d", name, a.Matched, c.want)
		}
	}

	a, _ := Store{pool}.Audience(ctx, rule(t, `{"type":"everyone"}`), Plan{Language: "tr"})
	if a.SMS != 2 || a.Email != 1 || a.None != 1 {
		t.Errorf("consent split wrong: %+v", a)
	}
	if a.Groups[0].Longest.FirstName != "değerli müşterimiz" {
		t.Errorf("a missing name must count with its fallback: %+v", a.Groups[0].Longest)
	}
	if len(a.Groups[0].Sample) != 2 {
		t.Errorf("the sample must only hold reachable users: %+v", a.Groups[0].Sample)
	}
}

func TestApproveQueuesOnlyConsentingChannels(t *testing.T) {
	pool := dbtest.New(t)
	dbtest.User(t, pool, "Both", "Izmir", true, true)
	dbtest.User(t, pool, "Mail", "Izmir", false, true)
	dbtest.User(t, pool, "None", "Izmir", false, false)
	s, id := draft(t, pool, `{"type":"everyone"}`, valid, "sms", "email")
	if err := s.Approve(ctx, id, 1, seen(s, id)); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM messages WHERE channel = 'sms'`); n != 1 {
		t.Errorf("sms: %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM messages WHERE channel = 'email' AND body = 'Hello Izmir'`); n != 2 {
		t.Errorf("email: %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM messages WHERE body = 'Hi Both'`); n != 1 {
		t.Error("the SMS must be personalized")
	}
}

func TestConcurrentApprovalsQueueOnce(t *testing.T) {
	pool := dbtest.New(t)
	for range 20 {
		dbtest.User(t, pool, "Ali", "Izmir", true, true)
	}
	s, id := draft(t, pool, `{"type":"everyone"}`, valid, "sms", "email")
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if err := s.Approve(ctx, id, 1, seen(s, id)); err != nil {
				t.Error("a repeated approval must succeed:", err)
			}
		})
	}
	wg.Wait()
	if n := count(t, pool, `SELECT count(*) FROM messages`); n != 40 {
		t.Fatalf("want 40 messages, got %d", n)
	}
}

func TestApproveRefuses(t *testing.T) {
	pool := dbtest.New(t)
	dbtest.User(t, pool, "Abdurrahman", "Izmir", true, false)

	s, id := draft(t, pool, `{"type":"everyone"}`, valid, "sms")
	c, err := s.Edit(ctx, id, 1, []string{"sms"}, english(valid))
	if err != nil || c.Version != 2 {
		t.Fatal(c.Version, err)
	}
	if err := s.Approve(ctx, id, 1, seen(s, id)); !errors.Is(err, ErrVersion) {
		t.Errorf("a stale version must not be approved: %v", err)
	}
	if _, err := s.Edit(ctx, id, 1, []string{"sms"}, english(valid)); !errors.Is(err, ErrVersion) {
		t.Errorf("a stale edit must be refused: %v", err)
	}
	if err := s.Approve(ctx, id, 2, seen(s, id)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Edit(ctx, id, 2, []string{"sms"}, english(valid)); !errors.Is(err, ErrState) {
		t.Errorf("content is frozen after approval: %v", err)
	}

	// 150 + "Abdurrahman" = 161
	s, id = draft(t, pool, `{"type":"everyone"}`, content.Draft{SMSBody: "{{first_name}}" + strings.Repeat("a", 150)}, "sms")
	var invalid InvalidError
	if err := s.Approve(ctx, id, 1, seen(s, id)); !errors.As(err, &invalid) {
		t.Errorf("an SMS that overflows for one recipient must be refused: %v", err)
	}
	phishing := content.Draft{SMSBody: "For your gift: evil.com"}
	s, id = draft(t, pool, `{"type":"everyone"}`, phishing, "sms")
	if err := s.Approve(ctx, id, 1, seen(s, id)); !errors.As(err, &invalid) {
		t.Errorf("a link the AI invented must be refused: %v", err)
	}
	if _, err := s.Edit(ctx, id, 1, []string{"sms"}, english(content.Draft{SMSBody: "Edited, for your gift: evil.com"})); err != nil {
		t.Fatal(err)
	}
	if err := s.Approve(ctx, id, 2, seen(s, id)); !errors.As(err, &invalid) {
		t.Errorf("editing around an invented link must not clear it: %v", err)
	}
	if _, err := s.Edit(ctx, id, 2, []string{"sms"}, english(content.Draft{SMSBody: "Details at store.com"})); err != nil {
		t.Fatal(err)
	}
	if err := s.Approve(ctx, id, 3, seen(s, id)); err != nil {
		t.Errorf("a link the marketer typed is allowed: %v", err)
	}
	s, id = draft(t, pool, `{"type":"everyone"}`, content.Draft{SMSBody: "Go to https://evil.com"}, "sms")
	if _, err := s.Edit(ctx, id, 1, []string{"sms"}, english(content.Draft{SMSBody: "Go to https://evil.com."})); err != nil {
		t.Fatal(err)
	}
	if err := s.Approve(ctx, id, 2, seen(s, id)); !errors.As(err, &invalid) {
		t.Errorf("a period after an invented link must not clear it: %v", err)
	}
	s, id = draft(t, pool, `{"type":"everyone"}`, valid, "email")
	if err := s.Approve(ctx, id, 1, seen(s, id)); !errors.Is(err, ErrNobody) {
		t.Errorf("nobody consents to e-mail: %v", err)
	}
	id, _ = s.Create(ctx, New{Brief: "x", LLM: "mock"})
	if err := s.Approve(ctx, id, 1, seen(s, id)); !errors.Is(err, ErrState) {
		t.Errorf("a composing campaign cannot be approved: %v", err)
	}
	if err := s.Approve(ctx, uuid.New(), 1, seen(s, uuid.New())); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown id: %v", err)
	}
}

func TestWithdrawnConsentDropsQueuedMessages(t *testing.T) {
	pool := dbtest.New(t)
	u := dbtest.User(t, pool, "Ali", "Izmir", true, true)
	s, id := draft(t, pool, `{"type":"everyone"}`, valid, "sms", "email")
	if err := s.Approve(ctx, id, 1, seen(s, id)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetConsent(ctx, u, "sms", false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetConsent(ctx, u, "sms", true); err != nil {
		t.Fatal(err)
	}
	p, err := s.Progress(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if p.Counts["sms"]["skipped"] != 1 || p.Counts["email"]["queued"] != 1 {
		t.Fatalf("%+v", p.Counts)
	}
}

func TestAbandonedComposeIsReported(t *testing.T) {
	pool := dbtest.New(t)
	s := Store{pool}
	id, _ := s.Create(ctx, New{Brief: "x", LLM: "mock"})
	if _, err := pool.Exec(ctx, `UPDATE campaigns SET updated_at = now() - interval '6 minutes'`); err != nil {
		t.Fatal(err)
	}
	if c, err := s.Get(ctx, id); err != nil || c.Status != Failed {
		t.Fatal(c.Status, err)
	}
}

func TestSeedIsIdempotentAndUsable(t *testing.T) {
	pool := dbtest.New(t)
	for range 2 {
		if err := db.Seed(ctx, pool, 500); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM users`); n != 500 {
		t.Fatal(n)
	}
	if n := count(t, pool, `SELECT count(*) FROM events WHERE occurred_at > $1`, time.Now()); n != 0 {
		t.Fatalf("%d events in the future", n)
	}
}
