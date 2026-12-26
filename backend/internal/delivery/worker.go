// Package delivery sends queued messages: a Postgres-backed queue, a rate limiter
// shared by all workers, the provider client and the retry policy.
//
// Guarantee: a message is requested at least once and, because every attempt
// carries the same idempotency key, delivered at most once.
package delivery

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"campaign-composer/internal/content"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

const (
	concurrency  = 32 // messages in flight per channel and worker
	pollInterval = 200 * time.Millisecond
	maxAttempts  = 5
	maxThrottles = 50
	maxSlotWait  = 10 * time.Second // hand the message back rather than hold it longer
	settleTime   = 5 * time.Second
)

var (
	attemptsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "campaign_send_attempts_total", Help: "Requests to the provider by outcome."}, []string{"channel", "outcome"})
	providerSeconds = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name: "campaign_provider_request_seconds", Help: "Provider response time.",
		Buckets: []float64{.01, .025, .05, .1, .25, .5, 1, 2.5, 5}}, []string{"channel"})
	slotsMissed = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "campaign_rate_slots_missed_total", Help: "Rate slots dropped because they were used too late."}, []string{"channel"})
)

// Worker sends messages until its context ends. Any number of workers may run.
type Worker struct {
	queue    Queue
	limiter  Limiter
	provider Provider
}

func NewWorker(pool *pgxpool.Pool, providerURL string) *Worker {
	return &Worker{Queue{pool}, Limiter{pool}, NewProvider(providerURL)}
}

// Run blocks until ctx is cancelled and all requests in flight are settled.
func (w *Worker) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, ch := range content.Channels {
		wg.Go(func() { w.runChannel(ctx, ch) })
	}
	wg.Go(func() {
		for sleep(ctx, time.Second) {
			if err := w.queue.CompleteCampaigns(ctx); err != nil && ctx.Err() == nil {
				slog.Error("complete campaigns", "err", err)
			}
		}
	})
	wg.Wait()
}

func (w *Worker) runChannel(ctx context.Context, channel string) {
	free := make(chan struct{}, concurrency)
	for range concurrency {
		free <- struct{}{}
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		// Wait for one free place, then claim as many messages as there are places.
		select {
		case <-ctx.Done():
			return
		case <-free:
		}
		n := 1
		for n < concurrency && len(free) > 0 {
			<-free
			n++
		}
		msgs, err := w.queue.Claim(ctx, channel, n)
		if err != nil && ctx.Err() == nil {
			slog.Error("claim", "channel", channel, "err", err)
		}
		for range n - len(msgs) {
			free <- struct{}{}
		}
		for _, m := range msgs {
			wg.Go(func() {
				defer func() { free <- struct{}{} }()
				w.handle(ctx, m)
			})
		}
		if len(msgs) == 0 && !sleep(ctx, pollInterval+rand.N(pollInterval/2)) {
			return
		}
	}
}

// handle takes a claimed message to its next state. Database errors are logged
// and otherwise ignored: the lease then runs out and the message is claimed again.
func (w *Worker) handle(ctx context.Context, m Message) {
	// State changes must survive shutdown, so they do not use ctx directly.
	save := func(f func(context.Context) error) {
		c, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTime)
		defer cancel()
		if err := f(c); err != nil {
			slog.Error("save message state", "message", m.ID, "err", err)
		}
	}
	giveBack := func(d time.Duration) {
		save(func(c context.Context) error { return w.queue.Requeue(c, m, d, "") })
	}

	for {
		slot, err := w.limiter.Reserve(ctx, m.Channel)
		if err != nil {
			giveBack(time.Second)
			return
		}
		if wait := time.Until(slot.Due); wait > maxSlotWait {
			giveBack(wait)
			return
		}
		if !sleep(ctx, time.Until(slot.Due)) {
			giveBack(0) // shutting down
			return
		}
		attempt, v, err := w.queue.Begin(ctx, m)
		if err != nil {
			giveBack(time.Second)
			return
		}
		switch v {
		case lost:
			return
		case paused:
			continue
		case noConsent:
			save(func(c context.Context) error { return w.settleUnsent(c, m, "skipped", "Consent withdrawn") })
			return
		}
		if slot.Expired() {
			slotsMissed.WithLabelValues(m.Channel).Inc()
			save(func(c context.Context) error { return w.queue.Cancel(c, attempt) })
			continue
		}
		start := time.Now()
		res := w.provider.Send(context.WithoutCancel(ctx), m)
		providerSeconds.WithLabelValues(m.Channel).Observe(time.Since(start).Seconds())
		attemptsTotal.WithLabelValues(m.Channel, res.outcome).Inc()
		save(func(c context.Context) error { return w.queue.Log(c, attempt, res.outcome, res.detail) })
		save(func(c context.Context) error { return w.apply(c, m, res) })
		return
	}
}

// apply is the retry policy.
func (w *Worker) apply(ctx context.Context, m Message, res result) error {
	switch res.outcome {
	case outcomeSent:
		m.Attempts++
		return w.queue.Settle(ctx, m, "sent", res.providerID, "")

	case outcomeThrottled:
		// Not this message's fault, so it does not use up its retry budget. The
		// whole channel waits: the next message would get the same answer.
		m.Throttles++
		delay := res.retryAfter
		if !res.hasRetry {
			delay = backoff(m.Throttles)
		}
		if err := w.limiter.Pause(ctx, m.Channel, delay); err != nil {
			slog.Error("pause channel", "channel", m.Channel, "err", err)
		}
		if m.Throttles >= maxThrottles {
			return w.settleUnsent(ctx, m, "failed", "The provider stayed busy")
		}
		return w.queue.Requeue(ctx, m, delay, res.detail)

	case outcomeRejected:
		m.Attempts++
		return w.settleUnsent(ctx, m, "failed", res.detail)

	default: // error or no answer: it may have been accepted, so only the same key may be retried
		m.Attempts++
		m.Ambiguous = true
		if m.Attempts >= maxAttempts {
			return w.settleUnsent(ctx, m, "failed", res.detail)
		}
		return w.queue.Requeue(ctx, m, max(backoff(m.Attempts), res.retryAfter), res.detail)
	}
}

// settleUnsent ends a message we are giving up on. If an earlier attempt had no
// definite answer the provider is asked first: reporting "failed" for a message
// that was delivered would invite a second send by hand. If that cannot be
// answered either, the honest status is "unknown".
func (w *Worker) settleUnsent(ctx context.Context, m Message, status, reason string) error {
	if m.Ambiguous {
		id, found, err := w.provider.Lookup(ctx, m)
		if err != nil {
			return w.queue.Settle(ctx, m, "unknown", "", reason+"; delivery could not be confirmed")
		}
		if found {
			return w.queue.Settle(ctx, m, "sent", id, "")
		}
	}
	return w.queue.Settle(ctx, m, status, "", reason)
}

// sleep waits for d and reports false if ctx ended first.
func sleep(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
