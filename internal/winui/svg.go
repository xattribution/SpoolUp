package winui

import (
	"encoding/xml"
	"errors"
	"math"
	"strconv"
	"strings"
)

// A small SVG reader for the line icons (data/icons.json and the window's
// own): the elements and path commands they use, turned into moves, lines
// and cubic Béziers that GDI+ draws as they are. Arcs, quadratics and the
// shorthand forms become cubics here, so the drawing side knows three
// operations only.

type pt struct{ X, Y float64 }

// seg is one path operation: 'M' (P[0]), 'L' (P[0]), 'C' (P[0..2]), 'Z'.
type seg struct {
	Op byte
	P  [3]pt
}

// shape is one element of an icon.
type shape struct {
	Segs   []seg
	Fill   bool    // fill="currentColor": filled, not stroked
	Stroke bool    // stroked (the default)
	Alpha  float64 // opacity, 0..1
}

// iconDef is a parsed icon on a square grid of Size units.
type iconDef struct {
	Size   float64
	Shapes []shape
}

// parseIcon reads an icon's inner SVG markup (no <svg> element).
func parseIcon(markup string, size float64) (iconDef, error) {
	ic := iconDef{Size: size}
	dec := xml.NewDecoder(strings.NewReader("<g>" + markup + "</g>"))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		el, ok := tok.(xml.StartElement)
		if !ok || el.Name.Local == "g" {
			continue
		}
		at := map[string]string{}
		for _, a := range el.Attr {
			at[a.Name.Local] = a.Value
		}
		num := func(k string) float64 {
			v, _ := strconv.ParseFloat(strings.TrimSpace(at[k]), 64)
			return v
		}
		var segs []seg
		switch el.Name.Local {
		case "path":
			segs, err = parsePath(at["d"])
			if err != nil {
				return ic, err
			}
		case "circle":
			segs = ellipseSegs(num("cx"), num("cy"), num("r"), num("r"))
		case "ellipse":
			segs = ellipseSegs(num("cx"), num("cy"), num("rx"), num("ry"))
		case "rect":
			segs = rectSegs(num("x"), num("y"), num("width"), num("height"), num("rx"))
		case "line":
			segs = []seg{{Op: 'M', P: [3]pt{{num("x1"), num("y1")}}}, {Op: 'L', P: [3]pt{{num("x2"), num("y2")}}}}
		case "polyline", "polygon":
			f := numbers(at["points"])
			for i := 0; i+1 < len(f); i += 2 {
				op := byte('L')
				if i == 0 {
					op = 'M'
				}
				segs = append(segs, seg{Op: op, P: [3]pt{{f[i], f[i+1]}}})
			}
			if el.Name.Local == "polygon" {
				segs = append(segs, seg{Op: 'Z'})
			}
		default:
			continue
		}
		if tr := at["transform"]; tr != "" {
			segs = transform(segs, tr)
		}
		sh := shape{Segs: segs, Stroke: true, Alpha: 1}
		if f := at["fill"]; f != "" && f != "none" {
			sh.Fill = true
			sh.Stroke = false
		}
		if at["stroke"] == "none" {
			sh.Stroke = false
		} else if s := at["stroke"]; s != "" && at["fill"] != "" && at["fill"] != "none" {
			sh.Stroke = true
		}
		if o, ok := at["opacity"]; ok {
			if v, err := strconv.ParseFloat(o, 64); err == nil {
				sh.Alpha = math.Max(0, math.Min(1, v))
			}
		}
		ic.Shapes = append(ic.Shapes, sh)
	}
	if len(ic.Shapes) == 0 {
		return ic, errors.New("icon: no shapes")
	}
	return ic, nil
}

// kappa places a cubic's control points for a quarter circle.
const kappa = 0.5522847498

func ellipseSegs(cx, cy, rx, ry float64) []seg {
	kx, ky := rx*kappa, ry*kappa
	return []seg{
		{Op: 'M', P: [3]pt{{cx + rx, cy}}},
		{Op: 'C', P: [3]pt{{cx + rx, cy + ky}, {cx + kx, cy + ry}, {cx, cy + ry}}},
		{Op: 'C', P: [3]pt{{cx - kx, cy + ry}, {cx - rx, cy + ky}, {cx - rx, cy}}},
		{Op: 'C', P: [3]pt{{cx - rx, cy - ky}, {cx - kx, cy - ry}, {cx, cy - ry}}},
		{Op: 'C', P: [3]pt{{cx + kx, cy - ry}, {cx + rx, cy - ky}, {cx + rx, cy}}},
		{Op: 'Z'},
	}
}

