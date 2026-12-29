package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

const (
	systemdUnitName = "keyway.service"
	launchdLabel    = "com.keyway.gateway"
	launchdFileName = "com.keyway.gateway.plist"
)

type daemonConfig struct {
	BinaryPath   string
	Host         string
	Port         int
	DataDir      string
	Title        string
	PublicOrigin string
	TrustedProxy string
}

const daemonUsage = `Manage the Keyway background gateway service (systemd --user on Linux, launchd on macOS).

Usage:
  keyway daemon install [flags]   Install and start the background service
  keyway daemon status            Show service manager status and /_/healthz
  keyway daemon restart           Restart the background service and verify /_/healthz
  keyway daemon logs [flags]      Show recent service logs (-f to follow, -n lines)
  keyway daemon uninstall         Stop and remove the service definition (keeps data)

Run "keyway daemon <subcommand> --help" for detailed flags.
`

func defaultDaemonDataDir() string {
	return defaultDataDir()
}

func expandHomePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if p == "~" {
				return home
			}
			return filepath.Join(home, strings.TrimPrefix(p, "~/"))
		}
	}
	return p
}

func resolveExecutablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil && resolved != "" {
		return resolved, nil
	}
	return exe, nil
}

func systemdUnitPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "systemd", "user", systemdUnitName), nil
}

func launchdPlistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, "Library", "LaunchAgents", launchdFileName), nil
}

func isDaemonInstalled() bool {
	switch runtime.GOOS {
	case "linux":
		p, err := systemdUnitPath()
		if err != nil {
			return false
		}
		_, err = os.Stat(p)
		return err == nil
	case "darwin":
		p, err := launchdPlistPath()
		if err != nil {
			return false
		}
		_, err = os.Stat(p)
		return err == nil
	default:
		return false
	}
}

func daemonArgs(cfg daemonConfig) []string {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		host = domain.DefaultHost
	}
	port := cfg.Port
	if port <= 0 {
		port = domain.DefaultPort
	}
	args := []string{
		"serve",
		"--host", host,
		"--port", strconv.Itoa(port),
	}
	if dir := strings.TrimSpace(cfg.DataDir); dir != "" {
		args = append(args, "--data-dir", dir)
	}
	if title := strings.TrimSpace(cfg.Title); title != "" {
		args = append(args, "--title", title)
	}
	if origin := strings.TrimSpace(cfg.PublicOrigin); origin != "" {
		args = append(args, "--public-origin", origin)
	}
	if proxy := strings.TrimSpace(cfg.TrustedProxy); proxy != "" {
		args = append(args, "--trusted-proxy", proxy)
	}
	return args
}

func systemdQuote(s string) string {
	escaped := strings.ReplaceAll(s, "%", "%%")
	if escaped == "" || strings.ContainsAny(escaped, " \t\n\"'\\$") {
		escaped = strings.ReplaceAll(escaped, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, `"`, `\"`)
		return `"` + escaped + `"`
	}
	return escaped
}

