package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dalroot/muse-cleaner/pkg/cleaner"
	"github.com/dalroot/muse-cleaner/pkg/doctor"
	"github.com/dalroot/muse-cleaner/pkg/envsync"
	"github.com/dalroot/muse-cleaner/pkg/patcher"
	"github.com/dalroot/muse-cleaner/pkg/proxy"
)

const Version = "0.6.4"

func main() {
	if len(os.Args) > 1 {
		if strings.EqualFold(os.Args[1], "gui") {
			os.Exit(runGUI())
		}
		// GUI-subsystem builds have no console of their own; attach to the
		// parent terminal so CLI/TUI output is visible when launched from one.
		attachParentConsole()
		if strings.EqualFold(os.Args[1], "tui") {
			os.Exit(runTUI())
		}
		os.Exit(runCLI(os.Args[1], os.Args[2:]))
	}
	// No arguments: TUI when a console is attached, GUI when double-clicked
	// from Explorer (no console).
	if hasConsole() {
		os.Exit(runTUI())
	}
	os.Exit(runGUI())
}

func runCLI(cmd string, args []string) int {
	switch strings.ToLower(cmd) {
	case "version", "-v", "--version":
		fmt.Printf("muse-cleaner v%s\n", Version)
		return 0
	case "doctor":
		fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
		probe := fs.Bool("probe", true, "probe Meta/Muse endpoints")
		allowDirect := fs.Bool("allow-direct", false, "probe endpoints directly from the real IP when no local proxy is found (leaks the real IP to Meta)")
		if err := fs.Parse(args); err != nil {
			return 2
		}
		if *allowDirect {
			fmt.Println("WARNING: --allow-direct is set; if no local proxy is found, endpoint probes will leave directly from your real IP.")
		}
		rep := doctor.Run(*probe, *allowDirect)
		fmt.Print(doctor.FormatReport(rep))
		return 0
	case "watch":
		return runWatchCommand(args)
	case "report", "troubleshoot":
		return runReportCommand(args)
	case "autofix":
		verdict, err := runAutoFix(cliProgress)
		fmt.Println("\n=== AutoFix verdict ===")
		fmt.Println(verdict)
		if err != nil {
			fmt.Println("AutoFix stopped:", err)
			return 1
		}
		return 0
	case "clean":
		if len(args) > 0 && strings.EqualFold(args[0], "restore") {
			return runCleanRestore(args[1:])
		}
		fs := flag.NewFlagSet("clean", flag.ContinueOnError)
		session := fs.Bool("session", false, "also reset cookies, DIPS, and Muse auth/geo-block session files")
		deep := fs.Bool("deep", false, "full factory/account reset")
		dryRun := fs.Bool("dry-run", false, "preview files to clean without deleting")
		noBackup := fs.Bool("no-backup", false, "skip backup before session/deep clean")
		if err := fs.Parse(args); err != nil {
			return 2
		}
		mode := cleaner.ModeCache
		if *deep {
			mode = cleaner.ModeDeep
		} else if *session {
			mode = cleaner.ModeSession
		}
		res, err := cleaner.SurgicalClean(cleaner.CleanOptions{Mode: mode, Backup: !*noBackup, DryRun: *dryRun})
		if err != nil {
			fmt.Fprintf(os.Stderr, "clean error: %v\n", err)
			return 1
		}
		fmt.Printf("DataDir: %s\n", res.DataDir)
		if res.BackupDir != "" {
			fmt.Printf("BackupDir: %s (restore with: muse-cleaner clean restore %q)\n", res.BackupDir, res.BackupDir)
		}
		fmt.Printf("Targets matched (%d):\n", len(res.RemovedPaths))
		for _, p := range res.RemovedPaths {
			fmt.Printf("  - %s\n", p)
		}
		if len(res.SkippedPaths) > 0 {
			fmt.Printf("Skipped (%d) — clean INCOMPLETE:\n", len(res.SkippedPaths))
			for _, p := range res.SkippedPaths {
				fmt.Printf("  ! %s\n", p)
			}
			return 1
		}
		return 0
	case "launch":
		fs := flag.NewFlagSet("launch", flag.ContinueOnError)
		proxyFlag := fs.String("proxy", "", "explicit proxy URL (e.g. socks5://127.0.0.1:10808)")
		syncEnv := fs.Bool("sync-env", true, "auto-sync Windows timezone & locale with VPN exit country before launch")
		force := fs.Bool("force", false, "install firewall rules so Muse can only reach the local proxy (admin, no TUN needed)")
		verify := fs.Bool("verify", false, "after launch, audit Muse connections and report any proxy bypass")
		dryRun := fs.Bool("dry-run", false, "print launch command & env without starting Muse")
		if err := fs.Parse(args); err != nil {
			return 2
		}
		proxyURL := strings.TrimSpace(*proxyFlag)
		if proxyURL == "" {
			detected := proxy.DetectLocalProxies(250 * time.Millisecond)
			if len(detected) > 0 {
				proxyURL = detected[0].URL()
				fmt.Printf("Auto-selected local proxy: %s (%s)\n", proxyURL, detected[0].Label)
			} else {
				fmt.Println("No local proxy detected.")
			}
		}
		if !*dryRun {
			if err := exitGuard(proxyURL); err != nil {
				fmt.Fprintf(os.Stderr, "launch refused: %v\n", err)
				return 1
			}
			fmt.Println("[OK] Exit guard: proxied exit verified in a launched market.")
		}
		if *syncEnv && proxyURL != "" {
			if code := runEnvSync(proxyURL, *dryRun); code != 0 {
				fmt.Println("Warning: env sync failed; continuing launch.")
			}
		}
		if *force && !*dryRun {
			rules, err := proxy.ForceProxyOn("")
			if err != nil {
				fmt.Fprintf(os.Stderr, "proxy force error: %v\n", err)
				return 1
			}
			for _, r := range rules {
				fmt.Printf("[OK] Firewall rule: %s\n", r)
			}
		}
		res, err := proxy.LaunchMuse(proxy.LaunchOptions{ProxyURL: proxyURL, DryRun: *dryRun})
		if err != nil {
			fmt.Fprintf(os.Stderr, "launch error: %v\n", err)
			return 1
		}
		fmt.Printf("Executable: %s\n", res.Executable)
		for _, e := range res.Env {
			fmt.Printf("Env: %s\n", e)
		}
		fmt.Printf("Launched: %v\n", res.Launched)
		if *verify && res.Launched {
			port := proxyPortFromURL(proxyURL)
			rep := pollAudit(port, 20*time.Second)
			if rep == nil {
				fmt.Fprintln(os.Stderr, "verify error: audit failed")
				return 1
			}
			fmt.Print(proxy.FormatVerifyReport(rep))
			if len(rep.Bypass) > 0 {
				fmt.Fprintln(os.Stderr, "BYPASS detected; closing Muse immediately.")
				closeMuseAndVerify()
				return 1
			}
		}
		return 0
	case "proxy":
		return runProxyCommand(args)
	case "env":
		return runEnvCommand(args)
	case "create-launcher":
		shortcut, err := proxy.CreateDesktopShortcut("")
		if err != nil {
			fmt.Fprintf(os.Stderr, "create-launcher error: %v\n", err)
			return 1
		}
		fmt.Printf("[OK] Created Desktop shortcut: %s\n", shortcut)
		return 0
	case "patch":
		fs := flag.NewFlagSet("patch", flag.ContinueOnError)
		dir := fs.String("dir", `c:\anti\muse-cleaner\work\unpacked`, "unpacked Muse directory")
		dryRun := fs.Bool("dry-run", false, "preview IL patches without modifying files")
		force := fs.Bool("force", false, "patch even when package version differs from evidence")
		if err := fs.Parse(args); err != nil {
			return 2
		}
		if !*dryRun && doctor.IsMuseRunning() {
			fmt.Println("Muse is running; closing Muse processes before patching...")
			cleaner.CloseMuseForClean()
			for i := 0; i < 20 && doctor.IsMuseRunning(); i++ {
				time.Sleep(250 * time.Millisecond)
			}
			time.Sleep(500 * time.Millisecond)
		}
		rep, err := patcher.PatchUnpackedDirWithOptions(*dir, patcher.PatchOptions{DryRun: *dryRun, Force: *force})
		if err != nil {
			fmt.Fprintf(os.Stderr, "patch error: %v\n", err)
			return 1
		}
		fmt.Printf("TargetDir: %s\n", rep.TargetDir)
		fmt.Printf("Methods patched: %d (dryRun=%v)\n", rep.MethodsCount, rep.DryRun)
		for _, f := range rep.FilesPatched {
			fmt.Printf("  [OK] %s\n", f)
		}
		return 0
	case "restore":
		fs := flag.NewFlagSet("restore", flag.ContinueOnError)
		dir := fs.String("dir", `c:\anti\muse-cleaner\work\unpacked`, "unpacked Muse directory")
		force := fs.Bool("force", false, "restore even when backup version differs")
		if err := fs.Parse(args); err != nil {
			return 2
		}
		if doctor.IsMuseRunning() {
			fmt.Println("Muse is running; closing Muse processes before restoring...")
			cleaner.CloseMuseForClean()
		}
		restored, err := patcher.RestoreUnpackedDirForce(*dir, *force)
		if err != nil {
			fmt.Fprintf(os.Stderr, "restore error: %v\n", err)
			return 1
		}
		fmt.Printf("Restored %d file(s) from .musebak\n", len(restored))
		for _, f := range restored {
			fmt.Printf("  [OK] %s\n", f)
		}
		return 0
	case "rollback":
		return runRollback()
	case "help", "-h", "--help":
		printUsage()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		printUsage()
		return 2
	}
}

