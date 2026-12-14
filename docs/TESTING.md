# Testing

## Automated checks

Run the following from the repository root on Windows:

```powershell
go test ./...
python ios/build_shortcut.py
go build -trimpath -ldflags='-s -w -H windowsgui' -o dist/NativeDrop.exe ./cmd/nativedrop
```

The Go tests cover QR generation, Unicode text, binary file integrity, image transfers, filename validation, authentication and restricted SSH operations. The shortcut generator validates the binary plist and action references.

## Device checks

Use the signed shortcut and the Windows executable on the same private network. Copy a text item, a file and a screenshot in turn, then run the corresponding send or receive action. Compare the received contents with the source. Closing the setup window should leave the receiver running; stopping it should revoke pairing.

The preview script generates Windows screenshots using demonstration pairing information without starting a receiver.
