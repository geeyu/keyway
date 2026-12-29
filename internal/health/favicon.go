package health

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

const (
	maxFaviconBytes = 64 << 10 // 64 KiB cap
	faviconOKTTL    = 15 * time.Minute
	faviconMissTTL  = 5 * time.Minute
)

var (
	reIconLink = regexp.MustCompile(`(?is)<link\b[^>]*rel=["'][^"']*icon[^"']*["'][^>]*>`)
	reHrefAttr = regexp.MustCompile(`(?i)\bhref=["']([^"']+)["']`)
)

type cachedFavicon struct {
	data        []byte
	contentType string
	found       bool
	expiresAt   time.Time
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
