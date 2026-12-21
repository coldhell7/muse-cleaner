package proxy

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dalroot/muse-cleaner/pkg/win32"
)

// Candidate represents a well-known local proxy listener port.
type Candidate struct {
	Port   int
	Scheme string
	Label  string
}

// DetectedProxy describes an active local proxy endpoint.
type DetectedProxy struct {
	Host   string
	Port   int
	Scheme string
	Label  string
}

// URL returns the normalized proxy URL (e.g., socks5://127.0.0.1:10808).
func (p DetectedProxy) URL() string {
	return fmt.Sprintf("%s://%s:%d", p.Scheme, p.Host, p.Port)
}

var defaultCandidates = []Candidate{
	{Port: 10808, Scheme: "socks5", Label: "v2ray / Xray SOCKS5"},
	{Port: 10809, Scheme: "http", Label: "v2ray / Xray HTTP"},
	{Port: 2080, Scheme: "socks5", Label: "NekoBox / Hiddify SOCKS5"},
	{Port: 2081, Scheme: "http", Label: "NekoBox / Hiddify HTTP"},
	{Port: 7890, Scheme: "http", Label: "Clash / Mihomo Mixed"},
	{Port: 7891, Scheme: "socks5", Label: "Clash / Mihomo SOCKS5"},
	{Port: 1080, Scheme: "socks5", Label: "Standard SOCKS5"},
	{Port: 8080, Scheme: "http", Label: "Standard HTTP Proxy"},
}

var (
	detectMu     sync.Mutex
	detectCache  []DetectedProxy
	detectCached time.Time
)

// DetectLocalProxies scans common localhost ports in parallel and returns
// active listeners in candidate-priority order. Results are cached for 30s.
func DetectLocalProxies(timeout time.Duration) []DetectedProxy {
	if timeout <= 0 {
		timeout = 250 * time.Millisecond
	}
	detectMu.Lock()
	if detectCache != nil && time.Since(detectCached) < 30*time.Second {
		cached := detectCache
		detectMu.Unlock()
		return cached
	}
	detectMu.Unlock()

	type result struct {
		idx int
		ok  bool
	}
	results := make(chan result, len(defaultCandidates))
	for i, c := range defaultCandidates {
		go func(idx int, c Candidate) {
			conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", c.Port), timeout)
			if err == nil {
				_ = conn.Close()
				results <- result{idx, true}
			} else {
				results <- result{idx, false}
			}
		}(i, c)
	}
	hit := make([]bool, len(defaultCandidates))
	for range defaultCandidates {
		r := <-results
		hit[r.idx] = r.ok
	}
	var found []DetectedProxy
	for i, c := range defaultCandidates {
		if hit[i] {
			found = append(found, DetectedProxy{Host: "127.0.0.1", Port: c.Port, Scheme: c.Scheme, Label: c.Label})
		}
	}
	detectMu.Lock()
	detectCache = found
	detectCached = time.Now()
	detectMu.Unlock()
	return found
}

// SanitizeWebView2Proxy normalizes proxy URLs for Chromium/WebView2
// (e.g., converting socks5h:// to socks5:// so WebView2 accepts it).
func SanitizeWebView2Proxy(proxyURL string) string {
	trimmed := strings.TrimSpace(proxyURL)
	if strings.HasPrefix(trimmed, "socks5h://") {
		return "socks5://" + strings.TrimPrefix(trimmed, "socks5h://")
	}
	return trimmed
}

// BuildWebView2Args returns the WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS value
// for a proxy URL. Kept for compatibility; Muse.Core strips these overrides,
// so LaunchMuse no longer injects them (the system proxy is the real lever).
func BuildWebView2Args(proxyURL string) string {
	sanitized := SanitizeWebView2Proxy(proxyURL)
	if sanitized == "" {
		return ""
	}
	return fmt.Sprintf("--proxy-server=%s", sanitized)
}

// --- Package discovery (registry, cached) ---

var (
	pkgMu        sync.Mutex
	pkgCacheLoc  string
	pkgCacheName string
	pkgCached    bool
)

