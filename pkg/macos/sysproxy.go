//go:build !windows

package macos

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"slices"
	"strings"
	"time"
)

const (
	networksetup    = "/usr/sbin/networksetup"
	proxyBackupFile = "proxy-backup.json"
)

// proxyEntry is one of the three manual proxy slots of a network service.
type proxyEntry struct {
	Enabled bool   `json:"enabled"`
	Server  string `json:"server"`
	Port    string `json:"port"`
	Auth    bool   `json:"auth"`
}

// serviceProxy is the complete proxy configuration of a network service.
type serviceProxy struct {
	Service   string     `json:"service"`
	Web       proxyEntry `json:"web"`
	Secure    proxyEntry `json:"secure"`
	Socks     proxyEntry `json:"socks"`
	PACURL    string     `json:"pacUrl"`
	PACOn     bool       `json:"pacOn"`
	Discovery bool       `json:"discovery"`
	Bypass    []string   `json:"bypass"`
}

// loopbackBypass keeps local IPC off the proxy and nothing else, so LAN
// hosts cannot be used to slip past it.
var loopbackBypass = []string{"localhost", "127.0.0.1", "::1"}

func networkServices() ([]string, error) {
	out, err := run(networksetup, "-listallnetworkservices")
	if err != nil {
		return nil, err
	}
	var services []string
	for i, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		// The first line is an explanation; "*" marks a disabled service.
		if i == 0 || line == "" || strings.HasPrefix(line, "*") {
			continue
		}
		services = append(services, line)
	}
	if len(services) == 0 {
		return nil, fmt.Errorf("no active network service found")
	}
	return services, nil
}

