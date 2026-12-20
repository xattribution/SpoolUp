package cargo

import (
	"errors"
	"sort"
	"strings"
	"testing"

	"spoolup/internal/store"
)

// A hangar read as internal/hangar/read.js returns it: model, maker and the
// player's own name only (made-up hangar).
const rsiRead1 = `{"v":1,"state":"ok","pages":2,"unsure":0,"ships":[
 {"name":"Cutlass Black","maker":"Drake Interplanetary","custom":""},
 {"name":"Aurora MR","maker":"Roberts Space Industries","custom":""},
 {"name":"C2 Hercules Starlifter","maker":"Crusader Industries","custom":"Iron Duck"},
 {"name":"Kestrel Mk IX Courier","maker":"Imaginary Yards","custom":""}]}`

// The next read: the Aurora melted, a Prospector bought, the rest the same.
const rsiRead2 = `{"v":1,"state":"ok","pages":1,"ships":[
 {"name":"Cutlass Black","maker":"Drake Interplanetary","custom":""},
 {"name":"C2 Hercules Starlifter","maker":"Crusader Industries","custom":"Iron Duck"},
 {"name":"Kestrel Mk IX Courier","maker":"Imaginary Yards","custom":""},
 {"name":"Prospector","maker":"MISC","custom":""}]}`

type fleetShip struct {
	id, name, nick, source, capTag string
	cap                            int
}

func fleetOf(st *store.Store) []fleetShip {
	var out []fleetShip
	st.Each(store.KShip, func(en *store.Entity) bool {
		out = append(out, fleetShip{en.ID, en.Str("name"), en.Str("nickname"), en.Str("source"), string(en.TagOf("cap")), int(en.Num("cap"))})
		return true
	})
	sort.Slice(out, func(i, j int) bool { return out[i].name+out[i].nick < out[j].name+out[j].nick })
	return out
}

func names(f []fleetShip) string {
	var s []string
	for _, x := range f {
		n := x.name
		if x.nick != "" {
			n += " \"" + x.nick + "\""
		}
		s = append(s, n)
	}
	return strings.Join(s, ", ")
}

func TestParseRSIRead(t *testing.T) {
	fi, err := ParseFleet("auto", []byte(rsiRead1), testShips(t))
	if err != nil || fi.Format != "rsi" || len(fi.Rows) != 4 {
		t.Fatalf("%v %+v", err, fi)
	}
	c2 := fi.Rows[2]
	if c2.Model == "" || c2.Nickname != "Iron Duck" || c2.Cap <= 0 {
		t.Errorf("named ship: %+v", c2)
	}
	if k := fi.Rows[3]; k.Model != "" || k.Cap != 0 {
		t.Errorf("an unknown model matched: %+v", k)
	}
}

func TestRSIImportRefreshAndUndo(t *testing.T) {
	st, err := store.Open(store.Options{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	r := newRig(t, st)
	// A ship the player pasted earlier: the read doesn't add it again.
	r.do(Command{Op: "fleet", Do: "import", Format: "paste", Text: "Cutlass Black"})

	res := r.do(Command{Op: "fleet", Do: "import", Format: "rsi", Text: rsiRead1}).(*RSIImport)
	if res.Read != 4 || res.Added != 3 || res.Elsewhere != 1 || res.Unmatched != 1 || res.Removed != 0 || !strings.HasPrefix(res.Src, "import:rsi-") {
		t.Fatalf("first read: %+v", res)
	}
	f1 := fleetOf(st)
	if got := names(f1); got != `Aurora MR, C2 Hercules Starlifter "Iron Duck", Cutlass Black, Kestrel Mk IX Courier` {
		t.Fatalf("fleet after the first read: %s", got)
	}
	for _, s := range f1 {
		switch {
		case s.name == "Kestrel Mk IX Courier" && (s.capTag != "unknown" || s.source != "rsi"):
			t.Errorf("unmatched ship: %+v", s)
		case s.name == "Aurora MR" && s.capTag != "est":
			t.Errorf("matched ship: %+v", s)
		}
	}
	idOf := func(f []fleetShip, name string) string {
		for _, s := range f {
			if s.name == name {
				return s.id
			}
		}
		return ""
	}

	// The same read again changes nothing and leaves nothing to undo.
	again := r.do(Command{Op: "fleet", Do: "import", Format: "rsi", Text: rsiRead1}).(*RSIImport)
	if again.Added != 0 || again.Removed != 0 || again.Kept != 3 || again.Src != "" || len(fleetOf(st)) != 4 {
		t.Fatalf("same read twice: %+v, fleet %s", again, names(fleetOf(st)))
	}

	// A refresh replaces the rsi ships: the C2 keeps its id, the Aurora goes.
	res2 := r.do(Command{Op: "fleet", Do: "import", Format: "rsi", Text: rsiRead2}).(*RSIImport)
	if res2.Added != 1 || res2.Removed != 1 || res2.Kept != 2 {
		t.Fatalf("refresh: %+v", res2)
	}
	f2 := fleetOf(st)
	if got := names(f2); got != `C2 Hercules Starlifter "Iron Duck", Cutlass Black, Kestrel Mk IX Courier, Prospector` {
		t.Fatalf("fleet after the refresh: %s", got)
	}
	if idOf(f2, "C2 Hercules Starlifter") != idOf(f1, "C2 Hercules Starlifter") {
		t.Error("a ship listed again got a new id")
	}

	// Undoing the refresh puts the first read's fleet back, ids and all.
	if _, err := st.UndoImport(res2.Src, t0+1000); err != nil {
		t.Fatal(err)
	}
	if got := fleetOf(st); names(got) != names(f1) || idOf(got, "Aurora MR") != idOf(f1, "Aurora MR") {
		t.Fatalf("after undoing the refresh: %s", names(got))
	}
	// Undoing the first read leaves the pasted ship only.
	if _, err := st.UndoImport(res.Src, t0+2000); err != nil {
		t.Fatal(err)
	}
	if got := names(fleetOf(st)); got != "Cutlass Black" {
		t.Fatalf("after undoing the first read: %s", got)
	}

	// A read with no ships changes nothing.
	if _, err := r.e.do(Command{Op: "fleet", Do: "import", Format: "rsi", Text: `{"v":1,"state":"ok","ships":[]}`}); err == nil || !strings.Contains(err.Error(), "NO SHIPS") {
		t.Errorf("empty read: %v", err)
	}
	if _, err := r.e.importRSI([]byte(`{"ships":[]}`), t0); !errors.Is(err, ErrNoShips) {
		t.Errorf("empty read: %v", err)
	}
}
