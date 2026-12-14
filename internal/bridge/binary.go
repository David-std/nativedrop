package bridge

// The binary protocol keeps file data out of text and JSON. Only bounded metadata
// is present in the exec request; it is parsed here, never run by a shell.
import (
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

func parseFileCommand(command string) (fileCommand, bool) {
	if len(command) > 1200 {
		return fileCommand{}, false
	}
	parts := strings.Fields(command)
	if len(parts) == 0 {
		return fileCommand{}, false
	}
	c := fileCommand{operation: parts[0]}
	if c.operation == "nd-receive-info" && len(parts) == 1 {
		return c, true
	}
	if (c.operation == "nd-upload" && len(parts) != 3) ||
		(c.operation == "nd-download" && len(parts) != 2) ||
		(c.operation != "nd-upload" && c.operation != "nd-download") {
		return fileCommand{}, false
	}
	digest, err := hex.DecodeString(parts[1])
	if err != nil || len(digest) != sha256.Size {
		return fileCommand{}, false
	}
	c.digest = hex.EncodeToString(digest)
	if c.operation == "nd-upload" {
		name, err := base64.StdEncoding.Strict().DecodeString(parts[2])
		if err != nil || !utf8.Valid(name) || !ValidName(string(name)) {
			return fileCommand{}, false
		}
		c.name = string(name)
	}
	return c, true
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
	closeErr := f.Close()
	if n > MaxFileBytes {
		return jsonReply(stream, false, "El archivo supera el límite de 512 MiB.")
	}
	if err != nil || closeErr != nil {
		return jsonReply(stream, false, "Transferencia interrumpida. Inténtalo nuevamente.")
	}
	if hex.EncodeToString(h.Sum(nil)) != cmd.digest {
		return jsonReply(stream, false, "El archivo no llegó íntegro. Intenta compartirlo desde Archivos.")
	}
	s.Handler.mu.Lock()
	err = s.Handler.Clip.SetFile(path)
	s.Handler.mu.Unlock()
	if err != nil {
		return jsonReply(stream, false, "No se pudo preparar el portapapeles de Windows.")
	}
	committed = true
	return jsonReply(stream, true, "Archivo listo para pegar en Windows.")
}

func (s *SSHServer) openCopiedFile() (*os.File, os.FileInfo, error) {
	s.Handler.mu.Lock()
	path, err := s.Handler.Clip.File()
	s.Handler.mu.Unlock()
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > MaxFileBytes {
		f.Close()
		return nil, nil, errors.New("not a supported file")
	}
	return f, st, nil
}

func hashFile(f *os.File, size int64) (string, error) {
	h := sha256.New()
	n, e := io.CopyBuffer(h, io.LimitReader(f, MaxFileBytes+1), make([]byte, streamBuffer))
	if e != nil || n != size {
		return "", errors.New("file changed while reading")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *SSHServer) receiveInfo(stream *binaryStream) uint32 {
	out := map[string]any{"ok": false, "kind": "error", "message": "Copia texto o un archivo individual de hasta 512 MiB en Windows."}
	f, st, e := s.openCopiedFile()
	if e == nil {
		defer f.Close()
		digest, e := hashFile(f, st.Size())
		if e == nil {
			out = map[string]any{"ok": true, "kind": "file", "name": st.Name(), "size": st.Size(), "sha256": digest}
		}
	} else if errors.Is(e, ErrNoFile) {
		s.Handler.mu.Lock()
		text, e := s.Handler.Clip.Text()
		s.Handler.mu.Unlock()
		if e == nil && text != "" && len(text) <= MaxBytes {
			out = map[string]any{"ok": true, "kind": "text", "text": text}
		}
	}
	if json.NewEncoder(stream).Encode(out) != nil {
		return 1
	}
	return 0
}

func (s *SSHServer) download(stream *binaryStream, cmd fileCommand) uint32 {
	f, st, e := s.openCopiedFile()
	if e != nil {
		return 1
	}
	defer f.Close()
	digest, e := hashFile(f, st.Size())
	if e != nil || digest != cmd.digest {
		return 1
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return 1
	}
	n, e := io.CopyBuffer(stream, io.LimitReader(f, st.Size()), make([]byte, streamBuffer))
	if e != nil || n != st.Size() {
		return 1
	}
	return 0
}
