package winui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"spoolup/internal/app"
)

// What the window shows: the header, the main view (the link row, setup,
// connecting a device, the devices) and the sheets, laid out in device
// pixels from sizes in DIPs.

var (
	fBrand    = font{fS600, 19, 0.2}
	fPC       = font{fSC600, 12.5, 1.6}
	fNav      = font{fSC500, 15, 0.2}
	fNodeName = font{fSC600, 11.5, 2}
	fNodeVal  = font{fSC600, 16.5, 0.2}
	fNodeSub  = font{fSC500, 13, 0.4}
	fLine     = font{fS600, 21, 0}
	fTitle    = font{fSC600, 15.5, 0.2}
	fValue    = font{fSC500, 14.5, 0.2}
	fBody     = font{fSC500, 15, 0.1}
	fSmall    = font{fSC500, 13, 0.3}
	fMonoAddr = font{fMono, 13, 0}
	fPin      = font{fS600, 30, 6}
	fTag      = font{fSC600, 10.5, 1.8}
	fSheet    = font{fS600, 21, 0}
)

const (
	headerH = 56
	footerH = 40
)

// viewState is what the player is in the middle of: a rename, a light form…
type viewState struct {
	renaming, removing string
	lightForm          *lightForm
	found              []app.LightFound
	foundDone          bool
	logWarn            bool
	quitAt             time.Time
	wrapMemo           map[string]int32
}

type lightForm struct {
	kind   string
	preset app.LightFound
}

// escape closes what's open inside the view; false when nothing was.
func (v *viewState) escape(w *Window) bool {
	switch {
	case v.renaming != "" || v.removing != "":
		v.renaming, v.removing = "", ""
	case v.lightForm != nil && w.sheet == "lights":
		v.lightForm = nil
	default:
		return false
	}
	return true
}

func (v *viewState) sheetOpened(id string) {
	v.lightForm, v.found, v.foundDone = nil, nil, false
	v.quitAt = time.Time{}
}

func stateColor(s string) uint32 {
	switch s {
	case stLive, stOK:
		return colAccent
	case stWait, stAttn:
		return colCaution
	case stBad:
		return colDanger
	case stKeys:
		return colInfo
	}
	return colDim
}

func (w *Window) build(b *builder) {
	if w.st == nil {
		return
	}
	w.buildHeader(b)
	w.buildMain(b)
	w.buildFooter(b)
	if w.sheet != "" {
		w.buildSheet(b)
	}
	w.buildToast(b)
	w.buildTip(b)
	b.popupLayer()
}

// ---------- header ----------

func (w *Window) buildHeader(b *builder) {
	st, t := w.st, w.t
	hh := w.px(headerH)
	b.paint("hdr.bg", rect{0, 0, w.cw, hh + w.px(1)}, fmt.Sprint(w.cw), func(c *canvas) {
		c.fill(rect{0, 0, w.cw, hh}, 0x66040710)
		c.hline(0, w.cw, hh, colLine)
	})
	x := w.px(20)
	ms := w.px(26)
	mr := rect{x, (hh - ms) / 2, x + ms, (hh-ms)/2 + ms}
	b.paint("hdr.mark", mr, "mark", func(c *canvas) { c.mark(mr, colAccent) })
	x += ms + w.px(10)
	nw, _ := b.c.measure("SpoolUp", fBrand)
	b.label("hdr.name", rect{x, 0, x + nw + w.px(2), hh}, "SpoolUp", fBrand, colText, dtLeft)
	x += nw + w.px(14)

	// Right to left: About, Settings, Lights, then the chips.
	right := w.cw - w.px(14)
	nav := []struct{ id, ic, label string }{{"about", "shield", t.T("about")}, {"settings", "gear", t.T("settings")}, {"lights", "bulb", t.T("lights")}}
	for _, n := range nav {
		n := n
		bw := b.buttonWidth(n.label, n.ic, fNav) - w.px(8)
		r := rect{right - bw, (hh - w.px(38)) / 2, right, (hh-w.px(38))/2 + w.px(38)}
		kind := kNav
		if w.sheet == n.id {
			kind = kActive
		}
		b.button("nav."+n.id, r, n.label, n.ic, kind, fNav, func() { w.openSheet(n.id) })
		right -= bw + w.px(4)
	}
	right -= w.px(8)
	chip := func(key, label string, col uint32, click func()) {
		f := font{fSC600, 12.5, 1}
		tw, _ := b.c.measure(label, f)
		cw := tw + w.px(26)
		r := rect{right - cw, (hh - w.px(28)) / 2, right, (hh-w.px(28))/2 + w.px(28)}
		if click != nil {
			b.button(key, r, label, "", kChip, f, click)
		} else {
			b.paint(key, r, label, func(c *canvas) {
				c.round(r, float64(r.h())/2/c.scale, alpha(col, .1), alpha(col, .5))
				c.text(label, f, col, r, dtCenter)
			})
		}
		right -= cw + w.px(8)
	}
	if st.Update.Available && st.Update.URL != "" {
		u := st.Update.URL
		chip("hdr.update", t.T("update", "v", st.Update.Version), colAccent, func() { w.openURL(u) })
	}
	if st.Keys.DryRun {
		chip("hdr.dry", upper(t.T("testmode")), colCaution, nil)
	}
	// The PC's name after a divider, cut to what's left.
	if pc := st.PC.Name; pc != "" && right-x > w.px(60) {
		dr := rect{x, (hh - w.px(18)) / 2, x + max(1, w.px(1)), (hh-w.px(18))/2 + w.px(18)}
		b.paint("hdr.div", dr, "div", func(c *canvas) { c.fill(dr, colLine2) })
		x += w.px(14)
		b.label("hdr.pc", rect{x, 0, right - w.px(8), hh}, upper(pc), fPC, colDim, dtLeft)
	}
}

// ---------- footer ----------

func (w *Window) buildFooter(b *builder) {
	st, t := w.st, w.t
	fh := w.px(footerH)
	top := w.ch - fh
	b.paint("ftr.bg", rect{0, top, w.cw, w.ch}, fmt.Sprint(w.cw, w.ch), func(c *canvas) {
		c.fill(rect{0, top, w.cw, w.ch}, 0x80040710)
		c.hline(0, w.cw, top, colLine)
	})
	logLabel := t.T("log")
	bw := b.buttonWidth(logLabel, "doc", fontButtonSm) - w.px(6)
	lr := rect{w.cw - w.px(12) - bw, top + (fh-w.px(30))/2, w.cw - w.px(12), top + (fh-w.px(30))/2 + w.px(30)}
	kind := kQuiet
	if w.sheet == "log" {
		kind = kActive
	}
	b.button("ftr.log", lr, logLabel, "doc", kind, fontButtonSm, func() { w.openSheet("log") })
	x := w.px(20)
	is := w.px(16)
	ir := rect{x, top + (fh-is)/2, x + is, top + (fh-is)/2 + is}
	b.paint("ftr.ico", ir, "pulse", func(c *canvas) { c.icon("pulse", ir, colAccent, 2) })
	x += is + w.px(12)
	if n := len(st.Log); n > 0 {
		l := st.Log[n-1]
		tm := time.UnixMilli(l.At).Format("15:04:05")
		tw, _ := b.c.measure(tm, fMonoAddr)
		b.label("ftr.time", rect{x, top, x + tw + w.px(2), w.ch}, tm, fMonoAddr, colDim, dtLeft)
		x += tw + w.px(12)
		col := colText2
		switch l.Level {
		case "warn":
			col = colCaution
		case "error":
			col = colDanger
		}
		b.label("ftr.text", rect{x, top, lr.L - w.px(16), w.ch}, l.Text, fBody, col, dtLeft)
	}
}

// ---------- main view ----------

