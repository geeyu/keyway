package httpserver

import (
	"net/http"
	"net/url"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/router"
)

// serveStaticService serves a local file or directory directly from Keyway when
// svc.Scheme == domain.SchemeStatic. Enforces strict root containment (including
// symlink resolution) so requests can never escape svc.BackendPath, sets safe
// headers, handles clean directory trailing-slash redirects, and supports HTTP
// Range (206) streaming via http.ServeContent.
func (s *Server) serveStaticService(w http.ResponseWriter, r *http.Request, match *router.Match) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if match.Prefix != "" && !strings.HasPrefix(match.Prefix, domain.SharePrefix+"/") {
		for _, c := range auth.SetRouteCookies(match.Prefix, s.isSecure(r)) {
			w.Header().Add("Set-Cookie", c)
		}
	}

	if !strings.HasPrefix(match.Prefix, domain.SharePrefix+"/") {
		// Allow Keyway's own same-origin Workspace & /_/app/<slug> shell to frame local
		// static services cleanly while blocking third-party clickjacking.
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Cache-Control", "no-store")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")

	svc := match.Service
	rootPath, err := filepath.EvalSymlinks(svc.BackendPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rootInfo, err := os.Stat(rootPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// Single-file static service: serve the file on "/" or "/<basename>".
	if !rootInfo.IsDir() {
		rem := pathpkg.Clean("/" + match.RemainingPath)
		base := "/" + filepath.Base(rootPath)
		if rem != "/" && rem != base {
			http.NotFound(w, r)
			return
		}
		serveCheckedFile(w, r, rootPath)
		return
	}

	// Directory static service: ensure "/p/<slug>" redirects to "/p/<slug>/" so relative
	// assets (./app.js, cases/foo.html, stills/act-0.png) resolve inside the mount root.
	if match.Prefix != "" && r.URL.Path == match.Prefix {
		dest := match.Prefix + "/"
		if r.URL.RawQuery != "" {
			dest += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, dest, http.StatusMovedPermanently)
		return
	}

	unescaped, err := url.PathUnescape(match.RemainingPath)
	if err != nil || strings.ContainsAny(unescaped, "\\\x00") {
		http.Error(w, "bad path", http.StatusBadRequest)
		return
	}
	for _, seg := range strings.Split(unescaped, "/") {
		if seg == ".." {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
	}
	rel := strings.TrimPrefix(pathpkg.Clean("/"+unescaped), "/")
	candidate := rootPath
	if rel != "" && rel != "." {
		candidate = filepath.Join(rootPath, filepath.FromSlash(rel))
	}

	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !isWithinRoot(rootPath, resolved) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	info, err := os.Stat(resolved)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if info.IsDir() {
		if !strings.HasSuffix(r.URL.Path, "/") {
			dest := r.URL.Path + "/"
			if r.URL.RawQuery != "" {
				dest += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, dest, http.StatusMovedPermanently)
			return
		}
		indexFile := filepath.Join(resolved, "index.html")
		resolvedIdx, err := filepath.EvalSymlinks(indexFile)
		if err != nil || !isWithinRoot(rootPath, resolvedIdx) {
			http.NotFound(w, r)
			return
		}
		serveCheckedFile(w, r, resolvedIdx)
		return
	}

	serveCheckedFile(w, r, resolved)
}

func serveCheckedFile(w http.ResponseWriter, r *http.Request, absFile string) {
	f, err := os.Open(absFile)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(absFile))
	if ext == ".html" || ext == ".htm" {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func isWithinRoot(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}
