//go:build !windows

package macos

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/dalroot/muse-cleaner/pkg/doctor"
	"github.com/dalroot/muse-cleaner/pkg/envsync"
	"github.com/dalroot/muse-cleaner/pkg/proxy"
)

// Event is one AutoFix progress update. State: run, ok, fail or info.
type Event struct {
	Index  int    `json:"index"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

// Steps are the AutoFix stages, in order.
var Steps = []string{
	"Find Muse and close it",
	"Detect VPN or local proxy",
	"Doctor: Muse endpoints",
	"Exit guard: launched-market exit",
	"Fence: self-test before launch",
	"Apply system proxy (atomic)",
	"Launch Muse with the exit's time zone and region",
	"Verify live connections",
}

// AutoFix runs the whole sequence. Any failure undoes what was applied, and
// Muse is never left running unverified or, in proxy mode, unfenced.
func AutoFix(progress func(Event)) (verdict string, sess *Session, err error) {
	step := 0
	emit := func(state, format string, args ...any) {
		d := fmt.Sprintf(format, args...)
		if state != "run" {
			Logf("[%d/%d] %s %s: %s", step, len(Steps), Steps[step-1], strings.ToUpper(state), d)
		}
		progress(Event{step, state, d})
	}
	next := func() { step++; emit("run", "") }
	Logf("=== AutoFix (macOS) ===")

	var app *App
	proxyApplied, launched := false, false
	fail := func(verdict string, cause error) (string, *Session, error) {
		emit("fail", "%v", cause)
		if launched {
			if err := app.kill(); err != nil {
				emit("info", "rollback: closing Muse failed: %v", err)
			} else {
				emit("info", "rollback: Muse closed")
			}
		}
		if proxyApplied {
			if _, err := RestoreSystemProxy(); err != nil {
				emit("info", "rollback: system proxy restore failed: %v; press Rollback to retry", err)
			} else {
				emit("info", "rollback: system proxy restored")
			}
		}
		return "NOT FIXED: " + verdict, nil, cause
	}

	next()
	if app, err = FindApp(); err != nil {
		return fail("Muse is not installed or was not recognized.", err)
	}
	if err := app.Close(); err != nil {
		return fail("Muse would not close.", err)
	}
	emit("ok", "%s, version %s (%s); not running", app.Path, app.Version, app.BundleID)

	next()
	proxy.ClearDetectCache()
	proxyURL, hostPort := "", ""
	if found := proxy.DetectLocalProxies(400 * time.Millisecond); len(found) > 0 {
		proxyURL = found[0].URL()
		u, err := url.Parse(proxyURL)
		if err != nil {
			return fail("invalid proxy address.", err)
		}
		hostPort = u.Host
		emit("ok", "%s (%s, via %s)", proxyURL, found[0].Label, found[0].Source)
	} else if tuns := proxy.DetectTUNAdapters(); len(tuns) > 0 {
		emit("ok", "no local proxy; all traffic is routed into the VPN tunnel %s", tuns[0].Name)
	} else {
		return fail("no VPN or proxy detected.", errors.New("start your VPN or proxy client, then run AutoFix again"))
	}
	tun := proxyURL == ""

	next()
	bad := 0
	for _, ep := range probe(proxyURL) {
		if ep.Class == "fail" {
			bad++
			emit("info", "%s unreachable: %s%s", ep.URL, ep.Error, ep.Note)
		}
	}
	// As on Windows this is informative; the exit guard decides.
	emit("ok", "%d of %d endpoints reachable", len(doctor.DefaultEndpoints)-bad, len(doctor.DefaultEndpoints))

	next()
	geo, err := exitGeo(proxyURL)
	if err != nil {
		return fail("the VPN exit could not be verified; Muse not launched.", err)
	}
	if !envsync.IsLaunchedMarket(geo.CountryCode) {
		return fail("choose another VPN server country.", fmt.Errorf("exit country %s is not a launched Muse market (list of %s)", geo.CountryCode, envsync.AllowlistDate))
	}
	if geo.IANATimezone == "" || geo.Locale == "" {
		return fail("the exit's region is incomplete; Muse not launched.", fmt.Errorf("no time zone or locale for %s", geo.CountryCode))
	}
	if !tun {
		if err := envsync.ProbeMetaThroughProxy(proxyURL); err != nil {
			return fail("Meta is unreachable through the proxy; Muse not launched.", err)
		}
	}
	emit("ok", "%s (%s, %s; two sources agree: %v)", geo.IP, geo.Country, geo.CountryCode, geo.Consensus)

	next()
	if tun {
		emit("ok", "TUN mode: no fence; Muse is closed if the tunnel route disappears while this app is open")
	} else {
		if app.Sandboxed {
			return fail("this Muse build cannot be fenced; not launched.", errors.New("Muse uses the macOS App Sandbox, which cannot be nested inside the fence; use a TUN-mode VPN instead"))
		}
		if err := VerifyFence(hostPort); err != nil {
			return fail("the fence does not hold; Muse not launched.", err)
		}
		emit("ok", "direct TCP, UDP and DNS are refused by the kernel; the local proxy is reachable")
	}

	next()
	if tun {
		emit("ok", "TUN mode: system proxy left untouched")
	} else {
		if err := ApplySystemProxy(proxyURL); err != nil {
			return fail("system proxy could not be applied.", err)
		}
		proxyApplied = true
		emit("ok", "applied to every active network service and read back")
	}

	next()
	procs, err := listProcesses()
	if err != nil {
		return fail("process list unavailable.", err)
	}
	s := Session{AppPath: app.Path, ProxyPort: portOf(hostPort), TUN: tun, WebKitBefore: webKitPIDs(procs)}
	if err := writeState(sessionFile, s); err != nil {
		return fail("session could not be recorded.", err)
	}
	launched = true
	if err := app.launch(proxyURL, geo.IANATimezone, geo.Locale); err != nil {
		return fail("Muse did not start.", err)
	}
	emit("ok", "started with time zone %s, region %s", geo.IANATimezone, geo.Locale)

	next()
	audit, err := pollAudit(s, 20*time.Second)
	if err != nil {
		return fail("connections could not be audited; Muse closed.", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(audit.Format(tun)), "\n") {
		emit("info", "%s", line)
	}
	switch {
	case audit.Processes == 0:
		return fail("Muse closed itself during verification.", errors.New("Muse is no longer running"))
	case tun:
		emit("ok", "Muse is running through the tunnel")
		return fmt.Sprintf("ALL GOOD (TUN): Muse is running through the VPN tunnel, exit %s.", geo.CountryCode), &s, nil
	case len(audit.Bypass) > 0:
		return fail("direct connections were detected; Muse closed.", fmt.Errorf("%d bypass connection(s)", len(audit.Bypass)))
	case len(audit.Proxied) > 0:
		emit("ok", "%d proxied, 0 direct", len(audit.Proxied))
		return fmt.Sprintf("ALL GOOD: Muse uses the local proxy only, exit %s.", geo.CountryCode), &s, nil
	}
	emit("ok", "no external connections yet, 0 direct")
	return "RUNNING: no connections seen yet. Use Muse for a few seconds, then press Verify.", &s, nil
}

func probe(proxyURL string) []doctor.EndpointResult {
	if proxyURL == "" {
		return doctor.ProbeEndpointsDirect(doctor.DefaultEndpoints)
	}
	return doctor.ProbeEndpoints(doctor.DefaultEndpoints, proxyURL)
}

func exitGeo(proxyURL string) (*envsync.GeoProfile, error) {
	if proxyURL == "" {
		return envsync.DetectExitGeoDirect()
	}
	return envsync.DetectExitGeo(proxyURL)
}

func pollAudit(s Session, timeout time.Duration) (*Audit, error) {
	deadline := time.Now().Add(timeout)
	for {
		a, err := auditSession(s)
		if err != nil {
			return nil, err
		}
		if a.Processes == 0 || len(a.Bypass) > 0 || time.Now().After(deadline) {
			return a, nil
		}
		if len(a.Proxied) > 0 {
			time.Sleep(time.Second) // one more look, to catch stragglers
			return auditSession(s)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// Guard watches a launched Muse and closes it on the first direct
// connection, or in TUN mode as soon as the tunnel route is gone. It
// returns a message once Muse has ended, or "" if ctx was cancelled.
func Guard(ctx context.Context, s Session) string {
	app := &App{Path: s.AppPath}
	stop := func(reason string) string {
		msg := "GUARD: " + reason + "; Muse was closed."
		if err := app.kill(); err != nil {
			msg = fmt.Sprintf("GUARD: %s, and closing Muse failed: %v. Quit Muse now.", reason, err)
		}
		Logf("%s", msg)
		return msg
	}
	failures := 0
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ""
		case <-tick.C:
		}
		if s.TUN {
			if !app.IsRunning() {
				return "Muse has ended."
			}
			if len(proxy.DetectTUNAdapters()) == 0 {
				return stop("the VPN tunnel is down")
			}
			continue
		}
		a, err := auditSession(s)
		if err != nil {
			if failures++; failures >= 3 {
				return stop("connections can no longer be audited")
			}
			continue
		}
		failures = 0
		if a.Processes == 0 {
			return "Muse has ended. Press Rollback to restore your proxy settings."
		}
		if len(a.Bypass) > 0 {
			return stop(fmt.Sprintf("direct connection %s -> %s", a.Bypass[0].Process, a.Bypass[0].Remote))
		}
	}
}

// Rollback closes Muse first, because its web views would otherwise go
// direct once the system proxy is gone, then restores the proxy settings.
func Rollback() (string, error) {
	var s Session
	if readState(sessionFile, &s) == nil && s.AppPath != "" {
		if err := (&App{Path: s.AppPath}).Close(); err != nil {
			return "", fmt.Errorf("Muse would not close, nothing was changed: %w", err)
		}
	}
	restored, err := RestoreSystemProxy()
	if err != nil {
		return "", fmt.Errorf("system proxy restore: %w", err)
	}
	_ = removeState(sessionFile)
	Logf("rollback done (proxy restored: %v)", restored)
	if !restored {
		return "Nothing to restore: no saved proxy settings.", nil
	}
	return "Original proxy settings restored. The fence ended together with Muse.", nil
}

// Status is the one-look state for UI headers.
type Status struct {
	Proxy   string `json:"proxy"`
	App     string `json:"app"`
	AppErr  string `json:"appErr"`
	Running bool   `json:"running"`
	Applied bool   `json:"applied"` // system proxy currently managed
}

// GetStatus gathers Status; proxy detection is cached for 30 seconds.
func GetStatus() Status {
	var st Status
	if app, err := FindApp(); err != nil {
		st.AppErr = err.Error()
	} else {
		st.App, st.Running = app.Version, app.IsRunning()
	}
	if found := proxy.DetectLocalProxies(400 * time.Millisecond); len(found) > 0 {
		st.Proxy = found[0].URL()
	} else if tuns := proxy.DetectTUNAdapters(); len(tuns) > 0 {
		st.Proxy = "TUN " + tuns[0].Name
	}
	var saved []serviceProxy
	st.Applied = readState(proxyBackupFile, &saved) == nil
	return st
}

// Doctor runs read-only diagnostics. Without a VPN nothing is probed, so
// nothing leaves from the real IP.
func Doctor() string {
	var b strings.Builder
	line := func(mark, format string, args ...any) {
		fmt.Fprintf(&b, "[%s] %s\n", mark, fmt.Sprintf(format, args...))
	}
	app, err := FindApp()
	if err != nil {
		line("FAIL", "Muse: %v", err)
	} else {
		line("OK", "Muse %s (%s) at %s, running: %v", app.Version, app.BundleID, app.Path, app.IsRunning())
		if app.Sandboxed {
			line("WARN", "Muse uses the App Sandbox: the fence cannot wrap it, only TUN mode will work")
		}
		if app.Chromium {
			line("WARN", "Muse embeds Chromium, whose own sandbox may refuse to start inside the fence")
		}
	}
	proxy.ClearDetectCache()
	proxyURL := ""
	found := proxy.DetectLocalProxies(400 * time.Millisecond)
	for _, p := range found {
		line("OK", "Local proxy: %s (%s)", p.URL(), p.Label)
	}
	tuns := proxy.DetectTUNAdapters()
	for _, t := range tuns {
		line("OK", "VPN tunnel carries all traffic: %s", t.Name)
	}
	if len(found) == 0 && len(tuns) == 0 {
		line("FAIL", "No VPN or local proxy; online checks skipped so nothing leaves from your real IP")
		return b.String()
	}
	if len(found) > 0 {
		proxyURL = found[0].URL()
		if u, err := url.Parse(proxyURL); err == nil {
			if err := VerifyFence(u.Host); err != nil {
				line("FAIL", "Fence: %v", err)
			} else {
				line("OK", "Fence self-test passed")
			}
		}
	}
	if geo, err := exitGeo(proxyURL); err != nil {
		line("FAIL", "Exit: %v", err)
	} else if envsync.IsLaunchedMarket(geo.CountryCode) {
		line("OK", "Exit: %s, %s (launched market)", geo.IP, geo.Country)
	} else {
		line("FAIL", "Exit: %s, %s (not a launched market)", geo.IP, geo.Country)
	}
	for _, ep := range probe(proxyURL) {
		switch {
		case ep.Error != "":
			line("FAIL", "%s: %s", ep.URL, ep.Error)
		case ep.Class == "ok":
			line("OK", "%s: HTTP %d", ep.URL, ep.StatusCode)
		case ep.Class == "fail":
			line("FAIL", "%s: HTTP %d %s", ep.URL, ep.StatusCode, ep.Note)
		default:
			line("WARN", "%s: HTTP %d %s", ep.URL, ep.StatusCode, ep.Note)
		}
	}
	return b.String()
}
