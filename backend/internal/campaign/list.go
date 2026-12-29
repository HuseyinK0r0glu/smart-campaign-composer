package campaign

import (
	"context"
	"fmt"

	"campaign-composer/internal/contract"

	"github.com/jackc/pgx/v5"
)

// ListOptions narrows and orders the list. The zero value is the first page of
// everything, newest first.
type ListOptions struct {
	Status contract.CampaignStatus // empty: any
	Search string                  // part of the brief, in any case
	Days   int                     // created in the last n days; 0: any time
	Sort   contract.CampaignSort   // anything unknown means date
	Asc    bool
	Page   int
}

const listPageSize = 25

// listOrders are the only texts that reach ORDER BY. Statuses are ordered by how
// much they need the marketer, not by the alphabet.
var listOrders = map[contract.CampaignSort]string{
	contract.CampaignSortDate:     "c.created_at",
	contract.CampaignSortBrief:    "lower(c.brief)",
	contract.CampaignSortStatus:   "array_position(ARRAY['needs_input','draft','failed','composing','scheduled','sending','completed'], c.status::text)",
	contract.CampaignSortMessages: "m.total",
}

const listFilter = `($1 = '' OR strpos(lower(c.brief), lower($1)) > 0) AND ($2 = 0 OR c.created_at > now() - $2 * interval '1 day')`

func (s Store) List(ctx context.Context, o ListOptions) (contract.CampaignList, error) {
	p := contract.CampaignList{Campaigns: []contract.CampaignSummary{}, Counts: map[string]int{}, PageSize: listPageSize}
	if err := s.failAbandoned(ctx, nil); err != nil {
		return p, err
	}
	rows, err := s.DB.Query(ctx, `SELECT c.status, count(*) FROM campaigns c WHERE `+listFilter+` GROUP BY 1`, o.Search, o.Days)
	if err != nil {
		return p, err
	}
	var status string
	var n int
	if _, err := pgx.ForEachRow(rows, []any{&status, &n}, func() error { p.Counts[status] = n; return nil }); err != nil {
		return p, err
	}
	order, ok := listOrders[o.Sort]
	if !ok {
		order = listOrders[contract.CampaignSortDate]
	}
	direction := "DESC"
	if o.Asc {
		direction = "ASC"
	}
	rows, err = s.DB.Query(ctx, fmt.Sprintf(`
		SELECT c.id, c.brief, c.status, c.created_at, c.scheduled_at, m.total, m.sent
		FROM campaigns c
		CROSS JOIN LATERAL (SELECT count(*) AS total, count(*) FILTER (WHERE status = 'sent') AS sent
		                    FROM messages WHERE campaign_id = c.id) m
		WHERE %s AND ($3 = '' OR c.status = $3)
		ORDER BY %s %s, c.created_at DESC, c.id LIMIT $4 OFFSET $5`, listFilter, order, direction),
		o.Search, o.Days, o.Status, listPageSize, o.Page*listPageSize)
	if err != nil {
		return p, err
	}
	p.Campaigns, err = pgx.AppendRows(p.Campaigns, rows, func(row pgx.CollectableRow) (c contract.CampaignSummary, err error) {
		err = row.Scan(&c.Id, &c.Brief, &c.Status, &c.CreatedAt, &c.ScheduledAt, &c.Total, &c.Sent)
		return c, err
	})
	return p, err
}
