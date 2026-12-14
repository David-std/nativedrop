//go:build windows

package main

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"nativedrop/internal/bridge"
	"os"
	"testing"
)

func TestClipboardPNGLength(t *testing.T) {
	var b bytes.Buffer
	if e := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 3, 4))); e != nil {
		t.Fatal(e)
	}
	data := b.Bytes()
	padded := append(bytes.Clone(data), 0, 0, 0, 0)
	if n, e := clipboardPNGLength(padded); e != nil || n != len(data) {
		t.Fatal(n, e)
	}
	if _, e := clipboardPNGLength(data[:len(data)-1]); e == nil {
		t.Fatal("truncated PNG accepted")
	}
	if _, e := clipboardPNGLength([]byte("bad")); e == nil {
		t.Fatal("invalid signature accepted")
	}
}

// Opt-in and read-only: no clipboard mutation, no contents or filenames logged.
func TestLiveClipboardImage(t *testing.T) {
	if os.Getenv("NATIVEDROP_TEST_LIVE_CLIPBOARD") != "1" {
		t.Skip("manual read-only clipboard test")
	}
	data, e := (winClip{}).Image()
	if errors.Is(e, bridge.ErrNoImage) {
		t.Skip("no image currently copied")
	}
	if e != nil {
		t.Fatal(e)
	}
	cfg, e := png.DecodeConfig(bytes.NewReader(data))
	if e != nil || cfg.Width < 1 || cfg.Height < 1 {
		t.Fatal("invalid clipboard image", e)
	}
	t.Logf("Windows native clipboard PNG read succeeded: %d bytes", len(data))
}