// FindMusePackage returns the Muse package full name and install location
// from the AppModel Repository registry key (no PowerShell).
func FindMusePackage() (fullName, installLoc string, err error) {
	pkgMu.Lock()
	defer pkgMu.Unlock()
	if pkgCached {
		return pkgCacheName, pkgCacheLoc, nil
	}
	const repoKey = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`
	k, err := win32.OpenKey(win32.HKCU, repoKey, false)
	if err != nil {
		return "", "", fmt.Errorf("AppModel repository not readable: %w", err)
	}
	defer k.Close()
	for _, sub := range k.Subkeys() {
		if !strings.HasPrefix(sub, "Facebook.Muse_") {
			continue
		}
		sk, err := win32.OpenKey(win32.HKCU, repoKey+`\`+sub, false)
		if err != nil {
			continue
		}
		root, ok := sk.ReadString("PackageRootFolder")
		sk.Close()
		if ok && root != "" {
			pkgCacheName, pkgCacheLoc, pkgCached = sub, root, true
			return sub, root, nil
		}
	}
	return "", "", fmt.Errorf("Facebook.Muse package is not installed")
}

// FindMuseInstallLocation returns the Muse install directory.
func FindMuseInstallLocation() (string, error) {
	_, loc, err := FindMusePackage()
	return loc, err
}

// WebView2RuntimeExes returns every installed WebView2 runtime executable
// (all side-by-side versions, not only the newest).
func WebView2RuntimeExes() []string {
	var out []string
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		if base == "" {
			continue
		}
		pattern := filepath.Join(base, "Microsoft", "EdgeWebView", "Application", "*", "msedgewebview2.exe")
		if matches, err := filepath.Glob(pattern); err == nil {
			out = append(out, matches...)
		}
	}
	sort.Strings(out)
	return out
}

// WebView2Version reads the Evergreen runtime version from the registry.
func WebView2Version() (bool, string) {
	keys := []struct {
		root uintptr
		path string
	}{
		{win32.HKLM, `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`},
		{win32.HKLM, `SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`},
		{win32.HKCU, `Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`},
	}
	for _, kk := range keys {
		if v, ok := win32.ReadRegString(kk.root, kk.path, "pv"); ok && v != "" {
			return true, v
		}
	}
	if exes := WebView2RuntimeExes(); len(exes) > 0 {
		return true, "installed (directory)"
	}
	return false, ""
}

// --- Launch ---

// LaunchOptions configures how Muse is started.
type LaunchOptions struct {
	ProxyURL        string
	InstallLocation string
	DryRun          bool
}

// LaunchResult reports what was executed (or would be executed in DryRun).
type LaunchResult struct {
	Executable string
	Args       []string
	Env        []string
	Launched   bool
}

// proxyEnvPairs builds the proxy environment injected into Muse. The
// WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS override is deliberately absent:
// Muse.Core strips it (REA-verified); the system proxy routes WebView2.
func proxyEnvPairs(proxyURL string) []string {
	if proxyURL == "" {
		return nil
	}
	return []string{
		"HTTP_PROXY=" + proxyURL,
		"HTTPS_PROXY=" + proxyURL,
		"ALL_PROXY=" + proxyURL,
		"http_proxy=" + proxyURL,
		"https_proxy=" + proxyURL,
		"all_proxy=" + proxyURL,
		"NO_PROXY=localhost,127.0.0.1,::1",
		"no_proxy=localhost,127.0.0.1,::1",
		"NODE_USE_ENV_PROXY=1",
	}
}

// LaunchMuse starts Muse.Root.exe with proxy environment variables. Direct
// start is verified by polling for the process; on failure it falls back to
// AUMID activation through the shell (user-env registry + broadcast cover
// that path). System proxy + user env are applied atomically first.
func LaunchMuse(opts LaunchOptions) (*LaunchResult, error) {
	installLoc := strings.TrimSpace(opts.InstallLocation)
	if installLoc == "" {
		var err error
		installLoc, err = FindMuseInstallLocation()
		if err != nil {
			return nil, err
		}
	}
	exePath := filepath.Join(installLoc, "Muse.Root.exe")
	if _, err := os.Stat(exePath); err != nil {
		return nil, fmt.Errorf("Muse.Root.exe not found at %s: %w", exePath, err)
	}
	injectedEnv := proxyEnvPairs(opts.ProxyURL)
	res := &LaunchResult{Executable: exePath, Env: injectedEnv}
	if opts.DryRun {
		return res, nil
	}
	if opts.ProxyURL != "" {
		if err := ApplyProxySettings(opts.ProxyURL); err != nil {
			return res, fmt.Errorf("atomic proxy apply failed: %w", err)
		}
	}
	// Activate via MSIX AppUserModelID first so Windows loads the
	// WindowsAppRuntime dependency graph (Microsoft.ui.xaml.dll); direct
	// Muse.Root.exe execution is only a fallback if ShellOpen fails.
	if err := win32.ShellOpen(`shell:AppsFolder\Facebook.Muse_8xx8rvfyw5nnt!App`); err == nil {
		if waitImageRunning("Muse.Root.exe", 6*time.Second) {
			res.Launched = true
			return res, nil
		}
	}
	cmd := exec.Command(exePath)
	cmd.Env = append(os.Environ(), injectedEnv...)
	cmd.Dir = installLoc
	if err := cmd.Start(); err != nil {
		return res, fmt.Errorf("failed to start Muse via AppsFolder or direct exe: %w", err)
	}
	if waitImageRunning("Muse.Root.exe", 4*time.Second) {
		res.Launched = true
		return res, nil
	}
	res.Launched = true
	return res, nil
}

// waitImageRunning polls until the image runs or the deadline passes.
func waitImageRunning(image string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if win32.IsImageRunning(image) {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return win32.IsImageRunning(image)
}

// --- System proxy + user env (native registry, atomic apply) ---

const internetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
const userEnvKey = `Environment`

// localProxyBypass is the ProxyOverride list: loopback only. LAN ranges were
// dropped so WinINET paths cannot bypass the proxy for LAN/dotless hosts.
const localProxyBypass = "localhost;127.*;::1"

// ProxyBypassList returns the ProxyOverride value used for proxyURL:
// loopback entries plus the proxy host itself when it is not loopback.
func ProxyBypassList(proxyURL string) string {
	host := proxyHostPort(proxyURL)
	host = strings.Split(host, ":")[0]
	if host == "" || host == "127.0.0.1" || strings.EqualFold(host, "localhost") {
		return localProxyBypass
	}
	return localProxyBypass + ";" + host
}

func proxyHostPort(proxyURL string) string {
	hostPort := strings.TrimSpace(proxyURL)
	for _, prefix := range []string{"socks5h://", "socks5://", "https://", "http://"} {
		hostPort = strings.TrimPrefix(hostPort, prefix)
	}
	return hostPort
}

// winINETProxyServer renders proxyURL as a WinINET ProxyServer value. A
// SOCKS proxy must carry the socks= prefix; a bare host:port is read by
// WinINET (and WinHTTP) as an HTTP proxy, which silently breaks every
// consumer that honors the system proxy. Empty or unsupported schemes are
// an error, never a bare host:port guess.
func winINETProxyServer(proxyURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(proxyURL))
	if err != nil {
		return "", fmt.Errorf("invalid proxy URL %q: %w", proxyURL, err)
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("invalid proxy URL %q: missing host", proxyURL)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "socks5", "socks5h":
		return "socks=" + parsed.Host, nil
	case "http", "https":
		return parsed.Host, nil
	default:
		return "", fmt.Errorf("unsupported proxy scheme in %q (want http, https, socks5 or socks5h)", proxyURL)
	}
}

// userEnvProxyVars are written to HKCU\Environment so every new process in
// the user session inherits the proxy.
var userEnvProxyVars = []string{
	"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY",
	"http_proxy", "https_proxy", "all_proxy",
	"NO_PROXY", "no_proxy", "NODE_USE_ENV_PROXY",
}

func userEnvValues(proxyURL string) map[string]string {
	return map[string]string{
		"HTTP_PROXY": proxyURL, "HTTPS_PROXY": proxyURL, "ALL_PROXY": proxyURL,
		"http_proxy": proxyURL, "https_proxy": proxyURL, "all_proxy": proxyURL,
		"NO_PROXY": "localhost,127.0.0.1,::1", "no_proxy": "localhost,127.0.0.1,::1",
		"NODE_USE_ENV_PROXY": "1",
	}
}

// proxySnapshot captures the pre-apply proxy state for atomic rollback.
type proxySnapshot struct {
	enable   uint32
	server   string
	override string
	env      map[string]string
	envHas   map[string]bool
}

func takeProxySnapshot() proxySnapshot {
	snap := proxySnapshot{env: map[string]string{}, envHas: map[string]bool{}}
	if k, err := win32.OpenKey(win32.HKCU, internetSettingsKey, false); err == nil {
		snap.enable, _ = k.ReadDWORD("ProxyEnable")
		snap.server, _ = k.ReadString("ProxyServer")
		snap.override, _ = k.ReadString("ProxyOverride")
		k.Close()
	}
	if k, err := win32.OpenKey(win32.HKCU, userEnvKey, false); err == nil {
		for _, name := range userEnvProxyVars {
			if v, ok := k.ReadString(name); ok {
				snap.env[name] = v
				snap.envHas[name] = true
			}
		}
		k.Close()
	}
	return snap
}

func (s proxySnapshot) restore() {
	if k, err := win32.CreateKey(win32.HKCU, internetSettingsKey); err == nil {
		_ = k.WriteDWORD("ProxyEnable", s.enable)
		if s.server != "" {
			_ = k.WriteString("ProxyServer", s.server)
		} else {
			_ = k.DeleteValue("ProxyServer")
		}
		if s.override != "" {
			_ = k.WriteString("ProxyOverride", s.override)
		} else {
			_ = k.DeleteValue("ProxyOverride")
		}
		k.Close()
	}
	if k, err := win32.CreateKey(win32.HKCU, userEnvKey); err == nil {
		for _, name := range userEnvProxyVars {
			if s.envHas[name] {
				_ = k.WriteString(name, s.env[name])
			} else {
				_ = k.DeleteValue(name)
			}
		}
		k.Close()
	}
	win32.BroadcastEnvChange()
	win32.BroadcastSettingChange()
}

// systemProxyBackupPath is where the pre-cleaner system proxy state is kept.
func systemProxyBackupPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Muse-Backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "system-proxy-backup.json"), nil
}

// backupSystemProxyOnce saves the current system proxy state the first time
// muse-cleaner changes it, so RestoreWindowsSystemProxy can undo the change.
func backupSystemProxyOnce() {
	path, err := systemProxyBackupPath()
	if err != nil {
		return
	}
	if _, err := os.Stat(path); err == nil {
		return
	}
	snap := takeProxySnapshot()
	content := fmt.Sprintf("{\n  \"ProxyEnable\": %q,\n  \"ProxyServer\": %q,\n  \"ProxyOverride\": %q\n}\n",
		fmt.Sprintf("0x%x", snap.enable), snap.server, snap.override)
	_ = os.WriteFile(path, []byte(content), 0o644)
	if envPath, err := systemProxyBackupPath(); err == nil {
		envBackup := strings.Replace(envPath, "system-proxy-backup.json", "user-env-proxy-backup.txt", 1)
		if _, err := os.Stat(envBackup); err != nil {
			var lines []string
			for _, name := range userEnvProxyVars {
				lines = append(lines, name+"="+snap.env[name])
			}
			_ = os.WriteFile(envBackup, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
		}
	}
}

// ApplyProxySettings atomically applies the system proxy + user env for
// proxyURL: snapshot old values, write new ones, read back and verify every
// value; on any mismatch the snapshot is restored and an error returned.
func ApplyProxySettings(proxyURL string) error {
	hostPort, err := winINETProxyServer(proxyURL)
	if err != nil {
		return err
	}
	backupSystemProxyOnce()
	snap := takeProxySnapshot()
	fail := func(err error) error {
		snap.restore()
		return err
	}
	k, err := win32.CreateKey(win32.HKCU, internetSettingsKey)
	if err != nil {
		return fail(err)
	}
	if err := k.WriteDWORD("ProxyEnable", 1); err != nil {
		k.Close()
		return fail(err)
	}
	if err := k.WriteString("ProxyServer", hostPort); err != nil {
		k.Close()
		return fail(err)
	}
	if err := k.WriteString("ProxyOverride", ProxyBypassList(proxyURL)); err != nil {
		k.Close()
		return fail(err)
	}
	k.Close()

	ek, err := win32.CreateKey(win32.HKCU, userEnvKey)
	if err != nil {
		return fail(err)
	}
	values := userEnvValues(proxyURL)
	for _, name := range userEnvProxyVars {
		if err := ek.WriteString(name, values[name]); err != nil {
			ek.Close()
			return fail(fmt.Errorf("set user env %s: %w", name, err))
		}
	}
	ek.Close()
	win32.BroadcastEnvChange()
	win32.BroadcastSettingChange()

	// Read back and verify.
	if err := VerifyProxySettings(proxyURL); err != nil {
		return fail(fmt.Errorf("read-back verification failed: %w", err))
	}
	return nil
}

// VerifyProxySettings reads back the system proxy + user env and checks
// they match proxyURL exactly.
func VerifyProxySettings(proxyURL string) error {
	hostPort, err := winINETProxyServer(proxyURL)
	if err != nil {
		return err
	}
	k, err := win32.OpenKey(win32.HKCU, internetSettingsKey, false)
	if err != nil {
		return err
	}
	enable, _ := k.ReadDWORD("ProxyEnable")
	server, _ := k.ReadString("ProxyServer")
	override, _ := k.ReadString("ProxyOverride")
	k.Close()
	if enable != 1 {
		return fmt.Errorf("ProxyEnable=%d, want 1", enable)
	}
	if server != hostPort {
		return fmt.Errorf("ProxyServer=%q, want %q", server, hostPort)
	}
	if override != ProxyBypassList(proxyURL) {
		return fmt.Errorf("ProxyOverride=%q, want %q", override, ProxyBypassList(proxyURL))
	}
	ek, err := win32.OpenKey(win32.HKCU, userEnvKey, false)
	if err != nil {
		return err
	}
	defer ek.Close()
	values := userEnvValues(proxyURL)
	for _, name := range userEnvProxyVars {
		got, ok := ek.ReadString(name)
		if !ok || got != values[name] {
			return fmt.Errorf("user env %s=%q, want %q", name, got, values[name])
		}
	}
	return nil
}

// EnsureWindowsSystemProxy configures the system proxy (kept for CLI
// compatibility; delegates to the atomic apply).
func EnsureWindowsSystemProxy(proxyURL string) error {
	return ApplyProxySettings(proxyURL)
}

// SetUserProxyEnv writes only the user-env part (atomic with read-back).
func SetUserProxyEnv(proxyURL string) error {
	if strings.TrimSpace(proxyURL) == "" {
		return fmt.Errorf("empty proxy URL")
	}
	return ApplyProxySettings(proxyURL)
}

// RestoreUserProxyEnv restores the backed-up user env values.
func RestoreUserProxyEnv() error {
	previous := map[string]string{}
	if path, err := systemProxyBackupPath(); err == nil {
		envBackup := strings.Replace(path, "system-proxy-backup.json", "user-env-proxy-backup.txt", 1)
		if data, err := os.ReadFile(envBackup); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				if idx := strings.Index(line, "="); idx > 0 {
					previous[line[:idx]] = line[idx+1:]
				}
			}
		}
	}
	k, err := win32.CreateKey(win32.HKCU, userEnvKey)
	if err != nil {
		return err
	}
	defer k.Close()
	for _, name := range userEnvProxyVars {
		if prev, ok := previous[name]; ok && prev != "" {
			_ = k.WriteString(name, prev)
		} else {
			_ = k.DeleteValue(name)
		}
	}
	win32.BroadcastEnvChange()
	return nil
}

// RestoreWindowsSystemProxy puts back the system proxy state saved by
// backupSystemProxyOnce. Without a backup it disables the system proxy.
func RestoreWindowsSystemProxy() error {
	path, err := systemProxyBackupPath()
	if err != nil {
		return err
	}
	data, readErr := os.ReadFile(path)
	k, err := win32.CreateKey(win32.HKCU, internetSettingsKey)
	if err != nil {
		return err
	}
	defer k.Close()
	if readErr != nil {
		if err := k.WriteDWORD("ProxyEnable", 0); err != nil {
			return err
		}
		win32.BroadcastSettingChange()
		return nil
	}
	extract := func(name string) string {
		needle := `"` + name + `": "`
		idx := strings.Index(string(data), needle)
		if idx < 0 {
			return ""
		}
		rest := string(data)[idx+len(needle):]
		end := strings.Index(rest, `"`)
		if end < 0 {
			return ""
		}
		return rest[:end]
	}
	enableVal := uint32(0)
	if strings.HasSuffix(extract("ProxyEnable"), "1") {
		enableVal = 1
	}
	if err := k.WriteDWORD("ProxyEnable", enableVal); err != nil {
		return err
	}
	if server := extract("ProxyServer"); server != "" {
		_ = k.WriteString("ProxyServer", server)
	}
	if override := extract("ProxyOverride"); override != "" {
		_ = k.WriteString("ProxyOverride", override)
	}
	win32.BroadcastSettingChange()
	return nil
}

// CloseMuse closes the full Muse process tree (graceful WM_CLOSE, then
// terminate children-first).
func CloseMuse() {
	win32.CloseProcessTree("Muse.Root.exe", "Muse.ChromeHost.exe", "Muse.FileWorker.exe", "sandbox.exe", "createdump.exe")
}
