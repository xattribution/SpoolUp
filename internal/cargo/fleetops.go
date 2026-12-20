package cargo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"time"

	"spoolup/internal/store"
)

type shipSel struct {
	id, class, name string
	cap             int
	capTag          string
}

// selectedShip is the ship plans are made for: the one marked selected (the
// live ship marks itself), else the only one, else none.
func (e *Engine) selectedShip() shipSel {
	var sel, only shipSel
	n := 0
	// The ships first, the preferences after: a store call inside Each would
	// take its read lock twice, which can deadlock behind a waiting writer.
	type row struct {
		s        shipSel
		selected bool
	}
	var rows []row
	e.st.Each(store.KShip, func(en *store.Entity) bool {
		rows = append(rows, row{shipSel{id: en.ID, class: en.Str("class"), name: en.Str("name"), cap: int(en.Num("cap")),
			capTag: string(en.TagOf("cap"))}, en.Bool("selected")})
		return true
	})
	for _, r := range rows {
		if p, ok := e.st.Get(store.KPref, PrefID("ship", r.s.id)); ok && p.Str("level") == Never {
			continue
		}
		n++
		only = r.s
		if r.selected {
			sel = r.s
		}
	}
	if sel.id != "" {
		return sel
	}
	if n == 1 {
		return only
	}
	return shipSel{}
}

// onLiveShip: the ship the player sits in selects itself, and joins the
// fleet if it wasn't there (TOLD by flying it: it is theirs to fly).
func (e *Engine) onLiveShip(s ObsShip, at int64) {
	if s.Class == "" && s.Name == "" {
		return
	}
	found := ""
	e.st.Each(store.KShip, func(en *store.Entity) bool {
		if s.Class != "" && en.Str("class") == s.Class {
			found = en.ID
			return false
		}
		return true
	})
	if found == "" {
		name, maker, cap := s.Name, s.Maker, 0
		capTag := store.Unknown
		if rec, _ := e.o.Ships.Match(s.Class); rec != nil {
			name, maker, cap, capTag = rec.Name, rec.Maker, rec.Cap, store.Est
		} else if rec, _ := e.o.Ships.Match(s.Name); rec != nil {
			name, maker, cap, capTag = rec.Name, rec.Maker, rec.Cap, store.Est
		}
		found = store.NewID(time.UnixMilli(at))
		_ = e.st.Add(store.KShip, found, map[string]any{"class": s.Class, "name": name, "maker": maker, "source": "live"}, store.Seen, "telemetry", at)
		_ = e.st.Set(store.KShip, found, "cap", cap, capTag, "ships.json", at)
	}
	e.selectShip(found, store.Seen, "live", at)
	e.t.journal(at, "SHIP "+s.Name)
}

func (e *Engine) selectShip(id string, tag store.Tag, src string, at int64) {
	var others []string
	e.st.Each(store.KShip, func(en *store.Entity) bool {
		if en.ID != id && en.Bool("selected") {
			others = append(others, en.ID)
		}
		return true
	})
	for _, o := range others {
		_ = e.st.Set(store.KShip, o, "selected", false, tag, src, at)
	}
	if en, ok := e.st.Get(store.KShip, id); !ok || !en.Bool("selected") {
		_ = e.st.Set(store.KShip, id, "selected", true, tag, src, at)
	}
	if e.t.run != "" {
		s := e.selectedShip()
		_ = e.st.Add(store.KRun, e.t.run, map[string]any{"ship": s.id, "class": s.class, "cap": s.cap}, tag, src, at)
	}
	e.dirty.plan, e.dirty.view = true, true
}

// importFleet adds the ships of an export. A ship already in the fleet (same
// model and nickname, as many times as the file lists it) isn't added again,
// so importing the same file twice changes nothing.
func (e *Engine) importFleet(format string, data []byte, at int64) (*FleetImport, int, error) {
	fi, err := ParseFleet(format, data, e.o.Ships)
	if err != nil {
		return nil, 0, err
	}
	have := map[string]int{}
	e.st.Each(store.KShip, func(en *store.Entity) bool {
		have[Norm(en.Str("name"))+"|"+Norm(en.Str("nickname"))]++
		return true
	})
	seen := map[string]int{}
	added := 0
	src := "file"
	if fi.Format == "paste" {
		src = "paste"
	}
	for _, r := range fi.Rows {
		name := r.Model
		if name == "" {
			name = r.Name
		}
		key := Norm(name) + "|" + Norm(r.Nickname)
		seen[key]++
		if seen[key] <= have[key] {
			continue
		}
		id := store.NewID(time.UnixMilli(at))
		f := map[string]any{"name": name, "maker": r.Maker, "nickname": r.Nickname, "source": src}
		if r.Class != "" {
			f["class"] = r.Class
		}
		if err := e.st.Add(store.KShip, id, f, store.Told, src, at); err != nil {
			return fi, added, err
		}
		capTag := store.Est
		if r.Model == "" {
			capTag = store.Unknown
		}
		_ = e.st.Set(store.KShip, id, "cap", r.Cap, capTag, "ships.json", at)
		added++
	}
	e.dirty.plan, e.dirty.view = true, true
	return fi, added, nil
}

