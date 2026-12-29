package campaign

import (
	"context"
	"log/slog"
	"slices"

	"campaign-composer/internal/content"
	"campaign-composer/internal/contract"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Progress is a snapshot of a running or finished campaign, taken from the
// database so that it is correct whichever worker does the sending.
func (s Store) Progress(ctx context.Context, id uuid.UUID) (contract.Progress, error) {
	p := contract.Progress{Counts: map[string]map[string]int{}, Problems: map[string]int{}, Variants: []contract.VariantProgress{}, Rate: []contract.RatePoint{}}
	c, err := get(ctx, s.DB, id, "")
	if err != nil {
		return p, err
	}
	p.Status = c.Status
	for _, ch := range c.Channels {
		p.Counts[ch] = map[string]int{}
	}
	if c.ABTest {
		for _, v := range content.Variants {
			p.Variants = append(p.Variants, contract.VariantProgress{Variant: contract.Variant(v), Counts: map[string]map[string]int{}})
		}
	}
	variant := func(v string) *contract.VariantProgress { return &p.Variants[slices.Index(content.Variants, v)] }
	var ch, key, side string
	var n int
	rows, err := s.DB.Query(ctx, `
		SELECT variant, channel, CASE WHEN status = 'queued' AND attempts + throttles > 0 THEN 'retrying' ELSE status END, count(*)
		FROM messages WHERE campaign_id = $1 GROUP BY 1, 2, 3`, id)
	if err != nil {
		return p, err
	}
	if _, err := pgx.ForEachRow(rows, []any{&side, &ch, &key, &n}, func() error {
		p.Counts[ch][key] += n
		if side != "" {
			counts := variant(side).Counts
			if counts[ch] == nil {
				counts[ch] = map[string]int{}
			}
			counts[ch][key] = n
		}
		return nil
	}); err != nil {
		return p, err
	}
	if c.ABTest {
		rows, err = s.DB.Query(ctx, `SELECT variant, count(DISTINCT user_id) FROM messages WHERE campaign_id = $1 GROUP BY 1`, id)
		if err != nil {
			return p, err
		}
		if _, err := pgx.ForEachRow(rows, []any{&side, &n}, func() error { variant(side).People = n; return nil }); err != nil {
			return p, err
		}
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
	p.Rate, err = pgx.AppendRows(p.Rate, rows, func(row pgx.CollectableRow) (r contract.RatePoint, err error) {
		err = row.Scan(&r.At, &r.Sms, &r.Email)
		return r, err
	})
	return p, err
}

const pageSize = 50

// Messages returns one page of deliveries. An empty status means all.
func (s Store) Messages(ctx context.Context, id uuid.UUID, status contract.MessageStatus, page int) ([]contract.Message, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT m.id, m.user_id, trim(u.first_name || ' ' || u.last_name), m.language, NULLIF(m.variant, ''), m.channel, m.recipient, m.status, m.attempts + m.throttles,
		       m.last_error, CASE m.channel WHEN 'sms' THEN u.sms_consent ELSE u.email_consent END, m.updated_at
		FROM messages m JOIN users u ON u.id = m.user_id
		WHERE m.campaign_id = $1 AND ($2 = '' OR m.status = $2)
		ORDER BY m.id LIMIT $3 OFFSET $4`, id, status, pageSize, page*pageSize)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (m contract.Message, err error) {
		err = row.Scan(&m.Id, &m.UserId, &m.Name, &m.Language, &m.Variant, &m.Channel, &m.Recipient, &m.Status, &m.Attempts, &m.Error, &m.Consent, &m.UpdatedAt)
		return m, err
	})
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
