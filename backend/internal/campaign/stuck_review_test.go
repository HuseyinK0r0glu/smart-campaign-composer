package campaign

import (
	"testing"
	"time"

	"campaign-composer/internal/db/dbtest"
)

// The API stopped while preparing a campaign, and nobody has opened it since.
func TestListShowsAnAbandonedCampaignAsFailed(t *testing.T) {
	pool := dbtest.New(t)
	s := Store{pool}
	stuck, err := s.Create(ctx, New{Brief: "abandoned", LLM: "mock"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE campaigns SET updated_at = now() - $2::interval WHERE id = $1`, stuck, composeTimeout+time.Minute); err != nil {
		t.Fatal(err)
	}
	running, err := s.Create(ctx, New{Brief: "still being prepared", LLM: "mock"})
	if err != nil {
		t.Fatal(err)
	}

	// the filter first, so that this is the first read after the timeout
	failed, err := s.List(ctx, ListOptions{Status: Failed})
	if err != nil {
		t.Fatal(err)
	}
	if len(failed.Campaigns) != 1 || failed.Campaigns[0].Id != stuck {
		t.Errorf("filter failed: %+v", failed.Campaigns)
	}
	if failed.Counts[string(Failed)] != 1 || failed.Counts[string(Composing)] != 1 {
		t.Errorf("counts: %v", failed.Counts)
	}
	composing, err := s.List(ctx, ListOptions{Status: Composing})
	if err != nil {
		t.Fatal(err)
	}
	if len(composing.Campaigns) != 1 || composing.Campaigns[0].Id != running {
		t.Errorf("a campaign within the timeout must stay: %+v", composing.Campaigns)
	}
}
