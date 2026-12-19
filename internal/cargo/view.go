package cargo

import (
	"encoding/json"
	"math"
	"strings"

	"spoolup/internal/store"
)

// The view is what every surface reads: the `cargo` root of the state tree
// (small leaves), the cargo.run / cargo.plan / cargo.fleet messages (whole
// lists, too big for patches), and the assistant's tools. It is rebuilt on
// the engine's goroutine and never changed after, so any goroutine may read it.

// Leaves of the `cargo` state root, in order.
var Leaves = []string{"on", "run", "now", "lines", "plan", "offer", "fleet", "prefs", "ask", "proposals"}

// Messages the core sends whole to clients that asked for `cargo`.
var Messages = []string{"cargo.run", "cargo.plan", "cargo.fleet"}

// Line colors: fixed per letter (the cargo-tag enamels of the design).
var lineColors = []string{"#6a83a1", "#3f8c84", "#cbc1a3", "#858a45", "#d06a2c", "#94493a", "#c9a93c", "#7a6a8c"}

func colorOf(tag string) string {
	if tag == "" {
		return lineColors[0]
	}
	n := 0
	for _, r := range tag {
		n = n*26 + int(r-'A')
	}
	return lineColors[((n%len(lineColors))+len(lineColors))%len(lineColors)]
}

// FieldEv is a field's evidence.
type FieldEv struct {
	T   string `json:"t"`
	Src string `json:"src,omitempty"`
	At  int64  `json:"at,omitempty"`
}

// TrailView is a value a field had before.
type TrailView struct {
	F   string          `json:"f"`
	V   json.RawMessage `json:"v"`
	T   string          `json:"t"`
	Src string          `json:"src,omitempty"`
	At  int64           `json:"at,omitempty"`
}

// LineView is one cargo line.
type LineView struct {
	ID       string             `json:"id"`
	Contract string             `json:"contract"`
	Tag      string             `json:"tag"`
	Color    string             `json:"color"`
	Title    string             `json:"title"`
	Giver    string             `json:"giver"`
	Cargo    string             `json:"cargo"`
	SCU      int                `json:"scu"`
	Boxes    int                `json:"boxes,omitempty"`
	Unit     string             `json:"unit,omitempty"`
	Moved    int                `json:"moved"`
	From     string             `json:"from"`
	To       string             `json:"to"`
	FromName string             `json:"fromName"`
	ToName   string             `json:"toName"`
	FromCode string             `json:"fromCode"`
	ToCode   string             `json:"toCode"`
	Pay      int64              `json:"pay"`
	Due      int64              `json:"due"`
	State    string             `json:"state"`
	Risk     string             `json:"risk,omitempty"`
	Raw      string             `json:"raw,omitempty"`
	Stow     int                `json:"stow,omitempty"`
	T        map[string]string  `json:"t"`
	Ev       map[string]FieldEv `json:"ev,omitempty"`
	Trail    []TrailView        `json:"trail,omitempty"`
}

// ContractView is one contract.
type ContractView struct {
	ID      string             `json:"id"`
	Tag     string             `json:"tag"`
	Color   string             `json:"color"`
	Title   string             `json:"title"`
	Giver   string             `json:"giver"`
	Type    string             `json:"type,omitempty"`
	State   string             `json:"state"`
	CID     string             `json:"cid,omitempty"`
	MID     string             `json:"mid,omitempty"`
	Link    string             `json:"link,omitempty"`
	Conf    int                `json:"conf,omitempty"`
	Pay     int64              `json:"pay"`
	Paid    int64              `json:"paid,omitempty"`
	Awarded int64              `json:"awarded,omitempty"`
	Short   bool               `json:"short,omitempty"`
	Due     int64              `json:"due"`
	Accept  int64              `json:"accept"`
	Obj     string             `json:"obj,omitempty"`
	Lines   []string           `json:"lines"`
	T       map[string]string  `json:"t"`
	Ev      map[string]FieldEv `json:"ev,omitempty"`
	Trail   []TrailView        `json:"trail,omitempty"`
}

// RunStop is a stop the run made.
type RunStop struct {
	N      int    `json:"n"`
	Place  string `json:"place"`
	Name   string `json:"name"`
	Code   string `json:"code"`
	Arrive int64  `json:"arrive"`
	Depart int64  `json:"depart,omitempty"`
	Ticked bool   `json:"ticked,omitempty"`
}

