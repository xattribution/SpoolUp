# Agent guidelines

Instructions for AI coding agents (and a quick start for human contributors)
working on SpoolUp. Read this first, then
[docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) for the details it points to.

## What the project is

SpoolUp turns a tablet, phone or Stream Deck into a control deck for Star
Citizen. One native program on the gaming PC, `SpoolUp.exe` (the core), reads
the game's live state through Star Citizen's official Game Telemetry service
and serves the deck to devices on the home network. A press goes to the game
through `TriggerGameAction` where the game lists the action, otherwise as the
player's own keybind with Windows' `SendInput`. It's a free fan project, not
affiliated with Cloud Imperium Games.

| path | what it is |
|---|---|
| `cmd/spoolup` | `SpoolUp.exe`: flags, tray shell, log file, `--diagnose` |
| `internal/` | the core's packages (one line each in DEVELOPMENT.md): `app` wires them; `dispatch` is the one press path; `telemetry`, `scfiles`, `rules`, `auth`, `lights`, `tray`… |
| `deck/` | the deck (zero-dependency ES modules, four themes) |
| `data/` | the hand-maintained source of truth: `actions.json`, `stations.json`, `alerts.json` (+ `alerts.tests.json`), `icons.json`, `i18n.json`, `triggerable.json`, and Star Citizen 4.10's defaults (`sc-actions-4.10.json`, `sc-contexts.json`) |
| `cmd/spoolup-sd`, `internal/sdplugin`, `streamdeck/` | the Stream Deck plugin, its manifest and profiles, and its build tool `sdbuild` |
| `android/` | the Android app (a native shell around the deck) |
| `cmd/scmock`, `internal/mockgame` | a simulated game speaking the telemetry protocol |
| `tools/catalog/` | `check.js` (the data gate), `triggerable.js`, the icon contact sheet |
| `scripts/` | `build.ps1` (the release build), `release-notes.js`, `build-site.js` |
| `site/` | the website on GitHub Pages |
| `docs/` | `PROTOCOL.md` (the contract every client follows), `DEVELOPMENT.md`, `DESIGN.md`, `ANDROID.md`, `REAL-GAME-CHECKLIST.md` |

## Ground rules

These keep SpoolUp safe next to an online game and within the Star Citizen
Developer Terms. Don't change them without the owner's explicit agreement:

- **One press per tap.** One deliberate touch, key or dial step sends one
  `act`, and the core presses once. No macros, sequences, repeats, or timers
  that press. A swipe that pages the deck presses nothing. A `hold` is held
  only while the player holds it.
- **Display never triggers actions.** Telemetry and alerts update what's
  shown, lights and sounds; they never cause a press, in the core, the deck,
  the Stream Deck plugin or a theme.
- **The game is never touched.** No reading or writing game memory, no
  injection, no hooks, no traffic to game servers. The only live data source
  is the official telemetry service on the PC. Game files read:
  `actionmaps.xml`, `user.cfg`, the profile's `attributes.xml` (the telemetry
  passphrase, never logged or shown), `build_manifest.id`, and the RSI
  Launcher's log (to find installs). Written, only on the player's click:
  SpoolUp's telemetry lines in `user.cfg` (with a backup; undo removes exactly
  them) and `SpoolUp-Keyboard.xml` in `Controls\Mappings`. Nothing else. The
  RSI hangar window (`internal/hangar`) reads the player's pledge list on RSI's
  website, never the game, and only after the player's click.
- **Presses reach only Star Citizen**: through `TriggerGameAction`, or through
  `SendInput` only while Star Citizen is the foreground window. Every new way
  of pressing goes through `internal/dispatch`.
- **Releases always go through.** A key or hold that went down comes up: on
  `up`, focus loss, disconnect, a silent client (5 s), after 2 minutes, and at
  quit.
- **Pairing is required.** The WebSocket and every `/api/*` route need a device
  token (stored hashed, revocable); wrong tokens are rate limited. The window's
  `/api/bridge/*` routes answer only loopback, with no token, same-origin and
  JSON-only. New routes follow the same rules; don't add unauthenticated ones
  beyond the documented probes.
- **No tracking.** No accounts, analytics or new network calls. The only
  outgoing requests are the update check to GitHub (off with a setting), which
  never downloads anything, and the RSI hangar window: a WebView2 window that
  opens only on the player's click, lets its page go only to
  robertsspaceindustries.com (frames anywhere, for sign-in checks), keeps its
  own profile in `%APPDATA%\SpoolUp\browser`, and takes model, maker and the
  player's ship names from the page, nothing else. Lights talk only to devices
  the player adds.
