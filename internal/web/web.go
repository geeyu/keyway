package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"math"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/stats"
)

//go:embed assets
var assetsFS embed.FS

//go:embed dist
var distFS embed.FS

var faviconSVG = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">
  <defs>
    <linearGradient id="bg" x1="12%" y1="0%" x2="88%" y2="100%">
      <stop offset="0%" stop-color="#2b3242"/>
      <stop offset="100%" stop-color="#0b0e14"/>
    </linearGradient>
    <radialGradient id="tl" cx="24%" cy="10%" r="76%">
      <stop offset="0%" stop-color="#ffffff" stop-opacity="0.34"/>
      <stop offset="42%" stop-color="#93c5fd" stop-opacity="0.14"/>
      <stop offset="100%" stop-color="#000000" stop-opacity="0.16"/>
    </radialGradient>
    <radialGradient id="cb" cx="84%" cy="92%" r="58%">
      <stop offset="0%" stop-color="#3b82f6" stop-opacity="0.46"/>
      <stop offset="55%" stop-color="#3b82f6" stop-opacity="0.12"/>
      <stop offset="100%" stop-color="#3b82f6" stop-opacity="0"/>
    </radialGradient>
    <linearGradient id="rim" x1="0%" y1="0%" x2="0%" y2="100%">
      <stop offset="0%" stop-color="#ffffff" stop-opacity="0.56"/>
      <stop offset="30%" stop-color="#ffffff" stop-opacity="0.16"/>
      <stop offset="100%" stop-color="#000000" stop-opacity="0.24"/>
    </linearGradient>
  </defs>
  <rect width="64" height="64" rx="15" fill="url(#bg)"/>
  <rect width="64" height="64" rx="15" fill="url(#tl)"/>
  <rect width="64" height="64" rx="15" fill="url(#cb)"/>
  <rect x="1" y="1" width="62" height="62" rx="14" fill="none" stroke="url(#rim)" stroke-width="1.4"/>
  <path fill="#ffffff" d="M17 48V29a15 15 0 0 1 30 0v19a2 2 0 0 1-2 2h-7.2a1.5 1.5 0 0 1-1.47-1.18l-1.9-11.5a6 6 0 1 0-4.86 0l-1.9 11.5A1.5 1.5 0 0 1 26.2 50H19a2 2 0 0 1-2-2Z"/>
