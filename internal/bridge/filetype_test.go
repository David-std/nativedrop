package bridge

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRecoveredFileName(t *testing.T) {
	now := time.Date(2026, 12, 14, 9, 30, 15, 0, time.Local)
	dir := t.TempDir()
	file := filepath.Join(dir, "data")
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"Clipboard dic 14, 2026, 2.20 a.m", []byte("%PDF-1.7"), "COPY_261214_093015.pdf"},
		{"Portapapeles 14.12", []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}, "COPY_261214_093015.png"},
		{"Clipboard 14.12.txt", []byte{0xff, 0xd8, 0xff, 0xe0}, "COPY_261214_093015.jpg"},
		{"informe.pdf", []byte("%PDF-1.7"), "informe.pdf"},
		{"informe", []byte("%PDF-1.7"), "informe.pdf"},
		{"unknown.custom", []byte{1, 2, 3}, "unknown.custom"},
		{"Clipboard 14.12", []byte{1, 2, 3}, "COPY_261214_093015"},
		{"Archivo recibido", []byte("%PDF-1.7"), "COPY_261214_093015.pdf"},
		{"COPY_", []byte("%PDF-1.7"), "COPY_261214_093015.pdf"},
		{"COPY_", []byte{1, 2, 3}, "COPY_261214_093015"},
		{"COPY.pdf", []byte("%PDF-1.7"), "COPY.pdf"},
		{"COPY_261214_093015.zip", []byte{1, 2, 3}, "COPY_261214_093015.zip"},
		{"Clipboard 14.12.pdf", []byte("%PDF-1.7"), "COPY_261214_093015.pdf"},
	} {
		if err := os.WriteFile(file, tc.data, 0600); err != nil {
			t.Fatal(err)
		}
		if got := recoveredFileNameAt(file, tc.name, now); got != tc.want {
			t.Fatalf("%q: got %q want %q", tc.name, got, tc.want)
		}
	}
	for _, tc := range []struct{ content, want string }{
		{"ordinary zip", ".zip"},
		{"application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml", ".docx"},
		{"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml", ".xlsx"},
		{"application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml", ".pptx"},
	} {
		f, err := os.Create(file)
		if err != nil {
			t.Fatal(err)
		}
		w := zip.NewWriter(f)
		x, err := w.Create("[Content_Types].xml")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = x.Write([]byte(tc.content)); err != nil {
			t.Fatal(err)
		}
		if err = w.Close(); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
		if got := recoveredFileNameAt(file, "Clipboard 14.12", now); got != "COPY_261214_093015"+tc.want {
			t.Fatalf("got %s want %s", got, tc.want)
		}
	}
}
