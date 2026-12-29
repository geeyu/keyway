package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
	"github.com/geeyu/keyway/internal/sysports"
)

type doctorCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"` // "ok", "warn", "fail"
	Detail string `json:"detail"`
	Hint   string `json:"hint,omitempty"`
}

type doctorReport struct {
	OK           bool          `json:"ok"`
	Version      string        `json:"version"`
	Commit       string        `json:"commit,omitempty"`
	OS           string        `json:"os"`
	Arch         string        `json:"arch"`
	PublicOrigin string        `json:"public_origin,omitempty"`
	Checks       []doctorCheck `json:"checks"`
}

func runDoctorCmd(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "Output machine-readable JSON report")
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory containing keyway.db")
	port := fs.Int("port", envIntOrDefault("KEYWAY_PORT", domain.DefaultPort), "Gateway listen port to probe")
	if err := fs.Parse(args); err != nil {
		return err
	}

	report := buildDoctorReport(expandHomePath(*dataDir), *port)

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			return err
		}
	} else {
		printDoctorReport(report)
	}

	if !report.OK {
		failCount := 0
		for _, c := range report.Checks {
			if c.Status == "fail" {
				failCount++
			}
		}
		return fmt.Errorf("doctor detected %d failing check(s)", failCount)
	}
	return nil
}

func buildDoctorReport(dataDir string, port int) doctorReport {
	checks := make([]doctorCheck, 0, 5)

	// 1. binary
	checks = append(checks, checkDoctorBinary())

	// 2. database
	dbCheck, publicOrigin := checkDoctorDatabase(dataDir)
	checks = append(checks, dbCheck)
	if publicOrigin == "" {
		publicOrigin = strings.TrimRight(strings.TrimSpace(os.Getenv("KEYWAY_PUBLIC_ORIGIN")), "/")
	}

	// 3. gateway_health
	checks = append(checks, checkDoctorGatewayHealth(port))

	// 4. daemon
	checks = append(checks, checkDoctorDaemon())

	// 5. network
	checks = append(checks, checkDoctorNetwork(port, publicOrigin))

	ok := true
	for _, c := range checks {
		if c.Status == "fail" {
			ok = false
			break
		}
	}

	return doctorReport{
		OK:           ok,
		Version:      version,
		Commit:       commit,
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		PublicOrigin: publicOrigin,
		Checks:       checks,
	}
}

func checkDoctorBinary() doctorCheck {
	exePath, err := resolveExecutablePath()
	if err != nil {
		return doctorCheck{
			Name:   "binary",
			Status: "warn",
			Detail: fmt.Sprintf("version=%s commit=%s platform=%s/%s (无法解析可执行文件路径: %v)", version, commit, runtime.GOOS, runtime.GOARCH, err),
		}
	}
	return doctorCheck{
		Name:   "binary",
		Status: "ok",
		Detail: fmt.Sprintf("version=%s commit=%s platform=%s/%s path=%s", version, commit, runtime.GOOS, runtime.GOARCH, exePath),
	}
}