func (w *Window) buildMain(b *builder) {
	view := rect{0, w.px(headerH) + w.px(1), w.cw, w.ch - w.px(footerH)}
	y0 := b.scrollArea("main", view)
	pad, gap := w.px(20), w.px(16)
	// A wide window keeps the columns at a readable width, centered.
	inner := min(w.cw-2*pad, w.px(1240))
	x0 := (w.cw - inner) / 2
	rightW := w.px(clamp(float64(inner)/w.scale*0.36, 300, 400))
	leftW := inner - rightW - gap
	lx, rx := x0, x0+leftW+gap
	b.paint("main.back", view, "back", nil)

	// Left: the link row, then setup.
	y := y0 + pad
	y = w.buildLink(b, rect{lx, y, lx + leftW, 0}) + gap
	y = w.buildSetup(b, rect{lx, y, lx + leftW, 0})
	leftBottom := y

	// Right: connect, then devices.
	y = y0 + pad
	y = w.buildConnect(b, rect{rx, y, rx + rightW, 0}) + gap
	y = w.buildDevices(b, rect{rx, y, rx + rightW, 0})
	bottom := max(leftBottom, y) + pad
	b.endArea("main", bottom-y0)
}

func (w *Window) buildLink(b *builder, area rect) int32 {
	st, t := w.st, w.t
	v := link(st, t)
	p := w.px
	top := area.T
	iw := area.w()
	rc, rs := float64(p(42)), float64(p(31))
	cy := float64(top + p(22) + int32(rc))
	cxs := [3]float64{float64(area.L) + float64(iw)*0.17, float64(area.L) + float64(iw)/2, float64(area.L) + float64(iw)*0.83}
	capTop := int32(cy+rc) + p(16)
	lineTop := capTop + p(66)
	bottom := lineTop + p(30) + p(16)
	card := rect{area.L, top, area.R, bottom}
	b.card("link.card", card)
	b.paint("link.glow", card, fmt.Sprint(card, v.Core.State), func(c *canvas) {
		c.glow(cxs[1], cy, float64(card.w())*0.42, rc*2.4, alpha(colAccent, .07))
	})

	// The wires, under the orbs.
	wire := func(key string, x1, x2 float64, wv wireView) {
		col := stateColor(wv.State)
		r := rect{int32(x1), int32(cy) - p(14), int32(x2), int32(cy) + p(14)}
		b.paint(key, r, fmt.Sprint(wv, r), func(c *canvas) {
			lc := alpha(colLine2, 1)
			if wv.State != stIdle && wv.State != "" {
				lc = alpha(col, .75)
			}
			if x2 <= x1 {
				return
			}
			c.line(x1, cy, x2, cy, 2*c.scale, lc)
			if wv.Tag == "" {
				return
			}
			tag := upper(wv.Tag)
			tw, _ := c.measure(tag, fTag)
			pw := tw + c.px(20)
			if float64(pw) > x2-x1-float64(c.px(8)) {
				return // a narrow window: the line alone says it
			}
			mid := (x1 + x2) / 2
			pr := rect{int32(mid) - pw/2, int32(cy) - c.px(11), int32(mid) - pw/2 + pw, int32(cy) + c.px(11)}
			c.round(pr, 11, 0xFF081222, alpha(col, .55))
			c.text(tag, fTag, col, pr, dtCenter)
		})
	}
	gapX := float64(p(10))
	wire("link.w1", cxs[0]+rs+gapX, cxs[1]-rc-gapX, v.W1)
	wire("link.w2", cxs[1]+rc+gapX, cxs[2]-rs-gapX, v.W2)

	orb := func(key string, cx, rad float64, nv nodeView, ic string, core bool) {
		col := stateColor(nv.State)
		r := rect{int32(cx - rad*1.9), int32(cy - rad*1.9), int32(cx + rad*1.9), int32(cy + rad*1.9)}
		b.paint(key, r, fmt.Sprint(nv, rad, cx), func(c *canvas) {
			if nv.State != stIdle {
				c.glow(cx, cy, rad*1.8, rad*1.8, alpha(col, .13))
			}
			border := colLine2
			if nv.State != stIdle {
				border = alpha(col, .8)
			}
			c.circle(cx, cy, rad, 0xFF0E182A, border, 1.5*c.scale)
			if core {
				c.arc(cx, cy, rad+float64(c.px(7)), 115, 250, 1.5*c.scale, alpha(col, .45))
				ms := int32(rad * 1.18)
				c.mark(rect{int32(cx) - ms/2, int32(cy) - ms/2, int32(cx) - ms/2 + ms, int32(cy) - ms/2 + ms}, colAccent)
			} else {
				is := int32(rad * 1.05)
				ico := colText2
				if nv.State != stIdle {
					ico = col
				}
				c.icon(ic, rect{int32(cx) - is/2, int32(cy) - is/2, int32(cx) - is/2 + is, int32(cy) - is/2 + is}, ico, 1.5)
			}
			if nv.Badge > 0 {
				bx, by := cx+rad*0.72, cy-rad*0.72
				br := float64(c.px(11))
				c.circle(bx, by, br+float64(c.px(2)), 0xFF0A1322, 0, 0)
				c.circle(bx, by, br, colAccent, 0, 0)
				c.text(strconv.Itoa(nv.Badge), font{fS600, 13, 0}, colInk, rect{int32(bx - br), int32(by - br), int32(bx + br), int32(by + br)}, dtCenter)
			}
		})
	}
	orb("link.o1", cxs[0], rs, v.Dev, "devices", false)
	orb("link.o2", cxs[1], rc, v.Core, "", true)
	orb("link.o3", cxs[2], rs, v.Game, "game", false)

	cols := [3]struct {
		name string
		nv   nodeView
	}{{t.T("node.dev"), v.Dev}, {t.T("node.core"), v.Core}, {t.T("node.game"), v.Game}}
	colW := int32(float64(iw) * 0.34)
	for i, cl := range cols {
		x := int32(cxs[i]) - colW/2
		k := "link.c" + strconv.Itoa(i)
		valCol := colText
		if cl.nv.State == stAttn || cl.nv.State == stWait {
			valCol = colCaution
		} else if cl.nv.State == stBad {
			valCol = colDanger
		}
		b.label(k+".n", rect{x, capTop, x + colW, capTop + p(16)}, upper(cl.name), fNodeName, colDim, dtCenter)
		b.label(k+".v", rect{x, capTop + p(19), x + colW, capTop + p(43)}, cl.nv.Value, fNodeVal, valCol, dtCenter)
		b.label(k+".s", rect{x, capTop + p(44), x + colW, capTop + p(64)}, cl.nv.Sub, fNodeSub, colDim, dtCenter)
	}
	lineCol := colText
	if v.Attn {
		lineCol = colCaution
	}
	b.label("link.line", rect{area.L + p(20), lineTop, area.R - p(20), lineTop + p(30)}, v.Line, fLine, lineCol, dtCenter)
	return bottom
}

func (w *Window) channel() string {
	if w.st.Game.Channel != "" {
		return w.st.Game.Channel
	}
	if in, ok := currentInstall(w.st); ok {
		return in.Channel
	}
	return ""
}

// runAct runs a setup row's button.
func (w *Window) runAct(a *act) {
	t, core, ch := w.t, w.core, w.channel()
	key := "act." + a.ID
	switch a.ID {
	case "game.locate":
		w.do(key, func() (string, error) { _, err := core.LocateGame(); return t.T("saved"), err }, nil)
	case "tel.on":
		w.do(key, func() (string, error) { _, err := core.SetTelemetry(ch, true); return t.T("tel.turnedon"), err }, nil)
	case "tel.off":
		w.do(key, func() (string, error) { _, err := core.SetTelemetry(ch, false); return t.T("tel.turnedoff"), err }, nil)
	case "profile.install":
		w.do(key, func() (string, error) { _, err := core.InstallProfile(ch); return t.T("keys.installed"), err }, nil)
	case "profile.remove":
		w.do(key, func() (string, error) { return "", core.RemoveProfile(ch) }, nil)
	case "net.fix":
		w.do(key, func() (string, error) { return "", core.FixNetwork() }, nil)
	case "hangar.open":
		w.do(key, func() (string, error) {
			err := core.OpenHangar()
			if errors.Is(err, app.ErrNoWebView2) {
				err = errors.New(t.T("ships.nowebview"))
			}
			return "", err
		}, nil)
	case "hangar.undo":
		w.do(key, func() (string, error) { return t.T("ships.undone"), core.UndoHangar() }, nil)
	}
}

