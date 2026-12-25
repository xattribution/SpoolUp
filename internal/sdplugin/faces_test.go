package sdplugin

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"spoolup/internal/sdplugin/render"
)

var dataDir = filepath.Join("..", "..", "data")

var t0 = time.UnixMilli(1_766_000_000_000)

func testWorld(t *testing.T, patch map[string]any) *world {
	t.Helper()
	d := LoadData(dataDir)
	if len(d.Catalog.Actions) < 200 || len(d.Catalog.Stations) != 5 || len(d.Icons) < 100 {
		t.Fatalf("data: %d actions, %d stations, %d icons", len(d.Catalog.Actions), len(d.Catalog.Stations), len(d.Icons))
	}
	var s map[string]any
	if err := json.Unmarshal([]byte(sampleState), &s); err != nil {
		t.Fatal(err)
	}
	tr := NewTree()
	tr.Reset(s)
	tr.Patch(patch)
	return &world{t: tr, cat: d.Catalog, online: true, now: t0, rtt: 12 * time.Millisecond}
}

func TestActionStates(t *testing.T) {
	w := testWorld(t, nil)
	cases := []struct {
		id      string
		patch   map[string]any
		look    render.Look
		assumed bool
		accent  render.Accent
	}{
		{"v_atc_request", nil, render.Plain, false, render.Green},
		{"v_toggle_landing_system", nil, render.On, false, render.Green},   // gear down
		{"v_retract_landing_system", nil, render.Off, false, render.Green}, // on when up
		{"v_toggle_landing_system", map[string]any{"ship.gear": "lowering"}, render.Moving, false, render.Green},
		{"v_toggle_landing_system", map[string]any{"ship.gear": nil}, render.Unknown, false, render.Green},
		{"v_toggle_landing_system", map[string]any{"ship": nil}, render.Unknown, false, render.Green},
		{"v_power_toggle_weapons", nil, render.Off, false, render.Green},
		{"v_master_mode_set_nav", nil, render.On, false, render.Cyan},
		{"v_master_mode_set_scm", nil, render.Off, false, render.Cyan},
		{"v_ifcs_speed_limiter_toggle", nil, render.Unknown, false, render.Cyan}, // -1: not fitted
		{"v_ifcs_vector_decoupling_toggle", nil, render.Off, false, render.Cyan}, // coupled
		{"v_flightready", nil, render.On, true, render.Green},
		{"toggle_flashlight", nil, render.Off, true, render.Green},
		{"toggleEquipHelmet", nil, render.Plain, false, render.Green}, // never pressed: no guess
		{"v_weapon_pip_set_lag", map[string]any{"assumed.lag-pips": false}, render.Off, true, render.Cyan},
		{"v_weapon_pip_set_lead", map[string]any{"assumed.lag-pips": false}, render.On, true, render.Cyan},
	}
	for _, c := range cases {
		ww := testWorld(t, c.patch)
		f, _ := actionFace(ww, c.id, nil)
		if f.Look != c.look || f.Assumed != c.assumed || f.Accent != c.accent {
			t.Errorf("%s %v: look %d assumed %v accent %d, want %d %v %d", c.id, c.patch, f.Look, f.Assumed, f.Accent, c.look, c.assumed, c.accent)
		}
	}
	// danger tone and the label
	f, _ := actionFace(w, "v_self_destruct", nil)
	if !f.Danger || f.Label != "Self-D" || f.Icon != "self-destruct" {
		t.Errorf("self destruct: %+v", f)
	}
	// offline: every key calm and hatched
	off := &world{t: NewTree(), cat: w.cat, now: t0}
	if f, _ := actionFace(off, "v_toggle_landing_system", nil); !f.Offline {
		t.Errorf("offline: %+v", f)
	}
}

func TestTransitionAnimates(t *testing.T) {
	w := testWorld(t, map[string]any{"ship.gear": "lowering"})
	f1, due := actionFace(w, "v_toggle_landing_system", nil)
	if due.IsZero() || due.Sub(w.now) > frameStep {
		t.Fatalf("a transition must ask to be redrawn within a frame, got %v", due.Sub(w.now))
	}
	w.now = w.now.Add(2 * frameStep)
	f2, _ := actionFace(w, "v_toggle_landing_system", nil)
	if f1.Frame == f2.Frame {
		t.Fatal("the transition segment didn't move")
	}
	// a key at rest asks for nothing
	if _, due := actionFace(testWorld(t, nil), "v_toggle_landing_system", nil); !due.IsZero() {
		t.Fatal("a still key scheduled a redraw")
	}
}

