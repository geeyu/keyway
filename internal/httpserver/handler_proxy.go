package httpserver

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/proxy"
	"github.com/geeyu/keyway/internal/router"
	"github.com/geeyu/keyway/internal/web"
)

func stripHostPort(hostport string) string {
	h := strings.TrimSpace(hostport)
	if h == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(h, "[]")
}

// isDirectLANRequest reports whether r arrived directly over loopback, LAN, or
// private mesh (such as NodeBabyLink 100.64.0.0/10) WITHOUT transiting the
// configured public domain edge. Strictly fail-closed so public requests arriving
// via a loopback tunnel (nginx -> NodeBabyLink -> 127.0.0.1:1314) are NEVER
// misclassified as LAN.
func (s *Server) isDirectLANRequest(r *http.Request) bool {
	snap := s.router.Snapshot()
	if pub := strings.TrimSpace(snap.Settings.PublicOrigin); pub != "" {
		if u, err := url.Parse(pub); err == nil && u.Hostname() != "" {
			pubHost := strings.ToLower(u.Hostname())
			if strings.EqualFold(stripHostPort(r.Host), pubHost) {
				return false
			}
			if xfh := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); xfh != "" {
				first := strings.TrimSpace(strings.Split(xfh, ",")[0])
				if strings.EqualFold(stripHostPort(first), pubHost) {
					return false
				}
			}
		}
	}
	// Any forwarded client header containing a non-private IP disqualifies LAN direct access.
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		for _, part := range strings.Split(xff, ",") {
			ip := net.ParseIP(strings.TrimSpace(part))
			if ip == nil || !domain.IsPrivateIP(ip) {
				return false
			}
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		ip := net.ParseIP(xri)
		if ip == nil || !domain.IsPrivateIP(ip) {
			return false
		}
	}
	return domain.IsPrivateIP(net.ParseIP(stripHostPort(r.RemoteAddr)))
}

// handlePrefixProxy handles /p/<service-path>/... requests across all 4 access modes:
//   - private:  requires owner session, scoped token, or temporary share cookie
//   - lan:      direct LAN/mesh requests pass without login; public edge requires auth
//   - lan_only: direct LAN/mesh requests pass without login; public edge strictly returns 403
//   - public:   anonymous HTTP passes through; WS requires auth/share/token (or direct LAN)
func (s *Server) handlePrefixProxy(w http.ResponseWriter, r *http.Request) {
	snap := s.router.Snapshot()
	if snap.Owner == nil {
		http.Redirect(w, r, "/setup", http.StatusFound)
		return
	}

	match := snap.MatchProxyPath(r.URL.Path)
	ws := isWebSocketUpgrade(r)
	directLAN := s.isDirectLANRequest(r)

	// Hard isolation for lan_only services: never allow traffic through the public edge.
	if match != nil && match.Service.EffectiveAccessMode() == domain.AccessLANOnly && !directLAN {
		setGatewaySecurityHeaders(w)
		http.Error(w, "该服务已设为「仅限内网 / 组网访问」，禁止通过公网域名穿透", http.StatusForbidden)
		return
	}

	// Authenticate via browser session, scoped proxy token, or single-service/single-page share cookie.
	sess := s.currentSession(r)
	authedBySession := sess.Valid
	authedByToken := false
	authedByShare := false
	shareScopeDenied := false
	shareScope := ""
	if !authedBySession && match != nil {
		authedByToken = s.verifyProxyToken(r, match.Service, ws)
		if !authedByToken {
			authedByShare, shareScopeDenied, shareScope = s.checkShareAccess(r, match.Service, match.RemainingPath, ws)
		}
	}

	// Direct LAN/mesh (for lan/lan_only) and public HTTP passthrough MUST be evaluated
	// before shareScopeDenied so a leftover single-page kw_share cookie from an earlier
	// visit never locks out legitimate LAN or public access.
	if match != nil && !authedBySession && !authedByToken && !authedByShare {
		mode := match.Service.EffectiveAccessMode()
		// Direct LAN / mesh passthrough for lan and lan_only services (supports HTTP + WS).
		if (mode == domain.AccessLAN || mode == domain.AccessLANOnly) && directLAN {
			if ws && !match.Service.WebSocket {
				http.Error(w, "WebSocket is disabled for this service", http.StatusForbidden)
				return
			}
			s.proxyMatched(w, r, match, "", true, "", ws)
			return
		}
		// Public mode: anonymous HTTP passthrough (WS still requires auth or direct LAN).
		if mode == domain.AccessPublic && (!ws || directLAN) {
			if ws && !match.Service.WebSocket {
				http.Error(w, "WebSocket is disabled for this service", http.StatusForbidden)
				return
			}
			s.proxyMatched(w, r, match, "", true, "", ws)
			return
		}
	}

	if shareScopeDenied {
		setGatewaySecurityHeaders(w)
		if !ws && strings.Contains(r.Header.Get("Accept"), "text/html") {
			s.web.RenderShareDenied(w, http.StatusForbidden, web.ShareDeniedPageData{
				SiteTitle:   snap.Settings.SiteTitle,
				RequestPath: r.URL.Path,
				LoginURL:    "/login?next=" + url.QueryEscape(r.URL.RequestURI()),
			})
			return
		}
		http.Error(w, "该临时分享链接仅授权访问指定页面，无权访问当前路径", http.StatusForbidden)
		return
	}

	if !authedBySession && !authedByToken && !authedByShare {
		if ws {
			http.Error(w, "WebSocket requires gateway authentication or access token", http.StatusUnauthorized)
			return
		}
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
		return
	}

	if authedBySession {
		s.maybeRefreshSession(w, r, sess)
	}

	if match == nil {
		setGatewaySecurityHeaders(w)
		s.web.RenderNotFound(w, http.StatusNotFound, snap.Settings.SiteTitle)
		return
	}

	if ws && !match.Service.WebSocket {
		http.Error(w, "WebSocket is disabled for this service", http.StatusForbidden)
		return
	}

	// Never inject owner SSO identity headers for anonymous temporary share recipients.
	ssoUser := ""
	if (authedBySession || authedByToken) && snap.Owner != nil {
		ssoUser = snap.Owner.Username
	}
	s.proxyMatched(w, r, match, ssoUser, authedByShare, shareScope, ws)
}

