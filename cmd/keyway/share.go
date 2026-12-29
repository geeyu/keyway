package main

import (
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
)

const shareUsage = `Keyway Unified Share — expose & share internal URLs, local ports, files/dirs, or services.

Smart auto-detect (Do What I Mean):
  keyway share <http://internal:port/path> [flags]   Turn an internal URL into a /s/ guest link (or --public URL)
  keyway share <./file.html | ./dir/> [flags]        Host & share a local file or directory natively via Keyway
  keyway share <:5173 | 5173> [flags]                Expose & share a local port (local loopback or SSH tunnel)
  keyway share <service[/subpath]> [flags]           Share a registered service or subpath (e.g. reports/demo/)

Explicit Subcommands:
  keyway share url     <http(s)://host:port[/path]> [--slug /demo] [--name "..."] [--public | --access <mode>] [--ttl 24h] [--max-uses 0] [--no-check] [--no-verify] [--json]
  keyway share port    <port> [--path /sub] [--slug /demo] [--name "..."] [--public | --access <mode>] [--ttl 1h] [--max-uses 0] [--no-verify] [--json]
  keyway share file    <file_or_dir> [--slug my-doc] [--name "..."] [--public | --access <mode>] [--ttl 168h] [--max-uses 0] [--no-verify] [--json]
  keyway share service <id|slug> [--path </sub/>] [--name "..."] [--ttl 24h] [--max-uses 0] [--allow-ws] [--no-check] [--no-verify] [--json]
  keyway share create  --service <id|slug> [--path </sub/>] [--name "..."] [--ttl 24h] [--max-uses 0] [--allow-ws] [--no-check] [--no-verify] [--json]
  keyway share list    [--service <id|slug>] [--json]
  keyway share check   <share-id | share-url | kws_token> [--json]
  keyway share verify  <share-url> [relative_subpath ...]
  keyway share revoke  <share-id>
  keyway share clean   Remove expired and exhausted share links
`

var rePortTarget = regexp.MustCompile(`^:?([0-9]{1,5})$`)

// reorderFlagArgs moves flag arguments (and their values) ahead of positional arguments
// so callers can freely write either `keyway share --ttl 1h ./foo` or `keyway share ./foo --ttl 1h`.
func reorderFlagArgs(args []string, valueFlags map[string]bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flags = append(flags, a)
			if !strings.Contains(a, "=") {
				name := strings.TrimLeft(a, "-")
				if valueFlags[name] && i+1 < len(args) {
					i++
					flags = append(flags, args[i])
				}
			}
		} else {
			pos = append(pos, a)
		}
	}
	return append(flags, pos...)
}

var commonShareValueFlags = map[string]bool{
	"data-dir": true,
	"service":  true,
	"path":     true,
	"slug":     true,
	"name":     true,
	"title":    true,
	"ttl":      true,
	"max-uses": true,
	"access":   true,
	"allow-ws": true,
}

func runShareCmd(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Print(shareUsage)
		return nil
	}
	sub := args[0]
	rest := args[1:]

	switch sub {
	case "url":
		return runShareURL(rest)
	case "port":
		return runSharePort(rest)
	case "file", "static", "dir":
		return runShareFile(rest)
	case "service", "svc":
		return runShareService(rest)
	case "create", "add":
		return runShareCreate(rest)
	case "list", "ls":
		return runShareList(rest)
	case "check":
		return runShareCheck(rest)
	case "verify":
		return runShareVerify(rest)
	case "revoke", "rm", "delete":
		return runShareRevoke(rest)
	case "clean", "prune":
		return runShareClean(rest)
	default:
		// Smart auto-detect target (URL / port / local file or dir / registered service or subpath)
		return runShareSmart(args)
	}
}

