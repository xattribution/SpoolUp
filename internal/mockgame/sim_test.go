package mockgame

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"spoolup/internal/telemetry"
)

const tick = 50 * time.Millisecond

// run steps the sim for d of simulated time, calling see with every frame.
func run(s *Sim, d time.Duration, see func(f *telemetry.Frame)) {
	for t := time.Duration(0); t < d; t += tick {
		s.Step(tick)
		if see != nil {
			see(s.Frame(true))
		}
	}
}

func TestEveryScenarioLoopsAndEncodes(t *testing.T) {
	for _, name := range Scenarios() {
		s, err := NewSim(name)
		if err != nil {
			t.Fatal(err)
		}
		length := s.sc.length
		if length > 1000 {
			length = 120
		}
		var back telemetry.Frame
		frames := 0
		run(s, time.Duration(2*length*float64(time.Second)), func(f *telemetry.Frame) {
			frames++
			if err := back.Unmarshal(f.Marshal()); err != nil {
				t.Fatalf("%s: frame does not decode: %v", name, err)
			}
			if !reflect.DeepEqual(f, &back) {
				t.Fatalf("%s: frame did not survive encoding", name)
			}
		})
		if frames == 0 {
			t.Fatal(name)
		}
	}
	if _, err := NewSim("nope"); err == nil {
		t.Fatal("unknown scenario accepted")
	}
	tour := scenarios["tour"].length
	if tour < 150 || tour > 210 {
		t.Fatalf("tour lasts %.0f s", tour)
	}
}

func TestFlightQuantumStateMachine(t *testing.T) {
	s, _ := NewSim("flight")
	var states []telemetry.QuantumState
	var lastETA float32 = 1e9
	var sawSpoolRise, sawDest, landedAtBaijini, gearMoved bool
	run(s, 79*time.Second, func(f *telemetry.Frame) {
		q := f.Vehicle.State.QuantumTravel
		if len(states) == 0 || states[len(states)-1] != q.State {
			states = append(states, q.State)
		}
		switch q.State {
		case telemetry.QuantumAligning:
			if q.SpoolRatio > 0 && q.SpoolRatio < 1 {
				sawSpoolRise = true
			}
			if q.Destination != nil && q.Destination.DisplayName == "Baijini Point" {
				sawDest = true
			}
		case telemetry.QuantumTraveling:
			if q.ETASeconds == nil || q.RemainingDistanceM == nil || *q.ETASeconds > lastETA {
				t.Fatalf("eta %v after %v", q.ETASeconds, lastETA)
			}
			lastETA = *q.ETASeconds
		}
		if g := *f.Vehicle.State.Flight.State.Gear; g == telemetry.Retracting {
			gearMoved = true
		}
		loc := f.Actor.State.Location.Hierarchy
		if f.Vehicle.State.Flight.State.Landed && loc[len(loc)-1].DisplayName == "Baijini Point" {
			landedAtBaijini = true
		}
	})
	want := []telemetry.QuantumState{telemetry.QuantumIdle, telemetry.QuantumAligning, telemetry.QuantumTraveling,
		telemetry.QuantumCooldown, telemetry.QuantumIdle}
	if !reflect.DeepEqual(states, want) {
		t.Fatalf("quantum went %v", states)
	}
	if !sawSpoolRise || !sawDest || !landedAtBaijini || !gearMoved {
		t.Fatalf("spool %v dest %v landed %v gear %v", sawSpoolRise, sawDest, landedAtBaijini, gearMoved)
	}
}

