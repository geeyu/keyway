package proxy

import (
	"bufio"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/stats"
)

// SSOSignaturePrefix domain-separates the lightweight SSO HMAC payload.
const SSOSignaturePrefix = "keyway-sso:v1:"

var strippedIdentityHeaders = []string{
	"X-Authenticated-User",
	"X-Forwarded-User",
	"X-Auth-Request-User",
	"Remote-User",
	"Remote_User",
}

// ForwardContext carries per-request metadata for upstream proxying.
type ForwardContext struct {
	Prefix      string // e.g. "/p/jupyter" (empty for direct root_paths)
	Base        string // <base href> directory; empty disables <base> injection
	ClientIP    string
	Proto       string // "http" or "https"
	Host        string // gateway public host
	Username    string // authenticated owner username (empty on anonymous no_auth)
	SSOHeader   string
	SSOHMAC     string
	DropOrigin  bool   // true for anonymous no_auth/root_paths requests
	ShareScope  string // "" (not a share) | "service" | "page"
	IsWebSocket bool
}

// Engine executes reverse-proxy forwarding with shared transports, safe dialing,
// pooled copy buffers, shared per-service bandwidth throttling, and runtime metrics.
type Engine struct {
	dialer            *SafeDialer
	transport         *http.Transport
	insecureTransport *http.Transport
	bufPool           *byteBufferPool
	bwPool            *BandwidthPool
	stats             *stats.Collector
}

type byteBufferPool struct {
	pool sync.Pool
}

func newByteBufferPool() *byteBufferPool {
	return &byteBufferPool{
		pool: sync.Pool{
			New: func() any {
				b := make([]byte, 32*1024)
				return &b
			},
		},
	}
}

func (p *byteBufferPool) Get() []byte {
	return *p.pool.Get().(*[]byte)
}

func (p *byteBufferPool) Put(b []byte) {
	if cap(b) < 32*1024 {
		return
	}
	b = b[:32*1024]
	p.pool.Put(&b)
}

// NewEngine builds a proxy Engine bound to dialer and stats collector.
func NewEngine(dialer *SafeDialer, collector *stats.Collector) *Engine {
	baseTransport := func(skipVerify bool) *http.Transport {
		t := &http.Transport{
			DialContext:           dialer.DialContext,
			ResponseHeaderTimeout: 30 * time.Second,
			IdleConnTimeout:       90 * time.Second,
			MaxIdleConns:          128,
			MaxIdleConnsPerHost:   16,
		}
		if skipVerify {
			t.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // explicit per-service opt-in for local self-signed backends
		}
		return t
	}
	return &Engine{
		dialer:            dialer,
		transport:         baseTransport(false),
		insecureTransport: baseTransport(true),
		bufPool:           newByteBufferPool(),
		bwPool:            NewBandwidthPool(),
		stats:             collector,
	}
}

// Dialer returns the underlying SafeDialer (shared with health prober and write-time checks).
func (e *Engine) Dialer() *SafeDialer { return e.dialer }

// PruneServices cleans up stale per-service bandwidth buckets and stats entries.
func (e *Engine) PruneServices(activeIDs map[string]bool) {
	e.bwPool.Prune(activeIDs)
	e.stats.PruneServices(activeIDs)
}

// Close closes idle backend connections cleanly on shutdown.
func (e *Engine) Close() {
	e.transport.CloseIdleConnections()
	e.insecureTransport.CloseIdleConnections()
}