</svg>`)

// SetupPageData supplies values to /setup.
type SetupPageData struct {
	SiteTitle string
	Username  string
	Secret    string
	Error     string
}

// AuthPageData supplies values to /login and /login/2fa.
type AuthPageData struct {
	SiteTitle   string
	Username    string
	Next        string
	Error       string
	HasPasskeys bool
}

// TwoFASetupPageData supplies values to /2fa/setup.
type TwoFASetupPageData struct {
	SiteTitle string
	Secret    string
	IsRotate  bool
	Next      string
	Error     string
}

// ShareDeniedPageData supplies values to the 403 HTML page when a share request is restricted.
type ShareDeniedPageData struct {
	SiteTitle   string
	RequestPath string
	Reason      string
	LoginURL    string
}

// ShareUnlockPageData supplies values to the passcode unlock page for /s/<key>/.
type ShareUnlockPageData struct {
	SiteTitle string
	ShareName string
	ShareKey  string
	Next      string
	Error     string
}

// AppQuickItem is a lightweight service entry for switching apps inside /app/<slug>.
type AppQuickItem struct {
	ID      string
	Name    string
	Slug    string
	AppURL  string
	IconURL string
	Current bool
}

// AppShellPageData supplies values to the standalone full-screen PWA App Shell (/app/<slug>).
type AppShellPageData struct {
	SiteTitle        string
	Service          domain.Service
	Slug             string
	ProxyURL         string
	AppURL           string
	PublicAppURL     string
	LANAppURL        string
	ManifestURL      string
	Icon192URL       string
	IsOwner          bool
	CanShare         bool
	AccessLabel      string
	AccessBadgeClass string
	OtherServices    []AppQuickItem
}

// ConsoleBootData is serialized into window.__KEYWAY_BOOT__ on /.
type ConsoleBootData struct {
	SiteTitle    string                        `json:"site_title"`
	Username     string                        `json:"username"`
	Version      string                        `json:"version"`
	Port         int                           `json:"port"`
	AssetBase    string                        `json:"asset_base"`
	LANOrigins   []string                      `json:"lan_origins,omitempty"`
	Services     []domain.Service              `json:"services"`
	ActiveShares int                           `json:"active_shares"`
	Health       map[string]domain.HealthState `json:"health"`
	Stats        stats.Snapshot                `json:"stats"`
	Settings     domain.Settings               `json:"settings"`
}

type prebuiltAsset struct {
	contentType string
	raw         []byte
	gz          []byte
}

// Renderer serves embedded versioned static assets (including pre-gzipped Vite
// React SPA bundles under /_/dist/assets/ and auth/shell CSS under /_/assets/)
// and renders html/template pages.
type Renderer struct {
	version        string
	assetBase      string
	staticSub      fs.FS
	bundles        map[string]prebuiltAsset
	distAssets     map[string]prebuiltAsset
	distPrecache   []string
	spaIndexHTML   string
	templates      map[string]*template.Template
	icon192        []byte
	icon512        []byte
	appleTouchIcon []byte
	faviconPNG     []byte
}

// New parses all embedded templates, pre-compresses the Vite-built React console
// SPA assets and auth/shell CSS into memory, and computes a deterministic content
// hash across both assets/ and dist/ for cache-busted URLs and SW invalidation.
func New() (*Renderer, error) {
	sub, err := fs.Sub(assetsFS, "assets")
	if err != nil {
		return nil, fmt.Errorf("web sub fs: %w", err)
	}
	distSub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return nil, fmt.Errorf("web dist sub fs: %w", err)
	}
	ver, err := computeCombinedAssetHash(sub, distSub)
	if err != nil {
		return nil, fmt.Errorf("hash web assets: %w", err)
	}

	cssBundle, err := buildCSSBundle(sub)
	if err != nil {
		return nil, fmt.Errorf("build css bundle: %w", err)
	}

	spaIndexBytes, err := fs.ReadFile(distSub, "index.html")
	if err != nil {
		return nil, fmt.Errorf("read spa index.html: %w", err)
	}
	distAssets, distPrecache, err := buildDistAssets(distSub)
	if err != nil {
		return nil, fmt.Errorf("build dist assets: %w", err)
	}

	pages := []string{
		"setup.html",
		"login.html",
		"twofa.html",
		"twofa_setup.html",
		"notfound.html",
		"share_denied.html",
		"share_unlock.html",
	}
	tpls := make(map[string]*template.Template, len(pages)+1)
	for _, p := range pages {
		t, err := template.ParseFS(sub, "pages/base.html", "pages/"+p)
		if err != nil {
			return nil, fmt.Errorf("parse template %s: %w", p, err)
		}
		tpls[p] = t
	}
	// Standalone full-screen App Shell has its own per-service manifest & icons head.
	appTpl, err := template.ParseFS(sub, "pages/app_shell.html")
	if err != nil {
		return nil, fmt.Errorf("parse template app_shell.html: %w", err)
	}
	tpls["app_shell.html"] = appTpl

	icon192, err := fs.ReadFile(sub, "img/icon-192.png")
	if err != nil || len(icon192) == 0 {
		icon192 = renderAppIconPNG(192)
	}
	icon512, err := fs.ReadFile(sub, "img/icon-512.png")
	if err != nil || len(icon512) == 0 {
		icon512 = renderAppIconPNG(512)
	}
	appleTouch, err := fs.ReadFile(sub, "img/apple-touch-icon.png")
	if err != nil || len(appleTouch) == 0 {
		appleTouch = icon192
	}
	faviconPNG, err := fs.ReadFile(sub, "img/favicon-64.png")
	if err != nil || len(faviconPNG) == 0 {
		faviconPNG = icon192
	}

	return &Renderer{
		version:   ver,
		assetBase: "/_/assets/" + ver,
		staticSub: sub,
		bundles: map[string]prebuiltAsset{
			"bundle.css": cssBundle,
		},
		distAssets:     distAssets,
		distPrecache:   distPrecache,
		spaIndexHTML:   string(spaIndexBytes),
		templates:      tpls,
		icon192:        icon192,
		icon512:        icon512,
		appleTouchIcon: appleTouch,
		faviconPNG:     faviconPNG,
	}, nil
}

// AssetVersion returns the short content hash of embedded static files.
func (r *Renderer) AssetVersion() string { return r.version }

// FaviconSVG returns the gateway SVG icon fallback.
func (r *Renderer) FaviconSVG() []byte { return faviconSVG }

// FaviconPNG returns the crisp 64x64 Keyway PNG favicon.
func (r *Renderer) FaviconPNG() []byte { return r.faviconPNG }

// AppleTouchIconPNG returns the 180x180 full-bleed Apple Home Screen icon.
func (r *Renderer) AppleTouchIconPNG() []byte { return r.appleTouchIcon }

// IconPNG returns the flagship Keyway PNG icon (192 or 512 px) for PWA/iOS.
func (r *Renderer) IconPNG(size int) []byte {
	if size >= 512 {
		return r.icon512
	}
	return r.icon192
}

// ServiceIconCacheTag returns a stable short cache-busting tag for a service icon.
func (r *Renderer) ServiceIconCacheTag(iconSpec string) string {
	h := sha256.Sum256([]byte(r.version + "|" + strings.TrimSpace(iconSpec)))
	return hex.EncodeToString(h[:])[:8]
}

// ManifestJSON builds the PWA Web App Manifest using the configured SiteTitle.
func (r *Renderer) ManifestJSON(siteTitle string) []byte {
	if siteTitle == "" {
		siteTitle = domain.DefaultSiteTitle
	}
	m := map[string]any{
		"id":               "/_/",
		"name":             siteTitle,
		"short_name":       shortAppName(siteTitle, 12),
		"start_url":        "/_/",
		"scope":            "/",
		"display":          "standalone",
		"background_color": "#f6f7f9",
		"theme_color":      "#ffffff",
		"icons": []map[string]string{
			{"src": "/_/icon-192.png?v=" + r.version, "sizes": "192x192", "type": "image/png", "purpose": "any maskable"},
			{"src": "/_/icon-512.png?v=" + r.version, "sizes": "512x512", "type": "image/png", "purpose": "any maskable"},
		},
	}
	b, _ := json.Marshal(m)
	return b
}

// ServiceManifestJSON builds a dedicated per-service Web App Manifest so ANY proxied
// service can be installed to iOS / Android home screen as its own independent standalone App.
func (r *Renderer) ServiceManifestJSON(svc domain.Service, slug string) []byte {
	name := strings.TrimSpace(svc.Name)
	if name == "" {
		name = domain.DefaultSiteTitle
	}
	appPath := "/_/app/" + strings.Trim(slug, "/")
	tag := r.ServiceIconCacheTag(svc.Icon)
	m := map[string]any{
		"id":               appPath,
		"name":             name,
		"short_name":       shortAppName(name, 12),
		"description":      svc.Description,
		"start_url":        appPath,
		"scope":            "/",
		"display":          "standalone",
		"background_color": "#f6f7f9",
		"theme_color":      "#ffffff",
		"icons": []map[string]string{
			{"src": appPath + "/icon-192.png?v=" + tag, "sizes": "192x192", "type": "image/png", "purpose": "any maskable"},
			{"src": appPath + "/icon-512.png?v=" + tag, "sizes": "512x512", "type": "image/png", "purpose": "any maskable"},
		},
	}
	b, _ := json.Marshal(m)
	return b
}

func shortAppName(name string, maxRunes int) string {
	rs := []rune(strings.TrimSpace(name))
	if len(rs) <= maxRunes {
		return string(rs)
	}
	return string(rs[:maxRunes])
}

// ServiceWorkerJS returns a minimal, security-strict Service Worker that caches ONLY
// immutable content-hashed assets, Vite SPA chunks & App icons (never HTML, /api/*, /p/*, or /s/*).
func (r *Renderer) ServiceWorkerJS() []byte {
	cacheName := "keyway-assets-" + r.version
	pushIcon := r.assetBase + "/img/icon-192.png"
	precache := make([]string, 0, len(r.distPrecache)+8)
	precache = append(precache, r.distPrecache...)
	precache = append(precache,
		r.assetBase+"/bundle.css",
		r.assetBase+"/js/auth-fx.js",
		r.assetBase+"/img/auth-bg.webp",
		r.assetBase+"/img/brand-128.webp",
		r.assetBase+"/img/apple-touch-icon.png",
		r.assetBase+"/img/favicon-64.png",
		r.assetBase+"/img/perm-private.webp",
		r.assetBase+"/img/perm-lan.webp",
		r.assetBase+"/img/perm-lan-only.webp",
		r.assetBase+"/img/perm-public.webp",
	)
	pcJSON, _ := json.Marshal(precache)
	script := fmt.Sprintf(`const CACHE = %q;
