package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func (s *Server) handleSaveKnowledge(w http.ResponseWriter, r *http.Request) {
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

	form := knowledgeForm{
		FAQ:                 r.PostFormValue("faq"),
		Pricing:             r.PostFormValue("pricing"),
		Services:            r.PostFormValue("services"),
		Tone:                r.PostFormValue("tone"),
		BookingLink:         r.PostFormValue("booking_link"),
		QualifyingQuestions: r.PostFormValue("qualifying_questions"),
	}
	questions := splitQuestions(form.QualifyingQuestions)
	rawQuestions, err := json.Marshal(questions)
	if err != nil {
		s.renderError(ctx, w, pageData{Title: "Client"})
		return
	}
	form.QualifyingQuestions = strings.Join(questions, "\n")

	kb := &store.KnowledgeBase{
		ClientID:            clientID,
		FAQ:                 form.FAQ,
		Pricing:             form.Pricing,
		Services:            form.Services,
		Tone:                form.Tone,
		BookingLink:         form.BookingLink,
		QualifyingQuestions: rawQuestions,
	}
	if err := store.UpsertKnowledgeBase(ctx, db.Pool, kb); err != nil {
		s.renderError(ctx, w, pageData{Title: "Client"})
		return
	}
	s.renderClientDetail(ctx, w, s.csrfToken(r), http.StatusOK, clientID, detailOverrides{
		knowledgeForm: &form,
	})
}

func splitQuestions(raw string) []string {
	questions := make([]string, 0)
	for _, line := range strings.Split(raw, "\n") {
		if question := strings.TrimSpace(line); question != "" {
			questions = append(questions, question)
		}
	}
	return questions
}
