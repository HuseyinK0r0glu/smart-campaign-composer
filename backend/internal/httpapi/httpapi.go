// Package httpapi exposes the application over HTTP. Long-running work is
// reported with server-sent events.
package httpapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"campaign-composer/internal/campaign"
	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/contract"
	"campaign-composer/internal/i18n"
	"campaign-composer/internal/logging"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// composeBudget limits the AI's work on a brief. Together with two saveTime it
// stays below campaign.composeTimeout. A variable only for the tests.
var composeBudget = 3 * time.Minute

const (
	saveTime         = 10 * time.Second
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
	contract.HandlerWithOptions(a, contract.StdHTTPServerOptions{BaseRouter: mux, ErrorHandlerFunc: badParameter})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { reply(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", a.ready)
	mux.Handle("GET /metrics", promhttp.Handler())
	return logRequests(mux)
}

// load returns a campaign with everything the review screen needs.
func (a API) load(ctx context.Context, id uuid.UUID, lang string) (contract.Campaign, error) {
	c, err := a.Store.Get(ctx, id)
	if err != nil {
		return contract.Campaign{}, err
	}
	d := toCampaign(c, lang)
	if c.Status == campaign.Failed && c.Message == "" { // its API instance went away
		d.Message = i18n.New("Preparation was interrupted, try again.").In(lang)
	}
	if (c.Status == campaign.Draft || c.Status == campaign.Scheduled) && d.Analysis != nil {
		aud, err := a.Store.Audience(ctx, c.Analysis.Rule, c.Plan())
		if err != nil {
			return d, err
		}
		shown := toAudience(aud)
		d.Audience = &shown
		d.Issues = toIssues(c.Issues(aud.Groups), lang)
	}
	return d, nil
}

func (a API) GetMeta(w http.ResponseWriter, _ *http.Request) {
	name := a.Composer.LLM.Name()
	reply(w, 200, contract.Meta{Llm: name, Mock: name == "mock"})
}

func (a API) ListCampaigns(w http.ResponseWriter, r *http.Request, q contract.ListCampaignsParams) {
	list, err := a.Store.List(r.Context(), campaign.ListOptions{
		Status: value(q.Status), Search: strings.TrimSpace(value(q.Q)), Sort: value(q.Sort), Asc: value(q.Order) == contract.SortOrderAsc,
		Days: min(max(value(q.Days), 0), 3650), Page: min(max(value(q.Page), 0), 100_000),
	})
	respond(w, r, list, err)
}

func (a API) GetCampaign(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	d, err := a.load(r.Context(), id, language(r))
	respond(w, r, d, err)
}

// CreateCampaign creates a campaign from a brief and streams the AI's work. Generation
// does not stop when the browser goes away: the result is stored, so a reload
// finds it instead of paying for a second generation.
func (a API) CreateCampaign(w http.ResponseWriter, r *http.Request) {
	var in contract.CreateRequest
	if !read(w, r, &in) {
		return
	}
	brief, err := composer.CleanBrief(in.Brief)
	if err != nil {
		fail(w, r, http.StatusUnprocessableEntity, err)
		return
	}
	if in.LanguageMode != nil && !in.LanguageMode.Valid() {
		fail(w, r, http.StatusUnprocessableEntity, i18n.New("language_mode must be single or recipient."))
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), composeBudget)
	defer cancel()
	lang := language(r)
	asked := campaign.New{Brief: brief, LLM: a.Composer.LLM.Name(), LanguageMode: cmp.Or(value(in.LanguageMode), contract.LanguageModeSingle), ABTest: in.AbTest}
	id, err := a.Store.Create(ctx, asked)
	if err != nil {
		respond(w, r, nil, err)
		return
	}
	start := time.Now()
	ctx = logging.With(ctx, slog.String("campaign", id.String()))
	slog.InfoContext(ctx, "brief received", "characters", utf8.RuneCountInString(brief), "interface", lang, "language_mode", asked.LanguageMode, "ab_test", asked.ABTest)
	s := newStream(w)
	defer s.close()
	s.send("campaign", contract.CreatedEvent{Id: id})

	status, message, analysis, err := a.runCompose(ctx, id, asked, lang, s)
	if err != nil {
		slog.ErrorContext(ctx, "compose", "err", err, "cause", errors.Unwrap(err))
		status, message = campaign.Failed, publicError(err, lang)
	}
	ctx, cancel = saving(ctx)
	defer cancel()
	if status != campaign.Draft {
		if err := a.Store.Finish(ctx, id, status, message, analysis); err != nil {
			slog.ErrorContext(ctx, "finish compose", "err", err)
		}
	}
	composeTotal.WithLabelValues(string(status)).Inc()
	slog.InfoContext(ctx, "brief finished", "status", status, "took", time.Since(start).Round(time.Millisecond))
	d, err := a.load(ctx, id, lang)
	if err != nil {
		slog.ErrorContext(ctx, "load composed campaign", "err", err)
		s.send("error", contract.Error{Error: publicError(err, lang)})
		return
	}
	s.send("done", d)
}

func (a API) runCompose(ctx context.Context, id uuid.UUID, asked campaign.New, lang string, s *stream) (status contract.CampaignStatus, message string, an *composer.Analysis, err error) {
	analysis, err := a.Composer.Analyze(ctx, asked.Brief, lang)
	if err != nil {
		return "", "", nil, err
	}
	if !analysis.OK() {
		return campaign.NeedsInput, analysis.Message, &analysis, nil
	}
	plan := campaign.Plan{Mode: asked.LanguageMode, Language: analysis.Language}
	if asked.ABTest {
		plan.Test = id
	}
	audience, err := a.Store.Audience(ctx, analysis.Rule, plan)
	if err != nil {
		return "", "", &analysis, err
	}
	slog.InfoContext(ctx, "audience found", "matched", audience.Matched, "sms_consent", audience.SMS, "email_consent", audience.Email,
		"no_consent", audience.None, "channels", analysis.Channels, "copy_language", analysis.Language)
	s.send("audience", contract.AudienceEvent{Analysis: toAnalysis(analysis), RuleText: analysis.Rule.Describe(lang), Audience: toAudience(audience), LanguageMode: asked.LanguageMode})
	if audience.Matched == audience.None {
		msg := i18n.New("No users match these criteria. Try a longer time window or remove a criterion.")
		if audience.Matched > 0 {
			msg = i18n.New("Matching users: %d, but none of them has consented to be contacted. Try widening the audience.", audience.Matched)
		}
		return campaign.NeedsInput, msg.In(lang), &analysis, nil
	}
	texts, _, err := a.Composer.Write(ctx, asked.Brief, analysis, campaign.AllTargets(audience.Groups, analysis.Channels), composer.Sink{
		Delta: func(k content.Key, field, text string) {
			s.send("delta", contract.DeltaEvent{Language: contract.CopyLanguage(k.Language), Variant: toVariant(k), Field: contract.ContentField(field), Text: text})
		},
		Reset: func() { s.send("reset", struct{}{}) },
	})
	if err != nil {
		return "", "", &analysis, err
	}
	ctx, cancel := saving(ctx)
	defer cancel()
	return campaign.Draft, "", &analysis, a.Store.SaveDraft(ctx, id, analysis, texts)
}

// saving gives storing a result its own time: the AI may have used up all of
// composeBudget, and the result would be lost with it.
func saving(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), saveTime)
}