// Forward proxies request r to svc with all rewriting, cookie/token stripping, SSO,
// throttling, and metrics applied.
func (e *Engine) Forward(w http.ResponseWriter, r *http.Request, svc *domain.Service, fc ForwardContext) {
	statID, statName, statPath := svc.ID, svc.Name, svc.Path
	if fc.ShareScope != "" && strings.HasPrefix(svc.ID, domain.ShareIDPrefix) {
		// Group decoupled ad-hoc share traffic into a single bounded bucket so ephemeral
		// share IDs never leak into per-service stats or get dropped on service reload.
		statID, statName, statPath = "__shares__", "对外分享流量", domain.SharePrefix+"/"
	}
	sc := e.stats.ServiceFor(statID, statName, statPath)
	cw := &countingResponseWriter{ResponseWriter: w}
	var bytesIn atomic.Int64
	failed := false
	done := e.stats.Begin(sc, fc.IsWebSocket)
	defer func() {
		in := bytesIn.Load()
		if in == 0 && r.ContentLength > 0 {
			in = r.ContentLength
		}
		done(in, cw.written.Load(), failed)
	}()

	scheme := svc.Scheme
	if scheme == "" {
		scheme = "http"
	}
	target := &url.URL{
		Scheme: scheme,
		Host:   net.JoinHostPort(svc.Host, strconv.Itoa(svc.Port)),
	}

	needsHTMLRewrite := fc.Base != "" || fc.Proto == "http"

	rp := &httputil.ReverseProxy{
		Transport:     e.pickTransport(svc),
		BufferPool:    e.bufPool,
		FlushInterval: -1, // immediate flush for SSE / LLM streams
		ErrorLog:      log.New(io.Discard, "", 0),
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			if svc.PreserveHost {
				pr.Out.Host = pr.In.Host
			} else {
				pr.Out.Host = target.Host
			}

			if svc.BackendPath != "" {
				pr.Out.URL.Path = joinBackendPath(svc.BackendPath, pr.Out.URL.Path)
			}
			pr.Out.URL.RawPath = ""

			// Strip Accept-Encoding only when HTML injection might actually happen,
			// the path is not clearly a static asset, and the client accepts HTML
			// (preserving upstream gzip/br compression for JSON/API fetch requests).
			if needsHTMLRewrite && !isLikelyNonHTML(pr.Out.URL.Path) && acceptsHTML(pr.In.Header.Get("Accept")) {
				pr.Out.Header.Del("Accept-Encoding")
			}

			// Strip ALL gateway cookies (session, 2FA pending/setup, share unlock/visit, route cookies).
			if cookie := pr.In.Header.Get("Cookie"); cookie != "" {
				cleaned := auth.StripGatewayCookies(cookie)
				if cleaned == "" {
					pr.Out.Header.Del("Cookie")
				} else {
					pr.Out.Header.Set("Cookie", cleaned)
				}
			}

			// Strip Keyway gateway access tokens (Authorization: Bearer kw_* and ?token=kw_*)
			// so global/scoped gateway credentials NEVER leak into upstream app logs or Referers.
			stripGatewayTokens(pr.Out)

			// Never forward client-spoofed XFF; emit verified client IP and gateway origin.
			pr.Out.Header.Set("X-Forwarded-For", fc.ClientIP)
			pr.Out.Header.Set("X-Forwarded-Proto", fc.Proto)
			pr.Out.Header.Set("X-Forwarded-Host", fc.Host)
			if fc.Prefix != "" {
				pr.Out.Header.Set("X-Forwarded-Prefix", fc.Prefix)
			} else {
				pr.Out.Header.Del("X-Forwarded-Prefix")
			}

			applySSOHeaders(pr.Out.Header, fc.SSOHeader, fc.SSOHMAC, fc.Username)

			// Never trust client-supplied share-scope headers; only set when verified by gateway.
			pr.Out.Header.Del("X-Keyway-Share-Scope")
			if fc.ShareScope != "" {
				pr.Out.Header.Set("X-Keyway-Share-Scope", fc.ShareScope)
			}

			// Origin handling:
			// - DropOrigin (anonymous no_auth/root_paths): strip Origin.
			// - PreserveHost: keep client Origin as-is so it still matches preserved Host.
			// - Otherwise: rewrite same-origin gateway Origin to backend authority so
			//   local-first apps (Jupyter, dsh) pass Host/Origin checks.
			if fc.DropOrigin {
				pr.Out.Header.Del("Origin")
			} else if !svc.PreserveHost {
				if origin := pr.In.Header.Get("Origin"); origin != "" && originAuthorityMatches(origin, fc.Host) {
					pr.Out.Header.Set("Origin", target.Scheme+"://"+target.Host)
				}
			}

			if pr.Out.Body != nil && pr.Out.Body != http.NoBody {
				body := pr.Out.Body
				if svc.BWLimit > 0 {
					body = e.bwPool.WrapUpload(pr.Out.Context(), svc.ID, svc.BWLimit, body)
				}
				pr.Out.Body = &countingReadCloser{rc: body, counter: &bytesIn}
			}
		},
		ModifyResponse: func(resp *http.Response) (retErr error) {
			if resp.StatusCode == http.StatusSwitchingProtocols {
				return nil
			}
			if svc.BWLimit > 0 && resp.Body != nil {
				defer func() {
					if retErr == nil && resp.Body != nil && resp.Request != nil {
						resp.Body = e.bwPool.WrapDownload(resp.Request.Context(), svc.ID, svc.BWLimit, resp.Body)
					}
				}()
			}
			if resp.Request != nil && resp.Request.Method == http.MethodHead {
				return nil
			}

			if loc := resp.Header.Get("Location"); loc != "" && fc.Prefix != "" {
				if rewritten, ok := rewriteLocation(loc, svc.BackendPath, fc.Prefix, target.Host); ok {
					resp.Header.Set("Location", rewritten)
				}
			}

			// Allow Keyway's own same-origin /app/<slug> PWA shell to frame the proxied service
			// while still blocking all third-party cross-origin clickjacking.
			relaxSameOriginFrameHeaders(resp.Header)

			if !needsHTMLRewrite {
				return nil
			}
			ct := strings.ToLower(resp.Header.Get("Content-Type"))
			if !strings.Contains(ct, "text/html") {
				return nil
			}
			if resp.Header.Get("Content-Encoding") != "" {
				return nil
			}
			if resp.ContentLength > maxInjectHTML {
				return nil
			}

			origBody := resp.Body
			buf, err := io.ReadAll(io.LimitReader(origBody, maxInjectHTML+1))
			if err != nil {
				_ = origBody.Close()
				return err
			}
			if int64(len(buf)) > maxInjectHTML {
				// Preserve original Body.Close() so the upstream connection is properly released!
				resp.Body = &multiReadCloser{
					r: io.MultiReader(bytes.NewReader(buf), origBody),
					c: origBody,
				}
				resp.ContentLength = -1
				resp.Header.Del("Content-Length")
				return nil
			}
			_ = origBody.Close()

			var snippet strings.Builder
			if fc.Base != "" && findTagOpening(buf, "base") == -1 {
				snippet.WriteString(`<base href="`)
				snippet.WriteString(html.EscapeString(fc.Base))
				snippet.WriteString(`">`)
			}
			if fc.Proto == "http" {
				snippet.WriteString(WebCompatPolyfill)
			}

			final := buf
			if snippet.Len() > 0 {
				final = injectHTMLSnippet(buf, []byte(snippet.String()))
			}
			resp.Body = io.NopCloser(bytes.NewReader(final))
			resp.ContentLength = int64(len(final))
			resp.Header.Set("Content-Length", strconv.Itoa(len(final)))
			return nil
		},
		ErrorHandler: func(rw http.ResponseWriter, req *http.Request, err error) {
			if req.Context().Err() != nil {
				return
			}
			failed = true
			log.Printf("proxy error service=%s path=%s err=%v", svc.ID, req.URL.Path, err)
			msg := err.Error()
			switch {
			case strings.Contains(msg, "connection refused"):
				http.Error(rw, "Service unavailable: backend is not reachable", http.StatusBadGateway)
			case strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline exceeded"):
				http.Error(rw, "Gateway timeout: backend took too long to respond", http.StatusGatewayTimeout)
			default:
				http.Error(rw, "Bad gateway", http.StatusBadGateway)
			}
		},
	}

	rp.ServeHTTP(cw, r)
}

