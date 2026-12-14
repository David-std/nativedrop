package bridge

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestBinaryCommands(t *testing.T) {
	hash := strings.Repeat("ab", 32)
	for _, name := range []string{"test.pdf", "foto ñ.jpg", "documento.docx", "video.mp4"} {
		cmd, ok := parseFileCommand("nd-upload " + hash + " " + base64.StdEncoding.EncodeToString([]byte(name)))
		if !ok || cmd.name != name || cmd.digest != hash {
			t.Fatal("valid metadata rejected", name)
		}
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		for _, quote := range []string{"", "'", string(rune(34))} {
			name := "archivo prueba.zip"
			cmd, ok := parseFileCommand("nd-upload " + quote + hash + quote + " " + quote + enc.EncodeToString([]byte(name)) + quote)
			if !ok || cmd.name != name || cmd.digest != hash {
				t.Fatal("compatible metadata rejected")
			}
			if _, ok := parseFileCommand("nd-upload " + quote + hash + quote + " " + quote + enc.EncodeToString([]byte("../outside")) + quote); ok {
				t.Fatal("unsafe name accepted")
			}
		}
	}

	for _, invalid := range []string{
		"nd-upload", "nd-download bad", "nd-download " + hash + " extra",
		"nd-upload " + hash + " " + base64.StdEncoding.EncodeToString([]byte("../outside")),
		"nd-upload " + hash + " " + base64.StdEncoding.EncodeToString([]byte("a\\b")),
		"nd-receive-info extra", "whoami", "nd-upload " + hash + " !!!",
	} {
		if _, ok := parseFileCommand(invalid); ok {
			t.Fatalf("invalid metadata accepted: %s", invalid)
		}
	}
}

type imageFakeClipboard struct {
	fakeClip
	imageData []byte
	imageErr  error
}

func (c *imageFakeClipboard) Image() ([]byte, error) {
	if c.imageErr != nil {
		return nil, c.imageErr
	}
	if len(c.imageData) == 0 {
		return nil, ErrNoImage
	}
	return c.imageData, nil
}

