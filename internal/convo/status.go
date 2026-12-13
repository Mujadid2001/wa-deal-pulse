package convo

import (
	"strings"

	"github.com/Mujadid2001/wa-deal-pulse/internal/llm"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

type Extracted = llm.Extraction

func NextStatus(current string, known Extracted, nextAction string) string {
	current = strings.TrimSpace(current)
	if current == "" {
		current = store.LeadNew
	}

	if nextAction == "booking_confirmed" && isActiveStatus(current) {
		return store.LeadBooked
	}

	switch current {
	case store.LeadNew:
		return store.LeadQualifying
	case store.LeadQualifying:
		if hasQualifyingDetails(known) {
			return store.LeadQualified
		}
	}
	return current
}

func Score(status, urgency string) string {
	status = strings.TrimSpace(status)
	urgency = strings.ToLower(strings.TrimSpace(urgency))

	if status == store.LeadQualified && urgency == "high" {
		return "hot"
	}
	if status == store.LeadQualified || status == store.LeadBooked {
		return "warm"
	}
	return "cold"
}

func hasQualifyingDetails(known Extracted) bool {
	service := strings.TrimSpace(known.ServiceNeeded)
	budget := strings.TrimSpace(known.Budget)
	urgency := strings.TrimSpace(known.Urgency)
	timeline := strings.TrimSpace(known.Timeline)
	return service != "" && budget != "" && (urgency != "" || timeline != "")
}

func isActiveStatus(status string) bool {
	switch status {
	case store.LeadNew, store.LeadQualifying, store.LeadQualified, store.LeadBooked:
		return true
	default:
		return false
	}
}
