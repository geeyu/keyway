package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
