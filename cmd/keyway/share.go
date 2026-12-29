package main

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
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
		code, gerr := domain.GeneratePasscode(6)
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
	return createUpstreamShare(cf, fs, strings.TrimSpace(fs.Arg(0)))
}

func createUpstreamShare(cf *shareCommonFlags, fs *flag.FlagSet, rawURL string) error {
	selfCheck := cliSelfCheck()
	validatedURL, err := domain.ValidateShareUpstreamURL(rawURL, selfCheck)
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
	}, selfCheck)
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
	return createUpstreamShare(cf, fs, targetURL)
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

// ---- CLI argument helpers ----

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
