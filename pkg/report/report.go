// Package report builds the one-click support report and sanitizes it so
// a user can paste it into a public issue or chat safely: local paths,
// the Windows username and computer name, e-mail addresses, IP addresses,
// MAC addresses, UUIDs and token-looking strings are redacted, while
// everything needed to debug (versions, proxy/TUN state, exit country,
// endpoint results, patch/fence state, connection audit, recent run log)
// is kept.
package report

import (
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	reEmail   = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	reIPv4    = regexp.MustCompile(`\b(\d{1,3})\.(\d{1,3})\.\d{1,3}\.\d{1,3}\b`)
	reIPv6    = regexp.MustCompile(`\b(?:[0-9A-Fa-f]{0,4}:){2,7}[0-9A-Fa-f]{0,4}\b`)
	reMAC     = regexp.MustCompile(`\b(?:[0-9A-Fa-f]{2}[:-]){5}[0-9A-Fa-f]{2}\b`)
	reUUID    = regexp.MustCompile(`\b[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}\b`)
	reBearer  = regexp.MustCompile(`(?i)(bearer|token|password|passwd|secret|api[_-]?key|authorization)(["' :=]+(?:bearer\s+)?)[^\s"',}]+`)
	reLongHex = regexp.MustCompile(`\b[0-9A-Fa-f]{32,}\b`)
	reLongB64 = regexp.MustCompile(`\b[A-Za-z0-9+/=_-]{40,}\b`)
	reWinPath = regexp.MustCompile(`[A-Za-z]:\\[^\s\"'<>|]+`)
)

// Redact sanitizes report text for public sharing. Loopback addresses are
// kept (they identify no one and the proxy port matters for debugging);
// other IPs keep their first two octets so country/ASN debugging stays
// possible without exposing the user's address.
func Redact(text string) string {
	// Known local identities first, before generic patterns.
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		text = strings.ReplaceAll(text, home, `%USERPROFILE%`)
		text = strings.ReplaceAll(text, strings.ReplaceAll(home, `\`, `/`), `%USERPROFILE%`)
	}
	text = reWinPath.ReplaceAllStringFunc(text, func(p string) string {
		// Keep the tail (file/dir names are the debug signal), drop the
		// drive + user-specific head.
		parts := strings.Split(p, `\`)
		if len(parts) > 3 {
			return `…\` + strings.Join(parts[len(parts)-3:], `\`)
		}
		return p
	})
	for _, env := range []string{"USERNAME", "USER", "COMPUTERNAME", "USERDOMAIN"} {
		if v := os.Getenv(env); len(v) >= 3 {
			// Whole-word only: a short username like "ano" must not
			// mangle ordinary words ("another" -> "<username>ther").
			re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(v) + `\b`)
			text = re.ReplaceAllString(text, "<"+strings.ToLower(env)+">")
		}
	}
	text = reEmail.ReplaceAllString(text, "<email>")
	text = reMAC.ReplaceAllString(text, "<mac>")
	text = reUUID.ReplaceAllString(text, "<uuid>")
	text = reBearer.ReplaceAllString(text, "$1$2<redacted>")
	text = reIPv4.ReplaceAllStringFunc(text, func(ip string) string {
		if strings.HasPrefix(ip, "127.") || ip == "0.0.0.0" {
			return ip
		}
		m := reIPv4.FindStringSubmatch(ip)
		return m[1] + "." + m[2] + ".x.x"
	})
	text = reIPv6.ReplaceAllStringFunc(text, func(ip string) string {
		// The regex also matches HH:MM:SS timestamps; only redact real
		// IPv6 addresses.
		addr, err := netip.ParseAddr(ip)
		if err != nil || !addr.Is6() {
			return ip
		}
		if addr.IsLoopback() || addr.IsLinkLocalUnicast() {
			return ip
		}
		return "<ipv6>"
	})
	text = reLongHex.ReplaceAllString(text, "<hex>")
	text = reLongB64.ReplaceAllStringFunc(text, func(s string) string {
		// Keep readable identifiers (package names, versions); redact
		// only strings that look like opaque tokens.
		if strings.ContainsAny(s, "._-") && !strings.ContainsAny(s, "+/=") {
			return s
		}
		return "<token>"
	})
	return text
}

// CopyToClipboard puts text on the Windows clipboard via clip.exe.
func CopyToClipboard(text string) error {
	cmd := exec.Command("clip")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

// Save writes the report under %LOCALAPPDATA%\MuseCleaner\reports and
// returns its path.
func Save(text string) (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "MuseCleaner", "reports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, fmt.Sprintf("muse-cleaner-report-%s.txt", time.Now().Format("20060102-150405")))
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// OpenFile opens the saved report in the default text editor.
func OpenFile(path string) error {
	return exec.Command("notepad.exe", path).Start()
}
