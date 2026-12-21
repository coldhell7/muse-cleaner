package doctor

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dalroot/muse-cleaner/pkg/cleaner"
	"github.com/dalroot/muse-cleaner/pkg/proxy"
	"github.com/dalroot/muse-cleaner/pkg/win32"
)

// PackageInfo holds installed Facebook.Muse MSIX metadata.
type PackageInfo struct {
	Installed       bool
	PackageFullName string
	Version         string
	Status          string
	InstallLocation string
}

// EndpointResult holds the connectivity check result for a single Meta/Muse URL.
// Class: "ok" (reachable), "flagged" (reachable but notable, e.g. 405),
// "fail" (blocked/unreachable, incl. 403/451 and block-page markers).
type EndpointResult struct {
	URL        string
	StatusCode int
	Latency    time.Duration
	Error      string
	Class      string
	Note       string
}

// Report aggregates all diagnostic checks for Muse.
type Report struct {
	Package         PackageInfo
	DataDir         string
	WebView2Found   bool
	WebView2Version string
	LocalProxies    []proxy.DetectedProxy
	TUNAdapters     []proxy.TUNAdapter
	ActiveProxyUsed string
	DirectProbe     bool
	ProbeSkipped    string
	EndpointResults []EndpointResult
	MuseRunning     bool
	FunnelState     string
	WERFenceActive  bool
}

var defaultEndpoints = []string{
	"https://muse.ai",
	"https://auth.meta.com",
	"https://auth.muse.ai",
	"https://api.meta.ai/metaconfig/exposure",
	"https://agent.meta.ai",
	"https://hatch-api.meta.ai",
}

// blockMarkers are substrings that mark a geo-block / refusal page body.
var blockMarkers = []string{
	"not available in your region",
	"not available in your country",
	"unsupported region",
	"service is not available",
	"access denied",
}

// Run executes read-only diagnostics on the local Muse installation, proxies, and Meta endpoints.
// Endpoint probes are fail-closed: with no local proxy they are skipped
// unless allowDirect is set, in which case they leave from the real IP and
// the caller must have warned the user.
func Run(probeEndpoints, allowDirect bool) *Report {
	rep := &Report{
		Package:     InspectPackage(),
		MuseRunning: IsMuseRunning(),
	}
	if dirs := cleaner.MusePackageDataPaths(); len(dirs) > 0 {
		rep.DataDir = dirs[0]
	}
	rep.WebView2Found, rep.WebView2Version = proxy.WebView2Version()
	rep.LocalProxies = proxy.DetectLocalProxies(250 * time.Millisecond)
	rep.TUNAdapters = proxy.DetectTUNAdapters()
	// Unified proxy choice: same selection launch/AutoFix use (detected[0]).
	if len(rep.LocalProxies) > 0 {
		rep.ActiveProxyUsed = rep.LocalProxies[0].URL()
	}
	rep.FunnelState = ReadFunnelState(rep.DataDir)
	rep.WERFenceActive = proxy.WERFenceActive()
	if probeEndpoints {
		switch {
		case rep.ActiveProxyUsed != "":
			rep.EndpointResults = ProbeEndpoints(defaultEndpoints, rep.ActiveProxyUsed)
		case allowDirect:
			rep.DirectProbe = true
			rep.EndpointResults = ProbeEndpointsDirect(defaultEndpoints)
		default:
			rep.ProbeSkipped = "no local proxy detected; endpoint probes skipped so nothing leaves from the real IP (pass --allow-direct to probe directly)"
			for _, ep := range defaultEndpoints {
				rep.EndpointResults = append(rep.EndpointResults, EndpointResult{URL: ep, Class: "skipped", Note: "no local proxy; not probed directly"})
			}
		}
	}
	return rep
}

// InspectPackage reads Facebook.Muse package metadata from the registry.
func InspectPackage() PackageInfo {
	fullName, loc, err := proxy.FindMusePackage()
	if err != nil {
		return PackageInfo{}
	}
	version := ""
	// Facebook.Muse_<version>_x64__<publisher>
	parts := strings.Split(fullName, "_")
	if len(parts) >= 2 {
		version = parts[1]
	}
	status := "Ok"
	if _, err := os.Stat(filepath.Join(loc, "Muse.Root.exe")); err != nil {
		status = "MissingExe"
	}
	return PackageInfo{
		Installed:       true,
		PackageFullName: fullName,
		Version:         version,
		Status:          status,
		InstallLocation: loc,
	}
}

// DetectWebView2Runtime checks the Evergreen WebView2 Runtime (registry).
func DetectWebView2Runtime() (bool, string) {
	return proxy.WebView2Version()
}

