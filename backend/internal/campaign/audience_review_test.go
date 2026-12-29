package campaign

import (
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db/dbtest"
)

// The screen showed one person; by the time of the approval there are 51.
func TestApproveDoesNotSilentlyReachManyMore(t *testing.T) {
	pool := dbtest.New(t)
	dbtest.User(t, pool, "Ali", "Izmir", true, true)
	s, id := draft(t, pool, `{"type":"everyone"}`, content.Draft{SMSBody: "Hi"}, "sms")
	shown := seen(s, id)
	for range 50 {
		dbtest.User(t, pool, "Veli", "Izmir", true, true)
	}
	err := s.Approve(ctx, id, 1, shown)
	if n := count(t, pool, `SELECT count(*) FROM messages`); err == nil || n != 0 {
		t.Fatalf("queued %d messages, error %v", n, err)
	}
}
