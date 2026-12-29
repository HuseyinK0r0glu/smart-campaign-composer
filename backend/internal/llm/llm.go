// Package llm is the boundary to the language model. Two implementations exist:
// Claude (real API) and Mock (deterministic, offline). Both return raw JSON text,
// so everything that makes the output trustworthy runs identically for both.
package llm

import (
	"context"
	"errors"

	"campaign-composer/internal/content"
)

// Task identifies what a request is for. The Mock uses it to pick a behaviour.
type Task string

const (
	TaskSegment Task = "segment"
	TaskContent Task = "content"
)

// Request is a single structured-output call.
type Request struct {
	Task   Task
	Lang   string        // language for text aimed at the marketer; the prompt says so too
	Texts  []content.Key // the texts to write, for TaskContent
	System string
	User   string
	Schema map[string]any
}

// Client generates a JSON document. onText, if set, receives the raw text as it
// is produced. The returned text is untrusted.
type Client interface {
	Name() string
	Generate(ctx context.Context, req Request, onText func(string)) (string, error)
}

var (
	// ErrRefused means the model declined to answer.
	ErrRefused = errors.New("the model declined the request")
	// ErrIncomplete means the output was cut off or did not match the schema.
	ErrIncomplete = errors.New("the model response is incomplete")
)
