# Third-party notices

SpoolUp itself is [MIT licensed](LICENSE). This page lists what SpoolUp
ships or uses that isn't its own, and where the licenses are.

## Go

`SpoolUp.exe` and `spoolup-sd.exe` are built with [Go](https://go.dev) and
contain its runtime and standard library (BSD 3-Clause,
[license](https://go.dev/LICENSE)). SpoolUp uses no other Go modules.

## Fonts

The deck ships these fonts as self-hosted latin-subset WOFF2 files, all under
the [SIL Open Font License 1.1](https://openfontlicense.org), which allows
bundling them with software. Details and sources are in
[deck/fonts/LICENSES.md](deck/fonts/LICENSES.md). SpoolUp's window on the PC
draws with the same family as TrueType files (GDI can't read WOFF2):
`assets/fonts/` holds Saira and Saira Semi Condensed in Medium and SemiBold
from the font's own repository (<https://github.com/Omnibus-Type/Saira>,
`Saira/fonts/ttf/`), cut to Latin, Latin-1 and Latin Extended-A, with the
license beside them in [assets/fonts/OFL.txt](assets/fonts/OFL.txt).

| font | where | author | copyright |
|---|---|---|---|
| Saira, Saira Semi Condensed | `deck/fonts/` (every theme, the Bridge) | Omnibus-Type (Héctor Gatti and the Omnibus-Type team) | Copyright 2016 The Saira Project Authors |
| Saira, Saira Semi Condensed (Medium, SemiBold) | `assets/fonts/` (SpoolUp's window, inside `SpoolUp.exe`) | Omnibus-Type (Héctor Gatti and the Omnibus-Type team) | Copyright 2020 The Saira Project Authors |
| Barlow Condensed | `deck/themes/ironclad/fonts/` | Jeremy Tribby | Copyright 2017 The Barlow Project Authors |
| DSEG7 Classic | `deck/themes/ironclad/fonts/` | keshikan | Copyright (c) 2017, keshikan, with Reserved Font Name "DSEG" |
| Barlow Condensed, Big Shoulders Display | `deck/themes/deadfront-steel/fonts/` | Jeremy Tribby; Patric King | Copyright 2017 The Barlow Project Authors; Copyright 2019 The Big Shoulders Project Authors |
| Cinzel | `deck/themes/deadfront-brass/fonts/` | Natanael Gama | Copyright 2020 The Cinzel Project Authors |
| Cormorant Garamond | `deck/themes/deadfront-brass/fonts/` | Christian Thalmann | Copyright 2015 The Cormorant Project Authors |
| Jost | `deck/themes/deadfront-brass/fonts/` | Owen Earl (indestructible type*) | Copyright 2020 The Jost Project Authors |

## The Android app

The Android app (`android/`, `SpoolUp-<version>.apk`) includes these libraries,
all under the [Apache License 2.0](https://www.apache.org/licenses/LICENSE-2.0):
[AndroidX](https://developer.android.com/jetpack/androidx) (Core, Activity,
SplashScreen, WebKit and CameraX, by Google) and [ZXing](https://github.com/zxing/zxing)
core (QR code reading, on the device only), plus the
[Kotlin standard library](https://kotlinlang.org) (Apache 2.0). It also
carries a copy of the deck and its fonts (above) for the offline demo.

## Star Citizen

SpoolUp includes no code, artwork or logos from Cloud Imperium Games.

- **Game Telemetry.** SpoolUp's telemetry client (`internal/telemetry`,
  `internal/pb`) is SpoolUp's own code. Its message layout and field numbers
  were implemented from the `.proto` files CIG publishes in the Star Citizen
  SDK, under the Star Citizen Developer Terms and Licence; the `.proto` files
  themselves are not included. The service is documented at
  <https://developers.robertsspaceindustries.com/sc/sdk/5.0.0/telemetry/>.
- **Game data.** `data/sc-actions-4.10.json` lists Star Citizen 4.10's action
  names, English labels and default keys, as the game's own
  `defaultProfile.xml` and `global.ini` give them, and `data/sc-contexts.json`
  which action maps are active together. `data/triggerable.json` lists the
  action names the game lets a client trigger, as the action list shipped with
  CIG's StarDeck gives them. These names and binds belong to Cloud Imperium
  Games; SpoolUp uses them only to find and press the player's own binds and
  to place its optional keybind profile.

Star Citizen, Roberts Space Industries and Cloud Imperium are trademarks of
Cloud Imperium Games. SpoolUp is unofficial and independent, and neither
endorsed nor supported by Roberts Space Industries or Cloud Imperium Games.

## Used, but not shipped

- **Microsoft Edge** (part of Windows) shows the SpoolUp window and, at build
  time, draws the Stream Deck plugin's images.
- **Gradle** and the **Android Gradle Plugin** build the Android app.
