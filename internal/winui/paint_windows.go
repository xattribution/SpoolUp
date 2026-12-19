package winui

import (
	"io/fs"
	"math"
	"sync"
	"syscall"
	"unsafe"

	spoolup "spoolup"
	"spoolup/internal/qr"
)

// Drawing: shapes, gradients and icons through GDI+ (anti-aliased, with
// alpha), text through GDI with ClearType and the Saira fonts loaded as
// private fonts, all into a memory bitmap the window copies to the screen in
// one go, so nothing flickers.

// Colors are 0xAARRGGBB.
const (
	colBg       = uint32(0xFF04070D)
	colBgTop    = uint32(0xFF0D1A2E)
	colPanel    = uint32(0x9E111B2D) // rgba(17,27,45,.62)
	colPanel2   = uint32(0xFF111C2F)
	colSheet    = uint32(0xFF0A1220)
	colLine     = uint32(0x2194BAFF) // rgba(148,186,255,.13)
	colLine2    = uint32(0x3D94BAFF) // rgba(148,186,255,.24)
	colText     = uint32(0xFFFFFFFF)
	colText2    = uint32(0xFFAEBCD3)
	colDim      = uint32(0xFF6F7F98)
	colAccent   = uint32(0xFF38E1FF)
	colAccentHi = uint32(0xFF6FEAFF)
	colInk      = uint32(0xFF021018)
	colOK       = uint32(0xFF3EE08F)
	colCaution  = uint32(0xFFFFB23E)
	colDanger   = uint32(0xFFFF4757)
	colInfo     = uint32(0xFF8FB4FF)
	colField    = uint32(0xFF070C17) // an edit field's fill; opaque, so the edit control can match it
	colScrim    = uint32(0xB3020408)
	colQRLight  = uint32(0xFFFFFFFF)
	colQRDark   = uint32(0xFF04070D)
)

func alpha(c uint32, a float64) uint32 {
	return uint32(math.Round(float64(c>>24)*a))<<24 | c&0xFFFFFF
}

// colorref turns 0xAARRGGBB into GDI's 0x00BBGGRR.
func colorref(c uint32) uintptr {
	return uintptr((c>>16)&0xFF | c&0xFF00 | (c&0xFF)<<16)
}

// Faces.
const (
	fSC500 = iota // Saira SemiCondensed Medium: most text
	fSC600        // Saira SemiCondensed SemiBold: titles, labels, buttons
	fS600         // Saira SemiBold: the name, numbers, the state line
	fS500         // Saira Medium
	fMono         // the pair address and the log
)

var faceNames = [...][2]string{
	{"Saira SemiCondensed Medium", "Segoe UI"},
	{"Saira SemiCondensed SemiBold", "Segoe UI Semibold"},
	{"Saira SemiBold", "Segoe UI Semibold"},
	{"Saira Medium", "Segoe UI"},
	{"Cascadia Mono", "Consolas"},
}

// font is a face at a size, in DIPs, with extra space between letters.
type font struct {
	face    int
	size    float64
	spacing float64
}

var (
	fontsOnce sync.Once
	fontsOK   bool
	fontData  [][]byte // kept alive for the process: GDI reads it
	gdipOnce  sync.Once
	gdipOK    bool
	gdipToken uintptr
)

// loadFonts adds the embedded Saira fonts as private fonts of this process.
func loadFonts() bool {
	fontsOnce.Do(func() {
		files, _ := fs.Glob(spoolup.Desktop(), "assets/fonts/*.ttf")
		n := 0
		for _, f := range files {
			b, err := fs.ReadFile(spoolup.Desktop(), f)
			if err != nil || len(b) == 0 {
				continue
			}
			var count uint32
			h, _, _ := pAddFontMemResourceEx.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0, uintptr(unsafe.Pointer(&count)))
			if h != 0 {
				fontData = append(fontData, b)
				n++
			}
		}
		fontsOK = n == 4
	})
	return fontsOK
}

func startGDIPlus() bool {
	gdipOnce.Do(func() {
		in := gdiplusStartupInput{Version: 1}
		r, _, _ := pGdiplusStartup.Call(uintptr(unsafe.Pointer(&gdipToken)), uintptr(unsafe.Pointer(&in)), 0)
		gdipOK = r == 0
	})
	return gdipOK
}

func f32(v float64) uintptr { return uintptr(math.Float32bits(float32(v))) }

// canvas draws into the back buffer at the window's scale.
type canvas struct {
	dc     uintptr
	g      uintptr // GDI+ graphics, made per paint
	scale  float64
	fonts  map[[2]int]uintptr // face, pixel height → HFONT
	saira  bool
	inGDI  bool
	clip   rect
	qrMemo struct {
		text string
		code *qr.Code
	}
}

