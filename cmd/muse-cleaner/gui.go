package main

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/dalroot/muse-cleaner/pkg/cleaner"
	"github.com/dalroot/muse-cleaner/pkg/doctor"
	"github.com/dalroot/muse-cleaner/pkg/envsync"
	"github.com/dalroot/muse-cleaner/pkg/patcher"
	"github.com/dalroot/muse-cleaner/pkg/proxy"
	"github.com/dalroot/muse-cleaner/pkg/report"
	"github.com/dalroot/muse-cleaner/pkg/win32"
)

// Native Win32 GUI v0.5.1: fixed-size compact window, GDI+ rendering,
// animated Muse doll, async status, double-buffered paint. The UI thread
// is pinned (LockOSThread) and owns an STA; all work runs on goroutines
// that post refresh messages. Zero dependencies.

var (
	user32G   = syscall.NewLazyDLL("user32.dll")
	kernel32G = syscall.NewLazyDLL("kernel32.dll")
	shell32G  = syscall.NewLazyDLL("shell32.dll")
	gdi32     = syscall.NewLazyDLL("gdi32.dll")
	gdiplus   = syscall.NewLazyDLL("gdiplus.dll")

	procRegClass      = user32G.NewProc("RegisterClassExW")
	procCreateWin     = user32G.NewProc("CreateWindowExW")
	procDefWinProc    = user32G.NewProc("DefWindowProcW")
	procGetMessage    = user32G.NewProc("GetMessageW")
	procTranslate     = user32G.NewProc("TranslateMessage")
	procDispatch      = user32G.NewProc("DispatchMessageW")
	procPostQuit      = user32G.NewProc("PostQuitMessage")
	procDestroyWin    = user32G.NewProc("DestroyWindow")
	procKillTimer     = user32G.NewProc("KillTimer")
	procSetForeground = user32G.NewProc("SetForegroundWindow")
	procBringToTop    = user32G.NewProc("BringWindowToTop")
	procFindWindow    = user32G.NewProc("FindWindowW")
	procCreateMutex   = kernel32G.NewProc("CreateMutexW")
	procGetLastErr    = kernel32G.NewProc("GetLastError")
	procPostMsg       = user32G.NewProc("PostMessageW")
	procSendMsg       = user32G.NewProc("SendMessageW")
	procShowWin       = user32G.NewProc("ShowWindow")
	procUpdateWin     = user32G.NewProc("UpdateWindow")
	procBeginPaint    = user32G.NewProc("BeginPaint")
	procEndPaint      = user32G.NewProc("EndPaint")
	procGetClientRect = user32G.NewProc("GetClientRect")
	procInvalidate    = user32G.NewProc("InvalidateRect")
	procSetTimer      = user32G.NewProc("SetTimer")
	procLoadCursor    = user32G.NewProc("LoadCursorW")
	procSetCursor     = user32G.NewProc("SetCursor")
	procShellExecute  = shell32G.NewProc("ShellExecuteW")
	procTrackMouse    = user32G.NewProc("TrackMouseEvent")
	procSetCapture    = user32G.NewProc("SetCapture")
	procReleaseCap    = user32G.NewProc("ReleaseCapture")
	procAdjustRect    = user32G.NewProc("AdjustWindowRectEx")
	procGetDpiForWin  = user32G.NewProc("GetDpiForWindow")
	procSetDpiCtx     = user32G.NewProc("SetProcessDpiAwarenessContext")
	procSetWindowPos  = user32G.NewProc("SetWindowPos")
	procGetSysMetrics = user32G.NewProc("GetSystemMetrics")
	procGetDC         = user32G.NewProc("GetDC")
	procReleaseDC     = user32G.NewProc("ReleaseDC")
	procFreeConsole   = kernel32G.NewProc("FreeConsole")
	procGetModule     = kernel32G.NewProc("GetModuleHandleW")

	procCreateCompatDC  = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatBmp = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObj       = gdi32.NewProc("SelectObject")
	procDeleteObject    = gdi32.NewProc("DeleteObject")
	procDeleteDC        = gdi32.NewProc("DeleteDC")
	procBitBlt          = gdi32.NewProc("BitBlt")
)

// --- GDI+ flat API ---

type gdipRect struct{ X, Y, W, H int32 }
type gdipRectF struct{ X, Y, W, H float32 }

type gdipBitmapData struct {
	Width       uint32
	Height      uint32
	Stride      int32
	PixelFormat int32
	Scan0       unsafe.Pointer
	Reserved    uintptr
}

const (
	pixelFormat32bppPARGB = 0xE200B
	imageLockModeWrite    = 2
	smoothingAntiAlias    = 4
	interpHighQuality     = 7
	textHintAntiAlias     = 4
	fontStyleRegular      = 0
	fontStyleBold         = 1
	unitPixel             = 2
	sfAlignNear           = 0
	sfAlignCenter         = 1
	sfAlignFar            = 2
	sfNoWrap              = 0x1000
	sfNoClip              = 0x4000
	gradModeHorizontal    = 0
	gradModeVertical      = 1
	gradModeForwardDiag   = 2
)

var (
	gdipStartup         = gdiplus.NewProc("GdiplusStartup")
	gdipShutdown        = gdiplus.NewProc("GdiplusShutdown")
	gdipCreateFromHDC   = gdiplus.NewProc("GdipCreateFromHDC")
	gdipDeleteGraphics  = gdiplus.NewProc("GdipDeleteGraphics")
	gdipSetSmoothing    = gdiplus.NewProc("GdipSetSmoothingMode")
	gdipSetInterp       = gdiplus.NewProc("GdipSetInterpolationMode")
	gdipSetTextHint     = gdiplus.NewProc("GdipSetTextRenderingHint")
	gdipCreateSolidFill = gdiplus.NewProc("GdipCreateSolidFill")
	gdipCreateLineBrush = gdiplus.NewProc("GdipCreateLineBrushFromRect")
	gdipCreatePen1      = gdiplus.NewProc("GdipCreatePen1")
	gdipDeleteBrush     = gdiplus.NewProc("GdipDeleteBrush")
	gdipDeletePen       = gdiplus.NewProc("GdipDeletePen")
	gdipCreatePath      = gdiplus.NewProc("GdipCreatePath")
	gdipDeletePath      = gdiplus.NewProc("GdipDeletePath")
	gdipAddPathArc      = gdiplus.NewProc("GdipAddPathArc")
	gdipAddPathLine     = gdiplus.NewProc("GdipAddPathLine")
	gdipAddPathEllipse  = gdiplus.NewProc("GdipAddPathEllipse")
	gdipClosePathFigure = gdiplus.NewProc("GdipClosePathFigure")
	gdipFillPath        = gdiplus.NewProc("GdipFillPath")
	gdipDrawPath        = gdiplus.NewProc("GdipDrawPath")
	gdipFillEllipse     = gdiplus.NewProc("GdipFillEllipse")
	gdipDrawEllipse     = gdiplus.NewProc("GdipDrawEllipse")
	gdipFillRect        = gdiplus.NewProc("GdipFillRectangle")
	gdipDrawLine        = gdiplus.NewProc("GdipDrawLine")
	gdipSetClipPath     = gdiplus.NewProc("GdipSetClipPath")
	gdipResetClip       = gdiplus.NewProc("GdipResetClip")
	gdipCreateFontFam   = gdiplus.NewProc("GdipCreateFontFamilyFromName")
	gdipDeleteFontFam   = gdiplus.NewProc("GdipDeleteFontFamily")
	gdipCreateFont      = gdiplus.NewProc("GdipCreateFont")
	gdipDeleteFont      = gdiplus.NewProc("GdipDeleteFont")
	gdipCreateStringFmt = gdiplus.NewProc("GdipCreateStringFormat")
	gdipDeleteStringFmt = gdiplus.NewProc("GdipDeleteStringFormat")
	gdipSetFmtAlign     = gdiplus.NewProc("GdipSetStringFormatAlign")
	gdipSetFmtLineAlign = gdiplus.NewProc("GdipSetStringFormatLineAlign")
	gdipDrawString      = gdiplus.NewProc("GdipDrawString")
	gdipMeasureString   = gdiplus.NewProc("GdipMeasureString")
	gdipCreateBitmap    = gdiplus.NewProc("GdipCreateBitmapFromScan0")
	gdipLockBits        = gdiplus.NewProc("GdipBitmapLockBits")
	gdipUnlockBits      = gdiplus.NewProc("GdipBitmapUnlockBits")
	gdipDisposeImage    = gdiplus.NewProc("GdipDisposeImage")
	gdipDrawImageRect   = gdiplus.NewProc("GdipDrawImageRect")
)

func f32(f float32) uintptr { return uintptr(math.Float32bits(f)) }

