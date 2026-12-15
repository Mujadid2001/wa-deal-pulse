package admin

import (
	"context"
	"errors"
	"net/http"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
)

type conversationStateData struct {
	LeadID       uuid.UUID
	ClientID     uuid.UUID
	CSRF         string
	Conversation store.Conversation
	LockedUntil  string
}

type leadDetailPageData struct {
	pageData
	Lead        *store.Lead
	DisplayName string
	Messages    []store.Message
	State       conversationStateData
}

func (s *Server) handleLeadDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	leadID, ok := parsePathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	db, ok := s.database(w)
	if !ok {
		return
	}
	lead, ok := s.loadScopedLead(ctx, w, r, db, leadID)
	if !ok {
		return
	}
	conversation, err := store.GetOrCreateConversation(ctx, db.Pool, lead.ClientID, lead.ID)
	if err != nil {
		s.renderError(ctx, w, pageData{Title: "Lead"})
		return
	}
	messages, err := store.ListMessages(ctx, db.Pool, lead.ClientID, conversation.ID)
	if err != nil {
		s.renderError(ctx, w, pageData{Title: "Lead"})
		return
	}
	csrf := s.csrfToken(r)
	s.render(ctx, w, http.StatusOK, "lead_detail.html", leadDetailPageData{
		pageData:    pageData{Title: displayLeadName(lead.Name, lead.Phone), CSRF: csrf},
		Lead:        lead,
		DisplayName: displayLeadName(lead.Name, lead.Phone),
		Messages:    messages,
		State: conversationStateData{
			LeadID:       lead.ID,
			ClientID:     lead.ClientID,
			CSRF:         csrf,
			Conversation: conversation,
			LockedUntil:  formatTimePtr(conversation.TakeoverUntil),
		},
	})
}

func (s *Server) handlePauseAI(w http.ResponseWriter, r *http.Request) {
	s.applyTakeoverAction(w, r, func(ctx context.Context, lead *store.Lead, conversationID uuid.UUID) error {
		return s.controller.Pause(ctx, lead.ClientID, lead, conversationID, "admin")
	})
}

func (s *Server) handleResumeAI(w http.ResponseWriter, r *http.Request) {
	s.applyTakeoverAction(w, r, func(ctx context.Context, lead *store.Lead, conversationID uuid.UUID) error {
		return s.controller.Resume(ctx, lead.ClientID, lead, conversationID)
	})
}

func (s *Server) applyTakeoverAction(
	w http.ResponseWriter,
	r *http.Request,
	action func(context.Context, *store.Lead, uuid.UUID) error,
) {
	ctx := r.Context()
	leadID, ok := parsePathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	db, ok := s.database(w)
	if !ok {
		return
	}
	lead, ok := s.loadScopedLead(ctx, w, r, db, leadID)
	if !ok {
		return
	}
	conversation, err := store.GetOrCreateConversation(ctx, db.Pool, lead.ClientID, lead.ID)
	if err != nil {
		s.renderError(ctx, w, pageData{Title: "Lead"})
		return
	}
	if err := action(ctx, lead, conversation.ID); err != nil {
		s.renderError(ctx, w, pageData{Title: "Lead"})
		return
	}
	updated, err := store.GetConversation(ctx, db.Pool, lead.ClientID, conversation.ID)
	if err != nil {
		s.renderError(ctx, w, pageData{Title: "Lead"})
		return
	}
	s.renderNamed(ctx, w, http.StatusOK, "lead_detail.html", "conversation-state", conversationStateData{
		LeadID:       lead.ID,
		ClientID:     lead.ClientID,
		CSRF:         s.csrfToken(r),
		Conversation: *updated,
		LockedUntil:  formatTimePtr(updated.TakeoverUntil),
	})
}

func (s *Server) loadScopedLead(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	db *store.DB,
	leadID uuid.UUID,
) (*store.Lead, bool) {
	clientID, err := s.leadClientID(ctx, r, db, leadID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return nil, false
		}
		s.renderError(ctx, w, pageData{Title: "Lead"})
		return nil, false
	}
	lead, err := store.GetLead(ctx, db.Pool, clientID, leadID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return nil, false
		}
		s.renderError(ctx, w, pageData{Title: "Lead"})
		return nil, false
	}
	return lead, true
}

func (s *Server) leadClientID(ctx context.Context, r *http.Request, db *store.DB, leadID uuid.UUID) (uuid.UUID, error) {
	if id, ok := requestClientID(r); ok {
		return id, nil
	}
	return store.GetLeadClientID(ctx, db.Pool, leadID)
}

func parsePathID(r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	return id, err == nil
}
