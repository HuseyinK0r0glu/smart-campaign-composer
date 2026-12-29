package delivery

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/campaign"
	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/contract"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/logging"
	"campaign-composer/internal/mockprovider"
	"campaign-composer/internal/segment"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var bg = context.Background()

// seen is what the screen would show for the campaign right now.
func seen(t *testing.T, s campaign.Store, id uuid.UUID) campaign.Reach {
	t.Helper()
	r, err := s.Reach(bg, id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// approved queues one campaign for n consenting users.
func approved(t *testing.T, pool *pgxpool.Pool, n int, channels ...string) (campaign.Store, uuid.UUID) {
	t.Helper()
	s, id := drafted(t, pool, n, channels...)
	if err := s.Approve(bg, id, 1, seen(t, s, id)); err != nil {
		t.Fatal(err)
	}
	return s, id
}

func drafted(t *testing.T, pool *pgxpool.Pool, n int, channels ...string) (campaign.Store, uuid.UUID) {
	t.Helper()
	for i := range n {
		dbtest.User(t, pool, fmt.Sprintf("Ali%d", i), "Izmir", true, true)
	}
	s := campaign.Store{DB: pool}
	id, err := s.Create(bg, campaign.New{Brief: "test brief", LLM: "mock"})
	if err != nil {
		t.Fatal(err)
	}
	rule, err := segment.Parse([]byte(`{"any_of":[{"all_of":[{"type":"everyone"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveDraft(bg, id, composer.Analysis{Decision: "ok", Rule: rule, Channels: channels},
		[]content.Text{{Key: content.Key{Language: "en"}, Draft: content.Draft{SMSBody: "Hi {{first_name}}", EmailSubject: "Subject", EmailBody: "Hello"}}}); err != nil {
		t.Fatal(err)
	}
	return s, id
}

func serve(t *testing.T, h http.Handler) string {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

func claimOne(t *testing.T, w *Worker, channel string) Message {
	t.Helper()
	msgs, err := w.queue.Claim(bg, channel, 1)
	if err != nil || len(msgs) != 1 {
		t.Fatal(msgs, err)
	}
	return msgs[0]
}

type state struct {
	Status    string
	Attempts  int
	Throttles int
	Ambiguous bool
	DueIn     time.Duration
}

func stateOf(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) (s state) {
	t.Helper()
	var due float64
	if err := pool.QueryRow(bg, `SELECT status, attempts, throttles, ambiguous, extract(epoch FROM due_at - clock_timestamp())::float8
		FROM messages WHERE id = $1`, id).Scan(&s.Status, &s.Attempts, &s.Throttles, &s.Ambiguous, &due); err != nil {
		t.Fatal(err)
	}
	s.DueIn = time.Duration(due * float64(time.Second))
	return s
}

// The central promise: several workers, an unreliable provider, and still
// nobody gets a message twice, nobody is lost and the limit holds.
func TestManyWorkersWithFaultyProvider(t *testing.T) {
	pool := dbtest.New(t)
	provider := mockprovider.New(mockprovider.Faults{Error: .06, Drop: .04, Throttle: .005, Latency: 20 * time.Millisecond})
	url := serve(t, provider.Handler())
	const users = 250
	s, id := approved(t, pool, users, "sms", "email")

	ctx, stop := context.WithTimeout(bg, 50*time.Second)
	defer stop()
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() { NewWorker(pool, url).Run(ctx) })
	}
	var p contract.Progress
	for p.Status != campaign.Completed && sleep(ctx, 200*time.Millisecond) {
		var err error
		if p, err = s.Progress(bg, id); err != nil {
			t.Fatal(err)
		}
	}
	stop()
	wg.Wait()

	st := provider.Stats()
	t.Logf("progress %+v, provider %+v", p.Counts, st)
	if p.Status != campaign.Completed {
		t.Fatal("campaign did not finish")
	}
	if st.Duplicates != 0 {
		t.Errorf("%d duplicate deliveries", st.Duplicates)
	}
	if st.TooEarly != 0 {
		t.Errorf("%d retries ignored Retry-After", st.TooEarly)
	}
	for _, ch := range content.Channels {
		if st.PeakRate[ch] > 100 {
			t.Errorf("%s peaked at %d/s", ch, st.PeakRate[ch])
		}
	}
	sent := p.Counts["sms"]["sent"] + p.Counts["email"]["sent"]
	if sent != st.Accepted {
		t.Errorf("we report %d sent, the provider accepted %d", sent, st.Accepted)
	}
	if total := sent + p.Counts["sms"]["failed"] + p.Counts["email"]["failed"]; total != 2*users {
		t.Errorf("%d of %d messages accounted for", total, 2*users)
	}
}

func TestLimiterHoldsAcrossWorkers(t *testing.T) {
	pool := dbtest.New(t)
	var mu sync.Mutex
	var used []time.Time
	var wg sync.WaitGroup
	missed := 0
	// A limiter whose slots are always too late must fail the test, not hang it.
	ctx, stop := context.WithTimeout(bg, time.Minute)
	defer stop()
	for range 60 { // independent callers, as if in different processes
		wg.Go(func() {
			l := Limiter{pool}
			for sent := 0; sent < 4; {
				s, err := l.Reserve(ctx, "sms")
				if err != nil {
					t.Error(err)
					return
				}
				sleep(ctx, time.Until(s.Due))
				now := time.Now()
				mu.Lock()
				if s.Expired() { // take a new one, as the worker does
					missed++
				} else {
					used = append(used, now)
					sent++
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	slices.SortFunc(used, time.Time.Compare)
	peak, from := 0, 0
	for i, at := range used {
		for at.Sub(used[from]) >= time.Second {
			from++
		}
		peak = max(peak, i-from+1)
	}
	t.Logf("%d slots used, %d too late, peak %d/s", len(used), missed, peak)
	if peak > 100 {
		t.Errorf("peak %d/s", peak)
	}
	if len(used) != 240 {
		t.Errorf("%d of 240 requests got a slot they could use", len(used))
	}
}

// The limiter must not waste capacity: slots are handed out 90 to the second.
// This is read from the database clock while the channel is paused, so that the
// speed of the machine running the test plays no part.
func TestLimiterHandsOutSlotsAtTheFullRate(t *testing.T) {
	pool := dbtest.New(t)
	l := Limiter{pool}
	if err := l.Pause(bg, "sms", time.Hour); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 180 {
		wg.Go(func() {
			if _, err := l.Reserve(bg, "sms"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var seconds float64
	if err := pool.QueryRow(bg, `SELECT extract(epoch FROM next_slot - paused_until)::float8
		FROM channel_limits WHERE channel = 'sms'`).Scan(&seconds); err != nil {
		t.Fatal(err)
	}
	if seconds < 1.999 || seconds > 2.001 {
		t.Errorf("180 slots take %.4f s, want 2 s", seconds)
	}
}

func TestCrashAfterSendDoesNotDeliverTwice(t *testing.T) {
	pool := dbtest.New(t)
	provider := mockprovider.New(mockprovider.Faults{})
	w := NewWorker(pool, serve(t, provider.Handler()))
	approved(t, pool, 1, "sms")

	first := claimOne(t, w, "sms")
	if r := w.provider.Send(bg, first); r.outcome != outcomeSent { // sent, then the worker dies
		t.Fatal(r)
	}
	if msgs, _ := w.queue.Claim(bg, "sms", 1); len(msgs) != 0 {
		t.Fatal("a leased message must not be claimable")
	}
	if _, err := pool.Exec(bg, `UPDATE messages SET due_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	second := claimOne(t, w, "sms")
	if !second.Ambiguous {
		t.Error("an expired lease means the outcome is unknown")
	}
	w.handle(bg, first) // the "dead" worker wakes up: it lost its lease and must do nothing
	if n := provider.Stats().Requests; n != 1 {
		t.Fatalf("stale worker sent a request (%d in total)", n)
	}
	w.handle(bg, second)
	if s := stateOf(t, pool, first.ID); s.Status != "sent" {
		t.Errorf("%+v", s)
	}
	if st := provider.Stats(); st.Accepted != 1 || st.Replayed != 1 {
		t.Errorf("%+v", st)
	}
}

func TestConsentWithdrawnWhileWorkerHoldsMessage(t *testing.T) {
	pool := dbtest.New(t)
	provider := mockprovider.New(mockprovider.Faults{})
	w := NewWorker(pool, serve(t, provider.Handler()))
	s, _ := approved(t, pool, 1, "sms", "email")
	withdraw := func(ch string) {
		if err := s.SetConsent(bg, 1, ch, false); err != nil {
			t.Fatal(err)
		}
	}

	m := claimOne(t, w, "sms")
	withdraw("sms")
	w.handle(bg, m)
	if st := stateOf(t, pool, m.ID); st.Status != "skipped" || provider.Stats().Requests != 0 {
		t.Errorf("must be skipped without a request: %+v, %+v", st, provider.Stats())
	}

	// Accepted by the provider, but we never heard back; then consent goes away.
	m = claimOne(t, w, "email")
	w.provider.Send(bg, m)
	if err := w.apply(bg, m, result{outcome: outcomeNoAnswer}); err != nil {
		t.Fatal(err)
	}
	withdraw("email")
	if _, err := pool.Exec(bg, `UPDATE messages SET due_at = now() WHERE channel = 'email'`); err != nil {
		t.Fatal(err)
	}
	w.handle(bg, claimOne(t, w, "email"))
	if st := stateOf(t, pool, m.ID); st.Status != "sent" || provider.Stats().Requests != 1 {
		t.Errorf("must be reported as delivered, without a new request: %+v, %+v", st, provider.Stats())
	}
}

func Test429PausesTheChannelAndKeepsTheBudget(t *testing.T) {
	for name, header := range map[string]func() string{
		"seconds":   func() string { return "3" },
		"http date": func() string { return time.Now().Add(4 * time.Second).UTC().Format(http.TimeFormat) },
	} {
		t.Run(name, func(t *testing.T) {
			pool := dbtest.New(t)
			w := NewWorker(pool, serve(t, http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
				rw.Header().Set("Retry-After", header())
				rw.WriteHeader(429)
			})))
			approved(t, pool, 1, "sms")
			m := claimOne(t, w, "sms")
			w.handle(bg, m)
			s := stateOf(t, pool, m.ID)
			if s.Status != "queued" || s.Attempts != 0 || s.Throttles != 1 || s.Ambiguous || s.DueIn < 2500*time.Millisecond || s.DueIn > 5*time.Second {
				t.Errorf("%+v", s)
			}
			slot, err := Limiter{pool}.Reserve(bg, "sms") // any other worker
			if err != nil || time.Until(slot.Due) < 2500*time.Millisecond {
				t.Errorf("the channel must be paused: %v %v", time.Until(slot.Due), err)
			}
			if slot, _ = (Limiter{pool}).Reserve(bg, "email"); time.Until(slot.Due) > time.Second {
				t.Error("the other channel must not be paused")
			}
		})
	}
}

// crash claims the message and stops, as a killed worker would, after the request
// was logged and before an answer. send says whether the request still got out.
func crash(t *testing.T, w *Worker, send bool) {
	t.Helper()
	m := claimOne(t, w, "sms")
	if _, v, err := w.queue.Begin(bg, m); err != nil || v != proceed {
		t.Fatal(v, err)
	}
	if send {
		w.provider.Send(bg, m)
	}
	due(t, w)
}

// due makes every message claimable, as if its lease or its wait had run out.
func due(t *testing.T, w *Worker) {
	t.Helper()
	if _, err := w.queue.DB.Exec(bg, `UPDATE messages SET due_at = clock_timestamp()`); err != nil {
		t.Fatal(err)
	}
}

func TestMessageThatKeepsStoppingWorkers(t *testing.T) {
	for name, c := range map[string]struct {
		accepted bool // the provider got the requests
		lookup   int  // 0: the provider's own answer
		want     string
	}{
		"never accepted": {false, 0, "failed"},
		"accepted":       {true, 0, "sent"},
		"cannot tell":    {true, 503, "unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			pool := dbtest.New(t)
			provider := mockprovider.New(mockprovider.Faults{})
			h := provider.Handler()
			w := NewWorker(pool, serve(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && c.lookup != 0 {
					rw.WriteHeader(c.lookup)
					return
				}
				h.ServeHTTP(rw, r)
			})))
			approved(t, pool, 1, "sms")
			for range maxCrashes {
				crash(t, w, c.accepted)
			}
			before := provider.Stats().Requests
			m := claimOne(t, w, "sms")
			w.handle(bg, m)
			if s := stateOf(t, pool, m.ID); s.Status != c.want || s.Attempts != maxCrashes {
				t.Errorf("got %+v, want %s", s, c.want)
			}
			if n := provider.Stats().Requests; n != before {
				t.Error("the message was requested again instead of looked up")
			}
		})
	}
}

