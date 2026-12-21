package proxy

import (
	"bufio"
	"net"
	"strings"
	"testing"
	"time"
)

// Universal detection: every shape a VPN/proxy client or Windows produces
// must parse, with no client name or port assumed.
func TestParseProxyValueUniversal(t *testing.T) {
	cases := []struct {
		in, scheme string
		port       int
		ok         bool
	}{
		{"socks5://127.0.0.1:10808", "socks5", 10808, true},
		{"socks5h://127.0.0.1:2080", "socks5", 2080, true},
		{"http://127.0.0.1:7890", "http", 7890, true},
		{"http://localhost:3128", "http", 3128, true},
		{"socks=127.0.0.1:1080", "socks5", 1080, true},
		{"127.0.0.1:8080", "http", 8080, true},
		{"http=127.0.0.1:7890;https=127.0.0.1:7890;socks=127.0.0.1:7891", "socks5", 7891, true},
		{"https=127.0.0.1:8443;http=127.0.0.1:8080", "https", 8443, true},
		{"socks5://192.168.1.5:1080", "", 0, false}, // non-loopback refused
		{"", "", 0, false},
		{"garbage", "", 0, false},
		{"ftp://127.0.0.1:21", "", 0, false},
	}
	for _, c := range cases {
		p, ok := parseProxyValue(c.in, "test")
		if ok != c.ok {
			t.Fatalf("parseProxyValue(%q) ok=%v want %v", c.in, ok, c.ok)
		}
		if ok && (p.Scheme != c.scheme || p.Port != c.port) {
			t.Fatalf("parseProxyValue(%q) = %s:%d want %s:%d", c.in, p.Scheme, p.Port, c.scheme, c.port)
		}
	}
}

func fakeSOCKS(t *testing.T) (int, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 64)
				if _, err := c.Read(buf); err != nil {
					return
				}
				c.Write([]byte{0x05, 0x00})
				n, err := c.Read(buf)
				if err != nil || n < 4 {
					return
				}
				c.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, func() { ln.Close() }
}

func fakeHTTPConnect(t *testing.T) (int, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				line, _ := bufio.NewReader(c).ReadString('\n')
				if strings.HasPrefix(line, "CONNECT ") {
					c.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
				}
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, func() { ln.Close() }
}

// A listener on an arbitrary port is accepted only when the protocol
// probe works, and the working scheme is discovered, not assumed.
func TestProbeCandidateDiscoversScheme(t *testing.T) {
	sp, closeS := fakeSOCKS(t)
	defer closeS()
	p, ok := probeCandidate(DetectedProxy{Host: "127.0.0.1", Port: sp, Source: "listener"}, time.Second)
	if !ok || p.Scheme != "socks5" {
		t.Fatalf("socks probe = %+v ok=%v", p, ok)
	}
	hp, closeH := fakeHTTPConnect(t)
	defer closeH()
	p, ok = probeCandidate(DetectedProxy{Host: "127.0.0.1", Port: hp, Source: "listener"}, time.Second)
	if !ok || p.Scheme != "http" {
		t.Fatalf("http probe = %+v ok=%v", p, ok)
	}
	// A plain listener that speaks neither protocol is rejected.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	if _, ok := probeCandidate(DetectedProxy{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port}, 300*time.Millisecond); ok {
		t.Fatal("non-proxy listener must be rejected")
	}
}
