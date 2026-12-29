package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"

	"github.com/geeyu/keyway/internal/domain"
)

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
			{"src": "/_/icon-192.png?v=" + r.assetsVersion, "sizes": "192x192", "type": "image/png", "purpose": "any maskable"},
			{"src": "/_/icon-512.png?v=" + r.assetsVersion, "sizes": "512x512", "type": "image/png", "purpose": "any maskable"},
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
// core immutable shell chunks and active App icons on install (lazy tabs & sheets are
// cached on demand on first visit; HTML, /_/api/*, /p/*, and /s/* are never cached).
func (r *Renderer) ServiceWorkerJS() []byte {
	cacheName := "keyway-assets-" + r.swVersion
	pushIcon := r.assetBase + "/img/icon-192.png"
	precache := make([]string, 0, len(r.distCorePaths)+5)
	precache = append(precache, r.distCorePaths...)
	precache = append(precache,
		r.assetBase+"/bundle.css",
		r.assetBase+"/img/brand-128.webp",
		r.assetBase+"/img/apple-touch-icon.png",
		r.assetBase+"/img/favicon-64.png",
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
