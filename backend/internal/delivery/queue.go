package delivery

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// leaseTime is how long a worker owns a message. It must exceed the longest time
// a worker works on a message after renewing it: the wait for a slot, or
// afterRenewal.
const leaseTime = 30 * time.Second

// afterRenewal is the longest that the steps after Begin take: the request,
// logging its outcome, asking for the status, and writing the result.
const afterRenewal = providerTimeout + 3*settleTime

// Message is a claimed queue entry.
type Message struct {
	ID        uuid.UUID
	Campaign  uuid.UUID
	Lease     uuid.UUID
	Channel   string
	Recipient string
	Subject   string
	Body      string
	Attempts  int
	Throttles int
	Ambiguous bool
	TakenOver bool // its previous worker let the lease run out
	Crashes   int  // requests whose worker stopped before it could log an outcome
}

// errLeaseLost means that nothing was written, because the message belongs to
// another worker by now.
var errLeaseLost = errors.New("the lease was lost")

// Queue is the messages table seen as a work queue. Every write by a worker
// names its lease, so a worker that lost its lease cannot change anything.
type Queue struct{ DB *pgxpool.Pool }

// Claim leases up to n due messages. SKIP LOCKED keeps workers from blocking or
// double-claiming. A message still "sending" after its lease ran out belonged to
// a worker that died, possibly right after sending: it is marked ambiguous.
func (q Queue) Claim(ctx context.Context, channel string, n int) ([]Message, error) {
	rows, err := q.DB.Query(ctx, `
		WITH due AS (
			SELECT id, status FROM messages
			WHERE channel = $1 AND status IN ('queued', 'sending') AND due_at <= clock_timestamp()
			ORDER BY due_at LIMIT $2 FOR UPDATE SKIP LOCKED
		)
		UPDATE messages m
		SET ambiguous = m.ambiguous OR m.status = 'sending', status = 'sending', lease = $3,
		    due_at = clock_timestamp() + $4::interval, updated_at = now()
		FROM due WHERE m.id = due.id
		RETURNING m.id, m.campaign_id, m.lease, m.channel, m.recipient, m.subject, m.body, m.attempts, m.throttles, m.ambiguous, due.status = 'sending',
		          (SELECT count(*) FROM send_attempts a WHERE a.message_id = m.id AND a.outcome = 'in_flight')`,
		channel, n, uuid.New(), leaseTime)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Message])
}

type verdict int

const (
	proceed   verdict = iota
	lost              // another worker owns the message now
	noConsent         // the recipient withdrew consent
	paused            // the channel was paused after the slot was reserved
)

// Begin is the last gate before a request. In one statement it checks that the
// worker still owns the message, that the recipient still consents and that the
// channel is not paused, renews the lease and logs the attempt.
func (q Queue) Begin(ctx context.Context, m Message) (attempt int64, v verdict, err error) {
	err = q.DB.QueryRow(ctx, `
		WITH go AS (
			UPDATE messages m SET due_at = clock_timestamp() + $3::interval, updated_at = now()
			FROM users u, channel_limits l
			WHERE m.id = $1 AND m.lease = $2 AND m.status = 'sending'
			  AND u.id = m.user_id AND CASE m.channel WHEN 'sms' THEN u.sms_consent ELSE u.email_consent END
			  AND l.channel = m.channel AND l.paused_until <= clock_timestamp()
			RETURNING m.id, m.campaign_id, m.channel
		)
		INSERT INTO send_attempts (message_id, campaign_id, channel) SELECT id, campaign_id, channel FROM go RETURNING id`,
		m.ID, m.Lease, leaseTime).Scan(&attempt)
	if err == nil {
		return attempt, proceed, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, err
	}
	var owned, consent bool
	err = q.DB.QueryRow(ctx, `
		SELECT m.lease = $2 AND m.status = 'sending', CASE m.channel WHEN 'sms' THEN u.sms_consent ELSE u.email_consent END
		FROM messages m JOIN users u ON u.id = m.user_id WHERE m.id = $1`, m.ID, m.Lease).Scan(&owned, &consent)
	switch {
	case err != nil:
		return 0, 0, err
	case !owned:
		return 0, lost, nil
	case !consent:
		return 0, noConsent, nil
	default:
		return 0, paused, nil
	}
}

