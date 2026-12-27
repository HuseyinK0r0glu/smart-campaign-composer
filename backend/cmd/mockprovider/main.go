// Command mockprovider runs the fake SMS/e-mail provider.
package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"campaign-composer/internal/config"
	"campaign-composer/internal/logging"
	"campaign-composer/internal/mockprovider"
)

func main() {
	logging.Setup(os.Stderr, "mock-provider", config.Get("LOG_LEVEL", "info"))
	srv := &http.Server{
		Addr:              config.Get("ADDR", ":8080"),
		Handler:           mockprovider.New(mockprovider.DefaultFaults).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	slog.Info("mock provider listening", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("mock provider", "err", err)
		os.Exit(1)
	}
}
