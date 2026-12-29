package health

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/proxy"
)

const (
	maxHistorySamples = 24
	maxFaviconBytes   = 64 << 10 // 64 KiB cap
	faviconOKTTL      = 15 * time.Minute
	faviconMissTTL    = 5 * time.Minute
)

var reIconLink = regexp.MustCompile(`(?is)<link\b[^>]*rel=["'][^"']*icon[^"']*["'][^>]*>`)
var reHrefAttr = regexp.MustCompile(`(?i)\bhref=["']([^"']+)["']`)

type cachedFavicon struct {
	data        []byte
	contentType string
	found       bool
	expiresAt   time.Time
}

// Transition records a genuine up <-> down health state change for alerting.
type Transition struct {
	ServiceID   string
	ServiceName string
	ServicePath string
	From        string
	To          string
	Error       string
}

// Prober asynchronously checks backend reachability (TCP dial or HTTP health_path),
// tracks rolling latency sparklines, tests on-demand connectivity, and caches safe
// backend favicons — all through the SSRF-safe dialer.
type Prober struct {
	dialer       *proxy.SafeDialer
	httpClient   *http.Client
	insecureHTTP *http.Client

	mu           sync.RWMutex
	states       map[string]domain.HealthState
	onUpdate     func(map[string]domain.HealthState)
	onTransition func(Transition)

	probeSem  chan struct{} // serializes overlapping ProbeAll calls while honoring ctx cancellation
	iconMu    sync.RWMutex
	iconCache map[string]cachedFavicon
}

