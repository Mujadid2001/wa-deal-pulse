package admin

import (
	"errors"
	"net/http"

	"github.com/Mujadid2001/wa-deal-pulse/internal/jobs"
	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type syncRow struct {
	Sync        store.FailedSync
	DisplayName string
	Time        string
}

type syncPageData struct {
	pageData
	Clients  []store.Client
	ClientID uuid.UUID
	Rows     []syncRow
}

func (s *Server) handleSyncProblems(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	db, ok := s.database(w)
	if !ok {
		return
	}
	clients, err := store.ListClients(ctx, db.Pool)
	if err != nil {
		s.renderError(ctx, w, pageData{Title: "Sync problems"})
		return
	}
	clientID := selectedClientID(r, clients)
	syncs, err := store.ListFailedSyncs(ctx, db.Pool, clientID)
	if err != nil {
		s.renderError(ctx, w, pageData{Title: "Sync problems"})
		return
	}
	rows := make([]syncRow, 0, len(syncs))
	for _, entry := range syncs {
		rows = append(rows, syncRow{
			Sync:        entry,
			DisplayName: displayLeadName(entry.LeadName, entry.LeadPhone),
			Time:        entry.CreatedAt.Format("2006-01-02 15:04"),
		})
	}
	s.render(ctx, w, http.StatusOK, "sync.html", syncPageData{
		pageData: pageData{Title: "Sync problems", CSRF: s.csrfToken(r)},
		Clients:  clients,
		ClientID: clientID,
		Rows:     rows,
	})
}

func (s *Server) handleRetrySync(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	syncID, ok := parsePathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	db, ok := s.database(w)
	if !ok {
		return
	}
	clientID, ok := requestClientID(r)
	if !ok {
		var err error
		clientID, err = store.GetSyncLogClientID(ctx, db.Pool, syncID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				http.NotFound(w, r)
				return
			}
			s.renderError(ctx, w, pageData{Title: "Sync problems"})
			return
		}
	}
	entry, err := store.GetSyncLog(ctx, db.Pool, clientID, syncID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		s.renderError(ctx, w, pageData{Title: "Sync problems"})
		return
	}
	if s.cfg.Enqueuer == nil {
		http.Error(w, "enqueuer unavailable", http.StatusInternalServerError)
		return
	}
	job := jobs.SyncLead{ClientID: clientID, LeadID: entry.LeadID}
	if err := db.WithTx(ctx, func(tx pgx.Tx) error {
		return s.cfg.Enqueuer.EnqueueTx(ctx, tx, job)
	}); err != nil {
		s.renderError(ctx, w, pageData{Title: "Sync problems"})
		return
	}
	http.Redirect(w, r, "/admin/sync?client_id="+clientID.String(), http.StatusSeeOther)
}
