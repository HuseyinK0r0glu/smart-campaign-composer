package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/campaign"
	"campaign-composer/internal/composer"
	"campaign-composer/internal/contract"
	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/delivery"
	"campaign-composer/internal/i18n"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockprovider"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const example = "Remind users in Istanbul who added a product to their cart in the last 30 days but did not make a purchase about our 30% discount. Keep it friendly but short."

type event struct {
	name string
	data string
}

type client struct {
	t    *testing.T
	url  string
	lang string
}

func start(t *testing.T, pool *pgxpool.Pool, model llm.Client) client {
	srv := httptest.NewServer(API{campaign.Store{DB: pool}, composer.Composer{LLM: model}}.Handler())
	t.Cleanup(srv.Close)
	return client{t, srv.URL, "en"}
}

func (c client) do(method, path string, body, out any) int {
	c.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, c.url+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", c.lang)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			c.t.Fatal(err)
		}
	}
	return resp.StatusCode
}

func (c client) events(method, path string, body any) []event {
	c.t.Helper()
	b, _ := json.Marshal(body)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, method, c.url+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", c.lang)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		c.t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, ct)
	}
	var out []event
	var e event
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
			e.name = v
		} else if v, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
			e.data = v
			out = append(out, e)
		}
	}
	if err := sc.Err(); err != nil {
		c.t.Fatal(err)
	}
	return out
}

func (c client) compose(brief string) (contract.Campaign, []event) {
	c.t.Helper()
	ev := c.events("POST", "/api/campaigns", map[string]string{"brief": brief})
	last := ev[len(ev)-1]
	if last.name != "done" {
		c.t.Fatalf("last event is %+v", last)
	}
	var d contract.Campaign
	if err := json.Unmarshal([]byte(last.data), &d); err != nil {
		c.t.Fatal(err)
	}
	return d, ev
}

// Brief to delivery through the public API, with the real worker and provider.
func TestWholeFlow(t *testing.T) {
	pool := dbtest.New(t)
	if err := db.Seed(context.Background(), pool, 3000); err != nil {
		t.Fatal(err)
	}
	provider := mockprovider.New(mockprovider.Faults{Error: .05, Drop: .02, Latency: 10 * time.Millisecond})
	psrv := httptest.NewServer(provider.Handler())
	defer psrv.Close()
	ctx, stop := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { delivery.NewWorker(pool, psrv.URL).Run(ctx); close(stopped) }()
	defer func() { stop(); <-stopped }()
	c := start(t, pool, llm.Mock{})

	d, ev := c.compose(example)
	if ev[0].name != "campaign" || ev[1].name != "audience" || ev[2].name != "delta" {
		t.Fatalf("unexpected order: %v %v %v", ev[0].name, ev[1].name, ev[2].name)
	}
	if d.Status != campaign.Draft || d.Audience == nil || d.Audience.Sms == 0 || len(d.Issues) != 0 {
		t.Fatalf("%+v", d)
	}
	path := "/api/campaigns/" + d.Id.String()

	d.Texts[0].Content.SmsBody = "Hello {{first_name}}, 30% off is waiting for you!"
	var edited contract.Campaign
	if code := c.do("PATCH", path, map[string]any{"version": d.Version, "channels": d.Channels, "texts": d.Texts}, &edited); code != 200 {
		t.Fatal(code)
	}
	if code := c.do("POST", path+"/approve", map[string]int{"version": d.Version, "sms": d.Audience.Sms, "email": d.Audience.Email}, nil); code != 409 {
		t.Fatalf("approving the version before the edit: %d", code)
	}
	for range 2 { // a double click
		var approved contract.Campaign
		if code := c.do("POST", path+"/approve", map[string]int{"version": edited.Version, "sms": d.Audience.Sms, "email": d.Audience.Email}, &approved); code != 200 {
			t.Fatal(code)
		}
	}

	ev = c.events("GET", path+"/progress", nil)
	var p contract.Progress
	if err := json.Unmarshal([]byte(ev[len(ev)-1].data), &p); err != nil {
		t.Fatal(err)
	}
	if p.Status != campaign.Completed || p.Counts["sms"]["sent"] != d.Audience.Sms || p.Counts["email"]["sent"] != d.Audience.Email {
		t.Fatalf("audience %+v, progress %+v", d.Audience, p)
	}
	if s := provider.Stats(); s.Duplicates != 0 || s.Accepted != d.Audience.Sms+d.Audience.Email {
		t.Fatalf("%+v", s)
	}
	var rows []contract.Message
	c.do("GET", path+"/messages?status=sent", nil, &rows)
	if len(rows) == 0 || rows[0].Status != "sent" {
		t.Fatalf("%+v", rows)
	}
	var list contract.CampaignList
	c.do("GET", "/api/campaigns?status=completed&q=ISTANBUL&days=1&sort=status&order=asc", nil, &list)
	if len(list.Campaigns) != 1 || list.Campaigns[0].Sent != list.Campaigns[0].Total || list.Counts["completed"] != 1 {
		t.Fatalf("%+v", list)
	}
}

