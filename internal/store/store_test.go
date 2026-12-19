package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func init() {
	// A kind with a tiny cap, so eviction runs in the property tests.
	Register(KindSpec{Name: "tiny", Cap: 5, Lists: map[string]int{"l": 3}, MaxText: 16})
}

func open(t *testing.T, dir string, every int) *Store {
	t.Helper()
	s, err := Open(Options{Dir: dir, SnapshotEvery: every, SyncEvery: time.Millisecond, Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func dumpJSON(t *testing.T, s *Store) string {
	t.Helper()
	b, err := json.Marshal(s.Dump())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var testKinds = []string{KShip, KPlace, KLeg, KContract, KPref, "tiny"}
var testTags = []Tag{Seen, Logged, Told, Est, Unknown, ""}

// randomEvent makes an event of any op on a small set of ids, so ops pile on
// the same entities (sets over sets, deletes then sets, appends past caps).
func randomEvent(r *rand.Rand, at int64) Event {
	k := testKinds[r.Intn(len(testKinds))]
	id := fmt.Sprintf("e%d", r.Intn(9))
	val := func() json.RawMessage {
		switch r.Intn(5) {
		case 0:
			return json.RawMessage(fmt.Sprint(r.Intn(1000)))
		case 1:
			b, _ := json.Marshal(strings.Repeat("x", r.Intn(30)))
			return b
		case 2:
			return json.RawMessage(`{"a":[1,2,{"b":null}]}`)
		case 3:
			return json.RawMessage("true")
		}
		return json.RawMessage("null")
	}
	field := fmt.Sprintf("f%d", r.Intn(4))
	tag := testTags[r.Intn(len(testTags))]
	switch r.Intn(10) {
	case 0:
		return Event{K: k, ID: id, Op: OpDel, At: at}
	case 1:
		return Event{K: k, ID: id, Op: OpUnset, F: field, At: at}
	case 2, 3:
		return Event{K: k, ID: id, Op: OpAppend, F: "l", Val: val(), T: tag, Src: "test", At: at}
	case 4:
		ff := map[string]Field{}
		for i := 0; i < 1+r.Intn(3); i++ {
			ff[fmt.Sprintf("f%d", r.Intn(4))] = Field{V: val(), T: tag, Src: "add", At: at}
		}
		return Event{K: k, ID: id, Op: OpAdd, Fields: ff, At: at}
	case 5:
		ff := map[string]Field{field: {V: val(), T: Told, At: at}}
		return Event{K: k, ID: id, Op: OpMerge, Fields: ff, Src: "import:x", At: at}
	}
	return Event{K: k, ID: id, Op: OpSet, F: field, Val: val(), T: tag, Src: "test", At: at}
}

// The property: whatever events arrive, in whatever batches, with snapshots
// and restarts anywhere between them, a store loaded from disk holds exactly
// what a store that only ever lived in memory holds.
func TestReplayEqualsMemory(t *testing.T) {
	for seed := int64(1); seed <= 25; seed++ {
		r := rand.New(rand.NewSource(seed))
		dir := t.TempDir()
		every := 3 + r.Intn(40)
		disk := open(t, dir, every)
		mem, _ := Open(Options{})
		at := int64(1_700_000_000_000)
		n := 50 + r.Intn(400)
		for i := 0; i < n; {
			batch := make([]Event, 1+r.Intn(4))
			for j := range batch {
				at += int64(r.Intn(5000))
				batch[j] = randomEvent(r, at)
			}
			cp := make([]Event, len(batch))
			for j := range batch {
				cp[j] = batch[j]
				if batch[j].Fields != nil {
					cp[j].Fields = map[string]Field{}
					for k, v := range batch[j].Fields {
						cp[j].Fields[k] = v
					}
				}
			}
			if err := disk.Apply(batch...); err != nil {
				t.Fatal(err)
			}
			if err := mem.Apply(cp...); err != nil {
				t.Fatal(err)
			}
			i += len(batch)
			switch r.Intn(30) {
			case 0: // a clean restart
				if err := disk.Close(); err != nil {
					t.Fatal(err)
				}
				disk = open(t, dir, every)
			case 1: // a crash: the writer's lines are on disk, nothing else ran
				if err := disk.Flush(); err != nil {
					t.Fatal(err)
				}
				disk.crashForTest()
				disk = open(t, dir, every)
			case 2:
				if err := disk.Snapshot(); err != nil {
					t.Fatal(err)
				}
			}
			if a, b := dumpJSON(t, disk), dumpJSON(t, mem); a != b {
				t.Fatalf("seed %d after %d events: memory and the running store differ", seed, i)
			}
		}
		if err := disk.Close(); err != nil {
			t.Fatal(err)
		}
		again := open(t, dir, every)
		if a, b := dumpJSON(t, again), dumpJSON(t, mem); a != b {
			t.Fatalf("seed %d: reloaded store differs from memory\n%s\n%s", seed, a, b)
		}
		if again.Seq() != mem.Seq() {
			t.Fatalf("seed %d: seq %d, want %d", seed, again.Seq(), mem.Seq())
		}
		again.Close()
	}
}

// crashForTest stops the writer without the closing snapshot, as a killed
// process would leave things (minus anything not yet flushed).
func (s *Store) crashForTest() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.wmu.Lock()
	s.pending, s.wantSnap = nil, false
	s.wmu.Unlock()
	close(s.stop)
	<-s.done
	s.f.Close()
}

// A power cut can stop the last line anywhere. For every byte it could stop
// at, the store must load, holding everything before that line.
func TestCrashAtEveryByteOfTheLastLine(t *testing.T) {
	src := t.TempDir()
	s := open(t, src, 1000)
	r := rand.New(rand.NewSource(7))
	at := int64(1_700_000_000_000)
	for i := 0; i < 40; i++ {
		if err := s.Apply(randomEvent(r, at+int64(i))); err != nil {
			t.Fatal(err)
		}
	}
	before := dumpJSON(t, s)
	last := Event{K: KContract, ID: "LAST", Op: OpAdd, At: at + 99, Fields: map[string]Field{
		"title": {V: json.RawMessage(`"A long enough title to cut in many places"`), T: Seen}, "scu": {V: json.RawMessage("64"), T: Logged}}}
	if err := s.Apply(last); err != nil {
		t.Fatal(err)
	}
	after := dumpJSON(t, s)
	s.Flush()
	s.crashForTest()
	full, err := os.ReadFile(filepath.Join(src, EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.LastIndexByte(full[:len(full)-1], '\n') + 1
	for cut := start; cut <= len(full); cut++ {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, EventsFile), full[:cut], 0o600); err != nil {
			t.Fatal(err)
		}
		got := open(t, dir, 1000)
		want := before
		if cut >= len(full)-1 { // the whole JSON is there (with or without its newline)
			want = after
		}
		if d := dumpJSON(t, got); d != want {
			t.Fatalf("cut at %d of %d: wrong state", cut-start, len(full)-start)
		}
		// The store keeps working after the repair, and the next load agrees.
		if err := got.Set(KPlace, "P", "name", "Baijini Point", Seen, "", at+200); err != nil {
			t.Fatal(err)
		}
		state := dumpJSON(t, got)
		got.Close()
		again := open(t, dir, 1000)
		if dumpJSON(t, again) != state {
			t.Fatalf("cut at %d: the repaired log doesn't reload", cut-start)
		}
		again.Close()
	}
}

func TestCorruptLineInTheMiddleIsSkipped(t *testing.T) {
	dir := t.TempDir()
	lines := []string{
		`{"seq":1,"at":1,"v":1,"k":"place","op":"set","id":"A","f":"name","val":"Area18","t":"seen"}`,
		`{"seq":2,"at":2,"v":1,"k":"place","op":"set","id":"B",` + "\x00garbage",
		`{"seq":3,"at":3,"v":1,"k":"place","op":"set","id":"C","f":"name","val":"Lorville","t":"seen"}`,
	}
	os.WriteFile(filepath.Join(dir, EventsFile), []byte(strings.Join(lines, "\n")+"\n"), 0o600)
	s := open(t, dir, 100)
	defer s.Close()
	if s.Count(KPlace) != 2 || s.Stats().Corrupt != 1 || s.Seq() != 3 {
		t.Fatalf("count %d stats %+v", s.Count(KPlace), s.Stats())
	}
}

func TestMigrationFromVersion0(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{EventsFile, "snapshot-00000000000000000004.json"} {
		b, err := os.ReadFile(filepath.Join("testdata", "v0", n))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, n), b, 0o600)
	}
	s := open(t, dir, 100)
	st := s.Stats()
	if !st.Migrated || st.ReadOnly {
		t.Fatalf("stats %+v", st)
	}
	c, ok := s.Get(KContract, "H1")
	if !ok {
		t.Fatal("the v0 haul didn't become a contract")
	}
	if c.Str("title") != "Covalex - Medical Supplies Delivery" || c.TagOf("title") != Logged {
		t.Errorf("title %q %s", c.Str("title"), c.TagOf("title"))
	}
	if c.Num("scu") != 32 || c.TagOf("scu") != Told {
		t.Errorf("scu %v %s (the event after the snapshot sets it)", c.Num("scu"), c.TagOf("scu"))
	}
	if c.TagOf("giver") != Seen {
		t.Errorf("giver tag %s", c.TagOf("giver"))
	}
	if r, ok := s.Get(KRun, "T1"); !ok || r.Str("ship") != "S1" {
		t.Errorf("trip → run: %+v", r)
	}
	if _, ok := s.Get(KPlace, "Stanton3_L1_Station"); !ok {
		t.Error("place from the v0 add")
	}
	if s.Seq() != 6 {
		t.Errorf("seq %d", s.Seq())
	}
	state := dumpJSON(t, s)
	s.Close()
	// Written back at version 1: the next start reads it without migrating.
	again := open(t, dir, 100)
	defer again.Close()
	if again.Stats().Migrated {
		t.Error("migrated twice")
	}
	if dumpJSON(t, again) != state {
		t.Error("the migrated store reloads differently")
	}
}

func TestNewerDataOpensReadOnly(t *testing.T) {
	dir := t.TempDir()
	lines := `{"seq":1,"at":1,"v":1,"k":"place","op":"set","id":"A","f":"name","val":"Area18","t":"seen"}
{"seq":2,"at":2,"v":7,"k":"place","op":"teleport","id":"A"}
`
	os.WriteFile(filepath.Join(dir, EventsFile), []byte(lines), 0o600)
	s := open(t, dir, 100)
	defer s.Close()
	if !s.ReadOnly() || s.Stats().Version != 7 {
		t.Fatalf("stats %+v", s.Stats())
	}
	if err := s.Set(KPlace, "B", "name", "x", Seen, "", 3); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("write to read-only: %v", err)
	}
	if _, ok := s.Get(KPlace, "A"); !ok {
		t.Error("what it understands is still readable")
	}
}

