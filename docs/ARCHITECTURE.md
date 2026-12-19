# Architecture

## Components

The native Windows foreground app presents the welcome and pairing screens. Once accepted, it copies itself to the current user's LocalAppData and launches the same executable in background mode. This keeps clipboard operations in the signed-in Windows session. Optional startup uses the current user's Run registry entry. The background supervisor runs the receiver in the interactive session and restarts it on abnormal exit with bounded backoff. An authenticated intentional stop ends both processes.

The iOS shortcut scans a QR payload containing a stable local hostname (or a private IPv4 address in direct mode) and a random pairing secret. It saves the pairing file and invokes the native SSH action. The automatic hostname is a 96-bit digest of the persisted SSH public key. The receiver announces the corresponding A records and NativeDrop DNS-SD service over UDP 5353 on private IPv4 interfaces. Each interface advertises only its own addresses, and the listener refreshes membership as adapters or addresses change. DNS discovery contains no pairing secret. The SSH receiver remains active independently of discovery. NativeDrop listens on TCP port 47831. No external SSH service is enabled or installed.

## Wire protocol

SSH authentication uses the fixed NativeDrop user and the generated pairing secret. The server exposes an explicit command allowlist:

| Operation | Input | Response |
|---|---|---|
| nd-ping | None | JSON connection result |
| nd-send-text | UTF-8 text on stdin | JSON result |
| nd-receive-info | None | JSON text or file name, byte size and SHA-256 |
| nd-upload | SHA-256 and encoded filename in command metadata; raw file bytes on stdin | JSON result |
| nd-download | SHA-256 in command metadata | Raw file bytes on stdout |
| nd-receive | None | JSON kind and content (legacy client) |
| nd-receive-text | None | JSON text (legacy client) |
| nd-send-file | Filename, newline, Base64 data | JSON result |
| nd-receive-file | None | JSON filename and Base64 data |
| nd-stop | None; loopback only | JSON result |

The SSH adapter invokes the existing transfer handler in-process; it does not expose an HTTP listener. The handler validates requests, serializes clipboard access and returns JSON containing an ok field and operation data or an error. The current binary file path streams through a reusable 256 KiB buffer, verifies SHA-256, and limits each file to 512 MiB on the server. Interrupted or corrupt uploads are discarded. Legacy Base64 operations retain their 20 MiB limit. Binary uploads/downloads have a 60-second inactivity deadline and 15-minute hard limit. No general-purpose shell is available. iOS file size and background execution limits remain device-dependent.

Windows stores its ECDSA host key and pairing secret in user-scoped DPAPI files under LocalAppData/NativeDrop. The shortcut stores its own pairing file. Stopping the receiver through the UI revokes the current pairing. Updating the executable stops the old receiver using its authenticated loopback command without deleting either credential. The stable hostname remains unchanged across network transitions. The legacy shortcut requires a one-time scan with the updated workflow; direct mode is available as a manual fallback where multicast is unavailable. Native Shortcuts aborts on SSH connection errors before a response is returned, so automatic retry of a failed SSH action cannot be guaranteed. The normal menu contains only Send and Receive. Missing or invalid configuration triggers a scan. The dedicated recovery URL invokes the same shortcut with the exact recovery input, requires an explicit selection, then scans and verifies a new pairing before saving; it does not access the previous configuration first.

Received files are first checked against the advertised SHA-256 and renamed. Text is copied directly. Files with supported image extensions are converted to a native clipboard image when exactly one image is detected; other files are passed unchanged to the native share sheet. The receiver protocol and pairing file are unchanged.

## Distribution

The Windows executable and signed Apple Shortcut are distributed through GitHub Releases. Local builds produce an executable and unsigned shortcut in dist/. The shortcut in ios/ is the generated unsigned workflow. Windows preview modes use demonstration pairing data and do not start the receiver.
