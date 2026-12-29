// Package composer turns a brief into a validated audience rule and message
// drafts. It owns the prompts and treats all model output as untrusted.
package composer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

var lineBreaks = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2028", "\n", "\u2029", "\n")

// CleanBrief validates the marketer's input. What the model reads must be what
// the marketer sees: tabs become spaces, and characters that show nothing or
// change the direction of the text are removed.
func CleanBrief(s string) (string, error) {
	in := []rune(lineBreaks.Replace(s))
	out := make([]rune, 0, len(in))
	for i, r := range in {
		switch {
		case r == '\n':
		case unicode.IsControl(r) && unicode.IsSpace(r):
			r = ' '
		case unicode.IsControl(r), invisible(r) && !joinsEmoji(in, i):
			continue
		}
		out = append(out, r)
	}
	s = strings.TrimSpace(string(out))
	if n := utf8.RuneCountInString(s); n < minBrief || n > maxBrief {
		return "", i18n.New("the brief must be between %d and %d characters", minBrief, maxBrief)
	}
	return s, nil
}

// invisible reports characters without a shape of their own: zero-width and
// direction marks, tags, fillers and variation selectors. The two selectors that
// choose between the text and the colour form of an emoji are kept.
func invisible(r rune) bool {
	if r == '\ufe0e' || r == '\ufe0f' {
		return false
	}
	return unicode.In(r, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)
}

// joinsEmoji reports whether in[i] is a zero-width joiner between two emoji, as in
// 👩‍💻. Without it the emoji falls apart into two.
func joinsEmoji(in []rune, i int) bool {
	emoji := func(r rune) bool {
		return unicode.Is(unicode.So, r) || r >= 0x1f3fb && r <= 0x1f3ff /* skin tones */ || r == '↔'
	}
	before := i - 1
	if before > 0 && in[before] == '\ufe0f' {
		before--
	}
	return in[i] == '\u200d' && before >= 0 && i+1 < len(in) && emoji(in[before]) && emoji(in[i+1])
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
	Delta func(key content.Key, field, text string)
	Reset func() // the draft is being rewritten; discard what was shown
}

// Write generates one text per target, all in one answer so that they say the
// same thing. If they still have issues after one repair, or the repair gets no
// answer, they are returned with them: the marketer can fix copy by hand, and
// approval stays blocked until the blocking ones are gone.
func (c Composer) Write(ctx context.Context, brief string, a Analysis, targets []content.Target, sink Sink) ([]content.Text, []content.Issue, error) {
	fields := outputFields(targets)
	user := contentUser(brief, a, targets)
	req := llm.Request{Task: llm.TaskContent, System: contentSystem(targets), User: user, Schema: contentSchema(fields)}
	for _, t := range targets {
		req.Texts = append(req.Texts, t.Key)
	}
	var texts []content.Text
	var issues []content.Issue
	for i := range attempts {
		if i > 0 {
			sink.Reset()
		}
		fs := &fieldStream{emit: func(name, text string) {
			if f, ok := fields[name]; ok {
				sink.Delta(f.key, f.name, text)
			}
		}}
		out, err := c.generate(ctx, req, fs.feed)
		if errors.Is(err, llm.ErrIncomplete) {
			continue
		}
		if err != nil && texts != nil {
			slog.ErrorContext(ctx, "repair failed, keeping the first draft with its issues", "err", err, "cause", errors.Unwrap(err), "issues", len(issues))
			break
		}
		if err != nil {
			return nil, nil, err
		}
		got, err := parseTexts(out, fields, targets)
		if err != nil {
			slog.WarnContext(ctx, "message draft rejected by validation", "reason", err)
			req.User = withRepair(user, out, []string{err.Error()})
			continue
		}
		texts = got
		issues = Check(brief, nil, texts, targets)
		if len(issues) == 0 {
			return texts, issues, nil
		}
		problems := make([]string, len(issues))
		for j, is := range issues {
			problems[j] = outputName(is.Key, is.Field, targets) + ": " + is.Message.Error()
		}
		slog.WarnContext(ctx, "message draft breaks content rules", "problems", problems)
		req.User = withRepair(user, out, problems)
	}
	if texts == nil {
		return nil, nil, ErrInvalidOutput
	}
	return texts, issues, nil
}

// Check runs every content rule on every text that somebody will get: channel
// limits and faithfulness to the brief.
func Check(brief string, addedLinks []string, texts []content.Text, targets []content.Target) []content.Issue {
	issues := []content.Issue{}
	for _, t := range targets {
		d := content.Find(texts, t.Key).Draft
		for _, is := range append(content.Validate(d, t.Channels, t.Longest, t.Language), content.Grounding(brief, addedLinks, d, t.Channels)...) {
			is.Key = t.Key
			issues = append(issues, is)
		}
	}
	return append(issues, content.SameVariants(texts, targets)...)
}

// The model writes all texts into one flat object, which can be streamed field
// by field. With a single text the fields have their plain names; with several,
// each name starts with the text it belongs to, as in tr_sms_body or b_tr_sms_body.
type outputField struct {
	key  content.Key
	name string
}

var draftFields = []string{"sms_body", "email_subject", "email_body"}

func outputName(k content.Key, field string, targets []content.Target) string {
	if len(targets) == 1 {
		return field
	}
	return k.Prefix() + field
}

func outputFields(targets []content.Target) map[string]outputField {
	fields := map[string]outputField{}
	for _, t := range targets {
		for _, f := range draftFields {
			fields[outputName(t.Key, f, targets)] = outputField{t.Key, f}
		}
	}
	return fields
}

func parseTexts(out string, fields map[string]outputField, targets []content.Target) ([]content.Text, error) {
	var values map[string]string
	if err := decodeStrict(out, &values); err != nil {
		return nil, err
	}
	for name := range values {
		if _, ok := fields[name]; !ok {
			return nil, fmt.Errorf("unknown field %q", name)
		}
	}
	texts := make([]content.Text, len(targets))
	for i, t := range targets {
		value := func(f string) string { return values[outputName(t.Key, f, targets)] }
		d := content.Draft{SMSBody: value("sms_body"), EmailSubject: value("email_subject"), EmailBody: value("email_body")}
		texts[i] = content.Text{Key: t.Key, Draft: d.Normalize()}
	}
	return texts, nil
}

func decodeStrict(s string, v any) error {
	d := json.NewDecoder(strings.NewReader(s))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("the response is not valid JSON: %w", err)
	}
	// Not d.More(): it reports false for a closing bracket, so {"a":1}} would pass.
	if _, err := d.Token(); err != io.EOF {
		return errors.New("the response has trailing data")
	}
	return nil
}
