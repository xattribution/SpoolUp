// Package render draws SpoolUp's Stream Deck keys and touch-strip segments as
// SVG. There is one design: a dark key, one large line icon, one short label,
// and state told by color and form (a lit bar, a dashed bar, a moving
// segment, a hatched face) rather than by small chips that can't be read at
// 72 px.
//
// The Stream Deck app renders SVG with a Tiny-1.2-class renderer, so the
// output keeps to what that renders the same everywhere: rect, circle, path,
// text, linear and radial gradients, opacity and dash arrays. No CSS, no
// filters, no clip paths, masks or patterns, no SMIL; anything that moves is
// redrawn by the plugin a frame at a time. Text uses Bahnschrift, the DIN-like
// face every Windows 10 and 11 PC has, so nothing has to be embedded.
//
// A Face is a comparable value: equal faces draw equal SVG, which is what
// lets the plugin skip repaints and cache the strings.
package render

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// The Meridian palette (deck/css/base.css), tuned for a small emissive key.
const (
	cBg0     = "#0c1626" // key face, top
	cBg1     = "#04070d" // key face, bottom
	cEdge    = "#1c2a40" // the faint inner frame
	cText    = "#f2f6fc"
	cText2   = "#aab8cf"
	cDim     = "#5f6f88"
	cDimmer  = "#34425a"
	cTrack   = "#16223a"
	cGreen   = "#3ee08f"
	cCyan    = "#38e1ff"
	cAmber   = "#ffb340"
	cRed     = "#ff4d5e"
	cInfo    = "#8fb4ff"
	cIconOn  = "#f4f8ff"
	cIconOff = "#56667f"

	// Bahnschrift is on every Windows 10 (1709+) and 11 PC; Qt and browsers
	// fall back to their sans-serif without it.
	font = "Bahnschrift"
)

// Accent is the color a lit key uses.
type Accent uint8

const (
	Green Accent = iota // a system that is on and nominal
	Cyan                // a mode, a selection, quantum, following
	Amber               // caution, in transition
	Red                 // warning
	Blue                // information
)

func (a Accent) color() string {
	switch a {
	case Cyan:
		return cCyan
	case Amber:
		return cAmber
	case Red:
		return cRed
	case Blue:
		return cInfo
	}
	return cGreen
}

// b is a tiny SVG writer: numbers come out short, and every text is escaped.
type b struct{ strings.Builder }

func num(v float64) string {
	if v == float64(int64(v)) {
		return strconv.FormatInt(int64(v), 10)
	}
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

func esc(s string) string {
	if !strings.ContainsAny(s, `<>&"'`) {
		return s
	}
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return r.Replace(s)
}

func (w *b) open(width, height int) {
	w.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="`)
	w.WriteString(strconv.Itoa(width))
	w.WriteString(`" height="`)
	w.WriteString(strconv.Itoa(height))
	w.WriteString(`" viewBox="0 0 `)
	w.WriteString(strconv.Itoa(width))
	w.WriteString(" ")
	w.WriteString(strconv.Itoa(height))
	w.WriteString(`">`)
}

func (w *b) close() { w.WriteString("</svg>") }

// attrs writes ` k="v"` pairs.
func (w *b) attrs(kv ...string) {
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] == "" {
			continue
		}
		w.WriteString(" ")
		w.WriteString(kv[i])
		w.WriteString(`="`)
		w.WriteString(kv[i+1])
		w.WriteString(`"`)
	}
}

func (w *b) rect(x, y, width, height, rx float64, kv ...string) {
	w.WriteString("<rect")
	w.attrs("x", num(x), "y", num(y), "width", num(width), "height", num(height))
	if rx > 0 {
		w.attrs("rx", num(rx))
	}
	w.attrs(kv...)
	w.WriteString("/>")
}

func (w *b) circle(cx, cy, r float64, kv ...string) {
	w.WriteString("<circle")
	w.attrs("cx", num(cx), "cy", num(cy), "r", num(r))
	w.attrs(kv...)
	w.WriteString("/>")
}

func (w *b) path(d string, kv ...string) {
	w.WriteString(`<path d="`)
	w.WriteString(d)
	w.WriteString(`"`)
	w.attrs(kv...)
	w.WriteString("/>")
}