type failing struct{ err error }

func (failing) Name() string { return "failing" }
func (f failing) Generate(context.Context, llm.Request, func(string)) (string, error) {
	return "", f.err
}

func TestComposeFailuresAreStoredAndExplained(t *testing.T) {
	pool := dbtest.New(t)
	secret := errors.New("sk-ant-secret at 10.0.0.1")
	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"api error": {&llm.APIError{Message: i18n.New("Claude is busy right now, try again in a moment"), Cause: secret}, "busy"},
		"refusal":   {llm.ErrRefused, "declined"},
		"other":     {secret, "try again"},
	} {
		d, _ := start(t, pool, failing{c.err}).compose(example)
		if d.Status != campaign.Failed || !strings.Contains(d.Message, c.want) || strings.Contains(d.Message, "secret") {
			t.Errorf("%s: %s %q", name, d.Status, d.Message)
		}
	}
}

// runsOut answers with its outputs and then not at all, until the time is up.
type runsOut struct{ outputs []string }

func (*runsOut) Name() string { return "runs out" }
func (m *runsOut) Generate(ctx context.Context, _ llm.Request, _ func(string)) (string, error) {
	if len(m.outputs) == 0 {
		<-ctx.Done()
		return "", &llm.APIError{Message: i18n.New("could not reach Claude, try again"), Cause: ctx.Err()}
	}
	out := m.outputs[0]
	m.outputs = m.outputs[1:]
	return out, nil
}

// When the time for the AI is up, there must still be time to store the outcome.
func TestTimeLimitStillStoresTheOutcome(t *testing.T) {
	old := composeBudget
	t.Cleanup(func() { composeBudget = old })
	composeBudget = time.Second
	pool := dbtest.New(t)
	dbtest.User(t, pool, "Ali", "Ankara", true, true)
	const analysis = `{"decision":"ok","message":"","rule":{"any_of":[{"all_of":[{"type":"everyone"}]}]},"channels":["sms"],"language":"en","offer":"","tone":"","notes":[]}`

	c := start(t, pool, &runsOut{[]string{analysis, `{"sms_body":"A gift: evil.com","email_subject":"","email_body":""}`}})
	d, _ := c.compose("A gift for all users")
	if d.Status != campaign.Draft || len(d.Texts) != 1 || d.Texts[0].Content.SmsBody != "A gift: evil.com" || len(d.Issues) != 1 || !d.Issues[0].Blocking {
		t.Fatalf("the first draft must be stored with its issue: %+v", d)
	}
	if code := c.do("POST", "/api/campaigns/"+d.Id.String()+"/approve", map[string]int{"version": d.Version, "sms": d.Audience.Sms, "email": 0}, nil); code != 422 {
		t.Errorf("a blocking issue must stop approval: %d", code)
	}

	d, _ = start(t, pool, &runsOut{[]string{analysis}}).compose("A gift for all users")
	if d.Status != campaign.Failed || !strings.Contains(d.Message, "not reach Claude") {
		t.Errorf("without a draft the campaign must fail with the reason: %s %q", d.Status, d.Message)
	}
}

func TestBriefsThatNeedTheMarketer(t *testing.T) {
	pool := dbtest.New(t)
	dbtest.User(t, pool, "Ali", "Ankara", false, false)
	c := start(t, pool, llm.Mock{})
	for brief, want := range map[string]string{
		"Let us run a nice campaign":          "who this should go to",
		"Share the news with users in Izmir":  "No users match",
		"Share the news with users in Ankara": "none of them has consented",
	} {
		if d, _ := c.compose(brief); d.Status != campaign.NeedsInput || !strings.Contains(d.Message, want) {
			t.Errorf("%s: %s %q", brief, d.Status, d.Message)
		}
	}
}