func (s *Server) proxyMatched(w http.ResponseWriter, r *http.Request, match *router.Match, ssoUser string, dropOrigin bool, shareScope string, isWS bool) {
	if match.Service.Scheme == domain.SchemeStatic {
		s.serveStaticService(w, r, match)
		return
	}
	snap := s.router.Snapshot()
	fc := proxy.ForwardContext{
		Prefix:      match.Prefix,
		Base:        proxy.BaseForPath(match.Prefix, match.RemainingPath),
		ClientIP:    s.auth.ClientIP(r),
		Proto:       s.forwardedProto(r),
		Host:        s.forwardedHost(r),
		Username:    ssoUser,
		SSOHeader:   snap.Settings.SSOUserHeader,
		SSOHMAC:     snap.Settings.SSOHMACSecret,
		DropOrigin:  dropOrigin,
		ShareScope:  shareScope,
		IsWebSocket: isWS,
	}
	if match.Prefix != "" && !isWS {
		for _, c := range auth.SetRouteCookies(match.Prefix, s.isSecure(r)) {
			w.Header().Add("Set-Cookie", c)
		}
	}
	// Clone URL path cleanly so we do not mutate shared state unexpectedly.
	rCopy := r.Clone(r.Context())
	rCopy.URL.Path = match.RemainingPath
	rCopy.URL.RawPath = ""
	s.proxy.Forward(w, rCopy, match.Service, fc)
}

func (s *Server) forwardAsIs(w http.ResponseWriter, r *http.Request, svc *domain.Service, prefix string, ssoUser string, dropOrigin bool) {
	s.forwardAsIsWithScope(w, r, svc, prefix, ssoUser, dropOrigin, "")
}

