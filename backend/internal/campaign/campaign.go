// Package campaign stores campaigns, computes audiences and performs approval.
package campaign

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/contract"
	"campaign-composer/internal/i18n"
	"campaign-composer/internal/segment"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Statuses, under shorter names than the contract's.
const (
	Composing  = contract.CampaignStatusComposing
	Draft      = contract.CampaignStatusDraft
	NeedsInput = contract.CampaignStatusNeedsInput
	Failed     = contract.CampaignStatusFailed
	Scheduled  = contract.CampaignStatusScheduled
	Sending    = contract.CampaignStatusSending
	Completed  = contract.CampaignStatusCompleted
)

// composeTimeout bounds how long a campaign may stay in "composing". After it,
// the API instance that was generating is assumed to be gone.
const composeTimeout = 5 * time.Minute

var (
	ErrNotFound = i18n.New("campaign not found")
	ErrVersion  = i18n.New("the campaign changed while you were viewing it, refresh the page and check the latest version")
	ErrState    = i18n.New("the campaign is not in the right state for this action")
	ErrStarted  = i18n.New("sending has already started, it can no longer be cancelled")
	ErrPast     = i18n.New("choose a sending time in the future")
	ErrFar      = i18n.New("the sending time can be at most a year away")
	ErrTexts    = i18n.New("every version of the copy has to be sent back")
	ErrNobody   = i18n.New("nobody in this audience has consented to the selected channels")
)

// Reach is the number of recipients per channel; 0 for a channel not used.
type Reach struct{ SMS, Email int }

// An approval is for the audience on screen. It is recalculated at approval, and
// a difference of a few people is accepted: up to 5, or 1% if that is more.
const (
	reachSlack        = 5
	reachSlackPercent = 1
)

func (shown Reach) covers(now Reach) bool {
	close := func(a, b int) bool { return max(a-b, b-a) <= max(reachSlack, a*reachSlackPercent/100) }
	return close(shown.SMS, now.SMS) && close(shown.Email, now.Email)
}

// AudienceError refuses an approval because the audience is no longer what the
// marketer saw.
type AudienceError struct{ Now Reach }

func (e AudienceError) Error() string { return e.Unwrap().Error() }
func (e AudienceError) Unwrap() error {
	return i18n.New("the audience changed while you were viewing it: now %d SMS and %d e-mail recipients. Check it and approve again", e.Now.SMS, e.Now.Email)
}

// Reach counts who an approval would send to right now.
func (s Store) Reach(ctx context.Context, id uuid.UUID) (Reach, error) {
	c, err := s.Get(ctx, id)
	if err != nil {
		return Reach{}, err
	}
	if c.Analysis == nil {
		return Reach{}, ErrState
	}
	a, err := s.Audience(ctx, c.Analysis.Rule, c.Plan())
	if err != nil {
		return Reach{}, err
	}
	var r Reach
	if slices.Contains(c.Channels, content.SMS) {
		r.SMS = a.SMS
	}
	if slices.Contains(c.Channels, content.Email) {
		r.Email = a.Email
	}
	return r, nil
}

// InvalidError carries the content issues that block an approval.
type InvalidError struct{ Issues []content.Issue }

var errInvalid = i18n.New("the content is not ready for approval")

func (InvalidError) Error() string { return errInvalid.Error() }
func (InvalidError) Unwrap() error { return errInvalid }

// New is what the marketer asks for.
type New struct {
	Brief, LLM   string
	LanguageMode contract.LanguageMode // empty: single
	ABTest       bool
}

type Campaign struct {
	ID           uuid.UUID
	Brief        string
	Status       contract.CampaignStatus
	LLM          string
	Message      string
	Analysis     *composer.Analysis
	Channels     []string
	LanguageMode contract.LanguageMode
	ABTest       bool
	Texts        []content.Text
	AddedLinks   []string
	Version      int
	CreatedAt    time.Time
	ApprovedAt   *time.Time
	ScheduledAt  *time.Time // null: sent right after approval
	StartProblem *contract.StartProblem
	CompletedAt  *time.Time
}

