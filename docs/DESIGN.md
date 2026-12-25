# Design

Rules for every SpoolUp surface (the deck and its themes, the SpoolUp window,
the Stream Deck keys, the Android app), the themes and the icon style. How a
theme is built is in [deck/README.md](../deck/README.md).

## Rules

- **Three kinds of state, drawn differently.** Known: reported by the game,
  telemetry live, deck connected. Assumed: a toggle the game doesn't report,
  set by the player's presses (e.g. dashed). Unknown: nothing reported, stale
  or disconnected (e.g. hatched). Unknown is never drawn as off or zero; stale
  is never drawn as live.
- **Readable at arm's length.** Labels at most 18 characters (8 short); touch
  targets at least 48 px; every theme supports **Larger text**.
- **Color is never the only signal.** On/off, severity and unknown also differ
  in shape, label or pattern.
- **One press per touch.** A tap fires on touch-down; a hold holds while the
  finger stays; `danger` actions need hold-to-arm or slide-to-confirm. Paging
  swipes start outside controls and press nothing.
- **Alerts don't cover controls.** Alerts have their own strip or card. Silence
  keeps them listed; a worse or returning alert sounds again.
- **Flashing at most 2 Hz.** With **No flashing** on, alerts and effects use
  steady colors. **Reduce motion** (or the device setting) stops animations.
  Animate `transform` and `opacity` only.
- **A theme is its own instrument.** Own shapes, controls, type, motion and
  sounds. If the theme API can't express something, extend the API.
- **Copy is labels, values and commands.** No sentences under controls, no
  reassurance, no slogans. Name things by what they do. Errors say what
  happened and the command that fixes it.

## Stations

The deck is organized by what the player is doing. Five stations:

| station | when | what |
|---|---|---|
| **FLY** | in the pilot seat, guns out or under fire too | preflight (main power, flight ready, doors, locks), landing gear and VTOL, the quantum drive, the flight assists and a slim instrument strip |
| **FIGHT** | in a gunner seat or a turret; by hand for a pilot | shields by face, countermeasures, weapons with guns or missiles, power assignment, targeting and a quick scan |
| **WORK** | the mining, salvage or scan operator mode | the instrument strip and the three tools as tabs that follow the mode |
| **SYSTEMS** | by hand | power switches and assignment, doors and locks, crew, emergency, performance, and a small camera group (cycle view, freelook, zoom, a saved view, reset) |
| **ON FOOT** | on foot or in EVA | vitals in one band, the contract large, the wallet, comms and emotes in groups |

- **No duplicates.** A reading or control appears once per screen.
- **Common actions are one tap away.** The quick bar (mobiGlas, Star Map,
  chat, contacts, third person, lights, ATC, push-to-talk, operator mode,
  master mode; on foot flashlight, helmet, inventory) and the status strip
  (warning lamps, hull, shields, hydrogen, location) are on every station.
  Every catalog action marked `common` is one tap away (`check-models.mjs`
  checks it).
- **A lamp opens its station.** PWR, THR and COOL go to power; WPN to weapons;
  SHLD and HIT to shields; MISL to countermeasures; QDRV to the quantum drive;
  RADR to the scan; PROX to the landing gear. Navigation only; it presses
  nothing.
- **Missing parts aren't drawn.** No quantum drive: no quantum section and no
  NAV mode. No shields: no shield section. A key the game refuses here stays
  pressable and shows the reason in one word.
- **Selected means the game says so.** Operator, weapons and master modes show
  as selected when the game reports them. A toggle the game doesn't report
  (helmet, flashlight) is a plain button; only explicit On and Off actions
  show the state they set.

## The four themes

**Meridian** (reference theme): a glass flight instrument. Deep blue-black,
one cyan accent, white numerals in Saira; color only where it means something
(green go, amber caution, red danger). Short quiet sounds; warnings are the
only loud ones. Other surfaces use its colors and type.

**Pushable or not** (every theme): what can be pressed is raised, in one
material the theme uses for nothing else, and sinks when pressed. What only
shows something is flat or recessed, with no frame. A lamp never looks like a
key. Each theme's rules sit under "pushable or not" in its `theme.css`.

**Ironclad**: an engineering console. Gunmetal plates, toggle
switches, lit pushbuttons, analog dials, seven-segment readouts (DSEG7) and
lamps (Barlow Condensed).

