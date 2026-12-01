// Package main is the HelixOps agent: an Alertmanager webhook receiver that gathers
// telemetry, asks an LLM for a root cause, and publishes the result.
package main

import (
	"log/slog"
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

	srv, err := server.New(cfg)
	if err != nil {
		slog.Error("server.init_failed", "error", err)
		os.Exit(1)
	}

	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		srv.Shutdown()
	}()

	if err := srv.Start(); err != nil {
		slog.Error("server.stopped", "error", err)
		os.Exit(1)
	}
}
