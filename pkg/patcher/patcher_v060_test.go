package patcher

import "testing"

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