// runShareSmart inspects the first non-flag positional target and routes to url / port / file / service.
func runShareSmart(args []string) error {
	reordered := reorderFlagArgs(args, commonShareValueFlags)
	// Locate first positional argument after reordered flags
	targetIdx := -1
	for i := 0; i < len(reordered); i++ {
		a := reordered[i]
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			if !strings.Contains(a, "=") && commonShareValueFlags[strings.TrimLeft(a, "-")] {
				i++
			}
			continue
		}
		targetIdx = i
		break
	}
	if targetIdx < 0 {
		return fmt.Errorf("missing share target\n\n%s", shareUsage)
	}
	target := strings.TrimSpace(reordered[targetIdx])
	flagsOnly := append([]string{}, reordered[:targetIdx]...)
	extra := reordered[targetIdx+1:]
	passArgs := append(append([]string{}, flagsOnly...), append([]string{target}, extra...)...)

	// 1. HTTP(S) URL
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
		if svcRef, subPath, ok := tryMatchGatewayProxyURL(target, extractDataDirFlag(flagsOnly)); ok {
			svcArgs := append([]string{}, flagsOnly...)
			if subPath != "" {
				svcArgs = append(svcArgs, "--path", subPath)
			}
			svcArgs = append(svcArgs, svcRef)
			return runShareService(svcArgs)
		}
		return runShareURL(passArgs)
	}

	// 2. Local port (":5173" or "5173")
	if m := rePortTarget.FindStringSubmatch(target); m != nil {
		if p, err := strconv.Atoi(m[1]); err == nil && p >= 1 && p <= 65535 {
			return runSharePort(passArgs)
		}
	}

	// 3. Explicit /p/<slug>/... proxy path -> registered service + subpath
	if strings.HasPrefix(target, domain.ProxyPrefix+"/") {
		svcRef, subPath := splitProxyPath(target)
		svcArgs := append([]string{}, flagsOnly...)
		if subPath != "" {
			svcArgs = append(svcArgs, "--path", subPath)
		}
		svcArgs = append(svcArgs, svcRef)
		return runShareService(svcArgs)
	}

	// 4. Existing local file or directory (or explicit ./ ../ path)
	if _, err := os.Stat(target); err == nil {
		return runShareFile(passArgs)
	}
	if strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") {
		return runShareFile(passArgs)
	}

	// 5. Registered service or <service>/<subpath>
	svcRef, subPath := splitServiceAndSubpath(target)
	svcArgs := append([]string{}, flagsOnly...)
	if subPath != "" {
		svcArgs = append(svcArgs, "--path", subPath)
	}
	svcArgs = append(svcArgs, svcRef)
	return runShareService(svcArgs)
}

func extractDataDirFlag(flags []string) string {
	for i := 0; i < len(flags); i++ {
		if flags[i] == "--data-dir" && i+1 < len(flags) {
			return flags[i+1]
		}
		if strings.HasPrefix(flags[i], "--data-dir=") {
			return strings.TrimPrefix(flags[i], "--data-dir=")
		}
	}
	return defaultDataDir()
}

func tryMatchGatewayProxyURL(rawURL, dataDir string) (svcRef, subPath string, ok bool) {
	u, err := url.Parse(rawURL)
	if err != nil || !strings.HasPrefix(u.Path, domain.ProxyPrefix+"/") {
		return "", "", false
	}
	st, err := storage.Open(dataDir)
	if err != nil {
		return "", "", false
	}
	defer st.Close()
	settings, _ := st.GetSettings()
	pubHost := ""
	if settings.PublicOrigin != "" {
		if pu, err := url.Parse(settings.PublicOrigin); err == nil {
			pubHost = strings.ToLower(pu.Host)
		}
	}
	reqHost := strings.ToLower(u.Host)
	if pubHost != "" && reqHost == pubHost {
		s, p := splitProxyPath(u.Path)
		if u.RawQuery != "" {
			p += "?" + u.RawQuery
		}
		return s, p, true
	}
	return "", "", false
}

func splitProxyPath(p string) (svcSlug, subPath string) {
	rest := strings.TrimPrefix(p, domain.ProxyPrefix+"/")
	return splitServiceAndSubpath(rest)
}

func splitServiceAndSubpath(raw string) (svcRef, subPath string) {
	trimmed := strings.TrimPrefix(strings.TrimSpace(raw), "/")
	idx := strings.IndexByte(trimmed, '/')
	if idx < 0 {
		return trimmed, ""
	}
	return trimmed[:idx], trimmed[idx:]
}

type unifiedShareResult struct {
	Mode        string            `json:"mode"` // "share_link" or "public_url"
	Kind        string            `json:"kind"` // "url", "port", "file", "service"
	ServiceID   string            `json:"service_id"`
	ServiceName string            `json:"service_name"`
	ServicePath string            `json:"service_path"`
	AccessMode  domain.AccessMode `json:"access_mode"`
	TargetPath  string            `json:"target_path"`
	Share       *domain.ShareLink `json:"share,omitempty"`
	RawToken    string            `json:"raw_token,omitempty"`
	ShareURL    string            `json:"share_url,omitempty"`
	PublicURL   string            `json:"public_url,omitempty"`
	TargetURL   string            `json:"target_url"`
	Verified    string            `json:"verified"`
}

