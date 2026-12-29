package campaign

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"campaign-composer/internal/content"
	"campaign-composer/internal/contract"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// A scheduled campaign has no messages yet; its row is all there is. Starting
// and cancelling both take the lock on that row and then look at its status, so
// exactly one of them wins, whatever the number of workers. A worker that dies
// while starting rolls back, and another one starts the campaign.

// Cancel takes a scheduled campaign back to a draft. The new version keeps a
// late repeat of the approval from scheduling it again.
func (s Store) Cancel(ctx context.Context, id uuid.UUID, version int) error {
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		c, err := get(ctx, tx, id, "FOR UPDATE")
		if err != nil {
			return err
		}
		switch {
		case c.Status == Sending || c.Status == Completed:
			return ErrStarted
		case c.Status == Draft && c.Version == version+1: // a repeated cancellation
			return nil
		case c.Status != Scheduled:
			return ErrState
		case c.Version != version:
			return ErrVersion
		}
		return backToDraft(ctx, tx, id, nil)
	})
	if err != nil {
		slog.InfoContext(ctx, "cancellation not accepted", "campaign", id, "version", version, "reason", err)
	} else {
		slog.InfoContext(ctx, "scheduled campaign cancelled", "campaign", id, "version", version)
	}
	return err
}

func backToDraft(ctx context.Context, tx pgx.Tx, id uuid.UUID, problem *contract.StartProblem) error {
	_, err := tx.Exec(ctx, `UPDATE campaigns SET status = 'draft', version = version + 1, scheduled_at = NULL, approved_at = NULL,
		start_problem = $2, updated_at = now() WHERE id = $1`, id, problem)
	return err
}

// StartDue starts the scheduled campaigns whose time has come. Every worker
// calls it; a campaign another worker is starting is skipped. One campaign that
// cannot be started does not hold up the others: it is tried again next time.
func (s Store) StartDue(ctx context.Context) error {
	rows, err := s.DB.Query(ctx, `SELECT id FROM campaigns WHERE status = 'scheduled' AND scheduled_at <= clock_timestamp() ORDER BY scheduled_at`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	var failed []error
	for _, id := range ids {
		failed = append(failed, s.start(ctx, id))
	}
	return errors.Join(failed...)
}

// start computes the audience of this moment and queues the messages. If there
// is nobody left, or a text breaks a rule for somebody who joined the audience
// since approval, nothing is sent and the marketer gets the draft back.
func (s Store) start(ctx context.Context, id uuid.UUID) error {
	var queued map[string]int
	var problem contract.StartProblem
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		c, err := get(ctx, tx, id, "AND status = 'scheduled' AND scheduled_at <= clock_timestamp() FOR UPDATE SKIP LOCKED")
		if errors.Is(err, ErrNotFound) {
			return nil // cancelled, or another worker has it
		}
		if err != nil {
			return err
		}
		recipients, err := prepare(ctx, tx, c)
		var invalid InvalidError
		switch {
		case err == nil:
			queued, err = queue(ctx, tx, c, recipients)
			return err
		case errors.Is(err, ErrNobody):
			problem = contract.StartProblemNobody
		case errors.As(err, &invalid):
			problem = contract.StartProblemContent
		default:
			return err
		}
		return backToDraft(ctx, tx, id, &problem)
	})
	switch {
	case err != nil:
		return fmt.Errorf("campaign %s: %w", id, err)
	case problem != "":
		slog.WarnContext(ctx, "scheduled campaign not started, back to draft", "campaign", id, "problem", problem)
	case queued != nil:
		slog.InfoContext(ctx, "scheduled campaign started, messages queued", "campaign", id, "sms", queued[content.SMS], "email", queued[content.Email])
	}
	return nil
}
