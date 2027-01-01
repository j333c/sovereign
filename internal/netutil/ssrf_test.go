package netutil

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

func TestIsBlockedAddr_StrictExternal(t *testing.T) {
	blocked := []string{
		"127.0.0.1",
		"127.0.1.1",
		"::1",
		"::ffff:127.0.0.1",
		"169.254.169.254",
		"::ffff:169.254.169.254",
		"fe80::1",
		"192.168.1.50",
		"10.0.0.1",
		"172.16.0.1",
		"fc00::1",
		"100.64.0.1",
		"100.100.100.200",
		"fd00:ec2::254",
		"224.0.0.1",
		"ff02::1",
		"0.0.0.0",
		"::",
		"255.255.255.255",
	}
	for _, s := range blocked {
		ip := netip.MustParseAddr(s)
		if !IsBlockedAddr(ip, false) {
			t.Errorf("expected %s to be blocked with allowRFC1918=false", s)
		}
	}

	allowed := []string{
		"1.1.1.1",
		"8.8.8.8",
		"93.184.216.34",
		"2606:2800:220:1:248:1893:25c8:1946",
	}
	for _, s := range allowed {
		ip := netip.MustParseAddr(s)
		if IsBlockedAddr(ip, false) {
			t.Errorf("expected %s to be allowed with allowRFC1918=false", s)
		}
	}
}

func TestIsBlockedAddr_AllowRFC1918(t *testing.T) {
	blocked := []string{
		"127.0.0.1",
		"::1",
		"::ffff:127.0.0.1",
		"169.254.169.254",
		"::ffff:169.254.169.254",
		"fe80::1",
		"100.100.100.200",
		"fd00:ec2::254",
		"224.0.0.1",
		"0.0.0.0",
		"255.255.255.255",
	}
	for _, s := range blocked {
		ip := netip.MustParseAddr(s)
		if !IsBlockedAddr(ip, true) {
			t.Errorf("expected %s to be blocked with allowRFC1918=true", s)
		}
	}

	allowed := []string{
		"192.168.1.50",
		"10.0.0.12",
		"172.16.5.4",
		"93.184.216.34",
	}
	for _, s := range allowed {
		ip := netip.MustParseAddr(s)
		if IsBlockedAddr(ip, true) {
			t.Errorf("expected %s to be allowed with allowRFC1918=true", s)
		}
	}
}

func TestSafeDialContext_BlocksDisallowedLiterals(t *testing.T) {
	strictDial := SafeDialContext(false)
	for _, addr := range []string{"127.0.0.1:80", "169.254.169.254:80", "192.168.1.50:8123"} {
		conn, err := strictDial(context.Background(), "tcp", addr)
		if conn != nil {
			_ = conn.Close()
		}
		if !errors.Is(err, ErrSSRFBlocked) {
			t.Errorf("strict dial to %s expected ErrSSRFBlocked, got %v", addr, err)
		}
	}

	lanDial := SafeDialContext(true)
	for _, addr := range []string{"127.0.0.1:80", "169.254.169.254:80"} {
		conn, err := lanDial(context.Background(), "tcp", addr)
		if conn != nil {
			_ = conn.Close()
		}
		if !errors.Is(err, ErrSSRFBlocked) {
			t.Errorf("LAN dial to %s expected ErrSSRFBlocked, got %v", addr, err)
		}
	}
}
