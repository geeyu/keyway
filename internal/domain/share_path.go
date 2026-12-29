package domain

import (
	"fmt"
	"net/url"
	pathpkg "path"
	"strings"
)

const MaxShareTargetPathLen = 1024

// NormalizeShareTargetPath validates and canonicalizes an optional per-page share
// subpath relative to the service root (e.g. "/20261217-lecture-studio/" or
// "/20261221-report.html" or "/20261217-lecture-studio/compare?b=20261217").
// Empty string or "/" means "entire service".
func NormalizeShareTargetPath(raw, servicePrefix string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "/" {
		return "", nil
	}
	if len(raw) > MaxShareTargetPathLen {
		return "", fmt.Errorf("%w: target_path exceeds %d bytes", ErrInvalidInput, MaxShareTargetPathLen)
	}
	if strings.ContainsAny(raw, "\r\n\x00") || strings.Contains(raw, "://") || strings.HasPrefix(raw, "//") {
		return "", fmt.Errorf("%w: invalid target_path", ErrInvalidInput)
	}

	// Strip hash fragment (not sent to server; only path + optional query are scoped).
	if hashIdx := strings.IndexByte(raw, '#'); hashIdx >= 0 {
		raw = raw[:hashIdx]
	}
	pathPart := raw
	queryPart := ""
	if qIdx := strings.IndexByte(raw, '?'); qIdx >= 0 {
		pathPart = raw[:qIdx]
		queryPart = raw[qIdx+1:]
	}

	if !strings.HasPrefix(pathPart, "/") {
		pathPart = "/" + pathPart
	}
	// Strip accidental /p/<slug> gateway prefix if caller passed a full proxy path.
	if servicePrefix != "" {
		pfx := strings.TrimRight(servicePrefix, "/")
		if pathPart == pfx || pathPart == pfx+"/" {
			return "", nil
		}
		if strings.HasPrefix(pathPart, pfx+"/") {
			pathPart = strings.TrimPrefix(pathPart, pfx)
		}
	}

	unescaped, err := url.PathUnescape(pathPart)
	if err != nil {
		return "", fmt.Errorf("%w: malformed target_path encoding", ErrInvalidInput)
	}
	if strings.ContainsAny(unescaped, "\\\r\n\x00") {
		return "", fmt.Errorf("%w: invalid characters in target_path", ErrInvalidInput)
	}
	for _, seg := range strings.Split(unescaped, "/") {
		if seg == ".." {
			return "", fmt.Errorf("%w: target_path must not contain '..'", ErrInvalidInput)
		}
	}

	trailingSlash := strings.HasSuffix(unescaped, "/")
	cleaned := pathpkg.Clean("/" + unescaped)
	if cleaned == "/" || cleaned == "." {
		return "", nil
	}
	if trailingSlash && !strings.HasSuffix(cleaned, "/") {
		cleaned += "/"
	}
	if queryPart != "" {
		return cleaned + "?" + queryPart, nil
	}
	return cleaned, nil
}

// SharePathAllowed verifies whether remainingPath (relative to service root) is
// within the authorized scope of targetPath.
//   - targetPath == ""  -> entire service allowed.
//   - targetPath ends with "/" (directory, e.g. "/20261217-lecture-studio/"):
//     allows the directory itself and any nested sub-resource under it; denies "/" and sibling items.
//   - targetPath is a concrete file/sub-endpoint (e.g. "/foo.html" or "/report/compare?b=1"):
//     allows exact match, /favicon.ico, shared /assets/* static assets, and (when nested inside a
//     subdirectory like /report/compare) sibling resources inside that same subdirectory;
//     strictly denies "/" (index page) and sibling reports at root.
func SharePathAllowed(targetPath, remainingPath string) bool {
	if targetPath == "" {
		return true
	}
	scopePath := targetPath
	if qIdx := strings.IndexByte(scopePath, '?'); qIdx >= 0 {
		scopePath = scopePath[:qIdx]
	}

	reqRaw := remainingPath
	if reqRaw == "" {
		reqRaw = "/"
	}
	unescaped, err := url.PathUnescape(reqRaw)
	if err != nil {
		return false
	}
	if strings.ContainsAny(unescaped, "\\\r\n\x00") {
		return false
	}
	for _, seg := range strings.Split(unescaped, "/") {
		if seg == ".." {
			return false
		}
	}
	reqTrailing := strings.HasSuffix(unescaped, "/")
	reqClean := pathpkg.Clean("/" + unescaped)
	if reqTrailing && reqClean != "/" {
		reqClean += "/"
	}

	if reqClean == "/favicon.ico" {
		return true
	}

	// Directory scope: e.g. "/20261217-lecture-studio/"
	if strings.HasSuffix(scopePath, "/") {
		if reqClean == scopePath || strings.HasPrefix(reqClean, scopePath) {
			return true
		}
		// Allow missing-trailing-slash redirect (/20261217-lecture-studio -> /20261217-lecture-studio/)
		if !strings.HasSuffix(reqClean, "/") && reqClean+"/" == scopePath {
			return true
		}
		return false
	}

	// File or sub-endpoint scope
	if reqClean == scopePath {
		return true
	}
	// Shared static assets directory (e.g. /assets/img.png referenced by single HTML reports)
	if strings.HasPrefix(reqClean, "/assets/") {
		return true
	}
	// If the shared page lives inside a subdirectory, confine companion access strictly
	// to its immediate parentDir (never widen 3+ level paths up to a top-level folder):
	// - For extensionless app routes (e.g. /20261217-lecture-studio/compare), allow resources within parentDir.
	// - For concrete single files (e.g. /teams/alpha/report.html), allow ONLY static sub-assets
	//   (CSS/JS/images/fonts) within parentDir and deny sibling HTML/data documents or directory listings.
	parentDir := pathpkg.Dir(scopePath)
	if parentDir != "/" && parentDir != "." {
		dirScope := strings.TrimRight(parentDir, "/") + "/"
		inFolder := reqClean == dirScope || strings.HasPrefix(reqClean, dirScope) || reqClean+"/" == dirScope
		if inFolder {
			if pathpkg.Ext(scopePath) == "" {
				return true
			}
			return isShareSubAsset(reqClean)
		}
	}
	return false
}

func isShareSubAsset(p string) bool {
	switch strings.ToLower(pathpkg.Ext(p)) {
	case ".css", ".js", ".mjs", ".map",
		".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".ico", ".avif",
		".woff", ".woff2", ".ttf", ".otf",
		".mp4", ".webm", ".mp3", ".wav":
		return true
	default:
		return false
	}
}
