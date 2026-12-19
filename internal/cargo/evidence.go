package cargo

import (
	"encoding/json"

	"spoolup/internal/store"
)

// Every field SpoolUp Cargo keeps carries its evidence: the value, where it
// came from (SEEN telemetry, LOGGED Game.log, TOLD the player, EST
// inference, UNKNOWN) and when. Merging follows one rule set, used for live
// updates here and for imports in the store:
//
//   - A field with no value takes any value.
//   - Stronger evidence replaces weaker: TOLD > SEEN > LOGGED > EST.
//   - Equal evidence: the newer value replaces the older (telemetry
//     updating itself, the player correcting their own correction).
//   - Weaker evidence never replaces stronger. When the game (SEEN) says
//     something else than the player (TOLD), the player's value stays and
//     one question is raised: the game may be right, but only the player
//     can say so.
//   - The same value with stronger evidence upgrades the tag.

// Decision is what to do with a new value.
type Decision struct {
	Take bool // replace the field
	Ask  bool // keep the old value but ask the player (TOLD vs SEEN disagree)
}

// Decide applies the rules to the current field (has false when absent)
// and a new value.
func Decide(cur store.Field, has bool, nv store.Field) Decision {
	if !has || cur.T == store.Unknown || cur.T == "" || string(cur.V) == "null" {
		return Decision{Take: true}
	}
	rc, rn := store.Rank(cur.T), store.Rank(nv.T)
	same := cur.Same(nv)
	switch {
	case same:
		return Decision{Take: rn > rc}
	case rn > rc, rn == rc:
		return Decision{Take: true}
	case cur.T == store.Told && nv.T == store.Seen:
		return Decision{Ask: true}
	}
	return Decision{}
}

// ev builds a field.
func ev(v any, t store.Tag, src string, at int64) store.Field {
	b, _ := json.Marshal(v)
	return store.Field{V: b, T: t, Src: src, At: at}
}
