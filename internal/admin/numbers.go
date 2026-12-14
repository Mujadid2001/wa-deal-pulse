package admin

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
	"github.com/google/uuid"
)

type addNumberForm struct {
	PhoneNumberID string
	DisplayPhone  string
	OwnerPhone    string
	Coexistence   bool
}

func defaultAddNumberForm() addNumberForm {
	return addNumberForm{}
}

func parseAddNumberForm(r *http.Request) addNumberForm {
	return addNumberForm{
		PhoneNumberID: strings.TrimSpace(r.PostFormValue("phone_number_id")),
		DisplayPhone:  strings.TrimSpace(r.PostFormValue("display_phone")),
		OwnerPhone:    strings.TrimSpace(r.PostFormValue("owner_phone")),
		Coexistence:   checkboxValue(r.PostFormValue("coexistence")),
	}
}

func checkboxValue(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "0", "false", "off":
		return false
	default:
		return true
	}
}

func (s *Server) handleAddNumber(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	clientID, ok := parseClientID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	db, ok := s.database(w)
	if !ok {
		return
	}
	if _, err := store.GetClient(ctx, db.Pool, clientID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		s.renderError(ctx, w, pageData{Title: "Client"})
		return
	}

	form := parseAddNumberForm(r)
	fieldErrors, phoneID, displayPhone, ownerPhone := validateNumberForm(form)
	if len(fieldErrors) > 0 {
		s.renderClientDetail(ctx, w, s.csrfToken(r), http.StatusUnprocessableEntity, clientID, detailOverrides{
			addForm:   &form,
			addErrors: fieldErrors,
		})
		return
	}

	number := &store.Number{
		ClientID:      clientID,
		PhoneNumberID: phoneID,
		DisplayPhone:  optionalString(displayPhone),
		OwnerPhone:    optionalString(ownerPhone),
		Coexistence:   form.Coexistence,
	}
	if err := store.CreateNumber(ctx, db.Pool, number); err != nil {
		fieldErrors["number"] = "Could not add this number."
		s.renderClientDetail(ctx, w, s.csrfToken(r), http.StatusUnprocessableEntity, clientID, detailOverrides{
			addForm:   &form,
			addErrors: fieldErrors,
		})
		return
	}

	base := strings.TrimRight(s.cfg.PublicBaseURL, "/")
	s.renderClientDetail(ctx, w, s.csrfToken(r), http.StatusOK, clientID, detailOverrides{
		newNumber: &numberCreated{
			WebhookURL:  base + "/webhooks/whatsapp/" + number.WebhookToken,
			VerifyToken: number.VerifyToken,
		},
	})
}

func validateNumberForm(form addNumberForm) (map[string]string, string, string, string) {
	fieldErrors := make(map[string]string)
	phoneID, err := normalizePhone(form.PhoneNumberID)
	if form.PhoneNumberID == "" || err != nil || phoneID == "" {
		fieldErrors["phone_number_id"] = "Phone number ID must contain digits only."
	}
	displayPhone, err := normalizePhone(form.DisplayPhone)
	if form.DisplayPhone != "" && err != nil {
		fieldErrors["display_phone"] = "Display phone must contain digits only."
	}
	ownerPhone, err := normalizePhone(form.OwnerPhone)
	if form.OwnerPhone != "" && err != nil {
		fieldErrors["owner_phone"] = "Owner phone must contain digits only."
	}
	return fieldErrors, phoneID, displayPhone, ownerPhone
}

func resolveNumberClient(ctx context.Context, db *store.DB, numberID uuid.UUID, rawClientID string) (uuid.UUID, error) {
	if rawClientID != "" {
		return uuid.Parse(rawClientID)
	}
	number, err := store.GetNumberByID(ctx, db.Pool, numberID)
	if err != nil {
		return uuid.Nil, err
	}
	return number.ClientID, nil
}

func (s *Server) handleKillSwitch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	numberID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	db, ok := s.database(w)
	if !ok {
		return
	}
	clientID, err := resolveNumberClient(ctx, db, numberID, r.PostFormValue("client_id"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "invalid client", http.StatusBadRequest)
		return
	}
	number, err := store.GetNumber(ctx, db.Pool, clientID, numberID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		s.renderError(ctx, w, pageData{Title: "Client"})
		return
	}
	nextState := !number.KillSwitch
	if err := store.SetKillSwitch(ctx, db.Pool, clientID, numberID, nextState); err != nil {
		s.renderError(ctx, w, pageData{Title: "Client"})
		return
	}
	number.KillSwitch = nextState
	s.renderNamed(ctx, w, http.StatusOK, "client_detail.html", "number-row", numberRowData{
		Number:   *number,
		ClientID: clientID,
		CSRF:     s.csrfToken(r),
	})
}
