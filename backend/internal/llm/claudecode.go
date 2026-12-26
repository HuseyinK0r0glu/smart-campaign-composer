package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// ClaudeCode asks Claude through the locally installed Claude Code program, which
// uses the developer's own subscription instead of API credit. It exists only
// for the eval on a developer's machine. The app must not use it: a subscription
// may not serve other people, and this path has no streaming.
type ClaudeCode struct {
	Model string
}

func (c ClaudeCode) Name() string { return c.Model + " via Claude Code" }

func (c ClaudeCode) Generate(ctx context.Context, req Request, _ func(string)) (string, error) {
	schema, err := json.Marshal(req.Schema)
	if err != nil {
		return "", err
	}
	// No tools, settings, MCP servers or project files: only our prompt.
	cmd := exec.CommandContext(ctx, "claude", "-p",
		"--model", c.Model, "--effort", "low", "--system-prompt", req.System,
		"--json-schema", string(schema), "--output-format", "json",
		"--tools", "", "--strict-mcp-config", "--setting-sources", "", "--disable-slash-commands", "--no-session-persistence")
	cmd.Stdin = strings.NewReader(req.User)
	cmd.Dir = os.TempDir() // away from this repository's CLAUDE.md
	// With one of these set, Claude Code would bill the API instead.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "ANTHROPIC_")
	})
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, runErr := cmd.Output()

	var res struct {
		IsError    bool            `json:"is_error"`
		Result     string          `json:"result"`
		Structured json.RawMessage `json:"structured_output"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return "", fmt.Errorf("claude code: %w: %s", errors.Join(runErr, err), strings.TrimSpace(stderr.String()))
	}
	if res.IsError || runErr != nil {
		return "", fmt.Errorf("claude code: %s", res.Result)
	}
	if len(res.Structured) > 0 && string(res.Structured) != "null" {
		return string(res.Structured), nil
	}
	if res.Result == "" {
		return "", ErrIncomplete
	}
	return res.Result, nil
}
