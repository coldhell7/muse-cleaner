//go:build !windows

package macos

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// App is an installed Muse.app.
type App struct {
	Path       string // /Applications/Muse.app
	BundleID   string
	Version    string
	Executable string // absolute path of the main executable
	Sandboxed  bool   // carries the App Sandbox entitlement
	Chromium   bool   // ships an embedded Chromium (Electron or CEF)
}

var bundleIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)

// Other vendors ship apps called "Muse" too, so an auto-discovered bundle
// must carry a Meta identifier. A path the user chose is trusted as is.
var metaPrefixes = []string{"com.meta.", "com.facebook.", "ai.meta.", "ai.muse."}

func isMetaBundleID(id string) bool {
	id = strings.ToLower(id) + "."
	for _, p := range metaPrefixes {
		if strings.HasPrefix(id, p) {
			return true
		}
	}
	return false
}

type config struct {
	AppPath string `json:"appPath"`
}

// SetAppPath stores an explicit Muse.app location after validating it.
// An empty path returns to automatic discovery.
func SetAppPath(path string) error {
	path = strings.TrimSpace(path)
	if path != "" {
		app, err := inspectApp(path)
		if err != nil {
			return err
		}
		path = app.Path
	}
	return writeState("config.json", config{AppPath: path})
}

// FindApp locates Muse: the user's explicit choice, then the standard
// application folders.
func FindApp() (*App, error) {
	var cfg config
	if readState("config.json", &cfg) == nil && cfg.AppPath != "" {
		app, err := inspectApp(cfg.AppPath)
		if err != nil {
			return nil, fmt.Errorf("configured Muse path: %w", err)
		}
		return app, nil
	}
	home, _ := os.UserHomeDir()
	var rejected []string
	for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
		matches, _ := filepath.Glob(filepath.Join(dir, "*Muse*.app"))
		sort.Strings(matches)
		for _, m := range matches {
			if strings.HasPrefix(filepath.Base(m), "Muse Cleaner") {
				continue
			}
			app, err := inspectApp(m)
			if err != nil {
				continue
			}
			if isMetaBundleID(app.BundleID) {
				return app, nil
			}
			rejected = append(rejected, fmt.Sprintf("%s (%s)", app.Path, app.BundleID))
		}
	}
	if len(rejected) > 0 {
		return nil, fmt.Errorf("found %s, which does not carry a Meta bundle identifier; if it really is Meta's Muse, set its path explicitly", strings.Join(rejected, ", "))
	}
	return nil, fmt.Errorf("Muse.app not found in /Applications or ~/Applications")
}

func inspectApp(path string) (*App, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// ps and lsof report resolved paths.
	if path, err = filepath.EvalSymlinks(path); err != nil {
		return nil, err
	}
	plist := filepath.Join(path, "Contents", "Info.plist")
	if _, err := os.Stat(plist); err != nil {
		return nil, fmt.Errorf("%s is not an application bundle", path)
	}
	get := func(key string) string {
		out, _ := run("/usr/libexec/PlistBuddy", "-c", "Print :"+key, plist)
		return strings.TrimSpace(out)
	}
	app := &App{Path: path, BundleID: get("CFBundleIdentifier"), Version: get("CFBundleShortVersionString")}
	exe := get("CFBundleExecutable")
	if exe == "" || exe != filepath.Base(exe) {
		return nil, fmt.Errorf("%s has no usable CFBundleExecutable", path)
	}
	// Cleaning builds paths from the identifier, so it must be well-formed.
	if !bundleIDPattern.MatchString(app.BundleID) {
		return nil, fmt.Errorf("%s has an invalid bundle identifier %q", path, app.BundleID)
	}
	app.Executable = filepath.Join(path, "Contents", "MacOS", exe)
	if _, err := os.Stat(app.Executable); err != nil {
		return nil, fmt.Errorf("main executable missing: %w", err)
	}
	ents, _ := run("/usr/bin/codesign", "-d", "--entitlements", "-", "--xml", path)
	app.Sandboxed = hasTrueEntitlement(ents, "com.apple.security.app-sandbox")
	for _, fw := range []string{"Electron Framework.framework", "Chromium Embedded Framework.framework"} {
		if _, err := os.Stat(filepath.Join(path, "Contents", "Frameworks", fw)); err == nil {
			app.Chromium = true
		}
	}
	return app, nil
}

func hasTrueEntitlement(xml, key string) bool {
	_, rest, ok := strings.Cut(xml, "<key>"+key+"</key>")
	return ok && strings.HasPrefix(strings.TrimSpace(rest), "<true/>")
}

// process is one row of the process table.
type process struct {
	PID, PPID int
	Path      string
}

func listProcesses() ([]process, error) {
	out, err := run("/bin/ps", "-axww", "-o", "pid=,ppid=,comm=")
	if err != nil {
		return nil, err
	}
	return parsePS(out), nil
}

func parsePS(text string) []process {
	var out []process
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			continue
		}
		// The path is the rest of the line and may contain spaces.
		rest := strings.TrimSpace(line)
		rest = strings.TrimSpace(strings.TrimPrefix(rest, f[0]))
		rest = strings.TrimSpace(strings.TrimPrefix(rest, f[1]))
		out = append(out, process{pid, ppid, rest})
	}
	return out
}

// museProcesses selects everything running from inside the bundle (helpers
// and XPC services included) plus all of their descendants.
func museProcesses(procs []process, appPath string) map[int]string {
	children := map[int][]process{}
	var queue []process
	for _, p := range procs {
		children[p.PPID] = append(children[p.PPID], p)
		if strings.HasPrefix(p.Path, appPath+"/") {
			queue = append(queue, p)
		}
	}
	found := map[int]string{}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if _, seen := found[p.PID]; seen || p.PID == os.Getpid() {
			continue
		}
		found[p.PID] = filepath.Base(p.Path)
		queue = append(queue, children[p.PID]...)
	}
	return found
}

// IsRunning reports whether any Muse process is alive.
func (a *App) IsRunning() bool {
	procs, err := listProcesses()
	return err == nil && len(museProcesses(procs, a.Path)) > 0
}

// Close terminates every Muse process and waits until none is left.
func (a *App) Close() error {
	deadline := time.Now().Add(12 * time.Second)
	killAfter := time.Now().Add(5 * time.Second)
	for {
		procs, err := listProcesses()
		if err != nil {
			return err
		}
		pids := museProcesses(procs, a.Path)
		if len(pids) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%d Muse process(es) still running", len(pids))
		}
		sig := syscall.SIGTERM
		if time.Now().After(killAfter) {
			sig = syscall.SIGKILL
		}
		for pid := range pids {
			_ = syscall.Kill(pid, sig)
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// kill ends Muse at once, for when a leak has been seen.
func (a *App) kill() error {
	if procs, err := listProcesses(); err == nil {
		for pid := range museProcesses(procs, a.Path) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
	return a.Close()
}
