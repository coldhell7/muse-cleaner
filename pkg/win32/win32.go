// Package win32 provides native Windows API access through stdlib syscall
// only (no external dependencies): registry, token elevation, shell
// elevation, environment broadcast, timezone/GeoID, and file version info.
package win32

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var (
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	version  = syscall.NewLazyDLL("version.dll")

	procRegOpenKeyExW         = advapi32.NewProc("RegOpenKeyExW")
	procRegCreateKeyExW       = advapi32.NewProc("RegCreateKeyExW")
	procRegQueryValueExW      = advapi32.NewProc("RegQueryValueExW")
	procRegSetValueExW        = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW       = advapi32.NewProc("RegDeleteValueW")
	procRegEnumKeyExW         = advapi32.NewProc("RegEnumKeyExW")
	procRegCloseKey           = advapi32.NewProc("RegCloseKey")
	procOpenProcessToken      = advapi32.NewProc("OpenProcessToken")
	procGetTokenInfo          = advapi32.NewProc("GetTokenInformation")
	procLookupPrivilegeValueW = advapi32.NewProc("LookupPrivilegeValueW")
	procAdjustTokenPrivileges = advapi32.NewProc("AdjustTokenPrivileges")
	procSendMessageTimeout    = user32.NewProc("SendMessageTimeoutW")
	procShellExecuteExW       = shell32.NewProc("ShellExecuteExW")
	procWaitForSingle         = kernel32.NewProc("WaitForSingleObject")
	procCloseHandle           = kernel32.NewProc("CloseHandle")
	procGetCurrentProcess     = kernel32.NewProc("GetCurrentProcess")
	procSetTimeZoneInfo       = kernel32.NewProc("SetTimeZoneInformation")
	procGetTimeZoneInfo       = kernel32.NewProc("GetTimeZoneInformation")
	procSetUserGeoID          = kernel32.NewProc("SetUserGeoID")
	procGetLocaleInfoEx       = kernel32.NewProc("GetLocaleInfoEx")
	procGetFileVerInfoSize    = version.NewProc("GetFileVersionInfoSizeW")
	procGetFileVerInfo        = version.NewProc("GetFileVersionInfoW")
	procVerQueryValue         = version.NewProc("VerQueryValueW")
)

const (
	HKCU = uintptr(0x80000001)
	HKLM = uintptr(0x80000002)

	keyRead      = 0x20019 // KEY_READ
	keyWrite     = 0x20006 // KEY_WRITE
	keyAllAccess = 0xF003F

	regSZ    = 1
	regDWORD = 4

	errorSuccess     = 0
	errorMoreData    = 234
	errorNoMoreItems = 259
)

func utf16Ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func utf16Str(buf []uint16) string {
	return syscall.UTF16ToString(buf)
}

// RegKey is an open registry key handle.
type RegKey uintptr

// OpenKey opens an existing registry key.
func OpenKey(root uintptr, path string, write bool) (RegKey, error) {
	access := uintptr(keyRead)
	if write {
		access = keyAllAccess
	}
	var h uintptr
	r, _, _ := procRegOpenKeyExW.Call(root, uintptr(unsafe.Pointer(utf16Ptr(path))), 0, access, uintptr(unsafe.Pointer(&h)))
	if r != errorSuccess {
		return 0, fmt.Errorf("RegOpenKeyEx %s failed: %d", path, r)
	}
	return RegKey(h), nil
}

// CreateKey opens or creates a registry key.
func CreateKey(root uintptr, path string) (RegKey, error) {
	var h uintptr
	var disp uint32
	r, _, _ := procRegCreateKeyExW.Call(root, uintptr(unsafe.Pointer(utf16Ptr(path))), 0, 0, 0, keyAllAccess, 0, uintptr(unsafe.Pointer(&h)), uintptr(unsafe.Pointer(&disp)))
	if r != errorSuccess {
		return 0, fmt.Errorf("RegCreateKeyEx %s failed: %d", path, r)
	}
	return RegKey(h), nil
}

// Close releases the key handle.
func (k RegKey) Close() {
	if k != 0 {
		procRegCloseKey.Call(uintptr(k))
	}
}

// ReadString reads a REG_SZ/REG_EXPAND_SZ value; ok=false when absent.
func (k RegKey) ReadString(name string) (string, bool) {
	var typ uint32
	var size uint32
	r, _, _ := procRegQueryValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(utf16Ptr(name))), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&size)))
	if r != errorSuccess || size == 0 {
		return "", false
	}
	buf := make([]byte, size)
	r, _, _ = procRegQueryValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(utf16Ptr(name))), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r != errorSuccess {
		return "", false
	}
	u16 := make([]uint16, size/2)
	for i := range u16 {
		u16[i] = uint16(buf[2*i]) | uint16(buf[2*i+1])<<8
	}
	return utf16Str(u16), true
}