// Restarts, 429s and all but the last allowed crash leave a healthy message alone.
func TestInterruptionsThatDoNotCount(t *testing.T) {
	pool := dbtest.New(t)
	provider := mockprovider.New(mockprovider.Faults{})
	h := provider.Handler()
	var busy atomic.Bool
	w := NewWorker(pool, serve(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if busy.Load() {
			rw.Header().Set("Retry-After", "0")
			rw.WriteHeader(429)
			return
		}
		h.ServeHTTP(rw, r)
	})))
	approved(t, pool, 1, "sms")
	stopped, stop := context.WithCancel(bg)
	stop()
	busy.Store(true)
	for range 2 * maxCrashes {
		w.handle(stopped, claimOne(t, w, "sms")) // a normal restart
		due(t, w)
		w.handle(bg, claimOne(t, w, "sms")) // a 429
		due(t, w)
	}
	busy.Store(false)
	for range maxCrashes - 1 {
		crash(t, w, false)
	}
	m := claimOne(t, w, "sms")
	if m.Crashes != maxCrashes-1 || m.Throttles != 2*maxCrashes {
		t.Errorf("%d crashes and %d throttles counted", m.Crashes, m.Throttles)
	}
	w.handle(bg, m)
	if s := stateOf(t, pool, m.ID); s.Status != "sent" || s.Attempts != 1 {
		t.Errorf("a healthy message was given up: %+v", s)
	}
}

