// Package logging configures the process log: one line per event as key=value
// text on standard error, where `docker compose logs` finds it.
//
// Levels: info is what happens to a campaign, debug is every step of every
// message, warn is trouble the system handles by itself, error is lost work.
// Recipients' names, addresses and message texts are never logged; the campaign
// and message ids lead to them in the database.
package logging

import (
	"context"
	"io"
	"log/slog"
	"os"
)

// Setup makes a logger the default one. level is debug, info, warn or error;
// anything else means info.
func Setup(w io.Writer, service, level string) {
	l := slog.LevelInfo
	_ = l.UnmarshalText([]byte(level))
	host, _ := os.Hostname() // the container id: tells the workers apart
	slog.SetDefault(slog.New(handler{slog.NewTextHandler(w, &slog.HandlerOptions{Level: l})}).With("service", service, "instance", host))
}

type key struct{}

// With returns a context whose log lines carry these attributes, so that code
// that knows nothing about campaigns still logs which one it worked for.
func With(ctx context.Context, attrs ...slog.Attr) context.Context {
	old, _ := ctx.Value(key{}).([]slog.Attr)
	return context.WithValue(ctx, key{}, append(old[:len(old):len(old)], attrs...))
}

type handler struct{ slog.Handler }

func (h handler) Handle(ctx context.Context, r slog.Record) error {
	if attrs, ok := ctx.Value(key{}).([]slog.Attr); ok {
		r.AddAttrs(attrs...)
	}
	return h.Handler.Handle(ctx, r)
}

func (h handler) WithAttrs(a []slog.Attr) slog.Handler { return handler{h.Handler.WithAttrs(a)} }
func (h handler) WithGroup(n string) slog.Handler      { return handler{h.Handler.WithGroup(n)} }