func TestCompactionKeepsWhatSnapshotsNeed(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(1_800_000_000, 0)
	s, err := Open(Options{Dir: dir, SnapshotEvery: 200, SyncEvery: time.Millisecond, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	old := now.Add(-40 * 24 * time.Hour).UnixMilli()
	big := strings.Repeat("y", 900)
	for i := 0; i < 1500; i++ {
		if err := s.Set(KNote, fmt.Sprintf("n%d", i%50), "text", big, Told, "", old+int64(i)); err != nil {
			t.Fatal(err)
		}
		if i%100 == 99 {
			s.Flush() // let the writer keep up, so each 200 events get their snapshot
		}
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(filepath.Join(dir, EventsFile))
	state := dumpJSON(t, s)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if st.Size() > 1400*900 {
		t.Errorf("the log wasn't compacted: %d bytes", st.Size())
	}
	snaps, _ := filepath.Glob(filepath.Join(dir, "snapshot-*.json"))
	if len(snaps) != keepSnapshots {
		t.Errorf("%d snapshots on disk, want %d", len(snaps), keepSnapshots)
	}
	again := open(t, dir, 200)
	defer again.Close()
	if dumpJSON(t, again) != state {
		t.Error("state differs after compaction")
	}
	// The newest snapshot damaged: an older one and the kept events still give everything.
	onDisk := again.listSnapshots()
	again.Close()
	os.WriteFile(again.snapPath(onDisk[len(onDisk)-1]), []byte("{broken"), 0o600)
	third := open(t, dir, 200)
	defer third.Close()
	if dumpJSON(t, third) != state {
		t.Error("falling back to an older snapshot lost data")
	}
}

func TestEvictionAndListCaps(t *testing.T) {
	s, _ := Open(Options{})
	for i := 0; i < 8; i++ {
		s.Set("tiny", fmt.Sprintf("t%d", i), "x", i, Seen, "", int64(i))
	}
	if s.Count("tiny") != 5 {
		t.Fatalf("count %d", s.Count("tiny"))
	}
	if _, ok := s.Get("tiny", "t0"); ok {
		t.Error("the oldest should have gone")
	}
	for i := 0; i < 6; i++ {
		s.Apply(Event{K: "tiny", ID: "t7", Op: OpAppend, F: "l", Val: json.RawMessage(fmt.Sprint(i))})
	}
	e, _ := s.Get("tiny", "t7")
	if string(e.F["l"].V) != "[3,4,5]" {
		t.Errorf("list %s", e.F["l"].V)
	}
	s.Set("tiny", "t7", "long", strings.Repeat("é", 20), Told, "", 9)
	e, _ = s.Get("tiny", "t7")
	if len(e.Str("long")) > 16 {
		t.Errorf("text not cut: %q", e.Str("long"))
	}
	if err := s.Apply(Event{K: "nosuch", ID: "x", Op: OpSet, F: "a"}); err == nil {
		t.Error("unknown kind accepted")
	}
	if err := s.Apply(Event{K: KShip, ID: "x", Op: OpSet, F: "a", T: "rumor"}); err == nil {
		t.Error("unknown tag accepted")
	}
}

func TestTrailKeepsReplacedValues(t *testing.T) {
	s, _ := Open(Options{})
	s.Set(KContract, "C", "scu", 64, Seen, "telemetry", 1)
	s.Set(KContract, "C", "scu", 64, Seen, "telemetry", 2) // same value: no trail
	s.Set(KContract, "C", "scu", 60, Told, "player", 3)
	e, _ := s.Get(KContract, "C")
	if len(e.Trail) != 1 || string(e.Trail[0].V) != "64" || e.TagOf("scu") != Told {
		t.Fatalf("trail %+v", e.Trail)
	}
}

func TestConcurrentWritersAndReaders(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir, 50)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(2)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				s.Set(KLeg, fmt.Sprintf("g%d", g), "n", i, Seen, "", int64(i))
			}
		}(g)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				s.Each(KLeg, func(e *Entity) bool { _ = e.Num("n"); return true })
				_ = s.List(KLeg)
			}
		}()
	}
	wg.Wait()
	if s.Seq() != 1600 {
		t.Fatalf("seq %d", s.Seq())
	}
	state := dumpJSON(t, s)
	s.Close()
	again := open(t, dir, 50)
	defer again.Close()
	if dumpJSON(t, again) != state {
		t.Fatal("concurrent writes reload differently")
	}
}

func TestULIDsSortInOrder(t *testing.T) {
	t0 := time.Unix(1_800_000_000, 0)
	prev := ""
	for i := 0; i < 1000; i++ {
		id := NewID(t0.Add(time.Duration(i/10) * time.Millisecond))
		if len(id) != 26 || id <= prev {
			t.Fatalf("%q after %q", id, prev)
		}
		prev = id
	}
}

func TestBlobs(t *testing.T) {
	for _, dir := range []string{"", t.TempDir()} {
		s, _ := Open(Options{Dir: dir})
		if err := s.PutBlob("uex-vehicles.json", []byte(`[1]`)); err != nil {
			t.Fatal(err)
		}
		if b, _, ok := s.GetBlob("uex-vehicles.json"); !ok || string(b) != "[1]" {
			t.Errorf("dir %q: %s %v", dir, b, ok)
		}
		if err := s.PutBlob("../escape", nil); err == nil {
			t.Error("a path in a blob name")
		}
		s.Close()
	}
}