// Pauses that follow each other must not cost a live worker its message.
func TestLeaseIsRenewedDuringPauses(t *testing.T) {
	pool := dbtest.New(t)
	provider := mockprovider.New(mockprovider.Faults{})
	w := NewWorker(pool, serve(t, provider.Handler()))
	approved(t, pool, 1, "sms")
	pause := func(d time.Duration) {
		if err := w.limiter.Pause(bg, "sms", d); err != nil {
			t.Fatal(err)
		}
	}
	pause(time.Second)
	m := claimOne(t, w, "sms")
	// Earlier pauses have used up most of the lease.
	if _, err := pool.Exec(bg, `UPDATE messages SET due_at = clock_timestamp() + interval '2 seconds'`); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); w.handle(bg, m) }()
	time.Sleep(500 * time.Millisecond)
	pause(2500 * time.Millisecond) // until 3 s, seen when the first pause ends
	time.Sleep(2 * time.Second)
	if msgs, err := w.queue.Claim(bg, "sms", 1); err != nil || len(msgs) != 0 {
		t.Errorf("another worker took the message from a live one: %v %v", msgs, err)
	}
	<-done
	if s := stateOf(t, pool, m.ID); s.Status != "sent" || s.Ambiguous || provider.Stats().Requests != 1 {
		t.Errorf("%+v, %+v", s, provider.Stats())
	}
}

