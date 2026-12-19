package sdplugin

import (
	"math"
	"strconv"
	"strings"
	"time"

	"spoolup/internal/sdplugin/render"
)

// world is everything a key's face is drawn from.
type world struct {
	t      *Tree
	cat    *Catalog
	online bool // connected to SpoolUp
	alerts []*alertEntry
	rtt    time.Duration
	now    time.Time
	// trip is the longest ETA seen in this quantum jump, for the progress ring.
	trip float64
}

// alertEntry is one active alert as the plugin keeps it.
type alertEntry struct {
	ID    string
	Key   string
	Sev   int // render level
	Text  string
	Since time.Time
	Until time.Time // zero: until the core turns it off
	Acked bool
}

func sevLevel(s string) int {
	switch s {
	case "critical":
		return render.Critical
	case "warning":
		return render.Warning
	case "caution":
		return render.Caution
	}
	return render.Nominal
}

// keyRun is what a key is doing right now: the press in progress and the
// short-lived words it shows.
type keyRun struct {
	down     bool
	downAt   time.Time
	fired    bool // a danger key's hold reached the press
	holdSent bool // an `act down` went out and needs its `up`
	pressID  string

	flash      string
	flashUntil time.Time
	note       string
	noteUntil  time.Time

	// a Camera dial's last step: when it was pressed, and which side lights
	lastStep  time.Time
	stepDir   int8
	stepUntil time.Time
}

// how long the transient words stay
const (
	flashFor  = 1200 * time.Millisecond
	noteFor   = 1200 * time.Millisecond
	armFor    = 700 * time.Millisecond
	frameStep = 125 * time.Millisecond // the transition segment: 8 frames a second
	blinkStep = 500 * time.Millisecond // flashing lamps and alerts: 1 Hz
	stepShow  = 250 * time.Millisecond // a dial step lights its side this long
)

// deadline collects the earliest moment a face will look different.
type deadline struct{ at time.Time }

func (d *deadline) at2(t time.Time) {
	if !t.IsZero() && (d.at.IsZero() || t.Before(d.at)) {
		d.at = t
	}
}

func stepAfter(now time.Time, step time.Duration) time.Time {
	ms := now.UnixMilli()
	s := step.Milliseconds()
	return time.UnixMilli((ms/s + 1) * s)
}

func frameAt(now time.Time) uint8 {
	return uint8((now.UnixMilli() / frameStep.Milliseconds()) % (2*render.MoveFrames - 2))
}

func blinkAt(now time.Time) uint8 { return uint8((now.UnixMilli() / blinkStep.Milliseconds()) % 2) }

// overlay lays the press in progress and the transient words over a face.
func overlay(f *render.Face, r *keyRun, w *world, dl *deadline) {
	if r == nil {
		return
	}
	f.Pressed = r.down
	if r.flash != "" && w.now.Before(r.flashUntil) {
		f.Flash = r.flash
		dl.at2(r.flashUntil)
	}
	if r.note != "" && w.now.Before(r.noteUntil) {
		f.Note = r.note
		dl.at2(r.noteUntil)
	}
	if r.down && f.Danger && !r.fired {
		held := w.now.Sub(r.downAt)
		step := armFor / render.ArmSteps
		n := int(held/step) + 1
		if n > render.ArmSteps {
			n = render.ArmSteps
		}
		f.Arm = uint8(n)
		f.Note = "HOLD"
		dl.at2(r.downAt.Add(step * time.Duration(n)))
	}
}

// cyanCats are the categories whose lit state is a mode or a selection
// (cyan); the rest light green, as systems that are on.
var cyanCats = map[string]bool{"modes": true, "ifcs": true, "weapons": true, "targeting": true, "view": true,
	"interface": true, "comms": true, "scanning": true, "mining": true, "salvage": true, "quantum": true}

func jsonEq(a, b any) bool {
	return a == b
}

func inList(v any, list []any) bool {
	for _, x := range list {
		if jsonEq(v, x) {
			return true
		}
	}
	return false
}

