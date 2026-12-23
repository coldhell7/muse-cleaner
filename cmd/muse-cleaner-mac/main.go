//go:build !windows

// Command muse-cleaner-mac is Muse Cleaner for macOS: a CLI plus a small
// web interface served on 127.0.0.1 only.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"github.com/dalroot/muse-cleaner/pkg/macos"
)

// Version is set at build time.
var Version = "0.7.0-mac.dev"

const usage = `muse-cleaner %s for macOS

  muse-cleaner                      open the web interface
  muse-cleaner autofix [--no-guard] repair, fence, launch, verify, keep guarding
  muse-cleaner doctor               read-only diagnostics
  muse-cleaner verify               audit the running Muse
  muse-cleaner rollback             close Muse and restore proxy settings
  muse-cleaner clean [--session] [--dry-run]
  muse-cleaner clean restore        put the newest clean backup back
  muse-cleaner report               redacted support report (also copied)
  muse-cleaner create-launcher      shortcut on the Desktop
  muse-cleaner app <path|auto>      set where Muse.app is
  muse-cleaner version
`

func main() {
	cmd, args := "gui", []string(nil)
	if len(os.Args) > 1 {
		cmd, args = os.Args[1], os.Args[2:]
	}
	if err := runCommand(cmd, args); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func runCommand(cmd string, args []string) error {
	switch cmd {
	case "gui":
		return openGUI()
	case "serve": // the background half of gui
		return serve(slices.Contains(args, "--no-browser"))
	case macos.FenceProbeCommand:
		if len(args) != 1 {
			return fmt.Errorf("missing proxy address")
		}
		if err := macos.FenceProbe(args[0]); err != nil {
			return err
		}
		fmt.Println("fence-ok")
	case "autofix":
		verdict, sess, err := macos.AutoFix(func(ev macos.Event) {
			if ev.State == "run" {
				fmt.Printf("\n[%d/%d] %s\n", ev.Index, len(macos.Steps), macos.Steps[ev.Index-1])
				return
			}
			fmt.Printf("  [%s] %s\n", ev.State, ev.Detail)
		})
		fmt.Println("\n" + verdict)
		if err != nil || slices.Contains(args, "--no-guard") {
			return err
		}
		fmt.Println("Guarding connections; press Ctrl+C to stop guarding (Muse keeps running).")
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if msg := macos.Guard(ctx, *sess); msg != "" {
			fmt.Println(msg)
		}
	case "doctor":
		fmt.Print(macos.Doctor())
	case "verify":
		a, sess, err := macos.Verify()
		if err != nil {
			return err
		}
		fmt.Print(a.Format(sess.TUN))
		if !sess.TUN && len(a.Bypass) > 0 {
			return fmt.Errorf("%d direct connection(s)", len(a.Bypass))
		}
	case "rollback":
		msg, err := macos.Rollback()
		if err != nil {
			return err
		}
		fmt.Println(msg)
	case "clean":
		msg, err := clean(slices.Contains(args, "restore"), slices.Contains(args, "--session"), slices.Contains(args, "--dry-run"))
		if err != nil {
			return err
		}
		fmt.Print(msg)
	case "report":
		text := macos.SupportReport(Version)
		fmt.Print(text)
		copyCmd := exec.Command("/usr/bin/pbcopy")
		copyCmd.Stdin = strings.NewReader(text)
		return copyCmd.Run()
	case "create-launcher":
		link, err := shortcut()
		if err != nil {
			return err
		}
		fmt.Println("Created", link)
	case "app":
		if len(args) != 1 {
			return fmt.Errorf("usage: muse-cleaner app <path|auto>")
		}
		if args[0] == "auto" {
			args[0] = ""
		}
		return macos.SetAppPath(args[0])
	case "version", "--version", "-v":
		fmt.Println("muse-cleaner", Version)
	case "help", "--help", "-h":
		fmt.Printf(usage, Version)
	default:
		return fmt.Errorf("unknown command %q (try: muse-cleaner help)", cmd)
	}
	return nil
}

func shortcut() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return macos.CreateDesktopShortcut(exe)
}

func clean(restore, session, dryRun bool) (string, error) {
	app, err := macos.FindApp()
	if err != nil {
		return "", err
	}
	if restore {
		paths, err := macos.RestoreClean(app)
		return list("Restored", paths), err
	}
	res, err := macos.Clean(app, session, dryRun)
	if err != nil {
		return "", err
	}
	switch {
	case len(res.Paths) == 0:
		return "Nothing to clean.\n", nil
	case dryRun:
		return list("Would clean", res.Paths), nil
	}
	return list("Cleaned", res.Paths) + "Backup: " + res.BackupDir + "\n", nil
}

func list(title string, paths []string) string {
	out := fmt.Sprintf("%s %d item(s):\n", title, len(paths))
	for _, p := range paths {
		out += "  " + p + "\n"
	}
	return out
}