func checkDoctorDatabase(dataDir string) (doctorCheck, string) {
	dbPath := filepath.Join(dataDir, storage.DBFileName)
	fi, err := os.Stat(dbPath)
	if err != nil {
		if os.IsNotExist(err) {
			return doctorCheck{
				Name:   "database",
				Status: "warn",
				Detail: fmt.Sprintf("%s 不存在：尚未初始化，启动 `keyway serve` 后访问 `/_/auth/setup` 或运行 `keyway init`", dbPath),
				Hint:   "启动 `keyway serve` 后打开 `/_/auth/setup`，或运行 `keyway init` 初始化管理员账号",
			}, ""
		}
		return doctorCheck{
			Name:   "database",
			Status: "fail",
			Detail: fmt.Sprintf("无法访问数据库 %s: %v", dbPath, err),
			Hint:   "检查 --data-dir 路径及目录读取权限",
		}, ""
	}
	if fi.IsDir() {
		return doctorCheck{
			Name:   "database",
			Status: "fail",
			Detail: fmt.Sprintf("%s 是目录而非 SQLite 数据库文件", dbPath),
			Hint:   "检查 --data-dir 参数是否正确",
		}, ""
	}

	perm := fi.Mode().Perm()
	permTooOpen := runtime.GOOS != "windows" && perm&0077 != 0

	st, err := storage.Open(dataDir)
	if err != nil {
		return doctorCheck{
			Name:   "database",
			Status: "fail",
			Detail: fmt.Sprintf("打开数据库 %s 失败: %v", dbPath, err),
			Hint:   "检查数据库文件完整性或从 .bak 备份恢复",
		}, ""
	}
	defer st.Close()

	owner, err := st.GetOwner()
	if err != nil {
		return doctorCheck{
			Name:   "database",
			Status: "fail",
			Detail: fmt.Sprintf("读取管理员信息失败: %v", err),
		}, ""
	}
	svcs, err := st.ListServices()
	if err != nil {
		return doctorCheck{
			Name:   "database",
			Status: "fail",
			Detail: fmt.Sprintf("读取服务列表失败: %v", err),
		}, ""
	}
	settings, err := st.GetSettings()
	if err != nil {
		return doctorCheck{
			Name:   "database",
			Status: "fail",
			Detail: fmt.Sprintf("读取系统设置失败: %v", err),
		}, ""
	}

	ownerStatus := "未初始化"
	if owner != nil {
		ownerStatus = fmt.Sprintf("已初始化(%s)", owner.Username)
	}
	pubOrigin := strings.TrimRight(strings.TrimSpace(settings.PublicOrigin), "/")
	pubDisplay := pubOrigin
	if pubDisplay == "" {
		pubDisplay = "未配置"
	}
	proxyDisplay := strings.TrimSpace(settings.TrustedProxy)
	if proxyDisplay == "" {
		proxyDisplay = "未配置"
	}

	detail := fmt.Sprintf("path=%s perm=%04o owner=%s services=%d public_origin=%s trusted_proxy=%s",
		dbPath, perm, ownerStatus, len(svcs), pubDisplay, proxyDisplay)

	status := "ok"
	var hints []string
	if permTooOpen {
		status = "warn"
		hints = append(hints, fmt.Sprintf("数据库权限 %04o 过于宽松，建议收紧为 0600 (chmod 600 %s)", perm, dbPath))
	}
	if owner == nil {
		status = "warn"
		hints = append(hints, "尚未初始化管理员，启动 `keyway serve` 后访问 `/_/auth/setup` 或运行 `keyway init`")
	}
	if settings.TrustedProxy != "" && domain.IsTrustedProxyTooBroad(settings.TrustedProxy) {
		status = "warn"
		hints = append(hints, fmt.Sprintf("trusted_proxy=%q 范围过大，建议收窄为具体反代网段（如 127.0.0.1/32）", settings.TrustedProxy))
	}

	return doctorCheck{
		Name:   "database",
		Status: status,
		Detail: detail,
		Hint:   strings.Join(hints, "；"),
	}, pubOrigin
}

func checkDoctorGatewayHealth(port int) doctorCheck {
	ok, ver, err := checkHealthz(port, 2*time.Second)
	if err == nil && ok {
		detail := fmt.Sprintf("http://127.0.0.1:%d/_/healthz 正常", port)
		if ver != "" {
			detail += fmt.Sprintf(" (version=%s)", ver)
		}
		return doctorCheck{
			Name:   "gateway_health",
			Status: "ok",
			Detail: detail,
		}
	}
	return doctorCheck{
		Name:   "gateway_health",
		Status: "warn",
		Detail: fmt.Sprintf("http://127.0.0.1:%d/_/healthz 未响应 (%v)", port, err),
		Hint:   "运行 `keyway serve` 前台启动，或运行 `keyway daemon install` 安装后台常驻服务",
	}
}

