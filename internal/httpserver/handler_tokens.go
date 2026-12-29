package httpserver

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

// ---- /_/api/tokens* ----

func (s *Server) handleAPITokens(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := s.store.ListTokens()
		if err != nil {
			writeDomainError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"tokens": list})
	case http.MethodPost:
		var body struct {
			Name       string `json:"name"`
			ServiceID  string `json:"service_id"`
			AllowWS    *bool  `json:"allow_ws"`
			ExpireDays int    `json:"expire_days"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeDecodeError(w, err)
			return
		}
		allowWS := true
		if body.AllowWS != nil {
			allowWS = *body.AllowWS
		}
		var exp *time.Time
		if body.ExpireDays > 0 {
			if body.ExpireDays > 3650 {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "过期天数不能超过 3650 天"})
				return
			}
			t := time.Now().UTC().AddDate(0, 0, body.ExpireDays)
			exp = &t
		}
		tok, raw, err := s.store.CreateToken(body.Name, body.ServiceID, allowWS, exp)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		scope := "all services"
		if tok.ServiceID != "" {
			scope = tok.ServiceID
		}
		s.audit(domain.ActionTokenCreated, tok.ID, domain.ResultOK, r, fmt.Sprintf("%s (scope=%s)", tok.Name, scope))
		writeJSON(w, http.StatusCreated, map[string]any{
			"token":     tok,
			"raw_token": raw,
		})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleAPITokenByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, domain.SystemPrefix+"/api/tokens/")
	if id == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if err := s.store.DeleteToken(id); err != nil {
		writeDomainError(w, err)
		return
	}
	s.audit(domain.ActionTokenRevoked, id, domain.ResultOK, r, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
