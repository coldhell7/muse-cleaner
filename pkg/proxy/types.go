package proxy

import (
	"net"
	"strconv"
)

// DetectedProxy describes an active local proxy endpoint, from any client.
type DetectedProxy struct {
	Host    string
	Port    int
	Scheme  string
	Label   string
	Source  string // environment / Windows system proxy / WinHTTP / listener
	Process string // owning process for listener-detected proxies
}

// URL returns the normalized proxy URL (e.g., socks5://127.0.0.1:10808).
func (p DetectedProxy) URL() string {
	return p.Scheme + "://" + net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
}