func runCleanRestore(args []string) int {
	backupDir := ""
	if len(args) > 0 {
		backupDir = args[0]
	} else {
		backups := cleaner.ListCleanBackups()
		if len(backups) == 0 {
			fmt.Fprintln(os.Stderr, "clean restore: no cleaner backups found")
			return 1
		}
		backupDir = backups[0]
		fmt.Printf("Restoring newest backup: %s\n", backupDir)
	}
	restored, err := cleaner.RestoreCleanBackup(backupDir, "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "clean restore error: %v\n", err)
		return 1
	}
	fmt.Printf("Restored %d path(s):\n", len(restored))
	for _, p := range restored {
		fmt.Printf("  [OK] %s\n", p)
	}
	return 0
}

// runRollback is the unified rollback: firewall off (Muse + WER), system
// proxy restore, user env restore, timezone/locale/GeoID restore, and a
// patch restore attempt. Each part reports independently.
type rollbackPart struct {
	Name string
	Err  error
	Note string
}

func rollbackParts() []rollbackPart {
	var parts []rollbackPart
	if removed, err := proxy.ForceProxyOff(); err != nil {
		parts = append(parts, rollbackPart{"Firewall off", err, ""})
	} else {
		parts = append(parts, rollbackPart{"Firewall off", nil, fmt.Sprintf("%d rules removed", len(removed))})
	}
	if proxy.WERFenceActive() {
		if _, err := proxy.WERFenceOff(); err != nil {
			parts = append(parts, rollbackPart{"WER fence off", err, ""})
		} else {
			parts = append(parts, rollbackPart{"WER fence off", nil, "removed"})
		}
	}
	if err := proxy.RestoreWindowsSystemProxy(); err != nil {
		parts = append(parts, rollbackPart{"System proxy restore", err, ""})
	} else {
		parts = append(parts, rollbackPart{"System proxy restore", nil, "restored"})
	}
	if err := proxy.RestoreUserProxyEnv(); err != nil {
		parts = append(parts, rollbackPart{"User proxy environment restore", err, ""})
	} else {
		parts = append(parts, rollbackPart{"User proxy environment restore", nil, "restored"})
	}
	if err := envsync.RestoreEnvSettings(); err != nil {
		parts = append(parts, rollbackPart{"Timezone/locale/GeoID restore", err, ""})
	} else {
		parts = append(parts, rollbackPart{"Timezone/locale/GeoID restore", nil, "restored"})
	}
	if loc, err := proxy.FindMuseInstallLocation(); err == nil {
		if restored, err := patcher.RestoreUnpackedDir(loc); err != nil {
			parts = append(parts, rollbackPart{"Patch restore", err, ""})
		} else if len(restored) > 0 {
			parts = append(parts, rollbackPart{"Patch restore", nil, fmt.Sprintf("%d files restored", len(restored))})
		} else {
			parts = append(parts, rollbackPart{"Patch restore", nil, "no patch backup"})
		}
	}
	return parts
}

