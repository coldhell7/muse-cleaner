package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/dalroot/muse-cleaner/pkg/doctor"
	"github.com/dalroot/muse-cleaner/pkg/envsync"
	"github.com/dalroot/muse-cleaner/pkg/patcher"
	"github.com/dalroot/muse-cleaner/pkg/proxy"
	"github.com/dalroot/muse-cleaner/pkg/report"
)

// buildSupportReport runs the full diagnostics (Doctor + proxy/TUN +
// exit geo + patch/fence state + connection audit + recent run log),
// derives plain-language findings, and returns the sanitized report.
// Nothing is probed directly: endpoint and geo checks go through the
// detected proxy, or through the TUN exit when no proxy exists.
func buildSupportReport() (string, []string) {
	var b strings.Builder
	var findings []string
	fmt.Fprintf(&b, "=== Muse Cleaner support report ===\n")
	fmt.Fprintf(&b, "generated: %s\n", time.Now().Format("2006-01-02 15:04:05 -0700"))
	fmt.Fprintf(&b, "muse-cleaner: v%s (%s/%s, %s)\n", Version, runtime.GOOS, runtime.GOARCH, runtime.Version())
	fmt.Fprintf(&b, "privacy: paths, username, computer name, e-mails, IPs, MACs, UUIDs and tokens are redacted automatically.\n\n")

	rep := doctor.Run(true, false)
	b.WriteString("--- Doctor ---\n")
	b.WriteString(doctor.FormatReport(rep))
	if rep.Package.PackageFullName == "" {
		findings = append(findings, "Muse package not found: install Muse first, then run AutoFix.")
	}
	for _, ep := range rep.EndpointResults {
		if ep.Error != "" || ep.Class == "fail" {
			findings = append(findings, fmt.Sprintf("Endpoint %s failing (%s %s): VPN exit may be blocked or split-tunneled.", ep.URL, ep.Class, ep.Error))
		}
	}
	if !rep.WERFenceActive {
		findings = append(findings, "WER fence is OFF: Windows Error Reporting could upload Muse crash dumps directly, outside the proxy. Enable it with `proxy wer on`.")
	}
	if rep.ProbeSkipped != "" {
		findings = append(findings, "No working local proxy and no TUN exit verified: start your VPN/proxy client (any client) and run AutoFix.")
	}

	b.WriteString("\n--- VPN / proxy ---\n")
	detected := proxy.DetectLocalProxies(250 * time.Millisecond)
	tuns := proxy.DetectTUNAdapters()
	proxyURL := ""
	if len(detected) > 0 {
		proxyURL = detected[0].URL()
		for _, p := range detected {
			fmt.Fprintf(&b, "proxy: %s (%s)\n", p.URL(), p.Label)
		}
	} else {
		b.WriteString("proxy: none detected (env, system proxy, WinHTTP and all loopback listeners probed)\n")
	}
	for _, tun := range tuns {
		fmt.Fprintf(&b, "tun adapter: %s (MTU %d)\n", tun.Name, tun.MTU)
	}
	if len(detected) == 0 && len(tuns) == 0 {
		findings = append(findings, "No VPN/proxy detected at all: no local proxy answered a SOCKS5/HTTP probe and no TUN adapter is up.")
	}

	b.WriteString("\n--- Exit ---\n")
	var geo *envsync.GeoProfile
	var geoErr error
	switch {
	case proxyURL != "":
		geo, geoErr = envsync.DetectExitGeo(proxyURL)
	case len(tuns) > 0:
		geo, geoErr = envsync.DetectExitGeoDirect()
	default:
		geoErr = fmt.Errorf("not checked: no proxy or TUN to check through")
	}
	if geoErr != nil {
		fmt.Fprintf(&b, "exit lookup failed: %v\n", geoErr)
		findings = append(findings, "Exit country could not be verified; AutoFix will refuse to launch until it can.")
	} else {
		fmt.Fprintf(&b, "exit: %s (%s / %s, source %s, consensus %v)\n", geo.IP, geo.Country, geo.CountryCode, geo.Source, geo.Consensus)
		fmt.Fprintf(&b, "env target: timezone %s, locale %s, GeoID %d\n", geo.WindowsTimezone, geo.Locale, geo.GeoID)
		if !envsync.IsLaunchedMarket(geo.CountryCode) {
			findings = append(findings, fmt.Sprintf("VPN exit country %s is not a launched Muse market (allowlist %s): change the VPN server country, then run AutoFix.", geo.CountryCode, envsync.AllowlistDate))
		}
		if proxyURL != "" {
			if err := envsync.ProbeMetaThroughProxy(proxyURL); err != nil {
				fmt.Fprintf(&b, "split-tunnel check: FAILED (%v)\n", err)
				findings = append(findings, "Meta is unreachable through the proxy while geo works: split tunneling or the exit is blocked by Meta.")
			} else {
				b.WriteString("split-tunnel check: OK (Meta reachable through the proxy)\n")
			}
		}
	}

	b.WriteString("\n--- Patch / fence / connections ---\n")
	if loc, err := proxy.FindMuseInstallLocation(); err == nil {
		fmt.Fprintf(&b, "install location: %s\n", loc)
		if patcher.IsUnpackedPatched(loc) {
			b.WriteString("patch state: applied (all gate/telemetry methods patched)\n")
		} else {
			b.WriteString("patch state: NOT fully applied\n")
			findings = append(findings, "Gate patch is not fully applied: run Patch (or AutoFix) on the current Muse version.")
		}
	} else {
		fmt.Fprintf(&b, "install location: not found (%v)\n", err)
	}
	fmt.Fprintf(&b, "firewall fence: %s\n", proxy.ForceProxyStatus())
	if audit, err := proxy.VerifyConnections(proxyPortFromURL(proxyURL)); err == nil {
		b.WriteString(proxy.FormatVerifyReport(audit))
		if !strings.HasSuffix(b.String(), "\n") {
			b.WriteString("\n")
		}
		if len(audit.Bypass) > 0 && proxyURL != "" {
			findings = append(findings, fmt.Sprintf("%d Muse connection(s) bypass the proxy: run AutoFix to re-fence.", len(audit.Bypass)))
		}
		if len(audit.UDP) > 0 && proxyURL != "" {
			findings = append(findings, "Muse has UDP sockets (WebRTC voice): UDP needs a TUN-mode VPN, a local proxy cannot carry it.")
		}
	} else {
		fmt.Fprintf(&b, "connection audit failed: %v\n", err)
	}

	b.WriteString("\n--- Recent run log (tail) ---\n")
	if data, err := os.ReadFile(runLogPath()); err == nil {
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		if len(lines) > 60 {
			lines = lines[len(lines)-60:]
		}
		b.WriteString(strings.Join(lines, "\n") + "\n")
	} else {
		b.WriteString("(no run log yet)\n")
	}

	if len(findings) == 0 {
		findings = append(findings, "No problem found by the automatic checks. If Muse still refuses, the gate is likely account-side (account country/history, age or payment verification) or the exit IP range is rejected by Meta; try another exit country/server.")
	}
	var head strings.Builder
	head.WriteString("--- Findings (automatic troubleshooting) ---\n")
	for i, f := range findings {
		fmt.Fprintf(&head, "%d. %s\n", i+1, f)
	}
	head.WriteString("\n")
	full := head.String() + b.String()
	return report.Redact(full), findings
}

// runReportCommand implements: report [--copy] [--open] [--out path]
// Default: print the sanitized report. --copy also puts it on the
// clipboard; --open saves it to a file and opens it.
func runReportCommand(args []string) int {
	copyIt, openIt := false, false
	out := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--copy":
			copyIt = true
		case "--open":
			openIt = true
		case "--out":
			if i+1 < len(args) {
				i++
				out = args[i]
			}
		}
	}
	text, _ := buildSupportReport()
	fmt.Println(text)
	if copyIt {
		if err := report.CopyToClipboard(text); err != nil {
			fmt.Println("clipboard copy failed:", err)
			return 1
		}
		fmt.Println("[report copied to clipboard]")
	}
	if out != "" {
		if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
			fmt.Println("write failed:", err)
			return 1
		}
		fmt.Println("[report saved to", out+"]")
	}
	if openIt {
		path, err := report.Save(text)
		if err != nil {
			fmt.Println("save failed:", err)
			return 1
		}
		fmt.Println("[report saved to", path+"]")
		if err := report.OpenFile(path); err != nil {
			fmt.Println("open failed:", err)
			return 1
		}
	}
	return 0
}
