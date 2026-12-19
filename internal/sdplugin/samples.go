package sdplugin

import (
	"encoding/json"
	"time"

	"spoolup/internal/sdplugin/render"
)

// SampleKey and SampleStrip are one picture on the contact sheet.
type SampleKey struct {
	Name string
	Face render.Face
}

type SampleStrip struct {
	Name  string
	Strip render.Strip
}

// SampleGroup is one row of the contact sheet.
type SampleGroup struct {
	Title  string
	Keys   []SampleKey
	Strips []SampleStrip
}

// sampleState is a pilot in a Cutlass in flight, the state most samples
// start from.
const sampleState = `{
 "link": {"game": "ingame", "telemetry": "live", "actions": true, "keys": true, "focus": true, "channel": "LIVE"},
 "game": {"fps": 58, "ping": 34, "sfps": 28.5},
 "me": {"loco": "seat", "role": "pilot", "op": "flight", "uec": 1284500, "crime": 0, "hp": 1, "o2": 1, "food": 0.62, "water": 0.21,
        "loc": {"path": ["Stanton", "ArcCorp", "Area18", "Riker Memorial Spaceport"], "juris": "ArcCorp", "armistice": true},
        "contract": {"title": "Covalex: Local Delivery", "done": 1, "total": 2, "ends": 0}},
 "ship": {"name": "Cutlass Black", "mfr": "Drake", "gear": "down", "lights": true, "speed": 66.4, "alt": 391, "ralt": 283, "vs": 54, "hdg": 236, "g": 2.3,
          "h2": 0.94, "qt": 0.82, "hull": 1, "boost": {"on": false, "res": 1, "crit": false},
          "power": {"plants": true, "engines": true, "weapons": false, "shgen": true},
          "shields": {"level": 0.78, "faces": [0.19, 0.91, 1, 1]}, "mm": "nav", "mmReady": true,
          "q": {"state": "idle", "spool": 0, "cal": 0},
          "ann": {"pwr": 0, "wpn": 1, "thr": 0, "shld": 0, "cool": 3, "qdrv": 0, "radr": 0, "prox": 0, "hit": 4, "misl": 5},
          "ifcs": {"coupled": 1, "esp": 1, "gsafe": 0, "limiter": -1}},
 "weapons": {"cm": {"decoy": 20, "noise": 3}, "gimbalsLocked": false},
 "assumed": {"flight-ready": true, "flashlight": false}
}`