func runRollback() int {
	code := 0
	for _, p := range rollbackParts() {
		if p.Err != nil {
			fmt.Fprintf(os.Stderr, "[FAIL] %s: %v\n", p.Name, p.Err)
			code = 1
		} else {
			fmt.Printf("[OK] %s: %s\n", p.Name, p.Note)
		}
	}
	return code
}

func proxyPortFromURL(proxyURL string) int {
	s := strings.TrimSpace(proxyURL)
	for _, prefix := range []string{"socks5h://", "socks5://", "https://", "http://"} {
		s = strings.TrimPrefix(s, prefix)
	}
	if idx := strings.LastIndex(s, ":"); idx >= 0 {
		port := 0
		for _, ch := range s[idx+1:] {
			if ch < '0' || ch > '9' {
				break
			}
			port = port*10 + int(ch-'0')
		}
		if port > 0 {
			return port
		}
	}
	return 10808
}

// pollAudit audits repeatedly until proxied connections appear or the
// deadline passes; returns the last audit.
func pollAudit(port int, timeout time.Duration) *proxy.VerifyReport {
	deadline := time.Now().Add(timeout)
	var last *proxy.VerifyReport
	for {
		rep, err := proxy.VerifyConnections(port)
		if err == nil {
			last = rep
			if len(rep.Proxied) > 0 || len(rep.Bypass) > 0 {
				// One more snapshot after a short settle to catch stragglers.
				time.Sleep(800 * time.Millisecond)
				if rep2, err2 := proxy.VerifyConnections(port); err2 == nil {
					return rep2
				}
				return rep
			}
		}
		if time.Now().After(deadline) {
			return last
		}
		time.Sleep(400 * time.Millisecond)
	}
}

