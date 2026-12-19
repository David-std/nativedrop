//go:build windows

package main

import (
	"encoding/json"
	"nativedrop/internal/bridge"
	"nativedrop/internal/qr"
	"strings"
	"testing"
)

func TestDiscoveryPairQR(t *testing.T) {
	host := bridge.DiscoveryName([]byte("test public key")) + ".local"
	payload, err := json.Marshal(map[string]string{"h": host, "k": strings.Repeat("a", 32)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = qr.Encode(string(payload)); err != nil {
		t.Fatal(err)
	}
}
