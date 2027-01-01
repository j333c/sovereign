// Package netutil provides shared network safety helpers including dial-time SSRF protection.
package netutil

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"time"
)

// ErrSSRFBlocked is returned when a dial attempt targets a disallowed network address.
var ErrSSRFBlocked = errors.New("destination address blocked by SSRF guard")

var (
	prefixCGNAT         = netip.MustParsePrefix("100.64.0.0/10")
	prefixAlibabaMeta   = netip.MustParsePrefix("100.100.100.200/32")
	prefixAWSIPv6Meta   = netip.MustParsePrefix("fd00:ec2::254/128")
	prefixBroadcastIPv4 = netip.MustParsePrefix("255.255.255.255/32")
	prefixThisNetwork   = netip.MustParsePrefix("0.0.0.0/8")
)

// IsBlockedAddr reports whether addr is disallowed under the given RFC1918 policy.
// When allowRFC1918 is false, private RFC1918/ULA and CGNAT ranges are also blocked.
// Loopback, link-local (including 169.254.169.254), multicast, unspecified, broadcast,
// and known cloud metadata addresses are always blocked.
func IsBlockedAddr(addr netip.Addr, allowRFC1918 bool) bool {
	if !addr.IsValid() {
		return true
	}
	// Normalize IPv4-mapped IPv6 addresses (e.g. ::ffff:127.0.0.1, ::ffff:169.254.169.254).
	addr = addr.Unmap()

	if addr.IsUnspecified() ||
		addr.IsLoopback() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() ||
		addr.IsMulticast() ||
		prefixThisNetwork.Contains(addr) ||
		prefixAlibabaMeta.Contains(addr) ||
		prefixAWSIPv6Meta.Contains(addr) ||
		prefixBroadcastIPv4.Contains(addr) {
		return true
	}

	if !allowRFC1918 {
		if addr.IsPrivate() || prefixCGNAT.Contains(addr) {
			return true
		}
	}
	return false
}

// SafeDialContext returns a net.Transport DialContext function that resolves the target host,
// validates every resolved IP against IsBlockedAddr before dialing, and connects directly to
// the validated literal IP address to prevent DNS rebinding.
// Because Go's http.Client uses the same Transport for HTTP redirects, redirected destinations
// are validated at dial time before any HTTP bytes are sent.
func safeDialContextWithDeps(
	allowRFC1918 bool,
	lookupFn func(ctx context.Context, network, host string) ([]netip.Addr, error),
	dialFn func(ctx context.Context, network, addr string) (net.Conn, error),
) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid target address: %w", err)
		}

		// Direct literal IP check without DNS lookup.
		if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
			if IsBlockedAddr(ip, allowRFC1918) {
				return nil, fmt.Errorf("%w: %s", ErrSSRFBlocked, ip.String())
			}
			return dialFn(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		}

		// Resolve hostname and validate every returned IP (prevents round-robin / dual-stack bypass).
		addrs, err := lookupFn(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		if len(addrs) == 0 {
			return nil, fmt.Errorf("target host resolved to no addresses: %s", host)
		}
		for _, ip := range addrs {
			if IsBlockedAddr(ip, allowRFC1918) {
				return nil, fmt.Errorf("%w: %s", ErrSSRFBlocked, ip.String())
			}
		}

		// Dial each validated literal IP in order until one succeeds (eliminates DNS rebinding
		// while preserving multi-address / dual-stack fallback).
		var lastErr error
		for _, ip := range addrs {
			targetIP := ip.Unmap().String()
			conn, dialErr := dialFn(ctx, network, net.JoinHostPort(targetIP, port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
}

func SafeDialContext(allowRFC1918 bool) func(ctx context.Context, network, addr string) (net.Conn, error) {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return safeDialContextWithDeps(allowRFC1918, net.DefaultResolver.LookupNetIP, dialer.DialContext)
}

// NewSafeHTTPClient constructs an *http.Client protected by SafeDialContext.
func NewSafeHTTPClient(timeout time.Duration, allowRFC1918 bool) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = SafeDialContext(allowRFC1918)
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}
