package campaign

import (
	"errors"
	"strings"
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/contract"
	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func text(lang, sms string) content.Text {
	return content.Text{Key: content.Key{Language: lang}, Draft: content.Draft{SMSBody: sms, EmailSubject: "s", EmailBody: "b"}}
}

// inBoth is a draft with a Turkish and an English text.
func inBoth(t *testing.T, pool *pgxpool.Pool, tr, en string, channels ...string) (Store, uuid.UUID) {
	t.Helper()
	s, id := draft(t, pool, `{"type":"everyone"}`, valid, channels...)
	texts := []content.Text{text("tr", tr), text("en", en)}
	if _, err := pool.Exec(ctx, `UPDATE campaigns SET language_mode = 'recipient', texts = $2 WHERE id = $1`, id, texts); err != nil {
		t.Fatal(err)
	}
	return s, id
}

func user(t *testing.T, pool *pgxpool.Pool, name, lang string, sms, email bool) int64 {
	t.Helper()
	id := dbtest.User(t, pool, name, "Izmir", sms, email)
	if _, err := pool.Exec(ctx, `UPDATE users SET preferred_language = $2 WHERE id = $1`, id, lang); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestAudienceIsCountedPerLanguage(t *testing.T) {
	pool := dbtest.New(t)
	user(t, pool, "Ayşe", "tr", true, true)
	user(t, pool, "", "tr", true, false)
	user(t, pool, "Al", "en", false, true)
	user(t, pool, "", "en", false, false)
	everyone := rule(t, `{"type":"everyone"}`)

	a, err := Store{pool}.Audience(ctx, everyone, Plan{Mode: contract.LanguageModeRecipient, Language: "tr"})
	if err != nil {
		t.Fatal(err)
	}
	tr, en := a.Groups[0], a.Groups[1]
	if a.Matched != 4 || a.SMS != 2 || a.Email != 2 || a.None != 1 || tr.SMS != 2 || tr.Email != 1 || en.SMS != 0 || en.Email != 1 {
		t.Errorf("%+v", a)
	}
	if tr.Longest.FirstName != "değerli müşterimiz" || en.Longest.FirstName != "valued customer" || len(tr.Sample) != 2 || len(en.Sample) != 1 {
		t.Errorf("%+v", a.Groups)
	}
	// One language for everyone ignores the preference.
	if a, _ = (Store{pool}).Audience(ctx, everyone, Plan{Mode: contract.LanguageModeSingle, Language: "en"}); len(a.Groups) != 1 || a.Groups[0].SMS != 2 || a.Groups[0].Email != 2 {
		t.Errorf("%+v", a)
	}
}

func TestOnlyNeededVersionsBlockApproval(t *testing.T) {
	pool := dbtest.New(t)
	user(t, pool, "Ali", "tr", true, true)
	long := strings.Repeat("a", 161)

	s, id := inBoth(t, pool, "Selam {{first_name}}", long, "sms")
	if err := s.Approve(ctx, id, 1, seen(s, id)); err != nil {
		t.Errorf("nobody gets the English text, so it must not block: %v", err)
	}
	user(t, pool, "Bob", "en", true, false)
	s, id = inBoth(t, pool, "Selam {{first_name}}", long, "sms")
	var invalid InvalidError
	if err := s.Approve(ctx, id, 1, seen(s, id)); !errors.As(err, &invalid) || invalid.Issues[0].Language != "en" {
		t.Errorf("Bob would get a broken text: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM messages WHERE campaign_id = $1`, id); n != 0 {
		t.Errorf("%d messages queued by a refused approval", n)
	}
	// 142 + "valued customer" (15) fits, 142 + "değerli müşterimiz" (18) is exactly 160, 143 is not.
	user(t, pool, "", "tr", true, false)
	for n, ok := range map[int]bool{142: true, 143: false} {
		s, id = inBoth(t, pool, "{{first_name}}"+strings.Repeat("a", n), "{{first_name}}"+strings.Repeat("a", n), "sms")
		if err := s.Approve(ctx, id, 1, seen(s, id)); (err == nil) != ok {
			t.Errorf("%d: %v", n, err)
		}
	}
}

func TestEditNeedsEveryVersion(t *testing.T) {
	pool := dbtest.New(t)
	s, id := inBoth(t, pool, "Selam", "Hi", "sms")
	for name, texts := range map[string][]content.Text{
		"one missing": {text("tr", "x")},
		"repeated":    {text("tr", "x"), text("tr", "y")},
		"extra":       {text("tr", "x"), text("en", "y"), text("en", "z")},
	} {
		if _, err := s.Edit(ctx, id, 1, []string{"sms"}, texts); !errors.Is(err, ErrTexts) {
			t.Errorf("%s: %v", name, err)
		}
	}
	c, err := s.Edit(ctx, id, 1, []string{"sms"}, []content.Text{text("en", "Hi, store.com"), text("tr", "Selam")})
	if err != nil || c.Texts[0].Language != "tr" || c.Texts[1].SMSBody != "Hi, store.com" || len(c.AddedLinks) != 1 {
		t.Errorf("%+v %v", c, err)
	}
}

// A database from before this feature keeps its campaigns and gets the same
// languages as a new one.
func TestMigrationFromTheFirstVersion(t *testing.T) {
	pool := dbtest.NewAt(t, "002")
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (first_name, last_name, email, phone, city, gender, birth_date, sms_consent, email_consent)
		SELECT 'Ali', 'Kaya', 'u' || n || '@example.com', n::text, 'Izmir', 'male', '1990-01-01', true, true FROM generate_series(1, 10) n;
		INSERT INTO campaigns (id, brief, status, llm, analysis, channels, sms_body, email_subject, email_body) VALUES
			('00000000-0000-0000-0000-000000000001', 'b', 'sending', 'mock', '{"decision":"ok","language":"tr"}', '{sms}', 'Selam', 'Konu', 'Metin'),
			('00000000-0000-0000-0000-000000000002', 'b', 'needs_input', 'mock', NULL, '{}', '', '', '');
		INSERT INTO messages (id, campaign_id, user_id, channel, recipient, subject, body)
			VALUES (gen_random_uuid(), '00000000-0000-0000-0000-000000000001', 1, 'sms', '1', '', 'Selam')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	c, err := Store{pool}.Get(ctx, uuid.MustParse("00000000-0000-0000-0000-000000000001"))
	if err != nil || len(c.Texts) != 1 || c.Texts[0] != (content.Text{Key: content.Key{Language: "tr"}, Draft: content.Draft{SMSBody: "Selam", EmailSubject: "Konu", EmailBody: "Metin"}}) || c.LanguageMode != "single" {
		t.Errorf("%+v %v", c, err)
	}
	if c, err = (Store{pool}).Get(ctx, uuid.MustParse("00000000-0000-0000-0000-000000000002")); err != nil || len(c.Texts) != 0 {
		t.Errorf("%+v %v", c, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM messages WHERE language = 'tr'`); n != 1 {
		t.Error("the message lost its language")
	}
	migrated := count(t, pool, `SELECT count(*) FROM users WHERE preferred_language = 'en' AND id % 5 = 0`)
	fresh := dbtest.New(t)
	if err := db.Seed(ctx, fresh, 10); err != nil {
		t.Fatal(err)
	}
	if n := count(t, fresh, `SELECT count(*) FROM users WHERE preferred_language = 'en' AND id % 5 = 0`); migrated != 2 || n != 2 {
		t.Errorf("English speakers: %d migrated, %d seeded", migrated, n)
	}
}
