package cargo

import (
	"math"
	"sort"

	"spoolup/internal/store"
)

// The leg book: how long getting from one place to another takes, learned
// from the player's own flights (depart P → arrive Q, per ship class). An
// estimate is the median of the last 7 samples, shrunk toward a prior:
//
//	est = (2·prior + n·median) / (2 + n)
//
// so one odd flight (a detour, a stop on the way) moves it only partly. The
// prior is a straight line fitted to the player's quantum samples (seconds
// against distance) when there are enough of them, else a rough figure by
// how far apart the places are (same body, same system, another system).
// Slack is computed against the 75th percentile, which is the cautious side.

const (
	priorSameBody   = 240.0
	priorSameSystem = 600.0
	priorOther      = 1800.0
	legWindow       = 7
)

// LegEstimate is a travel time with its evidence.
type LegEstimate struct {
	Sec     float64 `json:"sec"`
	P75     float64 `json:"p75"`
	Median  float64 `json:"median"`
	Prior   float64 `json:"prior"`
	Samples int     `json:"samples"`
	Tag     string  `json:"tag"` // seen: learned from this class; est: another class, the way back, or the prior
}

// legBook is a snapshot of the store's legs, read at planning time.
type legBook struct {
	byKey map[string][]store.Sample // from|to|class
	dist  map[string]float64        // from|to → quantum distance (m)
	fitA  float64                   // seconds = A + B·Gm, when fitted
	fitB  float64
	fit   bool
	gaz   *gazetteer
}

func legKey(from, to, class string) string { return from + "|" + to + "|" + class }

func newLegBook(st *store.Store, gaz *gazetteer) *legBook {
	b := &legBook{byKey: map[string][]store.Sample{}, dist: map[string]float64{}, gaz: gaz}
	var xs, ys []float64
	if st != nil {
		st.Each(store.KLeg, func(e *store.Entity) bool {
			var l store.Leg
			if e.Decode(&l) != nil {
				return true
			}
			b.byKey[legKey(l.From, l.To, l.Class)] = l.Samples
			if l.QTDist > 0 {
				b.dist[l.From+"|"+l.To] = l.QTDist
			}
			for _, s := range l.Samples {
				if s.D > 0 && s.S > 0 {
					xs = append(xs, s.D/1e9)
					ys = append(ys, s.S)
				}
			}
			return true
		})
	}
	if len(xs) >= 3 {
		b.fitA, b.fitB, b.fit = fitLine(xs, ys)
	}
	return b
}

// fitLine is least squares y = a + b·x; ok false when x has no spread.
func fitLine(xs, ys []float64) (a, b float64, ok bool) {
	n := float64(len(xs))
	var sx, sy, sxx, sxy float64
	for i := range xs {
		sx += xs[i]
		sy += ys[i]
		sxx += xs[i] * xs[i]
		sxy += xs[i] * ys[i]
	}
	den := n*sxx - sx*sx
	if math.Abs(den) < 1e-9 {
		return 0, 0, false
	}
	b = (n*sxy - sx*sy) / den
	a = (sy - b*sx) / n
	return a, b, b > 0
}

func median(v []float64) float64 { return quantile(v, 0.5) }

func quantile(v []float64, q float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	pos := q * float64(len(s)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	return s[lo] + (s[hi]-s[lo])*(pos-float64(lo))
}

func (b *legBook) prior(from, to string) float64 {
	if d, ok := b.dist[from+"|"+to]; ok && b.fit {
		return math.Max(30, b.fitA+b.fitB*d/1e9)
	}
	if d, ok := b.dist[to+"|"+from]; ok && b.fit {
		return math.Max(30, b.fitA+b.fitB*d/1e9)
	}
	if b.gaz != nil {
		bf, bt := b.gaz.body(from), b.gaz.body(to)
		sf, stt := b.gaz.system(from), b.gaz.system(to)
		switch {
		case bf != "" && bf == bt:
			return priorSameBody
		case sf != "" && stt != "" && sf != stt:
			return priorOther
		}
	}
	return priorSameSystem
}

// estimate is the travel time from → to for a ship class.
func (b *legBook) estimate(from, to, class string) LegEstimate {
	if from == to {
		return LegEstimate{Tag: "seen"}
	}
	prior := b.prior(from, to)
	tag := "seen"
	samples := b.byKey[legKey(from, to, class)]
	if len(samples) == 0 {
		tag = "est"
		// Another class's flights of this leg, then the way back: better than nothing.
		var keys []string
		prefix := from + "|" + to + "|"
		for k, s := range b.byKey {
			if len(s) > 0 && len(k) > len(prefix) && k[:len(prefix)] == prefix {
				keys = append(keys, k)
			}
		}
		if len(keys) > 0 {
			sort.Strings(keys) // the same choice every time
			samples = b.byKey[keys[0]]
		}
		if len(samples) == 0 {
			samples = b.byKey[legKey(to, from, class)]
		}
	}
	if len(samples) > legWindow {
		samples = samples[len(samples)-legWindow:]
	}
	if len(samples) == 0 {
		return LegEstimate{Sec: prior, P75: prior * 1.25, Prior: prior, Tag: "est"}
	}
	secs := make([]float64, len(samples))
	for i, s := range samples {
		secs[i] = s.S
	}
	n := float64(len(secs))
	med := median(secs)
	est := (2*prior + n*med) / (2 + n)
	p75 := (2*prior*1.25 + n*quantile(secs, 0.75)) / (2 + n)
	return LegEstimate{Sec: est, P75: math.Max(p75, est), Median: med, Prior: prior, Samples: len(secs), Tag: tag}
}
