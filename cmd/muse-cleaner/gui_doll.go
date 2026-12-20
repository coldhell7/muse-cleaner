package main

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/image/webp"
)

// Animated Muse doll: 60 frames per state (12fps, 5s loop), extracted
// from Muse's real alpha state videos and defringed. Frames are stored as
// lossless WebP (pixel-identical to the PNG masters, ~37% smaller) and
// decoded in Go, then turned into GDI+ bitmaps on the UI thread.

//go:embed assets/idle assets/working assets/milestone
var dollFS embed.FS

type dollState int

const (
	dollIdle dollState = iota
	dollWorking
	dollMilestone
)

var dollDirs = map[dollState]string{
	dollIdle:      "assets/idle",
	dollWorking:   "assets/working",
	dollMilestone: "assets/milestone",
}

// dollFrames holds decoded Go images per state, filled by the decode
// goroutine; dollBitmaps holds the GDI+ bitmaps built from them on the UI
// thread.
var (
	dollFrames  = map[dollState][]image.Image{}
	dollBitmaps = map[dollState][]uintptr{}
)

// decodeDollFrames decodes all embedded WebP frames. Runs off the UI thread.
func decodeDollFrames() error {
	for state, dir := range dollDirs {
		entries, err := dollFS.ReadDir(dir)
		if err != nil {
			return err
		}
		var names []string
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".webp") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		frames := make([]image.Image, 0, len(names))
		for _, name := range names {
			data, err := dollFS.ReadFile(dir + "/" + name)
			if err != nil {
				return err
			}
			img, err := webp.Decode(bytes.NewReader(data))
			if err != nil {
				return fmt.Errorf("decode %s/%s: %w", dir, name, err)
			}
			frames = append(frames, img)
		}
		dollFrames[state] = frames
	}
	return nil
}

// buildDollBitmaps converts decoded frames to GDI+ bitmaps. UI thread only.
func buildDollBitmaps() {
	for state, frames := range dollFrames {
		bmps := make([]uintptr, 0, len(frames))
		for _, img := range frames {
			if bmp := gdiBitmapFromImage(img); bmp != 0 {
				bmps = append(bmps, bmp)
			}
		}
		dollBitmaps[state] = bmps
	}
	// The GDI+ bitmaps now hold the pixels; drop the decoded Go images so
	// the process does not carry both copies (~half the GUI memory).
	dollFrames = nil
}

// gdiBitmapFromImage creates a 32bpp premultiplied GDI+ bitmap from a Go image.
func gdiBitmapFromImage(img image.Image) uintptr {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var bmp uintptr
	if st := gdipCreateBitmapFromScan0(int32(w), int32(h), 0, pixelFormat32bppPARGB, nil, &bmp); st != 0 || bmp == 0 {
		return 0
	}
	rect := gdipRect{0, 0, int32(w), int32(h)}
	var data gdipBitmapData
	if st := gdipBitmapLockBits(bmp, &rect, imageLockModeWrite, pixelFormat32bppPARGB, &data); st != 0 {
		disposeImage(bmp)
		return 0
	}
	stride := int(data.Stride)
	dst := unsafe.Slice((*byte)(data.Scan0), stride*h)
	if nr, ok := img.(*image.NRGBA); ok {
		// Fast path: WebP frames decode to NRGBA; premultiply straight from
		// Pix instead of an interface call per pixel.
		for y := 0; y < h; y++ {
			row := dst[y*stride:]
			src := nr.Pix[y*nr.Stride:]
			for x := 0; x < w; x++ {
				i := x * 4
				a := uint32(src[i+3])
				row[i+0] = byte(uint32(src[i+2]) * a / 255)
				row[i+1] = byte(uint32(src[i+1]) * a / 255)
				row[i+2] = byte(uint32(src[i+0]) * a / 255)
				row[i+3] = src[i+3]
			}
		}
		gdipBitmapUnlockBits(bmp, &data)
		return bmp
	}
	for y := 0; y < h; y++ {
		row := dst[y*stride:]
		for x := 0; x < w; x++ {
			r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			// RGBA() returns alpha-premultiplied 16-bit values.
			row[x*4+0] = byte(bl >> 8)
			row[x*4+1] = byte(g >> 8)
			row[x*4+2] = byte(r >> 8)
			row[x*4+3] = byte(a >> 8)
		}
	}
	gdipBitmapUnlockBits(bmp, &data)
	return bmp
}

// dollIcon builds an HICON from idle frame f10 (64x64, alpha DIB).
// Returns 0 on any failure; the caller falls back to the default icon.
func dollIcon() uintptr {
	data, err := dollFS.ReadFile("assets/idle/f10.webp")
	if err != nil {
		return 0
	}
	img, err := webp.Decode(bytes.NewReader(data))
	if err != nil {
		return 0
	}
	const size = 64
	// Color DIB (32bpp, top-down via negative height).
	var bmi bitmapInfoHeader
	bmi.biSize = uint32(unsafe.Sizeof(bmi))
	bmi.biWidth = size
	bmi.biHeight = -size
	bmi.biPlanes = 1
	bmi.biBitCount = 32
	bmi.biCompression = 0 // BI_RGB
	var bits unsafe.Pointer
	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return 0
	}
	hbmColor, _, _ := procCreateDIBSection.Call(hdc, uintptr(unsafe.Pointer(&bmi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	procReleaseDC.Call(0, hdc)
	if hbmColor == 0 || bits == nil {
		return 0
	}
	dst := unsafe.Slice((*byte)(bits), size*size*4)
	b := img.Bounds()
	for y := 0; y < size; y++ {
		sy := b.Min.Y + y*b.Dy()/size
		for x := 0; x < size; x++ {
			sx := b.Min.X + x*b.Dx()/size
			r, g, bl, a := img.At(sx, sy).RGBA()
			i := (y*size + x) * 4
			dst[i+0] = byte(bl >> 8)
			dst[i+1] = byte(g >> 8)
			dst[i+2] = byte(r >> 8)
			dst[i+3] = byte(a >> 8)
		}
	}
	// 1bpp mask, all zero (alpha channel governs transparency).
	hbmMask, _, _ := procCreateBitmap.Call(size, size, 1, 1, 0)
	if hbmMask == 0 {
		procDeleteObject.Call(hbmColor)
		return 0
	}
	ii := iconInfo{fIcon: 1, hbmMask: hbmMask, hbmColor: hbmColor}
	hIcon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	procDeleteObject.Call(hbmColor)
	procDeleteObject.Call(hbmMask)
	return hIcon
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

var (
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procCreateBitmap       = gdi32.NewProc("CreateBitmap")
	procCreateIconIndirect = user32G.NewProc("CreateIconIndirect")
)

var _ = syscall.NewLazyDLL // keep syscall import if procs move
