package main

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
	"github.com/geeyu/keyway/internal/sysports"
)

const shareUsage = `Usage:
  # 1. Smart DWIM — auto-detects internal URL, local file/dir, local port, or service/subpath
  keyway share <target> [flags]

  Examples:
    keyway share ./showcase/                                    Native static dir -> secret /s/kws_.../ (7d, readonly)
    keyway share ./summary.html --slug summary --permanent      Native static file -> permanent /s/summary/
    keyway share http://127.0.0.1:8899/my-report/               Direct internal URL proxy -> /s/kws_.../
    keyway share http://10.0.0.5:3000/dash --slug dash --permanent
    keyway share ./plan/ --slug q3-plan --passcode auto         Passcode-protected share (auto-generates 6-char code)
    keyway share :5173 --lan --ttl 24h --writable               LAN-only interactive share (public edge returns 403)
    keyway share ./incident.html --once                         Burn-after-reading (1h, max-uses=1, readonly)
    keyway share reports/my-report/ --ttl 7d                    Registered service subpath share

  # 2. Explicit subcommands
  keyway share url     <http://internal:port/path> [flags]      Direct proxy share for any internal URL
  keyway share file    <local_file_or_dir>         [flags]      Native static file/dir share (aliases: static, dir)
  keyway share port    <port> [--path /sub]        [flags]      Local port share (loopback proxy or remote SSH tunnel)
  keyway share service <id|slug> [--path </sub/>]  [flags]      Registered service/subpath share (aliases: svc, create)

  # 3. Lifecycle, check & live verification
  keyway share list    [--service <id|slug>] [--json]
  keyway share check   <share-id | share-url | slug | token> [--json]
  keyway share verify  <share-url> [--passcode <code>] [relative_subpath ...]
  keyway share revoke  <share-id | slug>
  keyway share clean

Common flags:
  --slug <name>               Custom readable key (/s/<slug>/); omit for random high-entropy secret link
  --name <label>              Display title / remark
  --network public|lan        Reachable network scope (default: public; shorthands: --public, --lan)
  --passcode <code|auto>      Require passcode to unlock (4-64 chars or "auto"; alias: --password)
  --ttl <dur>                 Lifetime (e.g. 15m, 1h, 24h, 7d, 30d, 365d, 0/never; default: 7d)
  --permanent                 Never expire (equivalent to --ttl 0)
  --max-uses <N>              Max distinct visitor sessions (0 = unlimited; shorthand: --once)
  --cap <mode>                readonly (default) | interactive | realtime (shorthands: --readonly, --writable, --realtime)
  --no-check                  Skip pre-flight upstream reachability probe
  --no-verify                 Skip post-create live HTTP verification
  --json                      Output machine-readable JSON
`

var commonShareValueFlags = map[string]bool{
	"--data-dir": true,
	"--service":  true,
	"--path":     true,
	"--slug":     true,
	"--name":     true,
	"--network":  true,
	"--passcode": true,
	"--password": true,
	"--ttl":      true,
	"--max-uses": true,
	"--cap":      true,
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
	case "service", "svc", "create":
		return runShareService(rest)
	case "list", "ls":
		return runShareList(rest)
	case "check", "inspect":
		return runShareCheck(rest)
	case "verify", "test":
		return runShareVerify(rest)
	case "revoke", "rm", "delete":
		return runShareRevoke(rest)
	case "clean", "prune":
		return runShareClean(rest)
	default:
		if strings.HasPrefix(sub, "-") {
			if extractFlagValue(args, "--service") != "" {
				return runShareService(args)
			}
			// Flags placed before the positional target (e.g. `keyway share --permanent ./file.html`)
			reordered := reorderFlagArgs(args, commonShareValueFlags)
			if posIdx := firstPositionalIndex(reordered, commonShareValueFlags); posIdx >= 0 {
				smartArgs := make([]string, 0, len(reordered))
				smartArgs = append(smartArgs, reordered[posIdx])
				smartArgs = append(smartArgs, reordered[:posIdx]...)
				smartArgs = append(smartArgs, reordered[posIdx+1:]...)
				return runShareSmart(smartArgs)
			}
			return runShareService(args)
		}
		return runShareSmart(args)
	}
}

