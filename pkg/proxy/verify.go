//go:build windows

package proxy

import (
	"encoding/binary"
	"fmt"
	"net"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"github.com/dalroot/muse-cleaner/pkg/win32"
)

// ConnInfo is one socket owned by a Muse process.
type ConnInfo struct {
	Image  string
	PID    int
	Proto  string // "TCP" or "UDP"
	Local  string
	Remote string
	State  string
	Class  string // "proxied", "loopback", "bypass", or "udp"
}

// VerifyReport classifies Muse's live sockets against the local proxy.
// Scope: TCP table (IPv4+IPv6, all states) + UDP socket table snapshot via
// GetExtendedTcpTable/GetExtendedUdpTable. UDP rows carry no destination;
// they are reported separately and are egress-blocked when the fence is on.
type VerifyReport struct {
	ProxyPort  int
	TargetPIDs int
	Proxied    []ConnInfo
	Loopback   []ConnInfo
	Bypass     []ConnInfo
	UDP        []ConnInfo
}

var (
	iphlpapi           = syscall.NewLazyDLL("iphlpapi.dll")
	procGetExtTcpTable = iphlpapi.NewProc("GetExtendedTcpTable")
	procGetExtUdpTable = iphlpapi.NewProc("GetExtendedUdpTable")
)

const (
	afInet  = 2
	afInet6 = 23

	tcpTableOwnerPIDAll = 5
	udpTableOwnerPID    = 1

	tcpStateEstablished = 5
	tcpStateSynSent     = 3
)

var tcpStateNames = map[uint32]string{
	1: "CLOSED", 2: "LISTEN", 3: "SYN_SENT", 4: "SYN_RCVD", 5: "ESTABLISHED",
	6: "FIN_WAIT1", 7: "FIN_WAIT2", 8: "CLOSE_WAIT", 9: "CLOSING", 10: "LAST_ACK", 11: "TIME_WAIT", 12: "DELETE_TCB",
}

// fencedImageNames are Muse image base names always audited.
var fencedImageNames = map[string]bool{
	"muse.root.exe":       true,
	"muse.chromehost.exe": true,
	"muse.fileworker.exe": true,
	"sandbox.exe":         true,
	"createdump.exe":      true,
	"msedgewebview2.exe":  true,
}

// museProcessPIDs returns Muse PIDs matched by actual install path prefix
// (from package discovery) or fenced image name. Never relies on a
// 'facebook.muse' path substring alone.
func museProcessPIDs() map[int]string {
	installLoc, _ := FindMuseInstallLocation()
	lowerLoc := strings.ToLower(installLoc)
	pids := map[int]string{}
	for _, p := range win32.ListProcesses() {
		lowerName := strings.ToLower(p.Name)
		lowerPath := strings.ToLower(p.Path)
		byPath := lowerLoc != "" && lowerPath != "" && strings.HasPrefix(lowerPath, lowerLoc)
		byName := fencedImageNames[lowerName]
		if byPath || byName {
			pids[int(p.PID)] = p.Name
		}
	}
	return pids
}

// classifyRemote classifies one TCP remote endpoint against the proxy.
func classifyRemote(ip net.IP, port, proxyPort int) string {
	if ip != nil && ip.IsLoopback() {
		if port == proxyPort {
			return "proxied"
		}
		return "loopback"
	}
	return "bypass"
}

func portFromDWORD(v uint32) int {
	// Ports in the owner-PID tables are stored in network byte order in
	// the low 16 bits.
	return int(binary.BigEndian.Uint16([]byte{byte(v), byte(v >> 8)}))
}

func ipv4String(v uint32) string {
	return net.IPv4(byte(v), byte(v>>8), byte(v>>16), byte(v>>24)).String()
}

func tcpTable(family uintptr) ([]byte, error) {
	var size uint32
	procGetExtTcpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, family, tcpTableOwnerPIDAll, 0)
	if size == 0 {
		return nil, fmt.Errorf("GetExtendedTcpTable size query failed")
	}
	buf := make([]byte, size)
	r, _, _ := procGetExtTcpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, family, tcpTableOwnerPIDAll, 0)
	if r != 0 {
		return nil, fmt.Errorf("GetExtendedTcpTable failed: %d", r)
	}
	return buf[:size], nil
}

