package proxy

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Universal VPN/proxy detection. Nothing here knows any client's name or
// port: candidates come from the environment, the Windows system proxy
// (WinINET), WinHTTP, and every loopback TCP listener on the machine, and
// a candidate is accepted only after a real protocol probe (SOCKS5 or
// HTTP CONNECT to muse.ai:443) succeeds through it. Any VPN client —
// Windscribe, Proton, v2rayN, Clash, sing-box, a corporate proxy, or
// anything else that exposes a local proxy — is therefore detected the
// same way. TUN-mode VPNs that expose no local proxy are reported by
// DetectTUNAdapters.

const probeTarget = "muse.ai:443"

var (
	detectMu     sync.Mutex
	detectCache  []DetectedProxy
	detectCached time.Time
)

// parseProxyValue parses a proxy setting in any shape Windows or clients
// produce: a URL (socks5://host:port), a WinINET value (socks=host:port,
// http=host:port, or a ;-separated per-protocol list), or a bare
// host:port (assumed HTTP, matching WinINET semantics). Returns ok=false
// for anything unparseable or non-loopback.
func parseProxyValue(value, source string) (DetectedProxy, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return DetectedProxy{}, false
	}
	// Per-protocol WinINET list: prefer socks, then https, then http.
	if strings.Contains(value, ";") {
		parts := map[string]string{}
		for _, p := range strings.Split(value, ";") {
			if k, v, ok := strings.Cut(strings.TrimSpace(p), "="); ok {
				parts[strings.ToLower(k)] = v
			}
		}
		for _, scheme := range []string{"socks", "https", "http"} {
			if v, ok := parts[scheme]; ok {
				s := scheme
				if s == "socks" {
					s = "socks5"
				}
				return parseHostPort(v, s, source)
			}
		}
		return DetectedProxy{}, false
	}
	if strings.Contains(value, "://") {
		u, err := url.Parse(value)
		if err != nil || u.Host == "" {
			return DetectedProxy{}, false
		}
		scheme := strings.ToLower(u.Scheme)
		if scheme == "socks5h" || scheme == "socks" {
			scheme = "socks5"
		}
		if scheme != "socks5" && scheme != "http" && scheme != "https" {
			return DetectedProxy{}, false
		}
		return parseHostPort(u.Host, scheme, source)
	}
	if k, v, ok := strings.Cut(value, "="); ok {
		scheme := strings.ToLower(strings.TrimSpace(k))
		if scheme == "socks" {
			scheme = "socks5"
		}
		if scheme != "socks5" && scheme != "http" && scheme != "https" {
			return DetectedProxy{}, false
		}
		return parseHostPort(strings.TrimSpace(v), scheme, source)
	}
	return parseHostPort(value, "http", source)
}

func parseHostPort(hostPort, scheme, source string) (DetectedProxy, bool) {
	host, portStr, err := net.SplitHostPort(strings.TrimSpace(hostPort))
	if err != nil {
		return DetectedProxy{}, false
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		return DetectedProxy{}, false
	}
	ip := net.ParseIP(host)
	if host == "localhost" {
		host = "127.0.0.1"
		ip = net.ParseIP(host)
	}
	if ip == nil || !ip.IsLoopback() {
		return DetectedProxy{}, false
	}
	return DetectedProxy{Host: host, Port: port, Scheme: scheme, Source: source,
		Label: fmt.Sprintf("%s proxy via %s", strings.ToUpper(scheme), source)}, true
}

func envCandidates() []DetectedProxy {
	var out []DetectedProxy
	for _, name := range []string{"ALL_PROXY", "all_proxy", "HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"} {
		if p, ok := parseProxyValue(os.Getenv(name), "environment "+name); ok {
			out = append(out, p)
		}
	}
	return out
}

// probeSOCKS5 performs a SOCKS5 greeting + CONNECT to the probe target.
func probeSOCKS5(host string, port int, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), timeout)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout + 2*time.Second))
	if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return false
	}
	buf := make([]byte, 2)
	if _, err := readFull(conn, buf); err != nil || buf[0] != 0x05 || buf[1] != 0x00 {
		return false
	}
	hostPart, _, _ := net.SplitHostPort(probeTarget)
	req := []byte{0x05, 0x01, 0x00, 0x03, byte(len(hostPart))}
	req = append(req, hostPart...)
	req = append(req, 0x01, 0xbb) // 443
	if _, err := conn.Write(req); err != nil {
		return false
	}
	head := make([]byte, 4)
	if _, err := readFull(conn, head); err != nil {
		return false
	}
	return head[0] == 0x05 && head[1] == 0x00
}