func newCanvas() *canvas {
	return &canvas{fonts: map[[2]int]uintptr{}, saira: loadFonts()}
}

func (c *canvas) px(v float64) int32 { return int32(math.Round(v * c.scale)) }

func (c *canvas) setScale(s float64) {
	if s == c.scale {
		return
	}
	c.scale = s
	for _, f := range c.fonts {
		pDeleteObject.Call(f)
	}
	c.fonts = map[[2]int]uintptr{}
}

func (c *canvas) hfont(f font) uintptr {
	h := int(math.Round(f.size * c.scale))
	key := [2]int{f.face, h}
	if hf, ok := c.fonts[key]; ok {
		return hf
	}
	name := faceNames[f.face][0]
	if !c.saira && f.face != fMono {
		name = faceNames[f.face][1]
	}
	hf, _, _ := pCreateFontW.Call(uintptr(-h), 0, 0, 0, 400, 0, 0, 0, 1, 4, 0, cleartypeQuality, 0, up(utf16p(name)))
	c.fonts[key] = hf
	return hf
}

// begin starts a paint: GDI+ on the back buffer, clipped to clip.
func (c *canvas) begin(clip rect) {
	c.clip = clip
	c.g = 0
	if startGDIPlus() {
		pGdipCreateFromHDC.Call(c.dc, uintptr(unsafe.Pointer(&c.g)))
	}
	if c.g != 0 {
		pGdipSetSmoothingMode.Call(c.g, smoothingAntiAlias)
		pGdipSetPixelOffsetMode.Call(c.g, pixelOffsetHalf)
	}
	pSaveDC.Call(c.dc)
	c.setClip(clip)
}

func (c *canvas) end() {
	if c.g != 0 {
		pGdipDeleteGraphics.Call(c.g)
		c.g = 0
	}
	pRestoreDC.Call(c.dc, ^uintptr(0))
}

// setClip limits drawing (GDI and GDI+) to r within the paint's clip.
func (c *canvas) setClip(r rect) {
	r = r.intersect(c.clip)
	if c.g != 0 {
		pGdipSetClipRectI.Call(c.g, uintptr(r.L), uintptr(r.T), uintptr(r.w()), uintptr(r.h()), combineReplace)
	}
	pRestoreDC.Call(c.dc, ^uintptr(0)) // -1: the last saved state
	pSaveDC.Call(c.dc)
	pIntersectClipRect.Call(c.dc, uintptr(r.L), uintptr(r.T), uintptr(r.R), uintptr(r.B))
}

// gdi switches to GDI drawing: GDI+ must have written everything first.
func (c *canvas) gdi() {
	if c.g != 0 {
		pGdipFlush.Call(c.g, 1)
	}
}

func (c *canvas) brush(col uint32) uintptr {
	var b uintptr
	pGdipCreateSolidFill.Call(uintptr(col), uintptr(unsafe.Pointer(&b)))
	return b
}

func (c *canvas) pen(col uint32, width float64) uintptr {
	var p uintptr
	pGdipCreatePen1.Call(uintptr(col), f32(width), unitPixel, uintptr(unsafe.Pointer(&p)))
	if p != 0 {
		pGdipSetPenLineCap197819.Call(p, lineCapRound, lineCapRound, 0)
		pGdipSetPenLineJoin.Call(p, lineJoinRound)
	}
	return p
}

// path builds a GDI+ path with fn and draws it.
func (c *canvas) path(fn func(p uintptr), fill uint32, stroke uint32, width float64) {
	if c.g == 0 {
		return
	}
	var p uintptr
	pGdipCreatePath.Call(fillModeAlternate, uintptr(unsafe.Pointer(&p)))
	if p == 0 {
		return
	}
	defer pGdipDeletePath.Call(p)
	fn(p)
	if fill>>24 != 0 {
		b := c.brush(fill)
		pGdipFillPath.Call(c.g, b, p)
		pGdipDeleteBrush.Call(b)
	}
	if stroke>>24 != 0 && width > 0 {
		pn := c.pen(stroke, width)
		pGdipDrawPath.Call(c.g, pn, p)
		pGdipDeletePen.Call(pn)
	}
}

