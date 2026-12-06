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
