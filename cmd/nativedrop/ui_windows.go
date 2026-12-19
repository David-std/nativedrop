//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"nativedrop/internal/qr"
	"runtime"
	"syscall"
	"unsafe"
)

var gdi = syscall.NewLazyDLL("gdi32.dll")

type rect struct{ L, T, R, B int32 }
type paint struct {
	DC                 uintptr
	Erase              int32
	R                  rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type msg struct {
	HWND           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	X, Y           int32
	Private        uint32
}
type wndClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	SmallIcon                          uintptr
}
type drawItem struct {
	Type, ID, Item, Action, State uint32
	HWND, DC                      uintptr
	R                             rect
	Data                          uintptr
}
type buttonDef struct {
	id, x, y, w, h int
	label          string
	primary        bool
	hwnd           uintptr
}

var matrix [qr.N][qr.N]bool
var pairingPayloads []string
var pairingIndex int
var pairingLabel string

func showPairing(index int) error {
	m, err := qr.Encode(pairingPayloads[index])
	if err != nil {
		return err
	}
	var data struct {
		Host string `json:"h"`
	}
	if err := json.Unmarshal([]byte(pairingPayloads[index]), &data); err != nil {
		return err
	}
	matrix, pairingIndex = m, index
	if index == 0 {
		pairingLabel = "Conexión automática"
	} else {
		pairingLabel = "Directa: " + data.Host
	}
	return nil
}

var chosen int
var dpi = 96
var welcome, preview bool
var fingerprint string
var buttons []buttonDef

const W = 560
const H = 404

func enableDPI() {
	p := u.NewProc("SetProcessDpiAwarenessContext")
	if p.Find() == nil {
		r, _, _ := p.Call(^uintptr(3))
		if r != 0 {
			return
		}
	}
	u.NewProc("SetProcessDPIAware").Call()
}
func ptr(s string) uintptr    { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }
func sc(n int) int32          { return int32((n*dpi + 48) / 96) }
func rgb(r, g, b int) uintptr { return uintptr(r | g<<8 | b<<16) }

var navy = rgb(32, 39, 38)
var muted = rgb(83, 94, 91)
var white = rgb(255, 255, 255)
var blue = rgb(17, 105, 94)
var pale = rgb(246, 248, 247)
var line = rgb(214, 222, 219)