func emitUnifiedShareResult(res unifiedShareResult, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(res)
	}
	fmt.Printf("[keyway share] OK  mode=%s  service=%s (%s)  access=%s  verified=%s\n",
		res.Mode, res.ServiceID, res.ServiceName, res.AccessMode, res.Verified)
	if res.ShareURL != "" {
		fmt.Printf("  公网免登链接: %s\n", res.ShareURL)
	}
	if res.PublicURL != "" {
		fmt.Printf("  公开直达地址: %s\n", res.PublicURL)
	}
	fmt.Printf("  网关目标路径: %s  (scope=%q)\n", res.TargetURL, displaySharePath(res.TargetPath))
	if res.Share != nil {
		fmt.Printf("  分享编号/期限: id=%s  expires=%s  max_uses=%s\n",
			res.Share.ID,
			res.Share.ExpiresAt.Local().Format("2006-01-02 15:04:05"),
			formatMaxUses(res.Share.MaxUses),
		)
	}
	return nil
}

// ---- keyway share url <http(s)://internal-host:port[/path]> ----

func runShareURL(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share url", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	slug := fs.String("slug", "", "Custom gateway path slug when creating a new route (e.g. /demo)")
	name := fs.String("name", "", "Display name / remark")
	publicFlag := fs.Bool("public", false, "Expose as permanent public URL (/p/<slug>/...) without token")
	accessStr := fs.String("access", "", "Access mode for newly created route: private | lan | lan_only | public")
	ttlStr := fs.String("ttl", "24h", "Temporary /s/<token> share link lifetime")
	maxUses := fs.Int("max-uses", 0, "Max redemptions for /s/<token> (0 = unlimited)")
	allowWS := fs.Bool("allow-ws", true, "Allow WebSocket upgrade")
	noCheck := fs.Bool("no-check", false, "Skip backend pre-flight reachability probe")
	noVerify := fs.Bool("no-verify", false, "Skip post-creation live HTTP verification")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: keyway share url <http(s)://internal-host:port[/path]> [flags]")
	}
	rawURL := strings.TrimSpace(fs.Arg(0))
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid internal URL %q (expected http://host:port[/path])", rawURL)
	}

	host := u.Hostname()
	port := 80
	if u.Scheme == "https" {
		port = 443
	}
	if ps := u.Port(); ps != "" {
		p, perr := strconv.Atoi(ps)
		if perr != nil || p < 1 || p > 65535 {
			return fmt.Errorf("invalid port %q in URL %q", ps, rawURL)
		}
		port = p
	}
	if err := domain.ValidateHost(host); err != nil {
		return fmt.Errorf("cannot share non-internal URL %q: %w", rawURL, err)
	}

	reqSubPath := u.Path
	if reqSubPath == "/" {
		reqSubPath = ""
	}
	if u.RawQuery != "" {
		if reqSubPath == "" {
			reqSubPath = "/?" + u.RawQuery
		} else {
			reqSubPath += "?" + u.RawQuery
		}
	}

	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	// Check whether a matching service already exists for scheme://host:port
	existing, err := st.FindServiceByBackend(u.Scheme, host, port, u.Path)
	if err != nil {
		return err
	}

	var svc domain.Service
	var shareTargetPath string
	routeCreated := false

	// Security invariant: if --public is requested for a subpath of an existing NON-public
	// hub service (like report-hub), do NOT flip the entire hub to public; register a narrow
	// dedicated service scoped only to that subpath (or if it's already public, reuse it).
	canReuse := existing != nil && (*slug == "" || domain.NormalizePath(*slug) == existing.Path) &&
		(!*publicFlag || existing.EffectiveAccessMode() == domain.AccessPublic || reqSubPath == "")

	if canReuse {
		svc = *existing
		shareTargetPath = reqSubPath
		if svc.BackendPath != "" && strings.HasPrefix(shareTargetPath, svc.BackendPath) {
			shareTargetPath = strings.TrimPrefix(shareTargetPath, svc.BackendPath)
		}
		if *publicFlag && svc.EffectiveAccessMode() != domain.AccessPublic {
			pub := domain.AccessPublic
			updated, uerr := st.UpdateService(svc.ID, domain.ServicePatch{AccessMode: &pub}, nil)
			if uerr != nil {
				return uerr
			}
			svc = updated
			routeCreated = true
		}
	} else {
		mode := domain.AccessPrivate
		if *publicFlag {
			mode = domain.AccessPublic
		} else if strings.TrimSpace(*accessStr) != "" {
			am, aerr := domain.ValidateAccessMode(domain.AccessMode(*accessStr))
			if aerr != nil {
				return aerr
			}
			mode = am
		}
		dispName := strings.TrimSpace(*name)
		if dispName == "" {
			dispName = fmt.Sprintf("Share %s:%d", host, port)
		}
		svcPath := strings.TrimSpace(*slug)
		if svcPath == "" {
			svcPath = fmt.Sprintf("/share-%d", port)
		}
		// For dedicated --public subpath mount, lock BackendPath to that subpath so sibling routes stay private.
		// Preserve trailing "/" (and auto-detect directory redirects) so directory backends never loop 301->301.
		backendMount := ""
		if *publicFlag && u.Path != "" && u.Path != "/" {
			backendMount = u.Path
			if !strings.HasSuffix(backendMount, "/") && !*noCheck {
				probeSvc := domain.Service{Scheme: u.Scheme, Host: host, Port: port}
				if norm, _, perr := probeAndNormalizeShareTarget(probeSvc, backendMount); perr == nil && norm != "" {
					backendMount = norm
				}
			}
			shareTargetPath = ""
		} else {
			shareTargetPath = reqSubPath
		}
		added, aerr := st.AddService(domain.Service{
			ID:          strings.TrimPrefix(domain.NormalizePath(svcPath), "/"),
			Name:        dispName,
			Scheme:      u.Scheme,
			Host:        host,
			Port:        port,
			Path:        svcPath,
			BackendPath: backendMount,
			AccessMode:  mode,
			WebSocket:   *allowWS,
			Category:    "临时分享",
		}, nil)
		if aerr != nil {
			// If auto-generated slug collided, let AddService pick a unique suffix
			if strings.TrimSpace(*slug) == "" {
				added, aerr = st.AddService(domain.Service{
					Name:        dispName,
					Scheme:      u.Scheme,
					Host:        host,
					Port:        port,
					BackendPath: backendMount,
					AccessMode:  mode,
					WebSocket:   *allowWS,
					Category:    "临时分享",
				}, nil)
			}
			if aerr != nil {
				return aerr
			}
		}
		svc = added
		routeCreated = true
	}

	return finalizeUnifiedShare(st, finalizeShareOpts{
		kind:         "url",
		svc:          svc,
		targetPath:   shareTargetPath,
		name:         strings.TrimSpace(*name),
		publicMode:   *publicFlag,
		ttlStr:       *ttlStr,
		maxUses:      *maxUses,
		allowWS:      *allowWS,
		noCheck:      *noCheck,
		noVerify:     *noVerify,
		asJSON:       *asJSON,
		routeCreated: routeCreated,
	})
}

