package winui

import (
	"fmt"
	"math"
	"strconv"
)

// The window's retained widgets: each rebuild lists them with their place, a
// signature of how they look, and what they do. Comparing signatures with
// the last rebuild is how the window knows what to repaint.

type widget struct {
	key       string
	r, clip   rect
	layer     int
	sig       string
	draw      func(c *canvas)
	click     func()
	focusable bool
	tip       string
	block     bool   // stops the mouse reaching what's underneath
	drag      bool   // a scroll bar thumb
	area      string // the scroll area it's in (the wheel scrolls it)
}

// area is a scroll area: what shows, and how tall its content is.
type area struct {
	view    rect
	content int32
}

func (a *area) thumbLen() int32 {
	if a.content <= 0 {
		return a.view.h()
	}
	return max(a.view.h()*a.view.h()/a.content, a.view.h()/8)
}

// popup is an open drop-down list.
type popup struct {
	key    string
	box    rect
	items  []string
	hi     int
	onPick func(int)
	w      *Window
}

func (p *popup) pick(i int) {
	w := p.w
	w.popup = nil
	if i >= 0 && i < len(p.items) && p.onPick != nil {
		p.onPick(i)
	}
	w.focus = p.key
	w.rebuild()
}

type builder struct {
	w        *Window
	c        *canvas
	list     []*widget
	edits    []editSpec
	layer    int
	clip     rect
	area     string
	keys     map[string]int
	areaClip rect // the clip before the scroll area began
}

func newBuilder(w *Window) *builder {
	return &builder{w: w, c: w.cv, clip: rect{0, 0, w.cw, w.ch}, keys: map[string]int{}}
}

func (b *builder) px(v float64) int32 { return b.w.px(v) }

func (b *builder) add(wd *widget) *widget {
	if n := b.keys[wd.key]; n > 0 {
		b.keys[wd.key] = n + 1
		wd.key += "#" + strconv.Itoa(n)
	} else {
		b.keys[wd.key] = 1
	}
	wd.layer = b.layer
	if wd.clip.empty() {
		wd.clip = b.clip
	}
	if wd.area == "" {
		wd.area = b.area
	}
	b.list = append(b.list, wd)
	return wd
}

// state is how a widget is being used: hovered, pressed, keyboard-focused.
func (b *builder) state(key string) (hover, press, focus bool) {
	w := b.w
	return w.hover == key, w.press == key && w.hover == key, w.focus == key && w.focusShown
}

func (b *builder) sig(key string, parts ...any) string {
	h, p, f := b.state(key)
	return fmt.Sprint(parts...) + fmt.Sprint(h, p, f, b.w.busy[key], b.w.scale)
}

// paint adds a picture that doesn't take input.
func (b *builder) paint(key string, r rect, sig string, draw func(c *canvas)) {
	b.add(&widget{key: key, r: r, sig: sig, draw: draw})
}

// label is one line of text.
func (b *builder) label(key string, r rect, s string, f font, col uint32, align uintptr) {
	if s == "" {
		return
	}
	b.paint(key, r, fmt.Sprint(s, f, col, align), func(c *canvas) { c.text(s, f, col, r, align) })
}

func (b *builder) focusRing(c *canvas, r rect, radius float64) {
	o := c.px(3)
	c.strokeRound(rect{r.L - o, r.T - o, r.R + o, r.B + o}, radius+3, 2, colAccent)
}

// Button kinds.
const (
	kPrimary = iota
	kSecondary
	kQuiet
	kDanger
	kNav    // the header's
	kActive // a header button whose sheet is open
	kChip
)

var fontButton = font{fSC600, 15, 0.2}
var fontButtonSm = font{fSC600, 14, 0.2}

// buttonWidth is the width a button needs for its label and icon.
func (b *builder) buttonWidth(label, ic string, f font) int32 {
	tw, _ := b.c.measure(label, f)
	w := tw + b.px(32)
	if ic != "" {
		w += b.px(26)
	}
	if label == "" {
		w = b.px(36)
	}
	return w
}