// ReadDWORD reads a REG_DWORD value; ok=false when absent.
func (k RegKey) ReadDWORD(name string) (uint32, bool) {
	var typ, size, val uint32
	size = 4
	r, _, _ := procRegQueryValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(utf16Ptr(name))), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&val)), uintptr(unsafe.Pointer(&size)))
	if r != errorSuccess {
		return 0, false
	}
	return val, true
}

// ReadBinary reads a REG_BINARY value; ok=false when absent.
func (k RegKey) ReadBinary(name string) ([]byte, bool) {
	var typ uint32
	var size uint32
	r, _, _ := procRegQueryValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(utf16Ptr(name))), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&size)))
	if r != errorSuccess || size == 0 {
		return nil, false
	}
	buf := make([]byte, size)
	r, _, _ = procRegQueryValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(utf16Ptr(name))), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r != errorSuccess {
		return nil, false
	}
	return buf, true
}

// WriteString writes a REG_SZ value.
func (k RegKey) WriteString(name, value string) error {
	u, err := syscall.UTF16FromString(value)
	if err != nil {
		return err
	}
	r, _, _ := procRegSetValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(utf16Ptr(name))), 0, regSZ, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
	if r != errorSuccess {
		return fmt.Errorf("RegSetValueEx %s failed: %d", name, r)
	}
	return nil
}

// WriteDWORD writes a REG_DWORD value.
func (k RegKey) WriteDWORD(name string, value uint32) error {
	r, _, _ := procRegSetValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(utf16Ptr(name))), 0, regDWORD, uintptr(unsafe.Pointer(&value)), 4)
	if r != errorSuccess {
		return fmt.Errorf("RegSetValueEx %s failed: %d", name, r)
	}
	return nil
}

// DeleteValue removes a value; missing values are not an error.
func (k RegKey) DeleteValue(name string) error {
	r, _, _ := procRegDeleteValueW.Call(uintptr(k), uintptr(unsafe.Pointer(utf16Ptr(name))))
	if r != errorSuccess && r != 2 { // 2 = ERROR_FILE_NOT_FOUND
		return fmt.Errorf("RegDeleteValue %s failed: %d", name, r)
	}
	return nil
}

// Subkeys lists subkey names.
func (k RegKey) Subkeys() []string {
	var out []string
	for i := uint32(0); ; i++ {
		buf := make([]uint16, 512)
		size := uint32(len(buf))
		r, _, _ := procRegEnumKeyExW.Call(uintptr(k), uintptr(i), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, 0, 0, 0)
		if r == errorNoMoreItems {
			break
		}
		if r != errorSuccess {
			break
		}
		out = append(out, utf16Str(buf[:size]))
	}
	return out
}

// ReadRegString is a one-shot registry string read.
func ReadRegString(root uintptr, path, name string) (string, bool) {
	k, err := OpenKey(root, path, false)
	if err != nil {
		return "", false
	}
	defer k.Close()
	return k.ReadString(name)
}

// WriteRegString is a one-shot registry string write (creates the key).
func WriteRegString(root uintptr, path, name, value string) error {
	k, err := CreateKey(root, path)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.WriteString(name, value)
}

// IsElevated reports whether the process token is elevated.
func IsElevated() bool {
	proc, _, _ := procGetCurrentProcess.Call()
	var token uintptr
	r, _, _ := procOpenProcessToken.Call(proc, 0x0008, uintptr(unsafe.Pointer(&token))) // TOKEN_QUERY
	if r == 0 {
		return false
	}
	defer procCloseHandle.Call(token)
	var elevation uint32
	var retLen uint32
	r, _, _ = procGetTokenInfo.Call(token, 20, uintptr(unsafe.Pointer(&elevation)), 4, uintptr(unsafe.Pointer(&retLen))) // TokenElevation
	return r != 0 && elevation != 0
}

// BroadcastEnvChange notifies running processes that the user environment
// changed, so newly launched apps inherit new values without a logoff.
func BroadcastEnvChange() {
	var result uintptr
	procSendMessageTimeout.Call(0xFFFF, 0x001A, 0, uintptr(unsafe.Pointer(utf16Ptr("Environment"))), 2, 3000, uintptr(unsafe.Pointer(&result)))
}

// BroadcastSettingChange notifies running processes of a settings change
// (used for Internet Settings proxy changes).
func BroadcastSettingChange() {
	var result uintptr
	procSendMessageTimeout.Call(0xFFFF, 0x001A, 0, uintptr(unsafe.Pointer(utf16Ptr("Internet Settings"))), 2, 3000, uintptr(unsafe.Pointer(&result)))
}

