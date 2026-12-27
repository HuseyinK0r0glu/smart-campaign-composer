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
	"campaign-composer/internal/i18n"
	"campaign-composer/internal/segment"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	Composing  = "composing"
	Draft      = "draft"
	NeedsInput = "needs_input"
	Failed     = "failed"
	Sending    = "sending"
	Completed  = "completed"
)

// composeTimeout bounds how long a campaign may stay in "composing". After it,
// the API instance that was generating is assumed to be gone.
const composeTimeout = 5 * time.Minute

var (
	ErrNotFound = i18n.New("campaign not found")
	ErrVersion  = i18n.New("the campaign changed while you were viewing it, refresh the page and check the latest version")
	ErrState    = i18n.New("the campaign is not in the right state for this action")
	ErrNobody   = i18n.New("nobody in this audience has consented to the selected channels")
)

// InvalidError carries the content issues that block an approval.
type InvalidError struct{ Issues []content.Issue }

var errInvalid = i18n.New("the content is not ready for approval")

func (InvalidError) Error() string { return errInvalid.Error() }
func (InvalidError) Unwrap() error { return errInvalid }

type Campaign struct {
	ID          uuid.UUID          `json:"id"`
	Brief       string             `json:"brief"`
	Status      string             `json:"status"`
	LLM         string             `json:"llm"`
	Message     string             `json:"message"`
	Analysis    *composer.Analysis `json:"analysis"`
	Channels    []string           `json:"channels"`
	Content     content.Draft      `json:"content"`
	AddedLinks  []string           `json:"-"`
	Version     int                `json:"version"`
	CreatedAt   time.Time          `json:"created_at"`
	ApprovedAt  *time.Time         `json:"approved_at"`
	CompletedAt *time.Time         `json:"completed_at"`
}

// Issues checks the content against the channel limits and the brief.
func (c Campaign) Issues(longest content.Vars) []content.Issue {
	return composer.Check(c.Brief, c.AddedLinks, c.Content, c.Channels, longest, c.Language())
}

// Language is the language the copy is written in.
func (c Campaign) Language() string {
	if c.Analysis == nil {
		return i18n.EN
	}
	return c.Analysis.Language
}

// Audience is who a rule reaches right now.
type Audience struct {
	Matched int            `json:"matched"` // users matching the rule
	SMS     int            `json:"sms"`     // of those, users who allow SMS
	Email   int            `json:"email"`   // of those, users who allow e-mail
	None    int            `json:"none"`    // of those, users who allow neither
	Longest content.Vars   `json:"longest"` // longest value of each variable
	Sample  []content.Vars `json:"sample"`
}

type Store struct{ DB *pgxpool.Pool }

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (s Store) Create(ctx context.Context, brief, llm string) (uuid.UUID, error) {
	id := uuid.Must(uuid.NewV7())
	_, err := s.DB.Exec(ctx, `INSERT INTO campaigns (id, brief, status, llm) VALUES ($1, $2, $3, $4)`, id, brief, Composing, llm)
	return id, err
}

const columns = `id, brief, status, llm, message, analysis, channels, sms_body, email_subject, email_body, added_links, version, created_at, approved_at, completed_at`

func scan(row pgx.CollectableRow) (Campaign, error) {
	var c Campaign
	var analysis []byte
	err := row.Scan(&c.ID, &c.Brief, &c.Status, &c.LLM, &c.Message, &analysis, &c.Channels,
		&c.Content.SMSBody, &c.Content.EmailSubject, &c.Content.EmailBody, &c.AddedLinks, &c.Version, &c.CreatedAt, &c.ApprovedAt, &c.CompletedAt)
	if err == nil && analysis != nil {
		err = json.Unmarshal(analysis, &c.Analysis)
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
	_, err := s.DB.Exec(ctx, `UPDATE campaigns SET status = 'failed', updated_at = now()
		WHERE id = $1 AND status = 'composing' AND updated_at < now() - $2::interval`, id, composeTimeout)
	if err != nil {
		return Campaign{}, err
	}
	return get(ctx, s.DB, id, "")
}

// Summary is a row of the campaign list.
type Summary struct {
	ID        uuid.UUID `json:"id"`
	Brief     string    `json:"brief"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	Total     int       `json:"total"`
	Sent      int       `json:"sent"`
}

func (s Store) List(ctx context.Context) ([]Summary, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT c.id, c.brief, c.status, c.created_at, m.total, m.sent
		FROM (SELECT * FROM campaigns ORDER BY created_at DESC LIMIT 50) c
		CROSS JOIN LATERAL (SELECT count(*) AS total, count(*) FILTER (WHERE status = 'sent') AS sent
		                    FROM messages WHERE campaign_id = c.id) m
		ORDER BY c.created_at DESC`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Summary])
}

