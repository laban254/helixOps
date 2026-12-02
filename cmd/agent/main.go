// Package main is the entry point for the HelixOps webhook agent.
package main

import (
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"helixops/internal/config"
	"helixops/internal/logging"
	"helixops/internal/server"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config.load_failed", "error", err)
		os.Exit(1)
	}

	logging.Init("helixops", cfg.App.LogLevel)

	if err := cfg.Validate(); err != nil {
		slog.Error("config.invalid", "error", err)
		os.Exit(1)
	}

	srv, err := server.New(cfg)
	if err != nil {
		slog.Error("server.init_failed", "error", err)
		os.Exit(1)
	}

	// Graceful shutdown on SIGINT/SIGTERM (e.g. `docker stop`).
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		srv.Shutdown()
	}()

	if err := srv.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server.failed", "error", err)
		os.Exit(1)
	}
}