func addRound(p uintptr, x, y, w, h, r float64) {
	r = math.Max(0, math.Min(r, math.Min(w, h)/2))
	if r < 0.5 {
		pGdipAddPathLine.Call(p, f32(x), f32(y), f32(x+w), f32(y))
		pGdipAddPathLine.Call(p, f32(x+w), f32(y), f32(x+w), f32(y+h))
		pGdipAddPathLine.Call(p, f32(x+w), f32(y+h), f32(x), f32(y+h))
		pGdipClosePathFigure.Call(p)
		return
	}
	d := 2 * r
	pGdipAddPathArc.Call(p, f32(x), f32(y), f32(d), f32(d), f32(180), f32(90))
	pGdipAddPathArc.Call(p, f32(x+w-d), f32(y), f32(d), f32(d), f32(270), f32(90))
	pGdipAddPathArc.Call(p, f32(x+w-d), f32(y+h-d), f32(d), f32(d), f32(0), f32(90))
	pGdipAddPathArc.Call(p, f32(x), f32(y+h-d), f32(d), f32(d), f32(90), f32(90))
	pGdipClosePathFigure.Call(p)
}

// round fills and outlines a rounded rectangle; radius in DIPs. The outline
// sits inside the edge, on pixel centers, so a 1 px line is sharp.
func (c *canvas) round(r rect, radius float64, fill, stroke uint32) {
	rad := radius * c.scale
	if fill>>24 != 0 {
		c.path(func(p uintptr) { addRound(p, float64(r.L), float64(r.T), float64(r.w()), float64(r.h()), rad) }, fill, 0, 0)
	}
	if stroke>>24 != 0 {
		lw := math.Max(1, math.Round(c.scale))
		o := lw / 2
		c.path(func(p uintptr) {
			addRound(p, float64(r.L)+o, float64(r.T)+o, float64(r.w())-lw, float64(r.h())-lw, rad-o)
		}, 0, stroke, lw)
	}
}

// strokeRound outlines a rounded rectangle with a line of width DIPs.
func (c *canvas) strokeRound(r rect, radius, width float64, col uint32) {
	lw := math.Max(1, math.Round(width*c.scale))
	o := lw / 2
	c.path(func(p uintptr) {
		addRound(p, float64(r.L)+o, float64(r.T)+o, float64(r.w())-lw, float64(r.h())-lw, radius*c.scale-o)
	}, 0, col, lw)
}

func (c *canvas) fill(r rect, col uint32) {
	if c.g == 0 || r.empty() {
		return
	}
	b := c.brush(col)
	pGdipFillRectangle.Call(c.g, b, f32(float64(r.L)), f32(float64(r.T)), f32(float64(r.w())), f32(float64(r.h())))
	pGdipDeleteBrush.Call(b)
}

// vgradient fills r from top to bottom.
func (c *canvas) vgradient(r rect, top, bottom uint32) {
	if c.g == 0 || r.empty() {
		return
	}
	p1 := [2]float32{0, float32(r.T) - 1}
	p2 := [2]float32{0, float32(r.B) + 1}
	var b uintptr
	pGdipCreateLineBrush.Call(uintptr(unsafe.Pointer(&p1)), uintptr(unsafe.Pointer(&p2)), uintptr(top), uintptr(bottom), 0, uintptr(unsafe.Pointer(&b)))
	if b == 0 {
		return
	}
	pGdipFillRectangle.Call(c.g, b, f32(float64(r.L)), f32(float64(r.T)), f32(float64(r.w())), f32(float64(r.h())))
	pGdipDeleteBrush.Call(b)
}

// glow is a soft radial light: center color fading to nothing at radius.
func (c *canvas) glow(cx, cy, rx, ry float64, col uint32) {
	if c.g == 0 {
		return
	}
	var p uintptr
	pGdipCreatePath.Call(fillModeAlternate, uintptr(unsafe.Pointer(&p)))
	if p == 0 {
		return
	}
	defer pGdipDeletePath.Call(p)
	pGdipAddPathEllipse.Call(p, f32(cx-rx), f32(cy-ry), f32(2*rx), f32(2*ry))
	var b uintptr
	pGdipCreatePathGradientFromPath.Call(p, uintptr(unsafe.Pointer(&b)))
	if b == 0 {
		return
	}
	defer pGdipDeleteBrush.Call(b)
	pGdipSetPathGradientCenterColor.Call(b, uintptr(col))
	surround := uint32(col & 0xFFFFFF)
	n := int32(1)
	pGdipSetPathGradientSurround.Call(b, uintptr(unsafe.Pointer(&surround)), uintptr(unsafe.Pointer(&n)))
	pGdipFillPath.Call(c.g, b, p)
}