// text writes one line. anchor is start, middle or end; weight 400–700.
func (w *b) text(x, y, size float64, anchor string, weight int, color, s string, kv ...string) {
	w.WriteString("<text")
	w.attrs("x", num(x), "y", num(y), "font-family", font, "font-size", num(size),
		"font-weight", strconv.Itoa(weight), "fill", color)
	if anchor != "start" {
		w.attrs("text-anchor", anchor)
	}
	w.attrs(kv...)
	w.WriteString(">")
	w.WriteString(esc(s))
	w.WriteString("</text>")
}

// ---------- text measuring ----------

// advance is Bahnschrift SemiBold's advance width per character in em,
// close enough to center and fit text without a font engine. Unknown
// characters count as a wide capital so estimates err on the safe side.
func advance(r rune) float64 {
	switch {
	case r == ' ':
		return 0.24
	case r >= '0' && r <= '9':
		if r == '1' {
			return 0.42
		}
		return 0.55
	case strings.ContainsRune("Iil|!.,:;'`", r):
		return 0.25
	case strings.ContainsRune("fjrt()[]/-–−·", r):
		return 0.36
	case strings.ContainsRune("MWmw@%", r):
		return 0.82
	case r >= 'A' && r <= 'Z', strings.ContainsRune("ÀÁÂÄÇÈÉÊËÌÍÎÏÑÒÓÔÖÙÚÛÜ", r):
		return 0.6
	case r >= 'a' && r <= 'z', strings.ContainsRune("àáâäçèéêëìíîïñòóôöùúûüß", r):
		return 0.51
	case r < 128:
		return 0.55
	}
	return 0.66
}

// width estimates the drawn width of s at size.
func width(s string, size float64) float64 {
	var em float64
	for _, r := range s {
		em += advance(r)
	}
	return em * size
}

// fit returns the largest size from max down to min at which s fits in w.
func fit(s string, w, max, min float64) float64 {
	em := width(s, 1)
	if em == 0 {
		return max
	}
	size := w / em
	if size > max {
		return max
	}
	if size < min {
		return min
	}
	return size
}

// clip shortens s with an ellipsis until it fits w at size.
func clip(s string, w, size float64) string {
	if width(s, size) <= w {
		return s
	}
	rs := []rune(s)
	for len(rs) > 1 {
		rs = rs[:len(rs)-1]
		t := strings.TrimRight(string(rs), " ") + "…"
		if width(t, size) <= w {
			return t
		}
	}
	return string(rs)
}

// wrap breaks s into at most n lines that fit w at size, the last one
// clipped. It reports false when the words had to be clipped.
func wrap(s string, w, size float64, n int) ([]string, bool) {
	words := strings.Fields(s)
	var lines []string
	cur := ""
	for i, wd := range words {
		try := wd
		if cur != "" {
			try = cur + " " + wd
		}
		if width(try, size) <= w || cur == "" {
			if cur == "" && width(wd, size) > w {
				// a single word wider than the line
				if len(lines) == n-1 {
					lines = append(lines, clip(strings.Join(words[i:], " "), w, size))
					return lines, false
				}
				lines = append(lines, clip(wd, w, size))
				return lines, false
			}
			cur = try
			continue
		}
		lines = append(lines, cur)
		if len(lines) == n-1 {
			rest := strings.Join(words[i:], " ")
			lines = append(lines, clip(rest, w, size))
			return lines, width(rest, size) <= w
		}
		cur = wd
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines, true
}

// wrapFit picks the largest size from max to min (in steps of 1) at which s
// wraps into n lines without clipping.
func wrapFit(s string, w, max, min float64, n int) ([]string, float64) {
	for size := max; size >= min; size-- {
		if lines, ok := wrap(s, w, size, n); ok {
			return lines, size
		}
	}
	lines, _ := wrap(s, w, min, n)
	return lines, min
}

// upper is strings.ToUpper with ß kept (its capital is two letters wide and
// rarely what a label wants).
func upper(s string) string {
	if !strings.ContainsRune(s, 'ß') {
		return strings.ToUpper(s)
	}
	var out strings.Builder
	for _, r := range s {
		if r == 'ß' {
			out.WriteRune(r)
			continue
		}
		out.WriteString(strings.ToUpper(string(r)))
	}
	return out.String()
}

func runes(s string) int { return utf8.RuneCountInString(s) }
