package delivery

import (
	"math"
	"net/http"
	"testing"
	"time"
)

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	date := func(d time.Duration) string { return now.Add(d).Format(http.TimeFormat) }
	cases := map[string]struct {
		value, server string
		want          time.Duration
		ok            bool
	}{
		"seconds":             {"7", "", 7 * time.Second, true},
		"zero":                {"0", "", 0, true},
		"date":                {date(90 * time.Second), "", 90 * time.Second, true},
		"date in the past":    {date(-time.Minute), "", 0, true},
		"date, skewed server": {date(time.Hour + 3*time.Second), date(time.Hour), 3 * time.Second, true},
		"missing":             {"", "", 0, false},
		"negative":            {"-1", "", 0, false},
		"garbage":             {"soon", "", 0, false},
		"above the limit":     {"86400", "", 24 * time.Hour, true},
		"too large a number":  {"99999999999999999999", "", math.MaxInt64 / time.Second * time.Second, true},
		"too small a number":  {"-99999999999999999999", "", 0, false},
	}
	for name, c := range cases {
		h := http.Header{}
		h.Set("Retry-After", c.value)
		if c.server != "" {
			h.Set("Date", c.server)
		}
		if got, ok := retryAfter(h, now); got != c.want || ok != c.ok {
			t.Errorf("%s: got %v %v, want %v %v", name, got, ok, c.want, c.ok)
		}
	}
}

func TestBackoffGrowsAndIsCapped(t *testing.T) {
	for n, full := range map[int]time.Duration{1: time.Second, 2: 2 * time.Second, 4: 8 * time.Second, 7: time.Minute, 100: time.Minute} {
		for range 100 {
			if d := backoff(n); d < full/2 || d >= full {
				t.Fatalf("backoff(%d) = %v, want within [%v, %v)", n, d, full/2, full)
			}
		}
	}
}
