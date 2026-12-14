package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
)

const (
	defaultMaxAttempts  = 8
	followUpMaxAttempts = 3
	maxWorkers          = 10
)

type riverInserter interface {
	InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

type RiverEnqueuer struct {
	client riverInserter
}

func NewRiverEnqueuer(client *river.Client[pgx.Tx]) *RiverEnqueuer {
	return &RiverEnqueuer{client: client}
}

func (e *RiverEnqueuer) EnqueueTx(ctx context.Context, tx pgx.Tx, job Job) error {
	args, ok := job.(river.JobArgs)
	if !ok {
		return fmt.Errorf("job %T does not implement river.JobArgs", job)
	}

	opts := &river.InsertOpts{
		MaxAttempts: defaultMaxAttempts,
	}
	if job.Kind() == (FollowUp{}).Kind() {
		opts.MaxAttempts = followUpMaxAttempts
	}
	if scheduled, ok := job.(Scheduled); ok {
		if at := scheduled.RunAt(); !at.IsZero() {
			opts.ScheduledAt = at
		}
	}

	if _, err := e.client.InsertTx(ctx, tx, args, opts); err != nil {
		return fmt.Errorf("insert river job %s: %w", job.Kind(), err)
	}
	return nil
}

func NewClient(pool *pgxpool.Pool, reg *Registry, logger *slog.Logger) (*river.Client[pgx.Tx], error) {
	if reg == nil {
		reg = &Registry{}
	}
	if logger == nil {
		logger = slog.Default()
	}

	workers := river.NewWorkers()
	addWorker(workers, logger, reg.HandleInbound)
	addWorker(workers, logger, reg.ClassifyEcho)
	addWorker(workers, logger, reg.OwnerCommand)
	addWorker(workers, logger, reg.FollowUp)
	addWorker(workers, logger, reg.SyncLead)
	addWorker(workers, logger, reg.SendBrief)
	addWorker(workers, logger, reg.BriefScan)

	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger:      logger,
		MaxAttempts: defaultMaxAttempts,
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: maxWorkers},
		},
		Workers: workers,
		PeriodicJobs: []*river.PeriodicJob{
			river.NewPeriodicJob(
				river.PeriodicInterval(time.Minute),
				func() (river.JobArgs, *river.InsertOpts) {
					return BriefScan{}, nil
				},
				&river.PeriodicJobOpts{ID: "brief_scan"},
			),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create river client: %w", err)
	}
	return client, nil
}