func TestCombatEpisodes(t *testing.T) {
	s, _ := NewSim("combat")
	var hit, missile, boostCrit, shieldsLow, recovered bool
	minDecoys := uint32(99)
	lowest := float32(1)
	run(s, 44*time.Second, func(f *telemetry.Frame) {
		v := f.Vehicle.State
		hit = hit || v.Annunciators.Hit == telemetry.AnnMajorFlashing
		missile = missile || v.Annunciators.Misl == telemetry.AnnMajorFlashing
		boostCrit = boostCrit || v.Flight.Instruments.Boost.Critical
		for _, face := range v.Shields.Faces {
			if face < lowest {
				lowest = face
			}
		}
		if lowest < 0.7 {
			shieldsLow = true
		}
		if shieldsLow && v.Shields.Faces[0] > lowest+0.1 {
			recovered = true
		}
		if f.Actor.State.Location.Armistice {
			t.Fatal("combat inside an armistice zone")
		}
		if n := f.Weapons.Countermeasures[0].Amount; n < minDecoys {
			minDecoys = n
		}
	})
	w := s.Snapshot()
	if !hit || !missile || !boostCrit || !shieldsLow || !recovered || minDecoys >= 24 || w.Ship.Hull >= 1 {
		t.Fatalf("hit %v missile %v boost %v shields %v/%v decoys %d hull %.2f", hit, missile, boostCrit, shieldsLow, recovered, minDecoys, w.Ship.Hull)
	}
}

func TestOnFootEpisodes(t *testing.T) {
	s, _ := NewSim("onfoot")
	var events []telemetry.GameEventType
	var eva, lowO2, noVehicle bool
	noVehicle = true
	run(s, 54*time.Second, func(f *telemetry.Frame) {
		if f.Events != nil {
			for _, e := range f.Events.Events {
				events = append(events, e.Type)
			}
		}
		eva = eva || f.Actor.State.Locomotion == telemetry.EVA
		lowO2 = lowO2 || f.Actor.Vitals.Oxygen.Ratio() < 0.3
		if f.Actor.State.Locomotion != telemetry.Seated && f.Vehicle != nil {
			noVehicle = false
		}
	})
	want := []telemetry.GameEventType{telemetry.EventSpawn, telemetry.EventDowned,
		telemetry.EventDead, telemetry.EventRespawn}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events %v", events)
	}
	if !eva || !lowO2 || !noVehicle {
		t.Fatalf("eva %v low o2 %v vehicle frame on foot %v", eva, lowO2, !noVehicle)
	}
}

func TestContractRevisions(t *testing.T) {
	s, _ := NewSim("flight")
	s.Step(tick)
	r1 := s.Frame(false).Actor.State.TrackedContract
	if r1 == nil || r1.Revision == 0 || r1.Details != nil {
		t.Fatalf("plain frame: %+v", r1)
	}
	if d := s.Frame(true).Actor.State.TrackedContract.Details; d == nil || d.Title != "Covalex: Local Delivery" || d.EndsAtUnixMs == nil {
		t.Fatalf("details %+v", d)
	}
	run(s, 2*time.Second, nil)
	if s.Frame(false).Actor.State.TrackedContract.Revision != r1.Revision {
		t.Fatal("revision changed without a change")
	}
	run(s, 2*time.Second, nil)
	if s.Frame(false).Actor.State.TrackedContract.Revision != r1.Revision+1 {
		t.Fatal("revision did not follow the objective change")
	}
}

func TestPauseRepeatsTheFrame(t *testing.T) {
	s, _ := NewSim("tour")
	run(s, time.Second, nil)
	s.Pause(true)
	seq := s.Seq()
	run(s, time.Second, nil)
	if s.Seq() != seq || !s.Paused() {
		t.Fatal("sequence moved while paused")
	}
	s.Pause(false)
	s.Step(tick)
	if s.Seq() != seq+1 {
		t.Fatal("sequence stuck after pause")
	}
}

func TestHitAndMissileControls(t *testing.T) {
	s, _ := NewSim("idle")
	s.Hit()
	s.Missile(true)
	a := s.Frame(false).Vehicle.State.Annunciators
	if a.Hit != telemetry.AnnMajorFlashing || a.Misl != telemetry.AnnMajorFlashing {
		t.Fatalf("%+v", a)
	}
	w := s.Snapshot()
	low := 1.0
	for _, f := range w.Ship.Shields {
		low = min(low, f)
	}
	if low >= 1 {
		t.Fatal("no shield face dropped")
	}
	run(s, 2*time.Second, nil)
	if s.Frame(false).Vehicle.State.Annunciators.Hit != telemetry.AnnNominal {
		t.Fatal("the hit light keeps flashing")
	}
}

