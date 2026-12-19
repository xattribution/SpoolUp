package cargo

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"spoolup/internal/cargo/plan"
	"spoolup/internal/store"
)

// lineIn is a line as the planner sees it.
type lineIn struct {
	ID, Contract, Tag  string
	Title, Giver, Type string
	Cargo              string
	From, To           string // place ids (or name keys)
	SCU                int
	SCUKnown           bool
	Pay                float64
	Due                int64
	Aboard             bool
	Stow               int
	Juris              []string
	FromName, ToName   string
	FromEst            bool
	PayKnown           bool
}

// planIn is everything a plan is made from: an immutable snapshot, so an
// offer check can run on any goroutine.
type planIn struct {
	now    int64
	start  string
	class  string
	cap    int
	capEst bool
	lines  []lineIn
	held   []Held // left out before planning (NEVER, nowhere to drop)
	legs   *legBook
	gaz    *gazetteer
	prefs  *prefs
	pinned []PinEvent
}

// PinEvent is one step of a plan order: a line loaded (Pick) or dropped.
type PinEvent struct {
	Line string `json:"line"`
	Pick bool   `json:"pick"`
}

// planState is the current plan with what it was made from.
type planState struct {
	in     *planIn
	out    *plan.Plan
	jobs   []lineIn
	places []string
	held   []Held
	breaks []Break
	sig    string
}

// snapshotGaz copies the gazetteer so a planIn never sees later changes.
func (g *gazetteer) snapshot() *gazetteer {
	c := &gazetteer{byName: make(map[string]string, len(g.byName)), byID: make(map[string]*store.Place, len(g.byID)), builtin: g.builtin}
	for k, v := range g.byName {
		c.byName[k] = v
	}
	for k, v := range g.byID {
		p := *v
		c.byID[k] = &p
	}
	return c
}

// buildPlanIn reads the open run's lines from the store.
func (e *Engine) buildPlanIn() *planIn {
	t := &e.t
	in := &planIn{now: e.clock(), start: t.here(), gaz: e.gaz.snapshot(), prefs: loadPrefs(e.st), pinned: t.pinned}
	in.legs = newLegBook(e.st, in.gaz)
	if in.start == "" {
		in.start = t.lastStopPlace
	}
	ship := e.selectedShip()
	in.class, in.cap = ship.class, ship.cap
	if in.class == "" {
		in.class = t.shipClass
	}
	if ship.capTag != string(store.Told) && ship.capTag != string(store.Seen) {
		in.capEst = true
	}
	for _, cid := range t.contracts {
		c, cen, ok := t.contract(cid)
		if !ok || c.State != stOpen {
			continue
		}
		var ls []store.Line
		var ids []string
		total := 0
		for _, lid := range t.lines[cid] {
			l, _, ok := t.line(lid)
			if !ok || (l.State != lnWaiting && l.State != lnAboard) {
				continue
			}
			ls = append(ls, l)
			ids = append(ids, lid)
			total += l.SCU
		}
		for i, l := range ls {
			lenEn, _ := e.st.Get(store.KLine, ids[i])
			li := lineIn{ID: ids[i], Contract: cid, Tag: c.Tag, Title: c.Title, Giver: c.Giver, Type: c.Type, Cargo: l.Cargo,
				SCU: l.SCU, SCUKnown: lenEn.TagOf("scu") != store.Unknown && l.SCU > 0, Aboard: l.State == lnAboard, Stow: int(lenEn.Num("stow")),
				FromName: l.FromName, ToName: l.ToName}
			li.From = t.fromOf(cid, &l)
			li.FromEst = l.From == "" && l.FromName == ""
			li.To = l.To
			if li.To == "" || strings.HasPrefix(li.To, "name:") {
				if l.ToName != "" {
					li.To = e.gaz.resolve(l.ToName)
				}
			}
			if strings.HasPrefix(li.From, "name:") && l.FromName != "" {
				li.From = e.gaz.resolve(l.FromName)
			}
			if c.Due > 0 {
				li.Due = c.Due
			}
			if c.Pay > 0 && cen.TagOf("pay") != store.Unknown {
				share := 1 / float64(len(ls))
				if total > 0 {
					share = float64(l.SCU) / float64(total)
				}
				li.Pay = float64(c.Pay) * share
				li.PayKnown = true
			}
			in.lines = append(in.lines, li)
		}
	}
	return in
}

