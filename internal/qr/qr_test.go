package qr

import (
	"bytes"
	"image/png"
	"testing"
)

func TestPNG(t *testing.T) {
	var b bytes.Buffer
	if e := PNG(&b, "http://192.168.1.20:47831/v1/0123456789abcdef0123456789abcdef"); e != nil {
		t.Fatal(e)
	}
	im, e := png.Decode(&b)
	if e != nil || im.Bounds().Dx() != 360 {
		t.Fatalf("%v %v", im, e)
	}
}