// Finish ends composing without a draft: a question for the marketer or a failure.
func (s Store) Finish(ctx context.Context, id uuid.UUID, status, message string, a *composer.Analysis) error {
	_, err := s.DB.Exec(ctx, `UPDATE campaigns SET status = $2, message = $3, analysis = $4, updated_at = now()
		WHERE id = $1 AND status = 'composing'`, id, status, message, a)
	return err
}

// SaveDraft ends composing with a draft ready for review.
func (s Store) SaveDraft(ctx context.Context, id uuid.UUID, a composer.Analysis, d content.Draft) error {
	_, err := s.DB.Exec(ctx, `UPDATE campaigns SET status = 'draft', analysis = $2, channels = $3,
		sms_body = $4, email_subject = $5, email_body = $6, updated_at = now()
		WHERE id = $1 AND status = 'composing'`, id, a, a.Channels, d.SMSBody, d.EmailSubject, d.EmailBody)
	return err
}

// Edit replaces the content and channels of a draft. version must be the one the
// editor was looking at.
func (s Store) Edit(ctx context.Context, id uuid.UUID, version int, channels []string, d content.Draft) (Campaign, error) {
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
		d = d.Normalize()
		// A link that was not there before this edit was typed by a person.
		before := c.Content.Links()
		for _, l := range d.Links() {
			if !slices.Contains(before, l) {
				c.AddedLinks = append(c.AddedLinks, l)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE campaigns SET channels = $2, sms_body = $3, email_subject = $4, email_body = $5,
			added_links = $6, version = version + 1, updated_at = now() WHERE id = $1`,
			id, channels, d.SMSBody, d.EmailSubject, d.EmailBody, c.AddedLinks); err != nil {
			return err
		}
		out, err = get(ctx, tx, id, "")
		return err
	})
	return out, err
}

// Audience counts who the rule reaches. The consent split is computed here, not
// by the model. lang is the language of the copy.
func (s Store) Audience(ctx context.Context, rule segment.Rule, lang string) (Audience, error) {
	where, args, err := rule.Compile()
	if err != nil {
		return Audience{}, err
	}
	var a Audience
	n := len(args)
	err = s.DB.QueryRow(ctx, fmt.Sprintf(`
		SELECT count(*), count(*) FILTER (WHERE sms_consent), count(*) FILTER (WHERE email_consent),
		       count(*) FILTER (WHERE NOT sms_consent AND NOT email_consent),
		       COALESCE((array_agg(name ORDER BY char_length(name) DESC))[1], ''),
		       COALESCE((array_agg(last_name ORDER BY char_length(last_name) DESC))[1], ''),
		       COALESCE((array_agg(city ORDER BY char_length(city) DESC))[1], '')
		FROM (SELECT u.*, COALESCE(NULLIF(trim(u.first_name), ''), $%d) AS name FROM users u WHERE %s) t`, n+1, where),
		append(slices.Clone(args), i18n.NameFallback(lang))...).
		Scan(&a.Matched, &a.SMS, &a.Email, &a.None, &a.Longest.FirstName, &a.Longest.LastName, &a.Longest.City)
	if err != nil {
		return a, err
	}
	rows, err := s.DB.Query(ctx, `SELECT u.first_name, u.last_name, u.city FROM users u
		WHERE (u.sms_consent OR u.email_consent) AND `+where+` ORDER BY u.id LIMIT 5`, args...)
	if err != nil {
		return a, err
	}
	a.Sample, err = pgx.CollectRows(rows, pgx.RowToStructByPos[content.Vars])
	return a, err
}

// Approve freezes the audience and content and queues the messages, all in one
// transaction. It is idempotent: the row lock serializes concurrent approvals,
// and repeating the approval of the same version reports success without queuing
// anything again. The unique key on messages is the backstop.
func (s Store) Approve(ctx context.Context, id uuid.UUID, version int) error {
	queued := map[string]int{}
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		c, err := get(ctx, tx, id, "FOR UPDATE")
		if err != nil {
			return err
		}
		if c.Version != version {
			return ErrVersion
		}
		switch c.Status {
		case Sending, Completed:
			return nil
		case Draft:
		default:
			return ErrState
		}
		recipients, longest, err := loadRecipients(ctx, tx, c)
		if err != nil {
			return err
		}
		if len(recipients) == 0 {
			return ErrNobody
		}
		if issues := c.Issues(longest); content.Blocking(issues) {
			return InvalidError{issues}
		}
		var rows [][]any
		clear(queued)
		for _, r := range recipients {
			if r.sms {
				queued[content.SMS]++
				rows = append(rows, []any{uuid.Must(uuid.NewV7()), id, r.id, content.SMS, r.phone, "", content.Render(c.Content.SMSBody, r.vars, c.Language())})
			}
			if r.email {
				queued[content.Email]++
				rows = append(rows, []any{uuid.Must(uuid.NewV7()), id, r.id, content.Email, r.address,
					content.Render(c.Content.EmailSubject, r.vars, c.Language()), content.Render(c.Content.EmailBody, r.vars, c.Language())})
			}
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"messages"},
			[]string{"id", "campaign_id", "user_id", "channel", "recipient", "subject", "body"}, pgx.CopyFromRows(rows)); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE campaigns SET status = 'sending', approved_at = now(), updated_at = now() WHERE id = $1`, id)
		return err
	})
	switch {
	case err != nil:
		slog.InfoContext(ctx, "approval not accepted", "campaign", id, "version", version, "reason", err)
	case len(queued) == 0:
		slog.InfoContext(ctx, "approval repeated, nothing queued again", "campaign", id, "version", version)
	default:
		slog.InfoContext(ctx, "campaign approved, messages queued", "campaign", id, "version", version, "sms", queued[content.SMS], "email", queued[content.Email])
	}
	return err
}