func (w *Window) buildSetup(b *builder, area rect) int32 {
	st, t := w.st, w.t
	p := w.px
	rs := rows(st, t)
	left, warn := 0, false
	for _, r := range rs {
		if r.State == "todo" || r.State == "warn" {
			left++
			warn = warn || r.State == "warn"
		}
	}
	top := area.T
	y := top + p(50)
	type placed struct {
		r    rowView
		y, h int32
	}
	var list []placed
	for _, r := range rs {
		h := p(54)
		if r.Pass {
			h += p(72)
		}
		list = append(list, placed{r, y, h})
		y += h
	}
	bottom := y + p(6)
	card := rect{area.L, top, area.R, bottom}
	b.card("setup.card", card)
	b.label("setup.h", rect{area.L + p(22), top + p(16), area.R - p(140), top + p(40)}, upper(t.T("setup")), fontHeading, colText2, dtLeft)
	status, scol := t.T("setup.done"), colOK
	if left > 0 {
		status, scol = t.T("setup.left", "n", left), colCaution
		if !warn {
			scol = colAccent
		}
	}
	sw, _ := b.c.measure(status, fSmall)
	sr := rect{area.R - p(22) - sw - p(16), top + p(16), area.R - p(22), top + p(40)}
	b.paint("setup.status", sr, fmt.Sprint(status, scol), func(c *canvas) {
		c.circle(float64(sr.L)+float64(c.px(4)), float64(sr.T+sr.h()/2), float64(c.px(4)), scol, 0, 0)
		c.text(status, fSmall, scol, rect{sr.L + c.px(14), sr.T, sr.R + c.px(2), sr.B}, dtLeft)
	})

	for i, pl := range list {
		r := pl.r
		ry := pl.y
		key := "row." + r.ID
		if i > 0 {
			b.paint(key+".sep", rect{area.L + p(1), ry, area.R - p(1), ry + p(1)}, "sep", func(c *canvas) {
				c.hline(area.L+c.px(1), area.R-c.px(1), ry, colLine)
			})
		}
		mid := ry + p(27)
		is := p(34)
		ir := rect{area.L + p(22), mid - is/2, area.L + p(22) + is, mid - is/2 + is}
		b.paint(key+".ico", ir, fmt.Sprint(r.State, r.Icon), func(c *canvas) {
			cx, cy, rad := float64(ir.L+ir.R)/2, float64(ir.T+ir.B)/2, float64(ir.w())/2
			var col uint32
			ic := r.Icon
			switch r.State {
			case "done":
				col, ic = colOK, "check"
			case "warn":
				col, ic = colCaution, "warning"
			case "todo", "wait":
				col = colAccent
			case "info":
				col = colInfo
			default:
				col = colDim
			}
			c.circle(cx, cy, rad, alpha(col, .1), alpha(col, .45), 1.2*c.scale)
			s := int32(rad * 1.05)
			c.icon(ic, rect{int32(cx) - s/2, int32(cy) - s/2, int32(cx) - s/2 + s, int32(cy) - s/2 + s}, col, 2)
		})
		// The buttons, right to left.
		bx := area.R - p(20)
		var btns []func()
		addBtn := func(a *act, kind int) {
			if a == nil {
				return
			}
			bw := b.buttonWidth(a.Label, "", fontButtonSm)
			br := rect{bx - bw, mid - p(17), bx, mid + p(17)}
			btns = append(btns, func() { b.button("act."+a.ID, br, a.Label, "", kind, fontButtonSm, func() { w.runAct(a) }) })
			bx -= bw + p(8)
		}
		if r.Action != nil {
			kind := kSecondary
			if r.Action.Primary {
				kind = kPrimary
			}
			addBtn(r.Action, kind)
		}
		addBtn(r.Undo, kQuiet)
		tx := ir.R + p(14)
		tw, _ := b.c.measure(r.Title, fTitle)
		b.label(key+".t", rect{tx, ry, tx + tw + p(2), ry + p(54)}, r.Title, fTitle, colText, dtLeft)
		vcol := colText2
		switch r.State {
		case "warn":
			vcol = colCaution
		case "off":
			vcol = colDim
		}
		b.label(key+".v", rect{tx + tw + p(12), ry, bx - p(4), ry + p(54)}, r.Value, fValue, vcol, dtLeft)
		for _, f := range btns {
			f()
		}
		if r.Pass {
			py := ry + p(50)
			save := t.T("save")
			sbw := b.buttonWidth(save, "", fontButtonSm)
			fr := rect{tx, py, area.R - p(20) - sbw - p(8), py + p(38)}
			b.field("pass", fr, "", true, 128, fBody, func() { w.savePass() })
			b.edits[len(b.edits)-1].cue = t.T("tel.paste")
			b.button("pass.save", rect{fr.R + p(8), py + p(2), area.R - p(20), py + p(36)}, save, "", kPrimary, fontButtonSm, func() { w.savePass() })
			b.label("pass.where", rect{tx, py + p(42), area.R - p(20), py + p(62)}, t.T("tel.where"), fSmall, colText2, dtLeft)
		}
	}
	return bottom
}

func (w *Window) savePass() {
	p := w.editText("pass")
	if p == "" {
		w.setFocus("pass", false)
		return
	}
	core, t := w.core, w.t
	w.do("pass.save", func() (string, error) { return t.T("tel.saved"), core.SavePassphrase(p) }, func(err error) {
		if err == nil {
			w.setEditText("pass", "")
		}
	})
}