// fresh resets the sim to a seated pilot in a hovering ship, with no press
// history.
func fresh(s *Sim) {
	s.Set(func(w *World) {
		*w = newWorld()
		w.Ship.Landed, w.Ship.Gear, w.Ship.Altitude, w.Ship.TargetAlt = false, telemetry.Retracted, 400, 400
	})
	s.mu.Lock()
	s.lastPress, s.holdUntil = map[string]time.Time{}, map[string]time.Time{}
	s.mu.Unlock()
}

func TestEveryActionIsAccepted(t *testing.T) {
	s, _ := NewSim("idle")
	for _, a := range Actions() {
		fresh(s)
		hold := uint32(0)
		if a.Holdable {
			hold = 300
		}
		st, msg := s.Trigger(a.Name, hold)
		want := telemetry.TriggerOK
		if a.Category == "player_emotes" {
			want = telemetry.TriggerMapInactive // not from a seat
		}
		if st != want {
			t.Errorf("%s: %v %q", a.Name, st, msg)
		}
		_ = s.Frame(true).Marshal()
	}
}

func TestActionsChangeTheWorld(t *testing.T) {
	type check func(w *World) bool
	cases := []struct {
		action string
		prep   func(w *World)
		after  check
	}{
		{"v_lights", nil, func(w *World) bool { return w.Ship.Lights }},
		{"v_lights_off", func(w *World) { w.Ship.Lights = true }, func(w *World) bool { return !w.Ship.Lights }},
		{"v_open_all_doors", nil, func(w *World) bool { return w.Ship.DoorsOpen }},
		{"v_open_all_doors", func(w *World) { w.Ship.DoorsLocked = true }, func(w *World) bool { return !w.Ship.DoorsOpen }},
		{"v_toggle_all_doorlocks", nil, func(w *World) bool { return w.Ship.DoorsLocked }},
		{"v_toggle_landing_system", nil, func(w *World) bool { return w.Ship.Gear == telemetry.Deploying }},
		{"v_retract_landing_system", func(w *World) { w.Ship.Gear, w.Ship.Landed = telemetry.Deployed, true }, func(w *World) bool { return w.Ship.Gear == telemetry.Deployed }},
		{"v_vtol_on", nil, func(w *World) bool { return w.Ship.VTOL == telemetry.Deploying }},
		{"v_master_mode_set_scm", nil, func(w *World) bool { return w.Ship.Mode == telemetry.ModeSCM && !w.Ship.Spooled }},
		{"v_master_mode_cycle", nil, func(w *World) bool { return w.Ship.Mode == telemetry.ModeSCM }},
		{"v_power_set_off", nil, func(w *World) bool { return !w.Ship.Power.Plants && !w.Ship.Power.Engines }},
		{"v_power_toggle_shields", nil, func(w *World) bool { return !w.Ship.Power.ShieldGen && !w.Ship.Power.ShieldEmit }},
		{"v_power_set_thrusters_off", nil, func(w *World) bool { return !w.Ship.Power.Engines }},
		{"v_power_toggle_weapons", nil, func(w *World) bool { return !w.Ship.Power.Weapons }},
		{"v_flightready", func(w *World) { w.Ship.Power = Power{} }, func(w *World) bool { return w.Ship.Power.Plants && w.Ship.Power.Sensors }},
		{"v_set_guns_mode", nil, func(w *World) bool { return w.Operator == telemetry.OperatorCombat }},
		{"v_set_mining_mode", nil, func(w *World) bool { return w.Operator == telemetry.OperatorMining }},
		{"v_operator_mode_cycle_forward", nil, func(w *World) bool { return w.Operator == telemetry.OperatorCombat }},
		{"v_operator_mode_cycle_back", nil, func(w *World) bool { return w.Operator == telemetry.OperatorQuantum }},
		{"v_ifcs_toggle_gforce_safety", nil, func(w *World) bool { return !w.Ship.IFCS.GSafe }},
		{"v_ifcs_core_off", nil, func(w *World) bool { return !w.Ship.IFCS.Core }},
		{"v_ifcs_vector_decoupling_on", nil, func(w *World) bool { return !w.Ship.IFCS.Coupled }},
		{"v_ifcs_wind_compensation_toggle", nil, func(w *World) bool { return !w.Ship.IFCS.Wind }},
		{"v_ifcs_command_on", nil, func(w *World) bool { return !w.Ship.IFCS.Command }}, // not fitted
		{"v_ifcs_speed_limiter_on", nil, func(w *World) bool { return w.Ship.IFCS.Limiter }},
		{"v_ifcs_toggle_esp", nil, func(w *World) bool { return !w.Ship.IFCS.ESP }},
		{"v_light_amplification_toggle", nil, func(w *World) bool { return w.Ship.LightAmp }},
		{"v_flight_advanced_hud_on", nil, func(w *World) bool { return w.Ship.AdvHUDNav }},
		{"v_weapon_gimbals_state_toggle", nil, func(w *World) bool { return w.Ship.GimbalsLocked }},
		{"v_weapon_staggered_fire_on", nil, func(w *World) bool { return w.Ship.Staggered }},
		{"v_weapon_pip_combination_type_set_single", nil, func(w *World) bool { return w.Ship.SinglePip }},
		{"v_weapon_pip_set_lead", nil, func(w *World) bool { return !w.Ship.LagPips }},
		{"v_weapon_pip_fade_toggle", nil, func(w *World) bool { return !w.Ship.FadingPips }},
		{"v_weapon_pip_prec_line_on", nil, func(w *World) bool { return w.Ship.PrecisionLines }},
		{"v_weapon_ui_scale_toggle", nil, func(w *World) bool { return w.Ship.MagnifiedUI }},
		{"v_toggle_qdrive_engagement", nil, func(w *World) bool { return w.Ship.Q.State == telemetry.QuantumAligning }},
		{"v_toggle_qdrive_engagement", func(w *World) { w.Ship.Q.State = telemetry.QuantumAligning }, func(w *World) bool { return w.Ship.Q.State == telemetry.QuantumIdle }},
		{"v_toggle_qdrive_engagement", func(w *World) { w.Ship.Landed = true }, func(w *World) bool { return w.Ship.Q.State == telemetry.QuantumIdle }},
		{"v_enter_remote_turret_2", nil, func(w *World) bool { return w.Role == telemetry.Gunner && w.SeatName == "Remote Turret 2" }},
		{"v_emergency_exit", nil, func(w *World) bool { return w.Locomotion == telemetry.OnFoot }},
		{"v_eject", func(w *World) { w.Ship.NearPlanet = false }, func(w *World) bool { return w.Locomotion == telemetry.EVA }},
	}
	s, _ := NewSim("idle")
	for _, tc := range cases {
		fresh(s)
		if tc.prep != nil {
			s.Set(tc.prep)
		}
		if st, msg := s.Trigger(tc.action, 0); st != telemetry.TriggerOK {
			t.Errorf("%s: %v %s", tc.action, st, msg)
			continue
		}
		w := s.Snapshot()
		if !tc.after(&w) {
			t.Errorf("%s did not change the world as expected", tc.action)
		}
	}
}

