# Acceptance checklist

## Automated
- `go test ./...` tests protocol round-trips with fake clipboard, Unicode, byte identity, bad names, invalid credentials and cross-origin rejection; QR PNG generation.
- `python ios/build_shortcut.py` validates binary plist and action references.
- Windows target builds as GUI executable; on Windows, repeat Go tests.

## First installation (manual)
- Double-click the EXE: first-run confirmation before creating files or starting a listener. Cancel leaves no receiver or startup entry.
- Accept: a QR appears. Windows may prompt for firewall permission; allow Private only. If firewall is blocked, pairing cannot work.
- Verify QR scans, pairing is saved, and rerunning shortcut works without entering IP or username.
- Test text in both directions including accents, emoji and newlines; paste into Notepad / Notes.
- Test a 1 KB PDF or text file in both directions; compare filename and SHA256. In iOS, confirm the saved file even if pasting into an arbitrary app is unsupported.
- Close setup, repeat text; reopen and stop, verify requests fail. Optional startup must require opt-in.
- Check DHCP IP change and re-pair; reject oversized files and unauthenticated requests.

Actual Windows clipboard, firewall, installation UI, iOS import, permission flow and end-to-end transfer are pending physical-device acceptance.
