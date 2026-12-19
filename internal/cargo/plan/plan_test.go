package plan

import (
	"math"
	"math/rand"
	"testing"
	"time"
)

// randomProblem is a plausible run: places on a plane (travel 1–15 min),
// lines of 8–96 SCU, most with a deadline, some already aboard.
func randomProblem(r *rand.Rand, places, jobs int) *Problem {
	type pt struct{ x, y float64 }
	ps := make([]pt, places)
	for i := range ps {
		ps[i] = pt{r.Float64() * 800, r.Float64() * 800}
	}
	p := &Problem{Start: 0, Cap: 96 + 32*r.Intn(6)}
	p.T = make([][]float64, places)
	p.TEst = make([][]bool, places)
	for a := range ps {
		p.T[a] = make([]float64, places)
		p.TEst[a] = make([]bool, places)
		p.Places = append(p.Places, string(rune('P'+a)))
		for b := range ps {
			if a != b {
				d := math.Hypot(ps[a].x-ps[b].x, ps[a].y-ps[b].y)
				p.T[a][b] = 60 + d*(1+0.1*r.Float64())
			}
		}
	}
	for j := 0; j < jobs; j++ {
		from := r.Intn(places)
		to := (from + 1 + r.Intn(places-1)) % places
		jb := Job{ID: string(rune('a' + j)), Tag: string(rune('A' + j)), From: from, To: to,
			SCU: 8 * (1 + r.Intn(12)), Pay: float64(5000 + r.Intn(40000))}
		if jb.SCU > p.Cap {
			jb.SCU = p.Cap
		}
		if r.Float64() < 0.7 {
			jb.HasDue, jb.Due = true, float64(600+r.Intn(3600))
		}
		p.Jobs = append(p.Jobs, jb)
	}
	// One or two lines already aboard (loaded at the start, any order).
	hold := 0
	for j := 0; j < jobs && j < 2; j++ {
		if r.Float64() < 0.35 && hold+p.Jobs[j].SCU <= p.Cap {
			p.Stack = append(p.Stack, j)
			p.Jobs[j].Aboard = true
			hold += p.Jobs[j].SCU
		}
	}
	return p
}

// brute tries every order of pickups and drops (pickup before drop) through
// the same decoder: the plain answer the exact search must match.
func brute(p *Problem) (float64, []Event) {
	p.W = p.W.withDefaults()
	n := len(p.Jobs)
	aboard := make([]bool, n)
	for _, j := range p.Stack {
		aboard[j] = true
	}
	picked := append([]bool(nil), aboard...)
	dropped := make([]bool, n)
	best := math.Inf(1)
	var bestSeq []Event
	seq := make([]Event, 0, 2*n)
	sc := p.newScratch()
	var rec func(left int)
	rec = func(left int) {
		if left == 0 {
			if c := p.costOf(seq, sc); c < best {
				if _, ok := p.Evaluate(seq, false); ok {
					best, bestSeq = c, append([]Event(nil), seq...)
				}
			}
			return
		}
		for j := 0; j < n; j++ {
			if !picked[j] {
				picked[j] = true
				seq = append(seq, Event{j, true})
				rec(left - 1)
				seq = seq[:len(seq)-1]
				picked[j] = false
			} else if !dropped[j] {
				dropped[j] = true
				seq = append(seq, Event{j, false})
				rec(left - 1)
				seq = seq[:len(seq)-1]
				dropped[j] = false
			}
		}
	}
	events := 0
	for j := 0; j < n; j++ {
		events++
		if !aboard[j] {
			events++
		}
	}
	rec(events)
	return best, bestSeq
}