func checkDoctorDaemon() doctorCheck {
	switch runtime.GOOS {
	case "linux":
		unitPath, err := systemdUnitPath()
		if err != nil {
			return doctorCheck{
				Name:   "daemon",
				Status: "warn",
				Detail: fmt.Sprintf("无法确定 systemd unit 路径: %v", err),
			}
		}
		if _, err := os.Stat(unitPath); os.IsNotExist(err) {
			return doctorCheck{
				Name:   "daemon",
				Status: "warn",
				Detail: fmt.Sprintf("未安装 systemd --user 服务 (%s)", unitPath),
				Hint:   "运行 `keyway daemon install` 安装开机自启后台服务",
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "systemctl", "--user", "is-active", systemdUnitName).Output()
		state := strings.TrimSpace(string(out))
		if err == nil && state == "active" {
			return doctorCheck{
				Name:   "daemon",
				Status: "ok",
				Detail: fmt.Sprintf("systemd --user %s 运行中 (%s)", systemdUnitName, unitPath),
			}
		}
		if state == "" {
			state = "inactive"
		}
		return doctorCheck{
			Name:   "daemon",
			Status: "warn",
			Detail: fmt.Sprintf("systemd --user %s 已安装但状态为 %s (%s)", systemdUnitName, state, unitPath),
			Hint:   "运行 `keyway daemon restart` 启动服务，或运行 `keyway daemon logs` 排查原因",
		}

	case "darwin":
		plistPath, err := launchdPlistPath()
		if err != nil {
			return doctorCheck{
				Name:   "daemon",
				Status: "warn",
				Detail: fmt.Sprintf("无法确定 launchd plist 路径: %v", err),
			}
		}
		if _, err := os.Stat(plistPath); os.IsNotExist(err) {
			return doctorCheck{
				Name:   "daemon",
				Status: "warn",
				Detail: fmt.Sprintf("未安装 launchd 服务 (%s)", plistPath),
				Hint:   "运行 `keyway daemon install` 安装后台服务",
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := exec.CommandContext(ctx, "launchctl", "list", launchdLabel).Run(); err == nil {
			return doctorCheck{
				Name:   "daemon",
				Status: "ok",
				Detail: fmt.Sprintf("launchd %s 已加载 (%s)", launchdLabel, plistPath),
			}
		}
		return doctorCheck{
			Name:   "daemon",
			Status: "warn",
			Detail: fmt.Sprintf("launchd plist 已安装但未运行 (%s)", plistPath),
			Hint:   "运行 `keyway daemon restart` 启动服务",
		}

	default:
		return doctorCheck{
			Name:   "daemon",
			Status: "warn",
			Detail: fmt.Sprintf("当前系统 (%s) 暂不支持自动检测后台服务", runtime.GOOS),
		}
	}
}

func checkDoctorNetwork(port int, publicOrigin string) doctorCheck {
	origins := sysports.DetectLANOrigins(port)
	var lanURLs, meshURLs []string
	for _, o := range origins {
		if isMeshOrigin(o) {
			meshURLs = append(meshURLs, o)
		} else {
			lanURLs = append(lanURLs, o)
		}
	}

	var netParts []string
	if len(lanURLs) > 0 {
		netParts = append(netParts, "LAN: "+strings.Join(lanURLs, ", "))
	}
	if len(meshURLs) > 0 {
		netParts = append(netParts, "Mesh(100.64.0.0/10): "+strings.Join(meshURLs, ", "))
	}
	if len(netParts) == 0 {
		netParts = append(netParts, "未检测到局域网/组网地址")
	}
	prefix := strings.Join(netParts, " | ")

	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(publicOrigin)), "https://") {
		return doctorCheck{
			Name:   "network",
			Status: "ok",
			Detail: fmt.Sprintf("%s；已配置 HTTPS，支持 Passkey 与 iOS 系统推送 (%s)", prefix, publicOrigin),
		}
	}
	return doctorCheck{
		Name:   "network",
		Status: "warn",
		Detail: fmt.Sprintf("%s；当前仅 HTTP", prefix),
		Hint:   "当前仅 HTTP；如需在手机使用 FaceID Passkey 与系统推送，推荐配置 Tailscale Serve、节点小宝 HTTPS 或 Cloudflare Tunnel",
	}
}

func isMeshOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	if ip == nil {
		return false
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	// RFC 6598 Shared Address Space 100.64.0.0/10 (Tailscale / CGNAT / Mesh VPN)
	return ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
}

func printDoctorReport(r doctorReport) {
	fmt.Printf("Keyway Doctor (%s, %s/%s)\n", r.Version, r.OS, r.Arch)
	fmt.Println("────────────────────────────────────────────────────────")
	for _, c := range r.Checks {
		badge := "[OK]  "
		switch c.Status {
		case "warn":
			badge = "[WARN]"
		case "fail":
			badge = "[FAIL]"
		}
		fmt.Printf("  %s %-15s %s\n", badge, c.Name, c.Detail)
		if c.Hint != "" {
			fmt.Printf("         hint: %s\n", c.Hint)
		}
	}
}
