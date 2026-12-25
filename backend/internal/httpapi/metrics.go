package httpapi

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

var (
	messagesDesc = prometheus.NewDesc("campaign_messages", "Messages by channel and status.", []string{"channel", "status"}, nil)
	lagDesc      = prometheus.NewDesc("campaign_queue_lag_seconds", "How long the oldest due message has been waiting.", []string{"channel"}, nil)
)

// QueueCollector reports queue state from the database at scrape time, so the
// numbers cover all workers.
type QueueCollector struct{ DB *pgxpool.Pool }

func (QueueCollector) Describe(ch chan<- *prometheus.Desc) { ch <- messagesDesc; ch <- lagDesc }

func (q QueueCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var channel, status string
	var v float64
	rows, err := q.DB.Query(ctx, `SELECT channel, status, count(*)::float8 FROM messages GROUP BY 1, 2`)
	if err == nil {
		_, err = pgx.ForEachRow(rows, []any{&channel, &status, &v}, func() error {
			ch <- prometheus.MustNewConstMetric(messagesDesc, prometheus.GaugeValue, v, channel, status)
			return nil
		})
	}
	if err != nil {
		ch <- prometheus.NewInvalidMetric(messagesDesc, err)
		return
	}
	rows, err = q.DB.Query(ctx, `
		SELECT l.channel, COALESCE((SELECT GREATEST(0, extract(epoch FROM now() - min(m.due_at))) FROM messages m
			WHERE m.channel = l.channel AND m.status IN ('queued', 'sending')), 0)::float8 FROM channel_limits l`)
	if err == nil {
		_, err = pgx.ForEachRow(rows, []any{&channel, &v}, func() error {
			ch <- prometheus.MustNewConstMetric(lagDesc, prometheus.GaugeValue, v, channel)
			return nil
		})
	}
	if err != nil {
		ch <- prometheus.NewInvalidMetric(lagDesc, err)
	}
}
