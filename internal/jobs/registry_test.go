package jobs

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestInvokeNilHandler(t *testing.T) {
	job := &river.Job[SyncLead]{
		JobRow: &rivertype.JobRow{Kind: "sync_lead"},
		Args:   SyncLead{LeadID: uuid.New()},
	}

	if err := invoke(context.Background(), job, testLogger(), nil); err != nil {
		t.Fatalf("invoke: %v", err)
	}
}

func TestInvokePassesMeta(t *testing.T) {
	job := &river.Job[SyncLead]{
		JobRow: &rivertype.JobRow{
			Kind:        "sync_lead",
			Attempt:     2,
			MaxAttempts: defaultMaxAttempts,
			Metadata:    []byte(`{"snoozes":1}`),
		},
		Args: SyncLead{LeadID: uuid.New()},
	}

	var got Meta
	err := invoke(context.Background(), job, testLogger(), func(_ context.Context, _ SyncLead, meta Meta) error {
		got = meta
		return nil
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if got.Attempt != 2 || got.MaxAttempts != defaultMaxAttempts || got.Snoozes != 1 {
		t.Fatalf("meta = %+v", got)
	}
}

func TestInvokeConvertsSnooze(t *testing.T) {
	job := &river.Job[SyncLead]{
		JobRow: &rivertype.JobRow{Kind: "sync_lead"},
		Args:   SyncLead{LeadID: uuid.New()},
	}

	err := invoke(context.Background(), job, testLogger(), func(_ context.Context, _ SyncLead, _ Meta) error {
		return Snooze(2 * time.Second)
	})
	if err == nil {
		t.Fatal("expected snooze error")
	}
}

func TestSnoozeRejectsNegativeDuration(t *testing.T) {
	if err := Snooze(-time.Second); err == nil {
		t.Fatal("expected error")
	}
}

func TestInvokeRecoversPanic(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	job := &river.Job[SyncLead]{
		JobRow: &rivertype.JobRow{Kind: "sync_lead"},
		Args:   SyncLead{LeadID: uuid.New()},
	}

	err := invoke(context.Background(), job, logger, func(context.Context, SyncLead, Meta) error {
		panic("boom")
	})
	if err == nil {
		t.Fatal("panic returned nil error")
	}
	if !strings.Contains(err.Error(), "sync_lead") {
		t.Fatalf("error = %v, want job kind", err)
	}
	if !strings.Contains(logs.String(), "job handler panicked") || !strings.Contains(logs.String(), "sync_lead") {
		t.Fatalf("logs = %s, want panic log", logs.String())
	}
}
