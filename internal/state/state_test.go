package state

import (
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"spoolup/internal/mockgame"
	"spoolup/internal/rules"
	"spoolup/internal/telemetry"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newClock() *clock { return &clock{t: time.Unix(1_766_000_000, 0)} }

// frames runs a mock scenario and returns copies of its frames, one per 50 ms.
func frames(t testing.TB, scenario string, n int) []*telemetry.Frame {
	t.Helper()
	sim, err := mockgame.NewSim(scenario)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]*telemetry.Frame, 0, n)
	for i := 0; i < n; i++ {
		sim.Step(50 * time.Millisecond)
		// round-trip through the wire format, as the client sees frames
		var f telemetry.Frame
		if err := f.Unmarshal(sim.Frame(i%40 == 0).Marshal()); err != nil {
			t.Fatal(err)
		}
		out = append(out, &f)
	}
	return out
}

func decode(t testing.TB, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("bad JSON %q: %v", b, err)
	}
	return m
}

func get(m map[string]any, path string) any {
	var v any = m
	for _, k := range strings.Split(path, ".") {
		switch x := v.(type) {
		case map[string]any:
			v = x[k]
		case []any:
			i, err := strconv.Atoi(k)
			if err != nil || i >= len(x) {
				return nil
			}
			v = x[i]
		default:
			return nil
		}
	}
	return v
}

func TestSchemaContiguous(t *testing.T) {
	// init panics otherwise; also check the roots and a few node ranges
	if len(roots) != 6 { // link, game, me, ship, weapons, cargo
		t.Fatalf("roots: %d", len(roots))
	}
	n := nodes[byPath["ship.power"]]
	if n.lo != ShipPowerPlants || n.hi != ShipPowerShEmit+1 {
		t.Fatalf("ship.power covers %d..%d", n.lo, n.hi)
	}
	if nodes[byPath["ship"]].hi != ShipIfcsLamp+1 {
		t.Fatal("ship range")
	}
}

func TestNormalizeFlight(t *testing.T) {
	fs := frames(t, "flight", 20)
	tb := NewTable()
	var n Normalizer
	for _, f := range fs {
		n.FromFrame(f, tb)
	}
	m := decode(t, tb.AppendJSON(nil, AllRoots))
	want := map[string]any{
		"ship.gear": "down", "ship.landed": true, "ship.type": "ship", "me.loco": "seat", "me.role": "pilot",
		"ship.mm": "nav", "ship.q.state": "idle", "me.loc.armistice": true, "ship.ifcs.coupled": 1.0,
		"me.op": "flight", "ship.ann.pwr": 0.0, "me.dead": false, "game.menu": false,
	}
	for p, w := range want {
		if got := get(m, p); !reflect.DeepEqual(got, w) {
			t.Errorf("%s = %#v, want %#v", p, got, w)
		}
	}
	for _, p := range []string{"ship.speed", "ship.h2", "me.hp", "game.fps", "ship.hdg", "ship.hull", "me.contract.title", "me.contract.ends"} {
		if get(m, p) == nil {
			t.Errorf("%s missing", p)
		}
	}
	if path, ok := get(m, "me.loc.path").([]any); !ok || len(path) < 2 {
		t.Errorf("me.loc.path = %#v", get(m, "me.loc.path"))
	}
	for _, p := range []string{"me.hp", "me.o2", "ship.h2", "ship.hull", "ship.shields.level"} {
		if v, ok := get(m, p).(float64); !ok || v < 0 || v > 1 {
			t.Errorf("%s = %v, want a ratio", p, get(m, p))
		}
	}
	if m["link"] != nil {
		t.Errorf("link should be unknown until set: %v", m["link"])
	}
	if _, ok := m["assumed"].(map[string]any); !ok {
		t.Error("assumed should be an object")
	}
}

