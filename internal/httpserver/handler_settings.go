package httpserver

import (
	"net/http"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
)

// ---- /_/api/settings & /_/api/account/* ----

func (s *Server) handleAPISettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		st, err := s.store.GetSettings()
		if err != nil {
			writeDomainError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"settings":  st,
			"effective": s.router.Snapshot().Settings,
			"version":   s.opts.Version,
			"port":      s.opts.ListenPort,
		})
	case http.MethodPut:
		var patch domain.SettingsPatch
		if err := decodeJSON(r, &patch); err != nil {
			writeDecodeError(w, err)
			return
		}
		updated, err := s.store.UpdateSettings(patch)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		_ = s.Reload()
		s.audit(domain.ActionSettingsUpdated, "", domain.ResultOK, r, "gateway settings updated")
		writeJSON(w, http.StatusOK, map[string]any{
			"settings":  updated,
			"effective": s.router.Snapshot().Settings,
		})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleAPIAccountPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeDecodeError(w, err)
		return
	}
	if len(body.NewPassword) < domain.MinPasswordLen {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "新密码长度至少需要 8 位"})
		return
	}
	owner, err := s.store.GetOwner()
	if err != nil || owner == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "账号状态异常"})
		return
	}
	if !auth.VerifyPasswordTimingSafe(body.CurrentPassword, owner.PasswordHash) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "当前密码不正确"})
		return
	}
	hash, err := auth.HashPassword(body.NewPassword)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "密码加密失败"})
		return
	}
	newVer, err := s.store.UpdateOwnerPassword(hash)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	_ = s.store.ClearTrackedSessions()
	_ = s.Reload()
	s.audit(domain.ActionPasswordChanged, owner.Username, domain.ResultOK, r, "password updated, old sessions revoked")
	s.issueTrackedSession(w, r, newVer)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAPIRevokeSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	owner := s.router.Snapshot().Owner
	if _, err := s.store.RevokeAllSessions(); err != nil {
		writeDomainError(w, err)
		return
	}
	_ = s.store.ClearTrackedSessions()
	_ = s.Reload()
	target := ""
	if owner != nil {
		target = owner.Username
	}
	s.audit(domain.ActionSessionsRevoked, target, domain.ResultOK, r, "all sessions revoked")
	w.Header().Add("Set-Cookie", auth.ClearCookie(auth.SessionCookieName, s.isSecure(r)))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