// renderSystemdUnit generates a clean systemd --user unit file for Keyway.
func renderSystemdUnit(cfg daemonConfig) string {
	bin := strings.TrimSpace(cfg.BinaryPath)
	if bin == "" {
		bin = "keyway"
	}
	execParts := make([]string, 0, 12)
	execParts = append(execParts, systemdQuote(bin))
	for _, a := range daemonArgs(cfg) {
		execParts = append(execParts, systemdQuote(a))
	}

	var b strings.Builder
	b.WriteString("[Unit]\n")
	b.WriteString("Description=Keyway Authenticated Reverse Proxy Gateway\n")
	b.WriteString("After=network-online.target\n")
	b.WriteString("Wants=network-online.target\n\n")
	b.WriteString("[Service]\n")
	b.WriteString("Type=simple\n")
	b.WriteString("ExecStart=" + strings.Join(execParts, " ") + "\n")
	b.WriteString("ExecReload=/bin/kill -HUP $MAINPID\n")
	b.WriteString("Restart=always\n")
	b.WriteString("RestartSec=2\n")
	b.WriteString("LimitNOFILE=65535\n")
	if dir := strings.TrimSpace(cfg.DataDir); dir != "" {
		b.WriteString("Environment=KEYWAY_DATA_DIR=" + systemdQuote(dir) + "\n")
	}
	b.WriteString("\n[Install]\n")
	b.WriteString("WantedBy=default.target\n")
	return b.String()
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

// renderLaunchdPlist generates a clean macOS LaunchAgent plist for Keyway.
func renderLaunchdPlist(cfg daemonConfig) string {
	bin := strings.TrimSpace(cfg.BinaryPath)
	if bin == "" {
		bin = "keyway"
	}
	dataDir := strings.TrimSpace(cfg.DataDir)
	logPath := "keyway.log"
	if dataDir != "" {
		logPath = filepath.Join(dataDir, "keyway.log")
	}

	progArgs := append([]string{bin}, daemonArgs(cfg)...)

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString(`<plist version="1.0">` + "\n")
	b.WriteString("<dict>\n")
	b.WriteString("\t<key>Label</key>\n")
	b.WriteString("\t<string>" + launchdLabel + "</string>\n")
	b.WriteString("\t<key>ProgramArguments</key>\n")
	b.WriteString("\t<array>\n")
	for _, a := range progArgs {
		b.WriteString("\t\t<string>" + xmlEscape(a) + "</string>\n")
	}
	b.WriteString("\t</array>\n")
	if dataDir != "" {
		b.WriteString("\t<key>EnvironmentVariables</key>\n")
		b.WriteString("\t<dict>\n")
		b.WriteString("\t\t<key>KEYWAY_DATA_DIR</key>\n")
		b.WriteString("\t\t<string>" + xmlEscape(dataDir) + "</string>\n")
		b.WriteString("\t</dict>\n")
	}
	b.WriteString("\t<key>RunAtLoad</key>\n")
	b.WriteString("\t<true/>\n")
	b.WriteString("\t<key>KeepAlive</key>\n")
	b.WriteString("\t<true/>\n")
	b.WriteString("\t<key>StandardOutPath</key>\n")
	b.WriteString("\t<string>" + xmlEscape(logPath) + "</string>\n")
	b.WriteString("\t<key>StandardErrorPath</key>\n")
	b.WriteString("\t<string>" + xmlEscape(logPath) + "</string>\n")
	b.WriteString("</dict>\n")
	b.WriteString("</plist>\n")
	return b.String()
}

func runDaemonCmd(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Print(daemonUsage)
		return nil
	}
	sub := args[0]
	rest := args[1:]

	switch sub {
	case "install":
		return runDaemonInstall(rest)
	case "status":
		return runDaemonStatus(rest)
	case "restart":
		return runDaemonRestart(rest)
	case "logs":
		return runDaemonLogs(rest)
	case "uninstall", "remove":
		return runDaemonUninstall(rest)
	default:
		return fmt.Errorf("unknown daemon subcommand %q\n\n%s", sub, daemonUsage)
	}
}

