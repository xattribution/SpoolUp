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

1. **QR code or link.** The Bridge window shows a QR code with
   `http://<pc>:8765/?pair=<one-time code>`. The deck trades the code:
   `POST /api/pair {"code": "...", "name": "iPad", "kind": "deck"}` →
   `{"token": "...", "pc": {"id": "...", "name": "..."}}`. A code works once
   and expires after 10 minutes; the Bridge mints a new one each time.
2. **Approve on the PC.** A client with no code asks:
   `POST /api/pair {"name": "Pixel 8", "kind": "deck"}` → `{"request": "<id>",
   "pin": "4821"}`. The Bridge window shows "Pixel 8 wants to connect · 4821"
   with Allow and Deny. The client polls `GET /api/pair?request=<id>` →
   `{"state": "waiting" | "denied" | "expired"}` or `{"state": "ok", "token":
   "...", "pc": {...}}`. At most 3 requests wait at once; each expires after 2
   minutes.
3. **Same PC.** A process on the PC itself (the Stream Deck plugin, a local
   plugin) reads `%APPDATA%\SpoolUp\local.json` (`{"port": 8765, "token":
   "..."}`), which only the player's Windows account can read.

Tokens are 128-bit random, stored hashed, listed in the Bridge window and
revocable there. Wrong tokens are rate-limited per address, including
localhost.

Discovery: the core answers DNS-SD for `_spoolup._tcp` with TXT `v=3`,
`id=<pc id>`, `name=<pc name>`. Clients remember a PC by `id`, not by address.

## 2. Client → core

| `t` | fields | meaning |
|---|---|---|
| `hello` | `kind` (`deck`, `streamdeck`, `plugin`), `name`, `v` (protocol), `want` (optional list of state roots, default all) | First message. The core answers `hello`, `catalog` (if asked with `"catalog": true`) and `snap`. |
| `act` | `id` (action id), `ph` (`tap`, `down`, `up`), `n` (client counter) | One press of one action. `tap` presses and releases once. `down`/`up` hold an action marked `hold` in the catalog. There are no sequences, repeats or timers: one message is one press, and it must come from a deliberate touch, key, dial step or spoken phrase. |
| `hb` | `n` | Heartbeat, every 1.5 s. The core echoes it. A client silent for 5 s has its held actions released. |
| `view` | `station` | Tells other devices which station this device shows (for follow mode). Display only. |
| `ack-alert` | `id` | The player dismissed an alert on this device. |

## 3. Core → client

| `t` | fields | meaning |
|---|---|---|
| `hello` | `v`, `core` (version), `pc` `{id, name}`, `device` `{id, name}` | Sent once. |
| `catalog` | `actions`, `stations`, `rev` | The action catalog and stations (section 5). Sent on request and again when it changes. |
| `snap` | `s` (the whole state, section 4), `alerts` (active alerts) | Sent after `hello` and after a reconnect. |
| `p` | `d` (object of changed paths → new value) | State patch. A path is dotted (`"ship.gear"`); a value of `null` removes that subtree. Analog values are sent at most 10 times a second; discrete changes at once. |
| `ack` | `n`, `ok`, `via` (`game`, `keys`), `err` | Answer to `act`. `err`: `offline` (no way to reach the game), `unbound` (no bind and not triggerable), `focus` (keys path and Star Citizen is not in front), `filtered` (the game refused: menu open, incapacitated…), `inactive` (the action's map is not active: wrong seat or mode), `rate`, `unknown`. |
| `alert` | `a` `{id, key, sev, on, text, args, at, ttl}` | An alert turned on or off (section 6). |
| `released` | `id`, `why` | The core let go of a hold (`focus`, `timeout`, `gone`). |
| `view` | `station`, `from` | Another device changed station. |
| `hb` | `n` | Echo. |

## 4. State

One JSON tree. Absent or `null` means "not known" or "does not apply": a
client must show that differently from off/zero. Ratios are 0..1.

```
link
  game        "offline" | "frontend" | "loading" | "ingame"
  telemetry   "off" (game not running) | "disabled" (game runs, telemetry not turned on)
              | "denied" (wrong passphrase) | "connecting" | "live" | "stale"
  actions     true when the game accepts TriggerGameAction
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
  contract {title, giver, obj, done, total, ends(unix ms)} | null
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
        each -1 not fitted, 0 off, 1 on;   plus  lamp(bool) light amplification
weapons                     (null without weapon controls)
  preset presetName gimbalsLocked staggered
  list [{name, powered, ready, inPreset}]    cm {decoy, noise}
assumed                     (object: toggle group → bool)
```

`assumed` holds toggles the game does not report. SpoolUp flips them when their
action is pressed, so they are a best guess: a client must draw an assumed
state differently from a known one.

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
  "keys": "n",                      // Star Citizen's default bind, if any
  "map": "spaceship_movement",      // action map, for reading the player's binds
  "state": {"path": "ship.gear", "on": ["down", "lowering"]} | {"assumed": "esp"},
  "pair": {"on": "v_deploy_landing_system", "off": "v_retract_landing_system"},
  "voice": ["gear", "gear up", "gear down"] }
```

How a press reaches the game (the one press path):

1. If the game lists the action as triggerable and telemetry actions are on,
   the core calls `TriggerGameAction` once. No keys, no focus needed.
2. Otherwise the core presses the player's own bind for the action once
   (their `actionmaps.xml`, else the game's default key) with `SendInput`, and
   only while Star Citizen is the foreground window.
3. Otherwise the press is refused (`unbound`).

`data/stations.json` describes the deck's stations (Pilot, Combat, Power,
Navigation, Mining, Salvage, Scanning, On foot, Social) as ordered lists of
widgets. A widget names a kind (`gear`, `power`, `shields`, `quantum`,
`actions`, …) and the actions or state it uses; each deck theme decides how
that widget looks and is operated.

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
`q-arrive`, `contract-time`, `dead`, `downed`, `ann-major`, `net-poor`).
`ttl` is how long a momentary alert shows, in ms; `0` means until `on: false`.
Clients choose how an alert looks, sounds and vibrates; lighting outputs follow
the highest active severity.

## 7. Rules for plugins

These follow the Star Citizen Developer Terms, and SpoolUp enforces them:

- One `act` is one press, started by the player. Nothing in the core presses
  on a timer or in response to telemetry.
- State stays on the player's PC and local network.
- Plugins are free, like SpoolUp.
