//go:build windows

package proxy

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/dalroot/muse-cleaner/pkg/win32"
)

// Force-proxy firewall rules block every non-loopback outbound connection of
// Muse's executables (IPv4 AND IPv6, TCP and UDP), so the only reachable
// network path is the local VPN proxy on loopback. Rules are managed through
// the INetFwPolicy2 COM API. Apply is atomic: the full desired set is added
// under a new generation suffix, every rule is read back and verified, and
// only then are older generations removed; any failure removes the new
// batch (compensating rollback) so a partial fence is never left behind.

const forceRulePrefix = "MuseCleaner-ForceProxy-"
const werRulePrefix = "MuseCleaner-WER-"

// NonLoopbackRanges covers every IPv4 destination except 127.0.0.0/8 and
// every IPv6 destination except ::1. The unspecified address :: is not a
// routable destination and is omitted (some firewall stacks reject it).
const NonLoopbackRanges = "0.0.0.0-126.255.255.255,128.0.0.0-255.255.255.255,::2-7fff:ffff:ffff:ffff:ffff:ffff:ffff:ffff,8000::-ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff"

var (
	clsidNetFwPolicy2 = win32.GUID{Data1: 0xE2B3C97F, Data2: 0x6AE1, Data3: 0x41AC, Data4: [8]byte{0x81, 0x7A, 0xF6, 0xF9, 0x21, 0x66, 0xD7, 0xDD}}
	clsidNetFwRule    = win32.GUID{Data1: 0x2C5BC43E, Data2: 0x3369, Data3: 0x4C33, Data4: [8]byte{0xAB, 0x0C, 0xBE, 0x94, 0x69, 0x67, 0x7A, 0xF4}}
)

const (
	fwDirOut      = 2
	fwActionBlock = 0
	fwProfileAll  = 0x7FFFFFFF
	fwProtocolAny = 256
)

// IsElevated reports whether the current process runs as administrator.
func IsElevated() bool { return win32.IsElevated() }

// elevateSelf relaunches this program elevated (UAC prompt) and waits.
func elevateSelf(args ...string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	code, err := win32.RunElevated(self, args...)
	if err != nil {
		return err
	}
	if code != 0 {
		// The elevated child writes its real error to the shared run log
		// (its console is invisible); surface that line here so a fence
		// failure is diagnosable instead of a bare exit code.
		if line := lastElevatedLogLine(); line != "" {
			return fmt.Errorf("elevated run exited with code %d: %s", code, line)
		}
		return fmt.Errorf("elevated run exited with code %d", code)
	}
	return nil
}

// lastElevatedLogLine returns the newest "elevated proxy force" line from
// %LOCALAPPDATA%\MuseCleaner\last-run.log, or "" when none is readable.
func lastElevatedLogLine() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(base, "MuseCleaner", "last-run.log"))
	if err != nil {
		return ""
	}
	lines := strings.Split(string(data), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Contains(lines[i], "elevated proxy force") {
			return strings.TrimSpace(lines[i])
		}
	}
	return ""
}

// forceTargets returns every executable to fence: all *.exe found by walking
// the Muse install tree recursively (covers sandbox\x64\sandbox.exe and
// runtimes) plus every side-by-side WebView2 runtime version.
func forceTargets(installLoc string) []string {
	seen := map[string]bool{}
	var targets []string
	add := func(p string) {
		key := strings.ToLower(p)
		if !seen[key] {
			seen[key] = true
			targets = append(targets, p)
		}
	}
	_ = filepath.WalkDir(installLoc, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.EqualFold(filepath.Ext(path), ".exe") {
			add(path)
		}
		return nil
	})
	for _, exe := range WebView2RuntimeExes() {
		add(exe)
	}
	sort.Strings(targets)
	return targets
}

