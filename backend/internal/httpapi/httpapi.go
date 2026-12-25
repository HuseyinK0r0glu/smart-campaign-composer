// Package httpapi exposes the application over HTTP. Long-running work is
// reported with server-sent events.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"campaign-composer/internal/campaign"
	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	composeBudget    = 3 * time.Minute // less than campaign.composeTimeout
	progressInterval = 500 * time.Millisecond
	keepAlive        = 15 * time.Second
)

var composeTotal = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "campaign_compose_total", Help: "Finished briefs by resulting campaign status."}, []string{"status"})

type API struct {
	Store    campaign.Store
	Composer composer.Composer
}

func (a API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/meta", a.meta)
	mux.HandleFunc("GET /api/campaigns", a.list)
	mux.HandleFunc("POST /api/campaigns", a.compose)
	mux.HandleFunc("GET /api/campaigns/{id}", a.show)
	mux.HandleFunc("PATCH /api/campaigns/{id}", a.edit)
	mux.HandleFunc("POST /api/campaigns/{id}/approve", a.approve)
	mux.HandleFunc("GET /api/campaigns/{id}/progress", a.progress)
	mux.HandleFunc("GET /api/campaigns/{id}/messages", a.messages)
	mux.HandleFunc("PUT /api/users/{id}/consent", a.consent)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { reply(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", a.ready)
	mux.Handle("GET /metrics", promhttp.Handler())
	return mux
}

// detail is a campaign with everything the review screen needs.
type detail struct {
	campaign.Campaign
	RuleText [][]string         `json:"rule_text"`
	Audience *campaign.Audience `json:"audience"`
	Issues   []content.Issue    `json:"issues"`
}

func (a API) detail(ctx context.Context, id uuid.UUID) (detail, error) {
	c, err := a.Store.Get(ctx, id)
	if err != nil {
		return detail{}, err
	}
	d := detail{Campaign: c, RuleText: [][]string{}, Issues: []content.Issue{}}
	if c.Analysis == nil || !c.Analysis.OK() {
		return d, nil
	}
	d.RuleText = c.Analysis.Rule.Describe()
	if c.Status == campaign.Draft {
		aud, err := a.Store.Audience(ctx, c.Analysis.Rule)
		if err != nil {
			return d, err
		}
		d.Audience = &aud
		d.Issues = c.Issues(aud.Longest)
	}
	return d, nil
}

func (a API) meta(w http.ResponseWriter, _ *http.Request) {
	name := a.Composer.LLM.Name()
	reply(w, 200, map[string]any{"llm": name, "mock": name == "mock"})
}

func (a API) list(w http.ResponseWriter, r *http.Request) {
	list, err := a.Store.List(r.Context())
	respond(w, list, err)
}

func (a API) show(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := a.detail(r.Context(), id)
	respond(w, d, err)
}

// compose creates a campaign from a brief and streams the AI's work. Generation
// does not stop when the browser goes away: the result is stored, so a reload
// finds it instead of paying for a second generation.
func (a API) compose(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Brief string `json:"brief"`
	}
	if !read(w, r, &in) {
		return
	}
	brief, err := composer.CleanBrief(in.Brief)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, sentence(err))
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), composeBudget)
	defer cancel()
	id, err := a.Store.Create(ctx, brief, a.Composer.LLM.Name())
	if err != nil {
		respond(w, nil, err)
		return
	}
	s := newStream(w)
	defer s.close()
	s.send("campaign", map[string]any{"id": id})

	status, message, analysis, err := a.runCompose(ctx, id, brief, s)
	if err != nil {
		slog.Error("compose", "campaign", id, "err", err, "cause", errors.Unwrap(err))
		status, message = campaign.Failed, publicError(err)
	}
	if status != campaign.Draft {
		if err := a.Store.Finish(ctx, id, status, message, analysis); err != nil {
			slog.Error("finish compose", "campaign", id, "err", err)
		}
	}
	composeTotal.WithLabelValues(status).Inc()
	d, err := a.detail(ctx, id)
	if err != nil {
		slog.Error("load composed campaign", "campaign", id, "err", err)
		s.send("error", map[string]string{"error": publicError(err)})
		return
	}
	s.send("done", d)
}

func (a API) runCompose(ctx context.Context, id uuid.UUID, brief string, s *stream) (status, message string, an *composer.Analysis, err error) {
	analysis, err := a.Composer.Analyze(ctx, brief)
	if err != nil {
		return "", "", nil, err
	}
	if !analysis.OK() {
		return campaign.NeedsInput, analysis.Message, &analysis, nil
	}
	audience, err := a.Store.Audience(ctx, analysis.Rule)
	if err != nil {
		return "", "", &analysis, err
	}
	s.send("audience", map[string]any{"analysis": analysis, "rule_text": analysis.Rule.Describe(), "audience": audience})
	if audience.Matched == audience.None {
		msg := "Bu ölçütlere uyan kullanıcı yok. Süreyi uzatmayı ya da bir ölçütü çıkarmayı dene."
		if audience.Matched > 0 {
			msg = fmt.Sprintf("Bu ölçütlere uyan %d kullanıcının hiçbiri iletişim izni vermemiş. Kitleyi genişletmeyi dene.", audience.Matched)
		}
		return campaign.NeedsInput, msg, &analysis, nil
	}
	draft, _, err := a.Composer.Write(ctx, brief, analysis, audience.Longest, composer.Sink{
		Delta: func(field, text string) { s.send("delta", map[string]string{"field": field, "text": text}) },
		Reset: func() { s.send("reset", struct{}{}) },
	})
	if err != nil {
		return "", "", &analysis, err
	}
	return campaign.Draft, "", &analysis, a.Store.SaveDraft(ctx, id, analysis, draft)
}