// runShareSmart auto-detects target kind:
//   - http:// / https:// matching configured PublicOrigin /p/<slug>... -> share service
//   - http:// / https:// internal URL -> share url (direct upstream proxy share)
//   - :5173 or 5173 -> share port
//   - existing local file or directory -> share file (native static hosting share)
//   - <service-id|slug>[/subpath] -> share service
func runShareSmart(args []string) error {
	target := strings.TrimSpace(args[0])
	rest := args[1:]

	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
		if svcRef, subPath, ok := tryExtractGatewayProxyURL(target, rest); ok {
			fwd := append([]string{"--service", svcRef}, rest...)
			if subPath != "" {
				fwd = append(fwd, "--path", subPath)
			}
			return runShareService(fwd)
		}
		return runShareURL(args)
	}

	if port, ok := parsePortShorthand(target); ok {
		fwd := append([]string{strconv.Itoa(port)}, rest...)
		return runSharePort(fwd)
	}

	if _, err := os.Stat(target); err == nil {
		return runShareFile(args)
	}

	trimmed := strings.TrimPrefix(target, "/")
	if idx := strings.IndexByte(trimmed, '/'); idx > 0 {
		svcPart := trimmed[:idx]
		subPart := trimmed[idx:]
		fwd := append([]string{"--service", svcPart, "--path", subPart}, rest...)
		return runShareService(fwd)
	}
	return runShareService(append([]string{"--service", trimmed}, rest...))
}

type shareCommonFlags struct {
	dataDir     string
	slug        string
	name        string
	network     string
	lanFlag     bool
	publicFlag  bool
	passcode    string
	password    string
	ttlStr      string
	permanent   bool
	maxUses     int
	once        bool
	capStr      string
	readonly    bool
	writable    bool
	realtime    bool
	allowWS     bool
	noCheck     bool
	noVerify    bool
	asJSON      bool
	ttlSet      bool
	capExplicit bool
}

func registerShareCommonFlags(fs *flag.FlagSet, defaultTTL string) *shareCommonFlags {
	f := &shareCommonFlags{}
	fs.StringVar(&f.dataDir, "data-dir", defaultDataDir(), "Data directory")
	fs.StringVar(&f.slug, "slug", "", "Custom share slug (/s/<slug>/)")
	fs.StringVar(&f.name, "name", "", "Display name / remark")
	fs.StringVar(&f.network, "network", "", "Network scope: public | lan")
	fs.BoolVar(&f.lanFlag, "lan", false, "Restrict share to direct LAN/mesh access only (public -> 403)")
	fs.BoolVar(&f.publicFlag, "public", false, "Allow both public domain and LAN access (default)")
	fs.StringVar(&f.passcode, "passcode", "", "Require passcode to unlock (4-64 chars or 'auto')")
	fs.StringVar(&f.password, "password", "", "Alias for --passcode")
	fs.StringVar(&f.ttlStr, "ttl", defaultTTL, "Share lifetime (e.g. 15m, 1h, 24h, 7d, 30d, 0/never)")
	fs.BoolVar(&f.permanent, "permanent", false, "Never expire (same as --ttl 0)")
	fs.IntVar(&f.maxUses, "max-uses", 0, "Max distinct visitor sessions (0 = unlimited)")
	fs.BoolVar(&f.once, "once", false, "Burn-after-reading (--max-uses 1, defaults --ttl 1h)")
	fs.StringVar(&f.capStr, "cap", "", "Capability: readonly | interactive | realtime")
	fs.BoolVar(&f.readonly, "readonly", false, "Read-only GET/HEAD/OPTIONS only (default)")
	fs.BoolVar(&f.writable, "writable", false, "Allow HTTP write methods (POST/PUT/PATCH/DELETE)")
	fs.BoolVar(&f.realtime, "realtime", false, "Allow HTTP writes + WebSocket upgrades")
	fs.BoolVar(&f.allowWS, "allow-ws", false, "Alias for --realtime")
	fs.BoolVar(&f.noCheck, "no-check", false, "Skip upstream pre-flight reachability probe")
	fs.BoolVar(&f.noVerify, "no-verify", false, "Skip post-create live HTTP verification")
	fs.BoolVar(&f.asJSON, "json", false, "Output JSON")
	return f
}