func TestExactMatchesBruteForce(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	cases := 0
	for i := 0; i < 160; i++ {
		jobs := 1 + r.Intn(5)
		p := randomProblem(r, 3+r.Intn(4), jobs)
		if i%5 == 0 { // preferences in play: an avoided place, a banned leg, a preferred one
			p.PlaceCost = make([]float64, len(p.T))
			p.PlaceCost[1] = 300
			p.PlaceCost[len(p.T)-1] = -60
			p.LegCost = make([][]float64, len(p.T))
			p.LegBan = make([][]bool, len(p.T))
			for a := range p.T {
				p.LegCost[a] = make([]float64, len(p.T))
				p.LegBan[a] = make([]bool, len(p.T))
			}
			p.LegCost[0][2], p.LegCost[2][0] = 300, 300
			p.LegBan[1][2], p.LegBan[2][1] = true, true
		}
		p.prepare() // brute force flies the same closed legs the solver does
		want, _ := brute(p)
		got := Solve(p)
		if math.IsInf(want, 1) {
			if got.OK && len(got.Held) == 0 {
				t.Fatalf("case %d: brute force found no plan, exact found %v", i, got.Cost)
			}
			continue
		}
		if len(got.Held) > 0 {
			continue // brute force has no notion of holding a line back
		}
		cases++
		if !got.OK || math.Abs(got.Cost-want) > 1e-6 {
			t.Fatalf("case %d (%d lines): exact %v (ok %v), brute force %v", i, jobs, got.Cost, got.OK, want)
		}
		// The plan's own evaluation agrees with the search's cost.
		if again, ok := p.Evaluate(got.Seq, false); !ok || math.Abs(again.Cost-got.Cost) > 1e-6 {
			t.Fatalf("case %d: the sequence evaluates to %v, the search said %v", i, again, got.Cost)
		}
	}
	if cases < 100 {
		t.Fatalf("only %d comparable cases", cases)
	}
	t.Logf("exact == brute force on %d random instances", cases)
}

func TestHeuristicIsCloseToExact(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	worst, sum, n := 0.0, 0.0, 0
	for i := 0; i < 24; i++ {
		jobs := 8 + i%3 // 8 to 10 lines
		p := randomProblem(r, 6, jobs)
		p.ExactMax = 10
		ex := Solve(p)
		h := *p
		h.ExactMax = 1
		he := Solve(&h)
		if !ex.OK || !he.OK || ex.Solver != "exact" {
			t.Fatalf("case %d: exact %v %s, heuristic %v", i, ex.OK, ex.Solver, he.OK)
		}
		if he.Cost < ex.Cost-1e-6 {
			t.Fatalf("case %d: heuristic %v beat exact %v", i, he.Cost, ex.Cost)
		}
		gap := (he.Cost - ex.Cost) / ex.Cost
		worst = math.Max(worst, gap)
		sum += gap
		n++
	}
	t.Logf("heuristic vs exact on %d instances of 8–10 lines: mean gap %.2f%%, worst %.2f%%", n, 100*sum/float64(n), 100*worst)
	if sum/float64(n) > 0.03 {
		t.Fatalf("mean gap %.2f%% over 3%%", 100*sum/float64(n))
	}
}

func TestDeterministic(t *testing.T) {
	r := rand.New(rand.NewSource(99))
	p := randomProblem(r, 7, 14)
	a := Solve(p)
	for i := 0; i < 3; i++ {
		b := Solve(p)
		if a.Cost != b.Cost || len(a.Seq) != len(b.Seq) {
			t.Fatal("same input, different plan")
		}
		for k := range a.Seq {
			if a.Seq[k] != b.Seq[k] {
				t.Fatal("same input, different order")
			}
		}
	}
	if a.Solver != "heuristic" {
		t.Errorf("14 lines solved by %s", a.Solver)
	}
}

// line builds a job for the hand-made cases.
func line(tag string, from, to, scu int, due float64) Job {
	j := Job{ID: tag, Tag: tag, From: from, To: to, SCU: scu, Pay: 10000}
	if due > 0 {
		j.HasDue, j.Due = true, due
	}
	return j
}

func grid(n int, d float64) [][]float64 {
	t := make([][]float64, n)
	for a := range t {
		t[a] = make([]float64, n)
		for b := range t[a] {
			if a != b {
				t[a][b] = d
			}
		}
	}
	return t
}

