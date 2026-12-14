package bridge

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"testing"
)

type fakeClip struct{ text, file string }

func (c *fakeClip) SetText(s string) error { c.text, c.file = s, ""; return nil }
func (c *fakeClip) Text() (string, error)  { return c.text, nil }
func (c *fakeClip) SetFile(s string) error { c.file, c.text = s, ""; return nil }
func (c *fakeClip) File() (string, error) {
	if c.file == "" {
		return "", ErrNoFile
	}
	return c.file, nil
}
func TestTransfer(t *testing.T) {
	c := &fakeClip{}
	s := &Server{Token: "secret", Dir: t.TempDir(), Clip: c, Allow: func(net.IP) bool { return true }}
	call := func(op string, body string, code int) map[string]any {
		t.Helper()
		r := httptest.NewRequest("POST", "/v1/secret/"+op, bytes.NewBufferString(body))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s: %d %s", op, w.Code, w.Body.String())
		}
		var out map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	call("send-text", `{"text":"Hola ñ 🌎"}`, 200)
	if got := call("receive-text", "", 200)["text"]; got != "Hola ñ 🌎" {
		t.Fatal(got)
	}
	if got := call("receive", "", 200); got["kind"] != "text" || got["text"] != c.text {
		t.Fatal(got)
	}
	data := []byte{0, 1, 2, 255}
	encoded := base64.StdEncoding.EncodeToString(data)
	call("send-file", `{"name":"prueba.pdf","data":"`+encoded+`"}`, 200)
	b, e := os.ReadFile(c.file)
	if e != nil || !bytes.Equal(b, data) {
		t.Fatal(e, b)
	}
	out := call("receive-file", "", 200)
	if out["name"] != "prueba.pdf" || out["data"] != encoded {
		t.Fatal(out)
	}
	if got := call("receive", "", 200); got["kind"] != "file" || got["data"] != encoded {
		t.Fatal(got)
	}
	c.file, c.text = "", ""
	if got := call("receive", "", 200); got["kind"] != "error" || got["ok"] != false {
		t.Fatal(got)
	}
	call("send-file", `{"name":"../bad","data":"AA=="}`, 422)
	call("send-file", `{"name":"CON.txt","data":"AA=="}`, 422)
	call("send-text", `{"text":"x"} {}`, 400)
	r := httptest.NewRequest("POST", "/v1/wrong/receive-text", nil)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
	r = httptest.NewRequest("POST", "/v1/secret/ping", nil)
	r.Header.Set("Origin", "https://example.com")
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