func runProxyCommand(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: muse-cleaner proxy [verify | force on|off|status | wer on|off|status | restore | env on|off]")
		return 2
	}
	switch strings.ToLower(args[0]) {
	case "verify":
		fs := flag.NewFlagSet("proxy verify", flag.ContinueOnError)
		proxyFlag := fs.String("proxy", "", "explicit proxy URL (e.g. socks5://127.0.0.1:10808)")
		allowDirect := fs.Bool("allow-direct", false, "also check the direct exit from the real IP (leaks the real IP to the geo lookup)")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		proxyURL := strings.TrimSpace(*proxyFlag)
		if proxyURL == "" {
			if detected := proxy.DetectLocalProxies(250 * time.Millisecond); len(detected) > 0 {
				proxyURL = detected[0].URL()
				fmt.Printf("Auto-selected local proxy: %s (%s)\n", proxyURL, detected[0].Label)
			}
		}
		if *allowDirect {
			fmt.Println("WARNING: --allow-direct is set; the direct exit check will leave from your real IP.")
			if geo, err := envsync.DetectExitGeoDirect(); err == nil {
				fmt.Printf("Direct exit (no proxy): %s (%s / %s)\n", geo.IP, geo.Country, geo.CountryCode)
			} else {
				fmt.Printf("Direct exit check failed: %v\n", err)
			}
		} else {
			fmt.Println("Direct exit check skipped (pass --allow-direct to check the real-IP exit).")
		}
		if proxyURL != "" {
			if geo, err := envsync.DetectExitGeo(proxyURL); err == nil {
				fmt.Printf("Proxied exit (%s): %s (%s / %s)\n", proxyURL, geo.IP, geo.Country, geo.CountryCode)
			} else {
				fmt.Printf("Proxied exit check failed: %v\n", err)
			}
		}
		rep, err := proxy.VerifyConnections(proxyPortFromURL(proxyURL))
		if err != nil {
			fmt.Fprintf(os.Stderr, "verify error: %v\n", err)
			return 1
		}
		fmt.Print(proxy.FormatVerifyReport(rep))
		if len(rep.Bypass) > 0 {
			return 1
		}
		return 0
	case "force":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: muse-cleaner proxy force [on|off|status]")
			return 2
		}
		switch strings.ToLower(args[1]) {
		case "on":
			rules, err := proxy.ForceProxyOn("")
			if err != nil {
				// The elevated child has no visible console; its real error
				// must land in the shared run log so the parent (and the
				// user) can see why the fence failed instead of a bare
				// "exited with code 1".
				logRunLine("elevated proxy force on: FAIL: %v", err)
				fmt.Fprintf(os.Stderr, "proxy force error: %v\n", err)
				return 1
			}
			logRunLine("elevated proxy force on: OK: %d rules active and verified", len(rules))
			for _, r := range rules {
				fmt.Printf("[OK] Firewall rule: %s\n", r)
			}
			fmt.Println("Muse can now only reach loopback; every external request must use the local proxy. Remove with: muse-cleaner proxy force off")
			return 0
		case "off":
			removed, err := proxy.ForceProxyOff()
			if err != nil {
				logRunLine("elevated proxy force off: FAIL: %v", err)
				fmt.Fprintf(os.Stderr, "proxy force off error: %v\n", err)
				return 1
			}
			logRunLine("elevated proxy force off: OK: %d rules removed", len(removed))
			fmt.Printf("Removed %d force-proxy rule(s).\n", len(removed))
			return 0
		case "status":
			fmt.Print(proxy.ForceProxyStatus())
			return 0
		}
		fmt.Fprintln(os.Stderr, "Usage: muse-cleaner proxy force [on|off|status]")
		return 2
	case "wer":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: muse-cleaner proxy wer [on|off|status]")
			return 2
		}
		switch strings.ToLower(args[1]) {
		case "on":
			rules, err := proxy.WERFenceOn()
			if err != nil {
				fmt.Fprintf(os.Stderr, "wer fence error: %v\n", err)
				return 1
			}
			for _, r := range rules {
				fmt.Printf("[OK] WER rule: %s\n", r)
			}
			fmt.Println("Windows Error Reporting can no longer upload crash dumps directly (all apps).")
			return 0
		case "off":
			removed, err := proxy.WERFenceOff()
			if err != nil {
				fmt.Fprintf(os.Stderr, "wer fence off error: %v\n", err)
				return 1
			}
			fmt.Printf("Removed %d WER rule(s).\n", len(removed))
			return 0
		case "status":
			if proxy.WERFenceActive() {
				fmt.Println("WER fence: ON")
			} else {
				fmt.Println("WER fence: OFF")
			}
			return 0
		}
		fmt.Fprintln(os.Stderr, "Usage: muse-cleaner proxy wer [on|off|status]")
		return 2
	case "restore":
		if err := proxy.RestoreWindowsSystemProxy(); err != nil {
			fmt.Fprintf(os.Stderr, "proxy restore error: %v\n", err)
			return 1
		}
		_ = proxy.RestoreUserProxyEnv()
		fmt.Println("[OK] Windows system proxy and user proxy environment restored to their pre-cleaner state.")
		return 0
	case "env":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: muse-cleaner proxy env [on|off]")
			return 2
		}
		switch strings.ToLower(args[1]) {
		case "on":
			proxyURL := ""
			if detected := proxy.DetectLocalProxies(250 * time.Millisecond); len(detected) > 0 {
				proxyURL = detected[0].URL()
			}
			if proxyURL == "" {
				fmt.Fprintln(os.Stderr, "proxy env error: no local proxy detected")
				return 1
			}
			if err := proxy.SetUserProxyEnv(proxyURL); err != nil {
				fmt.Fprintf(os.Stderr, "proxy env error: %v\n", err)
				return 1
			}
			fmt.Printf("[OK] User proxy environment set to %s (restart Muse to apply).\n", proxyURL)
			return 0
		case "off":
			if err := proxy.RestoreUserProxyEnv(); err != nil {
				fmt.Fprintf(os.Stderr, "proxy env error: %v\n", err)
				return 1
			}
			fmt.Println("[OK] User proxy environment restored.")
			return 0
		}
		fmt.Fprintln(os.Stderr, "Usage: muse-cleaner proxy env [on|off]")
		return 2
	}
	fmt.Fprintln(os.Stderr, "Usage: muse-cleaner proxy [verify | force on|off|status | wer on|off|status | restore | env on|off]")
	return 2
}

