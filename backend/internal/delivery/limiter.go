package delivery

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Send-rate budget per channel. Slots are slotInterval apart in database time and
// shared by all workers, and a slot may be used up to maxLate after it is due.
// The requests in any one-second window therefore hold slots from a window of at
// most 1.1 s, which is at most 1.1*90 + 1 = 100. Handing out slots at 100/s
// would break the limit as soon as one worker woke up late.
const (
	slotsPerSecond = 90
	slotInterval   = time.Second / slotsPerSecond
	maxLate        = 100 * time.Millisecond
)

// Limiter hands out send slots. Its state is one database row per channel, so
// the limit holds for any number of worker processes.
type Limiter struct{ DB *pgxpool.Pool }

// Slot is the right to make one request.
type Slot struct {
	Due      time.Time // local time from which the slot may be used
	deadline time.Time
}

// Expired reports that the slot is too old to use without risking the limit.
func (s Slot) Expired() bool { return time.Now().After(s.deadline) }

// Reserve takes the next free slot of the channel.
func (l Limiter) Reserve(ctx context.Context, channel string) (Slot, error) {
	asked := time.Now()
	var wait float64
	// clock_timestamp, not now(): the row lock may have been waited for.
	err := l.DB.QueryRow(ctx, `
		UPDATE channel_limits
		SET next_slot = GREATEST(next_slot, paused_until, clock_timestamp()) + $2::float8 * interval '1 second'
		WHERE channel = $1
		RETURNING GREATEST(0, extract(epoch FROM next_slot - $2::float8 * interval '1 second' - clock_timestamp()))::float8`,
		channel, slotInterval.Seconds()).Scan(&wait)
	if err != nil {
		return Slot{}, err
	}
	// The answer was computed somewhere between asked and now. Due uses the late
	// end (never early), deadline the early end (never too late).
	d := time.Duration(wait * float64(time.Second))
	return Slot{Due: time.Now().Add(d), deadline: asked.Add(d + maxLate)}, nil
}

// Pause stops the channel for all workers, after a 429.
func (l Limiter) Pause(ctx context.Context, channel string, d time.Duration) error {
	_, err := l.DB.Exec(ctx, `UPDATE channel_limits
		SET paused_until = GREATEST(paused_until, clock_timestamp() + $2::float8 * interval '1 second') WHERE channel = $1`,
		channel, d.Seconds())
	return err
}
