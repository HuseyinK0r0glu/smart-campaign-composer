// Command api serves the HTTP API. On start it applies migrations and, on an
// empty database, seeds demo users.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"campaign-composer/internal/campaign"
	"campaign-composer/internal/composer"
	"campaign-composer/internal/config"
	"campaign-composer/internal/db"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/logging"

	"github.com/prometheus/client_golang/prometheus"
)

func main() {
	logging.Setup(os.Stderr, "api", config.Get("LOG_LEVEL", "info"))
	if err := run(); err != nil {
		slog.Error("api", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := db.Open(ctx, config.DatabaseURL())
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	if err := db.Seed(ctx, pool, config.Int("SEED_USERS", 5000)); err != nil {
		return err
	}
	prometheus.MustRegister(httpapi.QueueCollector{DB: pool})
	model := config.LLM(15 * time.Millisecond)
	api := httpapi.API{Store: campaign.Store{DB: pool}, Composer: composer.Composer{LLM: model}}
	srv := &http.Server{Addr: config.Get("ADDR", ":8080"), Handler: api.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(c)
	}()
	slog.Info("api listening", "addr", srv.Addr, "llm", model.Name())
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		return err
	}
	return nil
}
