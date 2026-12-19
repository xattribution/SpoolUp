package store

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func seedStore(t *testing.T) *Store {
	t.Helper()
	s, _ := Open(Options{})
	at := int64(1_800_000_000_000)
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Add(KShip, "S1", map[string]any{"class": "CRUS_Starlifter_C2", "name": "Crusader C2 Hercules Starlifter", "nickname": "Big Sky", "cap": 696}, Told, "file", at))
	must(s.Add(KPlace, "Stanton3_L1_Station", map[string]any{"name": "Baijini Point", "code": "BJP"}, Seen, "telemetry", at))
	must(s.Add(KLeg, "A|B|CRUS_Starlifter_C2", map[string]any{"from": "A", "to": "B", "samples": []Sample{{At: 1, S: 300}, {At: 2, S: 320}}}, Seen, "telemetry", at))
	must(s.Add(KContract, "C1", map[string]any{"title": "Covalex - Medical Supplies", "pay": 41500, "player": "Mock_Citizen"}, Logged, "gamelog", at))
	must(s.Set(KContract, "C1", "scu", 64, Seen, "telemetry", at+1))
	must(s.Add(KPayout, "P1", map[string]any{"amount": 41500, "contract": "C1"}, Seen, "telemetry", at))
	must(s.Add(KPref, "place|Stanton1_Lorville", map[string]any{"kind": "place", "key": "Stanton1_Lorville", "level": "avoid"}, Told, "tap", at))
	must(s.Add(KNote, "N1", map[string]any{"text": "Elevator at BJP is slow", "author": "player"}, Told, "tap", at))
	must(s.Set(KMeta, "cursor", "at", 12345, Seen, "", at))
	return s
}

