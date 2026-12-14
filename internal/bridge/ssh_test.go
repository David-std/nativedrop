package bridge

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"golang.org/x/crypto/ssh"
	"net"
	"testing"
)

func TestRestrictedSSH(t *testing.T) {
	makeKey := func() ssh.Signer {
		k, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		s, e := ssh.NewSignerFromKey(k)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	key := makeKey()
	clip := &fakeClip{}
	h := &Server{Token: "test-only-token", Dir: t.TempDir(), Clip: clip, Allow: func(ip net.IP) bool { return ip.IsLoopback() }}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	srv := &SSHServer{Handler: h, Signer: key}
	go srv.Serve(l)
	addr := l.Addr().String()
	call := func(op, input string) map[string]any {
		t.Helper()
		b, e := SSHCall(context.Background(), addr, h.Token, key.PublicKey(), op, []byte(input))
		if e != nil {
			t.Fatal(e)
		}
		var m map[string]any
		if e = json.Unmarshal(b, &m); e != nil {
			t.Fatal(e)
		}
		if m["ok"] != true {
			t.Fatal(m)
		}
		return m
	}
	call("nd-ping", "")
	call("nd-send-text", "Hola ñ 🌎\nNativeDrop")
	if got := call("nd-receive-text", "")["text"]; got != "Hola ñ 🌎\nNativeDrop" {
		t.Fatal(got)
	}
	if got := call("nd-receive", ""); got["kind"] != "text" || got["text"] != "Hola ñ 🌎\nNativeDrop" {
		t.Fatal(got)
	}
	data := base64.StdEncoding.EncodeToString([]byte{0, 1, 2, 255})
	call("nd-send-file", "demo.bin\n"+data)
	if got := call("nd-receive-file", "")["data"]; got != data {
		t.Fatal(got)
	}
	if got := call("nd-receive", ""); got["kind"] != "file" || got["data"] != data {
		t.Fatal(got)
	}
	for _, name := range []string{"documento.pdf", "documento.docx", "imagen.png", "video.mp4"} {
		raw := make([]byte, 1<<20)
		for i := range raw {
			raw[i] = byte(i % 251)
		}
		encoded := base64.StdEncoding.EncodeToString(raw)
		call("nd-send-file", name+"\n"+encoded)
		got := call("nd-receive", "")
		if got["kind"] != "file" || got["name"] != name || got["data"] != encoded {
			t.Fatalf("file round trip failed: %s", name)
		}
	}
	b, err := SSHCall(context.Background(), addr, h.Token, key.PublicKey(), "nd-send-file", []byte("invalid.bin\n!!!"))
	if err != nil {
		t.Fatal("handled error surfaced as SSH failure", err)
	}
	var rejected map[string]any
	if json.Unmarshal(b, &rejected) != nil || rejected["ok"] != false {
		t.Fatal("expected structured rejection")
	}

	if _, e = SSHCall(context.Background(), addr, "wrong", key.PublicKey(), "nd-ping", nil); e == nil {
		t.Fatal("wrong password accepted")
	}
	if _, e = SSHCall(context.Background(), addr, h.Token, makeKey().PublicKey(), "nd-ping", nil); e == nil {
		t.Fatal("wrong host key accepted")
	}
	if _, e = SSHCall(context.Background(), addr, h.Token, key.PublicKey(), "whoami", nil); e == nil {
		t.Fatal("arbitrary command accepted")
	}
	c, e := ssh.Dial("tcp", addr, &ssh.ClientConfig{User: SSHUser, Auth: []ssh.AuthMethod{ssh.Password(h.Token)}, HostKeyCallback: ssh.FixedHostKey(key.PublicKey())})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if f, e := c.Dial("tcp", "127.0.0.1:80"); e == nil {
		f.Close()
		t.Fatal("forwarding accepted")
	}
	ses, e := c.NewSession()
	if e != nil {
		t.Fatal(e)
	}
	defer ses.Close()
	if e = ses.Shell(); e == nil {
		t.Fatal("shell accepted")
	}
}
