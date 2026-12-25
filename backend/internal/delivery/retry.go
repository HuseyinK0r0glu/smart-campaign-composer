package delivery

import (
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	backoffBase = time.Second
	backoffCap  = time.Minute
)

// backoff returns the wait after the n-th failed attempt (n >= 1): exponential
// with jitter, so that messages that failed together do not retry together.
func backoff(n int) time.Duration {
	d := min(backoffBase<<min(n-1, 10), backoffCap)
	return d/2 + rand.N(d/2)
}

// retryAfter parses the Retry-After header, which may hold seconds or an HTTP
// date. A date is compared with the response's own Date header when there is
// one, so clock skew between us and the provider does not matter.
func retryAfter(h http.Header, now time.Time) (time.Duration, bool) {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if secs, err := strconv.Atoi(v); err == nil {
		if secs < 0 {
			return 0, false
		}
		return time.Duration(min(secs, 24*3600)) * time.Second, true
	}
	at, err := http.ParseTime(v)
	if err != nil {
		return 0, false
	}
	if server, err := http.ParseTime(h.Get("Date")); err == nil {
		now = server
	}
	return min(max(at.Sub(now), 0), 24*time.Hour), true
}
