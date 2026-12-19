// Package plan orders a hauling run: which stop comes next, what is loaded
// where and in which order, so the cargo comes out of the hold in the order
// it is dropped (last in, first out), deadlines hold, and the hour pays.
//
// It is a pickup-and-delivery problem with deadlines, one vehicle, a
// capacity and a LIFO hold. Up to ExactMax lines it is solved exactly (a
// depth-first branch and bound over stop decisions, with dominance on
// (place, what is aboard in which order, what is delivered)); above that a
// cheapest-insertion start is improved by large-neighborhood search with a
// fixed seed and a fixed iteration budget, so the same input always gives
// the same plan.
//
// The model, stated once so the solvers and the tests agree:
//   - A plan is a sequence of stops. Arriving at a place drops every line
//     aboard that is bound for it, then loads lines there, one at a time.
//   - Moving takes T[a][b] seconds. A stop takes Base seconds plus PerSCU for
//     every SCU dropped or loaded. A line is on time when the stop's drops
//     finish (arrival + Base + PerSCU × SCU dropped there) by its due time.
//   - Cost = time + Late × seconds late + Dig per line dug out (a drop with a
//     later-loaded line above it that stays aboard) + place and leg costs
//     (preferences) + DeadHead × seconds traveled with an empty hold.
//   - The hold never holds more than Cap SCU.
package plan

import (
	"math"
	"sort"
)

// Job is one cargo line: SCU from one place to another, maybe already aboard.
type Job struct {
	ID       string
	Tag      string // the letter shown to the player
	From, To int    // place indexes
	SCU      int
	Pay      float64 // aUEC this line earns (its share of the contract)
	Due      float64 // seconds from the start; only when HasDue
	HasDue   bool
	Aboard   bool // loaded before the plan starts (see Problem.Stack)
}

// Weights of the cost. Zero values take the defaults.
type Weights struct {
	Late     float64 // cost per second late (6)
	Dig      float64 // cost per line dug out (300)
	Base     float64 // seconds per stop (60)
	PerSCU   float64 // seconds per SCU handled (1.1)
	DeadHead float64 // extra cost per second flown empty (0.1)
}

func (w Weights) withDefaults() Weights {
	if w.Late == 0 {
		w.Late = 6
	}
	if w.Dig == 0 {
		w.Dig = 300
	}
	if w.Base == 0 {
		w.Base = 60
	}
	if w.PerSCU == 0 {
		w.PerSCU = 1.1
	}
	if w.DeadHead == 0 {
		w.DeadHead = 0.1
	}
	if w.DeadHead < 0 {
		w.DeadHead = 0
	}
	return w
}

// Problem is one planning question.
type Problem struct {
	Places []string    // place ids, for the output only
	Start  int         // where the ship is
	T      [][]float64 // travel seconds between places
	TEst   [][]bool    // the travel time is an estimate (no learned leg)
	Cap    int
	Jobs   []Job
	Stack  []int // jobs aboard at the start, bottom first

	W Weights
	// PlaceCost is added per stop at a place (AVOID +300, PREFER −60);
	// LegCost per move (unordered pair); LegBan forbids a move (NEVER).
	PlaceCost []float64
	LegCost   [][]float64
	LegBan    [][]bool

	ExactMax int // lines solved exactly, 9 when 0
	Iters    int // search iterations of the heuristic, 400 when 0

	prepared bool
	via      [][]int // next hop on the cheapest allowed path, after prepare
}