func runDaemonInstall(args []string) error {
	fs := flag.NewFlagSet("daemon install", flag.ContinueOnError)
	port := fs.Int("port", envIntOrDefault("KEYWAY_PORT", domain.DefaultPort), "Listen port (1-65535)")
	host := fs.String("host", envOrDefault("KEYWAY_HOST", domain.DefaultHost), "Listen address")
	dataDirFlag := fs.String("data-dir", defaultDaemonDataDir(), "Data directory for keyway.db and logs")
	title := fs.String("title", envOrDefault("KEYWAY_TITLE", ""), "Optional runtime site title override (empty = use SQLite setting)")
	publicOrigin := fs.String("public-origin", envOrDefault("KEYWAY_PUBLIC_ORIGIN", ""), "Public origin URL (e.g. https://gateway.example.com)")
	trustedProxy := fs.String("trusted-proxy", envOrDefault("KEYWAY_TRUSTED_PROXY", ""), "Trusted reverse proxy CIDR (e.g. 127.0.0.1/32)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *port < 1 || *port > 65535 {
		return fmt.Errorf("invalid --port %d (must be 1-65535)", *port)
	}
	normOrigin, err := domain.ValidatePublicOrigin(*publicOrigin)
	if err != nil {
		return err
	}
	normProxy, err := domain.ValidateTrustedProxy(*trustedProxy)
	if err != nil {
		return err
	}

	absDataDir, err := filepath.Abs(expandHomePath(*dataDirFlag))
	if err != nil {
		return fmt.Errorf("resolve data-dir: %w", err)
	}
	if err := os.MkdirAll(absDataDir, 0700); err != nil {
		return fmt.Errorf("create data-dir %s: %w", absDataDir, err)
	}

	binPath, err := resolveExecutablePath()
	if err != nil {
		return err
	}

	cfg := daemonConfig{
		BinaryPath:   binPath,
		Host:         strings.TrimSpace(*host),
		Port:         *port,
		DataDir:      absDataDir,
		Title:        strings.TrimSpace(*title),
		PublicOrigin: normOrigin,
		TrustedProxy: normProxy,
	}

	switch runtime.GOOS {
	case "linux":
		unitPath, err := systemdUnitPath()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(unitPath), 0755); err != nil {
			return fmt.Errorf("create systemd user dir: %w", err)
		}
		if err := os.WriteFile(unitPath, []byte(renderSystemdUnit(cfg)), 0644); err != nil {
			return fmt.Errorf("write unit file %s: %w", unitPath, err)
		}
		fmt.Printf("Wrote systemd unit: %s\n", unitPath)
		if err := runCommandInteractive("systemctl", "--user", "daemon-reload"); err != nil {
			return fmt.Errorf("systemctl --user daemon-reload: %w", err)
		}
		if err := runCommandInteractive("systemctl", "--user", "enable", "--now", systemdUnitName); err != nil {
			return fmt.Errorf("systemctl --user enable --now %s: %w", systemdUnitName, err)
		}
		fmt.Println()
		fmt.Println("Tip: To keep Keyway running after SSH logout, enable user lingering:")
		fmt.Println("  loginctl enable-linger \"$USER\"")
		fmt.Println()
		printDaemonHealthCheck(cfg.Port)
		return nil

	case "darwin":
		plistPath, err := launchdPlistPath()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(plistPath), 0755); err != nil {
			return fmt.Errorf("create LaunchAgents dir: %w", err)
		}
		if err := os.WriteFile(plistPath, []byte(renderLaunchdPlist(cfg)), 0644); err != nil {
			return fmt.Errorf("write plist %s: %w", plistPath, err)
		}
		fmt.Printf("Wrote launchd plist: %s\n", plistPath)
		_ = exec.Command("launchctl", "unload", plistPath).Run()
		if err := runCommandInteractive("launchctl", "load", "-w", plistPath); err != nil {
			return fmt.Errorf("launchctl load -w %s: %w", plistPath, err)
		}
		printDaemonHealthCheck(cfg.Port)
		return nil

	default:
		return fmt.Errorf("daemon install is only supported on Linux (systemd) and macOS (launchd), not %s", runtime.GOOS)
	}
}

func printDaemonHealthCheck(port int) {
	ver, err := waitForHealthz(port, 5*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: /_/healthz on 127.0.0.1:%d not yet reachable: %v\n", port, err)
		fmt.Fprintln(os.Stderr, "Run `keyway daemon logs` to inspect startup output.")
		return
	}
	fmt.Printf("Gateway healthy: http://127.0.0.1:%d/_/healthz (version=%s)\n", port, ver)
}

