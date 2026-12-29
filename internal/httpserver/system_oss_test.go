package httpserver

import (
	"bytes"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
)

func newSystemTestServer(t *testing.T, opts Options) (*Server, *storage.Store, string) {
	t.Helper()
	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	hash, err := auth.HashPassword("password123")
	if err != nil {
		t.Fatal(err)
	}
	totpSecret, err := auth.GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.InitOwner("u_owner", hash, totpSecret); err != nil {
		t.Fatal(err)
	}

	if opts.ListenPort == 0 {
		opts.ListenPort = 1314
	}
	if opts.Version == "" {
		opts.Version = "v1.1.0"
	}

	srv, err := New(st, opts)
	if err != nil {
		t.Fatalf("httpserver.New: %v", err)
	}
	t.Cleanup(srv.Close)

	cookie := loginOwnerForSystemTest(t, srv, "u_owner", "password123", totpSecret)
	return srv, st, cookie
}

func loginOwnerForSystemTest(t *testing.T, srv *Server, username, password, totpSecret string) string {
	t.Helper()
	h := srv.Handler()

	form := url.Values{"username": {username}, "password": {password}}
	req := httptest.NewRequest(http.MethodPost, "/_/auth/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://example.com")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusFound || !strings.HasPrefix(rr.Header().Get("Location"), "/_/auth/2fa") {
		t.Fatalf("login step 1 = %d loc=%q", rr.Code, rr.Header().Get("Location"))
	}
	pendCookie := cookieHeaderFrom(rr.Result())

	code, err := auth.GenerateTOTPCode(totpSecret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	form2 := url.Values{"code": {code}}
	req2 := httptest.NewRequest(http.MethodPost, "/_/auth/2fa", strings.NewReader(form2.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.Header.Set("Cookie", pendCookie)
	req2.Header.Set("Origin", "http://example.com")
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusFound || rr2.Header().Get("Location") != "/_/" {
		t.Fatalf("login step 2 = %d loc=%q body=%s", rr2.Code, rr2.Header().Get("Location"), rr2.Body.String())
	}
	return cookieHeaderFrom(rr2.Result())
}

func TestSystemOSSEndpointsRequireAuth(t *testing.T) {
	srv, _, _ := newSystemTestServer(t, Options{Version: "v1.1.0"})
	h := srv.Handler()

	for _, path := range []string{
		"/_/api/system/qr?url=https://gateway.example.com/",
		"/_/api/system/update-check",
	} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated GET %s = %d, want 401", path, rr.Code)
		}
	}
}

func TestSystemQR(t *testing.T) {
	srv, st, cookie := newSystemTestServer(t, Options{Version: "v1.1.0"})
	h := srv.Handler()

	// Valid explicit URL returns 200 with PNG headers, magic bytes, and 256x256 dimensions.
	req := httptest.NewRequest(http.MethodGet, "/_/api/system/qr?url="+url.QueryEscape("https://gateway.example.com/"), nil)
	req.Header.Set("Cookie", cookie)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/system/qr = %d body=%s", rr.Code, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("Content-Type = %q, want image/png", ct)
	}
	if cc := rr.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", cc)
	}
	if nosniff := rr.Header().Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", nosniff)
	}
	pngMagic := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	if !bytes.HasPrefix(rr.Body.Bytes(), pngMagic) {
		t.Fatalf("response body missing PNG magic bytes (len=%d)", rr.Body.Len())
	}
	img, err := png.Decode(bytes.NewReader(rr.Body.Bytes()))
	if err != nil {
		t.Fatalf("png.Decode failed: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 256 || b.Dy() != 256 {
		t.Fatalf("QR dimensions = %dx%d, want 256x256", b.Dx(), b.Dy())
	}

	// Empty ?url= falls back to current request origin when PublicOrigin is unset.
	reqFallback := httptest.NewRequest(http.MethodGet, "http://gateway.local:1314/_/api/system/qr", nil)
	reqFallback.Header.Set("Cookie", cookie)
	rrFallback := httptest.NewRecorder()
	h.ServeHTTP(rrFallback, reqFallback)
	if rrFallback.Code != http.StatusOK || !bytes.HasPrefix(rrFallback.Body.Bytes(), pngMagic) {
		t.Fatalf("fallback request origin QR = %d len=%d", rrFallback.Code, rrFallback.Body.Len())
	}

	// Empty ?url= falls back to configured PublicOrigin when set.
	pub := "https://public.example.com"
	if _, err := st.UpdateSettings(domain.SettingsPatch{PublicOrigin: &pub}); err != nil {
		t.Fatal(err)
	}
	if err := srv.Reload(); err != nil {
		t.Fatal(err)
	}
	reqPub := httptest.NewRequest(http.MethodGet, "/_/api/system/qr", nil)
	reqPub.Header.Set("Cookie", cookie)
	rrPub := httptest.NewRecorder()
	h.ServeHTTP(rrPub, reqPub)
	if rrPub.Code != http.StatusOK || !bytes.HasPrefix(rrPub.Body.Bytes(), pngMagic) {
		t.Fatalf("fallback PublicOrigin QR = %d len=%d", rrPub.Code, rrPub.Body.Len())
	}

	// Malicious or malformed URLs must be rejected with 400.
	badURLs := []string{
		"javascript:alert(1)",
		"data:text/html,<h1>x</h1>",
		"ftp://files.example.com/",
		"http:///missing-host",
		"http://:8080/no-hostname",
		"https://gateway.example.com/" + strings.Repeat("a", 500),
	}
	for _, bad := range badURLs {
		reqBad := httptest.NewRequest(http.MethodGet, "/_/api/system/qr?url="+url.QueryEscape(bad), nil)
		reqBad.Header.Set("Cookie", cookie)
		rrBad := httptest.NewRecorder()
		h.ServeHTTP(rrBad, reqBad)
		if rrBad.Code != http.StatusBadRequest {
			t.Fatalf("GET /api/system/qr?url=%q = %d, want 400", bad, rrBad.Code)
		}
	}

	// Non-GET method must be rejected with 405.
	reqPost := httptest.NewRequest(http.MethodPost, "/_/api/system/qr", nil)
	reqPost.Header.Set("Cookie", cookie)
	reqPost.Header.Set("Origin", "http://example.com")
	rrPost := httptest.NewRecorder()
	h.ServeHTTP(rrPost, reqPost)
	if rrPost.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/system/qr = %d, want 405", rrPost.Code)
	}
}