// prepare turns the leg costs and bans into a closed travel matrix: moving
// from a to b takes the cheapest allowed path (a NEVER leg is flown around
// through other places, an AVOID leg too when that is cheaper). The stops a
// path passes through are only transit; they show as Via.
func (p *Problem) prepare() {
	if p.prepared {
		return
	}
	p.prepared = true
	p.W = p.W.withDefaults()
	n := len(p.T)
	if p.LegBan == nil && p.LegCost == nil {
		return
	}
	cost := make([][]float64, n)
	tt := make([][]float64, n)
	lc := make([][]float64, n)
	p.via = make([][]int, n)
	for a := 0; a < n; a++ {
		cost[a], tt[a], lc[a], p.via[a] = make([]float64, n), make([]float64, n), make([]float64, n), make([]int, n)
		for b := 0; b < n; b++ {
			p.via[a][b] = b
			if a == b {
				continue
			}
			tt[a][b] = p.T[a][b]
			if p.LegCost != nil {
				lc[a][b] = p.LegCost[a][b]
			}
			cost[a][b] = math.Max(1, tt[a][b]+lc[a][b])
			if p.LegBan != nil && p.LegBan[a][b] {
				cost[a][b], tt[a][b] = math.Inf(1), math.Inf(1)
			}
		}
	}
	for k := 0; k < n; k++ {
		for a := 0; a < n; a++ {
			for b := 0; b < n; b++ {
				if a == b || a == k || b == k {
					continue
				}
				if c := cost[a][k] + cost[k][b]; c < cost[a][b]-1e-9 {
					cost[a][b] = c
					tt[a][b] = tt[a][k] + tt[k][b]
					lc[a][b] = lc[a][k] + lc[k][b]
					p.via[a][b] = p.via[a][k]
				}
			}
		}
	}
	p.T, p.LegCost, p.LegBan = tt, lc, nil
}

// Prepare closes the travel matrix (see prepare) so Evaluate flies the same
// legs Solve would; Solve does it itself.
func (p *Problem) Prepare() { p.prepare() }

// path lists the transit places between a and b (not a or b).
func (p *Problem) path(a, b int) []int {
	if p.via == nil || a == b {
		return nil
	}
	var out []int
	for c := p.via[a][b]; c != b && len(out) < len(p.T); c = p.via[c][b] {
		out = append(out, c)
	}
	return out
}

// Stop is one stop of a plan.
type Stop struct {
	Place   int     `json:"place"`
	Arrive  float64 `json:"arrive"` // seconds from the start
	Depart  float64 `json:"depart"`
	Drops   []int   `json:"drops"` // jobs, in unload order
	Loads   []int   `json:"loads"` // jobs, in stow order: first is deepest
	Hold    int     `json:"hold"`  // SCU aboard when leaving
	EstLeg  bool    `json:"estLeg"`
	Via     []int   `json:"via,omitempty"` // places passed through on the way (a NEVER leg flown around)
	Dug     []int   `json:"dug"`           // jobs dropped from under another
	Late    []int   `json:"late"`          // jobs dropped late
	Reason  string  `json:"reason"`
	Pay     float64 `json:"pay"`
	PrefCst float64 `json:"prefCost"`
}

// Plan is a solver's answer.
type Plan struct {
	Solver   string    `json:"solver"` // exact, heuristic
	OK       bool      `json:"ok"`
	Stops    []Stop    `json:"stops"`
	Cost     float64   `json:"cost"`
	Time     float64   `json:"time"` // seconds to the last drop
	LateSec  float64   `json:"lateSec"`
	Late     []int     `json:"late"`
	Digs     int       `json:"digs"`
	Dug      []int     `json:"dug"`
	Peak     int       `json:"peak"`
	Pay      float64   `json:"pay"`
	PerHour  float64   `json:"perHour"`
	DeadHead float64   `json:"deadHead"` // seconds flown empty
	Slack    []float64 `json:"slack"`    // per job: due − drop time (NaN without a due)
	Drop     []float64 `json:"drop"`     // per job: when it is dropped
	Held     []int     `json:"held"`     // jobs left out (too big, unreachable)
	HeldWhy  []string  `json:"heldWhy"`
	Seq      []Event   `json:"-"`
	Nodes    int       `json:"nodes"` // search nodes, for benchmarks
}

// Event is one pickup or drop in a sequence.
type Event struct {
	Job  int
	Pick bool
}

// ---------- evaluation ----------