// werTargets returns the Windows Error Reporting executables.
func werTargets() []string {
	sysRoot := os.Getenv("SystemRoot")
	if sysRoot == "" {
		sysRoot = `C:\Windows`
	}
	var out []string
	for _, name := range []string{"WerFault.exe", "WerFaultSecure.exe"} {
		p := filepath.Join(sysRoot, "System32", name)
		if _, err := os.Stat(p); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// forceRuleName builds a collision-proof rule name: basename + short path
// hash + generation.
func forceRuleName(prefix, exePath string, generation int) string {
	base := strings.TrimSuffix(filepath.Base(exePath), filepath.Ext(exePath))
	sum := sha256.Sum256([]byte(strings.ToLower(exePath)))
	return fmt.Sprintf("%s%s-%s-g%d", prefix, base, hex.EncodeToString(sum[:4]), generation)
}

// parseGeneration extracts the -g<N> suffix from a rule name (0 = legacy).
func parseGeneration(name string) int {
	idx := strings.LastIndex(name, "-g")
	if idx < 0 {
		return 0
	}
	n, err := strconv.Atoi(name[idx+2:])
	if err != nil {
		return 0
	}
	return n
}

// fwRule is the read-back view of one firewall rule.
type fwRule struct {
	Name            string
	ApplicationName string
	RemoteAddresses string
	Enabled         bool
	Direction       int32
	Action          int32
}

type fwSession struct {
	com   *win32.COMSession
	rules *win32.Dispatch
}

func openFirewall() (*fwSession, error) {
	com, err := win32.NewCOMSession()
	if err != nil {
		return nil, err
	}
	policy, err := com.CreateDispatch(clsidNetFwPolicy2)
	if err != nil {
		com.Close()
		return nil, fmt.Errorf("INetFwPolicy2: %w", err)
	}
	rules, err := policy.GetDispatch("Rules")
	policy.Release()
	if err != nil {
		com.Close()
		return nil, fmt.Errorf("INetFwPolicy2.Rules: %w", err)
	}
	return &fwSession{com: com, rules: rules}, nil
}

func (s *fwSession) close() {
	s.rules.Release()
	s.com.Close()
}

func (s *fwSession) listRules() ([]fwRule, error) {
	items, err := s.rules.EnumDispatches()
	if err != nil {
		return nil, err
	}
	var out []fwRule
	for _, item := range items {
		r := fwRule{}
		r.Name, _ = item.GetString("Name")
		r.ApplicationName, _ = item.GetString("ApplicationName")
		r.RemoteAddresses, _ = item.GetString("RemoteAddresses")
		r.Enabled, _ = item.GetBool("Enabled")
		r.Direction, _ = item.GetInt("Direction")
		r.Action, _ = item.GetInt("Action")
		out = append(out, r)
		item.Release()
	}
	return out, nil
}

func (s *fwSession) addRule(name, exePath string) error {
	rule, err := s.com.CreateDispatch(clsidNetFwRule)
	if err != nil {
		return err
	}
	defer rule.Release()
	puts := []struct {
		prop string
		val  win32.Variant
	}{
		{"Name", win32.VariantString(name)},
		{"Description", win32.VariantString("Muse Cleaner: Muse may only reach loopback (local proxy)")},
		{"ApplicationName", win32.VariantString(exePath)},
		{"Protocol", win32.VariantInt(fwProtocolAny)},
		{"RemoteAddresses", win32.VariantString(NonLoopbackRanges)},
		{"Direction", win32.VariantInt(fwDirOut)},
		{"Action", win32.VariantInt(fwActionBlock)},
		{"Enabled", win32.VariantBool(true)},
		{"Profiles", win32.VariantInt(fwProfileAll)},
	}
	for _, p := range puts {
		err := rule.Put(p.prop, p.val)
		p.val.Clear()
		if err != nil {
			return fmt.Errorf("rule %s: put %s: %w", name, p.prop, err)
		}
	}
	res, err := s.rules.Call("Add", win32.VariantDispatch(rule))
	if err != nil {
		return fmt.Errorf("rule %s: Add: %w", name, err)
	}
	res.Clear()
	return nil
}

func (s *fwSession) removeRule(name string) error {
	v := win32.VariantString(name)
	res, err := s.rules.Call("Remove", v)
	v.Clear()
	if err != nil {
		return err
	}
	res.Clear()
	return nil
}

// applyFence atomically installs block rules for targets under prefix.
// All new-generation rules are added and read back; on any failure the new
// batch is removed and the previous state is left untouched. On success,
// older generations (and legacy names) under the prefix are removed.
func applyFence(prefix string, targets []string) ([]string, error) {
	s, err := openFirewall()
	if err != nil {
		return nil, err
	}
	defer s.close()

	existing, err := s.listRules()
	if err != nil {
		return nil, err
	}
	maxGen := 0
	var oldNames []string
	for _, r := range existing {
		if strings.HasPrefix(r.Name, prefix) {
			oldNames = append(oldNames, r.Name)
			if g := parseGeneration(r.Name); g > maxGen {
				maxGen = g
			}
		}
	}
	gen := maxGen + 1

	type desired struct{ name, exe string }
	var want []desired
	for _, exe := range targets {
		want = append(want, desired{forceRuleName(prefix, exe, gen), exe})
	}

	rollback := func(cause error) ([]string, error) {
		for _, w := range want {
			_ = s.removeRule(w.name)
		}
		return nil, cause
	}

	for _, w := range want {
		if err := s.addRule(w.name, w.exe); err != nil {
			return rollback(fmt.Errorf("atomic fence apply failed, rolled back: %w", err))
		}
	}

	// Read back and verify every new rule exists, is enabled, blocks
	// outbound, and carries the full IPv4+IPv6 non-loopback ranges.
	after, err := s.listRules()
	if err != nil {
		return rollback(fmt.Errorf("atomic fence verify failed, rolled back: %w", err))
	}
	byName := map[string]fwRule{}
	for _, r := range after {
		byName[r.Name] = r
	}
	for _, w := range want {
		r, ok := byName[w.name]
		if !ok {
			return rollback(fmt.Errorf("atomic fence verify: rule %s missing after add, rolled back", w.name))
		}
		if !r.Enabled || r.Direction != fwDirOut || r.Action != fwActionBlock {
			return rollback(fmt.Errorf("atomic fence verify: rule %s not an enabled outbound block, rolled back", w.name))
		}
		if !strings.EqualFold(r.ApplicationName, w.exe) {
			return rollback(fmt.Errorf("atomic fence verify: rule %s application %q != %q, rolled back", w.name, r.ApplicationName, w.exe))
		}
		if !rangesCoverNonLoopback(r.RemoteAddresses) {
			return rollback(fmt.Errorf("atomic fence verify: rule %s remote ranges incomplete (%q), rolled back", w.name, r.RemoteAddresses))
		}
	}

	// New fence verified: remove older generations.
	for _, name := range oldNames {
		_ = s.removeRule(name)
	}
	var installed []string
	for _, w := range want {
		installed = append(installed, w.name+" -> "+w.exe)
	}
	sort.Strings(installed)
	return installed, nil
}

// rangesCoverNonLoopback semantically checks that a RemoteAddresses string
// covers every IPv4 destination except 127.0.0.0/8 and every IPv6
// destination except ::1. The firewall COM layer canonicalizes addresses
// (expanded/compressed IPv6, spacing, CIDR forms), so coverage is verified
// by interval arithmetic, never by substring matching.
func rangesCoverNonLoopback(remote string) bool {
	ivs, err := parseAddrIntervals(remote)
	if err != nil {
		return false
	}
	required := []addrInterval{
		mustInterval("0.0.0.0", "126.255.255.255"),
		mustInterval("128.0.0.0", "255.255.255.255"),
		mustInterval("::2", "7fff:ffff:ffff:ffff:ffff:ffff:ffff:ffff"),
		mustInterval("8000::", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff"),
	}
	for _, req := range required {
		if !intervalCovered(ivs, req) {
			return false
		}
	}
	return true
}

type addrInterval struct {
	lo, hi *big.Int
	v6     bool
}

func addrToBig(a netip.Addr) *big.Int {
	a = a.Unmap()
	if a.Is4() {
		b := a.As4()
		return new(big.Int).SetBytes(b[:])
	}
	b := a.As16()
	return new(big.Int).SetBytes(b[:])
}

func mustInterval(lo, hi string) addrInterval {
	l, _ := netip.ParseAddr(lo)
	h, _ := netip.ParseAddr(hi)
	return addrInterval{lo: addrToBig(l), hi: addrToBig(h), v6: l.Is6()}
}

// parseAddrIntervals parses a firewall RemoteAddresses string: comma-
// separated "lo-hi" ranges, CIDR prefixes, or single addresses, in any
// canonical form the firewall returns.
func parseAddrIntervals(remote string) ([]addrInterval, error) {
	var out []addrInterval
	for _, part := range strings.Split(remote, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if i := strings.Index(part, "/"); i >= 0 {
			pfx, err := netip.ParsePrefix(part)
			if err != nil {
				return nil, err
			}
			lo := pfx.Masked().Addr()
			bits := 32
			if lo.Is6() {
				bits = 128
			}
			hi := new(big.Int).Add(addrToBig(lo), new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), uint(bits-pfx.Bits())), big.NewInt(1)))
			out = append(out, addrInterval{lo: addrToBig(lo), hi: hi, v6: lo.Is6()})
			continue
		}
		if i := strings.Index(part, "-"); i > 0 {
			lo, err1 := netip.ParseAddr(strings.TrimSpace(part[:i]))
			hi, err2 := netip.ParseAddr(strings.TrimSpace(part[i+1:]))
			if err1 != nil || err2 != nil {
				return nil, fmt.Errorf("bad address range %q", part)
			}
			out = append(out, addrInterval{lo: addrToBig(lo), hi: addrToBig(hi), v6: lo.Is6()})
			continue
		}
		a, err := netip.ParseAddr(part)
		if err != nil {
			return nil, err
		}
		v := addrToBig(a)
		out = append(out, addrInterval{lo: v, hi: v, v6: a.Is6()})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no address ranges in %q", remote)
	}
	return out, nil
}