// Issues checks every text somebody will get against the channel limits and the brief.
func (c Campaign) Issues(groups []Group) []content.Issue {
	return composer.Check(c.Brief, c.AddedLinks, c.Texts, Targets(groups, c.Channels))
}

// Plan says how the audience is divided among the texts.
type Plan struct {
	Mode     contract.LanguageMode
	Language string    // of the brief; everyone's in single mode
	Test     uuid.UUID // the campaign, if it is an A/B test
}

func (c Campaign) Plan() Plan {
	p := Plan{Mode: c.LanguageMode, Language: i18n.EN}
	if c.ABTest {
		p.Test = c.ID
	}
	if c.Analysis != nil && c.Analysis.Language != "" {
		p.Language = c.Analysis.Language
	}
	return p
}

// Keys lists the texts of the plan: side A before B, the language of the brief first.
func (p Plan) Keys() []content.Key {
	variants := []string{""}
	if p.Test != uuid.Nil {
		variants = content.Variants
	}
	var keys []content.Key
	for _, v := range variants {
		keys = append(keys, content.Key{Language: p.Language, Variant: v})
		if p.Mode != contract.LanguageModeRecipient {
			continue
		}
		for _, l := range i18n.Languages {
			if l != p.Language {
				keys = append(keys, content.Key{Language: l, Variant: v})
			}
		}
	}
	return keys
}

// keySQL is the text user u gets, as the columns lang and variant. n is the number
// of the first of the two parameters that keyArgs returns. The variant is a hash
// of campaign and user: about half of the users get each, a person always gets
// the same one, and another campaign divides them differently.
func (p Plan) keySQL(n int) string {
	return fmt.Sprintf(`COALESCE(NULLIF($%[1]d::text, ''), u.preferred_language) AS lang,
		CASE WHEN $%[2]d::text = '' THEN '' WHEN get_byte(sha256(convert_to($%[2]d::text || ':' || u.id, 'UTF8')), 0) %% 2 = 0 THEN 'a' ELSE 'b' END AS variant`, n, n+1)
}

func (p Plan) keyArgs() []any {
	test := ""
	if p.Test != uuid.Nil {
		test = p.Test.String()
	}
	return []any{p.fixed(), test}
}

// fixed is the language everyone gets, or empty if each gets their own.
func (p Plan) fixed() string {
	if p.Mode == contract.LanguageModeRecipient {
		return ""
	}
	return p.Language
}

// Audience is who a rule reaches right now.
type Audience struct {
	Matched int     // users matching the rule
	SMS     int     // of those, users who allow SMS
	Email   int     // of those, users who allow e-mail
	None    int     // of those, users who allow neither
	Groups  []Group // one for each text of the plan
}

// Group is the part of the audience that gets one text.
type Group struct {
	content.Key
	SMS, Email int
	Longest    content.Vars // longest value of each variable
	Sample     []content.Vars
}

// Targets are the texts that have to be valid: a text nobody gets on a channel
// is not checked for that channel.
func Targets(groups []Group, channels []string) []content.Target {
	var out []content.Target
	for _, g := range groups {
		t := content.Target{Key: g.Key, Longest: g.Longest}
		for _, ch := range channels {
			if ch == content.SMS && g.SMS > 0 || ch == content.Email && g.Email > 0 {
				t.Channels = append(t.Channels, ch)
			}
		}
		out = append(out, t)
	}
	return out
}

// AllTargets asks for every text on every channel, for writing them: the
// audience can still change before approval.
func AllTargets(groups []Group, channels []string) []content.Target {
	out := make([]content.Target, len(groups))
	for i, g := range groups {
		out[i] = content.Target{Key: g.Key, Channels: channels, Longest: g.Longest}
	}
	return out
}

