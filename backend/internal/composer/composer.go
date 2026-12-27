// Package composer turns a brief into a validated audience rule and message
// drafts. It owns the prompts and treats all model output as untrusted.
package composer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"campaign-composer/internal/content"
	"campaign-composer/internal/i18n"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/segment"
)

const (
	decisionOK      = "ok"
	decisionClarify = "needs_clarification"
	decisionRefuse  = "refuse"

	minBrief = 10
	maxBrief = 1000
	attempts = 2 // one generation plus one repair
)

// ErrInvalidOutput means the model's answer failed validation even after a repair.
var ErrInvalidOutput = i18n.New("the AI could not produce a valid result, make the brief a little clearer and try again")

// Analysis is the validated reading of a brief.
type Analysis struct {
	Decision string       `json:"decision"`
	Message  string       `json:"message"`
	Rule     segment.Rule `json:"rule"`
	Channels []string     `json:"channels"`
	Language string       `json:"language"` // of the copy; decides how a missing name is filled
	Offer    string       `json:"offer"`
	Tone     string       `json:"tone"`
	Notes    []string     `json:"notes"`
}

// OK reports whether the brief produced a usable audience.
func (a Analysis) OK() bool { return a.Decision == decisionOK }

type Composer struct{ LLM llm.Client }

func (c Composer) generate(ctx context.Context, req llm.Request, onText func(string)) (string, error) {
	start := time.Now()
	out, err := c.LLM.Generate(ctx, req, onText)
	log := []any{"task", req.Task, "model", c.LLM.Name(), "took", time.Since(start).Round(time.Millisecond)}
	if err != nil {
		slog.WarnContext(ctx, "model gave no usable answer", append(log, "err", err)...)
	} else {
		slog.DebugContext(ctx, "model answered", append(log, "bytes", len(out))...)
	}
	return out, err
}

// CleanBrief validates the marketer's input and strips control characters.
func CleanBrief(s string) (string, error) {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' {
			return -1
		}
		return r
	}, s))
	if n := utf8.RuneCountInString(s); n < minBrief || n > maxBrief {
		return "", i18n.New("the brief must be between %d and %d characters", minBrief, maxBrief)
	}
	return s, nil
}

// Analyze extracts the audience rule from the brief. The brief can be in either
// language; lang is the one the marketer reads.
func (c Composer) Analyze(ctx context.Context, brief, lang string) (Analysis, error) {
	user := segmentUser(brief, lang)
	req := llm.Request{Task: llm.TaskSegment, Lang: lang, System: segmentSystem, User: user, Schema: segmentSchema()}
	for range attempts {
		out, err := c.generate(ctx, req, nil)
		if errors.Is(err, llm.ErrIncomplete) {
			continue
		}
		if err != nil {
			return Analysis{}, err
		}
		a, err := parseAnalysis(out)
		if err == nil {
			return a, nil
		}
		slog.WarnContext(ctx, "audience rule rejected by validation", "reason", err)
		req.User = withRepair(user, out, []string{err.Error()})
	}
	return Analysis{}, ErrInvalidOutput
}

func parseAnalysis(out string) (Analysis, error) {
	var a Analysis
	if err := decodeStrict(out, &a); err != nil {
		return a, err
	}
	switch a.Decision {
	case decisionClarify, decisionRefuse:
		if strings.TrimSpace(a.Message) == "" {
			return a, errors.New("message cannot be empty")
		}
		a.Rule = segment.Rule{}
		return a, nil
	case decisionOK:
	default:
		return a, fmt.Errorf("invalid decision %q", a.Decision)
	}
	if !slices.Contains(i18n.Languages, a.Language) {
		return a, fmt.Errorf("invalid language %q", a.Language)
	}
	var channels []string
	for _, ch := range content.Channels {
		if slices.Contains(a.Channels, ch) {
			channels = append(channels, ch)
		}
	}
	if len(channels) == 0 {
		return a, errors.New("at least one valid channel is required")
	}
	a.Channels = channels
	return a, a.Rule.Validate()
}

// Sink receives content while it is being written.
type Sink struct {
	Delta func(field, text string)
	Reset func() // the draft is being rewritten; discard what was shown
}

// Write generates the message texts. If the text still has issues after one
// repair it is returned with them: the marketer can fix copy by hand, and
// approval stays blocked until the blocking ones are gone.
func (c Composer) Write(ctx context.Context, brief string, a Analysis, longest content.Vars, sink Sink) (content.Draft, []content.Issue, error) {
	user := contentUser(brief, a)
	req := llm.Request{Task: llm.TaskContent, System: contentSystem, User: user, Schema: contentSchema()}
	var draft content.Draft
	var issues []content.Issue
	have := false
	for i := range attempts {
		if i > 0 {
			sink.Reset()
		}
		fs := &fieldStream{emit: sink.Delta}
		out, err := c.generate(ctx, req, fs.feed)
		if errors.Is(err, llm.ErrIncomplete) {
			continue
		}
		if err != nil {
			return content.Draft{}, nil, err
		}
		var d content.Draft
		if err := decodeStrict(out, &d); err != nil {
			slog.WarnContext(ctx, "message draft rejected by validation", "reason", err)
			req.User = withRepair(user, out, []string{err.Error()})
			continue
		}
		draft, have = d.Normalize(), true
		issues = Check(brief, nil, draft, a.Channels, longest, a.Language)
		if len(issues) == 0 {
			return draft, issues, nil
		}
		problems := make([]string, len(issues))
		for j, is := range issues {
			problems[j] = is.Field + ": " + is.Message.Error()
		}
		slog.WarnContext(ctx, "message draft breaks content rules", "problems", problems)
		req.User = withRepair(user, out, problems)
	}
	if !have {
		return content.Draft{}, nil, ErrInvalidOutput
	}
	return draft, issues, nil
}

// Check runs every content rule: channel limits and faithfulness to the brief.
func Check(brief string, addedLinks []string, d content.Draft, channels []string, longest content.Vars, lang string) []content.Issue {
	return append(content.Validate(d, channels, longest, lang), content.Grounding(brief, addedLinks, d, channels)...)
}

func decodeStrict(s string, v any) error {
	d := json.NewDecoder(strings.NewReader(s))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("the response is not valid JSON: %w", err)
	}
	if d.More() {
		return errors.New("the response has trailing data")
	}
	return nil
}