type shellExecuteInfo struct {
	cbSize       uint32
	fMask        uint32
	hwnd         uintptr
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     uintptr
	lpIDList     uintptr
	lpClass      *uint16
	hkeyClass    uintptr
	dwHotKey     uint32
	hIcon        uintptr
	hProcess     uintptr
}

// RunElevated relaunches exe with the given arguments via UAC (runas) and
// waits for it to finish. Returns the child exit code.
func RunElevated(exe string, args ...string) (int, error) {
	params := strings.Join(args, " ")
	info := shellExecuteInfo{
		fMask:        0x00000040, // SEE_MASK_NOCLOSEPROCESS
		lpVerb:       utf16Ptr("runas"),
		lpFile:       utf16Ptr(exe),
		lpParameters: utf16Ptr(params),
		nShow:        1, // SW_SHOWNORMAL
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	r, _, errno := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		return -1, fmt.Errorf("ShellExecuteEx runas failed: %v", errno)
	}
	if info.hProcess != 0 {
		procWaitForSingle.Call(info.hProcess, 0xFFFFFFFF)
		var code uint32
		kernel32.NewProc("GetExitCodeProcess").Call(info.hProcess, uintptr(unsafe.Pointer(&code)))
		procCloseHandle.Call(info.hProcess)
		return int(code), nil
	}
	return 0, nil
}

// ShellOpen opens a shell target (e.g. shell:AppsFolder\...) via Explorer.
func ShellOpen(target string) error {
	info := shellExecuteInfo{
		lpVerb: utf16Ptr("open"),
		lpFile: utf16Ptr(target),
		nShow:  1,
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	r, _, errno := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		return fmt.Errorf("ShellExecuteEx open %s failed: %v", target, errno)
	}
	return nil
}

// --- Timezone ---

type systemTime struct {
	Year, Month, DayOfWeek, Day, Hour, Minute, Second, Milliseconds uint16
}

type timeZoneInfo struct {
	Bias         int32
	StandardName [32]uint16
	StandardDate systemTime
	StandardBias int32
	DaylightName [32]uint16
	DaylightDate systemTime
	DaylightBias int32
}

