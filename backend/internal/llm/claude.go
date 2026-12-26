package llm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"campaign-composer/internal/i18n"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Claude calls the Claude API with structured outputs over a streaming request.
type Claude struct {
	client anthropic.Client
	model  string
}

// NewClaude creates a client. Extra options are used by tests (e.g. base URL).
// The SDK already retries 429, 5xx and connection errors with backoff.
func NewClaude(apiKey, model string, opts ...option.RequestOption) *Claude {
	opts = append([]option.RequestOption{
		option.WithAPIKey(apiKey),
		option.WithMaxRetries(2),
		option.WithRequestTimeout(60 * time.Second),
	}, opts...)
	return &Claude{client: anthropic.NewClient(opts...), model: model}
}

func (c *Claude) Name() string { return c.model }

func (c *Claude) Generate(ctx context.Context, req Request, onText func(string)) (string, error) {
	params := anthropic.BetaMessageNewParams{
		Model:     c.model,
		MaxTokens: 16000,
		System:    []anthropic.BetaTextBlockParam{{Text: req.System}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(req.User))},
		OutputConfig: anthropic.BetaOutputConfigParam{
			Effort: anthropic.BetaOutputConfigEffortLow,
			Format: anthropic.BetaJSONOutputFormatParam{Schema: req.Schema},
		},
		// If a safety classifier declines the request, the API re-serves it with
		// a fallback model instead of returning a refusal.
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
	}
	stream := c.client.Beta.Messages.NewStreaming(ctx, params)
	defer stream.Close()
	var text strings.Builder
	var stop anthropic.BetaStopReason
	for stream.Next() {
		switch ev := stream.Current().AsAny().(type) {
		case anthropic.BetaRawContentBlockDeltaEvent:
			if d, ok := ev.Delta.AsAny().(anthropic.BetaTextDelta); ok {
				text.WriteString(d.Text)
				if onText != nil {
					onText(d.Text)
				}
			}
		case anthropic.BetaRawMessageDeltaEvent:
			stop = ev.Delta.StopReason
		}
	}
	if err := stream.Err(); err != nil {
		return "", explain(err)
	}
	switch stop {
	case anthropic.BetaStopReasonEndTurn:
		return text.String(), nil
	case anthropic.BetaStopReasonRefusal:
		return "", ErrRefused
	default:
		return "", fmt.Errorf("%w (%s)", ErrIncomplete, stop)
	}
}

// APIError is a failed API call. Error returns a message for the marketer; the
// cause is available through Unwrap for the logs.
type APIError struct {
	Message *i18n.Msg
	Cause   error
}

func (e *APIError) Error() string { return e.Message.Error() }
func (e *APIError) Unwrap() error { return e.Cause }

func explain(err error) error {
	msg := i18n.New("could not reach Claude, try again")
	var api *anthropic.Error
	if errors.As(err, &api) {
		switch api.StatusCode {
		case 401, 403:
			msg = i18n.New("the Claude API key is invalid or not authorized, check ANTHROPIC_API_KEY")
		case 429, 529:
			msg = i18n.New("Claude is busy right now, try again in a moment")
		default:
			msg = i18n.New("the Claude request failed (HTTP %d)", api.StatusCode)
		}
	}
	return &APIError{msg, err}
}