func rectSegs(x, y, w, h, r float64) []seg {
	r = math.Min(r, math.Min(w, h)/2)
	if r <= 0 {
		return []seg{{Op: 'M', P: [3]pt{{x, y}}}, {Op: 'L', P: [3]pt{{x + w, y}}}, {Op: 'L', P: [3]pt{{x + w, y + h}}},
			{Op: 'L', P: [3]pt{{x, y + h}}}, {Op: 'Z'}}
	}
	k := r * (1 - kappa)
	return []seg{
		{Op: 'M', P: [3]pt{{x + r, y}}},
		{Op: 'L', P: [3]pt{{x + w - r, y}}},
		{Op: 'C', P: [3]pt{{x + w - k, y}, {x + w, y + k}, {x + w, y + r}}},
		{Op: 'L', P: [3]pt{{x + w, y + h - r}}},
		{Op: 'C', P: [3]pt{{x + w, y + h - k}, {x + w - k, y + h}, {x + w - r, y + h}}},
		{Op: 'L', P: [3]pt{{x + r, y + h}}},
		{Op: 'C', P: [3]pt{{x + k, y + h}, {x, y + h - k}, {x, y + h - r}}},
		{Op: 'L', P: [3]pt{{x, y + r}}},
		{Op: 'C', P: [3]pt{{x, y + k}, {x + k, y}, {x + r, y}}},
		{Op: 'Z'},
	}
}

// transform applies "rotate(a [cx cy])", "translate(x [y])" and
// "scale(x [y])", the transforms the icons use.
func transform(segs []seg, tr string) []seg {
	name, args, ok := strings.Cut(strings.TrimSpace(tr), "(")
	if !ok {
		return segs
	}
	f := numbers(strings.TrimSuffix(strings.TrimSpace(args), ")"))
	var fn func(p pt) pt
	switch strings.TrimSpace(name) {
	case "rotate":
		if len(f) == 0 {
			return segs
		}
		a := f[0] * math.Pi / 180
		var cx, cy float64
		if len(f) >= 3 {
			cx, cy = f[1], f[2]
		}
		s, c := math.Sin(a), math.Cos(a)
		fn = func(p pt) pt {
			x, y := p.X-cx, p.Y-cy
			return pt{cx + x*c - y*s, cy + x*s + y*c}
		}
	case "translate":
		if len(f) == 0 {
			return segs
		}
		dx, dy := f[0], 0.0
		if len(f) > 1 {
			dy = f[1]
		}
		fn = func(p pt) pt { return pt{p.X + dx, p.Y + dy} }
	case "scale":
		if len(f) == 0 {
			return segs
		}
		sx, sy := f[0], f[0]
		if len(f) > 1 {
			sy = f[1]
		}
		fn = func(p pt) pt { return pt{p.X * sx, p.Y * sy} }
	default:
		return segs
	}
	out := make([]seg, len(segs))
	for i, s := range segs {
		out[i] = s
		for j := range s.P {
			out[i].P[j] = fn(s.P[j])
		}
	}
	return out
}

// numbers reads a list of SVG numbers ("1.5.5-2e1" is 1.5, .5, -20).
func numbers(s string) []float64 {
	var out []float64
	sc := pathScanner{s: s}
	for {
		v, ok := sc.number()
		if !ok {
			return out
		}
		out = append(out, v)
	}
}

type pathScanner struct {
	s string
	i int
}

func (p *pathScanner) skip() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == ',' || p.s[p.i] == '\t' || p.s[p.i] == '\n' || p.s[p.i] == '\r') {
		p.i++
	}
}

