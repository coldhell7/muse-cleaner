//go:build !windows

package macos

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/dalroot/muse-cleaner/pkg/report"
)

// SupportReport gathers diagnostics, the connection audit and the recent
// log into one text that is redacted for public sharing.
func SupportReport(version string) string {
	var b strings.Builder
	osVersion, _ := run("/usr/bin/sw_vers", "-productVersion")
	fmt.Fprintf(&b, "=== Muse Cleaner support report ===\ngenerated: %s\nmuse-cleaner: %s, macOS %s, %s\n",
		time.Now().Format("2006-01-02 15:04:05 -0700"), version, strings.TrimSpace(osVersion), runtime.GOARCH)
	b.WriteString("privacy: home path, user and computer name, e-mails, IPs and tokens are redacted.\n\n--- Doctor ---\n")
	b.WriteString(Doctor())
	b.WriteString("\n--- Connections ---\n")
	if a, s, err := Verify(); err != nil {
		fmt.Fprintln(&b, err)
	} else {
		b.WriteString(a.Format(s.TUN))
	}
	b.WriteString("\n--- Recent log ---\n")
	var data []byte
	if dir, err := StateDir(); err == nil {
		data, _ = os.ReadFile(filepath.Join(dir, "last-run.log"))
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	b.WriteString(strings.Join(lines[max(0, len(lines)-60):], "\n") + "\n")

	text := b.String()
	if host, err := os.Hostname(); err == nil && len(host) >= 3 {
		text = strings.ReplaceAll(text, host, "<computername>")
	}
	return report.Redact(text)
}

// CreateDesktopShortcut links the app bundle holding exe onto the Desktop.
func CreateDesktopShortcut(exe string) (string, error) {
	exe, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if !strings.HasSuffix(bundle, ".app") {
		return "", errors.New("a shortcut needs the packaged Muse Cleaner.app")
	}
	// Gatekeeper runs quarantined apps from a temporary random folder.
	if strings.Contains(bundle, "/AppTranslocation/") {
		return "", errors.New("move Muse Cleaner.app to Applications and open it from there first")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	link := filepath.Join(home, "Desktop", filepath.Base(bundle))
	if link == bundle {
		return "", errors.New("the app is already on the Desktop")
	}
	if fi, err := os.Lstat(link); err == nil {
		if fi.Mode()&os.ModeSymlink == 0 {
			return "", fmt.Errorf("%s already exists", link)
		}
		if err := os.Remove(link); err != nil {
			return "", err
		}
	}
	return link, os.Symlink(bundle, link)
}
