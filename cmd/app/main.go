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

	"github.com/Mujadid2001/wa-deal-pulse/internal/admin"
	"github.com/Mujadid2001/wa-deal-pulse/internal/brief"
	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/config"
	"github.com/Mujadid2001/wa-deal-pulse/internal/convo"
	"github.com/Mujadid2001/wa-deal-pulse/internal/crypto"
	"github.com/Mujadid2001/wa-deal-pulse/internal/followup"
	"github.com/Mujadid2001/wa-deal-pulse/internal/httpx"
	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/rediskit"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	syncpkg "github.com/Mujadid2001/wa-deal-pulse/internal/sync"
	"github.com/Mujadid2001/wa-deal-pulse/internal/takeover"
	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
	"github.com/Mujadid2001/wa-deal-pulse/internal/webhook"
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

	fmt.Println("migrations applied")
}

func runServe() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %s\n", err)
		os.Exit(1)
	}

	logger := setupLogger(cfg)
	slog.SetDefault(logger)
	applyStartupMigrations(context.Background(), cfg, logger)
	logger.Info("starting server", slog.String("addr", cfg.HTTPAddr))

	startupCtx, startupCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer startupCancel()

	db, err := store.Connect(startupCtx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("database connection failed", slog.String("error", err.Error()))
		os.Exit(1)
	}

	keyring, err := crypto.NewKeyring(cfg.MasterKey)
	if err != nil {
		logger.Error("invalid master key", slog.String("error", err.Error()))
		os.Exit(1)
	}

	redisClient, err := rediskit.NewClient(cfg.RedisURL)
	if err != nil {
		logger.Warn("redis unavailable; running without redis", slog.String("error", err.Error()))
		redisClient = nil
	}

	locker := &takeover.Locker{
		DB:     db,
		Redis:  redisClient,
		Clock:  clock.RealClock{},
		Logger: logger,
	}
	limiter := &rediskit.RedisLimiter{Redis: redisClient}
	wSender := wa.NewSender(cfg.WAMode, cfg.WAGraphVersion)
	provider, err := newLLMProvider(cfg.LLMMode, cfg.LLMProvider, cfg.LLMBaseURL)
	if err != nil {
		logger.Error("LLM provider configuration invalid", slog.String("error", err.Error()))
		os.Exit(1)
	}

	followUpScheduler := &followup.Scheduler{
		DB:                 db,
		Locker:             locker,
		FirstFollowupHours: cfg.FirstFollowupHours,
	}
	followUpWorker := &followup.Worker{
		DB:                 db,
		Keyring:            keyring,
		Sender:             wSender,
		Provider:           provider,
		Locker:             locker,
		Clock:              clock.RealClock{},
		Model:              cfg.LLMModel,
		WATemplateFollowup: cfg.WATemplateFollowup,
	}

	briefWorker := &brief.Worker{
		DB:              db,
		Keyring:         keyring,
		Sender:          wSender,
		Clock:           clock.RealClock{},
		WATemplateBrief: cfg.WATemplateBrief,
	}

	registry := &jobs.Registry{}
	inboundHandler := &convo.Handler{
		DB:        db,
		Keyring:   keyring,
		Sender:    wSender,
		Provider:  provider,
		Locker:    locker,
		Limiter:   limiter,
		FollowUps: followUpScheduler,
		Clock:     clock.RealClock{},
		Config: convo.Config{
			FallbackText: cfg.LLMFallbackText,
			Model:        cfg.LLMModel,
		},
		Logger: logger,
	}
	classifier := &takeover.Classifier{
		DB:            db,
		Keyring:       keyring,
		Sender:        wSender,
		Locker:        locker,
		Clock:         clock.RealClock{},
		Logger:        logger,
		TakeoverHours: cfg.TakeoverHours,
	}
	sheetsWriter := newSheetsWriter(startupCtx, cfg, logger)
	syncWorker := &syncpkg.Worker{
		DB:     db,
		Sheets: sheetsWriter,
		CRM:    &syncpkg.CRM{},
	}
	registry.HandleInbound = inboundHandler.HandleInbound
	registry.ClassifyEcho = classifier.ClassifyEcho
	registry.OwnerCommand = classifier.OwnerCommand
	registry.FollowUp = followUpWorker.Run
	registry.SyncLead = syncWorker.Run
	registry.BriefScan = briefWorker.Scan
	registry.SendBrief = briefWorker.SendBrief

	riverClient, err := jobs.NewClient(db.Pool, registry, logger)
	if err != nil {
		logger.Error("river client failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	enqueuer := jobs.NewRiverEnqueuer(riverClient)
	inboundHandler.Enqueuer = enqueuer
	followUpScheduler.Enqueuer = enqueuer
	followUpWorker.Enqueuer = enqueuer
	briefWorker.Enqueuer = enqueuer

	riverCtx, riverCancel := context.WithCancel(context.Background())

	if err := riverClient.Start(riverCtx); err != nil {
		logger.Error("river start failed", slog.String("error", err.Error()))
		os.Exit(1)
	}

	webhookHandler := &webhook.Handler{
		DB:       db,
		Keyring:  keyring,
		Enqueuer: jobs.NewRiverEnqueuer(riverClient),
		Clock:    clock.RealClock{},
		Logger:   logger,
	}

	adminHandler, err := admin.New(admin.Config{
		AdminEmail: cfg.AdminEmail, AdminPasswordHash: cfg.AdminPasswordHash,
		SessionSecret: cfg.SessionSecret, AppEnv: cfg.AppEnv,
		PublicBaseURL: cfg.PublicBaseURL, DB: db, Keyring: keyring,
		Locker: locker, Enqueuer: enqueuer, TakeoverHours: cfg.TakeoverHours,
	}, clock.RealClock{})
	if err != nil {
		logger.Error("admin init failed", slog.String("error", err.Error()))
		os.Exit(1)
	}

	readiness := httpx.ReadinessChecks{
		Postgres: func(ctx context.Context) error {
			return db.Pool.Ping(ctx)
		},
		Redis: func(ctx context.Context) error {
			if redisClient == nil {
				return fmt.Errorf("redis unavailable")
			}
			return redisClient.Ping(ctx).Err()
		},
	}
	router := httpx.NewRouterWithReadiness(*cfg, logger, readiness, webhookHandler)
	httpx.MountAdmin(router, adminHandler)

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

	var serveErr error
	select {
	case serveErr = <-serverErr:
		logger.Error("server failed", slog.String("error", serveErr.Error()))
	case <-quit:
		logger.Info("shutting down server...")
	}

	targets := shutdownTargets{
		HTTP:  server,
		River: riverClient,
		Redis: func() error {
			if redisClient != nil {
				return redisClient.Close()
			}
			return nil
		},
		Postgres: func() { db.Close() },
	}
	shutdownAll(context.Background(), targets, logger)
	riverCancel()

	if serveErr != nil {
		os.Exit(1)
	}

	logger.Info("server stopped")
}
