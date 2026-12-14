# Security

NativeDrop is an experimental alpha intended for trusted private local networks. Do not expose its receiver to the internet or configure router port forwarding.

## Current design

- SSH encryption via Go's SSH implementation; no externally reachable HTTP server and no custom cryptographic protocol.
- Persistent ECDSA host key and random 128-bit pairing secret, protected at rest on Windows using user-scoped DPAPI.
- The QR code contains the local address and pairing secret. Treat it and the saved iOS pairing file as sensitive. Never publish a live QR.
- Only the NativeDrop user and fixed transfer operations are accepted. Interactive shells, arbitrary commands, PTYs, subsystems and forwarding are rejected. The stop operation is restricted to loopback.
- Source addresses must belong to a local private IPv4 subnet (or loopback); requests and files have size limits. File names are validated and clipboard access is serialized.

Verify the SSH identity if iOS prompts. Never accept an unexpected identity change without checking the Windows app. The behavior of the iOS SSH action and its trust persistence are pending real-device verification.

Closing the window does not revoke access. Use **Detener** to stop the receiver and invalidate the current pairing. A paired client can read or replace the current clipboard by invoking the supported operations.

## Limitations

The shortcut stores its pairing data in a file; it is not backed by a dedicated iOS Keychain integration. Received files remain in the user's local NativeDrop directory and are not separately encrypted by the app. Device-specific credentials, retention quotas, stronger abuse controls, automatic address discovery, signed release artifacts and an independent security review are pending.

Do not use this alpha for sensitive data until end-to-end validation and security review are complete. Report security concerns privately when a project contact is established; do not include pairing secrets or live QR codes in public issues.
