package campaign

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Progress is a snapshot of a running or finished campaign, taken from the
// database so that it is correct whichever worker does the sending.
type Progress struct {
	Status string `json:"status"`
	// Counts is channel -> status -> messages. "retrying" is split off from
	// "queued" for messages that already had at least one attempt.
	Counts map[string]map[string]int `json:"counts"`
	// Rate is requests per second to the provider, oldest first, over the last
	// 60 seconds of activity.
	Rate []RatePoint `json:"rate"`
	// Problems counts provider responses other than success, by outcome.
	Problems map[string]int `json:"problems"`
}

type RatePoint struct {
	At    time.Time `json:"at"`
	SMS   int       `json:"sms"`
	Email int       `json:"email"`
}

func (s Store) Progress(ctx context.Context, id uuid.UUID) (Progress, error) {
	p := Progress{Counts: map[string]map[string]int{}, Problems: map[string]int{}, Rate: []RatePoint{}}
	c, err := get(ctx, s.DB, id, "")
	if err != nil {
		return p, err
	}
	p.Status = c.Status
	for _, ch := range c.Channels {
		p.Counts[ch] = map[string]int{}
	}
	var ch, key string
	var n int
	rows, err := s.DB.Query(ctx, `
		SELECT channel, CASE WHEN status = 'queued' AND attempts + throttles > 0 THEN 'retrying' ELSE status END, count(*)
		FROM messages WHERE campaign_id = $1 GROUP BY 1, 2`, id)
	if err != nil {
		return p, err
	}
	if _, err := pgx.ForEachRow(rows, []any{&ch, &key, &n}, func() error { p.Counts[ch][key] = n; return nil }); err != nil {
		return p, err
	}
	rows, err = s.DB.Query(ctx, `SELECT outcome, count(*) FROM send_attempts
		WHERE campaign_id = $1 AND outcome NOT IN ('sent', 'in_flight') GROUP BY 1`, id)
	if err != nil {
		return p, err
	}
	if _, err := pgx.ForEachRow(rows, []any{&key, &n}, func() error { p.Problems[key] = n; return nil }); err != nil {
		return p, err
	}
	rows, err = s.DB.Query(ctx, `
		SELECT date_trunc('second', started_at), count(*) FILTER (WHERE channel = 'sms'), count(*) FILTER (WHERE channel = 'email')
		FROM send_attempts
		WHERE campaign_id = $1 AND started_at > (SELECT max(started_at) FROM send_attempts WHERE campaign_id = $1) - interval '60 seconds'
		GROUP BY 1 ORDER BY 1`, id)
	if err != nil {
		return p, err
	}
	p.Rate, err = pgx.CollectRows(rows, pgx.RowToStructByPos[RatePoint])
	return p, err
}

// MessageRow is one delivery in the recipient table.
type MessageRow struct {
	ID        uuid.UUID `json:"id"`
	UserID    int64     `json:"user_id"`
	Name      string    `json:"name"`
	Channel   string    `json:"channel"`
	Recipient string    `json:"recipient"`
	Status    string    `json:"status"`
	Attempts  int       `json:"attempts"`
	Error     string    `json:"error"`
	Consent   bool      `json:"consent"`
	UpdatedAt time.Time `json:"updated_at"`
}

const pageSize = 50

// Messages returns one page of deliveries. An empty status means all.
func (s Store) Messages(ctx context.Context, id uuid.UUID, status string, page int) ([]MessageRow, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT m.id, m.user_id, trim(u.first_name || ' ' || u.last_name), m.channel, m.recipient, m.status, m.attempts + m.throttles,
		       m.last_error, CASE m.channel WHEN 'sms' THEN u.sms_consent ELSE u.email_consent END, m.updated_at
		FROM messages m JOIN users u ON u.id = m.user_id
		WHERE m.campaign_id = $1 AND ($2 = '' OR m.status = $2)
		ORDER BY m.id LIMIT $3 OFFSET $4`, id, status, pageSize, page*pageSize)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[MessageRow])
}

// SetConsent records a consent change. A withdrawal also drops the user's queued
// messages on that channel in the same transaction, in every campaign. Messages
// a worker already holds are stopped by the check it makes right before sending.
// Granting consent again does not bring dropped messages back.
func (s Store) SetConsent(ctx context.Context, userID int64, channel string, granted bool) error {
	column := map[string]string{"sms": "sms_consent", "email": "email_consent"}[channel]
	var dropped int64
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE users SET `+column+` = $2, consent_updated_at = now() WHERE id = $1`, userID, granted)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if granted {
			return nil
		}
		// An ambiguous message may already have been delivered. The worker settles
		// it with a status lookup instead of a resend.
		tag, err = tx.Exec(ctx, `UPDATE messages SET status = 'skipped', last_error = 'consent_withdrawn', updated_at = now()
			WHERE user_id = $1 AND channel = $2 AND status = 'queued' AND NOT ambiguous`, userID, channel)
		dropped = tag.RowsAffected()
		return err
	})
	if err == nil {
		slog.InfoContext(ctx, "consent changed", "user", userID, "channel", channel, "granted", granted, "queued_messages_dropped", dropped)
	}
	return err
}
