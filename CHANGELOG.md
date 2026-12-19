# Changelog

## v0.4.1-alpha

- Receive text and supported images directly into the iPhone clipboard.
- Open the native iOS share sheet for other received files, preserving their filenames and contents.
- Retain the existing pairing and Windows receiver.

## v0.4.0-alpha

- Stable receiver hostname with multicast DNS discovery across local network changes.
- Per-interface DNS-SD announcements and automatic refresh of private IPv4 addresses.
- Direct-address pairing fallback, first-run pairing, and a separate recovery entry with a clean two-action menu.
- Receiver updates retain the existing SSH identity and pairing secret.
- Automatic receiver restart after an unexpected process exit.
- SSH identity verification displays both SHA-256 and legacy MD5 fingerprints.

## v0.3.0-alpha

- Native Windows interface with QR pairing and optional Windows startup.
- A single iOS shortcut for sending, receiving and direct sharing.
- Encrypted SSH transport with a restricted command set.
- Binary file streaming with SHA-256 integrity checks and a 512 MiB server-side limit.
- Windows clipboard support for text, individual files, PNG and bitmap images.
- Filename normalization and extension recovery for temporary clipboard names.
- User-scoped DPAPI protection for the Windows pairing secret and host key.
- Signed iOS shortcut and Windows x64 executable distributed through GitHub Releases.

## v0.2.0-alpha

- Native Windows setup interface and per-installation TLS certificates.
- Startup diagnostics and pairing revocation.

## v0.1.0-alpha.1

- Initial local transfer protocol, QR pairing, Windows executable and shortcut generator.