func TestNormalizeEnumsAndAbsence(t *testing.T) {
	tb := NewTable()
	var n Normalizer
	q := telemetry.QuantumAligning
	_ = q
	gear := telemetry.Retracting
	f := &telemetry.Frame{
		Game: &telemetry.GameFrame{State: telemetry.InGame},
		Vehicle: &telemetry.VehicleFrame{State: &telemetry.VehicleState{
			Name: "X", Type: telemetry.Gravlev,
			Annunciators: &telemetry.VehicleAnnunciator{Pwr: telemetry.AnnNominal, Wpn: telemetry.AnnOff, Thr: telemetry.AnnMinorFlashing,
				Shld: telemetry.AnnMinorOn, Cool: telemetry.AnnMajorFlashing, Qdrv: telemetry.AnnMajorOn},
			Flight: &telemetry.VehicleFlight{
				State:    &telemetry.VehicleFlightState{Gear: &gear},
				Settings: &telemetry.VehicleFlightSettings{Coupled: &telemetry.Availability{Enabled: true, Active: true}, ESP: &telemetry.Availability{}},
			},
			QuantumTravel: &telemetry.VehicleQuantumTravel{State: telemetry.QuantumAligning, SpoolRatio: 0.5},
		}},
	}
	n.FromFrame(f, tb)
	m := decode(t, tb.AppendJSON(nil, AllRoots))
	checks := map[string]any{
		"ship.type": "gravlev", "ship.gear": "raising", "ship.ann.pwr": 0.0, "ship.ann.wpn": 1.0, "ship.ann.thr": 2.0,
		"ship.ann.shld": 3.0, "ship.ann.cool": 4.0, "ship.ann.qdrv": 5.0, "ship.ann.radr": nil, "ship.ifcs.coupled": 1.0,
		"ship.ifcs.esp": 0.0, "ship.ifcs.wind": -1.0, "ship.q.state": "align", "ship.q.spool": 0.5, "ship.q.dest": nil,
		"ship.vtol": nil, "ship.alt": nil, "ship.shields": nil, "ship.doors": nil, "me": nil, "weapons": nil,
	}
	for p, w := range checks {
		if got := get(m, p); !reflect.DeepEqual(got, w) {
			t.Errorf("%s = %#v, want %#v", p, got, w)
		}
	}
	if _, ok := m["me"]; !ok || m["me"] != nil {
		t.Errorf("me must be null, not left out: %v", m)
	}
}

func TestContractDetailsKept(t *testing.T) {
	tb := NewTable()
	var n Normalizer
	ends := int64(1_766_000_123_000)
	actor := func(c *telemetry.ActorContract) *telemetry.Frame {
		return &telemetry.Frame{Actor: &telemetry.ActorFrame{State: &telemetry.ActorState{TrackedContract: c}}}
	}
	n.FromFrame(actor(&telemetry.ActorContract{Revision: 1, Details: &telemetry.ContractDetails{Title: "A", GiverName: "G",
		CurrentObjective: &telemetry.ContractObjective{Text: "Go"}, ObjectivesTotal: 3, EndsAtUnixMs: &ends}}), tb)
	n.FromFrame(actor(&telemetry.ActorContract{Revision: 1}), tb)
	if v, _ := tb.Get(MeContractTitle).Str(); v != "A" {
		t.Fatalf("details dropped after the first frame: %q", v)
	}
	if v, _ := tb.Get(MeContractEnds).Num(); v != float64(ends) {
		t.Fatalf("ends %v", v)
	}
	// a new revision without details keeps the last details
	n.FromFrame(actor(&telemetry.ActorContract{Revision: 2}), tb)
	if v, _ := tb.Get(MeContractObj).Str(); v != "Go" {
		t.Fatalf("obj %q", v)
	}
	n.FromFrame(actor(&telemetry.ActorContract{Revision: 3, Details: &telemetry.ContractDetails{Title: "B"}}), tb)
	if v, _ := tb.Get(MeContractTitle).Str(); v != "B" {
		t.Fatalf("title %q", v)
	}
	if tb.Get(MeContractObj).Present() || tb.Get(MeContractEnds).Present() {
		t.Fatal("old objective kept across a new contract")
	}
	n.FromFrame(actor(nil), tb)
	if tb.Get(MeContractTitle).Present() {
		t.Fatal("contract kept after it ended")
	}
}

func TestDeathLatched(t *testing.T) {
	tb := NewTable()
	var n Normalizer
	ev := func(e ...telemetry.GameEventType) *telemetry.Frame {
		f := &telemetry.Frame{Actor: &telemetry.ActorFrame{State: &telemetry.ActorState{}}}
		if len(e) > 0 {
			f.Events = &telemetry.EventsFrame{}
			for _, x := range e {
				f.Events.Events = append(f.Events.Events, telemetry.GameEvent{Type: x})
			}
		}
		return f
	}
	step := func(f *telemetry.Frame, dead, downed bool) {
		t.Helper()
		n.FromFrame(f, tb)
		d, _ := tb.Get(MeDead).Bool()
		w, _ := tb.Get(MeDowned).Bool()
		if d != dead || w != downed {
			t.Fatalf("dead %v downed %v, want %v %v", d, w, dead, downed)
		}
	}
	step(ev(), false, false)
	step(ev(telemetry.EventDowned), false, true)
	step(ev(), false, true)
	step(ev(telemetry.EventDead), true, false)
	step(ev(), true, false)
	step(ev(telemetry.EventRespawn), false, false)
}

