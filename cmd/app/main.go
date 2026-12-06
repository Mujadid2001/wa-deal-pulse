package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/config"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/httpx"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/Mujadid2001/wa-deal-pulse/internal/webhook"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
)

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	switch cmd {
	case "serve":
		runServe()
	case "migrate":
		runMigrate()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		os.Exit(1)
	}
}

func runMigrate() {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is not set")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := store.Migrate(ctx, dbURL); err != nil {
		fmt.Fprintf(os.Stderr, "migration failed: %s\n", err)
		os.Exit(1)
	}

	db, err := store.Connect(ctx, dbURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "database connection failed: %s\n", err)
		os.Exit(1)
	}
	defer db.Close()

	if err := jobs.MigrateRiver(ctx, db.Pool); err != nil {
		fmt.Fprintf(os.Stderr, "river migration failed: %s\n", err)
		os.Exit(1)
	}
	fmt.Println("migrations applied")
}

func runServe() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %s\n", err)
		os.Exit(1)
	}

	logger := setupLogger(cfg)
	logger.Info("starting server", slog.String("addr", cfg.HTTPAddr))

	startupCtx, startupCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer startupCancel()

	db, err := store.Connect(startupCtx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("database connection failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer db.Close()

	if err := jobs.MigrateRiver(startupCtx, db.Pool); err != nil {
		logger.Error("river migration failed", slog.String("error", err.Error()))
		os.Exit(1)
	}

	keyring, err := crypto.NewKeyring(cfg.MasterKey)
	if err != nil {
		logger.Error("invalid master key", slog.String("error", err.Error()))
		os.Exit(1)
	}

	riverClient, err := river.NewClient(riverpgxv5.New(db.Pool), &river.Config{Logger: logger})
	if err != nil {
		logger.Error("river client failed", slog.String("error", err.Error()))
		os.Exit(1)
	}

	webhookHandler := &webhook.Handler{
		DB:       db,
		Keyring:  keyring,
		Enqueuer: jobs.NewRiverEnqueuer(riverClient),
		Clock:    clock.RealClock{},
		Logger:   logger,
	}

	router := httpx.NewRouter(*cfg, logger, webhookHandler)

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("server listening", slog.String("addr", cfg.HTTPAddr))
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			serverErr <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		logger.Error("server failed", slog.String("error", err.Error()))
		os.Exit(1)
	case <-quit:
		logger.Info("shutting down server...")
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("server shutdown failed", slog.String("error", err.Error()))
		os.Exit(1)
	}

	logger.Info("server stopped")
}

func setupLogger(cfg *config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}

	var handler slog.Handler
	if cfg.AppEnv == "development" {
		handler = slog.NewTextHandler(os.Stdout, opts)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}

	return slog.New(handler)
}
