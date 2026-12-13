// Minimal QR encoder: fixed version 5, error correction L, byte mode, mask 0.
package qr

import (
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
)

const N = 37

func mul(x, y byte) byte {
	var z byte
	for y != 0 {
		if y&1 != 0 {
			z ^= x
		}
		hi := x & 128
		x <<= 1
		if hi != 0 {
			x ^= 0x1d
		}
		y >>= 1
	}
	return z
}
func Encode(s string) ([N][N]bool, error) {
	var m [N][N]bool
	var reserved [N][N]bool
	if len(s) > 106 {
		return m, errors.New("QR payload too long")
	}
	bits := []bool{}
	push := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, (v>>i)&1 != 0)
		}
	}
	push(4, 4)
	push(len(s), 8)
	for _, b := range []byte(s) {
		push(int(b), 8)
	}
	for i := 0; i < 4 && len(bits) < 864; i++ {
		push(0, 1)
	}
	for len(bits)%8 != 0 {
		push(0, 1)
	}
	for i := 0; len(bits) < 864; i++ {
		if i%2 == 0 {
			push(0xec, 8)
		} else {
			push(0x11, 8)
		}
	}
	data := make([]byte, 108)
	for i, b := range bits {
		if b {
			data[i/8] |= 1 << uint(7-i%8)
		}
	}
	gen := []byte{1}
	root := byte(1)
	for i := 0; i < 26; i++ {
		g := make([]byte, len(gen)+1)
		for j, v := range gen {
			g[j] ^= v
			g[j+1] ^= mul(v, root)
		}
		gen = g
		root = mul(root, 2)
	}
	rem := append(append([]byte{}, data...), make([]byte, 26)...)
	for i := 0; i < len(data); i++ {
		f := rem[i]
		for j, v := range gen {
			rem[i+j] ^= mul(v, f)
		}
	}
	all := append(data, rem[108:]...)
	set := func(x, y int, b bool) {
		if x >= 0 && y >= 0 && x < N && y < N {
			m[y][x] = b
			reserved[y][x] = true
		}
	}
	abs := func(x int) int {
		if x < 0 {
			return -x
		}
		return x
	}
	max := func(a, b int) int {
		if a > b {
			return a
		}
		return b
	}
	finder := func(cx, cy int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				d := max(abs(dx), abs(dy))
				set(cx+dx, cy+dy, d != 2 && d != 4)
			}
		}
	}
	finder(3, 3)
	finder(N-4, 3)
	finder(3, N-4)
	for i := 8; i < N-8; i++ {
		set(i, 6, i%2 == 0)
		set(6, i, i%2 == 0)
	}
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			set(30+dx, 30+dy, max(abs(dx), abs(dy)) != 1)
		}
	}
	// Format information: L=01, mask 0; BCH code precomputed as 0x77c4.
	f := 0x77c4
	bit := func(i int) bool { return f>>i&1 != 0 }
	for i := 0; i <= 5; i++ {
		set(8, i, bit(i))
	}
	set(8, 7, bit(6))
	set(8, 8, bit(7))
	set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		set(14-i, 8, bit(i))
	}
	for i := 0; i < 8; i++ {
		set(N-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		set(8, N-15+i, bit(i))
	}
	set(8, N-8, true)
	pos := 0
	up := true
	for right := N - 1; right >= 1; right -= 2 {
		if right == 6 {
			right--
		}
		for v := 0; v < N; v++ {
			y := v
			if up {
				y = N - 1 - v
			}
			for j := 0; j < 2; j++ {
				x := right - j
				if reserved[y][x] {
					continue
				}
				b := false
				if pos < len(all)*8 {
					b = all[pos/8]>>uint(7-pos%8)&1 != 0
				}
				pos++
				m[y][x] = b != ((x+y)%2 == 0)
			}
		}
		up = !up
	}
	return m, nil
}
func PNG(w io.Writer, s string) error {
	m, e := Encode(s)
	if e != nil {
		return e
	}
	const scale = 8
	im := image.NewGray(image.Rect(0, 0, (N+8)*scale, (N+8)*scale))
	for y := 0; y < im.Bounds().Dy(); y++ {
		for x := 0; x < im.Bounds().Dx(); x++ {
			v := uint8(255)
			xx, yy := x/scale-4, y/scale-4
			if xx >= 0 && xx < N && yy >= 0 && yy < N && m[yy][xx] {
				v = 0
			}
			im.SetGray(x, y, color.Gray{Y: v})
		}
	}
	return png.Encode(w, im)
}
