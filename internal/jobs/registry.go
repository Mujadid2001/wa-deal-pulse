package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"
)

type Meta struct {
	Attempt     int
	MaxAttempts int
	Snoozes     int
}

type Registry struct {
	HandleInbound func(ctx context.Context, job HandleInbound, meta Meta) error
	ClassifyEcho  func(ctx context.Context, job ClassifyEcho, meta Meta) error
	OwnerCommand  func(ctx context.Context, job OwnerCommand, meta Meta) error
	FollowUp      func(ctx context.Context, job FollowUp, meta Meta) error
	SyncLead      func(ctx context.Context, job SyncLead, meta Meta) error
	SendBrief     func(ctx context.Context, job SendBrief, meta Meta) error
	BriefScan     func(ctx context.Context, job BriefScan, meta Meta) error
}

type snoozeError struct {
	delay time.Duration
}

func (e *snoozeError) Error() string {
	return fmt.Sprintf("snooze for %s", e.delay)
}

func Snooze(d time.Duration) error {
	if d < 0 {
		return fmt.Errorf("snooze duration must not be negative: %s", d)
	}
	return &snoozeError{delay: d}
}

func invoke[T river.JobArgs](
	ctx context.Context,
	job *river.Job[T],
	logger *slog.Logger,
	handler func(context.Context, T, Meta) error,
) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if logger != nil {
				logger.Error("job handler panicked",
					slog.String("kind", job.Kind),
					slog.String("panic_type", fmt.Sprintf("%T", recovered)),
				)
			}
			err = fmt.Errorf("job %s panicked: %T", job.Kind, recovered)
		}
	}()

	if handler == nil {
		if logger != nil {
			logger.Warn("job handler not registered", slog.String("kind", job.Kind))
		}
		return nil
	}

	meta := Meta{Attempt: job.Attempt, MaxAttempts: job.MaxAttempts, Snoozes: snoozeCount(job.Metadata)}
	err = handler(ctx, job.Args, meta)
	var snooze *snoozeError
	if errors.As(err, &snooze) {
		return river.JobSnooze(snooze.delay)
	}
	return err
}

func addWorker[T river.JobArgs](
	workers *river.Workers,
	logger *slog.Logger,
	handler func(context.Context, T, Meta) error,
) {
	river.AddWorker(workers, river.WorkFunc(func(ctx context.Context, job *river.Job[T]) error {
		return invoke(ctx, job, logger, handler)
	}))
}

func snoozeCount(metadata []byte) int {
	if len(metadata) == 0 {
		return 0
	}
	var parsed struct {
		Snoozes int `json:"snoozes"`
	}
	if err := json.Unmarshal(metadata, &parsed); err != nil {
		return 0
	}
	return parsed.Snoozes
}