func TestOverlays(t *testing.T) {
	w := testWorld(t, nil)
	r := &keyRun{flash: "FOCUS", flashUntil: t0.Add(time.Second)}
	f, due := actionFace(w, "v_weapon_countermeasure_decoy_launch", r)
	if f.Flash != "FOCUS" || !due.Equal(t0.Add(time.Second)) {
		t.Fatalf("refused: %+v due %v", f, due)
	}
	w.now = t0.Add(2 * time.Second)
	if f, _ := actionFace(w, "v_weapon_countermeasure_decoy_launch", r); f.Flash != "" {
		t.Fatal("the flash outstayed its time")
	}
	// a danger key being held shows its arming bar
	w.now = t0
	r = &keyRun{down: true, downAt: t0.Add(-350 * time.Millisecond)}
	f, _ = actionFace(w, "v_eject", r)
	if f.Arm < 3 || f.Arm > 5 || f.Note != "HOLD" || !f.Pressed {
		t.Fatalf("arming: %+v", f)
	}
}

func TestGaugeFaces(t *testing.T) {
	w := testWorld(t, map[string]any{"ship.hull": 0.41, "ship.h2": 0.08, "game.ping": 300.0})
	cases := []struct {
		g     gaugeSettings
		value string
		unit  string
		ratio int16
		level uint8
	}{
		{gaugeSettings{Field: "hull"}, "41", "%", 410, render.Caution},
		{gaugeSettings{Field: "h2"}, "8", "%", 80, render.Critical},
		{gaugeSettings{Field: "qt"}, "82", "%", 820, render.Nominal},
		{gaugeSettings{Field: "speed"}, "66", "m/s", render.NoRatio, render.Nominal},
		{gaugeSettings{Field: "vs"}, "+54", "m/s", render.NoRatio, render.Nominal},
		{gaugeSettings{Field: "hdg"}, "236", "°", render.NoRatio, render.Nominal},
		{gaugeSettings{Field: "ping"}, "300", "ms", render.NoRatio, render.Critical},
		{gaugeSettings{Field: "uec"}, "1.28M", "aUEC", render.NoRatio, render.Nominal},
		{gaugeSettings{Field: "decoy"}, "20", "", render.NoRatio, render.Nominal},
	}
	for _, c := range cases {
		f, _ := gaugeFace(w, c.g, nil)
		if f.Value != c.value || f.Unit != c.unit || f.Ratio != c.ratio || f.Level != c.level {
			t.Errorf("%s: %q %q %d %d, want %q %q %d %d", c.g.Field, f.Value, f.Unit, f.Ratio, f.Level, c.value, c.unit, c.ratio, c.level)
		}
	}
	// thresholds from the key's settings
	low, crit := 90.0, 45.0
	if f, _ := gaugeFace(w, gaugeSettings{Field: "hull", Low: &low, Crit: &crit}, nil); f.Level != render.Critical {
		t.Errorf("custom thresholds: level %d", f.Level)
	}
	if f, _ := gaugeFace(testWorld(t, map[string]any{"ship.alt": 30412.0}), gaugeSettings{Field: "alt"}, nil); f.Value != "30.4" || f.Unit != "km" {
		t.Errorf("altitude: %q %q", f.Value, f.Unit)
	}
	if f, _ := gaugeFace(testWorld(t, map[string]any{"ship": nil}), gaugeSettings{Field: "hull"}, nil); f.Look != render.Unknown {
		t.Errorf("no ship: %+v", f)
	}
}

func TestLampFaces(t *testing.T) {
	w := testWorld(t, map[string]any{"ship.ann.qdrv": 2.0})
	cases := []struct {
		id    string
		look  render.Look
		level uint8
		blink bool
	}{
		{"pwr", render.Plain, render.Nominal, false},
		{"wpn", render.Off, render.Nominal, false},
		{"cool", render.Plain, render.Caution, false},
		{"qdrv", render.Plain, render.Caution, true},
		{"hit", render.Plain, render.Warning, true},
		{"misl", render.Plain, render.Warning, false},
	}
	for _, c := range cases {
		f, due := lampFace(w, c.id, nil)
		if f.Look != c.look || f.Level != c.level || f.Blink != c.blink {
			t.Errorf("%s: %+v", c.id, f)
		}
		if c.blink && (due.IsZero() || due.Sub(w.now) > blinkStep) {
			t.Errorf("%s flashes but asks for no redraw", c.id)
		}
	}
	if f, _ := lampFace(testWorld(t, map[string]any{"ship": nil}), "pwr", nil); f.Look != render.Unknown {
		t.Errorf("no ship: %+v", f)
	}
}

