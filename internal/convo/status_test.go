package convo

import (
	"testing"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func TestNextStatus(t *testing.T) {
	complete := Extracted{ServiceNeeded: "website", Budget: "500", Urgency: "high"}
	missingBudget := Extracted{ServiceNeeded: "website", Timeline: "next month"}

	tests := []struct {
		name       string
		current    string
		known      Extracted
		nextAction string
		want       string
	}{
		{name: "empty becomes new then qualifying", current: "", nextAction: "answer", want: store.LeadQualifying},
		{name: "new first reply", current: store.LeadNew, nextAction: "ask_question", want: store.LeadQualifying},
		{name: "new booking confirmed", current: store.LeadNew, nextAction: "booking_confirmed", want: store.LeadBooked},
		{name: "qualifying complete by urgency", current: store.LeadQualifying, known: complete, nextAction: "answer", want: store.LeadQualified},
		{
			name: "qualifying complete by timeline", current: store.LeadQualifying,
			known: Extracted{ServiceNeeded: "website", Budget: "500", Timeline: "next month"},
			want:  store.LeadQualified,
		},
		{name: "qualifying missing budget", current: store.LeadQualifying, known: missingBudget, want: store.LeadQualifying},
		{name: "qualified stays qualified", current: store.LeadQualified, known: complete, want: store.LeadQualified},
		{name: "qualified books", current: store.LeadQualified, nextAction: "booking_confirmed", want: store.LeadBooked},
		{name: "booked never moves backwards", current: store.LeadBooked, known: complete, want: store.LeadBooked},
		{name: "needs review is preserved", current: store.LeadNeedsReview, nextAction: "answer", want: store.LeadNeedsReview},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := NextStatus(test.current, test.known, test.nextAction); got != test.want {
				t.Fatalf("NextStatus(%q) = %q, want %q", test.current, got, test.want)
			}
		})
	}
}

func TestScore(t *testing.T) {
	tests := []struct {
		status  string
		urgency string
		want    string
	}{
		{status: store.LeadQualified, urgency: "high", want: "hot"},
		{status: store.LeadQualified, urgency: "medium", want: "warm"},
		{status: store.LeadQualified, urgency: "", want: "warm"},
		{status: store.LeadBooked, urgency: "high", want: "warm"},
		{status: store.LeadQualifying, urgency: "high", want: "cold"},
		{status: store.LeadNew, urgency: "high", want: "cold"},
	}

	for _, test := range tests {
		t.Run(test.status+"/"+test.urgency, func(t *testing.T) {
			if got := Score(test.status, test.urgency); got != test.want {
				t.Fatalf("Score(%q, %q) = %q, want %q", test.status, test.urgency, got, test.want)
			}
		})
	}
}
