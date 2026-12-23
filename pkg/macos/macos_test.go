//go:build !windows

package macos

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeMac emulates networksetup for one or more services.
type fakeMac struct {
	services map[string]*serviceProxy
	order    []string
	deny     bool // plain writes print an error but exit 0, as macOS can
	breakSet bool // writes never take effect
	elevated int
}

func installFakeMac(t *testing.T, svcs ...serviceProxy) *fakeMac {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	f := &fakeMac{services: map[string]*serviceProxy{}}
	for _, s := range svcs {
		f.services[s.Service] = &s
		f.order = append(f.order, s.Service)
	}
	oldRun, oldElev := run, runElevated
	t.Cleanup(func() { run, runElevated = oldRun, oldElev })
	run = func(name string, args ...string) (string, error) {
		if name != networksetup {
			return "", errors.New("unexpected tool " + name)
		}
		if strings.HasPrefix(args[0], "-set") && f.deny {
			return "** Error: Command requires admin privileges.", nil
		}
		return f.exec(args), nil
	}
	runElevated = func(script string) error {
		f.elevated++
		// Let a real shell undo the quoting.
		sh := `ns() { printf '%s\037' "$@"; echo; }; ` + strings.ReplaceAll(script, networksetup, "ns")
		out, err := exec.Command("sh", "-c", sh).Output()
		if err != nil {
			return err
		}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			f.exec(strings.Split(strings.TrimSuffix(line, "\x1f"), "\x1f"))
		}
		return nil
	}
	return f
}

func (f *fakeMac) exec(a []string) string {
	if a[0] == "-listallnetworkservices" {
		return "An asterisk (*) denotes that a network service is disabled.\n" + strings.Join(f.order, "\n") + "\n*Old VPN\n"
	}
	s := f.services[a[1]]
	slot := map[string]*proxyEntry{"webproxy": &s.Web, "securewebproxy": &s.Secure, "socksfirewallproxy": &s.Socks}
	yes := map[bool]string{true: "Yes", false: "No"}
	if n, ok := strings.CutPrefix(a[0], "-get"); ok {
		switch n {
		case "autoproxyurl":
			u := s.PACURL
			if u == "" {
				u = "(null)"
			}
			return "URL: " + u + "\nEnabled: " + yes[s.PACOn] + "\n"
		case "proxyautodiscovery":
			return "Auto Proxy Discovery: " + map[bool]string{true: "On", false: "Off"}[s.Discovery] + "\n"
		case "proxybypassdomains":
			if len(s.Bypass) == 0 {
				return "There aren't any bypass domains set on " + a[1] + ".\n"
			}
			return strings.Join(s.Bypass, "\n") + "\n"
		}
		e := slot[n]
		return "Enabled: " + yes[e.Enabled] + "\nServer: " + e.Server + "\nPort: " + e.Port + "\nAuthenticated Proxy Enabled: " + map[bool]string{true: "1", false: "0"}[e.Auth] + "\n"
	}
	if f.breakSet {
		return ""
	}
	n := strings.TrimPrefix(a[0], "-set")
	switch n {
	case "autoproxyurl":
		s.PACURL, s.PACOn = a[2], true
	case "autoproxystate":
		s.PACOn = a[2] == "on"
	case "proxyautodiscovery":
		s.Discovery = a[2] == "on"
	case "proxybypassdomains":
		s.Bypass = slices.Clone(a[2:])
		if a[2] == "Empty" {
			s.Bypass = nil
		}
	default:
		if e, ok := slot[strings.TrimSuffix(n, "state")]; ok && strings.HasSuffix(n, "state") {
			e.Enabled = a[2] == "on"
		} else {
			*slot[n] = proxyEntry{Enabled: true, Server: a[2], Port: a[3]}
		}
	}
	return ""
}

func sampleServices() []serviceProxy {
	return []serviceProxy{
		{Service: "Wi-Fi", PACURL: "http://pac.example/p.pac", PACOn: true, Bypass: []string{"*.local", "169.254/16"}},
		{Service: "Bob's USB LAN", Web: proxyEntry{Enabled: true, Server: "10.0.0.1", Port: "3128"}, Discovery: true},
	}
}

