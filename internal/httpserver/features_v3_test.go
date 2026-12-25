package httpserver

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
)

func loginWithUA(t *testing.T, srv *Server, totpSecret, ua string, at time.Time) string {
	t.Helper()
	h := srv.Handler()

	form := url.Values{"username": {"geeyu"}, "password": {"password123"}}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://example.com")
	req.Header.Set("User-Agent", ua)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusFound {
		t.Fatalf("login step 1 = %d", rr.Code)
	}
	pendCookie := cookieHeaderFrom(rr.Result())

	code, err := auth.GenerateTOTPCode(totpSecret, at)
	if err != nil {
		t.Fatal(err)
	}
	form2 := url.Values{"code": {code}}
	req2 := httptest.NewRequest(http.MethodPost, "/login/2fa", strings.NewReader(form2.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.Header.Set("Cookie", pendCookie)
	req2.Header.Set("Origin", "http://example.com")
	req2.Header.Set("User-Agent", ua)
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusFound || rr2.Header().Get("Location") != "/" {
		t.Fatalf("login step 2 = %d loc=%q", rr2.Code, rr2.Header().Get("Location"))
	}
	return cookieHeaderFrom(rr2.Result())
}

func TestTrackedSessionsAndLegacyCookieCompat(t *testing.T) {
	srv, st, secret := newTestServer(t, true)
	h := srv.Handler()

	now := time.Now()
	cookieA := loginWithUA(t, srv, secret, "Mozilla/5.0 (Macintosh; Intel Mac OS X) AppleWebKit/605 Safari/605", now)
	cookieB := loginWithUA(t, srv, secret, "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0) AppleWebKit/605 Mobile Safari/605", now.Add(30*time.Second))

	// Device A lists sessions -> sees 2, with exactly 1 marked current.
	reqList := httptest.NewRequest(http.MethodGet, "/api/sessions", nil)
	reqList.Header.Set("Cookie", cookieA)
	rrList := httptest.NewRecorder()
	h.ServeHTTP(rrList, reqList)
	if rrList.Code != http.StatusOK {
		t.Fatalf("GET /api/sessions = %d body=%s", rrList.Code, rrList.Body.String())
	}
	var listResp struct {
		Sessions []domain.Session `json:"sessions"`
	}
	if err := json.Unmarshal(rrList.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Sessions) != 2 {
		t.Fatalf("expected 2 active sessions, got %d", len(listResp.Sessions))
	}
	var otherID string
	currentCount := 0
	for _, s := range listResp.Sessions {
		if s.Current {
			currentCount++
		} else {
			otherID = s.ID
		}
	}
	if currentCount != 1 || otherID == "" {
		t.Fatalf("unexpected current flags: %+v", listResp.Sessions)
	}

	// Device A kicks Device B.
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/sessions/"+otherID, nil)
	reqDel.Header.Set("Cookie", cookieA)
	reqDel.Header.Set("Origin", "http://example.com")
	rrDel := httptest.NewRecorder()
	h.ServeHTTP(rrDel, reqDel)
	if rrDel.Code != http.StatusOK {
		t.Fatalf("DELETE /api/sessions/%s = %d", otherID, rrDel.Code)
	}

	// Device B is immediately rejected (401); Device A stays valid (200).
	reqB := httptest.NewRequest(http.MethodGet, "/api/services", nil)
	reqB.Header.Set("Cookie", cookieB)
	rrB := httptest.NewRecorder()
	h.ServeHTTP(rrB, reqB)
	if rrB.Code != http.StatusUnauthorized {
		t.Fatalf("kicked device B got %d, want 401", rrB.Code)
	}

	reqA := httptest.NewRequest(http.MethodGet, "/api/services", nil)
	reqA.Header.Set("Cookie", cookieA)
	rrA := httptest.NewRecorder()
	h.ServeHTTP(rrA, reqA)
	if rrA.Code != http.StatusOK {
		t.Fatalf("device A should remain valid, got %d", rrA.Code)
	}

	// Legacy v1 stateless cookie remains accepted for smooth upgrade.
	owner, _ := st.GetOwner()
	legacySetCookie := srv.auth.SetSessionCookie(owner.SessionVersion, false)
	legacyPair := strings.SplitN(legacySetCookie, ";", 2)[0]
	reqLeg := httptest.NewRequest(http.MethodGet, "/api/services", nil)
	reqLeg.Header.Set("Cookie", legacyPair)
	rrLeg := httptest.NewRecorder()
	h.ServeHTTP(rrLeg, reqLeg)
	if rrLeg.Code != http.StatusOK {
		t.Fatalf("legacy v1 cookie should still work, got %d", rrLeg.Code)
	}
}

func TestTemporaryShareLinkIsolation(t *testing.T) {
	// Echo backend returning observed SSO header + path.
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"path":     r.URL.Path,
			"sso_user": r.Header.Get("X-Auth-User"),
			"cookie":   r.Header.Get("Cookie"),
		})
	}))
	defer backend.Close()
	bu, _ := url.Parse(backend.URL)
	bHost, bPortStr, _ := net.SplitHostPort(bu.Host)
	bPort, _ := strconv.Atoi(bPortStr)

	srv, st, secret := newTestServer(t, true)
	ssoHdr := "X-Auth-User"
	if _, err := st.UpdateSettings(domain.SettingsPatch{SSOUserHeader: &ssoHdr}); err != nil {
		t.Fatal(err)
	}
	svcA, err := st.AddService(domain.Service{Name: "Svc A", Host: bHost, Port: bPort, Path: "/svca"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	svcB, err := st.AddService(domain.Service{Name: "Svc B", Host: bHost, Port: bPort, Path: "/svcb"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Reload(); err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()
	ownerCookie := loginSessionCookie(t, srv, secret)

	// Create share link bound strictly to svcA, max_uses=1, allow_ws=false.
	body := `{"service_id":"` + svcA.ID + `","name":"Guest Preview","ttl_minutes":30,"max_uses":1,"allow_ws":false}`
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/shares", strings.NewReader(body))
	reqCreate.Header.Set("Content-Type", "application/json")
	reqCreate.Header.Set("Cookie", ownerCookie)
	reqCreate.Header.Set("Origin", "http://example.com")
	rrCreate := httptest.NewRecorder()
	h.ServeHTTP(rrCreate, reqCreate)
	if rrCreate.Code != http.StatusCreated {
		t.Fatalf("POST /api/shares = %d body=%s", rrCreate.Code, rrCreate.Body.String())
	}
	var created struct {
		Share    domain.ShareLink `json:"share"`
		RawToken string           `json:"raw_token"`
		ShareURL string           `json:"share_url"`
	}
	if err := json.Unmarshal(rrCreate.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.RawToken == "" || !strings.HasSuffix(created.ShareURL, "/s/"+created.RawToken) {
		t.Fatalf("unexpected share response: %+v", created)
	}

	// 1. Guest redeems /s/<raw> -> 302 /p/svca/ + kw_share cookie.
	rrRedeem := httptest.NewRecorder()
	h.ServeHTTP(rrRedeem, httptest.NewRequest(http.MethodGet, "/s/"+created.RawToken, nil))
	if rrRedeem.Code != http.StatusFound || rrRedeem.Header().Get("Location") != "/p/svca/" {
		t.Fatalf("redeem = %d loc=%q", rrRedeem.Code, rrRedeem.Header().Get("Location"))
	}
	guestCookie := cookieHeaderFrom(rrRedeem.Result())
	if !strings.Contains(guestCookie, auth.ShareCookieName+"=") {
		t.Fatalf("missing kw_share cookie: %q", guestCookie)
	}

	// 2. Second redemption past max_uses=1 returns 404.
	rrSecond := httptest.NewRecorder()
	h.ServeHTTP(rrSecond, httptest.NewRequest(http.MethodGet, "/s/"+created.RawToken, nil))
	if rrSecond.Code != http.StatusNotFound {
		t.Fatalf("second redeem past max_uses = %d, want 404", rrSecond.Code)
	}

	// 3. Guest accesses svcA -> 200, NO SSO user injected, kw_share stripped from backend Cookie.
	reqSvcA := httptest.NewRequest(http.MethodGet, "/p/svca/hello", nil)
	reqSvcA.Header.Set("Cookie", guestCookie)
	rrSvcA := httptest.NewRecorder()
	h.ServeHTTP(rrSvcA, reqSvcA)
	if rrSvcA.Code != http.StatusOK {
		t.Fatalf("guest /p/svca/hello = %d body=%s", rrSvcA.Code, rrSvcA.Body.String())
	}
	var echo struct {
		Path    string `json:"path"`
		SSOUser string `json:"sso_user"`
		Cookie  string `json:"cookie"`
	}
	if err := json.Unmarshal(rrSvcA.Body.Bytes(), &echo); err != nil {
		t.Fatal(err)
	}
	if echo.Path != "/hello" || echo.SSOUser != "" || strings.Contains(echo.Cookie, auth.ShareCookieName) {
		t.Fatalf("guest proxy leaked info: %+v", echo)
	}

	// 4. Guest CANNOT access svcB or console /api/*.
	reqSvcB := httptest.NewRequest(http.MethodGet, "/p/"+strings.TrimPrefix(svcB.Path, "/")+"/hello", nil)
	reqSvcB.Header.Set("Cookie", guestCookie)
	rrSvcB := httptest.NewRecorder()
	h.ServeHTTP(rrSvcB, reqSvcB)
	if rrSvcB.Code != http.StatusFound || !strings.HasPrefix(rrSvcB.Header().Get("Location"), "/login") {
		t.Fatalf("guest accessing svcB = %d loc=%q, want redirect to /login", rrSvcB.Code, rrSvcB.Header().Get("Location"))
	}

	reqAPI := httptest.NewRequest(http.MethodGet, "/api/services", nil)
	reqAPI.Header.Set("Cookie", guestCookie)
	rrAPI := httptest.NewRecorder()
	h.ServeHTTP(rrAPI, reqAPI)
	if rrAPI.Code != http.StatusUnauthorized {
		t.Fatalf("guest accessing /api/services = %d, want 401", rrAPI.Code)
	}

	// 5. Owner revokes share -> guest immediately locked out.
	reqRev := httptest.NewRequest(http.MethodDelete, "/api/shares/"+created.Share.ID, nil)
	reqRev.Header.Set("Cookie", ownerCookie)
	reqRev.Header.Set("Origin", "http://example.com")
	rrRev := httptest.NewRecorder()
	h.ServeHTTP(rrRev, reqRev)
	if rrRev.Code != http.StatusOK {
		t.Fatalf("DELETE /api/shares = %d", rrRev.Code)
	}

	reqAfter := httptest.NewRequest(http.MethodGet, "/p/svca/hello", nil)
	reqAfter.Header.Set("Cookie", guestCookie)
	rrAfter := httptest.NewRecorder()
	h.ServeHTTP(rrAfter, reqAfter)
	if rrAfter.Code != http.StatusFound || !strings.HasPrefix(rrAfter.Header().Get("Location"), "/login") {
		t.Fatalf("revoked guest should be redirected to /login, got %d", rrAfter.Code)
	}
}

func TestConnectivityTestAndFaviconProxy(t *testing.T) {
	// Minimal valid 1x1 transparent PNG.
	pngBytes, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=")

	pngBackend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer pngBackend.Close()

	svgBackend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	}))
	defer svgBackend.Close()

	uPNG, _ := url.Parse(pngBackend.URL)
	hPNG, pPNGs, _ := net.SplitHostPort(uPNG.Host)
	pPNG, _ := strconv.Atoi(pPNGs)

	uSVG, _ := url.Parse(svgBackend.URL)
	hSVG, pSVGs, _ := net.SplitHostPort(uSVG.Host)
	pSVG, _ := strconv.Atoi(pSVGs)

	srv, st, secret := newTestServer(t, true)
	svcPNG, _ := st.AddService(domain.Service{Name: "PNG App", Host: hPNG, Port: pPNG, Path: "/png"}, nil)
	svcSVG, _ := st.AddService(domain.Service{Name: "SVG App", Host: hSVG, Port: pSVG, Path: "/svg"}, nil)
	_ = srv.Reload()

	h := srv.Handler()
	cookie := loginSessionCookie(t, srv, secret)

	// Reachable connectivity test.
	bodyOK := `{"scheme":"http","host":"` + hPNG + `","port":` + pPNGs + `}`
	reqOK := httptest.NewRequest(http.MethodPost, "/api/services/test", strings.NewReader(bodyOK))
	reqOK.Header.Set("Content-Type", "application/json")
	reqOK.Header.Set("Cookie", cookie)
	reqOK.Header.Set("Origin", "http://example.com")
	rrOK := httptest.NewRecorder()
	h.ServeHTTP(rrOK, reqOK)
	if rrOK.Code != http.StatusOK {
		t.Fatalf("POST /api/services/test = %d body=%s", rrOK.Code, rrOK.Body.String())
	}
	var resOK domain.ConnectivityResult
	_ = json.Unmarshal(rrOK.Body.Bytes(), &resOK)
	if !resOK.Reachable || resOK.HTTPStatus != 200 {
		t.Fatalf("expected reachable 200, got %+v", resOK)
	}

	// SSRF public IP must be blocked.
	reqSSRF := httptest.NewRequest(http.MethodPost, "/api/services/test", strings.NewReader(`{"scheme":"http","host":"8.8.8.8","port":80}`))
	reqSSRF.Header.Set("Content-Type", "application/json")
	reqSSRF.Header.Set("Cookie", cookie)
	reqSSRF.Header.Set("Origin", "http://example.com")
	rrSSRF := httptest.NewRecorder()
	h.ServeHTTP(rrSSRF, reqSSRF)
	if rrSSRF.Code != http.StatusBadRequest {
		t.Fatalf("SSRF host expected 400, got %d", rrSSRF.Code)
	}

	// Safe PNG favicon proxied with sandbox CSP.
	reqIcon := httptest.NewRequest(http.MethodGet, "/api/services/"+svcPNG.ID+"/icon", nil)
	reqIcon.Header.Set("Cookie", cookie)
	rrIcon := httptest.NewRecorder()
	h.ServeHTTP(rrIcon, reqIcon)
	if rrIcon.Code != http.StatusOK || !strings.HasPrefix(rrIcon.Header().Get("Content-Type"), "image/png") {
		t.Fatalf("PNG favicon = %d ct=%q", rrIcon.Code, rrIcon.Header().Get("Content-Type"))
	}
	if !strings.Contains(rrIcon.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("missing sandbox CSP on favicon: %q", rrIcon.Header().Get("Content-Security-Policy"))
	}

	// Unsafe SVG favicon rejected with 404.
	reqBadIcon := httptest.NewRequest(http.MethodGet, "/api/services/"+svcSVG.ID+"/icon", nil)
	reqBadIcon.Header.Set("Cookie", cookie)
	rrBadIcon := httptest.NewRecorder()
	h.ServeHTTP(rrBadIcon, reqBadIcon)
	if rrBadIcon.Code != http.StatusNotFound {
		t.Fatalf("SVG favicon must be rejected (404), got %d", rrBadIcon.Code)
	}
}

func TestPWASSEAndBackupEndpoints(t *testing.T) {
	srv, st, secret := newTestServer(t, true)
	_, _ = st.AddService(domain.Service{Name: "Docs", Host: "127.0.0.1", Port: 9999, Path: "/docs", Icon: "preset:doc"}, nil)
	_ = srv.Reload()

	h := srv.Handler()
	cookie := loginSessionCookie(t, srv, secret)

	// 1. PWA Manifest, SW, PNG Icons
	rrMan := httptest.NewRecorder()
	h.ServeHTTP(rrMan, httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil))
	if rrMan.Code != http.StatusOK || !strings.Contains(rrMan.Header().Get("Content-Type"), "manifest+json") {
		t.Fatalf("manifest = %d ct=%q", rrMan.Code, rrMan.Header().Get("Content-Type"))
	}
	if !strings.Contains(rrMan.Body.String(), "/_/icon-192.png") {
		t.Fatalf("manifest missing icon-192: %s", rrMan.Body.String())
	}

	rrSW := httptest.NewRecorder()
	h.ServeHTTP(rrSW, httptest.NewRequest(http.MethodGet, "/sw.js", nil))
	if rrSW.Code != http.StatusOK || !strings.Contains(rrSW.Body.String(), "/_/assets/") {
		t.Fatalf("sw.js = %d", rrSW.Code)
	}

	for _, p := range []string{"/_/icon-192.png", "/_/icon-512.png"} {
		rrPng := httptest.NewRecorder()
		h.ServeHTTP(rrPng, httptest.NewRequest(http.MethodGet, p, nil))
		if rrPng.Code != http.StatusOK || !bytes.HasPrefix(rrPng.Body.Bytes(), []byte{0x89, 'P', 'N', 'G'}) {
			t.Fatalf("%s invalid PNG: status=%d len=%d", p, rrPng.Code, rrPng.Body.Len())
		}
	}

	// 2. SSE initial health frame
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	reqSSE := httptest.NewRequest(http.MethodGet, "/api/events", nil).WithContext(ctx)
	reqSSE.Header.Set("Cookie", cookie)
	rrSSE := httptest.NewRecorder()
	h.ServeHTTP(rrSSE, reqSSE)
	if rrSSE.Code != http.StatusOK || !strings.Contains(rrSSE.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("SSE = %d ct=%q", rrSSE.Code, rrSSE.Header().Get("Content-Type"))
	}
	if rrSSE.Header().Get("X-Accel-Buffering") != "no" || !strings.Contains(rrSSE.Body.String(), "event: health\ndata: ") {
		t.Fatalf("unexpected SSE headers/body: hdr=%q body=%q", rrSSE.Header().Get("X-Accel-Buffering"), rrSSE.Body.String())
	}

	// 3. Backup stats, secret-free config JSON, and SQLite VACUUM INTO download.
	reqStats := httptest.NewRequest(http.MethodGet, "/api/backup/stats", nil)
	reqStats.Header.Set("Cookie", cookie)
	rrStats := httptest.NewRecorder()
	h.ServeHTTP(rrStats, reqStats)
	if rrStats.Code != http.StatusOK || !strings.Contains(rrStats.Body.String(), `"services":1`) {
		t.Fatalf("backup stats = %d body=%s", rrStats.Code, rrStats.Body.String())
	}

	reqCfg := httptest.NewRequest(http.MethodGet, "/api/backup/config", nil)
	reqCfg.Header.Set("Cookie", cookie)
	rrCfg := httptest.NewRecorder()
	h.ServeHTTP(rrCfg, reqCfg)
	if rrCfg.Code != http.StatusOK {
		t.Fatalf("backup config = %d", rrCfg.Code)
	}
	cfgBody := rrCfg.Body.String()
	for _, forbidden := range []string{"session_secret", "totp_secret", "password_hash", "sso_hmac_secret"} {
		if strings.Contains(cfgBody, forbidden) {
			t.Fatalf("backup config leaked secret field %q!", forbidden)
		}
	}

	reqDB := httptest.NewRequest(http.MethodGet, "/api/backup/db", nil)
	reqDB.Header.Set("Cookie", cookie)
	rrDB := httptest.NewRecorder()
	h.ServeHTTP(rrDB, reqDB)
	if rrDB.Code != http.StatusOK || !bytes.HasPrefix(rrDB.Body.Bytes(), []byte("SQLite format 3\x00")) {
		t.Fatalf("backup db = %d len=%d", rrDB.Code, rrDB.Body.Len())
	}
}

