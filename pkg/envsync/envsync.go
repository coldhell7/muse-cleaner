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
	Source          string `json:"source"`
	Consensus       bool   `json:"consensus"`
}

// Complete maps for every launched market (see markets.go). A country
// outside the allowlist, or an IANA zone not listed, resolves to empty
// values and the caller must stop with an explicit error — never a
// silent US fallback that would contradict the exit country.
var ianaToWindowsTZ = map[string]string{
	"America/New_York": "Eastern Standard Time", "America/Chicago": "Central Standard Time",
	"America/Denver": "Mountain Standard Time", "America/Los_Angeles": "Pacific Standard Time",
	"America/Toronto": "Eastern Standard Time", "America/Vancouver": "Pacific Standard Time",
	"America/Mexico_City": "Central Standard Time (Mexico)", "America/Sao_Paulo": "E. South America Standard Time",
	"Europe/London": "GMT Standard Time", "Europe/Dublin": "GMT Standard Time",
	"Europe/Berlin": "W. Europe Standard Time", "Europe/Amsterdam": "W. Europe Standard Time",
	"Europe/Paris": "Romance Standard Time", "Europe/Madrid": "Romance Standard Time",
	"Europe/Rome": "W. Europe Standard Time", "Europe/Zurich": "W. Europe Standard Time",
	"Europe/Vienna": "W. Europe Standard Time", "Europe/Stockholm": "W. Europe Standard Time",
	"Europe/Oslo": "W. Europe Standard Time", "Europe/Copenhagen": "Romance Standard Time",
	"Europe/Brussels": "Romance Standard Time", "Europe/Luxembourg": "W. Europe Standard Time",
	"Europe/Warsaw": "Central European Standard Time", "Europe/Prague": "Central Europe Standard Time",
	"Europe/Bratislava": "Central Europe Standard Time", "Europe/Budapest": "Central Europe Standard Time",
	"Europe/Ljubljana": "Central Europe Standard Time", "Europe/Zagreb": "Central Europe Standard Time",
	"Europe/Bucharest": "GTB Standard Time", "Europe/Athens": "GTB Standard Time",
	"Europe/Sofia": "FLE Standard Time", "Europe/Helsinki": "FLE Standard Time",
	"Europe/Tallinn": "FLE Standard Time", "Europe/Riga": "FLE Standard Time",
	"Europe/Vilnius": "FLE Standard Time", "Europe/Nicosia": "GTB Standard Time",
	"Europe/Lisbon": "GMT Standard Time", "Europe/Malta": "W. Europe Standard Time",
	"Europe/Vaduz": "W. Europe Standard Time", "Atlantic/Reykjavik": "Greenwich Standard Time",
	"Asia/Dubai": "Arabian Standard Time", "Asia/Riyadh": "Arab Standard Time",
	"Asia/Qatar": "Arab Standard Time", "Asia/Kuwait": "Arab Standard Time",
	"Asia/Bahrain": "Arab Standard Time", "Asia/Muscat": "Arabian Standard Time",
	"Asia/Jerusalem": "Israel Standard Time", "Asia/Kolkata": "India Standard Time",
	"Asia/Singapore": "Singapore Standard Time", "Asia/Tokyo": "Tokyo Standard Time",
	"Asia/Seoul": "Korea Standard Time", "Asia/Taipei": "Taipei Standard Time",
	"Asia/Hong_Kong":   "China Standard Time",
	"Australia/Sydney": "AUS Eastern Standard Time", "Australia/Perth": "W. Australia Standard Time",
	"Pacific/Auckland": "New Zealand Standard Time",
}

var countryToWindowsTZFallback = map[string]string{
	"US": "Eastern Standard Time", "CA": "Eastern Standard Time", "MX": "Central Standard Time (Mexico)",
	"BR": "E. South America Standard Time", "GB": "GMT Standard Time", "IE": "GMT Standard Time",
	"DE": "W. Europe Standard Time", "NL": "W. Europe Standard Time", "FR": "Romance Standard Time",
	"ES": "Romance Standard Time", "IT": "W. Europe Standard Time", "CH": "W. Europe Standard Time",
	"AT": "W. Europe Standard Time", "BE": "Romance Standard Time", "SE": "W. Europe Standard Time",
	"NO": "W. Europe Standard Time", "DK": "Romance Standard Time", "LU": "W. Europe Standard Time",
	"MT": "W. Europe Standard Time", "LI": "W. Europe Standard Time", "PL": "Central European Standard Time",
	"CZ": "Central Europe Standard Time", "SK": "Central Europe Standard Time", "HU": "Central Europe Standard Time",
	"SI": "Central Europe Standard Time", "HR": "Central Europe Standard Time", "RO": "GTB Standard Time",
	"GR": "GTB Standard Time", "CY": "GTB Standard Time", "BG": "FLE Standard Time",
	"FI": "FLE Standard Time", "EE": "FLE Standard Time", "LV": "FLE Standard Time",
	"LT": "FLE Standard Time", "PT": "GMT Standard Time", "IS": "Greenwich Standard Time",
	"AE": "Arabian Standard Time", "OM": "Arabian Standard Time", "SA": "Arab Standard Time",
	"QA": "Arab Standard Time", "KW": "Arab Standard Time", "BH": "Arab Standard Time",
	"IL": "Israel Standard Time", "IN": "India Standard Time", "SG": "Singapore Standard Time",
	"JP": "Tokyo Standard Time", "KR": "Korea Standard Time", "TW": "Taipei Standard Time",
	"HK": "China Standard Time", "AU": "AUS Eastern Standard Time", "NZ": "New Zealand Standard Time",
}