// PayoutView is one payout.
type PayoutView struct {
	ID       string `json:"id"`
	Contract string `json:"contract"`
	Tag      string `json:"tag"`
	Amount   int64  `json:"amount"`
	Expected int64  `json:"expected,omitempty"`
	Short    bool   `json:"short,omitempty"`
	At       int64  `json:"at"`
	T        string `json:"t"`
}

// JournalEntry is one line of the run log.
type JournalEntry struct {
	At   int64  `json:"at"`
	Text string `json:"text"`
}

// RunView is the open run (or the last one).
type RunView struct {
	ID        string         `json:"id"`
	State     string         `json:"state"`
	Ship      string         `json:"ship"`
	ShipName  string         `json:"shipName"`
	Class     string         `json:"class"`
	Cap       int            `json:"cap"`
	Started   int64          `json:"started"`
	Ended     int64          `json:"ended,omitempty"`
	Earned    int64          `json:"earned"`
	Contracts []ContractView `json:"contracts"`
	Lines     []LineView     `json:"lines"`
	Stops     []RunStop      `json:"stops"`
	Payouts   []PayoutView   `json:"payouts"`
	Journal   []JournalEntry `json:"journal"`
}

// StopView is one stop of the plan.
type StopView struct {
	N         int      `json:"n"`
	Place     string   `json:"place"`
	Name      string   `json:"name"`
	Code      string   `json:"code"`
	Arrive    int64    `json:"arrive"`
	Depart    int64    `json:"depart"`
	Drops     []string `json:"drops"`
	Loads     []string `json:"loads"`
	DropLines []string `json:"dropLines"`
	LoadLines []string `json:"loadLines"` // stow order: first is deepest
	Hold      int      `json:"hold"`
	Fill      float64  `json:"fill"`
	Est       bool     `json:"est"` // the leg here is an estimate
	Via       []string `json:"via,omitempty"`
	Late      []string `json:"late,omitempty"`
	Dug       []string `json:"dug,omitempty"`
	Reason    string   `json:"reason"`
	Here      bool     `json:"here,omitempty"` // the player is at it now
}

// PlanView is the plan for the open run.
type PlanView struct {
	Rev      int                `json:"rev"`
	Solver   string             `json:"solver"`
	OK       bool               `json:"ok"`
	At       int64              `json:"at"`
	Total    float64            `json:"total"` // seconds to the last drop
	Pay      int64              `json:"pay"`
	PerHour  int64              `json:"perHour"`
	Peak     int                `json:"peak"`
	Cap      int                `json:"cap"`
	CapEst   bool               `json:"capEst"`
	DeadHead float64            `json:"deadHead"`
	Late     []string           `json:"late"`
	Digs     []string           `json:"digs"`
	Held     []Held             `json:"held"`
	Breaks   []Break            `json:"breaks"`
	Stops    []StopView         `json:"stops"`
	Slack    map[string]float64 `json:"slack"` // tag → seconds at the plan's time
}

// NowView is the moment: where, what next, how long.
type NowView struct {
	Phase     string             `json:"phase"` // idle, board, load, route, drop, qtexit
	Place     string             `json:"place,omitempty"`
	PlaceCode string             `json:"placeCode,omitempty"`
	Next      string             `json:"next,omitempty"`
	NextCode  string             `json:"nextCode,omitempty"`
	ETA       float64            `json:"eta"`
	Slack     map[string]float64 `json:"slack"`
	Hold      int                `json:"hold"`
	Cap       int                `json:"cap"`
	Ship      string             `json:"ship,omitempty"`
	QT        string             `json:"qt,omitempty"`
}

// ShipView is one ship of the fleet.
type ShipView struct {
	ID       string `json:"id"`
	Class    string `json:"class"`
	Name     string `json:"name"`
	Maker    string `json:"maker"`
	Nick     string `json:"nick"`
	Cap      int    `json:"cap"`
	CapTag   string `json:"capTag"`
	Grid     string `json:"grid,omitempty"`
	Src      string `json:"src"`
	Selected bool   `json:"selected"`
	Live     bool   `json:"live"`
	Pref     string `json:"pref,omitempty"`
}

// FleetView is the fleet.
type FleetView struct {
	Ships    []ShipView `json:"ships"`
	Live     string     `json:"live"`
	Selected string     `json:"selected"`
}