const tzInfoKey = `SYSTEM\CurrentControlSet\Control\TimeZoneInformation`
const tzListKey = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Time Zones`

// CurrentTimeZoneID returns the active Windows timezone ID (registry
// TimeZoneKeyName), e.g. "Pacific Standard Time".
func CurrentTimeZoneID() (string, error) {
	if v, ok := ReadRegString(HKLM, tzInfoKey, "TimeZoneKeyName"); ok && v != "" {
		return v, nil
	}
	var tzi timeZoneInfo
	procGetTimeZoneInfo.Call(uintptr(unsafe.Pointer(&tzi)))
	name := utf16Str(tzi.StandardName[:])
	if name == "" {
		return "", fmt.Errorf("cannot determine current timezone")
	}
	return name, nil
}

type luid struct {
	LowPart  uint32
	HighPart int32
}

type luidAndAttributes struct {
	Luid       luid
	Attributes uint32
}

type tokenPrivileges struct {
	PrivilegeCount uint32
	Privileges     [1]luidAndAttributes
}

func enablePrivilege(name string) error {
	const (
		tokenAdjustPrivileges = 0x0020
		tokenQuery            = 0x0008
		sePrivilegeEnabled    = 0x00000002
	)
	proc, _, _ := procGetCurrentProcess.Call()
	var tok uintptr
	r, _, errno := procOpenProcessToken.Call(proc, tokenAdjustPrivileges|tokenQuery, uintptr(unsafe.Pointer(&tok)))
	if r == 0 {
		return fmt.Errorf("OpenProcessToken failed: %v", errno)
	}
	defer procCloseHandle.Call(tok)

	var l luid
	r, _, errno = procLookupPrivilegeValueW.Call(0, uintptr(unsafe.Pointer(utf16Ptr(name))), uintptr(unsafe.Pointer(&l)))
	if r == 0 {
		return fmt.Errorf("LookupPrivilegeValueW(%s) failed: %v", name, errno)
	}
	tp := tokenPrivileges{
		PrivilegeCount: 1,
		Privileges:     [1]luidAndAttributes{{Luid: l, Attributes: sePrivilegeEnabled}},
	}
	r, _, errno = procAdjustTokenPrivileges.Call(tok, 0, uintptr(unsafe.Pointer(&tp)), 0, 0, 0)
	if r == 0 {
		return fmt.Errorf("AdjustTokenPrivileges(%s) failed: %v", name, errno)
	}
	return nil
}

// SetTimeZoneID sets the system timezone by Windows timezone ID using
// SetTimeZoneInformation with data from the Time Zones registry list.
// Requires elevation (SE_TIME_ZONE_NAME); callers elevate when needed.
func SetTimeZoneID(id string) error {
	_ = enablePrivilege("SeTimeZonePrivilege")
	k, err := OpenKey(HKLM, tzListKey+`\`+id, false)
	if err != nil {
		return fmt.Errorf("unknown timezone %q: %w", id, err)
	}
	defer k.Close()
	var tzi timeZoneInfo
	if v, ok := k.ReadDWORD("Bias"); ok {
		tzi.Bias = int32(v)
	}
	if v, ok := k.ReadDWORD("StandardBias"); ok {
		tzi.StandardBias = int32(v)
	}
	if v, ok := k.ReadDWORD("DaylightBias"); ok {
		tzi.DaylightBias = int32(v)
	}
	if v, ok := k.ReadString("Std"); ok {
		copy(tzi.StandardName[:], mustUTF16(v))
	}
	if v, ok := k.ReadString("Dlt"); ok {
		copy(tzi.DaylightName[:], mustUTF16(v))
	}
	if b, ok := k.ReadBinary("StandardStart"); ok && len(b) >= 16 {
		tzi.StandardDate = *(*systemTime)(unsafe.Pointer(&b[0]))
	}
	if b, ok := k.ReadBinary("DaylightStart"); ok && len(b) >= 16 {
		tzi.DaylightDate = *(*systemTime)(unsafe.Pointer(&b[0]))
	}
	r, _, errno := procSetTimeZoneInfo.Call(uintptr(unsafe.Pointer(&tzi)))
	if r == 0 {
		return fmt.Errorf("SetTimeZoneInformation failed: %v", errno)
	}
	// Record the key name the way tzutil does.
	if wk, err := OpenKey(HKLM, tzInfoKey, true); err == nil {
		_ = wk.WriteString("TimeZoneKeyName", id)
		_ = wk.WriteDWORD("DynamicDaylightTimeDisabled", 0)
		wk.Close()
	}
	return nil
}

func mustUTF16(s string) []uint16 {
	u, _ := syscall.UTF16FromString(s)
	return u
}

// SetUserGeoID sets the user's geographic location (GEOID) natively.
func SetUserGeoID(geoid int) error {
	r, _, errno := procSetUserGeoID.Call(uintptr(geoid))
	if r == 0 {
		return fmt.Errorf("SetUserGeoID failed: %v", errno)
	}
	return nil
}

// FileVersion returns the dotted file version of an exe/dll, e.g. "6.27.0.0".
func FileVersion(path string) (string, error) {
	var handle uint32
	size, _, _ := procGetFileVerInfoSize.Call(uintptr(unsafe.Pointer(utf16Ptr(path))), uintptr(unsafe.Pointer(&handle)))
	if size == 0 {
		return "", fmt.Errorf("no version info in %s", path)
	}
	buf := make([]byte, size)
	r, _, _ := procGetFileVerInfo.Call(uintptr(unsafe.Pointer(utf16Ptr(path))), 0, size, uintptr(unsafe.Pointer(&buf[0])))
	if r == 0 {
		return "", fmt.Errorf("GetFileVersionInfo failed for %s", path)
	}
	var ptr unsafe.Pointer
	var length uint32
	r, _, _ = procVerQueryValue.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(utf16Ptr(`\`))), uintptr(unsafe.Pointer(&ptr)), uintptr(unsafe.Pointer(&length)))
	if r == 0 || length < 52 {
		return "", fmt.Errorf("VerQueryValue failed for %s", path)
	}
	ffi := (*[13]uint32)(ptr)
	ms, ls := ffi[2], ffi[3] // FileVersionMS, FileVersionLS
	return fmt.Sprintf("%d.%d.%d.%d", ms>>16, ms&0xFFFF, ls>>16, ls&0xFFFF), nil
}

// GeoIDForLocale resolves the Windows GEOID for a BCP-47 locale via
// GetLocaleInfoEx(LOCALE_IGEOID). Returns 0 on failure.
func GeoIDForLocale(locale string) int {
	const localeIGeoID = 0x0000005B
	name, err := syscall.UTF16PtrFromString(locale)
	if err != nil {
		return 0
	}
	var buf [16]uint16
	r, _, _ := procGetLocaleInfoEx.Call(
		uintptr(unsafe.Pointer(name)), localeIGeoID,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return 0
	}
	id := 0
	for _, c := range buf {
		if c == 0 {
			break
		}
		if c < '0' || c > '9' {
			return 0
		}
		id = id*10 + int(c-'0')
	}
	return id
}
