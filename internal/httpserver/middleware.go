package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
)

const maxJSONBodyBytes = 64 << 10 // 64 KiB

var errBodyTooLarge = errors.New("request body too large")

func (s *Server) withRecovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				if rec == http.ErrAbortHandler {
					return
				}
				log.Printf("panic: %v\n%s", rec, debug.Stack())
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) currentSession(r *http.Request) auth.SessionResult {
	owner := s.router.Snapshot().Owner
	if owner == nil || !owner.Has2FA() {
		return auth.SessionResult{}
	}
	res := s.auth.ValidateSession(r.Header.Get("Cookie"), owner.SessionVersion)
	if !res.Valid {
		return auth.SessionResult{}
	}
	if res.SessionID != "" && !s.isTrackedSessionValid(res.SessionID, owner.SessionVersion, s.auth.ClientIP(r)) {
		return auth.SessionResult{}
	}
	return res
}

func (s *Server) maybeRefreshSession(w http.ResponseWriter, r *http.Request, sess auth.SessionResult) {
	if !s.auth.ShouldRefreshSession(sess) {
		return
	}
	if sess.SessionID != "" {
		newExp := time.Now().UTC().Add(time.Duration(s.auth.SessionTTL()) * time.Second)
		s.touchSessionAsync(sess.SessionID, s.auth.ClientIP(r), newExp)
		w.Header().Add("Set-Cookie", s.auth.SetTrackedSessionCookie(sess.SessionVersion, sess.SessionID, s.isSecure(r)))
		return
	}
	// Smoothly upgrade legacy v1 cookies to SQLite-tracked device sessions on refresh.
	s.issueTrackedSession(w, r, sess.SessionVersion)
}

func (s *Server) hasPasskeys() bool {
	n, err := s.store.CountPasskeys()
	return err == nil && n > 0
}

// requireAPI enforces Same-Origin CSRF protection on write methods and requires
// an authenticated owner browser session (Access Tokens are strictly proxy-only
// and NEVER grant access to the gateway control API).
func (s *Server) requireAPI(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !auth.SameOriginRequest(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "跨站请求被拒绝"})
			return
		}
		sess := s.currentSession(r)
		if !sess.Valid {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "请先登录"})
			return
		}
		s.maybeRefreshSession(w, r, sess)
		next(w, r)
	}
}

// extractBearerToken reads a Keyway scoped token from Authorization: Bearer or ?token=
// (query fallback enables non-browser WebSocket clients that cannot set headers).
func extractBearerToken(r *http.Request) string {
	if hdr := strings.TrimSpace(r.Header.Get("Authorization")); hdr != "" {
		if len(hdr) > 7 && strings.EqualFold(hdr[:7], "bearer ") {
			return strings.TrimSpace(hdr[7:])
		}
	}
	if q := strings.TrimSpace(r.URL.Query().Get("token")); strings.HasPrefix(q, domain.TokenPrefix) {
		return q
	}
	return ""
}

// verifyProxyToken validates a scoped access token for svc (and checks allow_ws if ws is true).
func (s *Server) verifyProxyToken(r *http.Request, svc *domain.Service, isWS bool) bool {
	raw := extractBearerToken(r)
	if raw == "" {
		return false
	}
	tok, err := s.store.VerifyToken(raw)
	if err != nil || tok == nil {
		return false
	}
	if tok.ServiceID != "" && tok.ServiceID != svc.ID {
		return false
	}
	if isWS && !tok.AllowWS {
		return false
	}
	return true
}

func setGatewaySecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Cache-Control", "no-store")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeDomainError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, domain.ErrConflict), errors.Is(err, domain.ErrAlreadySetup):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, domain.ErrInvalidInput), errors.Is(err, domain.ErrDisallowedHost), errors.Is(err, domain.ErrSelfLoop):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, domain.ErrUnauthorized):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
	case errors.Is(err, domain.ErrForbidden):
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "服务器内部错误"})
	}
}

func decodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return fmt.Errorf("%w: empty request body", domain.ErrInvalidInput)
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes+1))
	if err != nil {
		return fmt.Errorf("%w: read body failed", domain.ErrInvalidInput)
	}
	if len(data) > maxJSONBodyBytes {
		return errBodyTooLarge
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("%w: invalid JSON: %v", domain.ErrInvalidInput, err)
	}
	return nil
}

func writeDecodeError(w http.ResponseWriter, err error) {
	if errors.Is(err, errBodyTooLarge) {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "请求体超过 64KB 上限"})
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
}

func isWebSocketUpgrade(r *http.Request) bool {
	return strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade") &&
		strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket")
}
