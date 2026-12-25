# SpoolUp 3 protocol

How decks, the Stream Deck plugin and third-party plugins talk to the SpoolUp
core (`SpoolUp.exe`) on the gaming PC. Everything here is local: the core
listens on the PC, clients are on the same PC or the same home network.

Version: `3`. The core sends its protocol version in `hello`; a client that
sees a higher major version should say so and keep to the messages it knows.

## 1. Transport and pairing

- HTTP and WebSocket on one port (default `8765`).
- `GET /` serves the deck. Static files are gzip-compressed with ETags.
- `GET /ws` upgrades to a WebSocket. Text frames, one JSON object per frame.
  Every message has a string `t` (type).
- Every WebSocket and every `/api/*` route needs a **device token**, sent as
  `?k=<token>` on the WebSocket URL or `Authorization: Bearer <token>` on HTTP.
  The WebSocket also checks `Origin`: it must be absent (native clients) or
  match the `Host` the request came to.

A device gets its token in one of three ways:

1. **QR code or link.** The SpoolUp window shows a QR code with
   `http://<pc>:8765/?pair=<one-time code>`. The deck trades the code:
   `POST /api/pair {"code": "...", "name": "iPad", "kind": "deck"}` →
   `{"token": "...", "pc": {"id": "...", "name": "..."}, "device": {"id": "...", "name": "..."}}`,
   or `403 {"error": "code"}` for a wrong or spent code (it counts toward the
   rate limit). A code works once and expires after 10 minutes; the window
   shows a fresh one as soon as its code is used, and replaces it a minute
   before it would expire.
2. **Approve on the PC.** A client with no code asks:
   `POST /api/pair {"name": "Pixel 8", "kind": "deck"}` → `{"request": "<id>",
   "pin": "4821"}`. The SpoolUp window shows "Pixel 8 wants to connect · 4821"
   with Allow and Deny. The client polls `GET /api/pair?request=<id>` →
   `{"state": "waiting" | "denied" | "expired"}` or `{"state": "ok", "token":
   "...", "pc": {...}}`. At most 3 requests wait at once; each expires after 2
   minutes.
3. **Same PC.** A process on the PC itself (the Stream Deck plugin, a local
   plugin) reads `%APPDATA%\SpoolUp\local.json` (`{"port": 8765, "token":
   "..."}`), which only the player's Windows account can read.

Tokens are 128-bit random, stored hashed, listed in the SpoolUp window and
revocable there. Wrong tokens are rate-limited per address, including
localhost.

Discovery: the core answers DNS-SD for `_spoolup._tcp` with TXT `v=3`,
`id=<pc id>`, `name=<pc name>`. Clients remember a PC by `id`, not by address.

## 2. Client → core

| `t` | fields | meaning |
|---|---|---|
| `hello` | `kind` (`deck`, `streamdeck`, `plugin`), `name`, `v` (protocol), `catalog` (bool), `want` (optional list of state roots: `link`, `game`, `me`, `ship`, `weapons`, `assumed`, `cargo`; default all but `cargo`, which comes only when named) | First message; a second `hello` on one connection is ignored. The core answers `hello`, `catalog` (if asked with `"catalog": true`) and `snap`, then sends patches and alerts. |
| `act` | `id` (action id), `ph` (`tap`, `down`, `up`; default `tap`), `n` (client counter, echoed in the `ack`) | One press of one action. `tap` presses and releases once. `down`/`up` hold an action marked `hold` in the catalog; `down` on any other action is a tap and its `up` does nothing. There are no sequences, repeats or timers: one message is one press, and it must come from a deliberate touch, key, dial step or spoken phrase. |
| `hb` | `n` | Heartbeat, every 1.5 s. The core echoes it. A client silent for 5 s (no message of any kind) has its held actions released. |
| `view` | `station` | Tells other devices which station this device shows (for follow mode). Display only. |
| `ack-alert` | `id` | The player dismissed an alert on this device. |
| `cargo` | `op` and its fields (section 9.3), `n` | A player's own input to SpoolUp Cargo: a correction, an offer to check, a tick, a preference, a run started or ended, a fleet change, an answer. Never a press: no cargo op reaches the press path. Answered with `cack`. |

## 3. Core → client

