package main

import (
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
)

const shareUsage = `Manage temporary Keyway share links (/s/<token>).

Usage:
  keyway share list   [--service <id|slug>] [--json]
  keyway share create --service <id|slug> [--path </sub/>] [--name <remark>] [--ttl 24h] [--max-uses 0] [--allow-ws=true] [--no-check] [--json]
  keyway share check  <share-id | share-url | kws_token> [--json]
  keyway share revoke <share-id>
`

func runShareCmd(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Print(shareUsage)
		return nil
	}
	sub := args[0]
	rest := args[1:]

	switch sub {
	case "list", "ls":
		return runShareList(rest)
	case "create", "add":
		return runShareCreate(rest)
	case "check", "verify":
		return runShareCheck(rest)
	case "revoke", "rm", "delete":
		return runShareRevoke(rest)
	default:
		return fmt.Errorf("unknown share subcommand %q (use list, create, check, revoke)", sub)
	}
}

func runShareList(args []string) error {
	fs := flag.NewFlagSet("share list", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	serviceRef := fs.String("service", "", "Filter by service ID or path slug")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	filterID := strings.TrimSpace(*serviceRef)
	if filterID != "" {
		if svc, err := st.ResolveService(filterID); err == nil && svc != nil {
			filterID = svc.ID
		}
	}

	shares, err := st.ListShareLinks(filterID)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(shares)
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSERVICE\tTARGET PATH\tNAME\tUSES\tWS\tEXPIRES")
	for _, sh := range shares {
		uses := fmt.Sprintf("%d/inf", sh.UsedCount)
		if sh.MaxUses > 0 {
			uses = fmt.Sprintf("%d/%d", sh.UsedCount, sh.MaxUses)
		}
		tp := sh.TargetPath
		if tp == "" {
			tp = "/"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%v\t%s\n",
			sh.ID, sh.ServiceID, tp, sh.Name, uses, sh.AllowWS, sh.ExpiresAt.Local().Format("2006-01-02 15:04"))
	}
	return tw.Flush()
}

func runShareCreate(args []string) error {
	fs := flag.NewFlagSet("share create", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	serviceRef := fs.String("service", "", "Target service ID or proxy path slug (required)")
	name := fs.String("name", "", "Optional remark")
	targetPath := fs.String("path", "", "Optional subpath within service (e.g. /my-report/ or /report.html)")
	ttlStr := fs.String("ttl", "24h", "Share link lifetime (e.g. 15m, 1h, 24h, 168h)")
	maxUses := fs.Int("max-uses", 0, "Max redemptions (0 = unlimited)")
	allowWS := fs.Bool("allow-ws", true, "Allow WebSocket upgrade")
	noCheck := fs.Bool("no-check", false, "Skip backend pre-flight reachability & directory trailing-slash probe")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*serviceRef) == "" && fs.NArg() > 0 {
		*serviceRef = fs.Arg(0)
	}
	if strings.TrimSpace(*serviceRef) == "" {
		return fmt.Errorf("--service is required (service ID or path slug, e.g. report-hub or reports)")
	}
	ttl, err := time.ParseDuration(strings.TrimSpace(*ttlStr))
	if err != nil || ttl <= 0 {
		return fmt.Errorf("invalid --ttl %q (use e.g. 15m, 1h, 24h, 168h)", *ttlStr)
	}

	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	svc, err := st.ResolveService(*serviceRef)
	if err != nil {
		return err
	}
	if svc == nil {
		return fmt.Errorf("service %q not found (run `keyway service list` to inspect registered services)", *serviceRef)
	}

	normPath, err := domain.NormalizeShareTargetPath(*targetPath, domain.ProxyPrefix+svc.Path)
	if err != nil {
		return err
	}

	if !*noCheck {
		normalized, probeStatus, probeErr := probeAndNormalizeShareTarget(*svc, normPath)
		if probeErr != nil {
			return fmt.Errorf("backend pre-flight check failed for %s%s (%w); fix target path or pass --no-check to override", svc.ID, normPath, probeErr)
		}
		if normalized != normPath {
			fmt.Fprintf(os.Stderr, "[keyway] normalized directory share path: %q -> %q (backend %d)\n", normPath, normalized, probeStatus)
			normPath = normalized
		}
	}

	settings, _ := st.GetSettings()
	link, raw, err := st.CreateShareLinkWithPath(svc.ID, *name, normPath, *allowWS, *maxUses, ttl)
	if err != nil {
		return err
	}

	proxyDest := domain.BuildShareRedirectURL(domain.ProxyPrefix+svc.Path, link.TargetPath)
	shareURL := "/s/" + raw
	targetURL := proxyDest
	if settings.PublicOrigin != "" {
		origin := strings.TrimRight(settings.PublicOrigin, "/")
		shareURL = origin + shareURL
		targetURL = origin + proxyDest
	}

	_ = st.LogAudit(domain.AuditEvent{
		Action: domain.ActionShareCreated,
		Target: link.ServiceID,
		Result: domain.ResultOK,
		Detail: fmt.Sprintf("CLI id=%s path=%q ttl=%s max_uses=%d", link.ID, link.TargetPath, ttl, link.MaxUses),
	})

	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(map[string]any{
			"share":        link,
			"service_id":   svc.ID,
			"service_name": svc.Name,
			"target_path":  link.TargetPath,
			"raw_token":    raw,
			"share_url":    shareURL,
			"target_url":   targetURL,
		})
	}
	fmt.Printf("Created share id=%s service=%s (%s) path=%q expires=%s\n",
		link.ID, svc.ID, svc.Name, displaySharePath(link.TargetPath), link.ExpiresAt.Local().Format("2006-01-02 15:04:05"))
	fmt.Printf("Share URL:  %s\n", shareURL)
	fmt.Printf("Target URL: %s\n", targetURL)
	return nil
}