func (b *builder) button(key string, r rect, label, ic string, kind int, f font, click func()) {
	disabled := click == nil
	busy := b.w.busy[key]
	b.add(&widget{key: key, r: r, focusable: !disabled, click: click,
		sig: b.sig(key, label, ic, kind, f, disabled),
		draw: func(c *canvas) {
			hover, press, focus := b.state(key)
			if disabled || busy {
				hover, press = false, false
			}
			var bg, border, fg uint32
			radius := 10.0
			switch kind {
			case kPrimary:
				bg, fg = colAccent, colInk
				if hover {
					bg = colAccentHi
				}
				if press {
					bg = 0xFF22B8D4
				}
			case kSecondary:
				bg, border, fg = 0x0FFFFFFF, colLine2, colText
				if hover {
					bg = 0x1CFFFFFF
				}
				if press {
					bg = 0x10FFFFFF
				}
			case kQuiet, kNav:
				fg = colText2
				if hover {
					bg, fg = 0x0DFFFFFF, colText
				}
				if press {
					bg = 0x08FFFFFF
				}
			case kActive:
				bg, fg = alpha(colAccent, .12), colAccent
			case kDanger:
				border, fg = alpha(colDanger, .55), colDanger
				if hover {
					bg = alpha(colDanger, .14)
				}
			case kChip:
				border, fg = alpha(colAccent, .5), colAccent
				radius = float64(r.h()) / 2 / c.scale
				if hover {
					bg = alpha(colAccent, .1)
				}
			}
			if disabled {
				fg = alpha(fg, .45)
				bg = alpha(bg, .45)
			}
			c.round(r, radius, bg, border)
			if focus {
				b.focusRing(c, r, radius)
			}
			tw, _ := c.measure(label, f)
			isz := c.px(18)
			if f.size < 15 {
				isz = c.px(16)
			}
			total := tw
			if ic != "" || busy {
				total += isz + c.px(8)
			}
			if label == "" {
				total = isz
			}
			x := r.L + (r.w()-total)/2
			cy := r.T + r.h()/2
			if busy {
				c.spinner(float64(x)+float64(isz)/2, float64(cy), float64(isz)/2-1, fg, b.w.spinPhase())
				x += isz + c.px(8)
			} else if ic != "" {
				c.icon(ic, rect{x, cy - isz/2, x + isz, cy - isz/2 + isz}, fg, 1.8)
				x += isz + c.px(8)
			}
			if label != "" {
				c.text(label, f, fg, rect{x, r.T, x + tw + c.px(2), r.B}, dtLeft)
			}
		}})
}

// iconButton is a square button with an icon and a tooltip.
func (b *builder) iconButton(key string, r rect, ic, tip string, danger bool, click func()) {
	b.add(&widget{key: key, r: r, focusable: true, click: click, tip: tip,
		sig: b.sig(key, ic, tip, danger),
		draw: func(c *canvas) {
			hover, press, focus := b.state(key)
			fg := colText2
			var bg uint32
			if hover {
				bg, fg = 0x12FFFFFF, colText
				if danger {
					bg, fg = alpha(colDanger, .14), colDanger
				}
			}
			if press {
				bg = 0x08FFFFFF
			}
			c.round(r, 9, bg, 0)
			if focus {
				b.focusRing(c, r, 9)
			}
			s := c.px(18)
			x, y := r.L+(r.w()-s)/2, r.T+(r.h()-s)/2
			if b.w.busy[key] {
				c.spinner(float64(x+s/2), float64(y+s/2), float64(s)/2-1, fg, b.w.spinPhase())
				return
			}
			c.icon(ic, rect{x, y, x + s, y + s}, fg, 1.8)
		}})
}

// toggle is an on/off switch.
func (b *builder) toggle(key string, r rect, on bool, label string, click func()) {
	b.add(&widget{key: key, r: r, focusable: true, click: click, tip: "",
		sig: b.sig(key, on, label),
		draw: func(c *canvas) {
			hover, _, focus := b.state(key)
			tw, th := c.px(44), c.px(24)
			tr := rect{r.R - tw, r.T + (r.h()-th)/2, r.R, r.T + (r.h()-th)/2 + th}
			track, border, knob := uint32(0x14FFFFFF), colLine2, colText2
			if on {
				track, border, knob = colAccent, 0, colInk
			}
			if hover && !on {
				track = 0x22FFFFFF
			}
			c.round(tr, float64(th)/2/c.scale, track, border)
			if focus {
				b.focusRing(c, tr, float64(th)/2/c.scale)
			}
			kr := float64(th)/2 - float64(c.px(4))
			cx := float64(tr.L) + float64(th)/2
			if on {
				cx = float64(tr.R) - float64(th)/2
			}
			c.circle(cx, float64(tr.T)+float64(th)/2, kr, knob, 0, 0)
		}})
}

// field is a text field: the box drawn here, a real EDIT control inside it.
func (b *builder) field(key string, r rect, text string, password bool, limit int, f font, onEnter func()) {
	b.add(&widget{key: key, r: r, focusable: true, click: func() { b.w.setFocus(key, false) },
		sig: b.sig(key, "field", b.w.focus == key),
		draw: func(c *canvas) {
			border := colLine2
			if b.w.focus == key {
				border = alpha(colAccent, .8)
			}
			c.round(r, 9, colField, border)
		}})
	b.edits = append(b.edits, editSpec{key: key, r: r, clip: b.clip, layer: b.layer, text: text, password: password, limit: limit, f: f, onEnter: onEnter})
}

