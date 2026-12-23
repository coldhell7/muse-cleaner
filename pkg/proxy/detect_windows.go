package proxy

import (
	"encoding/binary"
	"net"
	"os/exec"
	"sort"
	"strings"

	"github.com/dalroot/muse-cleaner/pkg/win32"
)

// platformCandidates lists proxy candidates from Windows-specific sources,
// in priority order: WinINET, WinHTTP, then every loopback listener.
func platformCandidates() []DetectedProxy {
	out := winINETCandidate()
	out = append(out, winHTTPCandidate()...)
	return append(out, listenerCandidates()...)
}

func winINETCandidate() []DetectedProxy {
	k, err := win32.OpenKey(win32.HKCU, internetSettingsKey, false)
	if err != nil {
		return nil
	}
	defer k.Close()
	enable, _ := k.ReadDWORD("ProxyEnable")
	if enable == 0 {
		return nil
	}
	server, ok := k.ReadString("ProxyServer")
	if !ok {
		return nil
	}
	if p, ok := parseProxyValue(server, "Windows system proxy"); ok {
		return []DetectedProxy{p}
	}
	return nil
}

func winHTTPCandidate() []DetectedProxy {
	out, err := exec.Command("netsh", "winhttp", "show", "proxy").Output()
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Proxy Server") {
			if _, v, ok := strings.Cut(line, ":"); ok {
				if p, ok := parseProxyValue(strings.TrimSpace(v), "WinHTTP"); ok {
					return []DetectedProxy{p}
				}
			}
		}
	}
	return nil
}

// listenerCandidates enumerates every loopback TCP listener (any port,
// any process) from the OS TCP table.
func listenerCandidates() []DetectedProxy {
	procNames := map[int]string{}
	for _, p := range win32.ListProcesses() {
		procNames[int(p.PID)] = p.Name
	}
	seen := map[int]bool{}
	var out []DetectedProxy
	add := func(port, pid int) {
		if port <= 0 || seen[port] {
			return
		}
		seen[port] = true
		name := procNames[pid]
		label := "local listener"
		if name != "" {
			label = name
		}
		out = append(out, DetectedProxy{Host: "127.0.0.1", Port: port, Source: "listener", Process: name, Label: label})
	}
	// IPv4 rows: state, localAddr, localPort, remoteAddr, remotePort, pid (6x4=24 bytes)
	if buf, err := tcpTable(afInet); err == nil && len(buf) >= 4 {
		n := int(binary.LittleEndian.Uint32(buf[:4]))
		for i := 0; i < n; i++ {
			row := 4 + i*24
			if row+24 > len(buf) {
				break
			}
			state := binary.LittleEndian.Uint32(buf[row:])
			localAddr := binary.LittleEndian.Uint32(buf[row+4:])
			localPort := portFromDWORD(binary.LittleEndian.Uint32(buf[row+8:]))
			pid := int(binary.LittleEndian.Uint32(buf[row+20:]))
			if state != 2 { // LISTEN
				continue
			}
			ip := ipv4String(localAddr)
			if ip == "127.0.0.1" || ip == "0.0.0.0" {
				add(localPort, pid)
			}
		}
	}
	// IPv6 rows: localAddr(16), scope(4), localPort(4), remoteAddr(16), scope(4), remotePort(4), state(4), pid(4) = 56 bytes
	if buf, err := tcpTable(afInet6); err == nil && len(buf) >= 4 {
		n := int(binary.LittleEndian.Uint32(buf[:4]))
		for i := 0; i < n; i++ {
			row := 4 + i*56
			if row+56 > len(buf) {
				break
			}
			localPort := portFromDWORD(binary.LittleEndian.Uint32(buf[row+20:]))
			state := binary.LittleEndian.Uint32(buf[row+48:])
			pid := int(binary.LittleEndian.Uint32(buf[row+52:]))
			if state != 2 {
				continue
			}
			addr := net.IP(buf[row : row+16])
			if addr.IsLoopback() || addr.IsUnspecified() {
				add(localPort, pid)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out
}

// DetectTUNAdapters lists up tunnel-like interfaces by generic traits
// (tunnel naming, reduced MTU), never by client name. A TUN VPN captures
// traffic at the route level, so no proxy injection is needed; the exit
// guard verifies the resulting exit instead.
func DetectTUNAdapters() []TUNAdapter {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []TUNAdapter
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(ifc.Name)
		tunnelish := strings.Contains(name, "tun") || strings.Contains(name, "tap") ||
			strings.Contains(name, "wireguard") || strings.Contains(name, "wintun") ||
			strings.Contains(name, "vpn") || strings.Contains(name, "ppp")
		if tunnelish || (ifc.MTU > 0 && ifc.MTU < 1400) {
			out = append(out, TUNAdapter{Name: ifc.Name, MTU: ifc.MTU})
		}
	}
	return out
}
