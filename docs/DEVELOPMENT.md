# Developing SpoolUp

How SpoolUp 3 is put together, how to run and test it, and how a release is
built and signed. The rules every change keeps are in
[AGENTS.md](../AGENTS.md); the protocol between the core and its clients is
[PROTOCOL.md](PROTOCOL.md).

- [Architecture](#architecture)
- [Running from source](#running-from-source)
- [The simulated game](#the-simulated-game)
- [Testing](#testing)
- [The deck and themes](#the-deck-and-themes)
- [The catalog and stations](#the-catalog-and-stations)
- [Alert rules](#alert-rules)
- [The Stream Deck plugin](#the-stream-deck-plugin)
- [Android](#android)
- [Lights](#lights)
- [Building a release](#building-a-release)
- [Releases and signing](#releases-and-signing)
- [The real game](#the-real-game)
- [iOS](#ios)
- [Future work](#future-work)

## Architecture

### Processes

| process | where | what |
|---|---|---|
| `SpoolUp.exe` (the core) | the gaming PC | one Go program: the telemetry client, the press path, the alert engine, the HTTP/WebSocket server for decks, DNS-SD, lights, the tray icon and SpoolUp's window |
| Star Citizen | the gaming PC | serves Game Telemetry (gRPC, `127.0.0.1:2942`) when it's turned on; receives `TriggerGameAction` calls and `SendInput` keys |
| SpoolUp's window | the gaming PC | a native Win32 window inside `SpoolUp.exe` (`internal/winui`), drawn by SpoolUp itself with GDI and GDI+; no browser engine |
| decks | tablets, phones, the PC | the deck page from the core (`deck/`), in a browser or the Android app's WebView |
| `spoolup-sd.exe` | the gaming PC | the Stream Deck plugin, started by the Stream Deck app; a protocol client of the core |

### Data flow

```
 Star Citizen ──TelemetryStream (gRPC, 127.0.0.1)──► telemetry ─► state ──patches──► hub ─► decks, Stream Deck
      ▲   ▲                                                         │
      │   │                                                         ├─► rules ─► alerts ─► hub, lights
      │   └──TriggerGameAction (gRPC) ◄─┐                           │
      │                                 ├── dispatch ◄── act ◄── hub ◄── a deliberate touch, key or dial step
      └──SendInput keys (focus only) ◄──┘        ▲
                                                 └── binds: scfiles (actionmaps.xml) + data/actions.json
```

State only ever flows outward to displays; the only way into the game is
`dispatch`, and only from an `act` a client sent.

### Packages

| package | one line |
|---|---|
| `spoolup` (root, `assets.go`) | embeds `deck/`, `data/` and the window's fonts and icon (`assets/`), so the core is one file |
| `cmd/spoolup` | `SpoolUp.exe`: flags, the single-instance lock, the desktop shell (window and tray), log file, `--diagnose` |
| `internal/app` | the composition root: settings, pairing, catalog, state, rules, press path, game watcher, HTTP routes, `Control` (what the window and the `/api/bridge/*` routes call), diagnostics |
| `internal/winui` | SpoolUp's window: its own thread and message loop, a small retained widget layer over GDI+ (shapes, icons from SVG paths) and GDI (ClearType text in Saira), per-monitor DPI, real EDIT controls for text fields; repaints only what changed |
| `internal/dispatch` | the one press path: `TriggerGameAction` when listed, else the player's bind by keys with the focus check |
| `internal/keys` | binds to scancodes, `SendInput`, press scheduling and guaranteed releases |
| `internal/telemetry` | the Game Telemetry client: gRPC over cleartext HTTP/2 on `net/http` |
| `internal/pb` | a minimal protocol buffers wire codec |
| `internal/state` | the PROTOCOL §4 state tree and its dotted-path patches |
| `internal/rules` | the alert engine over `data/alerts.json` |
| `internal/catalog` | loads and indexes `actions.json`, `stations.json`, `triggerable.json` |
| `internal/scfiles` | finds installs, reads binds, versions and telemetry settings; edits `user.cfg` on request |
| `internal/profile` | builds and installs the optional "SpoolUp Keyboard" control profile |
| `internal/auth` | device pairing, tokens (stored as SHA-256) and rate limits |
| `internal/hub`, `internal/wsclient` | WebSocket server and client (RFC 6455) |
| `internal/web` | static files, security headers, JSON helpers, the PC-only check |
| `internal/discovery` | DNS-SD responder for `_spoolup._tcp` |
| `internal/qr` | QR codes for the pairing link |
| `internal/config` | settings in `%APPDATA%\SpoolUp\config.json`, `local.json` for local plugins |
| `internal/tray` | notification-area icon and menu, Start with Windows, the single-instance lock (and `--instance` names) |
| `internal/update` | the daily GitHub release check |
| `internal/lights` | lighting outputs (WLED, Hue, Govee, Razer Chroma, OpenRGB, Home Assistant) |
| `internal/mockgame` | a simulated game serving the telemetry protocol (and, for `haul`, writing a Game.log) |
| `internal/store` | the shared local store every module uses: event log, snapshots, migrations, `.spoolup` bundles ([CARGO.md](CARGO.md#the-store)) |
| `internal/cargo` | SpoolUp Cargo: contracts, lines, runs, payouts, leg book, fleet, preferences, its view ([CARGO.md](CARGO.md)) |
| `internal/cargo/plan` | the run planner (pickup and delivery with deadlines, capacity and a LIFO hold) |
| `internal/cargo/uex` | optional community trade data (UEX), off by default |
| `internal/hangar` | the RSI hangar window (WebView2 over `syscall`, RSI's site only) and `read.js`, which reads the ships from the pledges page (`--dev . --hangar-url` with `testdata/serve.mjs` for a local copy) |
| `internal/mcp` | the assistant's MCP server (`/mcp`, `SpoolUp.exe --mcp`) with its fixed read-and-propose tools |
| `internal/gamelog` | the shape of one Game.log entry, shared by the reader and SpoolUp Cargo |
| `internal/sdplugin/…` | the Stream Deck plugin: its link to the core, rendering, the Stream Deck app protocol |
| `internal/winres` | writes the `.syso` with the icon, version and manifest |
| `cmd/scmock`, `cmd/traytest`, `internal/lights/cmd/lightstest` | development tools (below) |

### First start

`SpoolUp.exe` needs nothing else on the PC. On first start it creates
`%APPDATA%\SpoolUp` (settings `config.json`, paired devices `devices.json`,
`local.json` with the port and a token for plugins on the same PC, and
`logs\spoolup.log`, which rolls over at 2 MB), finds the game (the running
game, the RSI Launcher's log, the usual folders on every fixed drive), listens
on port 8765 on all interfaces, answers DNS-SD, and opens its window.
Windows may ask whether to allow it on the network; if devices still can't
reach it, the window shows why (a firewall block) and its
**Allow devices** asks Windows, with an elevation prompt, to remove SpoolUp's inbound
rules and add one allowing the local subnet on every kind of network.
Start with Windows is off by default (the setting and the tray item write the
player's Run key, `"…\SpoolUp.exe" --background`). A second start brings the
first one's window forward. Closing the window (or Esc) puts it away; SpoolUp
keeps running in the tray until Quit. While hidden the window costs nothing:
it reads no status and frees its drawing buffer. The window remembers its size
and place in `config.json` (`window`).

## Running from source

You need Go (the version in `go.mod` or newer) and Node.js 20 or newer for
the checks. Nothing to download: there are no Go modules or npm packages.

```
go run ./cmd/spoolup --demo tour --dev . --console   # simulated game, presses nothing, deck/ and data/ from disk
go run ./cmd/spoolup --dev . --dry-run --console     # the real game, logging what it would press
```

Flags (`SpoolUp.exe --help`):

| flag | what |
|---|---|
| `--port N` | port for decks (default the setting, 8765) |
| `--listen ADDR` | the address to listen on (default all interfaces; `127.0.0.1` keeps a test copy off the network and away from Windows' firewall prompt) |
| `--data-dir DIR` | settings and devices folder (default `%APPDATA%\SpoolUp`) |
| `--dev REPO` | serve `deck/` and `data/` from this folder instead of the embedded copies |
| `--dry-run` | press no keys and trigger nothing; log what would be pressed |
| `--telemetry HOST:PORT` | the game's telemetry address (default `127.0.0.1` and the port from `user.cfg`, 2942) |
| `--demo [SCENARIO]` | a simulated game (`idle`, `flight`, `combat`, `onfoot`, `tour`; default `tour`); implies `--dry-run`; writes into the game's folder (live data, the keybind profile) only when one is set in Settings |
| `--no-discovery` | don't answer DNS-SD |
| `--no-window`, `--background` | don't show the window at start (`--background` is what Windows starts at sign-in) |
| `--no-tray` | no tray icon and no single-instance lock (several cores side by side) |
| `--instance NAME` | a second, isolated SpoolUp beside the player's: its own single-instance lock, window class and Start with Windows entry (use with `--data-dir` and `--port`) |
| `--ui-scale F` | draw the window at this scale (1.25, 1.5, 2) instead of the display's, to check layouts on one screen |
| `--console` | show the log in a console window or the terminal |
| `--diagnose` | print the diagnostics report (from the running SpoolUp, or a four-second look) and quit |
| `--version` | print the version and quit |

A plain `go build ./cmd/spoolup` gives a console program without an icon,
which is fine for development; `scripts/build.ps1` makes the release exe.

## The simulated game

`internal/mockgame` serves the game's `GameTelemetryService` (cleartext
HTTP/2 gRPC) from a small simulation of a ship and a player, with scripted
scenarios. `--demo` runs it inside the core; `cmd/scmock` runs it alone or
works as a client:

```
go run ./cmd/scmock -addr 127.0.0.1:2942 -passphrase test -scenario combat     # a fake game
go run ./cmd/scmock -client 127.0.0.1:2942 -passphrase <the game's>            # watch a real stream
go run ./cmd/scmock -client 127.0.0.1:2942 -passphrase <…> -press v_toggle_landing_system   # one press
```

Scenarios: `idle`, `flight`, `combat`, `onfoot`, `tour` and `haul`. `haul` is a cargo run
for SpoolUp Cargo (three contracts, two quantum jumps, a payout in full, a
failed contract, a death with cargo aboard, a payout paid short) and writes
a synthetic Game.log to a temporary folder that the core reads as it would
the game's; `--demo haul` keeps cargo's store in memory, so a demo never
writes the player's data. SpoolUp Cargo's design, inference rules, planner
and tests are in [CARGO.md](CARGO.md).

The deck also has its own simulated game for the website and tests
(`deck/js/core/demo.js`, `?demo`), with no core at all.

## Testing

```
npm run check            # everything below
go vet ./...
go test ./...            # includes end-to-end tests of the core against the mock game
node tools/catalog/check.js
node deck/js/core/rules.test.mjs
node deck/js/core/actions.test.mjs
node deck/js/core/alerts.test.mjs
node deck/js/core/input.test.mjs            # hold and release
node deck/js/core/stations.test.mjs         # following the game
node deck/js/core/check-models.mjs
node tools/copycheck.mjs    # player-facing copy: banned phrases, em dashes, long sentences (warnings)
```

`go test ./internal/telemetry` also checks every field number against CIG's
published `.proto` files when it can find them: set `SC_TELEMETRY_PROTO` to the
SDK's `crates/sc-telemetry-proto/proto/sc/game/telemetry/v1` folder (they are
not in this repository). Without them that test skips.

`cmd/traytest` runs the tray alone. To try the window next to a running
SpoolUp without touching it, run a test copy:
`SpoolUp.exe --demo tour --instance test --port 8860 --data-dir <temp> --listen 127.0.0.1 --no-discovery`.
The deck's dev server, `node deck/dev-server.mjs`, serves the deck without a
core.

CI (`.github/workflows/ci.yml`) runs gofmt, `node --check`, the checks above and
an unsigned build on every push and pull request, and the Android unit tests,
lint and a debug build.

## The deck and themes

The deck is plain ES modules, CSS and SVG with no build step: the core serves
`deck/` as it is. [deck/README.md](../deck/README.md) is the reference: the
layout, the rules a theme must keep, the theme API, widget models, input
modes, alerts and the app bridge (`window.SpoolUpApp`). A theme is a folder
`deck/themes/<id>/` with `theme.js` and `theme.css`, listed in
`deck/themes/themes.json`. [DESIGN.md](DESIGN.md) says what each theme is for.

## The catalog and stations

`data/actions.json` is the one list of actions (PROTOCOL §5), edited by hand.
Each entry's `id` is the game's action name; `keys` is the game's default key,
`map` the action map its bind is read from, `trigger` marks actions the game
lets a client trigger, `profileKey` the key the optional keybind profile adds
for an action with no default key, `state` the state it shows. Rules:

- Labels at most 18 characters, `short` at most 8, with `i18n` for es, fr, de.
- `trigger: true` exactly for the actions in `data/triggerable.json`, the
  snapshot of the game's list. `node tools/catalog/triggerable.js
  <actions.toml>` refreshes it from the list CIG's StarDeck ships; the core
  still asks the running game for the real list at every connect.
- Sorted by category, then id. `node tools/catalog/check.js` enforces all of
  this against PROTOCOL §4 and §5.
- Icons are in `data/icons.json` (see [DESIGN.md](DESIGN.md#icons));
  `tools/catalog/contact.html` shows them all (serve the repository folder and
  open it).

`data/sc-actions-4.10.json` and `data/sc-contexts.json` are Star Citizen
4.10's actions, default keys and which action maps are active together; the
core reads them for default binds and for placing the profile's keys.

`data/stations.json` lists the stations as ordered widgets, each with a
`context` that makes the deck follow the game; `node
deck/js/core/check-models.mjs` checks them against the widget models.

## Alert rules

`data/alerts.json` holds the rules. They are evaluated twice: by the core
(`internal/rules`), which raises alerts for every client and the lights, and by
the deck's demo (`deck/js/core/rules.js`, whose header documents the
semantics). `data/alerts.tests.json` is a shared set of test vectors that both
must pass: `go test ./internal/rules` and `node deck/js/core/rules.test.mjs`.
Change a rule, add its vectors, run both. An alert never presses anything.

## The Stream Deck plugin

`cmd/spoolup-sd` (on `internal/sdplugin`) is one process for every connected
Stream Deck. It finds the core through `%APPDATA%\SpoolUp\local.json`
(`SPOOLUP_LOCAL_JSON` overrides it for development), so it pairs itself. The
bundle's sources are `streamdeck/com.spoolup.deck.sdPlugin` (manifest,
property inspector, layouts) and `streamdeck/profiles.json` (one profile per
Stream Deck model, its pages by station).

```
go run ./streamdeck/tools/sdbuild                       # dist/streamdeck/SpoolUp.streamDeckPlugin
go run ./streamdeck/tools/sdbuild -check                # check a bundle already built
go run ./streamdeck/tools/contactsheet                  # every key in every state, as a picture
```

`sdbuild` builds (or, with `-exe`, takes) `spoolup-sd.exe`, copies the icons and
catalog from `data/`, stamps `-version` into the manifest, draws the PNG images
with headless Edge, writes the profiles, validates the bundle the way the
Stream Deck app reads it, and zips it. Double-clicking the
`.streamDeckPlugin` installs it in the Stream Deck app (7.1 or newer).

## Android

[ANDROID.md](ANDROID.md) covers the app: what it does, building, signing,
sideloading and Google Play. Its version comes from `package.json`. The build
copies `deck/` and `data/` into the APK for the offline demo.
`scripts/build.ps1 -Android` adds the APK to `dist\`.

## Lights

`internal/lights` drives the outputs; the core feeds them a severity and a
context (PROTOCOL, "Lighting outputs"). Settings, tokens included, are kept in
the settings folder and never shown back. `go run
./internal/lights/cmd/lightstest` tries outputs against real devices without
the app (`-discover`, `-add`, `-test`, `-scene critical -for 10s`), with its
own settings folder.

## Building a release

```
powershell -File scripts\build.ps1 [-SkipChecks] [-Android] [-Stage All|Exes|Package]
```

The script reads the version from `package.json` (the only place it's set) and:

1. runs the checks (go vet, go test, the catalog check, the deck's tests);
2. writes the Windows resources (icon, version, manifest) with
   `internal/winres/mksyso` into `cmd/spoolup` and `cmd/spoolup-sd` (not
   committed: they carry the version);
3. builds `dist\SpoolUp.exe` (a GUI program, `-trimpath -s -w`, the version in
   `internal/app.Version`) and `dist\spoolup-sd.exe`;
4. signs both when `SIGN_CMD` is set (below);
5. builds `dist\streamdeck\SpoolUp.streamDeckPlugin` around that
   `spoolup-sd.exe`, with the version in its manifest;
6. with `-Android`, builds the APK (a release build when a signing key is set
   up, else debug) as `dist\SpoolUp-<version>[-debug].apk`;
7. writes `dist\SHA256SUMS.txt` (sha256sum format) for the published files.

`-Stage Exes` does steps 1-4, `-Stage Package` steps 5-7 from the exes already in `dist\`, so
a signing service can work in between.

### Signing

`SIGN_CMD` signs one file: `$f` stands for the quoted file name and `$q` for a
quote, and it runs through `cmd.exe`. For example:

```
"C:\Program Files (x86)\Windows Kits\10\bin\<version>\x64\signtool.exe" sign /fd sha256 /tr http://timestamp.digicert.com /td sha256 /f cert.pfx /p <password> $f
```

Unsigned builds work, but Windows SmartScreen warns about an unknown publisher,
and antivirus tools are warier of a program that sends keys to other windows.

## Releases and signing

A release is a commit that sets the new version in `package.json` and adds its
`## <version>` section to `CHANGELOG.md`, then a `v<version>` tag (or the
Release workflow run by hand with **Publish**). `.github/workflows/release.yml`
then checks that the tag, `package.json` and `CHANGELOG.md` agree, builds with
`scripts/build.ps1`, signs, checks the signatures, and publishes
`SpoolUp.exe`, `SpoolUp.streamDeckPlugin` and `SHA256SUMS.txt`, with the notes
from `node scripts/release-notes.js <version>`. The `android` job attaches
`SpoolUp-<version>.apk` (and its `.sha256`) when the Android key is set up
([ANDROID.md](ANDROID.md#signing)).

**Code signing policy.** Published releases are always signed: a release run
with no signing set up stops before building. Only the Release workflow on
GitHub-hosted runners signs, from this repository; test builds and anything
built on a personal computer are never signed. The signing secrets are visible
only to the build step that signs. Committers, reviewers and approvers:
[xattribution](https://github.com/xattribution), with multi-factor
authentication on GitHub and the signing service. Signed files:
`SpoolUp.exe` and `spoolup-sd.exe` (inside the Stream Deck plugin), both built
from this repository with no third-party code beyond Go's standard library and
runtime. Three ways to sign, set in the repository's **Settings → Secrets and
variables → Actions**:

- **Azure Artifact Signing** (option C): [jsign](https://github.com/ebourg/jsign)
  7.6, pinned by its SHA-256, against an Artifact Signing account, as an app
  registration with the Certificate Profile Signer role, timestamped by
  `timestamp.acs.microsoft.com`. Secrets `AZURE_TENANT_ID`, `AZURE_CLIENT_ID`,
  `AZURE_CLIENT_SECRET`; variables `TD_SIGN_ENDPOINT` (the account's endpoint
  without `https://`, such as `wus2.codesigning.azure.net`) and `TD_SIGN_ALIAS`
  (`<signing account>/<certificate profile>`).
- **Your own certificate** (option A): a `.pfx` in the `SIGNING_CERT_PFX_BASE64`
  and `SIGNING_CERT_PASSWORD` secrets. It wins over option C when both are set.
- **SignPath** (option B; [SignPath Foundation](https://signpath.org) is free
  for open source once a project is well known): the `SIGNPATH_API_TOKEN`
  secret and the `SIGNPATH_ORGANIZATION_ID` variable (`SIGNPATH_PROJECT_SLUG`
  and `SIGNPATH_POLICY_SLUG` if not `tablet-deck` and `release-signing`). The
  run uploads the two exes, waits up to an hour for the request to be approved
  in SignPath, and builds the plugin and checksums from the signed exes. The
  project's artifact configuration `app` must be:

  ```xml
  <?xml version="1.0" encoding="utf-8"?>
  <artifact-configuration xmlns="http://signpath.io/artifact-configuration/v1">
    <zip-file>
      <pe-file path="SpoolUp.exe"><authenticode-sign /></pe-file>
      <pe-file path="spoolup-sd.exe"><authenticode-sign /></pe-file>
    </zip-file>
  </artifact-configuration>
  ```

  Link the predefined GitHub.com trusted build system, restrict the
  `release-signing` policy to `main` with yourself as approver, and give a CI
  user's API token to the workflow.

## The game connection

How the core talks to Star Citizen's Game Telemetry service, and why. Much of
it comes from the owner's earlier SpoolUp 2 game-link branch
(`gen/sweet-einstein-7mguuf`: `docs/GAMELINK.md` and
`docs/research/gamelink/DESIGN.md`), which was built from recordings and field
reports of real sessions; where it and the official SDK docs
(`telemetry-service.md` and the protos) disagree, the SDK wins.

| what | where | why |
|---|---|---|
| The action list is asked for again: on IN_GAME, when an actor or vehicle part first appears while it is empty, on ACTOR_SPAWN/RESPAWN, and every 20 s while live and empty (re-armed on reconnect) | `app/game.go` (`refreshActions`, `retryActions`) | the game lists nothing until the character is in the world, so asking once at connect found an empty list |
| MAP_INACTIVE and FAILED press the player's bind once (focus-checked) and send that action by keys for the session; UNKNOWN_ACTION leaves the list; FILTERED and RATE_LIMITED stay refusals | `dispatch` (`trigger`, `byKeys`) | field reports: mobiGlas, Star Map, visor wipe and emotes answer MAP_INACTIVE from a seat; doors, locks and ports answered FAILED on several ships while their keys worked |
| An unclear answer (no answer in 1.5 s, a lost connection after the request, UNSPECIFIED, an unknown status) is `unknown`, never keys, and pauses the game path: keys for 30 s doubling to 8 min, reset by a clear answer or a game restart | `dispatch` (`unclear`, `PauseFirst`) | a press the game may have taken must not be pressed again; a game that lists actions and answers none would otherwise make every press wait out the timeout (the branch's lesson) |
| `focus` actions (eject, self-destruct, emergency exit, quantum engage, every `danger` action) need Star Citizen in front on the game path too | `catalog` (`Focus`), `dispatch` | a tablet in another room mustn't eject the pilot while they are alt-tabbed |
| Each connection's acts go through one queue and worker, in order (64 deep, overflow `rate`, a release waits for room) | `app/ws.go` (`actWorker`) | acts ran in a goroutine each, so a quick tap's `up` could run before its `down` and leave a key held for two minutes |
| Discrete readings settle (3 frames or 150 ms), except right after SpoolUp's own press of the action that changes them; a missing part keeps its values for 3 s, except after leaving the seat or dying | `state/store.go` (`settle`, `Expect`), `state/normalize.go` (`SubFrameGrace`) | recordings show single-frame flickers (landed, crew role, gun readiness) and single frames without a part |
| Lamp and flag alerts hold 500 ms (`for` in `data/alerts.json`, not code) | `data/alerts.json` | the ship tests some lamps at power-up |
| NaN, infinities and ≥ 3e38 are unknown; ratios are clamped; a gauge without a max uses the game's scale (health %, oxygen 0..1); the turret's light amplification in a turret | `state/normalize.go`, `state/table.go` | the game fills "can't measure" with float32's maximum (radar altitude in space) |
| At most 60 frames a second reach the state (the newest is kept, the rest counted, their events carried); a frame over 64 KiB drops the connection for a minute (`unsupported`); the rules run at most 20 times a second | `telemetry/client.go`, `app/game.go` (`evalAlertsSoon`) | the game's frames are under 1 KiB at 20 a second; a misconfigured interval or another program on the port must not flood the core |
| Game.log is followed (only what was added; a long log as its first megabyte and its end) for the service lines: its port wins over `user.cfg`'s, "No services configured" becomes the Bridge detail `no-service`, listening on every interface a caution | `scfiles/gamelog.go`, `app/game.go` (`followGameLog`) | the branch's `gamelog.js`; builds have moved the port and shipped without the service |
| `user.cfg`: a link or a file with a second name is refused (the error lists the lines to add by hand), UTF-16 with or without a mark is refused, Disable removes every SpoolUp block, `external = 1` gives a warning | `scfiles/telemetry.go` | players link one `user.cfg` between channels; an atomic rename would cut the tie |
| `SpoolUp.exe --undo-game-setup` removes SpoolUp's lines and profile file from every install it finds | `app/undo.go`, `cmd/spoolup` | a way back without the window, for uninstalling or support |

The simulated game can start unspawned (`mockgame.Options.Unspawned`, then
`Server.Spawn()`), answer an empty list on demand (`SetListEmpty`) and count
list calls (`ListCalls`), for the list tests in `internal/app`.

Not taken from the branch: FILTERED falling back to keys (the SDK says
FILTERED means a menu or cutscene has the game, where keys would land too), a
focus check on every game action (only `focus` actions need it: an ordinary
game action can't land in another window), reading the protocol definitions
from the game's exe (SpoolUp 3 uses the published protos), a per-action
allowlist file (the game's own list and the catalog decide), and the trust
rule that waits for a field to show both values before using it (the official
schema says which fields exist; unknown stays unknown).

## The real game

The core has been tested against the simulated game only. The first time a
telemetry-capable build is available, go through
[REAL-GAME-CHECKLIST.md](REAL-GAME-CHECKLIST.md) in order. Where to look when
something is off: SpoolUp's window (its setup checks and **Log**),
`SpoolUp.exe --diagnose`, and `%APPDATA%\SpoolUp\logs\spoolup.log`.

## iOS

`ios/` is a SwiftUI shell around the deck the PC serves, like the Android app: Bonjour
discovery of `_spoolup._tcp`, the `/api/pair?request=probe` check before a deck loads, QR
scanning, `window.SpoolUpApp` (`Bridge.swift`), tokens per PC id in the Keychain, and the
deck bundled for an offline demo. Bundle ID `dev.xattribution.spoolup`.

```sh
node ios/bundle-deck.mjs    # before each build: the deck for the demo, into ios/Deck/
# on a Mac, in ios/:
xcodebuild test -project SpoolUp.xcodeproj -scheme SpoolUp -destination 'platform=iOS Simulator,name=iPad Pro 11-inch (M5)'
```

In a debug build, `simctl launch <device> dev.xattribution.spoolup -open <address or pairing link>`
opens a PC, and `-open demo` the demo.

## Future work

- A winget manifest, so `winget install SpoolUp` works (needs a signed release
  first).
- The layout editor, voice commands and other SpoolUp 2 features listed as
  removed in the [changelog](../CHANGELOG.md).