func (c *canvas) circle(cx, cy, rad float64, fill, stroke uint32, width float64) {
	if c.g == 0 {
		return
	}
	if fill>>24 != 0 {
		b := c.brush(fill)
		pGdipFillEllipse.Call(c.g, b, f32(cx-rad), f32(cy-rad), f32(2*rad), f32(2*rad))
		pGdipDeleteBrush.Call(b)
	}
	if stroke>>24 != 0 && width > 0 {
		pn := c.pen(stroke, width)
		r := rad - width/2
		pGdipDrawEllipse.Call(c.g, pn, f32(cx-r), f32(cy-r), f32(2*r), f32(2*r))
		pGdipDeletePen.Call(pn)
	}
}

func (c *canvas) line(x1, y1, x2, y2, width float64, col uint32) {
	if c.g == 0 {
		return
	}
	pn := c.pen(col, width)
	pGdipDrawLine.Call(c.g, pn, f32(x1), f32(y1), f32(x2), f32(y2))
	pGdipDeletePen.Call(pn)
}

func (c *canvas) arc(cx, cy, rad, start, sweep, width float64, col uint32) {
	if c.g == 0 {
		return
	}
	pn := c.pen(col, width)
	pGdipDrawArc.Call(c.g, pn, f32(cx-rad), f32(cy-rad), f32(2*rad), f32(2*rad), f32(start), f32(sweep))
	pGdipDeletePen.Call(pn)
}

// hline is a crisp one-pixel line across r's top.
func (c *canvas) hline(x1, x2, y int32, col uint32) {
	c.fill(rect{x1, y, x2, y + max(1, c.px(1))}, col)
}

// icon draws a named line icon into a square box with a stroke of width
// DIPs (scaled to the box as the icon's own grid is).
func (c *canvas) icon(name string, box rect, col uint32, width float64) {
	ic := icon(name)
	if ic == nil || c.g == 0 {
		return
	}
	k := float64(box.w()) / ic.Size
	ox, oy := float64(box.L), float64(box.T)
	sw := width * c.scale
	for _, sh := range ic.Shapes {
		segs := sh.Segs
		build := func(p uintptr) {
			var cur pt
			for _, s := range segs {
				switch s.Op {
				case 'M':
					pGdipStartPathFigure.Call(p)
					cur = s.P[0]
				case 'L':
					pGdipAddPathLine.Call(p, f32(ox+cur.X*k), f32(oy+cur.Y*k), f32(ox+s.P[0].X*k), f32(oy+s.P[0].Y*k))
					cur = s.P[0]
				case 'C':
					pGdipAddPathBezier.Call(p, f32(ox+cur.X*k), f32(oy+cur.Y*k),
						f32(ox+s.P[0].X*k), f32(oy+s.P[0].Y*k), f32(ox+s.P[1].X*k), f32(oy+s.P[1].Y*k),
						f32(ox+s.P[2].X*k), f32(oy+s.P[2].Y*k))
					cur = s.P[2]
				case 'Z':
					pGdipClosePathFigure.Call(p)
				}
			}
		}
		a := alpha(col, sh.Alpha)
		if sh.Fill {
			c.path(build, a, 0, 0)
		}
		if sh.Stroke {
			c.path(build, 0, a, sw)
		}
	}
}

// mark draws the SpoolUp mark (assets/icon/spoolup.svg without its tile)
// centered in box.
func (c *canvas) mark(box rect, ring uint32) {
	// The mark spans 40..216 of the icon's 256 grid.
	k := float64(box.w()) / 176
	x0, y0 := float64(box.L)-40*k, float64(box.T)-40*k
	// The ring: the arc from (205.7,121.2) round to (134.8,50.3), radius 78
	// about (128,128): from 354.9° clockwise through 270+ to 275°.
	cx, cy := x0+128*k, y0+128*k
	c.arc(cx, cy, 78*k, -5.0, 280-0.0, 30*k, ring)
	c.circle(x0+183.15*k, y0+72.85*k, 14*k, colText, 0, 0)
	c.circle(cx, cy, 27*k, 0, colText, 16*k)
}

// text draws one line in r: vertically centered, cut with an ellipsis. The
// horizontal place is worked out here rather than by DrawText, which counts
// the letter spacing after the last letter too and so centers off.
func (c *canvas) text(s string, f font, col uint32, r rect, flags uintptr) {
	if s == "" || r.empty() {
		return
	}
	tw, _ := c.measure(s, f)
	sp := c.px(f.spacing)
	if tw-sp <= r.w() && flags&0x4000 == 0 {
		x := r.L
		switch {
		case flags&dtCenter != 0:
			x = r.L + (r.w()-(tw-sp))/2
		case flags&dtRight != 0:
			x = r.R - (tw - sp)
		}
		r = rect{x, r.T, x + tw + c.px(2), r.B}
		flags &^= dtCenter | dtRight
	}
	c.gdi()
	hf := c.hfont(f)
	old, _, _ := pSelectObject.Call(c.dc, hf)
	pSetBkMode.Call(c.dc, transparentBk)
	pSetTextColor.Call(c.dc, colorref(col))
	pSetTextCharacterExtra.Call(c.dc, uintptr(sp))
	u, _ := syscall.UTF16FromString(s)
	rr := r
	pDrawTextW.Call(c.dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&rr)),
		flags|dtSingleLine|dtVCenter|dtNoPrefix|dtEndEllipsis)
	pSetTextCharacterExtra.Call(c.dc, 0)
	pSelectObject.Call(c.dc, old)
}

