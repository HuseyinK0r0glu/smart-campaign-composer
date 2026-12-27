package campaign

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Summary is a row of the campaign list.
type Summary struct {
	ID        uuid.UUID `json:"id"`
	Brief     string    `json:"brief"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	Total     int       `json:"total"`
	Sent      int       `json:"sent"`
}

// ListOptions narrows and orders the list. The zero value is the first page of
// everything, newest first.
type ListOptions struct {
	Status string // empty: any
	Search string // part of the brief, in any case
	Days   int    // created in the last n days; 0: any time
	Sort   string // a key of listOrders; anything else means date
	Asc    bool
	Page   int
}

// ListPage is one page of the list. Counts is per status, for the same search and
// period but regardless of the chosen status, so the UI can offer the others.
type ListPage struct {
	Campaigns []Summary      `json:"campaigns"`
	Counts    map[string]int `json:"counts"`
	PageSize  int            `json:"page_size"`
}

const listPageSize = 25

// listOrders are the only texts that reach ORDER BY. Statuses are ordered by how
// much they need the marketer, not by the alphabet.
var listOrders = map[string]string{
	"date":     "c.created_at",
	"brief":    "lower(c.brief)",
	"status":   "array_position(ARRAY['needs_input','draft','failed','composing','sending','completed'], c.status::text)",
	"messages": "m.total",
}

const listFilter = `($1 = '' OR strpos(lower(c.brief), lower($1)) > 0) AND ($2 = 0 OR c.created_at > now() - $2 * interval '1 day')`

func (s Store) List(ctx context.Context, o ListOptions) (ListPage, error) {
	p := ListPage{Campaigns: []Summary{}, Counts: map[string]int{}, PageSize: listPageSize}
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
		order = listOrders["date"]
	}
	direction := "DESC"
	if o.Asc {
		direction = "ASC"
	}
	rows, err = s.DB.Query(ctx, fmt.Sprintf(`
		SELECT c.id, c.brief, c.status, c.created_at, m.total, m.sent
		FROM campaigns c
		CROSS JOIN LATERAL (SELECT count(*) AS total, count(*) FILTER (WHERE status = 'sent') AS sent
		                    FROM messages WHERE campaign_id = c.id) m
		WHERE %s AND ($3 = '' OR c.status = $3)
		ORDER BY %s %s, c.created_at DESC, c.id LIMIT $4 OFFSET $5`, listFilter, order, direction),
		o.Search, o.Days, o.Status, listPageSize, o.Page*listPageSize)
	if err != nil {
		return p, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Summary])
	if len(list) > 0 {
		p.Campaigns = list
	}
	return p, err
}