func TestAlertFace(t *testing.T) {
	w := testWorld(t, nil)
	if f, _ := alertFace(w, nil); f.Text != "" || f.Label != "All clear" {
		t.Fatalf("clear: %+v", f)
	}
	w.alerts = []*alertEntry{
		{ID: "fuel", Sev: render.Caution, Text: "HYDROGEN LOW", Since: t0.Add(-time.Minute)},
		{ID: "misl", Sev: render.Critical, Text: "MISSILE INBOUND", Since: t0.Add(-2 * time.Minute)},
		{ID: "arr", Sev: render.Nominal, Text: "ARRIVED", Since: t0, Until: t0.Add(4 * time.Second)},
	}
	f, due := alertFace(w, nil)
	if f.Text != "MISSILE INBOUND" || f.Level != render.Critical || f.More != 2 || !f.Blink || due.IsZero() {
		t.Fatalf("top: %+v", f)
	}
	w.alerts[1].Acked = true
	if f, _ := alertFace(w, nil); f.Text != "HYDROGEN LOW" || f.More != 1 {
		t.Fatalf("after acknowledging: %+v", f)
	}
	w.now = t0.Add(5 * time.Second) // the momentary alert timed out
	if f, _ := alertFace(w, nil); f.More != 0 {
		t.Fatalf("expired alert still counted: %+v", f)
	}
}

func TestQuantumFace(t *testing.T) {
	cases := []struct {
		q       map[string]any
		value   string
		caption string
		ratio   int16
		look    render.Look
	}{
		{map[string]any{"state": "idle"}, "IDLE", "Quantum", 0, render.Plain},
		{map[string]any{"state": "off"}, "OFF", "Quantum", 0, render.Off},
		{map[string]any{"state": "align", "spool": 0.64, "cal": 0.8}, "64%", "Spooling", 640, render.Moving},
		{map[string]any{"state": "align", "spool": 1.0, "cal": 1.0, "dest": "Baijini Point"}, "READY", "Baijini Point", 1000, render.On},
		{map[string]any{"state": "travel", "eta": 9.2, "dest": "Baijini Point"}, "0:10", "Baijini Point", 500, render.On},
		{map[string]any{"state": "cool", "spool": 0.4}, "COOL", "Cooldown", 400, render.Plain},
	}
	for _, c := range cases {
		w := testWorld(t, map[string]any{"ship.q": c.q})
		w.trip = 18.4
		f, _ := quantumFace(w, nil)
		if f.Value != c.value || f.Caption != c.caption || f.Ratio != c.ratio || f.Look != c.look {
			t.Errorf("%v: %q %q %d %d", c.q, f.Value, f.Caption, f.Ratio, f.Look)
		}
	}
	if f, _ := quantumFace(testWorld(t, map[string]any{"ship.mm": "scm"}), nil); f.Caption != "Needs NAV" {
		t.Errorf("idle in SCM: %q", f.Caption)
	}
}

