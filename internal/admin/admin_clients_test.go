package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
)

func authedPost(t *testing.T, server *Server, cookie *http.Cookie, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	if form.Get("csrf") == "" {
		form.Set("csrf", csrfToken(testSecret, cookie.Value))
	}
	return request(t, server, http.MethodPost, path, form, cookie)
}

func authedGet(t *testing.T, server *Server, cookie *http.Cookie, path string) *httptest.ResponseRecorder {
	t.Helper()
	return request(t, server, http.MethodGet, path, nil, cookie)
}

func baseClientForm(name string) url.Values {
	form := url.Values{
		"name":                 {name},
		"plan":                 {"starter"},
		"timezone":             {"Asia/Karachi"},
		"business_hours_start": {"09:00"},
		"business_hours_end":   {"18:00"},
		"brief_time":           {"20:00"},
	}
	for _, day := range []string{"1", "2", "3", "4", "5"} {
		form.Add("days", day)
	}
	return form
}

func createClientViaForm(t *testing.T, server *Server, cookie *http.Cookie, name string) uuid.UUID {
	t.Helper()
	w := authedPost(t, server, cookie, "/admin/clients", baseClientForm(name))
	if w.Code != http.StatusSeeOther {
		t.Fatalf("create client status = %d, body = %s", w.Code, w.Body.String())
	}
	location := w.Header().Get("Location")
	id, err := uuid.Parse(strings.TrimPrefix(location, "/admin/clients/"))
	if err != nil {
		t.Fatalf("parse location %q: %v", location, err)
	}
	return id
}

func createStoredClient(t *testing.T, db *store.DB, name string) *store.Client {
	t.Helper()
	client := &store.Client{Name: name}
	if err := store.CreateClient(context.Background(), db.Pool, client); err != nil {
		t.Fatalf("create stored client: %v", err)
	}
	return client
}

func TestCreateClient(t *testing.T) {
	db := newAdminTestDB(t)
	server := newDBTestServer(t, db, clock.NewFakeClock(time.Now()))
	cookie := loginCookie(t, server)

	id := createClientViaForm(t, server, cookie, "Acme Wellness")

	client, err := store.GetClient(context.Background(), db.Pool, id)
	if err != nil {
		t.Fatalf("get client: %v", err)
	}
	if client.Name != "Acme Wellness" || client.Timezone != "Asia/Karachi" {
		t.Errorf("client = %+v", client)
	}
	var hours businessHours
	if err := json.Unmarshal(client.BusinessHours, &hours); err != nil {
		t.Fatalf("decode hours: %v", err)
	}
	if hours.Start != "09:00" || hours.End != "18:00" || len(hours.Days) != 5 {
		t.Errorf("hours = %+v", hours)
	}

	page := authedGet(t, server, cookie, "/admin/clients")
	if page.Code != http.StatusOK {
		t.Fatalf("clients page status = %d", page.Code)
	}
	if !strings.Contains(page.Body.String(), "Acme Wellness") {
		t.Fatalf("clients page missing client: %s", page.Body.String())
	}
}

