//go:build windows

package envsync

import "testing"

func TestV050MapAndGeoID(t *testing.T) {
	tz, loc := MapTimezoneAndLocale("America/Los_Angeles", "US")
	if tz != "Pacific Standard Time" || loc != "en-US" {
		t.Fatalf("map = %q/%q", tz, loc)
	}
	if got := GeoIDFor("US"); got != 244 {
		t.Fatalf("GeoID US = %d, want 244", got)
	}
	if got := GeoIDFor("XX"); got != 0 {
		t.Fatalf("GeoID unknown = %d, want 0", got)
	}
}