func TestPasskeyBeginRPIDDomainAndIPGuidance(t *testing.T) {
	srv, st, secret := newTestServer(t, true)
	h := srv.Handler()
	cookie := loginSessionCookie(t, srv, secret)

	// 1. Without PublicOrigin configured, raw IP access returns clear Chinese guidance.
	reqNoPub := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:1314/api/passkeys/begin", nil)
	reqNoPub.Host = "127.0.0.1:1314"
	reqNoPub.Header.Set("Origin", "http://127.0.0.1:1314")
	reqNoPub.Header.Set("Cookie", cookie)
	rrNoPub := httptest.NewRecorder()
	h.ServeHTTP(rrNoPub, reqNoPub)
	if rrNoPub.Code != http.StatusBadRequest || !strings.Contains(rrNoPub.Body.String(), "不支持纯 IP") {
		t.Fatalf("raw IP without PublicOrigin = %d body=%s", rrNoPub.Code, rrNoPub.Body.String())
	}

	// Configure PublicOrigin = https://gateway.example.com (production tunnel domain).
	pub := "https://gateway.example.com"
	if _, err := st.UpdateSettings(domain.SettingsPatch{PublicOrigin: &pub}); err != nil {
		t.Fatal(err)
	}
	_ = srv.Reload()

	// 2. NAT-traversal tunnel (e.g. NodeBabyLink) rewriting Host & Origin to 127.0.0.1:1314
	// MUST preserve PublicOrigin domain RPID = gateway.example.com instead of failing with raw IP!
	reqTunnel := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:1314/api/passkeys/begin", nil)
	reqTunnel.Host = "127.0.0.1:1314"
	reqTunnel.Header.Set("Origin", "http://127.0.0.1:1314")
	reqTunnel.Header.Set("Cookie", cookie)
	rrTunnel := httptest.NewRecorder()
	h.ServeHTTP(rrTunnel, reqTunnel)
	if rrTunnel.Code != http.StatusOK || !strings.Contains(rrTunnel.Body.String(), `"gateway.example.com"`) {
		t.Fatalf("tunnel-rewritten passkey begin = %d body=%s", rrTunnel.Code, rrTunnel.Body.String())
	}

	// 3. Direct domain access (https://gateway.example.com) succeeds with RPID = gateway.example.com.
	reqDom := httptest.NewRequest(http.MethodPost, "https://gateway.example.com/api/passkeys/begin", nil)
	reqDom.Host = "gateway.example.com"
	reqDom.Header.Set("Origin", "https://gateway.example.com")
	reqDom.Header.Set("Cookie", cookie)
	rrDom := httptest.NewRecorder()
	h.ServeHTTP(rrDom, reqDom)
	if rrDom.Code != http.StatusOK || !strings.Contains(rrDom.Body.String(), `"gateway.example.com"`) {
		t.Fatalf("domain passkey begin = %d body=%s", rrDom.Code, rrDom.Body.String())
	}

	// 4. Localhost dev access still uses RPID = localhost cleanly.
	reqLocal := httptest.NewRequest(http.MethodPost, "http://localhost:1314/api/passkeys/begin", nil)
	reqLocal.Host = "localhost:1314"
	reqLocal.Header.Set("Origin", "http://localhost:1314")
	reqLocal.Header.Set("Cookie", cookie)
	rrLocal := httptest.NewRecorder()
	h.ServeHTTP(rrLocal, reqLocal)
	if rrLocal.Code != http.StatusOK || !strings.Contains(rrLocal.Body.String(), `"localhost"`) {
		t.Fatalf("localhost passkey begin = %d body=%s", rrLocal.Code, rrLocal.Body.String())
	}
}

