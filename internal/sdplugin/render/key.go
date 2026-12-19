package render

import (
	"encoding/base64"
	"math"
	"strconv"
)

// KeyPx is the canvas: keys are drawn at 144 px and scaled down by the app
// (72 px on a Stream Deck MK.2, 96 on an XL, 120 on a +).
const KeyPx = 144

// Kind is what a key shows.
type Kind uint8

const (
	KindAction  Kind = iota // an icon and a label, lit by the action's state
	KindGauge               // a number, its unit and a bar
	KindLamp                // a ship annunciator
	KindAlert               // the most severe alert, or all clear
	KindQuantum             // the quantum drive on a ring
	KindShields             // four shield faces around the total
	KindInfo                // a caption over a name, a number or a mode
	KindStatus              // the link to SpoolUp
	KindView                // a saved camera view: its number in a viewfinder
)

// Look is a key's state, told by color and form.
type Look uint8

const (
	Plain   Look = iota // a key with no state: no bar
	Off                 // known off: dim icon, an empty track
	On                  // lit: accent bar, accent icon, a soft glow
	Moving              // in transition: an amber segment travels the track
	Unknown             // not known now: hatched and dim
)

// ArmSteps is how many frames the hold-to-press bar of a danger key has.
const ArmSteps = 7

// MoveFrames is how many frames the transition segment takes to cross.
const MoveFrames = 8

// Level grades gauges, lamps and alerts.
const (
	Nominal  = 0
	Caution  = 1
	Warning  = 2
	Critical = 3
)

// Face is everything a key shows. Fields a kind doesn't use stay zero.
type Face struct {
	Kind    Kind
	Icon    string
	Label   string
	Look    Look
	Assumed bool // the state is SpoolUp's guess: the bar is dashed
	Accent  Accent
	Caution bool // the action's tone: a warm icon
	Danger  bool // the action's tone: the red corner mark, hold to press
	Frame   uint8
	Pressed bool
	Flash   string // a refused press: the reason word on a red key
	Note    string // a word in place of the label: HOLD, OFFLINE
	Arm     uint8  // a danger key being held: 1..ArmSteps
	Offline bool   // SpoolUp isn't running: hatched and calm

	Caption string
	Value   string
	Unit    string
	Ratio   int16 // 0..1000, or -1 for no bar
	Level   uint8
	Text    string
	More    uint8    // alerts: how many others are on
	Blink   bool     // flashing; odd frames are the dark phase
	Shields [4]int16 // front, back, left, right in 0..1000; -1 unknown
}

// NoRatio is a Face without a bar.
const NoRatio = -1

// Render draws a key.
func Render(icons Icons, f Face) string {
	var w b
	w.Grow(2048)
	w.open(KeyPx, KeyPx)
	switch f.Kind {
	case KindGauge:
		gauge(&w, f)
	case KindLamp:
		lamp(&w, f)
	case KindAlert:
		alert(&w, icons, f)
	case KindQuantum:
		quantum(&w, icons, f)
	case KindShields:
		shields(&w, f)
	case KindInfo:
		info(&w, icons, f)
	case KindStatus:
		status(&w, f)
	case KindView:
		view(&w, f)
	default:
		action(&w, icons, f)
	}
	if f.Flash != "" {
		flash(&w, f.Flash, KeyPx, KeyPx)
	}
	w.close()
	return w.String()
}

// DataURL wraps an SVG for setImage and setFeedback.
func DataURL(svg string) string {
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
}

// ---------- shared parts ----------

// background is the key face: deep blue-black with a little depth, and a
// faint inner frame like the deck's glass panels. tint lays a color wash
// over it (an alert, a critical gauge).
func background(w *b, width, height float64, pressed bool) {
	top, bot := cBg0, cBg1
	if pressed {
		top, bot = "#1a2c48", "#0a1220"
	}
	w.WriteString(`<defs><linearGradient id="bg" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="`)
	w.WriteString(top)
	w.WriteString(`"/><stop offset="1" stop-color="`)
	w.WriteString(bot)
	w.WriteString(`"/></linearGradient></defs>`)
	w.rect(0, 0, width, height, 0, "fill", "url(#bg)")
	// a soft top sheen, the glass catching the light
	w.rect(0, 0, width, height*0.42, 0, "fill", "#ffffff", "opacity", ".025")
	w.rect(3, 3, width-6, height-6, 14, "fill", "none", "stroke", cEdge, "stroke-width", "1.5")
}