func TestBinaryTransfer(t *testing.T) {
	priv, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	key, e := ssh.NewSignerFromKey(priv)
	if e != nil {
		t.Fatal(e)
	}
	clip := &imageFakeClipboard{}
	handler := &Server{Token: "test-only-token", Dir: t.TempDir(), Clip: clip, Allow: func(ip net.IP) bool { return ip.IsLoopback() }}
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	server := &SSHServer{Handler: handler, Signer: key}
	go server.Serve(listener)
	addr := listener.Addr().String()
	invoke := func(command string, input []byte) ([]byte, error) {
		t.Helper()
		return SSHCall(context.Background(), addr, handler.Token, key.PublicKey(), command, input)
	}
	upload := func(name, hash string, data []byte) map[string]any {
		t.Helper()
		command := "nd-upload " + hash + " " + base64.StdEncoding.EncodeToString([]byte(name))
		reply, e := invoke(command, data)
		if e != nil {
			t.Fatal(e)
		}
		var out map[string]any
		if e = json.Unmarshal(reply, &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	digest := func(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }
	// Files above the previous 20 MiB cap, with arbitrary non-UTF-8 bytes.
	for _, size := range []int{1024, 64 << 20} {
		data := make([]byte, size)
		for i := range data {
			data[i] = byte((i*251 + 17) % 256)
		}
		hash := digest(data)
		name := "video ñ.mp4"
		start := time.Now()
		if reply := upload(name, hash, data); reply["ok"] != true {
			t.Fatal(reply)
		}
		elapsed := time.Since(start)
		t.Logf("upload %d bytes in %v", size, elapsed)
		stored, e := os.ReadFile(clip.file)
		if e != nil || !bytes.Equal(stored, data) {
			t.Fatal("stored bytes differ", e)
		}
		if filepath.Base(clip.file) != name {
			t.Fatal("filename changed")
		}
		info, e := invoke("nd-receive-info", nil)
		if e != nil {
			t.Fatal(e)
		}
		var meta map[string]any
		if e = json.Unmarshal(info, &meta); e != nil {
			t.Fatal(e)
		}
		if meta["kind"] != "file" || meta["name"] != name || meta["sha256"] != hash || meta["size"] != float64(size) {
			t.Fatal(meta)
		}
		start = time.Now()
		downloaded, e := invoke("nd-download "+hash, nil)
		if e != nil || !bytes.Equal(downloaded, data) {
			t.Fatal("download differs", e)
		}
		t.Logf("download %d bytes in %v", size, time.Since(start))
		// An incorrect digest must not alter the clipboard or retain a partial file.
		previous := clip.file
		before, e := os.ReadDir(handler.Dir)
		if e != nil {
			t.Fatal(e)
		}
		if reply := upload("invalid.pdf", strings.Repeat("0", 64), []byte{1, 2, 3}); reply["ok"] != false {
			t.Fatal("integrity error not reported")
		}
		after, e := os.ReadDir(handler.Dir)
		if e != nil || len(before) != len(after) || clip.file != previous {
			t.Fatal("failed upload committed")
		}
		if _, e := invoke("nd-download "+strings.Repeat("0", 64), nil); e == nil {
			t.Fatal("download with mismatched digest succeeded")
		}
	}
	clip.SetText("hola")
	out, e := invoke("nd-receive-info", nil)
	if e != nil {
		t.Fatal(e)
	}
	var info map[string]any
	if e = json.Unmarshal(out, &info); e != nil || info["kind"] != "text" || info["text"] != "hola" {
		t.Fatal(info, e)
	}
	// A real PNG from a native clipboard is preferred to text.
	var pngData bytes.Buffer
	im := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	im.SetNRGBA(1, 1, color.NRGBA{R: 12, G: 34, B: 56, A: 78})
	if e = png.Encode(&pngData, im); e != nil {
		t.Fatal(e)
	}
	clip.imageData = pngData.Bytes()
	out, e = invoke("nd-receive-info", nil)
	if e != nil {
		t.Fatal(e)
	}
	info = map[string]any{}
	if e = json.Unmarshal(out, &info); e != nil || info["kind"] != "file" || info["name"] != "Imagen.png" || info["sha256"] != digest(clip.imageData) || info["size"] != float64(len(clip.imageData)) {
		t.Fatal(info, e)
	}
	data, e := invoke("nd-download "+digest(clip.imageData), nil)
	if e != nil || !bytes.Equal(data, clip.imageData) {
		t.Fatal("image download differs", e)
	}
	if _, e = invoke("nd-download "+strings.Repeat("0", 64), nil); e == nil {
		t.Fatal("wrong image digest accepted")
	}
	// If the clipboard changed, the old image is not silently downloaded.
	clip.imageData = nil
	if _, e = invoke("nd-download "+digest(pngData.Bytes()), nil); e == nil {
		t.Fatal("stale image accepted")
	}
	// A real file selection still takes priority over an image.
	file := filepath.Join(t.TempDir(), "original.pdf")
	payload := []byte("%PDF-1.7 test")
	if e = os.WriteFile(file, payload, 0600); e != nil {
		t.Fatal(e)
	}
	if e = clip.SetFile(file); e != nil {
		t.Fatal(e)
	}
	clip.imageData = pngData.Bytes()
	out, e = invoke("nd-receive-info", nil)
	info = map[string]any{}
	if e != nil || json.Unmarshal(out, &info) != nil || info["name"] != "original.pdf" || info["sha256"] != digest(payload) {
		t.Fatal(info, e)
	}
	data, e = invoke("nd-download "+digest(payload), nil)
	if e != nil || !bytes.Equal(data, payload) {
		t.Fatal("file download differs", e)
	}
	// Distinguish unavailable file, directory, and an unreadable image.
	for _, tc := range []struct{ path, contains string }{
		{filepath.Join(t.TempDir(), "missing.pdf"), "No se pudo abrir"},
		{t.TempDir(), "no una carpeta"},
	} {
		if e = clip.SetFile(tc.path); e != nil {
			t.Fatal(e)
		}
		out, e = invoke("nd-receive-info", nil)
		info = map[string]any{}
		if e != nil || json.Unmarshal(out, &info) != nil || info["kind"] != "error" || !strings.Contains(fmt.Sprint(info["message"]), tc.contains) {
			t.Fatal(info, e)
		}
	}
	clip.SetText("hola")
	clip.imageData = nil
	clip.imageErr = errors.New("image unreadable")
	out, e = invoke("nd-receive-info", nil)
	info = map[string]any{}
	if e != nil || json.Unmarshal(out, &info) != nil || info["kind"] != "error" || info["message"] != "No se pudo leer la imagen copiada." {
		t.Fatal(info, e)
	}

}

func TestWindowsFileName(t *testing.T) {
	for original, want := range map[string]string{
		"Report: final.pdf": "Report_ final.pdf",
		"a?.zip":            "a_.zip",
		".hidden.pdf":       "hidden.pdf",
		"test.pdf. ":        "test.pdf",
		"CON.txt":           "_CON.txt",
		"normal.pdf":        "normal.pdf",
	} {
		got, ok := windowsFileName(original)
		if !ok || got != want || !ValidName(got) {
			t.Fatalf("normalize %q = %q, %v; want %q", original, got, ok, want)
		}
	}
	for _, original := range []string{"../a.pdf", "a\\b.pdf", "..", ".", "", "a" + string(rune(0)) + ".pdf"} {
		if _, ok := windowsFileName(original); ok {
			t.Fatalf("unsafe name accepted: %q", original)
		}
	}
}
