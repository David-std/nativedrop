package bridge

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"sort"
)

// DiscoveryName is stable across network changes and pairing-secret rotation.
// The public key is not a credential; its digest identifies the receiver.
func DiscoveryName(publicKey []byte) string {
	sum := sha256.Sum256(publicKey)
	return "nativedrop-" + hex.EncodeToString(sum[:12])
}

// DiscoveryAddresses returns unique private IPv4 addresses in deterministic order.
func DiscoveryAddresses(nets []*net.IPNet) []string {
	seen := make(map[string]bool)
	var result []string
	for _, n := range nets {
		if n == nil || n.IP.To4() == nil || !n.IP.IsPrivate() || n.IP.IsLoopback() {
			continue
		}
		ip := n.IP.String()
		if !seen[ip] {
			seen[ip] = true
			result = append(result, ip)
		}
	}
	sort.Strings(result)
	return result
}
