package sysports

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

var (
	ssProcRe = regexp.MustCompile(`"([^"]+)",pid=(\d+)`)
)

// DiscoverListening returns currently listening local TCP ports on the host,
// excluding excludePort (the gateway's own listen port) and marking ports
// already registered in existing services.
func DiscoverListening(ctx context.Context, excludePort int, existing []domain.Service) []domain.ListeningPort {
	tctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	var raw []domain.ListeningPort
	switch runtime.GOOS {
	case "linux":
		raw = scanLinuxSS(tctx)
		if len(raw) == 0 {
			raw = scanProcNetTCP()
		}
	case "darwin":
		raw = scanDarwinLsof(tctx)
	default:
		raw = scanProcNetTCP()
	}

	regByPort := make(map[int]string, len(existing))
	for _, s := range existing {
		if s.Host == "" || s.Host == "127.0.0.1" || s.Host == "localhost" || s.Host == "::1" {
			regByPort[s.Port] = s.Name
		}
	}

	// Deduplicate by port (preferring entries with a discovered process name).
	byPort := make(map[int]domain.ListeningPort, len(raw))
	for _, p := range raw {
		if p.Port <= 0 || p.Port > 65535 || p.Port == excludePort {
			continue
		}
		// Skip common OS/infrastructure daemons that are rarely proxied over HTTP.
		if p.Port == 22 || p.Port == 53 || p.Port == 631 || p.Port == 5353 {
			continue
		}
		if cur, ok := byPort[p.Port]; ok {
			if cur.Process == "" && p.Process != "" {
				byPort[p.Port] = p
			}
			continue
		}
		byPort[p.Port] = p
	}

	out := make([]domain.ListeningPort, 0, len(byPort))
	for _, p := range byPort {
		p.Host = recommendedHost(p.Bind)
		p.SuggestedName = suggestName(p.Process, p.Port)
		if svcName, ok := regByPort[p.Port]; ok {
			p.Registered = true
			p.ServiceName = svcName
		}
		out = append(out, p)
	}

	// Sort unregistered dev/app ports first, then by port ascending.
	sort.Slice(out, func(i, j int) bool {
		if out[i].Registered != out[j].Registered {
			return !out[i].Registered
		}
		return out[i].Port < out[j].Port
	})
	return out
}

// DetectLANOrigins returns candidate direct HTTP origins (e.g. http://10.0.0.15:1314)
// derived from the host's non-loopback private IPv4 interfaces.
func DetectLANOrigins(listenPort int) []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	seen := make(map[string]bool)
	var ips []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		// Skip docker bridges & container veths to avoid confusing container-internal IPs.
		name := strings.ToLower(iface.Name)
		if strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "br-") ||
			strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "virbr") ||
			strings.HasPrefix(name, "bridge") || strings.HasPrefix(name, "utun") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || !domain.IsPrivateIP(ip4) || ip4.IsLoopback() {
				continue
			}
			s := ip4.String()
			if !seen[s] {
				seen[s] = true
				ips = append(ips, s)
			}
		}
	}
	sort.Strings(ips)
	out := make([]string, 0, len(ips))
	for _, ip := range ips {
		out = append(out, fmt.Sprintf("http://%s:%d", ip, listenPort))
	}
	return out
}

func scanLinuxSS(ctx context.Context) []domain.ListeningPort {
	cmd := exec.CommandContext(ctx, "ss", "-tlnpH")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var res []domain.ListeningPort
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 {
			continue
		}
		// ss -tlnpH columns: State Recv-Q Send-Q LocalAddress:Port PeerAddress:Port [Process]
		bind, port, ok := splitListenAddr(fields[3])
		if !ok {
			continue
		}
		lp := domain.ListeningPort{Port: port, Bind: bind}
		if len(fields) >= 6 {
			rest := strings.Join(fields[5:], " ")
			if m := ssProcRe.FindStringSubmatch(rest); len(m) == 3 {
				lp.Process = m[1]
				lp.PID, _ = strconv.Atoi(m[2])
			}
		}
		res = append(res, lp)
	}
	return res
}

