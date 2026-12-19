//go:build windows

package main

import (
	"fmt"
	"os"
	"time"

	"golang.org/x/crypto/ssh"
)

// Keep the clipboard receiver in the current interactive Windows session.
// An authenticated intentional stop exits zero and ends the supervisor. A
// crashed child is restarted with bounded backoff; no credentials are rotated.
func superviseReceiver(token string, key ssh.PublicKey) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	delay := time.Second
	for {
		if pingSSH(token, key) {
			return nil
		} // another instance already owns the port
		started := time.Now()
		err = cmd(exe, "--receiver").Run()
		if err == nil {
			return nil
		}
		if pingSSH(token, key) {
			return nil
		}
		logError(fmt.Errorf("Receiver exited unexpectedly; restarting: %w", err))
		if time.Since(started) > 30*time.Second {
			delay = time.Second
		}
		time.Sleep(delay)
		if delay < 15*time.Second {
			delay *= 2
			if delay > 15*time.Second {
				delay = 15 * time.Second
			}
		}
	}
}
