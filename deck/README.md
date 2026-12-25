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
landing onfoot mining salvage gunner noquantum eva actionsoff keys offline`; `noquantum` is a
ship without a quantum drive, `actionsoff` a game whose actions are turned off); `&pause`
freezes the story there.

Links can set things for one visit without saving them (demos, tests, screenshots):
`?theme=<id>`, `?lang=en|es|fr|de`, `?station=<id>` (also stops following the game for that
visit, so the station stays), `?calm`, `?large`, `?coach` (the first-run tour again). `?preview` is
a theme card's live mini deck: the demo, silent, motionless, saving nothing.

```n/?demo=combat&pause&theme=ironclad&station=fight&lang=de
```

## Layout

| path | role |
|---|---|
| `index.html` | the page; loads `css/base.css` and `js/main.js` |
| `js/main.js` | start-up: settings, language, demo or core, pairing, data, theme |
| `js/deck.js` | builds the theme API, mounts the shell, renders a station's widgets |
| `js/core/conn.js` | WebSocket client: pairing (QR code, approve-on-PC), token per PC, heartbeats, reconnects, latency |
| `js/core/store.js` | the state tree with path subscriptions, `snap` and dotted `p` patches, frame-batched |
| `js/core/actions.js` | the catalog, `press` (one `act`), holds with guaranteed release, `commit` (confirm-style gestures), acks |
| `js/core/actions.test.mjs`, `alerts.test.mjs` | node tests: the press paths with a fake connection and clock; alert silence vs dismiss |
| `js/core/check-models.mjs` | node check: catalog, stations, widget models and PROTOCOL §4 agree |
| `js/core/input.js` | touch gestures: tap on pointer down (or up, in scrollers), hold, hold-to-arm, slide, flick, radial, swipe paging |
| `js/core/rules.js` | the alert rule evaluator shared (by contract) with the Go core; semantics at its top |
| `js/core/alerts.js` | the active alert list: severity order, momentary vs latched, silence vs dismiss |
| `js/core/stations.js` | stations and following the game |
| `js/core/demo.js` | the simulated game (a fake core speaking the protocol), loaded only in demo |
| `js/core/sound.js`, `haptics.js`, `wake.js` | Web Audio UI sounds, vibration / app haptics, keep-screen-on |
| `js/core/settings.js`, `i18n.js`, `format.js`, `icons.js`, `theme.js`, `util.js` | settings, translations, HUD number formats, icons, theme loader, helpers |
| `js/widgets/*.js` | widget **models**: the theme-independent logic of each widget kind |
| `js/base-views/index.js` | a plain view for every kind, used for any kind a theme leaves out |
| `js/screens/*.js` | pairing, splash, connection lost, settings sheet, theme cards, the first-run tour |
| `css/base.css` | fonts, tokens' defaults, the screens and the base views (every class `su-`) |
| `i18n/extras.json` | the deck's own strings in en, es, fr, de |
| `themes/themes.json` | installed themes (preview colors and a one-line blurb for the theme cards) |
| `themes/meridian/` | the reference theme |
| `themes/ironclad/`, `themes/deadfront-steel/`, `themes/deadfront-brass/` | the other three themes; the two Deadfront themes share their console (`themes/deadfront-common/`, imported by each one's `theme.js` and `theme.css`) and differ in material, type, instrument art and sounds |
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
- **Stale is not live.** `model.value.live` is false while telemetry isn't live *or* the deck
  has lost the PC (`deck.link` not `open`); draw live readouts in your unknown style then.
- Animate `transform` and `opacity`; respect reduced motion (`api.reducedMotion()`: the
  system's setting or Settings → Reduce motion, `html.reduce-motion`; `api.smooth` already
  does). No blur or filters on many elements.
- **Flashing is at most 2 Hz**, and with Settings → Calm alerts (`html.calm-alerts`,
  `api.calm()`) nothing flashes, pulses or strobes: alerts and ambients use steady colors.
- **Color is never the only signal**: on/off, severity and unknown also differ in shape,
  label or pattern.
- **Larger text** (`html.large-text`, `--scale` = 1.125): size text in `rem` or multiply by
  `var(--scale)`. Touch targets stay at least 48 px.
- The core's own classes are all `su-…` (screens, settings sheet, base views); keep your
  theme's classes under its own prefix.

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
| `sounds` | no | sound palette: `{name: [tone…]}`, tone = `{wave, f: hz | [from, to], len, level, at, attack, lp}` (seconds, 0..1). Names the core plays: `tap ok refused arm armed nav info caution warning critical online offline`; add your own and call `api.sound(name)`. `tap` is played for every press; a theme whose controls make their own sounds sets `tap: null` (or binds those controls with `sound: false`), so nothing plays twice. |
| `haptics` | no | vibration patterns `{kind: [ms…]}` for the same names |
| `strings` | no | the theme's own words: `{en: {key: text}, es: {…}, fr: {…}, de: {…}}`, kept under the theme's namespace (`<id>.<key>`); read them with `api.tt(key, args)`, which falls back to the deck's key of the same name |

### The shell

`mountShell(root, api)` appends its DOM to `root` and returns:

```js
{
  showStation(station, items),  // required. items: [{spec, model, el}] in station order.
                                 // Place each el. Called on every station change and when the
                                 // size class changes (phone ↔ tablet, portrait ↔ landscape).
  showEmpty(kind, el),           // optional. kind: "waiting" (the game isn't being
                                 // played) | null; in game nothing covers a station. el is a ready-made base view
                                 // you may show or replace.
  destroy(),                     // optional
}
```

`station` is the entry from `stations.json` (`id, name, shortName, icon, widgets, context,
prio, was`). There are five: `fly fight work systems foot`; `was` lists the ids each replaced,
and `api.stations.resolve(id)` maps an old id to its station. Each `spec` has `kind`, `size` (`s m l xl`: how much room it wants), `prio` (1 most
important), `group` (keep together), `wide`, `compact`, plus kind-specific fields (`actions`,
`items`, `title`). Where navigation lives (rail, tabs, a dial), how a station pages and how
columns form are the shell's choice. Use `api.stations.list/current/suggested/following`,
`api.stations.select(id)` and `api.stations.step(±1)`; `api.on("station" | "following" |
"size", fn)` tells you when to redraw; `api.swipe(el, fn(±1))` gives safe swipe paging.

Every shell also draws, on every station:

- **the quick bar** from `api.chrome.quick` (a `quickbar` model, below): its keys, the
  operator mode (show `value.op`, the game's, never the one just asked for; tap it for the
  selector: `api.scoped(() => api.view(api.subModel("opmode", {modes})))` gives a view and its
  dispose for a popover) and master mode when the ship has a choice;
- **the status strip** from `api.chrome.strip` (a `strip` model): the ten lamps, each one a
  shortcut: `api.goto(lampKey)` shows the station that deals with it and highlights its
  sections (`shell.highlight(els)` if the shell has one, else the `.su-hl` class). It presses
  nothing. Then hull, shields and hydrogen, and where the player is, said once on the deck;
  leave out a reading the station shows in full (the shields on FIGHT).

A widget whose model is `absent` (the ship hasn't the thing: no quantum drive, no shields) is
not rendered; the deck redraws the station when that changes. A key whose
`value.act[key].why` is set is refused here and now: show that word ("Seat", "Scan mode") in
the key, and keep it pressable.

### The API (`api`) passed to everything

```
state      api.store.get(path)                read the state tree (PROTOCOL §4; plus deck.link,
           api.store.on(path, fn)             deck.latency, deck.pc). "ship.*" watches a subtree.
           api.link()                         {game, telemetry, actions, keys, focus, conn, latency, pc, demo}
pressing   api.bind(el, opts) → {cancel(), unbind()}   make a control (input modes below)
           api.press(id, ph?)                 one act; resolves with {ok, via, err}
           api.hold(id) → release()           `down` now, `up` once at release()
           api.commit(id)                     one press for a confirm-style gesture (below)
           api.onAck(id, fn) / api.onAck(fn)  acks: {id, ok, via: "game"|"keys", err}
           api.action(id)                     catalog entry; api.actionState(id) → {on, trans, assumed, known, stateless, na}
           api.label(id)                      localized label
alerts     api.alerts.list() / top() / loud() / silence(id) / ack(id) / pref(sev) / on("change"|"raise"|"silence", fn)
stations   api.stations (above), api.on("station"|"following"|"size", fn), api.size {cls, orient, w, h}
feedback   api.sound(name), api.haptic(kind)
text       api.t(key, args), api.tt(key, args) (the theme's strings), api.tr(entry, field), api.lang(), api.fmt.* (below)
drawing    api.h(tag, attrs, ...kids), api.s(svgTag, …), api.icon(name, cls)
           api.setText / setAttr / setData / setStyle / toggle  (write only on change)
           api.smooth(initial, apply, {tau, wrap}) → {set(v)}   eased values at 60 fps
           api.arcPath(cx, cy, r, a0, a1), api.polar(...), api.clamp, api.isNum
           api.reducedMotion(), api.calm()    reduce motion / calm alerts (settings or system)
           api.lamp(v) → {level: "ok"|"off"|"minor"|"major"|null, flash}
reuse      api.baseView(model), api.actionButton(model, key, opts), api.emptyState(kind), api.view(model)
chrome     api.chrome.quick / api.chrome.strip (models for the whole session), api.goto(lampKey)
           api.subModel(kind, spec), api.scoped(fn) → [result, dispose()], api.pickTab(model, tab)
other      api.settings.get/set/on, api.openSettings(), api.demo (scene control or null), api.themes
```

Settings a theme reads: `large` (`--scale`), `left` (`html.left-handed`), `dim` (`--night`),
`calm` (`html.calm-alerts`), `reduce` (`html.reduce-motion`), `follow`, `sounds`, `haptics`.

Subscriptions made through `api` while a view is built are dropped when the station changes,
so views don't need cleanup. Formats (`api.fmt`) return `{v, u, unknown?}`: `distance` (m,
km, Mm, Gm like the HUD), `altitude`, `speed` (m/s, km/s), `vspeed`, `heading`, `gforce`,
`percent`, `temp`, `bpm`, `credits` (aUEC), `count`, `ms`, `fps`, `duration` (m:ss, h:mm:ss),
and `text(x)` to join.

**Input modes** for `api.bind(el, opts)`:

| mode | fires | options |
|---|---|---|
| `tap` | `onFire(e, {tap})` on pointer **down**, once per touch | `scrollable: true`: fires on pointer **up** instead, only if the pointer stayed within ~10 px and the scroller under it didn't scroll (for controls inside a native scroller; elsewhere keep the default) |
| `hold` | `onDown` at the touch, `onUp(end)` at release/cancel (always once) | |
| `arm` | `onFire` after `ms` held inside the element; early release or sliding off cancels. With `release: true` it fires when the finger lifts after the fill, and a 64 px slide any way cancels; the deck shows a small cue over the control | `ms`, `release`, `onReady`, `onProgress(0..1)`, `onArmStart`, `onCancel(end)`, `onDone(end)` |
| `slide` | `onFire(e, {dir})` once after dragging `dist` px in `dir` | `dir: "right" \| "left" \| "up" \| "down" \| "both-x" \| "both-y"` (`both-*` locks to the way the finger first goes and reports it), `dist`, `onProgress(0..1, dir)`, `onCancel(end)`, `onDone(end)`. (`axis: "x"\|"y"` with a signed `dist` still works.) |
| `flick` | `onFire(e, {tap: false, dir})` on a quick stroke of `dist` px along `axis` in direction `dir` (−1 up/left, or a word) | `axis`, `dist`, `dir`, `onProgress`; `tap: true`: a short still touch also fires, as `onFire(null, {tap: true})` |
| `radial` | `onOpen({x, y})` at the touch, `onMove({x, y, angle, dist, dx, dy})` while moving, then exactly one of `onChoose(end)` (released) or `onCancel(end)` (pointercancel, blur, page hidden, `cancel()`, or released inside `minDist`) | `minDist`; `angle` is degrees from up, clockwise |

Every mode also calls `onEnd(end)` last; `end` is `{canceled, x, y, dx, dy, duration}` (plus
`dir` for slide, `angle`/`dist` for radial). Everything a gesture fires counts as the same
deliberate touch, and binding an element again replaces its old binding (a control can change
mode). `api.bind` also takes `sound: false | "name"` and `haptic: false | "name"`: the feedback
for presses made by that control (`false` when the theme plays its own).

Use `arm` with `release: true` (or `slide`) for anything with `tone: "danger"` (`model.actions[k].guard` says so).

**Confirm-style gestures and how long a press is.** A catalog action with `mode: "hold"` is
sent to the game as one trigger held for as long as `down`..`up` lasted (PROTOCOL §5); a bare
`tap` of it is a press with no duration, which for some actions (quantum engage: Star Citizen
wants the key held) does little. So:

- a control the player holds → `api.hold(id)` / `model.hold(key)`: `down` at the touch, `up` at
  release;
- a gesture that commits (slide to confirm, hold to fill) → `api.commit(id)` /
  `model.commit(key)`: for a `hold` action, `down` at the commit and `up` after the catalog's
  `ms` (800 ms without one), from a timer that only ends that one press; losing the page,
  focus or the connection sends the `up` at once; a second commit while it's down is ignored.
  For `timed` and `tap` actions it is one `tap` (the core gives `timed` its duration);
- anything else → `press`.

### Widget models

`views[kind](model, api)` gets a model:

```
model.kind, model.spec, model.title (localized), model.size, model.prio
model.actions[key]  {id, label, short, icon, tone, mode, ms, keys, missing, guard}
model.value         derived values for the kind (below) plus:
  value.live          telemetry is live and the deck hears the PC (false: readouts unknown,
                      controls still work by keys)
  value.act[key]      live state of each action: {on: bool|null, trans, assumed, known, stateless, na, why}
model.absent        the ship hasn't this (only while live): the deck leaves the widget out
model.on(fn)        fn(value, prev) now and on every change (≤ once per frame)
model.press(key, ph?) / model.hold(key) → release() / model.commit(key)
model.describe()    a generic description, what the base view draws
```

`null` in any value means unknown. Kinds, their values and their action keys:

| kind | value | actions |
|---|---|---|
| `preflight` | `has plants engines hasDoors open locked` | `power ready doors locks` |
| `gear` | `has gear vtol hasVtol landed ralt speed nearGround` (gear/vtol: `up down lowering raising null`) | `gear vtol dock` |
| `mastermode` | `has mm ("nav"/"scm"/null) ready` | `nav scm` |
| `instruments` | `has speed alt ralt vs hdg g gmax atm space landed` (spec `slim`: a strip of windows) | `resetG` |
| `ifcs` | `has items[{key, label, v: -1/0/1/null, action}] lead more[]` (spec `items` picks, `lead` how many show before More) | one per item key |
| `status` | `has name hull shields hasShields shieldsOn h2 qt hasQt boost boosting boostCrit` | — |
| `annunciators` | `has lamps[{key, label, v, level, flash}]` (pwr wpn thr shld cool qdrv radr prox hit misl) | — |
| `quantum` | `has phase (none off idle spooling ready travel cool) state spool cal ready dest eta dist fuel mm mmReady inQnav speed next` | `engage mode` |
| `power` | `has plants systems[{key: weapons/engines/shields, label, on}] others[{key, label, on}] part` (spec `part: "assign"`: the assignment only) | `all ready weapons engines shields wUp wDown wMax wMin eUp… sUp… reset` |
| `shields` | `has level faces[4 or 2 or 1] count drop[bool…] hits hit on fault` | `front back left right reset power` |
| `doors` | `has hasDoors open locked lamp ports` | `doors locks ports lamp open close lock unlock` |
| `opmode` | `op seated seat modes[{key, label, on}]` | one per mode, `next` |
| `weapons` | `has preset presetName rows[{name, n, powered, ready, inPreset}] total ready powered gimbalsLocked staggered power armistice mm mode ("guns"/"missiles"/null)` | `power gimbals stagger pips guns missiles` |
| `countermeasures` | `has decoy noise missile` | `decoy noise panic` |
| `targeting`, `actions`, `emotes`, `comms` | `items[actionId] groups[{id, label, items}]` (spec `actions`, `groups`) | keyed by action id |
| `mining`, `salvage`, `scanning` | `has active op primary[] items[] compact` | `mode` + the tool's actions |
| `work` | `tab tabs[{key, label, on, active}]` (the tab follows the operator mode; `api.pickTab` picks one by hand until the mode changes) | — (render `api.view(api.subModel(tab))`) |
| `quickbar` | `seated items[] ops[{key, mode, label, on}] op mm{cur, ready, options[{key, mode, label}]}` | the items, `op.<mode>`, `mm.<mode>` |
| `strip` | `has lamps[] hull shields hasShields shieldsOn h2 name here path armistice crime loco` | — |
| `vitals` | `has hp o2 food water temp bpm grav pres tox dead downed loco env{temp, rad, air} exposed` (spec `compact`: one band; `exposed`: outside, the environment leads) | — |
| `location` | `has path[] here system juris armistice crime` | — |
| `contract` | `has title giver obj done total ends left (s)` | — |
| `wallet` | `uec` | — |
| `perf` | `fps ping loss sfps shard latency channel version` | — |
| `emergency` | `has` | `exit eject destruct` (all guarded) |

### Alerts

`api.alerts.on("change", list => …)` gives visible alerts, most severe first; each is
`{id, key, sev, label (localized text), text, args, at, ttl, latched, silenced}`. `on("raise",
a)` fires once when one turns on: play `api.sound(a.sev)` / `api.haptic(a.sev)` if
`api.alerts.pref(a.sev)` allows. Warnings must never cover controls.

Two different things a player does to an alert:

- **Silence** (`api.alerts.silence(id)`, e.g. a master caution press): no more sound,
  vibration or flashing, but it stays listed while its condition holds, drawn quietly (steady).
- **Dismiss** (`api.alerts.ack(id)`): a momentary alert (`ttl` > 0) goes away here and the core
  is told; a latched alert (`latched`, `ttl` 0) can't go while its condition holds, so it is
  silenced instead.

An alert that comes back, or gets worse, is loud again. `api.alerts.top()` is the highest
severity shown, `loud()` the highest not silenced (what should still flash or sound).

## Inside the SpoolUp apps

The Android and iOS apps load the deck in a web view and expose `window.SpoolUpApp`. When it is
there the deck uses it, else the browser's own means:

| method | used for | browser fallback |
|---|---|---|
| `getToken(pcId)`, `setToken(pcId, token)`, `clearToken(pcId)` | the device token per PC | `localStorage` |
| `deviceName()` | the name the PC shows when pairing | a guess from the user agent |
| `haptic(kind)` | vibration | `navigator.vibrate` |
| `keepAwake(on)` | keep the screen on (follows Settings → Keep screen on) | Wake Lock, else a silent video |
| `switchPC()` | Settings → Switch PC opens the app's PC chooser | forget this PC's token and pair again |

Any of them may answer at once or with a Promise.

## Sleep, Wi-Fi and stale values

Tablets sleep and Wi-Fi blinks; the deck must never show old values as live. No message from
the core for 3 s marks the link lost (`deck.link` = `lost`): held controls are released,
`link.telemetry` becomes `stale` until the next snap and `value.live` goes false, so live
readouts draw as unknown. At 5 s the socket is dropped and opened again. Coming back to the
front (`visibilitychange`, `pageshow`, `online`) reconnects at once, which brings a fresh
`snap`.

## The first-run tour and theme cards

The first time a deck opens paired it shows three short cards (`js/screens/coach.js`): live
state, stations, and the theme picker. Skippable, shown once (`?coach` shows
it again). The theme cards there and in Settings (`js/screens/themecard.js`) show each theme's
live mini deck: the deck itself in a scaled frame with `?preview`.

## Checking

```
node --check <every changed file>
node deck/js/core/rules.test.mjs       # the alert rules against data/alerts.tests.json
node deck/js/core/actions.test.mjs     # tap / hold / commit / interruption, with a fake connection
node deck/js/core/alerts.test.mjs      # silence vs dismiss
node deck/js/core/check-models.mjs     # catalog, stations, widget models and PROTOCOL §4 agree
```

The screenshots and interaction checks used while building the themes live in `.audit/`
(headless Edge over the DevTools protocol), not in `deck/`.