// state is a decoding in progress.
type evalState struct {
	place    int
	t, cost  float64
	hold     int
	stack    []int
	status   []uint8 // 0 waiting, 1 aboard, 2 delivered
	digs     int
	lateSec  float64
	peak     int
	deadHead float64
}

func (p *Problem) handle(scu int) float64 { return p.W.PerSCU * float64(scu) }

// arrive moves to q, and drops every line aboard bound for q. stop collects
// the details when not nil. It returns false when the move is banned.
func (p *Problem) arrive(s *evalState, q int, stop *Stop) bool {
	if q != s.place {
		if (p.LegBan != nil && p.LegBan[s.place][q]) || math.IsInf(p.T[s.place][q], 1) {
			return false
		}
		d := p.T[s.place][q]
		s.t += d
		s.cost += d
		if s.hold == 0 {
			s.cost += p.W.DeadHead * d
			s.deadHead += d
		}
		if p.LegCost != nil {
			s.cost += p.LegCost[s.place][q]
		}
		s.place = q
	}
	s.t += p.W.Base
	s.cost += p.W.Base
	if p.PlaceCost != nil {
		s.cost += p.PlaceCost[q]
		if stop != nil {
			stop.PrefCst += p.PlaceCost[q]
		}
	}
	if stop != nil {
		stop.Arrive = s.t - p.W.Base
	}
	p.dropAll(s, q, stop)
	return true
}

// dropAll drops the lines aboard bound for q, top of the stack first. A
// dropped line with a line above it that stays aboard is a dig.
func (p *Problem) dropAll(s *evalState, q int, stop *Stop) {
	n := len(s.stack)
	dropped := 0
	keepAbove := false // a line that stays is above the one being looked at
	scu := 0
	for i := n - 1; i >= 0; i-- {
		j := s.stack[i]
		if p.Jobs[j].To != q {
			keepAbove = true
			continue
		}
		if keepAbove {
			s.digs++
			s.cost += p.W.Dig
			if stop != nil {
				stop.Dug = append(stop.Dug, j)
			}
		}
		scu += p.Jobs[j].SCU
		dropped++
		if stop != nil {
			stop.Drops = append(stop.Drops, j)
		}
	}
	if dropped == 0 {
		return
	}
	h := p.handle(scu)
	s.t += h
	s.cost += h
	k := 0
	for _, j := range s.stack {
		if p.Jobs[j].To == q {
			s.status[j] = 2
			s.hold -= p.Jobs[j].SCU
			if jb := &p.Jobs[j]; jb.HasDue && s.t > jb.Due {
				late := s.t - jb.Due
				s.lateSec += late
				s.cost += p.W.Late * late
				if stop != nil {
					stop.Late = append(stop.Late, j)
				}
			}
			continue
		}
		s.stack[k] = j
		k++
	}
	s.stack = s.stack[:k]
}

// load puts job j on top. False when it doesn't fit.
func (p *Problem) load(s *evalState, j int) bool {
	jb := &p.Jobs[j]
	if s.hold+jb.SCU > p.Cap {
		return false
	}
	s.hold += jb.SCU
	if s.hold > s.peak {
		s.peak = s.hold
	}
	h := p.handle(jb.SCU)
	s.t += h
	s.cost += h
	s.stack = append(s.stack, j)
	s.status[j] = 1
	return true
}

func (p *Problem) newState() *evalState {
	s := &evalState{place: p.Start, status: make([]uint8, len(p.Jobs)), stack: make([]int, 0, len(p.Jobs))}
	for _, j := range p.Stack {
		s.stack = append(s.stack, j)
		s.status[j] = 1
		s.hold += p.Jobs[j].SCU
	}
	s.peak = s.hold
	return s
}