func parseFields(out string) map[string]string {
	kv := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok {
			kv[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return kv
}

func readServiceProxy(service string) (serviceProxy, error) {
	sp := serviceProxy{Service: service}
	for _, slot := range []struct {
		flag string
		dst  *proxyEntry
	}{{"-getwebproxy", &sp.Web}, {"-getsecurewebproxy", &sp.Secure}, {"-getsocksfirewallproxy", &sp.Socks}} {
		out, err := run(networksetup, slot.flag, service)
		if err != nil {
			return sp, err
		}
		kv := parseFields(out)
		*slot.dst = proxyEntry{Enabled: kv["Enabled"] == "Yes", Server: kv["Server"], Port: kv["Port"], Auth: kv["Authenticated Proxy Enabled"] == "1"}
	}
	out, err := run(networksetup, "-getautoproxyurl", service)
	if err != nil {
		return sp, err
	}
	kv := parseFields(out)
	sp.PACOn = kv["Enabled"] == "Yes"
	if kv["URL"] != "(null)" {
		sp.PACURL = kv["URL"]
	}
	if out, err = run(networksetup, "-getproxyautodiscovery", service); err != nil {
		return sp, err
	}
	sp.Discovery = parseFields(out)["Auto Proxy Discovery"] == "On"
	if out, err = run(networksetup, "-getproxybypassdomains", service); err != nil {
		return sp, err
	}
	for _, line := range strings.Split(out, "\n") {
		// The "none set" message is a sentence; a bypass entry has no spaces.
		if line = strings.TrimSpace(line); line != "" && !strings.Contains(line, " ") {
			sp.Bypass = append(sp.Bypass, line)
		}
	}
	return sp, nil
}

func snapshotProxies() ([]serviceProxy, error) {
	services, err := networkServices()
	if err != nil {
		return nil, err
	}
	var out []serviceProxy
	for _, s := range services {
		sp, err := readServiceProxy(s)
		if err != nil {
			return nil, fmt.Errorf("read proxy of %q: %w", s, err)
		}
		out = append(out, sp)
	}
	return out, nil
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// commands returns the networksetup argument lists that establish sp.
func (sp serviceProxy) commands() [][]string {
	var cmds [][]string
	for _, slot := range []struct {
		set string
		e   proxyEntry
	}{{"-setwebproxy", sp.Web}, {"-setsecurewebproxy", sp.Secure}, {"-setsocksfirewallproxy", sp.Socks}} {
		if slot.e.Server != "" {
			cmds = append(cmds, []string{slot.set, sp.Service, slot.e.Server, slot.e.Port})
		}
		cmds = append(cmds, []string{slot.set + "state", sp.Service, onOff(slot.e.Enabled)})
	}
	if sp.PACURL != "" {
		cmds = append(cmds, []string{"-setautoproxyurl", sp.Service, sp.PACURL})
	}
	cmds = append(cmds,
		[]string{"-setautoproxystate", sp.Service, onOff(sp.PACOn)},
		[]string{"-setproxyautodiscovery", sp.Service, onOff(sp.Discovery)})
	bypass := sp.Bypass
	if len(bypass) == 0 {
		bypass = []string{"Empty"}
	}
	return append(cmds, append([]string{"-setproxybypassdomains", sp.Service}, bypass...))
}

// matches compares effective settings. The address left in a disabled slot
// has no effect and networksetup cannot always blank it, so it is ignored.
func (sp serviceProxy) matches(want serviceProxy) bool {
	same := func(a, b proxyEntry) bool {
		return a.Enabled == b.Enabled && (!b.Enabled || (a.Server == b.Server && a.Port == b.Port))
	}
	return same(sp.Web, want.Web) && same(sp.Secure, want.Secure) && same(sp.Socks, want.Socks) &&
		sp.PACOn == want.PACOn && (!want.PACOn || sp.PACURL == want.PACURL) &&
		sp.Discovery == want.Discovery && slices.Equal(sp.Bypass, want.Bypass)
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// runElevated runs one shell script through the standard macOS
// administrator prompt.
var runElevated = func(script string) error {
	quoted := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(script) + `"`
	_, err := runFor(3*time.Minute, "/usr/bin/osascript", "-e", "do shell script "+quoted+" with administrator privileges")
	return err
}

// applyServices writes the configurations and reads every one back. Admin
// accounts normally need no prompt; only if the plain attempt does not take
// effect is the same script retried with administrator privileges.
func applyServices(want []serviceProxy) error {
	var script []string
	var plainErr error
	for _, sp := range want {
		for _, args := range sp.commands() {
			if plainErr == nil {
				_, plainErr = run(networksetup, args...)
			}
			quoted := []string{networksetup}
			for _, a := range args {
				quoted = append(quoted, shellQuote(a))
			}
			script = append(script, strings.Join(quoted, " "))
		}
	}
	verify := func() error {
		for _, sp := range want {
			got, err := readServiceProxy(sp.Service)
			if err != nil {
				return err
			}
			if !got.matches(sp) {
				return fmt.Errorf("read-back mismatch on network service %q", sp.Service)
			}
		}
		return nil
	}
	// networksetup can print an error yet exit 0, so the read-back decides.
	if plainErr == nil && verify() == nil {
		return nil
	}
	if err := runElevated(strings.Join(script, " && ")); err != nil {
		return fmt.Errorf("changing network settings needs administrator approval: %w", err)
	}
	return verify()
}

// targetProxies derives the desired state from the current one.
func targetProxies(cur []serviceProxy, proxyURL string) ([]serviceProxy, error) {
	u, err := url.Parse(proxyURL)
	if err != nil || u.Hostname() == "" || u.Port() == "" {
		return nil, fmt.Errorf("invalid proxy URL %q", proxyURL)
	}
	entry := proxyEntry{Enabled: true, Server: u.Hostname(), Port: u.Port()}
	var out []serviceProxy
	for _, sp := range cur {
		if sp.Web.Auth || sp.Secure.Auth || sp.Socks.Auth {
			return nil, fmt.Errorf("network service %q uses a password-protected proxy, which could not be restored later; remove it in System Settings first", sp.Service)
		}
		want := serviceProxy{Service: sp.Service, Bypass: loopbackBypass}
		if u.Scheme == "socks5" || u.Scheme == "socks5h" {
			want.Socks = entry
		} else {
			want.Web, want.Secure = entry, entry
		}
		out = append(out, want)
	}
	return out, nil
}

// ApplySystemProxy atomically points every active network service at the
// local proxy: snapshot, apply, read back, and restore on any failure. The
// first snapshot is kept on disk until RestoreSystemProxy succeeds.
func ApplySystemProxy(proxyURL string) error {
	cur, err := snapshotProxies()
	if err != nil {
		return err
	}
	want, err := targetProxies(cur, proxyURL)
	if err != nil {
		return err
	}
	var saved []serviceProxy
	switch err := readState(proxyBackupFile, &saved); {
	case errors.Is(err, fs.ErrNotExist):
		if err := writeState(proxyBackupFile, cur); err != nil {
			return fmt.Errorf("cannot save the current proxy settings: %w", err)
		}
	case err != nil:
		return fmt.Errorf("existing proxy backup is unreadable: %w", err)
	default:
		// A service added since the first run still needs its original saved.
		for _, sp := range cur {
			if !slices.ContainsFunc(saved, func(s serviceProxy) bool { return s.Service == sp.Service }) {
				saved = append(saved, sp)
			}
		}
		if err := writeState(proxyBackupFile, saved); err != nil {
			return err
		}
	}
	if err := applyServices(want); err != nil {
		if rerr := applyServices(cur); rerr != nil {
			return fmt.Errorf("%w (restoring the previous settings also failed: %v; use Rollback)", err, rerr)
		}
		return err
	}
	return nil
}

// RestoreSystemProxy puts back the settings saved before the first change.
// It reports false when there was nothing to restore.
func RestoreSystemProxy() (bool, error) {
	var saved []serviceProxy
	if err := readState(proxyBackupFile, &saved); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	services, err := networkServices()
	if err != nil {
		return false, err
	}
	// A service removed or disabled meanwhile cannot be written.
	saved = slices.DeleteFunc(saved, func(sp serviceProxy) bool { return !slices.Contains(services, sp.Service) })
	if err := applyServices(saved); err != nil {
		return false, err
	}
	return true, removeState(proxyBackupFile)
}
