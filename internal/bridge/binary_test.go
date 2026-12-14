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

func TestBinaryTransfer(t *testing.T) {
	priv, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	key, e := ssh.NewSignerFromKey(priv)
	if e != nil {
		t.Fatal(e)
	}
	clip := &fakeClip{}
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