// ProposalView is something waiting for KEEP or DROP.
type ProposalView struct {
	ID      string          `json:"id"`
	From    string          `json:"from"` // assistant, offer
	Kind    string          `json:"kind"` // plan, pref, offer, fix
	Summary string          `json:"summary"`
	At      int64           `json:"at"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// View is everything at one moment.
type View struct {
	At        int64          `json:"at"`
	Run       *RunView       `json:"run"`
	Plan      *PlanView      `json:"plan"`
	Now       NowView        `json:"now"`
	Fleet     FleetView      `json:"fleet"`
	Prefs     []PrefRow      `json:"prefs"`
	Offer     *OfferResult   `json:"offer"`
	Asks      []Ask          `json:"asks"`
	Proposals []ProposalView `json:"proposals"`
	Places    []PlaceView    `json:"-"`

	Leaves   map[string]json.RawMessage `json:"-"`
	Messages map[string]json.RawMessage `json:"-"`

	in *planIn
	ps *planState
}

// PlaceView is a known place.
type PlaceView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Code   string `json:"code"`
	Body   string `json:"body,omitempty"`
	System string `json:"system,omitempty"`
	Juris  string `json:"juris,omitempty"`
	T      string `json:"t"`
}

func tagsMap(en *store.Entity, fields ...string) map[string]string {
	m := map[string]string{}
	for _, f := range fields {
		m[f] = string(en.TagOf(f))
	}
	return m
}

func evMap(en *store.Entity) map[string]FieldEv {
	m := make(map[string]FieldEv, len(en.F))
	for k, f := range en.F {
		t := string(f.T)
		if t == "" {
			t = string(store.Unknown)
		}
		m[k] = FieldEv{T: t, Src: f.Src, At: f.At}
	}
	return m
}

func trailOf(en *store.Entity) []TrailView {
	var out []TrailView
	for _, w := range en.Trail {
		out = append(out, TrailView{F: w.F, V: w.V, T: string(w.T), Src: w.Src, At: w.At})
	}
	return out
}

var lineFields = []string{"cargo", "scu", "boxes", "from", "to", "moved", "state"}
var contractFields = []string{"title", "giver", "pay", "due", "state"}

func (e *Engine) buildView() *View {
	t := &e.t
	now := e.clock()
	t.settleAsks()
	v := &View{At: now, Asks: append([]Ask{}, t.asks...), Offer: t.offer, Prefs: loadPrefs(e.st).rows(), Proposals: []ProposalView{}}
	if v.Asks == nil {
		v.Asks = []Ask{}
	}
	if e.plan != nil {
		v.in, v.ps = e.plan.in, e.plan
	}
	tagOf := map[string]string{}
	if t.run != "" {
		v.Run = e.runView(now, tagOf)
	}
	if e.plan != nil && e.plan.out != nil && t.run != "" {
		v.Plan = e.planView(now)
	}
	v.Fleet = e.fleetView()
	v.Now = e.nowView(v, now)
	e.st.Each(store.KProposal, func(en *store.Entity) bool {
		if en.Str("state") == "open" {
			v.Proposals = append(v.Proposals, ProposalView{ID: en.ID, From: en.Str("from"), Kind: en.Str("kind"),
				Summary: en.Str("summary"), At: int64(en.Num("at")), Data: en.F["data"].V})
		}
		return true
	})
	e.st.Each(store.KPlace, func(en *store.Entity) bool {
		v.Places = append(v.Places, PlaceView{ID: en.ID, Name: en.Str("name"), Code: en.Str("code"), Body: en.Str("body"),
			System: en.Str("system"), Juris: en.Str("juris"), T: string(en.TagOf("name"))})
		return true
	})
	e.leaves(v)
	return v
}

func (e *Engine) runView(now int64, tagOf map[string]string) *RunView {
	t := &e.t
	en, ok := e.st.Get(store.KRun, t.run)
	if !ok {
		return nil
	}
	var r store.Run
	_ = en.Decode(&r)
	rv := &RunView{ID: t.run, State: r.State, Ship: r.Ship, Class: r.Class, Cap: r.Cap, Started: r.Started, Ended: r.Ended,
		Contracts: []ContractView{}, Lines: []LineView{}, Stops: []RunStop{}, Payouts: []PayoutView{}, Journal: []JournalEntry{}}
	if s, ok := e.st.Get(store.KShip, r.Ship); ok {
		rv.ShipName = s.Str("name")
	}
	for _, cid := range t.contracts {
		c, cen, ok := t.contract(cid)
		if !ok {
			continue
		}
		tagOf[cid] = c.Tag
		cv := ContractView{ID: cid, Tag: c.Tag, Color: colorOf(c.Tag), Title: c.Title, Giver: c.Giver, Type: c.Type, State: c.State,
			CID: c.CID, MID: c.MID, Link: c.Link, Conf: c.Conf, Pay: c.Pay, Paid: int64(cen.Num("paid")), Awarded: int64(cen.Num("awarded")),
			Short: cen.Bool("short"), Due: c.Due, Accept: c.Accept, Obj: c.Obj, Lines: []string{},
			T: tagsMap(&cen, contractFields...), Ev: evMap(&cen), Trail: trailOf(&cen)}
		for _, lid := range t.lines[cid] {
			l, len_, ok := t.line(lid)
			if !ok {
				continue
			}
			cv.Lines = append(cv.Lines, lid)
			from := t.fromOf(cid, &l)
			to := l.To
			if to == "" || strings.HasPrefix(to, "name:") {
				to = e.gaz.resolve(l.ToName)
			}
			lv := LineView{ID: lid, Contract: cid, Tag: c.Tag, Color: colorOf(c.Tag), Title: c.Title, Giver: c.Giver, Cargo: l.Cargo,
				SCU: l.SCU, Boxes: l.Boxes, Unit: len_.Str("unit"), Moved: l.Moved, From: from, To: to, FromName: l.FromName, ToName: l.ToName,
				FromCode: codeOrEmpty(e.gaz, from), ToCode: codeOrEmpty(e.gaz, to), Due: c.Due, State: l.State, Risk: len_.Str("risk"),
				Raw: l.Raw, Stow: int(len_.Num("stow")), T: tagsMap(&len_, lineFields...), Ev: evMap(&len_), Trail: trailOf(&len_)}
			if lv.FromName == "" && from != "" {
				lv.FromName = e.gaz.name(from)
			}
			if lv.ToName == "" && to != "" {
				lv.ToName = e.gaz.name(to)
			}
			if l.From == "" && l.FromName == "" && from != "" {
				lv.T["from"] = string(store.Est) // where it was accepted
			}
			lv.T["pay"], lv.T["due"] = cv.T["pay"], cv.T["due"]
			if cv.Pay > 0 {
				lv.Pay = cv.Pay
			}
			rv.Lines = append(rv.Lines, lv)
		}
		rv.Contracts = append(rv.Contracts, cv)
	}
	e.st.Each(store.KStop, func(s *store.Entity) bool {
		if s.Str("run") == t.run {
			p := s.Str("place")
			rv.Stops = append(rv.Stops, RunStop{N: int(s.Num("n")), Place: p, Name: e.gaz.name(p), Code: e.gaz.code(p),
				Arrive: int64(s.Num("arrive")), Depart: int64(s.Num("depart")), Ticked: s.Bool("ticked")})
		}
		return true
	})
	e.st.Each(store.KPayout, func(p *store.Entity) bool {
		c := p.Str("contract")
		if tg, ok := tagOf[c]; ok || (c == "" && int64(p.Num("at")) >= r.Started) {
			rv.Payouts = append(rv.Payouts, PayoutView{ID: p.ID, Contract: c, Tag: tg, Amount: int64(p.Num("amount")),
				Expected: int64(p.Num("expected")), Short: p.Bool("short"), At: int64(p.Num("at")), T: string(p.TagOf("amount"))})
			if ok {
				rv.Earned += int64(p.Num("amount"))
			}
		}
		return true
	})
	if j, ok := en.F["journal"]; ok {
		_ = json.Unmarshal(j.V, &rv.Journal)
	}
	return rv
}

func codeOrEmpty(g *gazetteer, id string) string {
	if id == "" {
		return ""
	}
	return g.code(id)
}

func (e *Engine) planView(now int64) *PlanView {
	ps := e.plan
	out := ps.out
	in := ps.in
	pv := &PlanView{Rev: e.planRev, Solver: out.Solver, OK: out.OK, At: in.now, Total: math.Round(out.Time), Pay: int64(out.Pay),
		PerHour: int64(math.Round(out.PerHour)), Peak: out.Peak, Cap: in.cap, CapEst: in.capEst, DeadHead: math.Round(out.DeadHead),
		Late: tagsOf(ps, out.Late), Digs: tagsOf(ps, out.Dug), Held: append([]Held{}, ps.held...), Breaks: append([]Break{}, ps.breaks...),
		Stops: []StopView{}, Slack: map[string]float64{}}
	ms := func(sec float64) int64 { return in.now + int64(sec*1000) }
	for i, st := range out.Stops {
		place := ps.places[st.Place]
		sv := StopView{N: i + 1, Place: place, Name: in.gaz.name(place), Code: in.gaz.code(place), Arrive: ms(st.Arrive), Depart: ms(st.Depart),
			Drops: []string{}, Loads: []string{}, DropLines: []string{}, LoadLines: []string{}, Hold: st.Hold, Est: st.EstLeg,
			Late: tagsOf(ps, st.Late), Dug: tagsOf(ps, st.Dug), Reason: st.Reason, Here: i == 0 && place == e.t.stopAt}
		if in.cap > 0 {
			sv.Fill = math.Round(float64(st.Hold)/float64(in.cap)*100) / 100
		}
		for _, j := range st.Drops {
			sv.Drops = append(sv.Drops, ps.jobs[j].Tag)
			sv.DropLines = append(sv.DropLines, ps.jobs[j].ID)
		}
		for _, j := range st.Loads {
			sv.Loads = append(sv.Loads, ps.jobs[j].Tag)
			sv.LoadLines = append(sv.LoadLines, ps.jobs[j].ID)
		}
		for _, p := range st.Via {
			sv.Via = append(sv.Via, in.gaz.code(ps.places[p]))
		}
		pv.Stops = append(pv.Stops, sv)
	}
	for j, s := range out.Slack {
		if math.IsNaN(s) {
			continue
		}
		tag := ps.jobs[j].Tag
		if old, ok := pv.Slack[tag]; !ok || s < old {
			pv.Slack[tag] = math.Round(s)
		}
	}
	return pv
}

func (e *Engine) fleetView() FleetView {
	fv := FleetView{Ships: []ShipView{}}
	pr := loadPrefs(e.st)
	e.st.Each(store.KShip, func(en *store.Entity) bool {
		var s store.Ship
		_ = en.Decode(&s)
		sv := ShipView{ID: en.ID, Class: s.Class, Name: s.Name, Maker: s.Maker, Nick: s.Nickname, Cap: s.Cap, CapTag: string(en.TagOf("cap")),
			Grid: s.Grid, Src: s.Source, Selected: s.Selected, Pref: pr.level("ship", en.ID)}
		if s.Class != "" && s.Class == e.t.shipClass {
			sv.Live = true
			fv.Live = en.ID
		}
		if s.Selected {
			fv.Selected = en.ID
		}
		fv.Ships = append(fv.Ships, sv)
		return true
	})
	return fv
}

func (e *Engine) nowView(v *View, now int64) NowView {
	t := &e.t
	nv := NowView{Phase: "idle", Slack: map[string]float64{}, QT: t.qState}
	sel := e.selectedShip()
	nv.Cap, nv.Ship = sel.cap, sel.name
	if here := t.here(); here != "" {
		nv.Place, nv.PlaceCode = e.gaz.name(here), e.gaz.code(here)
	}
	if v.Run != nil {
		for _, l := range v.Run.Lines {
			if l.State == lnAboard {
				nv.Hold += l.SCU
			}
		}
	}
	if t.run == "" {
		return nv
	}
	for _, a := range t.asks {
		if a.Kind == "interdicted" {
			nv.Phase = "qtexit"
		}
	}
	p := v.Plan
	elapsed := 0.0
	if p != nil {
		elapsed = float64(now-p.At) / 1000
		for tag, s := range p.Slack {
			nv.Slack[tag] = math.Round(s - elapsed)
		}
	}
	if p != nil && len(p.Stops) > 0 {
		next := p.Stops[0]
		nv.Next, nv.NextCode = next.Name, next.Code
		nv.ETA = math.Max(0, math.Round(float64(next.Arrive-now)/1000))
		if t.qState == "travel" && Norm(t.qDest) == Norm(next.Name) && t.qLastETA > 0 {
			nv.ETA = math.Round(t.qLastETA)
		}
		if nv.Phase == "idle" {
			switch {
			case t.stopAt != "" && t.stopAt == next.Place && len(next.Drops) > 0:
				nv.Phase = "drop"
			case t.stopAt != "" && t.stopAt == next.Place && len(next.Loads) > 0:
				nv.Phase = "load"
			case t.stopAt != "":
				nv.Phase = "board"
			default:
				nv.Phase = "route"
			}
		}
	} else if nv.Phase == "idle" {
		nv.Phase = "board"
		if t.stopAt == "" {
			nv.Phase = "route"
		}
	}
	return nv
}

// leaves renders the state root and the messages.
func (e *Engine) leaves(v *View) {
	v.Leaves = map[string]json.RawMessage{"on": json.RawMessage("true")}
	if r := v.Run; r != nil {
		v.Leaves["run"] = mustJSON(map[string]any{"id": r.ID, "state": r.State, "ship": r.ShipName, "cap": r.Cap,
			"started": r.Started, "contracts": len(r.Contracts), "earned": r.Earned})
		type compact struct {
			ID    string            `json:"id"`
			Tag   string            `json:"tag"`
			Color string            `json:"color"`
			Title string            `json:"title"`
			Cargo string            `json:"cargo"`
			SCU   int               `json:"scu"`
			Boxes int               `json:"boxes,omitempty"`
			From  string            `json:"from"`
			To    string            `json:"to"`
			Due   int64             `json:"due"`
			Pay   int64             `json:"pay"`
			Moved int               `json:"moved"`
			State string            `json:"state"`
			Risk  string            `json:"risk,omitempty"`
			T     map[string]string `json:"t"`
		}
		ls := make([]compact, 0, len(r.Lines))
		for _, l := range r.Lines {
			ls = append(ls, compact{l.ID, l.Tag, l.Color, l.Title, l.Cargo, l.SCU, l.Boxes, l.FromCode, l.ToCode, l.Due, l.Pay, l.Moved, l.State, l.Risk, l.T})
		}
		v.Leaves["lines"] = mustJSON(ls)
		v.Leaves["now"] = mustJSON(v.Now)
	}
	if p := v.Plan; p != nil {
		type cstop struct {
			Code   string   `json:"code"`
			Arrive int64    `json:"arrive"`
			Drops  []string `json:"drops"`
			Loads  []string `json:"loads"`
			Hold   int      `json:"hold"`
			Est    bool     `json:"est,omitempty"`
			Reason string   `json:"reason"`
		}
		st := make([]cstop, 0, len(p.Stops))
		for _, s := range p.Stops {
			st = append(st, cstop{s.Code, s.Arrive, s.Drops, s.Loads, s.Hold, s.Est, s.Reason})
		}
		held := make([]string, 0, len(p.Held))
		for _, h := range p.Held {
			held = append(held, "HELD "+h.Tag+" · "+h.Why)
		}
		br := make([]string, 0, len(p.Breaks))
		for _, b := range p.Breaks {
			br = append(br, b.Label)
		}
		v.Leaves["plan"] = mustJSON(map[string]any{"rev": p.Rev, "solver": p.Solver, "ok": p.OK, "total": p.Total, "pay": p.Pay,
			"perHour": p.PerHour, "peak": p.Peak, "cap": p.Cap, "capEst": p.CapEst, "late": p.Late, "digs": p.Digs,
			"held": held, "breaks": br, "stops": st})
	}
	if v.Offer != nil {
		v.Leaves["offer"] = mustJSON(v.Offer)
	}
	sel := ""
	cap := 0
	for _, s := range v.Fleet.Ships {
		if s.ID == v.Fleet.Selected {
			sel, cap = s.Name, s.Cap
		}
	}
	v.Leaves["fleet"] = mustJSON(map[string]any{"ships": len(v.Fleet.Ships), "live": v.Fleet.Live, "selected": v.Fleet.Selected,
		"name": sel, "cap": cap})
	counts := map[string]int{Prefer: 0, Avoid: 0, Never: 0}
	for _, r := range v.Prefs {
		counts[r.Level]++
	}
	v.Leaves["prefs"] = mustJSON(counts)
	if len(v.Asks) > 0 {
		// The newest question: the one about what just happened.
		v.Leaves["ask"] = mustJSON(v.Asks[len(v.Asks)-1])
	}
	if len(v.Proposals) > 0 {
		type cp struct {
			ID      string `json:"id"`
			From    string `json:"from"`
			Kind    string `json:"kind"`
			Summary string `json:"summary"`
		}
		list := make([]cp, 0, len(v.Proposals))
		for _, p := range v.Proposals {
			list = append(list, cp{p.ID, p.From, p.Kind, p.Summary})
		}
		v.Leaves["proposals"] = mustJSON(list)
	}
	v.Messages = map[string]json.RawMessage{
		"cargo.run":   mustJSON(map[string]any{"t": "cargo.run", "run": v.Run, "asks": v.Asks}),
		"cargo.plan":  mustJSON(map[string]any{"t": "cargo.plan", "plan": v.Plan}),
		"cargo.fleet": mustJSON(map[string]any{"t": "cargo.fleet", "fleet": v.Fleet, "prefs": v.Prefs}),
	}
}
