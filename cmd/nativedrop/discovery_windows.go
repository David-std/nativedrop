//go:build windows

package main

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"

	"nativedrop/internal/bridge"
)

type discoveryInterface struct {
	iface     net.Interface
	ips       []string
	signature string
}

func discoveryInterfaces() []discoveryInterface {
	var result []discoveryInterface
	ifs, _ := net.Interfaces()
	for _, iface := range ifs {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagMulticast == 0 {
			continue
		}
		raw, _ := iface.Addrs()
		var nets []*net.IPNet
		for _, addr := range raw {
			if n, ok := addr.(*net.IPNet); ok {
				nets = append(nets, n)
			}
		}
		ips := bridge.DiscoveryAddresses(nets)
		if len(ips) == 0 {
			continue
		}
		result = append(result, discoveryInterface{iface, ips, fmt.Sprintf("%d:%s", iface.Index, strings.Join(ips, ","))})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].iface.Index < result[j].iface.Index })
	return result
}

// A failed multicast socket is retried without disturbing healthy adapters.
// The SSH receiver keeps listening independently during network changes.
func advertise(ctx context.Context, publicKey []byte) {
	host := bridge.DiscoveryName(publicKey) + ".local."
	type activeHost struct {
		signature string
		stop      context.CancelFunc
		done      <-chan struct{}
	}
	active := map[int]activeHost{}
	stop := func(index int) {
		if a, ok := active[index]; ok {
			a.stop()
			<-a.done
			delete(active, index)
		}
	}
	defer func() {
		for index := range active {
			stop(index)
		}
	}()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		desired := discoveryInterfaces()
		present := map[int]string{}
		for _, d := range desired {
			present[d.iface.Index] = d.signature
		}
		for index, a := range active {
			if present[index] != a.signature {
				stop(index)
				continue
			}
			select {
			case <-a.done:
				delete(active, index)
			default:
			}
		}
		for _, d := range desired {
			if _, ok := active[d.iface.Index]; ok {
				continue
			}
			child, cancel := context.WithCancel(ctx)
			done, err := serveHost(child, d.iface, host, d.ips)
			if err != nil {
				cancel()
				logError(fmt.Errorf("mDNS interface %d: %w", d.iface.Index, err))
				continue
			}
			active[d.iface.Index] = activeHost{d.signature, cancel, done}
			logError(fmt.Errorf("mDNS active on interface %d", d.iface.Index))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
