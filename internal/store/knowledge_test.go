package store

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func TestGetKnowledgeBaseDefaults(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)

	kb, err := GetKnowledgeBase(ctx, db.Pool, client.ID)
	if err != nil {
		t.Fatalf("get knowledge base: %v", err)
	}
	if kb.ClientID != client.ID {
		t.Errorf("client_id = %v, want %v", kb.ClientID, client.ID)
	}
	if kb.ID != uuid.Nil {
		t.Errorf("id = %v, want zero for missing knowledge base", kb.ID)
	}
	if kb.FAQ != "" || kb.Pricing != "" || kb.Services != "" || kb.Tone != "" || kb.BookingLink != "" {
		t.Errorf("expected empty defaults, got %+v", kb)
	}
	if string(kb.QualifyingQuestions) != defaultQualifyingQuestions {
		t.Errorf("qualifying_questions = %s, want %s", kb.QualifyingQuestions, defaultQualifyingQuestions)
	}
}

func TestUpsertKnowledgeBase(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	client := createTestClient(t, db)

	kb := &KnowledgeBase{
		ClientID:            client.ID,
		FAQ:                 "We open at 9am",
		Pricing:             "From $100",
		Services:            "Consulting",
		Tone:                "friendly",
		BookingLink:         "https://example.com/book",
		QualifyingQuestions: json.RawMessage(`["service","budget"]`),
	}
	if err := UpsertKnowledgeBase(ctx, db.Pool, kb); err != nil {
		t.Fatalf("upsert knowledge base: %v", err)
	}
	if kb.ID == uuid.Nil {
		t.Fatal("expected generated knowledge base id")
	}

	got, err := GetKnowledgeBase(ctx, db.Pool, client.ID)
	if err != nil {
		t.Fatalf("get knowledge base: %v", err)
	}
	if got.FAQ != "We open at 9am" || got.Pricing != "From $100" || got.Tone != "friendly" {
		t.Errorf("unexpected knowledge base: %+v", got)
	}
	var questions []string
	if err := json.Unmarshal(got.QualifyingQuestions, &questions); err != nil {
		t.Fatalf("unmarshal qualifying questions: %v", err)
	}
	if len(questions) != 2 || questions[0] != "service" || questions[1] != "budget" {
		t.Errorf("qualifying_questions = %v, want [service budget]", questions)
	}

	kb.FAQ = "We open at 10am on weekends"
	if err := UpsertKnowledgeBase(ctx, db.Pool, kb); err != nil {
		t.Fatalf("update knowledge base: %v", err)
	}

	updated, err := GetKnowledgeBase(ctx, db.Pool, client.ID)
	if err != nil {
		t.Fatalf("get updated knowledge base: %v", err)
	}
	if updated.FAQ != "We open at 10am on weekends" {
		t.Errorf("faq = %q, want updated value", updated.FAQ)
	}
	if updated.ID != kb.ID {
		t.Errorf("id = %v, want %v", updated.ID, kb.ID)
	}
}