// ---- keyway share port <local_port> ----

func runSharePort(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share port", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	subPath := fs.String("path", "", "Optional subpath on the local port (e.g. /demo)")
	slug := fs.String("slug", "", "Custom gateway route slug (e.g. /demo)")
	name := fs.String("name", "", "Display name / remark")
	publicFlag := fs.Bool("public", false, "Expose as permanent public URL (/p/<slug>/) without token")
	accessStr := fs.String("access", "private", "Access mode: private | lan | lan_only | public")
	ttlStr := fs.String("ttl", "1h", "Temporary /s/<token> share link lifetime")
	maxUses := fs.Int("max-uses", 0, "Max redemptions (0 = unlimited)")
	noCheck := fs.Bool("no-check", false, "Skip backend pre-flight reachability probe")
	noVerify := fs.Bool("no-verify", false, "Skip live HTTP verification")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: keyway share port <port> [--slug /demo] [--ttl 1h | --public]")
	}
	rawPort := strings.TrimPrefix(strings.TrimSpace(fs.Arg(0)), ":")
	port, err := strconv.Atoi(rawPort)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid port %q", fs.Arg(0))
	}

	// On a remote laptop (remote.json or KEYWAY_SSH_HOST configured), seamlessly delegate to `keyway expose` SSH tunnel.
	if !shouldRunLocallyOnGatewayHost() && (strings.TrimSpace(os.Getenv("KEYWAY_SSH_HOST")) != "" || fileExists(remoteConfigPath())) {
		exposeArgs := []string{strconv.Itoa(port)}
		if *slug != "" {
			exposeArgs = append(exposeArgs, "--path", *slug)
		}
		if *name != "" {
			exposeArgs = append(exposeArgs, "--name", *name)
		}
		if *publicFlag {
			exposeArgs = append(exposeArgs, "--access", "public")
		} else {
			exposeArgs = append(exposeArgs, "--access", *accessStr, "--share", *ttlStr)
			if *maxUses > 0 {
				exposeArgs = append(exposeArgs, "--max-uses", strconv.Itoa(*maxUses))
			}
		}
		return runExposeCmd(exposeArgs)
	}

	// On the gateway server itself: share loopback http://127.0.0.1:<port><subpath> directly.
	targetURL := fmt.Sprintf("http://127.0.0.1:%d%s", port, *subPath)
	urlArgs := []string{
		"--data-dir", *dataDir,
		"--ttl", *ttlStr,
		"--max-uses", strconv.Itoa(*maxUses),
		"--access", *accessStr,
	}
	if *slug != "" {
		urlArgs = append(urlArgs, "--slug", *slug)
	}
	if *name != "" {
		urlArgs = append(urlArgs, "--name", *name)
	}
	if *publicFlag {
		urlArgs = append(urlArgs, "--public")
	}
	if *noCheck {
		urlArgs = append(urlArgs, "--no-check")
	}
	if *noVerify {
		urlArgs = append(urlArgs, "--no-verify")
	}
	if *asJSON {
		urlArgs = append(urlArgs, "--json")
	}
	urlArgs = append(urlArgs, targetURL)
	return runShareURL(urlArgs)
}