func (a API) EditCampaign(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	var in contract.EditRequest
	if !read(w, r, &in) {
		return
	}
	var channels []string
	for _, ch := range content.Channels {
		if slices.Contains(in.Channels, contract.Channel(ch)) {
			channels = append(channels, ch)
		}
	}
	if len(channels) == 0 {
		fail(w, r, http.StatusUnprocessableEntity, i18n.New("Select at least one channel."))
		return
	}
	if _, err := a.Store.Edit(r.Context(), id, in.Version, channels, fromTexts(in.Texts)); err != nil {
		respond(w, r, nil, err)
		return
	}
	d, err := a.load(r.Context(), id, language(r))
	respond(w, r, d, err)
}

func (a API) ApproveCampaign(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	var in contract.ApproveRequest
	if !read(w, r, &in) {
		return
	}
	if in.Sms == nil || in.Email == nil {
		fail(w, r, http.StatusUnprocessableEntity, i18n.New("Say how many recipients you saw for each channel."))
		return
	}
	shown := campaign.Reach{SMS: *in.Sms, Email: *in.Email}
	var err error
	if in.ScheduledAt == nil {
		err = a.Store.Approve(r.Context(), id, in.Version, shown)
	} else {
		err = a.Store.Schedule(r.Context(), id, in.Version, shown, *in.ScheduledAt)
	}
	if err != nil {
		respond(w, r, nil, err)
		return
	}
	d, err := a.load(r.Context(), id, language(r))
	respond(w, r, d, err)
}