func TestRenewNeedsTheLease(t *testing.T) {
	pool := dbtest.New(t)
	w := NewWorker(pool, "http://unused")
	approved(t, pool, 1, "sms")
	first := claimOne(t, w, "sms")
	if _, err := pool.Exec(bg, `UPDATE messages SET due_at = clock_timestamp()`); err != nil {
		t.Fatal(err)
	}
	second := claimOne(t, w, "sms")
	if owned, err := w.queue.Renew(bg, first); owned || err != nil {
		t.Errorf("a lost lease was renewed: %v %v", owned, err)
	}
	if owned, err := w.queue.Renew(bg, second); !owned || err != nil {
		t.Errorf("the owner could not renew: %v %v", owned, err)
	}
}

// One bad header must not stop a channel for a day, and the cut must be visible.
func TestLongRetryAfterIsCut(t *testing.T) {
	old := slog.Default()
	t.Cleanup(func() { slog.SetDefault(old) })
	for name, c := range map[string]struct {
		code   int
		header string
		want   time.Duration
		cut    bool
	}{
		"429, below the limit":     {429, "3500", 3500 * time.Second, false},
		"429, seconds":             {429, "86400", time.Hour, true},
		"429, date":                {429, time.Now().Add(6 * time.Hour).UTC().Format(http.TimeFormat), time.Hour, true},
		"429, not even an integer": {429, "99999999999999999999", time.Hour, true},
		"503, seconds":             {503, "86400", time.Hour, true},
	} {
		t.Run(name, func(t *testing.T) {
			var out syncBuffer
			logging.Setup(&out, "worker", "info")
			pool := dbtest.New(t)
			w := NewWorker(pool, serve(t, http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
				rw.Header().Set("Retry-After", c.header)
				rw.WriteHeader(c.code)
			})))
			approved(t, pool, 1, "sms")
			m := claimOne(t, w, "sms")
			w.handle(bg, m)
			near := func(d time.Duration) bool { return d > c.want-10*time.Second && d <= c.want }
			if s := stateOf(t, pool, m.ID); s.Status != "queued" || !near(s.DueIn) {
				t.Errorf("%+v, want a retry in %v", s, c.want)
			}
			slot, err := w.limiter.Reserve(bg, "sms")
			if err != nil || near(time.Until(slot.Due)) != (c.code == 429) {
				t.Errorf("channel paused for %v, %v", time.Until(slot.Due), err)
			}
			if cut := strings.Contains(out.String(), "Retry-After is above the limit"); cut != c.cut {
				t.Errorf("cut logged: %v, want %v\n%s", cut, c.cut, out.String())
			}
		})
	}
}