func (f *shareCommonFlags) resolve(fs *flag.FlagSet) (
	netMode domain.ShareNetwork,
	capMode domain.ShareCapability,
	passcode string,
	generatedPasscode string,
	ttl time.Duration,
	maxUses int,
	err error,
) {
	fs.Visit(func(fl *flag.Flag) {
		if fl.Name == "ttl" {
			f.ttlSet = true
		}
		if fl.Name == "cap" || fl.Name == "readonly" || fl.Name == "writable" || fl.Name == "realtime" || fl.Name == "allow-ws" {
			f.capExplicit = true
		}
	})

	// Network
	netVal := strings.TrimSpace(f.network)
	if f.lanFlag && f.publicFlag {
		return "", "", "", "", 0, 0, fmt.Errorf("cannot specify both --lan and --public")
	}
	if f.lanFlag {
		netVal = string(domain.ShareNetworkLAN)
	} else if f.publicFlag && netVal == "" {
		netVal = string(domain.ShareNetworkPublic)
	}
	netMode, err = domain.ValidateShareNetwork(domain.ShareNetwork(netVal))
	if err != nil {
		return "", "", "", "", 0, 0, err
	}

	// Capability
	capVal := strings.TrimSpace(f.capStr)
	if capVal == "" {
		switch {
		case f.realtime || f.allowWS:
			capVal = string(domain.ShareCapRealtime)
		case f.writable:
			capVal = string(domain.ShareCapInteractive)
		default:
			capVal = string(domain.ShareCapReadOnly)
		}
	}
	capMode, err = domain.ValidateShareCapability(domain.ShareCapability(capVal))
	if err != nil {
		return "", "", "", "", 0, 0, err
	}

	// Passcode
	pc := strings.TrimSpace(f.passcode)
	if pc == "" {
		pc = strings.TrimSpace(f.password)
	}
	if strings.EqualFold(pc, "auto") {
		code, gerr := generateCLISharePasscode(6)
		if gerr != nil {
			return "", "", "", "", 0, 0, gerr
		}
		pc = code
		generatedPasscode = code
	}

	// Max uses & once
	maxUses = f.maxUses
	if f.once && maxUses == 0 {
		maxUses = 1
	}

	// TTL
	if f.permanent {
		ttl = 0
	} else {
		rawTTL := strings.TrimSpace(f.ttlStr)
		if f.once && !f.ttlSet {
			rawTTL = "1h"
		}
		d, derr := parseShareDuration(rawTTL)
		if derr != nil {
			return "", "", "", "", 0, 0, derr
		}
		ttl = d
	}

	return netMode, capMode, pc, generatedPasscode, ttl, maxUses, nil
}

// ---- keyway share url <http://internal:port/path> ----

func runShareURL(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share url", flag.ContinueOnError)
	cf := registerShareCommonFlags(fs, "7d")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: keyway share url <http://internal:port/path> [--slug <name>] [--ttl 7d | --permanent] [--passcode <code|auto>] [--lan]")
	}
	rawURL := strings.TrimSpace(fs.Arg(0))
	validatedURL, err := domain.ValidateShareUpstreamURL(rawURL, nil)
	if err != nil {
		return err
	}

	netMode, capMode, passcode, genPasscode, ttl, maxUses, err := cf.resolve(fs)
	if err != nil {
		return err
	}

	// Pre-flight upstream probe: verify reachability and auto-normalize missing trailing slash on directories!
	if !cf.noCheck {
		probedURL, code, perr := probeAndNormalizeUpstreamURL(validatedURL)
		if perr != nil {
			return fmt.Errorf("pre-flight check failed for %s: %w (pass --no-check to override)", validatedURL, perr)
		}
		if probedURL != validatedURL {
			fmt.Fprintf(os.Stderr, "[keyway] normalized directory URL: %s -> %s (HTTP %d)\n", validatedURL, probedURL, code)
			validatedURL = probedURL
		}
	}

	st, err := storage.Open(cf.dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	link, rawKey, err := st.CreateShare(domain.CreateShareInput{
		Name:       strings.TrimSpace(cf.name),
		Slug:       strings.TrimSpace(cf.slug),
		TargetType: domain.ShareTargetUpstream,
		TargetURL:  validatedURL,
		Network:    netMode,
		Capability: capMode,
		Passcode:   passcode,
		MaxUses:    maxUses,
		TTL:        ttl,
	}, nil)
	if err != nil {
		return err
	}

	return finishCLIShare(st, link, rawKey, passcode, genPasscode, cf.noVerify, cf.asJSON)
}

// ---- keyway share port <local_port> ----

