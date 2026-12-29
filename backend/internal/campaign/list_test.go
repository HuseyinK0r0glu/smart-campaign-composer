package campaign

import (
	"slices"
	"testing"

	"campaign-composer/internal/contract"
	"campaign-composer/internal/db/dbtest"
)

func TestListFiltersAndSorts(t *testing.T) {
	pool := dbtest.New(t)
	s := Store{DB: pool}
	add := func(brief string, status contract.CampaignStatus, daysAgo, messages int) {
		t.Helper()
		id, err := s.Create(t.Context(), New{Brief: brief, LLM: "mock"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(t.Context(), `UPDATE campaigns SET status = $2, created_at = now() - $3 * interval '1 day' WHERE id = $1`, id, status, daysAgo); err != nil {
			t.Fatal(err)
		}
		for range messages {
			user := dbtest.User(t, pool, "Ali", "Izmir", true, true)
			if _, err := pool.Exec(t.Context(), `INSERT INTO messages (id, campaign_id, user_id, channel, recipient, language, subject, body)
				VALUES (gen_random_uuid(), $1, $2, 'sms', '', 'en', '', 'x')`, id, user); err != nil {
				t.Fatal(err)
			}
		}
	}
	add("Bursa news", Completed, 0, 1)
	add("Ankara 100% off", NeedsInput, 3, 0)
	add("Coupon", Completed, 40, 2)
	add("Draft for Ankara", Draft, 10, 0)

	for _, tc := range []struct {
		name string
		o    ListOptions
		want []string
	}{
		{"newest first by default", ListOptions{}, []string{"Bursa news", "Ankara 100% off", "Draft for Ankara", "Coupon"}},
		{"oldest first", ListOptions{Sort: "date", Asc: true}, []string{"Coupon", "Draft for Ankara", "Ankara 100% off", "Bursa news"}},
		{"what needs attention first, then newest", ListOptions{Sort: "status", Asc: true}, []string{"Ankara 100% off", "Draft for Ankara", "Bursa news", "Coupon"}},
		{"by brief", ListOptions{Sort: "brief", Asc: true}, []string{"Ankara 100% off", "Bursa news", "Coupon", "Draft for Ankara"}},
		{"most messages", ListOptions{Sort: "messages"}, []string{"Coupon", "Bursa news", "Ankara 100% off", "Draft for Ankara"}},
		{"one status", ListOptions{Status: Completed}, []string{"Bursa news", "Coupon"}},
		{"period", ListOptions{Days: 7}, []string{"Bursa news", "Ankara 100% off"}},
		{"search ignores case", ListOptions{Search: "ankara"}, []string{"Ankara 100% off", "Draft for Ankara"}},
		{"search has no wildcards", ListOptions{Search: "%"}, []string{"Ankara 100% off"}},
		{"an unknown order is not SQL", ListOptions{Sort: "c.id; DROP TABLE messages"}, []string{"Bursa news", "Ankara 100% off", "Draft for Ankara", "Coupon"}},
		{"past the end", ListOptions{Page: 1}, []string{}},
	} {
		p, err := s.List(t.Context(), tc.o)
		if err != nil {
			t.Fatal(tc.name, err)
		}
		got := []string{}
		for _, c := range p.Campaigns {
			got = append(got, c.Brief)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	p, _ := s.List(t.Context(), ListOptions{Status: Draft, Search: "ankara"})
	if p.Counts[string(NeedsInput)] != 1 || p.Counts[string(Draft)] != 1 || p.Counts[string(Completed)] != 0 {
		t.Error("counts must follow the search but not the status:", p.Counts)
	}
}