// replan solves the current run and keeps the result.
func (e *Engine) replan() {
	in := e.buildPlanIn()
	ps := solveIn(in, nil)
	if ps.out != nil && in.pinned != nil && ps.out.Solver != "pinned" {
		e.t.pinned = nil // the kept proposal no longer covers the lines
	}
	sig := ps.signature()
	if e.plan == nil || sig != e.plan.sig {
		e.planRev++
	}
	ps.sig = sig
	e.plan = ps
}

func (ps *planState) signature() string {
	if ps.out == nil {
		return ""
	}
	var b strings.Builder
	for _, st := range ps.out.Stops {
		fmt.Fprintf(&b, "%s:", ps.places[st.Place])
		for _, j := range st.Drops {
			b.WriteString("-" + ps.jobs[j].ID)
		}
		for _, j := range st.Loads {
			b.WriteString("+" + ps.jobs[j].ID)
		}
		b.WriteByte(';')
	}
	return b.String()
}

// solveIn plans in's lines plus extra (an offer being checked).
func solveIn(in *planIn, extra []lineIn) *planState {
	ps := &planState{in: in}
	ps.held = append(ps.held, in.held...)
	lines := append(append([]lineIn(nil), in.lines...), extra...)
	// Left out before planning: NEVER on the contract's giver, type or
	// commodity, or on a place it needs; no known drop or pickup.
	for _, l := range lines {
		if why := neverWhy(in, l); why != "" {
			ps.held = append(ps.held, Held{Tag: l.Tag, Line: l.ID, Why: why})
			continue
		}
		if l.To == "" {
			ps.held = append(ps.held, Held{Tag: l.Tag, Line: l.ID, Why: "DROP UNKNOWN"})
			continue
		}
		if !l.Aboard && l.From == "" {
			ps.held = append(ps.held, Held{Tag: l.Tag, Line: l.ID, Why: "PICKUP UNKNOWN"})
			continue
		}
		ps.jobs = append(ps.jobs, l)
	}
	start := in.start
	if start == "" && len(ps.jobs) > 0 {
		start = ps.jobs[0].From
		if ps.jobs[0].Aboard || start == "" {
			start = ps.jobs[0].To
		}
	}
	idx := map[string]int{}
	addPlace := func(p string) int {
		if i, ok := idx[p]; ok {
			return i
		}
		idx[p] = len(ps.places)
		ps.places = append(ps.places, p)
		return idx[p]
	}
	addPlace(start)
	pb := &plan.Problem{Cap: in.cap}
	capSum := 0
	for _, l := range ps.jobs {
		j := plan.Job{ID: l.ID, Tag: l.Tag, To: addPlace(l.To), SCU: l.SCU, Pay: l.Pay, Aboard: l.Aboard}
		if !l.Aboard {
			j.From = addPlace(l.From)
		} else {
			j.From = 0
		}
		if l.Due > 0 {
			j.HasDue, j.Due = true, float64(l.Due-in.now)/1000
		}
		capSum += l.SCU
		pb.Jobs = append(pb.Jobs, j)
	}
	if pb.Cap <= 0 {
		pb.Cap = max(capSum, 1) // unknown hold: no capacity limit, said so in the view
	}
	n := len(ps.places)
	pb.Places, pb.Start = ps.places, 0
	pb.T, pb.TEst = make([][]float64, n), make([][]bool, n)
	pb.PlaceCost = make([]float64, n)
	var legCost [][]float64
	var legBan [][]bool
	for a := 0; a < n; a++ {
		pb.T[a], pb.TEst[a] = make([]float64, n), make([]bool, n)
		pb.PlaceCost[a] = costOf(in.prefs.level("place", ps.places[a]))
		if j := in.gaz.byID[ps.places[a]]; j != nil && j.Juris != "" {
			pb.PlaceCost[a] += costOf(in.prefs.level("juris", j.Juris))
		}
		for b := 0; b < n; b++ {
			if a == b {
				continue
			}
			est := in.legs.estimate(ps.places[a], ps.places[b], in.class)
			pb.T[a][b], pb.TEst[a][b] = est.Sec, est.Tag != "seen"
			switch lv := in.prefs.level("leg", ps.places[a]+"|"+ps.places[b]); lv {
			case Never:
				if legBan == nil {
					legBan = square[bool](n)
				}
				legBan[a][b] = true
			case Avoid, Prefer:
				if legCost == nil {
					legCost = square[float64](n)
				}
				legCost[a][b] = costOf(lv)
			}
		}
	}
	pb.LegCost, pb.LegBan = legCost, legBan
	// Aboard lines in the order they were stowed, bottom first.
	var stack []int
	for j, l := range ps.jobs {
		if l.Aboard {
			stack = append(stack, j)
		}
	}
	sort.SliceStable(stack, func(a, b int) bool { return ps.jobs[stack[a]].Stow < ps.jobs[stack[b]].Stow })
	pb.Stack = stack
	var out *plan.Plan
	if seq := pinnedSeq(in.pinned, ps.jobs); seq != nil {
		pb.Prepare()
		if r, ok := pb.Evaluate(seq, true); ok {
			r.Solver, r.Seq = "pinned", seq
			out = r
		}
	}
	if out == nil {
		out = plan.Solve(pb)
	}
	ps.out = out
	for i, j := range out.Held {
		ps.held = append(ps.held, Held{Tag: ps.jobs[j].Tag, Line: ps.jobs[j].ID, Why: strings.ToUpper(out.HeldWhy[i])})
	}
	ps.breaks = breaksOf(in, ps)
	return ps
}