type shareCheckReport struct {
	OK          bool              `json:"ok"`
	Share       *domain.ShareLink `json:"share,omitempty"`
	ServiceID   string            `json:"service_id,omitempty"`
	ServicePath string            `json:"service_path,omitempty"`
	TargetPath  string            `json:"target_path,omitempty"`
	TargetURL   string            `json:"target_url,omitempty"`
	BackendCode int               `json:"backend_code,omitempty"`
	Active      bool              `json:"active"`
	Expired     bool              `json:"expired"`
	Exhausted   bool              `json:"exhausted"`
	Warnings    []string          `json:"warnings,omitempty"`
	Errors      []string          `json:"errors,omitempty"`
}

func runShareCheck(args []string) error {
	// Allow flags either before or after the positional share ref (e.g. `keyway share check <id> --json`).
	var reordered []string
	var positionals []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--data-dir" || a == "-data-dir" {
			reordered = append(reordered, a)
			if i+1 < len(args) {
				i++
				reordered = append(reordered, args[i])
			}
		} else if strings.HasPrefix(a, "-") {
			reordered = append(reordered, a)
		} else {
			positionals = append(positionals, a)
		}
	}
	reordered = append(reordered, positionals...)

	fs := flag.NewFlagSet("share check", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(reordered); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: keyway share check [--json] <share-id | share-url | kws_token>")
	}
	ref := strings.TrimSpace(fs.Arg(0))

	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	link, err := resolveShareRef(st, ref)
	if err != nil {
		return err
	}
	rep := shareCheckReport{}
	if link == nil {
		rep.Errors = append(rep.Errors, fmt.Sprintf("share %q not found or already revoked", ref))
		return emitShareCheck(rep, *asJSON)
	}

	rep.Share = link
	rep.ServiceID = link.ServiceID
	rep.TargetPath = link.TargetPath

	now := time.Now().UTC()
	rep.Expired = !now.Before(link.ExpiresAt)
	rep.Exhausted = link.MaxUses > 0 && link.UsedCount >= link.MaxUses
	rep.Active = !rep.Expired && !rep.Exhausted
	if rep.Expired {
		rep.Errors = append(rep.Errors, fmt.Sprintf("share expired at %s", link.ExpiresAt.Local().Format(time.RFC3339)))
	}
	if rep.Exhausted {
		rep.Errors = append(rep.Errors, fmt.Sprintf("share reached max_uses (%d/%d)", link.UsedCount, link.MaxUses))
	}

	svc, err := st.GetService(link.ServiceID)
	if err != nil {
		return err
	}
	if svc == nil {
		rep.Errors = append(rep.Errors, fmt.Sprintf("target service %q no longer exists", link.ServiceID))
		return emitShareCheck(rep, *asJSON)
	}
	rep.ServicePath = svc.Path
	settings, _ := st.GetSettings()
	proxyDest := domain.BuildShareRedirectURL(domain.ProxyPrefix+svc.Path, link.TargetPath)
	if settings.PublicOrigin != "" {
		rep.TargetURL = strings.TrimRight(settings.PublicOrigin, "/") + proxyDest
	} else {
		rep.TargetURL = proxyDest
	}

	norm, code, probeErr := probeAndNormalizeShareTarget(*svc, link.TargetPath)
	rep.BackendCode = code
	if probeErr != nil {
		rep.Errors = append(rep.Errors, fmt.Sprintf("backend check failed: %v", probeErr))
	} else if norm != link.TargetPath {
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("directory path %q redirects to %q; recreate with trailing slash so nested sub-assets are allowed", link.TargetPath, norm))
	}

	rep.OK = len(rep.Errors) == 0
	return emitShareCheck(rep, *asJSON)
}