func TestSystemUpdateCheck(t *testing.T) {
	t.Run("newer release available", func(t *testing.T) {
		var gotUA, gotAccept string
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotUA = r.Header.Get("User-Agent")
			gotAccept = r.Header.Get("Accept")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","html_url":"https://github.com/geeyu/keyway/releases/tag/v9.9.9"}`))
		}))
		defer upstream.Close()

		srv, _, cookie := newSystemTestServer(t, Options{
			Version:        "v1.1.0",
			UpdateCheckURL: upstream.URL,
		})
		req := httptest.NewRequest(http.MethodGet, "/_/api/system/update-check", nil)
		req.Header.Set("Cookie", cookie)
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("GET /api/system/update-check = %d body=%s", rr.Code, rr.Body.String())
		}
		if gotUA != "Keyway/v1.1.0" {
			t.Fatalf("upstream User-Agent = %q, want Keyway/v1.1.0", gotUA)
		}
		if gotAccept != "application/vnd.github+json" {
			t.Fatalf("upstream Accept = %q, want application/vnd.github+json", gotAccept)
		}

		var res systemUpdateCheckResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if res.Current != "v1.1.0" || res.Latest != "v9.9.9" || !res.HasUpdate {
			t.Fatalf("unexpected update check response: %+v", res)
		}
		if res.ReleaseURL != "https://github.com/geeyu/keyway/releases/tag/v9.9.9" {
			t.Fatalf("unexpected release_url: %q", res.ReleaseURL)
		}
		if res.UpgradeCmd != "keyway upgrade" {
			t.Fatalf("unexpected upgrade_cmd: %q", res.UpgradeCmd)
		}
		if res.CheckedAt == "" || res.Error != "" {
			t.Fatalf("expected non-empty checked_at and empty error, got %+v", res)
		}
	})

	t.Run("older release reports no update", func(t *testing.T) {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tag_name":"v0.1.0"}`))
		}))
		defer upstream.Close()

		srv, _, cookie := newSystemTestServer(t, Options{
			Version:        "v1.1.0",
			UpdateCheckURL: upstream.URL,
		})
		req := httptest.NewRequest(http.MethodGet, "/_/api/system/update-check", nil)
		req.Header.Set("Cookie", cookie)
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("GET /api/system/update-check = %d body=%s", rr.Code, rr.Body.String())
		}
		var res systemUpdateCheckResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if res.HasUpdate || res.Latest != "v0.1.0" || res.Error != "" {
			t.Fatalf("expected has_update=false latest=v0.1.0 error='', got %+v", res)
		}
		if res.ReleaseURL != "https://github.com/geeyu/keyway/releases/tag/v0.1.0" {
			t.Fatalf("expected default fallback release_url, got %q", res.ReleaseURL)
		}
	})

	t.Run("upstream 500 returns 200 with structured error", func(t *testing.T) {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer upstream.Close()

		srv, _, cookie := newSystemTestServer(t, Options{
			Version:        "v1.1.0",
			UpdateCheckURL: upstream.URL,
		})
		req := httptest.NewRequest(http.MethodGet, "/_/api/system/update-check", nil)
		req.Header.Set("Cookie", cookie)
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("GET /api/system/update-check on 500 = %d, want 200", rr.Code)
		}
		var res systemUpdateCheckResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if res.HasUpdate || res.Error == "" {
			t.Fatalf("expected has_update=false and non-empty error on 500, got %+v", res)
		}
	})

	t.Run("unreachable upstream returns 200 with structured error", func(t *testing.T) {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		closedURL := upstream.URL
		upstream.Close()

		srv, _, cookie := newSystemTestServer(t, Options{
			Version:        "v1.1.0",
			UpdateCheckURL: closedURL,
		})
		req := httptest.NewRequest(http.MethodGet, "/_/api/system/update-check", nil)
		req.Header.Set("Cookie", cookie)
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("GET /api/system/update-check unreachable = %d, want 200", rr.Code)
		}
		var res systemUpdateCheckResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if res.HasUpdate || res.Error == "" {
			t.Fatalf("expected has_update=false and non-empty error when unreachable, got %+v", res)
		}
	})
}

