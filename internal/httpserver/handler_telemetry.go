package httpserver

import (
	"net/http"
	"strconv"
	"time"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
)

// ---- /_/api/health, /_/api/stats, /_/api/audit ----

func (s *Server) handleAPIHealth(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"health": s.health.Snapshot()})
	case http.MethodPost:
		st := s.health.ProbeAll(r.Context(), s.router.Snapshot().Services)
		writeJSON(w, http.StatusOK, map[string]any{"health": st})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleAPIStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"stats":  s.stats.Snapshot(),
		"health": s.health.Snapshot(),
	})
}

func (s *Server) handleAPIAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	if limit <= 0 || limit > 500 {
		limit = storage.DefaultAuditLimit
	}
	if offset < 0 {
		offset = 0
	}

	aq := domain.AuditQuery{
		Action: q.Get("action"),
		Result: q.Get("result"),
		Search: q.Get("q"),
		Limit:  limit,
		Offset: offset,
	}
	if since := q.Get("since"); since != "" {
		if d, err := time.ParseDuration(since); err == nil && d > 0 {
			aq.Since = time.Now().UTC().Add(-d)
		}
	}

	events, total, err := s.store.QueryAudit(aq)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	actions, _ := s.store.AuditActions()
	if actions == nil {
		actions = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"events":  events,
		"total":   total,
		"limit":   limit,
		"offset":  offset,
		"actions": actions,
	})
}