func (w *Window) buildConnect(b *builder, area rect) int32 {
	st, t := w.st, w.t
	p := w.px
	top := area.T
	y := top + p(52)
	inner := rect{area.L + p(20), 0, area.R - p(20), 0}
	type pend struct {
		pr   app.StatusPending
		y, h int32
	}
	var pends []pend
	for _, pr := range st.Pending {
		pends = append(pends, pend{pr, y, p(176)})
		y += p(176) + p(12)
	}
	np := netProblem(st)
	qs := min(inner.w(), p(184))
	qrTop := y
	y += qs + p(14)
	urlBox := rect{inner.L, y, inner.R, y + p(56)}
	y += p(56) + p(8)
	newBox := rect{inner.L, y, inner.R, y + p(36)}
	y += p(36)
	bottom := y + p(18)
	card := rect{area.L, top, area.R, bottom}
	b.card("conn.card", card)
	b.label("conn.h", rect{inner.L + p(2), top + p(16), inner.R, top + p(40)}, upper(t.T("conn.title")), fontHeading, colText2, dtLeft)

	for _, pd := range pends {
		pr := pd.pr
		box := rect{inner.L, pd.y, inner.R, pd.y + pd.h}
		k := "pend." + pr.ID
		b.paint(k, box, fmt.Sprint(pr, box), func(c *canvas) {
			c.round(box, 12, alpha(colCaution, .07), alpha(colCaution, .45))
			is := c.px(36)
			ir := rect{box.L + c.px(14), box.T + c.px(14), box.L + c.px(14) + is, box.T + c.px(14) + is}
			c.round(ir, 9, 0x0DFFFFFF, colLine2)
			s := c.px(22)
			c.icon(deviceIcon(pr.Kind, pr.Name), rect{ir.L + (is-s)/2, ir.T + (is-s)/2, ir.L + (is-s)/2 + s, ir.T + (is-s)/2 + s}, colText, 2.4)
			tx := ir.R + c.px(12)
			c.text(pr.Name, fTitle, colText, rect{tx, ir.T - c.px(1), box.R - c.px(12), ir.T + c.px(19)}, dtLeft)
			c.text(t.T("pend.wants"), fSmall, colCaution, rect{tx, ir.T + c.px(19), box.R - c.px(12), ir.B + c.px(1)}, dtLeft)
			py := ir.B + c.px(10)
			c.text(t.T("pend.pin"), font{fSC600, 12, 2.4}, colCaution, rect{box.L + c.px(14), py, box.L + c.px(60), py + c.px(48)}, dtLeft)
			c.text(pr.PIN, fPin, colText, rect{box.L + c.px(60), py, box.R - c.px(12), py + c.px(48)}, dtLeft)
		})
		half := (box.w() - p(28) - p(8)) / 2
		by := box.B - p(14) - p(36)
		id, name := pr.ID, pr.Name
		core := w.core
		b.button("pend.deny."+id, rect{box.L + p(14), by, box.L + p(14) + half, by + p(36)}, t.T("pend.deny"), "", kSecondary, fontButtonSm,
			func() { w.do("pend.deny."+id, func() (string, error) { return "", core.DenyDevice(id) }, nil) })
		b.button("pend.allow."+id, rect{box.R - p(14) - half, by, box.R - p(14), by + p(36)}, t.T("pend.allow"), "check", kPrimary, fontButtonSm,
			func() {
				w.do("pend.allow."+id, func() (string, error) { return t.T("pend.allowed", "name", name), core.ApproveDevice(id) }, nil)
			})
	}

	qr := rect{inner.L + (inner.w()-qs)/2, qrTop, inner.L + (inner.w()-qs)/2 + qs, qrTop + qs}
	pairURL := st.Pair.URL
	switch {
	case np == "none" || pairURL == "":
		b.paint("conn.qr", qr, "nonet", func(c *canvas) {
			c.round(qr, 12, 0x08FFFFFF, colLine2)
			c.text(t.T("conn.nonet"), fBody, colDim, qr, dtCenter)
		})
	default:
		b.paint("conn.qr", qr, fmt.Sprint(pairURL, np), func(c *canvas) {
			c.qr(pairURL, qr)
			if np != "" {
				c.round(qr, 12, 0xD9060A12, 0)
				c.wrap(t.T("conn.blocked"), fTitle, colCaution, rect{qr.L + c.px(16), qr.T + qr.h()/2 - c.px(12), qr.R - c.px(16), qr.B}, dtCenter)
			}
		})
	}
	if pairURL != "" {
		host, q := splitURL(pairURL)
		k := "conn.url"
		b.add(&widget{key: k, r: urlBox, focusable: true, tip: t.T("conn.copy"),
			click: func() {
				if w.copyText(pairURL) {
					w.showToast(t.T("conn.copied"), toastOK)
				}
			},
			sig: b.sig(k, pairURL),
			draw: func(c *canvas) {
				hover, _, focus := b.state(k)
				bg := uint32(0x08FFFFFF)
				if hover {
					bg = 0x12FFFFFF
				}
				c.round(urlBox, 10, bg, colLine)
				if focus {
					b.focusRing(c, urlBox, 10)
				}
				is := c.px(18)
				tr := rect{urlBox.L + c.px(14), urlBox.T + c.px(8), urlBox.R - is - c.px(22), urlBox.B - c.px(8)}
				half := tr.h() / 2
				c.text(host, fMonoAddr, colText, rect{tr.L, tr.T, tr.R, tr.T + half}, dtLeft)
				c.text(q, fMonoAddr, colAccent, rect{tr.L, tr.T + half, tr.R, tr.B}, dtLeft)
				ic := colText2
				if hover {
					ic = colText
				}
				c.icon("copy", rect{urlBox.R - is - c.px(14), urlBox.T + (urlBox.h()-is)/2, urlBox.R - c.px(14), urlBox.T + (urlBox.h()-is)/2 + is}, ic, 1.8)
			}})
	}
	nl := t.T("conn.new")
	nbw := b.buttonWidth(nl, "refresh", fontButtonSm)
	core := w.core
	b.button("conn.new", rect{newBox.L + (newBox.w()-nbw)/2, newBox.T, newBox.L + (newBox.w()-nbw)/2 + nbw, newBox.B}, nl, "refresh", kQuiet, fontButtonSm,
		func() {
			w.do("conn.new", func() (string, error) { core.NewPairCode(); return t.T("conn.newdone"), nil }, nil)
		})
	return bottom
}

func (w *Window) buildDevices(b *builder, area rect) int32 {
	st, t := w.st, w.t
	p := w.px
	devs := sortedDevices(st)
	// "This PC" (the Stream Deck plugin's own pairing) shows while it's
	// connected, as everywhere else.
	shown := devs[:0]
	for _, d := range devs {
		if !d.Local || d.Online {
			shown = append(shown, d)
		}
	}
	devs = shown
	top := area.T
	rowH := p(58)
	n := len(devs)
	if n == 0 {
		n = 1
	}
	bottom := top + p(52) + rowH*int32(n) + p(10)
	card := rect{area.L, top, area.R, bottom}
	b.card("dev.card", card)
	b.label("dev.h", rect{area.L + p(22), top + p(16), area.R - p(80), top + p(40)}, upper(t.T("dev.title")), fontHeading, colText2, dtLeft)
	if len(devs) > 0 {
		cnt := fmt.Sprintf("%d / %d", online(devs), len(devs))
		b.label("dev.count", rect{area.R - p(120), top + p(16), area.R - p(22), top + p(40)}, cnt, font{fSC600, 13, 1.5}, colDim, dtRight)
	} else {
		b.label("dev.empty", rect{area.L + p(22), top + p(52), area.R - p(22), top + p(52) + rowH}, t.T("dev.empty"), fBody, colDim, dtLeft)
	}
	now := time.Now()
	for i, d := range devs {
		d := d
		ry := top + p(52) + rowH*int32(i)
		row := rect{area.L + p(10), ry, area.R - p(10), ry + rowH}
		k := "dev." + d.ID
		is := p(40)
		ir := rect{row.L + p(12), ry + (rowH-is)/2, row.L + p(12) + is, ry + (rowH-is)/2 + is}
		b.paint(k+".ico", ir, fmt.Sprint(d.Kind, d.Name, d.Online), func(c *canvas) {
			c.round(ir, 10, 0x0AFFFFFF, colLine2)
			s := c.px(22)
			col := colText2
			if d.Online {
				col = colText
			}
			c.icon(deviceIcon(d.Kind, d.Name), rect{ir.L + (is-s)/2, ir.T + (is-s)/2, ir.L + (is-s)/2 + s, ir.T + (is-s)/2 + s}, col, 2.4)
			if d.Online {
				c.circle(float64(ir.R)-float64(c.px(2)), float64(ir.T)+float64(c.px(2)), float64(c.px(6)), 0xFF0B1424, 0, 0)
				c.circle(float64(ir.R)-float64(c.px(2)), float64(ir.T)+float64(c.px(2)), float64(c.px(4)), colOK, 0, 0)
			}
		})
		tx := ir.R + p(14)
		core := w.core
		switch {
		case w.v.renaming == d.ID:
			save, cancel := t.T("save"), t.T("cancel")
			sw := b.buttonWidth(save, "", fontButtonSm)
			cw := b.buttonWidth(cancel, "", fontButtonSm) - p(8)
			fr := rect{tx, ry + (rowH-p(36))/2, row.R - sw - cw - p(16), ry + (rowH-p(36))/2 + p(36)}
			fk := "dev.name." + d.ID
			rename := func() {
				name := w.editText(fk)
				if name == "" || name == d.Name {
					w.v.renaming = ""
					w.rebuild()
					return
				}
				id := d.ID
				w.do("dev.save."+id, func() (string, error) { return t.T("saved"), core.RenameDevice(id, name) }, func(err error) {
					if err == nil {
						w.v.renaming = ""
					}
				})
			}
			b.field(fk, fr, d.Name, false, 40, fBody, rename)
			b.button("dev.cancel."+d.ID, rect{fr.R + p(6), fr.T, fr.R + p(6) + cw, fr.B}, cancel, "", kQuiet, fontButtonSm, func() { w.v.renaming = "" })
			b.button("dev.save."+d.ID, rect{row.R - sw, fr.T, row.R, fr.B}, save, "", kPrimary, fontButtonSm, rename)
		case w.v.removing == d.ID:
			yes, cancel := t.T("dev.remove"), t.T("cancel")
			yw := b.buttonWidth(yes, "", fontButtonSm)
			cw := b.buttonWidth(cancel, "", fontButtonSm) - p(8)
			by := ry + (rowH-p(34))/2
			b.label(k+".q", rect{tx, ry, row.R - yw - cw - p(16), ry + rowH}, t.T("dev.remove.q", "name", d.Name), fBody, colText, dtLeft)
			b.button("dev.cancel."+d.ID, rect{row.R - yw - cw - p(8), by, row.R - yw - p(8), by + p(34)}, cancel, "", kQuiet, fontButtonSm, func() { w.v.removing = "" })
			id, name := d.ID, d.Name
			b.button("dev.rm."+d.ID, rect{row.R - yw, by, row.R, by + p(34)}, yes, "", kDanger, fontButtonSm, func() {
				w.do("dev.rm."+id, func() (string, error) { return t.T("dev.removed", "name", name), core.RemoveDevice(id) }, func(err error) {
					if err == nil {
						w.v.removing = ""
					}
				})
			})
		default:
			bs := p(32)
			rmR := rect{row.R - bs, ry + (rowH-bs)/2, row.R, ry + (rowH-bs)/2 + bs}
			rnR := rect{rmR.L - bs - p(2), rmR.T, rmR.L - p(2), rmR.B}
			name := d.Name
			badge := ""
			if d.Local && !strings.EqualFold(name, "This PC") && !strings.EqualFold(name, t.T("dev.thispc")) {
				badge = upper(t.T("dev.thispc"))
			}
			if d.Local && strings.EqualFold(name, "This PC") {
				name = t.T("dev.thispc") // the core's English default, in the player's language
			}
			nameR := rect{tx, ry + p(9), rnR.L - p(8), ry + p(31)}
			b.paint(k+".name", nameR, fmt.Sprint(name, badge), func(c *canvas) {
				nw, _ := c.measure(name, fTitle)
				bw := int32(0)
				f := font{fSC600, 10.5, 1.4}
				if badge != "" {
					tw, _ := c.measure(badge, f)
					bw = tw + c.px(12)
				}
				maxN := nameR.w() - bw - c.px(8)
				if nw > maxN {
					nw = maxN
				}
				c.text(name, fTitle, colText, rect{nameR.L, nameR.T, nameR.L + nw + c.px(2), nameR.B}, dtLeft)
				if badge != "" {
					br := rect{nameR.L + nw + c.px(8), nameR.T + c.px(2), nameR.L + nw + c.px(8) + bw, nameR.B - c.px(2)}
					c.round(br, 5, 0, colLine2)
					c.text(badge, f, colText2, br, dtCenter)
				}
			})
			kind := t.T("kind." + d.Kind)
			if strings.HasPrefix(kind, "kind.") {
				kind = t.T("kind.deck")
			}
			meta := kind + " · " + t.T("dev.online")
			mcol := colOK
			if !d.Online {
				meta = kind + " · " + t.T("dev.seen", "when", t.seen(time.UnixMilli(d.LastSeen), now))
				mcol = colDim
			}
			b.label(k+".meta", rect{tx, ry + p(31), rnR.L - p(8), ry + p(50)}, meta, fSmall, mcol, dtLeft)
			id := d.ID
			b.iconButton("dev.rn."+id, rnR, "pencil", t.T("dev.rename"), false, func() {
				w.v.renaming, w.v.removing = id, ""
				w.rebuild()
				w.setFocus("dev.name."+id, false)
			})
			b.iconButton("dev.rmq."+id, rmR, "trash", t.T("dev.remove"), true, func() {
				w.v.removing, w.v.renaming = id, ""
				w.focus = "dev.cancel." + id
			})
		}
		if i > 0 {
			b.paint(k+".sep", rect{row.L, ry, row.R, ry + p(1)}, "sep", func(c *canvas) { c.hline(row.L, row.R, ry, colLine) })
		}
	}
	return bottom
}

