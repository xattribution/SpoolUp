package render

import "math"

// StripW and StripH are one dial's segment of the Stream Deck + touch strip.
const (
	StripW = 200
	StripH = 100
)

// StripKind is what a dial's segment shows.
type StripKind uint8

const (
	StripValue   StripKind = iota // a caption, a big number and a bar or tape
	StripSystems                  // three switches side by side (power)
	StripChoice                   // a carousel: the choice in the middle (operator mode)
	StripStep                     // a dial whose detents press: its two ways, lit as it turns
)

// Item is one column of a StripSystems or one place of a StripChoice.
type Item struct {
	Label string
	State int8 // -1 unknown, 0 off, 1 on
	Mark  bool // the game's current choice
}

// Strip is everything one dial segment shows.
type Strip struct {
	Kind    StripKind
	Caption string
	Value   string
	Unit    string
	Ratio   int16 // 0..1000, -1 none
	Level   uint8
	Accent  Accent
	Tape    int16 // StripValue: the tape's offset in px (0..TapeStep-1), -1 no tape
	Tabs    uint8 // how many choices the dial rotates through
	Tab     uint8 // the one shown
	Items   [3]Item
	Sel     int8 // StripSystems: the selected column
	Step    int8 // StripStep: the way it just turned (-1, 1), 0 none
	Hint    string
	Flash   string
	Offline bool
	Unknown bool
}

// TapeStep is the spacing of the tape's ticks.
const TapeStep = 24

// RenderStrip draws one dial's touch-strip segment.
func RenderStrip(icons Icons, s Strip) string {
	var w b
	w.Grow(2048)
	w.open(StripW, StripH)
	stripBackground(&w)
	if s.Offline || s.Unknown {
		hatch(&w, StripW, StripH)
	}
	switch s.Kind {
	case StripSystems:
		systems(&w, s)
	case StripChoice:
		choice(&w, s)
	case StripStep:
		stepStrip(&w, s)
	default:
		value(&w, s)
	}
	if s.Flash != "" {
		flash(&w, s.Flash, StripW, StripH)
	}
	w.close()
	return w.String()
}

func stripBackground(w *b) {
	w.WriteString(`<defs><linearGradient id="bg" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="` + cBg0 +
		`"/><stop offset="1" stop-color="` + cBg1 + `"/></linearGradient></defs>`)
	w.rect(0, 0, StripW, StripH, 0, "fill", "url(#bg)")
	// a hairline between neighboring dials
	w.rect(StripW-1, 12, 1, StripH-24, 0, "fill", cEdge)
}

// tabs draws the rotate-to-choose dots in the top right corner.
func tabs(w *b, n, sel uint8) {
	if n < 2 {
		return
	}
	x := float64(StripW) - 14 - float64(n-1)*11
	for i := uint8(0); i < n; i++ {
		if i == sel {
			w.rect(x-5+float64(i)*11, 15, 10, 5, 2.5, "fill", cCyan)
		} else {
			w.circle(x+float64(i)*11, 17.5, 2.5, "fill", cDimmer)
		}
	}
}

func value(w *b, s Strip) {
	unknown := s.Offline || s.Unknown
	capColor := cText2
	if unknown {
		capColor = cDim
	}
	c := upper(s.Caption)
	room := 172.0 // the caption shares the top line with a hint
	if s.Hint != "" && s.Tabs < 2 {
		room = 172 - width(upper(s.Hint), 13) - 10
	}
	cs := fit(c, room, 16, 11)
	w.text(14, 24, cs, "start", 600, capColor, clip(c, room, cs))
	tabs(w, s.Tabs, s.Tab)
	val, unit, color := s.Value, s.Unit, levelColor(s.Level, cText)
	if s.Accent == Cyan && s.Level == Nominal {
		color = cCyan
	}
	if unknown || val == "" {
		val, unit, color = "—", "", cDimmer
	}
	us := 18.0
	uw := 0.0
	if unit != "" {
		uw = width(unit, us) + 5
	}
	vs := fit(val, 172-uw, 42, 20)
	w.text(14, 66, vs, "start", 600, color, val)
	if unit != "" {
		uy := 66.0
		if unit == "°" {
			uy -= vs * 0.42
		}
		w.text(14+width(val, vs)+5, uy, us, "start", 500, cText2, unit)
	}
	switch {
	case unknown:
	case s.Tape >= 0:
		// a moving scale: ticks slide as the value changes, the cyan mark
		// stays in the middle
		off := float64(s.Tape)
		for x := -off; x < StripW; x += TapeStep {
			if x < 6 || x > StripW-6 {
				continue
			}
			w.rect(x-1, 82, 2, 12, 1, "fill", cDim)
			if hx := x + TapeStep/2; hx < StripW-6 {
				w.rect(hx-1, 87, 2, 7, 1, "fill", cDimmer)
			}
		}
		w.path("M100 78l-6-7h12z", "fill", cCyan)
		w.rect(99, 80, 2, 16, 1, "fill", cCyan)
	case s.Ratio >= 0:
		p := math.Min(float64(s.Ratio)/1000, 1)
		fill := levelColor(s.Level, "#dbe4f2")
		if s.Accent == Cyan && s.Level == Nominal {
			fill = cCyan
		}
		w.rect(14, 80, 172, 8, 4, "fill", cTrack)
		if p > 0 {
			w.rect(14, 80, math.Max(172*p, 8), 8, 4, "fill", fill)
		}
	}
	if s.Hint != "" && s.Tabs < 2 {
		w.text(186, 24, 13, "end", 600, cText2, clip(upper(s.Hint), 116, 13))
	}
}

