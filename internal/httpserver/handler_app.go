package httpserver

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/sysports"
	"github.com/geeyu/keyway/internal/web"
)

// handleAppShell serves per-service standalone PWA App Shells, dynamic manifests,
// and crisp generated native PNG app icons under /_/app/<slug>:
//   - GET /_/app/<slug>                        -> full-screen native-feeling App Shell
//   - GET /_/app/<slug>/manifest.webmanifest   -> per-service PWA manifest (start_url=/_/app/<slug>)
//   - GET /_/app/<slug>/icon-192.png           -> 192x192 iOS/Android PNG App icon
//   - GET /_/app/<slug>/icon-512.png           -> 512x512 high-res PNG App icon
func (s *Server) handleAppShell(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	snap := s.router.Snapshot()
	if snap.Owner == nil {
		http.Redirect(w, r, domain.SystemPrefix+"/auth/setup", http.StatusFound)
		return
	}

	rest := strings.TrimPrefix(r.URL.Path, domain.SystemPrefix+"/app/")
	rest = strings.Trim(rest, "/")
	if rest == "" {
		http.Redirect(w, r, domain.SystemPrefix+"/", http.StatusFound)
		return
	}

	// Split optional trailing manifest / icon suffix from the service path slug.
	subResource := ""
	slug := rest
	for _, suf := range []string{"/manifest.webmanifest", "/icon-192.png", "/icon-512.png"} {
		if strings.HasSuffix(rest, suf) {
			subResource = strings.TrimPrefix(suf, "/")
			slug = strings.TrimSuffix(rest, suf)
			break
		}
	}
	slug = strings.Trim(slug, "/")
	if slug == "" {
		setGatewaySecurityHeaders(w)
		s.web.RenderNotFound(w, http.StatusNotFound, snap.Settings.SiteTitle)
		return
	}

	var target *domain.Service
	wantPath := "/" + slug
	for i := range snap.Services {
		if snap.Services[i].Path == wantPath {
			svc := snap.Services[i]
			target = &svc
			break
		}
	}
	if target == nil {
		setGatewaySecurityHeaders(w)
		s.web.RenderNotFound(w, http.StatusNotFound, snap.Settings.SiteTitle)
		return
	}

	directLAN := s.isDirectLANRequest(r)
	mode := target.EffectiveAccessMode()

	// Hard isolation for lan_only services via public edge.
	if mode == domain.AccessLANOnly && !directLAN {
		setGatewaySecurityHeaders(w)
		http.Error(w, "该应用已设为「仅限内网 / 组网访问」，禁止通过公网域名访问", http.StatusForbidden)
		return
	}

	sess := s.currentSession(r)
	authedBySession := sess.Valid
	canAccess := authedBySession ||
		mode == domain.AccessPublic ||
		((mode == domain.AccessLAN || mode == domain.AccessLANOnly) && directLAN)

	// Sub-resources (manifest & icons): for unauthenticated private apps return
	// generic Keyway fallback without leaking private service names.
	switch subResource {
	case "manifest.webmanifest":
		w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		if !canAccess {
			_, _ = w.Write(s.web.ManifestJSON(snap.Settings.SiteTitle))
			return
		}
		_, _ = w.Write(s.web.ServiceManifestJSON(*target, slug))
		return

	case "icon-192.png", "icon-512.png":
		size := 192
		if subResource == "icon-512.png" {
			size = 512
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, max-age=300")
		if !canAccess {
			_, _ = w.Write(s.web.IconPNG(size))
			return
		}
		var fav []byte
		if strings.TrimSpace(target.Icon) == "" {
			if data, _, ok := s.health.FetchFavicon(r.Context(), *target); ok {
				fav = data
			}
		}
		_, _ = w.Write(web.RenderServiceAppIconPNG(size, *target, fav))
		return
	}

	// Main App Shell page (/_/app/<slug>).
	if !canAccess {
		http.Redirect(w, r, domain.SystemPrefix+"/auth/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
		return
	}
	if authedBySession {
		s.maybeRefreshSession(w, r, sess)
	}

	prefix := domain.ProxyPrefix + target.Path
	// Seed route cookies immediately so root-relative SPA assets inside the iframe resolve cleanly.
	for _, c := range auth.SetRouteCookies(prefix, s.isSecure(r)) {
		w.Header().Add("Set-Cookie", c)
	}

	appPath := domain.SystemPrefix + "/app/" + slug
	pubAppURL := appPath
	if pub := strings.TrimRight(snap.Settings.PublicOrigin, "/"); pub != "" {
		pubAppURL = pub + appPath
	}
	lanOrigins := sysports.DetectLANOrigins(s.opts.ListenPort)
	lanAppURL := ""
	if len(lanOrigins) > 0 {
		lanAppURL = strings.TrimRight(lanOrigins[0], "/") + appPath
	}
	bestShareURL := pubAppURL
	if mode == domain.AccessLANOnly && lanAppURL != "" {
		bestShareURL = lanAppURL
	}

	var others []web.AppQuickItem
	if authedBySession {
		others = make([]web.AppQuickItem, 0, len(snap.Services))
		for _, svc := range snap.Services {
			sSlug := strings.Trim(svc.Path, "/")
			sAppURL := domain.SystemPrefix + "/app/" + sSlug
			others = append(others, web.AppQuickItem{
				ID:      svc.ID,
				Name:    svc.Name,
				Slug:    sSlug,
				AppURL:  sAppURL,
				IconURL: sAppURL + "/icon-192.png?v=" + s.web.ServiceIconCacheTag(svc.Icon),
				Current: svc.ID == target.ID,
			})
		}
	}

	iconTag := s.web.ServiceIconCacheTag(target.Icon)
	setGatewaySecurityHeaders(w)
	s.web.RenderAppShell(w, web.AppShellPageData{
		SiteTitle:        snap.Settings.SiteTitle,
		Service:          *target,
		Slug:             slug,
		ProxyURL:         prefix + "/",
		AppURL:           bestShareURL,
		PublicAppURL:     pubAppURL,
		LANAppURL:        lanAppURL,
		ManifestURL:      appPath + "/manifest.webmanifest?v=" + iconTag,
		Icon192URL:       appPath + "/icon-192.png?v=" + iconTag,
		IsOwner:          authedBySession,
		CanShare:         mode != domain.AccessLANOnly,
		AccessLabel:      accessModeLabel(mode),
		AccessBadgeClass: accessModeBadgeClass(mode),
		OtherServices:    others,
	})
}

func accessModeLabel(m domain.AccessMode) string {
	switch m {
	case domain.AccessPublic:
		return "公开免登"
	case domain.AccessLAN:
		return "内网免登"
	case domain.AccessLANOnly:
		return "仅限内网"
	default:
		return "仅本人登录"
	}
}

func accessModeBadgeClass(m domain.AccessMode) string {
	switch m {
	case domain.AccessPublic:
		return "badge-warn"
	case domain.AccessLAN:
		return "badge-accent"
	case domain.AccessLANOnly:
		return "badge-ok"
	default:
		return "badge-danger"
	}
}
