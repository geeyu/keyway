package httpserver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

func TestStaticServiceDirectoryAndSingleFileAndSecurity(t *testing.T) {
	srv, st, _ := newTestServer(t, true)
	h := srv.Handler()

	// Prepare a static directory with index.html, nested asset, and an outside secret file.
	rootDir := t.TempDir()
	outsideFile := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("TOP_SECRET"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "index.html"), []byte("<h1>Static Report</h1>"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(rootDir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "cases", "demo.txt"), []byte("0123456789"), 0644); err != nil {
		t.Fatal(err)
	}
	// Symlink attempting to escape rootDir
	_ = os.Symlink(outsideFile, filepath.Join(rootDir, "escape.txt"))

	// Single HTML file
	singleFile := filepath.Join(t.TempDir(), "one.html")
	if err := os.WriteFile(singleFile, []byte("<h1>Single File</h1>"), 0644); err != nil {
		t.Fatal(err)
	}

	dirSvc, err := st.AddService(domain.Service{
		Name:        "Static Dir",
		Scheme:      domain.SchemeStatic,
		BackendPath: rootDir,
		Path:        "/st-dir",
		AccessMode:  domain.AccessPrivate,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	fileSvc, err := st.AddService(domain.Service{
		Name:        "Static File",
		Scheme:      domain.SchemeStatic,
		BackendPath: singleFile,
		Path:        "/st-file",
		AccessMode:  domain.AccessPublic,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = srv.Reload()

	// 1. Private static dir blocks anonymous access (redirects to /login)
	rrAnon := httptest.NewRecorder()
	reqAnon := httptest.NewRequest(http.MethodGet, "/p/st-dir/", nil)
	reqAnon.RemoteAddr = "203.0.113.10:1234"
	h.ServeHTTP(rrAnon, reqAnon)
	if rrAnon.Code != http.StatusFound || !strings.HasPrefix(rrAnon.Header().Get("Location"), "/login") {
		t.Fatalf("anonymous private static = %d loc=%q, want 302 /login", rrAnon.Code, rrAnon.Header().Get("Location"))
	}

	// 2. Redeem /s/<token> for private static dir -> serves index.html, nested Range 206, blocks symlink escape
	_, raw, err := st.CreateShareLinkWithPath(dirSvc.ID, "Dir Share", "", false, 0, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	rrRedeem := httptest.NewRecorder()
	h.ServeHTTP(rrRedeem, httptest.NewRequest(http.MethodGet, "/s/"+raw, nil))
	if rrRedeem.Code != http.StatusFound || rrRedeem.Header().Get("Location") != "/p/st-dir/" {
		t.Fatalf("redeem static = %d loc=%q", rrRedeem.Code, rrRedeem.Header().Get("Location"))
	}
	ck := cookieHeaderFrom(rrRedeem.Result())

	// Missing trailing slash redirects cleanly to /p/st-dir/
	rrNoSlash := httptest.NewRecorder()
	reqNoSlash := httptest.NewRequest(http.MethodGet, "/p/st-dir", nil)
	reqNoSlash.Header.Set("Cookie", ck)
	h.ServeHTTP(rrNoSlash, reqNoSlash)
	if rrNoSlash.Code != http.StatusMovedPermanently || rrNoSlash.Header().Get("Location") != "/p/st-dir/" {
		t.Fatalf("no-slash redirect = %d loc=%q", rrNoSlash.Code, rrNoSlash.Header().Get("Location"))
	}

	// Index HTML returns 200 with Cache-Control: no-cache
	rrIdx := httptest.NewRecorder()
	reqIdx := httptest.NewRequest(http.MethodGet, "/p/st-dir/", nil)
	reqIdx.Header.Set("Cookie", ck)
	h.ServeHTTP(rrIdx, reqIdx)
	if rrIdx.Code != http.StatusOK || !strings.Contains(rrIdx.Body.String(), "Static Report") {
		t.Fatalf("static index = %d body=%q", rrIdx.Code, rrIdx.Body.String())
	}
	if rrIdx.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("expected Cache-Control: no-cache on HTML, got %q", rrIdx.Header().Get("Cache-Control"))
	}

	// Nested asset supports HTTP Range 206 (essential for MP4 video streaming!)
	rrRange := httptest.NewRecorder()
	reqRange := httptest.NewRequest(http.MethodGet, "/p/st-dir/cases/demo.txt", nil)
	reqRange.Header.Set("Cookie", ck)
	reqRange.Header.Set("Range", "bytes=0-3")
	h.ServeHTTP(rrRange, reqRange)
	if rrRange.Code != http.StatusPartialContent || rrRange.Body.String() != "0123" {
		t.Fatalf("range 206 = %d body=%q, want 206 0123", rrRange.Code, rrRange.Body.String())
	}

	// Symlink escape MUST be blocked with 403
	rrEsc := httptest.NewRecorder()
	reqEsc := httptest.NewRequest(http.MethodGet, "/p/st-dir/escape.txt", nil)
	reqEsc.Header.Set("Cookie", ck)
	h.ServeHTTP(rrEsc, reqEsc)
	if rrEsc.Code != http.StatusForbidden {
		t.Fatalf("symlink escape = %d, want 403", rrEsc.Code)
	}

	// 3. Public single-file static service serves anonymously
	rrFile := httptest.NewRecorder()
	reqFile := httptest.NewRequest(http.MethodGet, "/p"+fileSvc.Path+"/", nil)
	reqFile.RemoteAddr = "203.0.113.10:1234"
	h.ServeHTTP(rrFile, reqFile)
	if rrFile.Code != http.StatusOK || !strings.Contains(rrFile.Body.String(), "Single File") {
		t.Fatalf("public single file = %d body=%q", rrFile.Code, rrFile.Body.String())
	}
}
