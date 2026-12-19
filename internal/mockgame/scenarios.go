package mockgame

import (
	"math"
	"sort"
	"time"

	"spoolup/internal/telemetry"
)

// A script is a scenario: cues that change the world at set times in a loop.
// Between cues the world runs on its own (and the player's presses stick).
type script struct {
	name   string
	length float64 // seconds; the loop restarts after this
	cues   []cue
}

type cue struct {
	at float64
	do func(s *Sim)
}

// Scenarios lists the scenario names.
func Scenarios() []string {
	var names []string
	for n := range scenarios {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

var scenarios = map[string]*script{
	"idle":   idleScript(math.Inf(1)),
	"flight": flightScript(),
	"combat": combatScript(),
	"onfoot": onFootScript(),
	"haul":   haulScript(),
	"tour":   join("tour", idleScript(10), flightScript(), combatScript(), onFootScript()),
}

// join plays scripts one after another as one loop.
func join(name string, parts ...*script) *script {
	out := &script{name: name}
	for _, p := range parts {
		for _, c := range p.cues {
			out.cues = append(out.cues, cue{out.length + c.at, c.do})
		}
		out.length += p.length
	}
	return out
}

// reset puts the world back to the start of a scenario, seated or on foot,
// keeping the clock and announcing a change of seat the way the game would
// (but not on the very first start, when the player has just spawned).
func (s *Sim) reset(onFoot bool) {
	had, wasSeated := s.w.HasActor, s.w.Seated()
	events := s.w.events
	s.w = newWorld()
	if onFoot {
		s.w.Stand(false)
	}
	s.w.events = events
	switch {
	case !had:
	case wasSeated && onFoot:
		s.w.Event(telemetry.EventLeaveSeat)
	case !wasSeated && !onFoot:
		s.w.Event(telemetry.EventEnterSeat)
	}
}

// A destination is where a quantum jump ends.
type destination struct {
	path      []Place
	juris     *Place
	armistice bool
	planet    bool
	ground    float64
}

func (d destination) apply(w *World) {
	w.Location = append([]Place(nil), d.path...)
	w.Jurisdiction = ptr(*d.juris)
	w.Armistice = d.armistice
	w.Ship.NearPlanet = d.planet
	w.Ship.Ground = d.ground
}

var destinations = map[string]destination{
	baijini.ID: {path: []Place{stanton, arccorp, baijini}, juris: &jArcCorp, armistice: true},
	grimhex.ID: {path: []Place{stanton, crusader, yela, grimhex}, juris: &jCrusader, armistice: true},
	newBab.ID:  {path: []Place{stanton, microtech, newBab}, juris: &jMicroTech, planet: true, ground: 1200},
}

func idleScript(length float64) *script {
	return &script{name: "idle", length: length, cues: []cue{
		{0, func(s *Sim) { s.reset(false) }},
	}}
}

// flightScript: take off from Area18, climb out of the armistice zone, jump
// to Baijini Point and land there, delivering a cargo contract.
func flightScript() *script {
	return &script{name: "flight", length: 80, cues: []cue{
		{0, func(s *Sim) {
			s.reset(false)
			s.w.Contract = &Contract{ID: "Covalex_Delivery_Local", Title: "Covalex: Local Delivery", Giver: "Covalex Shipping",
				Objective: "Collect 4 SCU at Riker Memorial Spaceport", Total: 2,
				EndsAtUnixMs: s.gameTime().Add(45 * time.Minute).UnixMilli()}
		}},
		{2, func(s *Sim) { s.w.Ship.Lights = true }},
		{3, func(s *Sim) {
			c := *s.w.Contract
			c.Done, c.Objective = 1, "Deliver 4 SCU to Baijini Point"
			s.w.Contract = &c
		}},
		{5, func(s *Sim) {
			sh := &s.w.Ship
			sh.Landed = false
			sh.TargetAlt, sh.TargetSpeed = sh.Ground+30, 4
		}},
		{8, func(s *Sim) { s.setGear(false) }},
		{10, func(s *Sim) {
			sh := &s.w.Ship
			sh.TargetSpeed, sh.TargetAlt, sh.TurnRate = 160, 1500, 4
		}},
		{16, func(s *Sim) {
			sh := &s.w.Ship
			sh.TurnRate, sh.TargetSpeed, sh.TargetAlt = 0, 900, 30000
			sh.Boosting = true
		}},
		{21, func(s *Sim) { s.w.Ship.Boosting = false }},
		{24, func(s *Sim) {
			s.w.Armistice = false
			s.w.Location = []Place{stanton, arccorp}
		}},
		{30, func(s *Sim) {
			sh := &s.w.Ship
			sh.NearPlanet, sh.TargetSpeed = false, 1100
			s.w.Operator = telemetry.OperatorQuantum
		}},
		{32, func(s *Sim) { s.startAlign() }},
		{39, func(s *Sim) { s.engage() }},
		// The jump takes 18 s; arrive() moves us to Baijini Point.
		{59, func(s *Sim) {
			s.w.Operator = telemetry.OperatorFlight
			s.w.Ship.TargetSpeed = 60
		}},
		{64, func(s *Sim) {
			s.setGear(true)
			s.w.Ship.TargetSpeed = 8
		}},
		{70, func(s *Sim) {
			sh := &s.w.Ship
			sh.Landed, sh.TargetSpeed = true, 0
			sh.Lights = false
		}},
		{72, func(s *Sim) {
			if s.w.Contract != nil {
				c := *s.w.Contract
				c.Done, c.Objective = 2, ""
				s.w.Contract = &c
			}
		}},
		{75, func(s *Sim) {
			s.w.Contract = nil
			s.w.UEC += 18_500
		}},
	}}
}

// combatScript: a dogfight near Yela, outside any armistice zone.
func combatScript() *script {
	hits := func(n int) func(s *Sim) {
		return func(s *Sim) {
			for i := 0; i < n; i++ {
				s.hit(-1, 0.12+0.1*s.rng.Float64())
			}
			s.w.Ship.Gunfire = 0.9
		}
	}
	return &script{name: "combat", length: 45, cues: []cue{
		{0, func(s *Sim) {
			s.reset(false)
			w := &s.w
			w.Location = []Place{stanton, crusader, yela}
			w.Jurisdiction = ptr(jCrusader)
			w.Armistice = false
			w.Operator = telemetry.OperatorCombat
			sh := &w.Ship
			sh.Landed, sh.Gear, sh.NearPlanet = false, telemetry.Retracted, false
			sh.Mode, sh.Spooled = telemetry.ModeSCM, true
			sh.Speed, sh.TargetSpeed, sh.TurnRate = 180, 190, 9
			sh.Lights = false
			t := grimhex
			sh.Q.Target, sh.Q.TargetDistance, sh.Q.TravelTime = &t, 4.1e7, 12
			w.TargetHeartRate = 105
		}},
		{3, hits(2)},
		{4, hits(1)},
		{7, func(s *Sim) { s.w.Ship.Gunfire = 1 }},
		{9, hits(3)},
		{13, func(s *Sim) { s.w.Ship.Missile = true; s.w.TargetHeartRate = 130 }},
		{15, func(s *Sim) { sh := &s.w.Ship; sh.Decoys = sub(sh.Decoys, 2) }},
		{16, func(s *Sim) { sh := &s.w.Ship; sh.Decoys = sub(sh.Decoys, 2); sh.Noise = sub(sh.Noise, 1) }},
		{18, func(s *Sim) { s.w.Ship.Missile = false }},
		{20, func(s *Sim) {
			sh := &s.w.Ship
			sh.Boosting, sh.TurnRate, sh.TargetSpeed = true, 25, 280
		}},
		{31, func(s *Sim) { s.w.Ship.Boosting = false }},
		{33, func(s *Sim) {
			// A heavy volley on the nose: the front face collapses and the hull takes the rest.
			for i := 0; i < 4; i++ {
				s.hit(0, 0.35)
			}
			s.w.Ship.Gunfire = 1
		}},
		{38, func(s *Sim) {
			sh := &s.w.Ship
			sh.TurnRate, sh.TargetSpeed = 2, 150
			s.w.TargetHeartRate = 85
		}},
	}}
}

func sub(v, n uint32) uint32 {
	if v < n {
		return 0
	}
	return v - n
}

// onFootScript: walking in Area18, a spacewalk with a low-oxygen scare, then
// a fight that ends at the clinic.
func onFootScript() *script {
	return &script{name: "onfoot", length: 55, cues: []cue{
		{0, func(s *Sim) {
			s.reset(true)
			w := &s.w
			w.Location = []Place{stanton, arccorp, area18}
			w.TargetHeartRate = 76
			w.Contract = &Contract{ID: "Hurston_Investigation", Title: "Missing Person: Jaxon Reed", Giver: "Hurston Security",
				Objective: "Find the last known location of Jaxon Reed", Total: 3,
				EndsAtUnixMs: s.gameTime().Add(30 * time.Minute).UnixMilli()}
		}},
		{4, func(s *Sim) { s.w.TargetHeartRate = 98 }},
		{12, func(s *Sim) {
			w := &s.w
			w.Stand(true)
			w.Location = []Place{stanton, arccorp}
			w.Jurisdiction = ptr(jUEE)
			w.Armistice = false
			w.Gravity, w.Pressure, w.Breathable, w.ExtTemp = 0, 0, false, -235
			w.Radiation = 0.08
			w.TargetHeartRate = 88
			c := *w.Contract
			c.Done, c.Objective = 1, "Search the derelict for clues"
			w.Contract = &c
		}},
		{20, func(s *Sim) { s.w.TargetOxygen = 0.18 }},
		{33, func(s *Sim) {
			w := &s.w
			w.TargetOxygen = 1
			w.Stand(false)
			w.Gravity, w.Pressure, w.Breathable, w.ExtTemp, w.Radiation = 1, 1, true, 19, 0
			w.TargetHeartRate = 90
			c := *w.Contract
			c.Done, c.Objective = 2, "Eliminate the hostiles"
			w.Contract = &c
		}},
		{38, func(s *Sim) { s.w.Health, s.w.TargetHeartRate = 0.55, 140 }},
		{40, func(s *Sim) { s.w.Health = 0.3 }},
		{42, func(s *Sim) {
			s.w.Health, s.w.Downed = 0.08, true
			s.w.Event(telemetry.EventDowned)
		}},
		{46, func(s *Sim) {
			s.w.Health, s.w.Downed, s.w.Dead = 0, false, true
			s.w.Event(telemetry.EventDead)
		}},
		{50, func(s *Sim) {
			w := &s.w
			w.Dead, w.Health, w.Oxygen, w.TargetHeartRate = false, 1, 1, 74
			w.Hunger, w.Thirst = 0.6, 0.55
			w.Location = []Place{stanton, arccorp, area18, {"Stanton3_Area18_Clinic", "Area18 Medical Clinic"}}
			w.Jurisdiction = ptr(jArcCorp)
			w.Armistice = true
			w.Contract = nil
			w.Event(telemetry.EventRespawn)
		}},
	}}
}

func ptr(p Place) *Place { return &p }
