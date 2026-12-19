//go:build windows

package main

import (
	"bytes"
	"context"
	"nativedrop/internal/bridge"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/miekg/dns"
	"golang.org/x/net/ipv4"
)

func TestReplaceReceiver(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "NativeDrop.exe")
	if e := replaceReceiver(dest, []byte("first")); e != nil {
		t.Fatal(e)
	}
	if e := replaceReceiver(dest, []byte("second")); e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(dest)
	if e != nil || string(data) != "second" {
		t.Fatalf("%q %v", data, e)
	}
}

func TestLiveMDNS(t *testing.T) {
	if os.Getenv("NATIVEDROP_LIVE_MDNS") != "1" {
		t.Skip("opt-in local network integration test")
	}
	_, preferred := addresses()
	if preferred == nil {
		t.Fatal("no active network")
	}
	for _, iface := range discoveryInterfaces() {
		for _, addr := range iface.ips {
			if addr != preferred.String() {
				continue
			}
			ctx, cancel := context.WithCancel(context.Background())
			host := "nativedrop-test-live.local."
			done, e := serveHost(ctx, iface.iface, host, iface.ips)
			if e != nil {
				cancel()
				t.Fatal(e)
			}
			defer func() { cancel(); <-done }()
			conn, e := net.ListenUDP("udp4", &net.UDPAddr{IP: preferred, Port: 0})
			if e != nil {
				t.Fatal(e)
			}
			defer conn.Close()
			packet := ipv4.NewPacketConn(conn)
			if e = packet.SetMulticastInterface(&iface.iface); e != nil {
				t.Fatal(e)
			}
			if e = packet.SetMulticastLoopback(true); e != nil {
				t.Fatal(e)
			}
			q := new(dns.Msg)
			q.SetQuestion(host, dns.TypeA)
			wire, e := q.Pack()
			if e != nil {
				t.Fatal(e)
			}
			buf := make([]byte, 9000)
			for attempt := 0; attempt < 3; attempt++ {
				if _, e = conn.WriteToUDP(wire, mdnsGroup); e != nil {
					t.Fatal(e)
				}
				_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
				for {
					n, source, err := conn.ReadFromUDP(buf)
					if err != nil {
						break
					}
					var response dns.Msg
					if response.Unpack(buf[:n]) != nil || response.Id != q.Id || !response.Response {
						continue
					}
					for _, rr := range response.Answer {
						if a, ok := rr.(*dns.A); ok && a.Hdr.Name == host && a.A.Equal(preferred) {
							t.Logf("multicast query and unicast reply verified on interface %d from %s", iface.iface.Index, source.IP)
							return
						}
					}
				}
			}
			t.Fatal("no live mDNS response on the preferred adapter")
		}
	}
	t.Fatal("preferred adapter does not support private multicast")
}

func TestInstalledReceiver(t *testing.T) {
	if os.Getenv("NATIVEDROP_INSTALLED_TEST") != "1" {
		t.Skip("opt-in installed receiver check")
	}
	root := filepath.Join(os.Getenv("LOCALAPPDATA"), app)
	token, signer, e := identity(root)
	if e != nil {
		t.Fatal(e)
	}
	if !pingSSH(token, signer.PublicKey()) {
		t.Fatal("authenticated loopback ping failed")
	}
	_, preferred := addresses()
	if preferred == nil {
		t.Fatal("no preferred private address")
	}
	host := bridge.DiscoveryName(signer.PublicKey().Marshal()) + ".local."
	for _, iface := range discoveryInterfaces() {
		var expected bool
		for _, ip := range iface.ips {
			if preferred.String() == ip {
				expected = true
			}
		}
		if !expected {
			continue
		}
		conn, e := net.ListenUDP("udp4", &net.UDPAddr{IP: preferred})
		if e != nil {
			t.Fatal(e)
		}
		defer conn.Close()
		packet := ipv4.NewPacketConn(conn)
		if e = packet.SetMulticastInterface(&iface.iface); e != nil {
			t.Fatal(e)
		}
		if e = packet.SetMulticastLoopback(true); e != nil {
			t.Fatal(e)
		}
		q := new(dns.Msg)
		q.SetQuestion(host, dns.TypeA)
		wire, e := q.Pack()
		if e != nil {
			t.Fatal(e)
		}
		if _, e = conn.WriteToUDP(wire, mdnsGroup); e != nil {
			t.Fatal(e)
		}
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		buf := make([]byte, 9000)
		found := false
		for {
			n, _, err := conn.ReadFromUDP(buf)
			if err != nil {
				break
			}
			var a dns.Msg
			if a.Unpack(buf[:n]) != nil || a.Id != q.Id || !a.Response {
				continue
			}
			for _, rr := range a.Answer {
				r, ok := rr.(*dns.A)
				if !ok || r.Hdr.Name != host {
					continue
				}
				same := false
				for _, ip := range iface.ips {
					if r.A.String() == ip {
						same = true
					}
				}
				if !same {
					t.Fatal("different adapter advertised on preferred interface")
				}
				if r.A.Equal(preferred) {
					found = true
				}
			}
		}
		if !found {
			t.Fatal("installed receiver did not resolve to preferred adapter")
		}
		target := net.JoinHostPort(preferred.String(), strconv.Itoa(bridge.Port))
		response, e := bridge.SSHCall(context.Background(), target, token, signer.PublicKey(), "nd-ping", nil)
		if e != nil || !bytes.Contains(response, []byte(`"ok":true`)) {
			t.Fatalf("authenticated SSH after discovery failed: %v", e)
		}
		t.Log("Installed receiver: live multicast DNS and authenticated SSH ping passed")
		return
	}
	t.Fatal("preferred adapter not found")
}
