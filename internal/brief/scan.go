package brief

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/jackc/pgx/v5"
)

func (w *Worker) Scan(ctx context.Context, _ jobs.BriefScan, _ jobs.Meta) error {
	if w == nil || w.DB == nil || w.DB.Pool == nil {
		return fmt.Errorf("brief: worker database is not configured")
	}
	if w.Enqueuer == nil {
		return fmt.Errorf("brief: enqueuer is not configured")
	}

	clients, err := store.ListActiveClients(ctx, w.DB.Pool)
	if err != nil {
		return fmt.Errorf("brief: list active clients: %w", err)
	}

	now := w.now()
	var failures []error
	for _, client := range clients {
		if err := w.scanClient(ctx, client, now); err != nil {
			failures = append(failures, fmt.Errorf("client %s: %w", client.ID, err))
		}
	}
	return errors.Join(failures...)
}

func (w *Worker) scanClient(ctx context.Context, client store.Client, now time.Time) error {
	loc, err := time.LoadLocation(client.Timezone)
	if err != nil {
		return fmt.Errorf("load client timezone: %w", err)
	}
	hour, minute, err := parseBriefTime(client.BriefTime)
	if err != nil {
		return err
	}

	localNow := now.In(loc)
	if localNow.Hour() < hour || (localNow.Hour() == hour && localNow.Minute() < minute) {
		return nil
	}

	day := localNow.Format("2006-01-02")
	if client.LastBriefOn != nil && client.LastBriefOn.Format("2006-01-02") >= day {
		return nil
	}

	return w.DB.WithTx(ctx, func(tx pgx.Tx) error {
		claimed, err := store.ClaimBriefDay(ctx, tx, client.ID, day)
		if err != nil {
			return err
		}
		if !claimed {
			return nil
		}
		return w.Enqueuer.EnqueueTx(ctx, tx, jobs.SendBrief{ClientID: client.ID})
	})
}

func parseBriefTime(value string) (int, int, error) {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, 0, fmt.Errorf("brief: invalid brief time %q", value)
	}

	hour, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, fmt.Errorf("brief: parse brief hour %q: %w", value, err)
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, fmt.Errorf("brief: parse brief minute %q: %w", value, err)
	}
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 0, 0, fmt.Errorf("brief: brief time out of range %q", value)
	}
	return hour, minute, nil
}