// intervalCovered reports whether req is a subset of the union of ivs
// (same address family only).
func intervalCovered(ivs []addrInterval, req addrInterval) bool {
	var fam []addrInterval
	for _, iv := range ivs {
		if iv.v6 == req.v6 {
			fam = append(fam, iv)
		}
	}
	sort.Slice(fam, func(i, j int) bool { return fam[i].lo.Cmp(fam[j].lo) < 0 })
	cursor := new(big.Int).Set(req.lo)
	one := big.NewInt(1)
	for _, iv := range fam {
		if iv.hi.Cmp(cursor) < 0 {
			continue
		}
		if iv.lo.Cmp(new(big.Int).Add(cursor, one)) > 0 {
			return false // gap before cursor is covered
		}
		if iv.hi.Cmp(cursor) > 0 {
			cursor.Set(iv.hi)
		}
		if cursor.Cmp(req.hi) >= 0 {
			return true
		}
	}
	return cursor.Cmp(req.hi) >= 0
}

func removeFence(prefix string) ([]string, error) {
	s, err := openFirewall()
	if err != nil {
		return nil, err
	}
	defer s.close()
	existing, err := s.listRules()
	if err != nil {
		return nil, err
	}
	var removed []string
	for _, r := range existing {
		if strings.HasPrefix(r.Name, prefix) {
			if err := s.removeRule(r.Name); err == nil {
				removed = append(removed, r.Name)
			}
		}
	}
	sort.Strings(removed)
	return removed, nil
}

