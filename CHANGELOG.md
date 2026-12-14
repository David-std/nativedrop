# Changelog

## Unreleased
- Read native Windows clipboard PNG and bitmap images, in addition to Explorer files and text, through the existing binary receive protocol. Add specific receive errors and image/file integrity tests.
- Restore the clipboard-first interaction: no file-selection prompt, success notifications, or result dialog; check the SSH JSON acknowledgement before ending the shortcut. Attempt filename recovery through file metadata and retain the generic-name fallback.
- Attempt to preserve original native file names through Share Sheet input; send immediately without a second menu. Recover recognizable extensions on Windows and normalize incompatible filename characters.
- Stream files directly over restricted SSH, without Base64 file conversion; 512 MiB server-side cap, SHA-256 integrity checks, bounded buffers and transfer deadlines.
- Added byte-for-byte binary round-trip tests up to 64 MiB; physical iPhone-to-Windows binary transfer confirmed.
- Automatic first-run QR pairing and a two-action Enviar/Recibir menu.
- Corrected the Shortcut Match Text input and validate the original host and pairing key before invoking SSH.
- Added automatic receive selection, preserving individual file contents and text.
- Updated the Windows pairing instructions and automated protocol tests.

## v0.3.0-alpha
- Replaced the TLS certificate onboarding with restricted SSH and QR pairing.
- Integrated the SSH receiver into the Windows executable; no system SSH server required.
- Protected the host key and pairing secret with Windows DPAPI.
- Added SSH tests for transfers, credentials, host identity and rejected remote shell/forwarding.
- Refined the native Windows interface, DPI handling, typography, spacing and controls.
- Regenerated the iOS shortcut for the SSH transport.
- Organized documentation screenshots and development tooling separately from release output.
- Windows builds, automated tests and UI previews verified; physical iPhone acceptance pending.

## v0.2.0-alpha
- Native Win32 setup interface and per-installation TLS certificates.
- Startup diagnostics and pairing revocation.
- Superseded by the SSH transport in v0.3.0.

## v0.1.0-alpha.1
- Initial local transfer protocol, QR pairing, Windows executable and shortcut generator.
- Experimental HTTP transport, superseded by later versions.