// deck applies patches the way deck/js/core/store.js does.
func deckApply(state map[string]any, patch map[string]any) {
	for path, v := range patch {
		keys := strings.Split(path, ".")
		var o any = state
		ok := true
		for i := 0; i < len(keys)-1 && ok; i++ {
			m := o.(map[string]any)
			next, exists := m[keys[i]]
			if !exists || next == nil {
				if v == nil {
					ok = false
					break
				}
				next = map[string]any{}
				m[keys[i]] = next
			}
			o = next
		}
		if !ok {
			continue
		}
		m := o.(map[string]any)
		if v == nil {
			delete(m, keys[len(keys)-1])
		} else {
			m[keys[len(keys)-1]] = v
		}
	}
}

// normalizeNulls drops null members so "absent" and "null" compare equal, as
// they mean the same (PROTOCOL Â§4).
func normalizeNulls(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			if e == nil {
				continue
			}
			if n := normalizeNulls(e); n != nil {
				out[k] = n
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	}
	return v
}

func TestPatchesRebuildTheTree(t *testing.T) {
	clk := newClock()
	s := NewStore(clk.now)
	var mu sync.Mutex
	var patches [][]byte
	var snap []byte
	cancel := s.Subscribe(AllRoots, func(b []byte) { snap = b }, func(p []byte) { mu.Lock(); patches = append(patches, p); mu.Unlock() })
	defer cancel()
	deck := decode(t, snap)
	s.SetLink(Link{Game: "ingame", Telemetry: "live", Actions: true, Channel: "LIVE"})
	fs := frames(t, "tour", 3000) // 150 s: idle, flight, combat, on foot
	for i, f := range fs {
		clk.add(50 * time.Millisecond)
		s.ApplyFrame(f)
		if i == 500 {
			s.FlipAssumed("port-locks")
		}
		if i == 2000 {
			s.ClearGame()
		}
	}
	// let every analog leaf settle
	clk.add(time.Second)
	s.onTimer()
	mu.Lock()
	for _, p := range patches {
		m := decode(t, p)
		if m["t"] != "p" {
			t.Fatalf("patch type %v", m["t"])
		}
		deckApply(deck, m["d"].(map[string]any))
	}
	n := len(patches)
	mu.Unlock()
	want := decode(t, s.Snapshot())
	// ratios travel within a hundredth of the store (their band)
	if !approxEqual(normalizeNulls(deck), normalizeNulls(want)) {
		a, _ := json.Marshal(normalizeNulls(deck))
		b, _ := json.Marshal(normalizeNulls(want))
		t.Fatalf("patched deck tree differs from the store:\n deck %s\n want %s", a, b)
	}
	if n < 100 || n > 3000 {
		t.Fatalf("%d patches for 3000 frames", n)
	}
}

func TestAnalogRateAndDiscreteAtOnce(t *testing.T) {
	clk := newClock()
	s := NewStore(clk.now)
	var got []map[string]any
	cancel := s.Subscribe(AllRoots, func([]byte) {}, func(p []byte) { got = append(got, decode(t, p)["d"].(map[string]any)) })
	defer cancel()
	speed := float32(10)
	gear := telemetry.Deployed
	frame := func() *telemetry.Frame {
		return &telemetry.Frame{Vehicle: &telemetry.VehicleFrame{State: &telemetry.VehicleState{Name: "S",
			Flight: &telemetry.VehicleFlight{State: &telemetry.VehicleFlightState{Gear: &gear},
				Instruments: &telemetry.VehicleFlightInstruments{Speed: speed}}}}}
	}
	s.ApplyFrame(frame())
	if len(got) != 1 || got[0]["ship.speed"] != 10.0 || got[0]["ship.gear"] != "down" {
		t.Fatalf("first: %v", got)
	}
	// 20 ms later: speed changed (held back), gear changed (settling: the
	// third frame in a row that says so sends it)
	clk.add(20 * time.Millisecond)
	speed, gear = 11, telemetry.Retracting
	s.ApplyFrame(frame())
	clk.add(20 * time.Millisecond)
	s.ApplyFrame(frame())
	if len(got) != 1 {
		t.Fatalf("an unsettled gear was sent: %v", got[1:])
	}
	clk.add(20 * time.Millisecond)
	s.ApplyFrame(frame())
	if len(got) != 2 || got[1]["ship.gear"] != "raising" || got[1]["ship.speed"] != nil {
		t.Fatalf("second: %v", got)
	}
	// a change below the sent precision is not a change
	clk.add(200 * time.Millisecond)
	speed = 11.01
	s.ApplyFrame(frame())
	if len(got) != 3 || got[2]["ship.speed"] != 11.0 {
		t.Fatalf("third: %v", got)
	}
	clk.add(200 * time.Millisecond)
	speed = 11.04
	s.ApplyFrame(frame())
	if len(got) != 3 {
		t.Fatalf("a change under 0.05 sent: %v", got[3:])
	}
	// the held-back value goes out on the timer even with no new frame
	clk.add(10 * time.Millisecond)
	speed = 12
	s.ApplyFrame(frame())
	clk.add(100 * time.Millisecond)
	s.onTimer()
	if len(got) != 4 || got[3]["ship.speed"] != 12.0 {
		t.Fatalf("timer: %v", got)
	}
	// the ship goes away: kept through the grace, then one null for the
	// whole subtree
	clk.add(time.Second)
	s.ApplyFrame(&telemetry.Frame{})
	if len(got) != 4 {
		t.Fatalf("the ship went away within its grace: %v", got[4:])
	}
	clk.add(SubFrameGrace)
	s.ApplyFrame(&telemetry.Frame{})
	if len(got) != 5 || len(got[4]) != 1 || got[4]["ship"] != nil {
		t.Fatalf("removal: %v", got[4:])
	}
	if _, ok := got[4]["ship"]; !ok {
		t.Fatal("removal is not ship: null")
	}
}