// probeHTTPConnect performs an HTTP CONNECT to the probe target.
func probeHTTPConnect(host string, port int, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), timeout)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout + 2*time.Second))
	fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\nProxy-Connection: close\r\n\r\n", probeTarget, probeTarget)
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return false
	}
	return strings.Contains(line, " 200")
}

func readFull(conn net.Conn, buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		m, err := conn.Read(buf[n:])
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// probeCandidate verifies a candidate actually proxies traffic, trying its
// declared scheme first and the other protocol second (mixed-port clients
// answer both). The returned proxy carries the scheme that worked.
func probeCandidate(p DetectedProxy, timeout time.Duration) (DetectedProxy, bool) {
	try := func(scheme string) bool {
		if scheme == "socks5" {
			return probeSOCKS5(p.Host, p.Port, timeout)
		}
		return probeHTTPConnect(p.Host, p.Port, timeout)
	}
	if p.Scheme != "" && try(p.Scheme) {
		return p, true
	}
	for _, scheme := range []string{"socks5", "http"} {
		if scheme != p.Scheme && try(scheme) {
			p.Scheme = scheme
			if p.Source == "listener" && p.Process != "" {
				p.Label = fmt.Sprintf("%s (%s)", p.Process, strings.ToUpper(scheme))
			}
			return p, true
		}
	}
	return p, false
}

// carriesTLS confirms that p really forwards traffic by completing an HTTPS
// request, certificate check included. Some apps run a local web server
// (media players, for casting) that answers CONNECT with 200 and then goes
// silent; the protocol probe alone mistakes those for a proxy.
func carriesTLS(p DetectedProxy, target string, roots *x509.CertPool) bool {
	transport, err := HTTPTransportForProxy(p.URL())
	if err != nil {
		return false
	}
	defer transport.CloseIdleConnections()
	transport.TLSClientConfig = &tls.Config{RootCAs: roots}
	client := &http.Client{
		Timeout:   8 * time.Second,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Head(target)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return true
}

// DetectLocalProxies finds every working local proxy, from any client, in
// source-priority order: environment, Windows system proxy, WinHTTP, then
// all loopback listeners. Only candidates that pass a real protocol probe
// to muse.ai:443 are returned. Cached for 30s.
func DetectLocalProxies(timeout time.Duration) []DetectedProxy {
	if timeout <= 0 {
		timeout = 250 * time.Millisecond
	}
	detectMu.Lock()
	if detectCache != nil && time.Since(detectCached) < 30*time.Second {
		cached := detectCache
		detectMu.Unlock()
		return cached
	}
	detectMu.Unlock()

	var candidates []DetectedProxy
	candidates = append(candidates, envCandidates()...)
	candidates = append(candidates, platformCandidates()...)

	// Dedupe by port, keeping the highest-priority source.
	seen := map[int]bool{}
	var uniq []DetectedProxy
	for _, c := range candidates {
		if seen[c.Port] {
			continue
		}
		seen[c.Port] = true
		uniq = append(uniq, c)
	}

	type result struct {
		idx int
		p   DetectedProxy
		ok  bool
	}
	results := make(chan result, len(uniq))
	for i, c := range uniq {
		go func(idx int, c DetectedProxy) {
			p, ok := probeCandidate(c, timeout)
			ok = ok && carriesTLS(p, "https://"+probeTarget, nil)
			results <- result{idx, p, ok}
		}(i, c)
	}
	foundByIdx := map[int]DetectedProxy{}
	for range uniq {
		r := <-results
		if r.ok {
			foundByIdx[r.idx] = r.p
		}
	}
	var found []DetectedProxy
	for i := range uniq {
		if p, ok := foundByIdx[i]; ok {
			found = append(found, p)
		}
	}
	detectMu.Lock()
	detectCache = found
	detectCached = time.Now()
	detectMu.Unlock()
	return found
}

// TUNAdapter is a tunnel-mode VPN interface (no local proxy involved).
type TUNAdapter struct {
	Name string
	MTU  int
}