var countryToLocale = map[string]string{
	"US": "en-US", "CA": "en-CA", "MX": "es-MX", "BR": "pt-BR",
	"GB": "en-GB", "IE": "en-IE", "DE": "de-DE", "NL": "nl-NL",
	"FR": "fr-FR", "ES": "es-ES", "IT": "it-IT", "CH": "de-CH",
	"AT": "de-AT", "BE": "nl-BE", "SE": "sv-SE", "NO": "nb-NO",
	"DK": "da-DK", "LU": "fr-LU", "MT": "en-MT", "LI": "de-LI",
	"PL": "pl-PL", "CZ": "cs-CZ", "SK": "sk-SK", "HU": "hu-HU",
	"SI": "sl-SI", "HR": "hr-HR", "RO": "ro-RO", "GR": "el-GR",
	"CY": "el-CY", "BG": "bg-BG", "FI": "fi-FI", "EE": "et-EE",
	"LV": "lv-LV", "LT": "lt-LT", "PT": "pt-PT", "IS": "is-IS",
	"AE": "ar-AE", "OM": "ar-OM", "SA": "ar-SA", "QA": "ar-QA",
	"KW": "ar-KW", "BH": "ar-BH", "IL": "he-IL", "IN": "en-IN",
	"SG": "en-SG", "JP": "ja-JP", "KR": "ko-KR", "TW": "zh-TW",
	"HK": "zh-HK", "AU": "en-AU", "NZ": "en-NZ",
}

// MapTimezoneAndLocale resolves a Windows timezone ID and BCP-47 locale
// from IANA TZ + country code. Unknown inputs resolve to empty strings;
// the caller must treat that as an explicit error, never guess.
func MapTimezoneAndLocale(ianaTZ, countryCode string) (winTZ, locale string) {
	cc := strings.ToUpper(strings.TrimSpace(countryCode))
	if tz, ok := ianaToWindowsTZ[strings.TrimSpace(ianaTZ)]; ok {
		winTZ = tz
	} else if tz, ok := countryToWindowsTZFallback[cc]; ok {
		winTZ = tz
	}
	locale = countryToLocale[cc]
	return winTZ, locale
}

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

// geoCacheTTL bounds how long a geo result may be reused. The exit can
// flip provider-side at any time, so a process-lifetime cache can keep
// asserting a country the traffic no longer exits from.
const geoCacheTTL = 60 * time.Second

type geoCacheEntry struct {
	geo *GeoProfile
	at  time.Time
}

var (
	geoMu    sync.Mutex
	geoCache = map[string]geoCacheEntry{}
)

// geoSource is one HTTPS geo lookup endpoint. Both sources are queried
// through the same transport and must agree on the country; a single
// source answering is accepted but marked non-consensus, and a country
// disagreement is an error, never a coin flip.
type geoSource struct {
	name string
	url  string
}

var geoSources = []geoSource{
	{"ipapi.co", "https://ipapi.co/json/"},
	{"ipwho.is", "https://ipwho.is/"},
}

type rawGeo struct {
	source      string
	ip          string
	country     string
	countryCode string
	timezone    string
}

// DetectExitGeo queries HTTPS geo sources through the given proxyURL and
// requires country consensus when both answer. It is fail-closed: an empty
// or invalid proxyURL is an error, never a direct lookup from the real IP.
// Results are cached per proxyURL for geoCacheTTL.
func DetectExitGeo(proxyURL string) (*GeoProfile, error) {
	transport, err := proxy.HTTPTransportForProxy(proxyURL)
	if err != nil {
		return nil, err
	}
	return detectExitGeo(proxyURL, transport)
}