func (s *Server) forwardAsIsWithScope(w http.ResponseWriter, r *http.Request, svc *domain.Service, prefix string, ssoUser string, dropOrigin bool, shareScope string) {
	ws := isWebSocketUpgrade(r)
	if ws && !svc.WebSocket {
		http.Error(w, "WebSocket is disabled for this service", http.StatusForbidden)
		return
	}
	snap := s.router.Snapshot()
	fc := proxy.ForwardContext{
		Prefix:      prefix,
		Base:        "",
		ClientIP:    s.auth.ClientIP(r),
		Proto:       s.forwardedProto(r),
		Host:        s.forwardedHost(r),
		Username:    ssoUser,
		SSOHeader:   snap.Settings.SSOUserHeader,
		SSOHMAC:     snap.Settings.SSOHMACSecret,
		DropOrigin:  dropOrigin,
		ShareScope:  shareScope,
		IsWebSocket: ws,
	}
	if prefix != "" {
		fc.Base = prefix + "/"
		if !ws {
			for _, c := range auth.SetRouteCookies(prefix, s.isSecure(r)) {
				w.Header().Add("Set-Cookie", c)
			}
		}
	}
	s.proxy.Forward(w, r, svc, fc)
}

// handleRootPathService serves claimed root_paths (ordinary HTTP public; WS always authenticated).
func (s *Server) handleRootPathService(w http.ResponseWriter, r *http.Request) bool {
	snap := s.router.Snapshot()
	match := snap.MatchRootPath(r.URL.Path)
	if match == nil {
		return false
	}

	ws := isWebSocketUpgrade(r)
	if ws && !match.Service.WebSocket {
		http.Error(w, "WebSocket is disabled for this service", http.StatusForbidden)
		return true
	}

	if ws {
		sess := s.currentSession(r)
		byToken := false
		if !sess.Valid {
			byToken = s.verifyProxyToken(r, match.Service, true)
		}
		if !sess.Valid && !byToken {
			http.Error(w, "WebSocket requires gateway authentication or access token", http.StatusUnauthorized)
			return true
		}
		if sess.Valid {
			s.maybeRefreshSession(w, r, sess)
		}
		ssoUser := ""
		if snap.Owner != nil {
			ssoUser = snap.Owner.Username
		}
		s.forwardAsIs(w, r, match.Service, "", ssoUser, false)
		return true
	}

	// Ordinary HTTP on root_paths passes through publicly (webhooks, health callbacks, etc.).
	s.forwardAsIs(w, r, match.Service, "", "", true)
	return true
}