func runSharePort(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share port", flag.ContinueOnError)
	cf := registerShareCommonFlags(fs, "24h")
	subPath := fs.String("path", "", "Optional subpath on the local port (e.g. /demo/)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: keyway share port <port> [--path /sub] [--slug <name>] [--ttl 24h | --permanent] [--lan]")
	}
	rawPort := strings.TrimPrefix(strings.TrimSpace(fs.Arg(0)), ":")
	port, err := strconv.Atoi(rawPort)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid port %q", fs.Arg(0))
	}

	// On a remote laptop (remote.json or KEYWAY_SSH_HOST configured), delegate to `keyway expose` SSH tunnel.
	if !shouldRunLocallyOnGatewayHost() && (strings.TrimSpace(os.Getenv("KEYWAY_SSH_HOST")) != "" || fileExists(remoteConfigPath())) {
		exposeArgs := []string{strconv.Itoa(port)}
		if cf.slug != "" {
			exposeArgs = append(exposeArgs, "--path", cf.slug)
		}
		if cf.name != "" {
			exposeArgs = append(exposeArgs, "--name", cf.name)
		}
		if cf.lanFlag || cf.network == "lan" {
			exposeArgs = append(exposeArgs, "--access", "lan_only")
		} else {
			exposeArgs = append(exposeArgs, "--access", "private", "--share", cf.ttlStr)
			if cf.maxUses > 0 {
				exposeArgs = append(exposeArgs, "--max-uses", strconv.Itoa(cf.maxUses))
			}
		}
		return runExposeCmd(exposeArgs)
	}

	targetPath := strings.TrimSpace(*subPath)
	if targetPath != "" && !strings.HasPrefix(targetPath, "/") {
		targetPath = "/" + targetPath
	}
	targetURL := fmt.Sprintf("http://127.0.0.1:%d%s", port, targetPath)
	urlArgs := []string{"--data-dir", cf.dataDir}
	if cf.slug != "" {
		urlArgs = append(urlArgs, "--slug", cf.slug)
	}
	if cf.name != "" {
		urlArgs = append(urlArgs, "--name", cf.name)
	}
	if cf.network != "" {
		urlArgs = append(urlArgs, "--network", cf.network)
	}
	if cf.lanFlag {
		urlArgs = append(urlArgs, "--lan")
	}
	if cf.publicFlag {
		urlArgs = append(urlArgs, "--public")
	}
	if cf.passcode != "" {
		urlArgs = append(urlArgs, "--passcode", cf.passcode)
	}
	if cf.password != "" {
		urlArgs = append(urlArgs, "--password", cf.password)
	}
	if cf.permanent {
		urlArgs = append(urlArgs, "--permanent")
	} else {
		urlArgs = append(urlArgs, "--ttl", cf.ttlStr)
	}
	if cf.maxUses > 0 {
		urlArgs = append(urlArgs, "--max-uses", strconv.Itoa(cf.maxUses))
	}
	if cf.once {
		urlArgs = append(urlArgs, "--once")
	}
	if cf.capStr != "" {
		urlArgs = append(urlArgs, "--cap", cf.capStr)
	}
	if cf.readonly {
		urlArgs = append(urlArgs, "--readonly")
	}
	if cf.writable {
		urlArgs = append(urlArgs, "--writable")
	}
	if cf.realtime || cf.allowWS {
		urlArgs = append(urlArgs, "--realtime")
	}
	if cf.noCheck {
		urlArgs = append(urlArgs, "--no-check")
	}
	if cf.noVerify {
		urlArgs = append(urlArgs, "--no-verify")
	}
	if cf.asJSON {
		urlArgs = append(urlArgs, "--json")
	}
	urlArgs = append(urlArgs, targetURL)
	return runShareURL(urlArgs)
}

// ---- keyway share file <local_file_or_dir> ----

