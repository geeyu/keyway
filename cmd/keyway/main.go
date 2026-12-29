package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"golang.org/x/term"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/proxy"
	"github.com/geeyu/keyway/internal/push"
	"github.com/geeyu/keyway/internal/storage"
	"github.com/geeyu/keyway/internal/sysports"
)

var (
	version   = "dev"
	commit    = "none"
	buildDate = "unknown"
)

const rootUsage = `Keyway %s — Single-owner authenticated reverse proxy gateway

Usage:
  keyway serve [flags]             Start the gateway server (foreground)
  keyway init [flags]              Initialize owner password & TOTP in SQLite
  keyway passwd [flags]            Reset owner password in SQLite (revokes sessions)
  keyway 2fa-reset [flags]         Reset TOTP in SQLite (next login forces re-enroll)
  keyway service <subcommand>      Manage proxied/static services (list | add | update | rm)
  keyway share <target|subcmd>     Unified sharing: URL, port, local file/dir, service, list, check, verify, revoke, clean
  keyway token <subcommand>        Manage scoped access tokens (list | create | revoke)
  keyway ports [flags]             List active local listening TCP ports on this host
  keyway notify [flags]            Send a Web Push notification to all subscribed devices
  keyway expose <port> [flags]     Expose a local Mac/dev port via SSH tunnel to gateway
  keyway remote <subcommand>       Manage remote gateway over SSH (init | ls | add | rm | ports | share | notify | status | upgrade)
  keyway doctor [flags]            Diagnose binary, database, gateway health, daemon & network
  keyway daemon <subcommand>       Manage background service (install | status | restart | logs | uninstall)
  keyway upgrade [flags]           Check or install the latest Keyway release from GitHub
  keyway version                   Print build version info

Run "keyway <command> --help" for detailed flags.
`

func main() {
	log.SetFlags(log.LstdFlags)
	log.SetPrefix("[keyway] ")

	args := os.Args[1:]
	if len(args) == 0 {
		if err := runServe(nil); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	cmd := args[0]
	rest := args[1:]

	var err error
	switch cmd {
	case "-h", "--help", "help":
		fmt.Printf(rootUsage, version)
		return
	case "-V", "--version", "version":
		fmt.Printf("Keyway %s (commit=%s built=%s)\n", version, commit, buildDate)
		return
	case "serve":
		err = runServe(rest)
	case "init":
		err = runInit(rest)
	case "passwd":
		err = runPasswd(rest)
	case "2fa-reset":
		err = run2FAReset(rest)
	case "service":
		err = runServiceCmd(rest)
	case "share":
		err = runShareCmd(rest)
	case "token":
		err = runTokenCmd(rest)
	case "ports":
		err = runPortsCmd(rest)
	case "notify":
		err = runNotifyCmd(rest)
	case "expose":
		err = runExposeCmd(rest)
	case "remote":
		err = runRemoteCmd(rest)
	case "doctor":
		err = runDoctorCmd(rest)
	case "daemon":
		err = runDaemonCmd(rest)
	case "upgrade":
		err = runUpgradeCmd(rest)
	default:
		if strings.HasPrefix(cmd, "-") {
			err = runServe(args)
		} else {
			fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmd)
			fmt.Printf(rootUsage, version)
			os.Exit(1)
		}
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func defaultDataDir() string {
	if v := strings.TrimSpace(os.Getenv("KEYWAY_DATA_DIR")); v != "" {
		return v
	}
	if dir := detectDaemonDataDir(); dir != "" {
		return dir
	}
	if exe, err := os.Executable(); err == nil {
		exeData := filepath.Join(filepath.Dir(exe), "data")
		if _, serr := os.Stat(filepath.Join(exeData, storage.DBFileName)); serr == nil {
			return exeData
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".local", "share", "keyway")
	}
	wd, _ := os.Getwd()
	return filepath.Join(wd, "data")
}

func cliSelfCheck() domain.HostCheckFunc {
	return proxy.NewSafeDialer(detectDaemonPort()).AssertNotSelfTarget
}

// ---- account CLI commands (all operate directly on SQLite) ----

func runInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory containing keyway.db")
	username := fs.String("username", "owner", "Owner username")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if !domain.IsValidUsername(*username) {
		return fmt.Errorf("invalid username %q", *username)
	}

	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	if existing, err := st.GetOwner(); err != nil {
		return err
	} else if existing != nil {
		return fmt.Errorf("gateway is already initialized (owner=%s); use `keyway passwd` or `keyway 2fa-reset`", existing.Username)
	}

	pw, err := promptNewPassword()
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		return err
	}

	owner, err := st.InitOwner(*username, hash, secret)
	if err != nil {
		return err
	}
	_ = st.LogAudit(domain.AuditEvent{
		Action: domain.ActionSetupCompleted,
		Target: owner.Username,
		Result: domain.ResultOK,
		Detail: "initialized via CLI",
	})

	fmt.Printf("Initialized owner %q in %s\n\n", owner.Username, st.Path())
	fmt.Printf("TOTP Secret: %s\n", secret)
	fmt.Printf("TOTP URI:    %s\n\n", auth.TOTPURI(owner.Username, secret))
	fmt.Println("Add this secret to your authenticator app before logging in.")
	return nil
}