// ---------- toast and tooltip ----------

func (w *Window) buildToast(b *builder) {
	if w.toast == nil {
		return
	}
	ts := *w.toast
	b.layer, b.clip, b.area = 4, rect{0, 0, w.cw, w.ch}, ""
	p := w.px
	maxW := min(w.cw-p(80), p(560))
	tw, th := b.c.measure(ts.text, fBody)
	h := p(46)
	lines := int32(1)
	if tw > maxW-p(64) {
		hh := b.c.wrapHeight(ts.text, fBody, maxW-p(64))
		lines = max(1, hh/th)
		h = hh + p(24)
		tw = maxW - p(64)
	}
	bw := tw + p(64)
	r := rect{(w.cw - bw) / 2, w.ch - p(footerH) - p(16) - h, (w.cw-bw)/2 + bw, w.ch - p(footerH) - p(16)}
	b.paint("toast", r.inset(-p(6), -p(6)), fmt.Sprint(ts, r), func(c *canvas) {
		c.round(r.moved(0, c.px(4)), 14, 0x66000000, 0)
		border := alpha(colAccent, .45)
		ic, col := "check", colOK
		switch ts.kind {
		case toastBad:
			border, ic, col = alpha(colDanger, .6), "warning", colDanger
		case toastNote:
			border, ic, col = alpha(colCaution, .55), "devices", colCaution
		}
		c.round(r, 13, colPanel2, border)
		is := c.px(18)
		c.icon(ic, rect{r.L + c.px(16), r.T + (r.h()-is)/2, r.L + c.px(16) + is, r.T + (r.h()-is)/2 + is}, col, 2.4)
		tr := rect{r.L + c.px(44), r.T, r.R - c.px(18), r.B}
		if lines > 1 {
			c.wrap(ts.text, fBody, colText, tr.inset(0, c.px(12)), dtLeft)
		} else {
			c.text(ts.text, fBody, colText, tr, dtLeft)
		}
	})
}

func (w *Window) buildTip(b *builder) {
	if !w.tipShown {
		return
	}
	wd := w.byKey[w.tipKey]
	if wd == nil || wd.tip == "" {
		return
	}
	b.layer, b.clip, b.area = 5, rect{0, 0, w.cw, w.ch}, ""
	p := w.px
	f := font{fSC500, 13, 0.2}
	tw, _ := b.c.measure(wd.tip, f)
	bw, bh := tw+p(20), p(28)
	x := wd.r.L + (wd.r.w()-bw)/2
	y := wd.r.B + p(6)
	if y+bh > w.ch-p(4) {
		y = wd.r.T - p(6) - bh
	}
	x = max(p(4), min(x, w.cw-bw-p(4)))
	r := rect{x, y, x + bw, y + bh}
	tip := wd.tip
	b.paint("tip", r, fmt.Sprint(tip, r), func(c *canvas) {
		c.round(r, 7, 0xFF1A2537, colLine2)
		c.text(tip, f, colText, r, dtCenter)
	})
}

// ---------- sheets ----------

func (w *Window) buildSheet(b *builder) {
	t := w.t
	p := w.px
	top := p(headerH) + p(1)
	bot := w.ch - p(footerH) // the footer stays: its Log button switches sheets too
	b.layer, b.clip, b.area = 1, rect{0, top, w.cw, bot}, ""
	b.add(&widget{key: "sheet.scrim", r: rect{0, top, w.cw, bot}, block: true, click: func() { w.closeSheet() },
		sig: "scrim", draw: func(c *canvas) { c.fill(rect{0, top, w.cw, bot}, colScrim) }})
	sw := min(p(460), w.cw-p(60))
	panel := rect{w.cw - sw, top, w.cw, bot}
	b.add(&widget{key: "sheet.panel", r: panel, block: true, sig: fmt.Sprint("panel", panel), draw: func(c *canvas) {
		c.fill(panel, colSheet)
		c.fill(rect{panel.L, panel.T, panel.L + max(1, c.px(1)), panel.B}, colLine2)
	}})
	titles := map[string]string{"lights": t.T("lights"), "settings": t.T("settings"), "about": t.T("about"), "log": t.T("activity")}
	b.label("sheet.title", rect{panel.L + p(26), top + p(14), panel.R - p(70), top + p(54)}, titles[w.sheet], fSheet, colText, dtLeft)
	b.iconButton("sheet.close", rect{panel.R - p(52), top + p(14), panel.R - p(16), top + p(50)}, "close", t.T("close"), false, func() { w.closeSheet() })
	view := rect{panel.L + p(1), top + p(64), panel.R, panel.B}
	b.paint("sheet.sep", rect{panel.L, view.T - p(1), panel.R, view.T}, "sep", func(c *canvas) {
		c.hline(panel.L+c.px(1), panel.R, view.T-c.px(1), colLine)
	})
	y0 := b.scrollArea("sheet", view)
	b.add(&widget{key: "sheet.back", r: view, area: "sheet", block: true})
	box := rect{view.L + p(26), y0 + p(18), view.R - p(26), 0}
	var y int32
	switch w.sheet {
	case "settings":
		y = w.sheetSettings(b, box)
	case "about":
		y = w.sheetAbout(b, box)
	case "lights":
		y = w.sheetLights(b, box)
	case "log":
		y = w.sheetLog(b, box)
	}
	b.endArea("sheet", y+p(24)-y0)
}

