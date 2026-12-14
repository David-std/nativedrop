package bridge

// The binary protocol keeps file data out of text and JSON. Only bounded metadata
// is present in the exec request; it is parsed here, never run by a shell.
import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"
)

const MaxFileBytes int64 = 512 << 20
const streamBuffer = 256 << 10
const streamIdle = 60 * time.Second
const streamLimit = 15 * time.Minute

type fileCommand struct {
	operation string
	digest    string
	name      string
}

// Shortcuts may quote interpolated script fields. Remove only one balanced
// pair of quotes; all decoded metadata must still pass the same validation.
func metadataToken(v string) string {
	if len(v) >= 2 && ((v[0] == 39 && v[len(v)-1] == 39) || (v[0] == 34 && v[len(v)-1] == 34)) {
		return v[1 : len(v)-1]
	}
	return v
}

func decodeFileName(token string) ([]byte, error) {
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if decoded, err := encoding.Strict().DecodeString(metadataToken(token)); err == nil {
			return decoded, nil
		}
	}
	return nil, errors.New("filename encoding")
}

func parseFileCommand(command string) (fileCommand, bool) {
	c, reason := inspectFileCommand(command)
	return c, reason == ""
}

// The diagnostic reason contains lengths and validation categories only.
// Adapt an individual file name to Windows without interpreting it as a path.
func windowsFileName(name string) (string, bool) {
	if name == "" || strings.ContainsAny(name, "/\\") ||
		strings.IndexFunc(name, func(r rune) bool { return r < 32 }) >= 0 {
		return "", false
	}
	if name == "." || name == ".." {
		return "", false
	}
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune("<>:\"|?*", r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, ". ")
	if name == "" {
		return "", false
	}
	if reserved.MatchString(name) {
		name = "_" + name
	}
	if !ValidName(name) {
		return "", false
	}
	return name, true
}

func inspectFileCommand(command string) (fileCommand, string) {
	if len(command) > 1200 {
		return fileCommand{}, "metadata too long"
	}
	parts := strings.Fields(command)
	if len(parts) == 0 {
		return fileCommand{}, "empty command"
	}
	c := fileCommand{operation: parts[0]}
	if c.operation == "nd-receive-info" && len(parts) == 1 {
		return c, ""
	}
	if (c.operation == "nd-upload" && len(parts) != 3) ||
		(c.operation == "nd-download" && len(parts) != 2) ||
		(c.operation != "nd-upload" && c.operation != "nd-download") {
		return fileCommand{}, "command or field count"
	}
	token := metadataToken(parts[1])
	digest, err := hex.DecodeString(token)
	if err != nil || len(digest) != sha256.Size {
		return fileCommand{}, fmt.Sprintf("digest format: token_bytes=%d decoded_bytes=%d hex_ok=%t", len(token), len(digest), err == nil)
	}
	c.digest = hex.EncodeToString(digest)
	if c.operation == "nd-upload" {
		name, err := decodeFileName(parts[2])
		if err != nil {
			return fileCommand{}, fmt.Sprintf("filename encoding: token_bytes=%d", len(parts[2]))
		}
		if !utf8.Valid(name) {
			return fileCommand{}, fmt.Sprintf("filename is not UTF-8: decoded_bytes=%d", len(name))
		}
		clean, ok := windowsFileName(string(name))
		if !ok {
			return fileCommand{}, fmt.Sprintf("filename rejected: decoded_bytes=%d", len(name))
		}
		c.name = clean
	}
	return c, ""
}

// Each successful chunk renews the idle deadline, but never the hard limit.
type binaryStream struct {
	channel ssh.Channel
	conn    net.Conn
	end     time.Time
	bytes   int64
}

func (b *binaryStream) refresh() {
	deadline := time.Now().Add(streamIdle)
	if deadline.After(b.end) {
		deadline = b.end
	}
	_ = b.conn.SetDeadline(deadline)
}
func (b *binaryStream) Read(p []byte) (int, error) {
	b.refresh()
	n, e := b.channel.Read(p)
	b.bytes += int64(n)
	return n, e
}
func (b *binaryStream) Write(p []byte) (int, error) {
	b.refresh()
	n, e := b.channel.Write(p)
	b.bytes += int64(n)
	return n, e
}
func jsonReply(w io.Writer, ok bool, msg string) uint32 {
	if json.NewEncoder(w).Encode(map[string]any{"ok": ok, "message": msg}) != nil {
		return 1
	}
	return 0
}