// Samples are every key type in every state, drawn by the plugin's own
// state-to-face mapping, for the contact sheet.
func Samples(dataDir string) []SampleGroup {
	d := LoadData(dataDir)
	now := time.UnixMilli(1_766_000_000_000)
	mk := func(patch map[string]any) *world {
		var s map[string]any
		_ = json.Unmarshal([]byte(sampleState), &s)
		t := NewTree()
		t.Reset(s)
		t.Set("me.contract.ends", float64(now.Add(38*time.Minute).UnixMilli()))
		t.Patch(patch)
		return &world{t: t, cat: d.Catalog, online: true, now: now, rtt: 12 * time.Millisecond}
	}
	base := mk(nil)
	off := &world{t: NewTree(), cat: d.Catalog, now: now}
	noTel := mk(map[string]any{"ship": nil, "me": nil, "weapons": nil, "game": nil, "link.telemetry": "disabled"})

	var groups []SampleGroup
	add := func(title string, keys ...SampleKey) { groups = append(groups, SampleGroup{Title: title, Keys: keys}) }
	act := func(name string, w *world, id string, r *keyRun) SampleKey {
		f, _ := actionFace(w, id, r)
		return SampleKey{name, f}
	}

	gearMoving := mk(map[string]any{"ship.gear": "lowering"})
	gearMoving2 := mk(map[string]any{"ship.gear": "lowering"})
	gearMoving2.now = now.Add(4 * frameStep)
	add("Action: plain, on, off, transition, assumed, unknown, offline",
		act("plain", base, "v_atc_request", nil),
		act("on (green)", base, "v_toggle_landing_system", nil),
		act("on (cyan mode)", base, "v_master_mode_set_nav", nil),
		act("off", base, "v_power_toggle_weapons", nil),
		act("transition f0", gearMoving, "v_toggle_landing_system", nil),
		act("transition f4", gearMoving2, "v_toggle_landing_system", nil),
		act("assumed on", base, "v_flightready", nil),
		act("assumed off", base, "toggle_flashlight", nil),
	)
	pressed := &keyRun{down: true, downAt: now}
	refused := &keyRun{flash: "FOCUS", flashUntil: now.Add(time.Second)}
	refused2 := &keyRun{flash: "UNBOUND", flashUntil: now.Add(time.Second)}
	holdHint := &keyRun{note: "HOLD", noteUntil: now.Add(time.Second)}
	arming := &keyRun{down: true, downAt: now.Add(-400 * time.Millisecond)}
	add("Action: unknown, offline, pressed, refused, danger, hold",
		act("unknown (no ship)", noTel, "v_toggle_landing_system", nil),
		act("not fitted", base, "v_ifcs_speed_limiter_toggle", nil),
		act("offline", off, "v_toggle_landing_system", nil),
		act("pressed", base, "v_weapon_countermeasure_decoy_launch", pressed),
		act("refused FOCUS", base, "v_weapon_countermeasure_decoy_launch", refused),
		act("refused UNBOUND", base, "emote_wave", refused2),
		act("danger", base, "v_self_destruct", nil),
		act("danger quick press", base, "v_eject", holdHint),
	)
	add("Action: danger arming, caution tone, more icons",
		act("danger arming", base, "v_eject", arming),
		act("caution tone", base, "v_power_toggle", nil),
		act("lights on", base, "v_lights", nil),
		act("gimbal (off)", base, "v_weapon_gimbals_state_toggle", nil),
		act("decoupled off", base, "v_ifcs_vector_decoupling_toggle", nil),
		act("ESP on", base, "v_ifcs_toggle_esp", nil),
		act("mining mode", base, "v_set_mining_mode", nil),
		act("emote", base, "emote_salute", nil),
	)

	gauge := func(name string, w *world, field string) SampleKey {
		f, _ := gaugeFace(w, gaugeSettings{Field: field}, nil)
		return SampleKey{name, f}
	}
	low := mk(map[string]any{"ship.hull": 0.41, "ship.h2": 0.08, "game.ping": 180, "weapons.cm.noise": 0})
	add("Gauge",
		gauge("hull", base, "hull"),
		gauge("hull low", low, "hull"),
		gauge("hydrogen critical", low, "h2"),
		gauge("speed", base, "speed"),
		gauge("altitude", mk(map[string]any{"ship.alt": 30412}), "alt"),
		gauge("vertical speed", base, "vs"),
		gauge("heading", base, "hdg"),
		gauge("G", base, "g"),
	)
	add("Gauge (more)",
		gauge("aUEC", base, "uec"),
		gauge("ping caution", low, "ping"),
		gauge("decoys", base, "decoy"),
		gauge("noise empty", low, "noise"),
		gauge("water low", base, "water"),
		gauge("fps", base, "fps"),
		gauge("unknown", noTel, "hull"),
		gauge("offline", off, "hull"),
	)

	lamp := func(name string, w *world, id string) SampleKey {
		f, _ := lampFace(w, id, nil)
		return SampleKey{name, f}
	}
	blinkOff := mk(nil)
	blinkOff.now = now.Add(blinkStep)
	add("Warning lamp: nominal, off, minor, major (flash phases), unknown",
		lamp("nominal", base, "pwr"),
		lamp("off", base, "wpn"),
		lamp("minor", base, "cool"),
		lamp("major flash on", base, "hit"),
		lamp("major flash off", blinkOff, "hit"),
		lamp("major", base, "misl"),
		lamp("minor flashing", mk(map[string]any{"ship.ann.qdrv": 2}), "qdrv"),
		lamp("unknown", noTel, "shld"),
	)

	al := func(name string, w *world, sev, text string, more int) SampleKey {
		ww := *w
		ww.alerts = []*alertEntry{{ID: "a", Sev: sevLevel(sev), Text: text, Since: now}}
		for i := 0; i < more; i++ {
			ww.alerts = append(ww.alerts, &alertEntry{ID: "m" + string(rune('0'+i)), Sev: 0, Text: "x", Since: now.Add(-time.Minute)})
		}
		f, _ := alertFace(&ww, nil)
		return SampleKey{name, f}
	}
	clear, _ := alertFace(base, nil)
	offAl, _ := alertFace(off, nil)
	critOff := mk(nil)
	critOff.now = now.Add(blinkStep)
	add("Alerts",
		SampleKey{"all clear", clear},
		al("critical", base, "critical", "MISSILE INBOUND", 2),
		al("critical (flash)", critOff, "critical", "MISSILE INBOUND", 0),
		al("warning", base, "warning", "TAKING FIRE", 0),
		al("warning long", base, "warning", "GEAR UP — LOW AND SLOW", 0),
		al("caution", base, "caution", "QUANTUM FUEL LOW", 1),
		al("info", base, "info", "ENTERING ARMISTICE ZONE", 0),
		SampleKey{"offline", offAl},
	)

	q := func(name string, patch map[string]any, trip float64) SampleKey {
		w := mk(patch)
		w.trip = trip
		f, _ := quantumFace(w, nil)
		return SampleKey{name, f}
	}
	add("Quantum",
		q("idle", nil, 0),
		q("off", map[string]any{"ship.q.state": "off"}, 0),
		q("spooling", map[string]any{"ship.q": map[string]any{"state": "align", "spool": 0.64, "cal": 0.8, "dest": "Baijini Point"}}, 0),
		q("ready", map[string]any{"ship.q": map[string]any{"state": "align", "spool": 1.0, "cal": 1.0, "dest": "Baijini Point"}}, 0),
		q("travel", map[string]any{"ship.q": map[string]any{"state": "travel", "spool": 1.0, "cal": 1.0, "dest": "Baijini Point", "eta": 12.4}}, 18),
		q("cooldown", map[string]any{"ship.q": map[string]any{"state": "cool", "spool": 0.4}}, 0),
		q("needs NAV", map[string]any{"ship.mm": "scm"}, 0),
		func() SampleKey { f, _ := quantumFace(noTel, nil); return SampleKey{"unknown", f} }(),
	)

	sh := func(name string, w *world) SampleKey {
		f, _ := shieldsFace(w, nil)
		return SampleKey{name, f}
	}
	info := func(name string, w *world, id string) SampleKey {
		f, _ := infoFace(w, id, nil)
		return SampleKey{name, f}
	}
	add("Shields and Info",
		sh("shields", base),
		sh("shields critical", mk(map[string]any{"ship.shields": map[string]any{"level": 0.12, "faces": []any{0.0, 0.3, 0.05, 0.2}}})),
		sh("shields unknown", noTel),
		info("location (armistice)", base, "location"),
		info("location", mk(map[string]any{"me.loc": map[string]any{"path": []any{"Stanton", "Crusader", "Yela"}, "armistice": false}}), "location"),
		info("jurisdiction", base, "juris"),
		info("CrimeStat 0", base, "crime"),
		info("CrimeStat 3", mk(map[string]any{"me.crime": 3}), "crime"),
	)
	add("Info (more)",
		info("contract", base, "contract"),
		info("no contract", mk(map[string]any{"me.contract": nil}), "contract"),
		info("ship", base, "ship"),
		info("operator mode", base, "op"),
		info("master mode", base, "mm"),
		info("master mode spooling", mk(map[string]any{"ship.mm": "scm", "ship.mmReady": false}), "mm"),
		info("unknown", noTel, "location"),
		info("offline", off, "location"),
	)

	st := func(name string, w *world, which string, dv stationView) SampleKey {
		f, _ := stationFace(w, which, dv, nil)
		return SampleKey{name, f}
	}
	status := func(name string, w *world) SampleKey {
		f, _ := statusFace(w, nil)
		return SampleKey{name, f}
	}
	keysOnly := mk(map[string]any{"link.telemetry": "disabled", "ship": nil, "me": nil})
	keysOnly.rtt = 0
	add("Station, Follow, Status",
		st("station (shown)", base, "fly", stationView{page: 0, profile: true}),
		st("camera page", base, "camera", stationView{page: 0, profile: true}),
		st("follow on", base, "follow", stationView{page: 0, follow: true}),
		st("follow off", base, "follow", stationView{page: 0}),
		st("next", base, "next", stationView{page: 0}),
		status("status LIVE", base),
		status("status KEYS", keysOnly),
		status("not running", off),
	)

	view := func(name string, w *world, slot string, r *keyRun) SampleKey {
		f, _ := viewFace(w, slot, r)
		return SampleKey{name, f}
	}
	saving := &keyRun{down: true, downAt: now.Add(-400 * time.Millisecond)}
	saved := &keyRun{fired: true, note: "Saved", noteUntil: now.Add(time.Second)}
	add("Camera: views and keys",
		view("view 1", base, "1", nil),
		view("view 2 held (saving)", base, "2", saving),
		view("view 3 saved", base, "3", saved),
		act("cycle view", base, "v_view_cycle_fwd", nil),
		act("freelook (hold)", base, "v_view_freelook_mode", nil),
		act("orbit mode", base, "v_view_mode", nil),
		act("zoom in", base, "v_view_zoom_in", nil),
		act("FOV out", base, "view_fov_out", nil),
	)
	add("Camera: move and lens",
		act("camera up", base, "view_move_target_z_pos", nil),
		act("camera forward", base, "view_move_target_y_pos", nil),
		act("camera left", base, "view_move_target_x_neg", nil),
		act("reset view", base, "view_restore_defaults", nil),
		act("DOF +", base, "view_fstop_in", nil),
		act("orbit left", base, "v_view_yaw_left", nil),
		act("decoys with count", base, "v_weapon_countermeasure_decoy_launch", nil),
		act("refused SEAT", base, "emote_wave", &keyRun{flash: "SEAT", flashUntil: now.Add(time.Second)}),
	)

	strip := func(name string, w *world, kind string, sel int) SampleStrip {
		s, _ := dialFace(w, kind, sel, nil)
		return SampleStrip{name, s}
	}
	travel := mk(map[string]any{"ship.q": map[string]any{"state": "travel", "spool": 1.0, "cal": 1.0, "dest": "Baijini Point", "eta": 12.4}})
	travel.trip = 18
	groups = append(groups, SampleGroup{Title: "Dials: Instruments, Ship, Power, Quantum, Operator mode", Strips: []SampleStrip{
		strip("instruments speed", base, "instruments", 0),
		strip("instruments alt", base, "instruments", 1),
		strip("instruments heading", base, "instruments", 2),
		strip("ship hull", low, "ship", 0),
		strip("power", base, "power", 1),
		strip("quantum travel", travel, "quantum", 0),
		strip("operator mode", base, "opmode", 4),
		strip("operator mode (current)", base, "opmode", 0),
		strip("ship shields", base, "ship", 1),
		strip("quantum idle", base, "quantum", 0),
		strip("unknown", noTel, "instruments", 0),
		strip("offline", off, "power", 0),
	}})
	stepping := func(name string, sel int, dir int8, down bool) SampleStrip {
		s, _ := dialFace(base, "camera", sel, &keyRun{stepDir: dir, stepUntil: now.Add(time.Second), down: down})
		return SampleStrip{name, s}
	}
	groups = append(groups, SampleGroup{Title: "Dials: Camera (one step per detent)", Strips: []SampleStrip{
		stepping("zoom", 0, 0, false),
		stepping("FOV turning in", 1, 1, false),
		stepping("orbit turning left", 2, -1, false),
		stepping("tilt pushed (freelook)", 3, 0, true),
		stepping("depth of field", 4, 0, false),
		stepping("height", 5, 1, false),
		strip("camera offline", off, "camera", 0),
	}})
	return groups
}
