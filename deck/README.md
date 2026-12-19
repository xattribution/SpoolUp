# The SpoolUp 3 deck

The deck is the touch surface that runs in a tablet or phone browser (Safari on iPad and
iPhone, Chrome on Android). It talks to the SpoolUp core on the gaming PC over the protocol
in [docs/PROTOCOL.md](../docs/PROTOCOL.md), shows the game's live state, and presses actions,
one press per deliberate touch. Everything here is plain ES modules, CSS and SVG: no
framework, no build step, no dependencies, no network requests beyond the PC it came from.

```
node deck/dev-server.mjs            # http://localhost:8795/?demo   (deck/ at /, data/ at /data/)
node deck/dev-server.mjs 8796 --pairing   # answers /api/pair as an unpaired core: the pairing screens
```

`?demo` (or any page with no core behind it: the website, a file) runs a simulated game.
`?demo=<scene>` starts at a scene (`hangar takeoff combat missile quantum travel arrival
landing onfoot mining salvage gunner keys offline`); `&pause` freezes the story there.

## Layout

| path | role |
|---|---|
| `index.html` | the page; loads `css/base.css` and `js/main.js` |
| `js/main.js` | start-up: settings, language, demo or core, pairing, data, theme |
| `js/deck.js` | builds the theme API, mounts the shell, renders a station's widgets |
| `js/core/conn.js` | WebSocket client: pairing (QR code, approve-on-PC), token per PC, heartbeats, reconnects, latency |
| `js/core/store.js` | the state tree with path subscriptions, `snap` and dotted `p` patches, frame-batched |
| `js/core/actions.js` | the catalog, `press` (one `act`), holds with guaranteed release, acks |
| `js/core/input.js` | touch gestures: tap on pointer down, hold, hold-to-arm, slide, flick, swipe paging |
| `js/core/rules.js` | the alert rule evaluator shared (by contract) with the Go core; semantics at its top |
| `js/core/alerts.js` | the active alert list: severity order, momentary vs latched, dismiss |
| `js/core/stations.js` | stations and following the game |
| `js/core/demo.js` | the simulated game (a fake core speaking the protocol), loaded only in demo |
| `js/core/sound.js`, `haptics.js`, `wake.js` | Web Audio UI sounds, vibration / app haptics, keep-screen-on |
| `js/core/settings.js`, `i18n.js`, `format.js`, `icons.js`, `theme.js`, `util.js` | settings, translations, HUD number formats, icons, theme loader, helpers |
| `js/widgets/*.js` | widget **models**: the theme-independent logic of each widget kind |
| `js/base-views/index.js` | a plain view for every kind, used for any kind a theme leaves out |
| `js/screens/*.js` | pairing, splash, connection lost, settings sheet |
| `css/base.css` | fonts, tokens' defaults, the screens and the base views |
| `i18n/extras.json` | the deck's own strings in en, es, fr, de |
| `themes/themes.json` | installed themes (with preview colors for Settings) |
| `themes/meridian/` | the reference theme |
| `fixtures/actions.json` | a stand-in catalog, used only if `data/actions.json` can't be loaded |
| `fonts/` | Saira and Saira Semi Condensed, latin subsets, OFL ([LICENSES.md](fonts/LICENSES.md)) |

Data comes from `data/` (served at `/data/`): `actions.json` (the catalog), `stations.json`,
`alerts.json` (rules, used by the demo here and by the core), `icons.json`, `i18n.json`.

## Ground rules a theme must keep

- **One press per deliberate touch.** Call `api.press` (or `model.press`) once per touch,
  from a control bound with `api.bind`. Never press from a timer, an animation, a state
  change or an alert, never repeat or chain presses. A hold (`mode: "hold"`) sends `down` at
  the touch and `up` at the release; the core and `actions.js` release it if anything goes
  wrong.
- **Swipes never press.** `api.bind` marks the element `[data-control]`; paging swipes only
  start outside controls. Don't attach your own pointer handlers that press.
- **Unknown is not off.** `null`/absent state means not known. Draw it differently (Meridian
  hatches it). Assumed states (`act[k].assumed`) are guesses: draw them differently too
  (Meridian dashes them).
- Animate `transform` and `opacity`; respect `prefers-reduced-motion` (`api.smooth` already
  does). No blur or filters on many elements.

## Writing a theme

A theme is a folder `themes/<id>/` with `theme.js` and `theme.css`, added to
`themes/themes.json`:

```json
{ "id": "nova", "name": "Nova", "by": "You",
  "preview": { "bg": "#000", "panel": "#111", "accent": "#f0f", "text": "#fff", "ok": "#0f0", "line": "rgba(255,255,255,.2)" } }
```

