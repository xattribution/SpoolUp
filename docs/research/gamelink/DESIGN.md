# Game link: design

How SpoolUp reads live state from Star Citizen and, later, sends actions to it, made
concrete against the code as it is in 2.2.1. Written 6 Dec 2026 for the people who build
it. The facts about the game's service are in `protocol.md`, the field and its risks in
`community.md`; this page doesn't repeat them. Those two are research notes kept outside
this repository (the first lists the game's message definitions in full, which SpoolUp
doesn't ship), so references to them below name a section, not a link.

Tablet deck only. No Stream Deck work, and the deck's looks change as little as possible:
a redesign is coming separately, so this page fixes data and behavior and leaves drawing
to it.

Nothing here has been run against the game. Section 13 lists what needs a Windows PC with
Star Citizen before any of it is called done.

## 1. Rules

These hold in every phase. The first four are SpoolUp's ground rules from `AGENTS.md`; the
rest are new and belong beside them once the owner agrees.

1. **One press per tap**, through `queueTap()` and `tapButton()`. A press reaches the game
   once: by an action or by keys, never both, and nothing is ever sent twice.
2. **The focus check** applies to both paths.
3. **Releases always go through.** A key that went down comes up.
4. **Pairing on routes.** The game link adds no route and no listening socket.
5. **Never act because of something the game reported.** What the game reports changes
   what the deck shows, and which of two paths a press the player just made takes. It never
   starts a press, repeats one, picks a different action, or holds one back.
6. **Connect only to the literal `127.0.0.1`.** No host name, no setting for it.
7. **No retry at any layer.** A request to the game is written once. A lost answer is
   reported, not sent again.
8. **Text from the game is data.** Names and messages from the stream are cut to a safe
   character set and length on the server and shown as text on the deck, never as markup.
9. **Wallet, player name and location stay on the PC** unless a setting allows them, and
   ids that single out a ship, seat or weapon never leave it at all.
10. **SpoolUp ships no copy of the game's data definitions.** It reads them from the
    player's own `StarCitizen.exe` on disk, read only, and keeps them in its settings
    folder.

## 2. Parts

```
 tablets, voice                    server.js                           Star Citizen
 ──────────────  /ws (paired)  ┌──────────────────────────────┐
  tap, down, up ─────────────► │ queueTap ► tapButton         │ keys: keysender.exe ► SendInput
                               │   route(): keys or an action │
  state, tele   ◄───────────── │ buttonStates + gameStates    │
                               │              ▲               │
                               │         gamelink.js          │ gRPC over HTTP/2, 127.0.0.1 only
                               │  sclocal  scschema gamestate │ ────► GameTelemetryService:
                               │      └─ grpcwire ─┘          │        TelemetryStream
                               │ gamelog.js (Game.log facts)  │        ListTriggerableActions
                               └──────────────────────────────┘        TriggerGameAction
 app window ◄─ @ui {t:"gamelink"} ─ server      window ─ set liveState / gameActions ─► server
 app window ─► TabletDeckServer.exe --game-link-setup ...   (the only thing that writes user.cfg)
```

| file | job | knows about |
|---|---|---|
| `grpcwire.js` | protobuf wire format and the 5-byte gRPC message prefix | bytes only |
| `scschema.js` | finds the two definition files in the exe, parses them, caches them, decodes and encodes messages by field name | `descriptor.proto` field numbers, the package name |
| `sclocal.js` | one HTTP/2 connection to the game; a stream call and a one-answer call; says what an outcome proves | `node:http2`, gRPC headers and trailers |
| `gamestate.js` | turns decoded frames into lamps and deck values: settling, staleness, trust, the allowlist | field names, nothing else |
| `gamelink.js` | the life of the link: when to connect, which port, schema, stream, action list, status; `trigger()` | the four parts above, handed in |
| `gamelog.js` (existing) | also notes what `Game.log` says about the service | log line formats |
| `data/sc-api-actions.json` | SpoolUp's own table of actions it may send, and which stay on keys | action names |
| `server.js` | wiring: settings, lamps, the `tele` message, `route()`, the setup command | everything |
| `public/tele.js` | the deck's copy of the `tele` values, for widgets | key names |

**Build constraint.** `scripts/build.js` inlines each module where `server.js` has the exact
line `const x = require("./x");`. A module inlined that way can't `require` another one. So
each new module requires Node built-ins only, and `gamelink.create()` is handed the other
four (`parts`). `server.js` gets five such lines, and `scripts/build.js` five more blocks
like the one for `gamelog.js`. This also lets a test hand in a made-up transport.

**Naming.** Files and identifiers say `gamelink`; text people read says "game link" or
"GAME LINK", always two words (community.md, risk 10). As built: the second look in point
12 of section 15 changed what people read to "game connection" and "GAME CONNECTION",
because "GAME LINK" reads like the community tool SCgamelink; the panel's state word LIVE,
which is also the name of the game's channel, became FOLLOWING THE GAME. Files, identifiers,
the flag, setting keys and message types kept `gamelink`. The rest of this document uses
the names of the time.

## 3. Module interfaces

Shapes are fixed here; internals are the builder's. All functions are synchronous unless
they say Promise. None throws for bad input from the game: a broken message is dropped and
counted.

### 3.1 `grpcwire.js`

```js
frame(body)                 // Buffer -> Buffer: 00 + 4-byte big-endian length + body
deframer({ max, onMessage, onError }) -> { push(chunk), reset() }
  // onMessage(Buffer) per whole message, in order, across chunk boundaries.
  // onError("compressed" | "too-long"): the caller ends the call. Nothing more is emitted.
fields(buf, start, end) -> [{ no, wire, pos, len, lo, hi }]
  // One entry per field. wire 0: lo/hi are the varint's low and high 32 bits (unsigned).
  // wire 1 and 5: pos points at the 8 or 4 bytes. wire 2: pos/len are the payload.
  // Throws WireError on a length past `end`, a varint over 10 bytes, or wire 3, 4, 6, 7.
u64(lo, hi) -> number | string   // a number while it is a safe integer, else decimal text
i64(lo, hi) -> number | string   // two's complement; int32 values go through this too
put.varint(no, n), put.string(no, text), put.bool(no, on) -> Buffer   // for requests
WireError
```

`max` is 8 KiB for the stream and 256 KiB for the action list (frames are under 1 KiB).

### 3.2 `scschema.js`

```js
scan(exePath, { window = 4 << 20, overlap = 1 << 20 }) -> Promise<Buffer[] | null>
  // The raw FileDescriptorProtos for sc/game/telemetry/v1/*.proto, imports first, or null.
  // Reads with fs.promises in windows and awaits between them, so taps aren't held up.
parse(files) -> Schema            // throws SchemaError
load({ exe, cacheDir, log }) -> Promise<{ schema, build, fromCache } | { error }>
  // build = { size, mtimeMs, version }  (version from the exe's version resource, "" if not found)
  // error = "no-exe" | "not-found" | "unreadable" | "unknown-shape"

Schema = {
  id,                                  // SHA-256 of the two files, hex
  methods,                             // { TelemetryStream: { path, input, output, stream: true }, ... }
  has(path),                           // "VehicleState.shields", "TriggerGameActionRequest.hold_ms"
  empty(messageName),                  // true when the message has no fields
  decode(messageName, buf) -> object,  // see below; throws WireError on a broken message
  encode(messageName, object) -> Buffer, // string, bool and uint32 fields only
  generation,                          // "A" | "B" | "C" | "?", for the log and the panel only
}
```

Decoded objects, by field name:

- A plain number, bool or string that wasn't sent is its default (`0`, `false`, `""`),
  because proto3 leaves defaults out.
- A sub-message or an `optional` field that wasn't sent is **missing** (`undefined`). That
  is how "not known" reaches `gamestate.js`.
- Enums are short lower-case names with the enum's own prefix cut off: `"deployed"`,
  `"major_on"`, `"ok"`. Value 0 is `"unspecified"`. A number the schema doesn't name stays
  a number.
- 64-bit integers follow `u64`/`i64`. `repeated` fields are arrays, packed floats included.
- Unknown field numbers are skipped; a field whose wire type doesn't fit is skipped.

`generation` is read from what the schema has, not from a hash: no `TriggerGameAction`
method is A, that method without `TelemetryStreamResponse.header` is B, with it C. Code
asks `has()`; nothing branches on the letter.

**Cache.** `<settings folder>/gamelink/schema-<size>-<mtimeMs>.bin` (a `FileDescriptorSet`)
and an `index.json` with each entry's exe path, version, id and when it was last used. The
four most recently used are kept. A cache file whose id doesn't match its bytes is deleted
and the exe scanned again.

**When the exe is read.** Only after the game has answered on its port as gRPC (3.5), so a
player who never turns the service on never has the exe opened. Which exe: the running one
(`gameExe`), else `Bin64\StarCitizen.exe` beside the `Game.log` being followed.

### 3.3 `sclocal.js`

```js
open({ port, log }) -> Link          // port: whole number 1024 to 65535, else it throws
Link.ready -> Promise<void>          // resolves on connect; rejects with { code }
Link.stream(path, body, { max, onMessage, onEnd }) -> { cancel() }
  // onEnd({ grpc, why }) exactly once. grpc is the status number or null.
  // cancel() sends RST_STREAM CANCEL; onEnd still follows.
Link.unary(path, body, { timeoutMs, max }) -> Promise<Outcome>   // never rejects
Link.close()
Link.onClose(fn)                     // the session went away, for any reason
```

```js
Outcome = {
  handled: "yes" | "no" | "unknown",
  grpc: number | null,       // grpc-status, from trailers or a trailers-only answer
  body: Buffer | null,       // the one answer message when handled is "yes"
  why: string,               // for the log: "ok", "refused-stream", "timeout", "reset 2", ...
}
```

`handled` follows the table in protocol.md ("What an outcome proves"):

| what happened | `handled` |
|---|---|
| the session was closed, or closing, before the request was written | `no` |
| the stream was reset with `REFUSED_STREAM`, before any of its answer arrived | `no` |
| a `GOAWAY` whose last stream id is lower than this request's, before any of its answer arrived | `no` |
| either of those two after the answer's headers arrived (the peer contradicts itself) | `unknown` |
| a trailers-only answer with `grpc-status: 12` | `no` |
| `grpc-status: 0` and exactly one message | `yes` |
| `grpc-status: 0` and no message, or two | `unknown` |
| the timer, status 4, any other status, any other reset, the socket closing after the write, a message over `max` or marked compressed | `unknown` |

Details that are part of the interface:

- The address is the constant `http://127.0.0.1:<port>`. There is no host parameter.
- Headers are exactly those in protocol.md, section 3, plus `grpc-timeout: <timeoutMs>m`
  on one-answer calls. The module's own timer is `timeoutMs + 300`; when it fires the
  stream is canceled and the outcome is `unknown`, also if an answer arrives afterward.
- It sends no HTTP/2 PING and sets no idle timeout: the stream is silent before the
  character spawns, and pings into a silent stream get the connection closed.
- It never reconnects and never sends a request again. `gamelink.js` opens a new `Link`.
- At most four one-answer calls at once. A fifth resolves at once with `handled: "no"`.
- A peer counts as the game only after a response with `:status 200` and a `content-type`
  that starts with `application/grpc`.

### 3.4 `gamestate.js`

No I/O and no timers of its own: the clock is handed in, so recorded frames replay in tests.

```js
create({ schema, now = Date.now }) -> State
State.frame(decoded)        // one TelemetryStreamResponse, already decoded
State.tick()                // ages the parts; gamelink calls it every 500 ms
State.lost()                // the stream ended: every lamp leaves, every value goes
State.lamps() -> { [group]: true | false | null }   // only groups the game answers for now
State.values() -> { [key]: value }                  // allowlisted deck values (section 6)
State.onLamps(fn)           // fn({ [group]: true | false | null | undefined })
State.onValues(fn)          // fn({ set: { key: value }, gone: [key] }), at most every 250 ms
LAMPS, VALUES               // the tables of sections 5 and 6, exported for the tests
```

A lamp value: `true` on, `false` off, `null` the game answers for this group but doesn't
say right now, `undefined` (in a change) the game no longer answers for it.

### 3.5 `gamelink.js`

```js
create({
  parts: { grpcwire, scschema, sclocal, gamestate },
  settings: () => ({ liveState, gameActions }),         // from config
  game: () => ({ exe, dir, channel }),                  // the running game ("" when closed)
  logFacts: () => facts,                                // 3.6, or null with "gameLog": false
  userPort: () => number | 0,                           // grpc.client.server.port in that channel's user.cfg
  cacheDir, table,                                      // table = data/sc-api-actions.json, parsed
  fake: { port, exe } | null,                           // dry-run tests only (section 11)
  onLamps, onValues, onStatus, log,
}) -> Link
Link.start(), Link.stop()
Link.again()                 // a setting, the running game or the picked folder changed
Link.status() -> Status
Link.lamps(), Link.values()  // what a tablet that just connected is sent
Link.action(name) -> null | { holdable }   // synchronous; route() calls it at press time
Link.trigger(name, { holdMs }) -> Promise<Verdict>     // never rejects; one request, no retry
```

```js
Status = {
  state: "off" | "no-game" | "not-enabled" | "no-service" | "connecting" | "no-schema"
       | "unsupported" | "refused" | "waiting" | "live",
  channel, build, generation, port,     // "" or 0 when not known
  hz,                                   // frames a second, updated every 5 s
  actions: "off" | "none" | "ready" | "paused",
  listed,                               // how many actions the game lists
  usable,                               // how many of those SpoolUp's table sends by action
  external,                             // Game.log says the service is open to the network
}
```

| `state` | means |
|---|---|
| `off` | `liveState` is off and `gameActions` is `keys`: no connection is made |
| `no-game` | Star Citizen isn't running: no connection is tried |
| `not-enabled` | the game runs, nothing answers, and its log shows no sign the service was switched on |
| `no-service` | the log says `<GRPC Server> No services configured`: this build offers nothing |
| `connecting` | trying, or something else answers on the port |
| `no-schema` | the game answers but the definitions couldn't be read from the exe |
| `unsupported` | `TelemetryStreamRequest` has fields SpoolUp doesn't know (a passphrase, say); nothing is guessed |
| `refused` | the game answered status 7 or 16 |
| `waiting` | the stream is open and silent: menus, loading, not spawned yet |
| `live` | frames are arriving |

```js
Verdict = {
  result: "ok" | "nothing" | "inactive" | "limited" | "unknown",
  status,     // the game's status name in lower case, or the transport's `why`
}
```

**How it runs.**

1. Nothing happens while `state` is `off` or the game isn't running. "Running" is `gameExe`
   from the key sender; with a key sender too old to say, a `Game.log` that grew in the
   last minute counts.
2. Ports to try, in order: the one in this session's `Game.log`, `userPort()`, the
   `GRPC_CLIENT_SERVER_PORT` in SpoolUp's own environment, then 2942. Only the number is
   taken from any of them. Three tries that bring no frame move on to the next: a
   refusal, or something that answers as gRPC and ends the stream before a frame.
3. It tries every 3 s for the first minute, then every 10 s, and every 60 s while the log
   says `no-service`. A refused connection takes a second or two to report on Windows; all
   of this is off the key path, and `route()` only ever reads `Link.action()`.
4. Once the port answers as gRPC, `scschema.load()` runs. Until it returns, only the newest
   raw frame is kept.
5. With a schema: `TelemetryStream` is opened once. If the schema has
   `ListTriggerableActions` and `gameActions` isn't `keys`, the list is asked for after the
   first frame, and again after each reconnect. An empty list, or status 12, is
   `actions: "none"`. A list that came back empty before any frame carried the character
   (a build that streams in the menus) is asked for once more when the first such frame
   arrives.
6. `Link.action(name)` answers only when `actions` is `ready`, the game listed `name` in
   this connection, and the table's entry for `name` says `route: "api"`.
7. Any trigger that ends as `unknown` sets `actions: "paused"`, closes the connection and
   opens a new one. The pause is a time of its own: 30 seconds, and twice as long each
   time it happens again, up to 8 minutes. A new list doesn't end it (as built first it
   did, and a game that listed its actions and answered none got every press, each
   waiting out the timeout). So after a timeout the next presses take the key path from
   the start. Setting buttons back to keys, or the game starting again, ends a pause.
