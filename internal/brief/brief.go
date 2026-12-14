package brief

import (
	"fmt"
	"strings"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

type HotLead = store.BriefHotLead

type Stats = store.BriefStats

func BuildBrief(clientName string, s Stats) (string, []string) {
	summary := fmt.Sprintf(
		"New leads: %d | Hot: %d | Booked: %d | Silent: %d",
		s.New, s.Hot, s.Booked, s.Silent,
	)

	hotItems := make([]string, 0, len(s.TopHot))
	for _, lead := range s.TopHot {
		hotItems = append(hotItems, fmt.Sprintf("%s - %s - %s", lead.Name, lead.Service, lead.Budget))
	}
	params := []string{summary, strings.Join(hotItems, " | ")}

	lines := []string{"Daily recap for " + clientName}
	if s.New == 0 {
		lines = append(lines, "No new leads today.", fmt.Sprintf("Silent: %d", s.Silent))
		return strings.Join(lines, "\n"), params
	}

	lines = append(lines,
		fmt.Sprintf("New leads: %d", s.New),
		fmt.Sprintf("Hot: %d", s.Hot),
		fmt.Sprintf("Booked: %d", s.Booked),
		fmt.Sprintf("Silent: %d", s.Silent),
		"",
		"Top hot leads:",
	)
	for i, lead := range s.TopHot {
		lines = append(lines, fmt.Sprintf("%d. %s - %s - %s", i+1, lead.Name, lead.Service, lead.Budget))
	}

	return strings.Join(lines, "\n"), params
}
