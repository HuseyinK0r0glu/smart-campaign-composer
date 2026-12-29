package campaign

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const everyoneRule = `{"type":"everyone"}`

// scheduled approves a draft for tomorrow.
func scheduled(t *testing.T, pool *pgxpool.Pool, conds string, d content.Draft, channels ...string) (Store, uuid.UUID) {
	t.Helper()
	s, id := draft(t, pool, conds, d, channels...)
	if err := s.Schedule(ctx, id, 1, seen(s, id), time.Now().Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	return s, id
}

// due moves the sending time of every scheduled campaign into the past.
func due(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(ctx, `UPDATE campaigns SET scheduled_at = now() - interval '1 second' WHERE status = 'scheduled'`); err != nil {
		t.Fatal(err)
	}
}

func startDue(t *testing.T, s Store) {
	t.Helper()
	if err := s.StartDue(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestScheduleQueuesNothingYet(t *testing.T) {
	pool := dbtest.New(t)
	dbtest.User(t, pool, "Ali", "Izmir", true, true)
	s, id := draft(t, pool, everyoneRule, valid, "sms")

	for name, c := range map[string]struct {
		at   time.Time
		want error
	}{
		"past":     {time.Now().Add(-time.Minute), ErrPast},
		"too far":  {time.Now().AddDate(1, 0, 2), ErrFar},
		"year one": {time.Time{}, ErrPast},
	} {
		if err := s.Schedule(ctx, id, 1, seen(s, id), c.at); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	at := time.Now().Add(time.Hour).In(time.FixedZone("", 3*3600))
	for range 2 { // a double click
		if err := s.Schedule(ctx, id, 1, seen(s, id), at); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Schedule(ctx, id, 1, seen(s, id), at.Add(time.Hour)); !errors.Is(err, ErrState) {
		t.Errorf("another time is not the same approval: %v", err)
	}
	if err := s.Approve(ctx, id, 1, seen(s, id)); !errors.Is(err, ErrState) {
		t.Errorf("sending now is not the same approval: %v", err)
	}
	if _, err := s.Edit(ctx, id, 1, []string{"sms"}, english(valid)); !errors.Is(err, ErrState) {
		t.Errorf("the content is frozen: %v", err)
	}
	startDue(t, s) // not yet
	c, err := s.Get(ctx, id)
	if err != nil || c.Status != Scheduled || !sameTime(c.ScheduledAt, new(at.Truncate(time.Microsecond))) {
		t.Fatalf("%+v %v", c, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM messages`); n != 0 {
		t.Fatalf("%d messages before the time", n)
	}
}

// The audience is the one of the sending time, not of the approval.
func TestScheduledAudienceIsComputedAtTheStart(t *testing.T) {
	pool := dbtest.New(t)
	bought := dbtest.User(t, pool, "Bought", "Izmir", true, false)
	withdrew := dbtest.User(t, pool, "Withdrew", "Izmir", true, false)
	stays := dbtest.User(t, pool, "Stays", "Izmir", true, false)
	s, id := scheduled(t, pool, `{"type":"event","event":"purchase","performed":false,"within_days":30,"category":null,"min_count":1}`, valid, "sms")

	if _, err := pool.Exec(ctx, `INSERT INTO events (user_id, type, category, occurred_at) VALUES ($1, 'purchase', 'books', now())`, bought); err != nil {
		t.Fatal(err)
	}
	if err := s.SetConsent(ctx, withdrew, "sms", false); err != nil {
		t.Fatal(err)
	}
	joined := dbtest.User(t, pool, "Joined", "Izmir", true, false)
	due(t, pool)
	startDue(t, s)
	if n := count(t, pool, `SELECT count(*) FROM messages WHERE user_id IN ($1, $2)`, stays, joined); n != 2 {
		t.Errorf("%d of the 2 people who qualify now", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM messages`); n != 2 {
		t.Errorf("%d messages in total", n)
	}
	if c, _ := s.Get(ctx, id); c.Status != Sending || c.ScheduledAt == nil {
		t.Errorf("%+v", c)
	}
}

func TestManyWorkersStartOnce(t *testing.T) {
	pool := dbtest.New(t)
	for range 20 {
		dbtest.User(t, pool, "Ali", "Izmir", true, true)
	}
	s, _ := scheduled(t, pool, everyoneRule, valid, "sms", "email")
	scheduled(t, pool, everyoneRule, valid, "sms")
	due(t, pool)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { startDue(t, s) })
	}
	wg.Wait()
	startDue(t, s) // whatever was skipped because of a lock
	if n := count(t, pool, `SELECT count(*) FROM messages`); n != 60 {
		t.Fatalf("want 60 messages, got %d", n)
	}
}

// Whoever takes the lock first wins, and the other one is told.
func TestCancelAndStartHaveOneWinner(t *testing.T) {
	pool := dbtest.New(t)
	for range 5 {
		dbtest.User(t, pool, "Ali", "Izmir", true, false)
	}
	cancelled, started := 0, 0
	for i := range 60 {
		s, id := scheduled(t, pool, everyoneRule, valid, "sms")
		due(t, pool)
		var cancelErr error
		var wg sync.WaitGroup
		for range 2 {
			wg.Go(func() { startDue(t, s) })
		}
		wg.Go(func() {
			time.Sleep(time.Duration(i%12) * 250 * time.Microsecond)
			cancelErr = s.Cancel(ctx, id, 1)
		})
		wg.Wait()
		c, err := s.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		n := count(t, pool, `SELECT count(*) FROM messages WHERE campaign_id = $1`, id)
		switch {
		case cancelErr == nil && c.Status == Draft && n == 0:
			cancelled++
		case errors.Is(cancelErr, ErrStarted) && c.Status == Sending && n == 5:
			started++
		default:
			t.Fatalf("cancel said %v, status %s, %d messages", cancelErr, c.Status, n)
		}
	}
	t.Logf("%d cancelled, %d started", cancelled, started)
}

func TestCancel(t *testing.T) {
	pool := dbtest.New(t)
	dbtest.User(t, pool, "Ali", "Izmir", true, true)
	s, id := scheduled(t, pool, everyoneRule, valid, "sms")
	if err := s.Cancel(ctx, id, 2); !errors.Is(err, ErrVersion) {
		t.Errorf("wrong version: %v", err)
	}
	for range 2 { // a double click
		if err := s.Cancel(ctx, id, 1); err != nil {
			t.Fatal(err)
		}
	}
	c, _ := s.Get(ctx, id)
	if c.Status != Draft || c.Version != 2 || c.ScheduledAt != nil || c.ApprovedAt != nil {
		t.Fatalf("%+v", c)
	}
	if err := s.Schedule(ctx, id, 1, seen(s, id), time.Now().Add(time.Hour)); !errors.Is(err, ErrVersion) {
		t.Errorf("a late repeat of the first approval must not schedule it again: %v", err)
	}
	if err := s.Approve(ctx, id, 2, seen(s, id)); err != nil {
		t.Errorf("the draft can be approved again: %v", err)
	}
	if err := s.Cancel(ctx, id, 2); !errors.Is(err, ErrStarted) {
		t.Errorf("too late: %v", err)
	}
	s, id = draft(t, pool, everyoneRule, valid, "sms")
	if err := s.Cancel(ctx, id, 1); !errors.Is(err, ErrState) {
		t.Errorf("a draft has nothing to cancel: %v", err)
	}
}

// If the campaign cannot be sent as approved, nobody gets anything and the
// marketer gets it back with the reason.
func TestScheduledCampaignThatCannotStart(t *testing.T) {
	pool := dbtest.New(t)
	ali := dbtest.User(t, pool, "Ali", "Izmir", true, false)
	fits := content.Draft{SMSBody: "{{first_name}}" + strings.Repeat("a", 157)}
	s, long := scheduled(t, pool, everyoneRule, fits, "sms")
	_, empty := scheduled(t, pool, `{"type":"city","op":"in","values":["Izmir"]}`, valid, "sms")
	_, broken := scheduled(t, pool, everyoneRule, valid, "sms")
	_, fine := scheduled(t, pool, everyoneRule, valid, "sms")

	dbtest.User(t, pool, "Abdurrahman", "Ankara", true, false) // does not fit into the first one
	if err := s.SetConsent(ctx, ali, "sms", false); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE campaigns SET analysis = jsonb_set(analysis, '{rule,any_of}', '[]') WHERE id = $1`, broken); err != nil {
		t.Fatal(err)
	}
	due(t, pool)
	if err := s.StartDue(ctx); err == nil || !strings.Contains(err.Error(), broken.String()) {
		t.Errorf("the broken campaign must be reported: %v", err)
	}
	for id, want := range map[uuid.UUID]string{long: "content", empty: "nobody"} {
		c, err := s.Get(ctx, id)
		if err != nil || c.Status != Draft || c.StartProblem == nil || string(*c.StartProblem) != want || c.Version != 2 {
			t.Errorf("want %s: %+v %v", want, c, err)
		}
	}
	if c, _ := s.Get(ctx, fine); c.Status != Sending {
		t.Error("a broken campaign must not hold up the others")
	}
	if n := count(t, pool, `SELECT count(*) FROM messages`); n != 1 {
		t.Errorf("%d messages", n)
	}
}

// A worker that dies while starting leaves nothing behind, and the next one starts it.
func TestCrashWhileStarting(t *testing.T) {
	pool := dbtest.New(t)
	dbtest.User(t, pool, "Ali", "Izmir", true, false)
	s, id := scheduled(t, pool, everyoneRule, valid, "sms")
	due(t, pool)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, err := get(ctx, tx, id, "FOR UPDATE")
	if err != nil {
		t.Fatal(err)
	}
	recipients, err := prepare(ctx, tx, c)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queue(ctx, tx, c, recipients); err != nil {
		t.Fatal(err)
	}
	startDue(t, s) // another worker meanwhile: skips it and does not wait
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM messages`); n != 0 {
		t.Fatalf("%d messages left behind", n)
	}
	startDue(t, s)
	if n := count(t, pool, `SELECT count(*) FROM messages`); n != 1 {
		t.Fatalf("%d messages after the restart", n)
	}
}

func TestMigrationKeepsStartTimes(t *testing.T) {
	pool := dbtest.NewAt(t, "003")
	if _, err := pool.Exec(ctx, `INSERT INTO campaigns (id, brief, status, llm, approved_at) VALUES (gen_random_uuid(), 'b', 'sending', 'mock', '2026-01-01')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM campaigns WHERE started_at = '2026-01-01' AND scheduled_at IS NULL`); n != 1 {
		t.Error("a campaign that is being sent lost its start time")
	}
}