func (a API) CancelCampaign(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	var in contract.CancelRequest
	if !read(w, r, &in) {
		return
	}
	if err := a.Store.Cancel(r.Context(), id, in.Version); err != nil {
		respond(w, r, nil, err)
		return
	}
	d, err := a.load(r.Context(), id, language(r))
	respond(w, r, d, err)
}

// StreamProgress streams snapshots until the campaign is finished. Each one is
// complete, so a reconnecting client needs no history.
func (a API) StreamProgress(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	p, err := a.Store.Progress(r.Context(), id)
	if err != nil {
		respond(w, r, nil, err)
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

func (a API) ListMessages(w http.ResponseWriter, r *http.Request, id uuid.UUID, q contract.ListMessagesParams) {
	rows, err := a.Store.Messages(r.Context(), id, value(q.Status), min(max(value(q.Page), 0), 100_000))
	respond(w, r, rows, err)
}

func (a API) SetConsent(w http.ResponseWriter, r *http.Request, user int64) {
	var in contract.ConsentRequest
	if !read(w, r, &in) {
		return
	}
	if !in.Channel.Valid() || in.Granted == nil {
		fail(w, r, http.StatusUnprocessableEntity, i18n.New("channel (sms, email) and granted (true, false) are required."))
		return
	}
	err := a.Store.SetConsent(r.Context(), user, string(in.Channel), *in.Granted)
	respond(w, r, contract.Consent{UserId: user, Channel: in.Channel, Granted: *in.Granted}, err)
}

func (a API) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.Store.DB.Ping(ctx); err != nil {
		fail(w, r, http.StatusServiceUnavailable, i18n.New("The database is unreachable."))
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

// read decodes a JSON body. Requiring the JSON content type also means a
// cross-site form cannot trigger these endpoints.
func read(w http.ResponseWriter, r *http.Request, v any) bool {
	if ct := r.Header.Get("Content-Type"); len(ct) < 16 || ct[:16] != "application/json" {
		fail(w, r, http.StatusUnsupportedMediaType, i18n.New("Content-Type must be application/json."))
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		fail(w, r, http.StatusBadRequest, i18n.New("The request body could not be read."))
		return false
	}
	return true
}

func respond(w http.ResponseWriter, r *http.Request, v any, err error) {
	var invalid campaign.InvalidError
	var audience campaign.AudienceError
	switch {
	case err == nil:
		reply(w, 200, v)
	case errors.Is(err, campaign.ErrNotFound):
		fail(w, r, http.StatusNotFound, i18n.New("Not found."))
	case errors.Is(err, campaign.ErrVersion), errors.Is(err, campaign.ErrState), errors.Is(err, campaign.ErrStarted):
		fail(w, r, http.StatusConflict, err)
	case errors.Is(err, campaign.ErrNobody), errors.Is(err, campaign.ErrTexts), errors.Is(err, campaign.ErrPast), errors.Is(err, campaign.ErrFar):
		fail(w, r, http.StatusUnprocessableEntity, err)
	case errors.As(err, &audience):
		reply(w, http.StatusConflict, contract.Error{Error: i18n.Text(err, language(r)), Reach: &contract.Reach{Sms: audience.Now.SMS, Email: audience.Now.Email}})
	case errors.As(err, &invalid):
		reply(w, http.StatusUnprocessableEntity, contract.Error{Error: i18n.Text(err, language(r)), Issues: new(toIssues(invalid.Issues, language(r)))})
	default:
		slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		fail(w, r, http.StatusInternalServerError, i18n.New("Something went wrong, try again."))
	}
}

// language is the one the client asked for with Accept-Language.
func language(r *http.Request) string { return i18n.FromHeader(r.Header.Get("Accept-Language")) }

func fail(w http.ResponseWriter, r *http.Request, code int, msg error) {
	reply(w, code, contract.Error{Error: i18n.Text(msg, language(r))})
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
