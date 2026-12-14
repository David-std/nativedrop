package bridge

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

const MaxBytes = 20 << 20
const Port = 47831

// ErrNoFile distinguishes absent file data from an invalid file selection.
var ErrNoFile = errors.New("no copied file")
var ErrNoImage = errors.New("no copied image")
var ErrMultipleFiles = errors.New("copy exactly one file")

type Clipboard interface {
	SetText(string) error
	Text() (string, error)
	SetFile(string) error
	File() (string, error)
}
type Server struct {
	Token string
	Dir   string
	Clip  Clipboard
	Allow func(net.IP) bool
	mu    sync.Mutex
}
type request struct {
	Text string `json:"text"`
	Name string `json:"name"`
	Data string `json:"data"`
}

func Token() (string, error) {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		return "", e
	}
	return hex.EncodeToString(b), nil
}

var reserved = regexp.MustCompile(`(?i)^(CON|PRN|AUX|NUL|COM[1-9¹²³]|LPT[1-9¹²³]|CONIN\$|CONOUT\$)(\.|$)`)

func ValidName(n string) bool {
	return n != "" && len([]rune(n)) <= 180 && !strings.ContainsAny(n, "<>:\"/\\|?*\x00") && !strings.HasPrefix(n, ".") && !strings.HasSuffix(n, ".") && !strings.HasSuffix(n, " ") && !reserved.MatchString(n) && strings.IndexFunc(n, func(r rune) bool { return r < 32 }) < 0
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(code int, msg string) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "message": msg})
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || s.Allow == nil || !s.Allow(net.ParseIP(host)) || r.Header.Get("Origin") != "" {
		fail(403, "Red no permitida")
		return
	}
	if r.Method != http.MethodPost {
		fail(405, "Solo POST")
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 3 || parts[0] != "v1" || subtle.ConstantTimeCompare([]byte(parts[1]), []byte(s.Token)) != 1 {
		fail(401, "Emparejamiento incorrecto")
		return
	}
	op := parts[2]
	var q request
	if op == "send-text" || op == "send-file" {
		r.Body = http.MaxBytesReader(w, r.Body, MaxBytes*2)
		d := json.NewDecoder(r.Body)
		d.DisallowUnknownFields()
		if e := d.Decode(&q); e != nil {
			fail(400, "Solicitud inválida o demasiado grande")
			return
		}
		if e := d.Decode(new(any)); e != io.EOF {
			fail(400, "JSON inválido")
			return
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]any{"ok": true}
	var e error
	var copiedPath string
	automatic := op == "receive"
	if automatic {
		copiedPath, e = s.Clip.File()
		if errors.Is(e, ErrNoFile) {
			op, e = "receive-text", nil
			out["kind"] = "text"
		} else {
			op = "receive-file"
			out["kind"] = "file"
		}
	}
	switch op {
	case "ping":
		out["message"] = "NativeDrop conectado"
	case "send-text":
		if len(q.Text) == 0 || len(q.Text) > MaxBytes || strings.ContainsRune(q.Text, 0) {
			e = errors.New("Texto vacío o demasiado grande")
		} else {
			e = s.Clip.SetText(q.Text)
		}
		out["message"] = "Texto listo para pegar en Windows"
	case "receive-text":
		var t string
		t, e = s.Clip.Text()
		if e == nil && (t == "" || len(t) > MaxBytes) {
			e = errors.New("No hay texto compatible")
		}
		out["text"] = t
	case "send-file":
		if !ValidName(q.Name) {
			e = errors.New("Nombre de archivo no compatible")
			break
		}
		if len(q.Data) > base64.StdEncoding.EncodedLen(MaxBytes) {
			e = errors.New("Máximo 20 MiB")
			break
		}
		var data []byte
		data, e = base64.StdEncoding.DecodeString(q.Data)
		if e != nil || len(data) > MaxBytes {
			e = errors.New("Archivo inválido o demasiado grande")
			break
		}
		var dir string
		dir, e = os.MkdirTemp(s.Dir, "file-")
		if e != nil {
			break
		}
		p := filepath.Join(dir, q.Name)
		if e = os.WriteFile(p, data, 0600); e == nil {
			e = s.Clip.SetFile(p)
		}
		if e != nil {
			_ = os.RemoveAll(dir)
		}
		out["message"] = "Archivo listo para Ctrl+V en el Explorador"
	case "receive-file":
		p := copiedPath
		if !automatic {
			p, e = s.Clip.File()
		}
		if e != nil {
			break
		}
		var f *os.File
		f, e = os.Open(p)
		if e != nil {
			break
		}
		defer f.Close()
		var st os.FileInfo
		st, e = f.Stat()
		if e != nil {
			break
		}
		if !st.Mode().IsRegular() || st.Size() > MaxBytes {
			e = errors.New("Copia un archivo regular de hasta 20 MiB")
			break
		}
		var b []byte
		b, e = io.ReadAll(io.LimitReader(f, MaxBytes+1))
		if e != nil {
			break
		}
		if len(b) > MaxBytes {
			e = errors.New("Máximo 20 MiB")
			break
		}
		out["name"] = filepath.Base(p)
		out["data"] = base64.StdEncoding.EncodeToString(b)
	default:
		fail(404, "Operación desconocida")
		return
	}
	if e != nil {
		if automatic {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "kind": "error", "message": "Copia texto o un archivo individual de hasta 20 MiB en Windows."})
		} else {
			fail(422, "No se pudo completar la operación. Revisa el portapapeles y el límite de 20 MiB.")
		}
		return
	}
	_ = json.NewEncoder(w).Encode(out)
}