func (s *SSHServer) fileCommand(ch ssh.Channel, c net.Conn, cmd fileCommand) uint32 {
	stream := &binaryStream{channel: ch, conn: c, end: time.Now().Add(streamLimit)}
	start := time.Now()
	var status uint32
	switch cmd.operation {
	case "nd-upload":
		status = s.upload(stream, cmd)
	case "nd-receive-info":
		status = s.receiveInfo(stream)
	case "nd-download":
		status = s.download(stream, cmd)
	default:
		return 1
	}
	if s.Report != nil {
		s.Report(fmt.Sprintf("binary transfer: %s wire_bytes=%d elapsed_ms=%d status=%d", cmd.operation, stream.bytes, time.Since(start).Milliseconds(), status))
	}
	return status
}

func (s *SSHServer) upload(stream *binaryStream, cmd fileCommand) uint32 {
	dir, err := os.MkdirTemp(s.Handler.Dir, "file-")
	if err != nil {
		return jsonReply(stream, false, "No se pudo preparar espacio en Windows.")
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.RemoveAll(dir)
		}
	}()
	path := filepath.Join(dir, cmd.name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return jsonReply(stream, false, "No se pudo crear el archivo en Windows.")
	}
	h := sha256.New()
	// One small reusable buffer regardless of file size.
	limited := &io.LimitedReader{R: stream, N: MaxFileBytes + 1}
	n, err := io.CopyBuffer(io.MultiWriter(f, h), limited, make([]byte, streamBuffer))
	if s.Report != nil {
		s.Report(fmt.Sprintf("Binary input bytes=%d read_ok=%t", n, err == nil))
	}
	closeErr := f.Close()
	if n > MaxFileBytes {
		return jsonReply(stream, false, "El archivo supera el límite de 512 MiB.")
	}
	if err != nil || closeErr != nil {
		return jsonReply(stream, false, "Transferencia interrumpida. Inténtalo nuevamente.")
	}
	if hex.EncodeToString(h.Sum(nil)) != cmd.digest {
		if s.Report != nil {
			s.Report("Binary integrity mismatch")
		}
		return jsonReply(stream, false, "El archivo no llegó íntegro. Intenta compartirlo desde Archivos.")
	}
	// Clipboard providers sometimes discard the original filename. Infer a
	// supported extension from the verified bytes, not the transient name.
	if name := recoveredFileName(path, cmd.name); name != cmd.name {
		renamed := filepath.Join(dir, name)
		if err = os.Rename(path, renamed); err != nil {
			return jsonReply(stream, false, "No se pudo preparar el nombre del archivo.")
		}
		path = renamed
	}
	s.Handler.mu.Lock()
	err = s.Handler.Clip.SetFile(path)
	if s.Report != nil {
		s.Report(fmt.Sprintf("Binary clipboard write_ok=%t", err == nil))
		if err == nil {
			readback, readErr := s.Handler.Clip.File()
			s.Report(fmt.Sprintf("Binary clipboard readback_ok=%t", readErr == nil && readback == path))
		}
	}
	s.Handler.mu.Unlock()
	if err != nil {
		return jsonReply(stream, false, "No se pudo preparar el portapapeles de Windows.")
	}
	committed = true
	return jsonReply(stream, true, "Archivo listo para pegar en Windows.")
}

// Images are optional clipboard capabilities, separate from Explorer file paths.
type imageClipboard interface {
	Image() ([]byte, error)
}
type copiedContent struct {
	io.ReadSeekCloser
	name string
	size int64
}
type imageReader struct{ *bytes.Reader }

func (imageReader) Close() error { return nil }

var errUnreadableFile = errors.New("copied file unavailable")
var errNotRegularFile = errors.New("copied item not a regular file")
var errFileTooLarge = errors.New("copied file too large")
var errUnreadableImage = errors.New("copied image unavailable")

