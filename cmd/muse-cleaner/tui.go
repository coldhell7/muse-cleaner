package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"github.com/dalroot/muse-cleaner/pkg/proxy"
)

// Modern full-screen TUI: raw console input (kernel32 ReadConsoleInputW),
// ANSI rendering, arrow-key + Enter navigation, live AutoFix checklist.
// Stdlib syscall only.

var (
	kernel32TUI            = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode     = kernel32TUI.NewProc("GetConsoleMode")
	procSetConsoleMode     = kernel32TUI.NewProc("SetConsoleMode")
	procGetStdHandle       = kernel32TUI.NewProc("GetStdHandle")
	procReadConsoleIn      = kernel32TUI.NewProc("ReadConsoleInputW")
	procGetConsoleWin      = kernel32TUI.NewProc("GetConsoleWindow")
	procGetConsoleProcList = kernel32TUI.NewProc("GetConsoleProcessList")
	procAttachConsole      = kernel32TUI.NewProc("AttachConsole")
)

const (
	stdInputHandle  = uintptr(0xFFFFFFF6) // STD_INPUT_HANDLE (-10)
	stdOutputHandle = uintptr(0xFFFFFFF5) // STD_OUTPUT_HANDLE (-11)
	stdErrorHandle  = uintptr(0xFFFFFFF4) // STD_ERROR_HANDLE (-12)

	enableProcessedInput = 0x0001
	enableLineInput      = 0x0002
	enableEchoInput      = 0x0004
	enableVTProcessing   = 0x0004 // output: ENABLE_VIRTUAL_TERMINAL_PROCESSING
	enableVTInput        = 0x0200

	vkUp     = 0x26
	vkDown   = 0x28
	vkReturn = 0x0D
	vkEscape = 0x1B
)

// hasConsole reports whether an interactive console is attached (launched
// from a shell). A double-clicked console-subsystem exe gets a fresh
// console with only itself attached; that case prefers the GUI.
// attachParentConsole attaches to the parent process console when this
// process has none (GUI-subsystem build launched from a terminal), then
// rebinds stdio to the attached console handles. No-op when a console is
// already attached or the parent has none (double-click launch).
func attachParentConsole() {
	if h, _, _ := procGetConsoleWin.Call(); h != 0 {
		return
	}
	if r, _, _ := procAttachConsole.Call(^uintptr(0)); r == 0 { // ATTACH_PARENT_PROCESS
		return
	}
	if in, _, _ := procGetStdHandle.Call(stdInputHandle); in != 0 && in != ^uintptr(0) {
		os.Stdin = os.NewFile(in, "CONIN$")
	}
	if out, _, _ := procGetStdHandle.Call(stdOutputHandle); out != 0 && out != ^uintptr(0) {
		os.Stdout = os.NewFile(out, "CONOUT$")
	}
	if errh, _, _ := procGetStdHandle.Call(stdErrorHandle); errh != 0 && errh != ^uintptr(0) {
		os.Stderr = os.NewFile(errh, "CONOUT$")
	}
}

func hasConsole() bool {
	h, _, _ := procGetConsoleWin.Call()
	if h == 0 {
		return false
	}
	var pids [4]uint32
	n, _, _ := procGetConsoleProcList.Call(uintptr(unsafe.Pointer(&pids[0])), 4)
	return n > 1
}

type console struct {
	in, out       uintptr
	oldIn, oldOut uint32
}

func openConsole() (*console, error) {
	in, _, _ := procGetStdHandle.Call(stdInputHandle)
	out, _, _ := procGetStdHandle.Call(stdOutputHandle)
	c := &console{in: in, out: out}
	procGetConsoleMode.Call(in, uintptr(unsafe.Pointer(&c.oldIn)))
	procGetConsoleMode.Call(out, uintptr(unsafe.Pointer(&c.oldOut)))
	// Raw input: no line editing/echo; VT output for ANSI rendering.
	procSetConsoleMode.Call(in, uintptr((c.oldIn&^(enableLineInput|enableEchoInput|enableProcessedInput))|enableVTInput))
	procSetConsoleMode.Call(out, uintptr(c.oldOut|enableVTProcessing))
	return c, nil
}

func (c *console) close() {
	procSetConsoleMode.Call(c.in, uintptr(c.oldIn))
	procSetConsoleMode.Call(c.out, uintptr(c.oldOut))
	fmt.Print("\x1b[?25h") // show cursor
}

type keyEvent struct {
	vk   uint16
	char rune
}

type inputRecord struct {
	eventType uint16
	_         uint16
	keyDown   int32
	repeat    uint16
	vk        uint16
	scan      uint16
	char      uint16
	control   uint32
	_         [8]byte
}

