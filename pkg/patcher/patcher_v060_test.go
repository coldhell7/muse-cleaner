package patcher

import (
	"os"
	"testing"
)

func TestV060PatchDefinitionsValid(t *testing.T) {
	if len(DefaultAuthPatches) != 14 {
		t.Fatalf("expected 14 DefaultAuthPatches entries, got %d", len(DefaultAuthPatches))
	}
	if len(DefaultRootPatches) != 2 {
		t.Fatalf("expected 2 DefaultRootPatches entries, got %d", len(DefaultRootPatches))
	}
	for _, list := range [][]GatePatch{DefaultAuthPatches, DefaultRootPatches} {
		for _, gp := range list {
			if gp.Name == "" || gp.MethodName == "" {
				t.Fatalf("patch missing Name or MethodName: %+v", gp)
			}
			if len(gp.ExpectedPrefix) == 0 || len(gp.ReplacementIL) == 0 {
				t.Fatalf("patch %q missing ExpectedPrefix or ReplacementIL", gp.Name)
			}
			if gp.Offset < 0 {
				t.Fatalf("patch %q has negative Offset %d", gp.Name, gp.Offset)
			}
			if gp.Offset > 0 && len(gp.ExpectedAtOffset) == 0 {
				t.Fatalf("patch %q with Offset > 0 must specify ExpectedAtOffset", gp.Name)
			}
		}
	}
}

func TestV060BytesMatchAt(t *testing.T) {
	buf := []byte{0xAA, 0xBB, 0x73, 0x71, 0x01, 0x02, 0x2d, 0x07, 0x2a}
	ilStart, ilLen := 2, 7
	if !bytesMatchAt(buf, ilStart, ilLen, 0, []byte{0x73, 0x71}) {
		t.Fatal("expected prefix match at offset 0")
	}
	if !bytesMatchAt(buf, ilStart, ilLen, 3, []byte{0x02, 0x2d, 0x07}) {
		t.Fatal("expected match at offset 3")
	}
	if bytesMatchAt(buf, ilStart, ilLen, 5, []byte{0x07, 0x2a, 0x99}) {
		t.Fatal("expected out-of-bounds match to fail")
	}
	if bytesMatchAt(buf, ilStart, ilLen, 3, []byte{0x16, 0x2d, 0x07}) {
		t.Fatal("expected mismatched bytes to fail")
	}
}

func TestV065MaskedMatchAndSupportedVersions(t *testing.T) {
	if !IsSupportedVersion("6.27.0.0") || !IsSupportedVersion("6.36.100.0") {
		t.Fatal("expected both 6.27.0.0 and 6.36.100.0 to be supported")
	}
	if IsSupportedVersion("9.99.0.0") {
		t.Fatal("unexpected support for unknown version")
	}

	// Wildcard byte at index 2 (shifted metadata token)
	buf := []byte{0x02, 0x7b, 0x2a, 0x0f, 0x00, 0x04, 0x2a}
	expected := []byte{0x02, 0x7b, 0x24, 0x0f, 0x00, 0x04, 0x2a}
	mask := []byte{0xff, 0xff, 0x00, 0xff, 0xff, 0xff, 0xff}
	if !bytesMatchMaskedAt(buf, 0, len(buf), 0, expected, mask) {
		t.Fatal("expected masked match to succeed with shifted token byte")
	}

	dir636 := `C:\anti\muse-cleaner\work\unpacked-6.36.100.0`
	if _, err := os.Stat(dir636); err == nil {
		rep, err := PatchUnpackedDirWithOptions(dir636, PatchOptions{DryRun: true})
		if err != nil {
			t.Fatalf("dry-run patch on 6.36.100.0 failed: %v", err)
		}
		if rep.MethodsCount != 22 {
			t.Fatalf("expected 22 matched methods (16 gate + 6 telemetry) in 6.36.100.0, got %d", rep.MethodsCount)
		}
	}
}