// solid fills the key with a two-stop gradient (alerts, lit lamps).
func solid(w *b, width, height float64, top, bot string) {
	w.WriteString(`<defs><linearGradient id="sf" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="`)
	w.WriteString(top)
	w.WriteString(`"/><stop offset="1" stop-color="`)
	w.WriteString(bot)
	w.WriteString(`"/></linearGradient></defs>`)
	w.rect(0, 0, width, height, 0, "fill", "url(#sf)")
	w.rect(0, 0, width, height*0.42, 0, "fill", "#ffffff", "opacity", ".06")
}

// hatch is the unknown face: thin diagonal lines over the whole key.
func hatch(w *b, width, height float64) {
	var d []byte
	for x := -height; x < width; x += 12 {
		d = append(d, 'M')
		d = append(d, num(x)...)
		d = append(d, ' ')
		d = append(d, num(height)...)
		d = append(d, 'L')
		d = append(d, num(x+height)...)
		d = append(d, " 0"...)
	}
	w.path(string(d), "stroke", "#9fb6dd", "stroke-width", "2", "opacity", ".07")
}

// glow is the halo behind a lit icon.
func glow(w *b, cx, cy, r float64, color string) {
	w.WriteString(`<defs><radialGradient id="gl"><stop offset="0" stop-color="`)
	w.WriteString(color)
	w.WriteString(`" stop-opacity=".30"/><stop offset="1" stop-color="`)
	w.WriteString(color)
	w.WriteString(`" stop-opacity="0"/></radialGradient></defs>`)
	w.circle(cx, cy, r, "fill", "url(#gl)")
}

// The state bar, along the bottom of every key that has a state.
const (
	barX = 32.0
	barY = 126.0
	barW = 80.0
	barH = 7.0
)

func stateBar(w *b, f Face) {
	accent := f.Accent.color()
	switch {
	case f.Arm > 0:
		w.rect(barX, barY, barW, barH, barH/2, "fill", cTrack)
		w.rect(barX, barY, barW*float64(f.Arm)/ArmSteps, barH, barH/2, "fill", cRed)
	case f.Look == Moving:
		w.rect(barX, barY, barW, barH, barH/2, "fill", cTrack)
		// the segment sweeps across and back, so a long transition keeps moving
		n := float64(MoveFrames - 1)
		p := float64(int(f.Frame) % (2*MoveFrames - 2))
		if p > n {
			p = 2*n - p
		}
		seg := 28.0
		x := barX + (barW-seg)*p/n
		w.rect(x-4, barY-4, seg+8, barH+8, 7, "fill", cAmber, "opacity", ".18")
		w.rect(x, barY, seg, barH, barH/2, "fill", cAmber)
	case f.Assumed && f.Look == On:
		w.rect(barX+1, barY, barW-2, barH, barH/2, "fill", accent, "fill-opacity", ".14",
			"stroke", accent, "stroke-width", "2", "stroke-dasharray", "7 5")
	case f.Assumed:
		w.rect(barX+1, barY, barW-2, barH, barH/2, "fill", "none",
			"stroke", cDim, "stroke-width", "2", "stroke-dasharray", "7 5")
	case f.Look == On:
		w.rect(barX-6, barY-5, barW+12, barH+10, 9, "fill", accent, "opacity", ".16")
		w.rect(barX, barY, barW, barH, barH/2, "fill", accent)
	case f.Look == Off:
		w.rect(barX, barY, barW, barH, barH/2, "fill", cTrack)
	}
}

// dangerMark is the red corner of an action that must be held.
func dangerMark(w *b) {
	w.path("M112 9H129A6 6 0 0 1 135 15V32Z", "fill", cRed)
}

