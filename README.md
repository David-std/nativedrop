# NativeDrop

Copy and paste text and files between iPhone and Windows over your local network. No cloud account, no browser, no extra iOS app. NativeDrop is an experimental personal-use alpha, **not a production-secure release**.

## Quick start (Windows 10/11 x64)

1. Open `NativeDrop.exe`. Confirm the per-user installation. If Windows Firewall asks, allow **private networks only**. No administrator commands are required by NativeDrop itself.
2. Import the signed `NativeDrop.shortcut` into Apple Shortcuts. The unsigned development artifact must first be signed on a Mac (see below).
3. Connect both devices to the same trusted LAN. Run NativeDrop on your iPhone, choose **Vincular PC**, and scan the QR on Windows. Approve local network, camera and file permissions when asked.
4. Copy a short sample text, run **Enviar texto**, and paste on Windows. For the reverse, copy text in Windows and choose **Recibir texto**. Try a small PDF afterward.
5. Close the setup window to keep the receiver running. Reopen NativeDrop to stop it or opt in to start at login. The receiver is a small background process; it is not a Windows service.

The first version binds over IPv4 LAN, stores a random pairing secret on each device, and uses HTTP, **not encrypted transport**. Do not use it on shared/public Wi-Fi or for passwords, private documents or other sensitive data. If the Windows IP changes, scan the QR again. Do not forward the port to the internet. One copied file, up to 20 MiB; iOS file clipboard interoperability is not yet verified. Received files remain in `%LOCALAPPDATA%\NativeDrop\Received` until manually removed. Clear the pairing file in Shortcuts and stop the receiver when not needed. See [security](SECURITY.md).

## Developer build

The Windows app uses Go and native Windows clipboard APIs; the QR setup dialog uses the Windows PowerShell / Windows Forms components. No Go runtime is needed for end users. Python generates the Shortcuts binary plist. In the repository root:

```powershell
go test ./...
python ios/build_shortcut.py
$env:CGO_ENABLED='0'; $env:GOOS='windows'; $env:GOARCH='amd64'
go build -trimpath -ldflags='-s -w -H windowsgui' -o dist/NativeDrop.exe ./cmd/nativedrop
```

On macOS:

```sh
shortcuts sign --mode anyone --input dist/NativeDrop.shortcut --output NativeDrop.shortcut
```

The output is the file to import on the iPhone. A valid binary plist does not guarantee that every action will import and execute on a particular iOS version. Verify the Get File/Save File folder, local-network access, and the five menu branches on a real device. The iOS shortcut and executable are not digitally signed in this development bundle.

## Project layout

- `cmd/nativedrop` — Windows onboarding, process lifecycle and native clipboard adapter.
- `internal/bridge` — local HTTP protocol, input validation and file transfer.
- `internal/qr` — QR encoding.
- `ios` — reproducible shortcut generator.
- `docs` — architecture and manual acceptance tests.
- `.github/workflows` — build and test CI.
- `dist` — generated release files (ignored by Git).

## Status

`v0.1.0-alpha.1`. Automated protocol tests are not a substitute for actual Windows/iOS end-to-end testing. No public repository has been created. License and final name/trademark clearance are pending; no open-source license has been assigned yet.