func runShareFile(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share file", flag.ContinueOnError)
	cf := registerShareCommonFlags(fs, "7d")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: keyway share file <local_file_or_dir> [--slug <name>] [--ttl 7d | --permanent] [--passcode <code|auto>] [--lan]")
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

	netMode, _, passcode, genPasscode, ttl, maxUses, err := cf.resolve(fs)
	if err != nil {
		return err
	}

	dispName := strings.TrimSpace(cf.name)
	if dispName == "" {
		dispName = filepath.Base(absPath)
	}

	st, err := storage.Open(cf.dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	link, rawKey, err := st.CreateShare(domain.CreateShareInput{
		Name:       dispName,
		Slug:       strings.TrimSpace(cf.slug),
		TargetType: domain.ShareTargetStatic,
		TargetURL:  absPath,
		Network:    netMode,
		Capability: domain.ShareCapReadOnly,
		Passcode:   passcode,
		MaxUses:    maxUses,
		TTL:        ttl,
	}, nil)
	if err != nil {
		return err
	}

	return finishCLIShare(st, link, rawKey, passcode, genPasscode, cf.noVerify, cf.asJSON)
}

// ---- keyway share service <id|slug> [--path </sub/>] ----

func runShareService(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share service", flag.ContinueOnError)
	cf := registerShareCommonFlags(fs, "7d")
	serviceRef := fs.String("service", "", "Target service ID or proxy path slug")
	targetPath := fs.String("path", "", "Optional subpath within service (e.g. /my-report/ or /report.html)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*serviceRef) == "" && fs.NArg() > 0 {
		*serviceRef = fs.Arg(0)
	}
	if strings.TrimSpace(*serviceRef) == "" {
		return fmt.Errorf("usage: keyway share service <id|slug> [--path </sub/>] [--slug <name>] [--ttl 7d | --permanent] [--passcode <code|auto>] [--lan]")
	}

	netMode, capMode, passcode, genPasscode, ttl, maxUses, err := cf.resolve(fs)
	if err != nil {
		return err
	}

	st, err := storage.Open(cf.dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	svc, err := st.ResolveService(*serviceRef)
	if err != nil {
		return err
	}
	if svc == nil {
		return fmt.Errorf("service %q not found (run `keyway service list` to inspect IDs and paths)", *serviceRef)
	}

	normPath, err := domain.NormalizeShareTargetPath(*targetPath, domain.ProxyPrefix+svc.Path)
	if err != nil {
		return err
	}

	if !cf.noCheck {
		if svc.Scheme == domain.SchemeStatic {
			checkPath := svc.BackendPath
			if normPath != "" {
				checkPath = filepath.Join(svc.BackendPath, filepath.FromSlash(strings.TrimPrefix(normPath, "/")))
			}
			if _, statErr := os.Stat(checkPath); statErr != nil {
				return fmt.Errorf("static target %s not found: %w", checkPath, statErr)
			}
		} else {
			probed, code, perr := probeAndNormalizeServiceSubpath(*svc, normPath)
			if perr != nil {
				return fmt.Errorf("pre-flight check failed for service %q path %q: %w (pass --no-check to override)", svc.ID, displaySharePath(normPath), perr)
			}
			if probed != normPath {
				fmt.Fprintf(os.Stderr, "[keyway] normalized directory path: %q -> %q (HTTP %d)\n", normPath, probed, code)
				normPath = probed
			}
		}
	}

	link, rawKey, err := st.CreateShare(domain.CreateShareInput{
		Name:       strings.TrimSpace(cf.name),
		Slug:       strings.TrimSpace(cf.slug),
		TargetType: domain.ShareTargetService,
		ServiceID:  svc.ID,
		TargetPath: normPath,
		Network:    netMode,
		Capability: capMode,
		Passcode:   passcode,
		MaxUses:    maxUses,
		TTL:        ttl,
	}, nil)
	if err != nil {
		return err
	}

	return finishCLIShare(st, link, rawKey, passcode, genPasscode, cf.noVerify, cf.asJSON)
}

// ---- Finalize + live verification + output ----

type shareCLIOutput struct {
	Share      domain.ShareLink `json:"share"`
	RawKey     string           `json:"raw_key"`
	SharePath  string           `json:"share_path"`
	ShareURL   string           `json:"share_url"`
	PublicURL  string           `json:"public_url,omitempty"`
	LANURL     string           `json:"lan_url,omitempty"`
	Passcode   string           `json:"passcode,omitempty"`
	Verified   string           `json:"verified"`
	LANChecked bool             `json:"lan_isolation_checked,omitempty"`
}

func finishCLIShare(st *storage.Store, link domain.ShareLink, rawKey, passcode, generatedPasscode string, noVerify, asJSON bool) error {
	auditTarget := link.ServiceID
	if auditTarget == "" {
		auditTarget = link.TargetURL
	}
	ttlDesc := "permanent"
	if link.ExpiresAt != nil {
		ttlDesc = link.ExpiresAt.Format(time.RFC3339)
	}
	_ = st.LogAudit(domain.AuditEvent{
		Action: domain.ActionShareCreated,
		Target: auditTarget,
		Result: domain.ResultOK,
		Detail: fmt.Sprintf("CLI id=%s type=%s net=%s gate=%s cap=%s exp=%s", link.ID, link.TargetType, link.Network, link.Gate, link.Capability, ttlDesc),
	})

	settings, _ := st.GetSettings()
	sharePath := domain.SharePrefix + "/" + rawKey + "/"
	pubOrigin := strings.TrimRight(strings.TrimSpace(settings.PublicOrigin), "/")
	lanOrigins := sysports.DetectLANOrigins(domain.DefaultPort)

	lanURL := ""
	if len(lanOrigins) > 0 {
		lanURL = strings.TrimRight(lanOrigins[0], "/") + sharePath
	}
	pubURL := ""
	if link.EffectiveNetwork() == domain.ShareNetworkPublic && pubOrigin != "" {
		pubURL = pubOrigin + sharePath
	}
	primaryURL := pubURL
	if primaryURL == "" {
		primaryURL = lanURL
	}
	if primaryURL == "" {
		primaryURL = fmt.Sprintf("http://127.0.0.1:%d%s", domain.DefaultPort, sharePath)
	}

	verified := "skipped"
	lanChecked := false
	if !noVerify {
		switch {
		case link.MaxUses > 0:
			verified = "skipped_limited_uses"
		case link.EffectiveNetwork() == domain.ShareNetworkLAN:
			localProbe := fmt.Sprintf("http://127.0.0.1:%d%s", domain.DefaultPort, sharePath)
			if err := verifyShareHTTPWithRetry(localProbe, passcode, nil); err != nil {
				return fmt.Errorf("LAN live verification failed for %s: %w", localProbe, err)
			}
			if pubOrigin != "" {
				pubProbe := pubOrigin + sharePath
				if err := assertSharePublicBlocked(pubProbe); err != nil {
					return fmt.Errorf("LAN isolation check failed for %s: %w", pubProbe, err)
				}
				lanChecked = true
			}
			verified = "lan_http_200"
		case pubURL != "":
			if err := verifyShareHTTPWithRetry(pubURL, passcode, nil); err != nil {
				return fmt.Errorf("public live verification failed for %s: %w", pubURL, err)
			}
			if passcode != "" {
				verified = "public_passcode_200"
			} else {
				verified = "public_http_200"
			}
		default:
			verified = "local_created"
		}
	}

	out := shareCLIOutput{
		Share:      link,
		RawKey:     rawKey,
		SharePath:  sharePath,
		ShareURL:   primaryURL,
		PublicURL:  pubURL,
		LANURL:     lanURL,
		Passcode:   generatedPasscode,
		Verified:   verified,
		LANChecked: lanChecked,
	}

	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}

	expStr := "permanent (never expires)"
	if link.ExpiresAt != nil {
		expStr = link.ExpiresAt.Local().Format(time.RFC3339)
	}
	usesStr := "unlimited"
	if link.MaxUses > 0 {
		usesStr = strconv.Itoa(link.MaxUses)
	}
	fmt.Printf("Created share id=%s type=%s network=%s gate=%s cap=%s uses=%s expires=%s\n",
		link.ID, link.TargetType, link.Network, link.Gate, link.Capability, usesStr, expStr)
	if pubURL != "" {
		fmt.Printf("Public URL : %s\n", pubURL)
	}
	if lanURL != "" {
		fmt.Printf("LAN URL    : %s\n", lanURL)
	}
	if pubURL == "" && lanURL == "" {
		fmt.Printf("Share URL  : %s\n", primaryURL)
	}
	if link.EffectiveNetwork() == domain.ShareNetworkLAN {
		fmt.Printf("Public Edge: BLOCKED (403 lan-only)\n")
	}
	if generatedPasscode != "" {
		fmt.Printf("Passcode   : %s\n", generatedPasscode)
	} else if passcode != "" {
		fmt.Printf("Passcode   : (custom passcode set)\n")
	}
	fmt.Printf("Verified   : %s\n", verified)
	return nil
}

// ---- keyway share list ----

func runShareList(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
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
	fmt.Fprintln(tw, "ID\tKEY/SLUG\tTYPE\tNET\tGATE\tCAP\tTARGET\tUSES\tEXPIRES\tNAME")
	for _, sh := range shares {
		keyDisp := "(secret)"
		if sh.Slug != "" {
			keyDisp = "/s/" + sh.Slug + "/"
		}
		target := sh.TargetURL
		if sh.EffectiveTargetType() == domain.ShareTargetService {
			target = sh.ServiceID
			if sh.TargetPath != "" {
				target += sh.TargetPath
			}
		}
		uses := fmt.Sprintf("%d/inf", sh.UsedCount)
		if sh.MaxUses > 0 {
			uses = fmt.Sprintf("%d/%d", sh.UsedCount, sh.MaxUses)
		}
		exp := "permanent"
		if sh.ExpiresAt != nil {
			exp = sh.ExpiresAt.Local().Format("2006-01-02 15:04")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			sh.ID, keyDisp, sh.EffectiveTargetType(), sh.EffectiveNetwork(), sh.Gate, sh.EffectiveCapability(),
			target, uses, exp, sh.Name)
	}
	return tw.Flush()
}

// ---- keyway share check ----

type shareCheckReport struct {
	OK          bool              `json:"ok"`
	Share       *domain.ShareLink `json:"share,omitempty"`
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
		return fmt.Errorf("usage: keyway share check [--json] <share-id | share-url | slug | token>")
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
	now := time.Now().UTC()
	rep.Expired = link.IsExpired(now)
	rep.Exhausted = link.IsExhausted()
	rep.Active = !rep.Expired && !rep.Exhausted
	if rep.Expired && link.ExpiresAt != nil {
		rep.Errors = append(rep.Errors, fmt.Sprintf("share expired at %s", link.ExpiresAt.Local().Format(time.RFC3339)))
	}
	if rep.Exhausted {
		rep.Errors = append(rep.Errors, fmt.Sprintf("share reached max_uses (%d/%d)", link.UsedCount, link.MaxUses))
	}

	switch link.EffectiveTargetType() {
	case domain.ShareTargetStatic:
		if _, statErr := os.Stat(link.TargetURL); statErr != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("static path missing: %s", link.TargetURL))
		} else {
			rep.BackendCode = http.StatusOK
		}
	case domain.ShareTargetUpstream:
		_, code, probeErr := probeAndNormalizeUpstreamURL(link.TargetURL)
		rep.BackendCode = code
		if probeErr != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("upstream check failed: %v", probeErr))
		}
	case domain.ShareTargetService:
		svc, err := st.GetService(link.ServiceID)
		if err != nil {
			return err
		}
		if svc == nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("target service %q no longer exists", link.ServiceID))
			break
		}
		if svc.Scheme == domain.SchemeStatic {
			p := svc.BackendPath
			if link.TargetPath != "" {
				p = filepath.Join(svc.BackendPath, filepath.FromSlash(strings.TrimPrefix(link.TargetPath, "/")))
			}
			if _, statErr := os.Stat(p); statErr != nil {
				rep.Errors = append(rep.Errors, fmt.Sprintf("static path missing: %s", p))
			} else {
				rep.BackendCode = http.StatusOK
			}
		} else {
			_, code, probeErr := probeAndNormalizeServiceSubpath(*svc, link.TargetPath)
			rep.BackendCode = code
			if probeErr != nil {
				rep.Errors = append(rep.Errors, fmt.Sprintf("backend check failed: %v", probeErr))
			}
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
		exp := "permanent"
		if rep.Share.ExpiresAt != nil {
			exp = rep.Share.ExpiresAt.Local().Format("2006-01-02 15:04")
		}
		fmt.Printf("OK share=%s type=%s net=%s gate=%s cap=%s backend=HTTP %d uses=%d/%s expires=%s\n",
			rep.Share.ID, rep.Share.TargetType, rep.Share.Network, rep.Share.Gate, rep.Share.Capability,
			rep.BackendCode, rep.Share.UsedCount, formatMaxUses(rep.Share.MaxUses), exp)
		for _, w := range rep.Warnings {
			fmt.Printf("WARN: %s\n", w)
		}
	} else {
		for _, e := range rep.Errors {
			fmt.Fprintf(os.Stderr, "FAIL: %s\n", e)
		}
		for _, w := range rep.Warnings {
			fmt.Fprintf(os.Stderr, "WARN: %s\n", w)
		}
	}
	if !rep.OK {
		return fmt.Errorf("share check failed")
	}
	return nil
}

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