func TestWantMask(t *testing.T) {
	clk := newClock()
	s := NewStore(clk.now)
	var link, ship int
	var snap []byte
	s.Subscribe(RootMask([]string{"link"}), func(b []byte) { snap = b }, func(p []byte) { link++ })
	if m := decode(t, snap); len(m) != 1 {
		t.Fatalf("link-only snap has %v", m)
	}
	s.Subscribe(RootMask([]string{"ship", "bogus"}), func([]byte) {}, func(p []byte) { ship++ })
	s.SetLink(Link{Game: "ingame"})
	if link != 1 || ship != 0 {
		t.Fatalf("link %d ship %d", link, ship)
	}
	if RootMask(nil) != AllRoots || RootMask([]string{"nope"}) != AllRoots {
		t.Fatal("empty or unknown want should be all")
	}
}

func TestAssumed(t *testing.T) {
	s := NewStore(newClock().now)
	var got []string
	var snap []byte
	s.Subscribe(AllRoots, func(b []byte) { snap = b }, func(p []byte) { got = append(got, string(p)) })
	if !strings.Contains(string(snap), `"assumed":{}`) {
		t.Fatalf("snap %s", snap)
	}
	s.FlipAssumed("flashlight")
	s.SetAssumed("pip-fade", false)
	s.FlipAssumed("flashlight")
	want := []string{`{"t":"p","d":{"assumed.flashlight":true}}`, `{"t":"p","d":{"assumed.pip-fade":false}}`, `{"t":"p","d":{"assumed.flashlight":false}}`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	// dying forgets body toggles
	s.FlipAssumed("flashlight")
	s.ApplyFrame(&telemetry.Frame{Actor: &telemetry.ActorFrame{State: &telemetry.ActorState{}}, Events: &telemetry.EventsFrame{Events: []telemetry.GameEvent{{Type: telemetry.EventDead}}}})
	var src rules.Value
	s.Read(func(t *Table) { src = t.Lookup("assumed.flashlight") })
	if src.Kind != rules.Undefined {
		t.Fatalf("flashlight survived death: %v", src)
	}
	s.ResetAssumed()
	s.Read(func(t *Table) { src = t.Lookup("assumed.pip-fade") })
	if src.Kind != rules.Undefined {
		t.Fatal("reset kept pip-fade")
	}
}

func TestLookup(t *testing.T) {
	tb := NewTable()
	var n Normalizer
	for _, f := range frames(t, "flight", 5) {
		n.FromFrame(f, tb)
	}
	cases := map[string]rules.Kind{
		"ship.gear": rules.String, "ship.landed": rules.Bool, "ship.speed": rules.Number, "ship": rules.Object,
		"ship.shields": rules.Object, "ship.shields.faces": rules.Object, "ship.shields.faces.0": rules.Number,
		"me.loc.path.1": rules.String, "me.loc.path.9": rules.Undefined, "me.loc.path.01": rules.Undefined,
		"weapons": rules.Object, "nope": rules.Undefined, "ship.nope": rules.Undefined, "link": rules.Undefined,
		"assumed.x": rules.Undefined,
	}
	for p, k := range cases {
		if got := tb.Lookup(p).Kind; got != k {
			t.Errorf("Lookup(%q) kind %v, want %v", p, got, k)
		}
	}
	if s, _ := tb.Raw("me.loc.path.1").(string); s == "" {
		t.Error("Raw of a list element")
	}
	if m, ok := tb.Raw("ship.power").(map[string]any); !ok || len(m) != 9 {
		t.Errorf("Raw(ship.power) = %v", tb.Raw("ship.power"))
	}
	if allocs := testing.AllocsPerRun(100, func() {
		tb.Lookup("ship.gear")
		tb.Lookup("me.loc.path.2")
		tb.Lookup("ship.shields")
		tb.Lookup("assumed.flashlight")
	}); allocs != 0 {
		t.Errorf("Lookup allocates %v", allocs)
	}
}

func TestRulesOverTheTree(t *testing.T) {
	data := []byte(`{"version":1,"rules":[{"key":"hit","sev":"warning","text":"HIT","when":{"path":"ship.ann.hit","op":"ge","value":2}}]}`)
	rs, err := rules.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	e := rules.New(rs)
	s := NewStore(newClock().now)
	frame := func(hit telemetry.AnnunciatorState) *telemetry.Frame {
		return &telemetry.Frame{Vehicle: &telemetry.VehicleFrame{State: &telemetry.VehicleState{Annunciators: &telemetry.VehicleAnnunciator{Hit: hit}}}}
	}
	var out []rules.Alert
	s.ApplyFrame(frame(telemetry.AnnNominal))
	s.Read(func(t *Table) { out = e.Step(t, 1000) })
	if len(out) != 0 {
		t.Fatal(out)
	}
	for i := 0; i < SettleFrames; i++ {
		s.ApplyFrame(frame(telemetry.AnnMajorFlashing))
	}
	s.Read(func(t *Table) { out = e.Step(t, 2000) })
	if len(out) != 1 || !out[0].On {
		t.Fatal(out)
	}
}

func TestEncodeNumbersAndStrings(t *testing.T) {
	cases := []struct {
		n   float64
		dec int
		out string
	}{{0.5, 3, "0.5"}, {12, 1, "12"}, {-0.0001, 2, "0"}, {1284550, -1, "1284550"}, {0.30000000000000004, 3, "0.3"}, {1.8e10, 0, "18000000000"}}
	for _, c := range cases {
		if got := string(appendNum(nil, c.n, c.dec)); got != c.out {
			t.Errorf("appendNum(%v, %d) = %s, want %s", c.n, c.dec, got, c.out)
		}
	}
	for _, s := range []string{"plain", `q"uote\back`, "tab\tnl\n", "ctl\x01", "Ã© Ã¼ æ˜Ÿ", "bad\xffbyte", "\u2028"} {
		b := appendString(nil, s)
		var back string
		if err := json.Unmarshal(b, &back); err != nil {
			t.Fatalf("%q -> %s: %v", s, b, err)
		}
		if strings.ToValidUTF8(s, "\ufffd") != back {
			t.Errorf("%q round-trips as %q", s, back)
		}
	}
}

// BenchmarkFrame is the per-frame cost of the core's state path at steady
// state: normalize a frame into the tree and diff it against what was sent.
func BenchmarkFrame(b *testing.B) {
	fs := frames(b, "flight", 400)
	clk := newClock()
	s := NewStore(clk.now)
	s.SetLink(Link{Game: "ingame", Telemetry: "live"})
	for _, f := range fs {
		clk.add(50 * time.Millisecond)
		s.ApplyFrame(f)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		clk.add(50 * time.Millisecond)
		s.ApplyFrame(fs[i%len(fs)])
	}
}

// BenchmarkFrameSubscribed adds one subscribed deck, so patches are encoded.
func BenchmarkFrameSubscribed(b *testing.B) {
	fs := frames(b, "combat", 400)
	clk := newClock()
	s := NewStore(clk.now)
	s.Subscribe(AllRoots, func([]byte) {}, func([]byte) {})
	for _, f := range fs {
		clk.add(50 * time.Millisecond)
		s.ApplyFrame(f)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		clk.add(50 * time.Millisecond)
		s.ApplyFrame(fs[i%len(fs)])
	}
}

func gearFrame(g telemetry.DeploymentState, events ...telemetry.GameEventType) *telemetry.Frame {
	f := &telemetry.Frame{
		Actor: &telemetry.ActorFrame{State: &telemetry.ActorState{Locomotion: telemetry.Seated}},
		Vehicle: &telemetry.VehicleFrame{State: &telemetry.VehicleState{Name: "S",
			Flight: &telemetry.VehicleFlight{State: &telemetry.VehicleFlightState{Gear: &g}}}},
		Weapons: &telemetry.WeaponsFrame{PresetName: "All"},
	}
	if len(events) > 0 {
		f.Events = &telemetry.EventsFrame{}
		for _, e := range events {
			f.Events.Events = append(f.Events.Events, telemetry.GameEvent{Type: e})
		}
	}
	return f
}

func gearOf(s *Store) any {
	var v rules.Value
	s.Read(func(t *Table) { v = t.Lookup("ship.gear") })
	if v.Kind != rules.String {
		return nil
	}
	return v.S
}

func TestSettling(t *testing.T) {
	clk := newClock()
	s := NewStore(clk.now)
	step := func(g telemetry.DeploymentState, want any) {
		t.Helper()
		clk.add(50 * time.Millisecond)
		s.ApplyFrame(gearFrame(g))
		if got := gearOf(s); got != want {
			t.Fatalf("gear %v, want %v", got, want)
		}
	}
	step(telemetry.Deployed, "down") // first sight: at once
	// one odd frame never shows
	step(telemetry.Retracted, "down")
	step(telemetry.Deployed, "down")
	step(telemetry.Deployed, "down")
	// three frames in a row do (50 ms apart: the third, not the time, decides)
	step(telemetry.Retracted, "down")
	step(telemetry.Retracted, "down")
	step(telemetry.Retracted, "up")
	// slow frames: the second agreeing frame 150 ms on is enough
	clk.add(200 * time.Millisecond)
	step(telemetry.Deployed, "up")
	clk.add(100 * time.Millisecond)
	step(telemetry.Deployed, "down")
	// after SpoolUp's own press of the gear, the first frame shows it
	s.Expect("ship.gear")
	step(telemetry.Retracting, "raising")
	clk.add(ExpectFor)
	step(telemetry.Retracted, "raising")
	step(telemetry.Retracted, "raising")
	step(telemetry.Retracted, "up")
	// death is an event: at once
	clk.add(50 * time.Millisecond)
	s.ApplyFrame(gearFrame(telemetry.Retracted, telemetry.EventDead))
	var dead rules.Value
	s.Read(func(t *Table) { dead = t.Lookup("me.dead") })
	if !dead.B {
		t.Fatal("death waited to settle")
	}
}

func TestSubFrameGrace(t *testing.T) {
	clk := newClock()
	s := NewStore(clk.now)
	s.ApplyFrame(gearFrame(telemetry.Deployed))
	onFoot := &telemetry.Frame{Actor: &telemetry.ActorFrame{State: &telemetry.ActorState{Locomotion: telemetry.OnFoot}}}
	has := func(root string) bool {
		var v rules.Value
		s.Read(func(t *Table) { v = t.Lookup(root) })
		return v.Kind == rules.Object
	}
	// a frame without the ship or the guns keeps both for SubFrameGrace
	for i := 0; i < 50; i++ {
		clk.add(50 * time.Millisecond)
		s.ApplyFrame(onFoot)
	}
	if !has("ship") || !has("weapons") || gearOf(s) != "down" {
		t.Fatal("the ship went away within its grace")
	}
	clk.add(SubFrameGrace)
	s.ApplyFrame(onFoot)
	if has("ship") || has("weapons") {
		t.Fatal("the ship outlived its grace")
	}
	// the ship comes back, then the player leaves the seat: gone at once
	s.ApplyFrame(gearFrame(telemetry.Deployed))
	clk.add(50 * time.Millisecond)
	leave := &telemetry.Frame{Actor: onFoot.Actor, Events: &telemetry.EventsFrame{Events: []telemetry.GameEvent{{Type: telemetry.EventLeaveSeat}}}}
	s.ApplyFrame(leave)
	if has("ship") || has("weapons") {
		t.Fatal("leaving the seat kept the ship")
	}
	// dying does the same
	s.ApplyFrame(gearFrame(telemetry.Deployed))
	clk.add(50 * time.Millisecond)
	s.ApplyFrame(&telemetry.Frame{Actor: onFoot.Actor, Events: &telemetry.EventsFrame{Events: []telemetry.GameEvent{{Type: telemetry.EventDead}}}})
	if has("ship") {
		t.Fatal("death kept the ship")
	}
	// the actor part has its grace too, and a late one keeps the name
	s.ApplyFrame(&telemetry.Frame{Actor: &telemetry.ActorFrame{State: &telemetry.ActorState{PlayerName: "P"}}})
	clk.add(time.Second)
	s.ApplyFrame(&telemetry.Frame{})
	if !has("me") {
		t.Fatal("me went away within its grace")
	}
}

func TestReadingsThatArentReadings(t *testing.T) {
	tb := NewTable()
	var n Normalizer
	nan := float32(math.NaN())
	hull, qt := float32(1.7), nan
	f := &telemetry.Frame{
		Actor: &telemetry.ActorFrame{State: &telemetry.ActorState{}, Vitals: &telemetry.ActorVitals{
			Health:          &telemetry.Gauge{Current: 80},          // no max: percent
			Oxygen:          &telemetry.Gauge{Current: 0.6},         // no max: a fraction
			Hunger:          &telemetry.Gauge{Current: 40},          // no max: unknown
			Thirst:          &telemetry.Gauge{Current: -5, Max: 50}, // clamped
			BodyTemperature: &telemetry.Gauge{Current: nan},
			HeartRate:       3.4028235e38,
		}},
		Vehicle: &telemetry.VehicleFrame{State: &telemetry.VehicleState{Name: "S", Health: &hull,
			Shields: &telemetry.VehicleShields{Level: -0.25, Faces: []float32{0.5, 2}},
			Flight: &telemetry.VehicleFlight{
				Settings:    &telemetry.VehicleFlightSettings{LightAmplification: false},
				Instruments: &telemetry.VehicleFlightInstruments{Speed: 120, RadarAltitude: 3.4028235e38, QuantumFuel: &qt, HydrogenFuel: 0.5},
			}}},
		Turret: &telemetry.TurretFrame{LightAmplification: true},
	}
	n.FromFrame(f, tb)
	m := decode(t, tb.AppendJSON(nil, AllRoots))
	want := map[string]any{
		"me.hp": 0.8, "me.o2": 0.6, "me.food": nil, "me.water": 0.0, "me.temp": nil, "me.bpm": nil,
		"ship.ralt": nil, "ship.qt": nil, "ship.h2": 0.5, "ship.hull": 1.0, "ship.shields.level": 0.0,
		"ship.shields.faces": []any{0.5, 1.0}, "ship.speed": 120.0, "ship.ifcs.lamp": true,
	}
	for p, w := range want {
		if got := get(m, p); !reflect.DeepEqual(got, w) {
			t.Errorf("%s = %#v, want %#v", p, got, w)
		}
	}
}

func TestSteadyStateAllocs(t *testing.T) {
	fs := frames(t, "idle", 40)
	clk := newClock()
	s := NewStore(clk.now)
	for _, f := range fs {
		clk.add(50 * time.Millisecond)
		s.ApplyFrame(f)
	}
	i := 0
	allocs := testing.AllocsPerRun(200, func() {
		clk.add(50 * time.Millisecond)
		s.ApplyFrame(fs[20+i%20])
		i++
	})
	if allocs > 0 {
		t.Errorf("a steady frame allocates %v times", allocs)
	}
}

// approxEqual is reflect.DeepEqual with numbers equal within a ratio's band.
func approxEqual(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k := range x {
			if !approxEqual(x[k], y[k]) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !approxEqual(x[i], y[i]) {
				return false
			}
		}
		return true
	case float64:
		y, ok := b.(float64)
		return ok && math.Abs(x-y) < 0.0101
	}
	return reflect.DeepEqual(a, b)
}