// ---- keyway share file <local_file_or_dir> ----

func runShareFile(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share file", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	slug := fs.String("slug", "", "Gateway route slug (defaults to file/directory name)")
	name := fs.String("name", "", "Display name / remark")
	publicFlag := fs.Bool("public", false, "Expose as permanent public URL (/p/<slug>/) without token")
	accessStr := fs.String("access", "", "Access mode: private | lan | lan_only | public")
	ttlStr := fs.String("ttl", "168h", "Temporary /s/<token> share link lifetime")
	maxUses := fs.Int("max-uses", 0, "Max redemptions (0 = unlimited)")
	noVerify := fs.Bool("no-verify", false, "Skip live HTTP verification")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: keyway share file <local_file_or_dir> [--slug <name>] [--ttl 168h | --public]")
	}
	rawPath := strings.TrimSpace(fs.Arg(0))
	absPath, err := filepath.Abs(rawPath)
	if err != nil {
		return err
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return fmt.Errorf("local file/directory not found: %w", err)
	}
	if info.IsDir() {
		if _, idxErr := os.Stat(filepath.Join(absPath, "index.html")); idxErr != nil {
			fmt.Fprintf(os.Stderr, "[keyway] note: directory %s has no index.html; direct subfile paths will still be served\n", absPath)
		}
	}

	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	mode := domain.AccessPrivate
	if *publicFlag {
		mode = domain.AccessPublic
	} else if strings.TrimSpace(*accessStr) != "" {
		am, aerr := domain.ValidateAccessMode(domain.AccessMode(*accessStr))
		if aerr != nil {
			return aerr
		}
		mode = am
	}

	baseName := filepath.Base(absPath)
	dispName := strings.TrimSpace(*name)
	if dispName == "" {
		dispName = baseName
	}

	wantSlug := strings.TrimSpace(*slug)
	if wantSlug == "" {
		stem := strings.TrimSuffix(baseName, filepath.Ext(baseName))
		if stem == "" {
			stem = baseName
		}
		wantSlug = "/" + domain.SlugifyName(stem)
	} else {
		wantSlug = domain.NormalizePath(wantSlug)
	}

	// Reuse existing static service pointing to this exact path OR update existing static service on wantSlug.
	var svc domain.Service
	routeChanged := false
	existing, err := st.FindServiceByBackend(domain.SchemeStatic, "local", 0, absPath)
	if err != nil {
		return err
	}
	if existing != nil && (*slug == "" || existing.Path == wantSlug) {
		svc = *existing
		if *publicFlag && svc.EffectiveAccessMode() != domain.AccessPublic {
			pub := domain.AccessPublic
			updated, uerr := st.UpdateService(svc.ID, domain.ServicePatch{AccessMode: &pub}, nil)
			if uerr != nil {
				return uerr
			}
			svc = updated
			routeChanged = true
		}
	} else {
		// Check if wantSlug already belongs to a static service we can cleanly update
		if byPath, perr := st.ResolveService(wantSlug); perr == nil && byPath != nil && byPath.Scheme == domain.SchemeStatic && *slug != "" {
			patch := domain.ServicePatch{
				BackendPath: &absPath,
				AccessMode:  &mode,
				Name:        &dispName,
			}
			updated, uerr := st.UpdateService(byPath.ID, patch, nil)
			if uerr != nil {
				return uerr
			}
			svc = updated
			routeChanged = true
		} else {
			added, aerr := st.AddService(domain.Service{
				ID:          strings.TrimPrefix(wantSlug, "/"),
				Name:        dispName,
				Scheme:      domain.SchemeStatic,
				BackendPath: absPath,
				Path:        wantSlug,
				AccessMode:  mode,
				WebSocket:   false,
				Category:    "静态分享",
			}, nil)
			if aerr != nil && strings.TrimSpace(*slug) == "" {
				added, aerr = st.AddService(domain.Service{
					Name:        dispName,
					Scheme:      domain.SchemeStatic,
					BackendPath: absPath,
					AccessMode:  mode,
					WebSocket:   false,
					Category:    "静态分享",
				}, nil)
			}
			if aerr != nil {
				return aerr
			}
			svc = added
			routeChanged = true
		}
	}

	return finalizeUnifiedShare(st, finalizeShareOpts{
		kind:         "file",
		svc:          svc,
		targetPath:   "",
		name:         dispName,
		publicMode:   *publicFlag,
		ttlStr:       *ttlStr,
		maxUses:      *maxUses,
		allowWS:      false,
		noCheck:      true, // already verified local file/dir via os.Stat
		noVerify:     *noVerify,
		asJSON:       *asJSON,
		routeCreated: routeChanged,
	})
}

