//go:build windows

package main

import (
	"errors"
	"fmt"
	"nativedrop/internal/bridge"
	"runtime"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var u = syscall.NewLazyDLL("user32.dll")
var k = syscall.NewLazyDLL("kernel32.dll")
var sh = syscall.NewLazyDLL("shell32.dll")
var open = u.NewProc("OpenClipboard")
var closeClip = u.NewProc("CloseClipboard")
var empty = u.NewProc("EmptyClipboard")
var set = u.NewProc("SetClipboardData")
var get = u.NewProc("GetClipboardData")
var alloc = k.NewProc("GlobalAlloc")
var lock = k.NewProc("GlobalLock")
var unlock = k.NewProc("GlobalUnlock")
var free = k.NewProc("GlobalFree")
var size = k.NewProc("GlobalSize")
var drag = sh.NewProc("DragQueryFileW")
var create = u.NewProc("CreateWindowExW")
var destroy = u.NewProc("DestroyWindow")

type winClip struct{}

func withClip(f func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cl, _ := syscall.UTF16PtrFromString("STATIC")
	hw, _, _ := create.Call(0, uintptr(unsafe.Pointer(cl)), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if hw == 0 {
		return errors.New("clipboard window unavailable")
	}
	defer destroy.Call(hw)
	for i := 0; i < 15; i++ {
		v, _, _ := open.Call(hw)
		if v != 0 {
			defer closeClip.Call()
			return f()
		}
		time.Sleep(70 * time.Millisecond)
	}
	return errors.New("clipboard busy")
}
func writeClip(format uintptr, b []byte) error {
	return withClip(func() error {
		h, _, _ := alloc.Call(2, uintptr(len(b)))
		if h == 0 {
			return errors.New("allocation failed")
		}
		owned := true
		defer func() {
			if owned {
				free.Call(h)
			}
		}()
		p, _, _ := lock.Call(h)
		if p == 0 {
			return errors.New("lock failed")
		}
		copy(unsafe.Slice((*byte)(unsafe.Pointer(p)), len(b)), b)
		unlock.Call(h)
		v, _, _ := empty.Call()
		if v == 0 {
			return errors.New("empty failed")
		}
		v, _, _ = set.Call(format, h)
		if v == 0 {
			return errors.New("set failed")
		}
		owned = false
		return nil
	})
}
func wide(s string) []byte {
	a := utf16.Encode([]rune(s))
	a = append(a, 0)
	b := make([]byte, len(a)*2)
	for i, v := range a {
		b[2*i] = byte(v)
		b[2*i+1] = byte(v >> 8)
	}
	return b
}
func (winClip) SetText(s string) error { return writeClip(13, wide(s)) }
func (winClip) Text() (s string, e error) {
	e = withClip(func() error {
		h, _, _ := get.Call(13)
		if h == 0 {
			return errors.New("no text")
		}
		n, _, _ := size.Call(h)
		if n == 0 || n > 42<<20 {
			return errors.New("text size invalid")
		}
		p, _, _ := lock.Call(h)
		if p == 0 {
			return errors.New("lock failed")
		}
		defer unlock.Call(h)
		s = syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(p)), int(n/2)))
		return nil
	})
	return
}
func (winClip) SetFile(p string) error {
	b := make([]byte, 20)
	b[0] = 20
	b[16] = 1
	b = append(b, wide(p)...)
	b = append(b, 0, 0)
	return writeClip(15, b)
}
func (winClip) File() (p string, e error) {
	e = withClip(func() error {
		h, _, _ := get.Call(15)
		if h == 0 {
			return bridge.ErrNoFile
		}
		n, _, _ := drag.Call(h, 0xffffffff, 0, 0)
		if n != 1 {
			return fmt.Errorf("copy exactly one file")
		}
		l, _, _ := drag.Call(h, 0, 0, 0)
		if l == 0 || l > 32767 {
			return errors.New("invalid path")
		}
		b := make([]uint16, l+1)
		v, _, _ := drag.Call(h, 0, uintptr(unsafe.Pointer(&b[0])), l+1)
		if v == 0 {
			return errors.New("path unavailable")
		}
		p = syscall.UTF16ToString(b)
		return nil
	})
	return
}
