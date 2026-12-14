package sync

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

const (
	targetSheets = "sheets"
	targetCRM    = "crm"
)

// Worker syncs a lead to the client's Google Sheet and CRM webhook.
type Worker struct {
	DB     *store.DB
	Sheets SheetsWriter
	CRM    *CRM
}

type syncOutcome struct {
	target string
	err    error
}

func (w *Worker) Run(ctx context.Context, job jobs.SyncLead, meta jobs.Meta) error {
	if w == nil || w.DB == nil || w.DB.Pool == nil {
		return fmt.Errorf("sync: worker database is not configured")
	}

	lead, err := store.GetLead(ctx, w.DB.Pool, job.ClientID, job.LeadID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("sync: load lead: %w", err)
	}

	client, err := store.GetClient(ctx, w.DB.Pool, lead.ClientID)
	if err != nil {
		return fmt.Errorf("sync: load client: %w", err)
	}

	sheetID := stringValue(client.SheetID)
	crmURL := stringValue(client.CRMWebhookURL)
	if sheetID == "" && crmURL == "" {
		return nil
	}

	var outcomes []syncOutcome
	if sheetID != "" {
		outcomes = append(outcomes, syncOutcome{
			target: targetSheets,
			err:    w.syncSheets(ctx, sheetID, client.SheetTab, lead),
		})
	}
	if crmURL != "" {
		crm := w.CRM
		if crm == nil {
			crm = &CRM{}
		}
		outcomes = append(outcomes, syncOutcome{
			target: targetCRM,
			err:    crm.Send(ctx, crmURL, stringValue(client.CRMWebhookSecret), *lead),
		})
	}

	var failures []error
	for _, outcome := range outcomes {
		if outcome.err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", outcome.target, outcome.err))
		}
	}

	if len(failures) > 0 {
		joined := errors.Join(failures...)
		if meta.MaxAttempts > 0 && meta.Attempt >= meta.MaxAttempts {
			if logErr := w.logFailures(ctx, lead, outcomes, meta.Attempt); logErr != nil {
				return errors.Join(joined, logErr)
			}
		}
		return joined
	}

	if err := w.logSuccesses(ctx, lead, outcomes); err != nil {
		return err
	}
	return nil
}

func (w *Worker) syncSheets(ctx context.Context, sheetID, tab string, lead *store.Lead) error {
	if w.Sheets == nil {
		return fmt.Errorf("sheets writer is not configured")
	}

	newRow, err := w.Sheets.UpsertLead(ctx, sheetID, tab, lead.SheetRow, *lead)
	if err != nil {
		return err
	}
	if newRow > 0 && newRow != lead.SheetRow {
		if err := store.SetSheetRow(ctx, w.DB.Pool, lead.ClientID, lead.ID, newRow); err != nil {
			return fmt.Errorf("store sheet row: %w", err)
		}
		lead.SheetRow = newRow
	}
	return nil
}

func (w *Worker) logFailures(
	ctx context.Context,
	lead *store.Lead,
	outcomes []syncOutcome,
	attempts int,
) error {
	var logErrs []error
	for _, outcome := range outcomes {
		if outcome.err == nil {
			continue
		}
		if err := store.InsertSyncLog(
			ctx, w.DB.Pool, lead.ClientID, lead.ID, outcome.target, "failed", attempts, outcome.err.Error(),
		); err != nil {
			logErrs = append(logErrs, err)
		}
	}
	return errors.Join(logErrs...)
}

func (w *Worker) logSuccesses(ctx context.Context, lead *store.Lead, outcomes []syncOutcome) error {
	var logErrs []error
	for _, outcome := range outcomes {
		if outcome.err != nil {
			continue
		}
		if err := store.InsertSyncLog(
			ctx, w.DB.Pool, lead.ClientID, lead.ID, outcome.target, "ok", 1, "",
		); err != nil {
			logErrs = append(logErrs, err)
		}
	}
	return errors.Join(logErrs...)
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}