// ---- keyway share service <id|slug> [--path </sub/>] ----

func runShareService(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share service", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	serviceRef := fs.String("service", "", "Target service ID or proxy path slug")
	targetPath := fs.String("path", "", "Optional subpath within service (e.g. /my-report/ or /report.html)")
	name := fs.String("name", "", "Optional remark")
	publicFlag := fs.Bool("public", false, "Switch target service to public mode (whole service only) and return public URL")
	ttlStr := fs.String("ttl", "24h", "Share link lifetime (e.g. 15m, 1h, 24h, 168h)")
	maxUses := fs.Int("max-uses", 0, "Max redemptions (0 = unlimited)")
	allowWS := fs.Bool("allow-ws", true, "Allow WebSocket upgrade")
	noCheck := fs.Bool("no-check", false, "Skip backend pre-flight reachability probe")
	noVerify := fs.Bool("no-verify", false, "Skip live HTTP verification")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*serviceRef) == "" && fs.NArg() > 0 {
		*serviceRef = fs.Arg(0)
	}
	if strings.TrimSpace(*serviceRef) == "" {
		return fmt.Errorf("usage: keyway share service <id|slug> [--path </sub/>] [--ttl 24h] [--max-uses 0]")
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

	routeUpdated := false
	if *publicFlag {
		if strings.TrimSpace(*targetPath) != "" && strings.TrimSpace(*targetPath) != "/" && svc.EffectiveAccessMode() != domain.AccessPublic {
			return fmt.Errorf("refusing to make entire service %q public for a subpath share; omit --public to mint a path-scoped /s/<token> link", svc.ID)
		}
		if svc.EffectiveAccessMode() != domain.AccessPublic {
			pub := domain.AccessPublic
			updated, uerr := st.UpdateService(svc.ID, domain.ServicePatch{AccessMode: &pub}, nil)
			if uerr != nil {
				return uerr
			}
			*svc = updated
			routeUpdated = true
		}
	}

	return finalizeUnifiedShare(st, finalizeShareOpts{
		kind:         "service",
		svc:          *svc,
		targetPath:   *targetPath,
		name:         strings.TrimSpace(*name),
		publicMode:   *publicFlag,
		ttlStr:       *ttlStr,
		maxUses:      *maxUses,
		allowWS:      *allowWS && svc.Scheme != domain.SchemeStatic,
		noCheck:      *noCheck || svc.Scheme == domain.SchemeStatic,
		noVerify:     *noVerify,
		asJSON:       *asJSON,
		routeCreated: routeUpdated,
	})
}

