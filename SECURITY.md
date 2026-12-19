# Security

NativeDrop is intended for trusted private local networks. Do not expose the receiver to the internet or configure router port forwarding.

## Transport and pairing

- SSH encryption uses Go's SSH implementation. NativeDrop does not expose an HTTP server or install a system SSH service.
- A persistent ECDSA host key and random 128-bit pairing secret are protected on Windows by user-scoped DPAPI.
- The QR code contains the local hostname or direct private IP address and pairing secret. Multicast DNS publishes public connection information only; it is not a substitute for SSH identity verification. Keep it and the iOS pairing file private.
- The server accepts only the NativeDrop user and fixed transfer operations. Shells, arbitrary commands, PTYs, subsystems and forwarding are rejected.
- Private local IPv4 subnet restrictions, request size limits, filename validation and clipboard serialization constrain access.

Compare the SSH identity with the Windows app if iOS prompts. Do not accept an unexpected identity change without verification.

## Access and storage

Closing the setup window does not stop the receiver. Use **Detener** to stop it and revoke the current pairing. A paired device can read or replace the current clipboard.

The shortcut stores pairing information in a file rather than the iOS Keychain. Received files remain in the local NativeDrop directory without separate application-level encryption. Pairing uses a shared secret rather than device-specific credentials.

Use NativeDrop only on a trusted network and with devices you control. Do not include pairing secrets or live QR codes in public issue reports.
