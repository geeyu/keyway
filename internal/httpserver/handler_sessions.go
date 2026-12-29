package httpserver

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
)

type cachedSessionState struct {
	version     int64
	active      bool
	checkedAt   time.Time
	lastTouched time.Time
}

type sessionTracker struct {
	mu      sync.RWMutex
	entries map[string]cachedSessionState
}

func newSessionTracker() *sessionTracker {
	return &sessionTracker{entries: make(map[string]cachedSessionState)}
}

func (t *sessionTracker) invalidate(sid string) {
	t.mu.Lock()
	delete(t.entries, sid)
	t.mu.Unlock()
}

func (t *sessionTracker) clear() {
	t.mu.Lock()
	t.entries = make(map[string]cachedSessionState)
	t.mu.Unlock()
}

// isTrackedSessionValid checks SQLite (with a short 15s positive memory cache so
// hot-path proxy sub-assets stay sub-millisecond while single-device revocations
// take effect immediately via invalidate()).
func (s *Server) isTrackedSessionValid(sid string, version int64, ip string) bool {
	if sid == "" {
		// Legacy v1 stateless cookie: valid until expiry or session_version bump.
		return true
	}
	now := time.Now()
	s.sessTrack.mu.RLock()
	entry, ok := s.sessTrack.entries[sid]
	s.sessTrack.mu.RUnlock()

	if ok && entry.version == version && now.Sub(entry.checkedAt) < 15*time.Second {
		if entry.active && now.Sub(entry.lastTouched) >= 5*time.Minute {
			s.touchSessionAsync(sid, ip, time.Time{})
		}
		return entry.active
	}

	active, err := s.store.IsSessionActive(sid, version)
	if err != nil {
		return false
	}
	s.sessTrack.mu.Lock()
	if len(s.sessTrack.entries) > 256 {
		s.sessTrack.entries = make(map[string]cachedSessionState)
	}
	lastTouched := entry.lastTouched
	if lastTouched.IsZero() {
		lastTouched = now
	}
	s.sessTrack.entries[sid] = cachedSessionState{
		version:     version,
		active:      active,
		checkedAt:   now,
		lastTouched: lastTouched,
	}
	s.sessTrack.mu.Unlock()

	if active && now.Sub(lastTouched) >= 5*time.Minute {
		s.touchSessionAsync(sid, ip, time.Time{})
	}
	return active
}

func (s *Server) touchSessionAsync(sid, ip string, newExpiry time.Time) {
	now := time.Now()
	s.sessTrack.mu.Lock()
	if e, ok := s.sessTrack.entries[sid]; ok {
		e.lastTouched = now
		s.sessTrack.entries[sid] = e
	}
	s.sessTrack.mu.Unlock()
	s.goBg(func(context.Context) {
		_ = s.store.TouchSession(sid, ip, newExpiry)
	})
}

// issueTrackedSession creates a SQLite-tracked device session and emits Set-Cookie.
func (s *Server) issueTrackedSession(w http.ResponseWriter, r *http.Request, sessionVersion int64) string {
	ip := s.auth.ClientIP(r)
	ua := r.UserAgent()
	label := auth.ParseDeviceLabel(ua)
	ttl := s.auth.SessionTTL()

	sess, err := s.store.CreateSession(sessionVersion, ip, ua, label, ttl)
	if err != nil {
		// Graceful fallback to stateless v1 cookie if DB write unexpectedly fails.
		w.Header().Add("Set-Cookie", s.auth.SetSessionCookie(sessionVersion, s.isSecure(r)))
		return ""
	}
	s.sessTrack.mu.Lock()
	s.sessTrack.entries[sess.ID] = cachedSessionState{
		version:     sessionVersion,
		active:      true,
		checkedAt:   time.Now(),
		lastTouched: time.Now(),
	}
	s.sessTrack.mu.Unlock()

	w.Header().Add("Set-Cookie", s.auth.SetTrackedSessionCookie(sessionVersion, sess.ID, s.isSecure(r)))
	return sess.ID
}

// ---- /api/sessions & /api/sessions/:id ----

func (s *Server) handleAPISessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	owner := s.router.Snapshot().Owner
	if owner == nil {
		writeJSON(w, http.StatusOK, map[string]any{"sessions": []domain.Session{}})
		return
	}
	cur := s.currentSession(r)
	list, err := s.store.ListActiveSessions(owner.SessionVersion)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	for i := range list {
		if cur.SessionID != "" && list[i].ID == cur.SessionID {
			list[i].Current = true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": list})
}

func (s *Server) handleAPISessionByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, domain.SystemPrefix+"/api/sessions/")
	if id == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	cur := s.currentSession(r)
	if err := s.store.RevokeSession(id); err != nil {
		writeDomainError(w, err)
		return
	}
	s.sessTrack.invalidate(id)
	s.audit(domain.ActionSessionRevoked, id, domain.ResultOK, r, "single device session revoked")

	selfRevoked := cur.SessionID != "" && cur.SessionID == id
	if selfRevoked {
		w.Header().Add("Set-Cookie", auth.ClearCookie(auth.SessionCookieName, s.isSecure(r)))
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "self_revoked": selfRevoked})
}
