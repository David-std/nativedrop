//go:build windows

package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/windows"
	"nativedrop/internal/bridge"
)

const app = "NativeDrop"
const pairFile = "pair-v3.dpapi"
const hostFile = "host-v3.dpapi"

func main() {
	enableDPI()
	if e := run(); e != nil {
		logError(e)
		if len(os.Args) == 1 {
			message(e.Error())
		}
		os.Exit(1)
	}
}
func message(s string) {
	a, _ := syscall.UTF16PtrFromString(s)
	b, _ := syscall.UTF16PtrFromString(app)
	u.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)), 0x10010)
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
func discoveryIPs(nets []*net.IPNet) []net.IP {
	var result []net.IP
	for _, n := range nets {
		result = append(result, n.IP)
	}
	return result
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
func logError(e error) {
	root := filepath.Join(os.Getenv("LOCALAPPDATA"), app)
	_ = os.MkdirAll(root, 0700)
	f, err := os.OpenFile(filepath.Join(root, "startup.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err == nil {
		defer f.Close()
		log.New(f, "", log.LstdFlags).Print(e)
	}
}
func protect(data []byte, decrypt bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty secure data")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var e error
	if decrypt {
		e = windows.CryptUnprotectData(&in, nil, nil, 0, nil, 1, &out)
	} else {
		e = windows.CryptProtectData(&in, nil, nil, 0, nil, 1, &out)
	}
	if e != nil {
		return nil, e
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(out.Data))))
	return append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...), nil
}
func secret(root, name string, generate func() ([]byte, error)) ([]byte, error) {
	p := filepath.Join(root, name)
	b, e := os.ReadFile(p)
	if e == nil {
		return protect(b, true)
	}
	if !os.IsNotExist(e) {
		return nil, e
	}
	raw, e := generate()
	if e != nil {
		return nil, e
	}
	enc, e := protect(raw, false)
	if e != nil {
		return nil, e
	}
	f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(e) {
		b, e = os.ReadFile(p)
		if e != nil {
			return nil, e
		}
		return protect(b, true)
	}
	if e != nil {
		return nil, e
	}
	_, e = f.Write(enc)
	ce := f.Close()
	if e != nil {
		_ = os.Remove(p)
		return nil, e
	}
	return raw, ce
}
func identity(root string) (string, ssh.Signer, error) {
	raw, e := secret(root, pairFile, func() ([]byte, error) { t, e := bridge.Token(); return []byte(t), e })
	if e != nil {
		return "", nil, e
	}
	if len(raw) != 32 {
		return "", nil, fmt.Errorf("Invalid pairing data")
	}
	key, e := secret(root, hostFile, func() ([]byte, error) {
		priv, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if e != nil {
			return nil, e
		}
		return x509.MarshalECPrivateKey(priv)
	})
	if e != nil {
		return "", nil, e
	}
	priv, e := x509.ParseECPrivateKey(key)
	if e != nil {
		return "", nil, e
	}
	signer, e := ssh.NewSignerFromKey(priv)
	return string(raw), signer, e
}
func loopCall(token string, key ssh.PublicKey, op string) ([]byte, error) {
	return bridge.SSHCall(context.Background(), fmt.Sprintf("127.0.0.1:%d", bridge.Port), token, key, op, nil)
}
func pingSSH(token string, key ssh.PublicKey) bool {
	b, e := loopCall(token, key, "nd-ping")
	if e != nil {
		return false
	}
	var r struct{ OK bool }
	return json.Unmarshal(b, &r) == nil && r.OK
}
func startup(root string, on bool) error {
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	if !on {
		_ = cmd("reg.exe", "delete", key, "/v", app, "/f").Run()
		return nil
	}
	return cmd("reg.exe", "add", key, "/v", app, "/t", "REG_SZ", "/d", `"`+filepath.Join(root, app+".exe")+`" --background`, "/f").Run()
}
func replaceReceiver(dest string, data []byte) error {
	// Write to a separate file: never truncate the installed executable.
	stage := dest + ".update"
	if err := os.WriteFile(stage, data, 0700); err != nil {
		return err
	}
	defer os.Remove(stage)
	return os.Rename(stage, dest)
}
func run() error {
	root := filepath.Join(os.Getenv("LOCALAPPDATA"), app)
	mode := ""
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	bg := mode == "--background" || mode == "--receiver"
	if len(os.Args) > 1 && os.Args[1] == "--disable-startup" {
		return startup(root, false)
	}
	if len(os.Args) > 1 && os.Args[1] == "--preview" {
		_, e := nativeDialog(root, "{\"h\":\"nativedrop-000000000000000000000000.local\",\"k\":\"00000000000000000000000000000000\"}", "PREVIEW ONLY", false, true)
		return e
	}
	if len(os.Args) > 1 && os.Args[1] == "--welcome-preview" {
		_, e := nativeDialog(root, "", "", true, true)
		return e
	}
	if !bg {
		if _, e := os.Stat(filepath.Join(root, pairFile)); os.IsNotExist(e) {
			choice, e := nativeDialog(root, "", "", true, false)
			if e != nil {
				return e
			}
			if choice != 20 {
				return nil
			}
		}
	}
	if e := os.MkdirAll(root, 0700); e != nil {
		return e
	}
	cache := filepath.Join(root, "Received")
	if e := os.MkdirAll(cache, 0700); e != nil {
		return e
	}
	token, signer, e := identity(root)
	if e != nil {
		return e
	}
	if mode == "--background" {
		return superviseReceiver(token, signer.PublicKey())
	}
	if bg {
		l, e := net.Listen("tcp4", fmt.Sprintf(":%d", bridge.Port))
		if e != nil {
			return e
		}
		defer l.Close()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go advertise(ctx, signer.PublicKey().Marshal())
		h := &bridge.Server{Token: token, Dir: cache, Clip: winClip{}, Allow: allowed}
		s := &bridge.SSHServer{Handler: h, Signer: signer, Report: func(msg string) { logError(fmt.Errorf("%s", msg)) }, Stop: func() { time.Sleep(150 * time.Millisecond); _ = l.Close() }}
		e = s.Serve(l)
		if e == net.ErrClosed || strings.Contains(fmt.Sprint(e), "use of closed network connection") {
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
		b, e := os.ReadFile(exe)
		if e != nil {
			return e
		}
		old, _ := os.ReadFile(dest)
		if !bytes.Equal(old, b) {
			if pingSSH(token, signer.PublicKey()) {
				if _, e = loopCall(token, signer.PublicKey(), "nd-stop"); e != nil {
					return fmt.Errorf("No se pudo cerrar el receptor para actualizar: %w", e)
				}
			}
			// Windows keeps the executable locked until its process exits.
			for i := 0; i < 50; i++ {
				e = replaceReceiver(dest, b)
				if e == nil {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			if e != nil {
				// The old executable remains intact when replacement fails.
				if !pingSSH(token, signer.PublicKey()) && len(old) > 0 {
					c := cmd(dest, "--background")
					if c.Start() == nil {
						_ = c.Process.Release()
					}
				}
				return fmt.Errorf("No se pudo actualizar NativeDrop. Detén la versión anterior: %w", e)
			}
		}
	}
	if !pingSSH(token, signer.PublicKey()) {
		c := cmd(dest, "--background")
		if e = c.Start(); e != nil {
			return e
		}
		_ = c.Process.Release()
		for i := 0; i < 30; i++ {
			if pingSSH(token, signer.PublicKey()) {
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
		if !pingSSH(token, signer.PublicKey()) {
			return fmt.Errorf("No se pudo iniciar NativeDrop. Revisa el puerto %d o el registro startup.log.", bridge.Port)
		}
	}
	payload, e := json.Marshal(map[string]string{"h": bridge.DiscoveryName(signer.PublicKey().Marshal()) + ".local", "k": token})
	if e != nil {
		return e
	}
	// Direct pairing is available when multicast is blocked or the older
	// shortcut is still installed. Prefer the active default-route address.
	var alternatives []string
	nets, preferred := addresses()
	seen := map[string]bool{}
	for _, ip := range append([]net.IP{preferred}, discoveryIPs(nets)...) {
		if ip == nil || !ip.IsPrivate() || ip.To4() == nil || seen[ip.String()] {
			continue
		}
		seen[ip.String()] = true
		direct, err := json.Marshal(map[string]string{"h": ip.String(), "k": token})
		if err == nil {
			alternatives = append(alternatives, string(direct))
		}
	}
	choice, e := nativeDialog(root, string(payload), ssh.FingerprintSHA256(signer.PublicKey())+"\n"+ssh.FingerprintLegacyMD5(signer.PublicKey()), false, false, alternatives...)
	if e != nil {
		return e
	}
	if choice == 10 {
		return startup(root, true)
	}
	if choice == 11 {
		_ = startup(root, false)
		if _, e = loopCall(token, signer.PublicKey(), "nd-stop"); e != nil {
			return fmt.Errorf("No se pudo detener NativeDrop: %w", e)
		}
		for i := 0; i < 25; i++ {
			if !pingSSH(token, signer.PublicKey()) {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if pingSSH(token, signer.PublicKey()) {
			return fmt.Errorf("No se pudo detener el receptor")
		}
		return os.Remove(filepath.Join(root, pairFile))
	}
	return nil
}