func TestGivingUp(t *testing.T) {
	status := func(code, lookup int) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				code = lookup
			}
			w.WriteHeader(code)
			fmt.Fprint(w, `{"id":"p1"}`)
		})
	}
	for name, c := range map[string]struct {
		h        http.Handler
		attempts int // already used
		want     string
	}{
		"first 500 is retried":              {status(500, 404), 0, "queued"},
		"last 500, provider never got it":   {status(500, 404), maxAttempts - 1, "failed"},
		"last 500, provider did accept it":  {status(500, 200), maxAttempts - 1, "sent"},
		"last 500, provider cannot tell":    {status(500, 503), maxAttempts - 1, "unknown"},
		"400 is final on the first attempt": {status(400, 404), 0, "failed"},
	} {
		t.Run(name, func(t *testing.T) {
			pool := dbtest.New(t)
			w := NewWorker(pool, serve(t, c.h))
			approved(t, pool, 1, "sms")
			m := claimOne(t, w, "sms")
			m.Attempts = c.attempts
			w.handle(bg, m)
			if s := stateOf(t, pool, m.ID); s.Status != c.want || s.Attempts != c.attempts+1 {
				t.Errorf("got %+v, want %s", s, c.want)
			}
		})
	}
}

// A lookup that hangs must not use up the time for storing the result.
// Otherwise the lease runs out and the message is sent again, without end.
func TestSlowLookupDoesNotLoseTheResult(t *testing.T) {
	if afterRenewal >= leaseTime {
		t.Fatalf("a worker may need %v after its last renewal, the lease is %v", afterRenewal, leaseTime)
	}
	pool := dbtest.New(t)
	w := NewWorker(pool, serve(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			<-r.Context().Done() // no answer until the client gives up
			return
		}
		rw.WriteHeader(500)
	})))
	approved(t, pool, 1, "sms")
	m := claimOne(t, w, "sms")
	m.Attempts = maxAttempts - 1
	w.handle(bg, m)
	if s := stateOf(t, pool, m.ID); s.Status != "unknown" || s.Attempts != maxAttempts {
		t.Errorf("got %+v, want unknown after %d attempts", s, maxAttempts)
	}
}

