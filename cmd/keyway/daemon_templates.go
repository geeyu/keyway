package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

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
