package envsync

import "testing"

// Every launched market must resolve timezone + locale; nothing outside
// the allowlist may silently fall back to US settings.
func TestAllowlistCoverage(t *testing.T) {
	if LaunchedMarketCount() != 51 {
		t.Fatalf("allowlist = %d markets, want 51 (50 countries + Hong Kong)", LaunchedMarketCount())
	}
	for cc := range launchedMarkets {
		tz, loc := MapTimezoneAndLocale("", cc)
		if tz == "" || loc == "" {
			t.Fatalf("%s: tz=%q locale=%q, want both mapped", cc, tz, loc)
		}
	}
	for _, cc := range []string{"IR", "TR", "RU", "PK", "CN", ""} {
		if IsLaunchedMarket(cc) {
			t.Fatalf("%s must not be a launched market", cc)
		}
		if tz, loc := MapTimezoneAndLocale("", cc); tz != "" || loc != "" {
			t.Fatalf("%s: silent fallback tz=%q locale=%q", cc, tz, loc)
		}
	}
	if WindowsAppAvailable("IL") || !WindowsAppAvailable("GB") {
		t.Fatal("Windows app availability: IL must be false, GB true")
	}
}
