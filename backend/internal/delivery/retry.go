package delivery

import (
	"errors"
	"math"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	backoffBase = time.Second
	backoffCap  = time.Minute

	// maxRetryAfter is the longest wait a provider can ask for. The limit is per
	// second, so honest waits are seconds or minutes; one wrong header must not stop
	// a channel for longer than this.
	maxRetryAfter = time.Hour
)

// backoff returns the wait after the n-th failed attempt (n >= 1): exponential
// with jitter, so that messages that failed together do not retry together.
func backoff(n int) time.Duration {
	d := min(backoffBase<<min(n-1, 10), backoffCap)
	return d/2 + rand.N(d/2)
}

// retryAfter parses the Retry-After header, which may hold seconds or an HTTP
// date. A date is compared with the response's own Date header when there is
// one, so clock skew between us and the provider does not matter. The result is
// what the provider asked for; the caller applies maxRetryAfter.
func retryAfter(h http.Header, now time.Time) (time.Duration, bool) {
	v := strings.TrimSpace(h.Get("Retry-After"))
	secs, err := strconv.ParseInt(v, 10, 64)
	if err == nil || errors.Is(err, strconv.ErrRange) { // out of range: secs is the nearest number
		if secs < 0 {
			return 0, false
		}
		return time.Duration(min(secs, int64(math.MaxInt64/time.Second))) * time.Second, true
	}
	at, err := http.ParseTime(v)
	if err != nil {
		return 0, false
	}
	if server, err := http.ParseTime(h.Get("Date")); err == nil {
		now = server
	}
	return max(at.Sub(now), 0), true
}