func square[T any](n int) [][]T {
	out := make([][]T, n)
	for i := range out {
		out[i] = make([]T, n)
	}
	return out
}

// pinnedSeq maps a kept assistant order onto the jobs, nil when it doesn't
// cover exactly these lines.
func pinnedSeq(pin []PinEvent, jobs []lineIn) []plan.Event {
	if len(pin) == 0 {
		return nil
	}
	idx := map[string]int{}
	for j, l := range jobs {
		idx[l.ID] = j
	}
	var seq []plan.Event
	seen := map[string]bool{}
	for _, p := range pin {
		j, ok := idx[p.Line]
		if !ok {
			return nil
		}
		if p.Pick && jobs[j].Aboard {
			continue
		}
		seq = append(seq, plan.Event{Job: j, Pick: p.Pick})
		if !p.Pick {
			seen[p.Line] = true
		}
	}
	if len(seen) != len(jobs) {
		return nil
	}
	return seq
}

// neverWhy is the NEVER a line touches ("NEVER LOR"), or "".
func neverWhy(in *planIn, l lineIn) string {
	checks := []struct{ kind, key, label string }{
		{"giver", l.Giver, l.Giver}, {"type", l.Type, l.Type}, {"commodity", l.Cargo, l.Cargo},
		{"place", l.To, in.gaz.code(l.To)},
	}
	if !l.Aboard {
		checks = append(checks, struct{ kind, key, label string }{"place", l.From, in.gaz.code(l.From)})
	}
	for _, c := range checks {
		if c.key != "" && in.prefs.level(c.kind, c.key) == Never {
			return "NEVER " + strings.ToUpper(c.label)
		}
	}
	for _, p := range []string{l.To, l.From} {
		if pl := in.gaz.byID[p]; pl != nil && pl.Juris != "" && in.prefs.level("juris", pl.Juris) == Never {
			return "NEVER " + strings.ToUpper(pl.Juris)
		}
	}
	return ""
}

