//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"nativedrop/internal/bridge"
	"syscall"
	"unsafe"
)

var registerImageFormat = u.NewProc("RegisterClipboardFormatW")
var imageFormatAvailable = u.NewProc("IsClipboardFormatAvailable")
var imageGetObject = gdi.NewProc("GetObjectW")
var imageGetDIBits = gdi.NewProc("GetDIBits")
var imageGetDC = u.NewProc("GetDC")
var imageReleaseDC = u.NewProc("ReleaseDC")

const maxImagePixels = 32 << 20
const maxClipboardPNG = 128 << 20

// Registered PNG is preferable: no pixel conversion and alpha is preserved.
// GlobalSize can include allocation padding; return exactly through IEND.
func clipboardPNGLength(data []byte) (int, error) {
	signature := []byte{137, 80, 78, 71, 13, 10, 26, 10}
	if !bytes.HasPrefix(data, signature) {
		return 0, errors.New("invalid PNG")
	}
	for off := 8; off <= len(data)-12; {
		length := uint64(binary.BigEndian.Uint32(data[off : off+4]))
		end := uint64(off) + 12 + length
		if end > uint64(len(data)) {
			return 0, errors.New("truncated PNG")
		}
		if string(data[off+4:off+8]) == "IEND" {
			if length != 0 {
				return 0, errors.New("invalid PNG ending")
			}
			cfg, err := png.DecodeConfig(bytes.NewReader(data[:int(end)]))
			if err != nil || cfg.Width < 1 || cfg.Height < 1 || uint64(cfg.Width)*uint64(cfg.Height) > maxImagePixels {
				return 0, errors.New("unsupported image dimensions")
			}
			return int(end), nil
		}
		off = int(end)
	}
	return 0, errors.New("incomplete PNG")
}

type clipboardBitmap struct {
	Type, Width, Height, WidthBytes int32
	Planes, BitsPixel               uint16
	Bits                            uintptr
}
type clipboardBitmapInfo struct {
	Size                         uint32
	Width, Height                int32
	Planes, BitCount             uint16
	Compression, SizeImage       uint32
	XPelsPerMeter, YPelsPerMeter int32
	ClrUsed, ClrImportant        uint32
}

// Windows synthesizes CF_BITMAP from CF_DIB and CF_DIBV5 when necessary.
// GetDIBits converts to top-down, 32-bit BGRX; legacy bitmap alpha is undefined.
func readClipboardBitmap() (*image.NRGBA, error) {
	h, _, _ := get.Call(2)
	if h == 0 {
		return nil, bridge.ErrNoImage
	}
	var bm clipboardBitmap
	n, _, _ := imageGetObject.Call(h, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm)))
	if n != unsafe.Sizeof(bm) || bm.Width < 1 || bm.Height < 1 ||
		uint64(bm.Width)*uint64(bm.Height) > maxImagePixels {
		return nil, errors.New("unsupported bitmap dimensions")
	}
	dc, _, _ := imageGetDC.Call(0)
	if dc == 0 {
		return nil, errors.New("bitmap device context unavailable")
	}
	defer imageReleaseDC.Call(0, dc)
	img := image.NewNRGBA(image.Rect(0, 0, int(bm.Width), int(bm.Height)))
	info := clipboardBitmapInfo{Size: 40, Width: bm.Width, Height: -bm.Height, Planes: 1, BitCount: 32}
	lines, _, _ := imageGetDIBits.Call(dc, h, 0, uintptr(bm.Height), uintptr(unsafe.Pointer(&img.Pix[0])), uintptr(unsafe.Pointer(&info)), 0)
	if lines != uintptr(bm.Height) {
		return nil, errors.New("bitmap read failed")
	}
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+2] = img.Pix[i+2], img.Pix[i]
		img.Pix[i+3] = 255
	}
	return img, nil
}

// Image does not change the clipboard and never reads unrelated formats.
func (winClip) Image() ([]byte, error) {
	var data []byte
	var bitmap *image.NRGBA
	err := withClip(func() error {
		name, _ := syscall.UTF16PtrFromString("PNG")
		format, _, _ := registerImageFormat.Call(uintptr(unsafe.Pointer(name)))
		if format != 0 {
			available, _, _ := imageFormatAvailable.Call(format)
			if available != 0 {
				h, _, _ := get.Call(format)
				if h != 0 {
					n, _, _ := size.Call(h)
					if n > 0 && n <= maxClipboardPNG {
						ptr, _, _ := lock.Call(h)
						if ptr != 0 {
							raw := unsafe.Slice((*byte)(unsafe.Pointer(ptr)), int(n))
							length, e := clipboardPNGLength(raw)
							if e == nil {
								data = bytes.Clone(raw[:length])
							}
							unlock.Call(h)
							if len(data) > 0 {
								return nil
							}
						}
					}
				}
			}
		}
		// Read/synthesize the bitmap while the clipboard is open. Encode later.
		var e error
		bitmap, e = readClipboardBitmap()
		return e
	})
	if err != nil {
		return nil, err
	}
	if data != nil {
		return data, nil
	}
	var encoded bytes.Buffer
	if err = png.Encode(&encoded, bitmap); err != nil {
		return nil, err
	}
	if encoded.Len() > maxClipboardPNG {
		return nil, errors.New("image too large")
	}
	return encoded.Bytes(), nil
}