// setRow is a settings row: its label on the left, its control on the right.
func (w *Window) setRow(b *builder, key string, box rect, y int32, label string, h int32) {
	b.label(key+".l", rect{box.L, y, box.R - w.px(150), y + h}, label, fTitle, colText, dtLeft)
}

func (w *Window) sep(b *builder, key string, box rect, y int32) {
	b.paint(key, rect{box.L, y, box.R, y + w.px(1)}, "sep", func(c *canvas) { c.hline(box.L, box.R, y, colLine) })
}

func (w *Window) change(key string, ch app.SettingsChange, ok string) {
	core := w.core
	w.do(key, func() (string, error) { return ok, core.ChangeSettings(ch) }, nil)
}

func (w *Window) sheetSettings(b *builder, box rect) int32 {
	st, t := w.st, w.t
	p := w.px
	y := box.T
	rh := p(52)

	// Language.
	items := []string{t.T("set.auto")}
	codes := []string{""}
	sel := 0
	for i, l := range languageNames {
		items = append(items, l.Name)
		codes = append(codes, l.Code)
		if st.Settings.Language == l.Code {
			sel = i + 1
		}
	}
	w.setRow(b, "set.lang", box, y, t.T("set.lang"), rh)
	b.dropdown("set.lang.dd", rect{box.R - p(190), y + (rh-p(38))/2, box.R, y + (rh-p(38))/2 + p(38)}, items, sel, func(i int) {
		code := codes[i]
		w.change("set.lang.dd", app.SettingsChange{Language: &code}, "")
	})
	y += rh
	w.sep(b, "set.s1", box, y)

	// PC name.
	w.setRow(b, "set.pc", box, y, t.T("set.pc"), rh)
	save := t.T("save")
	sbw := b.buttonWidth(save, "", fontButtonSm)
	fr := rect{box.R - p(250), y + (rh-p(38))/2, box.R - sbw - p(8), y + (rh-p(38))/2 + p(38)}
	savePC := func() {
		name := w.editText("set.pc.f")
		if name == "" || name == st.PC.Name {
			return
		}
		w.change("set.pc.save", app.SettingsChange{PCName: &name}, t.T("saved"))
	}
	b.field("set.pc.f", fr, st.PC.Name, false, 40, fBody, savePC)
	b.button("set.pc.save", rect{box.R - sbw, fr.T, box.R, fr.B}, save, "", kSecondary, fontButtonSm, savePC)
	y += rh
	w.sep(b, "set.s2", box, y)

	toggle := func(key, label string, on bool, set func(v bool) app.SettingsChange) {
		w.setRow(b, key, box, y, label, rh)
		b.toggle(key+".t", rect{box.R - p(60), y, box.R, y + rh}, on, label, func() { w.change(key+".t", set(!on), "") })
		y += rh
	}
	toggle("set.start", t.T("set.start"), st.Settings.Autostart, func(v bool) app.SettingsChange { return app.SettingsChange{Autostart: &v} })
	toggle("set.disc", t.T("set.disc"), st.Settings.Discoverable, func(v bool) app.SettingsChange { return app.SettingsChange{Discoverable: &v} })
	toggle("set.upd", t.T("set.upd"), st.Settings.UpdateCheck, func(v bool) app.SettingsChange { return app.SettingsChange{UpdateCheck: &v} })
	w.sep(b, "set.s3", box, y)

	// Game folder: the label and button, the path under them.
	ch := t.T("game.choose")
	cbw := b.buttonWidth(ch, "folder", fontButtonSm)
	w.setRow(b, "set.dir", box, y, t.T("set.dir"), rh)
	core := w.core
	b.button("set.dir.btn", rect{box.R - cbw, y + (rh-p(34))/2, box.R, y + (rh-p(34))/2 + p(34)}, ch, "folder", kSecondary, fontButtonSm,
		func() {
			w.do("set.dir.btn", func() (string, error) { _, err := core.LocateGame(); return t.T("saved"), err }, nil)
		})
	dir, dcol, df := st.Settings.GameDir, colText2, fMonoAddr
	if dir == "" {
		dir, dcol, df = t.T("set.dir.none"), colDim, fSmall
	}
	dvr := rect{box.L, y + rh - p(10), box.R, y + rh + p(18)}
	b.paint("set.dir.v", dvr, dir, func(c *canvas) {
		c.text(dir, df, dcol, dvr, dtLeft|0x4000) // DT_PATH_ELLIPSIS
	})
	y += rh + p(26)
	w.sep(b, "set.s4", box, y)

	// Assistant: the MCP server's switches, labels only.
	y += p(14)
	b.label("set.asst", rect{box.L, y, box.R, y + p(22)}, t.T("set.asst"), fSmall, colDim, dtLeft)
	y += p(22)
	for _, r := range assistantRows(st) {
		r := r
		toggle(r.Key, t.T(r.Key), r.On, r.Set)
	}
	w.sep(b, "set.s4b", box, y)

	// Open deck, Quit.
	open := t.T("set.open")
	obw := b.buttonWidth(open, "external", fontButtonSm)
	w.setRow(b, "set.deck", box, y, t.T("set.deck"), rh)
	b.button("set.deck.btn", rect{box.R - obw, y + (rh-p(34))/2, box.R, y + (rh-p(34))/2 + p(34)}, open, "external", kSecondary, fontButtonSm,
		func() { w.do("set.deck.btn", func() (string, error) { return "", core.OpenDeck() }, nil) })
	y += rh
	quit := t.T("set.quit.btn")
	confirming := !w.v.quitAt.IsZero() && time.Since(w.v.quitAt) < 5*time.Second
	if confirming {
		quit = t.T("set.quit.q")
	}
	qbw := b.buttonWidth(quit, "power", fontButtonSm)
	w.setRow(b, "set.quit", box, y, t.T("set.quit"), rh)
	b.button("set.quit.btn", rect{box.R - qbw, y + (rh-p(34))/2, box.R, y + (rh-p(34))/2 + p(34)}, quit, "power", kDanger, fontButtonSm, func() {
		if !confirming {
			w.v.quitAt = time.Now()
			pSetTimer.Call(w.hwnd, timerQuit, 5100, 0)
			return
		}
		w.hide()
		go core.Quit()
	})
	y += rh
	w.sep(b, "set.s5", box, y)
	y += p(14)
	b.label("set.ver", rect{box.L, y, box.R, y + p(22)}, "SpoolUp "+st.Core, fSmall, colDim, dtLeft)
	return y + p(22)
}

const (
	urlSite    = "https://xattribution.github.io/SpoolUp/"
	urlSource  = "https://github.com/xattribution/SpoolUp"
	urlTerms   = "https://github.com/xattribution/SpoolUp/blob/main/docs/TERMS.md"
	urlPrivacy = "https://github.com/xattribution/SpoolUp/blob/main/docs/PRIVACY.md"
)

