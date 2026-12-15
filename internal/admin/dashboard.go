package admin

import (
	"context"
	"net/http"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

type dashboardRow struct {
	Client        store.Client
	Counts        store.LeadStatusCounts
	MessagesToday int
	FailedSyncs   int
}

type dashboardPageData struct {
	pageData
	Rows []dashboardRow
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	data := dashboardPageData{pageData: pageData{Title: "Dashboard", CSRF: s.csrfToken(r)}}
	if s.cfg.DB != nil && s.cfg.DB.Pool != nil {
		rows, err := s.dashboardRows(ctx)
		if err != nil {
			s.renderError(ctx, w, pageData{Title: "Dashboard"})
			return
		}
		data.Rows = rows
	}
	s.render(ctx, w, http.StatusOK, "dashboard.html", data)
}

func (s *Server) dashboardRows(ctx context.Context) ([]dashboardRow, error) {
	clients, err := store.ListClients(ctx, s.cfg.DB.Pool)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	rows := make([]dashboardRow, 0, len(clients))
	for _, client := range clients {
		row, err := s.dashboardRow(ctx, client, now)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (s *Server) dashboardRow(ctx context.Context, client store.Client, now time.Time) (dashboardRow, error) {
	counts, err := store.GetLeadStatusCounts(ctx, s.cfg.DB.Pool, client.ID)
	if err != nil {
		return dashboardRow{}, err
	}
	from, to := clientDayRange(client.Timezone, now)
	messages, err := store.CountOutboundMessagesBetween(ctx, s.cfg.DB.Pool, client.ID, from, to)
	if err != nil {
		return dashboardRow{}, err
	}
	failed, err := store.CountFailedSyncs(ctx, s.cfg.DB.Pool, client.ID)
	if err != nil {
		return dashboardRow{}, err
	}
	return dashboardRow{
		Client:        client,
		Counts:        counts,
		MessagesToday: messages,
		FailedSyncs:   failed,
	}, nil
}

func clientDayRange(timezone string, now time.Time) (time.Time, time.Time) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	local := now.In(loc)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	return start, start.AddDate(0, 0, 1)
}