func udpTable(family uintptr) ([]byte, error) {
	var size uint32
	procGetExtUdpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, family, udpTableOwnerPID, 0)
	if size == 0 {
		return nil, fmt.Errorf("GetExtendedUdpTable size query failed")
	}
	buf := make([]byte, size)
	r, _, _ := procGetExtUdpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, family, udpTableOwnerPID, 0)
	if r != 0 {
		return nil, fmt.Errorf("GetExtendedUdpTable failed: %d", r)
	}
	return buf[:size], nil
}

// VerifyConnections audits Muse's TCP connections (v4+v6) and UDP sockets:
// TCP to loopback:<proxyPort> is proxied, other loopback is local IPC, any
// non-loopback TCP in ESTABLISHED/SYN_SENT is a bypass.
func VerifyConnections(proxyPort int) (*VerifyReport, error) {
	pids := museProcessPIDs()
	rep := &VerifyReport{ProxyPort: proxyPort, TargetPIDs: len(pids)}

	addTCP := func(image string, pid int, local, remote string, ip net.IP, port int, state uint32) {
		if state != tcpStateEstablished && state != tcpStateSynSent {
			return
		}
		class := classifyRemote(ip, port, proxyPort)
		conn := ConnInfo{Image: image, PID: pid, Proto: "TCP", Local: local, Remote: remote, State: tcpStateNames[state], Class: class}
		switch class {
		case "proxied":
			rep.Proxied = append(rep.Proxied, conn)
		case "loopback":
			rep.Loopback = append(rep.Loopback, conn)
		default:
			rep.Bypass = append(rep.Bypass, conn)
		}
	}

	// IPv4 TCP: rows of 5 DWORDs (state, localAddr, localPort, remoteAddr, remotePort) + pid.
	if buf, err := tcpTable(afInet); err == nil && len(buf) >= 4 {
		n := int(binary.LittleEndian.Uint32(buf[0:4]))
		rowSize := 24
		for i := 0; i < n; i++ {
			off := 4 + i*rowSize
			if off+rowSize > len(buf) {
				break
			}
			d := func(j int) uint32 { return binary.LittleEndian.Uint32(buf[off+j*4 : off+j*4+4]) }
			pid := int(d(5))
			image, ok := pids[pid]
			if !ok {
				continue
			}
			remoteIP := net.ParseIP(ipv4String(d(3)))
			remotePort := portFromDWORD(d(4))
			addTCP(image, pid,
				fmt.Sprintf("%s:%d", ipv4String(d(1)), portFromDWORD(d(2))),
				fmt.Sprintf("%s:%d", ipv4String(d(3)), remotePort),
				remoteIP, remotePort, d(0))
		}
	}

	// IPv6 TCP: rows: localAddr[16], localScope, localPort, remoteAddr[16], remoteScope, remotePort, state, pid = 56 bytes.
	if buf, err := tcpTable(afInet6); err == nil && len(buf) >= 4 {
		n := int(binary.LittleEndian.Uint32(buf[0:4]))
		rowSize := 56
		for i := 0; i < n; i++ {
			off := 4 + i*rowSize
			if off+rowSize > len(buf) {
				break
			}
			pid := int(binary.LittleEndian.Uint32(buf[off+52 : off+56]))
			image, ok := pids[pid]
			if !ok {
				continue
			}
			localIP := net.IP(buf[off : off+16])
			remoteIP := net.IP(buf[off+24 : off+40])
			localPort := portFromDWORD(binary.LittleEndian.Uint32(buf[off+20 : off+24]))
			remotePort := portFromDWORD(binary.LittleEndian.Uint32(buf[off+44 : off+48]))
			state := binary.LittleEndian.Uint32(buf[off+48 : off+52])
			addTCP(image, pid,
				fmt.Sprintf("[%s]:%d", localIP.String(), localPort),
				fmt.Sprintf("[%s]:%d", remoteIP.String(), remotePort),
				remoteIP, remotePort, state)
		}
	}

	// UDP sockets (no destination in the table): reported for visibility.
	if buf, err := udpTable(afInet); err == nil && len(buf) >= 4 {
		n := int(binary.LittleEndian.Uint32(buf[0:4]))
		rowSize := 12
		for i := 0; i < n; i++ {
			off := 4 + i*rowSize
			if off+rowSize > len(buf) {
				break
			}
			pid := int(binary.LittleEndian.Uint32(buf[off+8 : off+12]))
			image, ok := pids[pid]
			if !ok {
				continue
			}
			local := fmt.Sprintf("%s:%d", ipv4String(binary.LittleEndian.Uint32(buf[off:off+4])), portFromDWORD(binary.LittleEndian.Uint32(buf[off+4:off+8])))
			rep.UDP = append(rep.UDP, ConnInfo{Image: image, PID: pid, Proto: "UDP", Local: local, Class: "udp"})
		}
	}
	if buf, err := udpTable(afInet6); err == nil && len(buf) >= 4 {
		n := int(binary.LittleEndian.Uint32(buf[0:4]))
		rowSize := 28 // addr[16], scope, port, pid
		for i := 0; i < n; i++ {
			off := 4 + i*rowSize
			if off+rowSize > len(buf) {
				break
			}
			pid := int(binary.LittleEndian.Uint32(buf[off+24 : off+28]))
			image, ok := pids[pid]
			if !ok {
				continue
			}
			ip := net.IP(buf[off : off+16])
			local := fmt.Sprintf("[%s]:%d", ip.String(), portFromDWORD(binary.LittleEndian.Uint32(buf[off+20:off+24])))
			rep.UDP = append(rep.UDP, ConnInfo{Image: image, PID: pid, Proto: "UDP", Local: local, Class: "udp"})
		}
	}

	sortConns(rep.Proxied)
	sortConns(rep.Loopback)
	sortConns(rep.Bypass)
	sortConns(rep.UDP)
	return rep, nil
}

