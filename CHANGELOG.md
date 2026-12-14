# Changelog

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
