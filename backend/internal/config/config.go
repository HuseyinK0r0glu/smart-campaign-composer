// Package config reads settings from the environment. Every setting has a
// default that works with docker compose.
package config

import (
	"os"
	"strconv"
	"strings"
	"time"

	"campaign-composer/internal/llm"
)

func Get(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func Int(key string, fallback int) int {
	if n, err := strconv.Atoi(Get(key, "")); err == nil {
		return n
	}
	return fallback
}

func DatabaseURL() string {
	return Get("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/postgres")
}

// LLM returns Claude when a key is configured and the mock otherwise. There is
// no fallback from a failing Claude to the mock: the user would not notice that
// the text in front of them came from a pattern matcher.
func LLM(mockDelay time.Duration) llm.Client {
	if key := Get("ANTHROPIC_API_KEY", ""); key != "" {
		return llm.NewClaude(key, Get("ANTHROPIC_MODEL", "claude-opus-5-6"))
	}
	return llm.Mock{ChunkDelay: mockDelay}
}