// IsMuseRunning checks if Muse.Root.exe is currently running.
func IsMuseRunning() bool {
	return win32.IsImageRunning("Muse.Root.exe")
}

// ReadFunnelState reads onboarding-funnel.json (when present) and extracts
// the VM lease state so Doctor can report the real login gate honestly.
func ReadFunnelState(dataDir string) string {
	if dataDir == "" {
		return ""
	}
	candidates := []string{
		filepath.Join(dataDir, "LocalState", "auth", "onboarding-funnel.json"),
		filepath.Join(dataDir, "LocalState", "onboarding-funnel.json"),
	}
	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var raw map[string]any
		if err := json.Unmarshal(data, &raw); err != nil {
			return "onboarding-funnel.json present but unreadable"
		}
		var hits []string
		var walk func(prefix string, v any)
		walk = func(prefix string, v any) {
			switch t := v.(type) {
			case map[string]any:
				for k, sub := range t {
					walk(prefix+k+".", sub)
				}
			case string:
				lower := strings.ToLower(prefix)
				if strings.Contains(lower, "vm_lease") || strings.Contains(lower, "vmlease") || strings.Contains(lower, "lease") {
					hits = append(hits, strings.TrimSuffix(prefix, ".")+"="+t)
				}
			}
		}
		walk("", raw)
		if len(hits) == 0 {
			return "onboarding-funnel.json present; no vm_lease field found"
		}
		return strings.Join(hits, "; ")
	}
	return ""
}

// ProbeEndpoints probes all endpoints in parallel through proxyURL. An
// invalid proxy fails every probe; it never falls back to a direct probe.
func ProbeEndpoints(endpoints []string, proxyURL string) []EndpointResult {
	transport, err := proxy.HTTPTransportForProxy(proxyURL)
	if err != nil {
		results := make([]EndpointResult, len(endpoints))
		for i, ep := range endpoints {
			results[i] = EndpointResult{URL: ep, Error: err.Error(), Class: "fail"}
		}
		return results
	}
	return probeEndpointsWithTransport(endpoints, transport)
}

// ProbeEndpointsDirect probes all endpoints directly, without a proxy. Only
// for explicit --allow-direct opt-ins; probes leave from the real IP.
func ProbeEndpointsDirect(endpoints []string) []EndpointResult {
	return probeEndpointsWithTransport(endpoints, proxy.DirectTransport())
}

func probeEndpointsWithTransport(endpoints []string, transport *http.Transport) []EndpointResult {
	results := make([]EndpointResult, len(endpoints))
	var wg sync.WaitGroup
	for i, ep := range endpoints {
		wg.Add(1)
		go func(idx int, target string) {
			defer wg.Done()
			results[idx] = probeWithTransport(target, transport)
		}(i, ep)
	}
	wg.Wait()
	return results
}

// ProbeEndpoint checks HTTP reachability and latency to a target URL
// through proxyURL. An invalid proxy fails the probe; never direct.
func ProbeEndpoint(targetURL string, proxyURL string) EndpointResult {
	transport, err := proxy.HTTPTransportForProxy(proxyURL)
	if err != nil {
		return EndpointResult{URL: targetURL, Error: err.Error(), Class: "fail"}
	}
	return probeWithTransport(targetURL, transport)
}

