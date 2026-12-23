//go:build !windows

package envsync

// GeoIDFor reports 0 (unknown): the GEOID is a Windows-only concept.
func GeoIDFor(string) int { return 0 }