func gdipCreateBitmapFromScan0(w, h, stride int32, format int32, scan0 unsafe.Pointer, bmp *uintptr) int32 {
	r, _, _ := gdipCreateBitmap.Call(uintptr(w), uintptr(h), uintptr(stride), uintptr(format), uintptr(scan0), uintptr(unsafe.Pointer(bmp)))
	return int32(r)
}

func gdipBitmapLockBits(bmp uintptr, rect *gdipRect, flags uint32, format int32, data *gdipBitmapData) int32 {
	r, _, _ := gdipLockBits.Call(bmp, uintptr(unsafe.Pointer(rect)), uintptr(flags), uintptr(format), uintptr(unsafe.Pointer(data)))
	return int32(r)
}

func gdipBitmapUnlockBits(bmp uintptr, data *gdipBitmapData) int32 {
	r, _, _ := gdipUnlockBits.Call(bmp, uintptr(unsafe.Pointer(data)))
	return int32(r)
}

func disposeImage(img uintptr) { gdipDisposeImage.Call(img) }

// argb builds a GDI+ ARGB color.
func argb(a, r, g, b byte) uint32 {
	return uint32(a)<<24 | uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}

var (
	cBg           = argb(255, 255, 250, 245)
	cCard         = argb(255, 255, 255, 255)
	cShadow       = argb(20, 120, 60, 40)
	cInk          = argb(255, 58, 46, 42)
	cMuted        = argb(255, 151, 129, 111)
	cFaint        = argb(255, 194, 166, 147)
	cCoral1       = argb(255, 255, 125, 109)
	cCoral2       = argb(255, 255, 90, 77)
	cCoralText    = argb(255, 232, 90, 79)
	cChipBg       = argb(255, 255, 241, 230)
	cChipText     = argb(255, 194, 106, 82)
	cVerBg        = argb(255, 255, 233, 228)
	cPeach1       = argb(255, 255, 248, 239)
	cPeach2       = argb(255, 255, 228, 207)
	cPeachRing    = argb(255, 246, 221, 200)
	cBtnBorder    = argb(255, 255, 220, 212)
	cBtnHover     = argb(255, 255, 244, 240)
	cBtnHoverBdr  = argb(255, 255, 185, 171)
	cGreen        = argb(255, 47, 168, 79)
	cGreenBg      = argb(255, 227, 245, 233)
	cRed          = argb(255, 214, 69, 69)
	cRedBg        = argb(255, 251, 228, 228)
	cAmber        = argb(255, 232, 161, 58)
	cAmberBg      = argb(255, 253, 240, 218)
	cActive       = argb(255, 255, 111, 97)
	cPendingBg    = argb(255, 246, 233, 220)
	cVerdictGood  = argb(255, 226, 245, 232)
	cVerdictGoodT = argb(255, 30, 122, 60)
	cVerdictBad   = argb(255, 251, 228, 228)
	cVerdictBadT  = argb(255, 179, 55, 55)
	cWhite        = argb(255, 255, 255, 255)
	cBarWhite     = argb(217, 255, 255, 255)
	cDisabledBg   = argb(255, 240, 231, 222)
	cDisabledTx   = argb(255, 180, 163, 150)
)

// --- window constants ---

const (
	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmEraseBkgnd    = 0x0014
	wmGetMinMaxInfo = 0x0024
	wmMouseMove     = 0x0200
	wmLButtonDown   = 0x0201
	wmLButtonUp     = 0x0202
	wmMouseLeave    = 0x02A3
	wmSetCursor     = 0x0020
	wmKeyDown       = 0x0100
	wmTimer         = 0x0113
	wmDpiChanged    = 0x02E0
	wmSetIcon       = 0x0080
	wmApp           = 0x8000
	wmAppRefresh    = wmApp + 1
	wmAppDollReady  = wmApp + 2

	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsThickFrame  = 0x00040000
	wsMinimizeBox = 0x00020000
	wsMaximizeBox = 0x00010000
	wsClipChild   = 0x02000000

	// Standard resizable overlapped window frame.
	guiStyle        = wsCaption | wsSysMenu | wsThickFrame | wsMinimizeBox | wsMaximizeBox | wsClipChild
	swShow          = 5
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	iconBig         = 1
	iconSmall       = 0
	tmeLeave        = 0x00000002
	keyTab          = 0x09
	keyReturn       = 0x0D
	keySpace        = 0x20
	keyShift        = 0x10
	smCxScreen      = 0
	smCyScreen      = 1
	srccopy         = 0x00CC0020
	dpiPerMonitorV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)

	clientW     = 520
	clientH     = 692
	minClientW  = 440
	minClientH  = 584
	dollTimerID = 1
)

func wstr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

// msgStruct mirrors the Win32 MSG struct (48 bytes on 64-bit, including
// lPrivate). A short struct lets GetMessageW write past its end and corrupt
// the message-loop stack frame.
type msgStruct struct {
	hwnd     uintptr
	message  uint32
	_        uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	ptX      int32
	ptY      int32
	lPrivate uint32
	_        uint32
}

