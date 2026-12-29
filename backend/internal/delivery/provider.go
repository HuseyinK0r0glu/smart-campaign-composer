package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const providerTimeout = 5 * time.Second

// Outcomes of a send request.
const (
	outcomeSent      = "sent"
	outcomeThrottled = "throttled" // 429: definitely not accepted
	outcomeRejected  = "rejected"  // other 4xx: definitely not accepted, retrying is pointless
	outcomeError     = "error"     // 5xx: may or may not have been accepted
	outcomeNoAnswer  = "no_answer" // timeout or broken connection: may or may not have been accepted
)

type result struct {
	outcome    string
	providerID string
	detail     string        // a code; the UI words it in the reader's language
	retryAfter time.Duration // at most maxRetryAfter
	asked      time.Duration // what the header said
	hasRetry   bool
}

// Provider is the HTTP client for the SMS/e-mail provider.
type Provider struct {
	URL    string
	Client *http.Client
}

// NewProvider creates a client that keeps enough idle connections for a worker.
func NewProvider(url string) Provider {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConnsPerHost = 2 * concurrency
	return Provider{URL: url, Client: &http.Client{Timeout: providerTimeout, Transport: t}}
}

// Send makes one attempt. The message id is the idempotency key: it is the same
// for every attempt, so the provider delivers at most once however often we ask.
func (p Provider) Send(ctx context.Context, m Message) result {
	body, err := json.Marshal(map[string]string{"campaign": m.Campaign.String(), "to": m.Recipient, "subject": m.Subject, "body": m.Body})
	if err != nil {
		return result{outcome: outcomeRejected, detail: err.Error()}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.URL+"/v1/"+m.Channel+"/messages", bytes.NewReader(body))
	if err != nil {
		return result{outcome: outcomeRejected, detail: err.Error()}
	}
	// net/http silently resends a request that has an Idempotency-Key when the
	// connection breaks. That request would skip the rate limiter and the attempt
	// log. Without GetBody it cannot; retrying is this package's decision.
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", m.ID.String())
	resp, err := p.Client.Do(req)
	if err != nil {
		return result{outcome: outcomeNoAnswer, detail: "no_answer"}
	}
	defer resp.Body.Close()
	detail := fmt.Sprintf("http_%d", resp.StatusCode)
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		d, ok := retryAfter(resp.Header, time.Now())
		return result{outcome: outcomeThrottled, detail: detail, retryAfter: min(d, maxRetryAfter), asked: d, hasRetry: ok}
	case resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode >= 500:
		d, ok := retryAfter(resp.Header, time.Now())
		return result{outcome: outcomeError, detail: detail, retryAfter: min(d, maxRetryAfter), asked: d, hasRetry: ok}
	case resp.StatusCode >= 300:
		return result{outcome: outcomeRejected, detail: detail}
	}
	var accepted struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&accepted); err != nil {
		return result{outcome: outcomeNoAnswer, detail: "cut_off"}
	}
	return result{outcome: outcomeSent, providerID: accepted.ID}
}

// Lookup asks whether the provider has accepted a message. It never sends.
func (p Provider) Lookup(ctx context.Context, m Message) (id string, found bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL+"/v1/messages/"+m.ID.String(), nil)
	if err != nil {
		return "", false, err
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return "", false, nil
	case http.StatusOK:
		var got struct {
			ID string `json:"id"`
		}
		err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&got)
		return got.ID, err == nil, err
	default:
		return "", false, fmt.Errorf("lookup: HTTP %d", resp.StatusCode)
	}
}
