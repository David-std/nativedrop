# Architecture

## Components

The native Windows foreground app presents the welcome and pairing screens. Once accepted, it copies itself to the current user's LocalAppData and launches the same executable in background mode. This keeps clipboard operations in the signed-in Windows session. Optional startup uses the current user's Run registry entry.

The iOS shortcut scans a QR payload containing a private IPv4 address and a random pairing secret, saves the pairing file and invokes the native SSH action. NativeDrop listens on TCP port 47831. No external SSH service is enabled or installed.

## Wire protocol

SSH authentication uses the fixed NativeDrop user and the generated pairing secret. The server exposes an explicit command allowlist:

| Operation | Input | Response |
|---|---|---|
| nd-ping | None | JSON connection result |
| nd-send-text | UTF-8 text on stdin | JSON result |
| nd-receive | None | JSON kind (text, file or error) and content |
| nd-receive-text | None | JSON text (legacy client) |
| nd-send-file | Filename, newline, Base64 data | JSON result |
| nd-receive-file | None | JSON filename and Base64 data |
| nd-stop | None; loopback only | JSON result |

The SSH adapter invokes the existing transfer handler in-process; it does not expose an HTTP listener. The handler validates requests, serializes clipboard access and returns JSON containing an ok field and operation data or an error. File payloads are limited to 20 MiB before encoding.

Windows stores its ECDSA host key and pairing secret in user-scoped DPAPI files under LocalAppData/NativeDrop. The shortcut stores its own pairing file. Stopping the receiver through the UI revokes the current pairing; a local IP change can require scanning again.

## Distribution

The Go executable and generated Apple Shortcut are independent release artifacts in dist/. The shortcut requires Apple signing on macOS. The executable is not tracked in Git. ios/NativeDrop.shortcut is a generated copy for testing, not signed. The preview modes use fictional pairing data and do not start the receiver.