// wrap draws text over several lines in r (top aligned).
func (c *canvas) wrap(s string, f font, col uint32, r rect, flags uintptr) {
	if s == "" {
		return
	}
	c.gdi()
	hf := c.hfont(f)
	old, _, _ := pSelectObject.Call(c.dc, hf)
	pSetBkMode.Call(c.dc, transparentBk)
	pSetTextColor.Call(c.dc, colorref(col))
	pSetTextCharacterExtra.Call(c.dc, uintptr(c.px(f.spacing)))
	u, _ := syscall.UTF16FromString(s)
	rr := r
	pDrawTextW.Call(c.dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&rr)), flags|dtWordBreak|dtNoPrefix)
	pSetTextCharacterExtra.Call(c.dc, 0)
	pSelectObject.Call(c.dc, old)
}

// measure is the width and height of one line.
func (c *canvas) measure(s string, f font) (int32, int32) {
	hf := c.hfont(f)
	old, _, _ := pSelectObject.Call(c.dc, hf)
	defer pSelectObject.Call(c.dc, old)
	pSetTextCharacterExtra.Call(c.dc, uintptr(c.px(f.spacing)))
	defer pSetTextCharacterExtra.Call(c.dc, 0)
	if s == "" {
		var tm textMetric
		pGetTextMetricsW.Call(c.dc, uintptr(unsafe.Pointer(&tm)))
		return 0, tm.Height
	}
	u, _ := syscall.UTF16FromString(s)
	var sz point
	pGetTextExtentPoint32W.Call(c.dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&sz)))
	return sz.X, sz.Y
}

// wrapHeight is the height text takes wrapped to width.
func (c *canvas) wrapHeight(s string, f font, width int32) int32 {
	if s == "" {
		return 0
	}
	hf := c.hfont(f)
	old, _, _ := pSelectObject.Call(c.dc, hf)
	defer pSelectObject.Call(c.dc, old)
	u, _ := syscall.UTF16FromString(s)
	r := rect{0, 0, width, 0}
	pDrawTextW.Call(c.dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&r)), dtWordBreak|dtNoPrefix|dtCalcRect)
	return r.B
}

// qr draws the pair code as square modules on whole pixels, so it is sharp
// at any scale, centered in box on a light tile with a quiet zone.
func (c *canvas) qr(text string, box rect) {
	if c.qrMemo.text != text {
		c.qrMemo.text, c.qrMemo.code = text, nil
		if code, err := qr.Encode(text); err == nil {
			c.qrMemo.code = code
		}
	}
	code := c.qrMemo.code
	if code == nil {
		return
	}
	const quiet = 2
	n := code.Size + 2*quiet
	m := box.w() / int32(n)
	if m < 1 {
		m = 1
	}
	size := m * int32(n)
	x0 := box.L + (box.w()-size)/2
	y0 := box.T + (box.h()-size)/2
	c.round(rect{x0, y0, x0 + size, y0 + size}, 10, colQRLight, 0)
	c.gdi()
	br, _, _ := pCreateSolidBrush.Call(colorref(colQRDark))
	defer pDeleteObject.Call(br)
	for y := 0; y < code.Size; y++ {
		for x := 0; x < code.Size; {
			if !code.At(x, y) {
				x++
				continue
			}
			e := x
			for e < code.Size && code.At(e, y) {
				e++
			}
			r := rect{x0 + int32(quiet+x)*m, y0 + int32(quiet+y)*m, x0 + int32(quiet+e)*m, y0 + int32(quiet+y+1)*m}
			pFillRect.Call(c.dc, uintptr(unsafe.Pointer(&r)), br)
			x = e
		}
	}
}

// spinner is a turning arc for a busy button; phase is 0..1.
func (c *canvas) spinner(cx, cy, rad float64, col uint32, phase float64) {
	c.arc(cx, cy, rad, phase*360, 270, math.Max(1.5, 2*c.scale), col)
}
