package sync

import (
	"context"
	"encoding/json"
	"errors"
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

type failingBody struct{}

func (failingBody) Read([]byte) (int, error) {
	return 0, errors.New("read boom")
}

func (failingBody) Close() error {
	return nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestCRMSendReportsBodyReadError(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       failingBody{},
			Header:     make(http.Header),
			Request:    req,
		}, nil
	})}
	crm := &CRM{Client: client}
	if err := crm.Send(context.Background(), "https://crm.example/hook", "s3cret", store.Lead{}); err == nil {
		t.Fatal("expected body read error")
	}
}

func TestCRMClientUsesHTTPTimeout(t *testing.T) {
	if got := (&CRM{}).httpClient().Timeout; got != crmHTTPTimeout {
		t.Fatalf("default timeout = %s, want %s", got, crmHTTPTimeout)
	}
	zero := &CRM{Client: &http.Client{}}
	if got := zero.httpClient().Timeout; got != crmHTTPTimeout || zero.Client.Timeout != 0 {
		t.Fatalf("zero client timeout = %s (original %s)", got, zero.Client.Timeout)
	}
}