- **Follow the Star Citizen Developer Terms.** Everything stays free (no fees,
  ads, paywalls, paid features); no automation; the player initiates every
  command; telemetry stays on the player's PC and their own devices on the
  local network, and is never sent elsewhere, pooled or kept beyond what a
  feature needs. No game artwork or logos.

## Code conventions

- **Match the surrounding code:** naming, comment density and idiom. Comments
  explain why, not what.
- **Go: the standard library only.** No modules in `go.mod`, no cgo; Windows
  APIs through `syscall`. Code must still build on other systems (stubs
  behind build tags).
- **The deck: zero-dependency ES modules, no build step**, working in Safari
  (iPad, iPhone) and Chrome (Android) and the Android WebView. Themes use only
  the theme API in [deck/README.md](deck/README.md) and keep its rules (unknown
  is not off, flashing at most 2 Hz, nothing flashes with Calm alerts, color is
  never the only signal).
- **Translations:** every player-facing string in English, Spanish, French and
  German (`deck/i18n/extras.json`, `data/i18n.json`, the catalog's `i18n`,
  `internal/winui/i18n.go`, the tray's labels, the Android `values-*`).
- **Design:** follow [docs/DESIGN.md](docs/DESIGN.md).
- **American spelling only**, in every English string, comment, doc and
  identifier: center, color, gray, favorite, behavior, organize, license
  (noun), canceled, labeled, toward, traveling.

## Source-of-truth data

`data/*.json` is edited by hand (no generators) and embedded into
`SpoolUp.exe`. Each has a gate:

| file | checked by |
|---|---|
| `actions.json`, `icons.json`, `triggerable.json`, `i18n.json` | `node tools/catalog/check.js` |
| `stations.json`, the widget models | `node deck/js/core/check-models.mjs` |
| `alerts.json` | `alerts.tests.json` via `go test ./internal/rules` and `node deck/js/core/rules.test.mjs` |
| the telemetry field numbers | `go test ./internal/telemetry` (`SC_TELEMETRY_PROTO` points at CIG's `.proto` files; skipped without them) |

An action id is the game's own action name. Don't rename action, station or
widget ids without saying so: the Stream Deck profiles and players' saved
settings use them.

## Checking your work

There's no single test runner, so check by hand before you call a change done:

1. `go vet ./...` and `go test ./...` (or `npm run check`, which also runs the
   two below).
2. `node tools/catalog/check.js` and the deck's node tests
   (`deck/js/core/*.test.mjs`, `check-models.mjs`); `node tools/copycheck.mjs`
   for player-facing text; `node --check` every JavaScript file you changed.
3. Run it with the simulated game: `go run ./cmd/spoolup --demo tour --dev .
   --console` (presses no keys; `--dev .` serves `deck/` and `data/` from disk).
   Open the deck at a phone and a tablet size; the deck alone runs with
   `?demo` (`node deck/dev-server.mjs`).
4. For visual changes, take screenshots in each theme you touched.
5. `powershell -File scripts\build.ps1` for anything touching the build or the
   Stream Deck plugin.

Say what you couldn't check. The real game, real Stream Deck hardware, real
lights and the Android app on a device can't be tested in CI or by an agent;
never report them as tested if they weren't
([docs/REAL-GAME-CHECKLIST.md](docs/REAL-GAME-CHECKLIST.md) is the list).

## Docs and releases

- **Every user-facing change** gets a line in the top section of
  `CHANGELOG.md`, and the README (and `site/` if it lists the feature) is
  updated in the same change. Protocol changes update `docs/PROTOCOL.md`.
- **The version** lives in `package.json` only; the build stamps it into the
  exe, the Stream Deck manifest and the Android app. A release is a commit with
  the new version and its `CHANGELOG.md` section, then a `v<version>` tag; the
  Release workflow builds, signs and publishes it. Don't tag or release without
  the owner.
- **Pushing to `main` publishes the website** when it touches `site/`,
  `deck/`, `data/` or `docs/img/`.

## Git

- Short, imperative commit subjects ("Add a Mining station"), with a body that
  explains what changed and why when it isn't obvious.
- Never force-push, rewrite history or delete branches or tags on GitHub
  without the owner's explicit OK.
- Keep unrelated changes in separate commits.

## Privacy

Nothing from a real machine goes into commits, docs, screenshots or the build:
no real IP addresses, tokens, pairing codes, telemetry passphrases, user names
or local paths. Use the examples `http://192.168.1.20:8765` and pairing code
`1a2b3c4d`. Settings, devices and logs live in `%APPDATA%\SpoolUp`, never in
the repository.