// ---- keyway share revoke & clean ----

func runShareRevoke(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share revoke", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: keyway share revoke <share-id | slug>")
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

// ---- Helpers ----

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func parseShareDuration(raw string) (time.Duration, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "0" || s == "never" || s == "permanent" || s == "forever" || s == "inf" {
		return 0, nil
	}
	// Support day suffix like "7d", "30d", "365d" in addition to Go's time.ParseDuration.
	if strings.HasSuffix(s, "d") {
		numStr := strings.TrimSuffix(s, "d")
		days, err := strconv.Atoi(numStr)
		if err != nil || days < 0 {
			return 0, fmt.Errorf("invalid duration %q (examples: 15m, 1h, 24h, 7d, 30d, permanent)", raw)
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("invalid duration %q (examples: 15m, 1h, 24h, 7d, 30d, permanent)", raw)
	}
	return d, nil
}

func resolveShareRef(st *storage.Store, ref string) (*domain.ShareLink, error) {
	ref = strings.TrimSpace(ref)
	if strings.HasPrefix(ref, "sh_") {
		return st.GetShareLink(ref)
	}
	key := extractShareKey(ref)
	if key != "" {
		if l, err := st.LookupShareByKey(key); err != nil || l != nil {
			return l, err
		}
	}
	if l, err := st.LookupShareByKey(ref); err != nil || l != nil {
		return l, err
	}
	return st.GetShareLink(ref)
}

func extractShareKey(ref string) string {
	ref = strings.TrimSpace(ref)
	if idx := strings.Index(ref, "/s/"); idx >= 0 {
		rest := ref[idx+3:]
		rest = strings.SplitN(strings.SplitN(rest, "?", 2)[0], "#", 2)[0]
		rest = strings.TrimPrefix(rest, "/")
		if slash := strings.IndexByte(rest, '/'); slash >= 0 {
			rest = rest[:slash]
		}
		return rest
	}
	return ""
}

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

func tryExtractGatewayProxyURL(rawURL string, restArgs []string) (svcRef string, subPath string, ok bool) {
	u, err := url.Parse(rawURL)
	if err != nil || !strings.HasPrefix(u.Path, domain.ProxyPrefix+"/") {
		return "", "", false
	}
	dataDir := extractFlagValue(restArgs, "--data-dir")
	if dataDir == "" {
		dataDir = defaultDataDir()
	}
	st, err := storage.Open(dataDir)
	if err != nil {
		return "", "", false
	}
	defer st.Close()
	settings, _ := st.GetSettings()
	matchedHost := false
	if pub := strings.TrimSpace(settings.PublicOrigin); pub != "" {
		if pu, perr := url.Parse(pub); perr == nil && strings.EqualFold(pu.Hostname(), u.Hostname()) {
			matchedHost = true
		}
	}
	if !matchedHost && (u.Port() == strconv.Itoa(domain.DefaultPort) || strings.EqualFold(u.Hostname(), "localhost")) {
		matchedHost = true
	}
	if !matchedHost {
		return "", "", false
	}
	trimmed := strings.TrimPrefix(u.Path, domain.ProxyPrefix+"/")
	if trimmed == "" {
		return "", "", false
	}
	parts := strings.SplitN(trimmed, "/", 2)
	svcRef = parts[0]
	if len(parts) == 2 && parts[1] != "" {
		subPath = "/" + parts[1]
	}
	if u.RawQuery != "" {
		if subPath == "" {
			subPath = "/?" + u.RawQuery
		} else {
			subPath += "?" + u.RawQuery
		}
	}
	return svcRef, subPath, true
}

func parsePortShorthand(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	if strings.HasPrefix(s, ":") {
		p, err := strconv.Atoi(s[1:])
		return p, err == nil && p >= 1 && p <= 65535
	}
	if len(s) <= 5 {
		p, err := strconv.Atoi(s)
		return p, err == nil && p >= 1 && p <= 65535
	}
	return 0, false
}

func extractFlagValue(args []string, flagName string) string {
	for i := 0; i < len(args); i++ {
		if args[i] == flagName && i+1 < len(args) {
			return args[i+1]
		}
		if strings.HasPrefix(args[i], flagName+"=") {
			return strings.TrimPrefix(args[i], flagName+"=")
		}
	}
	return ""
}

func reorderFlagArgs(args []string, valueFlags map[string]bool) []string {
	var flags, positionals []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flags = append(flags, a)
			if !strings.Contains(a, "=") {
				norm := a
				if !strings.HasPrefix(norm, "--") {
					norm = "-" + norm
				}
				if valueFlags[norm] && i+1 < len(args) {
					i++
					flags = append(flags, args[i])
				}
			}
		} else {
			positionals = append(positionals, a)
		}
	}
	return append(flags, positionals...)
}

func firstPositionalIndex(args []string, valueFlags map[string]bool) int {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			if i+1 < len(args) {
				return i + 1
			}
			return -1
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			if !strings.Contains(a, "=") {
				norm := a
				if !strings.HasPrefix(norm, "--") {
					norm = "-" + norm
				}
				if valueFlags[norm] {
					i++
				}
			}
			continue
		}
		return i
	}
	return -1
}

func displaySharePath(p string) string {
	if p == "" {
		return "/"
	}
	return p
}

func formatMaxUses(n int) string {
	if n <= 0 {
		return "inf"
	}
	return strconv.Itoa(n)
}

func generateCLISharePasscode(length int) (string, error) {
	const alphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	out := make([]byte, length)
	max := big.NewInt(int64(len(alphabet)))
	for i := range length {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = alphabet[n.Int64()]
	}
	return string(out), nil
}
