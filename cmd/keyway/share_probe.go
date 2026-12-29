package main

import (
	"crypto/tls"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

// ---- keyway share verify ----

func runShareVerify(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share verify", flag.ContinueOnError)
	passcode := fs.String("passcode", "", "Optional passcode for passcode-protected shares")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: keyway share verify <share-url> [--passcode <code>] [relative_subpath ...]")
	}
	targetURL := strings.TrimSpace(fs.Arg(0))
	subPaths := fs.Args()[1:]
	if err := verifyShareHTTP(targetURL, strings.TrimSpace(*passcode), subPaths); err != nil {
		return err
	}
	fmt.Printf("VERIFY PASS: %s (%d sub-asset(s) checked)\n", targetURL, len(subPaths))
	return nil
}

func verifyShareHTTPWithRetry(shareURL, passcode string, subPaths []string) error {
	var lastErr error
	for attempt := 0; attempt < 8; attempt++ {
		if attempt > 0 {
			time.Sleep(450 * time.Millisecond)
		}
		err := verifyShareHTTP(shareURL, passcode, subPaths)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	return lastErr
}

func verifyShareHTTP(shareURL, passcode string, subPaths []string) error {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return err
	}
	client := &http.Client{
		Jar:     jar,
		Timeout: 10 * time.Second,
	}

	resp, err := client.Get(shareURL)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()

	if passcode != "" {
		if resp.StatusCode != http.StatusUnauthorized {
			return fmt.Errorf("expected HTTP 401 passcode challenge before unlock, got HTTP %d at %s", resp.StatusCode, resp.Request.URL.String())
		}
		u := resp.Request.URL
		key := extractShareKey(u.Path)
		unlockURL := u.Scheme + "://" + u.Host + domain.SystemPrefix + "/auth/share-unlock"
		form := url.Values{
			"key":      {key},
			"passcode": {passcode},
			"next":     {u.RequestURI()},
		}
		req, err := http.NewRequest(http.MethodPost, unlockURL, strings.NewReader(form.Encode()))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", u.Scheme+"://"+u.Host)
		resp, err = client.Do(req)
		if err != nil {
			return err
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}

	finalPath := resp.Request.URL.Path
	if strings.HasPrefix(finalPath, domain.SystemPrefix+"/auth/") {
		return fmt.Errorf("unexpectedly redirected to gateway auth (%s)", resp.Request.URL.String())
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d at %s", resp.StatusCode, resp.Request.URL.String())
	}

	if len(subPaths) > 0 {
		base := resp.Request.URL
		for _, rel := range subPaths {
			rel = strings.TrimSpace(rel)
			if rel == "" {
				continue
			}
			relRef, perr := url.Parse(rel)
			if perr != nil {
				return fmt.Errorf("invalid subpath %q: %w", rel, perr)
			}
			subURL := base.ResolveReference(relRef).String()
			sresp, serr := client.Get(subURL)
			if serr != nil {
				return fmt.Errorf("sub-asset %s failed: %w", subURL, serr)
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(sresp.Body, 4096))
			_ = sresp.Body.Close()
			if sresp.StatusCode != http.StatusOK {
				return fmt.Errorf("sub-asset %s returned HTTP %d", subURL, sresp.StatusCode)
			}
		}
	}
	return nil
}

func assertSharePublicBlocked(pubURL string) error {
	client := &http.Client{Timeout: 8 * time.Second}
	var lastCode int
	for attempt := 0; attempt < 6; attempt++ {
		if attempt > 0 {
			time.Sleep(450 * time.Millisecond)
		}
		resp, err := client.Get(pubURL)
		if err != nil {
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		_ = resp.Body.Close()
		lastCode = resp.StatusCode
		if lastCode == http.StatusForbidden {
			return nil
		}
	}
	return fmt.Errorf("expected HTTP 403 on public edge for LAN-only share, got HTTP %d", lastCode)
}

// ---- Pre-flight upstream reachability & directory trailing-slash normalization ----

func probeAndNormalizeUpstreamURL(rawURL string) (string, int, error) {
	client := &http.Client{
		Timeout: 4 * time.Second,
		Transport: &http.Transport{
			DialContext:         (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
			TLSClientConfig:     &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // local self-signed probe
			DisableKeepAlives:   true,
			TLSHandshakeTimeout: 3 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return rawURL, 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return rawURL, 0, fmt.Errorf("upstream unreachable (%v)", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
	_ = resp.Body.Close()

	// If upstream redirects /dir -> /dir/ (directory), normalize trailing slash automatically!
	if resp.StatusCode == http.StatusMovedPermanently || resp.StatusCode == http.StatusFound ||
		resp.StatusCode == http.StatusTemporaryRedirect || resp.StatusCode == http.StatusPermanentRedirect {
		loc := strings.TrimSpace(resp.Header.Get("Location"))
		u, uerr := url.Parse(rawURL)
		if uerr == nil && u.Path != "" && !strings.HasSuffix(u.Path, "/") && loc != "" {
			if lu, lerr := url.Parse(loc); lerr == nil {
				targetDir := u.Path + "/"
				if lu.Path == targetDir || strings.HasSuffix(lu.Path, targetDir) {
					u.Path = targetDir
					cand := u.String()
					req2, err2 := http.NewRequest(http.MethodGet, cand, nil)
					if err2 == nil {
						if resp2, err3 := client.Do(req2); err3 == nil {
							_, _ = io.Copy(io.Discard, io.LimitReader(resp2.Body, 512))
							_ = resp2.Body.Close()
							if resp2.StatusCode >= 200 && resp2.StatusCode < 400 {
								return cand, resp2.StatusCode, nil
							}
						}
					}
					return cand, resp.StatusCode, nil
				}
			}
		}
		return rawURL, resp.StatusCode, nil
	}

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		return rawURL, resp.StatusCode, fmt.Errorf("upstream returned HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode >= 500 {
		return rawURL, resp.StatusCode, fmt.Errorf("upstream returned HTTP %d", resp.StatusCode)
	}
	return rawURL, resp.StatusCode, nil
}

func probeAndNormalizeServiceSubpath(svc domain.Service, targetPath string) (string, int, error) {
	probeURL := buildServiceProbeURL(svc, targetPath)
	normURL, code, err := probeAndNormalizeUpstreamURL(probeURL)
	if err != nil {
		return targetPath, code, err
	}
	if normURL != probeURL && targetPath != "" && !strings.HasSuffix(targetPath, "/") {
		if qIdx := strings.IndexByte(targetPath, '?'); qIdx >= 0 {
			return targetPath[:qIdx] + "/" + targetPath[qIdx:], code, nil
		}
		return targetPath + "/", code, nil
	}
	return targetPath, code, nil
}

func buildServiceProbeURL(svc domain.Service, targetPath string) string {
	scheme := svc.Scheme
	if scheme == "" {
		scheme = "http"
	}
	base := fmt.Sprintf("%s://%s:%d", scheme, svc.Host, svc.Port)
	bp := strings.TrimRight(svc.BackendPath, "/")
	if targetPath == "" {
		if svc.BackendPath == "" {
			return base + "/"
		}
		return base + svc.BackendPath
	}
	pathPart := targetPath
	queryPart := ""
	if qIdx := strings.IndexByte(targetPath, '?'); qIdx >= 0 {
		pathPart = targetPath[:qIdx]
		queryPart = targetPath[qIdx:]
	}
	if !strings.HasPrefix(pathPart, "/") {
		pathPart = "/" + pathPart
	}
	return base + bp + pathPart + queryPart
}
