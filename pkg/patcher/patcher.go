package patcher

import (
	"crypto/sha256"
	"debug/pe"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dalroot/muse-cleaner/pkg/win32"
)

// EvidenceVersion is the primary Muse build the patch set was verified against.
const EvidenceVersion = "6.27.0.0"

// SupportedVersions lists all Muse builds verified against the current patch set.
var SupportedVersions = []string{"6.27.0.0", "6.36.100.0"}

// IsSupportedVersion reports whether v is a verified Muse package version.
func IsSupportedVersion(v string) bool {
	for _, sv := range SupportedVersions {
		if sv == v {
			return true
		}
	}
	return false
}

// PatchSidecar records the provenance of a .musebak backup.
type PatchSidecar struct {
	File           string `json:"file"`
	SHA256         string `json:"sha256"`
	Size           int64  `json:"size"`
	PackageVersion string `json:"packageVersion"`
}

func sidecarPath(dllPath string) string { return dllPath + ".musebak.json" }

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// WriteSidecar stores backup provenance next to the .musebak file.
func WriteSidecar(dllPath string, original []byte, packageVersion string) error {
	sc := PatchSidecar{
		File:           filepath.Base(dllPath),
		SHA256:         sha256Hex(original),
		Size:           int64(len(original)),
		PackageVersion: packageVersion,
	}
	data, err := json.MarshalIndent(sc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(sidecarPath(dllPath), data, 0o644)
}

// ReadSidecar loads backup provenance; ok=false when absent/unreadable.
func ReadSidecar(dllPath string) (PatchSidecar, bool) {
	data, err := os.ReadFile(sidecarPath(dllPath))
	if err != nil {
		return PatchSidecar{}, false
	}
	var sc PatchSidecar
	if err := json.Unmarshal(data, &sc); err != nil {
		return PatchSidecar{}, false
	}
	return sc, true
}

// PackageVersionOf reads the file version of Muse.Root.exe in dir.
func PackageVersionOf(dir string) string {
	v, err := win32.FileVersion(filepath.Join(dir, "Muse.Root.exe"))
	if err != nil {
		return ""
	}
	return v
}

// GatePatch defines a named .NET IL method patch inside a PE/CLI assembly.
type GatePatch struct {
	Name       string
	MethodName string
	// ExpectedPrefix optionally verifies the original IL bytes so overloaded/same-named methods are never touched.
	ExpectedPrefix []byte
	// ExpectedMask optionally masks ExpectedPrefix (0x00 = wildcard byte for shifted metadata tokens, 0xff = exact).
	ExpectedMask []byte
	// Offset optionally writes ReplacementIL at a non-zero byte offset inside the IL body instead of replacing from offset 0.
	Offset int
	// ExpectedAtOffset optionally verifies the original IL bytes at Offset before patching in-place.
	ExpectedAtOffset []byte
	// ReplacementIL replaces the start of the method IL body (or the slice at Offset when Offset > 0).
	ReplacementIL []byte
}

// PatchReport summarizes the patches applied to a target directory.
type PatchReport struct {
	TargetDir    string
	FilesPatched []string
	MethodsCount int
	DryRun       bool
}

// DefaultAuthPatches target Muse.Auth.dll (Muse v6.27.0.0):
// decide, geo, geogated, isgeogated, cvmoffer, eligible, age, forceoffer.
var DefaultAuthPatches = []GatePatch{
	{
		Name:           "Disable CVM rollout mismatch in HatchVmLease.Decide (return false)",
		MethodName:     "Decide",
		ExpectedPrefix: []byte{0x02, 0x2c, 0x0a, 0x03, 0x2c, 0x07},
		ReplacementIL:  []byte{0x16, 0x73, 0x42, 0x02, 0x00, 0x0a, 0x2a},
	},
	{
		Name:           "Report not-geoblocked in get_IsInGeoblockedRegion #1 (return false)",
		MethodName:     "get_IsInGeoblockedRegion",
		ExpectedPrefix: []byte{0x02, 0x7b, 0xc1, 0x01, 0x00, 0x04, 0x2a},
		ReplacementIL:  []byte{0x16, 0x2a},
	},
	{
		Name:           "Report not-geoblocked in get_IsInGeoblockedRegion #2 (return false)",
		MethodName:     "get_IsInGeoblockedRegion",
		ExpectedPrefix: []byte{0x02, 0x7b, 0xe8, 0x01, 0x00, 0x04, 0x2a},
		ReplacementIL:  []byte{0x16, 0x2a},
	},
	{
		Name:             "Force non-geogated branch in GeoGated (keep object construction)",
		MethodName:       "GeoGated",
		ExpectedPrefix:   []byte{0x73, 0x71, 0x01, 0x00, 0x0a, 0x25, 0x72, 0x57, 0xf0, 0x00, 0x70},
		Offset:           11,
		ExpectedAtOffset: []byte{0x02, 0x2d, 0x07},
		ReplacementIL:    []byte{0x16, 0x2d, 0x07},
	},
	{
		Name:           "Report not-geogated in get_IsGeoGated #1 (return false)",
		MethodName:     "get_IsGeoGated",
		ExpectedPrefix: []byte{0x02, 0x7b, 0x24, 0x0f, 0x00, 0x04, 0x2a},
		ExpectedMask:   []byte{0xff, 0xff, 0x00, 0xff, 0xff, 0xff, 0xff},
		ReplacementIL:  []byte{0x16, 0x2a},
	},
	{
		Name:           "Report not-geogated in get_IsGeoGated #2 (return false)",
		MethodName:     "get_IsGeoGated",
		ExpectedPrefix: []byte{0x02, 0x7b, 0x26, 0x0f, 0x00, 0x04, 0x2a},
		ExpectedMask:   []byte{0xff, 0xff, 0x00, 0xff, 0xff, 0xff, 0xff},
		ReplacementIL:  []byte{0x16, 0x2a},
	},
	{
		Name:           "Report not-geogated in get_IsGeoGated #3 (return false)",
		MethodName:     "get_IsGeoGated",
		ExpectedPrefix: []byte{0x02, 0x7b, 0x28, 0x0f, 0x00, 0x04, 0x2a},
		ExpectedMask:   []byte{0xff, 0xff, 0x00, 0xff, 0xff, 0xff, 0xff},
		ReplacementIL:  []byte{0x16, 0x2a},
	},
	{
		Name:           "Disable CVM offer enabled flag in get_ConfidentialVMOfferEnabled (return false)",
		MethodName:     "get_ConfidentialVMOfferEnabled",
		ExpectedPrefix: []byte{0x02, 0x7b, 0x09, 0x02, 0x00, 0x04, 0x2a},
		ReplacementIL:  []byte{0x16, 0x2a},
	},
	{
		Name:           "Disable CVM offer in get_OffersConfidentialVM #1 (return false)",
		MethodName:     "get_OffersConfidentialVM",
		ExpectedPrefix: []byte{0x02, 0x7b, 0xd7, 0x00, 0x00, 0x04, 0x2a},
		ReplacementIL:  []byte{0x16, 0x2a},
	},
	{
		Name:           "Disable CVM offer in get_OffersConfidentialVM #2 (return false)",
		MethodName:     "get_OffersConfidentialVM",
		ExpectedPrefix: []byte{0x02, 0x28, 0xf2, 0x04, 0x00, 0x06, 0x2c, 0x3f},
		ReplacementIL:  []byte{0x16, 0x2a},
	},
	{
		Name:           "Report eligible in get_IsEligible #1 (return true)",
		MethodName:     "get_IsEligible",
		ExpectedPrefix: []byte{0x02, 0x7b, 0xec, 0x24, 0x00, 0x04, 0x2a},
		ExpectedMask:   []byte{0xff, 0xff, 0x00, 0xff, 0xff, 0xff, 0xff},
		ReplacementIL:  []byte{0x17, 0x2a},
	},
	{
		Name:           "Report eligible in get_IsEligible #2 (return true)",
		MethodName:     "get_IsEligible",
		ExpectedPrefix: []byte{0x02, 0x7b, 0x0f, 0x25, 0x00, 0x04, 0x2a},
		ExpectedMask:   []byte{0xff, 0xff, 0x00, 0xff, 0xff, 0xff, 0xff},
		ReplacementIL:  []byte{0x17, 0x2a},
	},
	{
		Name:           "Bypass age block in IsAgeBlocked (return false)",
		MethodName:     "IsAgeBlocked",
		ExpectedPrefix: []byte{0x02, 0x6f, 0xf8, 0x04, 0x00, 0x06, 0x2d, 0x02, 0x16, 0x2a},
		ReplacementIL:  []byte{0x16, 0x2a},
	},
	{
		Name:           "Disable forced offer in get_ForcesOffer (return false)",
		MethodName:     "get_ForcesOffer",
		ExpectedPrefix: []byte{0x7e, 0x5d, 0x0b, 0x00, 0x04, 0x2a},
		ReplacementIL:  []byte{0x16, 0x2a},
	},
}

// DefaultRootPatches target Muse.Root.dll (Muse v6.27.0.0 - v6.36.100.0):
// novm, device.
var DefaultRootPatches = []GatePatch{
	{
		Name:           "Always allow in-place NoVm recheck in RechecksNoVmInPlace (return true)",
		MethodName:     "RechecksNoVmInPlace",
		ExpectedPrefix: []byte{0x02, 0x7b, 0x52, 0x02, 0x00, 0x04},
		ExpectedMask:   []byte{0xff, 0xff, 0x00, 0xff, 0xff, 0xff},
		ReplacementIL:  []byte{0x17, 0x2a},
	},
	{
		Name:           "Report device eligible in <IsDeviceEligibleAsync>b__8_0 (return true)",
		MethodName:     "<IsDeviceEligibleAsync>b__8_0",
		ExpectedPrefix: []byte{0x12, 0x00, 0x28, 0x1b, 0x15, 0x00, 0x06, 0x2d, 0x05},
		ExpectedMask:   []byte{0xff, 0xff, 0xff, 0x00, 0xff, 0xff, 0xff, 0xff, 0xff},
		ReplacementIL:  []byte{0x17, 0x2a},
	},
}

// DefaultTelemetryAuthPatches disable outbound CAA auth event forwarding in Muse.Auth.dll.
var DefaultTelemetryAuthPatches = []GatePatch{
	{
		Name:           "Disable CAA auth event recording in CaaAuthEventForwarder.Record (ret)",
		MethodName:     "Record",
		ExpectedPrefix: []byte{0x73, 0x3f, 0x2d, 0x00, 0x06, 0x0a, 0x06, 0x02, 0x7d, 0x26, 0x12, 0x00, 0x04},
		ReplacementIL:  []byte{0x2a},
	},
	{
		Name:           "Disable CAA auth event flushing in CaaAuthEventForwarder.Flush (ret)",
		MethodName:     "Flush",
		ExpectedPrefix: []byte{0x73, 0x42, 0x2d, 0x00, 0x06, 0x0a, 0x06, 0x02, 0x7d, 0x28, 0x12, 0x00, 0x04},
		ReplacementIL:  []byte{0x2a},
	},
}

// DefaultTelemetryRootPatches disable WebView2 telemetry relay in Muse.Root.dll.
var DefaultTelemetryRootPatches = []GatePatch{
	{
		Name:           "Disable WebView2 telemetry relay in EmbedTelemetryPoster.Relay (ret)",
		MethodName:     "Relay",
		ExpectedPrefix: []byte{0x02, 0x7b, 0xda, 0x05, 0x00, 0x04, 0x6f, 0x58, 0x01, 0x00, 0x0a},
		ReplacementIL:  []byte{0x2a},
	},
}

// DefaultTelemetryCorePatches disable native Falco logging and upload in Muse.Core.dll.
var DefaultTelemetryCorePatches = []GatePatch{
	{
		Name:           "Disable Falco native log in FalcoNative.Log (return 0)",
		MethodName:     "Log",
		ExpectedPrefix: []byte{0x02, 0x7b, 0xed, 0x13, 0x00, 0x04, 0x03, 0x04, 0x6f, 0x03, 0x4a, 0x00, 0x06, 0x2a},
		ReplacementIL:  []byte{0x16, 0x2a},
	},
	{
		Name:           "Disable Falco upload queue in FalcoUpload.Add (ret)",
		MethodName:     "Add",
		ExpectedPrefix: []byte{0x04, 0x14, 0x6f, 0x85, 0x02, 0x00, 0x0a, 0x0a, 0x02, 0x7b, 0x02, 0x14, 0x00, 0x04},
		ReplacementIL:  []byte{0x2a},
	},
	{
		Name:           "Disable Falco upload send in FalcoUpload.Send (ret)",
		MethodName:     "Send",
		ExpectedPrefix: []byte{0x02, 0x7b, 0xfd, 0x13, 0x00, 0x04, 0x03, 0x04, 0x6f, 0xc0, 0x22, 0x00, 0x06},
		ReplacementIL:  []byte{0x2a},
	},
}

// PatchOptions controls PatchUnpackedDirWithOptions.
type PatchOptions struct {
	DryRun bool
	Force  bool // patch even when the package version differs from EvidenceVersion
}

// PatchUnpackedDir applies the CVM compatibility fix to Muse.Auth.dll inside an unpacked MSIX directory,
// creating .musebak backups before modifying any file.
func PatchUnpackedDir(unpackedDir string, dryRun bool) (*PatchReport, error) {
	return PatchUnpackedDirWithOptions(unpackedDir, PatchOptions{DryRun: dryRun})
}

// PatchUnpackedDirWithOptions is PatchUnpackedDir with a version gate:
// it refuses to patch builds other than EvidenceVersion unless Force is set,
// stamps backups with SHA-256 + package version, refreshes stale backups
// when the DLL changed, and verifies the patched bytes after writing.
func PatchUnpackedDirWithOptions(unpackedDir string, opts PatchOptions) (*PatchReport, error) {
	dryRun := opts.DryRun
	pkgVersion := PackageVersionOf(unpackedDir)
	if pkgVersion != "" && !IsSupportedVersion(pkgVersion) && !opts.Force {
		return nil, fmt.Errorf("package version %s is not in supported versions (%s); re-run with --force only if you accept the risk", pkgVersion, strings.Join(SupportedVersions, ", "))
	}
	rep := &PatchReport{
		TargetDir: unpackedDir,
		DryRun:    dryRun,
	}

	targets := []struct {
		FileName string
		Patches  []GatePatch
	}{
		{FileName: "Muse.Auth.dll", Patches: append(append(append([]GatePatch(nil), DefaultAuthPatches...), DefaultTelemetryAuthPatches...), DefaultNewGateAuthPatches...)},
		{FileName: "Muse.Root.dll", Patches: append(append(append([]GatePatch(nil), DefaultRootPatches...), DefaultTelemetryRootPatches...), DefaultNewGateRootPatches...)},
		{FileName: "Muse.Core.dll", Patches: append(append([]GatePatch(nil), DefaultTelemetryCorePatches...), DefaultNewGateCorePatches...)},
	}

	for _, t := range targets {
		dllPath := filepath.Join(unpackedDir, t.FileName)
		if _, err := os.Stat(dllPath); err != nil {
			return rep, fmt.Errorf("target assembly not found: %s: %w", dllPath, err)
		}

		data, err := os.ReadFile(dllPath)
		if err != nil {
			return rep, err
		}

		patched, count, err := PatchDotNetAssemblyBytes(data, t.Patches)
		if err != nil {
			return rep, fmt.Errorf("failed patching %s: %w", t.FileName, err)
		}
		if count == 0 {
			continue
		}
		if count != len(t.Patches) {
			return rep, fmt.Errorf("partial patch match in %s: %d of %d methods matched; refusing to report success (restore from .musebak and re-patch, or the build differs from evidence)", t.FileName, count, len(t.Patches))
		}

		rep.MethodsCount += count
		rep.FilesPatched = append(rep.FilesPatched, dllPath)

		if !dryRun {
			bakPath := dllPath + ".musebak"
			// Preserve an existing .musebak if its sidecar matches the same
			// packageVersion and the backup file itself matches the sidecar
			// hash (so incremental re-patching never overwrites the clean
			// original backup). Only refresh on a genuine package update.
			needBackup := true
			if sc, ok := ReadSidecar(dllPath); ok {
				if bakData, err := os.ReadFile(bakPath); err == nil && sc.SHA256 == sha256Hex(bakData) {
					if sc.PackageVersion == "" || pkgVersion == "" || sc.PackageVersion == pkgVersion {
						needBackup = false
					}
				}
			}
			if needBackup {
				if err := os.WriteFile(bakPath, data, 0o644); err != nil {
					return rep, fmt.Errorf("failed writing backup %s: %w", bakPath, err)
				}
				if err := WriteSidecar(dllPath, data, pkgVersion); err != nil {
					return rep, fmt.Errorf("failed writing backup sidecar: %w", err)
				}
			}
			if err := os.WriteFile(dllPath, patched, 0o644); err != nil {
				return rep, fmt.Errorf("failed writing patched %s: %w", dllPath, err)
			}
			// Post-patch verification: re-read and confirm the replacement
			// IL is present and re-patching is now a no-op.
			verify, err := os.ReadFile(dllPath)
			if err != nil {
				return rep, fmt.Errorf("post-patch re-read failed: %w", err)
			}
			if _, recount, err := PatchDotNetAssemblyBytes(verify, t.Patches); err != nil || recount != 0 {
				return rep, fmt.Errorf("post-patch verification failed for %s (recount=%d, err=%v)", t.FileName, recount, err)
			}
		}
	}

	return rep, nil
}

// RestoreUnpackedDir restores .musebak backups inside an unpacked MSIX
// directory. When a sidecar exists, the backup hash must match it and the
// package version must match the sidecar version; otherwise restore is
// refused (pass force to override the version check).
func RestoreUnpackedDir(unpackedDir string) ([]string, error) {
	return RestoreUnpackedDirForce(unpackedDir, false)
}

// RestoreUnpackedDirForce is RestoreUnpackedDir with an explicit override.
func RestoreUnpackedDirForce(unpackedDir string, force bool) ([]string, error) {
	var restored []string
	pkgVersion := PackageVersionOf(unpackedDir)
	for _, name := range []string{"Muse.Auth.dll", "Muse.Root.dll", "Muse.Core.dll"} {
		dllPath := filepath.Join(unpackedDir, name)
		bakPath := dllPath + ".musebak"
		if _, err := os.Stat(bakPath); err != nil {
			continue
		}
		data, err := os.ReadFile(bakPath)
		if err != nil {
			return restored, err
		}
		if sc, ok := ReadSidecar(dllPath); ok {
			if sc.SHA256 != sha256Hex(data) {
				return restored, fmt.Errorf("backup %s hash mismatch with sidecar; refusing restore", bakPath)
			}
			if sc.PackageVersion != "" && pkgVersion != "" && sc.PackageVersion != pkgVersion && !force {
				return restored, fmt.Errorf("backup was taken from package %s but current package is %s; refusing restore without --force", sc.PackageVersion, pkgVersion)
			}
		}
		if err := os.WriteFile(dllPath, data, 0o644); err != nil {
			return restored, err
		}
		restored = append(restored, dllPath)
	}
	return restored, nil
}

// PatchDotNetAssemblyBytes locates MethodDef RVAs in a .NET PE/CLI assembly,
// patches their IL bodies, and clears ManagedNativeHeader (ReadyToRun) so CoreCLR JITs the patched IL.
func PatchDotNetAssemblyBytes(raw []byte, patches []GatePatch) ([]byte, int, error) {
	out := make([]byte, len(raw))
	copy(out, raw)

	peOff := int(binary.LittleEndian.Uint32(out[0x3c:0x40]))
	peFile, err := pe.NewFile(bytesReaderAt(out))
	if err != nil {
		return nil, 0, fmt.Errorf("invalid PE: %w", err)
	}
	defer peFile.Close()

	var cliRVA uint32
	switch oh := peFile.OptionalHeader.(type) {
	case *pe.OptionalHeader64:
		cliRVA = oh.DataDirectory[14].VirtualAddress
	case *pe.OptionalHeader32:
		cliRVA = oh.DataDirectory[14].VirtualAddress
	default:
		return nil, 0, fmt.Errorf("unsupported PE optional header")
	}
	if cliRVA == 0 {
		return nil, 0, fmt.Errorf("no CLI header in PE")
	}

	rva2off := func(rva uint32) (int, bool) {
		for _, sec := range peFile.Sections {
			end := sec.VirtualAddress + maxU32(sec.VirtualSize, sec.Size)
			if rva >= sec.VirtualAddress && rva < end {
				return int(sec.Offset + (rva - sec.VirtualAddress)), true
			}
		}
		return 0, false
	}
	_ = peOff

	cliOff, ok := rva2off(cliRVA)
	if !ok {
		return nil, 0, fmt.Errorf("cannot map CLI RVA 0x%x", cliRVA)
	}

	metaRVA := binary.LittleEndian.Uint32(out[cliOff+8 : cliOff+12])
	metaOff, ok := rva2off(metaRVA)
	if !ok {
		return nil, 0, fmt.Errorf("cannot map metadata RVA 0x%x", metaRVA)
	}

	verLen := int(binary.LittleEndian.Uint32(out[metaOff+12 : metaOff+16]))
	nStreams := int(binary.LittleEndian.Uint16(out[metaOff+16+verLen+2 : metaOff+16+verLen+4]))
	pos := metaOff + 16 + verLen + 4

	type streamInfo struct{ off, sz int }
	streams := make(map[string]streamInfo)
	for i := 0; i < nStreams; i++ {
		soff := int(binary.LittleEndian.Uint32(out[pos : pos+4]))
		ssz := int(binary.LittleEndian.Uint32(out[pos+4 : pos+8]))
		pos += 8
		nameStart := pos
		for out[pos] != 0 {
			pos++
		}
		name := string(out[nameStart:pos])
		pos = (pos + 4) &^ 3
		streams[name] = streamInfo{off: metaOff + soff, sz: ssz}
	}

	strSt, ok1 := streams["#Strings"]
	tblSt, ok2 := streams["#~"]
	if !ok1 || !ok2 {
		return nil, 0, fmt.Errorf("missing #Strings or #~ metadata stream")
	}

	getStr := func(idx int) string {
		start := strSt.off + idx
		end := start
		for end < strSt.off+strSt.sz && out[end] != 0 {
			end++
		}
		return string(out[start:end])
	}

	tOff := tblSt.off
	heaps := out[tOff+6]
	strSz := 2
	if heaps&1 != 0 {
		strSz = 4
	}
	guidSz := 2
	if heaps&2 != 0 {
		guidSz = 4
	}
	blobSz := 2
	if heaps&4 != 0 {
		blobSz = 4
	}
	valid := binary.LittleEndian.Uint64(out[tOff+8 : tOff+16])
	p := tOff + 24
	counts := make(map[int]int)
	for tid := 0; tid < 64; tid++ {
		if valid&(1<<tid) != 0 {
			counts[tid] = int(binary.LittleEndian.Uint32(out[p : p+4]))
			p += 4
		}
	}

	idxSz := func(tids []int, bits uint) int {
		mx := 0
		for _, t := range tids {
			if counts[t] > mx {
				mx = counts[t]
			}
		}
		if mx >= (1 << (16 - bits)) {
			return 4
		}
		return 2
	}
	tblIdx := func(tid int) int {
		if counts[tid] >= 65536 {
			return 4
		}
		return 2
	}

	rowSz := map[int]int{
		0: 2 + strSz + 3*guidSz,
		1: idxSz([]int{0, 1, 0x1a, 0x23}, 2) + 2*strSz,
		2: 4 + 2*strSz + idxSz([]int{2, 1, 0x1b}, 2) + tblIdx(4) + tblIdx(6),
		3: tblIdx(4),
		4: 2 + strSz + blobSz,
		5: tblIdx(6),
		6: 4 + 2 + 2 + strSz + blobSz + tblIdx(8),
	}

	for tid := 0; tid < 6; tid++ {
		p += counts[tid] * rowSz[tid]
	}

	wantMap := make(map[string][]GatePatch)
	for _, gp := range patches {
		wantMap[gp.MethodName] = append(wantMap[gp.MethodName], gp)
	}

	mCount := counts[6]
	mRowSz := rowSz[6]
	patchedCount := 0

	for i := 0; i < mCount; i++ {
		row := p + i*mRowSz
		rva := binary.LittleEndian.Uint32(out[row : row+4])
		if rva == 0 {
			continue
		}
		var nIdx int
		if strSz == 4 {
			nIdx = int(binary.LittleEndian.Uint32(out[row+8 : row+12]))
		} else {
			nIdx = int(binary.LittleEndian.Uint16(out[row+8 : row+10]))
		}
		mName := getStr(nIdx)
		candidates, match := wantMap[mName]
		if !match {
			continue
		}

		fo, ok := rva2off(rva)
		if !ok {
			continue
		}
		hdrByte := out[fo]
		var ilStart int
		var ilLen int
		if hdrByte&3 == 2 {
			// Tiny IL header (1 byte)
			ilLen = int(hdrByte >> 2)
			ilStart = fo + 1
		} else {
			// Fat IL header (12 bytes)
			ilLen = int(binary.LittleEndian.Uint32(out[fo+4 : fo+8]))
			ilStart = fo + 12
		}

		var matched *GatePatch
		for idx := range candidates {
			gp := &candidates[idx]
			if !bytesMatchMaskedAt(out, ilStart, ilLen, 0, gp.ExpectedPrefix, gp.ExpectedMask) {
				continue
			}
			if !bytesMatchAt(out, ilStart, ilLen, gp.Offset, gp.ExpectedAtOffset) {
				continue
			}
			matched = gp
			break
		}
		if matched == nil {
			continue
		}

		if matched.Offset < 0 || matched.Offset+len(matched.ReplacementIL) > ilLen {
			return nil, patchedCount, fmt.Errorf("replacement IL (offset=%d, %dB) exceeds method %s body (%dB)", matched.Offset, len(matched.ReplacementIL), mName, ilLen)
		}
		copy(out[ilStart+matched.Offset:ilStart+matched.Offset+len(matched.ReplacementIL)], matched.ReplacementIL)
		if matched.Offset == 0 {
			if hdrByte&3 == 2 {
				// Update Tiny IL header length to exact replacement length so the method ends cleanly on ret (0x2A).
				out[fo] = byte((len(matched.ReplacementIL) << 2) | 0x02)
			} else {
				// Clear CorILMethod_MoreSects (0x08) so CoreCLR JIT does not validate stale try/catch EH clauses,
				// and update Fat header CodeSize to exact replacement length.
				out[fo] &^= 0x08
				binary.LittleEndian.PutUint32(out[fo+4:fo+8], uint32(len(matched.ReplacementIL)))
				for k := ilStart + len(matched.ReplacementIL); k < ilStart+ilLen; k++ {
					out[k] = 0x2A
				}
			}
		}
		patchedCount++
	}

	if patchedCount > 0 {
		// Clear ManagedNativeHeader RVA & Size (cliOff+64..cliOff+72) so CoreCLR JITs our patched IL instead of running ReadyToRun native code.
		for j := 64; j < 72; j++ {
			out[cliOff+j] = 0
		}
	}

	return out, patchedCount, nil
}

func bytesMatchAt(buf []byte, ilStart, ilLen, offset int, expected []byte) bool {
	return bytesMatchMaskedAt(buf, ilStart, ilLen, offset, expected, nil)
}

func bytesMatchMaskedAt(buf []byte, ilStart, ilLen, offset int, expected, mask []byte) bool {
	if len(expected) == 0 {
		return true
	}
	if offset < 0 || offset+len(expected) > ilLen {
		return false
	}
	for k, b := range expected {
		if k < len(mask) && mask[k] == 0 {
			continue
		}
		if buf[ilStart+offset+k] != b {
			return false
		}
	}
	return true
}

type sliceReaderAt []byte

func bytesReaderAt(b []byte) sliceReaderAt { return sliceReaderAt(b) }

func (s sliceReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || int(off) >= len(s) {
		return 0, fmt.Errorf("offset out of range")
	}
	n := copy(p, s[off:])
	return n, nil
}

func maxU32(a, b uint32) uint32 {
	if a > b {
		return a
	}
	return b
}

// IsUnpackedPatched checks whether the current patch set is applied:
// Muse.Auth.dll and Muse.Root.dll backups exist and the live DLLs no longer
// match the original IL prefixes (re-patching would be a no-op).
func IsUnpackedPatched(unpackedDir string) bool {
	if strings.TrimSpace(unpackedDir) == "" {
		return false
	}
	checks := []struct {
		file    string
		patches []GatePatch
	}{
		{file: "Muse.Auth.dll", patches: append(append(append([]GatePatch(nil), DefaultAuthPatches...), DefaultTelemetryAuthPatches...), DefaultNewGateAuthPatches...)},
		{file: "Muse.Root.dll", patches: append(append(append([]GatePatch(nil), DefaultRootPatches...), DefaultTelemetryRootPatches...), DefaultNewGateRootPatches...)},
		{file: "Muse.Core.dll", patches: append(append([]GatePatch(nil), DefaultTelemetryCorePatches...), DefaultNewGateCorePatches...)},
	}
	for _, c := range checks {
		dllPath := filepath.Join(unpackedDir, c.file)
		if _, err := os.Stat(dllPath + ".musebak"); err != nil {
			return false
		}
		data, err := os.ReadFile(dllPath)
		if err != nil {
			return false
		}
		_, count, err := PatchDotNetAssemblyBytes(data, c.patches)
		if err != nil || count != 0 {
			return false
		}
	}
	return true
}
