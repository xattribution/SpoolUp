package plan

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
)

// The heuristic: cheapest insertion of each line's pickup and drop into a
// sequence (tightest due first), then large-neighborhood search: take 2–4
// related lines out, put them back by regret-2 (the line that would lose
// most by waiting goes first), keep the result by simulated annealing. The
// random source has a fixed seed and the work a fixed budget of evaluations,
// so the answer never depends on the machine's speed.

// stepBudget is the work the search may do, counted in events decoded: about
// 30 ms on a desktop of 2026 for any stack size, and the same answer on any machine.
const stepBudget = 6_000_000

type scratch struct {
	s   evalState
	buf []Event
}

func (p *Problem) newScratch() *scratch {
	return &scratch{s: evalState{status: make([]uint8, len(p.Jobs)), stack: make([]int, 0, len(p.Jobs))},
		buf: make([]Event, 0, 2*len(p.Jobs)+2)}
}

// costOf is Evaluate without the details and without allocating: the cost,
// or +Inf for an invalid sequence. Lines not in seq at all are not required
// (partial sequences during insertion).
func (p *Problem) costOf(seq []Event, sc *scratch) float64 {
	s := &sc.s
	s.place, s.t, s.cost, s.hold, s.digs, s.lateSec, s.peak, s.deadHead = p.Start, 0, 0, 0, 0, 0, 0, 0
	for j := range s.status {
		s.status[j] = 0
	}
	s.stack = s.stack[:0]
	for _, j := range p.Stack {
		s.stack = append(s.stack, j)
		s.status[j] = 1
		s.hold += p.Jobs[j].SCU
	}
	started := false
	for _, ev := range seq {
		jb := &p.Jobs[ev.Job]
		if ev.Pick {
			if s.status[ev.Job] != 0 {
				return math.Inf(1)
			}
			if !started || s.place != jb.From {
				if !p.arrive(s, jb.From, nil) {
					return math.Inf(1)
				}
				started = true
			}
			if !p.load(s, ev.Job) {
				return math.Inf(1)
			}
			continue
		}
		switch s.status[ev.Job] {
		case 2:
			continue
		case 0:
			return math.Inf(1)
		}
		if !p.arrive(s, jb.To, nil) {
			return math.Inf(1)
		}
		started = true
	}
	return s.cost
}

type lns struct {
	p     *Problem
	sc    *scratch
	rng   *rand.Rand
	evals int
	steps int
}

func (l *lns) cost(seq []Event) float64 {
	l.evals++
	l.steps += len(seq) + 1
	return l.p.costOf(seq, l.sc)
}

// insertAt returns seq with job j's events placed at pick index i and drop
// index k (positions in the result). Aboard jobs have only a drop.
func insertAt(dst, seq []Event, j int, aboard bool, i, k int) []Event {
	dst = dst[:0]
	if aboard {
		dst = append(dst, seq[:k]...)
		dst = append(dst, Event{j, false})
		return append(dst, seq[k:]...)
	}
	// i ≤ k in seq coordinates: pick before seq[i], drop before seq[k].
	dst = append(dst, seq[:i]...)
	dst = append(dst, Event{j, true})
	dst = append(dst, seq[i:k]...)
	dst = append(dst, Event{j, false})
	return append(dst, seq[k:]...)
}

// bestInsert finds the cheapest place for job j in seq: its cost and the
// second cheapest (for regret), and the resulting sequence.
func (l *lns) bestInsert(seq []Event, j int) (best, second float64, out []Event) {
	aboard := l.p.Jobs[j].Aboard
	best, second = math.Inf(1), math.Inf(1)
	tmp := make([]Event, 0, len(seq)+2)
	var bi, bk = -1, -1
	n := len(seq)
	for i := 0; i <= n; i++ {
		if aboard && i > 0 {
			break
		}
		for k := i; k <= n; k++ {
			tmp = insertAt(tmp, seq, j, aboard, i, k)
			c := l.cost(tmp)
			switch {
			case c < best:
				second, best, bi, bk = best, c, i, k
			case c < second:
				second = c
			}
		}
	}
	if bi < 0 {
		return best, second, nil
	}
	return best, second, insertAt(make([]Event, 0, n+2), seq, j, aboard, bi, bk)
}

// insertionOrder: lines already aboard first (top of the stack first), then
// by due time, then as given.
func (p *Problem) insertionOrder() []int {
	order := make([]int, len(p.Jobs))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		ja, jb := &p.Jobs[order[a]], &p.Jobs[order[b]]
		if ja.Aboard != jb.Aboard {
			return ja.Aboard
		}
		if ja.HasDue != jb.HasDue {
			return ja.HasDue
		}
		return ja.HasDue && ja.Due < jb.Due
	})
	return order
}

func (l *lns) construct() []Event {
	seq := make([]Event, 0, 2*len(l.p.Jobs))
	for _, j := range l.p.insertionOrder() {
		_, _, next := l.bestInsert(seq, j)
		if next == nil {
			return nil
		}
		seq = next
	}
	return seq
}

// heuristicSeq is a good sequence: insertion improved by up to iters rounds.
func (p *Problem) heuristicSeq(iters int) []Event {
	l := &lns{p: p, sc: p.newScratch(), rng: rand.New(rand.NewSource(20261219))}
	seq := l.construct()
	if seq == nil {
		return nil
	}
	return l.improve(seq, iters)
}