func fenceRules(prefix string) []fwRule {
	s, err := openFirewall()
	if err != nil {
		return nil
	}
	defer s.close()
	all, err := s.listRules()
	if err != nil {
		return nil
	}
	var out []fwRule
	for _, r := range all {
		if strings.HasPrefix(r.Name, prefix) {
			out = append(out, r)
		}
	}
	return out
}

// ForceProxyOn atomically installs the Muse fence. When not elevated it
// relaunches itself with a UAC prompt, then verifies the rules exist.
func ForceProxyOn(installLoc string) ([]string, error) {
	if !IsElevated() {
		if err := elevateSelf("proxy", "force", "on"); err != nil {
			return nil, err
		}
		if err := VerifyForceProxy(installLoc); err != nil {
			return nil, fmt.Errorf("elevated run finished but fence verification failed: %w", err)
		}
		return forceRuleSummaries(), nil
	}
	if strings.TrimSpace(installLoc) == "" {
		var err error
		installLoc, err = FindMuseInstallLocation()
		if err != nil {
			return nil, err
		}
	}
	targets := forceTargets(installLoc)
	if len(targets) == 0 {
		return nil, fmt.Errorf("no Muse executables found under %s", installLoc)
	}
	return applyFence(forceRulePrefix, targets)
}

// VerifyForceProxy checks that every current fence target has an enabled
// outbound block rule with full non-loopback ranges.
func VerifyForceProxy(installLoc string) error {
	if strings.TrimSpace(installLoc) == "" {
		var err error
		installLoc, err = FindMuseInstallLocation()
		if err != nil {
			return err
		}
	}
	targets := forceTargets(installLoc)
	rules := fenceRules(forceRulePrefix)
	byExe := map[string]fwRule{}
	for _, r := range rules {
		byExe[strings.ToLower(r.ApplicationName)] = r
	}
	for _, exe := range targets {
		r, ok := byExe[strings.ToLower(exe)]
		if !ok {
			return fmt.Errorf("no fence rule for %s", exe)
		}
		if !r.Enabled || r.Direction != fwDirOut || r.Action != fwActionBlock {
			return fmt.Errorf("fence rule for %s is not an enabled outbound block", exe)
		}
		if !rangesCoverNonLoopback(r.RemoteAddresses) {
			return fmt.Errorf("fence rule for %s lacks IPv4+IPv6 non-loopback ranges", exe)
		}
	}
	return nil
}

