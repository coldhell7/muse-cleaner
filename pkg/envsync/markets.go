package envsync

import "strings"

// Launched-market allowlist, dated 2026-12-21: Muse is available in 50
// countries plus Hong Kong (EU-27 + NO/IS/LI/CH from 2026-12-07/10, IL
// latest on 2026-12-17). An exit outside this list will be gated by Meta
// no matter how clean the tunnel is, so the exit guard rejects it instead
// of showing green. Update this list when Meta opens new markets; the
// date is part of the contract so staleness is visible in reports.
const AllowlistDate = "2026-12-21"

var launchedMarkets = map[string]bool{
	// North America / Latin America
	"US": true, "CA": true, "MX": true, "BR": true,
	// Europe: EU-27
	"AT": true, "BE": true, "BG": true, "HR": true, "CY": true,
	"CZ": true, "DK": true, "EE": true, "FI": true, "FR": true,
	"DE": true, "GR": true, "HU": true, "IE": true, "IT": true,
	"LV": true, "LT": true, "LU": true, "MT": true, "NL": true,
	"PL": true, "PT": true, "RO": true, "SK": true, "SI": true,
	"ES": true, "SE": true,
	// Europe: EFTA / UK
	"GB": true, "CH": true, "NO": true, "IS": true, "LI": true,
	// Asia-Pacific
	"JP": true, "SG": true, "KR": true, "TW": true, "HK": true,
	"AU": true, "NZ": true, "IN": true,
	// Middle East
	"SA": true, "AE": true, "QA": true, "KW": true, "OM": true,
	"BH": true, "IL": true,
}

// IsLaunchedMarket reports whether Muse has launched in the country.
func IsLaunchedMarket(countryCode string) bool {
	return launchedMarkets[strings.ToUpper(strings.TrimSpace(countryCode))]
}

// WindowsAppAvailable reports whether the Microsoft Store Windows app is
// offered in the market. Israel launched without the Store app.
func WindowsAppAvailable(countryCode string) bool {
	cc := strings.ToUpper(strings.TrimSpace(countryCode))
	return launchedMarkets[cc] && cc != "IL"
}

// LaunchedMarketCount is the allowlist size (50 countries + Hong Kong).
func LaunchedMarketCount() int { return len(launchedMarkets) }