func runEnvCommand(args []string) int {
	if len(args) == 0 || strings.ToLower(args[0]) == "sync" {
		fs := flag.NewFlagSet("env sync", flag.ContinueOnError)
		proxyFlag := fs.String("proxy", "", "explicit proxy URL")
		dryRun := fs.Bool("dry-run", false, "preview detected VPN timezone & locale without applying")
		subArgs := args
		if len(args) > 0 && strings.ToLower(args[0]) == "sync" {
			subArgs = args[1:]
		}
		if err := fs.Parse(subArgs); err != nil {
			return 2
		}
		proxyURL := strings.TrimSpace(*proxyFlag)
		if proxyURL == "" {
			if detected := proxy.DetectLocalProxies(250 * time.Millisecond); len(detected) > 0 {
				proxyURL = detected[0].URL()
			}
		}
		return runEnvSync(proxyURL, *dryRun)
	}
	switch strings.ToLower(args[0]) {
	case "settz": // hidden: elevated timezone helper
		if len(args) < 2 {
			return 2
		}
		tz := strings.Join(args[1:], " ")
		if err := envsync.SetWindowsTimezone(tz); err != nil {
			fmt.Fprintf(os.Stderr, "settz error: %v\n", err)
			return 1
		}
		return 0
	case "restore":
		if len(args) >= 2 {
			tz := strings.Join(args[1:], " ")
			if err := envsync.SetWindowsTimezone(tz); err != nil {
				fmt.Fprintf(os.Stderr, "restore timezone error: %v\n", err)
				return 1
			}
			fmt.Printf("Restored Windows timezone to: %s\n", tz)
			return 0
		}
		if err := envsync.RestoreEnvSettings(); err != nil {
			fmt.Fprintf(os.Stderr, "env restore error: %v\n", err)
			return 1
		}
		fmt.Println("[OK] Timezone/locale/GeoID restored from backup.")
		return 0
	}
	fmt.Fprintln(os.Stderr, "Usage: muse-cleaner env [sync --dry-run | restore [WindowsTimezone]]")
	return 2
}

func runEnvSync(proxyURL string, dryRun bool) int {
	prevTZ, _ := envsync.CurrentWindowsTimezone()
	geo, err := envsync.DetectExitGeo(proxyURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "env sync error: %v\n", err)
		return 1
	}
	fmt.Printf("Exit IP: %s (%s / %s)\n", geo.IP, geo.Country, geo.CountryCode)
	fmt.Printf("Current Windows TZ: %s\n", prevTZ)
	fmt.Printf("Target Windows TZ : %s (from %s)\n", geo.WindowsTimezone, geo.IANATimezone)
	fmt.Printf("Target Locale     : %s\n", geo.Locale)
	if geo.GeoID > 0 {
		fmt.Printf("Target GeoID      : %d\n", geo.GeoID)
	}
	if dryRun {
		fmt.Println("[DryRun] No timezone/locale changes applied.")
		return 0
	}
	if err := envsync.ApplyEnvSettings(geo); err != nil {
		fmt.Fprintf(os.Stderr, "env apply error (rolled back): %v\n", err)
		return 1
	}
	fmt.Printf("[OK] Timezone/locale/GeoID synced atomically (restore with: muse-cleaner env restore)\n")
	return 0
}

func printUsage() {
	fmt.Printf("muse-cleaner v%s — Diagnostic, Proxy Launcher & Surgical Cleaner for Muse from Meta\n\n", Version)
	fmt.Println("Usage:")
	fmt.Println("  muse-cleaner                      (TUI in console, GUI when double-clicked)")
	fmt.Println("  muse-cleaner gui                  (force GUI)")
	fmt.Println("  muse-cleaner autofix              (one-click atomic repair + launch + verify)")
	fmt.Println("  muse-cleaner doctor [--probe=true|false] [--allow-direct]")
	fmt.Println("  muse-cleaner env sync [--dry-run] [--proxy socks5://127.0.0.1:10808]")
	fmt.Println("  muse-cleaner env restore [WindowsTimezone]")
	fmt.Println("  muse-cleaner launch [--proxy socks5://127.0.0.1:10808] [--sync-env=true] [--force] [--verify] [--dry-run]")
	fmt.Println("  muse-cleaner proxy verify [--proxy socks5://127.0.0.1:10808] [--allow-direct]")
	fmt.Println("  muse-cleaner proxy force [on|off|status]   (admin; fences Muse to the local proxy, no TUN needed)")
	fmt.Println("  muse-cleaner proxy wer [on|off|status]     (admin; fence Windows Error Reporting)")
	fmt.Println("  muse-cleaner proxy restore                 (restore pre-cleaner Windows system proxy)")
	fmt.Println("  muse-cleaner create-launcher")
	fmt.Println("  muse-cleaner patch  [--dir c:\\anti\\muse-cleaner\\work\\unpacked] [--dry-run] [--force]")
	fmt.Println("  muse-cleaner restore [--dir c:\\anti\\muse-cleaner\\work\\unpacked] [--force]")
	fmt.Println("  muse-cleaner clean  [--session | --deep] [--dry-run] [--no-backup]")
	fmt.Println("  muse-cleaner clean restore [backupDir]")
	fmt.Println("  muse-cleaner rollback              (firewall off + proxy/env/TZ/locale/GeoID/patch restore)")
	fmt.Println("  muse-cleaner version")
}

