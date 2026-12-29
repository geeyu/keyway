package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

type remoteConfig struct {
	SSHHost      string `json:"ssh_host"`
	RemoteBin    string `json:"remote_bin"`
	PublicOrigin string `json:"public_origin,omitempty"`
	LANOrigin    string `json:"lan_origin,omitempty"`
}

func remoteConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".keyway-remote.json"
	}
	return filepath.Join(home, ".config", "keyway", "remote.json")
}

func loadRemoteConfig() remoteConfig {
	cfg := remoteConfig{
		SSHHost:   "server",
		RemoteBin: "keyway",
	}
	if b, err := os.ReadFile(remoteConfigPath()); err == nil {
		_ = json.Unmarshal(b, &cfg)
	}
	if v := strings.TrimSpace(os.Getenv("KEYWAY_SSH_HOST")); v != "" {
		cfg.SSHHost = v
	}
	if v := strings.TrimSpace(os.Getenv("KEYWAY_REMOTE_BIN")); v != "" {
		cfg.RemoteBin = v
	}
	if cfg.SSHHost == "" {
		cfg.SSHHost = "server"
	}
	if cfg.RemoteBin == "" {
		cfg.RemoteBin = "keyway"
	}
	return cfg
}

func saveRemoteConfig(cfg remoteConfig) error {
	p := remoteConfigPath()
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(b, '\n'), 0600)
}

// shellQuote quotes a single argument safely for POSIX sh / bash.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// remoteBinExpr expands leading "~/" unquoted while quoting the rest safely.
// For bare command names such as "keyway", it prepends "$HOME/.local/bin" to PATH
// so non-login SSH shells automatically locate binaries installed under ~/.local/bin.
func remoteBinExpr(bin string) string {
	bin = strings.TrimSpace(bin)
	if bin == "" {
		bin = "keyway"
	}
	if strings.HasPrefix(bin, "~/") {
		return "$HOME/" + shellQuote(strings.TrimPrefix(bin, "~/"))
	}
	if bin == "keyway" {
		return `PATH="$HOME/.local/bin:$PATH" keyway`
	}
	if !strings.Contains(bin, "/") {
		return `PATH="$HOME/.local/bin:$PATH" ` + shellQuote(bin)
	}
	return shellQuote(bin)
}