// emptyGroups has a group for every text, so that a text nobody gets is there too.
func (p Plan) emptyGroups() []Group {
	var groups []Group
	for _, k := range p.Keys() {
		groups = append(groups, Group{Key: k, Longest: content.Vars{FirstName: i18n.NameFallback(k.Language)}})
	}
	return groups
}

func find(groups []Group, k content.Key) *Group {
	for i := range groups {
		if groups[i].Key == k {
			return &groups[i]
		}
	}
	return nil
}

type Store struct{ DB *pgxpool.Pool }

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (s Store) Create(ctx context.Context, n New) (uuid.UUID, error) {
	id := uuid.Must(uuid.NewV7())
	_, err := s.DB.Exec(ctx, `INSERT INTO campaigns (id, brief, status, llm, language_mode, ab_test) VALUES ($1, $2, $3, $4, COALESCE(NULLIF($5, ''), 'single'), $6)`,
		id, n.Brief, Composing, n.LLM, n.LanguageMode, n.ABTest)
	return id, err
}

const columns = `id, brief, status, llm, message, analysis, channels, language_mode, ab_test, texts, added_links, version, created_at, approved_at, scheduled_at, start_problem, completed_at`

func scan(row pgx.CollectableRow) (Campaign, error) {
	var c Campaign
	var analysis, texts []byte
	err := row.Scan(&c.ID, &c.Brief, &c.Status, &c.LLM, &c.Message, &analysis, &c.Channels,
		&c.LanguageMode, &c.ABTest, &texts, &c.AddedLinks, &c.Version, &c.CreatedAt, &c.ApprovedAt, &c.ScheduledAt, &c.StartProblem, &c.CompletedAt)
	if err == nil && analysis != nil {
		err = json.Unmarshal(analysis, &c.Analysis)
	}
	if err == nil {
		err = json.Unmarshal(texts, &c.Texts)
	}
	return c, err
}