// A shield charging reports 0.003 steps many times a second: a ratio goes out once it has
// moved a hundredth, and always when it reaches full or empty.
func TestRatioDeadband(t *testing.T) {
	clk := newClock()
	s := NewStore(clk.now)
	var mu sync.Mutex
	var sent []float64
	cancel := s.Subscribe(RootShip, func([]byte) {}, func(p []byte) {
		m := decode(t, p)
		if v, ok := m["d"].(map[string]any)["ship.shields.level"].(float64); ok {
			mu.Lock()
			sent = append(sent, v)
			mu.Unlock()
		}
	})
	defer cancel()
	tab := s.cur
	set := func(v float64) {
		s.mu.Lock()
		tab.setStr(ShipName, "Test")
		tab.setNum(ShipShieldsLevel, v)
		s.flushLocked()
		s.mu.Unlock()
		clk.add(150 * time.Millisecond)
		s.onTimer()
	}
	set(0.5)
	for v := 0.503; v < 0.52; v += 0.003 {
		set(v)
	}
	set(0.995)
	set(1)
	mu.Lock()
	defer mu.Unlock()
	if len(sent) < 3 || sent[0] != 0.5 || sent[len(sent)-1] != 1 {
		t.Fatalf("sent %v", sent)
	}
	for i := 1; i < len(sent); i++ {
		if d := math.Abs(sent[i] - sent[i-1]); d < 0.0099 && sent[i] != 1 {
			t.Fatalf("a step under the band went out: %v", sent)
		}
	}
}

