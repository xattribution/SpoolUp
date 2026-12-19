package lights

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Color is a light's color with its intensity folded in: each channel 0..1, so
// a dim red is {0.2, 0, 0}. Scaling and blending stay simple, and Split turns
// it into the "color plus brightness" most device APIs want.
type Color struct{ R, G, B float64 }

func (c Color) Scale(k float64) Color {
	return Color{clamp01(c.R * k), clamp01(c.G * k), clamp01(c.B * k)}
}

// Level is the color's intensity, its brightest channel.
func (c Color) Level() float64 { return math.Max(c.R, math.Max(c.G, c.B)) }

// Split returns the color at full intensity as 8-bit RGB and its level 0..1.
func (c Color) Split() (r, g, b uint8, level float64) {
	level = c.Level()
	if level <= 0 {
		return 0, 0, 0, 0
	}
	return to8(c.R / level), to8(c.G / level), to8(c.B / level), level
}

// RGB8 is the color with its intensity kept, for devices that have no separate
// brightness (Chroma, OpenRGB).
func (c Color) RGB8() (r, g, b uint8) { return to8(c.R), to8(c.G), to8(c.B) }

func (c Color) Hex() string {
	r, g, b := c.RGB8()
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

// key quantizes the color so tiny float differences don't count as a change.
func (c Color) key() [3]int {
	return [3]int{int(math.Round(c.R * 1000)), int(math.Round(c.G * 1000)), int(math.Round(c.B * 1000))}
}

func lerp(a, b Color, t float64) Color {
	t = clamp01(t)
	return Color{a.R + (b.R-a.R)*t, a.G + (b.G-a.G)*t, a.B + (b.B-a.B)*t}
}

func clamp01(v float64) float64 {
	if v < 0 || math.IsNaN(v) {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func to8(v float64) uint8 { return uint8(math.Round(clamp01(v) * 255)) }

func parseHex(s string) (Color, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return Color{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return Color{}, false
	}
	return Color{float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255}, true
}

// Look is one palette entry as lights.json spells it.
type Look struct {
	Color    string  `json:"color"`              // "#rrggbb"
	Level    float64 `json:"level"`              // 0..1
	Anim     string  `json:"anim,omitempty"`     // "", breathe, pulse, shimmer
	PeriodMs int     `json:"periodMs,omitempty"` // one cycle of the animation
	Accent   string  `json:"accent,omitempty"`   // shimmer's second color
}

// DefaultPalette is the look of every scene. "hit" is the flash's color and
// "identify" the blink Test("identify") plays.
func DefaultPalette() map[string]Look {
	return map[string]Look{
		"idle":      {Color: "#c8d8ff", Level: 0.22},
		"armistice": {Color: "#20d8a0", Level: 0.45},
		"flight":    {Color: "#1438ff", Level: 0.55},
		"quantum":   {Color: "#8a3cff", Level: 0.7, Anim: "shimmer", PeriodMs: 3000, Accent: "#3c64ff"},
		"onfoot":    {Color: "#ffd9b0", Level: 0.5},
		"combat":    {Color: "#ff4a10", Level: 0.7},
		"dead":      {Color: "#ff0000", Level: 0.06},
		"caution":   {Color: "#ffa000", Level: 0.75, Anim: "breathe", PeriodMs: 4000},
		"warning":   {Color: "#ff0000", Level: 0.85, Anim: "breathe", PeriodMs: 2000},
		"critical":  {Color: "#ff0000", Level: 1, Anim: "pulse", PeriodMs: 1000},
		"hit":       {Color: "#ffd8d0", Level: 1},
		"identify":  {Color: "#ffffff", Level: 0.8, Anim: "pulse", PeriodMs: 1000},
	}
}

// Photosensitivity limits. A pulse peaks once per period, so its shortest
// period caps it at 2 Hz; hit flashes are spaced a little over 500 ms so even
// a closed one-second window never holds three.
const (
	fadeTime     = 400 * time.Millisecond
	flashTime    = 350 * time.Millisecond
	flashGap     = 550 * time.Millisecond
	minPulse     = 500 * time.Millisecond
	minBreathe   = time.Second
	flashPeakMix = 0.85
)

// look is a compiled palette entry.
type look struct {
	key    string
	base   Color // color × level
	accent Color
	anim   string
	period time.Duration
}

func compile(key string, l Look) (look, error) {
	c, ok := parseHex(l.Color)
	if !ok {
		return look{}, fmt.Errorf("color %q isn't #rrggbb", l.Color)
	}
	out := look{key: key, base: c.Scale(clamp01(l.Level)), anim: l.Anim, period: time.Duration(l.PeriodMs) * time.Millisecond}
	switch l.Anim {
	case "":
	case "breathe", "shimmer":
		out.period = max(out.period, minBreathe)
	case "pulse":
		out.period = max(out.period, minPulse)
	default:
		return look{}, fmt.Errorf("unknown animation %q", l.Anim)
	}
	out.accent = out.base
	if l.Accent != "" {
		a, ok := parseHex(l.Accent)
		if !ok {
			return look{}, fmt.Errorf("accent %q isn't #rrggbb", l.Accent)
		}
		out.accent = a.Scale(clamp01(l.Level))
	}
	return out, nil
}

// compilePalette lays user entries over the defaults; a broken entry keeps the
// default and is reported.
func compilePalette(user map[string]Look) (map[string]look, []error) {
	out := map[string]look{}
	for k, l := range DefaultPalette() {
		out[k], _ = compile(k, l)
	}
	var errs []error
	for k, l := range user {
		if _, known := out[k]; !known {
			errs = append(errs, fmt.Errorf("palette: unknown scene %q", k))
			continue
		}
		c, err := compile(k, l)
		if err != nil {
			errs = append(errs, fmt.Errorf("palette %q: %v", k, err))
			continue
		}
		out[k] = c
	}
	return out, errs
}

// at is the look's color d after it began. Calm holds every look steady.
func (l look) at(d time.Duration, calm bool) Color {
	if calm || l.anim == "" || l.period <= 0 {
		return l.base
	}
	p := math.Mod(d.Seconds()/l.period.Seconds(), 1)
	wave := 0.5 - 0.5*math.Cos(2*math.Pi*p) // 0 at the start of a cycle, 1 halfway
	switch l.anim {
	case "breathe":
		return l.base.Scale(1 - 0.55*wave)
	case "pulse":
		// One rounded beat a period: full at the start, an eased fall to 15%,
		// no hard edges anywhere in the curve.
		s := 1 - wave
		return l.base.Scale(0.15 + 0.85*s*s)
	case "shimmer":
		flicker := 0.88 + 0.12*math.Sin(2*math.Pi*d.Seconds()/(l.period.Seconds()*0.41))
		return lerp(l.base, l.accent, wave).Scale(flicker)
	}
	return l.base
}

// sceneFor maps a signal to a palette key, "" meaning hands off the lights.
// Priority: critical > warning > (hit flash, an overlay) > caution > context.
func sceneFor(sig Signal) string {
	if sig.Context == "" || sig.Context == "offline" {
		return ""
	}
	switch sig.Severity {
	case "critical", "warning", "caution":
		return sig.Severity
	}
	switch sig.Context {
	case "idle", "armistice", "flight", "quantum", "combat", "onfoot", "dead":
		return sig.Context
	}
	return "idle"
}

// engine turns signals into a color over time. Its methods take the time so
// tests can drive it with a fake clock; it is shared by every output.
type engine struct {
	mu   sync.Mutex
	pal  map[string]look
	calm bool

	sig       Signal
	released  bool
	cur       look
	lookStart time.Time
	from      Color
	fadeStart time.Time
	fading    bool

	flashOn    bool
	flashStart time.Time
	lastFlash  time.Time
	flashes    int // flashes started, for tests and status
	hits       int // rising edges of Hit, so slow signal outputs never miss one
}

func newEngine(pal map[string]look, calm bool) *engine {
	return &engine{pal: pal, calm: calm, released: true, sig: Signal{Context: "offline", Shields: -1}}
}

func (e *engine) setPalette(pal map[string]look, calm bool, now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.pal, e.calm = pal, calm
	if calm {
		e.flashOn = false
	}
	if !e.released {
		e.retarget(e.lookFor(e.cur.key, e.sig), now, true)
	}
}

// lookFor is the palette entry for key, with combat's amber reddening as the
// shields fall.
func (e *engine) lookFor(key string, sig Signal) look {
	l := e.pal[key]
	if key == "combat" && sig.Shields >= 0 && sig.Shields < 1 {
		q := math.Round(sig.Shields*10) / 10 // buckets, so shield noise isn't a new look each time
		red := Color{R: l.base.Level()}
		l.base = lerp(l.base, red, (1-q)*0.6)
		l.accent = l.base
	}
	return l
}

func (e *engine) setSignal(sig Signal, now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	rising := sig.Hit && !e.sig.Hit
	e.sig = sig
	if rising {
		e.hits++
	}
	key := sceneFor(sig)
	if key == "" {
		e.released, e.fading, e.flashOn = true, false, false
		return
	}
	e.retarget(e.lookFor(key, sig), now, false)
	if rising && !e.calm && key != "warning" && key != "critical" &&
		(e.lastFlash.IsZero() || now.Sub(e.lastFlash) >= flashGap) {
		e.flashOn, e.flashStart, e.lastFlash = true, now, now
		e.flashes++
	}
}

// show puts up one look directly, for Test's previews.
func (e *engine) show(key string, now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sig = Signal{Context: "flight", Severity: key, Shields: -1}
	e.retarget(e.pal[key], now, false)
}

func (e *engine) retarget(t look, now time.Time, force bool) {
	if e.released {
		// Coming back from hands-off: the device was showing the player's own
		// state, so there is nothing of ours to fade from.
		e.released, e.cur, e.lookStart, e.fading = false, t, now, false
		return
	}
	if !force && t.key == e.cur.key && t.base == e.cur.base && t.accent == e.cur.accent {
		return
	}
	// Fade from what is showing right now, so a change mid-fade stays smooth.
	e.from, e.fadeStart, e.fading = e.baseAt(now), now, true
	if t.key != e.cur.key {
		e.lookStart = now
	}
	e.cur = t
}

// baseAt is the color without the hit flash.
func (e *engine) baseAt(now time.Time) Color {
	c := e.cur.at(now.Sub(e.lookStart), e.calm)
	if e.fading {
		x := float64(now.Sub(e.fadeStart)) / float64(fadeTime)
		if x >= 1 {
			e.fading = false
		} else {
			c = lerp(e.from, c, smoothstep(x))
		}
	}
	return c
}

// render is the color at now. animated says the color will change without a
// new signal (an animation, fade or flash is running), so the caller should
// render again soon. noFlash leaves the hit flash out, for outputs too slow to
// show a 350 ms flash as anything but a random swell.
func (e *engine) render(now time.Time, noFlash bool) (c Color, animated, released bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.released {
		return Color{}, false, true
	}
	c = e.baseAt(now)
	animated = e.fading || (e.cur.anim != "" && !e.calm)
	if e.flashOn {
		x := float64(now.Sub(e.flashStart)) / float64(flashTime)
		if x >= 1 || x < 0 {
			e.flashOn = false
		} else {
			animated = true
			if !noFlash {
				// sin² rises and falls with no step at either end: a soft flash.
				env := math.Pow(math.Sin(math.Pi*x), 2) * flashPeakMix
				c = lerp(c, e.pal["hit"].base, env)
			}
		}
	}
	return c, animated, false
}

// signal returns the latest signal and how many hits have been seen.
func (e *engine) signal() (Signal, int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.sig, e.hits
}

// palette is never changed in place (setPalette swaps it), so sharing it is safe.
func (e *engine) palette() map[string]look {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.pal
}

func (e *engine) isCalm() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.calm
}

func (e *engine) mode() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.released {
		return "off"
	}
	return e.cur.key
}

func smoothstep(x float64) float64 {
	x = clamp01(x)
	return x * x * (3 - 2*x)
}