func rr(x, y, w, h int) rect { return rect{sc(x), sc(y), sc(x + w), sc(y + h)} }
func fill(dc uintptr, r rect, c uintptr) {
	b, _, _ := gdi.NewProc("CreateSolidBrush").Call(c)
	u.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&r)), b)
	gdi.NewProc("DeleteObject").Call(b)
}
func rounded(dc uintptr, r rect, c, border uintptr, radius int) {
	b, _, _ := gdi.NewProc("CreateSolidBrush").Call(c)
	p, _, _ := gdi.NewProc("CreatePen").Call(0, 1, border)
	oldB, _, _ := gdi.NewProc("SelectObject").Call(dc, b)
	oldP, _, _ := gdi.NewProc("SelectObject").Call(dc, p)
	gdi.NewProc("RoundRect").Call(dc, uintptr(r.L), uintptr(r.T), uintptr(r.R), uintptr(r.B), uintptr(sc(radius)), uintptr(sc(radius)))
	gdi.NewProc("SelectObject").Call(dc, oldB)
	gdi.NewProc("SelectObject").Call(dc, oldP)
	gdi.NewProc("DeleteObject").Call(b)
	gdi.NewProc("DeleteObject").Call(p)
}
func drawText(dc uintptr, r rect, s string, size, weight int, color, flags uintptr) {
	family := "Segoe UI Variable Text"
	if size >= 20 {
		family = "Segoe UI Variable Display"
	}
	f, _, _ := gdi.NewProc("CreateFontW").Call(uintptr(-int64(sc(size))), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, ptr(family))
	old, _, _ := gdi.NewProc("SelectObject").Call(dc, f)
	gdi.NewProc("SetBkMode").Call(dc, 1)
	gdi.NewProc("SetTextColor").Call(dc, color)
	u.NewProc("DrawTextW").Call(dc, ptr(s), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|0x800)
	gdi.NewProc("SelectObject").Call(dc, old)
	gdi.NewProc("DeleteObject").Call(f)
}
func label(dc uintptr, x, y, w, h int, s string, size, weight int, color uintptr) {
	drawText(dc, rr(x, y, w, h), s, size, weight, color, 0x10)
}
func stroke(dc uintptr, x1, y1, x2, y2, width int, color uintptr) {
	pen, _, _ := gdi.NewProc("CreatePen").Call(0, uintptr(sc(width)), color)
	old, _, _ := gdi.NewProc("SelectObject").Call(dc, pen)
	gdi.NewProc("MoveToEx").Call(dc, uintptr(sc(x1)), uintptr(sc(y1)), 0)
	gdi.NewProc("LineTo").Call(dc, uintptr(sc(x2)), uintptr(sc(y2)))
	gdi.NewProc("SelectObject").Call(dc, old)
	gdi.NewProc("DeleteObject").Call(pen)
}
func render(dc uintptr) {
	fill(dc, rr(0, 0, W, H), white)
	fill(dc, rr(0, 350, W, 54), pale)
	fill(dc, rr(0, 350, W, 1), line)
	if welcome {
		label(dc, 28, 22, 504, 32, "Conecta tu iPhone", 24, 600, navy)
		label(dc, 28, 58, 504, 36, "Copia y pega texto o archivos entre tu iPhone y Windows.", 14, 400, muted)
		// The device illustration describes the actual peer-to-peer connection.
		rounded(dc, rr(347, 135, 129, 79), white, muted, 8)
		fill(dc, rr(353, 141, 117, 66), pale)
		stroke(dc, 411, 214, 411, 225, 2, muted)
		stroke(dc, 388, 226, 435, 226, 2, muted)
		rounded(dc, rr(312, 172, 48, 83), white, muted, 10)
		rounded(dc, rr(317, 178, 38, 70), pale, line, 6)
		stroke(dc, 333, 183, 339, 183, 2, muted)
		stroke(dc, 365, 166, 399, 166, 2, blue)
		stroke(dc, 393, 160, 399, 166, 2, blue)
		stroke(dc, 393, 172, 399, 166, 2, blue)
		stroke(dc, 398, 184, 365, 184, 2, blue)
		stroke(dc, 371, 178, 365, 184, 2, blue)
		stroke(dc, 371, 190, 365, 184, 2, blue)
		label(dc, 28, 126, 270, 24, "Antes de comenzar", 16, 600, navy)
		label(dc, 28, 158, 264, 34, "Ten el atajo NativeDrop en tu iPhone.", 13, 400, navy)
		label(dc, 28, 198, 260, 40, "Conecta ambos dispositivos a la misma red privada.", 13, 400, navy)
		label(dc, 28, 276, 504, 22, "Windows puede pedir permiso para acceder a la red.", 12, 400, muted)
		return
	}
	label(dc, 28, 22, 504, 32, "Vincular iPhone", 24, 600, navy)
	label(dc, 28, 58, 504, 24, "Escanea el código desde el atajo NativeDrop.", 13, 400, muted)
	// A single border marks the real scan target, not a decorative card.
	rounded(dc, rr(28, 94, 216, 216), white, line, 8)
	module := int(sc(202)) / (qr.N + 8)
	if module < 1 {
		module = 1
	}
	dim := (qr.N + 8) * module
	x := int(sc(28)) + (int(sc(216))-dim)/2
	y := int(sc(94)) + (int(sc(216))-dim)/2
	b, _, _ := gdi.NewProc("CreateSolidBrush").Call(rgb(0, 0, 0))
	for j := 0; j < qr.N; j++ {
		for i := 0; i < qr.N; i++ {
			if matrix[j][i] {
				r := rect{int32(x + (i+4)*module), int32(y + (j+4)*module), int32(x + (i+5)*module), int32(y + (j+5)*module)}
				u.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&r)), b)
			}
		}
	}
	gdi.NewProc("DeleteObject").Call(b)
	label(dc, 28, 314, 244, 24, pairingLabel, 12, 400, muted)
	label(dc, 268, 110, 264, 24, "En tu iPhone", 16, 600, navy)
	label(dc, 268, 142, 264, 20, "1. Abre NativeDrop por primera vez.", 13, 400, navy)
	label(dc, 268, 170, 264, 20, "2. Escanea el código de esta ventana.", 13, 400, navy)
	label(dc, 268, 198, 264, 38, "3. Confirma la identidad si iOS lo pide.", 13, 400, navy)
	label(dc, 268, 244, 264, 20, "No compartas el código QR.", 12, 400, muted)

}
func drawButton(d *drawItem) {
	for _, b := range buttons {
		if uint32(b.id) != d.ID {
			continue
		}
		bg := pale
		if b.id == 101 {
			bg = white
		}
		fill(d.DC, d.R, bg)
		// Flat secondary controls; reserve a filled shape for the primary action.
		color, border, fg := bg, bg, navy
		weight := 400
		if b.primary {
			color, border, fg = blue, blue, white
			weight = 600
		}
		if b.id == 101 {
			fg = blue
		}
		if d.State&1 != 0 {
			if b.primary {
				color, border = rgb(10, 79, 70), rgb(10, 79, 70)
			} else {
				color, border = rgb(230, 235, 233), rgb(230, 235, 233)
			}
		}
		rounded(d.DC, d.R, color, border, 6)
		flags := uintptr(0x25)
		tr := d.R
		if b.id == 101 || b.id == 102 {
			flags = 0x24
			tr.L += sc(4)
		}
		drawText(d.DC, tr, b.label, 13, weight, fg, flags)
		if d.State&0x10 != 0 {
			r := d.R
			r.L += sc(4)
			r.T += sc(4)
			r.R -= sc(4)
			r.B -= sc(4)
			u.NewProc("DrawFocusRect").Call(d.DC, uintptr(unsafe.Pointer(&r)))
		}
		return
	}
}
func uiProc(hwnd, message, wp, lp uintptr) uintptr {
	switch message {
	case 0x000F:
		var ps paint
		dc, _, _ := u.NewProc("BeginPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if dc != 0 {
			mem, _, _ := gdi.NewProc("CreateCompatibleDC").Call(dc)
			bmp, _, _ := gdi.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(sc(W)), uintptr(sc(H)))
			old, _, _ := gdi.NewProc("SelectObject").Call(mem, bmp)
			render(mem)
			gdi.NewProc("BitBlt").Call(dc, 0, 0, uintptr(sc(W)), uintptr(sc(H)), mem, 0, 0, 0x00CC0020)
			gdi.NewProc("SelectObject").Call(mem, old)
			gdi.NewProc("DeleteObject").Call(bmp)
			gdi.NewProc("DeleteDC").Call(mem)
		}
		u.NewProc("EndPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 0x0014:
		return 1
	case 0x002B:
		drawButton((*drawItem)(unsafe.Pointer(lp)))
		return 1
	case 0x02E0:
		dpi = int(wp & 0xffff)
		r := (*rect)(unsafe.Pointer(lp))
		u.NewProc("SetWindowPos").Call(hwnd, 0, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 0x14)
		for _, b := range buttons {
			u.NewProc("MoveWindow").Call(b.hwnd, uintptr(sc(b.x)), uintptr(sc(b.y)), uintptr(sc(b.w)), uintptr(sc(b.h)), 1)
		}
		u.NewProc("InvalidateRect").Call(hwnd, 0, 1)
		return 0
	case 0x0111:
		switch int(wp & 0xffff) {
		case 101:
			a := ptr("Confirma que la huella que muestra iOS coincide con la de este equipo antes de aceptar.\n\n" + fingerprint)
			u.NewProc("MessageBoxW").Call(hwnd, a, ptr("Verificar identidad"), 0x40)
			return 0
		case 106:
			if len(pairingPayloads) > 1 {
				if err := showPairing((pairingIndex + 1) % len(pairingPayloads)); err == nil {
					u.NewProc("InvalidateRect").Call(hwnd, 0, 1)
				}
			}
			return 0
		case 102:
			chosen = 10
		case 103:
			chosen = 0
		case 104:
			chosen = 11
		case 105:
			chosen = 20
		default:
			return 0
		}
		u.NewProc("DestroyWindow").Call(hwnd)
		return 0
	case 0x0010:
		u.NewProc("DestroyWindow").Call(hwnd)
		return 0
	case 0x0002:
		u.NewProc("PostQuitMessage").Call(0)
		return 0
	}
	r, _, _ := u.NewProc("DefWindowProcW").Call(hwnd, message, wp, lp)
	return r
}
func nativeDialog(root, payload, fp string, first, demo bool, alternatives ...string) (int, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	welcome, preview, fingerprint = first, demo, fp
	chosen = 0
	dpi = 96
	if p := u.NewProc("GetDpiForSystem"); p.Find() == nil {
		v, _, _ := p.Call()
		if v >= 96 && v <= 480 {
			dpi = int(v)
		}
	}
	if !first {
		pairingPayloads = append([]string{payload}, alternatives...)
		if err := showPairing(0); err != nil {
			return 0, err
		}
	}
	if first {
		buttons = []buttonDef{{103, 354, 361, 74, 32, "Salir", false, 0}, {105, 436, 361, 96, 32, "Comenzar", true, 0}}
	} else {
		buttons = []buttonDef{{101, 264, 268, 142, 26, "Verificar identidad", false, 0}, {102, 24, 361, 150, 32, "Iniciar con Windows", false, 0}, {104, 384, 361, 70, 32, "Detener", false, 0}, {103, 462, 361, 70, 32, "Cerrar", true, 0}}
	}
	if !first && len(pairingPayloads) > 1 {
		buttons = append(buttons, buttonDef{106, 264, 304, 218, 30, "Cambiar conexión", false, 0})
	}
	instance, _, _ := k.NewProc("GetModuleHandleW").Call(0)
	className, _ := syscall.UTF16PtrFromString("NativeDropV3")
	cursor, _, _ := u.NewProc("LoadCursorW").Call(0, 32512)
	wc := wndClass{Size: uint32(unsafe.Sizeof(wndClass{})), Proc: syscall.NewCallback(uiProc), Instance: instance, Cursor: cursor, Name: className}
	atom, _, e := u.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return 0, fmt.Errorf("RegisterClassEx: %v", e)
	}
	defer u.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(className)), instance)
	style := uintptr(0x00CA0000)
	r := rr(0, 0, W, H)
	if p := u.NewProc("AdjustWindowRectExForDpi"); p.Find() == nil {
		p.Call(uintptr(unsafe.Pointer(&r)), style, 0, 0, uintptr(dpi))
	} else {
		u.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&r)), style, 0, 0)
	}
	width, height := r.R-r.L, r.B-r.T
	sw, _, _ := u.NewProc("GetSystemMetrics").Call(0)
	sh, _, _ := u.NewProc("GetSystemMetrics").Call(1)
	x, y := (int(sw)-int(width))/2, (int(sh)-int(height))/2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	hwnd, _, e := create.Call(0, uintptr(unsafe.Pointer(className)), ptr("NativeDrop"), style, uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0, 0, instance, 0)
	if hwnd == 0 {
		return 0, fmt.Errorf("CreateWindowEx: %v", e)
	}
	for i := range buttons {
		b := &buttons[i]
		c, _, e := create.Call(0, ptr("BUTTON"), ptr(b.label), 0x5001000B, uintptr(sc(b.x)), uintptr(sc(b.y)), uintptr(sc(b.w)), uintptr(sc(b.h)), hwnd, uintptr(b.id), instance, 0)
		if c == 0 {
			u.NewProc("DestroyWindow").Call(hwnd)
			return 0, e
		}
		b.hwnd = c
	}
	u.NewProc("ShowWindow").Call(hwnd, 5)
	u.NewProc("UpdateWindow").Call(hwnd)
	u.NewProc("SetForegroundWindow").Call(hwnd)
	var m msg
	for {
		v, _, e := u.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(v) == -1 {
			return 0, e
		}
		if v == 0 {
			break
		}
		if v, _, _ := u.NewProc("IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&m))); v != 0 {
			continue
		}
		u.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
		u.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
	}
	return chosen, nil
}
