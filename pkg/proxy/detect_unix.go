//go:build !windows

package proxy

import (
	"net"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

// platformCandidates lists proxy candidates from macOS sources, in priority
// order: the system proxy (scutil), then every loopback listener (lsof).
func platformCandidates() []DetectedProxy {
	var out []DetectedProxy
	if b, err := exec.Command("/usr/sbin/scutil", "--proxy").Output(); err == nil {
		out = append(out, parseScutilProxy(string(b))...)
	}
	// lsof exits non-zero when some descriptors are unreadable; use whatever
	// it printed.
	b, _ := exec.Command("/usr/sbin/lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-Fcn").Output()
	return append(out, parseLsofListeners(string(b))...)
}

// parseScutilProxy extracts enabled loopback proxies from `scutil --proxy`.
func parseScutilProxy(text string) []DetectedProxy {
	kv := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		if k, v, ok := strings.Cut(line, " : "); ok {
			kv[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	var out []DetectedProxy
	for _, c := range []struct{ prefix, scheme string }{{"SOCKS", "socks5"}, {"HTTPS", "http"}, {"HTTP", "http"}} {
		if kv[c.prefix+"Enable"] != "1" {
			continue
		}
		hostPort := net.JoinHostPort(kv[c.prefix+"Proxy"], kv[c.prefix+"Port"])
		if p, ok := parseHostPort(hostPort, c.scheme, "macOS system proxy"); ok {
			out = append(out, p)
		}
	}
	return out
}

// parseLsofListeners parses `lsof -Fcn` output into loopback listeners.
func parseLsofListeners(text string) []DetectedProxy {
	seen := map[int]bool{}
	var out []DetectedProxy
	process := ""
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		switch line[0] {
		case 'c':
			process = line[1:]
		case 'n':
			host, portStr, err := net.SplitHostPort(line[1:])
			if err != nil {
				continue
			}
			port, err := strconv.Atoi(portStr)
			if err != nil || port <= 0 || seen[port] {
				continue
			}
			dial := "127.0.0.1"
			if host == "::1" {
				dial = "::1"
			} else if ip := net.ParseIP(host); host != "*" && (ip == nil || !(ip.IsLoopback() || ip.IsUnspecified())) {
				continue
			}
			seen[port] = true
			label := process
			if label == "" {
				label = "local listener"
			}
			out = append(out, DetectedProxy{Host: dial, Port: port, Source: "listener", Process: process, Label: label})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out
}

// DetectTUNAdapters reports a tunnel only when public traffic is actually
// routed into it. macOS always has several idle utun interfaces (iCloud,
// Handoff), so the mere presence of one says nothing about a VPN.
func DetectTUNAdapters() []TUNAdapter {
	var first *TUNAdapter
	// Clients that split the default route install 0/1 and 128/1, so one
	// address from each half must resolve to a tunnel. `route get` only
	// reads the local routing table; nothing is sent.
	for _, probe := range []string{"8.8.8.8", "193.0.0.1"} {
		b, err := exec.Command("/sbin/route", "-n", "get", probe).Output()
		if err != nil {
			return nil
		}
		name := parseRouteInterface(string(b))
		if !strings.HasPrefix(name, "utun") && !strings.HasPrefix(name, "tun") &&
			!strings.HasPrefix(name, "ppp") && !strings.HasPrefix(name, "ipsec") {
			return nil
		}
		if first == nil {
			first = &TUNAdapter{Name: name}
			if ifc, err := net.InterfaceByName(name); err == nil {
				first.MTU = ifc.MTU
			}
		}
	}
	return []TUNAdapter{*first}
}

func parseRouteInterface(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "interface" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// ClearDetectCache forces the next DetectLocalProxies call to re-probe.
func ClearDetectCache() {
	detectMu.Lock()
	detectCache = nil
	detectMu.Unlock()
}