// --- AutoFix core (shared by CLI, TUI, GUI) ---

// stepEvent is one AutoFix progress update. State: "run", "ok", "fail", "info".
type stepEvent struct {
	Index  int
	Total  int
	Label  string
	State  string
	Detail string
}

var autoFixSteps = []string{
	"Step 0: close Muse and verify exit",
	"Detect local proxy",
	"Doctor: Muse package and endpoints",
	"Exit guard: launched-market exit",
	"Apply system proxy and user environment (atomic)",
	"Firewall fence: Muse may only use the local proxy (atomic)",
	"Sync timezone, locale and GeoID to the proxy exit (atomic)",
	"Restart Muse with proxy environment",
	"Verify: exit and live connection audit",
}

func cliProgress(ev stepEvent) {
	switch ev.State {
	case "run":
		fmt.Printf("\n[%d/%d] %s\n", ev.Index, ev.Total, ev.Label)
	case "ok":
		fmt.Printf("  [OK] %s\n", ev.Detail)
	case "fail":
		fmt.Printf("  [FAIL] %s\n", ev.Detail)
	case "info":
		fmt.Printf("  [..] %s\n", ev.Detail)
	}
}

// runAutoFix performs the whole repair sequence atomically: any failed
// apply rolls itself back, and Muse is never launched unfenced or behind
// an unlaunched-market exit. progress receives step events (may be nil).
// runLogPath is the per-user log file carrying full, untruncated step
// results (the GUI cards truncate long error text).
func runLogPath() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		if exe, err := os.Executable(); err == nil {
			base = filepath.Dir(exe)
		}
	}
	return filepath.Join(base, "MuseCleaner", "last-run.log")
}

func logRunLine(format string, args ...any) {
	p := runLogPath()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
}

