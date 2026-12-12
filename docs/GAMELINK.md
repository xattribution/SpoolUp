# The game connection

For people changing SpoolUp. The game connection is how SpoolUp talks to a
service Star Citizen itself offers to programs on the same PC: it reads live state for
the deck's lamps and readouts (2.3) and can send a press as a game action
instead of keys (built, off by default, and unused until a build of the game
lists actions again). What a player sees is in the README's
[Game connection](../README.md#game-connection); why each choice was made is in
[research/gamelink/DESIGN.md](research/gamelink/DESIGN.md). A player reads
"game connection" everywhere; the code still calls it the game link, so file
names, module names, the `--game-link-setup` flag, setting keys and message
types keep that name, and so does this file.

**None of this has been run against Star Citizen.** It was built on Linux from
what community projects found, and tested against a made-up game and against
recordings and definitions from real sessions that are kept outside the
repository. [What still needs Windows and the game](#what-still-needs-windows-and-the-game)
lists what nobody has checked. Don't call any of it tested against the game
until someone has.

- [The game's service](#the-games-service)
- [The parts](#the-parts)
- [From a frame to a lamp](#from-a-frame-to-a-lamp)
- [The state of the connection](#the-state-of-the-connection)
- [Messages](#messages)
- [Game actions](#game-actions)
- [Set up Star Citizen](#set-up-star-citizen)
- [Rules](#rules)
- [Running it without the game](#running-it-without-the-game)
- [Tests](#tests)
- [When the game changes](#when-the-game-changes)
- [Known gaps](#known-gaps)
- [What still needs Windows and the game](#what-still-needs-windows-and-the-game)

## The game's service

Star Citizen's client can host a gRPC service,
`sc.game.telemetry.v1.GameTelemetryService`, on `127.0.0.1` (port 2942 unless
the player moved it), over plain HTTP/2 with no sign-in. Cloud Imperium Games
has published nothing about it; any patch can change or remove it.

| call | what it does |
|---|---|
| `TelemetryStream` | an empty request, then a frame about 14 to 19 times a second once the character is in the world. A frame is a snapshot of some parts (`vehicle`, `weapons`, `actor`, `turret` and more); on foot only `actor` arrives. Fields at their default value are left out. |
| `ListTriggerableActions` | the actions the game takes right now (112 names on the 5.0 PTU builds that served it). Empty before the character is in. |
| `TriggerGameAction` | one action by name, with an optional `hold_ms`. Whether it was taken comes back in a `status` field of the answer (`OK`, `FAILED`, `MAP_INACTIVE`, `RATE_LIMITED`, `UNKNOWN_ACTION`, `HOLD_NOT_ALLOWED`, `FILTERED`), not as a gRPC error. |

`grpc.health.v1.Health/Check` is answered too.

How it stands on 6 Dec 2026:

| build | switched on by | stream | actions |
|---|---|---|---|
| LIVE 4.10 | the user environment variable `GRPC_CLIENT_SERVER_ENABLED=true`, set before the RSI Launcher starts | yes | no: the call answers gRPC status 12 |
| 5.0 PTU to 23 Nov 2026 | `server.game.telemetry.enabled = 1` in `user.cfg`, and `server.game.telemetry.trigger.actions.enabled = 1` for actions | yes | yes |
| 5.0 PTU since 24 Nov 2026 | nothing: `Game.log` says `<GRPC Server> No services configured` | no | no |

When the service runs, `Game.log` says
`<GameTelemetry> Local services server is running on 127.0.0.1:2942`.

The data definitions (two protobuf definition files) aren't published. They
are inside `StarCitizen.exe`, and SpoolUp reads them from the player's own exe
on disk at run time. **The repository holds no copy of them**, in any form: no
`.proto`, no descriptor file, no table of field numbers. Field *names* appear
in `gamestate.js`, because that is how it reads a decoded frame.

## The parts

```
 tablets, voice                    server.js                           Star Citizen
 ──────────────  /ws (paired)  ┌──────────────────────────────┐
  tap, down, up ─────────────► │ queueTap ► tapButton         │ keys: keysender.exe ► SendInput
                               │   route(): keys or an action │
  state, tele   ◄───────────── │ buttonStates + gameStates    │
                               │              ▲               │
                               │         gamelink.js          │ gRPC over HTTP/2, 127.0.0.1 only
                               │  sclocal  scschema gamestate │ ────► TelemetryStream
                               │ gamelog.js (Game.log facts)  │       ListTriggerableActions
                               └──────────────────────────────┘       TriggerGameAction
 app window ◄─ @ui {t:"gamelink"} ─ server      window ─ set liveState / gameActions ─► server
 app window ─► TabletDeckServer.exe --game-link-setup ...   (the only thing that writes user.cfg)
```

| file | job |
|---|---|
| `gamelink.js` | the life of the connection: when to try, which port, the definitions, the stream, the action list, one word for how it stands; `action()` and `trigger()` |
| `sclocal.js` | one HTTP/2 connection to `127.0.0.1`: a stream call and a one-answer call, and what an outcome proves (`handled`: `yes`, `no`, `unknown`). It writes a request once and never reconnects. A one-answer call ends at a second message. After a `GOAWAY` it gives the calls the game had read two seconds, then ends the connection (`going-away`, which proves nothing), so `gamelink.js` makes a new one |
| `scschema.js` | finds the definition files in the exe (in a worker thread), parses them, caches them per build in `gamelink/` in the settings folder, and reads and writes messages by field name |
| `gamestate.js` | decoded frames to lamps (`LAMPS`) and readouts (`VALUES`): settling, staleness, trust. No I/O and no timers |
| `grpcwire.js` | the protobuf wire format and the 5-byte gRPC message prefix. Nothing calls it at run time yet: `scschema.js` and `sclocal.js` carry their own readers (below), and the tests hold those against this one |
| `gamelog.js` | besides battle alerts, what `Game.log` says about the service (`service()`): build, port, running or not, open to the network |
| `data/sc-api-actions.json` | SpoolUp's own table of the actions it may send, and the ones that stay on keys |
| `server.js` | the wiring: settings, `gameStates`, the `tele` message, `route()`, `--game-link-setup` |
| `public/tele.js`, `public/tele.css` | the deck's copy of the readouts (`DeckTele`), the strip in the top bar, the counts on Decoy and Noise, the Deck settings line, the "?" mark |
| `native/launcher.cs` | the GAME CONNECTION panel (`DrawGameLink`) and the "Set up Star Citizen..." dialog (`GameLinkWindow`) |

**Why the modules don't require each other.** `scripts/build.js` inlines each
module where `server.js` has the exact line `const x = require("./x");`, and a
module inlined that way can't `require` another one. So each module uses Node's
built-in modules only, `server.js` requires all five, and `gamelink.create()`
is handed the other four as `parts`. That is also why `sclocal.js` cuts the
message prefix itself and `scschema.js` has its own copy of the field reader
(its worker thread is started from the module's own source, too). A test runs
random bytes through both readers and requires the same result.

## From a frame to a lamp

1. `gamelink.js` looks every half second. With `liveState` off and
   `gameActions` on `keys` it does nothing; while the game isn't running it
   does nothing.
2. It tries the ports in order: the one in this session's `Game.log`,
   `grpc.client.server.port` in that channel's `user.cfg`,
   `GRPC_CLIENT_SERVER_PORT` in SpoolUp's own environment, then 2942. That is
   the whole list: port 50051, where gRPC programs listen by default and where
   early guides moved the game's service, gets a try when the log, the
   player's `user.cfg` or the variable names it. From each source it takes a
   number from 1024 to 65535 and nothing else.
   After three tries on a port that brought no frame (a refusal, or something
   that answers as gRPC and ends the stream), the next port gets its turn.
   Every 3 s in the first minute, then every 10 s, and every 60 s when a new
   try wouldn't change anything soon.
3. Once something answers, one `Health/Check` call shows whether it speaks
   gRPC, and then the exe is opened. With the service off, nothing answers on
   the game's port and the player has set no other, so the exe stays closed (a
   test holds that, with gRPC programs on other ports). Another gRPC program on
   the game's own port, or on the port the player set, also has the exe read:
   nothing tells it from the game before the definitions are known.
4. `scschema.load()` reads the definitions from the cache or the exe. A stream
   request that has fields means the build wants something SpoolUp doesn't
   know: the state is `unsupported` and nothing is guessed.
5. `TelemetryStream` is opened once. Each frame is decoded by field name and
   handed to `gamestate.js`. A frame is the whole state, so at most 120 are
   read in one second and the rest are only counted. More than 20000 in one
   second can't be the game (its fastest setting sends 1000): the connection
   is ended, the state is `unsupported`, and the next try comes a minute
   later. A frame over 8 KiB (the game's are under 1 KiB) ends it the same
   way, unread.
6. `gamestate.js` makes it a lamp or a readout:
   - **Settling.** A reading counts once three frames in a row agree; a
     warning light once it has held for half a second.
   - **Staleness.** A part not seen for 3 s is unknown, and so is everything
     read from it.
   - **Trust.** A field a build doesn't fill looks exactly like "off". A lamp
     marked `yes` (gear, VTOL, the four power switches) is used as it arrives.
     A lamp marked `prove` is used only after its field has shown both values
     since the server started on this build; until then the lamp stays on what
     SpoolUp pressed. Light amplification reads one of two fields (the
     turret's in a turret, else the pilot's), and each proves itself.
7. `server.js` keeps what the game answers for in `gameStates`, beside the
   press record `buttonStates`. A group in `gameStates` shows the game's value
   (`null` is unknown: unlit with a "?"); any other group shows the press
   record, as in 2.2. A `true` or `false` from the game is also written into
   the press record, so the lamp carries on from the game's last word when the
   link goes away.

The tables are `LAMPS` and `VALUES` at the top of `gamestate.js`. Only what
they name is ever read from a frame, and `server.js` checks every outgoing
value against `VALUES` again (`teleOk`).

## The state of the connection

`link.status().state`, sent to the app window and (as one word) to the decks:

| state | means |
|---|---|
| `off` | `liveState` is off and `gameActions` is `keys`: no connection is made |
| `no-game` | Star Citizen isn't running |
| `not-enabled` | the game runs, nothing answers, and its log shows no sign the service was switched on |
| `no-service` | the log says this build offers no service |
| `connecting` | trying, or something that isn't gRPC answers on the port |
| `no-schema` | the game answers but the definitions couldn't be read from the exe |
| `unsupported` | the stream's request has fields SpoolUp doesn't know, or what answers on the port sends frames far faster or far longer than the game does |
| `refused` | the game answered gRPC status 7 or 16 |
| `waiting` | the stream is open and silent: menus, loading, not in the world yet |
| `live` | frames are arriving (the panel says FOLLOWING THE GAME) |

`actions` beside it is `off` (the setting is `keys`), `none` (the game lists
none), `ready` or `paused` (an answer was lost: for 30 seconds every button
presses keys, and for twice as long each time it happens again, up to 8
minutes. The connection is made anew at once, for the lit buttons, and its list
doesn't end the pause. Setting buttons back to keys, or the game starting again,
does).

## Messages

To paired clients over `/ws`. The old fields are unchanged, so a 2.2 deck and
the Stream Deck plugin read them as before.

```js
{ t: "hello", ..., states: { gear: true }, stateSrc: { gear: "game", vtol: "unknown" } }
{ t: "state", group: "gear", on: true, src: "game" }                  // src: "game" | "press"
{ t: "state", group: "vtol", on: false, src: "game", unknown: true }
{ t: "states", states: {}, stateSrc: {} }

{ t: "tele", full: true, v: { link: "live", seat: "pilot", speed: 212, "cm.decoy": 12 } }
{ t: "tele", v: { speed: 214 }, x: ["alt"] }       // v set, x gone: unknown, not zero

{ t: "noanswer", id }                    // "No answer from the game"
{ t: "refused", id, why: "inactive" }    // "Not available right now"; also "limited", "nothing"
```

- `tele` goes to tablets and phones only, never to `device=streamdeck`, at most
  every 250 ms. A value is short plain text, a number, a yes or no, or up to
  six numbers. On the deck, `DeckTele.get(key)`, `DeckTele.on(keys, fn)` and
  `DeckTele.link()` read them; widgets write them with `textContent`.
- A Stream Deck client hears `{ t: "blocked", id }` where a tablet hears
  `refused` or `noanswer`.
- The app window hears every change as one line:
  `@ui {"t":"gamelink","state":"live","channel":"LIVE","build":"4.10.201.48085","generation":"A","port":2942,"hz":17,"mode":"keys","actions":"off","listed":0,"usable":0,"external":false,"cfg":"ok","liveState":true}`.
  `cfg` is `differs` when actions are asked for and the game's `user.cfg`
  doesn't switch them on. `liveState` is the setting: with it off and buttons
  on game actions the connection stays up (`state` `live`), the lit buttons follow
  taps, and the panel shows CONNECTED FOR ACTIONS.

Settings, in `config.json`, changed only by the app window (`set` on stdin, or
`--set`); no message from a tablet can change them:

| setting | values | default |
|---|---|---|
| `liveState` | on, off | on |
| `gameActions` | `keys`, `auto`, `api` | `keys` |

## Game actions

`route(btn, "tap" | "hold")` in `server.js` runs once when a press arrives
(`queueTap()` for taps, voice and steps; the top of the `down` handler for
holds). Its answer, `via`, rides with the press, so a setting or the connection
changing meanwhile can't split one press across two paths, and a hold's release
follows the path its press took.

A press goes by action only when all of this holds: `gameActions` is `auto` or
`api`; the button has an `scAction`; the game listed that name on this
connection; `data/sc-api-actions.json` says `route: "api"` for it; and it is a
plain tap, or a hold the game holds itself (only Radar Ping). The action name
comes from the layout on the PC. A tablet sends a button id and can't name an
action.

`link.trigger()` sends one request and maps the answer:

| the game's answer | result | `auto` | `api` |
|---|---|---|---|
| `OK` | `ok` | done, never sent again | the same |
| `UNKNOWN_ACTION`, `FAILED`, `HOLD_NOT_ALLOWED`, `FILTERED`, or a request the transport proves was never handled | `nothing` | the button's keys, after the focus, unbound, held-modifier and tablet-gone checks again | no key; `refused` |
| `MAP_INACTIVE`, `RATE_LIMITED` | `inactive`, `limited` | no key; `refused` | the same |
| status 0, an unknown number, an answer that can't be read, no answer in 1.8 s, the connection closing after the request went out | `unknown` | no key; `noanswer`; actions pause for 30 seconds, and presses go by keys meanwhile | the same |

The last row is the one that matters most: when nobody can say whether the
game took the press, no key follows, because that could be a second press.

An action hold puts no key down and sends nothing while the finger is down.
The lift queues one tap with `hold_ms` (at least `tapMs`, at most 5000). A hold
that is dropped (the tablet gone, 2 minutes) sends nothing; after 2 minutes its
client hears `{t:"released", id, reason:"limit", via:"api"}`, and the deck shows
"Held for 2 minutes: nothing was sent". When the game
answers `HOLD_NOT_ALLOWED` and the keys go down for the time held instead, a
new hold of a button sharing one of those keys is skipped until they are up
again, and the deck is told (`blocked`). The focus check
applies to actions as to keys, and no action is sent while the key sender, which
answers the focus check, is away.

The table lists all 112 known names: 61 on `api`, and 51 on `keys` with a
`why`: `danger` (eject, self-destruct, engage quantum, emergency exit),
`failed` (the door and port actions, which answered `FAILED` in field tests)
and `map` (the on-foot maps, which answer `MAP_INACTIVE` from a seat and would
then never fall back). In `layouts/hud.json`, 77 of 168 buttons name a listed
action and 30 would go by action. `node tools/check-api-actions.js` checks the
table against `data/sc-actions-4.10.json` and prints those figures.

## Set up Star Citizen

`server.js --game-link-setup status | apply | undo --channel <name> | --copy <id> [--actions on|off] [--dry-run]`
is the only code that writes the game's `user.cfg`. The app window's dialog
runs it and sets the Windows variable itself. It prints one line of JSON and
exits 0, 1 (bad arguments), 2 (no copy of the game found) or 4 (a file
couldn't be written, or was left alone because it opens the service to the
network).

It writes one marked block at the end of the file, and nothing else:

```
; >>> SpoolUp game connection. "Set up Star Citizen..." > Undo in SpoolUp removes these lines.
server.game.telemetry.enabled = 1
server.game.telemetry.trigger.actions.enabled = 0
; <<< SpoolUp game connection
```

- The only lines it can write come from `GAME_LINK_LINES`. It never writes the
  external bind, an address or a port, and it refuses to add its block to a
  file that sets `grpc.client.server.external` to anything but 0 or false.
- Before its first change it copies the file to `user.cfg.spoolup-backup`
  (a file it creates has no copy). It keeps the file's bytes, line ends and
  byte-order mark.
- Three kinds of file are left as they are and reported: one marked read-only
  (`read-only`), one in two-byte text, with or without its mark (`unreadable`),
  and one that is a link or has a second name (`linked`), because the new file
  is renamed over the old one and that would cut the tie.
- `undo` removes its own block and nothing else: every block, should two files
  have been pasted together. It never copies the backup over the file.
- A block whose markers say "SpoolUp game link", as they did while 2.3 was
  being built, is read, replaced and removed like one with today's markers.
- Copies of the game come from `findInstalls()`; a path is never taken from
  the command line. `status` prints an `id` for each copy (12 hex digits of a
  hash of its folder), and the dialog names the ticked rows with `--copy <id>`,
  because two copies can share a channel name (LIVE on two drives). A
  `--channel` name that fits more than one folder changes none of them (error
  `several`).
- The dialog sets `GRPC_CLIENT_SERVER_ENABLED=true` for the user, notes under
  `HKCU\Software\Tablet Deck\GameLinkVariable` whether it created the variable,
  and Undo removes or restores it only while it still reads `true`.
- The uninstaller (`installer/TabletDeck.iss`, `UndoGameLink`) asks whether to
  turn live state off again. With Yes it runs `--game-link-setup undo --all`
  (every copy found) and takes the variable back by the same note and the same
  rule. With No, and in a silent uninstall, both stay, and the note stays in the
  registry so Undo after a reinstall still knows SpoolUp created the variable.

## Rules

The ground rules in [AGENTS.md](../AGENTS.md) hold for both paths. Four of
them are the game connection's own since 2.3: an action is sent once, the
game's reports change what the deck shows, the connection goes to
`127.0.0.1`, and the wallet, name, place and ids stay on the server. Here they
are in more detail, with the rest of what the game connection keeps (all of it
is in the code and the tests):

- **Never act because of something the game reported.** What the game reports
  changes what the deck shows, and which of two paths a press the player just
  made takes. It never starts, repeats or holds back a press.
- **Connect only to the literal `127.0.0.1`.** There is no host parameter and
  no setting for one.
- **No retry at any layer.** A request is written once. A lost answer is
  reported, never sent again.
- **Text from the game is data.** It is cut to letters, digits, space, `_` and
  `-`, at most 40 characters, and shown as text.
- **The wallet, the player's name and the place stay on the PC**, and ids that
  single out a ship, seat or gun never leave it.
- **No copy of the game's definitions** in the repository or the installer.
- **The game connection adds no route and no listening socket.**

## Running it without the game

`tools/fake-sc.js` is a made-up Star Citizen: the same calls on `127.0.0.1`,
with its own definitions (the names SpoolUp reads, invented numbers) hidden in
a fake exe.

```
node tools/fake-sc.js                 plays a loop of scenes on 127.0.0.1:29420 and prints the next line
node server.js --dry-run --port 8790 --game-link-port 29420 --game-exe <the file it printed>
```

Then open the deck, or the showcase at
`http://localhost:8790/showcase.html?t=<pairing code>`, which lists the
readouts above its key log and says for each press whether it went as an
action. `--build A|B|C` picks the shape of the definitions: A is the stream
alone (as LIVE 4.10), B adds actions, hull and shields, C adds a frame header,
the game's own state and quantum travel. The two flags work only together and
only with `--dry-run`; a dry run without them reads a real game's stream but
never sends an action.

Under `--ui` the server stops when its input closes, as it does when the app
window goes away. Started by hand with `--ui`, keep its input open.

Screenshots of the deck against the made-up game are in
[research/gamelink/shots/](research/gamelink/shots/): live state at tablet and
phone size, the "?" marks on foot, the counts on Decoy and Noise, and the Game
connection line in Deck settings.

## Tests

Node alone, any system, no packages. `tools/test-gamelink.js` and
`tools/test-routing.js` need Node 22 for the built-in WebSocket.

```
node --test tools/test-*.js
```

| file | covers |
|---|---|
| `test-grpcwire.js`, `test-scschema.js` | the wire format; finding the definitions in a fake exe, the cache, reading and writing by name |
| `test-sclocal.js` | every row of what an outcome proves, cancel, the timer, a peer that isn't gRPC |
| `test-gamestate.js` | settling, staleness, trust, rounding, the allowlist |
| `test-linklife.js` | ports, tries, reconnects, the states of the connection, with made-up parts |
| `test-routing.js` | every answer in `auto` and `api`, the queue, the holds; about a minute |
| `test-setup.js` | `--game-link-setup` against a made-up game folder |
| `test-gamelink.js` | the whole path: a dry-run server against `tools/fake-sc.js`, as a tablet and as a Stream Deck; a minute and a half |

Two optional settings, both pointing outside the repository:

- `SPOOLUP_SC_FIXTURES=<folder>` adds tests against real definitions, recorded
  frames and byte-exact messages. The files are the game's, so they stay out of
  the repository.
- `SPOOLUP_OLD_TREE=<checkout of an earlier SpoolUp>` makes the same presses
  there and holds the keys and lamp messages against this one's with no service
  to connect to.

## When the game changes

- **A new build, same fields.** Nothing to do: the definitions are read from
  the new exe (the cache is keyed by the exe's size and time) and frames are
  read by name. The log says what changed between builds.
- **A field was renamed or moved.** Its lamp or readout goes quiet: a `prove`
  lamp falls back to the press record, a value is left out. Change the path in
  `LAMPS` or `VALUES` in `gamestate.js`, and the name in `tools/fake-sc.js`.
- **A new readout.** Add a row to `VALUES` (nothing outside it can be sent),
  a line to `tools/fake-sc.js`, and draw it in `public/tele.js`. Anything that
  names the player, their money or where they are needs the owner first.
- **A new action.** Add it to `data/sc-api-actions.json` with its map and a
  `route`, and run `node tools/check-api-actions.js`. An action that isn't in
  the table is never sent, whatever the game lists.
- **The stream's request gains a field** (a passphrase has been rumored). The
  link reports `unsupported` and guesses nothing. That needs a design, not a
  patch.

## Known gaps

- **Nothing was run against the game**, and actions can't be until a build
  serves them.
- **A dry run with `--game-link-port` and `--game-exe` sends actions to
  whatever answers on that port**, and a dry run always counts as focused. The
  two flags are for the made-up game. The server stops when `--game-exe` names
  a `StarCitizen.exe`, which is all that keeps them off the real one.
- **The health call before the exe is read** isn't in the design, which had
  the stream as the probe; that can't work before the definitions are known.
  Whether the game answers it, and whether it logs the call, is unchecked.
- **`grpcwire.js` is packed but not called** at run time.
- **Older Safari** shows no "?" on a switch in a bank: `tele.css` uses `:has()`
  for it.
- **The website** (`site/index.html`) doesn't mention the game connection yet.

## What still needs Windows and the game

- That the variable alone turns the service on in LIVE, and whether the game
  accepts the marked block with its `;` lines in `user.cfg`.
- Reading the real `StarCitizen.exe` while the game runs: file sharing,
  anti-cheat, antivirus, the time on a cold disk, and its version resource.
- The worker thread inside the packed `TabletDeckServer.exe`. (On Linux the
  packing step of `scripts/build.js` was run as written into a single
  executable, which read live state from the made-up game.)
- Whether the game answers `Health/Check`, and how long a refused connection
  takes to report.
- The `Game.log` lines against real logs.
- The six `yes` lamps on LIVE, the settle times, and which `prove` lamps prove
  themselves. Units and scale of every readout, and the order of shield faces.
- Every field newer than LIVE's: nobody has seen those frames.
- The GAME CONNECTION panel and the dialog with the real fonts and at other display
  scales; the Windows variable being set, noted, removed and restored.
- The uninstaller's question and what it removes: that part of
  `installer/TabletDeck.iss` was written without Inno Setup at hand, so it has
  been neither compiled nor run.
- That no action is sent while the game isn't in front (a dry run always counts
  as focused).
- Everything about actions: each status, the 1500 ms budget, `hold_ms`.
- The deck on a real iPad, iPhone and Android tablet.
