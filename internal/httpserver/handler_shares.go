package httpserver

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
)

// ---- /api/shares & /api/shares/:id ----

func (s *Server) handleAPIShares(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		svcID := strings.TrimSpace(r.URL.Query().Get("service_id"))
		list, err := s.store.ListShareLinks(svcID)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"shares": list})
	case http.MethodPost:
		var body struct {
			ServiceID  string `json:"service_id"`
			Name       string `json:"name"`
			TargetPath string `json:"target_path"`
			TTLMinutes int    `json:"ttl_minutes"`
			MaxUses    int    `json:"max_uses"`
			AllowWS    *bool  `json:"allow_ws"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeDecodeError(w, err)
			return
		}
		if body.TTLMinutes <= 0 {
			body.TTLMinutes = 60
		}
		allowWS := true
		if body.AllowWS != nil {
			allowWS = *body.AllowWS
		}
		link, raw, err := s.store.CreateShareLinkWithPath(
			body.ServiceID,
			body.Name,
			body.TargetPath,
			allowWS,
			body.MaxUses,
			time.Duration(body.TTLMinutes)*time.Minute,
		)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		origin := s.router.Snapshot().Settings.PublicOrigin
		if origin == "" {
			origin = s.forwardedProto(r) + "://" + s.forwardedHost(r)
		}
		shareURL := strings.TrimRight(origin, "/") + "/s/" + raw

		s.audit(domain.ActionShareCreated, link.ServiceID, domain.ResultOK, r,
			fmt.Sprintf("id=%s path=%q ttl=%dm max_uses=%d", link.ID, link.TargetPath, body.TTLMinutes, link.MaxUses))
		writeJSON(w, http.StatusCreated, map[string]any{
			"share":     link,
			"raw_token": raw,
			"share_url": shareURL,
		})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleAPIShareByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/shares/")
	if id == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if err := s.store.RevokeShareLink(id); err != nil {
		writeDomainError(w, err)
		return
	}
	s.audit(domain.ActionShareRevoked, id, domain.ResultOK, r, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- Public share redemption: GET /s/<raw_token> ----

func (s *Server) handleShareRedeem(w http.ResponseWriter, r *http.Request) {
	snap := s.router.Snapshot()
	if snap.Owner == nil {
		http.Redirect(w, r, "/setup", http.StatusFound)
		return
	}
	raw := strings.TrimPrefix(r.URL.Path, "/s/")
	raw = strings.Trim(raw, "/")
	if raw == "" || strings.Contains(raw, "/") {
		setGatewaySecurityHeaders(w)
		s.web.RenderNotFound(w, http.StatusNotFound, snap.Settings.SiteTitle)
		return
	}
	link, err := s.store.RedeemShareLink(raw)
	if err != nil || link == nil {
		setGatewaySecurityHeaders(w)
		s.web.RenderNotFound(w, http.StatusNotFound, snap.Settings.SiteTitle)
		return
	}

	var target *domain.Service
	for i := range snap.Services {
		if snap.Services[i].ID == link.ServiceID {
			target = &snap.Services[i]
			break
		}
	}
	if target == nil {
		setGatewaySecurityHeaders(w)
		s.web.RenderNotFound(w, http.StatusNotFound, snap.Settings.SiteTitle)
		return
	}

	secure := s.isSecure(r)
	prefix := domain.ProxyPrefix + target.Path
	w.Header().Add("Set-Cookie", s.auth.SetShareCookie(link.ID, target.ID, link.AllowWS, link.ExpiresAt, secure))
	for _, c := range auth.SetRouteCookies(prefix, secure) {
		w.Header().Add("Set-Cookie", c)
	}
	dest := domain.BuildShareRedirectURL(prefix, link.TargetPath)
	if r.URL.Query().Get("app") == "1" && link.TargetPath == "" {
		dest = "/app/" + strings.Trim(target.Path, "/")
	}
	http.Redirect(w, r, dest, http.StatusFound)
}

// verifyShareCookie grants whole-service App Shell (/app/<slug>) access ONLY to
// service-wide share links (never to single-page scoped shares, never to other services).
func (s *Server) verifyShareCookie(r *http.Request, svc *domain.Service, isWS bool) bool {
	allowed, _, scope := s.checkShareAccess(r, svc, "/", isWS)
	return allowed && scope == "service"
}

// checkShareAccess validates kw_share against svc and remainingPath.
// Returns:
//   - allowed:     true if the request is authorized by the share cookie
//   - scopeDenied: true if the share cookie is valid for this service, but remainingPath is outside its target_path
//   - shareScope:  "page" (when scoped to target_path), "service" (whole service), or ""
func (s *Server) checkShareAccess(r *http.Request, svc *domain.Service, remainingPath string, isWS bool) (allowed bool, scopeDenied bool, shareScope string) {
	if svc == nil {
		return false, false, ""
	}
	sc := s.auth.ValidateShareCookie(r.Header.Get("Cookie"))
	if !sc.Valid || sc.ServiceID != svc.ID {
		return false, false, ""
	}
	if isWS && !sc.AllowWS {
		return false, false, ""
	}
	active, targetPath, err := s.store.VerifyShare(sc.ShareID, svc.ID, isWS)
	if err != nil || !active {
		return false, false, ""
	}
	if targetPath == "" {
		return true, false, "service"
	}
	if !domain.SharePathAllowed(targetPath, remainingPath) {
		return false, true, "page"
	}
	return true, false, "page"
}
