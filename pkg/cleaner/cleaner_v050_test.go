package cleaner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestV050DirZipBackupRestore(t *testing.T) {
	src := t.TempDir()
	sub := filepath.Join(src, "Local Storage", "leveldb")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "000003.log"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(t.TempDir(), "Local Storage.zip")
	if err := backupDirZip(filepath.Join(src, "Local Storage"), zipPath); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "restored")
	if err := extractZip(zipPath, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "leveldb", "000003.log"))
	if err != nil || string(got) != "data" {
		t.Fatalf("restored content = %q, err=%v", got, err)
	}
}
