package proxy

import (
	"bufio"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A media player's local web server answered CONNECT with 200 without
// forwarding anything and was picked over the user's working VPN tunnel.
func TestCarriesTLSRejectsFakeProxy(t *testing.T) {
	site := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer site.Close()
	roots := x509.NewCertPool()
	roots.AddCert(site.Certificate())

	serve := func(forward bool) DetectedProxy {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go func() {
					defer c.Close()
					br := bufio.NewReader(c)
					if _, err := http.ReadRequest(br); err != nil {
						return
					}
					_, _ = io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
					if !forward {
						_, _ = io.WriteString(c, "<html>player</html>")
						return
					}
					up, err := net.Dial("tcp", site.Listener.Addr().String())
					if err != nil {
						return
					}
					defer up.Close()
					go func() { _, _ = io.Copy(up, br) }()
					_, _ = io.Copy(c, up)
				}()
			}
		}()
		return DetectedProxy{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Scheme: "http"}
	}
	fake, real := serve(false), serve(true)
	if _, ok := probeCandidate(fake, time.Second); !ok {
		t.Fatal("the fake should pass the plain CONNECT probe")
	}
	if carriesTLS(fake, site.URL, roots) {
		t.Error("fake proxy accepted")
	}
	if !carriesTLS(real, site.URL, roots) {
		t.Error("working proxy rejected")
	}
}
