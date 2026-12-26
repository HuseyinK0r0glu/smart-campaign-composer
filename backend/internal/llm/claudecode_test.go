package llm

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClaudeCode(t *testing.T) {
	dir := t.TempDir()
	fake := func(script string) {
		if err := os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("ANTHROPIC_API_KEY", "must-not-be-used")
	ask := func() (string, error) {
		return ClaudeCode{"sonnet"}.Generate(context.Background(), Request{User: "hello", Schema: map[string]any{}}, nil)
	}

	fake(`printf '{"is_error":false,"structured_output":{"user":"%s","key":"%s"}}' "$(cat)" "$ANTHROPIC_API_KEY"`)
	if out, err := ask(); err != nil || out != `{"user":"hello","key":""}` {
		t.Fatalf("%q %v", out, err)
	}
	fake(`echo '{"is_error":true,"result":"limit reached"}'; exit 1`)
	if _, err := ask(); err == nil || !strings.Contains(err.Error(), "limit reached") {
		t.Fatal(err)
	}
	fake(`echo 'no such option' >&2; exit 1`)
	if _, err := ask(); err == nil || !strings.Contains(err.Error(), "no such option") {
		t.Fatal(err)
	}
}