func export(t *testing.T, s *Store, o ExportOptions) []byte {
	t.Helper()
	var buf bytes.Buffer
	if _, err := s.Export(&buf, o); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func importInto(t *testing.T, s *Store, b []byte, o ImportOptions) *ImportReport {
	t.Helper()
	rep, err := s.Import(bytes.NewReader(b), int64(len(b)), o)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestExportImportIntoEmptyStoreMinusPrivate(t *testing.T) {
	src := seedStore(t)
	b := export(t, src, ExportOptions{Core: "3.0.0"})
	dst, _ := Open(Options{})
	rep := importInto(t, dst, b, ImportOptions{})
	if !rep.Applied || len(rep.Added) == 0 {
		t.Fatalf("report %+v", rep)
	}
	for _, e := range src.Dump() {
		got, ok := dst.Get(e.Kind, e.ID)
		switch {
		case e.Kind == KNote || e.Kind == KMeta:
			if ok {
				t.Errorf("%s %s exported by default", e.Kind, e.ID)
			}
			continue
		case !ok:
			t.Errorf("%s %s missing", e.Kind, e.ID)
			continue
		}
		spec := Spec(e.Kind)
		for k, f := range e.F {
			g, has := got.F[k]
			if spec.Private[k] != Public {
				if has {
					t.Errorf("private %s.%s came along", e.Kind, k)
				}
				continue
			}
			if !has || !g.Same(f) || g.T != f.T {
				t.Errorf("%s.%s: %v → %v", e.Kind, k, f, g)
			}
		}
	}
	// With the switches on, the private parts come too.
	b = export(t, src, ExportOptions{Private: PrivateSwitches{Player: true, Wallet: true, Notes: true}})
	dst2, _ := Open(Options{})
	importInto(t, dst2, b, ImportOptions{})
	if p, _ := dst2.Get(KPayout, "P1"); p.Num("amount") != 41500 {
		t.Error("wallet switch on: amount missing")
	}
	if _, ok := dst2.Get(KNote, "N1"); !ok {
		t.Error("notes switch on: note missing")
	}
	if c, _ := dst2.Get(KContract, "C1"); c.Str("player") != "Mock_Citizen" {
		t.Error("player switch on: name missing")
	}
	// Importing the same bundle again changes nothing.
	rep = importInto(t, dst2, b, ImportOptions{})
	if rep.Events != 0 || rep.Skipped == 0 {
		t.Errorf("second import %+v", rep)
	}
}

func TestImportResolvesByEvidence(t *testing.T) {
	theirs := seedStore(t)
	at := int64(1_800_000_100_000)
	theirs.Set(KContract, "C1", "title", "Covalex - Medical Supplies (their edit)", Told, "tap", at) // TOLD beats my LOGGED
	theirs.Set(KContract, "C1", "scu", 32, Est, "guess", at)                                         // EST loses to my SEEN
	theirs.Set(KContract, "C1", "giver", "Covalex Shipping", Logged, "gamelog", at)                  // new field
	theirs.Set(KPlace, "Stanton3_L1_Station", "code", "BJ1", Seen, "telemetry", at)                  // tie: SEEN vs SEEN
	theirs.Apply(Event{K: KLeg, ID: "A|B|CRUS_Starlifter_C2", Op: OpSet, F: "samples", T: Seen,
		Val: json.RawMessage(`[{"at":2,"s":320},{"at":3,"s":310}]`)})
	theirs.Set(KPref, "place|Stanton1_Lorville", "level", "never", Told, "tap", at)
	theirs.Add(KShip, "OTHER-ID", map[string]any{"class": "CRUS_Starlifter_C2", "nickname": "Big Sky", "grid": "4 bays"}, Told, "file", at)
	b := export(t, theirs, ExportOptions{})

	mine := seedStore(t)
	dry := importInto(t, mine, b, ImportOptions{DryRun: true})
	if dry.Applied {
		t.Fatal("dry run applied")
	}
	before := dumpJSONBundle(mine)
	if before != dumpJSONBundle(mine) {
		t.Fatal("unstable dump")
	}
	took := map[string]string{}
	for _, c := range dry.Taken {
		took[c.Key+"."+c.Field] = c.Why
	}
	want := map[string]string{"contract|C1.title": "rank", "contract|C1.giver": "new", "leg|A|B|CRUS_Starlifter_C2.samples": "union",
		"ship|S1.grid": "new"}
	for k, w := range want {
		if took[k] != w {
			t.Errorf("%s: %q, want %q (all: %v)", k, took[k], w, took)
		}
	}
	if _, ok := took["contract|C1.scu"]; ok {
		t.Error("EST overwrote SEEN")
	}
	if len(dry.Ties) != 1 || dry.Ties[0].Field != "code" || dry.Ties[0].Why != "tie-mine" {
		t.Errorf("ties %+v", dry.Ties)
	}
	if len(dry.Prefs) != 1 || dry.Prefs[0].Took != "reject" || dry.Prefs[0].Theirs != "never" {
		t.Errorf("prefs %+v", dry.Prefs)
	}
	if len(dry.Matched) != 1 || dry.Matched[0] != "OTHER-ID=S1" {
		t.Errorf("ship match %v", dry.Matched)
	}

	// Now for real, taking their side of the tie and accepting the pref.
	rep := importInto(t, mine, b, ImportOptions{Choices: map[string]string{"place|Stanton3_L1_Station": "theirs", "pref|place|Stanton1_Lorville": "accept"}})
	if !rep.Applied || !strings.HasPrefix(rep.Src, "import:") {
		t.Fatalf("report %+v", rep)
	}
	c, _ := mine.Get(KContract, "C1")
	if c.Str("title") != "Covalex - Medical Supplies (their edit)" || c.Num("scu") != 64 || c.Str("giver") != "Covalex Shipping" {
		t.Errorf("contract %v", c.F)
	}
	if p, _ := mine.Get(KPlace, "Stanton3_L1_Station"); p.Str("code") != "BJ1" {
		t.Error("tie choice ignored")
	}
	if p, _ := mine.Get(KPref, "place|Stanton1_Lorville"); p.Str("level") != "never" {
		t.Error("accepted pref not taken")
	}
	var samples []Sample
	l, _ := mine.Get(KLeg, "A|B|CRUS_Starlifter_C2")
	json.Unmarshal(l.F["samples"].V, &samples)
	if len(samples) != 3 {
		t.Errorf("samples %+v", samples)
	}
	if mine.Count(KShip) != 1 {
		t.Error("matched ship was added twice")
	}
}

func dumpJSONBundle(s *Store) string {
	b, _ := json.Marshal(s.Dump())
	return string(b)
}

func TestUndoImport(t *testing.T) {
	dir := t.TempDir()
	mine := open(t, dir, 100)
	defer mine.Close()
	mine.Add(KPlace, "P", map[string]any{"name": "Area18"}, Logged, "", 1)
	before := dumpJSONBundle(mine)

	theirs := seedStore(t)
	theirs.Add(KPlace, "P", map[string]any{"name": "Area 18", "code": "A18"}, Told, "", 2)
	b := export(t, theirs, ExportOptions{})
	rep := importInto(t, mine, b, ImportOptions{})
	if !rep.Applied {
		t.Fatal("not applied")
	}
	if p, _ := mine.Get(KPlace, "P"); p.Str("name") != "Area 18" {
		t.Fatal("import didn't take the TOLD name")
	}
	if _, err := mine.UndoImport(rep.Src, 3); err != nil {
		t.Fatal(err)
	}
	// Same entities and values as before (the trail remembers the round trip).
	var a, z []Entity
	json.Unmarshal([]byte(before), &a)
	z = mine.Dump()
	if len(a) != len(z) {
		t.Fatalf("%d entities after undo, want %d", len(z), len(a))
	}
	for i := range a {
		if a[i].ID != z[i].ID || len(a[i].F) != len(z[i].F) {
			t.Fatalf("entity %d: %+v vs %+v", i, a[i], z[i])
		}
		for k, f := range a[i].F {
			if !z[i].F[k].Same(f) || z[i].F[k].T != f.T {
				t.Errorf("%s.%s: %v vs %v", a[i].ID, k, f, z[i].F[k])
			}
		}
	}
}

func TestBundleRefusals(t *testing.T) {
	s := seedStore(t)
	b := export(t, s, ExportOptions{})
	// A newer format is refused with its version.
	newer := rezip(t, b, func(name string, data []byte) []byte {
		if name == "manifest.json" {
			return bytes.Replace(data, []byte(`"v": 1`), []byte(`"v": 9`), 1)
		}
		return data
	}, false)
	dst, _ := Open(Options{})
	rep, err := dst.Import(bytes.NewReader(newer), int64(len(newer)), ImportOptions{})
	if !errors.Is(err, ErrNewerBundle) || rep.Refused == "" {
		t.Errorf("newer bundle: %v %+v", err, rep)
	}
	// A damaged file fails its checksum.
	bad := rezip(t, b, func(name string, data []byte) []byte {
		if name == "entities.jsonl" {
			return bytes.Replace(data, []byte("Baijini"), []byte("Baijinx"), 1)
		}
		return data
	}, false)
	if _, err := dst.Import(bytes.NewReader(bad), int64(len(bad)), ImportOptions{}); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("damaged bundle: %v", err)
	}
	if _, err := dst.Import(bytes.NewReader([]byte("not a zip")), 9, ImportOptions{}); err == nil {
		t.Error("garbage accepted")
	}
}

// A bundle of version 0 (bundle entities in the old shape) migrates on read.
func TestImportVersion0Bundle(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("manifest.json")
	w.Write([]byte(`{"format":"spoolup-bundle","v":0,"scope":"all"}`))
	w, _ = zw.Create("entities.jsonl")
	w.Write([]byte(`{"kind":"haul","id":"H9","values":{"title":{"value":"Old haul","tag":"log"}}}` + "\n"))
	zw.Close()
	s, _ := Open(Options{})
	rep, err := s.Import(bytes.NewReader(buf.Bytes()), int64(buf.Len()), ImportOptions{})
	if err != nil || !rep.Applied {
		t.Fatalf("%v %+v", err, rep)
	}
	c, ok := s.Get(KContract, "H9")
	if !ok || c.Str("title") != "Old haul" || c.TagOf("title") != Logged {
		t.Errorf("migrated entity %+v", c)
	}
}

// rezip rewrites a bundle's files through fn (and drops checksums.txt when asked).
func rezip(t *testing.T, b []byte, fn func(string, []byte) []byte, dropSums bool) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		if dropSums && f.Name == "checksums.txt" {
			continue
		}
		rc, _ := f.Open()
		var data bytes.Buffer
		data.ReadFrom(rc)
		rc.Close()
		w, _ := zw.Create(f.Name)
		w.Write(fn(f.Name, data.Bytes()))
	}
	zw.Close()
	return out.Bytes()
}
