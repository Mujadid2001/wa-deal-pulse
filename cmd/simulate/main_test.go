package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Mujadid2001/wa-deal-pulse/internal/wa"
)

func TestRunInboundPostsSignedPayload(t *testing.T) {
	var body []byte
	var signature string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		signature = r.Header.Get("X-Hub-Signature-256")
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	var out bytes.Buffer
	err := run(context.Background(), []string{
		"inbound",
		"--url", server.URL,
		"--secret", "demo-secret",
		"--from", "923001111111",
		"--name", "Ayesha",
		"--text", "Hello",
	}, strings.NewReader(""), &out)
	if err != nil {
		t.Fatalf("run inbound: %v", err)
	}
	if !strings.Contains(out.String(), "200") {
		t.Fatalf("output = %q, want status", out.String())
	}
	if !wa.VerifySignature("demo-secret", body, signature) {
		t.Fatal("request signature did not verify")
	}
	events, err := wa.ParseWebhook(body)
	if err != nil {
		t.Fatalf("parse payload: %v", err)
	}
	if len(events) != 1 || events[0].Kind != wa.EventInbound ||
		events[0].From != "923001111111" || events[0].ContactName != "Ayesha" ||
		events[0].Text != "Hello" {
		t.Fatalf("events = %+v", events)
	}
}

func TestRunEchoAcceptsCustomerFromAlias(t *testing.T) {
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	var out bytes.Buffer
	err := run(context.Background(), []string{
		"echo",
		"--url", server.URL,
		"--secret", "demo-secret",
		"--from", "923001111111",
		"--text", "I will handle this.",
	}, strings.NewReader(""), &out)
	if err != nil {
		t.Fatalf("run echo: %v", err)
	}
	events, err := wa.ParseWebhook(body)
	if err != nil {
		t.Fatalf("parse echo payload: %v", err)
	}
	if len(events) != 1 || events[0].Kind != wa.EventEcho ||
		events[0].From != defaultEchoFrom || events[0].To != "923001111111" ||
		events[0].Text != "I will handle this." {
		t.Fatalf("events = %+v", events)
	}
}

func TestRunRejectsBadArguments(t *testing.T) {
	var out bytes.Buffer
	if err := run(context.Background(), []string{"nope"}, strings.NewReader(""), &out); err == nil {
		t.Fatal("unknown subcommand accepted")
	}
	if err := run(context.Background(), []string{
		"inbound", "--url", "http://example.invalid", "--secret", "s", "--from", "1",
	}, strings.NewReader(""), &out); err == nil {
		t.Fatal("missing text accepted")
	}
	if _, _, err := echoPhones("", ""); err == nil {
		t.Fatal("echo without phone accepted")
	}
}