func (e *Engine) pickTransport(svc *domain.Service) *http.Transport {
	if svc.Scheme == "https" && svc.InsecureSkipVerify {
		return e.insecureTransport
	}
	return e.transport
}

func applySSOHeaders(out http.Header, userHeader, hmacSecret, username string) {
	for _, h := range strippedIdentityHeaders {
		out.Del(h)
		out.Del(h + "-Signature")
	}
	if userHeader == "" || !domain.IsValidHeaderName(userHeader) {
		return
	}
	out.Del(userHeader)
	out.Del(userHeader + "-Signature")
	if username == "" {
		return
	}
	out.Set(userHeader, username)
	if hmacSecret != "" {
		mac := hmac.New(sha256.New, []byte(hmacSecret))
		mac.Write([]byte(SSOSignaturePrefix + username))
		out.Set(userHeader+"-Signature", base64.RawURLEncoding.EncodeToString(mac.Sum(nil)))
	}
}

// acceptsHTML reports whether the client's Accept header can consume an HTML document
// (empty Accept or */* or text/html), so JSON/API fetch requests keep upstream compression.
func acceptsHTML(accept string) bool {
	a := strings.ToLower(strings.TrimSpace(accept))
	if a == "" {
		return true
	}
	return strings.Contains(a, "text/html") || strings.Contains(a, "*/*")
}

