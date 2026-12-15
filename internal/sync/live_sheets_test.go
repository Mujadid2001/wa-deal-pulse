package sync

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
)

func TestNewLiveSheetsRejectsInvalidConfig(t *testing.T) {
	ctx := context.Background()

	if _, err := NewLiveSheets(ctx, ""); err == nil {
		t.Fatal("expected empty service account error")
	}
	if _, err := NewLiveSheets(ctx, "not base64"); err == nil {
		t.Fatal("expected invalid base64 error")
	}
	invalidJSON := base64.StdEncoding.EncodeToString([]byte("not json"))
	if _, err := NewLiveSheets(ctx, invalidJSON); err == nil {
		t.Fatal("expected invalid service account json error")
	}
}

func TestLiveSheetsUpsertLeadAppendsAndUpdates(t *testing.T) {
	var methods []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet:
			header := []interface{}{"phone", "name", "service_needed", "budget", "urgency", "status", "score", "updated_at"}
			if err := json.NewEncoder(w).Encode(&sheets.ValueRange{Values: [][]interface{}{header}}); err != nil {
				t.Errorf("encode header: %v", err)
			}
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, ":append"):
			if err := json.NewEncoder(w).Encode(map[string]any{
				"updates": map[string]any{"updatedRange": "Leads!A2:H2"},
			}); err != nil {
				t.Errorf("encode append: %v", err)
			}
		default:
			if err := json.NewEncoder(w).Encode(map[string]any{}); err != nil {
				t.Errorf("encode update: %v", err)
			}
		}
	}))
	defer server.Close()

	service, err := sheets.NewService(context.Background(),
		option.WithEndpoint(server.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatalf("new sheets service: %v", err)
	}
	writer := &LiveSheets{service: service}
	lead := store.Lead{
		Phone:     "+923001234567",
		Status:    store.LeadQualified,
		Score:     "hot",
		UpdatedAt: time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC),
	}
	ctx := context.Background()

	row, err := writer.UpsertLead(ctx, "sheet-1", "", 0, lead)
	if err != nil {
		t.Fatalf("append lead: %v", err)
	}
	if row != 2 {
		t.Fatalf("append row = %d, want 2", row)
	}

	row, err = writer.UpsertLead(ctx, "sheet-1", "Leads", row, lead)
	if err != nil {
		t.Fatalf("update lead: %v", err)
	}
	if row != 2 {
		t.Fatalf("update row = %d, want 2", row)
	}
	if len(methods) < 4 {
		t.Fatalf("methods = %v, want get/post/get/put", methods)
	}
	if methods[1] != http.MethodPost || methods[3] != http.MethodPut {
		t.Errorf("methods = %v, want append then update", methods)
	}

	if _, err := writer.UpsertLead(ctx, "", "Leads", 0, lead); err == nil {
		t.Fatal("expected empty sheet id error")
	}
}

func TestNewSheetsHTTPClientHasTimeout(t *testing.T) {
	creds := &google.Credentials{
		TokenSource: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "token"}),
	}
	client := newSheetsHTTPClient(context.Background(), creds)
	if client.Timeout != sheetHTTPTimeout || client.Timeout <= 0 {
		t.Fatalf("timeout = %s, want %s", client.Timeout, sheetHTTPTimeout)
	}
}