func sortConns(conns []ConnInfo) {
	sort.Slice(conns, func(i, j int) bool {
		if conns[i].Image != conns[j].Image {
			return conns[i].Image < conns[j].Image
		}
		return conns[i].Remote < conns[j].Remote
	})
}

// FormatVerifyReport renders the audit as plain text with its scope labeled.
func FormatVerifyReport(rep *VerifyReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Muse processes audited: %d (proxy port %d) [scope: TCP v4+v6 ESTABLISHED/SYN_SENT + UDP sockets snapshot]\n", rep.TargetPIDs, rep.ProxyPort)
	fmt.Fprintf(&b, "Proxied connections (via 127.0.0.1:%d): %d\n", rep.ProxyPort, len(rep.Proxied))
	for _, c := range rep.Proxied {
		fmt.Fprintf(&b, "  [OK] %s (pid %d) %s -> %s\n", c.Image, c.PID, c.Proto, c.Remote)
	}
	fmt.Fprintf(&b, "Loopback IPC connections: %d\n", len(rep.Loopback))
	for _, c := range rep.Loopback {
		fmt.Fprintf(&b, "  [..] %s (pid %d) %s -> %s\n", c.Image, c.PID, c.Proto, c.Remote)
	}
	fmt.Fprintf(&b, "UDP sockets (destinations not visible; egress blocked when fence is on): %d\n", len(rep.UDP))
	for _, c := range rep.UDP {
		fmt.Fprintf(&b, "  [..] %s (pid %d) UDP %s\n", c.Image, c.PID, c.Local)
	}
	fmt.Fprintf(&b, "BYPASS connections (direct, not via proxy): %d\n", len(rep.Bypass))
	for _, c := range rep.Bypass {
		fmt.Fprintf(&b, "  [!!] %s (pid %d) %s -> %s (%s)\n", c.Image, c.PID, c.Proto, c.Remote, c.State)
	}
	if len(rep.Bypass) == 0 && len(rep.Proxied) > 0 {
		b.WriteString("Verdict: all Muse external TCP traffic goes through the local proxy; no direct path in this snapshot.\n")
	} else if len(rep.Bypass) > 0 {
		b.WriteString("Verdict: Muse still reaches the network directly. Enable `proxy force on` (admin) to block every non-loopback path.\n")
	} else {
		b.WriteString("Verdict: no Muse external connections observed yet; use Muse for a few seconds and re-run.\n")
	}
	return b.String()
}
