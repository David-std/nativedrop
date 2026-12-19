# NativeDrop

Transfer clipboard content between Windows and iPhone over your local network. Copy on one device, run NativeDrop, and paste or share on the other. No separate iOS app or system SSH server is required.

[Download for Windows](https://github.com/David-std/nativedrop/releases/download/v0.4.1-alpha/NativeDrop.exe) · [Get the iPhone shortcut](https://github.com/David-std/nativedrop/releases/download/v0.4.1-alpha/NativeDrop.shortcut)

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
3. Connect both devices to the same local network, run the shortcut, scan the QR code displayed on Windows when requested, then choose an action.
4. If iOS requests SSH identity verification, compare it using **Verificar identidad** in the Windows app.

The Windows executable is unsigned. The shortcut distributed through Releases is signed for import.

## Usage

- **Enviar:** Copy an item on your iPhone, run NativeDrop, choose Enviar and paste on Windows.
- **Recibir:** Copy an item on Windows, run NativeDrop, choose Recibir. Text and supported images are copied to the iPhone clipboard; other files open the native share sheet.
- **Share sheet:** Share a file directly to NativeDrop from Files to send it without the direction menu.

Closing the setup window leaves the Windows receiver running. A lightweight supervisor restarts it after an unexpected exit. **Iniciar con Windows** enables automatic startup. **Detener** stops the receiver and revokes the pairing.

NativeDrop uses encrypted SSH to transfer text, individual files and native Windows clipboard images. Binary transfers include SHA-256 integrity checks. The server accepts files up to 512 MiB; iOS and individual apps may impose lower limits. Windows clipboard images are transferred as PNG.

Original filenames are retained when available from the source. When iOS provides only a temporary name, NativeDrop uses a generic filename and recovers recognized extensions. File paste support depends on the receiving application. On iPhone, received documents, presentations, archives, audio and videos open the native share sheet with their original filename. Choose Save to Files or a compatible app; Copy is available where iOS offers it. Supported images and text stay on the clipboard. Other image formats are shared as original files. Transfers are initiated manually rather than continuously synchronized.

## Network changes

NativeDrop pairs using a stable local hostname derived from the receiver's SSH identity. Bonjour-compatible multicast DNS announces the current private IPv4 addresses and refreshes them as network interfaces change. Home Wi-Fi, Ethernet and an iPhone hotspot can use the same pairing when local traffic and multicast are permitted.

The first run automatically opens pairing when no valid saved configuration exists. Normal runs show only **Enviar** and **Recibir**. To change devices or repair pairing, open the following recovery URL on the iPhone (keep the shortcut named NativeDrop), then select **Vincular equipo**. If multicast is blocked, first select **Cambiar conexión** in the Windows pairing window to display a direct-address QR. The direct address is specific to that network. Networks that isolate clients or block the SSH port cannot support direct transfer. Windows Firewall must allow NativeDrop on the intended network; do not disable the firewall.

Recovery URL (copy into Safari on iPhone):

`shortcuts://run-shortcut?name=NativeDrop&input=text&text=nativedrop%3Apair%3Av7`

Alternatively, share the exact text `nativedrop:pair:v7` with NativeDrop from the iOS Share Sheet. Recovery scans a new QR and verifies the connection before replacing the existing pairing.

When upgrading from the earlier IP-based shortcut, scan the new automatic QR once. Existing Windows credentials and the SSH host identity are retained. Verify the identity if iOS asks. The old shortcut can still pair using a direct-address QR. Updating from v0.4.0-alpha preserves the existing pairing.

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