// Renew extends the lease of a message that is held back by a pause. It reports
// false if another worker owns the message by now.
func (q Queue) Renew(ctx context.Context, m Message) (bool, error) {
	tag, err := q.DB.Exec(ctx, `UPDATE messages SET due_at = clock_timestamp() + $3::interval, updated_at = now()
		WHERE id = $1 AND lease = $2 AND status = 'sending'`, m.ID, m.Lease, leaseTime)
	return tag.RowsAffected() == 1, err
}

// Cancel removes a logged attempt that was never made.
func (q Queue) Cancel(ctx context.Context, attempt int64) error {
	_, err := q.DB.Exec(ctx, `DELETE FROM send_attempts WHERE id = $1`, attempt)
	return err
}

// Log records how an attempt ended.
func (q Queue) Log(ctx context.Context, attempt int64, outcome, detail string) error {
	_, err := q.DB.Exec(ctx, `UPDATE send_attempts SET outcome = $2, detail = $3 WHERE id = $1`, attempt, outcome, detail)
	return err
}

// Settle moves a message to a final status. It returns errLeaseLost if the worker
// no longer owns the message.
func (q Queue) Settle(ctx context.Context, m Message, status, providerID, reason string) error {
	tag, err := q.DB.Exec(ctx, `
		UPDATE messages SET status = $3, provider_message_id = NULLIF($4, ''), last_error = $5,
		       attempts = $6, throttles = $7, ambiguous = $8, lease = NULL, updated_at = now()
		WHERE id = $1 AND lease = $2 AND status = 'sending'`,
		m.ID, m.Lease, status, providerID, reason, m.Attempts, m.Throttles, m.Ambiguous)
	return owned(tag, err)
}

// Requeue gives a message back, to be tried again after delay. It returns
// errLeaseLost if the worker no longer owns the message.
func (q Queue) Requeue(ctx context.Context, m Message, delay time.Duration, reason string) error {
	tag, err := q.DB.Exec(ctx, `
		UPDATE messages SET status = 'queued', due_at = clock_timestamp() + $3::interval, last_error = $4,
		       attempts = $5, throttles = $6, ambiguous = $7, lease = NULL, updated_at = now()
		WHERE id = $1 AND lease = $2 AND status = 'sending'`,
		m.ID, m.Lease, delay, reason, m.Attempts, m.Throttles, m.Ambiguous)
	return owned(tag, err)
}

func owned(tag pgconn.CommandTag, err error) error {
	if err == nil && tag.RowsAffected() == 0 {
		return errLeaseLost
	}
	return err
}

// Completed is a campaign that has just been closed.
type Completed struct {
	ID              uuid.UUID
	Seconds         float64 // since the messages were queued
	Messages, Sent  int
	Skipped, Failed int
	Unknown         int
}

// CompleteCampaigns closes campaigns that have no open messages left. When
// several workers try at once, each campaign is returned to only one of them.
func (q Queue) CompleteCampaigns(ctx context.Context) ([]Completed, error) {
	rows, err := q.DB.Query(ctx, `
		WITH done AS (
		UPDATE campaigns c SET status = 'completed', completed_at = now(), updated_at = now()
		WHERE status = 'sending' AND NOT EXISTS (
			SELECT 1 FROM messages m WHERE m.campaign_id = c.id AND m.status IN ('queued', 'sending'))
		RETURNING c.id, c.completed_at - COALESCE(c.started_at, c.completed_at) AS took)
		SELECT d.id, extract(epoch FROM d.took)::float8, count(m.id), count(*) FILTER (WHERE m.status = 'sent'),
		       count(*) FILTER (WHERE m.status = 'skipped'), count(*) FILTER (WHERE m.status = 'failed'), count(*) FILTER (WHERE m.status = 'unknown')
		FROM done d LEFT JOIN messages m ON m.campaign_id = d.id GROUP BY d.id, d.took`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Completed])
}
