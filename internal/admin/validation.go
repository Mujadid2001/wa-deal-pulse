package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
)

var commonTimezones = []string{
	"UTC",
	"Africa/Johannesburg",
	"Africa/Lagos",
	"Africa/Nairobi",
	"America/Chicago",
	"America/Denver",
	"America/Los_Angeles",
	"America/New_York",
	"America/Sao_Paulo",
	"Asia/Dhaka",
	"Asia/Dubai",
	"Asia/Hong_Kong",
	"Asia/Karachi",
	"Asia/Kathmandu",
	"Asia/Kolkata",
	"Asia/Riyadh",
	"Asia/Singapore",
	"Asia/Tokyo",
	"Australia/Sydney",
	"Europe/Berlin",
	"Europe/London",
	"Europe/Madrid",
	"Europe/Paris",
}

var errInvalidPhone = errors.New("phone must contain digits only")

var validPlans = map[string]bool{"starter": true, "growth": true}
var validStatuses = map[string]bool{"active": true, "paused": true}
var validDays = map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true}

type businessHours struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Days  []int  `json:"days"`
}

type clientForm struct {
	Name             string
	Plan             string
	Timezone         string
	HoursStart       string
	HoursEnd         string
	Days             []int
	BriefTime        string
	SheetID          string
	SheetTab         string
	CRMWebhookURL    string
	CRMWebhookSecret string
	Status           string
}

func (f clientForm) HasDay(day int) bool {
	for _, value := range f.Days {
		if value == day {
			return true
		}
	}
	return false
}

func defaultClientForm() clientForm {
	return clientForm{
		Plan:       "starter",
		Timezone:   "UTC",
		HoursStart: "09:00",
		HoursEnd:   "18:00",
		Days:       []int{1, 2, 3, 4, 5, 6},
		BriefTime:  "20:00",
		SheetTab:   "Leads",
		Status:     "active",
	}
}

func clientFormFrom(client *store.Client) clientForm {
	form := defaultClientForm()
	form.Name = client.Name
	form.Plan = client.Plan
	form.Timezone = client.Timezone
	form.BriefTime = client.BriefTime
	form.SheetID = stringValue(client.SheetID)
	form.SheetTab = client.SheetTab
	form.CRMWebhookURL = stringValue(client.CRMWebhookURL)
	form.Status = client.Status

	var hours businessHours
	if err := json.Unmarshal(client.BusinessHours, &hours); err == nil {
		form.HoursStart = hours.Start
		form.HoursEnd = hours.End
		form.Days = hours.Days
	}
	return form
}

func parseClientForm(r *http.Request) clientForm {
	form := clientForm{
		Name:             formText(r, "name"),
		Plan:             formText(r, "plan"),
		Timezone:         formText(r, "timezone"),
		HoursStart:       formText(r, "business_hours_start", "start", "hours_start"),
		HoursEnd:         formText(r, "business_hours_end", "end", "hours_end"),
		BriefTime:        formText(r, "brief_time", "brief"),
		SheetID:          formText(r, "sheet_id"),
		SheetTab:         formText(r, "sheet_tab"),
		CRMWebhookURL:    formText(r, "crm_webhook_url"),
		CRMWebhookSecret: formText(r, "crm_webhook_secret"),
		Status:           formText(r, "status"),
	}
	for _, raw := range r.PostForm["days"] {
		day, err := strconv.Atoi(strings.TrimSpace(raw))
		if err == nil && validDays[day] {
			form.Days = append(form.Days, day)
		}
	}
	return form
}

func validateClientForm(form clientForm, editing bool) (map[string]string, businessHours) {
	errors := make(map[string]string)
	hours := businessHours{Start: form.HoursStart, End: form.HoursEnd, Days: form.Days}

	if form.Name == "" {
		errors["name"] = "Name is required."
	}
	if !validPlans[form.Plan] {
		errors["plan"] = "Choose a valid plan."
	}
	if _, err := time.LoadLocation(form.Timezone); err != nil || form.Timezone == "" {
		errors["timezone"] = "Timezone must be a valid IANA timezone."
	}
	start, startOK := parseClock(form.HoursStart)
	end, endOK := parseClock(form.HoursEnd)
	if !startOK {
		errors["business_hours_start"] = "Start time must use HH:MM."
	}
	if !endOK {
		errors["business_hours_end"] = "End time must use HH:MM."
	}
	if startOK && endOK && start >= end {
		errors["business_hours_end"] = "End time must be after start time."
	}
	if form.BriefTime == "" {
		errors["brief_time"] = "Brief time is required."
	} else if _, ok := parseClock(form.BriefTime); !ok {
		errors["brief_time"] = "Brief time must use HH:MM."
	}
	if editing && !validStatuses[form.Status] {
		errors["status"] = "Choose a valid status."
	}
	return errors, hours
}

func businessHoursJSON(hours businessHours) (json.RawMessage, error) {
	raw, err := json.Marshal(hours)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

func parseClock(value string) (int, bool) {
	if len(value) != 5 || value[2] != ':' {
		return 0, false
	}
	hour, err := strconv.Atoi(value[:2])
	if err != nil || hour < 0 || hour > 23 {
		return 0, false
	}
	minute, err := strconv.Atoi(value[3:])
	if err != nil || minute < 0 || minute > 59 {
		return 0, false
	}
	return hour*60 + minute, true
}

func normalizePhone(value string) (string, error) {
	var digits strings.Builder
	for _, r := range value {
		if r == '+' || unicode.IsSpace(r) {
			continue
		}
		if r < '0' || r > '9' {
			return "", errInvalidPhone
		}
		digits.WriteRune(r)
	}
	return digits.String(), nil
}

func formText(r *http.Request, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(r.PostFormValue(key)); value != "" {
			return value
		}
	}
	return ""
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func parseClientID(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	return id, err == nil
}
