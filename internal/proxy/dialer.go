package proxy

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

// SafeDialer dials backend addresses only after verifying every resolved IP is
// loopback/private and not looping back into this gateway instance's listen port.
type SafeDialer struct {
	ListenPort int
	Timeout    time.Duration
}

// NewSafeDialer creates a SafeDialer bound to listenPort (0 disables self-loop port check).
func NewSafeDialer(listenPort int) *SafeDialer {
	return &SafeDialer{
		ListenPort: listenPort,
		Timeout:    10 * time.Second,
	}
}

// AssertNotSelfTarget rejects a host:port that resolves to a local interface on ListenPort.
func (d *SafeDialer) AssertNotSelfTarget(host string, port int) error {
	if d == nil || d.ListenPort == 0 || port != d.ListenPort {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, err := domain.ResolveAllowedIPs(ctx, host)
	if err != nil {
		return nil // Host allowlist check reports ErrDisallowedHost separately.
	}
	if containsLocalInterfaceIP(ips) {
		return fmt.Errorf("%w: %s:%d", domain.ErrSelfLoop, host, port)
	}
	return nil
}

// DialContext re-validates the address at connection time (preventing DNS rebinding)
// and dials the exact validated IP directly.
func (d *SafeDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, portStr, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := domain.ResolveAllowedIPs(ctx, host)
	if err != nil {
		return nil, err
	}
	if d != nil && d.ListenPort != 0 {
		if p, perr := strconv.Atoi(portStr); perr == nil && p == d.ListenPort {
			if containsLocalInterfaceIP(ips) {
				return nil, fmt.Errorf("%w: %s", domain.ErrSelfLoop, address)
			}
		}
	}

	timeout := 10 * time.Second
	if d != nil && d.Timeout > 0 {
		timeout = d.Timeout
	}
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	var lastErr error
	for _, ip := range ips {
		conn, derr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), portStr))
		if derr == nil {
			return conn, nil
		}
		lastErr = derr
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("%w: %s", domain.ErrDisallowedHost, host)
	}
	return nil, lastErr
}

func containsLocalInterfaceIP(ips []net.IP) bool {
	local := localInterfaceIPs()
	for _, ip := range ips {
		if ip4 := ip.To4(); ip4 != nil {
			ip = ip4
		}
		for _, lip := range local {
			if lip.Equal(ip) {
				return true
			}
		}
	}
	return false
}

func localInterfaceIPs() []net.IP {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	out := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		var ip net.IP
		switch v := a.(type) {
		case *net.IPNet:
			ip = v.IP
		case *net.IPAddr:
			ip = v.IP
		}
		if ip == nil {
			continue
		}
		if ip4 := ip.To4(); ip4 != nil {
			ip = ip4
		}
		out = append(out, ip)
	}
	return out
}