func without(seq []Event, drop map[int]bool) []Event {
	out := make([]Event, 0, len(seq))
	for _, ev := range seq {
		if !drop[ev.Job] {
			out = append(out, ev)
		}
	}
	return out
}

// related picks k lines near a random one: sharing places, or close in due.
func (l *lns) related(k int) []int {
	p := l.p
	n := len(p.Jobs)
	seed := l.rng.Intn(n)
	type sc struct {
		j int
		d float64
	}
	list := make([]sc, 0, n)
	a := &p.Jobs[seed]
	for j := range p.Jobs {
		if j == seed {
			continue
		}
		b := &p.Jobs[j]
		d := p.T[a.From][b.From] + p.T[a.To][b.To]
		if a.HasDue && b.HasDue {
			d += math.Abs(a.Due-b.Due) / 4
		}
		d *= 0.5 + l.rng.Float64() // some noise so the same group isn't picked every time
		list = append(list, sc{j, d})
	}
	sort.Slice(list, func(x, y int) bool { return list[x].d < list[y].d })
	out := []int{seed}
	for i := 0; i < len(list) && len(out) < k; i++ {
		out = append(out, list[i].j)
	}
	return out
}

func (l *lns) improve(seq []Event, iters int) []Event {
	p := l.p
	cur, curCost := seq, l.cost(seq)
	best, bestCost := seq, curCost
	if len(p.Jobs) < 2 {
		return best
	}
	temp0 := 0.02 * curCost
	for it := 0; it < iters && l.steps < stepBudget; it++ {
		k := 2 + l.rng.Intn(3)
		if k > len(p.Jobs) {
			k = len(p.Jobs)
		}
		out := l.related(k)
		drop := map[int]bool{}
		for _, j := range out {
			drop[j] = true
		}
		cand := without(cur, drop)
		left := out
		ok := true
		for len(left) > 0 && ok {
			// regret-2: insert the line whose second choice is worst by most
			pick, pickRegret := -1, math.Inf(-1)
			var pickSeq []Event
			for idx, j := range left {
				b, s2, next := l.bestInsert(cand, j)
				if next == nil {
					continue
				}
				r := s2 - b
				if math.IsInf(s2, 1) {
					r = math.MaxFloat64 / 4
				}
				if r > pickRegret {
					pick, pickRegret, pickSeq = idx, r, next
				}
			}
			if pick < 0 {
				ok = false
				break
			}
			cand = pickSeq
			left = append(left[:pick:pick], left[pick+1:]...)
		}
		if !ok {
			continue
		}
		c := l.cost(cand)
		temp := temp0 * (1 - float64(it)/float64(iters))
		if c < curCost || (temp > 0 && l.rng.Float64() < math.Exp((curCost-c)/temp)) {
			cur, curCost = cand, c
			if c < bestCost-1e-9 {
				best, bestCost = cand, c
			}
		}
	}
	return best
}

func (p *Problem) heuristic() *Plan {
	l := &lns{p: p, sc: p.newScratch(), rng: rand.New(rand.NewSource(20261219))}
	seq := l.construct()
	if seq == nil {
		return &Plan{Solver: "heuristic", OK: false}
	}
	seq = l.improve(seq, p.Iters)
	out, ok := p.Evaluate(seq, true)
	if !ok {
		return &Plan{Solver: "heuristic", OK: false}
	}
	out.Solver, out.Seq, out.Nodes = "heuristic", seq, l.evals
	return out
}

// ---------- reasons ----------

func (p *Problem) tags(js []int) string {
	var b strings.Builder
	for i, j := range js {
		if i > 0 {
			b.WriteByte(',')
		}
		t := p.Jobs[j].Tag
		if t == "" {
			t = fmt.Sprint(j)
		}
		b.WriteString(t)
	}
	return b.String()
}

func mins(sec float64) string {
	if sec < 0 {
		return fmt.Sprintf("-%dm", int(math.Ceil(-sec/60)))
	}
	return fmt.Sprintf("%dm", int(sec/60))
}

// reason is the one line that says why stop i is where it is. It is built
// from the plan's own numbers (labels and values, no sentences): the drop
// with the least slack, a dig, a load that fills the hold.
func (p *Problem) reason(pl *Plan, i int) string {
	st := &pl.Stops[i]
	var parts []string
	if len(st.Late) > 0 {
		parts = append(parts, "LATE "+p.tags(st.Late))
	}
	if len(st.Drops) > 0 {
		tight, slack := -1, math.Inf(1)
		for _, j := range st.Drops {
			if p.Jobs[j].HasDue && pl.Slack[j] < slack {
				tight, slack = j, pl.Slack[j]
			}
		}
		s := "DROP " + p.tags(st.Drops)
		if tight >= 0 {
			s += " · slack " + mins(slack)
		}
		parts = append(parts, s)
	}
	if len(st.Dug) > 0 {
		parts = append(parts, "DIG "+p.tags(st.Dug))
	}
	if len(st.Loads) > 0 {
		parts = append(parts, fmt.Sprintf("LOAD %s deepest first · hold %d/%d", p.tags(st.Loads), st.Hold, p.Cap))
	}
	if st.PrefCst > 0 {
		parts = append(parts, "AVOID")
	}
	if len(parts) == 0 {
		return "PASS"
	}
	return strings.Join(parts, " · ")
}