func TestAccessModesAndLANIsolation(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"path":     r.URL.Path,
			"sso_user": r.Header.Get("X-User"),
			"fwd_host": r.Header.Get("X-Forwarded-Host"),
		})
	}))
	defer backend.Close()
	bu, _ := url.Parse(backend.URL)
	bHost, bPortStr, _ := net.SplitHostPort(bu.Host)
	bPort, _ := strconv.Atoi(bPortStr)

	srv, st, secret := newTestServer(t, true)
	pub := "https://gateway.example.com"
	ssoHdr := "X-User"
	if _, err := st.UpdateSettings(domain.SettingsPatch{PublicOrigin: &pub, SSOUserHeader: &ssoHdr}); err != nil {
		t.Fatal(err)
	}
	_, _ = st.AddService(domain.Service{Name: "Priv", Host: bHost, Port: bPort, Path: "/priv", AccessMode: domain.AccessPrivate}, nil)
	_, _ = st.AddService(domain.Service{Name: "LAN", Host: bHost, Port: bPort, Path: "/lan", AccessMode: domain.AccessLAN}, nil)
	_, _ = st.AddService(domain.Service{Name: "LANOnly", Host: bHost, Port: bPort, Path: "/lanonly", AccessMode: domain.AccessLANOnly}, nil)
	_, _ = st.AddService(domain.Service{Name: "Pub", Host: bHost, Port: bPort, Path: "/pub", AccessMode: domain.AccessPublic}, nil)
	_ = srv.Reload()

	h := srv.Handler()
	ownerCookie := loginSessionCookie(t, srv, secret)

	// 1. Direct LAN/NodeBabyLink access to "lan" passes without login, keeping LAN host.
	reqLAN := httptest.NewRequest(http.MethodGet, "http://100.64.0.5:1314/p/lan/ok", nil)
	reqLAN.Host = "100.64.0.5:1314"
	reqLAN.RemoteAddr = "127.0.0.1:45678"
	rrLAN := httptest.NewRecorder()
	h.ServeHTTP(rrLAN, reqLAN)
	if rrLAN.Code != http.StatusOK || !strings.Contains(rrLAN.Body.String(), `"sso_user":""`) || !strings.Contains(rrLAN.Body.String(), `"fwd_host":"100.64.0.5:1314"`) {
		t.Fatalf("direct LAN /p/lan/ok = %d body=%s", rrLAN.Code, rrLAN.Body.String())
	}

	// 2. Public domain request arriving via loopback tunnel (nginx -> NodeBabyLink -> 127.0.0.1)
	//    must NEVER be mistaken for LAN!
	reqPubTunnel := httptest.NewRequest(http.MethodGet, "https://gateway.example.com/p/lan/ok", nil)
	reqPubTunnel.Host = "gateway.example.com"
	reqPubTunnel.RemoteAddr = "127.0.0.1:45678"
	rrPubTunnel := httptest.NewRecorder()
	h.ServeHTTP(rrPubTunnel, reqPubTunnel)
	if rrPubTunnel.Code != http.StatusFound || !strings.HasPrefix(rrPubTunnel.Header().Get("Location"), "/login") {
		t.Fatalf("public tunnel to /p/lan without login = %d loc=%q, want 302 /login", rrPubTunnel.Code, rrPubTunnel.Header().Get("Location"))
	}

	// 3. Authenticated owner via public domain CAN reach "lan" service.
	reqPubAuthed := httptest.NewRequest(http.MethodGet, "https://gateway.example.com/p/lan/ok", nil)
	reqPubAuthed.Host = "gateway.example.com"
	reqPubAuthed.RemoteAddr = "127.0.0.1:45678"
	reqPubAuthed.Header.Set("Cookie", ownerCookie)
	rrPubAuthed := httptest.NewRecorder()
	h.ServeHTTP(rrPubAuthed, reqPubAuthed)
	if rrPubAuthed.Code != http.StatusOK || !strings.Contains(rrPubAuthed.Body.String(), `"sso_user":"geeyu"`) {
		t.Fatalf("authed public /p/lan = %d body=%s", rrPubAuthed.Code, rrPubAuthed.Body.String())
	}

	// 4. "lan_only" allows direct LAN access without login...
	reqLO := httptest.NewRequest(http.MethodGet, "http://10.0.0.15:1314/p/lanonly/ok", nil)
	reqLO.Host = "10.0.0.15:1314"
	reqLO.RemoteAddr = "10.92.35.247:51234"
	rrLO := httptest.NewRecorder()
	h.ServeHTTP(rrLO, reqLO)
	if rrLO.Code != http.StatusOK {
		t.Fatalf("direct LAN /p/lanonly = %d", rrLO.Code)
	}

	// 5. ...but strictly returns 403 via public domain EVEN WHEN authenticated!
	reqLOPub := httptest.NewRequest(http.MethodGet, "https://gateway.example.com/p/lanonly/ok", nil)
	reqLOPub.Host = "gateway.example.com"
	reqLOPub.RemoteAddr = "127.0.0.1:45678"
	reqLOPub.Header.Set("Cookie", ownerCookie)
	rrLOPub := httptest.NewRecorder()
	h.ServeHTTP(rrLOPub, reqLOPub)
	if rrLOPub.Code != http.StatusForbidden {
		t.Fatalf("public /p/lanonly expected 403, got %d", rrLOPub.Code)
	}

	// 6. Public X-Forwarded-For IP also disqualifies direct LAN even on non-domain Host.
	reqLOXFF := httptest.NewRequest(http.MethodGet, "http://100.64.0.5:1314/p/lanonly/ok", nil)
	reqLOXFF.Host = "100.64.0.5:1314"
	reqLOXFF.RemoteAddr = "127.0.0.1:45678"
	reqLOXFF.Header.Set("X-Forwarded-For", "203.0.113.9")
	rrLOXFF := httptest.NewRecorder()
	h.ServeHTTP(rrLOXFF, reqLOXFF)
	if rrLOXFF.Code != http.StatusForbidden {
		t.Fatalf("XFF public IP to /p/lanonly expected 403, got %d", rrLOXFF.Code)
	}

	// 7. "public" allows anonymous HTTP AND Referer sub-assets (Vite/React SPA support).
	reqPub := httptest.NewRequest(http.MethodGet, "https://gateway.example.com/p/pub/index.html", nil)
	reqPub.Host = "gateway.example.com"
	rrPub := httptest.NewRecorder()
	h.ServeHTTP(rrPub, reqPub)
	if rrPub.Code != http.StatusOK {
		t.Fatalf("anonymous /p/pub = %d", rrPub.Code)
	}
	reqPubAsset := httptest.NewRequest(http.MethodGet, "https://gateway.example.com/assets/app.js", nil)
	reqPubAsset.Host = "gateway.example.com"
	reqPubAsset.Header.Set("Referer", "https://gateway.example.com/p/pub/")
	rrPubAsset := httptest.NewRecorder()
	h.ServeHTTP(rrPubAsset, reqPubAsset)
	if rrPubAsset.Code != http.StatusOK || !strings.Contains(rrPubAsset.Body.String(), `"path":"/assets/app.js"`) {
		t.Fatalf("anonymous public SPA asset = %d body=%s", rrPubAsset.Code, rrPubAsset.Body.String())
	}

	// 8. "private" still requires auth even on direct LAN.
	reqPriv := httptest.NewRequest(http.MethodGet, "http://100.64.0.5:1314/p/priv/ok", nil)
	reqPriv.Host = "100.64.0.5:1314"
	reqPriv.RemoteAddr = "127.0.0.1:45678"
	rrPriv := httptest.NewRecorder()
	h.ServeHTTP(rrPriv, reqPriv)
	if rrPriv.Code != http.StatusFound || !strings.HasPrefix(rrPriv.Header().Get("Location"), "/login") {
		t.Fatalf("unauthed direct LAN /p/priv = %d, want 302 /login", rrPriv.Code)
	}
}

