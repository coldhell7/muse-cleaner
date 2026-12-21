package proxy

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DialSOCKS5 connects to targetAddr (host:port) through a SOCKS5 proxy using
// remote DNS (ATYP=0x03), so name resolution happens on the proxy side and
// never leaks to the local resolver. Shared by doctor and envsync.
func DialSOCKS5(ctx context.Context, proxyAddr, targetAddr string) (net.Conn, error) {
	host, portStr, err := net.SplitHostPort(targetAddr)
	if err != nil {
		return nil, err
	}
	portNum, err := strconv.Atoi(portStr)
	if err != nil || portNum < 1 || portNum > 65535 {
		return nil, fmt.Errorf("invalid port: %s", portStr)
	}
	if len(host) > 255 {
		return nil, fmt.Errorf("hostname too long: %s", host)
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (net.Conn, error) {
		_ = conn.Close()
		return nil, err
	}
	if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return fail(err)
	}
	resp := make([]byte, 2)
	if _, err := io.ReadFull(conn, resp); err != nil {
		return fail(err)
	}
	if resp[0] != 0x05 || resp[1] != 0x00 {
		return fail(fmt.Errorf("socks5 auth rejected: %v", resp))
	}
	req := make([]byte, 0, 7+len(host))
	req = append(req, 0x05, 0x01, 0x00, 0x03, byte(len(host)))
	req = append(req, host...)
	var portBytes [2]byte
	binary.BigEndian.PutUint16(portBytes[:], uint16(portNum))
	req = append(req, portBytes[:]...)
	if _, err := conn.Write(req); err != nil {
		return fail(err)
	}
	hdr := make([]byte, 4)
	if _, err := io.ReadFull(conn, hdr); err != nil {
		return fail(err)
	}
	if hdr[1] != 0x00 {
		return fail(fmt.Errorf("socks5 connect failed with code 0x%02x", hdr[1]))
	}
	switch hdr[3] {
	case 0x01:
		_, err = io.ReadFull(conn, make([]byte, 4+2))
	case 0x03:
		lenBuf := make([]byte, 1)
		if _, err = io.ReadFull(conn, lenBuf); err == nil {
			_, err = io.ReadFull(conn, make([]byte, int(lenBuf[0])+2))
		}
	case 0x04:
		_, err = io.ReadFull(conn, make([]byte, 16+2))
	default:
		err = fmt.Errorf("unknown socks5 address type: 0x%02x", hdr[3])
	}
	if err != nil {
		return fail(err)
	}
	return conn, nil
}

// HTTPTransportForProxy builds an http.Transport routed through proxyURL.
// It is fail-closed: an empty, malformed, hostless or unsupported-scheme
// proxyURL is an error, never a direct transport. SOCKS5 uses DialSOCKS5
// with remote DNS.
func HTTPTransportForProxy(proxyURL string) (*http.Transport, error) {
	trimmed := strings.TrimSpace(proxyURL)
	if trimmed == "" {
		return nil, fmt.Errorf("no proxy configured; direct connections are disabled (pass --allow-direct to probe directly)")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy URL %q: %w", proxyURL, err)
	}
	if parsed.Host == "" {
		return nil, fmt.Errorf("invalid proxy URL %q: missing host", proxyURL)
	}
	transport := &http.Transport{
		TLSHandshakeTimeout: 8 * time.Second,
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		transport.Proxy = http.ProxyURL(parsed)
	case "socks5", "socks5h":
		proxyHost := parsed.Host
		transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			return DialSOCKS5(ctx, proxyHost, addr)
		}
	default:
		return nil, fmt.Errorf("unsupported proxy scheme %q in %q (want http, https, socks5 or socks5h)", parsed.Scheme, proxyURL)
	}
	return transport, nil
}

// DirectTransport builds a direct (no-proxy) http.Transport. It exists only
// for explicit --allow-direct opt-ins; callers must warn the user first,
// because probes through it leave from the real IP.
func DirectTransport() *http.Transport {
	return &http.Transport{
		TLSHandshakeTimeout: 8 * time.Second,
	}
}