// Evaluate decodes a sequence into a plan. A pickup moves to its place (if
// the ship isn't there) and loads; a drop moves to its place unless the line
// was already dropped on an earlier arrival. Jobs in skip are left out. It
// returns ok false for a sequence that overfills the hold, uses a banned
// leg, or leaves a line undelivered.
func (p *Problem) Evaluate(seq []Event, detail bool) (*Plan, bool) {
	p.W = p.W.withDefaults()
	s := p.newState()
	var stops []Stop
	var cur *Stop
	open := func(q int) bool {
		if detail {
			stops = append(stops, Stop{Place: q})
			cur = &stops[len(stops)-1]
			cur.EstLeg = p.TEst != nil && q != s.place && p.TEst[s.place][q]
		}
		return p.arrive(s, q, cur)
	}
	started := false
	for _, ev := range seq {
		jb := &p.Jobs[ev.Job]
		if ev.Pick {
			if s.status[ev.Job] != 0 {
				return nil, false
			}
			if !started || s.place != jb.From {
				if !open(jb.From) {
					return nil, false
				}
				started = true
			}
			if !p.load(s, ev.Job) {
				return nil, false
			}
			if cur != nil {
				cur.Loads = append(cur.Loads, ev.Job)
			}
			continue
		}
		switch s.status[ev.Job] {
		case 2:
			continue
		case 0:
			return nil, false
		}
		if !open(jb.To) {
			return nil, false
		}
		started = true
	}
	for j := range p.Jobs {
		if s.status[j] != 2 {
			return nil, false
		}
	}
	out := &Plan{OK: true, Cost: s.cost, Time: s.t, LateSec: s.lateSec, Digs: s.digs, Peak: s.peak, DeadHead: s.deadHead}
	if detail {
		p.finish(out, stops)
	}
	return out, true
}

// finish fills the plan's per-stop and per-job details from its stops.
func (p *Problem) finish(out *Plan, stops []Stop) {
	hold := 0
	for _, j := range p.Stack {
		hold += p.Jobs[j].SCU
	}
	out.Slack = make([]float64, len(p.Jobs))
	out.Drop = make([]float64, len(p.Jobs))
	for j := range out.Slack {
		out.Slack[j], out.Drop[j] = math.NaN(), math.NaN()
	}
	prev := p.Start
	for i := range stops {
		st := &stops[i]
		st.Via = p.path(prev, st.Place)
		prev = st.Place
		dropSCU, loadSCU := 0, 0
		for _, j := range st.Drops {
			dropSCU += p.Jobs[j].SCU
		}
		for _, j := range st.Loads {
			loadSCU += p.Jobs[j].SCU
		}
		dropDone := st.Arrive + p.W.Base + p.handle(dropSCU)
		for _, j := range st.Drops {
			out.Drop[j] = dropDone
			if p.Jobs[j].HasDue {
				out.Slack[j] = p.Jobs[j].Due - dropDone
			}
			st.Pay += p.Jobs[j].Pay
			out.Pay += p.Jobs[j].Pay
		}
		st.Depart = dropDone + p.handle(loadSCU)
		hold += loadSCU - dropSCU
		st.Hold = hold
		out.Late = append(out.Late, st.Late...)
		out.Dug = append(out.Dug, st.Dug...)
	}
	if out.Time > 0 {
		out.PerHour = out.Pay / out.Time * 3600
	}
	out.Stops = stops
	for i := range stops {
		stops[i].Reason = p.reason(out, i)
	}
}

// ---------- solving ----------

// Solve plans the problem: lines that can't be done at all are held, the
// rest solved exactly when there are few, heuristically otherwise.
func Solve(p *Problem) *Plan {
	p.prepare()
	if p.ExactMax == 0 {
		p.ExactMax = 9
	}
	if p.Iters == 0 {
		p.Iters = 400
	}
	sub, keep, held, why := p.feasibleSubset()
	var out *Plan
	switch {
	case len(sub.Jobs) == 0:
		out = &Plan{Solver: "exact", OK: true}
		sub.finish(out, nil)
	case len(sub.Jobs) <= p.ExactMax:
		out = sub.exact()
	default:
		out = sub.heuristic()
	}
	return p.lift(out, keep, held, why)
}

