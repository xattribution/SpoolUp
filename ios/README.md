# SpoolUp for iPhone and iPad

A SwiftUI shell around the deck the PC serves, like the Android app: it finds the PC
(Bonjour), scans its QR code, keeps the pairing token in the Keychain and the screen on, and
has the deck bundled for an offline demo.

```sh
node ios/bundle-deck.mjs       # the deck for the offline demo, into ios/Deck/
open ios/SpoolUp.xcodeproj     # scheme SpoolUp
```

`window.SpoolUpApp` is in `SpoolUp/Bridge.swift`. Bundle ID `dev.xattribution.spoolup`.