| `t` | fields | meaning |
|---|---|---|
| `hello` | `v`, `core` (version), `build`, `pc` `{id, name}`, `device` `{id, name}` | Sent once. `build` names this build of the deck's files (a hash of the files the core serves): a deck that sees another build than the one it was loaded with loads the page again, once per build, so a core update never leaves an old deck talking to a new core. |
| `catalog` | `actions`, `stations`, `quickbar`, `shortcuts`, `rev` (string) | The action catalog, the stations, the quick bar and the warning lamps' shortcuts (section 5), as in `data/actions.json` and `data/stations.json`. Sent on request; `rev` changes with any of the catalog files. |
| `snap` | `s` (the whole state, section 4), `alerts` (active alerts) | Sent after `hello` and after a reconnect. A root that is not known is `null`; inside a known object, unknown members are left out. |
| `p` | `d` (object of changed paths → new value) | State patch, one message per change batch. A path is dotted (`"ship.gear"`); a value of `null` removes that subtree (`"ship": null` when the player leaves the ship). Lists (`me.loc.path`, `ship.shields.faces`, `weapons.list`) travel whole at their own path. Analog values are rounded (see section 4) and each is sent at most 10 times a second; discrete changes at once. Patches never overtake the `snap`. |
| `ack` | `n`, `ok`, `via` (`game`, `keys`), `err` | Answer to `act`, in the order the connection sent its acts. `via` is left out when the press never reached a path (`unknown`, `offline`, `rate` from the core's own guard); `err` is left out when `ok`. `via` is `keys` when the game answered that it did nothing and the press went by keys instead (section 5). `err`: `offline` (no way to reach the game), `unbound` (no bind and not triggerable), `focus` (Star Citizen is not in front: on the keys path, or for a `focus` action on the game path), `filtered` (the game refused: menu open, incapacitated…), `inactive` (the action's map is not active, wrong seat or mode, and the player has no key for it), `rate` (the game's or the core's limit, or the key sender is busy), `unknown` (no such action, the game answered FAILED and the player has no key for it, or the game's answer was unclear). |
| `alert` | `a` `{id, key, sev, on, text, i18n, args, at, ttl}` | An alert turned on or off (section 6). `i18n` is the rule's `{es, fr, de}` texts or `null`; `{name}` in them is filled from `args` by the client. |
| `released` | `id`, `why` | The core let go of a hold (`focus`: Star Citizen left the front; `timeout`: held for 2 minutes; `gone`: the connection closed or went silent). |
| `view` | `station`, `from` (the other device's name) | Another device changed station. |
| `hb` | `n` | Echo. |
| `cack` | `n`, `ok`, `err`, `data` | Answer to `cargo`. `err` is a label (`NO LINE A`, `off`…); `data` is the op's result (an offer check, a new id). |
| `cargo.run` / `cargo.plan` / `cargo.fleet` | `run` / `plan` / `fleet` and `prefs` | SpoolUp Cargo's whole lists (section 9.2), to clients that named `cargo` in `want`: after `snap`, then whenever one changes. |

## 4. State

One JSON tree. Absent or `null` means "not known" or "does not apply": a
client must show that differently from off/zero. Ratios are 0..1.

```
link
  game        "offline" | "frontend" | "loading" | "ingame"
  telemetry   "off" (game not running) | "disabled" (game runs, telemetry not turned on)
              | "denied" (wrong passphrase) | "connecting" | "live" | "stale"
  actions     true when the game accepts TriggerGameAction
  actionsOff  "game" when the game's actions look turned off in the game (below), else ""
  keys        true when the key sender works and binds are loaded
  focus       true when Star Citizen is the foreground window
  channel     "LIVE" | "PTU" | ...     version  "4.10.3"
game
  mode  menu(bool)  fps  ping  loss  sfps  shard
me                          (null until a character exists)
  name  loco "foot"|"eva"|"seat"   role "pilot"|"gunner"|"crew"|""   seat
  op    "inactive"|"flight"|"combat"|"turret"|"missile"|"scan"|"mining"|"qnav"|"refuel"|"salvage"|""
  uec  crime  dead(bool)  downed(bool)
  hp o2 food water  (0..1)   temp(°C) bpm grav pres tox(0..3)
  env   {temp, rad, air(bool)}
  loc   {path:[names, outermost first], id, juris, armistice(bool)}
  contract {title, giver, obj, done, total, ends(unix ms), id, rev} | null
ship                        (null when not in a vehicle)
  name cls mfr  type "ship"|"ground"|"gravlev"|"boat"
  lights(bool)  doors {open(bool), locked(bool)} | null
  landed(bool)  gear "up"|"down"|"lowering"|"raising"|null   vtol (same)   xform (same)
  speed(m/s) h2 qt(null if none) g gmax alt ralt vs atm hdg
  boost {on, out, res, crit}
  power {plants, engines, weapons, coolers, life, grav, sensors, shgen, shemit}  (bools)
  shields {level, faces:[front, back, left, right]} | null     hull (0..1 | null)
  mm "nav"|"scm"|"stealth"|null    mmReady(bool)
  q {state "off"|"idle"|"align"|"travel"|"cool", spool, cal, dest, eta(s), dist(m)} | null
  ann {pwr, wpn, thr, shld, cool, qdrv, radr, prox, hit, misl}
        each 0 nominal, 1 off, 2 minor flashing, 3 minor, 4 major flashing, 5 major
  ifcs {coupled, esp, gcomp, gsafe, cruise, limiter, prox, proxland, stability, core, wind, command}
        each -1 not reported, 0 off, 1 on (the switch, even while it waits for the engines);   plus  lamp(bool) light amplification
weapons                     (null without weapon controls)
  preset presetName gimbalsLocked staggered
  list [{name, powered, ready, inPreset}]    cm {decoy, noise}
assumed                     (object: toggle group → bool)
cargo                       (only when asked for; null when SpoolUp Cargo is off: section 9)
  on  run  now  lines  plan  offer  fleet  prefs  ask  proposals
```

`assumed` holds toggles the game does not report. SpoolUp flips them when their
action is pressed, so they are a best guess: a client must draw an assumed
state differently from a known one. A group never pressed is absent; the
first press of a toggle makes it `true`, an explicit action (`set`) sets it.
Ship groups (`flight-ready`, `port-locks`) are forgotten when the ship goes
away or changes, body groups (`flashlight`, `helmet`) when the character dies,
and every group when the game quits.

How the core fills the tree:

- `link.telemetry` is `disabled` both when the game runs and nothing listens on
  its telemetry port and when the game answers but has no passphrase yet;
  `stale` keeps every other value as it was, while `off`, `disabled` and
  `denied` make `game`, `me`, `ship` and `weapons` `null`.
- `link.game` comes from the game's own state while telemetry is live or
  stale; without telemetry it is `ingame` while the game's process runs (keys
  still work) and `offline` otherwise. In the core's demo `link.channel` is
  `DEMO`.
- `me.role`, `me.seat` and `me.op` are `""` out of a seat. `me.dead` and
  `me.downed` follow the game's events and stay set until the player spawns
  or takes a seat, or their health has been back for 3 s (above 0 after a
  death, above 45% after a fall). The contract's details are kept from the frame that last carried
  them until a new contract's details arrive. `me.contract.id` is the
  contract's definition id (repeat accepts of one contract share it);
  `me.contract.rev` is the game's revision counter, which changes whenever
  the details do.
- `ship` is present only for the pilot (the game sends the vehicle frame to
  the pilot seat); a gunner has `me` and `weapons`. `ship.ifcs.*` is `-1` for
  a setting the game didn't send.
- A discrete value from the game (a state, a flag, a count: everything not
  listed as analog below) changes once three frames in a row agree, or once it
  has held for 150 ms, whichever comes first, so a single odd frame never
  flickers a lamp. A value that appears where nothing was known, `me.dead` and
  `me.downed` (events), and a value that follows the core's own successful
  press of an action whose catalog `state.path` names it (for 3 s) show at once.
- A part of the frame (`game`, `me`, `ship`, `weapons`) the game leaves out
  keeps its values for 3 s and only then becomes `null`; leaving the seat or
  dying (the game's events) clears `ship` and `weapons` at once.
- A number that isn't a reading is unknown: NaN, an infinity, or 3e38 and
  above (the game's "can't measure", as radar altitude far from the ground).
  Ratios (`me.hp`, `o2`, `food`, `water`, `ship.h2`, `qt`, `hull`,
  `shields.level`, `shields.faces`, `q.spool`, `q.cal`, `boost.res`) are clamped
  to 0..1. A gauge sent without a maximum is read against the game's scale:
  `me.hp` as a percentage, `me.o2` as a fraction; `food` and `water` are then
  unknown.
- `link.actionsOff` is `"game"` after three different actions in a row were
  answered FAILED with none answered OK since the stream went live: the
  game's trigger actions are off (`user.cfg`), so `link.actions` is `false` and
  every press goes by keys. The core tries the game again with one of the
  player's own plain taps every 3 minutes, and from scratch when the game
  restarts; an OK clears it. Nothing is pressed for the probe itself.
- Ratios are sent only when they move by 0.01 or more (or reach 0 or 1), so a
  gauge's last digit doesn't flicker.
- In a manned turret `ship.ifcs.lamp` is the turret's light amplification
  (when the game sends the vehicle part too; without it there is no `ship`).
- Analog values are rounded before they are sent: `ship.speed`, `alt`, `ralt`,
  `hdg`, `q.eta`, `me.temp`, `me.env.temp` to 0.1; `ship.g`, `gmax`, `vs`,
  `boost.out`, `me.grav`, `me.pres` to 0.01; ratios, `atm` and `me.env.rad` to
  0.001; `game.fps`, `ping`, `me.bpm`, `q.dist` to whole numbers; `game.loss`
  and `sfps` to 0.1. The core's alert rules see the values before rounding.

## 5. Catalog

`data/actions.json` is the one list of actions. An action id is the game's own
action name where one exists.

```
{ "id": "v_toggle_landing_system",
  "label": "Landing Gear", "short": "Gear",
  "i18n": {"es": "...", "fr": "...", "de": "..."},
  "icon": "gear", "cat": "flight",
  "mode": "tap" | "hold" | "timed", "ms": 1500,
  "tone": "neutral" | "go" | "caution" | "danger",
  "focus": true,                    // needs Star Citizen in front even through the game (below)
  "keys": "n",                      // Star Citizen's default bind, if any
  "map": "spaceship_movement",      // action map, for reading the player's binds
  "state": {"path": "ship.gear", "on": ["down", "lowering"]} | {"assumed": "esp"},
  "pair": {"on": "v_deploy_landing_system", "off": "v_retract_landing_system"},
  "voice": ["gear", "gear up", "gear down"],
  "common": true }                  // used all the time: the deck keeps it within one tap
```

How a press reaches the game (the one press path):

1. If telemetry is live, the game lists the action as triggerable and
   telemetry actions are on, the core calls `TriggerGameAction` once, with
   1.5 s for the game to answer. No keys and no focus needed, except for a
   `focus` action: those need Star Citizen to be the foreground window here
   too (the same check as keys; `focus` otherwise), so a device in another
   room can't eject the pilot while they are alt-tabbed. `focus` is set in
   the file for `v_eject`, `v_self_destruct`, `v_emergency_exit` and
   `v_toggle_qdrive_engagement`, and at load for every `danger` action. A
   `timed` action the game marks holdable is sent with `hold_ms` = `ms`. A
   `hold` action the game marks holdable is sent once, when the player lets
   go, with `hold_ms` = how long they held (at most 10 s): the game can only
   be told "hold for N ms", and this way an early release is a short hold,
   never a long one. A hold whose device goes away before letting go is
   dropped without pressing anything.
   The list (`ListTriggerableActions`) is asked for when the stream goes live,
   when the game's state becomes IN_GAME, when an actor or vehicle part first
   appears while the list is empty, on ACTOR_SPAWN and ACTOR_RESPAWN, and
   every 20 s while the stream is live and the list is still empty: the game
   lists nothing until the character is in the world.
   The game's answers:
   - OK: done. FILTERED → `filtered` (a menu or cutscene has the game; its
     keys would land there too). RATE_LIMITED → `rate`.
   - MAP_INACTIVE and FAILED prove the game did nothing (field reports:
     mobiGlas, the Star Map, visor wipe and emotes answer MAP_INACTIVE from a
     seat; the door, lock and port actions answered FAILED on several ships
     while their keys worked). The press goes to step 2 once, when the player
     has a key for the action, and the action goes by keys for the rest of
     the session (until the stream reconnects or the game restarts). Without
     a key the answer is `inactive` or `unknown`. A game hold's release that
     gets one of these answers presses nothing (a key hold would start only
     now) and answers the same; the next hold goes by keys.
   - UNKNOWN_ACTION (the list was out of date) takes the action off the list
     and goes to step 2. HOLD_NOT_ALLOWED stops treating it as holdable and
     goes to step 2. So does a call that never reached the game.
     PERMISSION_DENIED (the player turned trigger actions off) also switches
     the game path off until the next list.
   - An answer that leaves it open whether the game acted (no answer in
     1.5 s, the connection lost after the request went out, UNSPECIFIED or a
     status this build doesn't know) is `unknown` and never retried by keys,
     so nothing is pressed twice. Then every press goes by keys for 30 s,
     doubling with each such answer up to 8 minutes; a clear answer starts
     the count over and a game restart ends it.
2. Otherwise the core presses the player's own bind for the action once
   (their `actionmaps.xml`, read for the action's `map`, else the game's
   default key, else the catalog's `keys`; a mouse button or wheel bind,
   `mo1_mouse3`, the player's or the game's default, when there is no key) with
   `SendInput`, and only while Star Citizen is the foreground window. A bind the player cleared is
   `unbound`, even if the action has a default. `profileKey` is only used once
   the player's binds have it (the optional SpoolUp profile is installed). The
   binds are read again when `actionmaps.xml` changes and when the running
   channel changes. Holds are owned by the connection that made them.
   A bind may hold F4, which the game reads as the Advanced Camera Controls
   modifier: `f4+np_add` presses F4, taps Numpad + and keeps F4 down 350 ms
   in all, so the game doesn't also read F4 alone as a tap that cycles the
   camera.
3. Otherwise the press is refused (`unbound`, or `offline` when the game isn't
   running and telemetry isn't live).

The core also refuses more than 30 acts a second from one connection
(`rate`); releases (`up`) are never refused. Each connection's acts are
pressed one at a time, in the order it sent them (a quick tap's `up` never
overtakes its `down`); up to 64 may wait, and a press past that is answered
`rate` (a release waits for room instead). One connection's slow press holds
up no other connection.

`data/stations.json` describes the deck's five stations (FLY, FIGHT, WORK,
SYSTEMS, ON FOOT) as ordered lists of widgets. A widget names a kind
(`gear`, `power`, `shields`, `quantum`, `actions`, …) and the actions or state
it uses; each deck theme decides how that widget looks and is operated. A
station's `was` lists the ids it replaced (`pilot`, `combat`, …): a saved
station, a Stream Deck page or a link with an old id opens the new one. A
station's `context` says when following picks it (a pilot stays on FLY; FIGHT
comes up by itself only in a gunner seat or a turret). `quickbar` lists the
actions on the quick bar every station shows, `seat` and `foot`; the bar adds
the operator mode selector and master mode when the ship has them.
`shortcuts` maps each warning lamp (`pwr`, `wpn`, … `misl`) to the station and
widget kinds that deal with it: tapping a lamp shows them and presses
nothing.

## 6. Alerts

The core watches the state and raises alerts. An alert never presses anything.

```
{ "id": "misl", "key": "missile", "sev": "info" | "caution" | "warning" | "critical",
  "on": true, "text": "MISSILE INBOUND", "args": {}, "at": 1766000000000, "ttl": 0 }
```

`key` is stable and names the kind (`missile`, `hit`, `shields-low`,
`hull-critical`, `fuel-low`, `qfuel-low`, `boost-critical`, `gear-up-low`,
`gear-down-fast`, `armistice-in`, `armistice-out`, `crime`, `o2-low`,
`health-low`, `hunger`, `thirst`, `no-air`, `radiation`, `q-ready`,
`q-arrive`, `contract-time`, `ann-major`, `net-poor`).
`ttl` is how long a momentary alert shows, in ms; `0` means until `on: false`.
Clients choose how an alert looks, sounds and vibrates; lighting outputs follow
the highest active severity.

The rules are `data/alerts.json`; their semantics are written at the top of
`deck/js/core/rules.js` (the deck's demo) and implemented again in the core
(`internal/rules`). `data/alerts.tests.json` holds test vectors that both
implementations must pass (`go test ./internal/rules` and
`node deck/js/core/rules.test.mjs`). The core evaluates the rules after
frames, at most 20 times a second, and four times a second while telemetry is
up or an alert is on. Rules on warning lamps and flags (`missile`, `hit`,
`ann-major`) have `for: 500`: the condition must hold half a second before
the alert turns on. Rules on a level or a threshold (`shields-low`,
`hull-critical`, the fuel, boost, gear, health, oxygen, hunger, thirst, air,
radiation, CrimeStat and contract rules) have `for: 2000`: a ship or a
character that appears reads zero for a moment, and that raises nothing.

## 7. Rules for plugins

These follow the Star Citizen Developer Terms, and SpoolUp enforces them:

- One `act` is one press, started by the player. Nothing in the core presses
  on a timer or in response to telemetry.
- A dial presses once when it is pushed. Turning a dial only chooses what it
  shows or would press, except for a dial whose actions are steps (the Stream
  Deck plugin's Camera dial: zoom, field of view, orbit, tilt, depth of field,
  height): it presses one step for each detent the player turns, as a slider
  sends one tap per step. At most ten such presses a second: a detent that
  comes sooner than 100 ms after the last press is dropped, never queued, so a
  fast spin leaves no backlog of presses behind it.
- Following the game only changes the page a device shows, and never presses
  anything.
- State stays on the player's PC and local network.
- Plugins are free, like SpoolUp.

## 8. Pairing probes and the Bridge API

Open routes (no token), used by a deck before it is paired:

- `GET /api/pair?request=probe` → `{"core": "3.x", "pc": {"id", "name"}}`: "is a SpoolUp core here?"
- `GET /api/pair?check=1` with a token → `200 {"ok": true}` or `401`.
- A WebSocket whose token stops being valid is closed with code `4401`.

The Bridge API is what the PC's own window shows and does. SpoolUp's window
(`internal/winui`, a native window inside `SpoolUp.exe`) calls the same
operations in-process through `app.Control`, so the routes below and the
window can't disagree. The routes answer only the PC itself: the TCP
peer and the `Host` header must both be loopback (anything else gets `403`).
They need no token. A request with an `Origin` must come from the same host,
and every `POST` must be sent as `application/json` (an empty body is fine), so
a web page the player visits can't read or change anything. Bodies are capped
at 16 KiB.

Every answer that isn't 2xx, here and anywhere under `/api/` (an unknown route
too), is JSON `{"error": "<a plain sentence for the player>"}`, which the
window shows as it is. The one exception is `POST /api/pair`'s `403
{"error": "code"}` (section 1), which decks read as a word.

- `GET /api/bridge/status` → the whole picture. `GET /api/bridge/events` is a
  server-sent event stream: one `data:` line with the whole status at once and
  again after every change (at most every 200 ms), never a partial one.

```
{ "core": "3.0.0", "pc": {"id", "name"}, "port": 8765,
  "urls": ["http://192.168.1.20:8765"],          // best LAN address first (only the --listen address when one is given)
  "pair": {"url": "http://192.168.1.20:8765/?pair=CODE", "qr": "<svg…>"},
  "game": {"installs": [{"channel", "version", "running"}], "channel": "LIVE", "version": "4.10.3", "running": false},
  "telemetry": {"state": "off|disabled|denied|connecting|live|stale", "supported": true | false | null,
                "enabledInFile": false, "actionsInFile": false, "hasPassphrase": false,
                "savedPassphrase": false, "needPassphrase": false, "triggerable": 193,
                "detail": "", "service": "", "port": 2942},
  "keys": {"ok": true, "binds": 241, "custom": 12, "cleared": 0, "focus": false, "adminMismatch": false,
           "dryRun": false, "needProfile": 25, "profileInstalled": false},
  "devices": [{"id", "name", "kind", "local", "online", "lastSeen"}],
  "pending": [{"id", "name", "kind", "pin", "addr"}],
  "network": {"public": false, "firewall": "ok|blocked|unknown", "name": "Home Wi-Fi"},
  "lights": {"outputs": [{"id", "kind", "name", "ok", "error", "enabled"}], "mode": "calm"},
  "settings": {"language", "discoverable", "autostart", "updateCheck", "gameDir", "pcName",
               "cargo": {"on", "log", "wallet", "community"},
               "assistant": {"on", "run", "location", "wallet", "player", "propose", "file"}},
  "update": {"available": false, "version": "3.0.1", "url": "https://github.com/…", "notes": "…"},
  "log": [{"at", "level", "text"}] }               // the last 200 lines
```

Notes on the fields:

- `game.running` is also true in the core's demo (its simulated game).
- `telemetry.supported`: whether the game has Game Telemetry: `true` when the
  active install's version is 5.0 or newer, or the game answered the stream or
  listed actions; `false` for an older version; `null` when it can't be told
  (no install, no version).
- `telemetry.triggerable` is the size of the game's current action list (0
  until the character is in the world). `telemetry.detail` is one word for
  what else is worth a sentence, most important first, or `""`:
  `unsupported` (what answers on the port sent a frame over 64 KiB, far
  bigger than the game's; the core dropped the connection and tries again a
  minute later, and `state` reads `disabled`), `no-service` (this session's
  `Game.log` says `<GRPC Server> No services configured`: this build of the
  game has no telemetry service), `external` (the service accepts connections
  from the whole network: `grpc.client.server.external` in `user.cfg`, or the
  log says it listens on every interface), `actions-off` (the game's actions
  look turned off in the game, `link.actionsOff`), `actions-paused` (the game
  left a press unanswered and presses go by keys for a while, section 5),
  `no-actions-yet` (live, but the game lists no actions yet). The window
  translates them. `telemetry.service` is what this session's `Game.log` says
  about the service: `""` (nothing yet), `running`, `none` or `stopped`.
  `telemetry.port` is the port on 127.0.0.1 the core connects to: the one in
  this session's `Game.log` (`<GameTelemetry> Local services server is
  running on 127.0.0.1:N`), else `grpc.client.server.port` in `user.cfg`, else
  2942. The log is followed only while the game runs, reading only what was
  added; it is never written.
- `keys.binds` counts catalog actions SpoolUp can press by keys, `custom` those
  bound by the player, `cleared` those the player unbound; `keys.adminMismatch`
  is true when the game runs as administrator and SpoolUp does not (Windows
  then drops the keys); `keys.dryRun` is true for `--dry-run` and `--demo`
  (no key is pressed; the window says so).
- `keys.needProfile` counts the catalog actions with a `profileKey` that no
  route reaches now: no key in the player's binds or the game's defaults, and
  not reached through the game (listed while telemetry is live, or, while it
  isn't, a `trigger` action with telemetry and its actions turned on for a game
  that has them). `keys.profileInstalled` is true when the SpoolUp Keyboard
  profile is in the active install's `Controls\Mappings` folder. The game
  doesn't say whether a profile was loaded, so a `profileKey` counts only once
  the player's `actionmaps.xml` has it, and `needProfile` stays above 0 until
  the player loads the profile in game.
- `devices[].lastSeen` is unix ms; `devices[].local` marks "This PC" (the
  Stream Deck and plugins through `local.json`); `pending[].addr` is the asking
  device's IP address.
- `network.firewall` is `ok` when on every connected network the firewall is
  off for that profile or an enabled inbound allow rule for SpoolUp covers it
  and no block rule does; `network.name` is the connected network's name as
  Windows shows it (a Public one first), `""` when unknown.
- `lights.outputs[].error` is a plain sentence when `ok` is false; `mode` is
  what the lights show now (`off` when they are left alone).
- `update` is filled by the update check (below) while `settings.updateCheck`
  is on; `notes` is the release's notes (Markdown, cut to about 2000
  characters). SpoolUp never downloads or installs anything: the window links
  to the release page and the player decides.

Routes, each answering `{"ok": true}` unless noted (`404` with a sentence for an
unknown id):

- `GET /api/bridge/qr.svg` → the pair QR code alone. The QR code (here and in
  `pair.qr`) has no quiet zone: the page draws it on a light tile of its own.
- `GET /api/bridge/diagnostics` → `text/plain`: the report `SpoolUp.exe
  --diagnose` prints (core version, installs by channel and version, telemetry
  state and the last error from the game, whether a passphrase was found, the
  action list's size, bind counts, focus and elevation, network and firewall,
  the last 50 log lines), with home folders shortened to `~` and no IP
  addresses, account, PC or network names, tokens, codes or passphrase.
- `POST /api/bridge/pair/new` → mints a fresh code, answers `{"url", "qr"}`;
  `…/pair/approve {"id"}`, `…/pair/deny {"id"}`
- `POST /api/bridge/devices/revoke {"id"}` (its open connections close with `4401`),
  `…/devices/rename {"id", "name"}` (1 to 40 characters)
- `POST /api/bridge/telemetry/enable {"channel"}` adds the documented telemetry lines to that
  channel's `user.cfg`, with a random passphrase when the game's files hold none (only on
  this click; a backup is kept) → `{"ok", "changed", "backup",
  "warning"}`; `warning` is a sentence (also in the log) when the file already sets
  `grpc.client.server.external = 1`. `…/telemetry/disable {"channel"}` removes every SpoolUp
  block in the file. An empty channel means the active install (the running one, else the
  first). Both refuse (`500` with a sentence) a `user.cfg` that is a link or has a second name
  (players link one between channels; rewriting it would cut the tie, so the sentence lists the
  lines to add by hand) and one saved as UTF-16, with or without its byte-order mark.
- `POST /api/bridge/telemetry/passphrase {"passphrase"}` keeps a telemetry passphrase the
  player pasted, for a game whose profile (`attributes.xml`) and `user.cfg` hold none SpoolUp
  can read: it is stored in the data folder as `telemetry-passphrase.bin`, encrypted for the
  signed-in Windows account (DPAPI), never logged or shown, and used only when the game's own
  files give no passphrase. `""` forgets it. A passphrase the game wouldn't take (not printable
  ASCII, over 128 characters) is `400`. `telemetry.needPassphrase` is true while the game runs
  with telemetry on and no passphrase is known; `POST /api/bridge/telemetry` then writes one
  SpoolUp makes up to `user.cfg`. `telemetry.restart` is true while the running game hasn't
  read a change to `user.cfg` yet.
- `POST /api/bridge/profile/install {"channel"}` writes the "SpoolUp Keyboard" control profile
  to `<install>\USER\Client\0\Controls\Mappings\SpoolUp-Keyboard.xml`, the folder the game
  imports profiles from, and nowhere else → `{"ok", "path", "added", "kept", "moved":
  [{"action", "from", "to"}]}`. The profile is the player's current binds (every one: keyboard,
  mouse, joystick, gamepad, device options and the binds they cleared) plus a keyboard bind,
  the action's `profileKey`, for each catalog action the game has no default key for and the
  player hasn't bound. Where the player's binds or the game's defaults they kept already use
  that key in the same context, the bind gets a free combination instead (`moved`). Running it
  again adds nothing new. The player then loads it in the game: Options → Keybindings →
  Advanced Controls Customization → Control Profiles. `…/profile/remove {"channel"}` deletes
  the file (binds already loaded in the game stay).
- `POST /api/bridge/game/locate` opens Windows' folder picker on the PC → `{"ok", "gameDir"}`
  when the folder holds Star Citizen (a channel folder, the StarCitizen folder or the folder
  above it; the StarCitizen folder is remembered), `400` when it doesn't, `{"ok", "gameDir":
  "", "canceled": true}` when the player closes the picker, `409` while one is open.
- `POST /api/bridge/deck/open` opens the deck on this PC in the default browser, already
  paired: `http://127.0.0.1:<port>/?pair=<a fresh one-time code>`.
- `POST /api/bridge/settings {"language", "discoverable", "autostart", "updateCheck", "gameDir",
  "pcName"}` (any subset) changes settings. `language` is `""` (follow Windows), `en`, `es`,
  `fr` or `de`; `pcName` 1 to 40 characters; a `gameDir` that doesn't hold Star Citizen is
  refused (`""` goes back to finding it). `autostart` writes or removes SpoolUp in the
  player's Run key (`"…\SpoolUp.exe" --background`); the tray's "Start with Windows" does
  the same and the setting follows, and at start the Run key wins. `cargo {"on", "log",
  "wallet", "community"}` and `assistant {"on", "run", "location", "wallet", "player",
  "propose"}` (any subset of each) are SpoolUp Cargo's and the assistant's switches (section
  9); turning `assistant.on` on makes a new token in `assistant.json`, off removes it.
- `POST /api/bridge/network/fix` asks Windows (with an elevation prompt) to allow SpoolUp on
  this network: it removes inbound rules for SpoolUp's executable (a block rule wins over an
  allow) and adds an allow rule for the local subnet on every kind of network
- `POST /api/bridge/lights/discover` → `{"found": [{"kind", "name", "host", "port"}]}`;
  `…/lights/save {"id", "kind", "name", "host", "port", "url", "token", "entities",
  "enabled", "brightness"}` (no `id` adds one) → `{"ok", "id"}`; `…/lights/remove {"id"}`;
  `…/lights/test {"id", "scene"}` with a scene of `identify`, `calm`, `caution`, `warning`,
  `critical`. Kinds: `wled`, `hue`, `govee`, `chroma`, `openrgb`, `homeassistant`. A
  `token` is never shown back. A light that can't be reached answers `502` with a sentence.
- `POST /api/bridge/release` lets go of every held key and hold
- `POST /api/bridge/show` shows SpoolUp's window (a second start of SpoolUp.exe asks the
  running one this through the tray's window message, or this route while the first is still
  starting) → `{"ok", "core"}`
- `POST /api/bridge/quit` lets go of every key, then stops SpoolUp.
- `GET /api/bridge/cargo/export?scope=all|run|route|fleet|prefs&run=<id>&player=1&wallet=1&notes=1`
  → a `.spoolup` bundle (`application/zip`, section 9.5). The private switches are off unless
  given.
- `POST /api/bridge/cargo/import[?dry=1][&choices=<JSON>]` with the bundle as
  `application/zip` (up to 64 MiB; the one Bridge route that isn't JSON) → the import report;
  `dry=1` changes nothing. `409` for a bundle from a newer SpoolUp.
- `POST /api/bridge/cargo/undo {"src"}` takes an import (`"import:<sha>"` from its report) back
  → `{"events"}`.
- `POST /api/bridge/hangar/open` opens the RSI hangar window (or brings it forward) → `{"ok"}`;
  `503` without the WebView2 runtime or SpoolUp Cargo. `POST /api/bridge/hangar/undo` takes the
  last hangar read back out of the fleet; `409` when there is nothing to undo. The status's
  `fleet` is `{on, ships, hangarOpen, last: {at, err ("noships", "read"), read, added, removed,
  unmatched, unsure, src}}`.

Routes with a device's token (as the WebSocket):

- `POST /api/cargo/fleet[?format=auto|xplorer-json|xplorer-csv|fleetyards|rsi|paste]`, the file as
  the body (up to 1 MiB) → `{"import": {"format", "rows", "skipped", "dropped"}, "added"}`; `rsi`
  (the hangar window's read, `{"ships": [{"name", "maker", "custom"}]}`) replaces the last `rsi`
  read's ships and answers `{"src", "read", "added", "removed", "kept", "elsewhere", "unmatched",
  "import"}`.
  Pledge fields are read past and never stored; a ship already in the fleet isn't added twice.

### Lighting outputs

The core tells the lighting outputs about the game whenever it changes, as
`{"severity", "context", "hit", "shields"}`: `severity` is the highest active
alert (`""`, `info`, `caution`, `warning`, `critical`); `context` is one of

| context | when |
|---|---|
| `offline` | the game isn't running |
| `idle` | the front end or loading, or in game with nothing known about the character |
| `dead` | the character is dead or downed |
| `combat` | a `hit` or `missile` alert, a lit hit or missile annunciator, or any `warning` or `critical` alert |
| `quantum` | quantum travel (`ship.q.state` is `travel`) |
| `armistice` | in an armistice zone |
| `flight` | in a vehicle seat |
| `onfoot` | otherwise in game |

(earlier rows win); `hit` is true while a `hit` alert is on; `shields` is the
shield level 0..1, or -1 when unknown. In the core this is the `app.Lights`
interface (`internal/app/lights.go`), implemented by `internal/lights`. Lights
only show; they never press anything.

### The update check

Once at start and then once a day while `settings.updateCheck` is on, the core
asks `https://api.github.com/repos/xattribution/SpoolUp/releases/latest` with
the User-Agent `SpoolUp` and nothing else: no version, identifier or usage
data. It waits at most 5 seconds; a failure is silent and tried again the next
day. Drafts and pre-releases are ignored. This version never downloads or
installs an update.

A catalog action's `state` may also be `{"assumed": "<group>", "set": true|false}` for
explicit on/off actions of an assumed toggle.

## 9. SpoolUp Cargo

SpoolUp Cargo tracks hauling contracts, the cargo lines in them, the run's
stops, payouts, learned travel times, the fleet and the player's
preferences, and plans the run. It reads the state tree, `Game.log` and the
player's own inputs; it presses nothing. Contributors: `docs/CARGO.md`.

### 9.1 Evidence

Every field SpoolUp Cargo shows carries a tag for where its value came from:

| tag | source |
|---|---|
| `seen` | the game's telemetry |
| `logged` | a `Game.log` line (or community data, source `uex`) |
| `told` | the player: a correction, an offer they described, a file they imported, an answer |
| `est` | SpoolUp's own inference (where a contract was accepted, a leg not flown yet) |
| `unknown` | nothing yet |

A stronger tag replaces a weaker one (told > seen > logged > est); equal tags,
the newer value. A `seen` value that disagrees with a `told` one doesn't
replace it: it raises a question (`ask`, kind `conflict`). A line's state and
its delivered SCU only move forward on the game's word, whatever the tags.

### 9.2 The `cargo` root and messages

The root comes only to clients that name it in `want`. It is `null` when
SpoolUp Cargo is off (`settings.cargo.on`), `{"on": true}` with nothing
tracked. Each leaf is one JSON value that travels whole at its path:

```
cargo
  on         true
  run        {id, state "open"|"recovery"|"ended", ship, cap, started, contracts, earned}
  now        {phase "idle"|"board"|"load"|"route"|"drop"|"qtexit", place, placeCode,
              next, nextCode, eta(s), slack {tag: s}, hold, cap, ship, qt}
  lines      [{id, tag, color, title, cargo, scu, boxes, from, to (stop codes), due, pay,
               moved, state "waiting"|"aboard"|"delivered"|"lost"|"withdrawn"|"failed", risk,
               t {field: tag}}]
  plan       {rev, solver "exact"|"heuristic"|"pinned", ok, total(s), pay, perHour, peak, cap,
              capEst, late [tags], digs [tags], held ["HELD B · NEVER GHX"], breaks ["AVOID LOR"],
              stops [{code, arrive(unix ms), drops [tags], loads [tags, deepest first], hold, est, reason}]}
  offer      the last offer check (below) | absent
  fleet      {ships, live, selected, name, cap}
  prefs      {prefer, avoid, never}
  ask        {id, kind "loaded"|"aboard"|"interdicted"|"conflict", text, i18n, tag,
              options [{id, label}]} | absent: the newest open question
  proposals  [{id, from "assistant"|"offer", kind "plan"|"pref"|"fix"|"offer", summary}] | absent
```

`now` changes at most once a second (the countdowns). The whole lists come as
messages, after `snap` and when they change:

- `cargo.run` `{run, asks}`: contracts and lines with every field's evidence
  (`ev {field: {t, src, at}}`) and the values it replaced (`trail`), stops
  made, payouts (`amount`, `expected`, `short`), the journal (labels:
  `ACCEPT A`, `ARRIVE BJP`, `LEG RMS>BJP 31s`, `PAID A 41500`, `SHORT B
  25000/30000`, `DEATH`…), all open questions.
- `cargo.plan` `{plan}`: the stops with arrive/depart times, drops and loads as
  tags and line ids (loads in stow order: first is deepest), hold and fill,
  `est` where the leg isn't learned yet, transit places (`via`) when a NEVER
  leg is flown around, late and dug lines, one reason per stop, held lines
  and breaks, and slack per line.
- `cargo.fleet` `{fleet, prefs}`: ships `{id, class, name, maker, nick, cap,
  capTag, src "file"|"paste"|"tick"|"live", selected, live, pref}` and every
  preference row `{kind, key, level, src}`.

### 9.3 Commands

`{"t": "cargo", "op": …, "n": 7, …}`, answered `{"t": "cack", "n": 7, "ok",
"err", "data"}`. `line` is a tag letter, a contract id or a line id.

| op | fields | does |
|---|---|---|
| `tell` | `line`, `field` (`cargo`, `scu`, `boxes`, `from`, `to`, `moved`, `state`; `title`, `giver`, `pay`, `due`, `type`), `value` | sets the field, `told` |
| `offer` | `offer {giver, title, type, cargo, scu, from, to, pay, due_min \| due}` | checks it (TAKE / PASS, below); kept as a proposal |
| `tick` / `untick` | `stop` (place name, id or stop code) | the stop's drops delivered and loads aboard (`told`), or back |
| `pref` | `kind` (`place`, `leg` "a\|b", `giver`, `type`, `ship`, `commodity`, `juris`), `key`, `level` (`prefer`, `avoid`, `never`, `""` clears) | sets a preference |
| `run` | `do` `start` \| `end` | |
| `line` | `do` `add` (with `offer`) \| `remove` \| `restore`, `line` | a contract by hand (`told`); set aside; back |
| `answer` | `ask`, `option` | answers a question |
| `keep` / `drop` | `proposal` | keeps (applies) or drops a proposal |
| `fleet` | `do` `select` \| `remove` \| `add` \| `cap` \| `import`; `ship`, `name`, `nickname`, `cap`, `format`, `text` | the fleet |
| `note` | `text`, `about` | a note |

Offer check: the run is planned with and without the offer. TAKE when it
fits the hold, makes no line late that wasn't, and keeps the hour's rate at
98 % or better; else PASS with the reasons (`LATE B`, `RATE 91%`, `HELD NEVER
GHX`). The result: `{verdict, dt_s, d_per_hour, per_hour, per_hour_with, peak,
cap, late, new_late, digs, held, why, offer}`.

Preferences in the plan: NEVER leaves a contract out (HELD with the reason),
flies a NEVER leg around, hides a NEVER ship; AVOID costs 300 s per stop,
flight or contract and shows as a BREAK when the plan still uses it; PREFER is
−60 s, a tie-breaker.

### 9.4 Payouts

A completion (`Contract Complete` in `Game.log`, or the tracked contract's
objectives all done) opens an 8 s window. The `Awarded N aUEC` line in it is
the promised pay (`logged`, unless the player told one); a balance rise in it
(`me.uec`, only with `settings.cargo.wallet` on) is the payout (`seen`). Paid
more than 2 % under the promise: SHORT. A balance rise with no completion is
listed as unassigned (`+N ASSIGN`).

### 9.5 The store and bundles

SpoolUp Cargo keeps its data in the shared store, `data\` in the SpoolUp folder:
`events.jsonl` (one JSON event per line, append-only) and `snapshot-<seq>.json`
(every 500 events and at quit; the newest three kept). The demo keeps its own
in memory and never writes there.

A bundle (`.spoolup`) is a zip: `manifest.json` `{"format": "spoolup-bundle",
"v": 1, "made", "core", "scope", "include", "private": {"player", "wallet",
"notes"}, "count"}`, `entities.jsonl` (one entity per line: `{"k", "id", "f":
{field: {"v", "t", "src", "at"}}, "c"}`), and `checksums.txt` (sha256 per file).
The player's name, wallet figures (payout amounts, balances) and notes are left
out unless the export asks for them. An import merges field by field (the
stronger tag wins; ties keep the receiving side unless `choices` says
`{"kind|id": "theirs"}`), unites leg samples, matches ships by class and
nickname, lists changed preferences (`{"pref|<id>": "accept"}` takes one),
refuses a newer format, and writes every change as one group (`src
"import:<sha>"`) that `cargo/undo` takes back.

### 9.6 The assistant (MCP)

A local Model Context Protocol server lets an assistant the player chooses
read SpoolUp Cargo. It is off until `settings.assistant.on`; the switches say
what it may see: `run` (run, lines, plan, legs, fleet, preferences),
`location` (where the player is, quantum), `wallet` (balance, pay, payouts,
rates), `player` (the handle), `propose` (proposals and notes). A switch
that is off leaves its fields out of every answer (absent, not masked) and its
tools out of the list. Defaults: run, location and propose on; wallet and
player off.

- Streamable HTTP: `POST /mcp` on the core's port, this PC only (loopback
  peer and `Host`), with `Authorization: Bearer <token>` from
  `assistant.json` in the SpoolUp folder (`{"port", "token", "url"}`, written
  when the assistant is turned on; a new token each time). One JSON-RPC message
  per POST, answered as JSON (no event stream); `Mcp-Session-Id` from
  `initialize`; `DELETE` ends a session. An `Origin` that isn't this PC is
  `403`. The token opens nothing else: not the WebSocket, not a data route.
- stdio: `SpoolUp.exe --mcp` reads `assistant.json` and passes each line of
  its input to `/mcp`, each answer to its output. Client config:
  `{"command": "SpoolUp.exe", "args": ["--mcp"]}`.

Methods: `initialize` (protocol `2025-06-18`; `2025-03-26` and `2024-11-05`
accepted), `ping`, `tools/list`, `tools/call`, `resources/list`,
`resources/read`, `prompts/list`, `prompts/get`.

Tools (fixed in `internal/mcp/tools.go` and checked by a test; none acts in
the game, and none can reach the press path):

| tool | switch | |
|---|---|---|
| `cargo.get_now` | run | phase, next stop, ETA, slack, hold |
| `cargo.get_run` | run | contracts and lines with evidence and trail, stops, payouts, journal |
| `cargo.get_plan` | run | the plan and the constraints that bind (`DUE A slack 4m`, `CAP 46/46`, `DIG B`, `HELD …`, `AVOID …`, `EST LEG …`) |
| `cargo.check_offer` | run | `{offer}` → TAKE / PASS with the numbers |
| `cargo.list_contracts` | run | `{state?}` |
| `cargo.get_fleet` | run | ships, SCU and its tag, live and selected |
| `cargo.get_preferences` | run | preference rows |
| `cargo.get_legs` | run | `{from, to, ship?}` → estimate, P75, median, prior, samples, tag |
| `cargo.recover` | run | `{assume {lost?, ship_lost?, from?}}` → up to three ways on |
| `cargo.list_places` | run | known places and stop codes |
| `cargo.propose_plan` | propose | `{order [tags in drop order], summary?}` → scored proposal |
| `cargo.propose_preference` | propose | `{kind, key, level}` → proposal |
| `cargo.propose_fix` | propose | `{line, field, value}` → proposal |
| `cargo.add_note` | propose | `{text, about?}` → note (the assistant's) |
| `spoolup.get_state` | each field by its switch | the state tree without `link` and `assumed` |

A proposal changes nothing until the player keeps it on a device (`keep`).
Resources: `cargo://run/current`, `cargo://plan`, `cargo://places`,
`cargo://fleet`, `cargo://glossary`. Prompts: `preflight`, `debrief`,
`plan-session` (`hours`, `ship`).