// flash is a refused press: a red wash, a red frame and the reason.
func flash(w *b, word string, width, height float64) {
	// opaque enough that the label underneath doesn't read through
	w.rect(0, 0, width, height, 0, "fill", "#22060d")
	w.rect(3, 3, width-6, height-6, 14, "fill", "none", "stroke", cRed, "stroke-width", "4")
	size := fit(word, width-36, 30, 14)
	w.text(width/2, height/2+size*0.36, size, "middle", 700, "#ff7a86", word)
}

// label is the one line under the icon.
func label(w *b, s string, color string) {
	s = upper(s)
	size := fit(s, 128, 23, 15)
	s = clip(s, 132, size)
	w.text(72, 115, size, "middle", 600, color, s)
}

// ---------- action, station, follow ----------

func action(w *b, icons Icons, f Face) {
	background(w, KeyPx, KeyPx, f.Pressed)
	if f.Offline || f.Look == Unknown {
		hatch(w, KeyPx, KeyPx)
	}
	iconColor, iconOpacity, labelColor := cIconOn, 1.0, cText
	switch {
	case f.Offline:
		iconColor, labelColor = cIconOff, cDim
		iconOpacity = 0.7
	case f.Pressed:
		iconColor = cIconOn
	case f.Look == Unknown:
		iconColor, labelColor = cIconOff, cDim
	case f.Look == Moving:
		iconColor = cAmber
	case f.Look == On:
		iconColor = f.Accent.color()
		if !f.Assumed {
			glow(w, 72, 52, 46, iconColor)
		}
	case f.Look == Off:
		iconColor, labelColor = cIconOff, cText2
	case f.Caution:
		iconColor = "#ffd690"
	}
	w.icon(icons, f.Icon, 39, 17, 66, iconColor, iconOpacity)
	switch {
	case f.Note != "":
		c := "#ffcf7a"
		if f.Offline {
			c = cText2
		}
		label(w, f.Note, c)
	default:
		label(w, f.Label, labelColor)
	}
	if !f.Offline {
		stateBar(w, f)
	}
	if f.Danger {
		dangerMark(w)
	}
}

// ---------- gauge ----------

func levelColor(level uint8, normal string) string {
	switch level {
	case Caution:
		return cAmber
	case Warning, Critical:
		return cRed
	}
	return normal
}

func gauge(w *b, f Face) {
	background(w, KeyPx, KeyPx, f.Pressed)
	if f.Level == Critical && !f.Offline {
		w.rect(0, 0, KeyPx, KeyPx, 0, "fill", cRed, "opacity", ".14")
	}
	unknown := f.Offline || f.Look == Unknown
	if unknown {
		hatch(w, KeyPx, KeyPx)
	}
	capColor := cText2
	if unknown {
		capColor = cDim
	}
	c := upper(f.Caption)
	cs := fit(c, 120, 19, 13)
	w.text(72, 33, cs, "middle", 600, capColor, clip(c, 128, cs))

	hasBar := f.Ratio >= 0
	base := 95.0
	if !hasBar {
		base = 101
	}
	val, unit := f.Value, f.Unit
	valColor := levelColor(f.Level, cText)
	if unknown {
		val, unit, valColor = "—", "", cDimmer
	}
	us := 20.0
	uw := 0.0
	if unit != "" {
		uw = width(unit, us) + 4
	}
	vs := fit(val, 124-uw, 54, 24)
	vw := width(val, vs)
	x := 72 - (vw+uw)/2
	w.text(x, base, vs, "start", 600, valColor, val)
	if unit != "" {
		uy := base
		if unit == "°" {
			uy = base - vs*0.42 // a degree sign sits at the top of the digits
		}
		w.text(x+vw+4, uy, us, "start", 500, cText2, unit)
	}
	if hasBar && !unknown {
		r := float64(f.Ratio) / 1000
		if r > 1 {
			r = 1
		}
		w.rect(24, 118, 96, 8, 4, "fill", cTrack)
		if r > 0 {
			bw := math.Max(96*r, 8)
			w.rect(24, 118, bw, 8, 4, "fill", levelColor(f.Level, "#dbe4f2"))
		}
	}
}

// ---------- lamp ----------