// NewProber creates a backend health prober.
func NewProber(dialer *proxy.SafeDialer) *Prober {
	makeClient := func(skipVerify bool) *http.Client {
		tr := &http.Transport{
			DialContext:       dialer.DialContext,
			DisableKeepAlives: true,
		}
		if skipVerify {
			tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // per-service opt-in
		}
		return &http.Client{
			Transport: tr,
			Timeout:   3 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &Prober{
		dialer:       dialer,
		httpClient:   makeClient(false),
		insecureHTTP: makeClient(true),
		states:       make(map[string]domain.HealthState),
		probeSem:     make(chan struct{}, 1),
		iconCache:    make(map[string]cachedFavicon),
	}
}

// SetOnUpdate registers a callback fired whenever ProbeAll refreshes cached states.
func (p *Prober) SetOnUpdate(fn func(map[string]domain.HealthState)) {
	p.mu.Lock()
	p.onUpdate = fn
	p.mu.Unlock()
}

// SetOnTransition registers a callback fired only on genuine up <-> down changes
// (never on initial startup probes from unknown/empty state).
func (p *Prober) SetOnTransition(fn func(Transition)) {
	p.mu.Lock()
	p.onTransition = fn
	p.mu.Unlock()
}

// Snapshot returns a copy of all cached health states (with independent History slices).
func (p *Prober) Snapshot() map[string]domain.HealthState {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make(map[string]domain.HealthState, len(p.states))
	for k, v := range p.states {
		if len(v.History) > 0 {
			cp := make([]int64, len(v.History))
			copy(cp, v.History)
			v.History = cp
		}
		out[k] = v
	}
	return out
}

// ProbeAll checks every service concurrently with bounded parallelism and updates cached states.
// Overlapping ProbeAll invocations are serialized via probeSem so an older slow probe
// can never overwrite a newer service list or double-fire transition alerts.
func (p *Prober) ProbeAll(ctx context.Context, services []domain.Service) map[string]domain.HealthState {
	select {
	case p.probeSem <- struct{}{}:
		defer func() { <-p.probeSem }()
	case <-ctx.Done():
		return p.Snapshot()
	}

	active := make(map[string]domain.Service, len(services))
	for _, s := range services {
		active[s.ID] = s
	}

	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	results := make([]domain.HealthState, len(services))

	for i, svc := range services {
		wg.Add(1)
		go func(idx int, s domain.Service) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			results[idx] = p.probeOne(ctx, s)
		}(i, svc)
	}
	wg.Wait()

	// Never commit partial or cancellation-aborted probe results as "down" transitions.
	if ctx.Err() != nil {
		return p.Snapshot()
	}

	p.mu.Lock()
	for id := range p.states {
		if _, ok := active[id]; !ok {
			delete(p.states, id)
		}
	}
	var transitions []Transition
	for _, st := range results {
		if st.ServiceID == "" {
			continue
		}
		prev := p.states[st.ServiceID]
		if (prev.Status == "up" && st.Status == "down") || (prev.Status == "down" && st.Status == "up") {
			svc := active[st.ServiceID]
			transitions = append(transitions, Transition{
				ServiceID:   st.ServiceID,
				ServiceName: svc.Name,
				ServicePath: svc.Path,
				From:        prev.Status,
				To:          st.Status,
				Error:       st.Error,
			})
		}
		sample := st.LatencyMs
		if st.Status != "up" {
			sample = -1
		}
		hist := append(append([]int64(nil), prev.History...), sample)
		if len(hist) > maxHistorySamples {
			hist = hist[len(hist)-maxHistorySamples:]
		}
		st.History = hist
		p.states[st.ServiceID] = st
	}
	out := make(map[string]domain.HealthState, len(p.states))
	for k, v := range p.states {
		if len(v.History) > 0 {
			cp := make([]int64, len(v.History))
			copy(cp, v.History)
			v.History = cp
		}
		out[k] = v
	}
	cb := p.onUpdate
	transCb := p.onTransition
	p.mu.Unlock()

	if cb != nil {
		cb(out)
	}
	if transCb != nil {
		for _, t := range transitions {
			transCb(t)
		}
	}
	return out
}

// TestConnectivity performs an on-demand TCP + HTTP diagnostic against a candidate
// service configuration (used by the Service Modal "测试连接" button).
func (p *Prober) TestConnectivity(ctx context.Context, svc domain.Service) domain.ConnectivityResult {
	if svc.Scheme == domain.SchemeStatic {
		info, err := os.Stat(svc.BackendPath)
		if err != nil {
			return domain.ConnectivityResult{Reachable: false, Error: "本地静态路径不存在: " + svc.BackendPath}
		}
		ct := "text/html"
		if info.IsDir() {
			ct = "inode/directory"
		}
		return domain.ConnectivityResult{Reachable: true, HTTPStatus: http.StatusOK, ContentType: ct}
	}
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	addr := net.JoinHostPort(svc.Host, strconv.Itoa(svc.Port))
	t0 := time.Now()
	conn, err := p.dialer.DialContext(probeCtx, "tcp", addr)
	tcpMs := time.Since(t0).Milliseconds()
	if err != nil {
		return domain.ConnectivityResult{
			Reachable: false,
			TCPMs:     tcpMs,
			Error:     err.Error(),
		}
	}
	_ = conn.Close()

	scheme := svc.Scheme
	if scheme == "" {
		scheme = "http"
	}
	path := svc.HealthPath
	if path == "" {
		path = svc.BackendPath
	}
	if path == "" {
		path = "/"
	}
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, scheme+"://"+addr+path, nil)
	if err != nil {
		return domain.ConnectivityResult{Reachable: true, TCPMs: tcpMs, Error: err.Error()}
	}
	client := p.httpClient
	if scheme == "https" && svc.InsecureSkipVerify {
		client = p.insecureHTTP
	}
	h0 := time.Now()
	resp, err := client.Do(req)
	httpMs := time.Since(h0).Milliseconds()
	if err != nil {
		return domain.ConnectivityResult{
			Reachable: false,
			TCPMs:     tcpMs,
			HTTPMs:    httpMs,
			Error:     err.Error(),
		}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()

	ct := resp.Header.Get("Content-Type")
	if idx := strings.IndexByte(ct, ';'); idx > 0 {
		ct = strings.TrimSpace(ct[:idx])
	}
	res := domain.ConnectivityResult{
		Reachable:   resp.StatusCode < 500,
		TCPMs:       tcpMs,
		HTTPStatus:  resp.StatusCode,
		HTTPMs:      httpMs,
		ContentType: ct,
	}
	if resp.StatusCode >= 500 {
		res.Error = "后端返回 HTTP " + strconv.Itoa(resp.StatusCode)
	}
	return res
}

// InvalidateFavicon clears cached favicon bytes for a service (called on update/delete).
func (p *Prober) InvalidateFavicon(serviceID string) {
	p.iconMu.Lock()
	delete(p.iconCache, serviceID)
	p.iconMu.Unlock()
}

// PruneIcons evicts cached favicons for services that no longer exist.
func (p *Prober) PruneIcons(activeIDs map[string]bool) {
	p.iconMu.Lock()
	for id := range p.iconCache {
		if !activeIDs[id] {
			delete(p.iconCache, id)
		}
	}
	p.iconMu.Unlock()
}

// FetchFavicon returns safe raster favicon bytes for svc from memory cache or backend.
// Only strict image/* raster MIME types (png/ico/jpg/webp/gif) are allowed; raw SVG/HTML is rejected.
func (p *Prober) FetchFavicon(ctx context.Context, svc domain.Service) ([]byte, string, bool) {
	now := time.Now()
	p.iconMu.RLock()
	if c, ok := p.iconCache[svc.ID]; ok && now.Before(c.expiresAt) {
		p.iconMu.RUnlock()
		return c.data, c.contentType, c.found
	}
	p.iconMu.RUnlock()

	data, ct, ok := p.fetchFaviconLive(ctx, svc)
	ttl := faviconMissTTL
	if ok {
		ttl = faviconOKTTL
	}
	p.iconMu.Lock()
	p.iconCache[svc.ID] = cachedFavicon{
		data:        data,
		contentType: ct,
		found:       ok,
		expiresAt:   now.Add(ttl),
	}
	p.iconMu.Unlock()
	return data, ct, ok
}

func (p *Prober) fetchFaviconLive(ctx context.Context, svc domain.Service) ([]byte, string, bool) {
	fetchCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	scheme := svc.Scheme
	if scheme == "" {
		scheme = "http"
	}
	base := scheme + "://" + net.JoinHostPort(svc.Host, strconv.Itoa(svc.Port))
	client := p.httpClient
	if scheme == "https" && svc.InsecureSkipVerify {
		client = p.insecureHTTP
	}

	candidates := []string{"/favicon.ico", "/favicon.png"}
	if svc.BackendPath != "" && strings.HasPrefix(svc.BackendPath, "/") {
		dir := svc.BackendPath
		if !strings.HasSuffix(dir, "/") {
			if idx := strings.LastIndexByte(dir, '/'); idx >= 0 {
				dir = dir[:idx+1]
			}
		}
		if dir != "/" {
			candidates = append([]string{dir + "favicon.ico", dir + "favicon.png"}, candidates...)
		}
	}

	for _, rel := range candidates {
		if b, ct, ok := fetchImage(fetchCtx, client, base+rel); ok {
			return b, ct, true
		}
	}

	// Fallback: inspect <link rel="...icon..." href="..."> in backend root HTML.
	rootPath := svc.BackendPath
	if rootPath == "" {
		rootPath = "/"
	}
	req, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, base+rootPath, nil)
	if err != nil {
		return nil, "", false
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", false
	}
	htmlBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 16384))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") {
		return nil, "", false
	}

	baseURL, err := url.Parse(base + rootPath)
	if err != nil {
		return nil, "", false
	}
	for _, tag := range reIconLink.FindAllString(string(htmlBytes), 4) {
		m := reHrefAttr.FindStringSubmatch(tag)
		if len(m) < 2 {
			continue
		}
		ref, err := url.Parse(strings.TrimSpace(m[1]))
		if err != nil || ref.Scheme != "" || ref.Host != "" {
			continue // Never follow external origins from upstream HTML!
		}
		target := baseURL.ResolveReference(ref)
		if b, ct, ok := fetchImage(fetchCtx, client, target.String()); ok {
			return b, ct, true
		}
	}
	return nil, "", false
}

