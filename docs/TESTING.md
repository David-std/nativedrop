# Acceptance checklist

## Automated checks

- `go test ./...`: Unicode and file-byte round trips using a fake clipboard; invalid credentials, names and requests; QR generation; restricted SSH and rejected host keys, arbitrary commands, shells and forwarding.
- `python ios/build_shortcut.py`: binary plist parsing and action reference validation (not iOS runtime validation).
- Windows GUI executable build. The CI workflow builds and uploads unsigned artifacts.
- `powershell -ExecutionPolicy Bypass -File scripts/capture-preview.ps1`: capture the welcome and pairing preview windows from the built executable. These use fictional pairing data and start no listener.

## Manual acceptance on Windows and iPhone

- First-run welcome opens and cancel does not start a receiver.
- Select Comenzar; allow private network access if Windows asks. QR appears.
- Import the signed shortcut on iOS. First run automatically opens the QR scanner when no pairing exists; verify the host identity if prompted.
- Rerun the shortcut: only Enviar and Recibir appear, without entering the address or credentials.
- Transfer accented text, emoji and multiline text both ways; paste into Notes and Notepad.
- Transfer a small individual file both ways using the same Enviar/Recibir choices; confirm filename, contents and actual iOS save/clipboard behavior.
- Close the setup window and repeat transfers. Reopen and stop; verify the previous pairing no longer works.
- Test optional startup and re-pairing after a local IP change. Reject oversized files and unauthorized requests.
- Review the UI at different Windows display scales and check keyboard access.

The Windows build, protocol tests and real preview captures at 150% scaling have been verified. Complete first-run, firewall and physical iPhone end-to-end acceptance remain pending.
