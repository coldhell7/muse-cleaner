//go:build !windows

package macos

import (
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
)

const sessionFile = "session.json"

// Session records how Muse was launched, so later audits (also from another
// invocation of this tool) judge its connections correctly.
type Session struct {
	AppPath   string `json:"appPath"`
	ProxyPort int    `json:"proxyPort"`
	TUN       bool   `json:"tun"`
	// WebKitBefore lists WebKit network processes that existed before
	// launch and therefore belong to other apps.
	WebKitBefore []int `json:"webkitBefore"`
}

// webKitNetworking is started by launchd for any app with a web view. It is
// not a child of Muse, so the fence does not reach it; it follows the
// system proxy instead and the audit watches it for direct connections.
const webKitNetworking = "com.apple.WebKit.Networking"

func webKitPIDs(procs []process) []int {
	var out []int
	for _, p := range procs {
		if strings.HasSuffix(p.Path, "/"+webKitNetworking) {
			out = append(out, p.PID)
		}
	}
	return out
}

// Conn is one socket of an audited process.
type Conn struct {
	Process string
	PID     int
	Proto   string
	Remote  string
	State   string
}

// Audit classifies the live sockets of Muse.
type Audit struct {
	Processes int
	ProxyPort int
	Proxied   []Conn
	Loopback  []Conn
	Bypass    []Conn
}

// parseLsof reads `lsof -FpcPnT` and returns sockets that have a remote end.
func parseLsof(text string) []Conn {
	var out []Conn
	var cur Conn
	flush := func() {
		if cur.Remote != "" {
			out = append(out, cur)
		}
		cur.Proto, cur.Remote, cur.State = "", "", ""
	}
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		val := line[1:]
		switch line[0] {
		case 'p':
			flush()
			cur = Conn{}
			cur.PID, _ = strconv.Atoi(val)
		case 'c':
			cur.Process = val
		case 'f':
			flush()
		case 'P':
			cur.Proto = val
		case 'n':
			if _, remote, ok := strings.Cut(val, "->"); ok {
				cur.Remote = remote
			}
		case 'T':
			if st, ok := strings.CutPrefix(val, "ST="); ok {
				cur.State = st
			}
		}
	}
	flush()
	return out
}

func classify(conns []Conn, proxyPort int) Audit {
	a := Audit{ProxyPort: proxyPort}
	for _, c := range conns {
		// Closing sockets carry no new traffic.
		if c.Proto == "TCP" && c.State != "ESTABLISHED" && c.State != "SYN_SENT" {
			continue
		}
		host, port, err := net.SplitHostPort(c.Remote)
		if err != nil {
			a.Bypass = append(a.Bypass, c) // unreadable is not proof of safety
			continue
		}
		host, _, _ = strings.Cut(host, "%")
		switch ip := net.ParseIP(host); {
		case ip == nil || !ip.IsLoopback():
			a.Bypass = append(a.Bypass, c)
		case proxyPort > 0 && port == strconv.Itoa(proxyPort):
			a.Proxied = append(a.Proxied, c)
		default:
			a.Loopback = append(a.Loopback, c)
		}
	}
	return a
}

// auditSession takes one snapshot of Muse's connections.
func auditSession(s Session) (*Audit, error) {
	procs, err := listProcesses()
	if err != nil {
		return nil, err
	}
	pids := museProcesses(procs, s.AppPath)
	if len(pids) == 0 {
		return &Audit{ProxyPort: s.ProxyPort}, nil
	}
	list := make([]string, 0, len(pids))
	for pid := range pids {
		list = append(list, strconv.Itoa(pid))
	}
	before := map[int]bool{}
	for _, pid := range s.WebKitBefore {
		before[pid] = true
	}
	for _, pid := range webKitPIDs(procs) {
		if !before[pid] {
			list = append(list, strconv.Itoa(pid))
		}
	}
	out, err := run("/usr/sbin/lsof", "-nP", "-i", "-a", "-p", strings.Join(list, ","), "-FpcPnT")
	// lsof also exits 1 when it simply found nothing, which prints nothing.
	var exit *exec.ExitError
	if err != nil && out == "" && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		return nil, err
	}
	a := classify(parseLsof(out), s.ProxyPort)
	a.Processes = len(list)
	return &a, nil
}

// Verify audits the running Muse using the recorded session.
func Verify() (*Audit, Session, error) {
	var s Session
	if err := readState(sessionFile, &s); err != nil {
		return nil, s, fmt.Errorf("no recorded launch; start Muse with AutoFix first")
	}
	a, err := auditSession(s)
	return a, s, err
}

// Format renders the audit as text.
func (a *Audit) Format(tun bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Processes audited: %d (snapshot of TCP and connected UDP sockets)\n", a.Processes)
	section := func(title, mark string, conns []Conn) {
		fmt.Fprintf(&b, "%s: %d\n", title, len(conns))
		for _, c := range conns {
			fmt.Fprintf(&b, "  [%s] %s (pid %d) %s -> %s %s\n", mark, c.Process, c.PID, c.Proto, c.Remote, c.State)
		}
	}
	section("Through the local proxy", "OK", a.Proxied)
	section("Local IPC", "..", a.Loopback)
	if tun {
		section("Through the VPN tunnel", "..", a.Bypass)
	} else {
		section("BYPASS (direct)", "!!", a.Bypass)
	}
	switch {
	case a.Processes == 0:
		b.WriteString("Verdict: Muse is not running.\n")
	case tun:
		b.WriteString("Verdict: TUN mode; the exit was verified at launch and the tunnel route is being relied on.\n")
	case len(a.Bypass) > 0:
		b.WriteString("Verdict: direct connections found. Close Muse and run AutoFix again.\n")
	case len(a.Proxied) > 0:
		b.WriteString("Verdict: everything seen goes through the local proxy; no direct path in this snapshot.\n")
	default:
		b.WriteString("Verdict: no external connections yet; use Muse for a few seconds and verify again.\n")
	}
	return b.String()
}