func lamp(w *b, f Face) {
	code := upper(f.Value)
	size := fit(code, 116, 44, 24)
	lit := f.Level > Nominal && f.Look != Off && f.Look != Unknown && !f.Offline && !(f.Blink && f.Frame%2 == 1)
	if lit {
		top, bot, ink := "#ffc65e", "#e2870f", "#1d1303"
		if f.Level >= Warning {
			top, bot, ink = "#ff5e6e", "#b8162b", "#ffffff"
		}
		solid(w, KeyPx, KeyPx, top, bot)
		w.text(72, 72+size*0.36, size, "middle", 700, ink, code)
		return
	}
	background(w, KeyPx, KeyPx, f.Pressed)
	ink := "#2e3c54" // a dark, unlit lamp
	switch {
	case f.Offline || f.Look == Unknown:
		hatch(w, KeyPx, KeyPx)
	case f.Look == Off:
		ink = cDim
		w.rect(16, 30, 112, 84, 12, "fill", "none", "stroke", cDim, "stroke-width", "2", "stroke-dasharray", "6 5")
	case f.Level > Nominal: // the dark phase of a flashing lamp
		ink = levelColor(f.Level, cAmber)
		w.rect(16, 30, 112, 84, 12, "fill", "none", "stroke", ink, "stroke-width", "2.5")
	default:
		w.rect(16, 30, 112, 84, 12, "fill", "#ffffff", "fill-opacity", ".015", "stroke", "#1e2b42", "stroke-width", "2")
	}
	w.text(72, 72+size*0.36, size, "middle", 700, ink, code)
}

// ---------- alert ----------

var sevWord = [...]string{"INFO", "CAUTION", "WARNING", "CRITICAL"}

func alert(w *b, icons Icons, f Face) {
	if f.Offline || f.Text == "" {
		background(w, KeyPx, KeyPx, f.Pressed)
		if f.Offline {
			hatch(w, KeyPx, KeyPx)
			w.icon(icons, "warning", 43, 20, 58, cIconOff, 0.7)
			label(w, f.Label, cDim)
			return
		}
		w.icon(icons, "check", 41, 18, 62, cGreen, 0.85)
		label(w, f.Label, "#7fdcab")
		return
	}
	var top, bot, ink, capInk string
	switch f.Level {
	case Critical:
		top, bot, ink, capInk = "#f0313f", "#a3111f", "#ffffff", "#ffd5d9"
		if f.Blink && f.Frame%2 == 1 {
			top, bot = "#9a0f1d", "#5c0711"
		}
	case Warning:
		top, bot, ink, capInk = "#8c1424", "#4d0912", "#ffffff", "#ff9ba5"
	case Caution:
		top, bot, ink, capInk = "#ffc25a", "#e08a12", "#1d1303", "#5a3a06"
	default:
		top, bot, ink, capInk = "#16284a", "#0a1428", cText, cInfo
	}
	solid(w, KeyPx, KeyPx, top, bot)
	if f.Level == Nominal {
		w.rect(3, 3, KeyPx-6, KeyPx-6, 14, "fill", "none", "stroke", cInfo, "stroke-width", "2", "opacity", ".6")
	}
	w.text(72, 31, 19, "middle", 700, capInk, sevWord[min(int(f.Level), 3)])
	lines, size := wrapFit(upper(f.Text), 126, 30, 15, 3)
	lh := size * 1.08
	y0 := 84 - lh*float64(len(lines))/2 + size*0.74
	for i, l := range lines {
		w.text(72, y0+lh*float64(i), size, "middle", 700, ink, l)
	}
	if f.More > 0 {
		w.text(134, 134, 17, "end", 700, capInk, "+"+strconv.Itoa(int(f.More)))
	}
}

// ---------- quantum ----------

