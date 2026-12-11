# Third-party software

SpoolUp itself is [MIT licensed](LICENSE). This page lists the third-party
software it ships or uses, and where their licenses are.

## Shipped with SpoolUp

| software | where | license |
|---|---|---|
| [Node.js](https://nodejs.org) | inside `TabletDeckServer.exe`, which packs the Node.js runtime with the server | [Node.js license](https://github.com/nodejs/node/blob/main/LICENSE): MIT, plus the licenses of the libraries Node.js bundles (OpenSSL, V8, ICU, libuv, zlib and others) |
| [Barlow Condensed](https://github.com/jpt/barlow), [Big Shoulders Display and Big Shoulders Stencil Display](https://github.com/xotypeco/big_shoulders), [Cinzel](https://github.com/NDISCOVER/Cinzel), [Cormorant Garamond](https://github.com/CatharsisFonts/Cormorant), [Jost](https://github.com/indestructible-type/Jost) (fonts) | `public/deadfront/fonts/`, the lettering of the Deadfront interface; packed into `TabletDeckServer.exe` with the rest of the deck | [SIL Open Font License 1.1](public/deadfront/fonts/OFL.txt) |
| [Dosis](https://github.com/googlefonts/dosis-vf), [Jost](https://github.com/indestructible-type/Jost), [Poiret One](https://github.com/alexeiva/poiretone), [Cormorant Garamond](https://github.com/CatharsisFonts/Cormorant) (fonts) | `public/strata/fonts/`, the lettering of the Strata interface: Dosis on Drake's glass (with Big Shoulders Stencil Display from the row above), the other three on Origin's; packed into `TabletDeckServer.exe` with the rest of the deck | [SIL Open Font License 1.1](public/strata/fonts/OFL.txt) |

The installer puts the full license text of the exact Node.js version it
contains, and the fonts' license, in `THIRD-PARTY-NOTICES.txt`, next to `LICENSE.txt` in SpoolUp's
install folder. The build writes that file from the Node.js it packs (see
[Building the installer](docs/DEVELOPMENT.md#building-the-installer)).

The key sender, voice listener, sound player and app window (`native/*.cs`)
contain no third-party code. They use parts of Windows (`SendInput`, WinMM's
`waveOut`, the .NET Framework and its speech recognition), which come with
Windows and aren't shipped.

### The Android app

The Android app (`android/`, `SpoolUp-<version>.apk`) includes these libraries,
all under the [Apache License 2.0](https://www.apache.org/licenses/LICENSE-2.0):
[AndroidX](https://developer.android.com/jetpack/androidx) (Core, Activity,
SplashScreen and CameraX, by Google) and [ZXing](https://github.com/zxing/zxing)
core (QR code reading, on the device only), plus the
[Kotlin standard library](https://kotlinlang.org) (Apache 2.0). The iPhone and
iPad app (`ios/`) uses only Apple's frameworks.

### Star Citizen data

`data/sc-actions-4.10.json` lists Star Citizen 4.10's action names, English
labels and default keys, as the game's own `defaultProfile.xml` and
`global.ini` give them; they belong to Cloud Imperium Games. SpoolUp uses them
only to check and place its own keybinds, and never shows them to players.

`data/sc-api-actions.json` lists the names of the 112 actions Star Citizen's
local service listed on two 5.0 PTU builds, each with its action map. The names
are the game's too. Which actions were listed comes from the lists three
community projects recorded in their own game sessions and published
([Sokren/sc-telemetry-deck](https://github.com/Sokren/sc-telemetry-deck),
[city028/sc-telemetry](https://github.com/city028/sc-telemetry) and
[greenygh0st/sc-telemetry](https://github.com/greenygh0st/sc-telemetry)); which
of them SpoolUp sends (`route`, `why`, `hold`) is SpoolUp's own.

The game connection itself (`gamelink.js`, `sclocal.js`, `scschema.js`,
`grpcwire.js`, `gamestate.js`) was written for SpoolUp and contains no code
from those or other projects. SpoolUp ships no copy of the game's data
definitions: it reads them from your own `StarCitizen.exe`
([docs/GAMELINK.md](docs/GAMELINK.md)).

## Used, but not shipped

- **Theme fonts:** Black Ops One, Chakra Petch, Cinzel, Comfortaa, Exo 2,
  Marcellus, Montserrat, Oxanium, Rajdhani, Saira Condensed and Saira Stencil One,
  under the [SIL Open Font License](https://openfontlicense.org). The tablet
  loads them from [Google Fonts](https://fonts.google.com); SpoolUp doesn't
  include the font files.
- **Build tools:** [postject](https://github.com/nodejs/postject) and
  [rcedit](https://github.com/electron/rcedit) (the `devDependencies` in
  `package.json`) and [Inno Setup](https://jrsoftware.org/isinfo.php) are used
  to build the installer, but aren't part of it.