// actionLook is the state an action shows.
func actionLook(a *Action, t *Tree) (render.Look, bool) {
	s := a.State
	if s == nil {
		return render.Plain, false
	}
	if s.Assumed != "" {
		v, ok := t.Bool("assumed." + s.Assumed)
		if !ok {
			// never pressed since the game started: nothing to guess from
			return render.Plain, false
		}
		on := v
		if s.Set != nil {
			on = v == *s.Set
		}
		if on {
			return render.On, true
		}
		return render.Off, true
	}
	v := t.Get(s.Path)
	if v == nil || inList(v, s.NA) {
		return render.Unknown, false
	}
	if str, ok := v.(string); ok && (str == "lowering" || str == "raising") {
		return render.Moving, false
	}
	if inList(v, s.On) {
		return render.On, false
	}
	return render.Off, false
}

// actionFace is a key that presses a catalog action.
func actionFace(w *world, id string, r *keyRun) (render.Face, time.Time) {
	var dl deadline
	a := w.cat.Get(id)
	f := render.Face{Kind: render.KindAction, Icon: "default", Label: "Choose", Ratio: render.NoRatio}
	if a == nil {
		if id != "" {
			f.Label = "Unknown"
		}
		f.Look = render.Plain
		overlay(&f, r, w, &dl)
		return f, dl.at
	}
	f.Icon, f.Label = a.Icon, a.Short
	if f.Label == "" {
		f.Label = a.Label
	}
	f.Caution, f.Danger = a.Tone == "caution", a.Tone == "danger"
	if cyanCats[a.Cat] {
		f.Accent = render.Cyan
	}
	if !w.online {
		f.Offline = true
	} else {
		f.Look, f.Assumed = actionLook(a, w.t)
		if path := countOf[a.ID]; path != "" {
			// a countermeasure says how many are left, and dims when none are
			if n, ok := w.t.Num(path); ok {
				f.Label += " " + strconv.Itoa(int(n))
				if n < 1 {
					f.Look = render.Off
				}
			}
		}
		if f.Look == render.Moving {
			f.Frame = frameAt(w.now)
			dl.at2(stepAfter(w.now, frameStep))
		}
	}
	overlay(&f, r, w, &dl)
	return f, dl.at
}

// levelOf grades a shown value against its thresholds.
func levelOf(v float64, highBad bool, low, crit float64) uint8 {
	if highBad {
		switch {
		case crit > 0 && v >= crit:
			return render.Critical
		case low > 0 && v >= low:
			return render.Caution
		}
		return render.Nominal
	}
	switch {
	case crit > 0 && v <= crit:
		return render.Critical
	case low > 0 && v <= low:
		return render.Caution
	}
	return render.Nominal
}

// gaugeSettings are a Gauge key's (and dial tab's) choices.
type gaugeSettings struct {
	Field string   `json:"field"`
	Low   *float64 `json:"low"`
	Crit  *float64 `json:"crit"`
	Press string   `json:"press"`
}

func (g gaugeSettings) thresholds(fd *field) (float64, float64) {
	low, crit := fd.Low, fd.Crit
	if g.Low != nil {
		low = *g.Low
	}
	if g.Crit != nil {
		crit = *g.Crit
	}
	return low, crit
}

// reading is one gauge field's value, formatted and graded.
type reading struct {
	ok          bool
	value, unit string
	ratio       int16
	level       uint8
	raw         float64
}

func read(w *world, fd *field, g gaugeSettings) reading {
	rd := reading{ratio: render.NoRatio}
	if fd == nil || !w.online {
		return rd
	}
	v, ok := w.t.Num(fd.Path)
	if !ok {
		return rd
	}
	rd.ok, rd.raw = true, v
	rd.value, rd.unit = fd.format(v)
	shown := v
	if fd.Ratio {
		shown = v * 100
		rd.ratio = int16(math.Round(math.Max(0, math.Min(v, 1)) * 1000))
	}
	low, crit := g.thresholds(fd)
	rd.level = levelOf(shown, fd.HighBad, low, crit)
	if fd.ID == "boost" {
		if c, _ := w.t.Bool("ship.boost.crit"); c {
			rd.level = render.Critical
		}
	}
	return rd
}