// readKey blocks for one key-down event.
func (c *console) readKey() (keyEvent, bool) {
	for {
		var rec inputRecord
		var read uint32
		r, _, _ := procReadConsoleIn.Call(c.in, uintptr(unsafe.Pointer(&rec)), 1, uintptr(unsafe.Pointer(&read)))
		if r == 0 || read == 0 {
			return keyEvent{}, false
		}
		if rec.eventType == 1 && rec.keyDown != 0 { // KEY_EVENT, key down
			return keyEvent{vk: rec.vk, char: rune(rec.char)}, true
		}
	}
}

const (
	colReset  = "\x1b[0m"
	colAccent = "\x1b[38;5;209m" // coral
	colOK     = "\x1b[38;5;42m"
	colFail   = "\x1b[38;5;203m"
	colDim    = "\x1b[38;5;245m"
	colSel    = "\x1b[48;5;209m\x1b[38;5;16m"
)

type menuItem struct {
	label string
	run   func(progress func(stepEvent)) (string, error)
	plain func() int // non-AutoFix actions run through CLI paths
}

func tuiMenuItems() []menuItem {
	return []menuItem{
		{label: "AutoFix + Launch Muse (one click)", run: runAutoFix},
		{label: "Doctor (check package, WebView2, proxy, endpoints)", plain: func() int { return runCLI("doctor", nil) }},
		{label: "Verify Proxy (exit IP + live connection audit)", plain: func() int { return runCLI("proxy", []string{"verify"}) }},
		{label: "Launch Muse with Smart Proxy", plain: func() int { return runCLI("launch", []string{"--verify"}) }},
		{label: "Patch (Decide + Geo + NoVm fixes)", plain: func() int { return runCLI("patch", nil) }},
		{label: "Clean Cache (safe, preserves login)", plain: func() int { return runCLI("clean", nil) }},
		{label: "Clean Session & Geo-Block State (with backup)", plain: func() int { return runCLI("clean", []string{"--session"}) }},
		{label: "Restore Clean Backup (newest)", plain: func() int { return runCLI("clean", []string{"restore"}) }},
		{label: "Create Desktop Shortcut", plain: func() int { return runCLI("create-launcher", nil) }},
		{label: "WER Fence Toggle (crash-dump egress)", plain: func() int {
			if proxyWERActive() {
				return runCLI("proxy", []string{"wer", "off"})
			}
			return runCLI("proxy", []string{"wer", "on"})
		}},
		{label: "Rollback (firewall off + restore everything)", plain: func() int { return runCLI("rollback", nil) }},
		{label: "Exit"},
	}
}

func proxyWERActive() bool {
	return proxy.WERFenceActive()
}

func readStdinByte(buf []byte) (int, error) {
	return os.Stdin.Read(buf)
}

func runTUI() int {
	c, err := openConsole()
	if err != nil {
		return runCLI("help", nil)
	}
	defer c.close()
	items := tuiMenuItems()
	sel := 0
	fmt.Print("\x1b[?25l") // hide cursor
	for {
		renderMenu(sel, items)
		key, ok := c.readKey()
		if !ok {
			return 0
		}
		switch {
		case key.vk == vkEscape || key.char == 'q' || key.char == 'Q':
			fmt.Print("\x1b[2J\x1b[H")
			return 0
		case key.vk == vkUp || key.char == 'k':
			if sel > 0 {
				sel--
			}
		case key.vk == vkDown || key.char == 'j':
			if sel < len(items)-1 {
				sel++
			}
		case key.vk == vkReturn || key.char == '\r':
			item := items[sel]
			if item.run == nil && item.plain == nil {
				fmt.Print("\x1b[2J\x1b[H")
				return 0
			}
			if item.run != nil {
				runAutoFixScreen(c, item)
			} else {
				runPlainScreen(c, item)
			}
		}
	}
}

func renderMenu(sel int, items []menuItem) {
	proxyStr, forceStr, claudeStr := statusLine()
	var b strings.Builder
	b.WriteString("\x1b[2J\x1b[H")
	b.WriteString(colAccent + "  Muse Cleaner v" + Version + colReset + "\r\n")
	b.WriteString(colDim + "  ────────────────────────────────────────────────" + colReset + "\r\n")
	b.WriteString(fmt.Sprintf("  Proxy: %s\r\n", proxyStr))
	forceCol := colFail
	if forceStr == "ON" {
		forceCol = colOK
	}
	b.WriteString(fmt.Sprintf("  Firewall force: %s%s%s   Muse: %s\r\n\r\n", forceCol, forceStr, colReset, claudeStr))
	for i, item := range items {
		if i == sel {
			b.WriteString("  " + colSel + " ❯ " + item.label + " " + colReset + "\r\n")
		} else {
			b.WriteString("    " + item.label + "\r\n")
		}
	}
	b.WriteString("\r\n" + colDim + "  ↑/↓ navigate · Enter select · Esc/q exit" + colReset)
	fmt.Print(b.String())
}