func runPasswd(args []string) error {
	fs := flag.NewFlagSet("passwd", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory containing keyway.db")
	if err := fs.Parse(args); err != nil {
		return err
	}

	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	owner, err := st.GetOwner()
	if err != nil {
		return err
	}
	if owner == nil {
		return fmt.Errorf("gateway not initialized yet; run `keyway init` or open /_/auth/setup in browser")
	}

	pw, err := promptNewPassword()
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	if _, err := st.UpdateOwnerPassword(hash); err != nil {
		return err
	}
	_ = st.ClearTrackedSessions()
	_ = st.LogAudit(domain.AuditEvent{
		Action: domain.ActionPasswordChanged,
		Target: owner.Username,
		Result: domain.ResultOK,
		Detail: "reset via CLI",
	})
	fmt.Printf("Password updated for %q; all existing sessions revoked.\n", owner.Username)
	return nil
}

func run2FAReset(args []string) error {
	fs := flag.NewFlagSet("2fa-reset", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory containing keyway.db")
	if err := fs.Parse(args); err != nil {
		return err
	}

	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	owner, err := st.GetOwner()
	if err != nil {
		return err
	}
	if owner == nil {
		return fmt.Errorf("gateway not initialized yet")
	}
	if _, err := st.UpdateOwnerTOTP("", true); err != nil {
		return err
	}
	_ = st.ClearTrackedSessions()
	_ = st.LogAudit(domain.AuditEvent{
		Action: domain.ActionTwoFAReset,
		Target: owner.Username,
		Result: domain.ResultOK,
		Detail: "TOTP reset via CLI; next login requires enrollment",
	})
	fmt.Printf("TOTP reset for %q; all sessions revoked. Next login will require re-enrolling 2FA.\n", owner.Username)
	return nil
}

// ---- service CLI commands (enables scripted/agent service registration) ----

func runServiceCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: keyway service <list|add|update|rm> [flags]")
	}
	sub := args[0]
	rest := args[1:]

	switch sub {
	case "list", "ls":
		fs := flag.NewFlagSet("service list", flag.ContinueOnError)
		dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
		asJSON := fs.Bool("json", false, "Output JSON")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		st, err := storage.Open(*dataDir)
		if err != nil {
			return err
		}
		defer st.Close()
		svcs, err := st.ListServices()
		if err != nil {
			return err
		}
		if *asJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(svcs)
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tNAME\tACCESS\tTARGET\tPROXY PATH\tCATEGORY\tFLAGS")
		for _, s := range svcs {
			var flags []string
			if s.WebSocket {
				flags = append(flags, "ws")
			}
			if s.PreserveHost {
				flags = append(flags, "preserve-host")
			}
			if len(s.RootPaths) > 0 {
				flags = append(flags, "root:"+strings.Join(s.RootPaths, ","))
			}
			target := fmt.Sprintf("%s://%s:%d%s", s.Scheme, s.Host, s.Port, s.BackendPath)
			if s.Scheme == domain.SchemeStatic {
				target = "static:" + s.BackendPath
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t/p%s/\t%s\t%s\n",
				s.ID, s.Name, s.EffectiveAccessMode(), target, s.Path, s.Category, strings.Join(flags, ","))
		}
		return tw.Flush()

	case "add":
		fs := flag.NewFlagSet("service add", flag.ContinueOnError)
		dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
		name := fs.String("name", "", "Service display name (required)")
		desc := fs.String("description", "", "Description")
		scheme := fs.String("scheme", "http", "Backend scheme (http, https, or static)")
		host := fs.String("host", "127.0.0.1", "Backend host (loopback or private IP/hostname)")
		port := fs.Int("port", 0, "Backend port 1-65535 (required for http/https)")
		staticPath := fs.String("static", "", "Host a local file or directory directly via Keyway (sets --scheme static)")
		path := fs.String("path", "", "Gateway path slug (e.g. /jupyter; auto-generated if empty)")
		backendPath := fs.String("backend-path", "", "Backend base path or entry HTML file")
		category := fs.String("category", "", "Category group")
		icon := fs.String("icon", "", "Service icon (empty=auto favicon, none=monogram, preset:<key>)")
		access := fs.String("access", "", "Access mode: private | lan | lan_only | public (default private)")
		ws := fs.Bool("websocket", true, "Allow WebSocket upgrade")
		preserveHost := fs.Bool("preserve-host", false, "Preserve client Host header")
		skipVerify := fs.Bool("insecure-skip-verify", false, "Skip TLS verification for HTTPS backend")
		noAuth := fs.Bool("no-auth", false, "Alias for --access public")
		rootPaths := fs.String("root-paths", "", "Comma-separated root path prefixes (e.g. /hook,/health)")
		bwLimit := fs.Int64("bw-limit", 0, "Shared service bandwidth cap in bytes/sec (0 = unlimited)")
		healthPath := fs.String("health-path", "", "Optional HTTP health check path (empty = TCP probe)")
		asJSON := fs.Bool("json", false, "Output created service as JSON")
		if err := fs.Parse(rest); err != nil {
			return err
		}

		var rps []string
		if strings.TrimSpace(*rootPaths) != "" {
			for _, p := range strings.Split(*rootPaths, ",") {
				if p = strings.TrimSpace(p); p != "" {
					rps = append(rps, p)
				}
			}
		}

		if strings.TrimSpace(*staticPath) != "" {
			absStatic, err := filepath.Abs(strings.TrimSpace(*staticPath))
			if err != nil {
				return err
			}
			if _, err := os.Stat(absStatic); err != nil {
				return fmt.Errorf("static path not found: %w", err)
			}
			*scheme = domain.SchemeStatic
			*backendPath = absStatic
			*ws = false
		}

		st, err := storage.Open(*dataDir)
		if err != nil {
			return err
		}
		defer st.Close()

		added, err := st.AddService(domain.Service{
			Name:               *name,
			Description:        *desc,
			Scheme:             *scheme,
			Host:               *host,
			Port:               *port,
			Path:               *path,
			BackendPath:        *backendPath,
			WebSocket:          *ws,
			PreserveHost:       *preserveHost,
			InsecureSkipVerify: *skipVerify,
			NoAuth:             *noAuth,
			AccessMode:         domain.AccessMode(*access),
			RootPaths:          rps,
			BWLimit:            *bwLimit,
			Category:           *category,
			HealthPath:         *healthPath,
			Icon:               *icon,
		}, cliSelfCheck())
		if err != nil {
			return err
		}
		_ = st.LogAudit(domain.AuditEvent{
			Action: domain.ActionServiceAdded,
			Target: added.ID,
			Result: domain.ResultOK,
			Detail: fmt.Sprintf("CLI: %s [%s] -> %s://%s:%d%s", added.Name, added.EffectiveAccessMode(), added.Scheme, added.Host, added.Port, added.Path),
		})
		if *asJSON {
			return json.NewEncoder(os.Stdout).Encode(added)
		}
		fmt.Printf("Added service id=%s access=%s path=/p%s/ target=%s://%s:%d%s\n",
			added.ID, added.EffectiveAccessMode(), added.Path, added.Scheme, added.Host, added.Port, added.BackendPath)
		return nil

	case "update":
		fs := flag.NewFlagSet("service update", flag.ContinueOnError)
		dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
		id := fs.String("id", "", "Service ID to update (or first positional arg)")
		name := fs.String("name", "", "New name")
		host := fs.String("host", "", "New host")
		port := fs.Int("port", 0, "New port")
		path := fs.String("path", "", "New path")
		backendPath := fs.String("backend-path", "", "New backend path")
		category := fs.String("category", "", "New category")
		icon := fs.String("icon", "", "New icon")
		access := fs.String("access", "", "New access mode (private | lan | lan_only | public)")
		noAuth := fs.Bool("no-auth", false, "Set no-auth (legacy alias)")
		ws := fs.Bool("websocket", true, "Set websocket")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		targetID := *id
		if targetID == "" && fs.NArg() > 0 {
			targetID = fs.Arg(0)
		}
		if targetID == "" {
			return fmt.Errorf("service id is required")
		}

		setFlags := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })

		var patch domain.ServicePatch
		if setFlags["name"] {
			patch.Name = name
		}
		if setFlags["host"] {
			patch.Host = host
		}
		if setFlags["port"] {
			patch.Port = port
		}
		if setFlags["path"] {
			patch.Path = path
		}
		if setFlags["backend-path"] {
			patch.BackendPath = backendPath
		}
		if setFlags["category"] {
			patch.Category = category
		}
		if setFlags["icon"] {
			patch.Icon = icon
		}
		if setFlags["access"] {
			am := domain.AccessMode(*access)
			patch.AccessMode = &am
		}
		if setFlags["no-auth"] {
			patch.NoAuth = noAuth
		}
		if setFlags["websocket"] {
			patch.WebSocket = ws
		}

		st, err := storage.Open(*dataDir)
		if err != nil {
			return err
		}
		defer st.Close()

		updated, err := st.UpdateService(targetID, patch, cliSelfCheck())
		if err != nil {
			return err
		}
		_ = st.LogAudit(domain.AuditEvent{
			Action: domain.ActionServiceUpdated,
			Target: updated.ID,
			Result: domain.ResultOK,
			Detail: fmt.Sprintf("CLI: %s -> %s://%s:%d%s", updated.Name, updated.Scheme, updated.Host, updated.Port, updated.Path),
		})
		fmt.Printf("Updated service id=%s path=/p%s/ target=%s://%s:%d\n", updated.ID, updated.Path, updated.Scheme, updated.Host, updated.Port)
		return nil

	case "rm", "delete":
		fs := flag.NewFlagSet("service rm", flag.ContinueOnError)
		dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() == 0 {
			return fmt.Errorf("usage: keyway service rm [--data-dir <dir>] <service-id>")
		}
		id := fs.Arg(0)
		st, err := storage.Open(*dataDir)
		if err != nil {
			return err
		}
		defer st.Close()
		if err := st.DeleteService(id); err != nil {
			return err
		}
		_ = st.LogAudit(domain.AuditEvent{
			Action: domain.ActionServiceDeleted,
			Target: id,
			Result: domain.ResultOK,
			Detail: "CLI",
		})
		fmt.Printf("Deleted service %q\n", id)
		return nil

	default:
		return fmt.Errorf("unknown service subcommand %q (use list, add, update, rm)", sub)
	}
}