func gaugeFace(w *world, g gaugeSettings, r *keyRun) (render.Face, time.Time) {
	var dl deadline
	fd := fieldByID(g.Field)
	f := render.Face{Kind: render.KindGauge, Ratio: render.NoRatio, Caption: "Gauge"}
	if fd == nil {
		f.Look = render.Unknown
		f.Caption = "Choose"
		overlay(&f, r, w, &dl)
		return f, dl.at
	}
	f.Caption = fd.Caption
	rd := read(w, fd, g)
	switch {
	case !w.online:
		f.Offline = true
	case !rd.ok:
		f.Look = render.Unknown
	default:
		f.Value, f.Unit, f.Ratio, f.Level = rd.value, rd.unit, rd.ratio, rd.level
	}
	if !fd.Ratio {
		f.Ratio = render.NoRatio
	}
	overlay(&f, r, w, &dl)
	return f, dl.at
}

func lampFace(w *world, id string, r *keyRun) (render.Face, time.Time) {
	var dl deadline
	code := strings.ToUpper(id)
	for _, l := range lamps {
		if l.ID == id {
			code = l.Code
		}
	}
	f := render.Face{Kind: render.KindLamp, Value: code, Ratio: render.NoRatio}
	if !w.online {
		f.Offline = true
		overlay(&f, r, w, &dl)
		return f, dl.at
	}
	v, ok := w.t.Num("ship.ann." + id)
	switch {
	case !ok:
		f.Look = render.Unknown
	case v == 1:
		f.Look = render.Off
	case v == 2 || v == 3:
		f.Level, f.Blink = render.Caution, v == 2
	case v >= 4:
		f.Level, f.Blink = render.Warning, v == 4
	}
	if f.Blink {
		f.Frame = blinkAt(w.now)
		dl.at2(stepAfter(w.now, blinkStep))
	}
	overlay(&f, r, w, &dl)
	return f, dl.at
}

// topAlert is the most severe alert not yet acknowledged here, the newest
// first among equals, and how many others are on.
func topAlert(w *world) (*alertEntry, int) {
	var top *alertEntry
	n := 0
	for _, a := range w.alerts {
		if a.Acked || (!a.Until.IsZero() && !w.now.Before(a.Until)) {
			continue
		}
		n++
		if top == nil || a.Sev > top.Sev || (a.Sev == top.Sev && a.Since.After(top.Since)) {
			top = a
		}
	}
	if n > 0 {
		n--
	}
	return top, n
}

func alertFace(w *world, r *keyRun) (render.Face, time.Time) {
	var dl deadline
	f := render.Face{Kind: render.KindAlert, Label: "All clear", Ratio: render.NoRatio}
	if !w.online {
		f.Offline, f.Label = true, "Alerts"
		overlay(&f, r, w, &dl)
		return f, dl.at
	}
	for _, a := range w.alerts {
		if !a.Acked && !a.Until.IsZero() && w.now.Before(a.Until) {
			dl.at2(a.Until)
		}
	}
	if top, more := topAlert(w); top != nil {
		f.Text, f.Level, f.More = top.Text, uint8(top.Sev), uint8(min(more, 99))
		if top.Sev == render.Critical {
			f.Blink = true
			f.Frame = blinkAt(w.now)
			dl.at2(stepAfter(w.now, blinkStep))
		}
	}
	overlay(&f, r, w, &dl)
	return f, dl.at
}

// clock formats seconds as m:ss, or h:mm:ss past an hour.
func clock(s float64) string {
	n := int(math.Ceil(s))
	if n < 0 {
		n = 0
	}
	if n >= 3600 {
		return strconv.Itoa(n/3600) + ":" + two(n/60%60) + ":" + two(n%60)
	}
	return strconv.Itoa(n/60) + ":" + two(n%60)
}