func TestSystemPortsEndpoint(t *testing.T) {
	srv, _, secret := newTestServer(t, true)
	h := srv.Handler()

	// Unauthenticated rejected.
	rrNo := httptest.NewRecorder()
	h.ServeHTTP(rrNo, httptest.NewRequest(http.MethodGet, "/api/system/ports", nil))
	if rrNo.Code != http.StatusUnauthorized {
		t.Fatalf("unauthed /api/system/ports = %d, want 401", rrNo.Code)
	}

	cookie := loginSessionCookie(t, srv, secret)
	req := httptest.NewRequest(http.MethodGet, "/api/system/ports", nil)
	req.Header.Set("Cookie", cookie)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/system/ports = %d body=%s", rr.Code, rr.Body.String())
	}
	var resp struct {
		Ports      []domain.ListeningPort `json:"ports"`
		LANOrigins []string               `json:"lan_origins"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode ports json: %v", err)
	}
	for _, p := range resp.Ports {
		if p.Port == 1314 {
			t.Fatal("gateway own port 1314 should be excluded from port scan")
		}
	}
}

func TestAppShellPWAManifestIconsAndFrameRelax(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<h1>Inner Web App OK</h1>"))
	}))
	defer backend.Close()
	bu, _ := url.Parse(backend.URL)
	bHost, bPortStr, _ := net.SplitHostPort(bu.Host)
	bPort, _ := strconv.Atoi(bPortStr)

	srv, st, secret := newTestServer(t, true)
	pub := "https://gateway.example.com"
	_, _ = st.UpdateSettings(domain.SettingsPatch{PublicOrigin: &pub})
	_, _ = st.AddService(domain.Service{Name: "Demo App", Host: bHost, Port: bPort, Path: "/demo", AccessMode: domain.AccessPublic}, nil)
	svcPriv, _ := st.AddService(domain.Service{Name: "Secret Notes", Host: bHost, Port: bPort, Path: "/secret", AccessMode: domain.AccessPrivate}, nil)
	_, _ = st.AddService(domain.Service{Name: "LAN Tool", Host: bHost, Port: bPort, Path: "/lantool", AccessMode: domain.AccessLANOnly}, nil)
	_ = srv.Reload()

	h := srv.Handler()
	ownerCookie := loginSessionCookie(t, srv, secret)

	// 1. Proxied response relaxes DENY / frame-ancestors 'none' to SAMEORIGIN / 'self'.
	rrProxy := httptest.NewRecorder()
	h.ServeHTTP(rrProxy, httptest.NewRequest(http.MethodGet, "https://gateway.example.com/p/demo/", nil))
	if rrProxy.Code != http.StatusOK {
		t.Fatalf("GET /p/demo/ = %d", rrProxy.Code)
	}
	if rrProxy.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Fatalf("X-Frame-Options = %q, want SAMEORIGIN", rrProxy.Header().Get("X-Frame-Options"))
	}
	if !strings.Contains(rrProxy.Header().Get("Content-Security-Policy"), "frame-ancestors 'self'") {
		t.Fatalf("CSP = %q, want frame-ancestors 'self'", rrProxy.Header().Get("Content-Security-Policy"))
	}

	// 2. Public App Shell, manifest, and generated PNG icons work anonymously (without owner console links).
	rrApp := httptest.NewRecorder()
	h.ServeHTTP(rrApp, httptest.NewRequest(http.MethodGet, "https://gateway.example.com/app/demo", nil))
	if rrApp.Code != http.StatusOK || !strings.Contains(rrApp.Body.String(), `src="/p/demo/"`) || strings.Contains(rrApp.Body.String(), "快捷切换其他应用") {
		t.Fatalf("public /app/demo unexpected: status=%d", rrApp.Code)
	}
	rrMan := httptest.NewRecorder()
	h.ServeHTTP(rrMan, httptest.NewRequest(http.MethodGet, "https://gateway.example.com/app/demo/manifest.webmanifest", nil))
	if rrMan.Code != http.StatusOK || !strings.Contains(rrMan.Body.String(), `"start_url":"/app/demo"`) || !strings.Contains(rrMan.Body.String(), `"Demo App"`) {
		t.Fatalf("public /app/demo/manifest = %d body=%s", rrMan.Code, rrMan.Body.String())
	}
	for _, iconURL := range []string{"/app/demo/icon-192.png", "/app/demo/icon-512.png"} {
		rrIc := httptest.NewRecorder()
		h.ServeHTTP(rrIc, httptest.NewRequest(http.MethodGet, "https://gateway.example.com"+iconURL, nil))
		if rrIc.Code != http.StatusOK || !bytes.HasPrefix(rrIc.Body.Bytes(), []byte{0x89, 'P', 'N', 'G'}) {
			t.Fatalf("%s invalid PNG: status=%d len=%d", iconURL, rrIc.Code, rrIc.Body.Len())
		}
	}

	// 3. Private /app/secret redirects anonymous visitors to /login?next=%2Fapp%2Fsecret and does not leak name in manifest.
	rrPriv := httptest.NewRecorder()
	h.ServeHTTP(rrPriv, httptest.NewRequest(http.MethodGet, "https://gateway.example.com/app/secret", nil))
	if rrPriv.Code != http.StatusFound || rrPriv.Header().Get("Location") != "/login?next=%2Fapp%2Fsecret" {
		t.Fatalf("anonymous /app/secret = %d loc=%q", rrPriv.Code, rrPriv.Header().Get("Location"))
	}
	rrPrivMan := httptest.NewRecorder()
	h.ServeHTTP(rrPrivMan, httptest.NewRequest(http.MethodGet, "https://gateway.example.com/app/secret/manifest.webmanifest", nil))
	if strings.Contains(rrPrivMan.Body.String(), "Secret Notes") {
		t.Fatalf("unauthenticated private manifest leaked service name: %s", rrPrivMan.Body.String())
	}

	// 4. Authenticated owner sees app switcher on /app/secret.
	reqOwner := httptest.NewRequest(http.MethodGet, "https://gateway.example.com/app/secret", nil)
	reqOwner.Header.Set("Cookie", ownerCookie)
	rrOwner := httptest.NewRecorder()
	h.ServeHTTP(rrOwner, reqOwner)
	if rrOwner.Code != http.StatusOK || !strings.Contains(rrOwner.Body.String(), "快捷切换其他应用") {
		t.Fatalf("owner /app/secret = %d", rrOwner.Code)
	}

	// 5. Guest share ?app=1 redirects to /app/secret and grants guest-only App Shell.
	_, rawShare, err := st.CreateShareLink(svcPriv.ID, "Phone App", true, 5, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	rrRedeem := httptest.NewRecorder()
	h.ServeHTTP(rrRedeem, httptest.NewRequest(http.MethodGet, "https://gateway.example.com/s/"+rawShare+"?app=1", nil))
	if rrRedeem.Code != http.StatusFound || rrRedeem.Header().Get("Location") != "/app/secret" {
		t.Fatalf("share ?app=1 redeem = %d loc=%q", rrRedeem.Code, rrRedeem.Header().Get("Location"))
	}
	guestCookie := cookieHeaderFrom(rrRedeem.Result())
	reqGuestApp := httptest.NewRequest(http.MethodGet, "https://gateway.example.com/app/secret", nil)
	reqGuestApp.Header.Set("Cookie", guestCookie)
	rrGuestApp := httptest.NewRecorder()
	h.ServeHTTP(rrGuestApp, reqGuestApp)
	if rrGuestApp.Code != http.StatusOK || strings.Contains(rrGuestApp.Body.String(), "快捷切换其他应用") {
		t.Fatalf("guest /app/secret = %d", rrGuestApp.Code)
	}

	// 6. lan_only /app/lantool strictly blocked (403) via public domain.
	reqLO := httptest.NewRequest(http.MethodGet, "https://gateway.example.com/app/lantool", nil)
	reqLO.Host = "gateway.example.com"
	reqLO.RemoteAddr = "127.0.0.1:45678"
	reqLO.Header.Set("Cookie", ownerCookie)
	rrLO := httptest.NewRecorder()
	h.ServeHTTP(rrLO, reqLO)
	if rrLO.Code != http.StatusForbidden {
		t.Fatalf("public /app/lantool = %d, want 403", rrLO.Code)
	}
}

func TestWebPushConfigSubscribeNotifyAndSecurity(t *testing.T) {
	srv, st, secret := newTestServer(t, true)
	h := srv.Handler()
	cookie := loginSessionCookie(t, srv, secret)

	// 1. Service Worker exposes push & notificationclick handlers + App Badge.
	rrSW := httptest.NewRecorder()
	h.ServeHTTP(rrSW, httptest.NewRequest(http.MethodGet, "/sw.js", nil))
	swBody := rrSW.Body.String()
	if rrSW.Code != http.StatusOK ||
		!strings.Contains(swBody, "addEventListener('push'") ||
		!strings.Contains(swBody, "addEventListener('notificationclick'") ||
		!strings.Contains(swBody, "setAppBadge") {
		t.Fatalf("/sw.js missing push/notificationclick/badge handlers: status=%d", rrSW.Code)
	}

	// 2. GET /api/push/config returns auto-generated VAPID public key and NEVER leaks private key.
	storedSettings, err := st.GetSettings()
	if err != nil || storedSettings.VAPIDPublicKey == "" || storedSettings.VAPIDPrivateKey == "" {
		t.Fatalf("missing auto-generated VAPID keys: %+v err=%v", storedSettings, err)
	}
	reqCfg := httptest.NewRequest(http.MethodGet, "/api/push/config", nil)
	reqCfg.Header.Set("Cookie", cookie)
	rrCfg := httptest.NewRecorder()
	h.ServeHTTP(rrCfg, reqCfg)
	if rrCfg.Code != http.StatusOK {
		t.Fatalf("GET /api/push/config = %d body=%s", rrCfg.Code, rrCfg.Body.String())
	}
	if strings.Contains(rrCfg.Body.String(), storedSettings.VAPIDPrivateKey) {
		t.Fatal("VAPID private key leaked in /api/push/config!")
	}
	var cfgResp struct {
		VAPIDPublicKey string                    `json:"vapid_public_key"`
		Subscriptions  []domain.PushSubscription `json:"subscriptions"`
		HealthAlerts   bool                      `json:"health_alerts"`
		LoginAlerts    bool                      `json:"login_alerts"`
	}
	if err := json.Unmarshal(rrCfg.Body.Bytes(), &cfgResp); err != nil {
		t.Fatal(err)
	}
	if cfgResp.VAPIDPublicKey != storedSettings.VAPIDPublicKey || !cfgResp.HealthAlerts || !cfgResp.LoginAlerts {
		t.Fatalf("unexpected push config: %+v", cfgResp)
	}

	// Verify /api/backup/config and /api/settings NEVER leak VAPID private key either.
	for _, ep := range []string{"/api/settings", "/api/backup/config"} {
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		req.Header.Set("Cookie", cookie)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK || strings.Contains(rr.Body.String(), storedSettings.VAPIDPrivateKey) {
			t.Fatalf("%s leaked VAPID private key or failed: status=%d", ep, rr.Code)
		}
	}

	// 3. POST /api/push/subscribe rejects non-HTTPS endpoint, accepts HTTPS endpoint, and DELETE removes it.
	reqBad := httptest.NewRequest(http.MethodPost, "/api/push/subscribe", strings.NewReader(`{"endpoint":"http://insecure.local/push","keys":{"p256dh":"abc","auth":"xyz"}}`))
	reqBad.Header.Set("Content-Type", "application/json")
	reqBad.Header.Set("Cookie", cookie)
	reqBad.Header.Set("Origin", "http://example.com")
	rrBad := httptest.NewRecorder()
	h.ServeHTTP(rrBad, reqBad)
	if rrBad.Code != http.StatusBadRequest {
		t.Fatalf("insecure push endpoint expected 400, got %d", rrBad.Code)
	}

	reqSub := httptest.NewRequest(http.MethodPost, "/api/push/subscribe", strings.NewReader(`{"endpoint":"https://web.push.apple.com/test-device","keys":{"p256dh":"BTestKey","auth":"AuthKey"}}`))
	reqSub.Header.Set("Content-Type", "application/json")
	reqSub.Header.Set("Cookie", cookie)
	reqSub.Header.Set("Origin", "http://example.com")
	reqSub.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Safari/604.1")
	rrSub := httptest.NewRecorder()
	h.ServeHTTP(rrSub, reqSub)
	if rrSub.Code != http.StatusCreated {
		t.Fatalf("POST /api/push/subscribe = %d body=%s", rrSub.Code, rrSub.Body.String())
	}
	var subResp struct {
		Subscription domain.PushSubscription `json:"subscription"`
	}
	if err := json.Unmarshal(rrSub.Body.Bytes(), &subResp); err != nil || subResp.Subscription.ID == "" {
		t.Fatalf("parse subscribe response: %+v err=%v", subResp, err)
	}
	if strings.Contains(rrSub.Body.String(), "BTestKey") || strings.Contains(rrSub.Body.String(), "AuthKey") {
		t.Fatalf("subscription crypto keys leaked in JSON response: %s", rrSub.Body.String())
	}

	reqDel := httptest.NewRequest(http.MethodDelete, "/api/push/subscriptions/"+subResp.Subscription.ID, nil)
	reqDel.Header.Set("Cookie", cookie)
	reqDel.Header.Set("Origin", "http://example.com")
	rrDel := httptest.NewRecorder()
	h.ServeHTTP(rrDel, reqDel)
	if rrDel.Code != http.StatusOK {
		t.Fatalf("DELETE /api/push/subscriptions = %d body=%s", rrDel.Code, rrDel.Body.String())
	}

	// 4. POST /api/push/notify rejects anonymous callers (401) and accepts valid Bearer Access Token (200).
	rrAnon := httptest.NewRecorder()
	h.ServeHTTP(rrAnon, httptest.NewRequest(http.MethodPost, "/api/push/notify", strings.NewReader(`{"title":"hi","body":"world"}`)))
	if rrAnon.Code != http.StatusUnauthorized && rrAnon.Code != http.StatusForbidden {
		t.Fatalf("anonymous /api/push/notify expected 401/403, got %d", rrAnon.Code)
	}

	_, rawTok, err := st.CreateToken("Notify CLI", "", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	reqTok := httptest.NewRequest(http.MethodPost, "/api/push/notify", strings.NewReader(`{"title":"Build Done","body":"All green","url":"/"}`))
	reqTok.Header.Set("Content-Type", "application/json")
	reqTok.Header.Set("Authorization", "Bearer "+rawTok)
	rrTok := httptest.NewRecorder()
	h.ServeHTTP(rrTok, reqTok)
	if rrTok.Code != http.StatusOK {
		t.Fatalf("Bearer /api/push/notify = %d body=%s", rrTok.Code, rrTok.Body.String())
	}

	// 5. Updating push_health_alerts / push_login_alerts via PUT /api/settings works.
	reqPatch := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(`{"push_health_alerts":false,"push_login_alerts":true}`))
	reqPatch.Header.Set("Content-Type", "application/json")
	reqPatch.Header.Set("Cookie", cookie)
	reqPatch.Header.Set("Origin", "http://example.com")
	rrPatch := httptest.NewRecorder()
	h.ServeHTTP(rrPatch, reqPatch)
	if rrPatch.Code != http.StatusOK {
		t.Fatalf("PUT /api/settings push alerts = %d body=%s", rrPatch.Code, rrPatch.Body.String())
	}
	updatedSt, _ := st.GetSettings()
	if updatedSt.PushHealthAlerts != false || updatedSt.PushLoginAlerts != true {
		t.Fatalf("expected push_health_alerts=false login=true, got %+v", updatedSt)
	}
}

func TestPageScopedShareLinkDirectLandingAndIsolation(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"path":        r.URL.Path,
			"query":       r.URL.RawQuery,
			"share_scope": r.Header.Get("X-Keyway-Share-Scope"),
			"sso_user":    r.Header.Get("X-Auth-User"),
		})
	}))
	defer backend.Close()
	bu, _ := url.Parse(backend.URL)
	bHost, bPortStr, _ := net.SplitHostPort(bu.Host)
	bPort, _ := strconv.Atoi(bPortStr)

	srv, st, secret := newTestServer(t, true)
	pub := "https://gateway.example.com"
	ssoHdr := "X-Auth-User"
	_, _ = st.UpdateSettings(domain.SettingsPatch{PublicOrigin: &pub, SSOUserHeader: &ssoHdr})
	svc, err := st.AddService(domain.Service{
		Name:       "Report Hub",
		Host:       bHost,
		Port:       bPort,
		Path:       "/reports",
		AccessMode: domain.AccessLAN,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = srv.Reload()
	h := srv.Handler()
	ownerCookie := loginSessionCookie(t, srv, secret)

	// 1. Directory-scoped share: target_path="/20261217-lecture-studio/"
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/shares", strings.NewReader(
		`{"service_id":"`+svc.ID+`","name":"讲题报告","target_path":"/p/reports/20261217-lecture-studio/","ttl_minutes":60}`,
	))
	reqCreate.Header.Set("Content-Type", "application/json")
	reqCreate.Header.Set("Cookie", ownerCookie)
	reqCreate.Header.Set("Origin", "http://example.com")
	rrCreate := httptest.NewRecorder()
	h.ServeHTTP(rrCreate, reqCreate)
	if rrCreate.Code != http.StatusCreated {
		t.Fatalf("POST /api/shares = %d body=%s", rrCreate.Code, rrCreate.Body.String())
	}
	var dirShare struct {
		Share    domain.ShareLink `json:"share"`
		RawToken string           `json:"raw_token"`
	}
	_ = json.Unmarshal(rrCreate.Body.Bytes(), &dirShare)
	if dirShare.Share.TargetPath != "/20261217-lecture-studio/" {
		t.Fatalf("expected normalized target_path /20261217-lecture-studio/, got %q", dirShare.Share.TargetPath)
	}

	// Redeem redirects directly to the report directory (even if ?app=1 is passed!)
	rrRedeem := httptest.NewRecorder()
	h.ServeHTTP(rrRedeem, httptest.NewRequest(http.MethodGet, "https://gateway.example.com/s/"+dirShare.RawToken+"?app=1", nil))
	if rrRedeem.Code != http.StatusFound || rrRedeem.Header().Get("Location") != "/p/reports/20261217-lecture-studio/" {
		t.Fatalf("dir share redeem = %d loc=%q", rrRedeem.Code, rrRedeem.Header().Get("Location"))
	}
	dirGuestCookie := cookieHeaderFrom(rrRedeem.Result())

	// Allowed: report root, nested design HTML, compare endpoint; injects X-Keyway-Share-Scope: page, strips spoofed header on owner requests.
	for _, allowedPath := range []string{
		"/p/reports/20261217-lecture-studio/",
		"/p/reports/20261217-lecture-studio/design/home.html",
		"/p/reports/20261217-lecture-studio/compare?b=20261217",
		"/p/reports/favicon.ico",
	} {
		req := httptest.NewRequest(http.MethodGet, "https://gateway.example.com"+allowedPath, nil)
		req.Host = "gateway.example.com"
		req.Header.Set("Cookie", dirGuestCookie)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("guest allowed path %s = %d body=%s", allowedPath, rr.Code, rr.Body.String())
		}
		if !strings.Contains(rr.Body.String(), `"share_scope":"page"`) || !strings.Contains(rr.Body.String(), `"sso_user":""`) {
			t.Fatalf("guest allowed path %s unexpected body: %s", allowedPath, rr.Body.String())
		}
	}

	// Denied (403): root index, sibling report, /api/items
	for _, deniedPath := range []string{
		"/p/reports/",
		"/p/reports/index.html",
		"/p/reports/api/items",
		"/p/reports/20261217-other/",
		"/p/reports/20261217-lecture-studio-evil/",
	} {
		req := httptest.NewRequest(http.MethodGet, "https://gateway.example.com"+deniedPath, nil)
		req.Host = "gateway.example.com"
		req.Header.Set("Cookie", dirGuestCookie)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("guest denied path %s = %d, want 403", deniedPath, rr.Code)
		}
	}

	// Page-scoped cookie must NOT grant /app/reports shell access either.
	reqApp := httptest.NewRequest(http.MethodGet, "https://gateway.example.com/app/reports", nil)
	reqApp.Host = "gateway.example.com"
	reqApp.Header.Set("Cookie", dirGuestCookie)
	rrApp := httptest.NewRecorder()
	h.ServeHTTP(rrApp, reqApp)
	if rrApp.Code != http.StatusFound || !strings.HasPrefix(rrApp.Header().Get("Location"), "/login") {
		t.Fatalf("page-scoped guest /app/reports = %d loc=%q, want 302 /login", rrApp.Code, rrApp.Header().Get("Location"))
	}

	// Owner spoofing X-Keyway-Share-Scope gets stripped cleanly.
	reqOwner := httptest.NewRequest(http.MethodGet, "https://gateway.example.com/p/reports/20261217-lecture-studio/", nil)
	reqOwner.Host = "gateway.example.com"
	reqOwner.Header.Set("Cookie", ownerCookie)
	reqOwner.Header.Set("X-Keyway-Share-Scope", "page")
	rrOwner := httptest.NewRecorder()
	h.ServeHTTP(rrOwner, reqOwner)
	if rrOwner.Code != http.StatusOK || !strings.Contains(rrOwner.Body.String(), `"share_scope":""`) {
		t.Fatalf("owner spoofed share scope not stripped: %d %s", rrOwner.Code, rrOwner.Body.String())
	}

	// 2. Single Unicode HTML file share: target_path="/20261221-编排实录.html"
	reqFile := httptest.NewRequest(http.MethodPost, "/api/shares", strings.NewReader(
		`{"service_id":"`+svc.ID+`","name":"编排实录","target_path":"/20261221-编排实录.html","ttl_minutes":60}`,
	))
	reqFile.Header.Set("Content-Type", "application/json")
	reqFile.Header.Set("Cookie", ownerCookie)
	reqFile.Header.Set("Origin", "http://example.com")
	rrFile := httptest.NewRecorder()
	h.ServeHTTP(rrFile, reqFile)
	if rrFile.Code != http.StatusCreated {
		t.Fatalf("POST /api/shares (file) = %d body=%s", rrFile.Code, rrFile.Body.String())
	}
	var fileShare struct {
		RawToken string `json:"raw_token"`
	}
	_ = json.Unmarshal(rrFile.Body.Bytes(), &fileShare)

	rrFileRedeem := httptest.NewRecorder()
	h.ServeHTTP(rrFileRedeem, httptest.NewRequest(http.MethodGet, "https://gateway.example.com/s/"+fileShare.RawToken, nil))
	wantLoc := "/p/reports/20261221-%E7%BC%96%E6%8E%92%E5%AE%9E%E5%BD%95.html"
	if rrFileRedeem.Code != http.StatusFound || rrFileRedeem.Header().Get("Location") != wantLoc {
		t.Fatalf("file share redeem = %d loc=%q, want %q", rrFileRedeem.Code, rrFileRedeem.Header().Get("Location"), wantLoc)
	}
	fileGuestCookie := cookieHeaderFrom(rrFileRedeem.Result())

	// Allowed: exact escaped path & /assets/*
	for _, p := range []string{wantLoc, "/p/reports/assets/chart.png"} {
		req := httptest.NewRequest(http.MethodGet, "https://gateway.example.com"+p, nil)
		req.Host = "gateway.example.com"
		req.Header.Set("Cookie", fileGuestCookie)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("file guest allowed %s = %d", p, rr.Code)
		}
	}
	// Denied: index & sibling HTML
	for _, p := range []string{"/p/reports/", "/p/reports/other.html"} {
		req := httptest.NewRequest(http.MethodGet, "https://gateway.example.com"+p, nil)
		req.Host = "gateway.example.com"
		req.Header.Set("Cookie", fileGuestCookie)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("file guest denied %s = %d, want 403", p, rr.Code)
		}
	}
}
