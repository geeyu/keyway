package httpserver

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

func splitHostPort(t *testing.T, rawURL string) (string, int) {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	h, ps, err := net.SplitHostPort(u.Host)
	if err != nil {
		t.Fatal(err)
	}
	p, err := strconv.Atoi(ps)
	if err != nil {
		t.Fatal(err)
	}
	return h, p
}

func TestDecoupledShareProxyPasscodeLANCapabilityAndOnce(t *testing.T) {
	srv, st, _ := newTestServer(t, true)
	h := srv.Handler()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(r.Method + ":" + r.URL.Path))
	}))
	defer upstream.Close()
	host, port := splitHostPort(t, upstream.URL)

	// 1. Standalone direct upstream URL share (permanent + custom slug + readonly) — ZERO Service created!
	_, slugKey, err := st.CreateShare(domain.CreateShareInput{
		Name:       "Direct Proxy",
		Slug:       "direct-demo",
		TargetType: domain.ShareTargetUpstream,
		TargetURL:  upstream.URL + "/report/",
		Network:    domain.ShareNetworkPublic,
		Capability: domain.ShareCapReadOnly,
		TTL:        0,
	}, nil)
	if err != nil || slugKey != "direct-demo" {
		t.Fatalf("CreateShare upstream = %q err=%v", slugKey, err)
	}
	if svcs, _ := st.ListServices(); len(svcs) != 0 {
		t.Fatalf("standalone share must NOT create any row in services, got %d", len(svcs))
	}

	// Missing trailing slash redirects to /s/direct-demo/ (stays under /s/, NEVER exposes /p/)
	rrSlash := httptest.NewRecorder()
	reqSlash := httptest.NewRequest(http.MethodGet, "/s/direct-demo", nil)
	reqSlash.RemoteAddr = "203.0.113.10:1234"
	h.ServeHTTP(rrSlash, reqSlash)
	if rrSlash.Code != http.StatusFound || rrSlash.Header().Get("Location") != "/s/direct-demo/" {
		t.Fatalf("slash redirect = %d loc=%q, want 302 /s/direct-demo/", rrSlash.Code, rrSlash.Header().Get("Location"))
	}

	// GET /s/direct-demo/ renders directly with anti-leak headers
	rrGet := httptest.NewRecorder()
	reqGet := httptest.NewRequest(http.MethodGet, "/s/direct-demo/", nil)
	reqGet.RemoteAddr = "203.0.113.10:1234"
	h.ServeHTTP(rrGet, reqGet)
	if rrGet.Code != http.StatusOK || rrGet.Body.String() != "GET:/report/" {
		t.Fatalf("direct share GET = %d body=%q", rrGet.Code, rrGet.Body.String())
	}
	if rrGet.Header().Get("Referrer-Policy") != "same-origin" {
		t.Fatalf("expected Referrer-Policy: same-origin, got %q", rrGet.Header().Get("Referrer-Policy"))
	}
	if rrGet.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatalf("expected X-Robots-Tag: noindex, nofollow, got %q", rrGet.Header().Get("X-Robots-Tag"))
	}

	// Readonly share MUST reject POST with 405
	rrPost := httptest.NewRecorder()
	reqPost := httptest.NewRequest(http.MethodPost, "/s/direct-demo/submit", strings.NewReader("x=1"))
	reqPost.RemoteAddr = "203.0.113.10:1234"
	h.ServeHTTP(rrPost, reqPost)
	if rrPost.Code != http.StatusMethodNotAllowed {
		t.Fatalf("readonly share POST = %d, want 405", rrPost.Code)
	}

	// 2. Passcode-protected share: 401 unlock form -> wrong passcode 401 -> right passcode sets Path=/s/secret-doc/ cookie -> 200
	_, pcKey, err := st.CreateShare(domain.CreateShareInput{
		Name:       "Confidential",
		Slug:       "secret-doc",
		TargetType: domain.ShareTargetUpstream,
		TargetURL:  upstream.URL + "/conf/",
		Network:    domain.ShareNetworkPublic,
		Capability: domain.ShareCapInteractive,
		Passcode:   "8421",
		TTL:        time.Hour,
	}, nil)
	if err != nil || pcKey != "secret-doc" {
		t.Fatalf("CreateShare passcode = %v", err)
	}

	rrLock := httptest.NewRecorder()
	reqLock := httptest.NewRequest(http.MethodGet, "/s/secret-doc/", nil)
	reqLock.RemoteAddr = "203.0.113.10:1234"
	h.ServeHTTP(rrLock, reqLock)
	if rrLock.Code != http.StatusUnauthorized || !strings.Contains(rrLock.Body.String(), "/_/auth/share-unlock") {
		t.Fatalf("passcode locked GET = %d, expected 401 unlock form", rrLock.Code)
	}

	// Wrong passcode fails with 401
	badForm := url.Values{"key": {"secret-doc"}, "passcode": {"0000"}, "next": {"/s/secret-doc/"}}
	reqBad := httptest.NewRequest(http.MethodPost, "/_/auth/share-unlock", strings.NewReader(badForm.Encode()))
	reqBad.Host = "example.com"
	reqBad.Header.Set("Origin", "http://example.com")
	reqBad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rrBad := httptest.NewRecorder()
	h.ServeHTTP(rrBad, reqBad)
	if rrBad.Code != http.StatusUnauthorized {
		t.Fatalf("wrong passcode = %d, want 401", rrBad.Code)
	}

	// Correct passcode unlocks with Path=/s/secret-doc/ cookie
	okForm := url.Values{"key": {"secret-doc"}, "passcode": {"8421"}, "next": {"/s/secret-doc/"}}
	reqOK := httptest.NewRequest(http.MethodPost, "/_/auth/share-unlock", strings.NewReader(okForm.Encode()))
	reqOK.Host = "example.com"
	reqOK.Header.Set("Origin", "http://example.com")
	reqOK.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rrOK := httptest.NewRecorder()
	h.ServeHTTP(rrOK, reqOK)
	if rrOK.Code != http.StatusFound || rrOK.Header().Get("Location") != "/s/secret-doc/" {
		t.Fatalf("unlock POST = %d loc=%q", rrOK.Code, rrOK.Header().Get("Location"))
	}
	setCookie := rrOK.Header().Get("Set-Cookie")
	if !strings.Contains(setCookie, "Path=/s/secret-doc/") {
		t.Fatalf("unlock cookie must be path-scoped to /s/secret-doc/, got %q", setCookie)
	}

	// Unlocked interactive share allows both GET and POST
	unlockCookie := cookieHeaderFrom(rrOK.Result())
	reqUnlocked := httptest.NewRequest(http.MethodPost, "/s/secret-doc/save", strings.NewReader("ok"))
	reqUnlocked.RemoteAddr = "203.0.113.10:1234"
	reqUnlocked.Header.Set("Cookie", unlockCookie)
	rrUnlocked := httptest.NewRecorder()
	h.ServeHTTP(rrUnlocked, reqUnlocked)
	if rrUnlocked.Code != http.StatusOK || rrUnlocked.Body.String() != "POST:/conf/save" {
		t.Fatalf("unlocked interactive POST = %d body=%q", rrUnlocked.Code, rrUnlocked.Body.String())
	}

	// 3. LAN-only share: public edge returns 403, direct LAN returns 200
	_, lanKey, err := st.CreateShare(domain.CreateShareInput{
		Name:       "Internal Only",
		Slug:       "lan-only-share",
		TargetType: domain.ShareTargetUpstream,
		TargetURL:  upstream.URL + "/internal/",
		Network:    domain.ShareNetworkLAN,
		Capability: domain.ShareCapReadOnly,
		TTL:        time.Hour,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	reqPubLAN := httptest.NewRequest(http.MethodGet, "/s/"+lanKey+"/", nil)
	reqPubLAN.RemoteAddr = "203.0.113.10:1234"
	rrPubLAN := httptest.NewRecorder()
	h.ServeHTTP(rrPubLAN, reqPubLAN)
	if rrPubLAN.Code != http.StatusForbidden {
		t.Fatalf("public access to LAN share = %d, want 403", rrPubLAN.Code)
	}
	reqDirectLAN := httptest.NewRequest(http.MethodGet, "/s/"+lanKey+"/", nil)
	reqDirectLAN.RemoteAddr = "192.168.1.50:54321"
	rrDirectLAN := httptest.NewRecorder()
	h.ServeHTTP(rrDirectLAN, reqDirectLAN)
	if rrDirectLAN.Code != http.StatusOK || rrDirectLAN.Body.String() != "GET:/internal/" {
		t.Fatalf("direct LAN access to LAN share = %d body=%q", rrDirectLAN.Code, rrDirectLAN.Body.String())
	}

	// 4. Burn-after-reading (--once, max_uses=1): 1st visitor + sub-asset succeed via Path-scoped kw_sv; 2nd visitor gets 410 Gone
	_, onceKey, err := st.CreateShare(domain.CreateShareInput{
		Name:       "Burn Once",
		TargetType: domain.ShareTargetUpstream,
		TargetURL:  upstream.URL + "/once/",
		Network:    domain.ShareNetworkPublic,
		Capability: domain.ShareCapReadOnly,
		MaxUses:    1,
		TTL:        time.Hour,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rrFirst := httptest.NewRecorder()
	reqFirst := httptest.NewRequest(http.MethodGet, "/s/"+onceKey+"/", nil)
	reqFirst.RemoteAddr = "203.0.113.10:1234"
	h.ServeHTTP(rrFirst, reqFirst)
	if rrFirst.Code != http.StatusOK {
		t.Fatalf("first once visit = %d, want 200", rrFirst.Code)
	}
	visitCookie := cookieHeaderFrom(rrFirst.Result())
	// Sub-asset from same browser with kw_sv succeeds without consuming a 2nd use
	rrSub := httptest.NewRecorder()
	reqSub := httptest.NewRequest(http.MethodGet, "/s/"+onceKey+"/app.js", nil)
	reqSub.RemoteAddr = "203.0.113.10:1234"
	reqSub.Header.Set("Cookie", visitCookie)
	h.ServeHTTP(rrSub, reqSub)
	if rrSub.Code != http.StatusOK || rrSub.Body.String() != "GET:/once/app.js" {
		t.Fatalf("sub-asset with kw_sv = %d body=%q", rrSub.Code, rrSub.Body.String())
	}
	// Independent second visitor (no cookie) gets 410 Gone
	rrSecond := httptest.NewRecorder()
	reqSecond := httptest.NewRequest(http.MethodGet, "/s/"+onceKey+"/", nil)
	reqSecond.RemoteAddr = "198.51.100.7:1234"
	h.ServeHTTP(rrSecond, reqSecond)
	if rrSecond.Code != http.StatusGone {
		t.Fatalf("second independent visit past max_uses=1 = %d, want 410", rrSecond.Code)
	}

	// 5. Standalone static directory share (no Service row!) + root_paths lan_only hard block
	staticDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(staticDir, "index.html"), []byte("<h1>Decoupled Static</h1>"), 0644); err != nil {
		t.Fatal(err)
	}
	_, stKey, err := st.CreateShare(domain.CreateShareInput{
		Name:       "Static Standalone",
		Slug:       "static-alone",
		TargetType: domain.ShareTargetStatic,
		TargetURL:  staticDir,
		Network:    domain.ShareNetworkPublic,
		TTL:        0,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rrStatic := httptest.NewRecorder()
	reqStatic := httptest.NewRequest(http.MethodGet, "/s/"+stKey+"/", nil)
	reqStatic.RemoteAddr = "203.0.113.10:1234"
	h.ServeHTTP(rrStatic, reqStatic)
	if rrStatic.Code != http.StatusOK || !strings.Contains(rrStatic.Body.String(), "Decoupled Static") {
		t.Fatalf("standalone static share = %d body=%q", rrStatic.Code, rrStatic.Body.String())
	}

	// 6. root_paths MUST respect lan_only isolation on public edge!
	_, err = st.AddService(domain.Service{
		Name:       "LAN Hook",
		Host:       host,
		Port:       port,
		Path:       "/lan-hook",
		RootPaths:  []string{"/internal-hook"},
		AccessMode: domain.AccessLANOnly,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = srv.Reload()
	reqHookPub := httptest.NewRequest(http.MethodGet, "/internal-hook", nil)
	reqHookPub.RemoteAddr = "203.0.113.10:1234"
	rrHookPub := httptest.NewRecorder()
	h.ServeHTTP(rrHookPub, reqHookPub)
	if rrHookPub.Code != http.StatusForbidden {
		t.Fatalf("public request to lan_only root_path = %d, want 403", rrHookPub.Code)
	}
}

func TestAPISharesCleanEndpoint(t *testing.T) {
	srv, st, totpSecret := newTestServer(t, true)
	cookie := loginSessionCookie(t, srv, totpSecret)
	h := srv.Handler()

	// Create 1 exhausted share (max_uses=1, consumed) and 1 active permanent share.
	exhausted, _, err := st.CreateShare(domain.CreateShareInput{
		Name:       "Once",
		TargetType: domain.ShareTargetStatic,
		TargetURL:  t.TempDir(),
		Network:    domain.ShareNetworkPublic,
		MaxUses:    1,
		TTL:        time.Hour,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := st.ConsumeShareUse(exhausted.ID); err != nil || !ok {
		t.Fatalf("ConsumeShareUse = %v err=%v", ok, err)
	}
	kept, _, err := st.CreateShare(domain.CreateShareInput{
		Name:       "Permanent",
		Slug:       "keep-me",
		TargetType: domain.ShareTargetStatic,
		TargetURL:  t.TempDir(),
		Network:    domain.ShareNetworkPublic,
		TTL:        0,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Unauthenticated POST is rejected.
	rrUnauth := httptest.NewRecorder()
	reqUnauth := httptest.NewRequest(http.MethodPost, "/_/api/shares/clean", nil)
	h.ServeHTTP(rrUnauth, reqUnauth)
	if rrUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauth clean = %d, want 401", rrUnauth.Code)
	}

	// Owner POST prunes exhausted share and keeps active permanent share.
	rrClean := httptest.NewRecorder()
	reqClean := httptest.NewRequest(http.MethodPost, "/_/api/shares/clean", nil)
	reqClean.Header.Set("Cookie", cookie)
	reqClean.Header.Set("Origin", "http://example.com")
	reqClean.Host = "example.com"
	h.ServeHTTP(rrClean, reqClean)
	if rrClean.Code != http.StatusOK || !strings.Contains(rrClean.Body.String(), `"pruned":1`) {
		t.Fatalf("owner clean = %d body=%q", rrClean.Code, rrClean.Body.String())
	}

	remaining, err := st.ListShareLinks("")
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 1 || remaining[0].ID != kept.ID {
		t.Fatalf("remaining shares after clean = %+v, want only %s", remaining, kept.ID)
	}
}
