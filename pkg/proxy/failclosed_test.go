package proxy

import "testing"

// A1: the tool's own network path must be fail-closed. An empty, malformed,
// hostless or unsupported-scheme proxy URL is an error, never a direct
// transport that would leak the real IP.
func TestHTTPTransportForProxyFailClosed(t *testing.T) {
	for _, bad := range []string{
		"",
		"   ",
		"://missing-scheme",
		"socks5://",
		"http://",
		"ftp://127.0.0.1:21",
		"127.0.0.1:10808",
	} {
		transport, err := HTTPTransportForProxy(bad)
		if err == nil {
			t.Errorf("HTTPTransportForProxy(%q) = transport %v, want error", bad, transport)
		}
		if transport != nil {
			t.Errorf("HTTPTransportForProxy(%q) returned a transport alongside the error", bad)
		}
	}
	for _, good := range []string{
		"socks5://127.0.0.1:10808",
		"socks5h://127.0.0.1:10808",
		"http://127.0.0.1:7890",
		"https://127.0.0.1:7890",
	} {
		transport, err := HTTPTransportForProxy(good)
		if err != nil {
			t.Errorf("HTTPTransportForProxy(%q) error = %v, want nil", good, err)
		}
		if transport == nil {
			t.Errorf("HTTPTransportForProxy(%q) = nil transport, want non-nil", good)
		}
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
