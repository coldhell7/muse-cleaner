//go:build !windows

package macos

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const sandboxExec = "/usr/bin/sandbox-exec"

// fenceProfile is the macOS counterpart of the Windows firewall rules. The
// kernel enforces it on Muse and every process Muse spawns: IP traffic
// (v4/v6, TCP/UDP) may only go to loopback, and the system resolver socket
// is closed so names are resolved by the proxy, not by the local DNS. No
// other app is affected and nothing persists once Muse exits. In SBPL the
// last matching rule wins.
const fenceProfile = `(version 1)
(allow default)
(deny network-outbound (remote ip "*:*"))
(allow network-outbound (remote ip "localhost:*"))
(deny network-outbound (literal "/private/var/run/mDNSResponder"))
`

func writeFenceProfile() (string, error) {
	dir, err := StateDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "muse-fence.sb")
	return path, os.WriteFile(path, []byte(fenceProfile), 0o600)
}

// FenceProbeCommand is the hidden subcommand VerifyFence runs, fenced.
const FenceProbeCommand = "__fence-probe"

// VerifyFence proves the fence before Muse is started: this program runs
// itself inside it and must find every direct path refused by the kernel
// while the local proxy stays reachable.
func VerifyFence(proxyAddr string) error {
	profile, err := writeFenceProfile()
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	out, err := run(sandboxExec, "-f", profile, self, FenceProbeCommand, proxyAddr)
	if err != nil {
		return fmt.Errorf("fence self-test failed: %w", err)
	}
	if strings.TrimSpace(out) != "fence-ok" {
		return fmt.Errorf("fence self-test gave no verdict: %q", out)
	}
	return nil
}

// FenceProbe is the fenced side of VerifyFence. The targets are
// documentation-only addresses, so even without a fence nothing meaningful
// would be contacted.
func FenceProbe(proxyAddr string) error {
	conn, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		return fmt.Errorf("local proxy unreachable inside the fence: %w", err)
	}
	conn.Close()
	for _, t := range []struct {
		network, addr string
		v6            bool
	}{
		{"tcp4", "192.0.2.1:443", false},
		{"udp4", "192.0.2.1:443", false},
		{"tcp6", "[2001:db8::1]:443", true},
		{"udp6", "[2001:db8::1]:443", true},
		{"unix", "/var/run/mDNSResponder", false},
	} {
		conn, err := net.DialTimeout(t.network, t.addr, 2*time.Second)
		if err == nil {
			conn.Close()
			return fmt.Errorf("%s to %s was not blocked", t.network, t.addr)
		}
		if errors.Is(err, syscall.EPERM) {
			continue
		}
		// Without any IPv6 route the kernel may refuse before the fence does.
		if t.v6 && (errors.Is(err, syscall.EHOSTUNREACH) || errors.Is(err, syscall.ENETUNREACH)) {
			continue
		}
		return fmt.Errorf("%s to %s failed for another reason than the fence: %w", t.network, t.addr, err)
	}
	return nil
}

// launchEnv builds Muse's environment: inherited proxy variables are
// replaced and the time zone follows the exit. TZ affects only Muse, so
// unlike on Windows the system clock settings stay untouched.
func launchEnv(base []string, proxyURL, timezone string) []string {
	var env []string
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(k) {
		case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "TZ":
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "TZ="+timezone)
	if proxyURL == "" {
		return env
	}
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY"} {
		env = append(env, k+"="+proxyURL, strings.ToLower(k)+"="+proxyURL)
	}
	const local = "localhost,127.0.0.1,::1"
	return append(env, "NO_PROXY="+local, "no_proxy="+local, "NODE_USE_ENV_PROXY=1")
}

// launch starts Muse, fenced unless proxyURL is empty (TUN mode), and
// confirms it survives its first seconds.
func (a *App) launch(proxyURL, timezone, locale string) error {
	args := []string{a.Executable, "-AppleLocale", strings.ReplaceAll(locale, "-", "_")}
	if proxyURL != "" {
		profile, err := writeFenceProfile()
		if err != nil {
			return err
		}
		args = append([]string{sandboxExec, "-f", profile}, args...)
		if a.Chromium {
			args = append(args, "--proxy-server="+proxyURL)
		}
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = launchEnv(os.Environ(), proxyURL, timezone)
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // outlive this tool
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		return fmt.Errorf("Muse exited right after starting (%v); this Muse build may not run inside the fence", err)
	case <-time.After(4 * time.Second):
	}
	if !a.IsRunning() {
		return errors.New("Muse process not found after start")
	}
	return nil
}

func portOf(hostPort string) int {
	_, p, _ := net.SplitHostPort(hostPort)
	n, _ := strconv.Atoi(p)
	return n
}
