package cleaner

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/dalroot/muse-cleaner/pkg/win32"
)

// CleanMode controls how aggressively Muse state is cleaned.
type CleanMode string

const (
	ModeCache   CleanMode = "cache"
	ModeSession CleanMode = "session"
	ModeDeep    CleanMode = "deep"
)

// CleanOptions configures a surgical clean operation.
type CleanOptions struct {
	PackageDataDir string
	Mode           CleanMode
	Backup         bool
	DryRun         bool
}

// CleanResult summarizes files and directories removed (or scheduled in DryRun).
type CleanResult struct {
	DataDir      string
	BackupDir    string
	RemovedPaths []string
	SkippedPaths []string
}

// MusePackageDataPaths discovers %LOCALAPPDATA%\Packages\Facebook.Muse_* directories.
func MusePackageDataPaths() []string {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		localAppData = filepath.Join(home, "AppData", "Local")
	}
	packagesDir := filepath.Join(localAppData, "Packages")
	entries, err := os.ReadDir(packagesDir)
	if err != nil {
		return nil
	}
	var paths []string
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(strings.ToLower(entry.Name()), "facebook.muse_") {
			paths = append(paths, filepath.Join(packagesDir, entry.Name()))
		}
	}
	return paths
}

// CloseMuseForClean closes the Muse process tree so profile files are not
// locked during session/deep cleans.
func CloseMuseForClean() {
	win32.CloseProcessTree("Muse.Root.exe", "Muse.ChromeHost.exe", "Muse.FileWorker.exe", "sandbox.exe", "createdump.exe")
}