// number reads the next number; ok is false at a command letter or the end.
func (p *pathScanner) number() (float64, bool) {
	p.skip()
	start := p.i
	if p.i < len(p.s) && (p.s[p.i] == '-' || p.s[p.i] == '+') {
		p.i++
	}
	digits, dot := false, false
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c >= '0' && c <= '9':
			digits = true
		case c == '.' && !dot:
			dot = true
		case (c == 'e' || c == 'E') && digits:
			if p.i+1 < len(p.s) && (p.s[p.i+1] == '-' || p.s[p.i+1] == '+') {
				p.i++
			}
		default:
			goto done
		}
		p.i++
	}
done:
	if !digits {
		p.i = start
		return 0, false
	}
	v, err := strconv.ParseFloat(p.s[start:p.i], 64)
	if err != nil {
		p.i = start
		return 0, false
	}
	return v, true
}

// flag reads an arc flag, which may be packed against the next number ("011").
func (p *pathScanner) flag() (bool, bool) {
	p.skip()
	if p.i < len(p.s) && (p.s[p.i] == '0' || p.s[p.i] == '1') {
		p.i++
		return p.s[p.i-1] == '1', true
	}
	return false, false
}

// parsePath turns path data into absolute moves, lines and cubics.
func parsePath(d string) ([]seg, error) {
	var out []seg
	sc := pathScanner{s: d}
	var cur, start, lastCtrl pt
	var cmd byte
	var prevCmd byte
	for {
		sc.skip()
		if sc.i >= len(sc.s) {
			break
		}
		if c := sc.s[sc.i]; (c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') && c != 'e' && c != 'E' {
			cmd = c
			sc.i++
		} else if cmd == 0 {
			return nil, errors.New("path: data before a command")
		}
		rel := cmd >= 'a'
		abs := func(x, y float64) pt {
			if rel {
				return pt{cur.X + x, cur.Y + y}
			}
			return pt{x, y}
		}
		need := func(n int) ([]float64, error) {
			v := make([]float64, n)
			for i := range v {
				f, ok := sc.number()
				if !ok {
					return nil, errors.New("path: missing number for " + string(cmd))
				}
				v[i] = f
			}
			return v, nil
		}
		upper := cmd &^ 0x20
		switch upper {
		case 'Z':
			out = append(out, seg{Op: 'Z'})
			cur = start
			prevCmd = 'Z'
			continue
		case 'M':
			v, err := need(2)
			if err != nil {
				return nil, err
			}
			cur = abs(v[0], v[1])
			start = cur
			out = append(out, seg{Op: 'M', P: [3]pt{cur}})
			// Pairs after a move are lines.
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'L':
			v, err := need(2)
			if err != nil {
				return nil, err
			}
			cur = abs(v[0], v[1])
			out = append(out, seg{Op: 'L', P: [3]pt{cur}})
		case 'H':
			v, err := need(1)
			if err != nil {
				return nil, err
			}
			if rel {
				cur.X += v[0]
			} else {
				cur.X = v[0]
			}
			out = append(out, seg{Op: 'L', P: [3]pt{cur}})
		case 'V':
			v, err := need(1)
			if err != nil {
				return nil, err
			}
			if rel {
				cur.Y += v[0]
			} else {
				cur.Y = v[0]
			}
			out = append(out, seg{Op: 'L', P: [3]pt{cur}})
		case 'C':
			v, err := need(6)
			if err != nil {
				return nil, err
			}
			c1, c2, e := abs(v[0], v[1]), abs(v[2], v[3]), abs(v[4], v[5])
			out = append(out, seg{Op: 'C', P: [3]pt{c1, c2, e}})
			cur, lastCtrl = e, c2
		case 'S':
			v, err := need(4)
			if err != nil {
				return nil, err
			}
			c1 := cur
			if prevCmd == 'C' || prevCmd == 'S' {
				c1 = pt{2*cur.X - lastCtrl.X, 2*cur.Y - lastCtrl.Y}
			}
			c2, e := abs(v[0], v[1]), abs(v[2], v[3])
			out = append(out, seg{Op: 'C', P: [3]pt{c1, c2, e}})
			cur, lastCtrl = e, c2
		case 'Q', 'T':
			var q, e pt
			if upper == 'Q' {
				v, err := need(4)
				if err != nil {
					return nil, err
				}
				q, e = abs(v[0], v[1]), abs(v[2], v[3])
			} else {
				v, err := need(2)
				if err != nil {
					return nil, err
				}
				q = cur
				if prevCmd == 'Q' || prevCmd == 'T' {
					q = pt{2*cur.X - lastCtrl.X, 2*cur.Y - lastCtrl.Y}
				}
				e = abs(v[0], v[1])
			}
			c1 := pt{cur.X + 2.0/3*(q.X-cur.X), cur.Y + 2.0/3*(q.Y-cur.Y)}
			c2 := pt{e.X + 2.0/3*(q.X-e.X), e.Y + 2.0/3*(q.Y-e.Y)}
			out = append(out, seg{Op: 'C', P: [3]pt{c1, c2, e}})
			cur, lastCtrl = e, q
		case 'A':
			v, err := need(3)
			if err != nil {
				return nil, err
			}
			large, ok1 := sc.flag()
			sweep, ok2 := sc.flag()
			if !ok1 || !ok2 {
				return nil, errors.New("path: bad arc flags")
			}
			e2, err := need(2)
			if err != nil {
				return nil, err
			}
			e := abs(e2[0], e2[1])
			out = append(out, arcSegs(cur, e, v[0], v[1], v[2], large, sweep)...)
			cur = e
		default:
			return nil, errors.New("path: unknown command " + string(cmd))
		}
		prevCmd = upper
	}
	return out, nil
}