func TestHoldsAndQuantumEngage(t *testing.T) {
	s, _ := NewSim("idle")
	fresh(s)
	s.Set(func(w *World) { w.Ship.Q.State, w.Ship.Q.Spool, w.Ship.Q.Cal = telemetry.QuantumAligning, 1, 1 })
	if st, _ := s.Trigger("v_toggle_qdrive_engagement", 1500); st != telemetry.TriggerOK {
		t.Fatal(st)
	}
	if s.Snapshot().Ship.Q.State != telemetry.QuantumTraveling {
		t.Fatal("a long hold of the quantum key should engage")
	}
	if st, _ := s.Trigger("v_toggle_qdrive_engagement", 0); st != telemetry.TriggerRateLimited {
		t.Fatalf("press during the hold: %v", st)
	}
	before := s.Snapshot().Ship.SpeedLimit
	s.Trigger("v_ifcs_speed_limiter_up", 1000)
	if got := s.Snapshot().Ship.SpeedLimit; got != before+100 {
		t.Fatalf("speed limit %v -> %v", before, got)
	}
	if st, _ := s.Trigger("v_lights", 100); st != telemetry.TriggerHoldNotAllowed {
		t.Fatal(st)
	}
}

func TestGearTransitionTakesItsTime(t *testing.T) {
	s, _ := NewSim("idle")
	fresh(s)
	s.Trigger("v_deploy_landing_system", 0)
	run(s, 2*time.Second, nil)
	if g := s.Snapshot().Ship.Gear; g != telemetry.Deploying {
		t.Fatalf("after 2 s: %v", g)
	}
	run(s, 600*time.Millisecond, nil)
	if g := s.Snapshot().Ship.Gear; g != telemetry.Deployed {
		t.Fatalf("after 2.6 s: %v", g)
	}
}