// SurgicalClean clears targeted cache (and optionally auth/session) files
// for Muse. Session/deep modes close Muse first and back up files AND
// directories (zip) before removal; a backup failure aborts the clean.
func SurgicalClean(opts CleanOptions) (*CleanResult, error) {
	dataDir := strings.TrimSpace(opts.PackageDataDir)
	if dataDir == "" {
		found := MusePackageDataPaths()
		if len(found) == 0 {
			return nil, fmt.Errorf("no Facebook.Muse package data directory found in %%LOCALAPPDATA%%\\Packages")
		}
		dataDir = found[0]
	}
	if fi, err := os.Stat(dataDir); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("package data directory does not exist: %s", dataDir)
	}
	mode := opts.Mode
	if mode == "" {
		mode = ModeCache
	}

	cacheDirs := []string{
		"TempState",
		"LocalCache",
		filepath.Join("AC", "Temp"),
		filepath.Join("LocalState", "WebView2", "EBWebView", "GrShaderCache"),
		filepath.Join("LocalState", "WebView2", "EBWebView", "ShaderCache"),
	}

	ebRoot := filepath.Join(dataDir, "LocalState", "WebView2", "EBWebView")
	profiles := []string{"Default", "WV2Profile_muse-embed"}
	if entries, err := os.ReadDir(ebRoot); err == nil {
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), "WV2Profile_muse-isolated-") {
				profiles = append(profiles, e.Name())
			}
		}
	}
	for _, prof := range profiles {
		base := filepath.Join("LocalState", "WebView2", "EBWebView", prof)
		cacheDirs = append(cacheDirs,
			filepath.Join(base, "Cache"),
			filepath.Join(base, "Code Cache"),
			filepath.Join(base, "GPUCache"),
			filepath.Join(base, "DawnGraphiteCache"),
			filepath.Join(base, "DawnWebGPUCache"),
		)
	}

	sessionFiles := []string{
		filepath.Join("LocalState", "run.json"),
		filepath.Join("LocalState", "install-id.txt"),
		filepath.Join("LocalState", "node-id.txt"),
		filepath.Join("LocalState", "auth", "defaults.json"),
		filepath.Join("LocalState", "auth", "device-id"),
		filepath.Join("LocalState", "auth", "metaconfig-switches.json"),
		filepath.Join("LocalState", "auth", "onboarding-funnel.json"),
		filepath.Join("LocalState", "AuthRollout", "device-v1.json"),
		filepath.Join("LocalState", "auth.json"),
		filepath.Join("LocalState", "endo.auth"),
		filepath.Join("LocalState", "com.meta.muse.endo.json"),
	}
	tokensDir := filepath.Join(dataDir, "LocalState", "auth", "muse.auth.tokens")
	if entries, err := os.ReadDir(tokensDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				sessionFiles = append(sessionFiles, filepath.Join("LocalState", "auth", "muse.auth.tokens", e.Name()))
			}
		}
	}
	for _, prof := range profiles {
		base := filepath.Join("LocalState", "WebView2", "EBWebView", prof)
		sessionFiles = append(sessionFiles,
			filepath.Join(base, "Cookies"),
			filepath.Join(base, "Cookies-journal"),
			filepath.Join(base, "DIPS"),
			filepath.Join(base, "DIPS-wal"),
			filepath.Join(base, "Trust Tokens"),
			filepath.Join(base, "Trust Tokens-journal"),
			filepath.Join(base, "TransportSecurity"),
			filepath.Join(base, "Network", "Cookies"),
			filepath.Join(base, "Network", "Cookies-journal"),
			filepath.Join(base, "Network", "DIPS"),
			filepath.Join(base, "Network", "DIPS-wal"),
			filepath.Join(base, "Network", "Trust Tokens"),
			filepath.Join(base, "Network", "TransportSecurity"),
			filepath.Join(base, "Network", "Device Bound Sessions"),
			filepath.Join(base, "Local Storage"),
			filepath.Join(base, "IndexedDB"),
			filepath.Join(base, "Session Storage"),
			filepath.Join(base, "Login Data"),
			filepath.Join(base, "Login Data-journal"),
		)
	}

	targets := append([]string{}, cacheDirs...)
	if mode == ModeSession {
		targets = append(targets, sessionFiles...)
	} else if mode == ModeDeep {
		targets = []string{
			"TempState",
			"LocalCache",
			filepath.Join("AC", "Temp"),
			filepath.Join("LocalState", "auth"),
			filepath.Join("LocalState", "AuthRollout"),
			filepath.Join("LocalState", "ChromeBridge"),
			filepath.Join("LocalState", "crashes"),
			filepath.Join("LocalState", "logs"),
			filepath.Join("LocalState", "WebView2"),
			filepath.Join("LocalState", "install-id.txt"),
			filepath.Join("LocalState", "node-id.txt"),
			filepath.Join("LocalState", "run.json"),
			filepath.Join("LocalState", "embed-preferences.json"),
		}
	}

	res := &CleanResult{DataDir: dataDir}

	if !opts.DryRun && (mode == ModeSession || mode == ModeDeep) {
		CloseMuseForClean()
	}

	if opts.Backup && !opts.DryRun && (mode == ModeSession || mode == ModeDeep) {
		backupRoot, err := createBackupDir(dataDir)
		if err != nil {
			return res, fmt.Errorf("failed to prepare backup directory: %w", err)
		}
		res.BackupDir = backupRoot
		// Back up everything first; any backup failure aborts before deletion.
		for _, rel := range targets {
			fullPath := filepath.Join(dataDir, rel)
			info, err := os.Stat(fullPath)
			if err != nil {
				continue
			}
			if info.IsDir() {
				if err := backupDirZip(fullPath, filepath.Join(res.BackupDir, rel+".zip")); err != nil {
					return res, fmt.Errorf("backup failed for %s, clean aborted: %w", rel, err)
				}
			} else {
				if err := backupFile(fullPath, filepath.Join(res.BackupDir, rel)); err != nil {
					return res, fmt.Errorf("backup failed for %s, clean aborted: %w", rel, err)
				}
			}
		}
	}

	for _, rel := range targets {
		fullPath := filepath.Join(dataDir, rel)
		info, err := os.Stat(fullPath)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			res.SkippedPaths = append(res.SkippedPaths, fullPath)
			continue
		}
		if opts.DryRun {
			res.RemovedPaths = append(res.RemovedPaths, fullPath)
			continue
		}
		if info.IsDir() {
			if err := clearDirContents(fullPath); err != nil {
				res.SkippedPaths = append(res.SkippedPaths, fullPath)
				continue
			}
		} else {
			if err := os.Remove(fullPath); err != nil {
				res.SkippedPaths = append(res.SkippedPaths, fullPath)
				continue
			}
		}
		res.RemovedPaths = append(res.RemovedPaths, fullPath)
	}
	return res, nil
}

