package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// fakeAPI speaks the Messages streaming wire format, so the real SDK client is
// exercised without a key.
func fakeAPI(t *testing.T, stop string, chunks []string, gotBody *map[string]any) *Claude {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gotBody != nil {
			_ = json.NewDecoder(r.Body).Decode(gotBody)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		send := func(event string, data any) {
			b, _ := json.Marshal(data)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		}
		type m = map[string]any
		send("message_start", m{"type": "message_start", "message": m{"id": "msg_1", "type": "message", "role": "assistant",
			"model": "claude-opus-5-6", "content": []any{}, "usage": m{"input_tokens": 1, "output_tokens": 0}}})
		send("content_block_start", m{"type": "content_block_start", "index": 0, "content_block": m{"type": "text", "text": ""}})
		for _, c := range chunks {
			send("content_block_delta", m{"type": "content_block_delta", "index": 0, "delta": m{"type": "text_delta", "text": c}})
		}
		send("content_block_stop", m{"type": "content_block_stop", "index": 0})
		send("message_delta", m{"type": "message_delta", "delta": m{"stop_reason": stop}, "usage": m{"output_tokens": 5}})
		send("message_stop", m{"type": "message_stop"})
	}))
	t.Cleanup(srv.Close)
	return NewClaude("test-key", "claude-opus-5-6", option.WithBaseURL(srv.URL), option.WithMaxRetries(0))
}

func TestClaudeStreamsStructuredOutput(t *testing.T) {
	var body map[string]any
	c := fakeAPI(t, "end_turn", []string{`{"a":`, `"ş"}`}, &body)
	var streamed strings.Builder
	got, err := c.Generate(context.Background(), Request{System: "sys", User: "usr", Schema: map[string]any{"type": "object"}},
		func(s string) { streamed.WriteString(s) })
	if err != nil {
		t.Fatal(err)
	}
	if got != `{"a":"ş"}` || streamed.String() != got {
		t.Fatalf("got %q, streamed %q", got, streamed.String())
	}
	raw, _ := json.Marshal(body)
	for _, want := range []string{`"type":"json_schema"`, `"stream":true`, `"model":"claude-opus-5-6"`, `"fallbacks":"default"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("request lacks %s: %s", want, raw)
		}
	}
}

func TestClaudeNeverReturnsPartialOutput(t *testing.T) {
	for stop, want := range map[string]error{
		"refusal": ErrRefused, "max_tokens": ErrIncomplete, "schema_enforcement_failed": ErrIncomplete,
	} {
		out, err := fakeAPI(t, stop, []string{`{"a":`}, nil).Generate(context.Background(), Request{Schema: map[string]any{}}, nil)
		if !errors.Is(err, want) || out != "" {
			t.Errorf("%s: out=%q err=%v", stop, out, err)
		}
	}
}

func TestClaudeExplainsBadKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(401)
		fmt.Fprint(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`)
	}))
	defer srv.Close()
	_, err := NewClaude("bad", "m", option.WithBaseURL(srv.URL)).Generate(context.Background(), Request{Schema: map[string]any{}}, nil)
	if err == nil || !strings.Contains(err.Error(), "anahtarı geçersiz") {
		t.Fatalf("got %v", err)
	}
}