8. A status 2 answer (`UNKNOWN_ACTION`) takes that name off this connection's list.
9. `liveState` off with `gameActions` on keeps the connection and the stream (the stream is
   how the link knows the game is there) but sends no lamps and no values.

### 3.6 `gamelog.js`: what the log says about the service

`create()` takes one more option, `onService(facts)`, and returns one more function,
`service()`. The facts are kept apart from `state()`, so they never ride on a `battle`
message.

```js
facts = {
  build,            // "4.10.201.48085" from "FileVersion:", or ""
  changelist,       // "13220821" from "Build(...)", or ""
  service,          // "unknown" | "running" | "none" | "stopped"
  port,             // from "Local services server is running on" or "Endpoint '...:N'", else 0
  external,         // true after "Local services server listens on" or an address that isn't 127.0.0.1
  enabledBy,        // "" | "env" | "cfg", from the startup table's [Env Var] and [User CFG] lines
  spawned,          // "<Initializing Game Telemetry>" was seen
  quit,             // "<SystemQuit>" or a fast-shutdown line was seen
  grewAt,           // when the log last grew, so "is the game running" has a second answer
}
```

They are read while catching up too (they are state, not news) and cleared when a new
session's log starts. A long log is read as its first megabyte and its tail, as today; the
service lines come in the first seconds, so they are in the first part. When they aren't,
`service` stays `unknown` and the link simply tries the default port. With
`"gameLog": false` the log isn't read and the link runs without facts.

