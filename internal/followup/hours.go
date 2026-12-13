package followup

import (
	"strconv"
	"strings"
	"time"
)

type BusinessHours struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Days  []int  `json:"days"`
}

func NextAllowedTime(now time.Time, loc *time.Location, h BusinessHours) time.Time {
	if loc == nil {
		loc = time.UTC
	}

	start, startOK := parseClock(h.Start)
	end, endOK := parseClock(h.End)
	if !startOK || !endOK || start >= end {
		return now
	}

	openDays := make(map[int]bool, len(h.Days))
	for _, day := range h.Days {
		if day >= 1 && day <= 7 {
			openDays[day] = true
		}
	}
	if len(openDays) == 0 {
		return now
	}

	local := now.In(loc)
	if openDays[weekday(local)] && inWindow(local, start, end) {
		return now
	}

	for offset := 0; offset <= 8; offset++ {
		date := local.AddDate(0, 0, offset)
		if !openDays[weekday(date)] {
			continue
		}
		next := time.Date(date.Year(), date.Month(), date.Day(),
			start/60, start%60, 0, 0, loc)
		if offset == 0 && !next.After(local) {
			continue
		}
		return next
	}

	return now
}

func parseClock(value string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) != 2 {
		return 0, false
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, false
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return 0, false
	}
	return hour*60 + minute, true
}

func inWindow(at time.Time, start, end int) bool {
	minutes := at.Hour()*60 + at.Minute()
	return minutes >= start && minutes < end
}

func weekday(at time.Time) int {
	day := int(at.Weekday())
	if day == 0 {
		return 7
	}
	return day
}
