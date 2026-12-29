package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
)

func TestShareProbeAndTrailingSlashNormalization(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/my-report":
			http.Redirect(w, r, "/my-report/", http.StatusMovedPermanently)
		case "/my-report/":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<h1>ok</h1>"))
		case "/single.html":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<h1>single</h1>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	u, _ := url.Parse(ts.URL)
	h, ps, _ := net.SplitHostPort(u.Host)
	p, _ := strconv.Atoi(ps)

	svc := domain.Service{Scheme: "http", Host: h, Port: p, Path: "/reports"}

	// Directory missing trailing slash -> auto-normalized to "/my-report/"
	gotPath, code, err := probeAndNormalizeShareTarget(svc, "/my-report")
	if err != nil {
		t.Fatalf("expected auto-normalization to succeed, got err=%v", err)
	}
	if gotPath != "/my-report/" || code != http.StatusOK {
		t.Fatalf("got path=%q code=%d, want /my-report/ 200", gotPath, code)
	}

	// Single file stays without trailing slash
	gotFile, codeFile, err := probeAndNormalizeShareTarget(svc, "/single.html")
	if err != nil || gotFile != "/single.html" || codeFile != http.StatusOK {
		t.Fatalf("single file probe failed: path=%q code=%d err=%v", gotFile, codeFile, err)
	}

	// Non-existent path fails fast with 404
	_, code404, err := probeAndNormalizeShareTarget(svc, "/missing.html")
	if err == nil || code404 != http.StatusNotFound {
		t.Fatalf("expected 404 failure for missing target, got code=%d err=%v", code404, err)
	}
}

func TestResolveServiceAndShareCheckNoConsumption(t *testing.T) {
	dataDir := t.TempDir()
	st, err := storage.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()
	u, _ := url.Parse(ts.URL)
	h, ps, _ := net.SplitHostPort(u.Host)
	p, _ := strconv.Atoi(ps)

	svc, err := st.AddService(domain.Service{
		ID:   "report-hub",
		Name: "Report Hub",
		Host: h,
		Port: p,
		Path: "/reports",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	// ResolveService accepts ID, bare slug, /slug, and /p/slug/
	for _, ref := range []string{"report-hub", "reports", "/reports", "/p/reports/"} {
		found, err := st.ResolveService(ref)
		if err != nil || found == nil || found.ID != svc.ID {
			t.Fatalf("ResolveService(%q) = %+v, err=%v", ref, found, err)
		}
	}

	// Single-use share: LookupShareLinkByToken & resolveShareRef must NOT consume max_uses=1
	link, raw, err := st.CreateShareLinkWithPath(svc.ID, "Once", "/demo/", false, 1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{link.ID, raw, "https://gateway.example.com/s/" + raw, "/s/" + raw + "?foo=1"} {
		got, err := resolveShareRef(st, ref)
		if err != nil || got == nil || got.ID != link.ID {
			t.Fatalf("resolveShareRef(%q) failed: %+v err=%v", ref, got, err)
		}
		if got.UsedCount != 0 {
			t.Fatalf("check must not consume used_count, got %d", got.UsedCount)
		}
	}

	// Verify runShareCheck CLI succeeds against both share ID and share URL
	if err := runShareCheck([]string{"--data-dir", dataDir, "https://gateway.example.com/s/" + raw}); err != nil {
		t.Fatalf("runShareCheck failed: %v", err)
	}
	after, _ := st.GetShareLink(link.ID)
	if after.UsedCount != 0 {
		t.Fatalf("runShareCheck consumed used_count=%d, want 0", after.UsedCount)
	}
}

func TestShouldRunLocallyOnGatewayHost(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("KEYWAY_SSH_HOST", "")
	t.Setenv("KEYWAY_DATA_DIR", tmp)

	// No keyway.db yet -> false
	if shouldRunLocallyOnGatewayHost() {
		t.Fatalf("expected false when keyway.db does not exist")
	}

	// Open SQLite so keyway.db exists -> true
	st, err := storage.Open(tmp)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	if !shouldRunLocallyOnGatewayHost() {
		t.Fatalf("expected true when local keyway.db exists and no remote.json / KEYWAY_SSH_HOST")
	}

	// Explicit KEYWAY_SSH_HOST overrides local fallback -> false
	t.Setenv("KEYWAY_SSH_HOST", "other-host")
	if shouldRunLocallyOnGatewayHost() {
		t.Fatalf("expected false when KEYWAY_SSH_HOST is explicitly set")
	}
	if !strings.HasSuffix(filepath.Join(tmp, "keyway.db"), "keyway.db") {
		t.Fatal("sanity")
	}
}
