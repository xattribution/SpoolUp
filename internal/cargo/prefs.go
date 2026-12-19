package cargo

import (
	"sort"
	"strings"

	"spoolup/internal/store"
)

// Preferences: PREFER, AVOID or NEVER on a ship, place, leg, giver,
// contract type, commodity or jurisdiction.
//
//	NEVER   hard: a contract touching it is HELD with the reason; a NEVER
//	        leg is never flown (the plan goes around it); a NEVER ship is
//	        hidden from planning; an offer touching it is PASS.
//	AVOID   soft: +300 s of cost per stop at the place, per flight of the
//	        leg, per contract of the giver, type or commodity; a plan that
//	        still uses it lists a BREAK.
//	PREFER  −60 s per use: a tie-breaker, never a reason to fly further.

const (
	Prefer = "prefer"
	Avoid  = "avoid"
	Never  = "never"

	avoidCost  = 300.0
	preferCost = -60.0
)

// PrefKinds are the things a preference can be about.
var PrefKinds = []string{"place", "leg", "giver", "type", "ship", "commodity", "juris"}

// PrefRow is one preference.
type PrefRow struct {
	Kind  string `json:"kind"`
	Key   string `json:"key"`
	Level string `json:"level"`
	Src   string `json:"src,omitempty"`
}

// PrefID is the store id of a preference: kind|key, a leg's ends sorted.
func PrefID(kind, key string) string {
	if kind == "leg" {
		key = LegPrefKey(key)
	}
	return kind + "|" + normPrefKey(kind, key)
}

// LegPrefKey writes a leg "a|b" with its ends in order: a leg is the same
// either way.
func LegPrefKey(key string) string {
	a, b, ok := strings.Cut(key, "|")
	if !ok {
		return key
	}
	if b < a {
		a, b = b, a
	}
	return a + "|" + b
}

func normPrefKey(kind, key string) string {
	switch kind {
	case "giver", "type", "commodity", "juris":
		return Norm(key)
	}
	return key
}

// prefs is a snapshot of the preferences.
type prefs struct {
	m map[string]PrefRow // PrefID → row
}

func loadPrefs(st *store.Store) *prefs {
	p := &prefs{m: map[string]PrefRow{}}
	if st == nil {
		return p
	}
	st.Each(store.KPref, func(e *store.Entity) bool {
		var r store.Pref
		_ = e.Decode(&r)
		if r.Level == Prefer || r.Level == Avoid || r.Level == Never {
			p.m[e.ID] = PrefRow{Kind: r.Kind, Key: r.Key, Level: r.Level, Src: r.Src}
		}
		return true
	})
	return p
}

func (p *prefs) level(kind, key string) string {
	if p == nil || key == "" {
		return ""
	}
	return p.m[PrefID(kind, key)].Level
}

func (p *prefs) rows() []PrefRow {
	out := make([]PrefRow, 0, len(p.m))
	for _, r := range p.m {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// costOf is the planning cost of one use at a level.
func costOf(level string) float64 {
	switch level {
	case Avoid:
		return avoidCost
	case Prefer:
		return preferCost
	}
	return 0
}

// Held is a line the planner leaves out, and why ("NEVER LOR").
type Held struct {
	Tag  string `json:"tag"`
	Line string `json:"line"`
	Why  string `json:"why"`
}

// Break is an AVOID the plan still uses.
type Break struct {
	Stop  int    `json:"stop"` // 1-based stop number, 0 for the whole run
	Kind  string `json:"kind"`
	Key   string `json:"key"`
	Label string `json:"label"`
}
