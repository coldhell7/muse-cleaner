//go:build !windows

// Package macos implements the Muse Cleaner engine for macOS: app
// discovery, system proxy, network fence, connection audit, cache cleaning
// and the AutoFix sequence. It uses only tools that ship with macOS and
// also compiles on Linux so its parsers can be unit-tested there.
package macos

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// run executes a system tool and returns stdout. A variable so tests can
// substitute a fake macOS.
var run = func(name string, args ...string) (string, error) {
	return runFor(15*time.Second, name, args...)
}

func runFor(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			err = fmt.Errorf("%s: %w: %s", filepath.Base(name), err, msg)
		} else {
			err = fmt.Errorf("%s: %w", filepath.Base(name), err)
		}
	}
	return stdout.String(), err
}

// StateDir holds backups, the session record and the log.
func StateDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Library", "Application Support", "MuseCleaner")
	return dir, os.MkdirAll(dir, 0o700)
}

func writeState(name string, v any) error {
	dir, err := StateDir()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	// Write-then-rename: a crash must not leave a truncated backup.
	tmp := filepath.Join(dir, name+".tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, name))
}

func readState(name string, v any) error {
	dir, err := StateDir()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func removeState(name string) error {
	dir, err := StateDir()
	if err != nil {
		return err
	}
	return os.Remove(filepath.Join(dir, name))
}

// Logf appends one line to last-run.log. The log never leaves the machine.
func Logf(format string, args ...any) {
	dir, err := StateDir()
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "last-run.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
}