func TestWeaponName(t *testing.T) {
	cases := map[string]string{
		"KLWE_LaserRepeater_S1_1002346345188": "KLWE Laser Repeater S1",
		"BEHR_LaserCannon_S3":                 "BEHR Laser Cannon S3",
		"AMRS_LaserCannon_S2_99999999":        "AMRS Laser Cannon S2",
		"GATS_BallisticGatling_S3":            "GATS Ballistic Gatling S3",
		"CF-337 Panther Repeater":             "CF-337 Panther Repeater",
		"MXOX_NeutronRepeater_S1":             "MXOX Neutron Repeater S1",
		"":                                    "",
		"Missile":                             "Missile",
	}
	for in, want := range cases {
		if got := WeaponName(in); got != want {
			t.Errorf("WeaponName(%q) = %q, want %q", in, got, want)
		}
	}
}

// The cargo root: JSON leaves set whole, asked for by name, null when off.
func TestCargoRoot(t *testing.T) {
	s := NewStore(nil)
	var snapAll, snapCargo []byte
	var patches []string
	s.Subscribe(AllRoots, func(b []byte) { snapAll = b }, func(p []byte) { patches = append(patches, "all "+string(p)) })
	s.Subscribe(RootMask([]string{"cargo"}), func(b []byte) { snapCargo = b }, func(p []byte) { patches = append(patches, "cargo "+string(p)) })
	if strings.Contains(string(snapAll), "cargo") || string(snapCargo) != `{"cargo":null}` {
		t.Fatalf("snapshots %s / %s", snapAll, snapCargo)
	}
	s.SetCargo(map[string][]byte{"on": []byte("true"), "plan": []byte(`{"rev":1,"stops":[{"code":"BJP"}]}`)})
	if len(patches) != 1 || patches[0] != `cargo {"t":"p","d":{"cargo.on":true,"cargo.plan":{"rev":1,"stops":[{"code":"BJP"}]}}}` {
		t.Fatalf("patches %q", patches)
	}
	s.SetCargo(map[string][]byte{"on": []byte("true"), "plan": []byte(`{"rev":1,"stops":[{"code":"BJP"}]}`)})
	if len(patches) != 1 {
		t.Fatalf("an unchanged leaf was sent again: %q", patches)
	}
	var m map[string]any
	if err := json.Unmarshal(s.Snapshot(), &m); err != nil || m["cargo"] == nil {
		t.Fatalf("snapshot %s", s.Snapshot())
	}
	if v := s.Source().Lookup("cargo.plan"); v.Kind != rules.Object {
		t.Errorf("rules see cargo.plan as %v", v.Kind)
	}
	s.SetCargo(nil)
	if patches[len(patches)-1] != `cargo {"t":"p","d":{"cargo":null}}` {
		t.Fatalf("off: %q", patches[len(patches)-1])
	}
	// Telemetry going away doesn't touch it.
	s.SetCargo(map[string][]byte{"on": []byte("true")})
	s.ClearGame()
	if !strings.Contains(string(s.Snapshot()), `"cargo":{"on":true}`) {
		t.Fatalf("cleared by ClearGame: %s", s.Snapshot())
	}
}