// A worker that lost its lease must notice, and not count what it did not store.
func TestLostLeaseIsNoticed(t *testing.T) {
	old := slog.Default()
	t.Cleanup(func() { slog.SetDefault(old) })
	for name, code := range map[string]int{"sent": 202, "failed": 400, "retried": 500} {
		t.Run(name, func(t *testing.T) {
			var out syncBuffer
			logging.Setup(&out, "worker", "info")
			pool := dbtest.New(t)
			var takeOver func()
			w := NewWorker(pool, serve(t, http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
				takeOver() // while the request is in flight
				rw.WriteHeader(code)
				fmt.Fprint(rw, `{"id":"p1"}`)
			})))
			approved(t, pool, 1, "sms")
			stale := claimOne(t, w, "sms")
			var owner Message
			takeOver = func() {
				if _, err := pool.Exec(bg, `UPDATE messages SET due_at = clock_timestamp()`); err != nil {
					t.Error(err)
				}
				msgs, err := w.queue.Claim(bg, "sms", 1)
				if err != nil || len(msgs) != 1 {
					t.Error(msgs, err)
					return
				}
				owner = msgs[0]
			}
			w.handle(bg, stale)
			if n := w.tally.counts["sms"]; len(n) != 0 {
				t.Errorf("the stale worker counted %v", n)
			}
			if s := stateOf(t, pool, stale.ID); s.Status != "sending" || s.Attempts != 0 {
				t.Errorf("the stale worker changed the message: %+v", s)
			}
			if log := out.String(); !strings.Contains(log, "lost the message to another worker") || !strings.Contains(log, "message="+stale.ID.String()) ||
				strings.Contains(log, "gave up") || strings.Contains(log, "will retry") {
				t.Errorf("log: %s", log)
			}
			if err := w.queue.Settle(bg, owner, "sent", "p1", ""); err != nil {
				t.Errorf("the owner cannot store its result: %v", err)
			}
		})
	}
}

// Go's HTTP client would otherwise resend these requests on its own.
func TestBrokenConnectionIsOneRequest(t *testing.T) {
	var posts atomic.Int32
	var breakNow atomic.Bool
	p := NewProvider(serve(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		posts.Add(1)
		if breakNow.Load() {
			c, _, _ := http.NewResponseController(w).Hijack()
			c.Close()
			return
		}
		fmt.Fprint(w, `{"id":"p1"}`)
	})))
	m := Message{ID: uuid.New(), Channel: "sms", Recipient: "x", Body: "y"}
	if r := p.Send(bg, m); r.outcome != outcomeSent { // leaves a reusable connection behind
		t.Fatal(r)
	}
	breakNow.Store(true)
	if r := p.Send(bg, m); r.outcome != outcomeNoAnswer {
		t.Errorf("got %+v", r)
	}
	if n := posts.Load(); n != 2 {
		t.Errorf("%d requests for 2 sends", n)
	}
}

// Several workers see the same campaign fall due, and start and send it once.
func TestScheduledCampaignIsSentOnceByManyWorkers(t *testing.T) {
	pool := dbtest.New(t)
	provider := mockprovider.New(mockprovider.Faults{})
	url := serve(t, provider.Handler())
	s, id := drafted(t, pool, 30, "sms", "email")
	at := time.Now().Add(1500 * time.Millisecond)
	if err := s.Schedule(bg, id, 1, seen(t, s, id), at); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(bg, 20*time.Second)
	defer stop()
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() { NewWorker(pool, url).Run(ctx) })
	}
	var status contract.CampaignStatus
	for status != campaign.Completed && sleep(ctx, 100*time.Millisecond) {
		p, err := s.Progress(bg, id)
		if err != nil {
			t.Fatal(err)
		}
		if status = p.Status; status != campaign.Scheduled && time.Now().Before(at) {
			t.Fatal("started too early")
		}
	}
	stop()
	wg.Wait()
	if st := provider.Stats(); status != campaign.Completed || st.Accepted != 60 || st.Duplicates != 0 {
		t.Fatalf("%s, %+v", status, st)
	}
}
