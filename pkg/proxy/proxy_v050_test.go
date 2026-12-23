//go:build windows

package proxy

import (
	"net"
	"strings"
	"testing"
)

func TestV050NonLoopbackRangesCoverV4AndV6(t *testing.T) {
	if !rangesCoverNonLoopback(NonLoopbackRanges) {
		t.Fatalf("NonLoopbackRanges does not cover v4+v6: %s", NonLoopbackRanges)
	}
	if strings.Contains(NonLoopbackRanges, "127.0.0.0") {
		t.Fatal("ranges must not block loopback 127.0.0.0/8")
	}
	if strings.Contains(NonLoopbackRanges, "::1-") || strings.Contains(NonLoopbackRanges, ",::1,") {
		t.Fatal("ranges must exclude ::1")
	}
}

func TestV050RangesCoverRejectsV4Only(t *testing.T) {
	if rangesCoverNonLoopback("0.0.0.0-126.255.255.255,128.0.0.0-255.255.255.255") {
		t.Fatal("v4-only ranges must not pass the v4+v6 check")
	}
}

func TestV050ProxyBypassListLoopbackOnly(t *testing.T) {
	got := ProxyBypassList("socks5://127.0.0.1:10808")
	if got != "localhost;127.*;::1" {
		t.Fatalf("bypass = %q", got)
	}
	for _, lan := range []string{"10.*", "192.168.*", "172.16.*", "<local>"} {
		if strings.Contains(got, lan) {
			t.Fatalf("bypass must not contain LAN entry %q: %q", lan, got)
		}
	}
}

func TestV050ClassifyRemote(t *testing.T) {
	cases := []struct {
		ip   string
		port int
		want string
	}{
		{"127.0.0.1", 10808, "proxied"},
		{"127.0.0.1", 8080, "loopback"},
		{"::1", 10808, "proxied"},
		{"8.8.8.8", 443, "bypass"},
		{"2001:db8::1", 443, "bypass"},
	}
	for _, c := range cases {
		if got := classifyRemote(net.ParseIP(c.ip), c.port, 10808); got != c.want {
			t.Errorf("classifyRemote(%s,%d) = %q, want %q", c.ip, c.port, got, c.want)
		}
	}
}

func TestV050RuleNameAndGeneration(t *testing.T) {
	name := forceRuleName(forceRulePrefix, `C:\anti\muse-cleaner\work\unpacked\sandbox\x64\sandbox.exe`, 3)
	if !strings.HasPrefix(name, forceRulePrefix+"sandbox-") || !strings.HasSuffix(name, "-g3") {
		t.Fatalf("rule name = %q", name)
	}
	if got := parseGeneration(name); got != 3 {
		t.Fatalf("parseGeneration = %d, want 3", got)
	}
	if got := parseGeneration("MuseCleaner-ForceProxy-Muse.Root"); got != 0 {
		t.Fatalf("legacy generation = %d, want 0", got)
	}
	other := forceRuleName(forceRulePrefix, `C:\other\sandbox.exe`, 3)
	if other == name {
		t.Fatal("rule names must differ per path (hash)")
	}
}

func TestV050PortFromDWORD(t *testing.T) {
	// Port 10808 = 0x2A38; stored network-order in low 16 bits: bytes 2A 38
	// -> DWORD low word 0x382A.
	if got := portFromDWORD(0x382A); got != 10808 {
		t.Fatalf("portFromDWORD = %d, want 10808", got)
	}
	if got := portFromDWORD(0xBB01); got != 443 {
		t.Fatalf("portFromDWORD = %d, want 443", got)
	}
}

// A2: a SOCKS proxy must be written to WinINET ProxyServer with the socks=
// prefix; a bare host:port is read as an HTTP proxy.
func TestWinINETProxyServerFormat(t *testing.T) {
	cases := []struct {
		proxyURL string
		want     string
		wantErr  bool
	}{
		{"socks5://127.0.0.1:10808", "socks=127.0.0.1:10808", false},
		{"socks5h://127.0.0.1:10808", "socks=127.0.0.1:10808", false},
		{"SOCKS5://127.0.0.1:10808", "socks=127.0.0.1:10808", false},
		{"http://127.0.0.1:7890", "127.0.0.1:7890", false},
		{"https://127.0.0.1:7890", "127.0.0.1:7890", false},
		{"", "", true},
		{"ftp://127.0.0.1:21", "", true},
		{"127.0.0.1:10808", "", true},
	}
	for _, c := range cases {
		got, err := winINETProxyServer(c.proxyURL)
		if c.wantErr {
			if err == nil {
				t.Errorf("winINETProxyServer(%q) = %q, want error", c.proxyURL, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("winINETProxyServer(%q) error = %v, want nil", c.proxyURL, err)
		}
		if got != c.want {
			t.Errorf("winINETProxyServer(%q) = %q, want %q", c.proxyURL, got, c.want)
		}
	}
}