// RestoreCleanBackup restores a cleaner backup directory back into the
// package data dir: plain files are copied back, *.zip entries are
// extracted to the directory they were backed up from.
func RestoreCleanBackup(backupDir, dataDir string) ([]string, error) {
	if strings.TrimSpace(dataDir) == "" {
		found := MusePackageDataPaths()
		if len(found) == 0 {
			return nil, fmt.Errorf("no Facebook.Muse package data directory found")
		}
		dataDir = found[0]
	}
	if fi, err := os.Stat(backupDir); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("backup directory does not exist: %s", backupDir)
	}
	CloseMuseForClean()
	var restored []string
	err := filepath.WalkDir(backupDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(backupDir, path)
		if err != nil {
			return err
		}
		if strings.HasSuffix(strings.ToLower(rel), ".zip") {
			targetDir := filepath.Join(dataDir, strings.TrimSuffix(rel, filepath.Ext(rel)))
			if err := extractZip(path, targetDir); err != nil {
				return fmt.Errorf("restore %s: %w", rel, err)
			}
			restored = append(restored, targetDir)
			return nil
		}
		dst := filepath.Join(dataDir, rel)
		if err := backupFile(path, dst); err != nil {
			return fmt.Errorf("restore %s: %w", rel, err)
		}
		restored = append(restored, dst)
		return nil
	})
	if err != nil {
		return restored, err
	}
	sort.Strings(restored)
	return restored, nil
}

// ListCleanBackups returns cleaner backup directories, newest first.
func ListCleanBackups() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	root := filepath.Join(home, "Muse-Backups")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(strings.ToLower(e.Name()), "facebook.muse_") {
			dirs = append(dirs, filepath.Join(root, e.Name()))
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	return dirs
}

func createBackupDir(dataDir string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	stamp := time.Now().Format("20060102-150405")
	backupDir := filepath.Join(home, "Muse-Backups", fmt.Sprintf("%s-%s", filepath.Base(dataDir), stamp))
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return "", err
	}
	return backupDir, nil
}

func backupFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// backupDirZip zips a directory tree into dstZip (paths relative to srcDir).
func backupDirZip(srcDir, dstZip string) error {
	if err := os.MkdirAll(filepath.Dir(dstZip), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dstZip)
	if err != nil {
		return err
	}
	defer out.Close()
	zw := zip.NewWriter(out)
	defer zw.Close()
	return filepath.WalkDir(srcDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if rel == "." {
				return nil
			}
			_, err := zw.Create(strings.ReplaceAll(rel, `\`, "/") + "/")
			return err
		}
		w, err := zw.Create(strings.ReplaceAll(rel, `\`, "/"))
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(w, f)
		return err
	})
}

// extractZip extracts a zip into targetDir (zip-slip guarded).
func extractZip(zipPath, targetDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}
	cleanTarget := filepath.Clean(targetDir)
	for _, f := range r.File {
		dst := filepath.Join(cleanTarget, f.Name)
		if !strings.HasPrefix(dst, cleanTarget+string(os.PathSeparator)) && dst != cleanTarget {
			return fmt.Errorf("unsafe zip entry: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(dst)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		out.Close()
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func clearDirContents(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		p := filepath.Join(dir, entry.Name())
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	return nil
}