### 3.7 `data/sc-api-actions.json`

SpoolUp's table of the actions it may send. An action that isn't in it is never sent, even
when the game lists it and a layout names it.

```json
{
  "notes": "Which game actions SpoolUp sends through the game link, and which stay on keys. The game's own list decides at run time; this table only narrows it.",
  "seen": "ListTriggerableActions on 5.0 PTU builds 13248297 and 13260598",
  "actions": {
    "v_lights":                   { "map": "lights_controller", "route": "api" },
    "v_invoke_ping":              { "map": "spaceship_radar",   "route": "api", "hold": true },
    "v_eject":                    { "map": "seat_general",      "route": "keys", "why": "danger" },
    "v_open_all_doors":           { "map": "spaceship_general", "route": "keys", "why": "failed" },
    "mobiglas":                   { "map": "player",            "route": "keys", "why": "map" }
  }
}
```

All 112 known names are listed. `route` is `keys` for:

| `why` | actions | reason |
|---|---|---|
| `danger` | `v_eject`, `v_self_destruct`, `v_toggle_qdrive_engagement`, `v_emergency_exit` | The reviewed decision for the first three. Emergency exit is added here because it leaves the seat in flight; the owner should confirm. |
| `failed` | the nine door, door-lock and port actions | They answered `FAILED` on six ships while the same keys worked, so the round trip would only add delay. |
| `map` | the 4 `player` and 34 `player_emotes` actions | They answer `MAP_INACTIVE` from a seat, and that status never falls back to keys. Star Map and mobiGlas are pressed from the seat all the time, so by action they would stop working there. |

That leaves 61 actions on `api`. In `layouts/hud.json`, 77 of the 168 buttons name a listed
action; 30 of them would go by action (29 taps and Radar Ping, the one hold) and 47 stay on
keys (37 by map, 6 doors and ports, 4 by danger).

`tools/check-api-actions.js` (new, in "Checking your work") stops when a name isn't in
`data/sc-actions-4.10.json` under its `map`, when an entry has no `route`, or when an entry
with `hold` isn't `api`.

## 4. Settings

In `config.json`, checked by `SETTINGS` and changed only by the app window (`set` on the
server's stdin, or `--set`). No message from a tablet can change them.

| setting | values | default | what it does |
|---|---|---|---|
| `liveState` | `on`, `off` | on | Light the deck from what the game reports. Off: every lamp is what SpoolUp pressed, as in 2.2. |
| `gameActions` | `keys`, `auto`, `api` | `keys` | `keys`: every button presses keys. `auto`: a button whose action the game lists and the table allows goes by action, and by keys when the game says it did nothing. `api`: the same buttons go by action and a refusal is shown, with no key. In both, every other button presses keys. |
| `gameShare` | a list out of `wallet`, `name`, `location`, `contract`, `crime`, `shard` | none | Reserved for 2.5. Nothing reads it before then, and until then none of those values leave the server. |

`SETTINGS` entries: `liveState: onOff`,
`gameActions: (v) => (["keys", "auto", "api"].includes(v) ? v : undefined)`. `applySetting`
calls `link.again()` for both and sends the window a new `gamelink` event. Neither needs a
server restart.

Changing `gameActions` never touches the game's files. Only the setup dialog writes
`user.cfg` (section 10); when the file and the setting disagree, the panel says so.

Two flags for tests, accepted only together with `--dry-run`: `--game-link-port <n>` and
`--game-exe <file>`. Without them a dry run reads the stream but **never sends an action**:
a dry run presses nothing, by either path.

## 5. Lamps (2.3)

### The model

Today `buttonStates` holds, per state group, whether SpoolUp's presses left it on. That
stays exactly as it is and is called the press record below. Beside it:

```js
const gameStates = new Map();   // group -> true | false | null, for groups the game answers for now
```

What a group shows:

| | shown | `src` |
|---|---|---|
| the group is in `gameStates` with `true` or `false` | that | `game` |
| the group is in `gameStates` with `null` | unknown: unlit, marked as unknown | `game` |
| the group isn't in `gameStates` | the press record, as today | `press` |

Rules:

- `link.onLamps(changes)` writes `gameStates` (`undefined` deletes the group) and sends one
  `state` message per changed group.
- A `true` or `false` from the game is also written into the press record. So when the link
  goes away the lamp carries on from the last thing the game said, and a toggle is counted
  from the truth.
- `applyState(btn)` updates the press record on every press, as today. It sends a `state`
  message only when the group isn't in `gameStates`: a lamp the game answers for changes
  when the game says so, not when a key was sent.
- `reset-states` clears the press record only. Groups in `gameStates` are sent again as
  they are.
- While the stream is open but the part a lamp reads isn't arriving (menus, on foot, a
  loading screen), the lamp is `null`. When the stream ends, its groups leave `gameStates`.

### Messages

All three keep their old fields, so a 2.2 deck and the Stream Deck plugin read them as
before and ignore the rest. Unknown is sent as `on: false`.

```js
{ t: "hello", ..., states: { gear: true }, stateSrc: { gear: "game", vtol: "unknown" } }
{ t: "state", group: "gear", on: true, src: "game" }          // src: "game" | "press"
{ t: "state", group: "vtol", on: false, src: "game", unknown: true }
{ t: "states", states: {}, stateSrc: {} }
```

`stateSrc` lists only groups the game answers for: `"game"` or `"unknown"`.

On the deck (`public/app.js`): keep `stateSrc` beside `states`; `showStates()` sets
`data-state-src` (`game`, `unknown` or nothing) on each element with `data-state-group`,
and calls `_showState` as today. An unknown lamp is drawn unlit with one quiet mark, from
existing tokens (docs/DESIGN.md); nothing else about a button changes. `resetStates()` and
Button lights off work as today. Demo mode has no game and is unchanged.

### Settling, staleness and trust

- **Settling.** A value counts once three frames in a row agree (about 0.2 s). This drops
  the single-frame flickers seen on LIVE (`is_landed`, `crew_role`, `ready_to_fire`). The
  ten warning lights need 0.5 s, because the ship tests two of them on every power-up.
- **Staleness.** A part (`vehicle`, `weapons`, `actor`, `turret`) not seen for 3 s is
  unknown, and so is everything read from it. A frame need not carry every part.
- **Trust.** A field the build doesn't fill looks exactly like `false`. So each lamp has a
  trust rule:
  - `yes`: projects saw it follow the game on a named build. Used as soon as it arrives.
  - `prove`: used only after the field has shown **both** of its values, each settled,
    since the server started on this build. Until then the lamp stays on the press record.
    `lights_enabled` never read true in six hours on LIVE, so there the Lights lamp stays
    press-tracked; on a build that fills it, the first real toggle proves it and the lamp
    is the game's from then on.

### The table

Paths are under `TelemetryStreamResponse`. "Gen" is the first generation whose schema has
the field (A is LIVE 4.10).

