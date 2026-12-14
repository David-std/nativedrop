package bridge

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveredFileName(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "data")
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"Clipboard dic 14, 2026, 2.20 a.m", []byte("%PDF-1.7"), "Archivo recibido.pdf"},
		{"Portapapeles 14.12", []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}, "Archivo recibido.png"},
		{"Clipboard 14.12.txt", []byte{0xff, 0xd8, 0xff, 0xe0}, "Archivo recibido.jpg"},
		{"informe.pdf", []byte("%PDF-1.7"), "informe.pdf"},
		{"informe", []byte("%PDF-1.7"), "informe.pdf"},
		{"unknown.custom", []byte{1, 2, 3}, "unknown.custom"},
		{"Clipboard 14.12", []byte{1, 2, 3}, "Clipboard 14.12"},
	} {
		if err := os.WriteFile(file, tc.data, 0600); err != nil {
			t.Fatal(err)
		}
		if got := recoveredFileName(file, tc.name); got != tc.want {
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
		if got := recoveredFileName(file, "Clipboard 14.12"); got != "Archivo recibido"+tc.want {
			t.Fatalf("got %s want %s", got, tc.want)
		}
	}
}
