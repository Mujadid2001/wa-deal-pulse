package admin

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/clock"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

var readinessPattern = regexp.MustCompile(`data-check="([^"]+)" data-ready="(true|false)"`)

func readinessStates(t *testing.T, body string) map[string]string {
	t.Helper()
	states := make(map[string]string)
	for _, match := range readinessPattern.FindAllStringSubmatch(body, -1) {
		states[match[1]] = match[2]
	}
	return states
}

func TestReadinessChecklistReflectsState(t *testing.T) {
	db := newAdminTestDB(t)
	server := newDBTestServer(t, db, clock.NewFakeClock(time.Now()))
	cookie := loginCookie(t, server)
	client := createStoredClient(t, db, "Readiness Client")
	keyring := newAdminTestKeyring(t)

	page := authedGet(t, server, cookie, "/admin/clients/"+client.ID.String())
	states := readinessStates(t, page.Body.String())
	for key, state := range states {
		if state != "false" {
			t.Errorf("initial readiness %s = %s, want false", key, state)
		}
	}
	if len(states) != 6 {
		t.Fatalf("readiness items = %d, want 6", len(states))
	}

	ctx := context.Background()
	for _, kind := range []string{store.SecretWAToken, store.SecretWAAppSecret, store.SecretLLMKey} {
		if err := store.SaveSecret(ctx, db.Pool, keyring, client.ID, kind, "value"); err != nil {
			t.Fatalf("save secret %s: %v", kind, err)
		}
	}
	if err := store.UpsertKnowledgeBase(ctx, db.Pool, &store.KnowledgeBase{
		ClientID: client.ID,
		FAQ:      "Filled",
	}); err != nil {
		t.Fatalf("upsert knowledge: %v", err)
	}
	sheetID := "sheet-123"
	client.SheetID = &sheetID
	if err := store.UpdateClient(ctx, db.Pool, client); err != nil {
		t.Fatalf("update client: %v", err)
	}
	owner := "923001234567"
	number := &store.Number{ClientID: client.ID, PhoneNumberID: "ready-phone", OwnerPhone: &owner}
	if err := store.CreateNumber(ctx, db.Pool, number); err != nil {
		t.Fatalf("create number: %v", err)
	}

	page = authedGet(t, server, cookie, "/admin/clients/"+client.ID.String())
	states = readinessStates(t, page.Body.String())
	for key, state := range states {
		if state != "true" {
			t.Errorf("readiness %s = %s, want true", key, state)
		}
	}
}