// ---- token CLI commands ----

func runTokenCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: keyway token <list|create|revoke> [flags]")
	}
	sub := args[0]
	rest := args[1:]

	switch sub {
	case "list", "ls":
		fs := flag.NewFlagSet("token list", flag.ContinueOnError)
		dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		st, err := storage.Open(*dataDir)
		if err != nil {
			return err
		}
		defer st.Close()
		tokens, err := st.ListTokens()
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tNAME\tSCOPE\tWS\tEXPIRES\tLAST USED")
		for _, t := range tokens {
			scope := "all"
			if t.ServiceID != "" {
				scope = t.ServiceID
			}
			exp := "never"
			if t.ExpiresAt != nil {
				exp = t.ExpiresAt.Format("2006-01-02")
			}
			used := "-"
			if t.LastUsedAt != nil {
				used = t.LastUsedAt.Format(time.RFC3339)
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%v\t%s\t%s\n", t.ID, t.Name, scope, t.AllowWS, exp, used)
		}
		return tw.Flush()

	case "create":
		fs := flag.NewFlagSet("token create", flag.ContinueOnError)
		dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
		name := fs.String("name", "", "Token label (required)")
		serviceID := fs.String("service", "", "Restrict to service ID (empty = all services)")
		allowWS := fs.Bool("allow-ws", true, "Allow WebSocket upgrades")
		expireDays := fs.Int("expire-days", 0, "Expiration in days (0 = never)")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		var exp *time.Time
		if *expireDays > 0 {
			t := time.Now().UTC().AddDate(0, 0, *expireDays)
			exp = &t
		}
		st, err := storage.Open(*dataDir)
		if err != nil {
			return err
		}
		defer st.Close()
		tok, raw, err := st.CreateToken(*name, *serviceID, *allowWS, exp)
		if err != nil {
			return err
		}
		_ = st.LogAudit(domain.AuditEvent{
			Action: domain.ActionTokenCreated,
			Target: tok.ID,
			Result: domain.ResultOK,
			Detail: "CLI: " + tok.Name,
		})
		fmt.Printf("Created token id=%s name=%q\n", tok.ID, tok.Name)
		fmt.Printf("Token (shown once): %s\n", raw)
		return nil

	case "revoke", "rm":
		fs := flag.NewFlagSet("token revoke", flag.ContinueOnError)
		dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() == 0 {
			return fmt.Errorf("usage: keyway token revoke [--data-dir <dir>] <token-id>")
		}
		id := fs.Arg(0)
		st, err := storage.Open(*dataDir)
		if err != nil {
			return err
		}
		defer st.Close()
		if err := st.DeleteToken(id); err != nil {
			return err
		}
		_ = st.LogAudit(domain.AuditEvent{
			Action: domain.ActionTokenRevoked,
			Target: id,
			Result: domain.ResultOK,
			Detail: "CLI",
		})
		fmt.Printf("Revoked token %q\n", id)
		return nil

	default:
		return fmt.Errorf("unknown token subcommand %q (use list, create, revoke)", sub)
	}
}