func systems(w *b, s Strip) {
	unknown := s.Offline || s.Unknown
	colW := float64(StripW-12) / 3
	for i, it := range s.Items {
		x := 6 + colW*float64(i)
		cx := x + colW/2
		if int(s.Sel) == i && !s.Offline {
			w.rect(x+2, 6, colW-4, StripH-12, 10, "fill", cCyan, "fill-opacity", ".08", "stroke", cCyan, "stroke-width", "2")
		}
		labelColor := cText
		if unknown {
			labelColor = cDim
		}
		w.text(cx, 36, fit(it.Label, colW-12, 20, 12), "middle", 700, labelColor, upper(it.Label))
		bx, bw := x+12, colW-24
		state, word, wc := it.State, "", cDim
		if unknown {
			state = -1
		}
		switch state {
		case 1:
			w.rect(bx-3, 50, bw+6, 14, 7, "fill", cGreen, "opacity", ".18")
			w.rect(bx, 53, bw, 8, 4, "fill", cGreen)
			word, wc = "ON", cGreen
		case 0:
			w.rect(bx, 53, bw, 8, 4, "fill", cTrack)
			word = "OFF"
		default:
			w.rect(bx+1, 53, bw-2, 8, 4, "fill", "none", "stroke", cDimmer, "stroke-width", "1.5", "stroke-dasharray", "5 4")
			word = "—"
		}
		w.text(cx, 84, 15, "middle", 600, wc, word)
	}
}

func choice(w *b, s Strip) {
	unknown := s.Offline || s.Unknown
	c := upper(s.Caption)
	w.text(14, 24, 15, "start", 600, cText2, clip(c, 120, 15))
	tabs(w, s.Tabs, s.Tab)
	prev, cur, next := s.Items[0], s.Items[1], s.Items[2]
	side := func(x float64, it Item, anchor string) {
		if it.Label == "" {
			return
		}
		col := cDim
		if it.Mark {
			col = cCyan
		}
		w.text(x, 58, 12, anchor, 600, col, clip(upper(it.Label), 44, 12))
	}
	side(10, prev, "start")
	side(190, next, "end")
	color := cText
	if unknown {
		color = cDim
	} else if cur.Mark {
		color = cCyan
	}
	l := upper(cur.Label)
	size := fit(l, 84, 28, 14)
	w.text(100, 58+size*0.36-4, size, "middle", 700, color, l)
	switch {
	case unknown:
	case cur.Mark:
		w.rect(64, 78, 72, 6, 3, "fill", cCyan)
	default:
		w.text(100, 88, 12, "middle", 600, cText2, upper(s.Hint))
	}
}

// stepStrip is a dial that presses as it turns (the Camera dial): what it
// does in the middle, the two ways it turns at the sides (the way it just
// turned lights), what a push does at the bottom.
func stepStrip(w *b, s Strip) {
	c := upper(s.Caption)
	w.text(14, 24, fit(c, 120, 16, 11), "start", 600, cText2, clip(c, 128, 16))
	tabs(w, s.Tabs, s.Tab)
	side := func(dir int8, it Item) {
		lit := s.Step == dir && !s.Offline
		col, fill := cText2, cTrack
		if lit {
			col, fill = "#04070d", cCyan
		}
		x := 10.0
		chev := "M30 46l-9 9 9 9"
		if dir > 0 {
			x = 106
			chev = "M170 46l9 9-9 9"
		}
		w.rect(x, 38, 84, 34, 9, "fill", fill)
		w.path(chev, "fill", "none", "stroke", col, "stroke-width", "3.5", "stroke-linecap", "round", "stroke-linejoin", "round")
		tx, anchor := x+30, "start"
		if dir > 0 {
			tx, anchor = x+54, "end"
		}
		l := upper(it.Label)
		w.text(tx, 61, fit(l, 46, 17, 11), anchor, 700, col, l)
	}
	side(-1, s.Items[0])
	side(1, s.Items[2])
	hint, hc := upper(s.Hint), cDim
	if s.Items[1].Mark {
		hint, hc = upper(s.Items[1].Label), cCyan
	}
	w.text(100, 92, fit(hint, 172, 13, 10), "middle", 600, hc, hint)
}