// feasibleSubset leaves out the lines no plan can do: bigger than the hold,
// or at a place no allowed leg reaches.
func (p *Problem) feasibleSubset() (sub *Problem, keep []int, held []int, why []string) {
	cp := *p
	cp.Jobs = nil
	cp.Stack = nil
	idx := make([]int, len(p.Jobs))
	aboard := map[int]bool{}
	for _, j := range p.Stack {
		aboard[j] = true
	}
	reach := p.reachable()
	for j, jb := range p.Jobs {
		reason := ""
		switch {
		case !aboard[j] && jb.SCU > p.Cap:
			reason = "too big for the hold"
		case !aboard[j] && !reach[jb.From]:
			reason = "pickup unreachable"
		case !reach[jb.To]:
			reason = "drop unreachable"
		}
		if reason != "" {
			idx[j] = -1
			held = append(held, j)
			why = append(why, reason)
			continue
		}
		idx[j] = len(cp.Jobs)
		keep = append(keep, j)
		nj := jb
		nj.Aboard = aboard[j]
		cp.Jobs = append(cp.Jobs, nj)
	}
	for _, j := range p.Stack {
		if idx[j] >= 0 {
			cp.Stack = append(cp.Stack, idx[j])
		}
	}
	return &cp, keep, held, why
}

// reachable: places the ship can get to from the start without a banned leg.
func (p *Problem) reachable() []bool {
	n := len(p.Places)
	if n == 0 {
		n = len(p.T)
	}
	seen := make([]bool, n)
	if p.Start < n {
		seen[p.Start] = true
	}
	queue := []int{p.Start}
	for len(queue) > 0 {
		a := queue[0]
		queue = queue[1:]
		for b := 0; b < n; b++ {
			if !seen[b] && (p.LegBan == nil || !p.LegBan[a][b]) && !math.IsInf(p.T[a][b], 1) {
				seen[b] = true
				queue = append(queue, b)
			}
		}
	}
	return seen
}

// lift maps a sub-problem's plan back to the original job indexes.
func (p *Problem) lift(sp *Plan, keep, held []int, why []string) *Plan {
	m := func(xs []int) []int {
		out := make([]int, len(xs))
		for i, x := range xs {
			out[i] = keep[x]
		}
		return out
	}
	out := *sp
	out.Held, out.HeldWhy = held, why
	out.Late, out.Dug = m(sp.Late), m(sp.Dug)
	out.Stops = make([]Stop, len(sp.Stops))
	for i, st := range sp.Stops {
		st.Drops, st.Loads, st.Dug, st.Late = m(st.Drops), m(st.Loads), m(st.Dug), m(st.Late)
		out.Stops[i] = st
	}
	out.Slack = make([]float64, len(p.Jobs))
	out.Drop = make([]float64, len(p.Jobs))
	for j := range out.Slack {
		out.Slack[j], out.Drop[j] = math.NaN(), math.NaN()
	}
	for i, j := range keep {
		if i < len(sp.Slack) {
			out.Slack[j], out.Drop[j] = sp.Slack[i], sp.Drop[i]
		}
	}
	out.Seq = make([]Event, len(sp.Seq))
	for i, ev := range sp.Seq {
		out.Seq[i] = Event{keep[ev.Job], ev.Pick}
	}
	return &out
}

// ---------- exact ----------

type memoKey struct {
	place     int
	aboard    uint32
	delivered uint32
	stack     uint64 // job indexes bottom first, 4 bits each (≤ 16 lines)
}

type label struct{ t, cost float64 }

type exactSearch struct {
	p       *Problem
	memo    map[memoKey][]label
	best    float64
	bestSeq []Event
	seq     []Event
	nodes   int
	minIn   []float64 // fastest way into each place (seconds)
	minCost []float64 // cheapest way into each place (seconds plus leg preferences)
	limit   int
	pool    []*evalState
}

