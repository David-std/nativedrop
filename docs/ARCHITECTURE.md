# Architecture

Apple Shortcuts uses a stored local pairing URL and sends POST JSON. Windows receives requests in the signed-in user's session, avoiding the SSH service/session-isolation problem. The foreground setup runs only while pairing; the same EXE can run as a background receiver. Installation copies to LocalAppData, and optional HKCU Run enables start-at-login. The app does not enable OpenSSH, change network profiles, open router ports, or install services.

Protocol: `/v1/{token}/{operation}` with ping, send-text, receive-text, send-file, receive-file. `send-file` takes name and Base64 data. Responses contain `ok`, with text, name/data or message as appropriate. Errors use HTTP status codes. File payload limit: 20 MiB before encoding. A local-only stop endpoint is used by the setup window. Token is persistent until manually removed when receiver is stopped. A new IP requires re-pairing.