func (w *Window) sheetAbout(b *builder, box rect) int32 {
	st, t := w.st, w.t
	p := w.px
	y := box.T + p(6)
	ms := p(52)
	mr := rect{box.L, y, box.L + ms, y + ms}
	b.paint("ab.mark", mr, "mark", func(c *canvas) {
		c.round(mr, 14, 0xFF0D1A2E, colLine2)
		in := c.px(8)
		c.mark(mr.inset(in, in), colAccent)
	})
	b.label("ab.name", rect{box.L + ms + p(16), y, box.R, y + ms}, "SpoolUp", font{fS600, 22, 0.2}, colText, dtLeft)
	y += ms + p(22)
	rh := p(46)
	kv := func(key, k, v string) {
		b.label(key+".k", rect{box.L, y, box.L + p(160), y + rh}, k, fBody, colText2, dtLeft)
		b.label(key+".v", rect{box.L + p(160), y, box.R, y + rh}, v, fBody, colText, dtRight)
		y += rh
		w.sep(b, key+".s", box, y)
	}
	w.sep(b, "ab.s0", box, y)
	kv("ab.version", t.T("about.version"), st.Core)
	kv("ab.license", t.T("about.license"), "MIT")
	y += p(14)
	links := []struct{ key, label, ic, url string }{
		{"ab.web", t.T("about.web"), "external", urlSite},
		{"ab.src", t.T("about.source"), "github", urlSource},
		{"ab.terms", t.T("about.terms"), "doc", urlTerms},
		{"ab.priv", t.T("about.privacy"), "shield", urlPrivacy},
	}
	for _, l := range links {
		l := l
		r := rect{box.L - p(10), y, box.R + p(10), y + p(44)}
		b.add(&widget{key: l.key, r: r, focusable: true, tip: l.url, click: func() { w.openURL(l.url) },
			sig: b.sig(l.key, l.label),
			draw: func(c *canvas) {
				hover, _, focus := b.state(l.key)
				col := colText2
				if hover {
					c.round(r, 9, 0x0DFFFFFF, 0)
					col = colText
				}
				if focus {
					b.focusRing(c, r, 9)
				}
				is := c.px(18)
				c.icon(l.ic, rect{r.L + c.px(10), r.T + (r.h()-is)/2, r.L + c.px(10) + is, r.T + (r.h()-is)/2 + is}, colAccent, 1.8)
				c.text(l.label, fBody, col, rect{r.L + c.px(40), r.T, r.R - c.px(40), r.B}, dtLeft)
				c.icon("external", rect{r.R - c.px(10) - is, r.T + (r.h()-is)/2, r.R - c.px(10), r.T + (r.h()-is)/2 + is}, colDim, 1.8)
			}})
		y += p(44)
	}
	y += p(18)
	note := t.T("about.cig")
	h := b.c.wrapHeight(note, fSmall, box.w())
	nr := rect{box.L, y, box.R, y + h}
	b.paint("ab.cig", nr, note, func(c *canvas) { c.wrap(note, fSmall, colDim, nr, dtLeft) })
	return y + h
}

// The light kinds and the fields each needs.
var lightKinds = []struct {
	id, name string
	fields   []lightField
}{
	{"wled", "WLED", []lightField{{"host", "lights.host", "192.168.1.41", false}}},
	{"hue", "Philips Hue", []lightField{{"host", "lights.host", "192.168.1.12", false}}},
	{"govee", "Govee", []lightField{{"host", "lights.host", "192.168.1.57", false}}},
	{"chroma", "Razer Chroma", nil},
	{"openrgb", "OpenRGB", []lightField{{"host", "lights.host", "127.0.0.1", false}, {"port", "lights.port", "6742", false}}},
	{"homeassistant", "Home Assistant", []lightField{{"url", "lights.url", "http://homeassistant.local:8123", false},
		{"token", "lights.token", "", true}, {"entities", "lights.entities", "light.desk, light.shelf", false}}},
}

type lightField struct {
	k, label, def string
	secret        bool
}

func lightKindName(id string) string {
	for _, k := range lightKinds {
		if k.id == id {
			return k.name
		}
	}
	return id
}

