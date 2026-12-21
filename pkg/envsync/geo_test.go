package envsync

import "testing"

// A4: two geo sources must agree on the exit country; disagreement is an
// error, a single answer is accepted but marked non-consensus.
func TestMergeGeoResultsConsensus(t *testing.T) {
	geo, err := mergeGeoResults([]*rawGeo{
		{source: "ipapi.co", ip: "107.181.134.220", country: "United Kingdom", countryCode: "GB", timezone: "Europe/London"},
		{source: "ipwho.is", ip: "107.181.134.220", country: "United Kingdom", countryCode: "gb", timezone: "Europe/London"},
	})
	if err != nil {
		t.Fatalf("consensus merge error = %v", err)
	}
	if !geo.Consensus || geo.CountryCode != "GB" || geo.Source != "ipapi.co+ipwho.is" {
		t.Fatalf("consensus merge = %+v", geo)
	}
	if geo.WindowsTimezone != "GMT Standard Time" || geo.Locale != "en-GB" {
		t.Fatalf("mapped settings = %s / %s", geo.WindowsTimezone, geo.Locale)
	}
}

func TestMergeGeoResultsDisagreementFails(t *testing.T) {
	_, err := mergeGeoResults([]*rawGeo{
		{source: "ipapi.co", ip: "1.2.3.4", countryCode: "GB", timezone: "Europe/London"},
		{source: "ipwho.is", ip: "5.6.7.8", countryCode: "IR", timezone: "Asia/Tehran"},
	})
	if err == nil {
		t.Fatal("disagreeing sources must be an error")
	}
}

func TestMergeGeoResultsSingleSource(t *testing.T) {
	geo, err := mergeGeoResults([]*rawGeo{
		{source: "ipwho.is", ip: "192.209.62.115", country: "Netherlands", countryCode: "NL", timezone: "Europe/Amsterdam"},
	})
	if err != nil {
		t.Fatalf("single source error = %v", err)
	}
	if geo.Consensus {
		t.Fatal("single source must not claim consensus")
	}
	if _, err := mergeGeoResults(nil); err == nil {
		t.Fatal("no sources must be an error")
	}
}