func fetchImage(ctx context.Context, client *http.Client, targetURL string) ([]byte, string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, "", false
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFaviconBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxFaviconBytes {
		return nil, "", false
	}
	hdrCT := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
	if i := strings.IndexByte(hdrCT, ';'); i > 0 {
		hdrCT = strings.TrimSpace(hdrCT[:i])
	}
	sniffCT := strings.ToLower(http.DetectContentType(data))
	ct := pickSafeRasterImageMIME(hdrCT, sniffCT)
	if ct == "" {
		return nil, "", false
	}
	return data, ct, true
}

func pickSafeRasterImageMIME(hdrCT, sniffCT string) string {
	allowed := map[string]bool{
		"image/png":                true,
		"image/jpeg":               true,
		"image/gif":                true,
		"image/webp":               true,
		"image/x-icon":             true,
		"image/vnd.microsoft.icon": true,
	}
	// Trust sniffed raster MIME first (prevents text/html or image/svg+xml masquerading).
	if allowed[sniffCT] {
		return sniffCT
	}
	// ICO magic bytes sometimes sniff as application/octet-stream or image/vnd.microsoft.icon.
	if sniffCT == "application/octet-stream" && (hdrCT == "image/x-icon" || hdrCT == "image/vnd.microsoft.icon") {
		return hdrCT
	}
	return ""
}

