package httpserver

import (
	"net/http"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/sysports"
	"github.com/geeyu/keyway/internal/web"
)

// handleConsole serves the Keyway System Console UI under /_/ (the gateway control plane).
func (s *Server) handleConsole(w http.ResponseWriter, r *http.Request) {
	snap := s.router.Snapshot()
	if snap.Owner == nil {
		http.Redirect(w, r, domain.SystemPrefix+"/auth/setup", http.StatusFound)
		return
	}
	if r.URL.Path != domain.SystemPrefix+"/" {
		setGatewaySecurityHeaders(w)
		s.web.RenderNotFound(w, http.StatusNotFound, snap.Settings.SiteTitle)
		return
	}
	sess := s.currentSession(r)
	if !sess.Valid {
		http.Redirect(w, r, domain.SystemPrefix+"/auth/login", http.StatusFound)
		return
	}
	s.maybeRefreshSession(w, r, sess)
	svcs := snap.Services
	if svcs == nil {
		svcs = []domain.Service{}
	}
	activeShares := 0
	if shareList, serr := s.store.ListShareLinks(""); serr == nil {
		for _, sh := range shareList {
			if !sh.IsExhausted() {
				activeShares++
			}
		}
	}
	setGatewaySecurityHeaders(w)
	s.web.RenderConsole(w, http.StatusOK, web.ConsoleBootData{
		SiteTitle:    snap.Settings.SiteTitle,
		Username:     snap.Owner.Username,
		Version:      s.opts.Version,
		Port:         s.opts.ListenPort,
		LANOrigins:   sysports.DetectLANOrigins(s.opts.ListenPort),
		Services:     svcs,
		ActiveShares: activeShares,
		Health:       s.health.Snapshot(),
		Stats:        s.stats.Snapshot(),
		Settings:     snap.Settings,
	})
}

func (s *Server) handleRootOrFallback(w http.ResponseWriter, r *http.Request) {
	snap := s.router.Snapshot()
	if snap.Owner == nil {
		http.Redirect(w, r, domain.SystemPrefix+"/auth/setup", http.StatusFound)
		return
	}

	if r.URL.Path != "/" {
		// 1. Explicit root_paths claim wins over bare-path heuristics.
		if s.handleRootPathService(w, r) {
			return
		}
		// 2. GET /<service-path> redirects cleanly to /p/<service-path>/ when authorized
		//    or when the service is public / directly reachable over LAN.
		sess := s.currentSession(r)
		if r.Method == http.MethodGet {
			if svc, rest := snap.MatchBareService(r.URL.Path); svc != nil {
				mode := svc.EffectiveAccessMode()
				directLAN := s.isDirectLANRequest(r)
				canRedirect := (sess.Valid && (mode != domain.AccessLANOnly || directLAN)) ||
					mode == domain.AccessPublic ||
					((mode == domain.AccessLAN || mode == domain.AccessLANOnly) && directLAN)
				if canRedirect {
					target := domain.ProxyPrefix + svc.Path + rest
					if rest == "" {
						target += "/"
					}
					if r.URL.RawQuery != "" {
						target += "?" + r.URL.RawQuery
					}
					http.Redirect(w, r, target, http.StatusFound)
					return
				}
			}
		}
		// 3. Root SPA default service (page-like paths) -> Referer -> Route Cookie -> Default service fallback.
		if s.handleDefaultServicePage(w, r) ||
			s.handleRefererProxy(w, r) ||
			s.handleRouteCookieProxy(w, r) ||
			s.handleDefaultServiceProxy(w, r) {
			return
		}
		setGatewaySecurityHeaders(w)
		s.web.RenderNotFound(w, http.StatusNotFound, snap.Settings.SiteTitle)
		return
	}

	// GET /: check proxy escape / backend referer first.
	if s.handleProxyEscape(w, r) || s.handleRefererProxy(w, r) {
		return
	}

	sess := s.currentSession(r)
	if !sess.Valid {
		http.Redirect(w, r, domain.SystemPrefix+"/auth/login", http.StatusFound)
		return
	}
	http.Redirect(w, r, domain.SystemPrefix+"/", http.StatusFound)
}