func TestMapsAndFilters(t *testing.T) {
	s, _ := NewSim("idle")
	fresh(s)
	s.Set(func(w *World) { w.Role = telemetry.Gunner })
	if st, _ := s.Trigger("v_toggle_landing_system", 0); st != telemetry.TriggerMapInactive {
		t.Fatalf("gear from a turret: %v", st)
	}
	if st, _ := s.Trigger("v_weapon_staggered_fire_toggle", 0); st != telemetry.TriggerOK {
		t.Fatalf("weapons from a turret: %v", st)
	}
	s.Set(func(w *World) { w.Dead = true })
	if st, _ := s.Trigger("mobiglas", 0); st != telemetry.TriggerFiltered {
		t.Fatalf("while dead: %v", st)
	}
}

func TestActionList(t *testing.T) {
	list := Actions()
	if len(list) != 193 {
		t.Fatalf("%d actions", len(list))
	}
	seen := map[string]bool{}
	for _, a := range list {
		if seen[a.Name] || strings.ContainsAny(a.Name, " *") || a.Category == "" {
			t.Errorf("bad entry %+v", a)
		}
		seen[a.Name] = true
	}
	for _, n := range []string{"v_invoke_ping", "foip_pushtotalk", "v_toggle_qdrive_engagement", "v_self_destruct", "v_scanning_trigger_scan"} {
		if !actionByName[n].Holdable {
			t.Errorf("%s should be holdable", n)
		}
	}
}

func TestTourSeatEvents(t *testing.T) {
	s, _ := NewSim("tour")
	count := map[telemetry.GameEventType]int{}
	run(s, time.Duration((scenarios["tour"].length+15)*float64(time.Second)), func(f *telemetry.Frame) {
		if f.Events != nil {
			for _, e := range f.Events.Events {
				count[e.Type]++
			}
		}
	})
	// Out of the ship for the walk, back in when the loop restarts.
	if count[telemetry.EventLeaveSeat] != 1 || count[telemetry.EventEnterSeat] != 1 || count[telemetry.EventRespawn] != 1 {
		t.Fatalf("events %v", count)
	}
}

func TestEmptyActionListUntilSpawned(t *testing.T) {
	srv, err := Start("127.0.0.1:0", Options{Passphrase: "pw", Scenario: "flight", Actions: true, Unspawned: true})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	c := telemetry.New(telemetry.Options{Addr: srv.Addr(), Passphrase: func() string { return "pw" }})
	list := func() int {
		t.Helper()
		l, err := c.ListActions(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return len(l)
	}
	if n := list(); n != 0 {
		t.Fatalf("%d actions before the character exists", n)
	}
	if f := srv.Sim().Frame(false); f.Actor != nil || f.Game.State != telemetry.Loading {
		t.Fatalf("unspawned frame: actor %v state %v", f.Actor, f.Game.State)
	}
	srv.Spawn()
	if n := list(); n < 100 {
		t.Fatalf("%d actions after spawning", n)
	}
	srv.SetListEmpty(true)
	if n := list(); n != 0 {
		t.Fatalf("SetListEmpty: %d", n)
	}
	if srv.ListCalls() != 3 {
		t.Fatalf("ListCalls %d", srv.ListCalls())
	}
	srv.Sim().Step(tick)
	f := srv.Sim().Frame(false)
	if f.Actor == nil || f.Events == nil || f.Events.Events[0].Type != telemetry.EventSpawn {
		t.Fatalf("spawn frame: %+v", f.Events)
	}
}
