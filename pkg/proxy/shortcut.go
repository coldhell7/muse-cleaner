//go:build windows

package proxy

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"github.com/dalroot/muse-cleaner/pkg/win32"
)

var (
	clsidShellLink = win32.GUID{Data1: 0x00021401, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidShellLinkW  = win32.GUID{Data1: 0x000214F9, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidPersistFile = win32.GUID{Data1: 0x0000010B, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
)

// IShellLinkW vtable indices (after IUnknown 0-2).
const (
	slSetWorkingDirectory = 9
	slSetArguments        = 11
	slSetIconLocation     = 17
	slSetPath             = 20
	pfSave                = 6
)

// CreateDesktopShortcut creates a Desktop .lnk that launches Muse through
// muse-cleaner with the firewall fence and verification enabled. Native
// IShellLink COM; no PowerShell.
func CreateDesktopShortcut(cleanerExePath string) (string, error) {
	if cleanerExePath == "" {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		cleanerExePath = exe
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	shortcutPath := filepath.Join(home, "Desktop", "Muse (Proxy + Sync).lnk")
	iconPath := ""
	if loc, err := FindMuseInstallLocation(); err == nil {
		cand := filepath.Join(loc, "Assets", "muse.ico")
		if _, err := os.Stat(cand); err == nil {
			iconPath = cand
		}
	}

	com, err := win32.NewCOMSession()
	if err != nil {
		return "", err
	}
	defer com.Close()
	link, err := com.CreateInterface(clsidShellLink, iidShellLinkW)
	if err != nil {
		return "", fmt.Errorf("IShellLink: %w", err)
	}
	defer win32.ReleaseRaw(link)

	wstr := func(s string) uintptr {
		p, _ := syscall.UTF16PtrFromString(s)
		return uintptr(unsafe.Pointer(p))
	}
	check := func(what string, hr uintptr) error {
		if int32(hr) < 0 {
			return fmt.Errorf("IShellLink %s failed: 0x%08x", what, uint32(hr))
		}
		return nil
	}
	if err := check("SetPath", win32.CallRaw(link, slSetPath, wstr(cleanerExePath))); err != nil {
		return "", err
	}
	if err := check("SetArguments", win32.CallRaw(link, slSetArguments, wstr("launch --force --verify"))); err != nil {
		return "", err
	}
	if err := check("SetWorkingDirectory", win32.CallRaw(link, slSetWorkingDirectory, wstr(filepath.Dir(cleanerExePath)))); err != nil {
		return "", err
	}
	if iconPath != "" {
		_ = check("SetIconLocation", win32.CallRaw(link, slSetIconLocation, wstr(iconPath), 0))
	}
	var persist unsafe.Pointer
	hr := win32.CallRaw(link, 0, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&persist)))
	if err := check("QueryInterface IPersistFile", hr); err != nil {
		return "", err
	}
	defer win32.ReleaseRaw(persist)
	if err := check("Save", win32.CallRaw(persist, pfSave, wstr(shortcutPath), 1)); err != nil {
		return "", err
	}
	return shortcutPath, nil
}
