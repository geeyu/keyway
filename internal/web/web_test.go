package web

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/geeyu/keyway/internal/domain"
)

func TestRendererTemplatesAndAssetSecurity(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	if len(r.AssetVersion()) != 10 {
		t.Fatalf("unexpected asset version %q", r.AssetVersion())
	}

	// Console renders compiled React Liquid Glass SPA safely escaping </script>
	// in untrusted service names and referencing compiled /_/dist/assets/ chunks.
	rec := httptest.NewRecorder()
	r.RenderConsole(rec, http.StatusOK, ConsoleBootData{
		SiteTitle: `Keyway <script>alert(1)</script>`,
		Username:  "owner",
		Services: []domain.Service{
			{ID: "x", Name: `Bad </script><img src=x>`, Host: "127.0.0.1", Port: 8080, Path: "/x"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("console status = %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, `Bad </script>`) {
		t.Fatal("unescaped </script> leaked into inline boot JSON")
	}
	if strings.Contains(body, `Keyway <script>`) {
		t.Fatal("unescaped site title leaked into HTML")
	}
	if !strings.Contains(body, "/_/dist/assets/") || !strings.Contains(body, "window.__KEYWAY_BOOT__") {
		t.Fatal("console HTML should reference compiled /_/dist/assets/ chunks and inject __KEYWAY_BOOT__")
	}
	if !strings.Contains(body, "/manifest.webmanifest?v=") || !strings.Contains(body, "apple-touch-icon.png") {
		t.Fatal("console HTML missing injected PWA manifest or apple-touch-icon links")
	}

	// Compiled Vite SPA JS & CSS assets serve via DistHandler with immutable cache + gzip.
	distHandler := r.DistHandler()
	distPaths := r.DistAssetPaths()
	if len(distPaths) < 2 {
		t.Fatalf("expected at least 2 compiled dist assets (js + css), got %v", distPaths)
	}
	for _, dp := range distPaths {
		req := httptest.NewRequest(http.MethodGet, dp, nil)
		req.Header.Set("Accept-Encoding", "gzip, deflate")
		rr := httptest.NewRecorder()
		distHandler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("dist %s status = %d", dp, rr.Code)
		}
		if !strings.Contains(rr.Header().Get("Cache-Control"), "immutable") {
			t.Fatalf("dist %s missing immutable cache control: %q", dp, rr.Header().Get("Cache-Control"))
		}
		if rr.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("dist %s expected gzip content-encoding, got %q", dp, rr.Header().Get("Content-Encoding"))
		}
		zr, err := gzip.NewReader(rr.Body)
		if err != nil {
			t.Fatalf("dist %s invalid gzip stream: %v", dp, err)
		}
		plain, err := io.ReadAll(zr)
		_ = zr.Close()
		if err != nil || len(plain) < 500 {
			t.Fatalf("dist %s gunzip failed or too short: len=%d err=%v", dp, len(plain), err)
		}
	}
	// Raw SPA index.html must never be served directly through DistHandler.
	rrIdx := httptest.NewRecorder()
	distHandler.ServeHTTP(rrIdx, httptest.NewRequest(http.MethodGet, "/_/dist/index.html", nil))
	if rrIdx.Code != http.StatusNotFound {
		t.Fatalf("dist index.html exposure status = %d, want 404", rrIdx.Code)
	}

	// Pre-gzipped bundle.css (used by auth & /app/<slug>) returns 200 with immutable cache + gzip.
	assetHandler := r.AssetHandler()
	{
		req := httptest.NewRequest(http.MethodGet, "/_/assets/"+r.AssetVersion()+"/bundle.css", nil)
		req.Header.Set("Accept-Encoding", "gzip, deflate")
		rr := httptest.NewRecorder()
		assetHandler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("bundle.css status = %d", rr.Code)
		}
		if !strings.Contains(rr.Header().Get("Cache-Control"), "immutable") {
			t.Fatalf("bundle.css missing immutable cache control: %q", rr.Header().Get("Cache-Control"))
		}
		if rr.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("bundle.css expected gzip content-encoding, got %q", rr.Header().Get("Content-Encoding"))
		}
		if !strings.Contains(rr.Header().Get("Content-Type"), "text/css") {
			t.Fatalf("bundle.css unexpected content-type %q", rr.Header().Get("Content-Type"))
		}
		zr, err := gzip.NewReader(rr.Body)
		if err != nil {
			t.Fatalf("bundle.css invalid gzip stream: %v", err)
		}
		plain, err := io.ReadAll(zr)
		_ = zr.Close()
		if err != nil || len(plain) < 500 {
			t.Fatalf("bundle.css gunzip failed or too short: len=%d err=%v", len(plain), err)
		}
	}

	// Valid individual static CSS & active icon assets return 200 with immutable cache.
	for _, rel := range []string{
		"tokens.css",
		"auth.css",
		"app_shell.css",
		"js/auth-fx.js",
		"img/auth-bg.webp",
		"img/brand-128.webp",
		"img/apple-touch-icon.png",
		"img/favicon-64.png",
	} {
		req := httptest.NewRequest(http.MethodGet, "/_/assets/"+r.AssetVersion()+"/"+rel, nil)
		rr := httptest.NewRecorder()
		assetHandler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK || !strings.Contains(rr.Header().Get("Cache-Control"), "immutable") || rr.Body.Len() < 500 {
			t.Fatalf("asset %s status=%d len=%d cc=%q", rel, rr.Code, rr.Body.Len(), rr.Header().Get("Cache-Control"))
		}
	}

	// Guest/unauthenticated base.html pages (such as share unlock / 404) must NOT register /sw.js,
	// preventing anonymous share visitors from precaching the owner console SPA.
	rrUnlock := httptest.NewRecorder()
	r.RenderShareUnlock(rrUnlock, http.StatusUnauthorized, ShareUnlockPageData{
		SiteTitle: "Keyway",
		ShareName: "Guest Doc",
		ShareKey:  "demo",
		Next:      "/s/demo/",
	})
	if strings.Contains(rrUnlock.Body.String(), "serviceWorker") {
		t.Fatal("share unlock page must not register owner console /sw.js")
	}
	swScript := string(r.ServiceWorkerJS())
	if strings.Contains(swScript, "perm-private.webp") {
		t.Fatal("ServiceWorkerJS should not precache deleted perm-*.webp assets")
	}
	for _, ic := range []struct {
		name string
		data []byte
		min  int
	}{
		{"icon-192", r.IconPNG(192), 1000},
		{"icon-512", r.IconPNG(512), 2000},
		{"apple-touch-icon", r.AppleTouchIconPNG(), 1000},
		{"favicon-64", r.FaviconPNG(), 500},
	} {
		if len(ic.data) < ic.min || string(ic.data[:4]) != "\x89PNG" {
			t.Fatalf("expected valid embedded PNG for %s, got len=%d", ic.name, len(ic.data))
		}
	}

	// Verify per-service PNG generation across 3D preset, auto-inferred 3D, and smooth SDF monogram fallback.
	for _, tc := range []struct {
		name string
		svc  domain.Service
		size int
	}{
		{"preset-3d-192", domain.Service{Name: "IDE", Icon: "preset:code"}, 192},
		{"preset-3d-512", domain.Service{Name: "IDE", Icon: "preset:ai"}, 512},
		{"inferred-3d", domain.Service{Name: "OpenWebUI", Path: "/webui"}, 192},
		{"smooth-sdf-ascii", domain.Service{Name: "CustomApp", Icon: "none"}, 192},
		{"smooth-sdf-cjk", domain.Service{Name: "我的面板", Icon: "none"}, 192},
	} {
		pngBytes := RenderServiceAppIconPNG(tc.size, tc.svc, nil)
		if len(pngBytes) < 1000 || string(pngBytes[:4]) != "\x89PNG" {
			t.Fatalf("RenderServiceAppIconPNG(%s) invalid PNG len=%d", tc.name, len(pngBytes))
		}
	}

	// Server-side HTML templates must never be exposed via static asset handler.
	reqTpl := httptest.NewRequest(http.MethodGet, "/_/assets/"+r.AssetVersion()+"/pages/login.html", nil)
	rrTpl := httptest.NewRecorder()
	assetHandler.ServeHTTP(rrTpl, reqTpl)
	if rrTpl.Code != http.StatusNotFound {
		t.Fatalf("template exposure status = %d, want 404", rrTpl.Code)
	}
}