func get(ctx context.Context, q querier, id uuid.UUID, suffix string) (Campaign, error) {
	rows, err := q.Query(ctx, `SELECT `+columns+` FROM campaigns WHERE id = $1 `+suffix, id)
	if err != nil {
		return Campaign{}, err
	}
	c, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

func (s Store) Get(ctx context.Context, id uuid.UUID) (Campaign, error) {
	if err := s.failAbandoned(ctx, &id); err != nil {
		return Campaign{}, err
	}
	return get(ctx, s.DB, id, "")
}

// failAbandoned marks campaigns that have been composing for too long as failed.
// It runs before a campaign is read, alone or in the list, so that neither shows
// one as still being prepared. A nil id means all of them.
func (s Store) failAbandoned(ctx context.Context, id *uuid.UUID) error {
	_, err := s.DB.Exec(ctx, `UPDATE campaigns SET status = 'failed', updated_at = now()
		WHERE ($1::uuid IS NULL OR id = $1) AND status = 'composing' AND updated_at < now() - $2::interval`, id, composeTimeout)
	return err
}

// Finish ends composing without a draft: a question for the marketer or a failure.
func (s Store) Finish(ctx context.Context, id uuid.UUID, status contract.CampaignStatus, message string, a *composer.Analysis) error {
	_, err := s.DB.Exec(ctx, `UPDATE campaigns SET status = $2, message = $3, analysis = $4, updated_at = now()
		WHERE id = $1 AND status = 'composing'`, id, status, message, a)
	return err
}

// SaveDraft ends composing with a draft ready for review.
func (s Store) SaveDraft(ctx context.Context, id uuid.UUID, a composer.Analysis, texts []content.Text) error {
	_, err := s.DB.Exec(ctx, `UPDATE campaigns SET status = 'draft', analysis = $2, channels = $3, texts = $4, updated_at = now()
		WHERE id = $1 AND status = 'composing'`, id, a, a.Channels, texts)
	return err
}

// Edit replaces the texts and channels of a draft. version must be the one the
// editor was looking at, and texts must hold every text the campaign has.
func (s Store) Edit(ctx context.Context, id uuid.UUID, version int, channels []string, texts []content.Text) (Campaign, error) {
	var out Campaign
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		c, err := get(ctx, tx, id, "FOR UPDATE")
		if err != nil {
			return err
		}
		if c.Status != Draft {
			return ErrState
		}
		if c.Version != version {
			return ErrVersion
		}
		if len(texts) != len(c.Texts) {
			return ErrTexts
		}
		edited := make([]content.Text, len(c.Texts)) // in the stored order
		for i, old := range c.Texts {
			at := slices.IndexFunc(texts, func(t content.Text) bool { return t.Key == old.Key })
			if at < 0 {
				return ErrTexts
			}
			edited[i] = content.Text{Key: old.Key, Draft: texts[at].Normalize()}
		}
		// A link that was not there before this edit was typed by a person.
		// Compared as Grounding compares them: adding punctuation after a link
		// that was already there does not make it a person's link.
		before := map[string]bool{}
		for _, l := range content.Links(c.Texts) {
			before[content.LinkKey(l)] = true
		}
		for _, l := range content.Links(edited) {
			if !before[content.LinkKey(l)] {
				c.AddedLinks = append(c.AddedLinks, l)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE campaigns SET channels = $2, texts = $3,
			added_links = $4, version = version + 1, updated_at = now() WHERE id = $1`,
			id, channels, edited, c.AddedLinks); err != nil {
			return err
		}
		out, err = get(ctx, tx, id, "")
		return err
	})
	return out, err
}

// Audience counts who the rule reaches. The split by consent, language and
// variant is computed here, not by the model.
func (s Store) Audience(ctx context.Context, rule segment.Rule, plan Plan) (Audience, error) {
	a := Audience{Groups: plan.emptyGroups()}
	where, args, err := rule.Compile()
	if err != nil {
		return a, err
	}
	n := len(args)
	args = append(slices.Clone(args), plan.keyArgs()...)
	users := fmt.Sprintf(`SELECT u.*, %s FROM users u WHERE %s`, plan.keySQL(n+1), where)
	rows, err := s.DB.Query(ctx, fmt.Sprintf(`
		SELECT lang, variant, count(*), count(*) FILTER (WHERE sms_consent), count(*) FILTER (WHERE email_consent),
		       count(*) FILTER (WHERE NOT sms_consent AND NOT email_consent),
		       (array_agg(name ORDER BY char_length(name) DESC))[1],
		       (array_agg(last_name ORDER BY char_length(last_name) DESC))[1],
		       (array_agg(city ORDER BY char_length(city) DESC))[1]
		FROM (SELECT *, COALESCE(NULLIF(trim(first_name), ''), CASE lang WHEN 'tr' THEN $%d ELSE $%d END) AS name FROM (%s) t) t
		GROUP BY lang, variant`, n+3, n+4, users),
		append(slices.Clone(args), i18n.NameFallback(i18n.TR), i18n.NameFallback(i18n.EN))...)
	if err != nil {
		return a, err
	}
	var g Group
	var matched, none int
	if _, err = pgx.ForEachRow(rows, []any{&g.Language, &g.Variant, &matched, &g.SMS, &g.Email, &none, &g.Longest.FirstName, &g.Longest.LastName, &g.Longest.City}, func() error {
		a.Matched, a.SMS, a.Email, a.None = a.Matched+matched, a.SMS+g.SMS, a.Email+g.Email, a.None+none
		*find(a.Groups, g.Key) = g
		return nil
	}); err != nil {
		return a, err
	}
	rows, err = s.DB.Query(ctx, `
		SELECT lang, variant, first_name, last_name, city FROM (
			SELECT *, row_number() OVER (PARTITION BY lang, variant ORDER BY id) AS place FROM (`+users+`) t WHERE sms_consent OR email_consent) t
		WHERE place <= 5 ORDER BY id`, args...)
	if err != nil {
		return a, err
	}
	var v content.Vars
	_, err = pgx.ForEachRow(rows, []any{&g.Language, &g.Variant, &v.FirstName, &v.LastName, &v.City}, func() error {
		to := find(a.Groups, g.Key)
		to.Sample = append(to.Sample, v)
		return nil
	})
	return a, err
}

// Approve freezes the audience and content and queues the messages, all in one
// transaction. shown is what the marketer saw: if the audience moved too far
// from it, nothing is queued and the campaign stays a draft.
//
// It is idempotent: the row lock serializes concurrent approvals, and repeating
// the approval of the same version reports success without queuing
// anything again. The unique key on messages is the backstop.
func (s Store) Approve(ctx context.Context, id uuid.UUID, version int, shown Reach) error {
	return s.approve(ctx, id, version, shown, nil)
}

// Schedule approves a campaign to be started by a worker at a later time. The
// content is checked now, and again with the audience of that moment. shown is
// compared now only: the audience at the sending time is meant to be that day's.
func (s Store) Schedule(ctx context.Context, id uuid.UUID, version int, shown Reach, at time.Time) error {
	at = at.UTC().Truncate(time.Microsecond) // what the database can hold
	return s.approve(ctx, id, version, shown, &at)
}

func (s Store) approve(ctx context.Context, id uuid.UUID, version int, shown Reach, at *time.Time) error {
	var queued map[string]int
	repeated := false
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		c, err := get(ctx, tx, id, "FOR UPDATE")
		if err != nil {
			return err
		}
		if c.Version != version {
			return ErrVersion
		}
		switch c.Status {
		case Scheduled, Sending, Completed:
			if !sameTime(at, c.ScheduledAt) {
				return ErrState // approved before, but for another time
			}
			repeated = true
			return nil
		case Draft:
		default:
			return ErrState
		}
		recipients, err := prepare(ctx, tx, c)
		if err != nil {
			return err
		}
		var now Reach
		for _, r := range recipients {
			if r.sms {
				now.SMS++
			}
			if r.email {
				now.Email++
			}
		}
		if !shown.covers(now) {
			return AudienceError{now}
		}
		if at == nil {
			queued, err = queue(ctx, tx, c, recipients)
			return err
		}
		var past, far bool // on the clock the workers go by
		if err := tx.QueryRow(ctx, `SELECT $1::timestamptz <= clock_timestamp(), $1::timestamptz > clock_timestamp() + interval '1 year'`, *at).Scan(&past, &far); err != nil {
			return err
		}
		if past {
			return ErrPast
		}
		if far {
			return ErrFar
		}
		_, err = tx.Exec(ctx, `UPDATE campaigns SET status = 'scheduled', scheduled_at = $2, approved_at = now(), start_problem = NULL, updated_at = now()
			WHERE id = $1`, id, *at)
		return err
	})
	switch {
	case err != nil:
		slog.InfoContext(ctx, "approval not accepted", "campaign", id, "version", version, "reason", err)
	case repeated:
		slog.InfoContext(ctx, "approval repeated, nothing queued again", "campaign", id, "version", version)
	case at != nil:
		slog.InfoContext(ctx, "campaign approved and scheduled", "campaign", id, "version", version, "at", *at)
	default:
		slog.InfoContext(ctx, "campaign approved, messages queued", "campaign", id, "version", version, "sms", queued[content.SMS], "email", queued[content.Email])
	}
	return err
}

func sameTime(a, b *time.Time) bool {
	return a == nil && b == nil || a != nil && b != nil && a.Equal(*b)
}

// prepare finds who a campaign goes to at this moment and checks every text
// with them. The caller holds the lock on the campaign.
func prepare(ctx context.Context, tx pgx.Tx, c Campaign) ([]recipient, error) {
	recipients, groups, err := loadRecipients(ctx, tx, c)
	if err != nil {
		return nil, err
	}
	if len(recipients) == 0 {
		return nil, ErrNobody
	}
	if issues := c.Issues(groups); content.Blocking(issues) {
		return nil, InvalidError{issues}
	}
	return recipients, nil
}

// queue writes the messages and marks the campaign as being sent. It returns the
// number of messages by channel.
func queue(ctx context.Context, tx pgx.Tx, c Campaign, recipients []recipient) (map[string]int, error) {
	queued := map[string]int{}
	var rows [][]any
	for _, r := range recipients {
		text := content.Find(c.Texts, r.key)
		render := func(s string) string { return content.Render(s, r.vars, r.key.Language) }
		add := func(channel, to, subject, body string) {
			queued[channel]++
			rows = append(rows, []any{uuid.Must(uuid.NewV7()), c.ID, r.id, channel, to, r.key.Language, r.key.Variant, render(subject), render(body)})
		}
		if r.sms {
			add(content.SMS, r.phone, "", text.SMSBody)
		}
		if r.email {
			add(content.Email, r.address, text.EmailSubject, text.EmailBody)
		}
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"messages"},
		[]string{"id", "campaign_id", "user_id", "channel", "recipient", "language", "variant", "subject", "body"}, pgx.CopyFromRows(rows)); err != nil {
		return nil, err
	}
	_, err := tx.Exec(ctx, `UPDATE campaigns SET status = 'sending', approved_at = COALESCE(approved_at, now()), started_at = now(), start_problem = NULL, updated_at = now()
		WHERE id = $1`, c.ID)
	return queued, err
}

type recipient struct {
	id             int64
	key            content.Key // the text this person gets
	vars           content.Vars
	phone, address string
	sms, email     bool // consents to the channel and the campaign uses it
}

// loadRecipients returns everyone the campaign goes to, and the same people
// summed up per text.
func loadRecipients(ctx context.Context, tx pgx.Tx, c Campaign) ([]recipient, []Group, error) {
	if c.Analysis == nil {
		return nil, nil, ErrState
	}
	where, args, err := c.Analysis.Rule.Compile()
	if err != nil {
		return nil, nil, err
	}
	plan := c.Plan()
	n := len(args)
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT u.id, %s, u.first_name, u.last_name, u.city, u.phone, u.email, u.sms_consent AND $%d, u.email_consent AND $%d
		FROM users u WHERE ((u.sms_consent AND $%d) OR (u.email_consent AND $%d)) AND %s ORDER BY u.id`, plan.keySQL(n+3), n+1, n+2, n+1, n+2, where),
		slices.Concat(args, []any{slices.Contains(c.Channels, content.SMS), slices.Contains(c.Channels, content.Email)}, plan.keyArgs())...)
	if err != nil {
		return nil, nil, err
	}
	longer := func(cur *string, v string) {
		if len([]rune(v)) > len([]rune(*cur)) {
			*cur = v
		}
	}
	var groups []Group
	for _, k := range plan.Keys() {
		groups = append(groups, Group{Key: k})
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (recipient, error) {
		var r recipient
		if err := row.Scan(&r.id, &r.key.Language, &r.key.Variant, &r.vars.FirstName, &r.vars.LastName, &r.vars.City, &r.phone, &r.address, &r.sms, &r.email); err != nil {
			return r, err
		}
		g := find(groups, r.key)
		if r.sms {
			g.SMS++
		}
		if r.email {
			g.Email++
		}
		longer(&g.Longest.FirstName, content.Render("{{first_name}}", r.vars, r.key.Language))
		longer(&g.Longest.LastName, r.vars.LastName)
		longer(&g.Longest.City, r.vars.City)
		return r, nil
	})
	return list, groups, err
}