func checkRestored(t *testing.T, f *fakeMac) {
	t.Helper()
	for _, want := range sampleServices() {
		if got := *f.services[want.Service]; !got.matches(want) {
			t.Errorf("%s = %+v, want %+v", want.Service, got, want)
		}
	}
}

func TestSystemProxyRoundTrip(t *testing.T) {
	for _, deny := range []bool{false, true} {
		f := installFakeMac(t, sampleServices()...)
		f.deny = deny
		// Applying twice must not overwrite the original backup.
		for range 2 {
			if err := ApplySystemProxy("socks5://127.0.0.1:10808"); err != nil {
				t.Fatal(err)
			}
		}
		for _, s := range f.services {
			if !s.Socks.Enabled || s.Socks.Port != "10808" || s.Web.Enabled || s.PACOn || s.Discovery {
				t.Fatalf("not applied: %+v", s)
			}
		}
		if ok, err := RestoreSystemProxy(); !ok || err != nil {
			t.Fatalf("restore = %v, %v", ok, err)
		}
		checkRestored(t, f)
		if ok, err := RestoreSystemProxy(); ok || err != nil {
			t.Fatalf("second restore = %v, %v; want nothing to do", ok, err)
		}
		if (f.elevated > 0) != deny {
			t.Fatalf("elevated %d times, deny=%v", f.elevated, deny)
		}
	}
}

func TestSystemProxyFailureIsReported(t *testing.T) {
	f := installFakeMac(t, sampleServices()...)
	f.breakSet = true
	if err := ApplySystemProxy("http://127.0.0.1:7890"); err == nil {
		t.Fatal("ineffective write reported as success")
	}
	checkRestored(t, f)
}

func TestSystemProxyRefusesAuthenticated(t *testing.T) {
	installFakeMac(t, serviceProxy{Service: "Wi-Fi", Web: proxyEntry{Enabled: true, Server: "p", Port: "1", Auth: true}})
	if err := ApplySystemProxy("http://127.0.0.1:7890"); err == nil {
		t.Fatal("password-protected proxy would be lost")
	}
}

func TestMuseProcesses(t *testing.T) {
	procs := parsePS(`    1     0 /sbin/launchd
  100     1 /Applications/Muse.app/Contents/MacOS/Muse
  101   100 /usr/bin/some helper
  102   101 /bin/sh
  103     1 /Applications/Muse.app/Contents/XPCServices/My X.xpc/Contents/MacOS/My X
  104     1 /Applications/Muse.app.old/Contents/MacOS/Muse
  105     1 /System/Library/Frameworks/WebKit.framework/Versions/A/XPCServices/com.apple.WebKit.Networking.xpc/Contents/MacOS/com.apple.WebKit.Networking
`)
	got := museProcesses(procs, "/Applications/Muse.app")
	if len(got) != 4 || got[101] != "some helper" || got[103] != "My X" || got[104] != "" {
		t.Fatalf("got %v", got)
	}
	if w := webKitPIDs(procs); !slices.Equal(w, []int{105}) {
		t.Fatalf("webkit = %v", w)
	}
}

func TestAuditClassification(t *testing.T) {
	a := classify(parseLsof(`p100
cMuse
f10
PTCP
n127.0.0.1:5000->127.0.0.1:10808
TST=ESTABLISHED
f11
PTCP
n127.0.0.1:5001->127.0.0.1:9999
TST=ESTABLISHED
f12
PTCP
n*:7000
TST=LISTEN
f13
PTCP
n10.0.0.2:5002->157.240.1.1:443
TST=CLOSE_WAIT
p101
cMuse Helper
f4
PTCP
n[2001:db8::5]:5003->[2a03:2880::1]:443
TST=SYN_SENT
f5
PUDP
n10.0.0.2:5004->157.240.1.1:443
f6
PUDP
n*:5353
`), 10808)
	if len(a.Proxied) != 1 || len(a.Loopback) != 1 || len(a.Bypass) != 2 {
		t.Fatalf("got %+v", a)
	}
	if a.Bypass[0].PID != 101 || a.Bypass[1].Proto != "UDP" || a.Bypass[1].State != "" {
		t.Fatalf("bypass %+v", a.Bypass)
	}
}

