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

## Icons

`data/icons.json` holds SpoolUp's own line icons; no game artwork or logos are
used anywhere. Each is SVG markup for a 48 × 48 grid, stroked with
`currentColor` (the deck sets the width, 2.2 by default) with round caps and
joins; solid accents are `fill="currentColor" stroke="none"`, secondary strokes
use reduced opacity. Only `currentColor` and `none` are allowed as colors, so
every theme and the Stream Deck can tint them; `tools/catalog/check.js`
enforces it, and `tools/catalog/contact.html` shows every icon at 24, 48 and
96 px on dark and light.