// DetectExitGeoDirect queries the geo sources directly, without a proxy.
// Only for explicit --allow-direct opt-ins; the lookup leaves from the
// real IP.
func DetectExitGeoDirect() (*GeoProfile, error) {
	return detectExitGeo("", proxy.DirectTransport())
}

func detectExitGeo(cacheKey string, transport *http.Transport) (*GeoProfile, error) {
	geoMu.Lock()
	if cached, ok := geoCache[cacheKey]; ok && time.Since(cached.at) < geoCacheTTL {
		geoMu.Unlock()
		return cached.geo, nil
	}
	geoMu.Unlock()

	client := &http.Client{
		Timeout:   10 * time.Second,
		Transport: transport,
	}
	var results []*rawGeo
	var errs []string
	for _, src := range geoSources {
		raw, err := queryGeoSource(client, src)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", src.name, err))
			continue
		}
		results = append(results, raw)
	}
	geo, err := mergeGeoResults(results)
	if err != nil {
		if len(errs) > 0 {
			return nil, fmt.Errorf("%w (source errors: %s)", err, strings.Join(errs, "; "))
		}
		return nil, err
	}
	geoMu.Lock()
	geoCache[cacheKey] = geoCacheEntry{geo: geo, at: time.Now()}
	geoMu.Unlock()
	return geo, nil
}

func queryGeoSource(client *http.Client, src geoSource) (*rawGeo, error) {
	req, err := http.NewRequest(http.MethodGet, src.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "MuseCleaner/0.6")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return nil, err
	}
	switch src.name {
	case "ipapi.co":
		var raw struct {
			IP          string `json:"ip"`
			CountryName string `json:"country_name"`
			CountryCode string `json:"country_code"`
			Timezone    string `json:"timezone"`
			Error       bool   `json:"error"`
			Reason      string `json:"reason"`
		}
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, err
		}
		if raw.Error || raw.CountryCode == "" {
			return nil, fmt.Errorf("lookup failed: %s", raw.Reason)
		}
		return &rawGeo{source: src.name, ip: raw.IP, country: raw.CountryName, countryCode: raw.CountryCode, timezone: raw.Timezone}, nil
	case "ipwho.is":
		var raw struct {
			IP          string `json:"ip"`
			Success     bool   `json:"success"`
			Country     string `json:"country"`
			CountryCode string `json:"country_code"`
			Timezone    struct {
				ID string `json:"id"`
			} `json:"timezone"`
		}
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, err
		}
		if !raw.Success || raw.CountryCode == "" {
			return nil, fmt.Errorf("lookup failed")
		}
		return &rawGeo{source: src.name, ip: raw.IP, country: raw.Country, countryCode: raw.CountryCode, timezone: raw.Timezone.ID}, nil
	default:
		return nil, fmt.Errorf("unknown geo source %q", src.name)
	}
}

// mergeGeoResults builds the profile from the answering sources. Two
// answers must agree on the country code; disagreement means the exit is
// ambiguous (split routing or a flipping pool) and is an error.
func mergeGeoResults(results []*rawGeo) (*GeoProfile, error) {
	if len(results) == 0 {
		return nil, fmt.Errorf("geo lookup failed on all sources")
	}
	first := results[0]
	for _, other := range results[1:] {
		if !strings.EqualFold(other.countryCode, first.countryCode) {
			return nil, fmt.Errorf("geo sources disagree on exit country: %s says %s (%s), %s says %s (%s)",
				first.source, first.countryCode, first.ip, other.source, other.countryCode, other.ip)
		}
	}
	winTZ, locale := MapTimezoneAndLocale(first.timezone, first.countryCode)
	sources := make([]string, len(results))
	for i, r := range results {
		sources[i] = r.source
	}
	return &GeoProfile{
		IP:              first.ip,
		Country:         first.country,
		CountryCode:     strings.ToUpper(first.countryCode),
		IANATimezone:    first.timezone,
		WindowsTimezone: winTZ,
		Locale:          locale,
		GeoID:           GeoIDFor(first.countryCode),
		Source:          strings.Join(sources, "+"),
		Consensus:       len(results) > 1,
	}, nil
}

// ProbeMetaThroughProxy verifies Meta is reachable through the active
// proxy itself, catching split-tunneling where geo lookups exit via the
// proxy but Muse traffic would not (or vice versa). Any HTTP response
// counts as reachable; only a transport error fails.
func ProbeMetaThroughProxy(proxyURL string) error {
	transport, err := proxy.HTTPTransportForProxy(proxyURL)
	if err != nil {
		return err
	}
	client := &http.Client{
		Timeout:   10 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequest(http.MethodHead, "https://muse.ai", nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "MuseCleaner/0.6")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Meta unreachable through the proxy (possible split-tunneling): %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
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