func TestWatchWithoutSubscribers(t *testing.T) {
	s := NewStore(nil)
	n := 0
	s.Watch(RootShip, func() { n++ })
	s.SetLink(Link{Game: "ingame"}) // link: not watched
	if n != 0 {
		t.Fatal("woken by another root")
	}
	s.ApplyFrame(&telemetry.Frame{Vehicle: &telemetry.VehicleFrame{State: &telemetry.VehicleState{Name: "Cutlass"}}})
	if n != 1 {
		t.Fatalf("woken %d times by a ship change", n)
	}
}

func TestContractIDAndRevision(t *testing.T) {
	tb := NewTable()
	var n Normalizer
	n.FromFrame(&telemetry.Frame{Actor: &telemetry.ActorFrame{State: &telemetry.ActorState{TrackedContract: &telemetry.ActorContract{Revision: 4,
		Details: &telemetry.ContractDetails{ContractID: "Covalex_Haul", Title: "T"}}}}}, tb)
	if v, _ := tb.Get(MeContractID).Str(); v != "Covalex_Haul" {
		t.Errorf("id %q", v)
	}
	if v, _ := tb.Get(MeContractRev).Num(); v != 4 {
		t.Errorf("rev %v", v)
	}
}

// The game may never send a respawn (a revive has no event of its own): health
// that is back, or taking a seat, ends a death or a fall.
func TestDeathEndsWithoutRespawn(t *testing.T) {
	clk := newClock()
	var n Normalizer
	tb := NewTable()
	step := func(hp float32, dead, downed bool, evs ...telemetry.GameEventType) {
		t.Helper()
		clk.add(time.Second)
		f := &telemetry.Frame{Actor: &telemetry.ActorFrame{State: &telemetry.ActorState{},
			Vitals: &telemetry.ActorVitals{Health: &telemetry.Gauge{Current: hp, Max: 100}}}, Events: &telemetry.EventsFrame{}}
		for _, e := range evs {
			f.Events.Events = append(f.Events.Events, telemetry.GameEvent{Type: e})
		}
		n.FromFrameAt(f, tb, clk.now())
		d, _ := tb.Get(MeDead).Bool()
		w, _ := tb.Get(MeDowned).Bool()
		if d != dead || w != downed {
			t.Fatalf("hp %v: dead %v downed %v, want %v %v", hp, d, w, dead, downed)
		}
	}
	step(0, true, false, telemetry.EventDead)
	for i := 0; i < 10; i++ {
		step(0, true, false)
	}
	step(100, true, false)
	step(100, true, false)
	step(0, true, false) // an odd reading starts the wait again
	step(100, true, false)
	step(100, true, false)
	step(100, true, false)
	step(100, false, false)
	step(8, false, true, telemetry.EventDowned)
	for i := 0; i < 10; i++ {
		step(8, false, true)
	}
	for i := 0; i < 3; i++ {
		step(60, false, true)
	}
	step(60, false, false)
	step(0, true, false, telemetry.EventDead)
	step(0, false, false, telemetry.EventEnterSeat)
}