func (s *SSHServer) openCopiedContent() (copiedContent, error) {
	s.Handler.mu.Lock()
	path, err := s.Handler.Clip.File()
	if errors.Is(err, ErrNoFile) {
		if clip, ok := s.Handler.Clip.(imageClipboard); ok {
			data, e := clip.Image()
			s.Handler.mu.Unlock()
			if errors.Is(e, ErrNoImage) {
				return copiedContent{}, ErrNoFile
			}
			if e != nil {
				return copiedContent{}, errUnreadableImage
			}
			if len(data) == 0 || int64(len(data)) > MaxFileBytes {
				return copiedContent{}, errUnreadableImage
			}
			return copiedContent{imageReader{bytes.NewReader(data)}, "Imagen.png", int64(len(data))}, nil
		}
	}
	s.Handler.mu.Unlock()
	if err != nil {
		return copiedContent{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return copiedContent{}, errUnreadableFile
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return copiedContent{}, errUnreadableFile
	}
	if !st.Mode().IsRegular() {
		f.Close()
		return copiedContent{}, errNotRegularFile
	}
	if st.Size() > MaxFileBytes {
		f.Close()
		return copiedContent{}, errFileTooLarge
	}
	return copiedContent{f, st.Name(), st.Size()}, nil
}

func hashFile(f io.Reader, size int64) (string, error) {
	h := sha256.New()
	n, e := io.CopyBuffer(h, io.LimitReader(f, MaxFileBytes+1), make([]byte, streamBuffer))
	if e != nil || n != size {
		return "", errors.New("file changed while reading")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *SSHServer) receiveInfo(stream *binaryStream) uint32 {
	out := map[string]any{"ok": false, "kind": "error", "message": "No se detectó texto, una imagen ni un archivo para recibir."}
	content, e := s.openCopiedContent()
	if e == nil {
		defer content.Close()
		digest, e := hashFile(content, content.size)
		if e == nil {
			out = map[string]any{"ok": true, "kind": "file", "name": content.name, "size": content.size, "sha256": digest}
		} else {
			out["message"] = "No se pudo leer el archivo completo. Vuelve a copiarlo."
		}
	} else if errors.Is(e, ErrNoFile) {
		s.Handler.mu.Lock()
		text, e := s.Handler.Clip.Text()
		s.Handler.mu.Unlock()
		if e == nil && text != "" {
			if len(text) <= MaxBytes {
				out = map[string]any{"ok": true, "kind": "text", "text": text}
			} else {
				out["message"] = "El texto copiado supera el límite permitido."
			}
		}
	} else {
		switch {
		case errors.Is(e, ErrMultipleFiles):
			out["message"] = "Copia un solo archivo a la vez."
		case errors.Is(e, errUnreadableFile):
			out["message"] = "No se pudo abrir el archivo copiado. Comprueba que esté disponible en Windows."
		case errors.Is(e, errNotRegularFile):
			out["message"] = "Copia un archivo, no una carpeta."
		case errors.Is(e, errFileTooLarge):
			out["message"] = "El archivo supera el límite actual de 512 MiB."
		case errors.Is(e, errUnreadableImage):
			out["message"] = "No se pudo leer la imagen copiada."
		default:
			out["message"] = "No se pudo acceder al portapapeles de Windows. Inténtalo nuevamente."
		}
	}
	if s.Report != nil {
		s.Report(fmt.Sprintf("Receive clipboard kind=%v ok=%v", out["kind"], out["ok"]))
	}
	if json.NewEncoder(stream).Encode(out) != nil {
		return 1
	}
	return 0
}

func (s *SSHServer) download(stream *binaryStream, cmd fileCommand) uint32 {
	content, e := s.openCopiedContent()
	if e != nil {
		return 1
	}
	defer content.Close()
	digest, e := hashFile(content, content.size)
	if e != nil || digest != cmd.digest {
		return 1
	}
	if _, e = content.Seek(0, io.SeekStart); e != nil {
		return 1
	}
	n, e := io.CopyBuffer(stream, io.LimitReader(content, content.size), make([]byte, streamBuffer))
	if e != nil || n != content.size {
		return 1
	}
	return 0
}