func two(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// shortPlace trims a destination for a small key: "Baijini Point" stays,
// "ARC-L1 Wide Forest Station" keeps its first words.
func shortPlace(s string) string {
	if len(s) <= 14 {
		return s
	}
	words := strings.Fields(s)
	out := ""
	for _, wd := range words {
		if len(out)+len(wd)+1 > 14 && out != "" {
			break
		}
		if out != "" {
			out += " "
		}
		out += wd
	}
	return out
}

// quantumPhase is the drive's story as the deck tells it: none, off, idle,
// spooling, ready, travel, cool.
func quantumPhase(t *Tree) (phase string, spool, cal float64) {
	if t.Get("ship.q") == nil {
		return "none", 0, 0
	}
	st := t.Str("ship.q.state")
	spool, _ = t.Num("ship.q.spool")
	cal, _ = t.Num("ship.q.cal")
	if st == "align" {
		if spool >= 0.999 && cal >= 0.999 {
			return "ready", spool, cal
		}
		return "spooling", spool, cal
	}
	if st == "" {
		st = "idle"
	}
	return st, spool, cal
}

func quantumFace(w *world, r *keyRun) (render.Face, time.Time) {
	var dl deadline
	f := render.Face{Kind: render.KindQuantum, Ratio: 0, Caption: "Quantum"}
	if !w.online {
		f.Offline = true
		overlay(&f, r, w, &dl)
		return f, dl.at
	}
	phase, spool, cal := quantumPhase(w.t)
	dest := w.t.Str("ship.q.dest")
	switch phase {
	case "none":
		f.Look = render.Unknown
		if w.t.Get("ship") != nil {
			f.Look, f.Caption = render.Plain, "No drive"
		}
	case "off":
		f.Look, f.Value, f.Caption = render.Off, "OFF", "Quantum"
	case "idle":
		f.Value, f.Caption = "IDLE", "Quantum"
		if mm := w.t.Str("ship.mm"); mm == "scm" {
			f.Caption = "Needs NAV"
		} else if dest != "" {
			f.Caption = shortPlace(dest)
		}
	case "spooling":
		p := math.Min(spool, cal)
		f.Ratio = int16(p * 1000)
		f.Value, f.Caption, f.Accent, f.Look = strconv.Itoa(int(p*100))+"%", "Spooling", render.Cyan, render.Moving
	case "ready":
		f.Ratio, f.Value, f.Accent, f.Look = 1000, "READY", render.Green, render.On
		f.Caption = "Hold to jump"
		if dest != "" {
			f.Caption = shortPlace(dest)
		}
	case "travel":
		eta, _ := w.t.Num("ship.q.eta")
		f.Value, f.Accent, f.Look = clock(eta), render.Cyan, render.On
		if w.trip > 0 {
			f.Ratio = int16(math.Max(0, math.Min(1, 1-eta/w.trip)) * 1000)
		}
		f.Caption = "Traveling"
		if dest != "" {
			f.Caption = shortPlace(dest)
		}
	case "cool":
		f.Ratio = int16(math.Max(0, math.Min(spool, 1)) * 1000)
		f.Value, f.Caption, f.Accent = "COOL", "Cooldown", render.Amber
	}
	overlay(&f, r, w, &dl)
	return f, dl.at
}

func shieldsFace(w *world, r *keyRun) (render.Face, time.Time) {
	var dl deadline
	f := render.Face{Kind: render.KindShields, Label: "Shields", Ratio: render.NoRatio, Shields: [4]int16{-1, -1, -1, -1}}
	if !w.online {
		f.Offline = true
		overlay(&f, r, w, &dl)
		return f, dl.at
	}
	lv, ok := w.t.Num("ship.shields.level")
	if !ok {
		f.Look = render.Unknown
		overlay(&f, r, w, &dl)
		return f, dl.at
	}
	f.Value = strconv.Itoa(int(math.Round(lv * 100)))
	f.Level = levelOf(lv*100, false, 50, 25)
	if f.Level == render.Caution {
		f.Level = render.Nominal // the arcs tell the faces; the number only reddens when it's critical
	}
	for i := 0; i < 4; i++ {
		if v, ok := w.t.Num("ship.shields.faces." + strconv.Itoa(i)); ok {
			f.Shields[i] = int16(math.Round(math.Max(0, math.Min(v, 1)) * 1000))
		}
	}
	overlay(&f, r, w, &dl)
	return f, dl.at
}

func infoFace(w *world, id string, r *keyRun) (render.Face, time.Time) {
	var dl deadline
	f := render.Face{Kind: render.KindInfo, Ratio: render.NoRatio, Accent: render.Cyan}
	for _, x := range infoFields {
		if x.ID == id {
			f.Caption = x.Label
		}
	}
	if !w.online {
		f.Offline = true
		overlay(&f, r, w, &dl)
		return f, dl.at
	}
	t := w.t
	switch id {
	case "location":
		path, _ := t.Get("me.loc.path").([]any)
		if len(path) == 0 {
			f.Look = render.Unknown
			break
		}
		f.Text, _ = path[len(path)-1].(string)
		if a, _ := t.Bool("me.loc.armistice"); a {
			f.Caption, f.Look, f.Accent = "Armistice", render.On, render.Green
		}
	case "juris":
		if f.Text = t.Str("me.loc.juris"); f.Text == "" {
			f.Look = render.Unknown
		}
	case "crime":
		v, ok := t.Num("me.crime")
		if !ok {
			f.Look = render.Unknown
			break
		}
		f.Value = strconv.Itoa(int(v))
		if v > 0 {
			f.Level = render.Warning
		}
	case "contract":
		if t.Get("me.contract") == nil {
			if t.Get("me") == nil {
				f.Look = render.Unknown
			} else {
				f.Value, f.Level = "NONE", render.Nominal
				f.Caption = "Contract"
			}
			break
		}
		f.Text = t.Str("me.contract.title")
		done, _ := t.Num("me.contract.done")
		total, _ := t.Num("me.contract.total")
		if total > 0 {
			f.Ratio = int16(math.Max(0, math.Min(done/total, 1)) * 1000)
		}
		if ends, ok := t.Num("me.contract.ends"); ok {
			left := time.UnixMilli(int64(ends)).Sub(w.now)
			f.Caption = timeLeft(left)
			if left > 0 {
				// the caption changes once a minute (once a second in the last one)
				step := time.Minute
				if left < 2*time.Minute {
					step = time.Second
				}
				dl.at2(w.now.Add(left % step).Add(time.Millisecond))
			}
		}
	case "ship":
		name := t.Str("ship.name")
		if name == "" {
			f.Look = render.Unknown
			break
		}
		f.Text = name
		if mfr := t.Str("ship.mfr"); mfr != "" {
			f.Caption = mfr
		}
	case "op":
		op := t.Str("me.op")
		if op == "" {
			f.Look = render.Unknown
			break
		}
		f.Value, f.Look = strings.ToUpper(opName(op)), render.On
	case "mm":
		mm := t.Str("ship.mm")
		if mm == "" {
			f.Look = render.Unknown
			break
		}
		f.Value, f.Look = strings.ToUpper(mm), render.On
		if ready, ok := t.Bool("ship.mmReady"); ok && !ready {
			f.Accent, f.Look = render.Amber, render.Moving
			f.Frame = frameAt(w.now)
			dl.at2(stepAfter(w.now, frameStep))
		}
	default:
		f.Caption, f.Look = "Choose", render.Unknown
	}
	overlay(&f, r, w, &dl)
	return f, dl.at
}

func timeLeft(d time.Duration) string {
	switch {
	case d <= 0:
		return "Time up"
	case d < 2*time.Minute:
		return clock(d.Seconds()) + " left"
	case d < 100*time.Minute:
		return strconv.Itoa(int(d.Minutes())) + " min left"
	}
	return strconv.Itoa(int(d.Hours())) + " h left"
}

// statusFace is the link: LIVE when telemetry flows, KEYS when only the
// key path works, OFFLINE when the game can't be reached.
func statusFace(w *world, r *keyRun) (render.Face, time.Time) {
	var dl deadline
	f := render.Face{Kind: render.KindStatus, Ratio: render.NoRatio}
	if !w.online {
		f.Offline, f.Value = true, "Not running"
		overlay(&f, r, w, &dl)
		return f, dl.at
	}
	tel := w.t.Str("link.telemetry")
	keys, _ := w.t.Bool("link.keys")
	game := w.t.Str("link.game")
	switch {
	case tel == "live":
		f.Value, f.Accent = "LIVE", render.Green
	case tel == "stale":
		f.Value, f.Accent = "STALE", render.Amber
	case keys && game != "" && game != "offline":
		f.Value, f.Accent = "KEYS", render.Amber
	default:
		f.Value, f.Accent = "OFFLINE", render.Red
	}
	if w.rtt > 0 {
		ms := int(math.Round(float64(w.rtt) / float64(time.Millisecond)))
		f.Text = strconv.Itoa(max(ms, 1)) + " ms"
	}
	if w.t.Str("link.actionsOff") != "" && f.Value != "OFFLINE" {
		// the game's own actions are off in the game: everything goes by keys
		f.Text, f.Accent = "Actions off", render.Amber
	}
	overlay(&f, r, w, &dl)
	return f, dl.at
}

// viewFace is a View key: a saved camera view, its number large.
func viewFace(w *world, slot string, r *keyRun) (render.Face, time.Time) {
	var dl deadline
	f := render.Face{Kind: render.KindView, Icon: "view-load", Value: slot, Label: "View " + slot, Accent: render.Cyan, Ratio: render.NoRatio}
	if slot == "" {
		f.Value, f.Label, f.Look = "?", "Choose", render.Unknown
	}
	f.Offline = !w.online
	overlay(&f, r, w, &dl)
	if r != nil && r.down && !r.fired && w.online && slot != "" {
		// held: the bar fills toward the save
		held := w.now.Sub(r.downAt)
		step := saveAfter / render.ArmSteps
		n := min(int(held/step)+1, render.ArmSteps)
		f.Arm, f.Note = uint8(n), "Save"
		dl.at2(r.downAt.Add(step * time.Duration(n)))
	}
	return f, dl.at
}

// stationView is what a Station key knows about its deck.
type stationView struct {
	page    int  // the profile page the deck shows, -1 unknown
	follow  bool // the deck follows the game
	profile bool // the deck can switch pages (it has a SpoolUp profile)
}

func stationFace(w *world, which string, dv stationView, r *keyRun) (render.Face, time.Time) {
	var dl deadline
	f := render.Face{Kind: render.KindAction, Accent: render.Cyan, Ratio: render.NoRatio}
	n := w.cat.Pages()
	switch which {
	case "follow":
		f.Icon, f.Label = "live", "Follow"
		if dv.follow {
			f.Look = render.On
		} else {
			f.Look = render.Off
		}
	case "next", "prev":
		f.Icon = "chevron-right"
		step := 1
		if which == "prev" {
			f.Icon, step = "chevron-left", -1
		}
		f.Label = "Stations"
		if n > 0 && dv.page >= 0 {
			_, f.Label = w.cat.PageLook(((dv.page+step)%n + n) % n)
		}
	case "more":
		f.Icon = "chevron-right"
		_, f.Label = w.cat.PageLook(w.cat.PageIndex(morePage(dv.page, w.cat)))
	default:
		i := w.cat.PageIndex(which)
		if i < 0 {
			f.Icon, f.Label = "stations", "Station"
			break
		}
		f.Icon, f.Label = w.cat.PageLook(i)
		if dv.page == i {
			f.Look = render.On
		}
	}
	overlay(&f, r, w, &dl)
	return f, dl.at
}

// ---------- dials ----------

// dialFace draws a dial's touch-strip segment. sel is the dial's current
// choice (a tab, a system, a mode).
func dialFace(w *world, kind string, sel int, r *keyRun) (render.Strip, time.Time) {
	var dl deadline
	s := render.Strip{Ratio: render.NoRatio, Tape: -1, Sel: -1, Offline: !w.online}
	switch kind {
	case "instruments", "ship":
		tabs := instrumentTabs
		if kind == "ship" {
			tabs = shipTabs
		}
		sel = ((sel % len(tabs)) + len(tabs)) % len(tabs)
		fd := fieldByID(tabs[sel])
		s.Tabs, s.Tab, s.Caption = uint8(len(tabs)), uint8(sel), fd.Caption
		rd := read(w, fd, gaugeSettings{})
		if !rd.ok {
			s.Unknown = true
			break
		}
		s.Value, s.Unit, s.Level = rd.value, rd.unit, rd.level
		if fd.Ratio {
			s.Ratio = rd.ratio
		}
		if fd.TapeStep > 0 {
			frac := math.Mod(rd.raw/fd.TapeStep, 1)
			if frac < 0 {
				frac++
			}
			s.Tape = int16(frac * render.TapeStep)
		}
	case "power":
		s.Kind = render.StripSystems
		s.Sel = int8(((sel % 3) + 3) % 3)
		for i, ps := range powerSystems {
			it := render.Item{Label: ps.Label, State: -1}
			if v, ok := w.t.Bool(ps.Path); ok {
				it.State = 0
				if v {
					it.State = 1
				}
			}
			s.Items[i] = it
		}
		if w.t.Get("ship.power") == nil {
			s.Unknown = true
		}
	case "quantum":
		s.Caption, s.Accent = "Quantum", render.Cyan
		phase, spool, cal := quantumPhase(w.t)
		dest := w.t.Str("ship.q.dest")
		switch phase {
		case "none":
			s.Unknown = true
		case "off":
			s.Value, s.Caption = "OFF", "Quantum drive"
		case "idle":
			s.Value, s.Hint = "IDLE", "Push to spool"
			if w.t.Str("ship.mm") == "scm" {
				s.Hint = "Needs NAV"
			}
		case "spooling":
			p := math.Min(spool, cal)
			s.Caption, s.Value, s.Unit, s.Ratio = "Spooling", strconv.Itoa(int(p*100)), "%", int16(p*1000)
		case "ready":
			s.Caption, s.Value, s.Ratio, s.Accent, s.Hint = "Ready", "READY", 1000, render.Green, "Hold to jump"
		case "travel":
			eta, _ := w.t.Num("ship.q.eta")
			s.Caption, s.Value = "Traveling", clock(eta)
			if w.trip > 0 {
				s.Ratio = int16(math.Max(0, math.Min(1, 1-eta/w.trip)) * 1000)
			}
		case "cool":
			s.Caption, s.Value, s.Level = "Cooldown", "COOL", render.Caution
			s.Ratio = int16(math.Max(0, math.Min(spool, 1)) * 1000)
		}
		if dest != "" && phase != "none" && s.Hint == "" {
			// the place, unless a hint needs the room (what to do comes first)
			s.Caption += " · " + shortPlace(dest)
		}
	case "opmode":
		s.Kind, s.Caption, s.Hint = render.StripChoice, "Operator mode", "Push to set"
		n := len(opModes)
		sel = ((sel % n) + n) % n
		s.Tabs, s.Tab = 0, 0
		cur := w.t.Str("me.op")
		for i, d := range []int{-1, 0, 1} {
			m := opModes[((sel+d)%n+n)%n]
			s.Items[i] = render.Item{Label: m.Name, Mark: m.ID == cur}
		}
		if cur == "" {
			s.Unknown = true
		}
	case "camera":
		// the game reports nothing about the camera: no state, only the
		// two ways the dial turns and what a push does
		f := cameraFn(sel)
		n := len(cameraFns)
		s.Kind, s.Caption, s.Hint = render.StripStep, f.Name, "Push · "+f.PushWord
		s.Tabs, s.Tab = uint8(n), uint8(((sel%n)+n)%n)
		s.Items[0] = render.Item{Label: f.DecWord}
		s.Items[2] = render.Item{Label: f.IncWord}
		if r != nil && w.now.Before(r.stepUntil) {
			s.Step = r.stepDir
			dl.at2(r.stepUntil)
		}
		if r != nil && r.down {
			s.Items[1] = render.Item{Label: f.PushWord, Mark: true}
		}
	}
	if r != nil && r.flash != "" && w.now.Before(r.flashUntil) {
		s.Flash = r.flash
		dl.at2(r.flashUntil)
	}
	return s, dl.at
}

// refusal is the word a refused press of a shows (PROTOCOL §3 `err`): why,
// in one word the player can act on.
func refusal(err string, a *Action, t *Tree) string {
	switch err {
	case "focus":
		return "FOCUS" // Star Citizen isn't the window in front
	case "unbound":
		if a != nil && a.Trigger && t.Str("link.actionsOff") != "" {
			return "OFF" // the game's actions are off in the game, and there is no key
		}
		return "UNBOUND"
	case "inactive", "seat", "mode":
		// the action's map isn't active: on-foot actions in a seat, a
		// tool outside its operator mode or with the engines off
		if err == "seat" || (err == "inactive" && a != nil && (a.Cat == "emotes" || a.Cat == "foot") && t.Str("me.loco") == "seat") {
			return "SEAT"
		}
		return "MODE"
	case "off":
		return "OFF"
	case "filtered":
		return "MENU"
	case "rate":
		return "RATE"
	case "offline":
		return "NO GAME"
	}
	return "REFUSED"
}
