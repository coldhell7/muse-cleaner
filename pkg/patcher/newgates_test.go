package patcher

import "testing"

// Issue #24 new-gate definitions must be complete and uniquely prefixed
// per method so no patch can shadow another.
func TestNewGatePatchDefinitions(t *testing.T) {
	lists := map[string][]GatePatch{
		"auth": DefaultNewGateAuthPatches,
		"core": DefaultNewGateCorePatches,
		"root": DefaultNewGateRootPatches,
	}
	total := 0
	for name, list := range lists {
		seen := map[string]bool{}
		for _, gp := range list {
			total++
			if gp.Name == "" || gp.MethodName == "" || len(gp.ExpectedPrefix) == 0 || len(gp.ReplacementIL) == 0 {
				t.Fatalf("%s: incomplete patch %+v", name, gp)
			}
			if len(gp.ExpectedMask) != len(gp.ExpectedPrefix) {
				t.Fatalf("%s: mask length mismatch in %s", name, gp.Name)
			}
			key := gp.MethodName + "|" + string(gp.ExpectedPrefix)
			if seen[key] {
				t.Fatalf("%s: duplicate patch target %s", name, gp.Name)
			}
			seen[key] = true
		}
	}
	if total != 41 {
		t.Fatalf("new-gate patch count = %d, want 41", total)
	}
}