func (p *Problem) exact() *Plan {
	es := &exactSearch{p: p, memo: make(map[memoKey][]label, 1024), best: math.Inf(1), limit: 2_000_000}
	n := len(p.T)
	es.minIn = make([]float64, n)
	es.minCost = make([]float64, n)
	for q := 0; q < n; q++ {
		m, mc := math.Inf(1), math.Inf(1)
		for a := 0; a < n; a++ {
			if a == q || (p.LegBan != nil && p.LegBan[a][q]) {
				continue
			}
			m = math.Min(m, p.T[a][q])
			c := p.T[a][q]
			if p.LegCost != nil {
				c += p.LegCost[a][q]
			}
			mc = math.Min(mc, c)
		}
		if math.IsInf(m, 1) {
			m, mc = 0, 0
		}
		es.minIn[q], es.minCost[q] = m, mc
	}
	// A heuristic answer first: the search only looks at what can beat it.
	if h := p.heuristicSeq(60); h != nil {
		if r, ok := p.Evaluate(h, false); ok {
			es.best, es.bestSeq = r.Cost+1e-9, append([]Event(nil), h...)
		}
	}
	s := p.newState()
	es.startAt(s)
	solver := "exact"
	if es.nodes >= es.limit {
		solver = "exact-capped" // the node limit stopped it: still the best found
	}
	if es.bestSeq == nil {
		return &Plan{Solver: solver, OK: false, Nodes: es.nodes}
	}
	out, ok := p.Evaluate(es.bestSeq, true)
	if !ok {
		return &Plan{Solver: solver, OK: false, Nodes: es.nodes}
	}
	out.Solver, out.Seq, out.Nodes = solver, es.bestSeq, es.nodes
	return out
}

// startAt begins at the start place: lines aboard bound for it come off
// first only when the plan stops there, so both "stop here" and "leave" are
// tried.
func (es *exactSearch) startAt(s *evalState) {
	p := es.p
	// Option 1: stop at the start (drop what is due here, load here).
	needStop := false
	for _, j := range s.stack {
		if p.Jobs[j].To == p.Start {
			needStop = true
		}
	}
	for j := range p.Jobs {
		if s.status[j] == 0 && p.Jobs[j].From == p.Start {
			needStop = true
		}
	}
	if needStop {
		c := es.clone(s)
		p.arrive(c, p.Start, nil)
		mark := len(es.seq)
		es.markDropped(s, c)
		es.dfs(c)
		es.seq = es.seq[:mark]
		es.release(c)
	}
	// Option 2: leave at once.
	es.moves(s)
}

// clone copies s into a state from the pool; release gives it back. The
// search makes one state per node, so reusing them keeps it allocation-light.
func (es *exactSearch) clone(s *evalState) *evalState {
	var c *evalState
	if n := len(es.pool); n > 0 {
		c = es.pool[n-1]
		es.pool = es.pool[:n-1]
	} else {
		c = &evalState{stack: make([]int, 0, len(es.p.Jobs)), status: make([]uint8, len(es.p.Jobs))}
	}
	stack, status := c.stack[:0], c.status
	*c = *s
	c.stack = append(stack, s.stack...)
	c.status = status
	copy(c.status, s.status)
	return c
}

func (es *exactSearch) release(s *evalState) { es.pool = append(es.pool, s) }

// markDropped appends the drop events arrive made (for the sequence).
func (es *exactSearch) markDropped(before, after *evalState) {
	for j := range before.status {
		if before.status[j] == 1 && after.status[j] == 2 {
			es.seq = append(es.seq, Event{j, false})
		}
	}
}

func (es *exactSearch) key(s *evalState) (memoKey, bool) {
	if len(s.stack) > 16 || len(es.p.Jobs) > 32 {
		return memoKey{}, false
	}
	k := memoKey{place: s.place}
	for j, st := range s.status {
		switch st {
		case 1:
			k.aboard |= 1 << j
		case 2:
			k.delivered |= 1 << j
		}
	}
	for _, j := range s.stack {
		if j > 15 {
			return memoKey{}, false
		}
		k.stack = k.stack<<4 | uint64(j)
	}
	return k, true
}