// ---- local listening ports CLI ----

func runPortsCmd(args []string) error {
	fs := flag.NewFlagSet("ports", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	excludePort := fs.Int("exclude", domain.DefaultPort, "Gateway listen port to exclude")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var existing []domain.Service
	if st, err := storage.Open(*dataDir); err == nil {
		existing, _ = st.ListServices()
		_ = st.Close()
	}
	ports := sysports.DiscoverListening(context.Background(), *excludePort, existing)
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(ports)
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "PORT\tBIND\tPROCESS\tSTATUS")
	for _, p := range ports {
		status := "available"
		if p.Registered {
			status = "registered (" + p.ServiceName + ")"
		}
		proc := p.Process
		if proc == "" {
			proc = "-"
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\n", p.Port, p.Bind, proc, status)
	}
	return tw.Flush()
}

// ---- Web Push notification CLI ----

func runNotifyCmd(args []string) error {
	fs := flag.NewFlagSet("notify", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	title := fs.String("title", "", "Notification title")
	body := fs.String("body", "", "Notification body text")
	targetURL := fs.String("url", "/_/", "Target URL path inside Keyway (e.g. /_/ or /_/app/demo)")
	tag := fs.String("tag", "", "Optional notification collapse tag")
	asJSON := fs.Bool("json", false, "Output delivery result as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*title) == "" && strings.TrimSpace(*body) == "" {
		if fs.NArg() > 0 {
			*body = strings.Join(fs.Args(), " ")
		} else {
			return fmt.Errorf("usage: keyway notify --title <title> --body <message> [--url /_/app/...]")
		}
	}

	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	sender := push.NewSender(st)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := sender.SendAll(ctx, domain.PushPayload{
		Title: *title,
		Body:  *body,
		URL:   *targetURL,
		Tag:   *tag,
	})
	if err != nil {
		return err
	}
	_ = st.LogAudit(domain.AuditEvent{
		Action: domain.ActionPushSent,
		Target: "cli",
		Result: domain.ResultOK,
		Detail: fmt.Sprintf("%s (sent=%d failed=%d pruned=%d)", *title, res.Sent, res.Failed, res.Pruned),
	})
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(res)
	}
	if res.Total == 0 {
		fmt.Println("No subscribed devices yet. Open Keyway on your phone (Add to Home Screen) and enable notifications in Security.")
		return nil
	}
	fmt.Printf("Push delivered: sent=%d failed=%d pruned=%d (total=%d)\n", res.Sent, res.Failed, res.Pruned, res.Total)
	return nil
}

// ---- portable password prompt (works on macOS/Linux/Windows TTY + piped stdin) ----

var stdinReader = bufio.NewReader(os.Stdin)

func promptNewPassword() (string, error) {
	pw, err := readPasswordLine("Enter password (min 8 chars): ")
	if err != nil {
		return "", err
	}
	if len(pw) < domain.MinPasswordLen {
		return "", fmt.Errorf("password must be at least %d characters", domain.MinPasswordLen)
	}
	confirm, err := readPasswordLine("Confirm password: ")
	if err != nil {
		return "", err
	}
	if pw != confirm {
		return "", fmt.Errorf("passwords do not match")
	}
	return pw, nil
}

func readPasswordLine(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	line, err := stdinReader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