const PRECACHE = %s;
const PUSH_ICON = %q;
self.addEventListener('install', (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.addAll(PRECACHE)).then(() => self.skipWaiting()));
});
self.addEventListener('activate', (e) => {
  e.waitUntil(
    caches.keys().then((keys) => Promise.all(keys.filter((k) => k.startsWith('keyway-assets-') && k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim())
  );
});
self.addEventListener('fetch', (e) => {
  if (e.request.method !== 'GET') return;
  const u = new URL(e.request.url);
  if (u.origin !== self.location.origin) return;
  if (!u.pathname.startsWith('/_/assets/') && !u.pathname.startsWith('/_/dist/assets/')) return;
  e.respondWith(
    caches.match(e.request).then((hit) => hit || fetch(e.request).then((res) => {
      if (res && res.ok) {
        const clone = res.clone();
        caches.open(CACHE).then((c) => c.put(e.request, clone));
      }
      return res;
    }))
  );
});
self.addEventListener('push', (e) => {
  let payload = { title: 'Keyway 通知', body: '', url: '/', tag: '', icon: PUSH_ICON };
  if (e.data) {
    try {
      const parsed = e.data.json();
      if (parsed && typeof parsed === 'object') payload = Object.assign(payload, parsed);
    } catch {
      try { payload.body = e.data.text(); } catch {}
    }
  }
  const url = (typeof payload.url === 'string' && payload.url.startsWith('/') && !payload.url.startsWith('//')) ? payload.url : '/';
  const opts = {
    body: String(payload.body || ''),
    icon: payload.icon || PUSH_ICON,
    badge: PUSH_ICON,
    tag: payload.tag || undefined,
    renotify: Boolean(payload.tag),
    data: { url }
  };
  e.waitUntil(
    Promise.all([
      self.registration.showNotification(String(payload.title || 'Keyway 通知'), opts),
      (self.navigator && typeof self.navigator.setAppBadge === 'function')
        ? self.navigator.setAppBadge().catch(() => {})
        : Promise.resolve()
    ])
  );
});
self.addEventListener('notificationclick', (e) => {
  e.notification.close();
  const targetUrl = (e.notification.data && typeof e.notification.data.url === 'string') ? e.notification.data.url : '/';
  const fullUrl = new URL(targetUrl, self.location.origin).href;
  e.waitUntil((async () => {
    if (self.navigator && typeof self.navigator.clearAppBadge === 'function') {
      try { await self.navigator.clearAppBadge(); } catch {}
    }
    const list = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
    for (const c of list) {
      if (c.url === fullUrl && 'focus' in c) {
        return c.focus();
      }
    }
    for (const c of list) {
      if (c.url.startsWith(self.location.origin) && 'focus' in c) {
        try { await c.navigate(fullUrl); } catch {}
        return c.focus();
      }
    }
    if (self.clients.openWindow) {
      return self.clients.openWindow(fullUrl);
    }
  })());
});
`, cacheName, string(pcJSON), pushIcon)
	return []byte(script)
}

func renderAppIconPNG(size int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	bgTop := color.RGBA{R: 0x1c, G: 0x20, B: 0x29, A: 0xff}
	bgBot := color.RGBA{R: 0x0e, G: 0x10, B: 0x15, A: 0xff}
	fg := color.RGBA{R: 0xf8, G: 0xfa, B: 0xfc, A: 0xff}

	// Full-bleed opaque Obsidian tile so iOS squircle mask has zero black corner artifacts.
	fSize := float64(size)
	for y := range size {
		c := lerpRGBA(bgTop, bgBot, float64(y)/float64(size-1))
		for x := range size {
			img.SetRGBA(x, y, c)
		}
	}

	// Draw crisp geometric key symbol (ring + shaft + tooth).
	cx, cy := fSize*0.38, fSize*0.50
	rOuter, rInner := fSize*0.175, fSize*0.105
	stroke := fSize * 0.072
	for y := range size {
		for x := range size {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			d := math.Hypot(fx-cx, fy-cy)
			inRing := d >= rInner && d <= rOuter
			inShaft := fx >= cx+rInner && fx <= fSize*0.79 && math.Abs(fy-cy) <= stroke/2
			inTooth := fx >= fSize*0.66 && fx <= fSize*0.66+stroke && fy >= cy && fy <= cy+fSize*0.145
			if inRing || inShaft || inTooth {
				img.SetRGBA(x, y, fg)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// AssetHandler serves embedded CSS/JS under /_/assets/<version>/ with long immutable
// caching, pre-compressed gzip for bundles, and blocks access to server-side HTML templates.
func (r *Renderer) AssetHandler() http.Handler {
	prefix := r.assetBase + "/"
	fileSrv := http.FileServer(http.FS(r.staticSub))
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !strings.HasPrefix(req.URL.Path, prefix) {
			http.NotFound(w, req)
			return
		}
		rel := strings.TrimPrefix(req.URL.Path, prefix)
		if rel == "" || strings.HasPrefix(rel, "pages/") || strings.Contains(rel, "..") {
			http.NotFound(w, req)
			return
		}

		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Vary", "Accept-Encoding")

		if asset, ok := r.bundles[rel]; ok {
			w.Header().Set("Content-Type", asset.contentType)
			w.Header().Set("ETag", `"`+r.version+`-`+rel+`"`)
			payload := asset.raw
			if len(asset.gz) > 0 && strings.Contains(req.Header.Get("Accept-Encoding"), "gzip") {
				w.Header().Set("Content-Encoding", "gzip")
				payload = asset.gz
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			if req.Method != http.MethodHead {
				_, _ = w.Write(payload)
			}
			return
		}

		http.StripPrefix(prefix, fileSrv).ServeHTTP(w, req)
	})
}

// DistHandler serves compiled Vite SPA assets under /_/dist/assets/* with
// pre-compressed gzip and immutable caching. Direct access to /_/dist/index.html is blocked.
func (r *Renderer) DistHandler() http.Handler {
	const prefix = "/_/dist/"
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !strings.HasPrefix(req.URL.Path, prefix) {
			http.NotFound(w, req)
			return
		}
		rel := strings.TrimPrefix(req.URL.Path, prefix)
		if !strings.HasPrefix(rel, "assets/") || strings.Contains(rel, "..") {
			http.NotFound(w, req)
			return
		}
		asset, ok := r.distAssets[rel]
		if !ok {
			http.NotFound(w, req)
			return
		}

		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Vary", "Accept-Encoding")
		w.Header().Set("Content-Type", asset.contentType)
		w.Header().Set("ETag", `"`+r.version+`-`+path.Base(rel)+`"`)

		payload := asset.raw
		if len(asset.gz) > 0 && strings.Contains(req.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			payload = asset.gz
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		w.WriteHeader(http.StatusOK)
		if req.Method != http.MethodHead {
			_, _ = w.Write(payload)
		}
	})
}

// DistAssetPaths returns the list of compiled Vite asset URLs (primarily for tests/SW).
func (r *Renderer) DistAssetPaths() []string {
	out := make([]string, len(r.distPrecache))
	copy(out, r.distPrecache)
	return out
}

type pageEnvelope struct {
	PageTitle    string
	SiteTitle    string
	AssetBase    string
	AssetVersion string
	Data         any
	BootJSON     template.JS
}

func (r *Renderer) render(w http.ResponseWriter, status int, tplName, pageTitle, siteTitle string, data any, bootJSON template.JS) {
	if siteTitle == "" {
		siteTitle = domain.DefaultSiteTitle
	}
	var buf bytes.Buffer
	err := r.templates[tplName].ExecuteTemplate(&buf, "base", pageEnvelope{
		PageTitle:    pageTitle,
		SiteTitle:    siteTitle,
		AssetBase:    r.assetBase,
		AssetVersion: r.version,
		Data:         data,
		BootJSON:     bootJSON,
	})
	if err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func (r *Renderer) RenderSetup(w http.ResponseWriter, status int, data SetupPageData) {
	r.render(w, status, "setup.html", "初始化网关", data.SiteTitle, data, "")
}

func (r *Renderer) RenderLogin(w http.ResponseWriter, status int, data AuthPageData) {
	r.render(w, status, "login.html", "登录", data.SiteTitle, data, "")
}

func (r *Renderer) RenderTwoFA(w http.ResponseWriter, status int, data AuthPageData) {
	r.render(w, status, "twofa.html", "两步验证", data.SiteTitle, data, "")
}

func (r *Renderer) RenderTwoFASetup(w http.ResponseWriter, status int, data TwoFASetupPageData) {
	title := "绑定两步验证"
	if data.IsRotate {
		title = "更换两步验证"
	}
	r.render(w, status, "twofa_setup.html", title, data.SiteTitle, data, "")
}

func (r *Renderer) RenderConsole(w http.ResponseWriter, status int, data ConsoleBootData) {
	if data.SiteTitle == "" {
		data.SiteTitle = domain.DefaultSiteTitle
	}
	data.AssetBase = r.assetBase
	if data.Services == nil {
		data.Services = []domain.Service{}
	}
	if data.Health == nil {
		data.Health = map[string]domain.HealthState{}
	}
	escSite := html.EscapeString(data.SiteTitle)
	headLinks := fmt.Sprintf(
		`<link rel="manifest" href="/manifest.webmanifest?v=%s" crossorigin="use-credentials">`+"\n"+
			`  <link rel="icon" type="image/png" sizes="64x64" href="%s/img/favicon-64.png">`+"\n"+
			`  <link rel="icon" type="image/png" sizes="192x192" href="%s/img/icon-192.png">`+"\n"+
			`  <link rel="apple-touch-icon" sizes="180x180" href="%s/img/apple-touch-icon.png">`,
		r.version, r.assetBase, r.assetBase, r.assetBase,
	)
	bootScript := `<script>window.__KEYWAY_BOOT__ = ` + string(marshalSafeScriptJSON(data)) + `;</script>`

	rendered := strings.NewReplacer(
		"__KEYWAY_SITE_TITLE__", escSite,
		"__KEYWAY_PAGE_TITLE__", "控制台 — "+escSite,
		"<!--KEYWAY_HEAD_LINKS-->", headLinks,
		"<!--KEYWAY_BOOT_SCRIPT-->", bootScript,
	).Replace(r.spaIndexHTML)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(rendered))
}

func (r *Renderer) RenderNotFound(w http.ResponseWriter, status int, siteTitle string) {
	r.render(w, status, "notfound.html", "页面不存在", siteTitle, nil, "")
}

func (r *Renderer) RenderShareDenied(w http.ResponseWriter, status int, data ShareDeniedPageData) {
	if data.LoginURL == "" {
		data.LoginURL = "/_/auth/login"
	}
	w.Header().Set("Cache-Control", "no-store")
	r.render(w, status, "share_denied.html", "无权访问当前路径", data.SiteTitle, data, "")
}

func (r *Renderer) RenderShareUnlock(w http.ResponseWriter, status int, data ShareUnlockPageData) {
	title := "需要访问口令"
	if data.ShareName != "" {
		title = data.ShareName + " — 口令验证"
	}
	w.Header().Set("Cache-Control", "no-store")
	r.render(w, status, "share_unlock.html", title, data.SiteTitle, data, "")
}

// RenderAppShell renders the standalone full-screen PWA App Shell for /app/<slug>.
func (r *Renderer) RenderAppShell(w http.ResponseWriter, data AppShellPageData) {
	if data.SiteTitle == "" {
		data.SiteTitle = domain.DefaultSiteTitle
	}
	t, ok := r.templates["app_shell.html"]
	if !ok {
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}
	vm := struct {
		AssetBase string
		Data      AppShellPageData
	}{
		AssetBase: r.assetBase,
		Data:      data,
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, vm); err != nil {
		http.Error(w, "template render error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func buildCSSBundle(sub fs.FS) (prebuiltAsset, error) {
	files := []string{"tokens.css", "app.css"}
	var buf bytes.Buffer
	for _, name := range files {
		b, err := fs.ReadFile(sub, name)
		if err != nil {
			return prebuiltAsset{}, err
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	raw := buf.Bytes()
	gz, err := gzipBytes(raw)
	if err != nil {
		return prebuiltAsset{}, err
	}
	return prebuiltAsset{
		contentType: "text/css; charset=utf-8",
		raw:         raw,
		gz:          gz,
	}, nil
}

func buildDistAssets(distSub fs.FS) (map[string]prebuiltAsset, []string, error) {
	out := make(map[string]prebuiltAsset)
	var precache []string
	err := fs.WalkDir(distSub, "assets", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		raw, err := fs.ReadFile(distSub, p)
		if err != nil {
			return err
		}
		var gz []byte
		ct := detectDistContentType(p)
		if strings.HasPrefix(ct, "text/") || strings.Contains(ct, "javascript") || strings.Contains(ct, "svg") || strings.Contains(ct, "json") {
			gz, err = gzipBytes(raw)
			if err != nil {
				return err
			}
		}
		out[p] = prebuiltAsset{
			contentType: ct,
			raw:         raw,
			gz:          gz,
		}
		precache = append(precache, "/_/dist/"+p)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(precache)
	return out, precache, nil
}

func detectDistContentType(p string) string {
	switch strings.ToLower(path.Ext(p)) {
	case ".js", ".mjs":
		return "application/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".webp":
		return "image/webp"
	case ".png":
		return "image/png"
	case ".woff2":
		return "font/woff2"
	case ".json":
		return "application/json; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

func gzipBytes(raw []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := zw.Write(raw); err != nil {
		_ = zw.Close()
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func marshalSafeScriptJSON(v any) template.JS {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	s := string(b)
	s = strings.ReplaceAll(s, "<", `\u003c`)
	s = strings.ReplaceAll(s, ">", `\u003e`)
	s = strings.ReplaceAll(s, "&", `\u0026`)
	s = strings.ReplaceAll(s, "\u2028", `\u2028`)
	s = strings.ReplaceAll(s, "\u2029", `\u2029`)
	return template.JS(s) //nolint:gosec // JSON-marshaled & script-escaped
}

func computeCombinedAssetHash(subs ...fs.FS) (string, error) {
	h := sha256.New()
	for idx, sub := range subs {
		var paths []string
		err := fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			paths = append(paths, p)
			return nil
		})
		if err != nil {
			return "", err
		}
		sort.Strings(paths)
		h.Write([]byte(strconv.Itoa(idx)))
		h.Write([]byte{0})
		for _, p := range paths {
			b, err := fs.ReadFile(sub, p)
			if err != nil {
				return "", err
			}
			h.Write([]byte(p))
			h.Write([]byte{0})
			h.Write(b)
			h.Write([]byte{0})
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:10], nil
}
