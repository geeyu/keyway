package proxy

import (
	"bytes"
	"io"
	"net"
	"net/url"
	pathpkg "path"
	"strings"
)

// WebCompatPolyfill restores crypto.randomUUID on plain LAN HTTP origins where
// browsers omit secure-context-only Web Crypto helpers. It is only injected on
// plain HTTP responses (never on HTTPS).
const WebCompatPolyfill = `<script>(function(){var c=window.crypto;if(c&&typeof c.randomUUID!=="function"&&c.getRandomValues){try{Object.defineProperty(c,"randomUUID",{value:function(){var b=c.getRandomValues(new Uint8Array(16));b[6]=b[6]&15|64;b[8]=b[8]&63|128;var h="";for(var i=0;i<16;i++){h+=(b[i]<16?"0":"")+b[i].toString(16)}return h.slice(0,8)+"-"+h.slice(8,12)+"-"+h.slice(12,16)+"-"+h.slice(16,20)+"-"+h.slice(20)},writable:true,configurable:true})}catch(e){}}})();</script>`

// maxInjectHTML caps buffered HTML size to protect memory and TTFB.
var maxInjectHTML int64 = 8 << 20

// multiReadCloser streams buffered prefix bytes followed by the remaining body
// while properly closing the original upstream ReadCloser (preventing connection leaks).
type multiReadCloser struct {
	r io.Reader
	c io.Closer
}

func (m *multiReadCloser) Read(p []byte) (int, error) { return m.r.Read(p) }
func (m *multiReadCloser) Close() error               { return m.c.Close() }

// BaseForPath computes the URL-escaped directory <base href> for a served path.
// For concrete .html/.htm documents (e.g. /p/reports/foo.html), it returns ""
// so the browser uses the document's own URL: relative assets still resolve to
// the same parent directory, while in-page fragment anchors (#s01) and ?query
// links stay on the current document instead of jumping back to the parent dir.
func BaseForPath(prefix, remaining string) string {
	full := prefix + remaining
	ext := strings.ToLower(pathpkg.Ext(full))
	if ext == ".html" || ext == ".htm" {
		return ""
	}
	if !strings.HasSuffix(full, "/") {
		full = pathpkg.Dir(full)
	}
	full = strings.TrimSuffix(full, "/") + "/"
	return (&url.URL{Path: full}).EscapedPath()
}

// joinBackendPath maps the frontend remaining path onto an optional backend_path
// (supporting directory prefixes with or without trailing slash and single entry files).
func joinBackendPath(backendPath, remainingPath string) string {
	backendPath = strings.TrimSpace(backendPath)
	if backendPath == "" || backendPath == "/" {
		if remainingPath == "" {
			return "/"
		}
		return remainingPath
	}
	if !strings.HasPrefix(backendPath, "/") {
		backendPath = "/" + backendPath
	}
	hasTrailingSlash := strings.HasSuffix(backendPath, "/")
	isFileBase := !hasTrailingSlash && strings.Contains(pathpkg.Base(backendPath), ".")
	if remainingPath == "" || remainingPath == "/" {
		cleaned := pathpkg.Clean(backendPath)
		if hasTrailingSlash && cleaned != "/" {
			return cleaned + "/"
		}
		return cleaned
	}
	base := backendPath
	if isFileBase {
		base = pathpkg.Dir(backendPath)
	}
	joined := pathpkg.Join(base, remainingPath)
	if strings.HasSuffix(remainingPath, "/") && joined != "/" && !strings.HasSuffix(joined, "/") {
		joined += "/"
	}
	return joined
}

// rewriteLocation rewrites backend redirects so browsers remain under the /p/<svc> prefix.
func rewriteLocation(loc, backendPath, prefix, backendHost string) (string, bool) {
	if loc == "" || prefix == "" || strings.HasPrefix(loc, prefix+"/") || loc == prefix {
		return loc, false
	}
	if strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://") {
		u, err := url.Parse(loc)
		if err != nil {
			return loc, false
		}
		if !sameBackendHost(u.Host, backendHost) {
			return loc, false
		}
		loc = u.EscapedPath()
		if u.RawQuery != "" {
			loc += "?" + u.RawQuery
		}
	}
	if !strings.HasPrefix(loc, "/") || strings.HasPrefix(loc, "//") {
		return loc, false
	}
	bp := strings.TrimRight(strings.TrimSpace(backendPath), "/")
	if bp != "" && (loc == bp || strings.HasPrefix(loc, bp+"/")) {
		loc = strings.TrimPrefix(loc, bp)
		if loc == "" {
			loc = "/"
		}
	}
	return prefix + loc, true
}