func TestAdversarialCases(t *testing.T) {
	t.Run("LIFO trap: load order follows the drop order", func(t *testing.T) {
		// A and B load at 0; B drops at 1 first, A at 2. Deepest first: A then B.
		p := &Problem{T: grid(3, 300), Cap: 100, Jobs: []Job{line("A", 0, 2, 40, 0), line("B", 0, 1, 40, 0)}}
		pl := Solve(p)
		if pl.Digs != 0 || len(pl.Stops) != 3 {
			t.Fatalf("digs %d stops %+v", pl.Digs, pl.Stops)
		}
		if l := pl.Stops[0].Loads; len(l) != 2 || l[0] != 0 || l[1] != 1 {
			t.Errorf("stow order %v, want A (deepest) then B", l)
		}
	})
	t.Run("a dig is cheaper than a detour", func(t *testing.T) {
		// A aboard under B; A drops at 1 which is on the way, B at 2 far away.
		tt := grid(3, 300)
		tt[1][2], tt[2][1] = 3000, 3000
		tt[0][2], tt[2][0] = 3000, 3000
		p := &Problem{T: tt, Cap: 100, Jobs: []Job{line("A", 9, 1, 10, 0), line("B", 9, 2, 10, 0)}, Stack: []int{0, 1}}
		p.Jobs[0].From, p.Jobs[1].From = 0, 0
		pl := Solve(p)
		if pl.Digs != 1 || pl.Stops[0].Place != 1 {
			t.Fatalf("digs %d first stop %d", pl.Digs, pl.Stops[0].Place)
		}
	})
	t.Run("capacity forces two trips", func(t *testing.T) {
		p := &Problem{T: grid(2, 200), Cap: 64, Jobs: []Job{line("A", 0, 1, 64, 0), line("B", 0, 1, 64, 0)}}
		pl := Solve(p)
		if !pl.OK || pl.Peak != 64 || len(pl.Stops) != 4 {
			t.Fatalf("ok %v peak %d stops %d", pl.OK, pl.Peak, len(pl.Stops))
		}
	})
	t.Run("too big is held, the rest planned", func(t *testing.T) {
		p := &Problem{T: grid(2, 200), Cap: 32, Jobs: []Job{line("A", 0, 1, 64, 0), line("B", 0, 1, 16, 0)}}
		pl := Solve(p)
		if len(pl.Held) != 1 || pl.Held[0] != 0 || !pl.OK || len(pl.Stops) != 2 {
			t.Fatalf("held %v stops %d", pl.Held, len(pl.Stops))
		}
	})
	t.Run("a deadline that can't be met is late, not dropped", func(t *testing.T) {
		p := &Problem{T: grid(2, 900), Cap: 100, Jobs: []Job{line("A", 0, 1, 10, 300)}}
		pl := Solve(p)
		if !pl.OK || len(pl.Late) != 1 || pl.LateSec <= 0 || pl.Slack[0] >= 0 {
			t.Fatalf("late %v sec %v slack %v", pl.Late, pl.LateSec, pl.Slack)
		}
	})
	t.Run("deadlines reorder the drops", func(t *testing.T) {
		// B is due soon at 2, A later at 1; both aboard, B on top.
		p := &Problem{T: grid(3, 400), Cap: 100, Jobs: []Job{line("A", 0, 1, 10, 5000), line("B", 0, 2, 10, 500)}, Stack: []int{0, 1}}
		pl := Solve(p)
		if pl.Stops[0].Place != 2 || len(pl.Late) != 0 {
			t.Fatalf("first stop %d late %v", pl.Stops[0].Place, pl.Late)
		}
	})
	t.Run("a NEVER leg is routed around", func(t *testing.T) {
		tt := grid(3, 300)
		ban := [][]bool{{false, true, false}, {true, false, false}, {false, false, false}}
		p := &Problem{T: tt, LegBan: ban, Cap: 100, Jobs: []Job{line("A", 0, 1, 10, 0)}}
		pl := Solve(p)
		if !pl.OK || len(pl.Stops) != 2 || pl.Stops[1].Place != 1 || len(pl.Stops[1].Via) != 1 || pl.Stops[1].Via[0] != 2 {
			t.Fatalf("stops %+v", pl.Stops)
		}
		if pl.Time < 600 {
			t.Fatalf("time %v: the way around takes two legs", pl.Time)
		}
	})
	t.Run("an unreachable drop is held", func(t *testing.T) {
		ban := [][]bool{{false, true}, {true, false}}
		p := &Problem{T: grid(2, 300), LegBan: ban, Cap: 100, Jobs: []Job{line("A", 0, 1, 10, 0)}}
		pl := Solve(p)
		if len(pl.Held) != 1 || pl.HeldWhy[0] != "drop unreachable" {
			t.Fatalf("held %v %v", pl.Held, pl.HeldWhy)
		}
	})
	t.Run("an avoided place costs once per stop and shows as AVOID", func(t *testing.T) {
		jobs := []Job{line("A", 0, 2, 10, 0), line("B", 0, 1, 10, 0)}
		plain := Solve(&Problem{T: grid(3, 300), Cap: 100, Jobs: jobs})
		p := &Problem{T: grid(3, 300), Cap: 100, PlaceCost: []float64{0, 300, 0}, Jobs: jobs}
		pl := Solve(p)
		if math.Abs(pl.Cost-plain.Cost-300) > 1e-6 {
			t.Fatalf("cost %v vs %v", pl.Cost, plain.Cost)
		}
		found := false
		for _, st := range pl.Stops {
			if st.Place == 1 && st.PrefCst == 300 && len(st.Reason) > 0 {
				found = true
			}
		}
		if !found {
			t.Fatalf("stops %+v", pl.Stops)
		}
	})
	t.Run("an avoided leg is flown around when that is cheaper", func(t *testing.T) {
		lc := [][]float64{{0, 900, 0}, {900, 0, 0}, {0, 0, 0}}
		p := &Problem{T: grid(3, 300), LegCost: lc, Cap: 100, Jobs: []Job{line("A", 0, 1, 10, 0)}}
		pl := Solve(p)
		if len(pl.Stops) != 2 || len(pl.Stops[1].Via) != 1 {
			t.Fatalf("stops %+v", pl.Stops)
		}
	})
	t.Run("drop at the start", func(t *testing.T) {
		p := &Problem{T: grid(2, 300), Cap: 100, Jobs: []Job{line("A", 1, 0, 10, 0)}, Stack: []int{0}}
		pl := Solve(p)
		if !pl.OK || len(pl.Stops) != 1 || pl.Stops[0].Place != 0 || math.Abs(pl.Time-71) > 1e-9 {
			t.Fatalf("stops %+v time %v", pl.Stops, pl.Time)
		}
	})
	t.Run("nothing to do", func(t *testing.T) {
		pl := Solve(&Problem{T: grid(1, 0), Cap: 10})
		if !pl.OK || len(pl.Stops) != 0 {
			t.Fatalf("%+v", pl)
		}
	})
	t.Run("many lines, one place pair", func(t *testing.T) {
		var jobs []Job
		for i := 0; i < 20; i++ {
			jobs = append(jobs, line(string(rune('A'+i)), 0, 1, 8, 0))
		}
		pl := Solve(&Problem{T: grid(2, 300), Cap: 160, Jobs: jobs})
		if !pl.OK || len(pl.Stops) != 2 || pl.Digs != 0 {
			t.Fatalf("stops %d digs %d", len(pl.Stops), pl.Digs)
		}
	})
}

