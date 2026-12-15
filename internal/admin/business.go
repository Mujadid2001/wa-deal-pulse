package admin

import (
	"net/http"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
)

var leadStatuses = []string{
	store.LeadNew,
	store.LeadQualifying,
	store.LeadQualified,
	store.LeadBooked,
	store.LeadHumanActive,
	store.LeadFollowUpSent,
	store.LeadCold,
	store.LeadOptedOut,
	store.LeadNeedsReview,
}

var validLeadStatuses = map[string]bool{
	store.LeadNew:          true,
	store.LeadQualifying:   true,
	store.LeadQualified:    true,
	store.LeadBooked:       true,
	store.LeadHumanActive:  true,
	store.LeadFollowUpSent: true,
	store.LeadCold:         true,
	store.LeadOptedOut:     true,
	store.LeadNeedsReview:  true,
}

func selectedClientID(r *http.Request, clients []store.Client) uuid.UUID {
	raw := strings.TrimSpace(r.URL.Query().Get("client_id"))
	if raw != "" {
		if id, err := uuid.Parse(raw); err == nil {
			return id
		}
		return uuid.Nil
	}
	if len(clients) > 0 {
		return clients[0].ID
	}
	return uuid.Nil
}

func requestClientID(r *http.Request) (uuid.UUID, bool) {
	raw := strings.TrimSpace(r.PostFormValue("client_id"))
	if raw == "" {
		raw = strings.TrimSpace(r.URL.Query().Get("client_id"))
	}
	if raw == "" {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(raw)
	return id, err == nil
}

func displayLeadName(name *string, phone string) string {
	if name != nil && strings.TrimSpace(*name) != "" {
		return strings.TrimSpace(*name)
	}
	return "…" + lastFourDigits(phone)
}

func lastFourDigits(phone string) string {
	digits := make([]byte, 0, len(phone))
	for i := 0; i < len(phone); i++ {
		if phone[i] >= '0' && phone[i] <= '9' {
			digits = append(digits, phone[i])
		}
	}
	if len(digits) > 4 {
		digits = digits[len(digits)-4:]
	}
	return string(digits)
}

func formatTimePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02 15:04")
}

func formatOptionalTime(t *time.Time) string {
	if t == nil {
		return "—"
	}
	return t.Format("2006-01-02 15:04")
}
