package sync

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func TestCRMSendSignsBody(t *testing.T) {
	var gotSignature string
	var gotBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSignature = r.Header.Get(signatureHeader)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		gotBody = body
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	lead := store.Lead{
		Phone:     "+923001234567",
		Status:    store.LeadQualified,
		Score:     "hot",
		UpdatedAt: time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC),
	}
	crm := &CRM{Client: server.Client()}
	if err := crm.Send(context.Background(), server.URL, "s3cret", lead); err != nil {
		t.Fatalf("send: %v", err)
	}

	if gotSignature != signPayload("s3cret", gotBody) {
		t.Errorf("signature = %q, want %q", gotSignature, signPayload("s3cret", gotBody))
	}

	var decoded store.Lead
	if err := json.Unmarshal(gotBody, &decoded); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if decoded.Phone != lead.Phone {
		t.Errorf("phone = %q, want %q", decoded.Phone, lead.Phone)
	}
}

func TestCRMSendNon2xxIsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	crm := &CRM{Client: server.Client()}
	if err := crm.Send(context.Background(), server.URL, "s3cret", store.Lead{Phone: "+923001234567"}); err == nil {
		t.Fatal("expected error for non-2xx response")
	}
}
