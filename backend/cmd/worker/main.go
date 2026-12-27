// Command worker sends queued messages. Run as many as you like.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"campaign-composer/internal/config"
	"campaign-composer/internal/db"
	"campaign-composer/internal/delivery"
	"campaign-composer/internal/logging"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logging.Setup(os.Stderr, "worker", config.Get("LOG_LEVEL", "info"))
	pool, err := db.Open(ctx, config.DatabaseURL())
	if err != nil {
		slog.Error("worker", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if pool.Ping(c) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})
	go func() {
		if err := http.ListenAndServe(config.Get("ADDR", ":8080"), mux); err != nil {
			slog.Error("worker metrics", "err", err)
		}
	}()

	provider := config.Get("PROVIDER_URL", "http://localhost:8090")
	slog.Info("worker started, waiting for approved campaigns", "provider", provider)
	delivery.NewWorker(pool, provider).Run(ctx)
	slog.Info("worker stopped, nothing left in flight")
}
