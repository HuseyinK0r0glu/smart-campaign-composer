// Package mockprovider imitates an SMS/e-mail provider, including the ways a
// real one misbehaves. Nothing is delivered to anyone.
package mockprovider

import (
	"encoding/json"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Faults configures how often things go wrong. Rates are probabilities (0..1).
type Faults struct {
	Error     float64       // HTTP 500 without accepting
	Drop      float64       // message accepted, connection closed without an answer
	Slow      float64       // answer delayed by SlowDelay
	SlowDelay time.Duration // longer than the client's timeout, it equals an unanswered accept
	Throttle  float64       // chance that a request starts a period of 429 answers
	Latency   time.Duration // typical response time
}

// DefaultFaults is what `docker compose up` runs with.
var DefaultFaults = Faults{Error: 0.03, Drop: 0.01, Slow: 0.01, SlowDelay: 2 * time.Second, Throttle: 0.002, Latency: 60 * time.Millisecond}

const rateLimit = 100 // requests per second and channel

// Stats is what the provider observed; tests use it as independent evidence.
type Stats struct {
	Requests   int            `json:"requests"`
	Accepted   int            `json:"accepted"`   // distinct messages accepted
	Replayed   int            `json:"replayed"`   // repeated idempotency keys, answered but not delivered again
	Duplicates int            `json:"duplicates"` // same recipient and text accepted twice within a campaign
	PeakRate   map[string]int `json:"peak_rate"`  // most requests seen in any one second, by channel
	TooEarly   int            `json:"too_early"`  // requests that ignored a Retry-After given to the same message
}

type Provider struct {
	faults Faults

	mu        sync.Mutex
	accepted  map[string]string    // idempotency key -> provider id
	delivered map[string]bool      // channel, recipient, campaign and text
	notBefore map[string]time.Time // idempotency key -> when a retry is allowed
	recent    map[string][]time.Time
	throttled map[string]time.Time // channel -> end of the 429 period
	stats     Stats
}

func New(f Faults) *Provider {
	return &Provider{
		faults: f, accepted: map[string]string{}, delivered: map[string]bool{}, notBefore: map[string]time.Time{},
		recent: map[string][]time.Time{}, throttled: map[string]time.Time{}, stats: Stats{PeakRate: map[string]int{}},
	}
}

func (p *Provider) Stats() Stats {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.stats
	s.PeakRate = map[string]int{}
	for k, v := range p.stats.PeakRate {
		s.PeakRate[k] = v
	}
	return s
}

func (p *Provider) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/{channel}/messages", p.send)
	mux.HandleFunc("GET /v1/messages/{key}", p.lookup)
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, _ *http.Request) { reply(w, 200, p.Stats()) })
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { reply(w, 200, map[string]string{"status": "ok"}) })
	return mux
}

func (p *Provider) send(w http.ResponseWriter, r *http.Request) {
	channel, key := r.PathValue("channel"), r.Header.Get("Idempotency-Key")
	var msg struct{ Campaign, To, Subject, Body string }
	if channel != "sms" && channel != "email" || key == "" ||
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&msg) != nil || msg.To == "" || msg.Body == "" {
		reply(w, 400, map[string]string{"error": "channel, Idempotency-Key, to and body are required"})
		return
	}
	log := slog.With("channel", channel, "message", key)
	if wait, ok := p.admit(channel, key); !ok {
		log.Debug("answered 429", "wait", wait.Round(time.Millisecond))
		p.tooMany(w, wait)
		return
	}
	time.Sleep(p.faults.Latency/2 + rand.N(p.faults.Latency+1))
	if hit(p.faults.Error) {
		log.Debug("simulated fault: 500, not accepted")
		reply(w, 500, map[string]string{"error": "internal error"})
		return
	}
	id := p.accept(channel, key, msg.To, msg.Campaign+"\n"+msg.Subject+"\n"+msg.Body)
	if hit(p.faults.Slow) {
		log.Debug("simulated fault: accepted, slow answer", "delay", p.faults.SlowDelay)
		time.Sleep(p.faults.SlowDelay)
	}
	if hit(p.faults.Drop) {
		log.Debug("simulated fault: accepted, connection dropped")
		if conn, _, err := http.NewResponseController(w).Hijack(); err == nil {
			conn.Close()
			return
		}
	}
	log.Debug("accepted", "id", id)
	reply(w, 202, map[string]string{"id": id})
}

// admit applies the rate limit and the random 429 periods.
func (p *Provider) admit(channel, key string) (time.Duration, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	p.stats.Requests++
	if now.Before(p.notBefore[key]) {
		p.stats.TooEarly++
	}
	window := append(p.recent[channel], now)
	for now.Sub(window[0]) >= time.Second {
		window = window[1:]
	}
	p.recent[channel] = window
	p.stats.PeakRate[channel] = max(p.stats.PeakRate[channel], len(window))

	if hit(p.faults.Throttle) && now.After(p.throttled[channel]) {
		p.throttled[channel] = now.Add(time.Duration(1+rand.IntN(2)) * time.Second)
		slog.Info("simulated fault: answering 429 for a while", "channel", channel, "for", p.throttled[channel].Sub(now))
	}
	wait := p.throttled[channel].Sub(now)
	if len(window) > rateLimit {
		wait = max(wait, time.Second)
	}
	if wait > 0 {
		p.notBefore[key] = now.Add(wait)
		return wait, false
	}
	return 0, true
}

// tooMany answers 429. Retry-After alternates between its two legal formats and
// is rounded up, since both have a resolution of one second.
func (p *Provider) tooMany(w http.ResponseWriter, wait time.Duration) {
	now := time.Now()
	if rand.IntN(2) == 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int((wait+time.Second-1)/time.Second)))
	} else {
		w.Header().Set("Date", now.UTC().Format(http.TimeFormat))
		w.Header().Set("Retry-After", now.Add(wait+time.Second-1).UTC().Format(http.TimeFormat))
	}
	reply(w, 429, map[string]string{"error": "too many requests"})
}

func (p *Provider) accept(channel, key, to, text string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if id, ok := p.accepted[key]; ok {
		p.stats.Replayed++
		return id
	}
	id := "prov_" + uuid.NewString()
	p.accepted[key] = id
	p.stats.Accepted++
	fingerprint := channel + "\x00" + to + "\x00" + text
	if p.delivered[fingerprint] {
		p.stats.Duplicates++
	}
	p.delivered[fingerprint] = true
	return id
}

func (p *Provider) lookup(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	id, ok := p.accepted[r.PathValue("key")]
	p.mu.Unlock()
	if !ok {
		reply(w, 404, map[string]string{"error": "not found"})
		return
	}
	reply(w, 200, map[string]string{"id": id})
}

func hit(p float64) bool { return rand.Float64() < p }

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
