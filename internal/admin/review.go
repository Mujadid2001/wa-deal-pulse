package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
)

type reviewRow struct {
	Lead        store.Lead
	DisplayName string
	Reason      string
}

type reviewPageData struct {
	pageData
	Clients  []store.Client
	ClientID uuid.UUID
	Rows     []reviewRow
}

func (s *Server) handleReview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	db, ok := s.database(w)
	if !ok {
		return
	}
	clients, err := store.ListClients(ctx, db.Pool)
	if err != nil {
		s.renderError(ctx, w, pageData{Title: "Review"})
		return
	}
	clientID := selectedClientID(r, clients)
	leads, err := store.ListLeads(ctx, db.Pool, clientID, store.LeadNeedsReview, 500, 0)
	if err != nil {
		s.renderError(ctx, w, pageData{Title: "Review"})
		return
	}
	rows := make([]reviewRow, 0, len(leads))
	for _, lead := range leads {
		rows = append(rows, reviewRow{
			Lead:        lead,
			DisplayName: displayLeadName(lead.Name, lead.Phone),
			Reason:      s.reviewReason(ctx, clientID, lead.ID),
		})
	}
	s.render(ctx, w, http.StatusOK, "review.html", reviewPageData{
		pageData: pageData{Title: "Review", CSRF: s.csrfToken(r)},
		Clients:  clients,
		ClientID: clientID,
		Rows:     rows,
	})
}

func (s *Server) reviewReason(ctx context.Context, clientID, leadID uuid.UUID) string {
	pool := s.cfg.DB.Pool
	event, err := store.LatestAuditEvent(ctx, pool, clientID, "", "lead_id", leadID.String())
	if errors.Is(err, store.ErrNotFound) {
		event, err = store.LatestAuditEvent(ctx, pool, clientID, "llm_failed", "", "")
	}
	if errors.Is(err, store.ErrNotFound) {
		event, err = store.LatestAuditEvent(ctx, pool, clientID, "needs_human_review", "", "")
	}
	if err != nil || event == nil {
		return "needs_review"
	}
	return auditReason(event)
}

func auditReason(event *store.AuditEvent) string {
	var payload map[string]any
	if err := json.Unmarshal(event.Payload, &payload); err == nil {
		if reason, ok := payload["reason"].(string); ok && reason != "" {
			return reason
		}
		if kind, ok := payload["type"].(string); ok && kind != "" {
			return event.Type + ": " + kind
		}
	}
	return event.Type
}
