// Command package-mac builds the universal "Muse Cleaner.app" and its zip.
// It runs on any OS; on a Mac the bundle is also ad-hoc signed.
//
//	go run ./scripts/package-mac [output directory]
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
)

const infoPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>io.github.dalroot.muse-cleaner</string>
<key>CFBundleName</key><string>Muse Cleaner</string>
<key>CFBundleExecutable</key><string>muse-cleaner</string>
<key>CFBundleIconFile</key><string>icon</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>%s</string>
<key>CFBundleVersion</key><string>%[1]s</string>
<key>LSMinimumSystemVersion</key><string>%s</string>
<key>LSUIElement</key><true/>
</dict></plist>
`

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func command(env []string, name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	check(cmd.Run())
}

func main() {
	out := "dist"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	src, err := os.ReadFile("cmd/muse-cleaner/main.go")
	check(err)
	m := regexp.MustCompile(`Version = "([^"]+)"`).FindSubmatch(src)
	if m == nil {
		log.Fatal("version not found in cmd/muse-cleaner/main.go")
	}
	version := string(m[1])

	app := filepath.Join(out, "Muse Cleaner.app")
	check(os.RemoveAll(app))
	for _, d := range []string{"MacOS", "Resources"} {
		check(os.MkdirAll(filepath.Join(app, "Contents", d), 0o755))
	}
	tmp, err := os.MkdirTemp("", "muse-mac")
	check(err)
	defer os.RemoveAll(tmp)
	var slices [][]byte
	for _, arch := range []string{"amd64", "arm64"} {
		bin := filepath.Join(tmp, arch)
		command([]string{"GOOS=darwin", "GOARCH=" + arch, "CGO_ENABLED=0"}, "go", "build", "-trimpath",
			"-ldflags=-s -w -X main.Version="+version, "-o", bin, "./cmd/muse-cleaner-mac")
		data, err := os.ReadFile(bin)
		check(err)
		slices = append(slices, data)
	}
	contents := filepath.Join(app, "Contents")
	check(os.WriteFile(filepath.Join(contents, "MacOS", "muse-cleaner"), universal(slices[0], slices[1]), 0o755))
	icon, err := os.ReadFile("docs/icon.png")
	check(err)
	check(os.WriteFile(filepath.Join(contents, "Resources", "icon.icns"), icns(icon), 0o644))
	license, err := os.ReadFile("LICENSE")
	check(err)
	check(os.WriteFile(filepath.Join(contents, "Resources", "LICENSE"), license, 0o644))
	check(os.WriteFile(filepath.Join(contents, "Info.plist"), fmt.Appendf(nil, infoPlist, version, "13.0"), 0o644))
	if runtime.GOOS == "darwin" {
		command(nil, "codesign", "--force", "--sign", "-", app)
	}

	zipPath := filepath.Join(out, "muse-cleaner-v"+version+"-mac.zip")
	check(writeZip(zipPath, out, app))
	data, err := os.ReadFile(zipPath)
	check(err)
	fmt.Printf("%x  %s\n", sha256.Sum256(data), filepath.Base(zipPath))
}

// universal joins both architectures into one Mach-O file, as lipo does.
func universal(amd64, arm64 []byte) []byte {
	const align = 14 // 16 KiB pages on Apple silicon
	pad := func(n int) int { return (n + 1<<align - 1) &^ (1<<align - 1) }
	off1 := pad(8 + 2*20)
	off2 := pad(off1 + len(amd64))
	var b bytes.Buffer
	check(binary.Write(&b, binary.BigEndian, []uint32{0xcafebabe, 2,
		0x01000007, 3, uint32(off1), uint32(len(amd64)), align, // x86_64
		0x0100000c, 0, uint32(off2), uint32(len(arm64)), align})) // arm64
	b.Write(make([]byte, off1-b.Len()))
	b.Write(amd64)
	b.Write(make([]byte, off2-b.Len()))
	b.Write(arm64)
	return b.Bytes()
}

// icns wraps a 512x512 PNG in Apple's icon container.
func icns(png []byte) []byte {
	var b bytes.Buffer
	b.WriteString("icns")
	check(binary.Write(&b, binary.BigEndian, uint32(len(png)+16)))
	b.WriteString("ic09")
	check(binary.Write(&b, binary.BigEndian, uint32(len(png)+8)))
	b.Write(png)
	return b.Bytes()
}

// writeZip keeps the executable bit, which the app needs after unpacking.
func writeZip(dst, root, dir string) error {
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		h, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		h.Name, h.Method = filepath.ToSlash(rel), zip.Deflate
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	})
	if err != nil {
		return err
	}
	return zw.Close()
}