// closeMuseAndVerify closes the full Muse process tree and waits until
// Muse.Root is actually gone. Returns false if it is still running after
// the timeout; callers must not change proxy/firewall/env state or launch
// anything while an unfenced Muse is alive.
func closeMuseAndVerify() bool {
	if !doctor.IsMuseRunning() {
		return true
	}
	proxy.CloseMuse()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if !doctor.IsMuseRunning() {
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return !doctor.IsMuseRunning()
}

// exitGuard refuses to launch Muse unless the proxied exit is verified and
// is a launched market. An empty proxy or a failed lookup is a refusal, never a
// silent pass.
func exitGuard(proxyURL string) error {
	if strings.TrimSpace(proxyURL) == "" {
		// TUN-mode VPN: no local proxy exists because the tunnel captures
		// traffic at the route level. Accept only with a tunnel adapter
		// present and a verified launched-market exit.
		if len(proxy.DetectTUNAdapters()) == 0 {
			return fmt.Errorf("no local proxy and no TUN VPN adapter; refusing to launch Muse unprotected")
		}
		geo, err := envsync.DetectExitGeoDirect()
		if err != nil {
			return fmt.Errorf("cannot verify TUN exit: %w", err)
		}
		if !envsync.IsLaunchedMarket(geo.CountryCode) {
			return fmt.Errorf("TUN exit country %s is not a launched Muse market (allowlist %s); refusing to launch Muse behind it", geo.CountryCode, envsync.AllowlistDate)
		}
		return nil
	}
	geo, err := envsync.DetectExitGeo(proxyURL)
	if err != nil {
		return fmt.Errorf("cannot verify proxied exit: %w", err)
	}
	if !envsync.IsLaunchedMarket(geo.CountryCode) {
		return fmt.Errorf("proxied exit country %s is not a launched Muse market (allowlist %s); refusing to launch Muse behind it", geo.CountryCode, envsync.AllowlistDate)
	}
	if err := envsync.ProbeMetaThroughProxy(proxyURL); err != nil {
		return err
	}
	return nil
}

func runAutoFix(progress func(stepEvent)) (string, error) {
	if progress == nil {
		progress = func(stepEvent) {}
	}
	total := len(autoFixSteps)
	step := 0
	run := func() {
		step++
		progress(stepEvent{Index: step, Total: total, Label: autoFixSteps[step-1], State: "run"})
	}
	logRunLine("=== AutoFix run, Muse Cleaner v%s ===", Version)
	ok := func(format string, args ...any) {
		d := fmt.Sprintf(format, args...)
		logRunLine("[%d/%d] %s OK: %s", step, total, autoFixSteps[step-1], d)
		progress(stepEvent{Index: step, Total: total, Label: autoFixSteps[step-1], State: "ok", Detail: d})
	}
	fail := func(format string, args ...any) {
		d := fmt.Sprintf(format, args...)
		logRunLine("[%d/%d] %s FAIL: %s", step, total, autoFixSteps[step-1], d)
		progress(stepEvent{Index: step, Total: total, Label: autoFixSteps[step-1], State: "fail", Detail: d})
	}
	info := func(format string, args ...any) {
		d := fmt.Sprintf(format, args...)
		logRunLine("[%d/%d] %s ..: %s", step, total, autoFixSteps[step-1], d)
		progress(stepEvent{Index: step, Total: total, Label: autoFixSteps[step-1], State: "info", Detail: d})
	}

	// Global rollback across every applied step, in reverse order. Each
	// step is already atomic on its own; this undoes earlier steps when a
	// later one fails, so AutoFix never leaves a half-applied state.
	var proxyApplied, fenceApplied, envApplied bool
	rollback := func() {
		if envApplied {
			if err := envsync.RestoreEnvSettings(); err != nil {
				info("rollback: timezone/locale restore failed: %v", err)
			} else {
				info("rollback: timezone/locale/GeoID restored")
			}
			envApplied = false
		}
		if fenceApplied {
			if _, err := proxy.ForceProxyOff(); err != nil {
				info("rollback: firewall fence removal failed: %v", err)
			} else {
				info("rollback: firewall fence removed")
			}
			fenceApplied = false
		}
		if proxyApplied {
			if err := proxy.RestoreWindowsSystemProxy(); err != nil {
				info("rollback: system proxy restore failed: %v", err)
			}
			if err := proxy.RestoreUserProxyEnv(); err != nil {
				info("rollback: user proxy env restore failed: %v", err)
			}
			info("rollback: system proxy + user env restored")
			proxyApplied = false
		}
	}

	run()
	if !closeMuseAndVerify() {
		fail("Muse is still running after close attempt; refusing to change proxy/firewall/env under a live unfenced Muse")
		return "NOT FIXED: Muse would not close.", fmt.Errorf("Muse still running")
	}
	ok("Muse closed and exit verified before any state change")

	run()
	detected := proxy.DetectLocalProxies(250 * time.Millisecond)
	tunMode := false
	proxyURL := ""
	if len(detected) == 0 {
		if tuns := proxy.DetectTUNAdapters(); len(tuns) > 0 {
			tunMode = true
			ok("no local proxy; TUN VPN adapter %s detected (route-level capture)", tuns[0].Name)
		} else {
			fail("no working local proxy from any client and no TUN VPN adapter; start your VPN/proxy client and run AutoFix again")
			return "NOT FIXED: no VPN/proxy detected.", fmt.Errorf("no vpn/proxy")
		}
	} else {
		proxyURL = detected[0].URL()
		ok("proxy %s (%s, via %s)", proxyURL, detected[0].Label, detected[0].Source)
	}

	run()
	rep := doctor.Run(true, false)
	if rep.Package.PackageFullName == "" {
		fail("Muse package not found; install Muse first")
		return "NOT FIXED: Muse package missing.", fmt.Errorf("Muse package missing")
	}
	ok("package %s (Status %s)", rep.Package.PackageFullName, rep.Package.Status)
	for _, ep := range rep.EndpointResults {
		switch {
		case ep.Class == "skipped":
			info("%s -> skipped (%s)", ep.URL, ep.Note)
		case ep.Error != "":
			fail("%s -> %s", ep.URL, ep.Error)
		case ep.Class == "fail":
			fail("%s -> HTTP %d %s", ep.URL, ep.StatusCode, ep.Note)
		case ep.Class == "flagged":
			info("%s -> HTTP %d %s", ep.URL, ep.StatusCode, ep.Note)
		default:
			ok("%s -> HTTP %d", ep.URL, ep.StatusCode)
		}
	}
	if rep.FunnelState != "" {
		info("VM lease funnel: %s", rep.FunnelState)
	}

	run()
	var geo *envsync.GeoProfile
	var err error
	if tunMode {
		geo, err = envsync.DetectExitGeoDirect()
	} else {
		geo, err = envsync.DetectExitGeo(proxyURL)
	}
	if err != nil {
		fail("proxied exit lookup failed: %v", err)
		return "NOT FIXED: cannot verify proxied exit; Muse not launched.", fmt.Errorf("exit lookup: %w", err)
	}
	if !envsync.IsLaunchedMarket(geo.CountryCode) {
		fail("exit country %s is not a launched Muse market (allowlist %s); refusing to launch Muse behind it", geo.CountryCode, envsync.AllowlistDate)
		return "NOT FIXED: VPN exit is not a launched Muse market; change the VPN server country first.", fmt.Errorf("unlaunched exit %s", geo.CountryCode)
	}
	if !tunMode {
		if err := envsync.ProbeMetaThroughProxy(proxyURL); err != nil {
			fail("split-tunnel check failed: %v", err)
			return "NOT FIXED: Meta unreachable through the proxy; Muse not launched.", err
		}
	}
	ok("exit %s (%s / %s, source %s, consensus %v); Meta reachable through the proxy", geo.IP, geo.Country, geo.CountryCode, geo.Source, geo.Consensus)

	run()
	if tunMode {
		ok("TUN mode: system proxy left untouched (tunnel captures traffic)")
	} else if err := proxy.ApplyProxySettings(proxyURL); err != nil {
		fail("atomic proxy apply failed and rolled back: %v", err)
		return "NOT FIXED: proxy apply failed (rolled back).", err
	}
	if !tunMode {
		proxyApplied = true
		ok("system proxy + user env applied and read-back verified")
	}

	run()
	if tunMode {
		ok("TUN mode: firewall fence skipped (no local proxy port to fence to)")
	}
	rules, err := func() ([]string, error) {
		if tunMode {
			return nil, nil
		}
		return proxy.ForceProxyOn("")
	}()
	if err != nil {
		fail("firewall fence failed and rolled back: %v", err)
		rollback()
		return "NOT FIXED: firewall fence failed; Muse NOT launched unfenced.", err
	}
	if !tunMode {
		fenceApplied = true
	}
	if !tunMode {
		if err := proxy.VerifyForceProxy(""); err != nil {
			fail("fence verification failed: %v", err)
			rollback()
			return "NOT FIXED: fence verification failed; Muse NOT launched unfenced.", err
		}
		ok("%d firewall rules active and verified (IPv4+IPv6, TCP+UDP)", len(rules))
	}

	run()
	if err := envsync.ApplyEnvSettings(geo); err != nil {
		fail("env sync failed and rolled back: %v", err)
		rollback()
		return "NOT FIXED: timezone/locale sync failed (rolled back).", err
	}
	envApplied = true
	ok("timezone -> %s, locale -> %s, GeoID -> %d", geo.WindowsTimezone, geo.Locale, geo.GeoID)

	run()
	if !closeMuseAndVerify() {
		fail("Muse reappeared and would not close before relaunch")
		rollback()
		return "NOT FIXED: Muse would not close for relaunch.", fmt.Errorf("Muse still running")
	}
	ok("Muse closed (full process tree, exit verified)")
	res, err := proxy.LaunchMuse(proxy.LaunchOptions{ProxyURL: proxyURL})
	if err != nil {
		fail("launch: %v", err)
		rollback()
		return "NOT FIXED: launch failed.", err
	}
	_ = res
	ok("Muse launched")

	run()
	if tunMode {
		if geo2, err := envsync.DetectExitGeoDirect(); err == nil {
			ok("TUN exit %s (%s / %s)", geo2.IP, geo2.Country, geo2.CountryCode)
		}
	} else if geo2, err := envsync.DetectExitGeo(proxyURL); err == nil {
		ok("proxied exit %s (%s / %s)", geo2.IP, geo2.Country, geo2.CountryCode)
	}
	audit := pollAudit(proxyPortFromURL(proxyURL), 20*time.Second)
	if audit == nil {
		fail("connection audit failed; closing Muse rather than leaving it unverified")
		closeMuseAndVerify()
		rollback()
		return "NOT FIXED: audit failed; Muse closed.", fmt.Errorf("audit failed")
	}
	for _, line := range strings.Split(strings.TrimSpace(proxy.FormatVerifyReport(audit)), "\n") {
		info("%s", line)
	}
	if loc, err := proxy.FindMuseInstallLocation(); err == nil {
		if patcher.IsUnpackedPatched(loc) {
			info("patch state: Decide patch applied")
		} else {
			info("patch state: Decide patch not applied")
		}
	}

	switch {
	case tunMode && len(audit.Bypass) > 0:
		return "ALL GOOD (TUN): Muse traffic leaves through the tunnel adapter; direct sockets are expected in TUN mode and the exit was verified in a launched market.", nil
	case len(audit.Bypass) > 0:
		fail("%d bypass connection(s) detected; closing Muse immediately", len(audit.Bypass))
		closeMuseAndVerify()
		rollback()
		return "NOT FIXED: direct connections remain; Muse closed. See the BYPASS lines above.", fmt.Errorf("bypass connections remain")
	case len(audit.Proxied) > 0:
		return "ALL GOOD: Muse traffic goes through the local proxy, no direct path (TCP v4+v6 + UDP snapshot).", nil
	default:
		return "NO CONNECTIONS SEEN YET: use Muse for a few seconds, then run Verify.", nil
	}
}

// statusLine builds the one-line status shared by TUI/GUI headers.
func statusLine() (proxyStr, forceStr, claudeStr string) {
	proxyStr = "not found (start your VPN/proxy client first)"
	if detected := proxy.DetectLocalProxies(250 * time.Millisecond); len(detected) > 0 {
		proxyStr = fmt.Sprintf("%s (%s)", detected[0].URL(), detected[0].Label)
	}
	forceStr = "OFF"
	if proxy.ForceProxyActive() {
		forceStr = "ON"
	}
	claudeStr = "not running"
	if doctor.IsMuseRunning() {
		claudeStr = "running"
	}
	return proxyStr, forceStr, claudeStr
}
