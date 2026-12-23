//go:build !windows

package macos

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// CleanResult lists what was (or, in a dry run, would be) moved away.
type CleanResult struct {
	BackupDir string
	Paths     []string
}

// cleanTargets returns paths relative to ~/Library. Only locations macOS
// itself names after the bundle identifier are touched; the keychain and
// Muse's own Application Support data are left alone on purpose.
func cleanTargets(bundleID string, session bool) []string {
	t := []string{
		"Caches/" + bundleID,
		"Saved Application State/" + bundleID + ".savedState",
	}
	if session {
		t = append(t,
			"HTTPStorages/"+bundleID,
			"HTTPStorages/"+bundleID+".binarycookies",
			"Cookies/"+bundleID+".binarycookies",
			"WebKit/"+bundleID)
	}
	return t
}

func libraryDir() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Library"), err
}

// Clean closes Muse and moves its caches (and, for session, cookies and web
// storage) into a backup folder. Moving keeps every clean reversible.
func Clean(app *App, session, dryRun bool) (*CleanResult, error) {
	lib, err := libraryDir()
	if err != nil {
		return nil, err
	}
	res := &CleanResult{}
	var targets []string
	for _, rel := range cleanTargets(app.BundleID, session) {
		if _, err := os.Lstat(filepath.Join(lib, rel)); err == nil {
			targets = append(targets, rel)
			res.Paths = append(res.Paths, filepath.Join(lib, rel))
		}
	}
	if dryRun || len(targets) == 0 {
		return res, nil
	}
	if err := app.Close(); err != nil {
		return nil, fmt.Errorf("Muse would not close: %w", err)
	}
	state, err := StateDir()
	if err != nil {
		return nil, err
	}
	res.BackupDir = filepath.Join(state, "clean-backups", time.Now().Format("20060102-150405.000"))
	res.Paths = nil
	for _, rel := range targets {
		if err := move(filepath.Join(lib, rel), filepath.Join(res.BackupDir, rel)); err != nil {
			return res, fmt.Errorf("clean incomplete at %s: %w", rel, err)
		}
		res.Paths = append(res.Paths, filepath.Join(lib, rel))
	}
	return res, nil
}

func move(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	return os.Rename(src, dst)
}

// RestoreClean moves the newest backup back. Data Muse created since the
// clean is kept beside the backup instead of being deleted.
func RestoreClean(app *App) ([]string, error) {
	lib, err := libraryDir()
	if err != nil {
		return nil, err
	}
	state, err := StateDir()
	if err != nil {
		return nil, err
	}
	backups, _ := filepath.Glob(filepath.Join(state, "clean-backups", "*[0-9]"))
	if len(backups) == 0 {
		return nil, fmt.Errorf("no clean backup found")
	}
	sort.Strings(backups)
	newest := backups[len(backups)-1]
	if err := app.Close(); err != nil {
		return nil, fmt.Errorf("Muse would not close: %w", err)
	}
	var restored []string
	for _, rel := range cleanTargets(app.BundleID, true) {
		src, dst := filepath.Join(newest, rel), filepath.Join(lib, rel)
		if _, err := os.Lstat(src); err != nil {
			continue
		}
		if _, err := os.Lstat(dst); err == nil {
			if err := move(dst, filepath.Join(newest+".replaced", rel)); err != nil {
				return restored, err
			}
		}
		if err := move(src, dst); err != nil {
			return restored, err
		}
		restored = append(restored, dst)
	}
	if len(restored) == 0 {
		return nil, fmt.Errorf("the newest backup does not belong to %s", app.BundleID)
	}
	// Drop the backup from the list only if nothing is left in it.
	files := 0
	_ = filepath.WalkDir(newest, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files++
		}
		return nil
	})
	if files == 0 && strings.Contains(newest, "clean-backups") {
		_ = os.RemoveAll(newest)
	}
	return restored, nil
}
