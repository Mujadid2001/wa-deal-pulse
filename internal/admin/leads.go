package admin

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
)

const leadsPageSize = 25

type leadListRow struct {
	Lead        store.Lead
	DisplayName string
	LastMessage string
}

type leadsPageData struct {
	pageData
	Clients  []store.Client
	ClientID uuid.UUID
	Status   string
	Statuses []string
	Rows     []leadListRow
	Page     int
	HasPrev  bool
	HasNext  bool
	PrevPage int
	NextPage int
}

func (s *Server) handleLeads(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	db, ok := s.database(w)
	if !ok {
		return
	}
	clients, err := store.ListClients(ctx, db.Pool)
	if err != nil {
		s.renderError(ctx, w, pageData{Title: "Leads"})
		return
	}
	clientID := selectedClientID(r, clients)
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && !validLeadStatuses[status] {
		status = ""
	}
	page := parsePage(r.URL.Query().Get("page"))
	offset := (page - 1) * leadsPageSize

	leads, err := store.ListLeads(ctx, db.Pool, clientID, status, leadsPageSize+1, offset)
	if err != nil {
		s.renderError(ctx, w, pageData{Title: "Leads"})
		return
	}
	hasNext := len(leads) > leadsPageSize
	if hasNext {
		leads = leads[:leadsPageSize]
	}
	rows := make([]leadListRow, 0, len(leads))
	for _, lead := range leads {
		lastMessage := formatOptionalTime(lead.LastInboundAt)
		if lead.LastInboundAt == nil {
			lastMessage = formatOptionalTime(&lead.UpdatedAt)
		}
		rows = append(rows, leadListRow{
			Lead:        lead,
			DisplayName: displayLeadName(lead.Name, lead.Phone),
			LastMessage: lastMessage,
		})
	}
	s.render(ctx, w, http.StatusOK, "leads.html", leadsPageData{
		pageData: pageData{Title: "Leads", CSRF: s.csrfToken(r)},
		Clients:  clients,
		ClientID: clientID,
		Status:   status,
		Statuses: leadStatuses,
		Rows:     rows,
		Page:     page,
		HasPrev:  page > 1,
		HasNext:  hasNext,
		PrevPage: page - 1,
		NextPage: page + 1,
	})
}

func parsePage(raw string) int {
	page, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || page < 1 {
		return 1
	}
	return page
}
