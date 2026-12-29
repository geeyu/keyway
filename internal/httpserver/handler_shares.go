package httpserver

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	pathpkg "path"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/proxy"
	"github.com/geeyu/keyway/internal/router"
	"github.com/geeyu/keyway/internal/sysports"
	"github.com/geeyu/keyway/internal/web"
)

// ---- /_/api/shares & /_/api/shares/:id ----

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
			TargetType string `json:"target_type"` // "service" | "upstream" | "static"
			ServiceID  string `json:"service_id"`
			TargetPath string `json:"target_path"`
			TargetURL  string `json:"target_url"`
			Name       string `json:"name"`
			Slug       string `json:"slug"`
			Network    string `json:"network"`    // "public" | "lan"
			Capability string `json:"capability"` // "readonly" | "interactive" | "realtime"
			Passcode   string `json:"passcode"`   // "" | "auto" | 4-64 chars
			MaxUses    int    `json:"max_uses"`
			TTLMinutes int    `json:"ttl_minutes"`
			TTLSeconds int    `json:"ttl_seconds"`
			Permanent  bool   `json:"permanent"`
			AllowWS    *bool  `json:"allow_ws"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeDecodeError(w, err)
			return
		}

		// Determine TTL: permanent => 0; explicit ttl_seconds/ttl_minutes => exact; otherwise default 7d.
		var ttl time.Duration
		switch {
		case body.Permanent:
			ttl = 0
		case body.TTLSeconds > 0:
			ttl = time.Duration(body.TTLSeconds) * time.Second
		case body.TTLMinutes > 0:
			ttl = time.Duration(body.TTLMinutes) * time.Minute
		default:
			ttl = 7 * 24 * time.Hour
		}

		capMode := domain.ShareCapability(strings.TrimSpace(body.Capability))
		if capMode == "" && body.AllowWS != nil && *body.AllowWS {
			capMode = domain.ShareCapRealtime
		}

		passcode := strings.TrimSpace(body.Passcode)
		generatedPasscode := ""
		if strings.EqualFold(passcode, "auto") {
			code, err := domain.GeneratePasscode(6)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "生成随机口令失败"})
				return
			}
			passcode = code
			generatedPasscode = code
		}

		link, rawKey, err := s.store.CreateShare(domain.CreateShareInput{
			Name:       body.Name,
			Slug:       body.Slug,
			TargetType: domain.ShareTargetType(strings.TrimSpace(body.TargetType)),
			ServiceID:  body.ServiceID,
			TargetPath: body.TargetPath,
			TargetURL:  body.TargetURL,
			Network:    domain.ShareNetwork(strings.TrimSpace(body.Network)),
			Capability: capMode,
			Passcode:   passcode,
			MaxUses:    body.MaxUses,
			TTL:        ttl,
		}, s.proxy.Dialer().AssertNotSelfTarget)
		if err != nil {
			writeDomainError(w, err)
			return
		}

		sharePath := domain.SharePrefix + "/" + rawKey + "/"
		pubOrigin := strings.TrimRight(s.router.Snapshot().Settings.PublicOrigin, "/")
		if pubOrigin == "" && !s.isDirectLANRequest(r) {
			pubOrigin = s.forwardedProto(r) + "://" + s.forwardedHost(r)
		}
		lanOrigins := sysports.DetectLANOrigins(s.opts.ListenPort)
		lanURL := ""
		if len(lanOrigins) > 0 {
			lanURL = strings.TrimRight(lanOrigins[0], "/") + sharePath
		}
		pubURL := ""
		if link.EffectiveNetwork() == domain.ShareNetworkPublic && pubOrigin != "" {
			pubURL = pubOrigin + sharePath
		}
		primaryURL := pubURL
		if primaryURL == "" {
			primaryURL = lanURL
		}
		if primaryURL == "" {
			primaryURL = s.forwardedProto(r) + "://" + s.forwardedHost(r) + sharePath
		}

		auditTarget := link.ServiceID
		if auditTarget == "" {
			auditTarget = link.TargetURL
		}
		ttlLabel := "permanent"
		if ttl > 0 {
			ttlLabel = ttl.String()
		}
		s.audit(domain.ActionShareCreated, auditTarget, domain.ResultOK, r,
			fmt.Sprintf("id=%s type=%s net=%s gate=%s cap=%s ttl=%s max_uses=%d",
				link.ID, link.TargetType, link.Network, link.Gate, link.Capability, ttlLabel, link.MaxUses))

		resp := map[string]any{
			"share":      link,
			"raw_key":    rawKey,
			"share_path": sharePath,
			"share_url":  primaryURL,
			"lan_url":    lanURL,
		}
		if pubURL != "" {
			resp["public_url"] = pubURL
		}
		if generatedPasscode != "" {
			resp["passcode"] = generatedPasscode
		}
		writeJSON(w, http.StatusCreated, resp)

	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleAPISharesClean(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	n, err := s.store.PruneShareLinks()
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if n > 0 {
		s.audit(domain.ActionSharePruned, "", domain.ResultOK, r, fmt.Sprintf("pruned=%d", n))
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pruned": n})
}

func (s *Server) handleAPIShareByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, domain.SystemPrefix+"/api/shares/")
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

// ---- Passcode unlock endpoint: POST /_/auth/share-unlock ----

func (s *Server) handleShareUnlock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	snap := s.router.Snapshot()
	siteTitle := snap.Settings.SiteTitle

	if !auth.SameOriginRequest(r) {
		setGatewaySecurityHeaders(w)
		s.web.RenderShareUnlock(w, http.StatusForbidden, web.ShareUnlockPageData{
			SiteTitle: siteTitle,
			Error:     "跨站请求被拒绝",
		})
		return
	}
	if err := r.ParseForm(); err != nil {
		setGatewaySecurityHeaders(w)
		s.web.RenderShareUnlock(w, http.StatusBadRequest, web.ShareUnlockPageData{
			SiteTitle: siteTitle,
			Error:     "请求解析失败",
		})
		return
	}

	key := strings.Trim(strings.TrimSpace(r.FormValue("key")), "/")
	passcode := strings.TrimSpace(r.FormValue("passcode"))
	next := strings.TrimSpace(r.FormValue("next"))
	sharePrefix := domain.SharePrefix + "/" + key + "/"
	if !strings.HasPrefix(next, sharePrefix) || strings.ContainsAny(next, "\r\n") {
		next = sharePrefix
	}

	link, err := s.store.LookupShareByKey(key)
	if err != nil || link == nil || link.IsExpired(time.Now().UTC()) {
		setGatewaySecurityHeaders(w)
		s.web.RenderNotFound(w, http.StatusNotFound, siteTitle)
		return
	}
	if link.EffectiveNetwork() == domain.ShareNetworkLAN && !s.isDirectLANRequest(r) {
		setGatewaySecurityHeaders(w)
		http.Error(w, "该分享仅限内网 / 组网访问，禁止通过公网域名打开", http.StatusForbidden)
		return
	}
	if link.IsExhausted() {
		setGatewaySecurityHeaders(w)
		http.Error(w, "该分享链接已达到最大访问次数上限", http.StatusGone)
		return
	}
	if !link.HasPasscode {
		http.Redirect(w, r, next, http.StatusFound)
		return
	}

	ip := s.auth.ClientIP(r)
	rateKey := "share_unlock|" + ip + "|" + link.ID
	if s.shareLimiter.IsBlocked(rateKey) {
		setGatewaySecurityHeaders(w)
		s.web.RenderShareUnlock(w, http.StatusTooManyRequests, web.ShareUnlockPageData{
			SiteTitle: siteTitle,
			ShareName: shareDisplayTitle(*link),
			ShareKey:  key,
			Next:      next,
			Error:     "尝试次数过多，请 15 分钟后再试",
		})
		return
	}

	if bcrypt.CompareHashAndPassword([]byte(link.PasscodeHash), []byte(passcode)) != nil {
		s.shareLimiter.RecordFailure(rateKey)
		setGatewaySecurityHeaders(w)
		s.web.RenderShareUnlock(w, http.StatusUnauthorized, web.ShareUnlockPageData{
			SiteTitle: siteTitle,
			ShareName: shareDisplayTitle(*link),
			ShareKey:  key,
			Next:      next,
			Error:     "访问口令不正确，请重试",
		})
		return
	}

	s.shareLimiter.Reset(rateKey)
	secure := s.isSecure(r)
	w.Header().Add("Set-Cookie", s.auth.SetShareUnlockCookie(link.ID, link.TokenHash, sharePrefix, link.ExpiresAt, secure))
	http.Redirect(w, r, next, http.StatusFound)
}

// ---- Path-native decoupled Share proxy & static hosting: /s/<key>[/<subpath>] ----

func (s *Server) handleShareProxy(w http.ResponseWriter, r *http.Request) {
	snap := s.router.Snapshot()
	if snap.Owner == nil {
		http.Redirect(w, r, domain.SystemPrefix+"/auth/setup", http.StatusFound)
		return
	}

	key, hasSlash, rem := parseShareURLPath(r.URL.Path)
	if key == "" {
		setGatewaySecurityHeaders(w)
		s.web.RenderNotFound(w, http.StatusNotFound, snap.Settings.SiteTitle)
		return
	}

	link, err := s.store.LookupShareByKey(key)
	if err != nil || link == nil || link.IsExpired(time.Now().UTC()) {
		setGatewaySecurityHeaders(w)
		s.web.RenderNotFound(w, http.StatusNotFound, snap.Settings.SiteTitle)
		return
	}

	directLAN := s.isDirectLANRequest(r)
	if link.EffectiveNetwork() == domain.ShareNetworkLAN && !directLAN {
		setGatewaySecurityHeaders(w)
		if !isWebSocketUpgrade(r) && strings.Contains(r.Header.Get("Accept"), "text/html") {
			s.web.RenderShareDenied(w, http.StatusForbidden, web.ShareDeniedPageData{
				SiteTitle:   snap.Settings.SiteTitle,
				RequestPath: r.URL.Path,
				Reason:      "该分享仅限内网 / 组网环境访问，已拒绝公网域名请求",
				LoginURL:    domain.SystemPrefix + "/auth/login",
			})
			return
		}
		http.Error(w, "该分享仅限内网 / 组网访问，禁止通过公网域名打开", http.StatusForbidden)
		return
	}

	virtSvc, singleFileScope, defaultQuery, statusCode, resolveErr := s.resolveShareTarget(snap, *link, directLAN)
	if resolveErr != "" {
		setGatewaySecurityHeaders(w)
		if statusCode == http.StatusForbidden {
			http.Error(w, resolveErr, http.StatusForbidden)
			return
		}
		s.web.RenderNotFound(w, http.StatusNotFound, snap.Settings.SiteTitle)
		return
	}

	// Mandatory anti-leak and anti-index headers on every share response.
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	sharePrefix := domain.SharePrefix + "/" + key
	cookiePath := sharePrefix + "/"

	// Normalize /s/<key> -> /s/<key>/ for GET/HEAD so relative sub-assets resolve cleanly
	// and Path=/s/<key>/ cookies always match.
	if !hasSlash && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		dest := cookiePath
		if r.URL.RawQuery != "" {
			dest += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, dest, http.StatusFound)
		return
	}

	// Passcode gate (orthogonal to network & lifecycle).
	if link.HasPasscode && !s.auth.ValidateShareUnlockCookie(r.Header.Get("Cookie"), link.ID, link.TokenHash) {
		if link.IsExhausted() {
			setGatewaySecurityHeaders(w)
			http.Error(w, "该分享链接已达到最大访问次数上限", http.StatusGone)
			return
		}
		if isWebSocketUpgrade(r) || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			http.Error(w, "该分享需要口令解锁", http.StatusUnauthorized)
			return
		}
		setGatewaySecurityHeaders(w)
		s.web.RenderShareUnlock(w, http.StatusUnauthorized, web.ShareUnlockPageData{
			SiteTitle: snap.Settings.SiteTitle,
			ShareName: shareDisplayTitle(*link),
			ShareKey:  key,
			Next:      r.URL.RequestURI(),
		})
		return
	}

	// Max-uses enforcement (path-scoped kw_sv prevents sub-assets from double-counting).
	if link.MaxUses > 0 {
		if !s.auth.ValidateShareVisitCookie(r.Header.Get("Cookie"), link.ID) {
			ok, cerr := s.store.ConsumeShareUse(link.ID)
			if cerr != nil || !ok {
				setGatewaySecurityHeaders(w)
				http.Error(w, "该分享链接已达到最大访问次数上限", http.StatusGone)
				return
			}
			w.Header().Add("Set-Cookie", s.auth.SetShareVisitCookie(link.ID, cookiePath, link.ExpiresAt, s.isSecure(r)))
		}
	} else if (rem == "/" || rem == "") && r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html") {
		shareID := link.ID
		s.goBg(func(context.Context) {
			s.store.TouchShareUse(shareID)
		})
	}

	// Capability enforcement (readonly | interactive | realtime).
	ws := isWebSocketUpgrade(r)
	capMode := link.EffectiveCapability()
	if ws {
		if capMode != domain.ShareCapRealtime || !virtSvc.WebSocket {
			http.Error(w, "该分享未开启 WebSocket 权限", http.StatusForbidden)
			return
		}
	} else if capMode == domain.ShareCapReadOnly {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			http.Error(w, "该分享为只读模式，禁止写操作", http.StatusMethodNotAllowed)
			return
		}
	}

	// For single-file service shares (e.g. TargetPath="/report.html"), ensure guest cannot reach sibling files.
	if singleFileScope != "" && rem != "" && rem != "/" {
		parentDir := pathpkg.Dir(singleFileScope)
		serviceRel := pathpkg.Join(parentDir, rem)
		if strings.HasSuffix(rem, "/") && serviceRel != "/" {
			serviceRel += "/"
		}
		if !domain.SharePathAllowed(singleFileScope, serviceRel) {
			setGatewaySecurityHeaders(w)
			http.Error(w, "该分享仅授权访问指定资源，无权访问当前路径", http.StatusForbidden)
			return
		}
	}

	match := &router.Match{
		Service:       &virtSvc,
		Prefix:        sharePrefix,
		RemainingPath: rem,
	}
	if virtSvc.Scheme == domain.SchemeStatic {
		s.serveStaticService(w, r, match)
		return
	}

	rCopy := r.Clone(r.Context())
	rCopy.URL.Path = rem
	rCopy.URL.RawPath = ""
	if (rem == "" || rem == "/") && rCopy.URL.RawQuery == "" && defaultQuery != "" {
		rCopy.URL.RawQuery = defaultQuery
	}
	fc := s.buildForwardContext(r, snap, sharePrefix, proxy.BaseForPath(sharePrefix, rem), "", true, "share", ws)
	s.proxy.Forward(w, rCopy, &virtSvc, fc)
}

// handleShareRefererProxy serves root-relative sub-assets or API calls emitted by a legacy SPA
// running inside /s/<key>/... (enabled by Referrer-Policy: same-origin).
func (s *Server) handleShareRefererProxy(w http.ResponseWriter, r *http.Request, refererPath string) bool {
	key, _, _ := parseShareURLPath(refererPath)
	if key == "" {
		return false
	}
	link, err := s.store.LookupShareByKey(key)
	if err != nil || link == nil || link.IsExpired(time.Now().UTC()) {
		return false
	}
	directLAN := s.isDirectLANRequest(r)
	if link.EffectiveNetwork() == domain.ShareNetworkLAN && !directLAN {
		http.Error(w, "该分享仅限内网 / 组网访问", http.StatusForbidden)
		return true
	}
	// Passcode shares require path-scoped unlock cookie (which is only sent under /s/<key>/),
	// so root-relative bypass is disallowed on passcode shares.
	if link.HasPasscode {
		return false
	}
	// Usage-limited shares require an active visit slot; root-relative Referer requests
	// never carry the path-scoped kw_sv cookie, so block uncounted bypasses cleanly.
	if link.MaxUses > 0 {
		return false
	}

	snap := s.router.Snapshot()
	virtSvc, singleFileScope, _, _, resolveErr := s.resolveShareTarget(snap, *link, directLAN)
	if resolveErr != "" || virtSvc.Scheme == domain.SchemeStatic {
		return false
	}

	ws := isWebSocketUpgrade(r)
	capMode := link.EffectiveCapability()
	if ws && (capMode != domain.ShareCapRealtime || !virtSvc.WebSocket) {
		http.Error(w, "该分享未开启 WebSocket 权限", http.StatusForbidden)
		return true
	}
	if !ws && capMode == domain.ShareCapReadOnly &&
		r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
		http.Error(w, "该分享为只读模式，禁止写操作", http.StatusMethodNotAllowed)
		return true
	}
	// Enforce subpath scope for BOTH directory and single-file shares so a scoped share
	// (e.g. /2026-q1/ or /reports/a.html) can NEVER escape via Referer to sibling paths.
	if link.TargetPath != "" && !domain.SharePathAllowed(link.TargetPath, r.URL.Path) {
		http.Error(w, "该分享仅授权访问指定范围", http.StatusForbidden)
		return true
	}
	if singleFileScope != "" && !domain.SharePathAllowed(singleFileScope, r.URL.Path) {
		http.Error(w, "该分享仅授权访问指定资源", http.StatusForbidden)
		return true
	}

	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")

	// Clear BackendPath after scope verification so root-relative sub-assets
	// (e.g. /assets/app.js or /reports/style.css) resolve from upstream origin root
	// rather than doubling BackendPath (e.g. /reports/reports/style.css).
	rootSvc := virtSvc
	if link.EffectiveTargetType() == domain.ShareTargetService && link.TargetPath != "" {
		if orig := snap.ByID[link.ServiceID]; orig != nil {
			rootSvc = *orig
		}
	} else if link.EffectiveTargetType() == domain.ShareTargetUpstream {
		rootSvc.BackendPath = ""
	}
	fc := s.buildForwardContext(r, snap, domain.SharePrefix+"/"+key, "", "", true, "share", ws)
	s.proxy.Forward(w, r, &rootSvc, fc)
	return true
}

func (s *Server) resolveShareTarget(snap *router.Snapshot, link domain.ShareLink, directLAN bool) (virtSvc domain.Service, singleFileScope string, defaultQuery string, statusCode int, errMsg string) {
	switch link.EffectiveTargetType() {
	case domain.ShareTargetService:
		orig, ok := snap.ByID[link.ServiceID]
		if !ok || orig == nil {
			return domain.Service{}, "", "", http.StatusNotFound, "not found"
		}
		if orig.EffectiveAccessMode() == domain.AccessLANOnly && !directLAN {
			return domain.Service{}, "", "", http.StatusForbidden, "该服务为仅限内网模式，禁止通过公网访问"
		}
		cp := *orig
		if link.TargetPath != "" {
			tp := link.TargetPath
			if qIdx := strings.IndexByte(tp, '?'); qIdx >= 0 {
				defaultQuery = tp[qIdx+1:]
				tp = tp[:qIdx]
			}
			if cp.Scheme == domain.SchemeStatic {
				origRoot, err := filepath.EvalSymlinks(cp.BackendPath)
				if err != nil {
					return domain.Service{}, "", "", http.StatusNotFound, "static root not found"
				}
				joined := filepath.Join(origRoot, filepath.FromSlash(strings.TrimPrefix(tp, "/")))
				resolved, err := filepath.EvalSymlinks(joined)
				if err != nil {
					return domain.Service{}, "", "", http.StatusNotFound, "static target not found"
				}
				if !isWithinRoot(origRoot, resolved) {
					return domain.Service{}, "", "", http.StatusForbidden, "静态子路径越界，已拒绝访问"
				}
				cp.BackendPath = resolved
			} else {
				cp.BackendPath = combineBackendPaths(cp.BackendPath, tp)
				if !strings.HasSuffix(tp, "/") {
					singleFileScope = tp
				}
			}
		}
		return cp, singleFileScope, defaultQuery, http.StatusOK, ""

	case domain.ShareTargetUpstream:
		u, err := url.Parse(link.TargetURL)
		if err != nil || u.Hostname() == "" {
			return domain.Service{}, "", "", http.StatusNotFound, "invalid upstream target"
		}
		port := 80
		if strings.EqualFold(u.Scheme, "https") {
			port = 443
		}
		if ps := u.Port(); ps != "" {
			var p int
			_, _ = fmt.Sscanf(ps, "%d", &p)
			if p > 0 {
				port = p
			}
		}
		bp := u.Path
		if bp == "/" {
			bp = ""
		}
		var upstreamSingleFile string
		if bp != "" && !strings.HasSuffix(bp, "/") && strings.Contains(pathpkg.Base(bp), ".") {
			upstreamSingleFile = bp
		}
		return domain.Service{
			ID:          link.ID,
			Name:        shareDisplayTitle(link),
			Scheme:      strings.ToLower(u.Scheme),
			Host:        u.Hostname(),
			Port:        port,
			BackendPath: bp,
			WebSocket:   link.EffectiveCapability() == domain.ShareCapRealtime,
		}, upstreamSingleFile, u.RawQuery, http.StatusOK, ""

	case domain.ShareTargetStatic:
		return domain.Service{
			ID:          link.ID,
			Name:        shareDisplayTitle(link),
			Scheme:      domain.SchemeStatic,
			BackendPath: link.TargetURL,
		}, "", "", http.StatusOK, ""

	default:
		return domain.Service{}, "", "", http.StatusNotFound, "unknown share target"
	}
}

func parseShareURLPath(urlPath string) (key string, hasSlash bool, rem string) {
	rest := strings.TrimPrefix(urlPath, domain.SharePrefix+"/")
	if rest == "" || rest == urlPath {
		return "", false, ""
	}
	if idx := strings.IndexByte(rest, '/'); idx >= 0 {
		key = rest[:idx]
		rem = rest[idx:]
		if rem == "" {
			rem = "/"
		}
		return key, true, rem
	}
	return rest, false, "/"
}

func combineBackendPaths(base, sub string) string {
	base = strings.TrimSpace(base)
	sub = strings.TrimSpace(sub)
	if base == "" || base == "/" {
		return sub
	}
	if sub == "" || sub == "/" {
		return base
	}
	trailing := strings.HasSuffix(sub, "/")
	joined := pathpkg.Join(base, sub)
	if trailing && joined != "/" && !strings.HasSuffix(joined, "/") {
		joined += "/"
	}
	return joined
}

func shareDisplayTitle(l domain.ShareLink) string {
	if strings.TrimSpace(l.Name) != "" {
		return l.Name
	}
	if l.Slug != "" {
		return l.Slug
	}
	if l.ServiceID != "" {
		return l.ServiceID
	}
	return "受保护的分享内容"
}
