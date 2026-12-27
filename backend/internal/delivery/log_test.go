package delivery

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/campaign"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/logging"
	"campaign-composer/internal/mockprovider"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// The log tells the story of a delivery without revealing who got what.
func TestLogShowsDeliveryWithoutPersonalData(t *testing.T) {
	old := slog.Default()
	t.Cleanup(func() { slog.SetDefault(old) })
	var out syncBuffer
	logging.Setup(&out, "worker", "debug")

	pool := dbtest.New(t)
	url := serve(t, mockprovider.New(mockprovider.Faults{}).Handler())
	s, id := approved(t, pool, 3, "sms", "email")
	ctx, stop := context.WithTimeout(bg, 20*time.Second)
	defer stop()
	done := make(chan struct{})
	go func() { NewWorker(pool, url).Run(ctx); close(done) }()
	for sleep(ctx, 100*time.Millisecond) {
		if p, err := s.Progress(bg, id); err != nil || p.Status == campaign.Completed {
			break
		}
	}
	stop()
	<-done

	log := out.String()
	for _, want := range []string{
		`msg="campaign approved, messages queued" service=worker`, "sms=3 email=3", "msg=claimed", `msg="provider answered"`,
		`msg="worker progress"`, `msg="campaign completed"`, "messages=6 sent=6 skipped=0 failed=0 unknown=0", "campaign=" + id.String(),
	} {
		if !strings.Contains(log, want) {
			t.Errorf("the log lacks %q", want)
		}
	}
	rows, err := pool.Query(bg, `SELECT DISTINCT unnest(ARRAY[recipient, body]) FROM messages`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var private string
		if err := rows.Scan(&private); err != nil {
			t.Fatal(err)
		}
		if private != "" && strings.Contains(log, private) {
			t.Errorf("the log contains %q", private)
		}
	}
	if t.Failed() {
		t.Log(log)
	}
}
