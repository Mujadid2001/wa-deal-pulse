package jobs

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Job interface {
	Kind() string
}

type HandleInbound struct {
	ClientID       uuid.UUID
	ConversationID uuid.UUID
	MessageID      uuid.UUID
}

func (HandleInbound) Kind() string { return "handle_inbound" }

type ClassifyEcho struct {
	NumberID      uuid.UUID
	WAMessageID   string
	CustomerPhone string
	Body          string
	At            time.Time
}

func (ClassifyEcho) Kind() string { return "classify_echo" }

type OwnerCommand struct {
	NumberID uuid.UUID
	Text     string
}

func (OwnerCommand) Kind() string { return "owner_command" }

type FollowUp struct {
	ClientID     uuid.UUID
	LeadID       uuid.UUID
	FollowUpKind string
	Anchor       time.Time
	ScheduledAt  time.Time
}

func (FollowUp) Kind() string { return "follow_up" }

func (f FollowUp) RunAt() time.Time { return f.ScheduledAt }

type SyncLead struct {
	ClientID uuid.UUID
	LeadID   uuid.UUID
}

func (SyncLead) Kind() string { return "sync_lead" }

type SendBrief struct {
	ClientID uuid.UUID
}

func (SendBrief) Kind() string { return "send_brief" }

type BriefScan struct{}

func (BriefScan) Kind() string { return "brief_scan" }

type Scheduled interface {
	RunAt() time.Time
}

type Enqueuer interface {
	EnqueueTx(ctx context.Context, tx pgx.Tx, job Job) error
}

type FakeEnqueuer struct {
	mu   sync.Mutex
	Jobs []Job
}

func (f *FakeEnqueuer) EnqueueTx(ctx context.Context, tx pgx.Tx, job Job) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Jobs = append(f.Jobs, job)
	return nil
}

func (f *FakeEnqueuer) Len() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.Jobs)
}

func (f *FakeEnqueuer) Reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Jobs = nil
}
