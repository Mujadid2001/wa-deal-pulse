package main

import (
	"context"
	"log/slog"
	"time"
)

const shutdownStepTimeout = 10 * time.Second

type httpShutdowner interface {
	Shutdown(context.Context) error
}

type riverStopper interface {
	Stop(context.Context) error
}

type shutdownTargets struct {
	HTTP     httpShutdowner
	River    riverStopper
	Redis    func() error
	Postgres func()
}

func shutdownAll(ctx context.Context, targets shutdownTargets, logger *slog.Logger) {
	if targets.HTTP != nil {
		stopCtx, cancel := context.WithTimeout(ctx, shutdownStepTimeout)
		if err := targets.HTTP.Shutdown(stopCtx); err != nil {
			logError(logger, "server shutdown failed", err)
		}
		cancel()
	}
	if targets.River != nil {
		stopCtx, cancel := context.WithTimeout(ctx, shutdownStepTimeout)
		if err := targets.River.Stop(stopCtx); err != nil {
			logError(logger, "river shutdown failed", err)
		}
		cancel()
	}
	if targets.Redis != nil {
		if err := targets.Redis(); err != nil {
			logError(logger, "redis close failed", err)
		}
	}
	if targets.Postgres != nil {
		targets.Postgres()
	}
}

func logError(logger *slog.Logger, message string, err error) {
	if logger != nil {
		logger.Error(message, slog.String("error", err.Error()))
	}
}
