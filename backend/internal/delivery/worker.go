// Package delivery starts scheduled campaigns and sends queued messages: a Postgres-backed queue, a rate limiter
// shared by all workers, the provider client and the retry policy.
//
// Guarantee: a message is requested at least once and, because every attempt
// carries the same idempotency key, delivered at most once.
package delivery

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"math/rand/v2"
	"sync"
	"time"

	"campaign-composer/internal/campaign"
	"campaign-composer/internal/content"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

const (
	concurrency   = 32 // messages in flight per channel and worker
	pollInterval  = 200 * time.Millisecond
	maxAttempts   = 5
	maxThrottles  = 50
	maxCrashes    = 5                // workers that may stop during a request for the same message
	maxSlotWait   = 10 * time.Second // hand the message back rather than hold it longer
	startInterval = time.Second      // how late a scheduled campaign can start
	settleTime    = 5 * time.Second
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
	tally    tally
}

func NewWorker(pool *pgxpool.Pool, providerURL string) *Worker {
	return &Worker{queue: Queue{pool}, limiter: Limiter{pool}, provider: NewProvider(providerURL)}
}

// Run blocks until ctx is cancelled and all requests in flight are settled.
func (w *Worker) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, ch := range content.Channels {
		wg.Go(func() { w.runChannel(ctx, ch) })
	}
	wg.Go(func() {
		campaigns := campaign.Store{DB: w.queue.DB}
		for sleep(ctx, startInterval) {
			if err := campaigns.StartDue(ctx); err != nil && ctx.Err() == nil {
				slog.Error("start scheduled campaigns", "err", err)
			}
		}
	})
	wg.Go(func() {
		for sleep(ctx, time.Second) {
			done, err := w.queue.CompleteCampaigns(ctx)
			if err != nil && ctx.Err() == nil {
				slog.Error("complete campaigns", "err", err)
			}
			for _, c := range done {
				slog.Info("campaign completed", "campaign", c.ID, "messages", c.Messages, "sent", c.Sent, "skipped", c.Skipped,
					"failed", c.Failed, "unknown", c.Unknown, "seconds", math.Round(c.Seconds*10)/10)
			}
		}
	})
	wg.Go(func() {
		for sleep(ctx, reportInterval) {
			w.tally.report()
		}
	})
	wg.Wait()
	w.tally.report()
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
		if len(msgs) > 0 {
			slog.Debug("claimed", "channel", channel, "messages", len(msgs))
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
	log := slog.With("campaign", m.Campaign, "message", m.ID, "channel", m.Channel)
	if m.TakenOver {
		log.Warn("took over a message whose worker stopped; it may have been sent, so the same key is used again")
	}
	// State changes must survive shutdown, so they do not use ctx directly.
	save := func(f func(context.Context) error) {
		c, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTime)
		defer cancel()
		switch err := f(c); {
		case errors.Is(err, errLeaseLost):
			log.Warn("lost the message to another worker, its state was left alone")
		case err != nil:
			log.Error("save message state", "err", err)
		}
	}
	giveBack := func(d time.Duration) {
		save(func(c context.Context) error { return w.queue.Requeue(c, m, d, "") })
	}

	if m.Crashes >= maxCrashes {
		// The message itself may be what stops the workers. It may also have been
		// delivered, so the provider is asked before giving up.
		m.Ambiguous = true
		m.Attempts += m.Crashes
		save(func(c context.Context) error { return w.settleUnsent(c, m, "failed", "interrupted") })
		return
	}

	for {
		slot, err := w.limiter.Reserve(ctx, m.Channel)
		if err != nil {
			if ctx.Err() == nil {
				log.Error("reserve a rate slot; the message goes back to the queue", "err", err)
			}
			giveBack(time.Second)
			return
		}
		if wait := time.Until(slot.Due); wait > maxSlotWait {
			log.Debug("no slot soon, handed back", "wait", wait.Round(time.Millisecond))
			giveBack(wait)
			return
		}
		if !sleep(ctx, time.Until(slot.Due)) {
			giveBack(0) // shutting down
			return
		}
		attempt, v, err := w.queue.Begin(ctx, m)
		if err != nil {
			if ctx.Err() == nil {
				log.Error("check before sending; the message goes back to the queue", "err", err)
			}
			giveBack(time.Second)
			return
		}
		switch v {
		case lost:
			log.Warn("lost the message to another worker, not sending")
			return
		case paused:
			// Begin did not renew the lease, and several pauses in a row can outlast it.
			owned, err := w.queue.Renew(ctx, m)
			if err != nil {
				if ctx.Err() == nil {
					log.Error("renew the lease; the message goes back to the queue", "err", err)
				}
				giveBack(time.Second)
				return
			}
			if !owned {
				log.Warn("lost the message to another worker, not sending")
				return
			}
			log.Debug("channel was paused meanwhile, waiting for a new slot")
			continue
		case noConsent:
			log.Info("consent withdrawn after approval, not sending")
			save(func(c context.Context) error { return w.settleUnsent(c, m, "skipped", "consent_withdrawn") })
			return
		}
		if slot.Expired() {
			slotsMissed.WithLabelValues(m.Channel).Inc()
			log.Debug("rate slot came too late, taking a new one")
			save(func(c context.Context) error { return w.queue.Cancel(c, attempt) })
			continue
		}
		start := time.Now()
		res := w.provider.Send(context.WithoutCancel(ctx), m)
		took := time.Since(start)
		providerSeconds.WithLabelValues(m.Channel).Observe(took.Seconds())
		log.Debug("provider answered", "outcome", res.outcome, "detail", res.detail, "request", m.Attempts+m.Throttles+1, "took", took.Round(time.Millisecond))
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
		return w.settle(ctx, m, "sent", res.providerID, "")

	case outcomeThrottled:
		// Not this message's fault, so it does not use up its retry budget. The
		// whole channel waits: the next message would get the same answer.
		m.Throttles++
		delay := res.retryAfter
		if !res.hasRetry {
			delay = backoff(m.Throttles)
		}
		w.tally.add(m.Channel, "throttled")
		if w.tally.newPause(m.Channel, delay) {
			slog.Warn("provider answered 429, pausing the channel for all workers", "channel", m.Channel, "wait", delay.Round(time.Millisecond), "retry_after", res.hasRetry)
			warnIfCut(m, res)
		}
		if err := w.limiter.Pause(ctx, m.Channel, delay); err != nil {
			slog.Error("pause channel", "channel", m.Channel, "err", err)
		}
		if m.Throttles >= maxThrottles {
			return w.settleUnsent(ctx, m, "failed", "busy")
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
		delay := max(backoff(m.Attempts), res.retryAfter)
		if err := w.queue.Requeue(ctx, m, delay, res.detail); err != nil {
			return err
		}
		w.tally.add(m.Channel, "retried")
		level := slog.LevelDebug // the occasional error is normal and is in the progress line
		if m.Attempts > 1 {
			level = slog.LevelInfo
		}
		slog.Log(ctx, level, "send failed, will retry", "campaign", m.Campaign, "message", m.ID, "channel", m.Channel,
			"reason", res.detail, "attempt", m.Attempts, "of", maxAttempts, "wait", delay.Round(time.Millisecond))
		warnIfCut(m, res)
		return nil
	}
}

func warnIfCut(m Message, res result) {
	if res.asked > maxRetryAfter {
		slog.Warn("Retry-After is above the limit, waiting less than the provider asked", "channel", m.Channel, "message", m.ID,
			"asked", res.asked, "wait", maxRetryAfter)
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
			return w.settle(ctx, m, "unknown", "", reason+" unconfirmed")
		}
		if found {
			return w.settle(ctx, m, "sent", id, "")
		}
	}
	return w.settle(ctx, m, status, "", reason)
}

// settle stores and reports the final status of a message. The write has a time
// limit of its own: ctx may have been used up by a slow lookup, and a lost final
// status means that the message is sent again when its lease runs out.
func (w *Worker) settle(ctx context.Context, m Message, status, providerID, reason string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTime)
	defer cancel()
	if err := w.queue.Settle(ctx, m, status, providerID, reason); err != nil {
		return err // not stored, so not counted either
	}
	w.tally.add(m.Channel, status)
	if status == "failed" || status == "unknown" {
		slog.Warn("gave up on a message", "campaign", m.Campaign, "message", m.ID, "channel", m.Channel, "status", status, "reason", reason, "attempts", m.Attempts)
	}
	return nil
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