func TestShieldsInfoStatusStation(t *testing.T) {
	w := testWorld(t, nil)
	f, _ := shieldsFace(w, nil)
	if f.Value != "78" || f.Shields != [4]int16{190, 910, 1000, 1000} {
		t.Errorf("shields: %+v", f)
	}
	info := map[string]func(render.Face) bool{
		"location": func(f render.Face) bool {
			return f.Text == "Riker Memorial Spaceport" && f.Caption == "Armistice" && f.Look == render.On
		},
		"juris":    func(f render.Face) bool { return f.Text == "ArcCorp" },
		"crime":    func(f render.Face) bool { return f.Value == "0" && f.Level == render.Nominal },
		"ship":     func(f render.Face) bool { return f.Text == "Cutlass Black" && f.Caption == "Drake" },
		"op":       func(f render.Face) bool { return f.Value == "FLIGHT" && f.Look == render.On },
		"mm":       func(f render.Face) bool { return f.Value == "NAV" },
		"contract": func(f render.Face) bool { return f.Text == "Covalex: Local Delivery" && f.Ratio == 500 },
	}
	for id, ok := range info {
		if f, _ := infoFace(w, id, nil); !ok(f) {
			t.Errorf("info %s: %+v", id, f)
		}
	}
	tw := testWorld(t, map[string]any{"me.contract.ends": float64(t0.Add(38*time.Minute + 20*time.Second).UnixMilli())})
	if f, due := infoFace(tw, "contract", nil); f.Caption != "38 min left" || due.IsZero() {
		t.Errorf("contract time: %q due %v", f.Caption, due)
	}

	st := map[string]string{"live": "LIVE", "stale": "STALE", "disabled": "KEYS"}
	for tel, want := range st {
		f, _ := statusFace(testWorld(t, map[string]any{"link.telemetry": tel}), nil)
		if f.Value != want || f.Text != "12 ms" {
			t.Errorf("status %s: %+v", tel, f)
		}
	}
	if f, _ := statusFace(&world{t: NewTree(), cat: w.cat, now: t0}, nil); !f.Offline || f.Value != "Not running" {
		t.Errorf("not running: %+v", f)
	}

	if f, _ := stationFace(w, "combat", stationView{page: 1}, nil); f.Look != render.On || f.Label != "Fight" { // a saved old id
		t.Errorf("station shown: %+v", f)
	}
	if f, _ := stationFace(w, "combat", stationView{page: 0}, nil); f.Look != render.Plain {
		t.Errorf("station not shown: %+v", f)
	}
	if f, _ := stationFace(w, "next", stationView{page: 4}, nil); f.Label != "Camera" { // the Camera page follows the stations
		t.Errorf("next to camera: %+v", f)
	}
	if f, _ := stationFace(w, "next", stationView{page: 5}, nil); f.Label != "Fly" {
		t.Errorf("next wraps: %+v", f)
	}
	if f, _ := stationFace(w, "follow", stationView{follow: true}, nil); f.Look != render.On {
		t.Errorf("follow: %+v", f)
	}
}

func TestDialFaces(t *testing.T) {
	w := testWorld(t, nil)
	s, _ := dialFace(w, "instruments", 6, nil) // wraps to altitude
	if s.Caption != "Altitude" || s.Value != "391" || s.Tab != 1 || s.Tape < 0 {
		t.Errorf("instruments: %+v", s)
	}
	s, _ = dialFace(w, "power", -1, nil)
	if s.Sel != 2 || s.Items[0].State != 0 || s.Items[1].State != 1 || s.Items[2].State != 1 {
		t.Errorf("power: %+v", s)
	}
	s, _ = dialFace(w, "opmode", 0, nil)
	if s.Items[1].Label != "Flight" || !s.Items[1].Mark || s.Items[0].Label != "Refuel" {
		t.Errorf("opmode: %+v", s)
	}
	s, _ = dialFace(testWorld(t, map[string]any{"ship": nil}), "ship", 0, nil)
	if !s.Unknown {
		t.Errorf("ship without a ship: %+v", s)
	}
}

func TestFollowContext(t *testing.T) {
	cases := map[string]map[string]any{
		// a pilot stays on FLY, guns out or under fire
		"fly":   {"me.op": "combat", "ship.ann.hit": 3, "ship.ann.misl": 3},
		"fight": {"me.role": "gunner", "me.op": "turret"},
		"work":  {"me.op": "mining"},
		"foot":  {"me.loco": "foot", "me.role": "", "me.op": ""},
		"":      {"me": nil, "ship": nil},
	}
	for want, patch := range cases {
		w := testWorld(t, patch)
		if got := contextStation(w.cat, w.t); got != want {
			t.Errorf("%v: %q, want %q", patch, got, want)
		}
	}
}

func TestTreePatches(t *testing.T) {
	tr := NewTree()
	tr.Reset(map[string]any{"ship": map[string]any{"gear": "up", "shields": map[string]any{"faces": []any{0.5, 1.0}}}})
	tr.Patch(map[string]any{"ship.gear": "lowering", "me.loc.juris": "UEE", "ship.shields.faces": []any{0.25, 1.0, 1.0, 1.0}})
	if tr.Str("ship.gear") != "lowering" || tr.Str("me.loc.juris") != "UEE" {
		t.Fatal("patch didn't apply")
	}
	if v, ok := tr.Num("ship.shields.faces.0"); !ok || v != 0.25 {
		t.Fatalf("list index: %v %v", v, ok)
	}
	tr.Patch(map[string]any{"ship": nil})
	if tr.Get("ship") != nil || tr.Get("ship.gear") != nil {
		t.Fatal("null didn't remove the subtree")
	}
}