// arc is an SVG path along a circle from angle a0 to a1 (degrees, 0 = east,
// clockwise, as SVG's y axis points down).
func arc(cx, cy, r, a0, a1 float64) string {
	if a1-a0 >= 359.99 {
		a1 = a0 + 359.99
	}
	rad := math.Pi / 180
	x0, y0 := cx+r*math.Cos(a0*rad), cy+r*math.Sin(a0*rad)
	x1, y1 := cx+r*math.Cos(a1*rad), cy+r*math.Sin(a1*rad)
	large := "0"
	if a1-a0 > 180 {
		large = "1"
	}
	return "M" + num(round2(x0)) + " " + num(round2(y0)) + "A" + num(r) + " " + num(r) + " 0 " + large + " 1 " + num(round2(x1)) + " " + num(round2(y1))
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func quantum(w *b, icons Icons, f Face) {
	background(w, KeyPx, KeyPx, f.Pressed)
	unknown := f.Offline || f.Look == Unknown
	if unknown {
		hatch(w, KeyPx, KeyPx)
	}
	cx, cy, r := 72.0, 60.0, 41.0
	accent := f.Accent.color()
	w.circle(cx, cy, r, "fill", "none", "stroke", cTrack, "stroke-width", "8")
	if !unknown && f.Ratio > 0 {
		p := math.Min(float64(f.Ratio)/1000, 1)
		if f.Look == On && p >= 1 {
			glow(w, cx, cy, 58, accent)
		}
		w.path(arc(cx, cy, r, -90, -90+360*p), "fill", "none", "stroke", accent, "stroke-width", "8", "stroke-linecap", "round")
	}
	switch {
	case unknown:
		w.icon(icons, "quantum-jump", cx-21, cy-21, 42, cIconOff, 0.8)
	case f.Value == "":
		w.icon(icons, "quantum-jump", cx-21, cy-21, 42, cIconOff, 1)
	default:
		size := fit(f.Value, 64, 30, 15)
		color := cText
		if f.Look == On {
			color = accent
		}
		w.text(cx, cy+size*0.36, size, "middle", 700, color, f.Value)
	}
	capColor := cText2
	switch {
	case unknown:
		capColor = cDim
	case f.Look == On || f.Look == Moving:
		capColor = accent
	}
	c := upper(f.Caption)
	if f.Note != "" {
		c, capColor = upper(f.Note), "#ffcf7a"
	}
	cs := fit(c, 128, 21, 13)
	w.text(72, 128, cs, "middle", 600, capColor, clip(c, 132, cs))
}

// ---------- shields ----------

func shieldColor(v int16) string {
	switch {
	case v < 0:
		return cDimmer
	case v >= 500:
		return cCyan
	case v >= 250:
		return cAmber
	}
	return cRed
}

func shields(w *b, f Face) {
	background(w, KeyPx, KeyPx, f.Pressed)
	unknown := f.Offline || f.Look == Unknown
	if unknown {
		hatch(w, KeyPx, KeyPx)
	}
	cx, cy, r := 72.0, 60.0, 44.0
	// front at the top, back at the bottom, left and right at the sides
	mids := [4]float64{-90, 90, 180, 0}
	const half = 39.0
	for i, mid := range mids {
		w.path(arc(cx, cy, r, mid-half, mid+half), "fill", "none", "stroke", cTrack, "stroke-width", "9", "stroke-linecap", "round")
		v := f.Shields[i]
		if unknown || v <= 0 {
			continue
		}
		p := math.Min(float64(v)/1000, 1)
		h := half * p
		if h < 3 {
			h = 3
		}
		w.path(arc(cx, cy, r, mid-h, mid+h), "fill", "none", "stroke", shieldColor(v), "stroke-width", "9", "stroke-linecap", "round")
	}
	val := f.Value
	color := cText
	if unknown || val == "" {
		val, color = "—", cDimmer
	} else {
		color = levelColor(f.Level, cText)
	}
	vs := fit(val, 54, 32, 18)
	w.text(cx, cy+vs*0.36, vs, "middle", 700, color, val)
	capColor := cText2
	if unknown {
		capColor = cDim
	}
	c := upper(f.Label)
	cs := fit(c, 124, 20, 13)
	w.text(72, 129, cs, "middle", 600, capColor, c)
}

// ---------- info ----------

func info(w *b, icons Icons, f Face) {
	background(w, KeyPx, KeyPx, f.Pressed)
	unknown := f.Offline || f.Look == Unknown
	if unknown {
		hatch(w, KeyPx, KeyPx)
	}
	accent := f.Accent.color()
	capColor := cText2
	if f.Look == On && !unknown {
		capColor = accent
	}
	if unknown {
		capColor = cDim
	}
	c := upper(f.Caption)
	cs := fit(c, 124, 19, 13)
	w.text(72, 31, cs, "middle", 600, capColor, clip(c, 130, cs))

	bottom := 118.0 // where the text area ends
	if f.Ratio < 0 && f.Look != On {
		bottom = 128
	}
	switch {
	case unknown:
		w.text(72, 88, 40, "middle", 700, cDimmer, "—")
	case f.Text != "":
		n := 3
		if f.Ratio >= 0 {
			n = 2 // a progress bar below: two lines read better than three cramped ones
		}
		lines, size := wrapFit(f.Text, 128, 26, 14, n)
		lh := size * 1.1
		mid := (40 + bottom) / 2
		y0 := mid - lh*float64(len(lines))/2 + size*0.74
		for i, l := range lines {
			w.text(72, y0+lh*float64(i), size, "middle", 600, cText, l)
		}
	case f.Value != "":
		size := fit(f.Value, 120, 50, 20)
		color := levelColor(f.Level, cText)
		if f.Look == On && f.Level == Nominal {
			color = accent
		}
		w.text(72, (40+bottom)/2+size*0.36, size, "middle", 700, color, f.Value)
	case f.Icon != "":
		w.icon(icons, f.Icon, 46, 40, 52, accent, 1)
	}
	switch {
	case unknown:
	case f.Ratio >= 0:
		p := math.Min(float64(f.Ratio)/1000, 1)
		w.rect(barX, barY, barW, barH, barH/2, "fill", cTrack)
		if p > 0 {
			w.rect(barX, barY, math.Max(barW*p, barH), barH, barH/2, "fill", accent)
		}
	case f.Look == On:
		stateBar(w, f)
	}
}

// ---------- status ----------

func status(w *b, f Face) {
	background(w, KeyPx, KeyPx, f.Pressed)
	if f.Offline {
		hatch(w, KeyPx, KeyPx)
	}
	accent := f.Accent.color()
	if f.Offline {
		lines, size := wrapFit(upper(f.Value), 124, 24, 14, 2)
		lh := size * 1.1
		y0 := 78 - lh*float64(len(lines))/2 + size*0.74
		for i, l := range lines {
			w.text(72, y0+lh*float64(i), size, "middle", 600, cText2, l)
		}
		return
	}
	v := upper(f.Value)
	size := fit(v, 120, 42, 18)
	glow(w, 72, 66, 54, accent)
	w.text(72, 66+size*0.36, size, "middle", 700, accent, v)
	if f.Text != "" {
		ts := fit(f.Text, 120, 22, 12)
		w.text(72, 120, ts, "middle", 500, cText2, f.Text)
	}
}

// ---------- view ----------

// view is a saved camera view: a viewfinder around its number, the label
// below. Held, the bar fills in cyan toward the save.
func view(w *b, f Face) {
	background(w, KeyPx, KeyPx, f.Pressed)
	unknown := f.Offline || f.Look == Unknown
	if unknown {
		hatch(w, KeyPx, KeyPx)
	}
	frame, numColor, labelColor := cCyan, cText, cText
	if unknown {
		frame, numColor, labelColor = cDimmer, cDim, cDim
	}
	// the viewfinder's corners, as the camera icons draw them
	w.path("M30 34V18h16M98 18h16v16M114 70v16H98M46 86H30V70", "fill", "none", "stroke", frame,
		"stroke-width", "5", "stroke-linecap", "round", "stroke-linejoin", "round", "opacity", ".8")
	size := fit(f.Value, 60, 50, 24)
	w.text(72, 52+size*0.36, size, "middle", 700, numColor, f.Value)
	if f.Note != "" {
		label(w, f.Note, "#9cefff")
	} else {
		label(w, f.Label, labelColor)
	}
	if f.Arm > 0 {
		w.rect(barX, barY, barW, barH, barH/2, "fill", cTrack)
		w.rect(barX, barY, barW*float64(f.Arm)/ArmSteps, barH, barH/2, "fill", cCyan)
	}
}