// ForceProxyOff removes every MuseCleaner force-proxy rule.
func ForceProxyOff() ([]string, error) {
	if !IsElevated() {
		if err := elevateSelf("proxy", "force", "off"); err != nil {
			return nil, err
		}
		return []string{"(removed in elevated run)"}, nil
	}
	return removeFence(forceRulePrefix)
}

func forceRuleSummaries() []string {
	var out []string
	for _, r := range fenceRules(forceRulePrefix) {
		out = append(out, r.Name+" -> "+r.ApplicationName)
	}
	sort.Strings(out)
	return out
}

// ForceProxyStatus lists which force-proxy rules currently exist.
func ForceProxyStatus() string {
	rules := fenceRules(forceRulePrefix)
	if len(rules) == 0 {
		return "Force-proxy is OFF: no MuseCleaner rules; Muse can still connect directly.\n"
	}
	var b strings.Builder
	for _, r := range rules {
		enabled := "False"
		if r.Enabled {
			enabled = "True"
		}
		fmt.Fprintf(&b, "%s: present (Enabled: %s) -> %s\n", r.Name, enabled, r.ApplicationName)
	}
	b.WriteString("Force-proxy rules exist: Muse executables can only reach loopback (the local proxy).\n")
	return b.String()
}

// ForceProxyActive reports whether any enabled force rule exists.
func ForceProxyActive() bool {
	for _, r := range fenceRules(forceRulePrefix) {
		if r.Enabled {
			return true
		}
	}
	return false
}

// --- Windows Error Reporting fence (opt-in) ---

// WERFenceOn fences WerFault/WerFaultSecure so crash dumps cannot leave
// directly. This affects all applications' error reporting; opt-in only.
func WERFenceOn() ([]string, error) {
	if !IsElevated() {
		if err := elevateSelf("proxy", "wer", "on"); err != nil {
			return nil, err
		}
		return werSummaries(), nil
	}
	targets := werTargets()
	if len(targets) == 0 {
		return nil, fmt.Errorf("WerFault executables not found")
	}
	return applyFence(werRulePrefix, targets)
}

// WERFenceOff removes the WER fence rules.
func WERFenceOff() ([]string, error) {
	if !IsElevated() {
		if err := elevateSelf("proxy", "wer", "off"); err != nil {
			return nil, err
		}
		return []string{"(removed in elevated run)"}, nil
	}
	return removeFence(werRulePrefix)
}

// WERFenceActive reports whether the WER fence is installed.
func WERFenceActive() bool { return len(fenceRules(werRulePrefix)) > 0 }

func werSummaries() []string {
	var out []string
	for _, r := range fenceRules(werRulePrefix) {
		out = append(out, r.Name+" -> "+r.ApplicationName)
	}
	sort.Strings(out)
	return out
}