func TestBundleIDs(t *testing.T) {
	for id, want := range map[string]bool{"com.meta.muse": true, "com.facebook.Muse": true, "ai.muse": true, "com.museapp.muse": false, "com.metabolic.muse": false} {
		if got := isMetaBundleID(id); got != want {
			t.Errorf("isMetaBundleID(%q) = %v", id, got)
		}
	}
	for _, bad := range []string{"", "muse", "../x.y", "com.meta/../../x", "a..b"} {
		if bundleIDPattern.MatchString(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
	if !hasTrueEntitlement("<dict><key>com.apple.security.app-sandbox</key>\n<true/></dict>", "com.apple.security.app-sandbox") ||
		hasTrueEntitlement("<key>com.apple.security.app-sandbox</key><false/>", "com.apple.security.app-sandbox") {
		t.Error("entitlement parsing")
	}
}

func TestLaunchEnv(t *testing.T) {
	env := launchEnv([]string{"PATH=/bin", "https_proxy=http://old:1", "TZ=Asia/Tehran"}, "socks5://127.0.0.1:1", "Europe/Berlin")
	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "old") || strings.Contains(joined, "Tehran") || !slices.Contains(env, "TZ=Europe/Berlin") || !slices.Contains(env, "https_proxy=socks5://127.0.0.1:1") {
		t.Fatalf("env %v", env)
	}
}

func TestCleanAndRestore(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	old := run
	t.Cleanup(func() { run = old })
	run = func(string, ...string) (string, error) { return "", nil } // no processes
	app := &App{Path: "/Applications/Muse.app", BundleID: "com.meta.muse"}
	lib := filepath.Join(home, "Library")
	put := func(rel, text string) {
		p := filepath.Join(lib, rel)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(rel string) string { b, _ := os.ReadFile(filepath.Join(lib, rel)); return string(b) }
	put("Caches/com.meta.muse/a", "cache")
	put("WebKit/com.meta.muse/b", "web")
	put("Caches/com.meta.muse2/a", "other")
	put("Application Support/Muse/data", "keep")

	if res, err := Clean(app, true, true); err != nil || len(res.Paths) != 2 || read("Caches/com.meta.muse/a") == "" {
		t.Fatalf("dry run: %+v %v", res, err)
	}
	if res, err := Clean(app, false, false); err != nil || len(res.Paths) != 1 {
		t.Fatalf("cache clean: %+v %v", res, err)
	}
	if read("Caches/com.meta.muse/a") != "" || read("WebKit/com.meta.muse/b") == "" || read("Caches/com.meta.muse2/a") == "" || read("Application Support/Muse/data") == "" {
		t.Fatal("wrong set of files cleaned")
	}
	put("Caches/com.meta.muse/new", "new")
	if _, err := RestoreClean(app); err != nil || read("Caches/com.meta.muse/a") != "cache" {
		t.Fatalf("restore: %v", err)
	}
	if _, err := RestoreClean(app); err == nil {
		t.Fatal("restored the same backup twice")
	}
}

func TestDesktopShortcut(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	exe := filepath.Join(home, "Apps", "Muse Cleaner.app", "Contents", "MacOS", "muse-cleaner")
	_ = os.MkdirAll(filepath.Dir(exe), 0o755)
	_ = os.Mkdir(filepath.Join(home, "Desktop"), 0o755)
	_ = os.WriteFile(exe, nil, 0o755)
	for range 2 { // repeating replaces our own link
		if link, err := CreateDesktopShortcut(exe); err != nil || filepath.Base(link) != "Muse Cleaner.app" {
			t.Fatalf("%q, %v", link, err)
		}
	}
	link := filepath.Join(home, "Desktop", "Muse Cleaner.app")
	_ = os.Remove(link)
	_ = os.Mkdir(link, 0o755)
	if _, err := CreateDesktopShortcut(exe); err == nil {
		t.Fatal("a real folder on the Desktop must not be replaced")
	}
}
