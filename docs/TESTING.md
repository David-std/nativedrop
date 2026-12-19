# Testing

## Automated checks

Run the following from the repository root on Windows:

```powershell
go test ./...
python ios/build_shortcut.py
go build -trimpath -ldflags='-s -w -H windowsgui' -o dist/NativeDrop.exe ./cmd/nativedrop
```

The Go tests cover QR generation, Unicode text, binary file integrity, image transfers, filename validation, authentication and restricted SSH operations. The shortcut generator validates the binary plist and action references.

To exercise the multicast socket on the current Windows network, run:

```powershell
$env:NATIVEDROP_LIVE_MDNS='1'
go test -v ./cmd/nativedrop -run TestLiveMDNS -count=1
Remove-Item Env:NATIVEDROP_LIVE_MDNS
```

The test sends a real multicast query through the preferred active interface, receives the unicast DNS response and checks the advertised address. It does not require a real pairing secret.

## Device checks

Use the signed shortcut and the Windows executable on the same private network. Copy a text item, a file and a screenshot in turn, then run the corresponding send or receive action. Compare the received contents with the source. On iPhone, paste the received text and screenshot into a compatible app. For documents, presentations, archives, videos and audio, confirm that the native share sheet appears and Save to Files preserves the original filename and contents. Canceling the share sheet should not revoke the pairing. After automatic pairing, switch between home Wi-Fi and the iPhone hotspot without scanning again. Where local multicast is blocked, try direct-address pairing. Closing the setup window should leave the receiver running; stopping it should revoke pairing.

The preview script generates Windows screenshots using demonstration pairing information without starting a receiver.