func TestBadRequests(t *testing.T) {
	pool := dbtest.New(t)
	u := dbtest.User(t, pool, "Ali", "Ankara", true, true)
	c := start(t, pool, llm.Mock{})
	d, _ := c.compose("Share the news with all users")
	camp := "/api/campaigns/" + d.Id.String()
	user := fmt.Sprintf("/api/users/%d/consent", u)
	type m = map[string]any
	for name, r := range map[string]struct {
		method, path string
		body         any
		want         int
	}{
		"short brief":      {"POST", "/api/campaigns", m{"brief": "x"}, 422},
		"unknown key":      {"POST", "/api/campaigns", m{"brief": example, "rule": "1=1"}, 400},
		"bad id":           {"GET", "/api/campaigns/1", nil, 404},
		"bad page":         {"GET", "/api/campaigns?page=x", nil, 400},
		"bad user":         {"PUT", "/api/users/x/consent", m{"channel": "sms", "granted": true}, 404},
		"unknown id":       {"GET", "/api/campaigns/00000000-0000-0000-0000-000000000000", nil, 404},
		"no channels":      {"PATCH", camp, m{"version": 1, "channels": []string{"fax"}, "texts": []contract.Text{}}, 422},
		"missing version":  {"PATCH", camp, m{"version": 1, "channels": []string{"sms"}, "texts": sms("tr", "Selam")}, 422},
		"language mode":    {"POST", "/api/campaigns", m{"brief": example, "language_mode": "all"}, 422},
		"consent channel":  {"PUT", user, m{"channel": "fax", "granted": true}, 422},
		"consent no value": {"PUT", user, m{"channel": "sms"}, 422},
		"unknown user":     {"PUT", "/api/users/999999/consent", m{"channel": "sms", "granted": true}, 404},
		"no seen audience": {"POST", camp + "/approve", m{"version": 1}, 422},
		"ready":            {"GET", "/readyz", nil, 200},
	} {
		var body m
		if code := c.do(r.method, r.path, r.body, &body); code != r.want {
			t.Errorf("%s: got %d %v, want %d", name, code, body, r.want)
		}
	}
	resp, err := http.Post(c.url+camp+"/approve", "text/plain", strings.NewReader(`{"version":1,"sms":1,"email":1}`))
	if err != nil || resp.StatusCode != 415 {
		t.Errorf("a cross-site form post must be refused: %v %v", resp.StatusCode, err)
	}
}

// Schedule, look, cancel and send, as the UI does it.
func TestScheduleOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	dbtest.User(t, pool, "Ali", "Ankara", true, true)
	c := start(t, pool, llm.Mock{})
	d, _ := c.compose("Share the news with all users")
	path := "/api/campaigns/" + d.Id.String()
	type m = map[string]any
	var body m
	if code := c.do("POST", path+"/approve", m{"version": 1, "sms": 1, "email": 1, "scheduled_at": "2020-01-01T10:00:00Z"}, &body); code != 422 || body["error"] != "Choose a sending time in the future." {
		t.Fatal(code, body)
	}
	if code := c.do("POST", path+"/approve", m{"version": 1, "sms": 1, "email": 1, "scheduled_at": "tomorrow"}, nil); code != 400 {
		t.Fatal(code)
	}
	at := time.Now().Add(48 * time.Hour).Truncate(time.Second)
	if code := c.do("POST", path+"/approve", m{"version": 1, "sms": 1, "email": 1, "scheduled_at": at.In(time.FixedZone("", 3*3600)).Format(time.RFC3339)}, &d); code != 200 {
		t.Fatal(code)
	}
	if d.Status != campaign.Scheduled || !d.ScheduledAt.Equal(at) || d.Audience == nil || d.Audience.Sms != 1 {
		t.Fatalf("%+v", d)
	}
	if ev := c.events("GET", path+"/progress", nil); len(ev) != 1 { // nothing to follow yet
		t.Fatal(ev)
	}
	if code := c.do("POST", path+"/cancel", m{"version": 1}, &d); code != 200 || d.Status != campaign.Draft || d.Version != 2 || d.ScheduledAt != nil {
		t.Fatalf("%d %+v", code, d)
	}
	if code := c.do("POST", path+"/approve", m{"version": 2, "sms": 1, "email": 1}, nil); code != 200 {
		t.Fatal(code)
	}
	c.lang = "tr"
	if code := c.do("POST", path+"/cancel", m{"version": 2}, &body); code != 409 || !strings.Contains(body["error"].(string), "iptal edilemez") {
		t.Fatal(code, body)
	}
}

func sms(lang, body string) []contract.Text {
	return []contract.Text{{Language: contract.CopyLanguage(lang), Content: contract.Content{SmsBody: body}}}
}