// dominated reports whether an earlier visit of the same state was at least
// as early and as cheap; otherwise it records this visit.
func (es *exactSearch) dominated(s *evalState) bool {
	k, ok := es.key(s)
	if !ok {
		return false
	}
	ls := es.memo[k]
	for _, l := range ls {
		if l.t <= s.t+1e-9 && l.cost <= s.cost+1e-9 {
			return true
		}
	}
	kept := ls[:0]
	for _, l := range ls {
		if !(s.t <= l.t && s.cost <= l.cost) {
			kept = append(kept, l)
		}
	}
	es.memo[k] = append(kept, label{s.t, s.cost})
	return false
}

// bound is a lower bound on the cost of finishing from s.
func (es *exactSearch) bound(s *evalState) float64 {
	p := es.p
	lb := s.cost
	var need [64]bool
	for j, st := range s.status {
		jb := &p.Jobs[j]
		switch st {
		case 0:
			lb += 2 * p.handle(jb.SCU)
			if jb.From != s.place && jb.From < 64 {
				need[jb.From] = true
			}
			if jb.To < 64 {
				need[jb.To] = true
			}
		case 1:
			lb += p.handle(jb.SCU)
			if jb.To < 64 {
				need[jb.To] = true
			}
		}
		if st != 2 && jb.HasDue {
			arrive := s.t
			if jb.To != s.place {
				arrive += es.minIn[jb.To]
			}
			if late := arrive - jb.Due; late > 0 {
				lb += p.W.Late * late
			}
		}
	}
	for q := 0; q < len(need) && q < len(p.T); q++ {
		if !need[q] {
			continue
		}
		lb += p.W.Base
		if q != s.place {
			lb += es.minCost[q]
		}
		if p.PlaceCost != nil && p.PlaceCost[q] < 0 {
			lb += p.PlaceCost[q]
		}
	}
	return lb
}

func (es *exactSearch) dfs(s *evalState) {
	es.nodes++
	if es.nodes >= es.limit {
		return
	}
	done := true
	for _, st := range s.status {
		if st != 2 {
			done = false
			break
		}
	}
	if done {
		if s.cost < es.best {
			es.best = s.cost
			es.bestSeq = append(es.bestSeq[:0], es.seq...)
		}
		return
	}
	if es.bound(s) >= es.best || es.dominated(s) {
		return
	}
	p := es.p
	// Load another line here.
	for j := range p.Jobs {
		if s.status[j] != 0 || p.Jobs[j].From != s.place || s.hold+p.Jobs[j].SCU > p.Cap {
			continue
		}
		c := es.clone(s)
		p.load(c, j)
		es.seq = append(es.seq, Event{j, true})
		es.dfs(c)
		es.seq = es.seq[:len(es.seq)-1]
		es.release(c)
	}
	es.moves(s)
}

// moves tries every place with something to do, nearest first.
func (es *exactSearch) moves(s *evalState) {
	p := es.p
	type cand struct {
		q int
		d float64
	}
	var cands [32]cand
	list := cands[:0]
	for q := 0; q < len(p.T); q++ {
		if q == s.place || (p.LegBan != nil && p.LegBan[s.place][q]) {
			continue
		}
		useful := false
		free := p.Cap - s.hold
		for _, j := range s.stack {
			if p.Jobs[j].To == q {
				useful = true
				free += p.Jobs[j].SCU
			}
		}
		if !useful {
			for j := range p.Jobs {
				if s.status[j] == 0 && p.Jobs[j].From == q && p.Jobs[j].SCU <= free {
					useful = true
					break
				}
			}
		}
		if useful {
			list = append(list, cand{q, p.T[s.place][q]})
		}
	}
	sort.Slice(list, func(i, k int) bool { return list[i].d < list[k].d })
	for _, c := range list {
		n := es.clone(s)
		if p.arrive(n, c.q, nil) {
			mark := len(es.seq)
			es.markDropped(s, n)
			es.dfs(n)
			es.seq = es.seq[:mark]
		}
		es.release(n)
	}
}
