package macos

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// These tests exercise the real sandbox, networksetup, ps and lsof. They
// change the machine's proxy settings, so they only run when asked to:
//
//	MUSE_MAC_INTEGRATION=1 go test ./pkg/macos

func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == FenceProbeCommand {
		if err := FenceProbe(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("fence-ok")
		os.Exit(0)
	}
	// Acting as a stand-in for Muse: hold one connection open.
	if addr := os.Getenv("FAKE_MUSE_DIAL"); addr != "" {
		conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
		fmt.Fprintln(os.Stderr, "fake muse:", conn, err)
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func integration(t *testing.T) string {
	t.Helper()
	if os.Getenv("MUSE_MAC_INTEGRATION") == "" {
		t.Skip("set MUSE_MAC_INTEGRATION=1 to run")
	}
	t.Setenv("HOME", t.TempDir())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			if _, err := ln.Accept(); err != nil {
				return
			}
		}
	}()
	return ln.Addr().String()
}

func fakeMuse(t *testing.T) *App {
	t.Helper()
	bundle := filepath.Join(t.TempDir(), "Muse.app")
	macOS := filepath.Join(bundle, "Contents", "MacOS")
	if err := os.MkdirAll(macOS, 0o755); err != nil {
		t.Fatal(err)
	}
	self, _ := os.Executable()
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(macOS, "Muse"), data, 0o755); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>com.meta.muse.test</string>
<key>CFBundleExecutable</key><string>Muse</string>
<key>CFBundleShortVersionString</key><string>1.2.3</string></dict></plist>`
	if err := os.WriteFile(filepath.Join(bundle, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	app, err := inspectApp(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if app.Version != "1.2.3" || app.Sandboxed {
		t.Fatalf("inspected %+v", app)
	}
	return app
}

func TestIntegrationFence(t *testing.T) {
	addr := integration(t)
	if err := VerifyFence(addr); err != nil {
		t.Fatal(err)
	}
	// Unfenced, the same probe must notice that nothing is blocked.
	if err := FenceProbe(addr); err == nil {
		t.Fatal("probe passes without a fence, so it proves nothing")
	}
}

func TestIntegrationLaunchAndAudit(t *testing.T) {
	addr := integration(t)
	app := fakeMuse(t)
	defer app.kill()
	s := Session{AppPath: app.Path, ProxyPort: portOf(addr)}

	t.Setenv("FAKE_MUSE_DIAL", addr)
	if err := app.launch("socks5://"+addr, "Europe/Berlin", "de-DE"); err != nil {
		t.Fatal(err)
	}
	a, err := pollAudit(s, 5*time.Second)
	if err != nil || len(a.Proxied) != 1 || len(a.Bypass) != 0 {
		t.Fatalf("fenced audit = %+v, %v", a, err)
	}
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}

	// Without the fence a direct connection must be reported.
	t.Setenv("FAKE_MUSE_DIAL", "github.com:443")
	if err := app.launch("", "Europe/Berlin", "de-DE"); err != nil {
		t.Fatal(err)
	}
	if a, err = pollAudit(s, 5*time.Second); err != nil || len(a.Bypass) != 1 {
		t.Fatalf("unfenced audit = %+v, %v", a, err)
	}
	if err := app.kill(); err != nil {
		t.Fatal(err)
	}

	// Behind the fence the same connection must not happen.
	if err := app.launch("socks5://"+addr, "Europe/Berlin", "de-DE"); err != nil {
		t.Fatal(err)
	}
	if a, err = pollAudit(s, 5*time.Second); err != nil || a.Processes == 0 || len(a.Bypass) != 0 {
		t.Fatalf("fenced direct dial = %+v, %v", a, err)
	}
}

func TestIntegrationSystemProxy(t *testing.T) {
	addr := integration(t)
	before, err := snapshotProxies()
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplySystemProxy("socks5://" + addr); err != nil {
		t.Fatal(err)
	}
	if ok, err := RestoreSystemProxy(); !ok || err != nil {
		t.Fatalf("restore = %v, %v", ok, err)
	}
	after, err := snapshotProxies()
	if err != nil {
		t.Fatal(err)
	}
	for i := range before {
		if !after[i].matches(before[i]) {
			t.Errorf("before %+v\nafter  %+v", before[i], after[i])
		}
	}
}