func sameBackendHost(redirectHost, backendHost string) bool {
	if strings.EqualFold(redirectHost, backendHost) {
		return true
	}
	rh, rp := splitHostPort(redirectHost)
	bh, bp := splitHostPort(backendHost)
	if rp != bp {
		return false
	}
	return isLoopbackName(rh) && isLoopbackName(bh)
}

func isLoopbackName(h string) bool {
	switch strings.ToLower(strings.Trim(h, "[]")) {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}

func splitHostPort(h string) (string, string) {
	if host, port, err := net.SplitHostPort(h); err == nil {
		return host, port
	}
	return h, ""
}

// findTagOpening finds an HTML opening tag "<tagName" followed by a valid delimiter
// ('>', whitespace, or '/') under ASCII case folding, preventing "<head" from
// falsely matching "<header>" or "<base" from matching "<baseline>".
func findTagOpening(body []byte, tagName string) int {
	needle := []byte("<" + tagName)
	nLen := len(needle)
	for base := 0; base+nLen <= len(body); {
		rel := bytes.IndexByte(body[base:], '<')
		if rel < 0 {
			return -1
		}
		idx := base + rel
		if idx+nLen <= len(body) && matchFoldASCII(body[idx:idx+nLen], needle) {
			if idx+nLen < len(body) && isTagBoundary(body[idx+nLen]) {
				return idx
			}
		}
		base = idx + 1
	}
	return -1
}

// findClosingTag finds "</tagName>" under ASCII case folding.
func findClosingTag(body []byte, tagName string) int {
	needle := []byte("</" + tagName + ">")
	nLen := len(needle)
	for base := 0; base+nLen <= len(body); {
		rel := bytes.IndexByte(body[base:], '<')
		if rel < 0 {
			return -1
		}
		idx := base + rel
		if idx+nLen <= len(body) && matchFoldASCII(body[idx:idx+nLen], needle) {
			return idx
		}
		base = idx + 1
	}
	return -1
}

func isTagBoundary(b byte) bool {
	return b == '>' || b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '/'
}

func matchFoldASCII(haystack, needle []byte) bool {
	if len(haystack) < len(needle) {
		return false
	}
	for i := range needle {
		a, b := haystack[i], needle[i]
		if a == b {
			continue
		}
		if a >= 'A' && a <= 'Z' {
			a += 'a' - 'A'
		}
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		if a != b {
			return false
		}
	}
	return true
}

// injectHTMLSnippet inserts snippet right after <head ...>, falling back to
// before </head>, before <body, after <html ...>, or prepending.
func injectHTMLSnippet(body, snippet []byte) []byte {
	if idx := findTagOpening(body, "head"); idx != -1 {
		if gt := bytes.IndexByte(body[idx:], '>'); gt >= 0 {
			return insertBytesAt(body, idx+gt+1, snippet)
		}
	}
	if idx := findClosingTag(body, "head"); idx != -1 {
		return insertBytesAt(body, idx, snippet)
	}
	if idx := findTagOpening(body, "body"); idx != -1 {
		return insertBytesAt(body, idx, snippet)
	}
	if idx := findTagOpening(body, "html"); idx != -1 {
		if gt := bytes.IndexByte(body[idx:], '>'); gt >= 0 {
			return insertBytesAt(body, idx+gt+1, snippet)
		}
	}
	return insertBytesAt(body, 0, snippet)
}

func insertBytesAt(body []byte, pos int, snippet []byte) []byte {
	out := make([]byte, 0, len(body)+len(snippet))
	out = append(out, body[:pos]...)
	out = append(out, snippet...)
	out = append(out, body[pos:]...)
	return out
}

var staticAssetExts = map[string]bool{
	".js": true, ".mjs": true, ".css": true,
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true,
	".webp": true, ".avif": true, ".ico": true, ".bmp": true,
	".woff": true, ".woff2": true, ".ttf": true, ".otf": true, ".eot": true,
	".map": true, ".wasm": true, ".json": true, ".webmanifest": true,
	".mp4": true, ".webm": true, ".mp3": true, ".m4a": true, ".wav": true, ".ogg": true,
	".pdf": true, ".zip": true, ".gz": true, ".br": true,
}

func isLikelyNonHTML(p string) bool {
	if i := strings.IndexByte(p, '?'); i >= 0 {
		p = p[:i]
	}
	if staticAssetExts[strings.ToLower(pathpkg.Ext(p))] {
		return true
	}
	lower := strings.ToLower(p)
	for _, seg := range []string{"/_next/", "/_nuxt/", "/static/", "/assets/", "/favicon."} {
		if strings.Contains(lower, seg) {
			return true
		}
	}
	return false
}