type recipient struct {
	id             int64
	vars           content.Vars
	phone, address string
	sms, email     bool // consents to the channel and the campaign uses it
}

func loadRecipients(ctx context.Context, tx pgx.Tx, c Campaign) ([]recipient, content.Vars, error) {
	var longest content.Vars
	if c.Analysis == nil {
		return nil, longest, ErrState
	}
	where, args, err := c.Analysis.Rule.Compile()
	if err != nil {
		return nil, longest, err
	}
	n := len(args)
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT u.id, u.first_name, u.last_name, u.city, u.phone, u.email, u.sms_consent AND $%d, u.email_consent AND $%d
		FROM users u WHERE ((u.sms_consent AND $%d) OR (u.email_consent AND $%d)) AND %s ORDER BY u.id`, n+1, n+2, n+1, n+2, where),
		append(args, slices.Contains(c.Channels, content.SMS), slices.Contains(c.Channels, content.Email))...)
	if err != nil {
		return nil, longest, err
	}
	longer := func(cur *string, v string) {
		if len([]rune(v)) > len([]rune(*cur)) {
			*cur = v
		}
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (recipient, error) {
		var r recipient
		err := row.Scan(&r.id, &r.vars.FirstName, &r.vars.LastName, &r.vars.City, &r.phone, &r.address, &r.sms, &r.email)
		longer(&longest.FirstName, content.Render("{{first_name}}", r.vars, c.Language()))
		longer(&longest.LastName, r.vars.LastName)
		longer(&longest.City, r.vars.City)
		return r, err
	})
	return list, longest, err
}
