package delivery

import (
	"log/slog"
	"sync"
	"time"
)

const reportInterval = 5 * time.Second

// tally counts what this worker did since its last report. Thousands of messages
// become one log line per channel every few seconds; debug shows each of them.
type tally struct {
	mu     sync.Mutex
	counts map[string]map[string]int // channel -> event -> count
	pauses map[string]time.Time      // channel -> end of the pause already logged
}

func (t *tally) add(channel, event string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.counts == nil {
		t.counts = map[string]map[string]int{}
	}
	if t.counts[channel] == nil {
		t.counts[channel] = map[string]int{}
	}
	t.counts[channel][event]++
}

// newPause reports whether the channel was not already paused. All requests in
// flight get the same 429, which is one event and not thirty.
func (t *tally) newPause(channel string, d time.Duration) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	fresh := now.After(t.pauses[channel])
	if t.pauses == nil {
		t.pauses = map[string]time.Time{}
	}
	if end := now.Add(d); end.After(t.pauses[channel]) {
		t.pauses[channel] = end
	}
	return fresh
}

// report logs and resets the counts. A worker with nothing to do stays silent.
func (t *tally) report() {
	t.mu.Lock()
	counts := t.counts
	t.counts = nil
	t.mu.Unlock()
	for channel, c := range counts {
		slog.Info("worker progress", "channel", channel, "sent", c["sent"], "retried", c["retried"], "throttled", c["throttled"],
			"skipped", c["skipped"], "failed", c["failed"], "unknown", c["unknown"], "over", reportInterval)
	}
}