| group | buttons in `hud.json` | field | on | off | trust | gen |
|---|---|---|---|---|---|---|
| `gear` | `pl-gear` (in the lever `pl-gear-lever`) | `vehicle.state.flight.state.gear` | `deployed`, `deploying` | `retracted`, `retracting` | yes | A |
| `vtol` | `pl-vtol`, `pl-dock-vtol` | `vehicle.state.flight.state.vtol` | `deployed`, `deploying` | `retracted`, `retracting` | yes | A |
| `power` | `qt-pwr` | `vehicle.state.power.powerplants` | true | false | yes | A |
| `weapons-power` | `qt-wep` | `vehicle.state.power.weapons` | true | false | yes | A |
| `thruster-power` | `qt-thr` | `vehicle.state.power.engines` | true | false | yes | A |
| `shield-power` | `sh-power`, `qt-shld` | `vehicle.state.power.shield_generators` | true | false | yes | A |
| `lights` | `fa-lights` | `vehicle.state.lights_enabled` | true | false | prove | A |
| `decoupled` | `fa-decoupled` | `vehicle.state.flight.settings.ifcs_coupled.enabled` | false | true | prove | A |
| `esp` | `fa-esp` | `...flight.settings.ifcs_esp.enabled` | true | false | prove | A |
| `g-safety` | `fa-gsafe` | `...flight.settings.ifcs_g_safe.enabled` | true | false | prove | A |
| `speed-limiter` | `fa-limiter` | `...flight.settings.ifcs_speed_limiter.enabled` | true | false | prove | A |
| `light-amp` | `cr-light-amp` | `turret.light_amplification` while a `turret` part arrives, else `...flight.settings.flight_light_amplification` | true | false | prove | A |
| `doors` | `cr-doors-toggle`, `cr-doors-open`, `cr-doors-close` | `vehicle.state.doors.open_state` | `opened` | `closed` | prove | A |
| `door-lock` | `cr-doors-lock`, `cr-doors-unlock` | `vehicle.state.doors.lock_state` | `locked` | `unlocked` | prove | A |
| `flight-ready` | `qt-flight-ready` | none | | | press record | |
| `approach` | `pl-approach`, `pl-approach-switch` | none: it picks which buttons the panel shows and lives on the device | | | | |

Notes:

- `gear` and `vtol` are `optional`. Missing while `vehicle` arrives means the ship has
  none: the lamp is `null`.
- The four power flags are read only while `vehicle.state.power` is there. A flag that is
  missing inside it is off.
- `ifcs_g_safe.active` drops while boosting; the lamp reads `enabled`, the setting.
- `doors` has never been sent by any build, so both door lamps stay on the press record
  until a build proves otherwise. An `unspecified` value never counts as a value.
- Seen on LIVE without help: `gear`, `vtol` and the four power lamps. Those six are what
  2.3 changes for a player today.

## 6. The `tele` message

Deck values other than lamps travel in one message, to paired tablets only: not to
`device=streamdeck` clients, and only while `liveState` is on.

```js
{ t: "tele", full: true, v: { link: "live", seat: "pilot", "cm.decoy": 12, ... } }  // after hello, and when the link comes up
{ t: "tele", v: { speed: 212 }, x: ["alt"] }                                       // changes: v set, x gone
```

- A key that is gone means unknown, not zero. The deck shows nothing for it.
- Values are a string, a whole or one-decimal number, a bool, or an array of at most six
  numbers. Nothing else.
- Changes go out at most every 250 ms per tablet, with numbers rounded as the table says,
  so a jittering reading sends nothing. `link` and `seat` go out at once.
- Strings from the game keep letters, digits, space, `_` and `-`, at most 40 characters.
- The sender builds the message from the `VALUES` table and nothing else. A key that isn't
  in the table can't be sent.

On the deck, `public/tele.js` exposes `window.DeckTele = { get(key), on(keys, fn), link() }`
and `app.js` feeds it. Widgets write values with `textContent`, never into `innerHTML`.

### The allowlist

| key | value | from | settle | gen |
|---|---|---|---|---|
| `link` | `Status.state` | the link itself | | |
| `seat` | `foot`, `eva`, `pilot`, `gunner`, `crew` | `actor.state.locomotion`, `actor.state.crew_role` | 3 frames | A |
| `ship` | class name, such as `ORIG_m80` | `vehicle.state.class_name` | | A |
| `ship.type` | `spaceship`, `ground`, `gravlev`, `boat` | `vehicle.state.type` | | A |
| `landed` | bool | `vehicle.state.flight.state.is_landed` | 3 frames | A |
| `gear`, `vtol` | `retracted`, `deploying`, `deployed`, `retracting` | as the lamps | 3 frames | A |
| `warn.pwr` `warn.wpn` `warn.thr` `warn.shld` `warn.cool` `warn.qdrv` `warn.radr` `warn.prox` `warn.hit` `warn.misl` | `ok`, `off`, `minor`, `major`, `minor-flash`, `major-flash` | `vehicle.state.annunciators.*` | 0.5 s | A |
| `speed` | m/s, whole | `...flight.instruments.speed` | | A |
| `h2` | 0 to 100 | `...instruments.hydrogen_fuel` | 3 frames | A |
| `g`, `g.max` | one decimal | `...instruments.g_meter` | | A |
| `alt` | meters above ground, whole; gone above 3.0e38 (no reading) | `...instruments.radar_altitude` | | A |
| `boost` | 0 to 100 | `...instruments.boost.reserves` | | A |
| `boosting` | bool | `...instruments.boost.engaged` | 3 frames | A |
| `hdg` | 0 to 359 | `...instruments.heading` | | A |
| `cm.decoy`, `cm.noise` | count left | `weapons.countermeasures[]` by `type` | | A |
| `guns` | `[ready, fitted]` | `weapons.weapons[]`, counting `ready_to_fire` | 3 frames | A |
| `me.hp`, `me.food`, `me.drink` | 0 to 100 | `actor.vitals.health`, `.hunger`, `.thirst` | | A |
| `me.o2` | 0 to 100 | `actor.vitals.oxygen` | | A |
| `me.temp`, `me.hr` | °C and beats a minute, whole | `actor.vitals.body_temperature`, `.heart_rate` | | A |
| `shield` | 0 to 100 | `vehicle.state.shields.level` | | B |
| `shield.faces` | up to six numbers, 0 to 100, in the game's order | `vehicle.state.shields.faces` | | B |
| `hull` | 0 to 100 | `vehicle.state.health` | | B |
| `mm` | `nav`, `scm`, `stealth` | `vehicle.state.master_mode.mode` | 3 frames | B |
| `op` | `flight`, `combat`, `turret`, `missile`, `scanning`, `mining`, `quantum_navigation`, `refuel`, `salvage`, `inactive` | `actor.state.operator_mode` | 3 frames | C |
| `qt` | `off`, `idle`, `aligning`, `traveling`, `cooldown` | `vehicle.state.quantum_travel.state` | | C |
| `qt.spool`, `qt.cal` | 0 to 100 | `...quantum_travel.spool_ratio`, `.calibration_ratio` | | C |
| `qt.eta` | seconds, whole | `...quantum_travel.eta_seconds` | | C |
| `game` | `front_end`, `loading`, `in_game` | `game.state` | | C |
| `fps`, `ping` | whole | `game.debug.fps`, `game.debug.network.ping_ms` | | C |

Bool keys from plain fields (`landed`, `boosting`) follow the `prove` rule of section 5.
Nobody has seen a generation C field in a stream; those rows are decoded by name if they
arrive and are marked unverified in the code.

**Held back until `gameShare` allows (2.5):** the wallet (`actor.state.uec_balance`), the
player's name, CrimeStat, the place (`actor.state.location`, the quantum destination), the
tracked contract, and the shard.

**Never sent, whatever the settings:** `vehicle.state.name`, `seat_name` and weapon names
(each carries an id for that one ship, seat or gun), the force feedback part, and the free
text in an action's answer.

## 7. What each control shows

For every control in `hud.json`. "Press" means what SpoolUp sent, as today. In 2.3 nothing
new is drawn except what the last column says; the rest of `tele` is there for the
redesign.