// paintStruct mirrors PAINTSTRUCT (72 bytes on 64-bit; rcPaint starts at
// offset 16).
type paintStruct struct {
	hdc         uintptr
	fErase      int32
	_           int32
	rcPaint     [4]int32
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type winRect struct{ L, T, R, B int32 }

type trackMouseEvent struct {
	cbSize      uint32
	dwFlags     uint32
	hwndTrack   uintptr
	dwHoverTime uint32
}

// --- GUI state ---

type stepState int

const (
	stepPending stepState = iota
	stepRun
	stepOK
	stepFail
)

type stepRow struct {
	label  string
	state  stepState
	detail string
}

type statusData struct {
	proxyText string
	proxyOK   bool
	fwText    string
	fwOK      bool
	exitText  string
	exitOK    bool
	ready     bool
}

type guiState struct {
	hwnd uintptr

	mu       sync.Mutex
	status   statusData
	steps    []stepRow
	verdict  string
	verdictK int // 0 neutral, 1 good, 2 bad
	progress float32
	running  bool
	doll     dollState
	dollTick int // milestone countdown in timer ticks

	// UI-thread only below.
	scale       float32
	hover       int
	pressed     int
	linkHover   int
	pressedLink int
	focus       int
	tracking    bool
	frame       int
	dollReady   bool
	gdipToken   uintptr
	memDC       uintptr
	memBmp      uintptr
	memW, memH  int32
	fonts       map[string]uintptr
	fontFamily  uintptr
}

var gui guiState

func (g *guiState) postRefresh() {
	procPostMsg.Call(g.hwnd, wmAppRefresh, 0, 0)
}

func (g *guiState) snapshot() (statusData, []stepRow, string, int, float32, bool, dollState) {
	g.mu.Lock()
	defer g.mu.Unlock()
	steps := make([]stepRow, len(g.steps))
	copy(steps, g.steps)
	return g.status, steps, g.verdict, g.verdictK, g.progress, g.running, g.doll
}

func (g *guiState) setSteps(rows []stepRow) {
	g.mu.Lock()
	g.steps = rows
	g.mu.Unlock()
	g.postRefresh()
}

func (g *guiState) setStep(i int, state stepState, detail string) {
	g.mu.Lock()
	if i >= 0 && i < len(g.steps) {
		g.steps[i].state = state
		if detail != "" {
			g.steps[i].detail = detail
		}
	}
	g.mu.Unlock()
	g.postRefresh()
}

func (g *guiState) setVerdict(text string, kind int) {
	g.mu.Lock()
	g.verdict = text
	g.verdictK = kind
	g.mu.Unlock()
	g.postRefresh()
}

func (g *guiState) setProgress(f float32) {
	g.mu.Lock()
	g.progress = f
	g.mu.Unlock()
	g.postRefresh()
}

// finishJob ends a job: doll celebrates on success, status refreshes.
func (g *guiState) finishJob(success bool) {
	g.mu.Lock()
	g.running = false
	g.progress = 0
	if success {
		g.doll = dollMilestone
		g.dollTick = 84 // ~7s at 83ms
	} else {
		g.doll = dollIdle
		g.dollTick = 0
	}
	g.mu.Unlock()
	g.postRefresh()
	refreshStatusAsync()
}

// refreshStatusAsync loads status off the UI thread (COM + proxy scan +
// exit geo) and posts the result. The window paints immediately with the
// placeholder status.
func refreshStatusAsync() {
	go func() {
		runtime.LockOSThread()
		done := win32.InitCOMApartment()
		defer done()
		sd := statusData{proxyText: "not found", fwText: "Force OFF", exitText: "exit pending", ready: true}
		proxyURL := ""
		if detected := proxy.DetectLocalProxies(250 * time.Millisecond); len(detected) > 0 {
			proxyURL = detected[0].URL()
			sd.proxyText = strings.TrimPrefix(strings.TrimPrefix(proxyURL, "socks5://"), "http://")
			sd.proxyOK = true
		}
		if proxy.ForceProxyActive() {
			sd.fwText = "ON · v4+v6+UDP"
			sd.fwOK = true
		}
		if proxyURL != "" {
			if geo, err := envsync.DetectExitGeo(proxyURL); err == nil {
				sd.exitText = fmt.Sprintf("%s · %s", geo.CountryCode, geo.IP)
				sd.exitOK = envsync.IsLaunchedMarket(geo.CountryCode)
			}
		}
		gui.mu.Lock()
		gui.status = sd
		gui.mu.Unlock()
		gui.postRefresh()
	}()
}

func runGUI() int {
	runtime.LockOSThread()
	// Single instance: a second launch foregrounds the existing window
	// instead of stacking up windowless processes.
	procCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(wstr(`Local\MuseCleanerGUI`))))
	if e, _, _ := procGetLastErr.Call(); e == 183 { // ERROR_ALREADY_EXISTS
		if h, _, _ := procFindWindow.Call(uintptr(unsafe.Pointer(wstr("MuseCleanerGUI"))), 0); h != 0 {
			procShowWin.Call(h, 9) // SW_RESTORE
			procSetForeground.Call(h)
		}
		return 0
	}
	procFreeConsole.Call()
	procSetDpiCtx.Call(dpiPerMonitorV2)
	doneCOM := win32.InitCOMApartment()
	defer doneCOM()

	var startup struct {
		Version                  uint32
		DebugEventCallback       uintptr
		SuppressBackgroundThread int32
		SuppressExternalCodecs   int32
	}
	startup.Version = 1
	if st, _, _ := gdipStartup.Call(uintptr(unsafe.Pointer(&gui.gdipToken)), uintptr(unsafe.Pointer(&startup)), 0); st != 0 {
		return 1
	}
	defer gdipShutdown.Call(gui.gdipToken)

	hInst, _, _ := procGetModule.Call(0)
	cursor, _, _ := procLoadCursor.Call(0, 32512) // IDC_ARROW
	icon := dollIcon()
	className := wstr("MuseCleanerGUI")
	wc := wndClassEx{
		style:         0x0003, // CS_HREDRAW|CS_VREDRAW
		lpfnWndProc:   syscall.NewCallback(guiWndProc),
		hInstance:     hInst,
		hIcon:         icon,
		hCursor:       cursor,
		hbrBackground: 0,
		lpszClassName: className,
		hIconSm:       icon,
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	if r, _, _ := procRegClass.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return 1
	}

	style := uintptr(guiStyle)
	// Initial scale from system DPI (96 default); refined after creation.
	gui.scale = 1
	rect := winRect{0, 0, clientW, clientH}
	procAdjustRect.Call(uintptr(unsafe.Pointer(&rect)), style, 0, 0)
	winW := rect.R - rect.L
	winH := rect.B - rect.T
	screenW, _, _ := procGetSysMetrics.Call(smCxScreen)
	screenH, _, _ := procGetSysMetrics.Call(smCyScreen)
	x := (int32(screenW) - winW) / 2
	y := (int32(screenH) - winH) / 2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	hwnd, _, _ := procCreateWin.Call(0, uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(wstr("Muse Cleaner v"+Version))),
		style, uintptr(x), uintptr(y), uintptr(winW), uintptr(winH), 0, 0, hInst, 0)
	if hwnd == 0 {
		return 1
	}
	gui.hwnd = hwnd
	gui.hover, gui.pressed, gui.focus = -1, -1, 0
	gui.linkHover, gui.pressedLink = -1, -1
	gui.status = statusData{proxyText: "checking…", fwText: "checking…", exitText: "checking…"}
	gui.verdict = "Ready. Press AutoFix to repair, fence, launch and verify Muse."
	gui.steps = defaultSteps()
	gui.applyDPI(false)
	if icon != 0 {
		procSendMsg.Call(hwnd, wmSetIcon, iconBig, icon)
		procSendMsg.Call(hwnd, wmSetIcon, iconSmall, icon)
	}
	procShowWin.Call(hwnd, swShow)
	procUpdateWin.Call(hwnd)
	procBringToTop.Call(hwnd)
	procSetForeground.Call(hwnd)
	procSetTimer.Call(hwnd, dollTimerID, 83, 0)

	// Async: status + doll decode. The window is already painted.
	refreshStatusAsync()
	go func() {
		if err := decodeDollFrames(); err == nil {
			procPostMsg.Call(hwnd, wmAppDollReady, 0, 0)
		}
	}()

	var m msgStruct
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslate.Call(uintptr(unsafe.Pointer(&m)))
		procDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
	gui.dispose()
	return 0
}

func defaultSteps() []stepRow {
	rows := make([]stepRow, len(autoFixSteps))
	for i, l := range autoFixSteps {
		rows[i] = stepRow{label: shortStepLabel(l)}
	}
	return rows
}

// shortStepLabel trims AutoFix step labels for the compact card.
func shortStepLabel(l string) string {
	repl := map[string]string{
		"Step 0: close Muse and verify exit":                         "Close Muse (Step 0)",
		"Doctor: Muse package and endpoints":                         "Doctor: package and endpoints",
		"Exit guard: launched-market exit":                           "Exit guard: launched market",
		"Apply system proxy and user environment (atomic)":           "Apply proxy settings (atomic)",
		"Firewall fence: Muse may only use the local proxy (atomic)": "Firewall fence (atomic)",
		"Sync timezone, locale and GeoID to the proxy exit (atomic)": "Sync timezone and locale",
		"Restart Muse with proxy environment":                        "Restart Muse",
		"Verify: exit and live connection audit":                     "Verify: exit and audit",
	}
	if s, ok := repl[l]; ok {
		return s
	}
	return l
}

// applyDPI reads the window DPI, sets scale and rebuilds cached fonts. With
// keepSize=false it also sizes the window to the default logical client
// size; on a DPI change the suggested rect governs the size. UI thread only.
func (g *guiState) applyDPI(keepSize bool) {
	dpi, _, _ := procGetDpiForWin.Call(g.hwnd)
	if dpi == 0 {
		dpi = 96
	}
	g.scale = float32(dpi) / 96
	if !keepSize {
		rect := winRect{0, 0, int32(float32(clientW) * g.scale), int32(float32(clientH) * g.scale)}
		procAdjustRect.Call(uintptr(unsafe.Pointer(&rect)), uintptr(guiStyle), 0, 0)
		procSetWindowPos.Call(g.hwnd, 0, 0, 0, uintptr(rect.R-rect.L), uintptr(rect.B-rect.T), swpNoZOrder|swpNoActivate|0x0002 /*SWP_NOMOVE*/)
	}
	g.buildFonts()
	g.invalidateAll()
}

// minTrackSize returns the minimum window size for the min client area.
func (g *guiState) minTrackSize() (int32, int32) {
	rect := winRect{0, 0, int32(float32(minClientW) * g.scale), int32(float32(minClientH) * g.scale)}
	procAdjustRect.Call(uintptr(unsafe.Pointer(&rect)), uintptr(guiStyle), 0, 0)
	return rect.R - rect.L, rect.B - rect.T
}

func (g *guiState) sc(v float32) float32 { return v * g.scale }

func (g *guiState) invalidateAll() {
	procInvalidate.Call(g.hwnd, 0, 0)
}

func (g *guiState) buildFonts() {
	for _, f := range g.fonts {
		gdipDeleteFont.Call(f)
	}
	g.fonts = map[string]uintptr{}
	if g.fontFamily == 0 {
		var fam uintptr
		gdipCreateFontFam.Call(uintptr(unsafe.Pointer(wstr("Segoe UI"))), 0, uintptr(unsafe.Pointer(&fam)))
		g.fontFamily = fam
	}
	mk := func(name string, size float32, bold bool) {
		style := uintptr(fontStyleRegular)
		if bold {
			style = fontStyleBold
		}
		var font uintptr
		gdipCreateFont.Call(g.fontFamily, f32(g.sc(size)), style, unitPixel, uintptr(unsafe.Pointer(&font)))
		g.fonts[name] = font
	}
	mk("title", 22, true)
	mk("subtitle", 12.5, false)
	mk("chip", 11.5, true)
	mk("status", 12, false)
	mk("statusBold", 12, true)
	mk("primary", 15.5, true)
	mk("button", 13, true)
	mk("cardTitle", 11, true)
	mk("step", 13, false)
	mk("detail", 11.5, false)
	mk("verdict", 13.5, true)
	mk("footer", 11, false)
}

func (g *guiState) dispose() {
	for _, f := range g.fonts {
		gdipDeleteFont.Call(f)
	}
	if g.fontFamily != 0 {
		gdipDeleteFontFam.Call(g.fontFamily)
	}
	for _, bmps := range dollBitmaps {
		for _, b := range bmps {
			disposeImage(b)
		}
	}
	if g.memBmp != 0 {
		procDeleteObject.Call(g.memBmp)
	}
	if g.memDC != 0 {
		procDeleteDC.Call(g.memDC)
	}
}

func guiWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		gui.paint(hdc)
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmEraseBkgnd:
		return 1
	case wmTimer:
		gui.onTimer()
		return 0
	case wmAppRefresh:
		gui.invalidateAll()
		return 0
	case wmAppDollReady:
		buildDollBitmaps()
		gui.dollReady = true
		gui.invalidateAll()
		return 0
	case wmDpiChanged:
		suggested := (*winRect)(unsafe.Add(unsafe.Pointer(nil), lParam))
		procSetWindowPos.Call(hwnd, 0, uintptr(suggested.L), uintptr(suggested.T),
			uintptr(suggested.R-suggested.L), uintptr(suggested.B-suggested.T), swpNoZOrder|swpNoActivate)
		gui.applyDPI(true)
		return 0
	case wmSize:
		gui.invalidateAll()
		return 0
	case wmGetMinMaxInfo:
		// MINMAXINFO: ptMinTrackSize at byte offset 24 (x), 28 (y).
		mw, mh := gui.minTrackSize()
		base := unsafe.Add(unsafe.Pointer(nil), lParam)
		*(*int32)(unsafe.Add(base, 24)) = mw
		*(*int32)(unsafe.Add(base, 28)) = mh
		return 0
	case wmMouseMove:
		gui.onMouseMove(int32(int16(lParam)), int32(int16(lParam>>16)))
		return 0
	case wmMouseLeave:
		gui.hover = -1
		gui.linkHover = -1
		gui.tracking = false
		gui.invalidateAll()
		return 0
	case wmSetCursor:
		if gui.linkHover >= 0 {
			procSetCursor.Call(handCursor())
			return 1
		}
		r, _, _ := procDefWinProc.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	case wmLButtonDown:
		gui.onLButtonDown(int32(int16(lParam)), int32(int16(lParam>>16)))
		return 0
	case wmLButtonUp:
		gui.onLButtonUp(int32(int16(lParam)), int32(int16(lParam>>16)))
		return 0
	case wmKeyDown:
		gui.onKeyDown(uint32(wParam))
		return 0
	case wmClose:
		gui.mu.Lock()
		running := gui.running
		gui.mu.Unlock()
		if running {
			// Closing mid-AutoFix would kill the job and can leave Muse
			// closed or half-fenced; refuse until the job finishes.
			gui.setVerdict("AutoFix is running - wait for it to finish before closing.", 0)
			return 0
		}
		procDestroyWin.Call(hwnd)
		return 0
	case wmDestroy:
		procKillTimer.Call(hwnd, dollTimerID)
		procPostQuit.Call(0)
		return 0
	}
	r, _, _ := procDefWinProc.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func (g *guiState) onTimer() {
	g.mu.Lock()
	if g.doll == dollMilestone {
		g.dollTick--
		if g.dollTick <= 0 {
			g.doll = dollIdle
		}
	}
	g.mu.Unlock()
	g.frame++
	// Invalidate only the doll circle + state chip area.
	lay := g.layout()
	r := winRect{int32(lay.dollX), int32(lay.dollY), int32(lay.dollX + lay.dollSize), int32(lay.dollY + lay.dollSize)}
	procInvalidate.Call(g.hwnd, uintptr(unsafe.Pointer(&r)), 0)
	chip := winRect{int32(lay.stateChipX), int32(lay.stateChipY), int32(lay.w), int32(lay.stateChipY + lay.stateChipH)}
	procInvalidate.Call(g.hwnd, uintptr(unsafe.Pointer(&chip)), 0)
}

func (g *guiState) onMouseMove(x, y int32) {
	if !g.tracking {
		tme := trackMouseEvent{cbSize: uint32(unsafe.Sizeof(trackMouseEvent{})), dwFlags: tmeLeave, hwndTrack: g.hwnd}
		procTrackMouse.Call(uintptr(unsafe.Pointer(&tme)))
		g.tracking = true
	}
	idx := g.buttonAt(x, y)
	if idx != g.hover {
		g.hover = idx
		g.invalidateAll()
	}
	li := g.linkAt(x, y)
	if li != g.linkHover {
		g.linkHover = li
		g.invalidateAll()
	}
	if li >= 0 {
		procSetCursor.Call(handCursor())
	}
}

func (g *guiState) onLButtonDown(x, y int32) {
	if li := g.linkAt(x, y); li >= 0 {
		g.pressedLink = li
		procSetCapture.Call(g.hwnd)
		g.invalidateAll()
		return
	}
	idx := g.buttonAt(x, y)
	if idx >= 0 {
		g.pressed = idx
		g.focus = idx
		procSetCapture.Call(g.hwnd)
		g.invalidateAll()
	}
}

func (g *guiState) onLButtonUp(x, y int32) {
	procReleaseCap.Call()
	if g.pressedLink >= 0 {
		li := g.linkAt(x, y)
		wasLink := g.pressedLink
		g.pressedLink = -1
		g.invalidateAll()
		if li == wasLink {
			openURL(footerLinks[li].url)
		}
		return
	}
	idx := g.buttonAt(x, y)
	was := g.pressed
	g.pressed = -1
	g.invalidateAll()
	if idx >= 0 && idx == was {
		g.activate(idx)
	}
}

func (g *guiState) onKeyDown(vk uint32) {
	switch vk {
	case keyTab:
		shift, _, _ := user32G.NewProc("GetKeyState").Call(keyShift)
		if int16(shift) < 0 {
			g.focus = (g.focus + len(buttons) - 1) % len(buttons)
		} else {
			g.focus = (g.focus + 1) % len(buttons)
		}
		g.invalidateAll()
	case keyReturn, keySpace:
		g.activate(g.focus)
	}
}

// --- layout ---

type layout struct {
	w, h       float32
	dollX      float32
	dollY      float32
	dollSize   float32
	titleX     float32
	stateChipX float32
	stateChipY float32
	stateChipW float32
	stateChipH float32
	statusY    float32
	primaryY   float32
	gridY      float32
	cardY      float32
	cardH      float32
	rowH       float32
	verdictY   float32
	footerY    float32
	linkY      float32
	btnRects   [8]gdipRectF
	linkRects  [5]gdipRectF
}

// footerLinks are the community/support links in the footer row. Clicks
// open the default browser; the app itself makes no network request for
// them, so the fence philosophy is untouched. URLs are compile-time
// constants and every destination is live.
var footerLinks = []struct {
	label string
	url   string
}{
	{"★ Star", "https://github.com/dalroot/muse-cleaner"},
	{"Donate", "https://dalroot.github.io/muse-cleaner-site/#donate"},
	{"Telegram", "https://t.me/dallrep"},
	{"X", "https://x.com/musepersian"},
	{"Website", "https://dalroot.github.io/muse-cleaner-site/"},
}

func openURL(url string) {
	procShellExecute.Call(0, uintptr(unsafe.Pointer(wstr("open"))),
		uintptr(unsafe.Pointer(wstr(url))), 0, 0, 1 /*SW_SHOWNORMAL*/)
}

var handCursorHandle uintptr

func handCursor() uintptr {
	if handCursorHandle == 0 {
		handCursorHandle, _, _ = procLoadCursor.Call(0, 32649 /*IDC_HAND*/)
	}
	return handCursorHandle
}

var buttons = []struct {
	label string
	id    int
}{
	{"AutoFix + Launch Muse", 0},
	{"Doctor", 1},
	{"Verify", 2},
	{"Patch", 3},
	{"Clean Cache", 4},
	{"Clean Session", 5},
	{"Rollback", 6},
	{"Troubleshoot + Copy Report", 7},
}

