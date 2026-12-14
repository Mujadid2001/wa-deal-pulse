package admin

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Mujadid2001/wa-deal-pulse/internal/store"
)

func (s *Server) handleSaveSecrets(w http.ResponseWriter, r *http.Request) {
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
	if s.cfg.Keyring == nil {
		http.Error(w, "encryption unavailable", http.StatusInternalServerError)
		return
	}

	values := map[string]string{
		store.SecretWAToken:     r.PostFormValue("wa_token"),
		store.SecretWAAppSecret: r.PostFormValue("wa_app_secret"),
		store.SecretLLMKey:      r.PostFormValue("llm_key"),
	}
	for kind, value := range values {
		if strings.TrimSpace(value) == "" {
			continue
		}
		if err := store.SaveSecret(ctx, db.Pool, s.cfg.Keyring, clientID, kind, value); err != nil {
			s.renderError(ctx, w, pageData{Title: "Client"})
			return
		}
	}
	s.renderClientDetail(ctx, w, s.csrfToken(r), http.StatusOK, clientID, detailOverrides{
		secretsSaved: true,
	})
}
