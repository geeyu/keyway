package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

//go:embed assets
var assetsFS embed.FS

//go:embed dist
var distFS embed.FS

var reDistCoreAsset = regexp.MustCompile(`/_/dist/assets/[A-Za-z0-9._-]+`)

type prebuiltAsset struct {
	contentType string
	raw         []byte
	gz          []byte
}

// Renderer serves embedded versioned static assets (including pre-gzipped Vite
// React SPA bundles under /_/dist/assets/ and auth/shell CSS under /_/assets/)
// and renders html/template pages.
type Renderer struct {
	assetsVersion  string
	distVersion    string
	swVersion      string
	assetBase      string
	staticSub      fs.FS
	bundles        map[string]prebuiltAsset
	distAssets     map[string]prebuiltAsset
	distAllPaths   []string
	distCorePaths  []string
	spaIndexHTML   string
	templates      map[string]*template.Template
	icon192        []byte
	icon512        []byte
	appleTouchIcon []byte
	faviconPNG     []byte
}

// New parses all embedded templates, pre-compresses the Vite-built React console
// SPA assets and auth/shell CSS into memory, and computes independent content
// hashes for assets/ and dist/ so asset tweaks never bust SPA chunk caches.
func New() (*Renderer, error) {
	sub, err := fs.Sub(assetsFS, "assets")
	if err != nil {
		return nil, fmt.Errorf("web sub fs: %w", err)
	}
	distSub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return nil, fmt.Errorf("web dist sub fs: %w", err)
	}
	assetsVer, err := computeCombinedAssetHash(sub)
	if err != nil {
		return nil, fmt.Errorf("hash web assets: %w", err)
	}
	distVer, err := computeCombinedAssetHash(distSub)
	if err != nil {
		return nil, fmt.Errorf("hash dist assets: %w", err)
	}
	swSum := sha256.Sum256([]byte(assetsVer + "|" + distVer))
	swVer := hex.EncodeToString(swSum[:])[:10]

	cssBundle, err := buildCSSBundle(sub)
	if err != nil {
		return nil, fmt.Errorf("build css bundle: %w", err)
	}

	spaIndexBytes, err := fs.ReadFile(distSub, "index.html")
	if err != nil {
		return nil, fmt.Errorf("read spa index.html: %w", err)
	}
	spaIndexHTML := string(spaIndexBytes)
	distAssets, distAllPaths, err := buildDistAssets(distSub)
	if err != nil {
		return nil, fmt.Errorf("build dist assets: %w", err)
	}
	distCorePaths := extractCoreDistPaths(spaIndexHTML, distAssets)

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
		assetsVersion: assetsVer,
		distVersion:   distVer,
		swVersion:     swVer,
		assetBase:     "/_/assets/" + assetsVer,
		staticSub:     sub,
		bundles: map[string]prebuiltAsset{
			"bundle.css": cssBundle,
		},
		distAssets:     distAssets,
		distAllPaths:   distAllPaths,
		distCorePaths:  distCorePaths,
		spaIndexHTML:   spaIndexHTML,
		templates:      tpls,
		icon192:        icon192,
		icon512:        icon512,
		appleTouchIcon: appleTouch,
		faviconPNG:     faviconPNG,
	}, nil
}

// AssetVersion returns the short content hash of embedded static assets/.
func (r *Renderer) AssetVersion() string { return r.assetsVersion }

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
	h := sha256.Sum256([]byte(r.assetsVersion + "|" + strings.TrimSpace(iconSpec)))
	return hex.EncodeToString(h[:])[:8]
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
			w.Header().Set("ETag", `"`+r.assetsVersion+`-`+rel+`"`)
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
		w.Header().Set("ETag", `"`+r.distVersion+`-`+path.Base(rel)+`"`)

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

// DistAssetPaths returns the list of compiled Vite asset URLs (primarily for tests).
func (r *Renderer) DistAssetPaths() []string {
	out := make([]string, len(r.distAllPaths))
	copy(out, r.distAllPaths)
	return out
}

func buildCSSBundle(sub fs.FS) (prebuiltAsset, error) {
	files := []string{"tokens.css", "auth.css", "app_shell.css"}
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

// extractCoreDistPaths returns the deduplicated list of Vite entry assets referenced
// directly by dist/index.html (core JS/CSS + modulepreload vendor chunks), excluding
// lazy-loaded tabs and sheets so SW install stays fast and lightweight.
func extractCoreDistPaths(indexHTML string, distAssets map[string]prebuiltAsset) []string {
	matches := reDistCoreAsset.FindAllString(indexHTML, -1)
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		rel := strings.TrimPrefix(m, "/_/dist/")
		if _, ok := distAssets[rel]; !ok {
			continue
		}
		if _, dup := seen[m]; dup {
			continue
		}
		seen[m] = struct{}{}
		out = append(out, m)
	}
	sort.Strings(out)
	return out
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
