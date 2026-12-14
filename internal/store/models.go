package store

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Client struct {
	ID               uuid.UUID
	Name             string
	Plan             string
	Timezone         string
	BusinessHours    json.RawMessage
	BriefTime        string
	SheetID          *string
	SheetTab         string
	CRMWebhookURL    *string
	CRMWebhookSecret *string
	Status           string
	LastBriefOn      *time.Time
	CreatedAt        time.Time
}

type ClientSummary struct {
	Client
	NumberCount int
	LeadCount   int
}

type Number struct {
	ID                 uuid.UUID
	ClientID           uuid.UUID
	PhoneNumberID      string
	DisplayPhone       *string
	WebhookToken       string
	VerifyToken        string
	OwnerPhone         *string
	KillSwitch         bool
	Coexistence        bool
	OwnerLastInboundAt *time.Time
	CreatedAt          time.Time
}

type KnowledgeBase struct {
	ID                  uuid.UUID
	ClientID            uuid.UUID
	FAQ                 string
	Pricing             string
	Services            string
	Tone                string
	BookingLink         string
	QualifyingQuestions json.RawMessage
	UpdatedAt           time.Time
	CreatedAt           time.Time
}

type Lead struct {
	ID            uuid.UUID
	ClientID      uuid.UUID
	NumberID      uuid.UUID
	Phone         string
	Name          *string
	ServiceNeeded *string
	Budget        *string
	Urgency       *string
	Status        string
	Score         string
	SheetRow      int
	LastInboundAt *time.Time
	UpdatedAt     time.Time
	CreatedAt     time.Time
}

type Conversation struct {
	ID              uuid.UUID
	LeadID          uuid.UUID
	TakeoverUntil   *time.Time
	OptedOut        bool
	LastInboundAt   *time.Time
	LastOutboundAt  *time.Time
	WindowExpiresAt *time.Time
	CreatedAt       time.Time
}

type Message struct {
	ID             uuid.UUID
	ConversationID uuid.UUID
	Direction      string
	SenderType     string
	MsgType        string
	Body           string
	WAMessageID    *string
	DeliveryStatus *string
	CreatedAt      time.Time
}

type FollowUp struct {
	ID          uuid.UUID
	LeadID      uuid.UUID
	Kind        string
	Anchor      time.Time
	ScheduledAt time.Time
	Status      string
	SkipReason  *string
	SentAt      *time.Time
	CreatedAt   time.Time
}
