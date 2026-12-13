package followup

import (
	"testing"
	"time"
)

var (
	karachiZone    = time.FixedZone("PKT", 5*60*60)
	newYorkZone    = time.FixedZone("EST", -5*60*60)
	weekdays       = BusinessHours{Start: "09:00", End: "18:00", Days: []int{1, 2, 3, 4, 5}}
	weekdaysAndSat = BusinessHours{Start: "09:00", End: "18:00", Days: []int{1, 2, 3, 4, 5, 6}}
)

var nextAllowedCases = []struct {
	name  string
	now   time.Time
	loc   *time.Location
	hours BusinessHours
	want  time.Time
}{
	{"Karachi before opening", time.Date(2026, 12, 14, 8, 30, 0, 0, karachiZone), karachiZone, weekdaysAndSat, time.Date(2026, 12, 14, 9, 0, 0, 0, karachiZone)},
	{"Karachi after closing", time.Date(2026, 12, 14, 18, 30, 0, 0, karachiZone), karachiZone, weekdaysAndSat, time.Date(2026, 12, 15, 9, 0, 0, 0, karachiZone)},
	{"Karachi closed Sunday", time.Date(2026, 12, 13, 12, 0, 0, 0, karachiZone), karachiZone, weekdaysAndSat, time.Date(2026, 12, 14, 9, 0, 0, 0, karachiZone)},
	{"Karachi midnight edge into Monday", time.Date(2026, 12, 13, 23, 59, 0, 0, karachiZone), karachiZone, weekdaysAndSat, time.Date(2026, 12, 14, 9, 0, 0, 0, karachiZone)},
	{"Karachi inside window", time.Date(2026, 12, 14, 10, 0, 0, 0, karachiZone), karachiZone, weekdaysAndSat, time.Date(2026, 12, 14, 10, 0, 0, 0, karachiZone)},
	{"Karachi opening boundary", time.Date(2026, 12, 14, 9, 0, 0, 0, karachiZone), karachiZone, weekdaysAndSat, time.Date(2026, 12, 14, 9, 0, 0, 0, karachiZone)},
	{"Karachi closing boundary", time.Date(2026, 12, 14, 18, 0, 0, 0, karachiZone), karachiZone, weekdaysAndSat, time.Date(2026, 12, 15, 9, 0, 0, 0, karachiZone)},
	{"New York before opening", time.Date(2026, 12, 14, 8, 30, 0, 0, newYorkZone), newYorkZone, weekdays, time.Date(2026, 12, 14, 9, 0, 0, 0, newYorkZone)},
	{"New York Friday after closing", time.Date(2026, 12, 18, 18, 30, 0, 0, newYorkZone), newYorkZone, weekdays, time.Date(2026, 12, 21, 9, 0, 0, 0, newYorkZone)},
	{"New York closed Saturday", time.Date(2026, 12, 19, 12, 0, 0, 0, newYorkZone), newYorkZone, weekdays, time.Date(2026, 12, 21, 9, 0, 0, 0, newYorkZone)},
	{"New York midnight edge into Monday", time.Date(2026, 12, 20, 23, 59, 0, 0, newYorkZone), newYorkZone, weekdays, time.Date(2026, 12, 21, 9, 0, 0, 0, newYorkZone)},
	{"New York inside window", time.Date(2026, 12, 14, 10, 0, 0, 0, newYorkZone), newYorkZone, weekdays, time.Date(2026, 12, 14, 10, 0, 0, 0, newYorkZone)},
}

func TestNextAllowedTime(t *testing.T) {
	for _, test := range nextAllowedCases {
		t.Run(test.name, func(t *testing.T) {
			got := NextAllowedTime(test.now, test.loc, test.hours)
			if !got.Equal(test.want) {
				t.Fatalf("NextAllowedTime() = %s, want %s", got, test.want)
			}
		})
	}
}

func TestNextAllowedTimeMidnightOpening(t *testing.T) {
	karachi, err := time.LoadLocation("Asia/Karachi")
	if err != nil {
		t.Fatalf("load Asia/Karachi: %v", err)
	}
	hours := BusinessHours{Start: "00:00", End: "09:00", Days: []int{1}}
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, karachi)

	if got := NextAllowedTime(now, karachi, hours); !got.Equal(now) {
		t.Fatalf("NextAllowedTime() = %s, want %s", got, now)
	}
}