**Deadfront Steel**: black glass in a machined steel frame, with
graphite keycaps. Every legend is a
faint print until its lamp lights it (dark is nominal, amber and red are
faults, a dashed frame is assumed, a hatched window with "?" is unknown).
Illuminated pushbuttons, spring-return faders that send one step per stroke, a
row of station buttons along the bottom, pull handles for
emergencies. White and ice blue light (Barlow Condensed, Big Shoulders
numerals). Warnings light a glass window in the top band and the lamp they
belong to; a critical one turns the edges steady red. Electronic tones.

**Deadfront Brass**: the same console in cream enamel and engraved brass.
Gold inlays, knurled brass bezels, a guilloché chronograph with Art Deco
figures (Cinzel, Cormorant Garamond, Jost), a quantum telegraph, green glass
lamps. Light theme; dim turns the enamel oxblood and leaves the brass.
Warnings drop a telegraph flag into the top window, with bells and a clack.

## The other surfaces

The **SpoolUp window**, the **Stream Deck keys** and the **Android app** use
Meridian's colors: background `#04070d`, cyan accent `#38e1ff`, ok `#3ee08f`,
caution `#ffb23e`, danger `#ff4757`, info `#8fb4ff`, and Saira where the
platform allows. The window shows one state line and setup checks with one
command each. Stream Deck keys follow the known/assumed/unknown rules at
72 px.

## Stream Deck layouts

The plugin's profiles are drawn key for key for the Stream Deck + XL (9 × 4
keys, six dials) and XL (8 × 4) first; the 15-key gets each page's top tasks
and the Mini, + and Neo a simple filled layout. A hand that just left a
joystick should find a key without looking, so:

- **Fixed frame.** The bottom row holds the page keys, Fly,
  Fight, Work, Systems, On Foot and Camera, from the left corner; Follow and
  Alerts sit at the right end, Alerts in the corner; Status is the top-right
  key. The same keys, in the same places, on every page. On the 15-key the
  bottom row is Fly, Fight, Work, On Foot and a More key (Systems, then
  Camera), with Alerts top right.
- **Readouts on top, controls below.** The top row is for reading: hull,
  shields, hydrogen and quantum fuel in the same four places on every ship
  page (vitals on foot), then what the page needs (speed and radar altitude
  on Fly, operator mode on Work, frame rate and ping on Systems).
- **Groups with air between them.** A page is two or three groups of keys
  side by side, each a task (landing, preflight, travel; shields,
  countermeasures, weapons; mining, salvage, scanning). An empty key between
  groups is deliberate; pages are never filled to the last key.
- **Pairs mirror.** Gear beside VTOL, NAV above SCM, a minus left of its
  plus, the shield faces as an inverted T (front above back, left and right
  beside it), the camera moves the same way.
- **The most used key is at the left edge,** right above the first page key:
  Gear on Fly, Cycle View on Camera.
- **Danger at the edge.** Eject and self-destruct are on the right edge of
  Systems, apart from everything else, and need a hold.
- **Dials keep their places.** On the + XL the dials are Instruments, Ship,
  Power, Quantum, Operator mode and Camera on every page; the Camera page
  makes all six camera dials (zoom, field of view, orbit, tilt, depth of
  field, height). Only a Camera dial presses as it turns, one step per detent;
  every other dial chooses as it turns and presses when pushed.
- **A saved view is a preset.** A View key loads its view on a short press
  and, held, fills a cyan bar and saves the current view into it, like a car
  radio's station buttons.
- **Following leaves the Camera page alone.** While the deck shows Camera the
  player is filming; following the game only moves the deck once they leave.

`go run ./streamdeck/tools/contactsheet` draws every key state and every page
as the + XL, XL and 15-key show it (`dist/streamdeck/contact/page-*.png`);
judge a layout from those pictures, at the deck's own key size.

## Icons

`data/icons.json` holds SpoolUp's own line icons; no game artwork or logos are
used anywhere. Each is SVG markup for a 48 × 48 grid, stroked with
`currentColor` (the deck sets the width, 2.2 by default) with round caps and
joins; solid accents are `fill="currentColor" stroke="none"`, secondary strokes
use reduced opacity. Only `currentColor` and `none` are allowed as colors, so
every theme and the Stream Deck can tint them; `tools/catalog/check.js`
enforces it, and `tools/catalog/contact.html` shows every icon at 24, 48 and
96 px on dark and light.