// stripGatewayTokens removes Keyway-issued Bearer / query access tokens (kw_*) before
// forwarding requests upstream while leaving unrelated app credentials untouched.
func stripGatewayTokens(req *http.Request) {
	if authHdr := strings.TrimSpace(req.Header.Get("Authorization")); len(authHdr) > 7 && strings.EqualFold(authHdr[:7], "Bearer ") {
		if strings.HasPrefix(strings.TrimSpace(authHdr[7:]), domain.TokenPrefix) {
			req.Header.Del("Authorization")
		}
	}
	if req.URL != nil && req.URL.RawQuery != "" {
		q := req.URL.Query()
		if vals, ok := q["token"]; ok {
			kept := make([]string, 0, len(vals))
			removed := false
			for _, v := range vals {
				if strings.HasPrefix(strings.TrimSpace(v), domain.TokenPrefix) {
					removed = true
					continue
				}
				kept = append(kept, v)
			}
			if removed {
				if len(kept) == 0 {
					q.Del("token")
				} else {
					q["token"] = kept
				}
				req.URL.RawQuery = q.Encode()
			}
		}
	}
}

func originAuthorityMatches(origin, gatewayHost string) bool {
	o, err := url.Parse(origin)
	if err != nil || o.Host == "" {
		return false
	}
	g, err := url.Parse("http://" + gatewayHost)
	if err != nil || g.Host == "" {
		return false
	}
	return strings.EqualFold(o.Host, g.Host)
}

// relaxSameOriginFrameHeaders converts strict DENY / frame-ancestors 'none' headers
// from proxied backends into SAMEORIGIN / 'self' so Keyway's own /app/<slug> PWA shell
// can frame them seamlessly without weakening cross-site clickjacking protection.
func relaxSameOriginFrameHeaders(h http.Header) {
	if xfo := strings.TrimSpace(h.Get("X-Frame-Options")); xfo != "" {
		upper := strings.ToUpper(xfo)
		if upper == "DENY" || strings.HasPrefix(upper, "ALLOW-FROM") {
			h.Set("X-Frame-Options", "SAMEORIGIN")
		}
	}
	for i, csp := range h["Content-Security-Policy"] {
		lower := strings.ToLower(csp)
		if idx := strings.Index(lower, "frame-ancestors"); idx >= 0 {
			end := strings.IndexByte(csp[idx:], ';')
			var dir, after string
			if end >= 0 {
				dir = csp[idx : idx+end]
				after = csp[idx+end:]
			} else {
				dir = csp[idx:]
			}
			if strings.Contains(strings.ToLower(dir), "'none'") {
				h["Content-Security-Policy"][i] = csp[:idx] + "frame-ancestors 'self'" + after
			}
		}
	}
}

type countingReadCloser struct {
	rc      io.ReadCloser
	counter *atomic.Int64
}

func (c *countingReadCloser) Read(p []byte) (int, error) {
	n, err := c.rc.Read(p)
	if n > 0 {
		c.counter.Add(int64(n))
	}
	return n, err
}

func (c *countingReadCloser) Close() error { return c.rc.Close() }

type countingResponseWriter struct {
	http.ResponseWriter
	written atomic.Int64
}

func (w *countingResponseWriter) Write(b []byte) (int, error) {
	n, err := w.ResponseWriter.Write(b)
	if n > 0 {
		w.written.Add(int64(n))
	}
	return n, err
}

func (w *countingResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *countingResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	return h.Hijack()
}

func (w *countingResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