// runShareCreate preserves 100% backward compatibility for `keyway share create --service ...`.
func runShareCreate(args []string) error {
	return runShareService(args)
}

type finalizeShareOpts struct {
	kind         string
	svc          domain.Service
	targetPath   string
	name         string
	publicMode   bool
	ttlStr       string
	maxUses      int
	allowWS      bool
	noCheck      bool
	noVerify     bool
	asJSON       bool
	routeCreated bool
}

func finalizeUnifiedShare(st *storage.Store, opts finalizeShareOpts) error {
	normPath, err := domain.NormalizeShareTargetPath(opts.targetPath, domain.ProxyPrefix+opts.svc.Path)
	if err != nil {
		return err
	}

	if !opts.noCheck && opts.svc.Scheme != domain.SchemeStatic {
		normalized, probeStatus, probeErr := probeAndNormalizeShareTarget(opts.svc, normPath)
		if probeErr != nil {
			return fmt.Errorf("backend pre-flight check failed for %s%s (%w); fix target path or pass --no-check", opts.svc.ID, normPath, probeErr)
		}
		if normalized != normPath {
			fmt.Fprintf(os.Stderr, "[keyway] normalized directory share path: %q -> %q (backend %d)\n", normPath, normalized, probeStatus)
			normPath = normalized
		}
	}

	settings, _ := st.GetSettings()
	origin := strings.TrimRight(settings.PublicOrigin, "/")
	proxyDest := domain.BuildShareRedirectURL(domain.ProxyPrefix+opts.svc.Path, normPath)
	targetURL := proxyDest
	if origin != "" {
		targetURL = origin + proxyDest
	}

	// Permanent public URL mode (--public)
	if opts.publicMode {
		verified := "skipped"
		if !opts.noVerify && origin != "" {
			if opts.routeCreated {
				time.Sleep(2200 * time.Millisecond)
			}
			if err := verifyPublicHTTP(targetURL, nil); err != nil {
				return fmt.Errorf("public URL verification failed for %s: %w", targetURL, err)
			}
			verified = "public_http_200"
		}
		return emitUnifiedShareResult(unifiedShareResult{
			Mode:        "public_url",
			Kind:        opts.kind,
			ServiceID:   opts.svc.ID,
			ServiceName: opts.svc.Name,
			ServicePath: opts.svc.Path,
			AccessMode:  opts.svc.EffectiveAccessMode(),
			TargetPath:  normPath,
			PublicURL:   targetURL,
			TargetURL:   targetURL,
			Verified:    verified,
		}, opts.asJSON)
	}

	// Scoped temporary share link mode (/s/<token>)
	ttl, err := time.ParseDuration(strings.TrimSpace(opts.ttlStr))
	if err != nil || ttl <= 0 {
		return fmt.Errorf("invalid --ttl %q (use e.g. 15m, 1h, 24h, 168h)", opts.ttlStr)
	}
	link, raw, err := st.CreateShareLinkWithPath(opts.svc.ID, opts.name, normPath, opts.allowWS, opts.maxUses, ttl)
	if err != nil {
		return err
	}
	shareURL := "/s/" + raw
	if origin != "" {
		shareURL = origin + shareURL
	}

	_ = st.LogAudit(domain.AuditEvent{
		Action: domain.ActionShareCreated,
		Target: link.ServiceID,
		Result: domain.ResultOK,
		Detail: fmt.Sprintf("CLI(%s) id=%s path=%q ttl=%s max_uses=%d", opts.kind, link.ID, link.TargetPath, ttl, link.MaxUses),
	})

	verified := "skipped"
	if !opts.noVerify {
		if opts.routeCreated {
			time.Sleep(2200 * time.Millisecond)
		}
		if opts.maxUses == 0 && origin != "" {
			// Wait briefly for gateway hot-sync only if needed; SQLite share_links queries live directly!
			if err := verifyPublicHTTP(shareURL, nil); err != nil {
				if !opts.routeCreated {
					// Retry once after SQLite data_version tick in case service was just added
					time.Sleep(2200 * time.Millisecond)
					err = verifyPublicHTTP(shareURL, nil)
				}
				if err != nil {
					return fmt.Errorf("share created (id=%s) but public verification failed on %s: %w", link.ID, shareURL, err)
				}
			}
			verified = "public_http_200"
		} else {
			verified = "checked_no_consume"
		}
	}

	return emitUnifiedShareResult(unifiedShareResult{
		Mode:        "share_link",
		Kind:        opts.kind,
		ServiceID:   opts.svc.ID,
		ServiceName: opts.svc.Name,
		ServicePath: opts.svc.Path,
		AccessMode:  opts.svc.EffectiveAccessMode(),
		TargetPath:  link.TargetPath,
		Share:       &link,
		RawToken:    raw,
		ShareURL:    shareURL,
		TargetURL:   targetURL,
		Verified:    verified,
	}, opts.asJSON)
}