// breaksOf lists the AVOIDs the plan still uses.
func breaksOf(in *planIn, ps *planState) []Break {
	var out []Break
	if ps.out == nil {
		return nil
	}
	prev := ps.places[0]
	for i, st := range ps.out.Stops {
		place := ps.places[st.Place]
		if in.prefs.level("place", place) == Avoid {
			out = append(out, Break{Stop: i + 1, Kind: "place", Key: place, Label: "AVOID " + in.gaz.code(place)})
		}
		if prev != place && in.prefs.level("leg", prev+"|"+place) == Avoid {
			out = append(out, Break{Stop: i + 1, Kind: "leg", Key: LegPrefKey(prev + "|" + place),
				Label: "AVOID " + in.gaz.code(prev) + ">" + in.gaz.code(place)})
		}
		prev = place
	}
	seen := map[string]bool{}
	for _, l := range ps.jobs {
		for _, c := range []struct{ kind, key string }{{"giver", l.Giver}, {"type", l.Type}, {"commodity", l.Cargo}} {
			if c.key != "" && in.prefs.level(c.kind, c.key) == Avoid && !seen[c.kind+c.key] {
				seen[c.kind+c.key] = true
				out = append(out, Break{Kind: c.kind, Key: c.key, Label: "AVOID " + strings.ToUpper(c.key)})
			}
		}
	}
	return out
}

// ---------- offer check ----------

// Offer is a contract the player (or the assistant) describes before taking it.
type Offer struct {
	Giver  string  `json:"giver,omitempty"`
	Title  string  `json:"title,omitempty"`
	Type   string  `json:"type,omitempty"`
	Cargo  string  `json:"cargo,omitempty"`
	SCU    int     `json:"scu"`
	From   string  `json:"from"` // place name or id
	To     string  `json:"to"`
	Pay    int64   `json:"pay"`
	DueMin float64 `json:"due_min,omitempty"` // minutes from now
	Due    int64   `json:"due,omitempty"`     // unix ms
}

// OfferResult is TAKE or PASS with the numbers behind it.
type OfferResult struct {
	Verdict     string   `json:"verdict"` // TAKE, PASS
	DT          float64  `json:"dt_s"`    // the run gets this much longer
	DPerHour    float64  `json:"d_per_hour"`
	PerHour     float64  `json:"per_hour"`
	PerHourWith float64  `json:"per_hour_with"`
	Peak        int      `json:"peak"`
	Cap         int      `json:"cap"`
	Late        []string `json:"late"`     // lines late with the offer
	NewLate     []string `json:"new_late"` // late only because of it
	Digs        []string `json:"digs"`
	Held        string   `json:"held,omitempty"` // why it can't be planned (NEVER item, too big)
	Why         []string `json:"why"`
	Offer       Offer    `json:"offer"`
	At          int64    `json:"at"`
}

const offerTag = "+"

func tagsOf(ps *planState, js []int) []string {
	out := []string{}
	for _, j := range js {
		out = append(out, ps.jobs[j].Tag)
	}
	sort.Strings(out)
	return dedupe(out)
}

// checkOffer plans with and without the offer. TAKE when it fits, makes no
// line late that wasn't, and keeps the hour's rate at 98 % or better.
func checkOffer(in *planIn, o Offer) OfferResult {
	r := OfferResult{Offer: o, At: in.now, Why: []string{}, Late: []string{}, NewLate: []string{}, Digs: []string{}}
	l := lineIn{ID: "offer", Contract: "offer", Tag: offerTag, Title: o.Title, Giver: o.Giver, Type: o.Type, Cargo: o.Cargo,
		SCU: o.SCU, SCUKnown: o.SCU > 0, Pay: float64(o.Pay), PayKnown: o.Pay > 0,
		From: in.gaz.resolve(o.From), To: in.gaz.resolve(o.To), FromName: o.From, ToName: o.To}
	switch {
	case o.Due > 0:
		l.Due = o.Due
	case o.DueMin > 0:
		l.Due = in.now + int64(o.DueMin*60000)
	}
	base := solveIn(in, nil)
	with := solveIn(in, []lineIn{l})
	r.Cap = in.cap
	for _, h := range with.held {
		if h.Line == "offer" {
			r.Verdict, r.Held = "PASS", h.Why
			r.Why = append(r.Why, "HELD "+h.Why)
			return r
		}
	}
	if base.out == nil || with.out == nil || !with.out.OK {
		r.Verdict = "PASS"
		r.Why = append(r.Why, "NO PLAN")
		return r
	}
	r.PerHour, r.PerHourWith = base.out.PerHour, with.out.PerHour
	r.DPerHour = math.Round(with.out.PerHour - base.out.PerHour)
	r.DT = math.Round(with.out.Time - base.out.Time)
	r.Peak = with.out.Peak
	r.Late = tagsOf(with, with.out.Late)
	r.Digs = tagsOf(with, with.out.Dug)
	wasLate := map[string]bool{}
	for _, t := range tagsOf(base, base.out.Late) {
		wasLate[t] = true
	}
	for _, t := range r.Late {
		if !wasLate[t] {
			r.NewLate = append(r.NewLate, t)
		}
	}
	take := true
	if len(r.NewLate) > 0 {
		take = false
		r.Why = append(r.Why, "LATE "+strings.Join(r.NewLate, ","))
	}
	if base.out.PerHour > 0 && with.out.PerHour < 0.98*base.out.PerHour {
		take = false
		r.Why = append(r.Why, fmt.Sprintf("RATE %.0f%%", 100*with.out.PerHour/base.out.PerHour))
	}
	if in.cap > 0 && r.Peak > in.cap {
		take = false
		r.Why = append(r.Why, fmt.Sprintf("PEAK %d/%d", r.Peak, in.cap))
	}
	if len(r.Digs) > len(tagsOf(base, base.out.Dug)) {
		r.Why = append(r.Why, "DIG "+strings.Join(r.Digs, ","))
	}
	r.Verdict = "PASS"
	if take {
		r.Verdict = "TAKE"
	}
	return r
}