func (p *Prober) probeOne(ctx context.Context, svc domain.Service) domain.HealthState {
	start := time.Now()
	now := start.UTC()
	if svc.Scheme == domain.SchemeStatic {
		if _, err := os.Stat(svc.BackendPath); err != nil {
			return domain.HealthState{
				ServiceID: svc.ID,
				Status:    "down",
				CheckedAt: now,
				Error:     "本地路径不存在",
			}
		}
		return domain.HealthState{
			ServiceID: svc.ID,
			Status:    "up",
			LatencyMs: 0,
			CheckedAt: now,
		}
	}
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	addr := net.JoinHostPort(svc.Host, strconv.Itoa(svc.Port))

	if svc.HealthPath == "" {
		conn, err := p.dialer.DialContext(probeCtx, "tcp", addr)
		lat := time.Since(start).Milliseconds()
		if err != nil {
			return domain.HealthState{
				ServiceID: svc.ID,
				Status:    "down",
				LatencyMs: lat,
				CheckedAt: now,
				Error:     "无法连接",
			}
		}
		_ = conn.Close()
		return domain.HealthState{
			ServiceID: svc.ID,
			Status:    "up",
			LatencyMs: lat,
			CheckedAt: now,
		}
	}

	scheme := svc.Scheme
	if scheme == "" {
		scheme = "http"
	}
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, scheme+"://"+addr+svc.HealthPath, nil)
	if err != nil {
		return domain.HealthState{ServiceID: svc.ID, Status: "down", CheckedAt: now, Error: err.Error()}
	}
	client := p.httpClient
	if scheme == "https" && svc.InsecureSkipVerify {
		client = p.insecureHTTP
	}
	resp, err := client.Do(req)
	lat := time.Since(start).Milliseconds()
	if err != nil {
		return domain.HealthState{ServiceID: svc.ID, Status: "down", LatencyMs: lat, CheckedAt: now, Error: "探测失败"}
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 500 {
		return domain.HealthState{
			ServiceID: svc.ID,
			Status:    "down",
			LatencyMs: lat,
			CheckedAt: now,
			Error:     "HTTP " + strconv.Itoa(resp.StatusCode),
		}
	}
	return domain.HealthState{
		ServiceID: svc.ID,
		Status:    "up",
		LatencyMs: lat,
		CheckedAt: now,
	}
}
