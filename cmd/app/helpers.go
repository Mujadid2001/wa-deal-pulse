package main

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"github.com/Mujadid2001/wa-deal-pulse/internal/config"
	"github.com/Mujadid2001/wa-deal-pulse/internal/llm"
	"github.com/Mujadid2001/wa-deal-pulse/internal/logging"
	syncpkg "github.com/Mujadid2001/wa-deal-pulse/internal/sync"
)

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

func newLLMProvider(mode string) llm.Provider {
	if strings.EqualFold(strings.TrimSpace(mode), "fake") {
		return llm.NewFakeProvider()
	}
	return &llm.ClaudeProvider{}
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
