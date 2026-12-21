package envsync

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

	"github.com/dalroot/muse-cleaner/pkg/proxy"
	"github.com/dalroot/muse-cleaner/pkg/win32"
)

// GeoProfile holds the detected VPN exit IP geolocation and mapped Windows settings.
type GeoProfile struct {
	IP              string `json:"query"`
	Country         string `json:"country"`
	CountryCode     string `json:"countryCode"`
	IANATimezone    string `json:"timezone"`
	WindowsTimezone string `json:"windowsTimezone"`
	Locale          string `json:"locale"`
	GeoID           int    `json:"geoId"`
}

var ianaToWindowsTZ = map[string]string{
	"America/New_York":    "Eastern Standard Time",
	"America/Chicago":     "Central Standard Time",
	"America/Denver":      "Mountain Standard Time",
	"America/Los_Angeles": "Pacific Standard Time",
	"America/Toronto":     "Eastern Standard Time",
	"America/Vancouver":   "Pacific Standard Time",
	"Europe/London":       "GMT Standard Time",
	"Europe/Berlin":       "W. Europe Standard Time",
	"Europe/Amsterdam":    "W. Europe Standard Time",
	"Europe/Paris":        "Romance Standard Time",
	"Europe/Madrid":       "Romance Standard Time",
	"Europe/Rome":         "W. Europe Standard Time",
	"Europe/Zurich":       "W. Europe Standard Time",
	"Europe/Vienna":       "W. Europe Standard Time",
	"Europe/Stockholm":    "W. Europe Standard Time",
	"Europe/Warsaw":       "Central European Standard Time",
	"Europe/Prague":       "Central Europe Standard Time",
	"Europe/Bucharest":    "GTB Standard Time",
	"Europe/Athens":       "GTB Standard Time",
	"Europe/Istanbul":     "Turkey Standard Time",
	"Europe/Helsinki":     "FLE Standard Time",
	"Europe/Moscow":       "Russian Standard Time",
	"Asia/Dubai":          "Arabian Standard Time",
	"Asia/Singapore":      "Singapore Standard Time",
	"Asia/Tokyo":          "Tokyo Standard Time",
	"Asia/Seoul":          "Korea Standard Time",
	"Asia/Hong_Kong":      "China Standard Time",
	"Australia/Sydney":    "AUS Eastern Standard Time",
}

var countryToWindowsTZFallback = map[string]string{
	"US": "Eastern Standard Time",
	"CA": "Eastern Standard Time",
	"GB": "GMT Standard Time",
	"DE": "W. Europe Standard Time",
	"NL": "W. Europe Standard Time",
	"FR": "Romance Standard Time",
	"ES": "Romance Standard Time",
	"IT": "W. Europe Standard Time",
	"CH": "W. Europe Standard Time",
	"SE": "W. Europe Standard Time",
	"PL": "Central European Standard Time",
	"RO": "GTB Standard Time",
	"TR": "Turkey Standard Time",
	"FI": "FLE Standard Time",
	"AE": "Arabian Standard Time",
	"SG": "Singapore Standard Time",
	"JP": "Tokyo Standard Time",
	"KR": "Korea Standard Time",
	"AU": "AUS Eastern Standard Time",
}

var countryToLocale = map[string]string{
	"US": "en-US",
	"CA": "en-CA",
	"GB": "en-GB",
	"AU": "en-AU",
	"DE": "de-DE",
	"NL": "nl-NL",
	"FR": "fr-FR",
	"ES": "es-ES",
	"IT": "it-IT",
	"CH": "de-CH",
	"SE": "sv-SE",
	"PL": "pl-PL",
	"RO": "ro-RO",
	"TR": "tr-TR",
	"FI": "fi-FI",
	"AE": "ar-AE",
	"SG": "en-SG",
	"JP": "ja-JP",
	"KR": "ko-KR",
}

// countryToGeoID maps ISO country codes to Windows GEOID values for the
// countries this tool maps timezones for. Unknown countries return 0 and
// GeoID is left unchanged (reported, never guessed).
var countryToGeoID = map[string]int{
	"US": 244, "GB": 242, "DE": 94, "NL": 176, "FR": 84, "CA": 39,
	"AU": 12, "JP": 122, "KR": 134, "CH": 223, "SE": 221, "PL": 191,
	"IT": 118, "TR": 235, "AE": 224, "FI": 77, "RO": 200, "AT": 14,
}

// MapTimezoneAndLocale resolves a Windows timezone ID and BCP-47 locale from IANA TZ + country code.
func MapTimezoneAndLocale(ianaTZ, countryCode string) (winTZ, locale string) {
	cc := strings.ToUpper(strings.TrimSpace(countryCode))
	if tz, ok := ianaToWindowsTZ[strings.TrimSpace(ianaTZ)]; ok {
		winTZ = tz
	} else if tz, ok := countryToWindowsTZFallback[cc]; ok {
		winTZ = tz
	} else {
		winTZ = "Eastern Standard Time"
	}
	if loc, ok := countryToLocale[cc]; ok {
		locale = loc
	} else {
		locale = "en-US"
	}
	return winTZ, locale
}

// GeoIDFor returns the Windows GEOID for a country code, or 0 when unknown.
func GeoIDFor(countryCode string) int {
	return countryToGeoID[strings.ToUpper(strings.TrimSpace(countryCode))]
}

var (
	geoMu    sync.Mutex
	geoCache = map[string]*GeoProfile{}
)

// DetectExitGeo queries ip-api.com through the given proxyURL. It is
// fail-closed: an empty or invalid proxyURL is an error, never a direct
// lookup from the real IP. Results are cached per proxyURL for the process
// run.
func DetectExitGeo(proxyURL string) (*GeoProfile, error) {
	transport, err := proxy.HTTPTransportForProxy(proxyURL)
	if err != nil {
		return nil, err
	}
	return detectExitGeo(proxyURL, transport)
}

// DetectExitGeoDirect queries ip-api.com directly, without a proxy. Only
// for explicit --allow-direct opt-ins; the lookup leaves from the real IP.
func DetectExitGeoDirect() (*GeoProfile, error) {
	return detectExitGeo("", proxy.DirectTransport())
}

func detectExitGeo(cacheKey string, transport *http.Transport) (*GeoProfile, error) {
	geoMu.Lock()
	if cached, ok := geoCache[cacheKey]; ok {
		geoMu.Unlock()
		return cached, nil
	}
	geoMu.Unlock()

	client := &http.Client{
		Timeout:   10 * time.Second,
		Transport: transport,
	}
	resp, err := client.Get("http://ip-api.com/json/?fields=status,country,countryCode,timezone,query")
	if err != nil {
		return nil, fmt.Errorf("geo lookup failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var raw struct {
		Status      string `json:"status"`
		Country     string `json:"country"`
		CountryCode string `json:"countryCode"`
		Timezone    string `json:"timezone"`
		Query       string `json:"query"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	if raw.Status != "success" {
		return nil, fmt.Errorf("geo lookup returned status=%q", raw.Status)
	}
	winTZ, locale := MapTimezoneAndLocale(raw.Timezone, raw.CountryCode)
	geo := &GeoProfile{
		IP:              raw.Query,
		Country:         raw.Country,
		CountryCode:     raw.CountryCode,
		IANATimezone:    raw.Timezone,
		WindowsTimezone: winTZ,
		Locale:          locale,
		GeoID:           GeoIDFor(raw.CountryCode),
	}
	geoMu.Lock()
	geoCache[cacheKey] = geo
	geoMu.Unlock()
	return geo, nil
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
