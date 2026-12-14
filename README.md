# NativeDrop

Transfer clipboard content between Windows and iPhone over your local network. Copy on one device, run NativeDrop, and paste on the other. No separate iOS app or system SSH server is required.

[Download for Windows](https://github.com/David-std/nativedrop/releases/download/v0.3.0-alpha/NativeDrop.exe) · [Get the iPhone shortcut](https://github.com/David-std/nativedrop/releases/download/v0.3.0-alpha/NativeDrop.shortcut)

<p align="center">
  <img src="assets/screenshots/shortcut.webp" width="340" alt="NativeDrop in Apple Shortcuts">
</p>

## Windows app

<p align="center">
  <img src="assets/screenshots/welcome.png" width="48%" alt="NativeDrop welcome screen">
  <img src="assets/screenshots/pairing.png" width="48%" alt="NativeDrop pairing screen">
</p>

## Getting started

1. Run NativeDrop on Windows. Allow access to private networks if prompted.
2. Open the signed shortcut on your iPhone and add it to Shortcuts.
3. Connect both devices to the same private network, run the shortcut, and scan the QR code displayed on Windows.
4. If iOS requests SSH identity verification, compare it using **Verificar identidad** in the Windows app.

The Windows executable is unsigned. The shortcut distributed through Releases is signed for import.

## Usage

- **Enviar:** Copy an item on your iPhone, run NativeDrop, choose Enviar and paste on Windows.
- **Recibir:** Copy an item on Windows, run NativeDrop, choose Recibir and paste on your iPhone.
- **Share sheet:** Share a file directly to NativeDrop from Files to send it without the direction menu.

Closing the setup window leaves the Windows receiver running. **Iniciar con Windows** enables automatic startup. **Detener** stops the receiver and revokes the pairing.

NativeDrop uses encrypted SSH to transfer text, individual files and native Windows clipboard images. Binary transfers include SHA-256 integrity checks. The server accepts files up to 512 MiB; iOS and individual apps may impose lower limits. Windows clipboard images are transferred as PNG.

Original filenames are retained when available from the source. When iOS provides only a temporary name, NativeDrop uses a generic filename and recovers recognized extensions. File paste support depends on the receiving application. Transfers are initiated manually rather than continuously synchronized.

To pair again, remove NativeDrop-pair-v6.json from the Shortcuts folder in Files and run NativeDrop.

## Development

Windows, Go 1.26+ and Python 3 are required to build from source.

```powershell
go test ./...
python ios/build_shortcut.py
go build -trimpath -ldflags='-s -w -H windowsgui' -o dist/NativeDrop.exe ./cmd/nativedrop
```

Sign a locally generated shortcut on macOS:

```bash
shortcuts sign --mode anyone --input dist/NativeDrop.shortcut --output NativeDrop-signed.shortcut
```

See [architecture](docs/ARCHITECTURE.md), [testing](docs/TESTING.md), [security](SECURITY.md) and [changelog](CHANGELOG.md).
