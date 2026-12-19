# Design

The principles every SpoolUp surface follows (the deck and its themes, the
Bridge window, the Stream Deck keys, the Android app), what each theme is for,
and the icon style. How a theme is built is in
[deck/README.md](../deck/README.md).

## Principles

- **Truthful state.** Every readout is one of three things, and they never
  look alike: **known** (the game reported it, telemetry is live and the deck
  hears the PC), **assumed** (a toggle the game doesn't report, flipped by the
  player's own presses: drawn differently, e.g. dashed), and **unknown**
  (nothing reported, stale or disconnected: drawn as unknown, e.g. hatched,
  never as off or zero). A stale value is never shown as live.
- **Legible at arm's length.** The deck sits on a desk or a knee, glanced at
  mid-flight. Big numerals, few words, labels of at most 18 characters (8 when
  short), touch targets of at least 48 px, and a **Larger text** setting that
  every theme honors. Color is never the only signal: on/off, severity and
  unknown also differ in shape, label or pattern.
- **One press per touch.** A control looks like what it does. A tap fires on
  touch-down, a hold holds only while the finger stays, and anything with a
  `danger` tone (eject, self-destruct) needs a deliberate gesture: hold to arm
  or slide to confirm. Paging swipes start outside controls and press nothing.
- **Alerts never cover controls.** Alerts take their own strip or card; they
  can be silenced (quiet but listed while the condition holds) or dismissed,
  and a worse or returning alert is loud again. The deck stays operable
  underneath.
- **Flashing at most 2 Hz, and a Calm setting.** Nothing flashes faster than
  twice a second. With **Calm alerts** nothing flashes, pulses or strobes:
  alerts and ambient effects use steady colors. **Reduce motion** (or the
  device's own setting) calms animations. Animate `transform` and `opacity`
  only.
- **Different, not recolored.** A theme is its own instrument: its own
  shapes, controls, type, motion and sounds, not the same layout in another
  color. If a theme can't say something with the theme API yet, extend the API
  rather than settle for a recolor.

## Stations: function first

The deck is organized by what the player is doing, not by the ship's systems.
Five stations, each one a job:

| station | when | what |
|---|---|---|
| **FLY** | in the pilot seat (the default seated) | preflight (main power, flight ready, doors, locks), landing gear and VTOL, the quantum drive, the flight assists and a slim instrument strip |
| **FIGHT** | weapons hot, in a turret, or a hit or missile lamp (held 20 s after it goes dark) | shields by face, countermeasures, weapons with guns or missiles, power assignment, targeting and a quick scan |
| **WORK** | the mining, salvage or scan operator mode | the instrument strip and the three tools as tabs that follow the mode |
| **SYSTEMS** | by hand | power switches and assignment, doors and locks, crew, emergency, performance, and a small camera group (cycle view, freelook, zoom, a saved view, reset) |
| **ON FOOT** | on foot or in EVA | vitals in one band, the contract large, the wallet, comms and emotes in groups |

Why:

- **Every pane earns its space.** Nine and ten stations split one job across
  pages (Pilot, Navigation and Power for one flight) and repeated widgets
  (master mode on four stations, status on five). Five stations hold the same
  actions with no duplicates. A reading or control appears once per screen.
- **Things used all the time are never a page away.** The quick bar (mobiGlas,
  Star Map, chat, contacts, third person, lights, ATC, push-to-talk, the
  operator mode and master mode; on foot the flashlight, helmet and inventory)
  and the status strip (the ten warning lamps, hull, shields, hydrogen and the
  location, said once) are on every station, drawn in each theme's own
  material. Every action marked `common` in the catalog is one tap away
  (`check-models.mjs` checks it).
- **A lamp says where to go.** Tapping a warning lamp shows the station that
  deals with it and lights those sections for a moment (PWR, THR and COOL go
  to power; WPN to the weapons; SHLD and HIT to the shields; MISL to the
  countermeasures; QDRV to the quantum drive; RADR to the scan; PROX to the
  landing gear). It is navigation: it never presses anything.
- **What isn't there isn't drawn.** A ship without a quantum drive has no
  quantum section and no NAV mode; without shields, no shield section. A key
  the game refuses here and now (emotes in a seat, a scan outside scan mode)
  stays pressable and says why in one word.
- **Only the game's word for a state.** An operator mode, a weapons mode or a
  master mode shows as selected when the game says so, not when it was asked
  for. A toggle the game doesn't report (helmet, flashlight) is a plain button;
  only explicit On and Off actions show the state they set.
- **Copy is labels, values and commands.** No sentences under controls, no
  reassurance, no slogans; things are named by what they do.

## The four themes

**Meridian**, the reference theme: a precision glass flight instrument. Deep
blue-black, one electric cyan, white numerals in Saira; color appears only
where it means something (green go, amber caution, red danger). Glass panels,
quiet short sounds; warnings are the only loud thing. Every other surface
borrows its language.

**Ironclad**: a warship's engineering console. Gunmetal plates, toggle
switches under guard covers, rotary selectors, analog dials, seven-segment
readouts (DSEG7) and real lamps (Barlow Condensed). Heavy, mechanical, built
for the player who wants to throw a switch.

**Deadfront Steel**: one fixed console of black glass in a machined steel
frame. A dead-front panel: every legend is a faint print on the glass until its
lamp lights it (dark is nominal, amber and red are faults, a dashed frame is
assumed, a hatched window with a "?" is unknown). Illuminated pushbuttons you
press by their legend, spring-return faders that send one step per stroke, a
panel-bus dial and legend plate for the stations, a guarded pull handle for
emergencies. Cool white and ice blue light (Barlow Condensed, Big Shoulders
numerals); red, amber and green only when they mean something. Its warnings
light a backlit glass window in the brow and the lamp they belong to; a
critical one floods the edges in steady red light. Clean electronic tones.

**Deadfront Brass**: the same console made by an instrument house. Cream
enamel with gold wire inlays, turned and knurled brass bezels, a chronograph
with a guilloché face and Art Deco figures (Cinzel, Cormorant Garamond, Jost),
a quantum telegraph, green glass jewels for lamps. A light theme: its night dim
turns the enamel to a warm oxblood with the brass unchanged. Its warnings drop
a telegraph flag into the brow's window, with bells and a mechanical clack.

## The other surfaces

The **Bridge window**, the **Stream Deck keys** and the **Android app**
speak Meridian: the same background (`#04070d`), panels, cyan accent
(`#38e1ff`), status colors (ok `#3ee08f`, caution `#ffb23e`, danger `#ff4757`,
info `#8fb4ff`) and, where the platform allows, Saira type. The Bridge is calm and plain-spoken: one
headline saying what's going on, setup checks that each say what to do next,
and nothing that needs a manual. Stream Deck keys follow the same
known/assumed/unknown rules at 72 px.

## Stream Deck layouts

The plugin's profiles are drawn key for key for the Stream Deck + XL (9 × 4
keys, six dials) and XL (8 × 4) first; the 15-key gets each page's top tasks
and the Mini, + and Neo a simple filled layout. A hand that just left a
joystick should find a key without looking, so:

- **A frame that never moves.** The bottom row holds the page keys, Fly,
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