func (s *Server) handleFallbackAPIProxy(w http.ResponseWriter, r *http.Request) {
	if s.handleRefererProxy(w, r) || s.handleRouteCookieProxy(w, r) || s.handleDefaultServiceProxy(w, r) {
		return
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
}

func (s *Server) allowAnonymousSubresource(r *http.Request, svc *domain.Service) bool {
	if svc == nil {
		return false
	}
	ws := isWebSocketUpgrade(r)
	directLAN := s.isDirectLANRequest(r)
	switch svc.EffectiveAccessMode() {
	case domain.AccessLANOnly:
		return directLAN
	case domain.AccessLAN:
		return directLAN
	case domain.AccessPublic:
		return !ws || directLAN
	default:
		return false
	}
}

func (s *Server) handleRefererProxy(w http.ResponseWriter, r *http.Request) bool {
	referer := r.Header.Get("Referer")
	if referer == "" {
		return false
	}
	u, err := url.Parse(referer)
	if err != nil || u.Path == "" {
		return false
	}
	snap := s.router.Snapshot()
	match := snap.MatchProxyPath(u.Path)
	if match == nil {
		return false
	}
	if match.Service.EffectiveAccessMode() == domain.AccessLANOnly && !s.isDirectLANRequest(r) {
		http.Error(w, "仅限内网访问", http.StatusForbidden)
		return true
	}
	sess := s.currentSession(r)
	if sess.Valid {
		s.maybeRefreshSession(w, r, sess)
		s.forwardAsIs(w, r, match.Service, match.Prefix, snap.Owner.Username, false)
		return true
	}
	if allowed, denied, scope := s.checkShareAccess(r, match.Service, r.URL.Path, isWebSocketUpgrade(r)); allowed {
		s.forwardAsIsWithScope(w, r, match.Service, match.Prefix, "", true, scope)
		return true
	} else if denied {
		http.Error(w, "该临时分享链接仅授权访问指定页面", http.StatusForbidden)
		return true
	}
	if s.allowAnonymousSubresource(r, match.Service) {
		s.forwardAsIs(w, r, match.Service, match.Prefix, "", true)
		return true
	}
	return false
}

func (s *Server) handleRouteCookieProxy(w http.ResponseWriter, r *http.Request) bool {
	route := auth.GetRouteCookieForRequest(r.Header.Get("Cookie"), r.URL.Path, r.Header.Get("Referer"))
	if route == "" {
		return false
	}
	snap := s.router.Snapshot()
	match := snap.MatchProxyPath(route)
	if match == nil {
		return false
	}
	if match.Service.EffectiveAccessMode() == domain.AccessLANOnly && !s.isDirectLANRequest(r) {
		http.Error(w, "仅限内网访问", http.StatusForbidden)
		return true
	}
	sess := s.currentSession(r)
	if sess.Valid {
		s.maybeRefreshSession(w, r, sess)
		s.forwardAsIs(w, r, match.Service, match.Prefix, snap.Owner.Username, false)
		return true
	}
	if allowed, denied, scope := s.checkShareAccess(r, match.Service, r.URL.Path, isWebSocketUpgrade(r)); allowed {
		s.forwardAsIsWithScope(w, r, match.Service, match.Prefix, "", true, scope)
		return true
	} else if denied {
		http.Error(w, "该临时分享链接仅授权访问指定页面", http.StatusForbidden)
		return true
	}
	if s.allowAnonymousSubresource(r, match.Service) {
		s.forwardAsIs(w, r, match.Service, match.Prefix, "", true)
		return true
	}
	http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
	return true
}

func (s *Server) handleDefaultServicePage(w http.ResponseWriter, r *http.Request) bool {
	if !barePathIsPage(r.URL.Path) {
		return false
	}
	return s.handleDefaultServiceProxy(w, r)
}

func (s *Server) handleDefaultServiceProxy(w http.ResponseWriter, r *http.Request) bool {
	sess := s.currentSession(r)
	if !sess.Valid {
		return false
	}
	snap := s.router.Snapshot()
	svc := snap.DefaultService()
	if svc == nil {
		return false
	}
	s.maybeRefreshSession(w, r, sess)
	s.forwardAsIs(w, r, svc, domain.ProxyPrefix+svc.Path, snap.Owner.Username, false)
	return true
}

func (s *Server) tryForwardBackendLogin(w http.ResponseWriter, r *http.Request) bool {
	sess := s.currentSession(r)
	if !sess.Valid {
		return false
	}
	referer := r.Header.Get("Referer")
	origin := r.Header.Get("Origin")
	ct := r.Header.Get("Content-Type")
	isKeywayForm := r.URL.Path == "/login" &&
		strings.Contains(ct, "application/x-www-form-urlencoded") &&
		!strings.Contains(referer, domain.ProxyPrefix+"/") &&
		!strings.Contains(origin, domain.ProxyPrefix+"/")
	if isKeywayForm {
		return false
	}
	return s.handleRefererProxy(w, r) || s.handleRouteCookieProxy(w, r)
}

func (s *Server) handleProxyEscape(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.RawQuery == "" {
		return false
	}
	sess := s.currentSession(r)
	if !sess.Valid {
		return false
	}
	route := auth.GetRouteCookieForRequest(r.Header.Get("Cookie"), "", r.Header.Get("Referer"))
	if route == "" || !strings.HasPrefix(route, domain.ProxyPrefix+"/") {
		return false
	}
	target := strings.TrimRight(route, "/") + "/?" + r.URL.RawQuery
	http.Redirect(w, r, target, http.StatusFound)
	return true
}

func barePathIsPage(p string) bool {
	if i := strings.IndexByte(p, '?'); i >= 0 {
		p = p[:i]
	}
	lower := strings.ToLower(p)
	for _, seg := range strings.Split(lower, "/") {
		if i := strings.LastIndexByte(seg, '.'); i > 0 && i < len(seg)-1 {
			return false
		}
	}
	for _, root := range []string{
		"/api/", "/plugins/", "/_nuxt/", "/_next/", "/assets/", "/static/",
		"/vendors/", "/files/", "/favicon.", "/manifest.webmanifest",
	} {
		if strings.HasPrefix(lower, root) {
			return false
		}
	}
	return true
}
