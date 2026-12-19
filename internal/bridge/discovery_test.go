package bridge

import (
	"net"
	"reflect"
	"testing"
)

func TestDiscoveryName(t *testing.T) {
	a := DiscoveryName([]byte("host-key-a"))
	if a != DiscoveryName([]byte("host-key-a")) || a == DiscoveryName([]byte("host-key-b")) {
		t.Fatal("unstable or duplicate identity")
	}
	if len(a) != 35 {
		t.Fatalf("unexpected name: %s", a)
	}
}

func TestDiscoveryAddresses(t *testing.T) {
	var nets []*net.IPNet
	for _, s := range []string{"172.20.10.2/28", "192.168.1.12/24", "172.20.10.2/28", "8.8.8.8/24", "127.0.0.1/8", "fd00::1/64"} {
		ip, n, err := net.ParseCIDR(s)
		if err != nil {
			t.Fatal(err)
		}
		n.IP = ip
		nets = append(nets, n)
	}
	want := []string{"172.20.10.2", "192.168.1.12"}
	if got := DiscoveryAddresses(nets); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
