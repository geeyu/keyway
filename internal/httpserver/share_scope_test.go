package httpserver

import (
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

func TestShareScopeDeniedHTMLAndLANBypass(t *testing.T) {
	srv, st, _ := newTestServer(t, true)
	h := srv.Handler()

	// Create two backend-less-ok dummy upstream servers (one lan, one public).
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK:" + r.URL.Path))
	}))
	defer upstream.Close()
	host, port := splitHostPort(t, upstream.URL)

	lanSvc, err := st.AddService(domain.Service{
		Name:       "Reports",
		Host:       host,
		Port:       port,
		Path:       "/reports",
		AccessMode: domain.AccessLAN,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	pubSvc, err := st.AddService(domain.Service{
		Name:       "Public Demo",
		Host:       host,
		Port:       port,
		Path:       "/pub",
		AccessMode: domain.AccessPublic,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = srv.Reload()

	// Mint a single-page share on lanSvc scoped ONLY to /report-a/
	_, rawLan, err := st.CreateShareLinkWithPath(lanSvc.ID, "Report A", "/report-a/", false, 0, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	rrRedeem := httptest.NewRecorder()
	h.ServeHTTP(rrRedeem, httptest.NewRequest(http.MethodGet, "/s/"+rawLan, nil))
	if rrRedeem.Code != http.StatusFound || rrRedeem.Header().Get("Location") != "/p/reports/report-a/" {
		t.Fatalf("redeem = %d loc=%q", rrRedeem.Code, rrRedeem.Header().Get("Location"))
	}
	staleCookie := cookieHeaderFrom(rrRedeem.Result())
	if !strings.Contains(staleCookie, auth.ShareCookieName+"=") {
		t.Fatalf("missing kw_share cookie: %q", staleCookie)
	}

	// 1. Public browser (X-Forwarded-For external + Accept: text/html) visiting unauthorized sibling /report-b/
	//    MUST still get 403, rendered as clean HTML with owner login link (NOT text/plain download!).
	reqHTML := httptest.NewRequest(http.MethodGet, "/p/reports/report-b/", nil)
	reqHTML.RemoteAddr = "203.0.113.10:12345"
	reqHTML.Header.Set("Cookie", staleCookie)
	reqHTML.Header.Set("Accept", "text/html,application/xhtml+xml")
	rrHTML := httptest.NewRecorder()
	h.ServeHTTP(rrHTML, reqHTML)
	if rrHTML.Code != http.StatusForbidden {
		t.Fatalf("public HTML out-of-scope = %d, want 403", rrHTML.Code)
	}
	if ct := rrHTML.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("expected text/html 403 page for browser, got Content-Type=%q", ct)
	}
	if !strings.Contains(rrHTML.Body.String(), "/login?next=") {
		t.Fatalf("expected owner login recovery link in HTML 403 page")
	}

	// 2. Public non-HTML client (curl/API) visiting /report-b/ still gets 403 plain text.
	reqPlain := httptest.NewRequest(http.MethodGet, "/p/reports/report-b/", nil)
	reqPlain.RemoteAddr = "203.0.113.10:12345"
	reqPlain.Header.Set("Cookie", staleCookie)
	rrPlain := httptest.NewRecorder()
	h.ServeHTTP(rrPlain, reqPlain)
	if rrPlain.Code != http.StatusForbidden {
		t.Fatalf("public plain out-of-scope = %d, want 403", rrPlain.Code)
	}
	if ct := rrPlain.Header().Get("Content-Type"); !strings.Contains(ct, "text/plain") {
		t.Fatalf("expected text/plain for non-HTML client, got %q", ct)
	}

	// 3. Direct LAN request (127.0.0.1 / 192.168.x) carrying the stale kw_share cookie
	//    MUST succeed on AccessLAN service instead of being blocked by leftover single-page cookie!
	reqLAN := httptest.NewRequest(http.MethodGet, "/p/reports/report-b/", nil)
	reqLAN.RemoteAddr = "192.168.1.20:54321"
	reqLAN.Header.Set("Cookie", staleCookie)
	rrLAN := httptest.NewRecorder()
	h.ServeHTTP(rrLAN, reqLAN)
	if rrLAN.Code != http.StatusOK || rrLAN.Body.String() != "OK:/report-b/" {
		t.Fatalf("direct LAN with stale share cookie = %d body=%q, want 200 OK:/report-b/", rrLAN.Code, rrLAN.Body.String())
	}

	// 4. Stale single-page share cookie on a PUBLIC service MUST NOT block sibling paths on that public service.
	_, rawPub, err := st.CreateShareLinkWithPath(pubSvc.ID, "Pub A", "/a/", false, 0, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	rrPubRedeem := httptest.NewRecorder()
	h.ServeHTTP(rrPubRedeem, httptest.NewRequest(http.MethodGet, "/s/"+rawPub, nil))
	pubCookie := cookieHeaderFrom(rrPubRedeem.Result())

	reqPub := httptest.NewRequest(http.MethodGet, "/p/pub/b/", nil)
	reqPub.RemoteAddr = "203.0.113.10:12345"
	reqPub.Header.Set("Cookie", pubCookie)
	rrPub := httptest.NewRecorder()
	h.ServeHTTP(rrPub, reqPub)
	if rrPub.Code != http.StatusOK || rrPub.Body.String() != "OK:/b/" {
		t.Fatalf("public service with stale share cookie = %d body=%q, want 200 OK:/b/", rrPub.Code, rrPub.Body.String())
	}
}