func scanProcNetTCP() []domain.ListeningPort {
	var res []domain.ListeningPort
	for _, path := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		first := true
		for sc.Scan() {
			if first {
				first = false
				continue
			}
			fields := strings.Fields(sc.Text())
			if len(fields) < 4 || fields[3] != "0A" { // 0A = TCP_LISTEN
				continue
			}
			parts := strings.Split(fields[1], ":")
			if len(parts) != 2 {
				continue
			}
			p64, err := strconv.ParseInt(parts[1], 16, 32)
			if err != nil || p64 <= 0 || p64 > 65535 {
				continue
			}
			bind := "127.0.0.1"
			if parts[0] == "00000000" || parts[0] == "00000000000000000000000000000000" {
				bind = "0.0.0.0"
			}
			res = append(res, domain.ListeningPort{Port: int(p64), Bind: bind})
		}
		_ = f.Close()
	}
	return res
}

func scanDarwinLsof(ctx context.Context) []domain.ListeningPort {
	cmd := exec.CommandContext(ctx, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var res []domain.ListeningPort
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	first := true
	for sc.Scan() {
		if first {
			first = false
			continue
		}
		fields := strings.Fields(sc.Text())
		if len(fields) < 9 {
			continue
		}
		proc := unescapeLsofName(fields[0])
		pid, _ := strconv.Atoi(fields[1])
		// Find address token right before "(LISTEN)".
		addrTok := fields[len(fields)-2]
		if fields[len(fields)-1] != "(LISTEN)" {
			addrTok = fields[len(fields)-1]
		}
		bind, port, ok := splitListenAddr(addrTok)
		if !ok {
			continue
		}
		res = append(res, domain.ListeningPort{
			Port:    port,
			Bind:    bind,
			Process: proc,
			PID:     pid,
		})
	}
	return res
}

func unescapeLsofName(s string) string {
	if !strings.Contains(s, `\x`) {
		return s
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && s[i+1] == 'x' {
			if v, err := strconv.ParseUint(s[i+2:i+4], 16, 8); err == nil {
				out = append(out, byte(v))
				i += 3
				continue
			}
		}
		out = append(out, s[i])
	}
	return string(out)
}

func splitListenAddr(raw string) (string, int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0, false
	}
	// Strip Linux interface suffix like 127.0.0.1%lo:8080.
	idx := strings.LastIndexByte(s, ':')
	if idx < 0 {
		return "", 0, false
	}
	host := strings.Trim(s[:idx], "[]")
	if pct := strings.IndexByte(host, '%'); pct >= 0 {
		host = host[:pct]
	}
	port, err := strconv.Atoi(s[idx+1:])
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, false
	}
	if host == "*" || host == "" {
		host = "0.0.0.0"
	}
	return host, port, true
}

func recommendedHost(bind string) string {
	b := strings.TrimSpace(bind)
	if b == "" || b == "0.0.0.0" || b == "::" || b == "*" || b == "127.0.0.1" || b == "::1" {
		return "127.0.0.1"
	}
	if ip := net.ParseIP(b); ip != nil && domain.IsPrivateIP(ip) {
		return ip.String()
	}
	return "127.0.0.1"
}

func suggestName(proc string, port int) string {
	p := strings.ToLower(strings.TrimSpace(proc))
	known := map[int]string{
		3000:  "Web App (3000)",
		3001:  "Web App (3001)",
		5173:  "Vite Dev",
		5174:  "Vite Dev (5174)",
		8000:  "HTTP Service (8000)",
		8080:  "Web Service (8080)",
		8888:  "Jupyter Lab",
		9000:  "Admin Service (9000)",
		9090:  "Prometheus",
		11434: "Ollama",
	}
	if label, ok := known[port]; ok && (p == "" || p == "docker-proxy" || p == "node" || p == "python3" || p == "python") {
		return label
	}
	if proc != "" {
		clean := strings.TrimSpace(proc)
		if len(clean) > 24 {
			clean = clean[:24]
		}
		return fmt.Sprintf("%s (%d)", clean, port)
	}
	return fmt.Sprintf("Port %d", port)
}