func TestCompareVersionTags(t *testing.T) {
	cases := []struct {
		current string
		latest  string
		want    int
	}{
		{"v1.1.0", "v1.2.0", -1},
		{"1.1.0", "v1.2.0", -1},
		{"v1.2.0", "v1.2.0", 0},
		{"v1.2.1", "v1.2.0", 1},
		{"v1.10.0", "v1.2.0", 1},
		{"v1.1.0-3-g1a2b3c4", "v1.2.0", -1},
		{"v1.1.0-3-g1a2b3c4", "v1.1.0", 1},
		{"v1.1.0-3-g1a2b3c4-dirty", "v1.2.0", -1},
		{"v1.1.0-dirty", "v1.1.0", 0},
		{"v1.1.0-dirty", "v1.2.0", -1},
		{"v1.2.0-rc.1", "v1.2.0", -1},
		{"v1.2.0", "v1.2.0-rc.1", 1},
		{"v1.2.0-rc.2", "v1.2.0-rc.10", -1},
		{"dev", "v1.2.0", 0},
		{"dev-dirty", "v1.2.0", 0},
		{"", "v1.2.0", 0},
		{"v1.1.0", "dev", 0},
	}

	for _, tc := range cases {
		if got := compareVersionTags(tc.current, tc.latest); got != tc.want {
			t.Errorf("compareVersionTags(%q, %q) = %d, want %d", tc.current, tc.latest, got, tc.want)
		}
	}
}