// runAutoFixScreen runs AutoFix on a goroutine and renders the live checklist.
func runAutoFixScreen(c *console, item menuItem) {
	events := make(chan stepEvent, 128)
	done := make(chan struct {
		verdict string
		err     error
	}, 1)
	go func() {
		verdict, err := item.run(func(ev stepEvent) { events <- ev })
		done <- struct {
			verdict string
			err     error
		}{verdict, err}
	}()
	states := make([]string, len(autoFixSteps))
	details := make([]string, len(autoFixSteps))
	render := func(verdict string) {
		var b strings.Builder
		b.WriteString("\x1b[2J\x1b[H")
		b.WriteString(colAccent + "  AutoFix + Launch Muse" + colReset + "\r\n")
		b.WriteString(colDim + "  ────────────────────────────────────────────────" + colReset + "\r\n\r\n")
		for i, label := range autoFixSteps {
			mark := colDim + "○" + colReset
			switch states[i] {
			case "run":
				mark = colAccent + "◐" + colReset
			case "ok":
				mark = colOK + "●" + colReset
			case "fail":
				mark = colFail + "✖" + colReset
			}
			b.WriteString(fmt.Sprintf("  %s [%d/%d] %s\r\n", mark, i+1, len(autoFixSteps), label))
			if details[i] != "" {
				b.WriteString(colDim + "      " + truncateLine(details[i], 100) + colReset + "\r\n")
			}
		}
		if verdict != "" {
			b.WriteString("\r\n")
			if strings.HasPrefix(verdict, "ALL GOOD") {
				b.WriteString("  " + colOK + verdict + colReset + "\r\n")
			} else {
				b.WriteString("  " + colFail + verdict + colReset + "\r\n")
			}
			b.WriteString("\r\n" + colDim + "  Press any key to return to the menu" + colReset)
		}
		fmt.Print(b.String())
	}
	render("")
	for {
		select {
		case ev := <-events:
			if ev.Index >= 1 && ev.Index <= len(autoFixSteps) {
				if ev.State == "run" {
					states[ev.Index-1] = "run"
				} else if ev.State == "ok" {
					states[ev.Index-1] = "ok"
					details[ev.Index-1] = ev.Detail
				} else if ev.State == "fail" {
					states[ev.Index-1] = "fail"
					details[ev.Index-1] = ev.Detail
				} else if ev.State == "info" && states[ev.Index-1] != "fail" {
					if states[ev.Index-1] != "ok" {
						states[ev.Index-1] = "ok"
					}
					details[ev.Index-1] = ev.Detail
				}
			}
			render("")
		case res := <-done:
			// Drain remaining events.
		drain:
			for {
				select {
				case ev := <-events:
					if ev.Index >= 1 && ev.Index <= len(autoFixSteps) {
						if ev.State == "ok" || ev.State == "info" {
							if states[ev.Index-1] != "fail" {
								states[ev.Index-1] = "ok"
							}
							details[ev.Index-1] = ev.Detail
						} else if ev.State == "fail" {
							states[ev.Index-1] = "fail"
							details[ev.Index-1] = ev.Detail
						}
					}
				default:
					break drain
				}
			}
			verdict := res.verdict
			if res.err != nil && verdict == "" {
				verdict = "AutoFix stopped: " + res.err.Error()
			}
			render(verdict)
			c.readKey()
			return
		}
	}
}

// runPlainScreen runs a CLI-backed action with normal output, then waits.
func runPlainScreen(c *console, item menuItem) {
	// Restore cooked mode for plain output.
	procSetConsoleMode.Call(c.in, uintptr(c.oldIn))
	procSetConsoleMode.Call(c.out, uintptr(c.oldOut|enableVTProcessing))
	fmt.Print("\x1b[2J\x1b[H\x1b[?25h")
	fmt.Println("==", item.label, "==")
	fmt.Println()
	_ = item.plain()
	fmt.Println()
	fmt.Println("Press Enter to return to the menu...")
	buf := make([]byte, 1)
	for {
		n, _ := readStdinByte(buf)
		if n == 0 || buf[0] == '\n' || buf[0] == '\r' {
			break
		}
	}
	procSetConsoleMode.Call(c.in, uintptr((c.oldIn&^(enableLineInput|enableEchoInput|enableProcessedInput))|enableVTInput))
	fmt.Print("\x1b[?25l")
}

func truncateLine(s string, max int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > max {
		return s[:max-1] + "…"
	}
	return s
}