// arcSegs turns an SVG arc (endpoint form) into cubics, at most a quarter
// turn each (SVG 1.1 implementation notes F.6.5).
func arcSegs(p0, p1 pt, rx, ry, phiDeg float64, large, sweep bool) []seg {
	if p0 == p1 {
		return nil
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 {
		return []seg{{Op: 'L', P: [3]pt{p1}}}
	}
	phi := phiDeg * math.Pi / 180
	sinP, cosP := math.Sin(phi), math.Cos(phi)
	dx, dy := (p0.X-p1.X)/2, (p0.Y-p1.Y)/2
	x1 := cosP*dx + sinP*dy
	y1 := -sinP*dx + cosP*dy
	if l := x1*x1/(rx*rx) + y1*y1/(ry*ry); l > 1 {
		s := math.Sqrt(l)
		rx, ry = rx*s, ry*s
	}
	num := rx*rx*ry*ry - rx*rx*y1*y1 - ry*ry*x1*x1
	den := rx*rx*y1*y1 + ry*ry*x1*x1
	co := 0.0
	if den != 0 {
		co = math.Sqrt(math.Max(0, num/den))
	}
	if large == sweep {
		co = -co
	}
	cxp, cyp := co*rx*y1/ry, -co*ry*x1/rx
	cx := cosP*cxp - sinP*cyp + (p0.X+p1.X)/2
	cy := sinP*cxp + cosP*cyp + (p0.Y+p1.Y)/2
	ang := func(ux, uy, vx, vy float64) float64 {
		a := math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
		return a
	}
	t1 := ang(1, 0, (x1-cxp)/rx, (y1-cyp)/ry)
	dt := ang((x1-cxp)/rx, (y1-cyp)/ry, (-x1-cxp)/rx, (-y1-cyp)/ry)
	if !sweep && dt > 0 {
		dt -= 2 * math.Pi
	} else if sweep && dt < 0 {
		dt += 2 * math.Pi
	}
	n := int(math.Ceil(math.Abs(dt) / (math.Pi / 2)))
	if n < 1 {
		n = 1
	}
	step := dt / float64(n)
	k := 4.0 / 3 * math.Tan(step/4)
	point := func(t float64) (pt, pt) { // the point and its derivative direction
		c, s := math.Cos(t), math.Sin(t)
		x, y := rx*c, ry*s
		ddx, ddy := -rx*s, ry*c
		return pt{cosP*x - sinP*y + cx, sinP*x + cosP*y + cy}, pt{cosP*ddx - sinP*ddy, sinP*ddx + cosP*ddy}
	}
	var out []seg
	t := t1
	for i := 0; i < n; i++ {
		a, da := point(t)
		b, db := point(t + step)
		if i == n-1 {
			b = p1
		}
		out = append(out, seg{Op: 'C', P: [3]pt{{a.X + k*da.X, a.Y + k*da.Y}, {b.X - k*db.X, b.Y - k*db.Y}, b}})
		t += step
	}
	return out
}
