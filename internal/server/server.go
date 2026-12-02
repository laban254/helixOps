// Package server sets up the HTTP router, endpoints, and core webhook serving logic.
package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"helixops/internal/analyzer"
	"helixops/internal/clients/github"
	"helixops/internal/clients/loki"
	"helixops/internal/clients/prometheus"
	"helixops/internal/clients/tempo"
	"helixops/internal/config"
	"helixops/internal/db"
	"helixops/internal/orchestrator"
	"helixops/internal/output"
	"helixops/internal/postmortem"
	"helixops/internal/remediation"
	"helixops/pkg/llm"
)

// Server encapsulates the HTTP server instance and its registered dependencies.
type Server struct {
	cfg     *config.Config
	srv     *http.Server
	handler *Handler
}

// New initializes a complete Server instance, bootstrapping all clients and handlers.
func New(cfg *config.Config) (*Server, error) {
	// Initialize clients
	promClient := prometheus.NewClient(cfg.Prometheus.URL, cfg.Prometheus.GetTimeoutDuration())
	githubClient := github.NewClient(cfg.GitHub.APIURL, cfg.GitHub.Token)
	lokiClient := loki.NewClient(cfg.Loki.URL, cfg.Loki.GetTimeoutDuration())

	// Optional Tempo client
	var tempoClient *tempo.Client
	if cfg.Tempo.Enabled {
		logger := slog.Default() // basic logger
		tempoClient = tempo.NewClient(cfg.Tempo.URL, cfg.Prometheus.GetTimeoutDuration(), logger)
	}

	// Initialize LLM provider
	llmProvider, err := llm.NewProvider(cfg.LLM)
	if err != nil {
		slog.Error("llm.provider_failed", "error", err)
		os.Exit(1)
	}

	// Initialize orchestrator
	orch := orchestrator.New(promClient, githubClient, lokiClient, tempoClient, cfg)

	// Initialize analyzer
	anlz := analyzer.New(llmProvider)

	// Initialize Remediation Engine and Postmortem Generator
	rulesEngine := remediation.NewEngine()
	generator := postmortem.NewGenerator(llmProvider, rulesEngine)
	mdReporter, err := output.NewMarkdownReporterFromConfig(cfg.Output.Markdown)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize markdown reporter: %w", err)
	}

	// Initialize database if enabled
	var database *db.DB
	if cfg.Database.Enabled {
		dbType := db.Postgres
		if strings.EqualFold(cfg.Database.Type, "sqlite") {
			dbType = db.SQLite
		}

		password := os.Getenv("HELIX_DB_PASSWORD")
		if password == "" && cfg.Database.Password != "" {
			password = cfg.Database.Password
		}

		var err error
		database, err = db.New(
			dbType,
			cfg.Database.Host,
			cfg.Database.Port,
			cfg.Database.User,
			password,
			cfg.Database.DBName,
			cfg.Database.SSLMode,
			cfg.Database.Path,
		)
		if err != nil {
			slog.Warn("db.init_failed", "error", err)
		} else {
			if err := database.Migrate(); err != nil {
				slog.Warn("db.migrate_failed", "error", err)
			} else {
				slog.Info("db.connected", "type", cfg.Database.Type, "host", cfg.Database.Host, "port", cfg.Database.Port, "db", cfg.Database.DBName)
			}
		}
	}

	// Initialize Slack sender if enabled
	var slackSender *output.SlackSender
	if cfg.Output.Slack.Enabled && cfg.Output.Slack.WebhookURL != "" {
		slackSender = output.NewSlackSender(cfg.Output.Slack.WebhookURL)
	}

	switch {
	case cfg.App.WebhookToken != "":
	case cfg.App.AllowInsecureWebhook:
		slog.Warn("webhook.unauthenticated", "hint", "HELIX_ALLOW_INSECURE_WEBHOOK=true: anyone who can reach /webhook can trigger analyses")
	default:
		slog.Error("webhook.disabled", "hint", "set HELIX_WEBHOOK_TOKEN (or HELIX_ALLOW_INSECURE_WEBHOOK=true for local use); /webhook returns 503 until then")
	}

	// Create handler
	handler := NewHandler(cfg, orch, anlz, generator, mdReporter, slackSender, database, promClient, lokiClient, llmProvider)

	// Create router
	router := SetupRouter(handler)

	// Create HTTP server
	srv := &http.Server{
		Addr:         fmt.Sprintf("%s:%d", cfg.App.Host, cfg.App.Port),
		Handler:      router,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	return &Server{
		cfg:     cfg,
		srv:     srv,
		handler: handler,
	}, nil
}

// Start begins listening for incoming HTTP requests in a blocking manner on the configured port.
func (s *Server) Start() error {
	slog.Info("server.listening", "addr", s.srv.Addr)
	return s.srv.ListenAndServe()
}

// Shutdown initiates a graceful termination of the HTTP server, ensuring all active connections finish before exiting.
func (s *Server) Shutdown() {
	slog.Info("server.shutdown_initiated")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := s.srv.Shutdown(ctx); err != nil {
		slog.Error("server.shutdown_error", "error", err)
	}

	os.Exit(0)
}