func (g *guiState) layout() layout {
	var rc winRect
	procGetClientRect.Call(g.hwnd, uintptr(unsafe.Pointer(&rc)))
	w := float32(rc.R)
	h := float32(rc.B)
	s := g.sc
	pad := s(18)
	lay := layout{w: w, h: h}
	lay.dollX = pad
	lay.dollY = s(16)
	lay.dollSize = s(82)
	lay.titleX = pad + s(96)
	lay.stateChipX = lay.titleX
	lay.stateChipY = s(72)
	lay.stateChipW = s(170)
	lay.stateChipH = s(22)
	lay.statusY = s(112)
	lay.primaryY = s(158)
	lay.gridY = s(218)
	lay.cardY = s(358) // below primary + 3x2 grid + report button
	// Bottom-anchored: link row, footer sentence, verdict banner, then
	// the progress card absorbs the remaining height so resizing reflows
	// cleanly.
	lay.linkY = h - s(26)
	lay.footerY = lay.linkY - s(22)
	lay.verdictY = lay.footerY - s(56)
	lw := (w - 2*pad) / float32(len(footerLinks))
	for i := range footerLinks {
		lay.linkRects[i] = gdipRectF{pad + float32(i)*lw, lay.linkY - s(2), lw, s(20)}
	}
	lay.cardH = lay.verdictY - s(10) - lay.cardY
	if lay.cardH < s(190) {
		lay.cardH = s(190)
	}
	lay.rowH = (lay.cardH - s(38)) / 8
	if lay.rowH < s(21) {
		lay.rowH = s(21)
	}
	if lay.rowH > s(30) {
		lay.rowH = s(30)
	}
	// Buttons: primary full width; grid 3x2; report full width below.
	lay.btnRects[0] = gdipRectF{pad, lay.primaryY, w - 2*pad, s(50)}
	gw := (w - 2*pad - 2*s(8)) / 3
	for i := 0; i < 6; i++ {
		col := float32(i % 3)
		row := float32(i / 3)
		lay.btnRects[i+1] = gdipRectF{pad + col*(gw+s(8)), lay.gridY + row*s(46), gw, s(38)}
	}
	lay.btnRects[7] = gdipRectF{pad, lay.gridY + 2*s(46), w - 2*pad, s(38)}
	return lay
}

// linkAt returns the footer link under the point, or -1. Links stay
// clickable while a job runs: they only open the browser.
func (g *guiState) linkAt(x, y int32) int {
	lay := g.layout()
	fx, fy := float32(x), float32(y)
	for i, r := range lay.linkRects {
		if fx >= r.X && fx < r.X+r.W && fy >= r.Y && fy < r.Y+r.H {
			return i
		}
	}
	return -1
}

func (g *guiState) buttonAt(x, y int32) int {
	g.mu.Lock()
	running := g.running
	g.mu.Unlock()
	if running {
		return -1
	}
	lay := g.layout()
	fx, fy := float32(x), float32(y)
	for i, r := range lay.btnRects {
		if fx >= r.X && fx < r.X+r.W && fy >= r.Y && fy < r.Y+r.H {
			return i
		}
	}
	return -1
}

// --- painting ---

func (g *guiState) paint(hdc uintptr) {
	var rc winRect
	procGetClientRect.Call(g.hwnd, uintptr(unsafe.Pointer(&rc)))
	w, h := rc.R, rc.B
	if w <= 0 || h <= 0 {
		return
	}
	if g.memDC == 0 || g.memW != w || g.memH != h {
		if g.memDC == 0 {
			g.memDC, _, _ = procCreateCompatDC.Call(hdc)
		}
		newBmp, _, _ := procCreateCompatBmp.Call(hdc, uintptr(w), uintptr(h))
		prev, _, _ := procSelectObj.Call(g.memDC, newBmp)
		if g.memBmp != 0 && prev == g.memBmp {
			procDeleteObject.Call(g.memBmp)
		}
		g.memBmp = newBmp
		g.memW, g.memH = w, h
	}
	var gr uintptr
	if st, _, _ := gdipCreateFromHDC.Call(g.memDC, uintptr(unsafe.Pointer(&gr))); st != 0 || gr == 0 {
		return
	}
	gdipSetSmoothing.Call(gr, smoothingAntiAlias)
	gdipSetInterp.Call(gr, interpHighQuality)
	gdipSetTextHint.Call(gr, textHintAntiAlias)
	g.drawScene(gr)
	gdipDeleteGraphics.Call(gr)
	procBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), g.memDC, 0, 0, srccopy)
}

// drawing helpers (UI thread)

func solidBrush(color uint32) uintptr {
	var b uintptr
	gdipCreateSolidFill.Call(uintptr(color), uintptr(unsafe.Pointer(&b)))
	return b
}

func gradBrush(rect gdipRectF, c1, c2 uint32, mode uintptr) uintptr {
	var b uintptr
	gdipCreateLineBrush.Call(uintptr(unsafe.Pointer(&rect)), uintptr(c1), uintptr(c2), mode, 0, uintptr(unsafe.Pointer(&b)))
	return b
}

func penOf(color uint32, width float32) uintptr {
	var p uintptr
	gdipCreatePen1.Call(uintptr(color), f32(width), unitPixel, uintptr(unsafe.Pointer(&p)))
	return p
}

func roundRectPath(x, y, w, h, r float32) uintptr {
	var path uintptr
	gdipCreatePath.Call(0, uintptr(unsafe.Pointer(&path)))
	d := 2 * r
	gdipAddPathArc.Call(path, f32(x), f32(y), f32(d), f32(d), f32(180), f32(90))
	gdipAddPathArc.Call(path, f32(x+w-d), f32(y), f32(d), f32(d), f32(270), f32(90))
	gdipAddPathArc.Call(path, f32(x+w-d), f32(y+h-d), f32(d), f32(d), f32(0), f32(90))
	gdipAddPathArc.Call(path, f32(x), f32(y+h-d), f32(d), f32(d), f32(90), f32(90))
	gdipClosePathFigure.Call(path)
	return path
}

func (g *guiState) fillRound(gr uintptr, x, y, w, h, r float32, brush uintptr) {
	path := roundRectPath(x, y, w, h, r)
	gdipFillPath.Call(gr, brush, path)
	gdipDeletePath.Call(path)
}

func (g *guiState) strokeRound(gr uintptr, x, y, w, h, r float32, pen uintptr) {
	path := roundRectPath(x, y, w, h, r)
	gdipDrawPath.Call(gr, pen, path)
	gdipDeletePath.Call(path)
}

func (g *guiState) drawCard(gr uintptr, x, y, w, h, r float32) {
	shadow := solidBrush(cShadow)
	g.fillRound(gr, x, y+g.sc(3), w, h, r, shadow)
	gdipDeleteBrush.Call(shadow)
	white := solidBrush(cCard)
	g.fillRound(gr, x, y, w, h, r, white)
	gdipDeleteBrush.Call(white)
}

func (g *guiState) text(gr uintptr, s string, fontName string, color uint32, rect gdipRectF, align uintptr, wrap bool) {
	font := g.fonts[fontName]
	if font == 0 {
		return
	}
	flags := uintptr(sfNoClip)
	if !wrap {
		flags |= sfNoWrap
	}
	var sf uintptr
	gdipCreateStringFmt.Call(flags, 0, uintptr(unsafe.Pointer(&sf)))
	gdipSetFmtAlign.Call(sf, align)
	gdipSetFmtLineAlign.Call(sf, sfAlignCenter)
	brush := solidBrush(color)
	gdipDrawString.Call(gr, uintptr(unsafe.Pointer(wstr(s))), ^uintptr(0), font, uintptr(unsafe.Pointer(&rect)), sf, brush)
	gdipDeleteBrush.Call(brush)
	gdipDeleteStringFmt.Call(sf)
}

func (g *guiState) measure(gr uintptr, s string, fontName string) float32 {
	font := g.fonts[fontName]
	if font == 0 {
		return 0
	}
	var sf uintptr
	gdipCreateStringFmt.Call(sfNoWrap|sfNoClip, 0, uintptr(unsafe.Pointer(&sf)))
	defer gdipDeleteStringFmt.Call(sf)
	rect := gdipRectF{0, 0, 10000, 100}
	var box gdipRectF
	var fitted, lines int32
	gdipMeasureString.Call(gr, uintptr(unsafe.Pointer(wstr(s))), ^uintptr(0), font,
		uintptr(unsafe.Pointer(&rect)), sf, uintptr(unsafe.Pointer(&box)),
		uintptr(unsafe.Pointer(&fitted)), uintptr(unsafe.Pointer(&lines)))
	return box.W
}