func (a API) edit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Version  int           `json:"version"`
		Channels []string      `json:"channels"`
		Content  content.Draft `json:"content"`
	}
	if !read(w, r, &in) {
		return
	}
	var channels []string
	for _, ch := range content.Channels {
		if slices.Contains(in.Channels, ch) {
			channels = append(channels, ch)
		}
	}
	if len(channels) == 0 {
		fail(w, http.StatusUnprocessableEntity, "En az bir kanal seçili olmalı.")
		return
	}
	if _, err := a.Store.Edit(r.Context(), id, in.Version, channels, in.Content); err != nil {
		respond(w, nil, err)
		return
	}
	d, err := a.detail(r.Context(), id)
	respond(w, d, err)
}

func (a API) approve(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Version int `json:"version"`
	}
	if !read(w, r, &in) {
		return
	}
	if err := a.Store.Approve(r.Context(), id, in.Version); err != nil {
		respond(w, nil, err)
		return
	}
	d, err := a.detail(r.Context(), id)
	respond(w, d, err)
}

// progress streams snapshots until the campaign is finished. Each one is
// complete, so a reconnecting client needs no history.
func (a API) progress(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := a.Store.Progress(r.Context(), id)
	if err != nil {
		respond(w, nil, err)
		return
	}
	s := newStream(w)
	defer s.close()
	tick := time.NewTicker(progressInterval)
	defer tick.Stop()
	for {
		s.send("progress", p)
		if p.Status != campaign.Sending {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		}
		next, err := a.Store.Progress(r.Context(), id)
		if err != nil {
			if r.Context().Err() == nil {
				slog.Error("progress", "campaign", id, "err", err)
			}
			return // the browser reconnects
		}
		p = next
	}
}

func (a API) messages(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	rows, err := a.Store.Messages(r.Context(), id, r.URL.Query().Get("status"), min(max(page, 0), 100_000))
	respond(w, rows, err)
}

func (a API) consent(w http.ResponseWriter, r *http.Request) {
	user, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, http.StatusNotFound, "Kullanıcı bulunamadı.")
		return
	}
	var in struct {
		Channel string `json:"channel"`
		Granted *bool  `json:"granted"`
	}
	if !read(w, r, &in) {
		return
	}
	if !slices.Contains(content.Channels, in.Channel) || in.Granted == nil {
		fail(w, http.StatusUnprocessableEntity, "channel (sms, email) ve granted (true, false) gerekli.")
		return
	}
	err = a.Store.SetConsent(r.Context(), user, in.Channel, *in.Granted)
	respond(w, map[string]any{"user_id": user, "channel": in.Channel, "granted": *in.Granted}, err)
}

func (a API) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.Store.DB.Ping(ctx); err != nil {
		fail(w, http.StatusServiceUnavailable, "Veritabanına ulaşılamıyor.")
		return
	}
	reply(w, 200, map[string]string{"status": "ready"})
}

// stream writes server-sent events. Writing to a client that has left is a no-op.
type stream struct {
	w    http.ResponseWriter
	mu   sync.Mutex
	done chan struct{}
}

func newStream(w http.ResponseWriter) *stream {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // tell nginx not to buffer
	s := &stream{w: w, done: make(chan struct{})}
	go func() { // the model may think for a while; keep proxies from timing out
		t := time.NewTicker(keepAlive)
		defer t.Stop()
		for {
			select {
			case <-s.done:
				return
			case <-t.C:
				s.write(": keep-alive\n\n")
			}
		}
	}()
	return s
}

func (s *stream) send(event string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		slog.Error("encode event", "event", event, "err", err)
		return
	}
	s.write("event: " + event + "\ndata: " + string(b) + "\n\n")
}

func (s *stream) write(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.done: // the handler has returned; w must not be touched any more
		return
	default:
	}
	if _, err := s.w.Write([]byte(text)); err == nil {
		_ = http.NewResponseController(s.w).Flush()
	}
}

func (s *stream) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	close(s.done)
}

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		fail(w, http.StatusNotFound, "Kampanya bulunamadı.")
	}
	return id, err == nil
}

// read decodes a JSON body. Requiring the JSON content type also means a
// cross-site form cannot trigger these endpoints.
func read(w http.ResponseWriter, r *http.Request, v any) bool {
	if ct := r.Header.Get("Content-Type"); len(ct) < 16 || ct[:16] != "application/json" {
		fail(w, http.StatusUnsupportedMediaType, "Content-Type application/json olmalı.")
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "İstek gövdesi okunamadı.")
		return false
	}
	return true
}

func respond(w http.ResponseWriter, v any, err error) {
	var invalid campaign.InvalidError
	switch {
	case err == nil:
		reply(w, 200, v)
	case errors.Is(err, campaign.ErrNotFound):
		fail(w, http.StatusNotFound, "Kayıt bulunamadı.")
	case errors.Is(err, campaign.ErrVersion), errors.Is(err, campaign.ErrState):
		fail(w, http.StatusConflict, sentence(err))
	case errors.Is(err, campaign.ErrNobody):
		fail(w, http.StatusUnprocessableEntity, sentence(err))
	case errors.As(err, &invalid):
		reply(w, http.StatusUnprocessableEntity, map[string]any{"error": sentence(err), "issues": invalid.Issues})
	default:
		slog.Error("request failed", "err", err)
		fail(w, http.StatusInternalServerError, "Beklenmeyen bir hata oluştu, tekrar dene.")
	}
}

func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
