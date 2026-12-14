package admin

import (
	"context"
	"errors"
	"net/http"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
)

type clientsPageData struct {
	pageData
	Clients   []store.ClientSummary
	Form      clientForm
	Errors    map[string]string
	Timezones []string
}

func (s *Server) database(w http.ResponseWriter) (*store.DB, bool) {
	if s.cfg.DB == nil || s.cfg.DB.Pool == nil {
		http.Error(w, "database unavailable", http.StatusInternalServerError)
		return nil, false
	}
	return s.cfg.DB, true
}

func (s *Server) handleClients(w http.ResponseWriter, r *http.Request) {
	s.renderClients(r.Context(), w, s.csrfToken(r), http.StatusOK, defaultClientForm(), map[string]string{})
}

func (s *Server) renderClients(ctx context.Context, w http.ResponseWriter, csrf string, status int, form clientForm, fieldErrors map[string]string) {
	db, ok := s.database(w)
	if !ok {
		return
	}
	summaries, err := store.ListClientSummaries(ctx, db.Pool)
	if err != nil {
		s.renderError(ctx, w, pageData{Title: "Clients"})
		return
	}
	s.render(ctx, w, status, "clients.html", clientsPageData{
		pageData:  pageData{Title: "Clients", CSRF: csrf},
		Clients:   summaries,
		Form:      form,
		Errors:    fieldErrors,
		Timezones: commonTimezones,
	})
}

func (s *Server) handleCreateClient(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	db, ok := s.database(w)
	if !ok {
		return
	}
	form := parseClientForm(r)
	fieldErrors, hours := validateClientForm(form, false)
	if len(fieldErrors) > 0 {
		s.renderClients(ctx, w, s.csrfToken(r), http.StatusUnprocessableEntity, form, fieldErrors)
		return
	}
	rawHours, err := businessHoursJSON(hours)
	if err != nil {
		s.renderError(ctx, w, pageData{Title: "Clients"})
		return
	}
	client := &store.Client{
		Name:          form.Name,
		Plan:          form.Plan,
		Timezone:      form.Timezone,
		BusinessHours: rawHours,
		BriefTime:     form.BriefTime,
	}
	if err := store.CreateClient(ctx, db.Pool, client); err != nil {
		s.renderError(ctx, w, pageData{Title: "Clients"})
		return
	}
	http.Redirect(w, r, "/admin/clients/"+client.ID.String(), http.StatusSeeOther)
}

func (s *Server) handleClientDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := parseClientID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.renderClientDetail(r.Context(), w, s.csrfToken(r), http.StatusOK, id, detailOverrides{})
}

func (s *Server) handleUpdateClient(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := parseClientID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	db, ok := s.database(w)
	if !ok {
		return
	}
	existing, err := store.GetClient(ctx, db.Pool, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		s.renderError(ctx, w, pageData{Title: "Client"})
		return
	}
	form := parseClientForm(r)
	fieldErrors, hours := validateClientForm(form, true)
	if len(fieldErrors) > 0 {
		s.renderClientDetail(ctx, w, s.csrfToken(r), http.StatusUnprocessableEntity, id, detailOverrides{
			form:         &form,
			clientErrors: fieldErrors,
		})
		return
	}
	rawHours, err := businessHoursJSON(hours)
	if err != nil {
		s.renderError(ctx, w, pageData{Title: "Client"})
		return
	}
	updated := *existing
	updated.Name = form.Name
	updated.Plan = form.Plan
	updated.Timezone = form.Timezone
	updated.BusinessHours = rawHours
	updated.BriefTime = form.BriefTime
	updated.SheetID = optionalString(form.SheetID)
	updated.SheetTab = form.SheetTab
	updated.CRMWebhookURL = optionalString(form.CRMWebhookURL)
	if form.CRMWebhookSecret != "" {
		updated.CRMWebhookSecret = optionalString(form.CRMWebhookSecret)
	}
	updated.Status = form.Status
	if err := store.UpdateClient(ctx, db.Pool, &updated); err != nil {
		s.renderError(ctx, w, pageData{Title: "Client"})
		return
	}
	http.Redirect(w, r, "/admin/clients/"+id.String(), http.StatusSeeOther)
}

func (s *Server) renderClientDetail(ctx context.Context, w http.ResponseWriter, csrf string, status int, id uuid.UUID, overrides detailOverrides) {
	db, ok := s.database(w)
	if !ok {
		return
	}
	loaded, err := loadDetail(ctx, db, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "client not found", http.StatusNotFound)
			return
		}
		s.renderError(ctx, w, pageData{Title: "Client"})
		return
	}
	data := buildDetailPage(loaded, csrf, overrides)
	s.render(ctx, w, status, "client_detail.html", data)
}