func TestAddNumberShowsWebhookDetails(t *testing.T) {
	db := newAdminTestDB(t)
	server := newDBTestServer(t, db, clock.NewFakeClock(time.Now()))
	cookie := loginCookie(t, server)
	client := createStoredClient(t, db, "Number Client")

	w := authedPost(t, server, cookie, "/admin/clients/"+client.ID.String()+"/numbers", url.Values{
		"phone_number_id": {"+92 300 1234567"},
		"display_phone":   {"+92 300 7654321"},
		"owner_phone":     {"+92 301 1112222"},
		"coexistence":     {"1"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("add number status = %d, body = %s", w.Code, w.Body.String())
	}

	numbers, err := store.ListNumbersByClient(context.Background(), db.Pool, client.ID)
	if err != nil {
		t.Fatalf("list numbers: %v", err)
	}
	if len(numbers) != 1 {
		t.Fatalf("len(numbers) = %d, want 1", len(numbers))
	}
	number := numbers[0]
	if number.PhoneNumberID != "923001234567" {
		t.Errorf("phone_number_id = %q, want normalized digits", number.PhoneNumberID)
	}
	webhookURL := "https://deals.example/webhooks/whatsapp/" + number.WebhookToken
	if !strings.Contains(w.Body.String(), webhookURL) {
		t.Fatalf("response missing webhook URL %q", webhookURL)
	}
	if !strings.Contains(w.Body.String(), number.VerifyToken) {
		t.Fatal("response missing verify token")
	}
}

func TestSaveSecretStoresCiphertextAndHidesPlaintext(t *testing.T) {
	db := newAdminTestDB(t)
	server := newDBTestServer(t, db, clock.NewFakeClock(time.Now()))
	cookie := loginCookie(t, server)
	client := createStoredClient(t, db, "Secret Client")
	keyring := newAdminTestKeyring(t)

	w := authedPost(t, server, cookie, "/admin/clients/"+client.ID.String()+"/secrets", url.Values{
		"wa_token":      {"wa-token-plaintext"},
		"wa_app_secret": {"wa-secret-plaintext"},
		"llm_key":       {"llm-key-plaintext"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("save secrets status = %d, body = %s", w.Code, w.Body.String())
	}

	for kind, plaintext := range map[string]string{
		store.SecretWAToken:     "wa-token-plaintext",
		store.SecretWAAppSecret: "wa-secret-plaintext",
		store.SecretLLMKey:      "llm-key-plaintext",
	} {
		got, err := store.GetSecret(context.Background(), db.Pool, keyring, client.ID, kind)
		if err != nil {
			t.Fatalf("get secret %s: %v", kind, err)
		}
		if got != plaintext {
			t.Errorf("secret %s = %q, want %q", kind, got, plaintext)
		}
		var ciphertext []byte
		if err := db.Pool.QueryRow(context.Background(),
			`SELECT ciphertext FROM client_secrets WHERE client_id = $1 AND kind = $2`,
			client.ID, kind).Scan(&ciphertext); err != nil {
			t.Fatalf("read ciphertext %s: %v", kind, err)
		}
		if strings.Contains(string(ciphertext), plaintext) {
			t.Errorf("ciphertext for %s contains plaintext", kind)
		}
	}

	page := authedGet(t, server, cookie, "/admin/clients/"+client.ID.String())
	for _, plaintext := range []string{"wa-token-plaintext", "wa-secret-plaintext", "llm-key-plaintext"} {
		if strings.Contains(page.Body.String(), plaintext) {
			t.Fatalf("page rendered secret %q", plaintext)
		}
	}
	if !strings.Contains(page.Body.String(), "WhatsApp token: set") {
		t.Fatal("page did not show secret as set")
	}
}

func TestKillSwitchTogglesAndRendersRow(t *testing.T) {
	db := newAdminTestDB(t)
	server := newDBTestServer(t, db, clock.NewFakeClock(time.Now()))
	cookie := loginCookie(t, server)
	client := createStoredClient(t, db, "Kill Switch Client")
	number := &store.Number{ClientID: client.ID, PhoneNumberID: "kill-phone"}
	if err := store.CreateNumber(context.Background(), db.Pool, number); err != nil {
		t.Fatalf("create number: %v", err)
	}

	path := "/admin/numbers/" + number.ID.String() + "/kill-switch"
	w := authedPost(t, server, cookie, path, url.Values{"client_id": {client.ID.String()}})
	if w.Code != http.StatusOK {
		t.Fatalf("toggle status = %d, body = %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "<!DOCTYPE") {
		t.Fatal("kill switch response is not a row fragment")
	}
	if !strings.Contains(w.Body.String(), `id="number-`+number.ID.String()+`"`) {
		t.Fatalf("response missing row id: %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "Resume AI") {
		t.Fatalf("response missing resume action: %s", w.Body.String())
	}
	got, err := store.GetNumber(context.Background(), db.Pool, client.ID, number.ID)
	if err != nil {
		t.Fatalf("get number: %v", err)
	}
	if !got.KillSwitch {
		t.Fatal("kill switch not enabled")
	}

	w = authedPost(t, server, cookie, path, url.Values{"client_id": {client.ID.String()}})
	if !strings.Contains(w.Body.String(), "Pause AI") {
		t.Fatalf("response missing pause action: %s", w.Body.String())
	}
	got, err = store.GetNumber(context.Background(), db.Pool, client.ID, number.ID)
	if err != nil {
		t.Fatalf("get number: %v", err)
	}
	if got.KillSwitch {
		t.Fatal("kill switch not disabled")
	}
}

func TestKnowledgeRoundTrip(t *testing.T) {
	db := newAdminTestDB(t)
	server := newDBTestServer(t, db, clock.NewFakeClock(time.Now()))
	cookie := loginCookie(t, server)
	client := createStoredClient(t, db, "Knowledge Client")

	form := url.Values{
		"faq":                  {"We open at 9am."},
		"pricing":              {"Consulting starts at 100."},
		"services":             {"Consulting and training."},
		"tone":                 {"Friendly and concise."},
		"booking_link":         {"https://example.com/book"},
		"qualifying_questions": {"service\nbudget\n\ntimeline"},
	}
	w := authedPost(t, server, cookie, "/admin/clients/"+client.ID.String()+"/knowledge", form)
	if w.Code != http.StatusOK {
		t.Fatalf("save knowledge status = %d, body = %s", w.Code, w.Body.String())
	}

	kb, err := store.GetKnowledgeBase(context.Background(), db.Pool, client.ID)
	if err != nil {
		t.Fatalf("get knowledge: %v", err)
	}
	if kb.FAQ != "We open at 9am." || kb.Services != "Consulting and training." {
		t.Errorf("knowledge = %+v", kb)
	}
	var questions []string
	if err := json.Unmarshal(kb.QualifyingQuestions, &questions); err != nil {
		t.Fatalf("decode questions: %v", err)
	}
	if len(questions) != 3 || questions[0] != "service" || questions[2] != "timeline" {
		t.Errorf("questions = %v", questions)
	}

	page := authedGet(t, server, cookie, "/admin/clients/"+client.ID.String())
	if !strings.Contains(page.Body.String(), "We open at 9am.") {
		t.Fatalf("page missing knowledge: %s", page.Body.String())
	}
}

func TestInvalidTimezoneRejected(t *testing.T) {
	db := newAdminTestDB(t)
	server := newDBTestServer(t, db, clock.NewFakeClock(time.Now()))
	cookie := loginCookie(t, server)

	form := baseClientForm("Bad Timezone")
	form.Set("timezone", "Mars/Olympus")
	w := authedPost(t, server, cookie, "/admin/clients", form)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusUnprocessableEntity)
	}
	if !strings.Contains(w.Body.String(), "Timezone must be a valid") {
		t.Fatalf("response missing timezone error: %s", w.Body.String())
	}
	clients, err := store.ListClients(context.Background(), db.Pool)
	if err != nil {
		t.Fatalf("list clients: %v", err)
	}
	if len(clients) != 0 {
		t.Fatalf("created %d clients for invalid timezone", len(clients))
	}
}