func (w *Window) sheetLights(b *builder, box rect) int32 {
	st, t := w.st, w.t
	p := w.px
	y := box.T
	core := w.core
	disc, add := t.T("lights.discover"), t.T("lights.add")
	dw := b.buttonWidth(disc, "radar", fontButtonSm)
	aw := b.buttonWidth(add, "plus", fontButtonSm)
	b.button("lt.discover", rect{box.L, y, box.L + dw, y + p(36)}, disc, "radar", kPrimary, fontButtonSm, func() {
		var found []app.LightFound
		w.do("lt.discover", func() (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			f, err := core.DiscoverLights(ctx)
			found = f
			return "", err
		}, func(err error) {
			if err == nil {
				w.v.found, w.v.foundDone = found, true
			}
		})
	})
	b.button("lt.add", rect{box.L + dw + p(8), y, box.L + dw + p(8) + aw, y + p(36)}, add, "plus", kSecondary, fontButtonSm, func() {
		w.v.lightForm = &lightForm{kind: "wled"}
	})
	y += p(36) + p(18)

	if f := w.v.lightForm; f != nil {
		y = w.lightFormView(b, box, y, f) + p(18)
	}
	if w.v.foundDone {
		b.label("lt.found.h", rect{box.L, y, box.R, y + p(24)}, upper(t.T("lights.found")), fontHeading, colText2, dtLeft)
		y += p(30)
		if len(w.v.found) == 0 {
			b.label("lt.found.none", rect{box.L, y, box.R, y + p(30)}, t.T("lights.nofound"), fBody, colDim, dtLeft)
			y += p(30)
		}
		for i, f := range w.v.found {
			f := f
			k := "lt.f" + strconv.Itoa(i)
			b.label(k+".n", rect{box.L, y, box.R - p(100), y + p(24)}, firstNonEmpty(f.Name, lightKindName(f.Kind)), fTitle, colText, dtLeft)
			b.label(k+".m", rect{box.L, y + p(24), box.R - p(100), y + p(44)}, strings.Trim(lightKindName(f.Kind)+" · "+f.Host, " ·"), fSmall, colDim, dtLeft)
			abw := b.buttonWidth(t.T("lights.add"), "plus", fontButtonSm)
			b.button(k+".add", rect{box.R - abw, y + p(5), box.R, y + p(39)}, t.T("lights.add"), "plus", kSecondary, fontButtonSm, func() {
				w.v.lightForm = &lightForm{kind: f.Kind, preset: f}
			})
			y += p(52)
		}
		y += p(10)
	}
	b.label("lt.yours", rect{box.L, y, box.R, y + p(24)}, upper(t.T("lights.yours")), fontHeading, colText2, dtLeft)
	y += p(30)
	outs := st.Lights.Outputs
	if len(outs) == 0 {
		b.label("lt.empty", rect{box.L, y, box.R, y + p(30)}, t.T("lights.empty"), fBody, colDim, dtLeft)
		y += p(30)
	}
	for _, o := range outs {
		o := o
		k := "lt.o." + o.ID
		rh := p(58)
		is := p(40)
		ir := rect{box.L, y + (rh-is)/2, box.L + is, y + (rh-is)/2 + is}
		b.paint(k+".ico", ir, fmt.Sprint(o.OK), func(c *canvas) {
			c.round(ir, 10, 0x0AFFFFFF, colLine2)
			s := c.px(22)
			c.icon("bulb", rect{ir.L + (is-s)/2, ir.T + (is-s)/2, ir.L + (is-s)/2 + s, ir.T + (is-s)/2 + s}, colText, 1.8)
			col := colOK
			if !o.OK {
				col = colDanger
			}
			c.circle(float64(ir.R)-float64(c.px(2)), float64(ir.T)+float64(c.px(2)), float64(c.px(6)), colSheet, 0, 0)
			c.circle(float64(ir.R)-float64(c.px(2)), float64(ir.T)+float64(c.px(2)), float64(c.px(4)), col, 0, 0)
		})
		test := t.T("lights.test")
		tbw := b.buttonWidth(test, "", fontButtonSm)
		rm := rect{box.R - p(32), y + (rh-p(32))/2, box.R, y + (rh-p(32))/2 + p(32)}
		tr := rect{rm.L - p(6) - tbw, y + (rh-p(34))/2, rm.L - p(6), y + (rh-p(34))/2 + p(34)}
		tx := ir.R + p(14)
		b.label(k+".n", rect{tx, y + p(8), tr.L - p(8), y + p(31)}, o.Name, fTitle, colText, dtLeft)
		meta := lightKindName(o.Kind) + " · " + t.T("lights.ok")
		mc := colOK
		if !o.OK {
			meta, mc = lightKindName(o.Kind)+" · "+t.T("lights.bad"), colCaution
		}
		mr := rect{tx, y + p(31), tr.L - p(8), y + p(50)}
		b.add(&widget{key: k + ".m", r: mr, tip: o.Error, sig: fmt.Sprint(meta, mc, o.Error), draw: func(c *canvas) {
			c.text(meta, fSmall, mc, mr, dtLeft)
		}})
		id, name := o.ID, o.Name
		b.button(k+".test", tr, test, "", kSecondary, fontButtonSm, func() {
			w.do(k+".test", func() (string, error) {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				return t.T("lights.tested", "name", name), core.TestLight(ctx, id, "identify")
			}, nil)
		})
		b.iconButton(k+".rm", rm, "trash", t.T("dev.remove"), true, func() {
			w.do(k+".rm", func() (string, error) { return "", core.RemoveLight(id) }, nil)
		})
		y += rh
	}
	return y
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (w *Window) lightFormView(b *builder, box rect, y int32, f *lightForm) int32 {
	t := w.t
	p := w.px
	top := y
	var kind = lightKinds[0]
	sel := 0
	names := make([]string, len(lightKinds))
	for i, k := range lightKinds {
		names[i] = k.name
		if k.id == f.kind {
			kind, sel = k, i
		}
	}
	in := rect{box.L + p(16), 0, box.R - p(16), 0}
	y += p(16)
	fieldRow := func(label string) {
		b.label("lf.l."+label, rect{in.L, y, in.R, y + p(20)}, upper(label), font{fSC600, 12, 1.4}, colDim, dtLeft)
		y += p(24)
	}
	// The card goes under the fields: add it first, its height is known after.
	cardIdx := len(b.list)
	b.paint("lf.card", rect{}, "", nil)
	fieldRow(t.T("lights.kind"))
	b.dropdown("lf.kind", rect{in.L, y, in.R, y + p(38)}, names, sel, func(i int) { f.kind = lightKinds[i].id })
	y += p(38) + p(12)
	fieldRow(t.T("lights.name"))
	b.field("lf.name", rect{in.L, y, in.R, y + p(38)}, f.preset.Name, false, 60, fBody, nil)
	b.edits[len(b.edits)-1].cue = kind.name
	y += p(38) + p(12)
	for _, fd := range kind.fields {
		fieldRow(t.T(fd.label))
		def := fd.def
		switch fd.k {
		case "host":
			if f.preset.Host != "" {
				def = f.preset.Host
			} else if kind.id != "openrgb" {
				def = ""
			}
		case "port":
			if f.preset.Port != 0 {
				def = strconv.Itoa(f.preset.Port)
			}
		default:
			def = ""
		}
		ff := fBody
		if fd.secret {
			ff = fMonoAddr
		}
		b.field("lf."+kind.id+"."+fd.k, rect{in.L, y, in.R, y + p(38)}, def, fd.secret, 400, ff, nil)
		b.edits[len(b.edits)-1].cue = fd.def
		y += p(38) + p(12)
	}
	if kind.id == "hue" {
		note := t.T("lights.note.hue")
		h := b.c.wrapHeight(note, fSmall, in.w())
		ny := y
		b.paint("lf.note", rect{in.L, ny, in.R, ny + h}, note, func(c *canvas) { c.wrap(note, fSmall, colCaution, rect{in.L, ny, in.R, ny + h}, dtLeft) })
		y += h + p(12)
	}
	save, cancel := t.T("save"), t.T("cancel")
	sw := b.buttonWidth(save, "", fontButtonSm)
	cw := b.buttonWidth(cancel, "", fontButtonSm)
	b.button("lf.cancel", rect{in.R - sw - cw - p(8), y, in.R - sw - p(8), y + p(36)}, cancel, "", kQuiet, fontButtonSm, func() { w.v.lightForm = nil })
	core := w.core
	b.button("lf.save", rect{in.R - sw, y, in.R, y + p(36)}, save, "", kPrimary, fontButtonSm, func() {
		cfg := app.LightConfig{Kind: kind.id, Enabled: true, Name: w.editText("lf.name")}
		for _, fd := range kind.fields {
			v := w.editText("lf." + kind.id + "." + fd.k)
			switch fd.k {
			case "host":
				cfg.Host = v
			case "port":
				cfg.Port, _ = strconv.Atoi(v)
			case "url":
				cfg.URL = v
			case "token":
				cfg.Token = v
			case "entities":
				for _, e := range strings.Split(v, ",") {
					if e = strings.TrimSpace(e); e != "" {
						cfg.Entities = append(cfg.Entities, e)
					}
				}
			}
		}
		w.do("lf.save", func() (string, error) { _, err := core.SaveLight(cfg); return t.T("lights.saved"), err }, func(err error) {
			if err == nil {
				w.v.lightForm = nil
			}
		})
	})
	y += p(36) + p(16)
	card := rect{box.L, top, box.R, y}
	b.list[cardIdx].r = card
	b.list[cardIdx].sig = fmt.Sprint("lfcard", card)
	b.list[cardIdx].draw = func(c *canvas) { c.round(card, 14, 0x08FFFFFF, colLine2) }
	return y
}

func (w *Window) sheetLog(b *builder, box rect) int32 {
	st, t := w.st, w.t
	p := w.px
	y := box.T
	core := w.core
	// The filter, and the diagnostics button.
	all, warn := t.T("log.all"), t.T("log.warn")
	x := box.L
	for _, c := range []struct {
		key, label string
		on         bool
		set        bool
	}{{"log.all", all, !w.v.logWarn, false}, {"log.warn", warn, w.v.logWarn, true}} {
		c := c
		bw := b.buttonWidth(c.label, "", fontButtonSm) - p(6)
		kind := kQuiet
		if c.on {
			kind = kActive
		}
		b.button(c.key, rect{x, y, x + bw, y + p(34)}, c.label, "", kind, fontButtonSm, func() { w.v.logWarn = c.set })
		x += bw + p(6)
	}
	dc := t.T("diag.copy")
	dbw := b.buttonWidth(dc, "copy", fontButtonSm)
	b.button("log.diag", rect{box.R - dbw, y, box.R, y + p(34)}, dc, "copy", kSecondary, fontButtonSm, func() {
		var txt string
		w.do("log.diag", func() (string, error) { txt = core.Diagnostics(); return "", nil }, func(err error) {
			if w.copyText(txt) {
				w.showToast(t.T("diag.copied"), toastOK)
			}
		})
	})
	y += p(34) + p(16)
	if w.v.wrapMemo == nil || len(w.v.wrapMemo) > 2000 {
		w.v.wrapMemo = map[string]int32{}
	}
	tx := box.L + p(74)
	tw := box.R - tx
	shown := 0
	for i := len(st.Log) - 1; i >= 0; i-- {
		l := st.Log[i]
		if w.v.logWarn && l.Level != "warn" && l.Level != "error" {
			continue
		}
		shown++
		mk := fmt.Sprint(l.Text, tw)
		h, ok := w.v.wrapMemo[mk]
		if !ok {
			h = b.c.wrapHeight(l.Text, fSmall, tw)
			w.v.wrapMemo[mk] = h
		}
		h = max(h, p(18))
		col := colText2
		switch l.Level {
		case "warn":
			col = colCaution
		case "error":
			col = colDanger
		case "debug":
			col = colDim
		}
		tm := time.UnixMilli(l.At).Format("15:04:05")
		ly := y
		text := l.Text
		b.paint("log."+strconv.Itoa(i)+"."+strconv.FormatInt(l.At, 36), rect{box.L, ly, box.R, ly + h}, fmt.Sprint(tm, text, col, tw), func(c *canvas) {
			c.text(tm, font{fMono, 12, 0}, colDim, rect{box.L, ly, tx, ly + c.px(18)}, dtLeft)
			c.wrap(text, fSmall, col, rect{tx, ly, box.R, ly + h}, dtLeft)
		})
		y += h + p(8)
	}
	if shown == 0 {
		b.label("log.empty", rect{box.L, y, box.R, y + p(30)}, t.T("log.empty"), fBody, colDim, dtLeft)
		y += p(30)
	}
	return y
}