| control | today | from the game | drawn in 2.3 |
|---|---|---|---|
| Buttons with a `state` (20 buttons, 15 groups) | press | section 5 | the lamp, and an unknown mark |
| Gear lever `pl-gear-lever` | its knob follows group `gear` | lamp `gear` | the knob follows the real gear, through `bindControl` as today |
| Switch bank `fa-bank` (Decoupled, ESP, G-Safety, Speed Limiter) | press | lamps, once proven | the lamps |
| Switch bank `qt-bus` (PWR, WEP, THR, SHLD) | press | the four power lamps | the lamps |
| Hull `cr-hull` (lights, doors, locks) | press | lamps `lights`, `doors`, `door-lock`, once proven | the lamps |
| Countermeasures `cb-cluster` | no counts | `cm.decoy`, `cm.noise` | a count on Decoy and on Noise, in the style of the `BIND` badge; nothing while unknown |
| Power levels `pw-wep-level`, `pw-thr-level`, `pw-shd-level`, and Reset, Max, Min | steps sent | nothing: power pips aren't in the stream | no change |
| Speed range fader `fa-range` | steps sent | nothing | no change |
| Shields `sh-cluster` | taps per face since the reset | `shield` from B; `shield.faces` has an unconfirmed order | no change |
| Operator mode dial `qt-modes` | the mode last picked here | `op` from C; `mm` from B for the SCM/NAV hub | no change |
| Master mode `fa-scm`, `fa-nav` | no lamp | `mm` from B | no change (they have no state group; adding one changes generated layouts and the Stream Deck's keys) |
| Quantum `qt-quantum` | the ring fills while held | `qt`, `qt.spool` from C | no change |
| Targeting `tg-cluster`, pins | press | nothing: no target data | no change |
| Mining `mn-cluster`, salvage `sv-cluster` | press | nothing | no change |
| Turrets `cr-turrets` | press | `seat` says gunner, not which turret | no change |
| Last hits `cb-hits`, the battle strip | `Game.log` | `warn.hit`, `warn.misl` could add to it | no change |
| Status in the top bar | connection and round trip | `link` | no change |
| Deck settings sheet, the Star Citizen line (`fillGame`) | which copy of the game | `link` | one more sentence: live state on, waiting for you to spawn, not set up, or off |
| Showcase (`showcase.html`, dry run) | presses | all of `tele` | a plain list of the current values, for development |

## 8. Actions (2.4)

Inert until a build lists actions: on LIVE the call answers status 12 and on today's PTU
nothing listens, so `Link.action()` returns null and every press takes the key path, in
every mode.

### `route()`

Runs once per press, synchronously, before anything is awaited: in `queueTap()` for taps,
voice and steps, and at the top of the `down` handler for holds. The result rides with the
press (`via`), so a setting or the link changing meanwhile can't split one press across two
paths.

```js
const KEYS = { path: "keys" };
function route(btn, how) {                         // how: "tap" | "hold"
  if (config.gameActions === "keys" || !btn.scAction) return KEYS;
  if (DRY_RUN && !FAKE_GAME) return KEYS;
  const a = link.action(btn.scAction);             // null unless listed now and allowed by the table
  if (!a) return KEYS;
  if (how === "tap" && (btn.mode !== "tap" || btn.ms || btn.voiceMs)) return KEYS;
  if (how === "hold" && !(btn.mode === "hold" && a.holdable)) return KEYS;
  return { path: "api", action: btn.scAction, fallback: config.gameActions === "auto" };
}
```

- Timed buttons (a long press) always press keys: the game takes a hold only for actions it
  marks `holdable`.
- The action is the button's `scAction` from the layout on the server. A tablet sends a
  button id, never an action name, and there is no message that carries one.
- A button whose bind the player cleared (`btn.unbound`) can still go by action. It is
  refused as "not bound" only when it would press keys.

### A tap

`queueTap(btn, client, ms, kind, via = route(btn, "tap"))` is unchanged except for that
last parameter, which it hands to `tapButton`. The tap is queued by the button's keys
whatever its path, so an action tap waits behind earlier key taps it could mix with, and
later key taps wait behind it (it may still fall back to those keys). `TAPS_WAITING`, the
dropped tap of a tablet that left, and the held modifier check stay as they are.

```js
async function tapButton(btn, client, ms, kind, via = route(btn, "tap")) {
  if (via.path === "keys" && btn.unbound) { notBound(btn, client, kind, { ms }); return; }
  if (!(await gameFocused())) { skipped(btn, client); return; }
  if (via.path === "api") {
    const verdict = await link.trigger(via.action, via.holdMs === undefined ? {} : { holdMs: via.holdMs });
    if (verdict.result === "ok") { /* log, ui, report(via: "api"), applyState(btn) */ return; }
    if (!(verdict.result === "nothing" && via.fallback)) { refused(btn, client, verdict); return; }
    // The game said it did nothing: press the keys instead, after the same checks again.
    if (client?.gone) return;
    if (btn.unbound) { notBound(btn, client, kind, { ms }); return; }
    if (!(await gameFocused())) { skipped(btn, client); return; }
    if (heldModifierAgainst(btn)) { skipped(btn, client, "a held button is holding a modifier key"); return; }
  }
  /* the key press, exactly as today: log, ui, report, applyState, press, wait, release */
}
```

`applyState(btn)` runs once per press that went through: after an `ok`, or in the key part,
never both.

### A hold

Only Radar Ping (`md-ping`, `v_invoke_ping`) can take this path, and the game's hold is
sent when the finger lifts, with how long it was down.

- **`down`**: `hold = { sc, via: route(btn, "hold"), t0 }` is claimed in `held` before the
  focus check, as today. With `via.path === "keys"` everything is as today. With `api`: the
  focus check runs, then `hold.armed = true`, and **no key goes down and nothing is sent**.
  `hold.drop` and the 2-minute limit are set as today. The hold doesn't join `openHolds`:
  that list is for keys that are down, and here none is.
- **`up`**: the hold leaves `held`. With `api` and `hold.armed`, one tap is queued through
  the same path as any other:
  `queueTap(btn, client, holdMs, "hold", { ...hold.via, holdMs })`, where `holdMs` is the
  time since `t0`, at least `config.tapMs` and at most 5000. `tapButton` checks focus,
  sends the one request with `hold_ms`, and on `nothing` in `auto` presses the keys for
  `holdMs` instead. A lift before the `down`'s focus check finished sends nothing, as a
  key hold does today.
- **A drop** (2 minutes, the tablet gone, the watchdog): the tablet is told `released` as
  today, and nothing is sent to the game. Nothing was down, and the player didn't lift.
- **Focus lost while it is held** drops nothing, since nothing is down. The lift's own
  focus check then skips the press, and the tablet hears `blocked`.

The release follows the path the press took: a hold that went down as keys comes up as
keys, whatever the link does meanwhile.

### What each answer does

`link.trigger()` maps the game's answer to a `Verdict.result`; `tapButton` acts on that.

| the game's answer | `result` | `auto` | `api` | the deck is told |
|---|---|---|---|---|
| `OK` (1) | `ok` | done; never sent again | the same | nothing |
| `UNKNOWN_ACTION` (2) | `nothing` | keys; the name leaves this connection's list | no key | `refused`, why `nothing` (in `api`) |
| `FAILED` (5) | `nothing` | keys | no key | the same |
| `HOLD_NOT_ALLOWED` (6) | `nothing` | keys for the same time; the action isn't treated as holdable again on this connection | no key | the same |
| `FILTERED` (7) | `nothing` | keys | no key | the same |
| `MAP_INACTIVE` (3) | `inactive` | **no key** | no key | `refused`, why `inactive` |
| `RATE_LIMITED` (4) | `limited` | **no key**, not sent again | no key | `refused`, why `limited` |
| `UNSPECIFIED` (0), which is also what an empty answer decodes to | `unknown` | **no key**; actions pause for 30 s or longer | no key | `noanswer` |
| a number SpoolUp doesn't know, or an answer that doesn't decode | `unknown` | **no key**; actions pause for 30 s or longer | no key | `noanswer` |
| transport `handled: "no"` (never written, `REFUSED_STREAM`, `GOAWAY` below this request, status 12) | `nothing` | keys | no key | `refused`, why `nothing` (in `api`) |
| transport `handled: "unknown"` (timeout, status 4, a reset after the write, the socket closing, any other status) | `unknown` | **no key**; actions pause for 30 s or longer | no key | `noanswer` |

One request has 1500 ms (`grpc-timeout: 1500m`, the module's timer at 1800 ms).

Messages to a tablet, with the toast the deck shows (`public/i18n.js` gets Spanish, French
and German for each):

```js
{ t: "noanswer", id }                    // "No answer from the game"
{ t: "refused", id, why: "inactive" }    // "Not available right now"
{ t: "refused", id, why: "limited" }     // "Too fast"
{ t: "refused", id, why: "nothing" }     // "The game didn't take that"
```

Each also flashes the button as `blocked` does (`denied(id)`). A `device=streamdeck` client
is sent `{ t: "blocked", id }` instead, which it already knows. The free text in the game's
answer is not passed on; the console logs its first 80 printable characters.

In a dry run with a fake game, `report()` adds `via` and the verdict to the showcase's
press events.

## 9. The app window: GAME LINK panel

The server tells the window with one event, on every change (and `hz` at most every 5 s):

```
@ui {"t":"gamelink","state":"live","channel":"LIVE","build":"4.10.201.48085","generation":"A",
     "port":2942,"hz":17,"mode":"keys","actions":"off","listed":0,"usable":0,
     "external":false,"cfg":"ok","liveState":true}
```

`cfg` is `ok`, or `differs` when `gameActions` and the game's `user.cfg` disagree about
actions. `liveState` is the setting, so the window can tell "connected for the actions,
live state off" from live. The window sends nothing new: settings go through the existing `set` line.

**Where.** The window is sized to fit a 768-pixel screen, so nothing can be added below.
The panel takes the right 284 px of the log's row (`logBox` gets narrower) and grows with
the window as the log does. To be checked on Windows.

**What it shows.** A title, one state line with a dot, one note, one actions line (2.4),
and a `Set up Star Citizen...` button.

| `state` | dot | line | note |
|---|---|---|---|
| `off` | dim | OFF | Live state is turned off. |
| `no-game` | dim | STAR CITIZEN ISN'T RUNNING | |
| `not-enabled` | warn | NOT SET UP | Star Citizen isn't sending live state. Click "Set up Star Citizen...". |
| `no-service` | dim | NOT IN THIS BUILD | Star Citizen {channel} {build} doesn't offer live state right now. |
| `connecting` | dim | CONNECTING | |
| `no-schema` | warn | CAN'T READ THIS BUILD | SpoolUp couldn't find the game's data definitions in StarCitizen.exe. |
| `unsupported` | warn | NEEDS A NEWER SPOOLUP | This build asks for something SpoolUp doesn't know yet. |
| `refused` | warn | THE GAME SAID NO | Star Citizen refused the connection. |
| `waiting` | good | CONNECTED | Waiting for you to spawn. |
| `live` | good | LIVE | {channel}: {hz} updates a second. Nothing leaves this PC except to your paired decks. |

Actions line (2.4): `ACTIONS: KEYS`; `ACTIONS: {usable} OF THE GAME'S {listed}`;
`ACTIONS: THE GAME LISTS NONE, SO BUTTONS PRESS KEYS`; `ACTIONS: PAUSED`.

Two warnings replace the note when they apply:

- `external`: "Star Citizen is offering this to your whole network. SpoolUp didn't set
  that. Remove grpc.client.server.external from user.cfg." (warn dot)
- `cfg: differs`: "Actions are set to {mode}, but Star Citizen's file says otherwise. Click
  "Set up Star Citizen..."."

Every string gets Spanish, French and German rows in `Lang`.

## 10. "Set up Star Citizen..."

A `HudDialog` like `KeybindProfileWindow`, opened from the GAME LINK panel and from
Settings beside "Install keybind profile...". The dialog does the Windows part; the file
work is a server command, as `--merge-profile` is.

### What the player sees

- **STAR CITIZEN COPIES**: the channels from `--game-link-setup status`, each with a tick
  box and its state: on, not set up, or "this build offers no live state".
- **WHAT THIS DOES**, in plain words:
  "Star Citizen can tell programs on this PC what your ship is doing: gear, power,
  warnings. SpoolUp uses that to light the deck's buttons from the game. To turn it on,
  SpoolUp adds its own lines to user.cfg in the game's folder and sets one Windows setting
  for your account (GRPC_CLIENT_SERVER_ENABLED). It keeps a copy of user.cfg first. Then
  quit the RSI Launcher, from the tray too, and start the game again."
  "Any program on this PC can then read the same, your aUEC balance included. Other
  computers can't: SpoolUp never opens it to your network."
- **Live state** on or off (`liveState`).
- From 2.4, **Buttons use**: Keys only / Game actions, keys as a backup / Game actions only
  (`gameActions`), with one sentence under it: "This lets every program on this PC send
  these actions to Star Citizen, not only SpoolUp."
- **Turn on** (primary), **Undo**, **Close**, and a status note that says what was done,
  per channel, and what to do next.

Turn on sends the two settings to the server (`set`), runs the command below for the ticked
channels, then sets the Windows variable. Undo runs the command's `undo` and clears the
variable if SpoolUp set it.

### `--game-link-setup`

```
TabletDeckServer.exe --game-link-setup status
TabletDeckServer.exe --game-link-setup apply --channel LIVE --channel PTU --actions off
TabletDeckServer.exe --game-link-setup undo  --channel LIVE
```

It prints one line of JSON and exits: 0 done, 1 bad arguments, 2 no copy of the game found,
4 a file couldn't be written. With `--dry-run` it prints what it would write and writes
nothing. Channels come from `findInstalls()`; a path is never taken from the command line.
`status` prints an `id` for each copy, and `--copy <id>` in place of `--channel <name>`
names one copy when two have the same channel name; the dialog always uses it.
`--actions` is the dialog's choice (`on` for `auto` and `api`); left out, it follows
`gameActions` in `config.json`.

```js
{ channels: [{
    channel: "LIVE", file: "…\\LIVE\\user.cfg", exists: true,
    ours:      { telemetry: true, actions: false },       // SpoolUp's block, null when absent
    effective: { telemetry: true, actions: null, external: false, port: 0 },  // last line wins
    changed: true, backup: "…\\LIVE\\user.cfg.spoolup-backup", error: "" }],
  variable: "GRPC_CLIENT_SERVER_ENABLED" }
```

**What it writes.** One block at the end of `<channel>\user.cfg`:

```
; >>> SpoolUp game link. "Set up Star Citizen..." > Undo in SpoolUp removes these lines.
server.game.telemetry.enabled = 1
server.game.telemetry.trigger.actions.enabled = 0
; <<< SpoolUp game link
```

- The game takes the last line for a setting, so a block at the end wins without touching
  the player's own lines, and removing it puts theirs back in charge.
- The actions line matches the setting: `1` for `auto` and `api`, `0` for `keys`. One
  exception: with `keys`, if the player's own file already sets that line, SpoolUp writes
  no actions line and says so. Another program of theirs may rely on it, and switching it
  off for them isn't SpoolUp's call.
- It writes those two settings and nothing else. It never writes
  `grpc.client.server.external`, `.address`, `.port`, `.channel.args` or any other line
  (protocol.md lists them), and it refuses to add its block while the file sets the
  external bind to anything but 0: it says why and leaves the file alone.
- Before its first change to a file it copies it to `user.cfg.spoolup-backup` (kept, never
  overwritten). A file that didn't exist is noted as created.
- It keeps the file's line endings and a byte-order mark, adds a final line break only when
  one is missing, writes to a temporary file beside it and renames. Running it again
  replaces the block in place. A file that is a link, or has a second name, is left as it
  is (`linked`): the rename would make it a file of its own.
- What it did is recorded in `<settings folder>/gamelink/setup.json`.

**Undo** removes the block between the two marker lines and nothing else, so whatever the
player changed since stays. If the file was created by SpoolUp and holds nothing else, it
is deleted. It never copies the backup over the file; the backup is there for the player.

**The Windows variable** is the dialog's job (`Environment.SetEnvironmentVariable`, user
scope, which also tells running programs). It sets `GRPC_CLIENT_SERVER_ENABLED=true`, which
is what switches the service on in LIVE 4.10. It notes under `HKCU\Software\Tablet Deck`
whether the variable was already there. Undo deletes it only if SpoolUp created it and it
still reads `true`. It never sets the `EXTERNAL` or `PORT` variables. Run from source
without the window, the command prints the one line to type instead.

**After.** The dialog can't see the result until the game starts again. It says so, and the
panel then reports what the next `Game.log` shows.

**A passphrase.** Two projects say a later build may ask for one; nothing confirms it. If
it comes, it is typed in this dialog, kept on the PC, never logged and never sent to a
tablet. Until then the link reports `unsupported` or `refused` and guesses nothing.

## 11. Tests: a fake game

SpoolUp has no test suite, and the game link is the first part that can't be checked by
looking: its failures are double presses and stuck keys. So it gets tests that run with
Node alone (`node --test`, `node:assert`; no packages), on any system, in a dry run.

### The tools

- **`tools/fake-sc.js`**: an `http2.createServer()` on `127.0.0.1` that speaks the three
  calls from a script. It is a development tool and isn't packed into the installer.
  - It builds its **own made-up definitions** at start: the same package, message and field
    names SpoolUp reads, with field numbers shuffled and a few fields SpoolUp doesn't know.
    It writes them into a "fake exe": a file of random bytes with the two definition files
    somewhere inside, decoys, and one of them across a window boundary. A client that
    decodes this stream can only be reading field numbers from the exe by name, which is
    the point, and the repository holds none of the game's own definitions.
  - Scripts say what to send and how to answer: frames for on foot, sitting down, power up,
    gear down, a lamp test, a part going missing; and per action an answer (each status,
    an unknown number, an empty message), a hang, a late answer, `REFUSED_STREAM`, a
    `GOAWAY`, status 12, or the socket closing after the request arrives.
  - It counts every request it receives.
- **`tools/test-gamelink.js`**: the tests. It starts the fake game, then
  `node server.js --dry-run --port <free> --game-link-port <n> --game-exe <fake exe>`,
  connects as a tablet over `/ws`, and reads the dry run's `/events` for what was "pressed".
- **Real captures, optional.** With `SPOOLUP_SC_FIXTURES=<folder>` set, extra tests read
  real definitions, recorded frames and byte-exact messages from that folder (the layout
  protocol.md, section 12, describes). They are skipped when it isn't set, and the files
  stay out of the repository.

### What is tested

**`grpcwire.js`**: a varint at each length to 10 bytes; negative `int32` and `int64`; the
largest `uint64`; packed and unpacked floats; a length past the end; wire types 3, 4, 6 and
7; a message split at every byte position across chunks; two messages in one chunk; the
compressed flag; a message over `max`.

**`scschema.js`**: the scan finds both files in the fake exe, at a window boundary, among
decoys, and the longest of two candidates with one name; a file with no definitions; a
truncated one; the cache is used on the second run, rebuilt when the exe's size or time
changes, and thrown away when its bytes don't match its id; decode by name with shuffled
numbers; unknown fields skipped; a missing sub-message is missing and a missing plain field
is its default; an explicit zero in an `optional` field is kept; `generation` for three
made-up shapes.

**`sclocal.js`**: each row of the `handled` table; a trailers-only answer; cancel; the
timer firing and a late answer being ignored; the fifth call at once; a server that isn't
gRPC; a closed port. One test asserts the module has no way to name a host.

**`gamestate.js`**, from scripted frames with a made-up clock: three-frame settling; a
one-frame flicker changes nothing; the half-second rule for warnings; a part missing for
3 s turns its lamps to `null`; a `prove` lamp stays off the list until both values were
seen; `gear` missing means `null`; the altitude sentinel removes `alt`; values are rounded
and sent at most every 250 ms; a key outside `VALUES` can't be produced.

**Privacy**: the script's frames carry a wallet of 987654321, a player name and ids ending
in twelve digits. The test searches every message sent to the tablet, and every `@ui` line,
for them. A `device=streamdeck` client receives no `tele`.

**Routing**, one tap of Lights (`fa-lights`) per case, in `auto` and in `api`:

| the fake game answers | requests it saw | keys in the dry run | the tablet hears |
|---|---|---|---|
| `OK` | 1 | none | `state` |
| `FAILED`, `UNKNOWN_ACTION`, `FILTERED` | 1 | `auto`: one press of L. `api`: none | `api`: `refused` |
| `MAP_INACTIVE`, `RATE_LIMITED` | 1 | none | `refused` |
| status 0, status 99, an empty message, garbage | 1 | none | `noanswer` |
| nothing for 3 s | 1 | none | `noanswer` after about 1.8 s |
| `OK` after 2.5 s | 1 | none | `noanswer`, and nothing more when the answer lands |
| the socket closes after the request | 1 | none | `noanswer` |
| `REFUSED_STREAM`; status 12 | 1 | `auto`: one press | |
| the fake game is stopped before the tap | 0 | one press (the route was keys from the start) | |

More cases:

- After any `noanswer`, the next tap goes straight to keys until the list has been read
  again, and the fake game saw no request for it.
- Ten quick taps of one button: the fake game saw at most ten requests, in order, and the
  dry run pressed no key for any that answered `OK`.
- A key tap queued before an action tap of the same button lands first.
- `gameActions` changed while a tap waits in the queue: one path, one press.
- Lights tapped with `gameActions: keys`: no request at all.
- Eject, Self-D, Engage Quantum, Emergency Exit, the doors and mobiGlas: no request in any
  mode, also from a layout that names those actions on a tap button.
- A dry run without the two test flags, pointed at the fake game on 2942: frames are read,
  and no request is ever sent.

**Holds** (Radar Ping):

- `down`, 800 ms, `up`: one request with `hold_ms` near 800, no key.
- `down`, then the tablet's socket is destroyed: no request, no key, and nothing held.
- `down`, then no heartbeat for 5 s: the same.
- `down` with the link up, the fake game stopped, `up`: in `auto` one key press of about
  the held time, released; in `api` none.
- `down` with the link down, the fake game started, `up`: key down and key up, no request.
- `HOLD_NOT_ALLOWED`: in `auto` one key press for the held time.
- At the end of every test: `keyHolds` is empty (every `key d` in the log has its `key u`).

**Pairing and ports**: `/ws` without the code is refused and hears nothing; none of the
five modules contains `listen(` or `createServer(` (the test reads their source); no tablet
message changes `liveState` or `gameActions`.

**Setup** (`--game-link-setup` against a made-up folder): no file; an empty file; CRLF and
LF; a byte-order mark; the player's own lines for both settings, before and after the
block; the block already there; `apply` twice gives the same bytes; `undo` after `apply`
gives back the first bytes exactly; `undo` keeps a line the player added in between; a file
that sets the external bind is left alone and reported; a read-only file is reported; no
output ever holds `external`, `address` or `port` as a line to write.

### By hand, on Windows with the game

Section 13.

## 12. Phases

Each was planned as a release of its own and leaves the deck working if the game's service
is off, changes or goes away. As built: 2.3.0, which isn't released yet, holds the 2.3 and
2.4 phases together.

### 2.3 Live state

- `grpcwire.js`, `scschema.js`, `sclocal.js`, `gamestate.js`, `gamelink.js` (reading only),
  the `Game.log` facts, and their lines in `scripts/build.js`.
- `liveState`; `gameStates`, the `state` fields and `stateSrc`; the `tele` message and
  `public/tele.js`; the unknown mark; the two countermeasure counts; the sentence in the
  Deck settings sheet; the list in the showcase.
- The GAME LINK panel and "Set up Star Citizen..." with live state only. The setup writes
  the telemetry line, and the actions line as `0` under the rule of section 10.
- `tools/fake-sc.js` and the tests for everything above.
- Docs: `CHANGELOG.md`; the README (what it is, what it reads, the settings table, how to
  turn it on and undo it); `SECURITY.md` (SpoolUp now reads `StarCitizen.exe` on disk for
  the definitions and writes `user.cfg` only from the setup dialog; it still never reads or
  changes the game's memory); `docs/DEVELOPMENT.md` (the fake game, the `tele` message);
  `docs/STREAMDECK-API.md` (the new `state` fields, which a client may ignore); the table
  and rules in `AGENTS.md`; `site/index.html` if it lists the feature.

Stands on its own: on LIVE today it makes six lamps real, adds the counts, and says why
when there is no data.

### 2.4 Actions

- `data/sc-api-actions.json` and `tools/check-api-actions.js`; `gameActions`; `route()`;
  `Link.action()` and `Link.trigger()`; the answer table; the `noanswer` and `refused`
  messages and their toasts; the actions line in the panel; the choice and its sentence in
  the dialog; the setup writing the actions line as `1`.
- The routing, hold and setup tests.
- Ships with `keys` as the default. On every build that exists today it changes nothing in
  any mode, because no build lists actions. It must not be called tested against the game
  until a build serves actions again.

### 2.5 Follow the game

Display only. Nothing here sends a key or an action.

- Panels follow `seat` (on foot, pilot, gunner), a per-device choice like "Follow Stream
  Deck scenes". Paging for this reason sends no `panel` message, so a Stream Deck isn't
  paged by it.
- Battle alerts use the ship's state: quiet for a moment after boarding, and no proximity
  alert with the gear down.
- A quiet "no change" hint when a toggle went out and a lamp the game answers for didn't
  move within 2 s. A hint only; nothing is sent again.
- `gameShare` and the first readouts that need it. The needles for master mode and
  operator mode. Whatever the redesign draws from `tele`.

## 13. Checked: double presses, stuck holds, unpaired access, port exposure

A second pass over the design against the code. Each line says what could go wrong and
what stops it.

**Double presses**

1. *An action is accepted but its answer is lost, and a key follows.* Keys follow only a
   `nothing`, and `nothing` is only the four statuses in which the game says it did nothing
   and the four transport outcomes that prove the request never ran. A timeout, a reset
   after the write, status 0, an unknown number, an empty or broken answer: no key.
2. *A late answer after the timeout.* The stream is canceled when the timer fires and the
   outcome is already settled; the late bytes are dropped.
3. *A retry somewhere.* There is none: `sclocal` writes a request once, `gamelink` never
   sends one again, a new connection never replays, and Node's `http2` client doesn't
   resend.
4. *A press split across two paths.* `route()` runs once and its result rides with the
   press; `applyState` runs in exactly one of the two branches.
5. *An action tap overtaking a key tap of the same button, or the other way round.* Both
   wait in `tapsAhead` by the button's keys.
6. *Presses piling up behind timeouts and all landing later.* The first unknown outcome
   pauses actions for 30 seconds or longer, so the next presses are key presses from the
   start; `TAPS_WAITING` still drops what waited too long, and a tap whose tablet left is
   dropped.
7. *The fallback pressing keys in the wrong window or into a held modifier.* The focus
   check, `btn.unbound`, `client.gone` and `heldModifierAgainst` are all checked again
   right before the fallback keys.
8. *`MAP_INACTIVE` breaking buttons that work by key.* Found on this pass: Star Map,
   mobiGlas, Wipe Visor and the emotes answer `MAP_INACTIVE` from a seat, and that status
   never falls back, so in `auto` they would stop working where they are used most. The
   table keeps the `player` and `player_emotes` maps on keys.
9. *The game's own rate limit.* `RATE_LIMITED` never falls back and is never sent again.
10. *A dry run reaching a real game.* A dry run sends actions only to a fake game named on
    the command line.

**Stuck holds**

11. *An action hold leaves something down.* It puts no key down at any time. The game ends
    its own hold after `hold_ms`, which is at most 5 s, also if SpoolUp stops meanwhile.
12. *The finger lifts during the `down`'s focus check.* `hold.armed` isn't set yet, so
    nothing is sent, as for a key hold today.
13. *The tablet sleeps or disconnects mid-hold.* `releaseAll()` finds the hold; a key hold
    is released as today, an action hold sends nothing.
14. *The link comes or goes between `down` and `up`.* The path was fixed at `down`. A key
    hold always gets its key up. An action hold whose link went away becomes, in `auto`,
    one timed key press through `tapButton`, which has its own release and focus cut.
15. *The fallback key press itself.* It is an ordinary timed tap of at most 5 s: `tapCuts`
    ends it when the game loses focus, and `shutdown()` releases `keyHolds` as today.

**Unpaired access**

16. *A new way in.* There is none: no new route, no new socket. Lamps and `tele` go only to
    clients that passed `checkPairing()` on `/ws`.
17. *A tablet naming an action.* It can't: it sends a button id. The action comes from the
    layout on the PC, must be listed by the game now, and must be `api` in SpoolUp's table.
    A layout made in the editor that puts Self-D on a tap button still presses keys.
18. *A tablet changing the game link or the game's files.* `liveState` and `gameActions`
    change only through the window's `set` line or `--set`; `user.cfg` only through the
    setup command, which takes channel names, not paths.
19. *Personal data reaching a deck.* Only keys in `VALUES` can be sent; the wallet, name,
    place, contract, CrimeStat and shard are not in it before 2.5, and instance ids never.
    A test searches every outgoing message for them.
20. *Text from the game used as markup or as an instruction.* It is cut to a small
    character set on the server and written with `textContent`. The answer's free text
    isn't passed on at all.
21. *The Stream Deck plugin.* It hears the same `state` messages with fields it can ignore,
    no `tele`, and `blocked` where a tablet hears `refused` or `noanswer`.

**Port exposure**

22. *SpoolUp opening the game's service to the network.* It never writes the external bind
    or the address, as a file line or a variable; a test checks the writer can't produce
    them. It refuses to add its block to a file that sets the bind, and the panel warns
    when the log shows the game listening beyond this PC.
23. *SpoolUp becoming a relay for it.* Tablets get the allowlisted values and can press
    the layout's buttons. Nothing passes raw frames or raw calls through.
24. *Connecting somewhere else.* The address is a constant; only a port number, 1024 to
    65535, is read from the log, the file or the environment.
25. *Another program on the port.* It could show wrong lamps or swallow a press. It can't
    make SpoolUp press anything the player didn't tap (rule 5), and no secret is sent to
    it. SpoolUp connects only while the game runs.
26. *Turning the service on for other programs.* Any program on the PC can use it once it
    is on; no client can prevent that. The dialog says so in one sentence, twice: for
    reading, and for actions. With `keys`, SpoolUp writes the actions line as off unless
    the player's own file already decides it.
27. *The fake game.* It listens on `127.0.0.1` only and isn't in the installer.
28. *Reading the exe.* On disk, read only, and only after the game has answered as gRPC.
    Never the game's memory.

## 14. Needs a Windows PC and the game

None of this could be checked where the design was written. Until someone does, say so.

- That the env variable alone turns the service on in LIVE, and whether the `user.cfg` line
  alone would (then the variable isn't needed).
- That the game reads a block with `;` comment lines, and CRLF and LF, as written here.
- `scan()` against a real `StarCitizen.exe`: that it finds both files and how long it
  takes.
- The six `yes` lamps on LIVE, the settle times, and what `vehicle.state.power` looks like
  with everything off.
- Which `prove` lamps prove themselves on LIVE.
- The panel's place in the window, and the dialog.
- How long a refused connection takes to report.
- A press while the game isn't in front sends no action (a dry run always counts as
  focused, so the tests can't show it).
- Everything about actions, once a build serves them: each status, the 1500 ms budget, the
  hold (nobody has reported testing `hold_ms`), whether an action is taken while the game
  isn't in front, and whether `server.game.telemetry.trigger.actions.enabled` does what its
  name says.
- Every generation C field.

## 15. For the owner: where this goes past the reviewed decisions

The decisions were followed. These points they left open or the code forced, each decided
here and easy to change:

1. **`api` mode** means: the same buttons as `auto` go by action, and a refusal is shown
   with no key. Buttons the game doesn't list still press keys.
2. **Emergency Exit stays on keys**, with eject, self-destruct and engage quantum.
3. **The `player` and emote maps stay on keys** because of `MAP_INACTIVE` (section 13,
   point 8). Emotes by action on foot would work without the keybind profile; worth
   revisiting with a game to test on.
4. **The door and port actions stay on keys** while they answer `FAILED`.
5. **The focus check applies to actions too.** The game might take an action while it
   isn't in front; allowing that is a change to a ground rule and is left to the owner.
6. **With `keys`, the setup doesn't switch actions off over the player's own line.**
7. **The Windows variable is set by the app window**, the file by the server command.
8. **The modules are handed to `gamelink.create()`** instead of requiring each other,
   because of how the installer build inlines them.
9. **The `prove` rule** for fields a build may not fill.
10. **Stream Deck clients** get the new `state` fields and `blocked` for refusals, and
    nothing else new. No plugin work is needed, and none was designed.
11. **The count**: `hud.json` has 168 buttons, 167 with an `scAction`; 77 name a listed
    action. Both earlier figures were right.
12. **The name "GAME LINK"** is kept as decided. community.md, risk 10, explains why it is
    worth a second look before it is on the window. Decided since: people read "game
    connection" (section 2, Naming).
13. **Three new ground rules** (5, 6 and 7 in section 1) are proposed for `AGENTS.md`.
    Decided since: `AGENTS.md` has them, and a fourth for what stays on the server.

## 16. Numbers

| what | value |
|---|---|
| address | `127.0.0.1`, port from the game, default 2942 |
| largest message | 8 KiB on the stream, 256 KiB for the action list |
| one action's time | 1500 ms asked of the game, 1800 ms on SpoolUp's timer |
| actions at once | 4 |
| a hold sent to the game | `config.tapMs` to 5000 ms |
| settling | 3 frames; 0.5 s for warnings |
| a part is stale after | 3 s |
| `tele` changes | at most every 250 ms |
| connection tries | every 3 s for a minute, then 10 s; 60 s when the build offers no service |
| exe scan | 4 MiB windows, 1 MiB overlap |
| cached definitions | the 4 most recently used |