func runSSHOutput(ctx context.Context, sshHost, remoteCmd string) (string, error) {
	cmd := exec.CommandContext(ctx, "ssh",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=10",
		sshHost,
		remoteCmd,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg != "" {
			return "", fmt.Errorf("ssh %s failed: %s", sshHost, msg)
		}
		return "", fmt.Errorf("ssh %s failed: %w", sshHost, err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func runSSHInteractive(sshHost, remoteCmd string) error {
	cmd := exec.Command("ssh",
		"-o", "ConnectTimeout=10",
		sshHost,
		remoteCmd,
	)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// ---- keyway remote <subcommand> ----

const remoteUsage = `Manage a remote Keyway gateway over SSH from your Mac / laptop.

Usage:
  keyway remote init [--ssh server] [--bin path] [--public url] [--lan url]
  keyway remote ls [flags]              List services on remote gateway
  keyway remote add [flags]             Add a service on remote gateway
  keyway remote update [flags]          Update a service on remote gateway
  keyway remote rm <service-id>         Remove a service on remote gateway
  keyway remote ports [--json]          Scan active listening ports on remote host
  keyway remote share <list|create|revoke> ...
  keyway remote token <list|create|revoke> ...
  keyway remote notify --title ... --body ... [--url /_/app/...]
  keyway remote status                  Show remote systemd status & healthz
  keyway remote upgrade [--version vX.Y.Z] [--check] [--repo owner/repo]
                                        Upgrade Keyway binary on remote gateway

Override host anytime via KEYWAY_SSH_HOST or configure once via "keyway remote init".
`

// shouldRunLocallyOnGatewayHost returns true when the caller is running directly
// on the Keyway gateway host itself (no remote.json, no KEYWAY_SSH_HOST override,
// and a local keyway.db exists in defaultDataDir).
func shouldRunLocallyOnGatewayHost() bool {
	if strings.TrimSpace(os.Getenv("KEYWAY_SSH_HOST")) != "" {
		return false
	}
	if _, err := os.Stat(remoteConfigPath()); err == nil {
		return false
	}
	_, err := os.Stat(filepath.Join(defaultDataDir(), "keyway.db"))
	return err == nil
}

func runRemoteCmd(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Print(remoteUsage)
		return nil
	}

	cfg := loadRemoteConfig()
	sub := args[0]
	rest := args[1:]

	if sub != "init" && sub != "config" && shouldRunLocallyOnGatewayHost() {
		fmt.Fprintln(os.Stderr, "[keyway] local gateway detected on this host; running directly without SSH")
		return dispatchLocalRemoteSubcmd(sub, rest)
	}

	switch sub {
	case "init", "config":
		fs := flag.NewFlagSet("remote init", flag.ContinueOnError)
		sshHost := fs.String("ssh", cfg.SSHHost, "SSH host alias or user@host")
		remoteBin := fs.String("bin", cfg.RemoteBin, "Path to keyway binary on remote host")
		pubOrigin := fs.String("public", cfg.PublicOrigin, "Gateway public origin (e.g. https://gateway.example.com)")
		lanOrigin := fs.String("lan", cfg.LANOrigin, "Gateway LAN/mesh origin (e.g. http://100.64.0.5:1314)")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		cfg.SSHHost = strings.TrimSpace(*sshHost)
		cfg.RemoteBin = strings.TrimSpace(*remoteBin)
		cfg.PublicOrigin = strings.TrimRight(strings.TrimSpace(*pubOrigin), "/")
		cfg.LANOrigin = strings.TrimRight(strings.TrimSpace(*lanOrigin), "/")
		if err := saveRemoteConfig(cfg); err != nil {
			return err
		}
		fmt.Printf("Saved remote config to %s\n", remoteConfigPath())
		fmt.Printf("  ssh_host:      %s\n", cfg.SSHHost)
		fmt.Printf("  remote_bin:    %s\n", cfg.RemoteBin)
		if cfg.PublicOrigin != "" {
			fmt.Printf("  public_origin: %s\n", cfg.PublicOrigin)
		}
		if cfg.LANOrigin != "" {
			fmt.Printf("  lan_origin:    %s\n", cfg.LANOrigin)
		}
		return nil

	case "status":
		remoteCmd := fmt.Sprintf(
			`printf "service: "; systemctl --user is-active keyway.service 2>/dev/null || echo unknown; `+
				`printf "healthz: "; curl -sS --max-time 3 http://127.0.0.1:1314/_/healthz || echo unreachable; echo ""; `+
				`%s service list`,
			remoteBinExpr(cfg.RemoteBin),
		)
		return runSSHInteractive(cfg.SSHHost, remoteCmd)

	case "ls", "list":
		return forwardRemoteKeyway(cfg, append([]string{"service", "list"}, rest...))
	case "add":
		return forwardRemoteKeyway(cfg, append([]string{"service", "add"}, rest...))
	case "update":
		return forwardRemoteKeyway(cfg, append([]string{"service", "update"}, rest...))
	case "rm", "delete":
		return forwardRemoteKeyway(cfg, append([]string{"service", "rm"}, rest...))
	case "ports":
		return forwardRemoteKeyway(cfg, append([]string{"ports"}, rest...))
	case "share":
		return forwardRemoteKeyway(cfg, append([]string{"share"}, rest...))
	case "token":
		return forwardRemoteKeyway(cfg, append([]string{"token"}, rest...))
	case "notify":
		return forwardRemoteKeyway(cfg, append([]string{"notify"}, rest...))
	case "service":
		return forwardRemoteKeyway(cfg, append([]string{"service"}, rest...))
	case "upgrade":
		return forwardRemoteKeyway(cfg, append([]string{"upgrade"}, rest...))
	default:
		return fmt.Errorf("unknown remote subcommand %q\n\n%s", sub, remoteUsage)
	}
}

func dispatchLocalRemoteSubcmd(sub string, rest []string) error {
	switch sub {
	case "status":
		if err := runDoctorCmd(nil); err != nil {
			return err
		}
		return runServiceCmd([]string{"list"})
	case "ls", "list":
		return runServiceCmd(append([]string{"list"}, rest...))
	case "add":
		return runServiceCmd(append([]string{"add"}, rest...))
	case "update":
		return runServiceCmd(append([]string{"update"}, rest...))
	case "rm", "delete":
		return runServiceCmd(append([]string{"rm"}, rest...))
	case "ports":
		return runPortsCmd(rest)
	case "share":
		return runShareCmd(rest)
	case "token":
		return runTokenCmd(rest)
	case "notify":
		return runNotifyCmd(rest)
	case "service":
		return runServiceCmd(rest)
	case "upgrade":
		return runUpgradeCmd(rest)
	default:
		return fmt.Errorf("unknown remote subcommand %q\n\n%s", sub, remoteUsage)
	}
}

func forwardRemoteKeyway(cfg remoteConfig, subArgs []string) error {
	parts := make([]string, 0, len(subArgs)+1)
	parts = append(parts, remoteBinExpr(cfg.RemoteBin))
	for _, a := range subArgs {
		parts = append(parts, shellQuote(a))
	}
	return runSSHInteractive(cfg.SSHHost, strings.Join(parts, " "))
}

// ---- keyway expose <local_port> [flags] (Private ngrok over SSH Reverse Tunnel) ----

const exposeUsage = `Expose a local Mac / dev port through your remote Keyway gateway via SSH reverse tunnel.

Usage:
  keyway expose <local_port> [flags]

Examples:
  keyway expose 5173                                  # Private (owner login required)
  keyway expose 3000 --path /demo --access public     # Public URL, no login required
  keyway expose 8080 --path /api --access lan         # Direct LAN/mesh free, public requires login
  keyway expose 3000 --path /preview --share 1h       # Private + print 1-hour guest share link

Flags:
`

func runExposeCmd(args []string) error {
	cfg := loadRemoteConfig()
	fs := flag.NewFlagSet("expose", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, exposeUsage)
		fs.PrintDefaults()
	}

	// Allow `keyway expose 3000 --path /demo` (port before flags) OR `keyway expose --path /demo 3000`.
	var portArg string
	var flagArgs []string
	for _, a := range args {
		if portArg == "" && !strings.HasPrefix(a, "-") {
			if p, err := strconv.Atoi(a); err == nil && p >= 1 && p <= 65535 {
				portArg = a
				continue
			}
		}
		flagArgs = append(flagArgs, a)
	}

	sshHost := fs.String("ssh", cfg.SSHHost, "Remote gateway SSH host alias")
	remoteBin := fs.String("bin", cfg.RemoteBin, "Path to keyway binary on remote gateway")
	localHost := fs.String("local-host", "127.0.0.1", "Local target host reachable from this machine")
	pathSlug := fs.String("path", "", "Gateway path slug (e.g. /demo; defaults to /mac-<port>)")
	name := fs.String("name", "", "Display name in Keyway (defaults to Mac :<port>)")
	access := fs.String("access", "private", "Access mode: private | lan | lan_only | public")
	shareTTL := fs.String("share", "", "Also create a temporary guest share link (e.g. 30m, 1h, 24h)")
	shareMaxUses := fs.Int("max-uses", 0, "Max redemptions for --share link (0 = unlimited)")
	category := fs.String("category", "Mac 共享", "Category group")
	remotePort := fs.Int("remote-port", 0, "Fixed remote loopback port on gateway (0 = auto-allocate)")
	ws := fs.Bool("websocket", true, "Allow WebSocket upgrade")
	keep := fs.Bool("keep", false, "Keep service registered on gateway after Ctrl+C")
	if err := fs.Parse(flagArgs); err != nil {
		return err
	}
	if portArg == "" && fs.NArg() > 0 {
		portArg = fs.Arg(0)
	}
	localPort, err := strconv.Atoi(portArg)
	if err != nil || localPort < 1 || localPort > 65535 {
		fs.Usage()
		return fmt.Errorf("valid local port (1-65535) is required")
	}

	am, err := domain.ValidateAccessMode(domain.AccessMode(*access))
	if err != nil {
		return err
	}
	if *shareTTL != "" {
		if d, derr := time.ParseDuration(strings.TrimSpace(*shareTTL)); derr != nil || d <= 0 {
			return fmt.Errorf("invalid --share duration %q (use e.g. 30m, 1h, 24h)", *shareTTL)
		}
	}

	// Quick non-blocking hint if local service isn't listening yet.
	if conn, derr := net.DialTimeout("tcp", net.JoinHostPort(*localHost, strconv.Itoa(localPort)), 300*time.Millisecond); derr != nil {
		fmt.Fprintf(os.Stderr, "[keyway] note: %s:%d is not listening yet (tunnel will forward as soon as your local app starts)\n", *localHost, localPort)
	} else {
		_ = conn.Close()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	rPort := *remotePort
	if rPort <= 0 {
		out, err := runSSHOutput(ctx, *sshHost,
			`python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()'`)
		if err != nil {
			return fmt.Errorf("allocate remote port: %w", err)
		}
		rPort, err = strconv.Atoi(strings.TrimSpace(out))
		if err != nil || rPort < 1024 || rPort > 65535 {
			return fmt.Errorf("invalid allocated remote port %q", out)
		}
	}

	svcName := strings.TrimSpace(*name)
	if svcName == "" {
		svcName = fmt.Sprintf("Mac :%d", localPort)
	}
	svcPath := strings.TrimSpace(*pathSlug)
	if svcPath == "" {
		svcPath = fmt.Sprintf("/mac-%d", localPort)
	}

	addParts := []string{
		remoteBinExpr(*remoteBin),
		"service", "add", "--json",
		"--name", shellQuote(svcName),
		"--description", shellQuote(fmt.Sprintf("SSH 反向隧道转发自 %s:%d", *localHost, localPort)),
		"--host", "127.0.0.1",
		"--port", strconv.Itoa(rPort),
		"--path", shellQuote(svcPath),
		"--access", shellQuote(string(am)),
		"--category", shellQuote(*category),
		"--icon", "preset:server",
		fmt.Sprintf("--websocket=%v", *ws),
	}
	addOut, err := runSSHOutput(ctx, *sshHost, strings.Join(addParts, " "))
	if err != nil {
		return fmt.Errorf("register remote service: %w", err)
	}
	var added domain.Service
	if err := json.Unmarshal([]byte(addOut), &added); err != nil {
		return fmt.Errorf("parse remote service response: %w (raw=%q)", err, addOut)
	}

	cleanupService := func() {
		if *keep {
			return
		}
		cctx, ccancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer ccancel()
		rmCmd := fmt.Sprintf("%s service rm %s", remoteBinExpr(*remoteBin), shellQuote(added.ID))
		if _, rerr := runSSHOutput(cctx, *sshHost, rmCmd); rerr != nil {
			fmt.Fprintf(os.Stderr, "[keyway] warning: failed to remove remote route %q: %v\n", added.ID, rerr)
		} else {
			fmt.Printf("[keyway] removed temporary route /p%s/ (id=%s)\n", added.Path, added.ID)
		}
	}

	// Optional temporary share link.
	shareURL := ""
	if strings.TrimSpace(*shareTTL) != "" {
		shParts := []string{
			remoteBinExpr(*remoteBin),
			"share", "create", "--json",
			"--service", shellQuote(added.ID),
			"--name", shellQuote("Mac expose :" + strconv.Itoa(localPort)),
			"--ttl", shellQuote(strings.TrimSpace(*shareTTL)),
			"--max-uses", strconv.Itoa(*shareMaxUses),
			fmt.Sprintf("--allow-ws=%v", *ws),
		}
		shOut, serr := runSSHOutput(ctx, *sshHost, strings.Join(shParts, " "))
		if serr != nil {
			cleanupService()
			return fmt.Errorf("create share link: %w", serr)
		}
		var parsed struct {
			ShareURL string `json:"share_url"`
		}
		if err := json.Unmarshal([]byte(shOut), &parsed); err == nil {
			shareURL = parsed.ShareURL
		}
	}

	// Discover public_origin if not set in local remote config.
	pubOrigin := cfg.PublicOrigin
	if pubOrigin == "" {
		if out, oerr := runSSHOutput(ctx, *sshHost, remoteBinExpr(*remoteBin)+" doctor --json"); oerr == nil && out != "" {
			var rep struct {
				PublicOrigin string `json:"public_origin"`
			}
			if json.Unmarshal([]byte(out), &rep) == nil && strings.TrimSpace(rep.PublicOrigin) != "" {
				pubOrigin = strings.TrimRight(strings.TrimSpace(rep.PublicOrigin), "/")
			}
		}
	}

	// Launch SSH reverse tunnel.
	forwardSpec := fmt.Sprintf("127.0.0.1:%d:%s:%d", rPort, *localHost, localPort)
	sshCmd := exec.Command("ssh",
		"-N",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		"-R", forwardSpec,
		*sshHost,
	)
	var sshErr bytes.Buffer
	sshCmd.Stderr = &sshErr
	if err := sshCmd.Start(); err != nil {
		cleanupService()
		return fmt.Errorf("start ssh reverse tunnel: %w", err)
	}

	tunnelDone := make(chan error, 1)
	go func() {
		tunnelDone <- sshCmd.Wait()
	}()

	// Wait briefly to catch immediate tunnel startup errors (e.g. port bind refused).
	select {
	case err := <-tunnelDone:
		cleanupService()
		msg := strings.TrimSpace(sshErr.String())
		if msg != "" {
			return fmt.Errorf("ssh tunnel exited early: %s", msg)
		}
		return fmt.Errorf("ssh tunnel exited early: %w", err)
	case <-time.After(700 * time.Millisecond):
	}

	proxyPath := domain.ProxyPrefix + added.Path + "/"
	appPath := domain.SystemPrefix + "/app" + added.Path
	fmt.Println()
	fmt.Printf("  Keyway Tunnel Active (%s)\n", added.Name)
	fmt.Printf("  ─────────────────────────────────────────────────────\n")
	fmt.Printf("  Local Target : http://%s:%d\n", *localHost, localPort)
	fmt.Printf("  SSH Tunnel   : %s (127.0.0.1:%d)\n", *sshHost, rPort)
	fmt.Printf("  Access Mode  : %s\n", added.EffectiveAccessMode())
	if pubOrigin != "" && added.EffectiveAccessMode() != domain.AccessLANOnly {
		fmt.Printf("  Public URL   : %s%s\n", pubOrigin, proxyPath)
		fmt.Printf("  App Shell    : %s%s  (installable PWA)\n", pubOrigin, appPath)
	}
	if cfg.LANOrigin != "" {
		fmt.Printf("  LAN/Mesh URL : %s%s\n", cfg.LANOrigin, proxyPath)
	}
	if shareURL != "" {
		fmt.Printf("  Guest Share  : %s  (ttl=%s)\n", shareURL, *shareTTL)
	}
	fmt.Printf("  ─────────────────────────────────────────────────────\n")
	if *keep {
		fmt.Println("  Press Ctrl+C to close tunnel (--keep enabled: route will remain).")
	} else {
		fmt.Println("  Press Ctrl+C to stop tunnel and remove temporary route.")
	}
	fmt.Println()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	select {
	case <-sigCh:
		fmt.Println("\n[keyway] shutting down tunnel...")
		if sshCmd.Process != nil {
			_ = sshCmd.Process.Signal(syscall.SIGTERM)
		}
		select {
		case <-tunnelDone:
		case <-time.After(2 * time.Second):
			if sshCmd.Process != nil {
				_ = sshCmd.Process.Kill()
			}
			<-tunnelDone
		}
		cleanupService()
		return nil
	case err := <-tunnelDone:
		cleanupService()
		if err != nil {
			msg := strings.TrimSpace(sshErr.String())
			if msg != "" {
				return fmt.Errorf("tunnel disconnected: %s", msg)
			}
			return fmt.Errorf("tunnel disconnected: %w", err)
		}
		return nil
	}
}