func probeWithTransport(targetURL string, transport *http.Transport) EndpointResult {
	client := &http.Client{
		Timeout:   6 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	method := http.MethodHead
	if targetURL == "https://muse.ai" {
		method = http.MethodGet // body needed for block-page detection
	}
	start := time.Now()
	req, err := http.NewRequest(method, targetURL, nil)
	if err != nil {
		return EndpointResult{URL: targetURL, Error: err.Error(), Class: "fail"}
	}
	req.Header.Set("User-Agent", "MuseCleaner-Doctor/0.6")
	resp, err := client.Do(req)
	latency := time.Since(start)
	if err != nil {
		return EndpointResult{URL: targetURL, Latency: latency, Error: err.Error(), Class: "fail"}
	}
	defer resp.Body.Close()
	res := EndpointResult{URL: targetURL, StatusCode: resp.StatusCode, Latency: latency}
	switch {
	case resp.StatusCode == 451:
		res.Class = "fail"
		res.Note = "blocked response (451)"
	case resp.StatusCode == 403:
		res.Class = "flagged"
		res.Note = "reachable; access/auth restricted (403)"
	case resp.StatusCode == 405:
		res.Class = "flagged"
		res.Note = "reachable; method not allowed on this endpoint"
	case resp.StatusCode >= 200 && resp.StatusCode < 400:
		res.Class = "ok"
	default:
		res.Class = "flagged"
		res.Note = fmt.Sprintf("unexpected status %d", resp.StatusCode)
	}
	if method == http.MethodGet {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		lower := strings.ToLower(string(body))
		for _, marker := range blockMarkers {
			if strings.Contains(lower, marker) {
				res.Class = "fail"
				res.Note = "block-page marker in body: " + marker
				break
			}
		}
	}
	return res
}

// FormatReport renders a human-readable diagnostic summary.
func FormatReport(r *Report) string {
	var sb strings.Builder
	sb.WriteString("=== Muse Cleaner Doctor ===\n")
	if r.Package.Installed {
		sb.WriteString(fmt.Sprintf("[OK] Package: %s (v%s, Status: %s)\n", r.Package.PackageFullName, r.Package.Version, r.Package.Status))
		sb.WriteString(fmt.Sprintf("     InstallLocation: %s\n", r.Package.InstallLocation))
	} else {
		sb.WriteString("[FAIL] Facebook.Muse MSIX package not found\n")
	}
	if r.DataDir != "" {
		sb.WriteString(fmt.Sprintf("[OK] DataDir: %s\n", r.DataDir))
	} else {
		sb.WriteString("[WARN] DataDir: not created yet\n")
	}
	if r.WebView2Found {
		sb.WriteString(fmt.Sprintf("[OK] WebView2 Runtime: %s\n", r.WebView2Version))
	} else {
		sb.WriteString("[FAIL] WebView2 Runtime not detected\n")
	}
	if r.MuseRunning {
		sb.WriteString("[INFO] Process: Muse.Root.exe is RUNNING\n")
	} else {
		sb.WriteString("[INFO] Process: Muse.Root.exe is idle\n")
	}
	if len(r.LocalProxies) > 0 {
		sb.WriteString("[OK] Local Proxies Detected:\n")
		for _, p := range r.LocalProxies {
			sb.WriteString(fmt.Sprintf("     - %s (%s)\n", p.URL(), p.Label))
		}
	} else {
		sb.WriteString("[WARN] No working local proxy detected from any client (env, system proxy, WinHTTP, listeners all probed)\n")
	}
	for _, tun := range r.TUNAdapters {
		sb.WriteString(fmt.Sprintf("[INFO] TUN VPN adapter: %s (MTU %d); route-level capture, no local proxy needed\n", tun.Name, tun.MTU))
	}
	if r.ProbeSkipped != "" {
		sb.WriteString(fmt.Sprintf("[WARN] Endpoint probes skipped: %s\n", r.ProbeSkipped))
	}
	if len(r.EndpointResults) > 0 {
		via := r.ActiveProxyUsed
		if r.DirectProbe {
			via = "DIRECT (--allow-direct; real IP)"
		}
		sb.WriteString(fmt.Sprintf("Endpoint Probes (proxy=%s):\n", via))
		for _, ep := range r.EndpointResults {
			switch {
			case ep.Class == "skipped":
				sb.WriteString(fmt.Sprintf("  [SKIP] %s -> %s\n", ep.URL, ep.Note))
			case ep.Error != "":
				sb.WriteString(fmt.Sprintf("  [FAIL] %s -> %s (%s)\n", ep.URL, ep.Error, ep.Latency.Round(time.Millisecond)))
			case ep.Class == "fail":
				sb.WriteString(fmt.Sprintf("  [FAIL] %s -> HTTP %d (%s) %s\n", ep.URL, ep.StatusCode, ep.Latency.Round(time.Millisecond), ep.Note))
			case ep.Class == "flagged":
				sb.WriteString(fmt.Sprintf("  [WARN] %s -> HTTP %d (%s) %s\n", ep.URL, ep.StatusCode, ep.Latency.Round(time.Millisecond), ep.Note))
			default:
				sb.WriteString(fmt.Sprintf("  [OK]   %s -> HTTP %d (%s)\n", ep.URL, ep.StatusCode, ep.Latency.Round(time.Millisecond)))
			}
		}
	}
	if r.FunnelState != "" {
		sb.WriteString(fmt.Sprintf("[INFO] VM lease funnel: %s\n", r.FunnelState))
		sb.WriteString("       Note: a server-side fetch_vms refusal is not fixable locally; the Decide patch only aligns the CVM rollout flag.\n")
	}
	if r.WERFenceActive {
		sb.WriteString("[OK] WER fence: ON (crash dumps cannot leave directly)\n")
	} else {
		sb.WriteString("[INFO] WER fence: OFF (Windows Error Reporting can upload Muse crash dumps directly; enable with `proxy wer on`)\n")
	}
	return sb.String()
}