// fitText truncates s with an ellipsis to fit maxW pixels.
func (g *guiState) fitText(gr uintptr, s string, fontName string, maxW float32) string {
	if g.measure(gr, s, fontName) <= maxW {
		return s
	}
	runes := []rune(s)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if g.measure(gr, string(runes[:mid])+"…", fontName) <= maxW {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return string(runes[:lo]) + "…"
}

func (g *guiState) drawScene(gr uintptr) {
	lay := g.layout()
	s := g.sc
	status, steps, verdict, verdictK, progress, running, doll := g.snapshot()

	// Background.
	bg := solidBrush(cBg)
	gdipFillRect.Call(gr, bg, f32(0), f32(0), f32(lay.w), f32(lay.h))
	gdipDeleteBrush.Call(bg)

	// Header: doll circle.
	circle := gdipRectF{lay.dollX, lay.dollY, lay.dollSize, lay.dollSize}
	peach := gradBrush(circle, cPeach1, cPeach2, gradModeForwardDiag)
	gdipFillEllipse.Call(gr, peach, f32(circle.X), f32(circle.Y), f32(circle.W), f32(circle.H))
	gdipDeleteBrush.Call(peach)
	ring := penOf(cPeachRing, s(1.5))
	gdipDrawEllipse.Call(gr, ring, f32(circle.X), f32(circle.Y), f32(circle.W), f32(circle.H))
	gdipDeletePen.Call(ring)
	if g.dollReady {
		if bmps := dollBitmaps[doll]; len(bmps) > 0 {
			frame := bmps[g.frame%len(bmps)]
			var clipPath uintptr
			gdipCreatePath.Call(0, uintptr(unsafe.Pointer(&clipPath)))
			gdipAddPathEllipse.Call(clipPath, f32(circle.X), f32(circle.Y), f32(circle.W), f32(circle.H))
			gdipSetClipPath.Call(gr, clipPath, 0)
			dw := s(76)
			dx := circle.X + (lay.dollSize-dw)/2
			dy := circle.Y + lay.dollSize - dw + s(4)
			gdipDrawImageRect.Call(gr, frame, f32(dx), f32(dy), f32(dw), f32(dw))
			gdipResetClip.Call(gr)
			gdipDeletePath.Call(clipPath)
		}
	}

	// Title block.
	titleW := lay.w - lay.titleX - s(120)
	if titleW < s(120) {
		titleW = s(120)
	}
	g.text(gr, "Muse Cleaner", "title", cInk, gdipRectF{lay.titleX, s(18), titleW, s(30)}, sfAlignNear, false)
	g.text(gr, "Easy, leak-free Muse entry — one click.", "subtitle", cMuted, gdipRectF{lay.titleX, s(50), titleW, s(18)}, sfAlignNear, false)

	// State chip.
	stateLabel := "Idle · ready"
	if running {
		stateLabel = "Working…"
	} else if doll == dollMilestone {
		stateLabel = "All good · celebrating"
	} else if verdictK == 2 {
		stateLabel = "Needs attention"
	}
	chipW := g.measure(gr, stateLabel, "chip") + s(30)
	chipBg := solidBrush(cChipBg)
	g.fillRound(gr, lay.stateChipX, lay.stateChipY, chipW, lay.stateChipH, lay.stateChipH/2, chipBg)
	gdipDeleteBrush.Call(chipBg)
	dotR := s(3.5)
	dotY := lay.stateChipY + lay.stateChipH/2
	if running && (g.frame/6)%2 == 0 {
		dotR = s(5)
	}
	dot := solidBrush(cActive)
	gdipFillEllipse.Call(gr, dot, f32(lay.stateChipX+s(10)-dotR), f32(dotY-dotR), f32(2*dotR), f32(2*dotR))
	gdipDeleteBrush.Call(dot)
	g.text(gr, stateLabel, "chip", cChipText, gdipRectF{lay.stateChipX + s(18), lay.stateChipY, chipW - s(22), lay.stateChipH}, sfAlignNear, false)

	// Version chip (top right).
	verLabel := "v" + Version
	verW := g.measure(gr, verLabel, "chip") + s(20)
	verX := lay.w - s(18) - verW
	verBg := solidBrush(cVerBg)
	g.fillRound(gr, verX, s(18), verW, s(22), s(11), verBg)
	gdipDeleteBrush.Call(verBg)
	g.text(gr, verLabel, "chip", cCoralText, gdipRectF{verX, s(18), verW, s(22)}, sfAlignCenter, false)

	// Status chips row.
	type chip struct {
		label string
		value string
		ok    bool
		ready bool
	}
	chips := []chip{
		{"Proxy", status.proxyText, status.proxyOK, status.ready},
		{"Firewall", status.fwText, status.fwOK, status.ready},
		{"Muse", status.exitText, status.exitOK, status.ready},
	}
	pad := s(18)
	cw := (lay.w - 2*pad - 2*s(8)) / 3
	for i, c := range chips {
		x := pad + float32(i)*(cw+s(8))
		g.drawCard(gr, x, lay.statusY, cw, s(34), s(12))
		dotColor, halo := cAmber, cAmberBg
		if c.ready && c.ok {
			dotColor, halo = cGreen, cGreenBg
		} else if c.ready && !c.ok {
			dotColor, halo = cRed, cRedBg
		}
		cy := lay.statusY + s(17)
		haloB := solidBrush(halo)
		gdipFillEllipse.Call(gr, haloB, f32(x+s(11)-s(7)), f32(cy-s(7)), f32(s(14)), f32(s(14)))
		gdipDeleteBrush.Call(haloB)
		dotB := solidBrush(dotColor)
		gdipFillEllipse.Call(gr, dotB, f32(x+s(11)-s(4)), f32(cy-s(4)), f32(s(8)), f32(s(8)))
		gdipDeleteBrush.Call(dotB)
		labelW := g.measure(gr, c.label, "status")
		g.text(gr, c.label, "status", cMuted, gdipRectF{x + s(24), lay.statusY, labelW + s(4), s(34)}, sfAlignNear, false)
		valX := x + s(28) + labelW
		val := g.fitText(gr, c.value, "statusBold", x+cw-valX-s(8))
		g.text(gr, val, "statusBold", cInk, gdipRectF{valX, lay.statusY, x + cw - valX - s(6), s(34)}, sfAlignNear, false)
	}

	// Primary button.
	pr := lay.btnRects[0]
	primaryBrush := gradBrush(pr, cCoral1, cCoral2, gradModeForwardDiag)
	if running {
		gdipDeleteBrush.Call(primaryBrush)
		primaryBrush = solidBrush(cDisabledBg)
	}
	shadow := solidBrush(argb(70, 255, 95, 82))
	g.fillRound(gr, pr.X, pr.Y+s(4), pr.W, pr.H, s(15), shadow)
	gdipDeleteBrush.Call(shadow)
	g.fillRound(gr, pr.X, pr.Y, pr.W, pr.H, s(15), primaryBrush)
	gdipDeleteBrush.Call(primaryBrush)
	if running && progress > 0 {
		var clipPath uintptr
		clipPath = roundRectPath(pr.X, pr.Y, pr.W, pr.H, s(15))
		gdipSetClipPath.Call(gr, clipPath, 0)
		barB := solidBrush(cBarWhite)
		gdipFillRect.Call(gr, barB, f32(pr.X), f32(pr.Y+pr.H-s(4)), f32(pr.W*progress), f32(s(4)))
		gdipDeleteBrush.Call(barB)
		gdipResetClip.Call(gr)
		gdipDeletePath.Call(clipPath)
	}
	primaryText := cWhite
	if running {
		primaryText = cDisabledTx
	}
	g.text(gr, buttons[0].label, "primary", primaryText, pr, sfAlignCenter, false)
	if g.focus == 0 && !running {
		fp := penOf(cCoralText, s(2))
		g.strokeRound(gr, pr.X-s(3), pr.Y-s(3), pr.W+s(6), pr.H+s(6), s(17), fp)
		gdipDeletePen.Call(fp)
	}

	// Secondary buttons.
	for i := 1; i < len(buttons); i++ {
		r := lay.btnRects[i]
		fill := cCard
		border := cBtnBorder
		textColor := cCoralText
		if running {
			fill = cDisabledBg
			textColor = cDisabledTx
		} else if g.pressed == i {
			fill = cBtnHover
			border = cBtnHoverBdr
		} else if g.hover == i {
			fill = cBtnHover
			border = cBtnHoverBdr
		}
		fb := solidBrush(fill)
		g.fillRound(gr, r.X, r.Y, r.W, r.H, s(12), fb)
		gdipDeleteBrush.Call(fb)
		bp := penOf(border, s(1.5))
		g.strokeRound(gr, r.X, r.Y, r.W, r.H, s(12), bp)
		gdipDeletePen.Call(bp)
		g.text(gr, buttons[i].label, "button", textColor, r, sfAlignCenter, false)
		if g.focus == i && !running {
			fp := penOf(cCoralText, s(2))
			g.strokeRound(gr, r.X-s(3), r.Y-s(3), r.W+s(6), r.H+s(6), s(14), fp)
			gdipDeletePen.Call(fp)
		}
	}

	// Progress card.
	g.drawCard(gr, pad, lay.cardY, lay.w-2*pad, lay.cardH, s(15))
	g.text(gr, "P R O G R E S S", "cardTitle", cFaint, gdipRectF{pad + s(14), lay.cardY + s(8), s(200), s(16)}, sfAlignNear, false)
	rowY := lay.cardY + s(30)
	rowH := lay.rowH
	for i, st := range steps {
		if i >= 8 {
			break
		}
		y := rowY + float32(i)*rowH
		if i > 0 {
			sep := penOf(argb(255, 250, 240, 230), 1)
			gdipDrawLine.Call(gr, sep, f32(pad+s(14)), f32(y-s(2)), f32(lay.w-pad-s(14)), f32(y-s(2)))
			gdipDeletePen.Call(sep)
		}
		// Step icon.
		cx := pad + s(14) + s(9.5)
		cy := y + rowH/2
		iconR := s(9.5)
		switch st.state {
		case stepOK:
			b := solidBrush(cGreen)
			gdipFillEllipse.Call(gr, b, f32(cx-iconR), f32(cy-iconR), f32(2*iconR), f32(2*iconR))
			gdipDeleteBrush.Call(b)
			p := penOf(cWhite, s(2))
			gdipDrawLine.Call(gr, p, f32(cx-s(4.5)), f32(cy), f32(cx-s(1.5)), f32(cy+s(3.5)))
			gdipDrawLine.Call(gr, p, f32(cx-s(1.5)), f32(cy+s(3.5)), f32(cx+s(4.5)), f32(cy-s(3.5)))
			gdipDeletePen.Call(p)
		case stepFail:
			b := solidBrush(cRed)
			gdipFillEllipse.Call(gr, b, f32(cx-iconR), f32(cy-iconR), f32(2*iconR), f32(2*iconR))
			gdipDeleteBrush.Call(b)
			p := penOf(cWhite, s(2))
			gdipDrawLine.Call(gr, p, f32(cx-s(3.5)), f32(cy-s(3.5)), f32(cx+s(3.5)), f32(cy+s(3.5)))
			gdipDrawLine.Call(gr, p, f32(cx+s(3.5)), f32(cy-s(3.5)), f32(cx-s(3.5)), f32(cy+s(3.5)))
			gdipDeletePen.Call(p)
		case stepRun:
			b := solidBrush(cActive)
			gdipFillEllipse.Call(gr, b, f32(cx-iconR), f32(cy-iconR), f32(2*iconR), f32(2*iconR))
			gdipDeleteBrush.Call(b)
			wb := solidBrush(cWhite)
			for d := -1; d <= 1; d++ {
				gdipFillEllipse.Call(gr, wb, f32(cx+float32(d)*s(4.5)-s(1.3)), f32(cy-s(1.3)), f32(s(2.6)), f32(s(2.6)))
			}
			gdipDeleteBrush.Call(wb)
		default:
			b := solidBrush(cPendingBg)
			gdipFillEllipse.Call(gr, b, f32(cx-iconR), f32(cy-iconR), f32(2*iconR), f32(2*iconR))
			gdipDeleteBrush.Call(b)
			db := solidBrush(cFaint)
			gdipFillEllipse.Call(gr, db, f32(cx-s(1.6)), f32(cy-s(1.6)), f32(s(3.2)), f32(s(3.2)))
			gdipDeleteBrush.Call(db)
		}
		labelColor := cInk
		if st.state == stepPending {
			labelColor = cFaint
		}
		detailW := s(230)
		labelMax := lay.w - 2*pad - s(40) - detailW - s(14)
		label := g.fitText(gr, st.label, "step", labelMax)
		g.text(gr, label, "step", labelColor, gdipRectF{pad + s(40), y, labelMax, rowH}, sfAlignNear, false)
		if st.detail != "" {
			detail := g.fitText(gr, st.detail, "detail", detailW)
			g.text(gr, detail, "detail", cMuted, gdipRectF{lay.w - pad - s(14) - detailW, y, detailW, rowH}, sfAlignFar, false)
		}
	}

	// Verdict banner.
	vBg, vText := cChipBg, cMuted
	if verdictK == 1 {
		vBg, vText = cVerdictGood, cVerdictGoodT
	} else if verdictK == 2 {
		vBg, vText = cVerdictBad, cVerdictBadT
	}
	vb := solidBrush(vBg)
	g.fillRound(gr, pad, lay.verdictY, lay.w-2*pad, s(44), s(15), vb)
	gdipDeleteBrush.Call(vb)
	g.text(gr, verdict, "verdict", vText, gdipRectF{pad + s(14), lay.verdictY, lay.w - 2*pad - s(28), s(44)}, sfAlignNear, true)

	// Footer sentence, then the community link row.
	g.text(gr, "Rollback restores everything — one click, fully reversible.", "footer", cFaint,
		gdipRectF{pad, lay.footerY, lay.w - 2*pad, s(16)}, sfAlignCenter, false)
	for i, lk := range footerLinks {
		r := lay.linkRects[i]
		color := cMuted
		if g.linkHover == i || g.pressedLink == i {
			color = cCoralText
		}
		g.text(gr, lk.label, "footer", color, r, sfAlignCenter, false)
		if g.linkHover == i {
			tw := g.measure(gr, lk.label, "footer")
			ub := solidBrush(cCoralText)
			g.fillRound(gr, r.X+(r.W-tw)/2, r.Y+r.H-s(3), tw, s(1.5), s(0.75), ub)
			gdipDeleteBrush.Call(ub)
		}
	}
}

// --- jobs ---

func (g *guiState) activate(idx int) {
	g.mu.Lock()
	if g.running || idx < 0 || idx >= len(buttons) {
		g.mu.Unlock()
		return
	}
	g.running = true
	g.doll = dollWorking
	g.dollTick = 0
	g.progress = 0
	g.verdict = "Working…"
	g.verdictK = 0
	g.mu.Unlock()
	g.postRefresh()
	id := buttons[idx].id
	go func() {
		runtime.LockOSThread()
		done := win32.InitCOMApartment()
		defer done()
		switch id {
		case 0:
			g.jobAutoFix()
		case 1:
			g.jobDoctor()
		case 2:
			g.jobVerify()
		case 3:
			g.jobPatch()
		case 4:
			g.jobClean(false)
		case 5:
			g.jobClean(true)
		case 6:
			g.jobRollback()
		case 7:
			g.jobReport()
		}
	}()
}

func (g *guiState) jobAutoFix() {
	g.setSteps(defaultSteps())
	verdict, err := runAutoFix(func(ev stepEvent) {
		i := ev.Index - 1
		switch ev.State {
		case "run":
			g.setStep(i, stepRun, "")
			g.setProgress(float32(i) / 8)
		case "ok":
			g.setStep(i, stepOK, ev.Detail)
			g.setProgress(float32(i+1) / 8)
		case "fail":
			g.setStep(i, stepFail, ev.Detail)
			g.setProgress(float32(i+1) / 8)
		case "info":
			g.mu.Lock()
			if i >= 0 && i < len(g.steps) && g.steps[i].state != stepFail {
				g.steps[i].detail = ev.Detail
				if g.steps[i].state == stepRun {
					g.steps[i].state = stepOK
				}
			}
			g.mu.Unlock()
			g.postRefresh()
		}
	})
	if err != nil && verdict == "" {
		verdict = "AutoFix stopped: " + err.Error()
	}
	if err != nil {
		verdict += " Full log: " + runLogPath()
	}
	kind := 2
	success := false
	if strings.HasPrefix(verdict, "ALL GOOD") {
		kind = 1
		success = true
	} else if strings.HasPrefix(verdict, "NO CONNECTIONS") {
		kind = 0
	}
	g.setVerdict(verdict, kind)
	g.finishJob(success)
}

func (g *guiState) jobDoctor() {
	g.setSteps([]stepRow{
		{label: "Package and WebView2"},
		{label: "Endpoints (parallel probes)"},
		{label: "VM lease state"},
	})
	g.setStep(0, stepRun, "")
	rep := doctor.Run(true, false)
	if rep.Package.PackageFullName == "" {
		g.setStep(0, stepFail, "package not found")
		g.setVerdict("Doctor: Muse package not found. Install Muse first.", 2)
		g.finishJob(false)
		return
	}
	g.setStep(0, stepOK, fmt.Sprintf("%s · %s", rep.Package.PackageFullName, rep.Package.Status))
	g.setProgress(0.33)
	okCount, failCount, skipCount := 0, 0, 0
	firstFail := ""
	for _, ep := range rep.EndpointResults {
		switch {
		case ep.Class == "skipped":
			skipCount++
		case ep.Error != "" || ep.Class == "fail":
			failCount++
			if firstFail == "" {
				firstFail = ep.URL
			}
		default:
			okCount++
		}
	}
	switch {
	case skipCount > 0 && failCount == 0:
		g.setStep(1, stepFail, fmt.Sprintf("%d skipped · no local proxy", skipCount))
	case failCount == 0:
		g.setStep(1, stepOK, fmt.Sprintf("%d/%d OK", okCount, len(rep.EndpointResults)))
	default:
		g.setStep(1, stepFail, fmt.Sprintf("%d failed · %s", failCount, firstFail))
	}
	g.setProgress(0.66)
	funnel := rep.FunnelState
	if funnel == "" {
		funnel = "not reported"
	}
	g.setStep(2, stepOK, funnel)
	g.setProgress(1)
	switch {
	case skipCount > 0 && failCount == 0:
		g.setVerdict("Doctor finished — endpoint probes skipped: no local proxy, nothing probed directly. Start your VPN/proxy client, then run Doctor again.", 2)
		g.finishJob(false)
	case failCount == 0:
		g.setVerdict("Doctor finished — everything reachable through the proxy.", 1)
		g.finishJob(true)
	default:
		g.setVerdict("Doctor finished with endpoint failures. Run AutoFix.", 2)
		g.finishJob(false)
	}
}

func (g *guiState) jobVerify() {
	g.setSteps([]stepRow{
		{label: "Proxied exit"},
		{label: "Connection audit (TCP+UDP+v6)"},
	})
	g.setStep(0, stepRun, "")
	proxyURL := ""
	if detected := proxy.DetectLocalProxies(250 * time.Millisecond); len(detected) > 0 {
		proxyURL = detected[0].URL()
	}
	if proxyURL == "" {
		g.setStep(0, stepFail, "no local proxy")
		g.setVerdict("Verify failed: no working local proxy found. Start your VPN/proxy client.", 2)
		g.finishJob(false)
		return
	}
	geo, err := envsync.DetectExitGeo(proxyURL)
	if err != nil {
		g.setStep(0, stepFail, "lookup failed")
		g.setVerdict("Verify failed: proxied exit lookup failed.", 2)
		g.finishJob(false)
		return
	}
	if !envsync.IsLaunchedMarket(geo.CountryCode) {
		g.setStep(0, stepFail, geo.CountryCode+" · "+geo.IP)
		g.setVerdict("Verify failed: proxy exit is not a launched Muse market.", 2)
		g.finishJob(false)
		return
	}
	g.setStep(0, stepOK, fmt.Sprintf("%s · %s", geo.CountryCode, geo.IP))
	g.setProgress(0.5)
	g.setStep(1, stepRun, "")
	rep := pollAudit(proxyPortFromURL(proxyURL), 8*time.Second)
	if rep == nil {
		g.setStep(1, stepFail, "audit error")
		g.setVerdict("Verify failed: connection audit error.", 2)
		g.finishJob(false)
		return
	}
	g.setProgress(1)
	switch {
	case len(rep.Bypass) > 0:
		g.setStep(1, stepFail, fmt.Sprintf("%d bypass", len(rep.Bypass)))
		g.setVerdict("Direct connections found. Run AutoFix to fence Muse.", 2)
		g.finishJob(false)
	case len(rep.Proxied) > 0:
		g.setStep(1, stepOK, fmt.Sprintf("0 bypass · %d proxied", len(rep.Proxied)))
		g.setVerdict("ALL GOOD: Muse traffic goes through the local proxy.", 1)
		g.finishJob(true)
	default:
		g.setStep(1, stepFail, "no connections seen")
		g.setVerdict("No Muse connections seen yet. Use Muse, then Verify again.", 0)
		g.finishJob(false)
	}
}

func (g *guiState) jobPatch() {
	g.setSteps([]stepRow{
		{label: "Locate Muse and check version"},
		{label: "Back up and apply patches"},
		{label: "Verify patched assemblies"},
	})
	g.setStep(0, stepRun, "")
	loc, err := proxy.FindMuseInstallLocation()
	if err != nil {
		g.setStep(0, stepFail, "not found")
		g.setVerdict("Patch failed: "+err.Error(), 2)
		g.finishJob(false)
		return
	}
	g.setStep(0, stepOK, "v"+patcher.PackageVersionOf(loc))
	g.setProgress(0.33)
	g.setStep(1, stepRun, "")
	rep, err := patcher.PatchUnpackedDir(loc, false)
	if err != nil {
		g.setStep(1, stepFail, "apply failed")
		g.setVerdict("Patch failed: "+err.Error(), 2)
		g.finishJob(false)
		return
	}
	g.setStep(1, stepOK, fmt.Sprintf("%d methods across %d file(s)", rep.MethodsCount, len(rep.FilesPatched)))
	g.setProgress(0.66)
	g.setStep(2, stepRun, "")
	g.setProgress(1)
	if patcher.IsUnpackedPatched(loc) {
		g.setStep(2, stepOK, "full set verified")
		g.setVerdict("Patch set applied safely. Rollback can restore the originals.", 1)
		g.finishJob(true)
	} else {
		g.setStep(2, stepFail, "set incomplete")
		g.setVerdict("Patch set incomplete — a patch matched nothing. See counts above.", 2)
		g.finishJob(false)
	}
}

func (g *guiState) jobClean(session bool) {
	if session {
		g.setSteps([]stepRow{
			{label: "Close Muse"},
			{label: "Back up session state"},
			{label: "Clean session and geo state"},
		})
		g.setStep(0, stepRun, "")
		proxy.CloseMuse()
		g.setStep(0, stepOK, "tree closed")
		g.setProgress(0.33)
		g.setStep(1, stepRun, "")
		res, err := cleaner.SurgicalClean(cleaner.CleanOptions{Mode: cleaner.ModeSession, Backup: true})
		if err != nil {
			g.setStep(1, stepFail, "clean failed")
			g.setVerdict("Clean Session failed: "+err.Error(), 2)
			g.finishJob(false)
			return
		}
		g.setStep(1, stepOK, "zipped")
		g.setProgress(0.66)
		if len(res.SkippedPaths) > 0 {
			g.setStep(2, stepFail, fmt.Sprintf("%d skipped", len(res.SkippedPaths)))
			g.setVerdict(fmt.Sprintf("Clean incomplete: %d paths skipped (locked).", len(res.SkippedPaths)), 2)
			g.finishJob(false)
			return
		}
		g.setStep(2, stepOK, fmt.Sprintf("%d paths", len(res.RemovedPaths)))
		g.setProgress(1)
		g.setVerdict("Session cleaned with a full restore point.", 1)
		g.finishJob(true)
		return
	}
	g.setSteps([]stepRow{
		{label: "Back up cache targets"},
		{label: "Clean WebView2 cache"},
	})
	g.setStep(0, stepRun, "")
	res, err := cleaner.SurgicalClean(cleaner.CleanOptions{Mode: cleaner.ModeCache, Backup: true})
	if err != nil {
		g.setStep(0, stepFail, "clean failed")
		g.setVerdict("Clean Cache failed: "+err.Error(), 2)
		g.finishJob(false)
		return
	}
	g.setStep(0, stepOK, "zip written first")
	g.setProgress(0.5)
	if len(res.SkippedPaths) > 0 {
		g.setStep(1, stepFail, fmt.Sprintf("%d skipped", len(res.SkippedPaths)))
		g.setVerdict(fmt.Sprintf("Clean incomplete: %d paths skipped (locked).", len(res.SkippedPaths)), 2)
		g.finishJob(false)
		return
	}
	g.setStep(1, stepOK, "login preserved")
	g.setProgress(1)
	g.setVerdict("Cache cleaned — your login is untouched.", 1)
	g.finishJob(true)
}

func (g *guiState) jobRollback() {
	g.setSteps([]stepRow{
		{label: "Firewall off"},
		{label: "Restore proxy and environment"},
		{label: "Restore timezone, locale, patch"},
	})
	g.setStep(0, stepRun, "")
	parts := rollbackParts()
	byName := map[string]rollbackPart{}
	for _, p := range parts {
		byName[p.Name] = p
	}
	failed := false
	apply := func(i int, names ...string) {
		var notes []string
		for _, n := range names {
			if p, ok := byName[n]; ok {
				if p.Err != nil {
					g.setStep(i, stepFail, n+" failed")
					failed = true
					return
				}
				notes = append(notes, p.Note)
			}
		}
		g.setStep(i, stepOK, strings.Join(notes, " · "))
	}
	apply(0, "Firewall off", "WER fence off")
	g.setProgress(0.33)
	apply(1, "System proxy restore", "User proxy environment restore")
	g.setProgress(0.66)
	apply(2, "Timezone/locale/GeoID restore", "Patch restore")
	g.setProgress(1)
	if failed {
		g.setVerdict("Rollback finished with errors. Run CLI rollback for detail.", 2)
		g.finishJob(false)
	} else {
		g.setVerdict("Rolled back — everything is exactly as before.", 1)
		g.finishJob(true)
	}
}

// jobReport is the one-click troubleshooting button: full diagnostics,
// plain-language findings in the verdict, and the sanitized report copied
// to the clipboard and saved to a file the user can open/share.
func (g *guiState) jobReport() {
	text, findings := buildSupportReport()
	copied := report.CopyToClipboard(text) == nil
	path, saveErr := report.Save(text)
	verdict := "Troubleshoot: " + findings[0]
	if copied {
		verdict += " Sanitized report copied to clipboard"
	}
	if saveErr == nil {
		verdict += " and saved to " + path + "."
		_ = report.OpenFile(path)
	} else {
		verdict += "."
	}
	kind := 1
	if len(findings) > 1 || findings[0][:2] != "No" {
		kind = 2
	}
	g.setVerdict(verdict, kind)
	g.finishJob(kind == 1)
}