// dropdown shows the chosen item; a click opens the list below it.
func (b *builder) dropdown(key string, r rect, items []string, sel int, onPick func(int)) {
	val := ""
	if sel >= 0 && sel < len(items) {
		val = items[sel]
	}
	open := b.w.popup != nil && b.w.popup.key == key
	b.add(&widget{key: key, r: r, focusable: true,
		click: func() {
			w := b.w
			if open {
				w.popup = nil
				return
			}
			ih := w.px(36)
			h := ih*int32(len(items)) + w.px(8)
			box := rect{r.L, r.B + w.px(4), r.R, r.B + w.px(4) + h}
			if box.B > w.ch-w.px(8) {
				box = rect{r.L, r.T - w.px(4) - h, r.R, r.T - w.px(4)}
			}
			w.popup = &popup{key: key, box: box, items: items, hi: max(sel, 0), onPick: onPick, w: w}
		},
		sig: b.sig(key, items, sel, open),
		draw: func(c *canvas) {
			hover, _, focus := b.state(key)
			bg := uint32(0x0AFFFFFF)
			if hover || open {
				bg = 0x14FFFFFF
			}
			c.round(r, 9, bg, colLine2)
			if focus {
				b.focusRing(c, r, 9)
			}
			s := c.px(16)
			c.text(val, font{fSC500, 15, 0}, colText, rect{r.L + c.px(12), r.T, r.R - s - c.px(16), r.B}, dtLeft)
			ic := "chevron-down"
			c.icon(ic, rect{r.R - s - c.px(10), r.T + (r.h()-s)/2, r.R - c.px(10), r.T + (r.h()-s)/2 + s}, colText2, 2.4)
		}})
}

// popupLayer draws the open drop-down list on top of everything.
func (b *builder) popupLayer() {
	p := b.w.popup
	if p == nil {
		return
	}
	w := b.w
	b.layer, b.clip, b.area = 3, rect{0, 0, w.cw, w.ch}, ""
	b.add(&widget{key: "popup.back", r: b.clip, block: true, click: func() { w.popup = nil }})
	b.paint("popup.box", p.box, fmt.Sprint(p.box), func(c *canvas) {
		c.round(p.box.inset(-c.px(1), -c.px(1)).moved(0, c.px(4)), 12, 0x55000000, 0)
		c.round(p.box, 11, colPanel2, colLine2)
	})
	ih := w.px(36)
	for i, it := range p.items {
		i, it := i, it
		r := rect{p.box.L + w.px(4), p.box.T + w.px(4) + ih*int32(i), p.box.R - w.px(4), p.box.T + w.px(4) + ih*int32(i+1)}
		key := "popup." + strconv.Itoa(i)
		b.add(&widget{key: key, r: r, click: func() { p.pick(i) },
			sig: b.sig(key, it, p.hi == i),
			draw: func(c *canvas) {
				hover, _, _ := b.state(key)
				if hover || p.hi == i {
					c.round(r, 8, 0x14FFFFFF, 0)
				}
				c.text(it, font{fSC500, 15, 0}, colText, r.inset(c.px(10), 0), dtLeft)
			}})
	}
}

// scrollArea starts laying out a scroll area: widgets added until endArea
// are offset by its scroll and clipped to view. It returns the y the
// content starts at.
func (b *builder) scrollArea(key string, view rect) int32 {
	b.area = key
	b.areaClip, b.clip = b.clip, view
	b.w.areas[key] = &area{view: view}
	return view.T - b.w.scroll[key]
}

// endArea records the content's height and adds the scroll bar.
func (b *builder) endArea(key string, contentH int32) {
	w := b.w
	a := w.areas[key]
	a.content = contentH
	if s := w.scroll[key]; s > max(0, contentH-a.view.h()) {
		w.scroll[key] = max(0, contentH-a.view.h())
	}
	b.area = ""
	b.clip = b.areaClip
	if contentH <= a.view.h() {
		return
	}
	view := a.view
	tl := a.thumbLen()
	y := view.T + int32(float64(view.h()-tl)*float64(w.scroll[key])/float64(contentH-view.h()))
	bw := w.px(6)
	r := rect{view.R - bw - w.px(3), y, view.R - w.px(3), y + tl}
	hit := rect{view.R - w.px(14), y, view.R, y + tl}
	k := "sb." + key
	b.add(&widget{key: k, r: hit, clip: view, area: key, drag: true,
		sig: b.sig(k, r, w.drag != nil && w.drag.area == key),
		draw: func(c *canvas) {
			hover, _, _ := b.state(k)
			col := uint32(0x33AEBCD3)
			if hover || (w.drag != nil && w.drag.area == key) {
				col = 0x66AEBCD3
			}
			c.round(r, 3, col, 0)
		}})
}

// card is a panel.
func (b *builder) card(key string, r rect) {
	b.paint(key, r, fmt.Sprint("card", r), func(c *canvas) { c.round(r, 16, colPanel, colLine) })
}

// heading is a card's small uppercase title.
var fontHeading = font{fSC600, 13, 2}

func upper(s string) string {
	out := []rune(s)
	for i, r := range out {
		switch {
		case r >= 'a' && r <= 'z':
			out[i] = r - 32
		case r >= 'à' && r <= 'þ' && r != '÷':
			out[i] = r - 32
		case r == 'ß':
			out[i] = r
		}
	}
	return string(out)
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