func runDaemonStatus(args []string) error {
	fs := flag.NewFlagSet("daemon status", flag.ContinueOnError)
	port := fs.Int("port", 0, "Gateway port for /_/healthz check (0 = auto-detect)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	checkPort := *port
	if checkPort <= 0 {
		checkPort = detectDaemonPort()
	}

	switch runtime.GOOS {
	case "linux":
		unitPath, err := systemdUnitPath()
		if err != nil {
			return err
		}
		if _, err := os.Stat(unitPath); os.IsNotExist(err) {
			fmt.Printf("Not installed (%s not found). Run `keyway daemon install`.\n", unitPath)
		} else {
			cmd := exec.Command("systemctl", "--user", "status", systemdUnitName, "--no-pager")
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			_ = cmd.Run() // exit code 3 means inactive; still print healthz below
		}
	case "darwin":
		plistPath, err := launchdPlistPath()
		if err != nil {
			return err
		}
		if _, err := os.Stat(plistPath); os.IsNotExist(err) {
			fmt.Printf("Not installed (%s not found). Run `keyway daemon install`.\n", plistPath)
		} else {
			cmd := exec.Command("launchctl", "list", launchdLabel)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err != nil {
				fmt.Printf("launchd job %s is not currently loaded (%s)\n", launchdLabel, plistPath)
			}
		}
	default:
		return fmt.Errorf("daemon status is unsupported on %s", runtime.GOOS)
	}

	if ok, ver, err := checkHealthz(checkPort, 2*time.Second); err == nil && ok {
		fmt.Printf("\nhealthz: ok (http://127.0.0.1:%d/_/healthz, version=%s)\n", checkPort, ver)
	} else {
		fmt.Printf("\nhealthz: unreachable (http://127.0.0.1:%d/_/healthz: %v)\n", checkPort, err)
	}
	return nil
}

func runDaemonRestart(args []string) error {
	fs := flag.NewFlagSet("daemon restart", flag.ContinueOnError)
	port := fs.Int("port", 0, "Gateway port for /_/healthz verification (0 = auto-detect)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	checkPort := *port
	if checkPort <= 0 {
		checkPort = detectDaemonPort()
	}
	if err := restartInstalledDaemon(); err != nil {
		return err
	}
	printDaemonHealthCheck(checkPort)
	return nil
}

func restartInstalledDaemon() error {
	switch runtime.GOOS {
	case "linux":
		if err := runCommandInteractive("systemctl", "--user", "restart", systemdUnitName); err != nil {
			return fmt.Errorf("systemctl --user restart %s: %w", systemdUnitName, err)
		}
		return nil
	case "darwin":
		plistPath, err := launchdPlistPath()
		if err != nil {
			return err
		}
		if _, err := os.Stat(plistPath); err != nil {
			return fmt.Errorf("launchd plist not found at %s: %w", plistPath, err)
		}
		_ = exec.Command("launchctl", "unload", plistPath).Run()
		if err := runCommandInteractive("launchctl", "load", "-w", plistPath); err != nil {
			return fmt.Errorf("launchctl load -w %s: %w", plistPath, err)
		}
		return nil
	default:
		return fmt.Errorf("daemon restart is unsupported on %s", runtime.GOOS)
	}
}

func runDaemonLogs(args []string) error {
	fs := flag.NewFlagSet("daemon logs", flag.ContinueOnError)
	follow := fs.Bool("f", false, "Follow log output")
	followLong := fs.Bool("follow", false, "Follow log output")
	lines := fs.Int("n", 100, "Number of lines to display")
	dataDir := fs.String("data-dir", "", "Data directory (macOS log path override)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	doFollow := *follow || *followLong
	if *lines <= 0 {
		*lines = 100
	}

	switch runtime.GOOS {
	case "linux":
		jArgs := []string{"--user", "-u", systemdUnitName, "-n", strconv.Itoa(*lines), "--no-pager"}
		if doFollow {
			jArgs = append(jArgs, "-f")
		}
		return runCommandInteractive("journalctl", jArgs...)
	case "darwin":
		dir := strings.TrimSpace(*dataDir)
		if dir == "" {
			dir = detectDaemonDataDir()
		}
		if dir == "" {
			dir = defaultDaemonDataDir()
		}
		logPath := filepath.Join(expandHomePath(dir), "keyway.log")
		tArgs := []string{"-n", strconv.Itoa(*lines)}
		if doFollow {
			tArgs = append(tArgs, "-f")
		}
		tArgs = append(tArgs, logPath)
		return runCommandInteractive("tail", tArgs...)
	default:
		return fmt.Errorf("daemon logs is unsupported on %s", runtime.GOOS)
	}
}

func runDaemonUninstall(args []string) error {
	fs := flag.NewFlagSet("daemon uninstall", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	switch runtime.GOOS {
	case "linux":
		unitPath, err := systemdUnitPath()
		if err != nil {
			return err
		}
		_ = exec.Command("systemctl", "--user", "disable", "--now", systemdUnitName).Run()
		if err := os.Remove(unitPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove %s: %w", unitPath, err)
		}
		_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
		fmt.Printf("Removed systemd service %s (database and data directory were not touched).\n", unitPath)
		return nil
	case "darwin":
		plistPath, err := launchdPlistPath()
		if err != nil {
			return err
		}
		_ = exec.Command("launchctl", "unload", "-w", plistPath).Run()
		if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove %s: %w", plistPath, err)
		}
		fmt.Printf("Removed launchd plist %s (database and data directory were not touched).\n", plistPath)
		return nil
	default:
		return fmt.Errorf("daemon uninstall is unsupported on %s", runtime.GOOS)
	}
}

func runCommandInteractive(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

var (
	systemdPortRe    = regexp.MustCompile(`--port(?:=|\s+)(\d+)`)
	systemdDataDirRe = regexp.MustCompile(`Environment=KEYWAY_DATA_DIR=("[^"]+"|\S+)`)
	systemdFlagDirRe = regexp.MustCompile(`--data-dir(?:=|\s+)("[^"]+"|\S+)`)
	systemdWorkDirRe = regexp.MustCompile(`(?m)^WorkingDirectory=(.+)$`)
	plistPortRe      = regexp.MustCompile(`<string>--port</string>\s*<string>(\d+)</string>`)
	plistDataDirRe   = regexp.MustCompile(`<string>--data-dir</string>\s*<string>([^<]+)</string>`)
)

func detectDaemonPort() int {
	switch runtime.GOOS {
	case "linux":
		if p, err := systemdUnitPath(); err == nil {
			if b, err := os.ReadFile(p); err == nil {
				if m := systemdPortRe.FindStringSubmatch(string(b)); len(m) == 2 {
					if n, err := strconv.Atoi(m[1]); err == nil && n >= 1 && n <= 65535 {
						return n
					}
				}
			}
		}
	case "darwin":
		if p, err := launchdPlistPath(); err == nil {
			if b, err := os.ReadFile(p); err == nil {
				if m := plistPortRe.FindStringSubmatch(string(b)); len(m) == 2 {
					if n, err := strconv.Atoi(m[1]); err == nil && n >= 1 && n <= 65535 {
						return n
					}
				}
			}
		}
	}
	return envIntOrDefault("KEYWAY_PORT", domain.DefaultPort)
}

func detectDaemonDataDir() string {
	switch runtime.GOOS {
	case "linux":
		if p, err := systemdUnitPath(); err == nil {
			if b, err := os.ReadFile(p); err == nil {
				content := string(b)
				if m := systemdDataDirRe.FindStringSubmatch(content); len(m) == 2 {
					return strings.Trim(m[1], `"`)
				}
				if m := systemdFlagDirRe.FindStringSubmatch(content); len(m) == 2 {
					return strings.Trim(m[1], `"`)
				}
				if m := systemdWorkDirRe.FindStringSubmatch(content); len(m) == 2 {
					wd := strings.TrimSpace(strings.Trim(m[1], `"`))
					candidate := filepath.Join(wd, "data")
					if _, serr := os.Stat(filepath.Join(candidate, "keyway.db")); serr == nil {
						return candidate
					}
				}
			}
		}
	case "darwin":
		if p, err := launchdPlistPath(); err == nil {
			if b, err := os.ReadFile(p); err == nil {
				if m := plistDataDirRe.FindStringSubmatch(string(b)); len(m) == 2 {
					return strings.TrimSpace(m[1])
				}
			}
		}
	}
	return ""
}

func checkHealthz(port int, timeout time.Duration) (bool, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	url := fmt.Sprintf("http://127.0.0.1:%d/_/healthz", port)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, "", err
	}
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return false, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		OK      bool   `json:"ok"`
		Version string `json:"version"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return false, "", fmt.Errorf("invalid healthz JSON: %w", err)
	}
	if !payload.OK {
		return false, payload.Version, fmt.Errorf("healthz returned ok=false")
	}
	return true, payload.Version, nil
}

func waitForHealthz(port int, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		ok, ver, err := checkHealthz(port, 1200*time.Millisecond)
		if err == nil && ok {
			return ver, nil
		}
		lastErr = err
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("timed out waiting for /_/healthz")
	}
	return "", lastErr
}
