//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"nativedrop/internal/bridge"
	"nativedrop/internal/qr"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const app = "NativeDrop"

func main() {
	if e := run(); e != nil {
		if len(os.Args) == 1 {
			message(e.Error())
		}
		os.Exit(1)
	}
}
func message(s string) {
	a, _ := syscall.UTF16PtrFromString(s)
	b, _ := syscall.UTF16PtrFromString(app)
	u.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)), 0x10)
}
func confirm() bool {
	a, _ := syscall.UTF16PtrFromString("Instalar NativeDrop para tu usuario?\n\nPermite copiar y pegar entre tu iPhone y esta PC por red local. Es una version alpha: HTTP no cifrado. Usala solo en tu red privada de confianza.\n\nNo requiere cuenta ni permisos de administrador. Windows puede pedir permiso de firewall. Marca solo Redes privadas.")
	b, _ := syscall.UTF16PtrFromString(app)
	r, _, _ := u.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)), 0x124)
	return r == 6
}
func cmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}
func addresses() ([]*net.IPNet, net.IP) {
	var nets []*net.IPNet
	var preferred net.IP
	if c, e := net.Dial("udp4", "192.0.2.1:9"); e == nil {
		preferred = c.LocalAddr().(*net.UDPAddr).IP
		c.Close()
	}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			n, ok := a.(*net.IPNet)
			if ok && n.IP.To4() != nil && n.IP.IsPrivate() {
				nets = append(nets, n)
			}
		}
	}
	for _, n := range nets {
		if n.IP.Equal(preferred) {
			return nets, n.IP
		}
	}
	if len(nets) > 0 {
		return nets, nets[0].IP
	}
	return nets, nil
}
func allowed(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	if !ip.IsPrivate() || ip.To4() == nil {
		return false
	}
	ns, _ := addresses()
	for _, n := range ns {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
func config(root string) (string, error) {
	p := filepath.Join(root, "pair.key")
	if b, e := os.ReadFile(p); e == nil && len(b) == 32 {
		return string(b), nil
	}
	t, e := bridge.Token()
	if e != nil {
		return "", e
	}
	f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	defer f.Close()
	_, e = f.WriteString(t)
	return t, e
}
func run() error {
	root := filepath.Join(os.Getenv("LOCALAPPDATA"), app)
	bg := len(os.Args) > 1 && os.Args[1] == "--background"
	if len(os.Args) == 1 {
		if _, e := os.Stat(filepath.Join(root, app+".exe")); os.IsNotExist(e) && !confirm() {
			return nil
		}
	}
	if e := os.MkdirAll(root, 0700); e != nil {
		return e
	}
	cache := filepath.Join(root, "Received")
	if e := os.MkdirAll(cache, 0700); e != nil {
		return e
	}
	token, e := config(root)
	if e != nil {
		return e
	}
	if len(os.Args) > 1 && os.Args[1] == "--disable-startup" {
		return startup(root, false)
	}
	if bg {
		l, e := net.Listen("tcp4", fmt.Sprintf(":%d", bridge.Port))
		if e != nil {
			return e
		}
		h := &bridge.Server{Token: token, Dir: cache, Clip: winClip{}, Allow: allowed}
		s := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 45 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192}
		s.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host, _, _ := net.SplitHostPort(r.RemoteAddr)
			if net.ParseIP(host).IsLoopback() && r.Method == "POST" && r.URL.Path == "/v1/"+token+"/stop" && r.Header.Get("Origin") == "" {
				w.WriteHeader(200)
				go func() {
					time.Sleep(100 * time.Millisecond)
					ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
					defer cancel()
					_ = s.Shutdown(ctx)
				}()
				return
			}
			h.ServeHTTP(w, r)
		})
		e = s.Serve(l)
		if e == http.ErrServerClosed {
			return nil
		}
		return e
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	dest := filepath.Join(root, app+".exe")
	if !strings.EqualFold(exe, dest) {
		if _, err := os.Stat(dest); os.IsNotExist(err) {
			b, err := os.ReadFile(exe)
			if err != nil {
				return err
			}
			if err = os.WriteFile(dest, b, 0700); err != nil {
				return err
			}
		}
	}
	if !ping(token) {
		c := cmd(dest, "--background")
		if e = c.Start(); e != nil {
			return e
		}
		_ = c.Process.Release()
		for i := 0; i < 30 && !ping(token); i++ {
			time.Sleep(100 * time.Millisecond)
		}
		if !ping(token) {
			return fmt.Errorf("No se pudo iniciar el servicio local. Revisa el puerto %d.", bridge.Port)
		}
	}
	_, ip := addresses()
	if ip == nil {
		return fmt.Errorf("Conecta Windows a una red privada Wi-Fi o Ethernet y vuelve a abrir NativeDrop.")
	}
	url := fmt.Sprintf("http://%s:%d/v1/%s", ip, bridge.Port, token)
	var img bytes.Buffer
	if e = qr.PNG(&img, url); e != nil {
		return e
	}
	return dialog(root, url, base64.StdEncoding.EncodeToString(img.Bytes()), token)
}
func ping(t string) bool {
	c := http.Client{Timeout: 300 * time.Millisecond}
	r, e := c.Post(fmt.Sprintf("http://127.0.0.1:%d/v1/%s/ping", bridge.Port, t), "application/json", nil)
	if e != nil {
		return false
	}
	defer r.Body.Close()
	var d struct {
		OK bool `json:"ok"`
	}
	return r.StatusCode == 200 && json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&d) == nil && d.OK
}
func startup(root string, on bool) error {
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	if !on {
		return cmd("reg.exe", "delete", key, "/v", app, "/f").Run()
	}
	return cmd("reg.exe", "add", key, "/v", app, "/t", "REG_SZ", "/d", `"`+filepath.Join(root, app+".exe")+`" --background`, "/f").Run()
}
func dialog(root, url, png, token string) error { // Native Windows Forms, only for one-time setup. No server scripts.
	ps := `Add-Type -AssemblyName System.Windows.Forms; Add-Type -AssemblyName System.Drawing
[Windows.Forms.Application]::EnableVisualStyles()
$f=New-Object Windows.Forms.Form; $f.Text='NativeDrop'; $f.ClientSize=New-Object Drawing.Size(440,565); $f.StartPosition='CenterScreen'; $f.FormBorderStyle='FixedDialog'; $f.MaximizeBox=$false
$l=New-Object Windows.Forms.Label; $l.Text='Vincula tu iPhone desde el atajo NativeDrop'; $l.Font=New-Object Drawing.Font('Segoe UI',12); $l.SetBounds(18,16,410,40); $f.Controls.Add($l)
$p=New-Object Windows.Forms.PictureBox; $p.SetBounds(60,58,320,320); $p.SizeMode='Zoom'; $ms=New-Object IO.MemoryStream(,[Convert]::FromBase64String('` + png + `')); $p.Image=[Drawing.Image]::FromStream($ms); $f.Controls.Add($p)
$l2=New-Object Windows.Forms.Label; $l2.Text='Misma red privada. Permite acceso de red local en iOS y redes privadas en el firewall. Prototipo HTTP sin cifrado.'; $l2.SetBounds(18,380,404,52); $f.Controls.Add($l2)
$b=New-Object Windows.Forms.Button; $b.Text='Iniciar con Windows'; $b.SetBounds(18,447,195,38); $b.Add_Click({$f.Tag=10;$f.Close()}); $f.Controls.Add($b)
$c=New-Object Windows.Forms.Button; $c.Text='Cerrar (seguir activo)'; $c.SetBounds(225,447,195,38); $c.Add_Click({$f.Close()}); $f.Controls.Add($c)
$d=New-Object Windows.Forms.Button; $d.Text='Detener y quitar inicio automatico'; $d.SetBounds(18,495,404,38); $d.Add_Click({$f.Tag=11;$f.Close()}); $f.Controls.Add($d)
[void]$f.ShowDialog(); if($f.Tag -eq 10){exit 10}; if($f.Tag -eq 11){exit 11}; exit 0`
	_ = url
	a := utf16.Encode([]rune(ps))
	b := make([]byte, len(a)*2)
	for i, v := range a {
		b[2*i] = byte(v)
		b[2*i+1] = byte(v >> 8)
	}
	c := cmd("powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	e := c.Run()
	if x, ok := e.(*exec.ExitError); ok && x.ExitCode() == 10 {
		return startup(root, true)
	} else if ok && x.ExitCode() == 11 {
		_ = startup(root, false)
		client := http.Client{Timeout: 3 * time.Second}
		r, err := client.Post(fmt.Sprintf("http://127.0.0.1:%d/v1/%s/stop", bridge.Port, token), "application/json", nil)
		if err == nil {
			r.Body.Close()
		}
		return err
	}
	return e
}