// ---------- recovery ----------

// Assume is what a recovery plan takes as given.
type Assume struct {
	Lost     []string `json:"lost,omitempty"` // tags of lines lost
	ShipLost bool     `json:"ship_lost,omitempty"`
	From     string   `json:"from,omitempty"` // where the player is now (place name or id)
}

// RecoveryOption is one way on after a failure.
type RecoveryOption struct {
	ID      string   `json:"id"` // keep, lost, cut
	Label   string   `json:"label"`
	Pay     float64  `json:"pay"`
	PerHour float64  `json:"per_hour"`
	Time    float64  `json:"time_s"`
	Late    []string `json:"late"`
	Dropped []string `json:"dropped"`
	Stops   []string `json:"stops"` // stop codes in order
}

func recoverPlan(in *planIn, a Assume) []RecoveryOption {
	cp := *in
	if a.From != "" {
		cp.start = in.gaz.resolve(a.From)
	}
	lost := map[string]bool{}
	for _, t := range a.Lost {
		lost[strings.ToUpper(t)] = true
	}
	opt := func(id, label string, lines []lineIn, dropped []string) RecoveryOption {
		c := cp
		c.lines = lines
		ps := solveIn(&c, nil)
		o := RecoveryOption{ID: id, Label: label, Dropped: dropped, Late: []string{}, Stops: []string{}}
		if dropped == nil {
			o.Dropped = []string{}
		}
		if ps.out != nil {
			o.Pay, o.PerHour, o.Time = ps.out.Pay, ps.out.PerHour, ps.out.Time
			o.Late = tagsOf(ps, ps.out.Late)
			for _, st := range ps.out.Stops {
				o.Stops = append(o.Stops, c.gaz.code(ps.places[st.Place]))
			}
		}
		return o
	}
	var out []RecoveryOption
	out = append(out, opt("keep", "KEEP", cp.lines, nil))
	var kept []lineIn
	var dropped []string
	for _, l := range cp.lines {
		if (l.Aboard && (a.ShipLost || len(a.Lost) == 0)) || lost[l.Tag] {
			dropped = append(dropped, l.Tag)
			continue
		}
		kept = append(kept, l)
	}
	out = append(out, opt("lost", "LOST", kept, dedupe(sortedCopy(dropped))))
	// Cut what the first option makes late.
	if len(out[0].Late) > 0 {
		late := map[string]bool{}
		for _, t := range out[0].Late {
			late[t] = true
		}
		var k2 []lineIn
		for _, l := range cp.lines {
			if !late[l.Tag] {
				k2 = append(k2, l)
			}
		}
		out = append(out, opt("cut", "CUT LATE", k2, out[0].Late))
	}
	return out
}

func sortedCopy(s []string) []string {
	out := append([]string(nil), s...)
	sort.Strings(out)
	return out
}