func emitShareCheck(rep shareCheckReport, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
	} else if rep.OK {
		fmt.Printf("OK share=%s service=%s path=%q backend=HTTP %d uses=%d/%s expires=%s\n",
			rep.Share.ID,
			rep.ServiceID,
			displaySharePath(rep.TargetPath),
			rep.BackendCode,
			rep.Share.UsedCount,
			formatMaxUses(rep.Share.MaxUses),
			rep.Share.ExpiresAt.Local().Format("2006-01-02 15:04"),
		)
		for _, w := range rep.Warnings {
			fmt.Printf("WARN: %s\n", w)
		}
	} else {
		for _, e := range rep.Errors {
			fmt.Fprintf(os.Stderr, "FAIL: %s\n", e)
		}
	}
	if !rep.OK {
		return fmt.Errorf("share check failed (%d error(s))", len(rep.Errors))
	}
	return nil
}

func runShareRevoke(args []string) error {
	fs := flag.NewFlagSet("share revoke", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: keyway share revoke <share-id>")
	}
	id := fs.Arg(0)
	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.RevokeShareLink(id); err != nil {
		return err
	}
	_ = st.LogAudit(domain.AuditEvent{
		Action: domain.ActionShareRevoked,
		Target: id,
		Result: domain.ResultOK,
		Detail: "CLI",
	})
	fmt.Printf("Revoked share %q\n", id)
	return nil
}

func resolveShareRef(st *storage.Store, ref string) (*domain.ShareLink, error) {
	if strings.HasPrefix(ref, "sh_") {
		return st.GetShareLink(ref)
	}
	raw := extractRawShareToken(ref)
	if raw != "" {
		return st.LookupShareLinkByToken(raw)
	}
	return st.GetShareLink(ref)
}

func extractRawShareToken(ref string) string {
	ref = strings.TrimSpace(ref)
	if strings.HasPrefix(ref, "kws_") {
		return strings.SplitN(strings.SplitN(ref, "?", 2)[0], "#", 2)[0]
	}
	if idx := strings.Index(ref, "/s/"); idx >= 0 {
		rest := ref[idx+3:]
		rest = strings.SplitN(strings.SplitN(rest, "?", 2)[0], "#", 2)[0]
		rest = strings.Trim(rest, "/")
		if strings.HasPrefix(rest, "kws_") && !strings.Contains(rest, "/") {
			return rest
		}
	}
	return ""
}

// buildBackendProbeURL builds the direct upstream URL for probing targetPath on svc.
func buildBackendProbeURL(svc domain.Service, targetPath string) string {
	scheme := svc.Scheme
	if scheme == "" {
		scheme = "http"
	}
	base := fmt.Sprintf("%s://%s:%d", scheme, svc.Host, svc.Port)
	bp := strings.TrimRight(svc.BackendPath, "/")
	if targetPath == "" {
		if bp == "" {
			return base + "/"
		}
		return base + bp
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

// probeAndNormalizeShareTarget sends a lightweight HTTP GET directly to the service backend.
// If the backend redirects a path without trailing slash to "<path>/" (directory entry),
// it automatically appends "/" and verifies the normalized directory returns 2xx.
func probeAndNormalizeShareTarget(svc domain.Service, targetPath string) (string, int, error) {
	client := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: svc.InsecureSkipVerify}, //nolint:gosec // matches explicit per-service config
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	probe := func(tp string) (int, string, error) {
		u := buildBackendProbeURL(svc, tp)
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			return 0, "", err
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", err
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("Location"), nil
	}

	code, loc, err := probe(targetPath)
	if err != nil {
		return targetPath, 0, err
	}

	// Detect directory missing trailing slash (301/302/307/308 -> <path>/)
	if targetPath != "" && !strings.HasSuffix(targetPath, "/") && !strings.Contains(targetPath, "?") &&
		(code == http.StatusMovedPermanently || code == http.StatusFound || code == http.StatusTemporaryRedirect || code == http.StatusPermanentRedirect) {
		if isTrailingSlashRedirect(targetPath, loc) {
			withSlash := targetPath + "/"
			code2, _, err2 := probe(withSlash)
			if err2 == nil && code2 >= 200 && code2 < 400 {
				return withSlash, code2, nil
			}
		}
	}

	if code >= 200 && code < 400 {
		return targetPath, code, nil
	}
	return targetPath, code, fmt.Errorf("backend returned HTTP %d", code)
}

func isTrailingSlashRedirect(targetPath, location string) bool {
	if location == "" {
		return false
	}
	if u, err := url.Parse(location); err == nil && u.Path != "" {
		return u.Path == targetPath+"/" || strings.HasSuffix(u.Path, targetPath+"/")
	}
	return location == targetPath+"/" || strings.HasSuffix(location, targetPath+"/")
}

func displaySharePath(tp string) string {
	if tp == "" {
		return "/"
	}
	return tp
}

func formatMaxUses(max int) string {
	if max <= 0 {
		return "inf"
	}
	return fmt.Sprintf("%d", max)
}
