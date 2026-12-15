package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/config"
	"github.com/Mujadid2001/wa-deal-pulse/internal/llm"
	"github.com/Mujadid2001/wa-deal-pulse/internal/logging"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	syncpkg "github.com/Mujadid2001/wa-deal-pulse/internal/sync"
)

const startupMigrationTimeout = 60 * time.Second

func applyStartupMigrations(ctx context.Context, cfg *config.Config, logger *slog.Logger) {
	if !cfg.RunMigrations {
		return
	}
	migrateCtx, cancel := context.WithTimeout(ctx, startupMigrationTimeout)
	defer cancel()
	if err := store.Migrate(migrateCtx, cfg.DatabaseURL); err != nil {
		logger.Error("migration failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	logger.Info("migrations applied")
}

func newSheetsWriter(ctx context.Context, cfg *config.Config, logger *slog.Logger) syncpkg.SheetsWriter {
	if strings.EqualFold(strings.TrimSpace(cfg.SheetsMode), "fake") {
		return &syncpkg.FakeSheets{}
	}
	writer, err := syncpkg.NewLiveSheets(ctx, cfg.GoogleSAJSONB64)
	if err != nil {
		logger.Error("sheets credentials failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	return writer
}

func newLLMProvider(mode, providerName, baseURL string) (llm.Provider, error) {
	if strings.EqualFold(strings.TrimSpace(mode), "fake") {
		return llm.NewFakeProvider(), nil
	}
	if !strings.EqualFold(strings.TrimSpace(mode), "live") {
		return nil, fmt.Errorf("unsupported LLM_MODE %q", mode)
	}
	switch strings.ToLower(strings.TrimSpace(providerName)) {
	case "claude":
		return &llm.ClaudeProvider{}, nil
	case "openai-compatible":
		return &llm.OpenAICompatibleProvider{BaseURL: baseURL}, nil
	default:
		return nil, fmt.Errorf("unsupported LLM_PROVIDER %q", providerName)
	}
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

	return slog.New(logging.NewRedactHandler(handler))
}