// The interface language and the language of the copy are independent.
func TestLanguages(t *testing.T) {
	pool := dbtest.New(t)
	dbtest.User(t, pool, "", "Istanbul", true, true)
	c := start(t, pool, llm.Mock{})
	c.lang = "tr-TR,tr;q=0.9"

	d, _ := c.compose("Tell users in Istanbul about our 30% discount")
	if d.RuleText[0][0] != "şehri İstanbul olan" || !strings.HasPrefix(d.Texts[0].Content.SmsBody, "Hi ") || d.Audience.Groups[0].Longest.FirstName != "valued customer" {
		t.Fatalf("%v %+v %+v", d.RuleText, d.Texts, d.Audience)
	}
	var body map[string]any
	if code := c.do("POST", "/api/campaigns", map[string]string{"brief": "x"}, &body); code != 422 || body["error"] != "Brief 10 ile 1000 karakter arasında olmalı." {
		t.Fatal(code, body)
	}

	c.lang = "en"
	d, _ = c.compose("İstanbul'daki kullanıcılara %30 indirim haberi ver")
	if d.RuleText[0][0] != "lives in Istanbul" || !strings.HasPrefix(d.Texts[0].Content.SmsBody, "Merhaba ") {
		t.Fatalf("%v %+v", d.RuleText, d.Texts)
	}
	path := "/api/campaigns/" + d.Id.String()
	c.lang = "tr"
	var edited contract.Campaign
	c.do("PATCH", path, map[string]any{"version": 1, "channels": []string{"sms"}, "texts": sms("tr", "{{first_name}} {{city}} {{x}}")}, &edited)
	if len(edited.Issues) != 1 || !strings.Contains(edited.Issues[0].Message, "tanınmıyor") {
		t.Fatalf("%+v", edited.Issues)
	}
	c.do("PATCH", path, map[string]any{"version": 2, "channels": []string{"sms"}, "texts": sms("tr", "{{first_name}} {{city}}")}, nil)
	if code := c.do("POST", path+"/approve", map[string]int{"version": 3, "sms": d.Audience.Sms, "email": 0}, nil); code != 200 {
		t.Fatal(code)
	}
	var text string
	if err := pool.QueryRow(context.Background(), "SELECT body FROM messages").Scan(&text); err != nil || text != "değerli müşterimiz İstanbul" {
		t.Fatal(text, err)
	}
}

// With one text per recipient language:
// the interface, the brief and each recipient have a language of their own.
func TestEachRecipientsLanguage(t *testing.T) {
	pool := dbtest.New(t)
	dbtest.User(t, pool, "", "Istanbul", true, false) // Turkish is the default
	en := dbtest.User(t, pool, "", "Istanbul", true, false)
	if _, err := pool.Exec(context.Background(), "UPDATE users SET preferred_language = 'en' WHERE id = $1", en); err != nil {
		t.Fatal(err)
	}
	c := start(t, pool, llm.Mock{})
	c.lang = "tr"
	ev := c.events("POST", "/api/campaigns", map[string]string{"brief": "Tell users in Istanbul about our 30% discount", "language_mode": "recipient"})
	streamed := map[string]string{}
	for _, e := range ev {
		var d contract.DeltaEvent
		if e.name == "delta" && json.Unmarshal([]byte(e.data), &d) == nil {
			streamed[string(d.Language)] += d.Text
		}
	}
	if !strings.Contains(streamed["en"], "Hi ") || !strings.Contains(streamed["tr"], "Merhaba ") {
		t.Fatalf("%q", streamed)
	}
	var d contract.Campaign
	if err := json.Unmarshal([]byte(ev[len(ev)-1].data), &d); err != nil {
		t.Fatal(err)
	}
	if d.RuleText[0][0] != "şehri İstanbul olan" || len(d.Texts) != 2 || d.Texts[0].Language != "en" || d.Audience.Groups[1].Sms != 1 {
		t.Fatalf("%+v", d)
	}
	path := "/api/campaigns/" + d.Id.String()
	d.Texts[0].Content.SmsBody = "Dear {{first_name}} in {{city}}"
	d.Texts[1].Content.SmsBody = "Sayın {{first_name}}, {{city}}"
	if code := c.do("PATCH", path, map[string]any{"version": 1, "channels": []string{"sms"}, "texts": d.Texts}, nil); code != 200 {
		t.Fatal(code)
	}
	if code := c.do("POST", path+"/approve", map[string]int{"version": 2, "sms": d.Audience.Sms, "email": 0}, nil); code != 200 {
		t.Fatal(code)
	}
	rows, _ := pool.Query(context.Background(), "SELECT language || ': ' || body FROM messages ORDER BY user_id")
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || strings.Join(got, " | ") != "tr: Sayın değerli müşterimiz, İstanbul | en: Dear valued customer in Istanbul" {
		t.Fatal(got, err)
	}
}