// ErrNoShips: a hangar read with no ship in it. The fleet stays as it was
// rather than losing the last read's ships.
var ErrNoShips = errors.New("no ships found")

// RSIImport is what a hangar read changed. Src undoes it (store.UndoImport).
type RSIImport struct {
	Src       string       `json:"src"`
	Read      int          `json:"read"`      // ships the page listed
	Added     int          `json:"added"`     //
	Removed   int          `json:"removed"`   // the last read's ships no longer listed
	Kept      int          `json:"kept"`      // the last read's ships listed again
	Elsewhere int          `json:"elsewhere"` // already in the fleet from another source
	Unmatched int          `json:"unmatched"` // not in ships.json: kept with an unknown capacity
	Import    *FleetImport `json:"import"`
}

// importRSI makes the fleet's "rsi" ships what the hangar page lists now: the
// last read's ships listed again keep their ids (and the preferences and
// selection on them), new ones are added, gone ones removed. A ship the fleet
// already has from another source isn't added twice. Every change is one
// event with src "import:rsi-…", removals carrying the ship's fields, so
// store.UndoImport takes the whole refresh back.
func (e *Engine) importRSI(data []byte, at int64) (*RSIImport, error) {
	fi, err := ParseFleet("rsi", data, e.o.Ships)
	if err != nil {
		return nil, err
	}
	if len(fi.Rows) == 0 {
		return nil, ErrNoShips
	}
	sum := sha256.Sum256(append(strconv.AppendInt(nil, at, 10), data...))
	out := &RSIImport{Src: "import:rsi-" + hex.EncodeToString(sum[:6]), Read: len(fi.Rows), Import: fi}
	key := func(name, nick string) string { return Norm(name) + "|" + Norm(nick) }
	mine := map[string][]store.Entity{} // the last read's ships, by key, oldest first
	other := map[string]int{}
	e.st.Each(store.KShip, func(en *store.Entity) bool {
		k := key(en.Str("name"), en.Str("nickname"))
		if en.Str("source") == "rsi" {
			mine[k] = append(mine[k], *en)
		} else {
			other[k]++
		}
		return true
	})
	field := func(v any, t store.Tag, src string) store.Field {
		b, _ := json.Marshal(v)
		return store.Field{V: b, T: t, Src: src, At: at}
	}
	var evs []store.Event
	seen := map[string]int{}
	for _, r := range fi.Rows {
		name := r.Model
		if name == "" {
			name = r.Name
			out.Unmatched++
		}
		k := key(name, r.Nickname)
		if l := mine[k]; len(l) > 0 {
			mine[k] = l[1:]
			out.Kept++
			continue
		}
		seen[k]++
		if seen[k] <= other[k] {
			out.Elsewhere++
			continue
		}
		ff := map[string]store.Field{
			"name": field(name, store.Told, "rsi"), "maker": field(r.Maker, store.Told, "rsi"),
			"nickname": field(r.Nickname, store.Told, "rsi"), "source": field("rsi", store.Told, "rsi"),
		}
		if r.Class != "" {
			ff["class"] = field(r.Class, store.Told, "rsi")
		}
		capTag := store.Est
		if r.Model == "" {
			capTag = store.Unknown
		}
		ff["cap"] = field(r.Cap, capTag, "ships.json")
		evs = append(evs, store.Event{K: store.KShip, ID: store.NewID(time.UnixMilli(at)), Op: store.OpMerge, F: "created",
			Fields: ff, Src: out.Src, At: at})
		out.Added++
	}
	keys := make([]string, 0, len(mine))
	for k := range mine {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, en := range mine[k] {
			evs = append(evs, store.Event{K: store.KShip, ID: en.ID, Op: store.OpDel, Prev: en.F, Src: out.Src, At: at})
			out.Removed++
		}
	}
	if err := e.st.Apply(evs...); err != nil {
		return nil, err
	}
	if len(evs) == 0 {
		out.Src = "" // nothing changed: nothing to undo
	}
	e.dirty.plan, e.dirty.view = true, true
	return out, nil
}

// stowOrder puts lines loaded at a place in the plan's stow order (deepest
// first); lines the plan didn't load there keep their order after them.
func (e *Engine) stowOrder(place string, ids []string) []string {
	ps := e.plan
	if ps == nil || ps.out == nil {
		return ids
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var out []string
	used := map[string]bool{}
	for _, st := range ps.out.Stops {
		if ps.places[st.Place] != place {
			continue
		}
		for _, j := range st.Loads {
			id := ps.jobs[j].ID
			if want[id] && !used[id] {
				out = append(out, id)
				used[id] = true
			}
		}
	}
	for _, id := range ids {
		if !used[id] {
			out = append(out, id)
		}
	}
	return out
}