`theme.css` is loaded with the module; `html[data-theme="<id>"]` is set while it is active.

### `theme.js` exports

| export | required | what |
|---|---|---|
| `meta` | yes | `{id, name, version, by, description}` |
| `tokens` | no | `{name: value}` → CSS custom properties `--name` on `:root`. Base names: `bg bg2 panel panel-solid line line-2 text text-2 dim accent ok caution danger info font font-num radius`. The base views, screens and settings sheet are drawn with these, so tokens alone restyle them. |
| `mountShell(root, api)` | yes | builds the frame and returns a **shell** (below) |
| `views` | no | `{kind: (model, api) => HTMLElement}`; any kind left out uses the base view |
| `presentAlerts(api, shell)` | no | shows alerts; returns `{destroy()}` |
| `ambient(api, root)` | no | ambient effects; returns `{destroy()}` |
| `sounds` | no | sound palette: `{name: [tone…]}`, tone = `{wave, f: hz | [from, to], len, level, at, attack, lp}` (seconds, 0..1). Names the core plays: `tap ok refused arm armed nav info caution warning critical online offline`; add your own and call `api.sound(name)`. |
| `haptics` | no | vibration patterns `{kind: [ms…]}` for the same names |

### The shell

`mountShell(root, api)` appends its DOM to `root` and returns:

```js
{
  showStation(station, items),  // required. items: [{spec, model, el}] in station order.
                                 // Place each el. Called on every station change and when the
                                 // size class changes (phone ↔ tablet, portrait ↔ landscape).
  showEmpty(kind, el),           // optional. kind: "waiting" (no game) | "noship" (on foot on a
                                 // ship station) | "dead" | null; el is a ready-made base view
                                 // you may show or replace.
  destroy(),                     // optional
}
```

`station` is the entry from `stations.json` (`id, name, shortName, icon, widgets, context,
prio`). Each `spec` has `kind`, `size` (`s m l xl`: how much room it wants), `prio` (1 most
important), `group` (keep together), `wide`, `compact`, plus kind-specific fields (`actions`,
`items`, `title`). Where navigation lives (rail, tabs, a dial), how a station pages and how
columns form are the shell's choice. Use `api.stations.list/current/suggested/following`,
`api.stations.select(id)` and `api.stations.step(±1)`; `api.on("station" | "following" |
"size", fn)` tells you when to redraw; `api.swipe(el, fn(±1))` gives safe swipe paging.

### The API (`api`) passed to everything

```
state      api.store.get(path)                read the state tree (PROTOCOL §4; plus deck.link,
           api.store.on(path, fn)             deck.latency, deck.pc). "ship.*" watches a subtree.
           api.link()                         {game, telemetry, actions, keys, focus, conn, latency, pc, demo}
pressing   api.bind(el, opts)                 make a control (see input modes below)
           api.press(id, ph?)                 one act; resolves with {ok, via, err}
           api.hold(id) → release()
           api.onAck(id, fn) / api.onAck(fn)  acks: {id, ok, via: "game"|"keys", err}
           api.action(id)                     catalog entry; api.actionState(id) → {on, trans, assumed, known, stateless}
           api.label(id)                      localized label
alerts     api.alerts.list() / top() / ack(id) / pref(sev) / on("change"|"raise", fn)
stations   api.stations (above), api.on("station"|"following"|"size", fn), api.size {cls, orient, w, h}
feedback   api.sound(name), api.haptic(kind)
text       api.t(key, args), api.tr(entry, field), api.lang(), api.fmt.* (below)
drawing    api.h(tag, attrs, ...kids), api.s(svgTag, …), api.icon(name, cls)
           api.setText / setAttr / setData / setStyle / toggle  (write only on change)
           api.smooth(initial, apply, {tau, wrap}) → {set(v)}   eased values at 60 fps
           api.arcPath(cx, cy, r, a0, a1), api.polar(...), api.clamp, api.isNum, api.reducedMotion()
           api.lamp(v) → {level: "ok"|"off"|"minor"|"major"|null, flash}
reuse      api.baseView(model), api.actionButton(model, key, opts), api.emptyState(kind), api.view(model)
other      api.settings.get/set/on, api.openSettings(), api.demo (scene control or null), api.themes
```

Subscriptions made through `api` while a view is built are dropped when the station changes,
so views don't need cleanup. Formats (`api.fmt`) return `{v, u, unknown?}`: `distance` (m,
km, Mm, Gm like the HUD), `altitude`, `speed` (m/s, km/s), `vspeed`, `heading`, `gforce`,
`percent`, `temp`, `bpm`, `credits` (aUEC), `count`, `ms`, `fps`, `duration` (m:ss, h:mm:ss),
and `text(x)` to join.