// ---- keyway share list / check / verify / revoke / clean ----

func runShareList(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share list", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	serviceRef := fs.String("service", "", "Filter by service ID or path slug")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*serviceRef) == "" && fs.NArg() > 0 {
		*serviceRef = fs.Arg(0)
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
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%v\t%s\n",
			sh.ID, sh.ServiceID, displaySharePath(sh.TargetPath), sh.Name, uses, sh.AllowWS, sh.ExpiresAt.Local().Format("2006-01-02 15:04"))
	}
	return tw.Flush()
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
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share check", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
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

	if svc.Scheme == domain.SchemeStatic {
		if _, statErr := os.Stat(svc.BackendPath); statErr != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("static path missing: %s", svc.BackendPath))
		} else {
			rep.BackendCode = http.StatusOK
		}
	} else {
		norm, code, probeErr := probeAndNormalizeShareTarget(*svc, link.TargetPath)
		rep.BackendCode = code
		if probeErr != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("backend check failed: %v", probeErr))
		} else if norm != link.TargetPath {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("directory path %q redirects to %q; recreate with trailing slash so nested sub-assets are allowed", link.TargetPath, norm))
		}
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

func runShareVerify(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share verify", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: keyway share verify <share-or-public-url> [relative_subpath ...]")
	}
	targetURL := strings.TrimSpace(fs.Arg(0))
	subpaths := fs.Args()[1:]
	if err := verifyPublicHTTP(targetURL, subpaths); err != nil {
		return err
	}
	fmt.Printf("VERIFY PASS: %s (%d sub-asset(s) checked)\n", targetURL, len(subpaths))
	return nil
}

// verifyPublicHTTP performs a real HTTP client check (with Cookie Jar following 302s)
// verifying status 200, no login/scope-denied page, and optional nested subpaths.
func verifyPublicHTTP(targetURL string, subpaths []string) error {
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Timeout: 10 * time.Second,
		Jar:     jar,
	}
	req, err := http.NewRequest(http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,*/*")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d at %s", resp.StatusCode, resp.Request.URL.String())
	}
	finalPath := resp.Request.URL.Path
	if finalPath == "/login" || strings.HasPrefix(finalPath, "/login/") {
		return fmt.Errorf("redirected to login page (%s); share link did not grant access", resp.Request.URL.String())
	}
	bodyStr := string(bodyBytes)
	if strings.Contains(bodyStr, "当前临时分享会话无权访问此路径") || strings.Contains(bodyStr, "该临时分享链接仅授权访问指定页面") {
		return fmt.Errorf("hit share scope 403 page at %s", resp.Request.URL.String())
	}

	if len(subpaths) > 0 {
		base := *resp.Request.URL
		base.RawQuery = ""
		base.Fragment = ""
		if !strings.HasSuffix(base.Path, "/") {
			base.Path += "/"
		}
		for _, rel := range subpaths {
			relRef, perr := url.Parse(strings.TrimPrefix(rel, "/"))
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

func runShareRevoke(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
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

func runShareClean(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share clean", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()
	n, err := st.PruneShareLinks()
	if err != nil {
		return err
	}
	fmt.Printf("Cleaned %d expired/exhausted share link(s)\n", n)
	return nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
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

// probeAndNormalizeShareTarget sends a lightweight HTTP GET directly to the service backend.
// If the backend redirects a path without trailing slash to "<path>/" (directory entry),
// it automatically appends "/" and verifies the normalized directory returns 2xx.
func probeAndNormalizeShareTarget(svc domain.Service, targetPath string) (string, int, error) {
	client := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: svc.InsecureSkipVerify}, //nolint:gosec // matches explicit per-service config
			DialContext: (&net.Dialer{
				Timeout: 2 * time.Second,
			}).DialContext,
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
