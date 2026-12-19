package cargo

import (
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
