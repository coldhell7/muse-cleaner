package envsync

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dalroot/muse-cleaner/pkg/win32"
)

// GeoIDFor resolves the Windows GEOID from the country's locale through
// the OS (GetLocaleInfoEx LOCALE_IGEOID), so no hand-maintained ID table
// can drift. Returns 0 when the country is unmapped.
func GeoIDFor(countryCode string) int {
	locale := countryToLocale[strings.ToUpper(strings.TrimSpace(countryCode))]
	if locale == "" {
		return 0
	}
	return win32.GeoIDForLocale(locale)
}

// --- Native timezone / locale / GeoID ---

const intlKey = `Control Panel\International`
const geoKey = `Control Panel\International\Geo`

// CurrentWindowsTimezone returns the active Windows timezone ID.
func CurrentWindowsTimezone() (string, error) {
	return win32.CurrentTimeZoneID()
}

// SetWindowsTimezone changes the system timezone natively
// (SetTimeZoneInformation). Requires elevation; on failure it retries
// through an elevated helper invocation of this program.
func SetWindowsTimezone(winTZ string) error {
	if strings.TrimSpace(winTZ) == "" {
		return fmt.Errorf("empty windows timezone")
	}
	if cur, err := CurrentWindowsTimezone(); err == nil && strings.EqualFold(strings.TrimSpace(cur), strings.TrimSpace(winTZ)) {
		return nil
	}
	if err := win32.SetTimeZoneID(winTZ); err == nil {
		return nil
	} else if win32.IsElevated() {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	code, err := win32.RunElevated(self, "env", "settz", winTZ)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("elevated timezone set exited with code %d", code)
	}
	return nil
}

// CurrentUserLocale returns HKCU LocaleName.
func CurrentUserLocale() string {
	v, _ := win32.ReadRegString(win32.HKCU, intlKey, "LocaleName")
	return v
}

// SetWindowsUserLocale updates HKCU LocaleName so new WinRT/WebView2 apps see it.
func SetWindowsUserLocale(locale string) error {
	if strings.TrimSpace(locale) == "" {
		return fmt.Errorf("empty locale")
	}
	return win32.WriteRegString(win32.HKCU, intlKey, "LocaleName", locale)
}

// CurrentGeoID returns the current Geo Nation value.
func CurrentGeoID() string {
	v, _ := win32.ReadRegString(win32.HKCU, geoKey, "Nation")
	return v
}

// SetGeoID sets the user GeoID natively and in the registry.
func SetGeoID(geoid int) error {
	if geoid <= 0 {
		return fmt.Errorf("invalid GeoID %d", geoid)
	}
	if err := win32.SetUserGeoID(geoid); err != nil {
		return err
	}
	return win32.WriteRegString(win32.HKCU, geoKey, "Nation", fmt.Sprintf("%d", geoid))
}

// --- Atomic environment apply with backup/restore ---

// EnvBackup is the pre-cleaner environment state.
type EnvBackup struct {
	Timezone string `json:"timezone"`
	Locale   string `json:"locale"`
	GeoID    string `json:"geoId"`
}

func envBackupPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Muse-Backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "env-backup.json"), nil
}

func snapshotEnv() EnvBackup {
	tz, _ := CurrentWindowsTimezone()
	return EnvBackup{Timezone: tz, Locale: CurrentUserLocale(), GeoID: CurrentGeoID()}
}

func backupEnvOnce() {
	path, err := envBackupPath()
	if err != nil {
		return
	}
	if _, err := os.Stat(path); err == nil {
		return
	}
	data, _ := json.MarshalIndent(snapshotEnv(), "", "  ")
	_ = os.WriteFile(path, data, 0o644)
}

// ApplyEnvSettings atomically syncs timezone, locale, and GeoID to geo:
// snapshot old values, apply, read back and verify each; on any mismatch
// the snapshot is restored. GeoID is skipped (not an error) when unknown.
func ApplyEnvSettings(geo *GeoProfile) error {
	backupEnvOnce()
	snap := snapshotEnv()
	rollback := func(err error) error {
		_ = restoreEnv(snap)
		return err
	}
	if err := SetWindowsTimezone(geo.WindowsTimezone); err != nil {
		return rollback(fmt.Errorf("timezone: %w", err))
	}
	if err := SetWindowsUserLocale(geo.Locale); err != nil {
		return rollback(fmt.Errorf("locale: %w", err))
	}
	if geo.GeoID > 0 {
		if err := SetGeoID(geo.GeoID); err != nil {
			return rollback(fmt.Errorf("geoid: %w", err))
		}
	}
	// Read back and verify.
	if tz, err := CurrentWindowsTimezone(); err != nil || tz != geo.WindowsTimezone {
		return rollback(fmt.Errorf("timezone read-back %q (err=%v), want %q", tz, err, geo.WindowsTimezone))
	}
	if loc := CurrentUserLocale(); loc != geo.Locale {
		return rollback(fmt.Errorf("locale read-back %q, want %q", loc, geo.Locale))
	}
	if geo.GeoID > 0 {
		if got := CurrentGeoID(); got != fmt.Sprintf("%d", geo.GeoID) {
			return rollback(fmt.Errorf("geoid read-back %q, want %d", got, geo.GeoID))
		}
	}
	return nil
}

func restoreEnv(b EnvBackup) error {
	var firstErr error
	if b.Timezone != "" {
		if err := SetWindowsTimezone(b.Timezone); err != nil {
			firstErr = err
		}
	}
	if b.Locale != "" {
		if err := SetWindowsUserLocale(b.Locale); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if b.GeoID != "" {
		var id int
		if _, err := fmt.Sscanf(b.GeoID, "%d", &id); err == nil && id > 0 {
			if err := SetGeoID(id); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

// RestoreEnvSettings restores timezone/locale/GeoID from the backup file.
func RestoreEnvSettings() error {
	path, err := envBackupPath()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("no env backup found: %w", err)
	}
	var b EnvBackup
	if err := json.Unmarshal(data, &b); err != nil {
		return err
	}
	return restoreEnv(b)
}