**Input modes** for `api.bind(el, opts)`:

| mode | fires | options |
|---|---|---|
| `tap` | `onFire` on pointer **down**, once per touch | |
| `hold` | `onDown` at the touch, `onUp` at release/cancel (always once) | |
| `arm` | `onFire` after `ms` held inside the element; early release or sliding off cancels | `ms`, `onProgress(0..1)`, `onArmStart`, `onCancel`, `onDone` |
| `slide` | `onFire` after dragging `dist` px along `axis` | `axis: "x"|"y"`, `dist`, `onProgress` |
| `flick` | `onFire` on a quick stroke of `dist` px along `axis` in direction `dir` (−1 up/left) | `axis`, `dist`, `dir`, `onProgress` |

Use `arm` (or `slide`) for anything with `tone: "danger"` (`model.actions[k].guard` says so).

### Widget models

`views[kind](model, api)` gets a model:

```
model.kind, model.spec, model.title (localized), model.size, model.prio
model.actions[key]  {id, label, short, icon, tone, mode, ms, keys, missing, guard}
model.value         derived values for the kind (below) plus:
  value.live          telemetry is live (false: readouts unknown, controls still work by keys)
  value.act[key]      live state of each action: {on: bool|null, trans, assumed, known, stateless}
model.on(fn)        fn(value, prev) now and on every change (≤ once per frame)
model.press(key, ph?) / model.hold(key) → release()
model.describe()    a generic description, what the base view draws
```

`null` in any value means unknown. Kinds, their values and their action keys:

| kind | value | actions |
|---|---|---|
| `gear` | `has gear vtol hasVtol landed ralt speed nearGround` (gear/vtol: `up down lowering raising null`) | `gear vtol atc dock` |
| `mastermode` | `has mm ("nav"/"scm"/null) ready` | `nav scm` |
| `instruments` | `has speed alt ralt vs hdg g gmax atm space landed` | `resetG` |
| `ifcs` | `has items[{key, label, v: -1/0/1/null, action}] lamp` (spec `items` picks) | one per item key, `lamp` |
| `status` | `has name hull shields hasShields shieldsOn h2 qt hasQt boost boosting boostCrit` | — |
| `annunciators` | `has lamps[{key, label, v, level, flash}]` (pwr wpn thr shld cool qdrv radr prox hit misl) | — |
| `quantum` | `has phase (none off idle spooling ready travel cool) state spool cal ready dest eta dist fuel mm mmReady inQnav speed next` | `engage mode nav map` |
| `power` | `has plants systems[{key: weapons/engines/shields, label, on}] others[{key, label, on}]` | `all ready weapons engines shields wUp wDown wMax wMin eUp… sUp… reset` |
| `shields` | `has level faces[4 or 2 or 1] count drop[bool…] hits hit on fault` | `front back left right reset power` |
| `doors` | `has hasDoors open locked lights lamp ports` | `doors locks ports lights lamp open close lock unlock` |
| `opmode` | `op seated seat modes[{key, label, on}]` | one per mode, `next` |
| `weapons` | `has preset presetName rows[{name, n, powered, ready, inPreset}] total ready powered gimbalsLocked staggered power armistice mm` | `power gimbals stagger pips missile` |
| `countermeasures` | `has decoy noise missile` | `decoy noise panic` |
| `targeting`, `actions`, `emotes`, `comms` | `items[actionId]` (spec `actions`) | keyed by action id |
| `mining`, `salvage`, `scanning` | `has active op primary[] items[]` | `mode` + the tool's actions |
| `vitals` | `has hp o2 food water temp bpm grav pres tox dead downed loco env{temp, rad, air}` | — |
| `location` | `has path[] here system juris armistice crime` | — |
| `contract` | `has title giver obj done total ends left (s)` | — |
| `wallet` | `uec` | — |
| `perf` | `fps ping loss sfps shard latency channel version` | — |
| `emergency` | `has` | `exit eject destruct` (all guarded) |

### Alerts

`api.alerts.on("change", list => …)` gives visible alerts, most severe first; each is
`{id, key, sev, label (localized text), text, args, at, ttl}`. `on("raise", a)` fires once
when one turns on: play `api.sound(a.sev)` / `api.haptic(a.sev)` if `api.alerts.pref(a.sev)`
allows. `api.alerts.ack(id)` dismisses one here. Warnings must never cover controls.

## Checking

`node --check` every file; the screenshots and interaction checks used while building
Meridian live in `.audit/deck/` (headless Edge over the DevTools protocol), not in `deck/`.
