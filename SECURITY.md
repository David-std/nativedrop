# Security and privacy

Experimental trusted-LAN alpha only. The pairing URL is a bearer credential, not a cryptographic channel: anyone who captures HTTP traffic may recover it and read or change clipboard contents. Do not use with sensitive information or on public/shared networks. No cloud service is used. Use private-profile firewall access only, never router port forwarding. Do not share QR screenshots or pairing files. Close the receiver with the stop button after testing.

The server restricts requests to local IPv4 subnets/loopback, requires the randomly generated 128-bit token, rejects browser Origin headers, caps JSON/file sizes and rejects unsafe Windows filenames. These measures do not protect against a malicious local peer that intercepts the token. The cache is not encrypted, and file retention is manual. The app does not monitor clipboard history but can read/write the current clipboard on authenticated requests.

Before public release: implement an authenticated encrypted transport with a usable iOS trust flow, pairing expiry/revocation, robust firewall/profile restriction, cache retention limits, safe updates, signed Windows release, and real-device test coverage. Report security issues privately to the repository owner once a contact is established. Do not publish active pairing credentials in issues or logs.
