# NativeDrop

Transfer text, links and individual files between Windows and iPhone over your local network. NativeDrop combines a small Windows executable with an Apple Shortcut, with QR pairing and encrypted SSH transport.

**Status:** v0.3.0 alpha. Windows builds and automated protocol tests pass. Physical iPhone-to-Windows text and binary file transfers have been confirmed; Windows-to-iPhone file transfer and pairing persistence remain under validation.

## Preview

<p>
  <img src="assets/screenshots/welcome.png" width="48%" alt="NativeDrop welcome screen">
  <img src="assets/screenshots/pairing.png" width="48%" alt="NativeDrop pairing screen">
</p>

Screenshots use demonstration credentials, not a live pairing code.

## Getting started

1. Open `NativeDrop.exe` on Windows and select **Comenzar** if prompted. Allow access to private networks if Windows Firewall asks.
2. Import the single signed NativeDrop shortcut on your iPhone.
3. Connect both devices to the same private network. Run the shortcut for the first time and scan the QR code in the Windows app.
4. If iOS requests SSH identity verification, compare it using **Verificar identidad** before accepting.
5. Copy text, a link or a single file and choose **Enviar** or **Recibir**. NativeDrop selects the supported content type automatically. Pairing is remembered; to pair again, remove NativeDrop-pair-v6.json in the Shortcuts folder in Files.

No separate SSH server, certificate installation, account or cloud relay is required. Closing the setup window leaves the receiver running. **Iniciar con Windows** enables optional startup; **Detener** stops the receiver and revokes the current pairing.

On Windows, **Recibir** reads a copied file, a native clipboard image, or text. Images copied directly from a browser or a screenshot tool are transferred as PNG; files copied in Explorer retain their filename and original bytes. Native bitmap fallback is converted to PNG. Windows-to-iPhone file and image paste behavior still requires testing on a physical iPhone.

Individual files use binary SSH streaming, with a server-side limit of 512 MiB. File contents are not Base64-encoded. SHA-256 checks verify integrity before updating the clipboard. The iPhone runtime may impose lower limits. NativeDrop attempts to preserve a filename using the native item's name and file path metadata. Sharing a file from Files to NativeDrop sends it directly without a menu. If iOS exposes only a temporary name, Windows recovers recognized extensions when possible and uses a generic filename rather than interrupting the transfer. Normal transfers use the system's Shortcuts progress and completion UI without additional notifications or confirmation dialogs. Background execution and file clipboard compatibility depend on iOS. Original filename recovery is still being validated on iPhone. A change of local IP may require pairing again. File clipboard support varies by application.

## Development

Requirements: Windows, Go 1.26+ and Python 3. From the repository root:

```powershell
go test ./...
python ios/build_shortcut.py
go build -trimpath -ldflags='-s -w -H windowsgui' -o dist/NativeDrop.exe ./cmd/nativedrop
```

Sign the generated shortcut on macOS before distribution:

```bash
shortcuts sign --mode anyone --input dist/NativeDrop.shortcut --output NativeDrop-signed.shortcut
```

The Windows executable is currently unsigned. The generated shortcut in `dist/` is also unsigned until the macOS signing step.

## Project layout

- `cmd/nativedrop/` — native Windows application and clipboard integration.
- `internal/bridge/` — restricted SSH transport and transfer logic.
- `internal/qr/` — QR generation.
- `ios/` — shortcut generator.
- `assets/screenshots/` — documentation previews.
- `scripts/` — development-only screenshot capture.
- `docs/` — architecture and testing notes.
- `dist/` — generated distribution files; excluded from Git.

For security limitations, see [SECURITY.md](SECURITY.md). For developer details, see [architecture](docs/ARCHITECTURE.md) and [testing](docs/TESTING.md).

License and name clearance are pending before public distribution.