func TestTimeBudgets(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	for _, c := range []struct {
		jobs  int
		limit time.Duration
	}{{6, 5 * time.Millisecond}, {8, 50 * time.Millisecond}, {20, 200 * time.Millisecond}} {
		var worst time.Duration
		for i := 0; i < 10; i++ {
			p := randomProblem(r, 7, c.jobs)
			t0 := time.Now()
			pl := Solve(p)
			if d := time.Since(t0); d > worst {
				worst = d
			}
			if !pl.OK && len(pl.Held) == 0 {
				t.Fatalf("%d lines: no plan", c.jobs)
			}
		}
		t.Logf("%d lines: worst %v of 10", c.jobs, worst)
		// Timing in tests is noisy on a busy machine: allow 4× before failing.
		if worst > 4*c.limit {
			t.Errorf("%d lines took %v (target %v)", c.jobs, worst, c.limit)
		}
	}
}

func benchSolve(b *testing.B, jobs int) {
	r := rand.New(rand.NewSource(11))
	ps := make([]*Problem, 16)
	for i := range ps {
		ps[i] = randomProblem(r, 7, jobs)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Solve(ps[i%len(ps)])
	}
}

func BenchmarkSolve6(b *testing.B)  { benchSolve(b, 6) }
func BenchmarkSolve8(b *testing.B)  { benchSolve(b, 8) }
func BenchmarkSolve12(b *testing.B) { benchSolve(b, 12) }
func BenchmarkSolve24(b *testing.B) { benchSolve(b, 24) }
