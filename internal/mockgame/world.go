package mockgame

import (
	"math"
	"time"

	"spoolup/internal/telemetry"
)

// Place is a named location: a stable record id and the name the player sees.
type Place struct {
	ID, Name string
}

// Contract is the tracked contract. The sim bumps its revision whenever any
// field changes, as the game does.
type Contract struct {
	ID, Title, Giver string
	Objective        string // "" while no objective is visible
	Done, Total      uint32
	EndsAtUnixMs     int64 // 0 without a time limit
}

// Power is the ship's power toggles.
type Power struct {
	Plants, Engines, Weapons, Coolers, Life, Grav, Sensors, ShieldGen, ShieldEmit bool
}

// IFCS is the pilot's flight-control settings. HasWind and HasCommand say
// whether the ship has those two at all.
type IFCS struct {
	Coupled, ESP, GComp, GSafe, Cruise, Limiter, Prox, ProxLanding, Stability, Core, Wind, Command bool
	HasWind, HasCommand                                                                            bool
}

// Weapon is one gun on the ship.
type Weapon struct {
	Name     string
	InPreset bool
}

// Quantum is the quantum drive. Target is the destination picked on the star
// map; aligning needs one to calibrate.
type Quantum struct {
	State          telemetry.QuantumState
	Spool, Cal     float64 // 0..1
	Target         *Place
	TargetDistance float64 // m
	TravelTime     float64 // s a jump to Target takes
	ETA, Distance  float64 // while traveling
	cooldown       float64
}

// Ship is the vehicle the player flies. Ratios are 0..1, speeds m/s,
// altitudes m, heading degrees.
type Ship struct {
	Name, Class, Maker string
	Type               telemetry.VehicleType
	Lights             bool
	HasDoors           bool
	DoorsOpen          bool
	DoorsLocked        bool
	PortsLocked        bool

	Landed     bool
	Gear       telemetry.DeploymentState
	HasVTOL    bool
	VTOL       telemetry.DeploymentState
	gearLeft   float64
	vtolLeft   float64
	NearPlanet bool    // altitude and atmosphere only exist near a planet
	Ground     float64 // terrain elevation under the ship

	Speed, Altitude, VSpeed, Heading float64
	// The scenarios fly the ship by setting these; dynamics chase them.
	TargetSpeed, TargetAlt, TurnRate float64
	SpeedLimit                       float64

	Fuel, QFuel float64
	G, GMax     float64

	Boosting  bool
	BoostOut  float64
	BoostRes  float64
	BoostCrit bool

	Power   Power
	Shields []float64 // per face: front, back, left, right
	Hull    float64
	lastHit float64

	Mode      telemetry.MasterMode
	Spooled   bool
	spoolLeft float64

	Q    Quantum
	IFCS IFCS

	LightAmp                           bool
	AdvHUDSCM, AdvHUDNav, AdvHUDLabels bool
	CoursePrediction                   bool
	HitFlash                           float64 // seconds the hit light keeps flashing
	Missile                            bool    // a missile is locked on
	Weapons                            []Weapon
	Preset                             uint32
	PresetName                         string
	GimbalsLocked, Staggered           bool
	SinglePip, FadingPips, LagPips     bool
	PrecisionLines, MagnifiedUI        bool
	FallbackConvergence                bool
	Decoys, Noise                      uint32
	Gunfire                            float64 // recoil for force feedback, 0..1
}

// World is everything the mock game knows. Change it through Sim.Set.
type World struct {
	GameState telemetry.GameState
	MenuOpen  bool
	GameMode  string
	DebugInfo bool

	HasActor     bool
	PlayerName   string
	UEC          int64
	CrimeStat    uint32
	Locomotion   telemetry.LocomotionState
	Role         telemetry.CrewRole // only while seated
	SeatName     string
	Operator     telemetry.OperatorMode
	Dead, Downed bool

	// Vitals: the four gauges are ratios of 100; the rest in their units.
	Health, Oxygen, Hunger, Thirst float64
	BodyTemp, HeartRate            float64
	Gravity, Pressure              float64
	Intoxication                   int32
	ExtTemp, Radiation             float64
	Breathable                     bool
	// Vital targets the dynamics drift toward.
	TargetOxygen, TargetHeartRate float64

	Location     []Place // outermost first
	Jurisdiction *Place
	Armistice    bool
	Contract     *Contract

	Ship Ship

	events []telemetry.GameEventType
}

// Seated reports whether the player is in the ship's pilot seat or a turret.
func (w *World) Seated() bool { return w.Locomotion == telemetry.Seated }

// Event queues a game event for the next frame.
func (w *World) Event(e telemetry.GameEventType) { w.events = append(w.events, e) }

// Sit puts the player in the pilot seat.
func (w *World) Sit() {
	if w.Locomotion != telemetry.Seated {
		w.Event(telemetry.EventEnterSeat)
	}
	w.Locomotion = telemetry.Seated
	w.Role = telemetry.Pilot
	w.SeatName = "Pilot Seat"
	if w.Operator == telemetry.OperatorUnspecified {
		w.Operator = telemetry.OperatorFlight
	}
}

// Stand takes the player out of the seat, on foot or floating.
func (w *World) Stand(eva bool) {
	if w.Locomotion == telemetry.Seated {
		w.Event(telemetry.EventLeaveSeat)
	}
	w.Locomotion = telemetry.OnFoot
	if eva {
		w.Locomotion = telemetry.EVA
	}
	w.Role = telemetry.CrewRoleUnspecified
	w.SeatName = ""
	w.Operator = telemetry.OperatorUnspecified
}

// Places of the Stanton system the scenarios use.
var (
	stanton    = Place{"Stanton", "Stanton"}
	arccorp    = Place{"Stanton3", "ArcCorp"}
	area18     = Place{"Stanton3_Area18", "Area18"}
	riker      = Place{"Stanton3_Area18_Spaceport", "Riker Memorial Spaceport"}
	baijini    = Place{"Stanton3_L1_Station", "Baijini Point"}
	crusader   = Place{"Stanton2", "Crusader"}
	yela       = Place{"Stanton2c", "Yela"}
	grimhex    = Place{"Stanton2c_Asteroid_Station", "GrimHEX"}
	microtech  = Place{"Stanton4", "microTech"}
	newBab     = Place{"Stanton4_NewBabbage", "New Babbage"}
	jArcCorp   = Place{"Jurisdiction_ArcCorp", "ArcCorp"}
	jCrusader  = Place{"Jurisdiction_Crusader", "Crusader Industries"}
	jMicroTech = Place{"Jurisdiction_microTech", "microTech"}
	jUEE       = Place{"Jurisdiction_UEE", "United Empire of Earth"}
)

func newShip() Ship {
	return Ship{
		Name: "Drake Cutlass Black", Class: "DRAK_Cutlass_Black", Maker: "Drake Interplanetary",
		Type: telemetry.Spaceship, HasDoors: true, HasVTOL: true,
		Landed: true, Gear: telemetry.Deployed, VTOL: telemetry.Retracted,
		NearPlanet: true, Ground: 120, Altitude: 120, Heading: 87,
		SpeedLimit: 220,
		Fuel:       0.96, QFuel: 0.88, G: 1, GMax: 1,
		BoostRes: 1,
		Power: Power{Plants: true, Engines: true, Weapons: true, Coolers: true, Life: true, Grav: true,
			Sensors: true, ShieldGen: true, ShieldEmit: true},
		Shields: []float64{1, 1, 1, 1}, Hull: 1,
		Mode: telemetry.ModeNav, Spooled: true,
		Q: Quantum{State: telemetry.QuantumIdle},
		IFCS: IFCS{Coupled: true, ESP: true, GComp: true, GSafe: true, Prox: true, ProxLanding: true,
			Stability: true, Core: true, Wind: true, HasWind: true},
		AdvHUDSCM: true, AdvHUDLabels: true, CoursePrediction: true,
		Weapons: []Weapon{
			{"CF-337 Panther Repeater", true}, {"CF-337 Panther Repeater", true},
			{"CF-227 Badger Repeater", true}, {"CF-227 Badger Repeater", true},
			{"M4A Laser Cannon", false}, {"M4A Laser Cannon", false},
		},
		PresetName: "All Repeaters",
		LagPips:    true, FadingPips: true, FallbackConvergence: true,
		Decoys: 24, Noise: 12,
	}
}

// newWorld is the starting point of every scenario: seated in a Cutlass on
// a landing pad at Area18, inside the armistice zone.
func newWorld() World {
	w := World{
		GameState: telemetry.InGame, GameMode: "SC_Default", DebugInfo: true,
		HasActor: true, PlayerName: "Mock_Citizen", UEC: 1_284_350,
		Health: 1, Oxygen: 1, Hunger: 0.82, Thirst: 0.74, BodyTemp: 36.9, HeartRate: 72,
		TargetOxygen: 1, TargetHeartRate: 72,
		Gravity: 1, Pressure: 1, ExtTemp: 21, Breathable: true,
		Ship: newShip(),
	}
	w.atArea18()
	w.Sit()
	w.events = nil
	return w
}

func (w *World) atArea18() {
	w.Location = []Place{stanton, arccorp, area18, riker}
	j := jArcCorp
	w.Jurisdiction = &j
	w.Armistice = true
	w.Ship.NearPlanet = true
	w.Ship.Ground = 120
	t := baijini
	w.Ship.Q.Target = &t
	w.Ship.Q.TargetDistance = 2.95e8
	w.Ship.Q.TravelTime = 18
}

// frameOptions are the parts of a frame that depend on more than the world.
type frameOptions struct {
	seq      uint64
	gameTime time.Time
	details  bool // send the contract details (a new revision for this client)
	rev      uint32
	events   []telemetry.GameEventType
	debug    *telemetry.GameDebugInfo
}

func f32(v float64) *float32 { f := float32(v); return &f }

func gauge(cur, max float64) *telemetry.Gauge {
	return &telemetry.Gauge{Current: float32(cur), Max: float32(max)}
}

func avail(fitted, on, core bool) *telemetry.Availability {
	// Enabled is the switch, Active whether it is in effect (see Availability.Tri).
	return &telemetry.Availability{Enabled: fitted && on, Active: fitted && on && core}
}

func deploy(s telemetry.DeploymentState) *telemetry.DeploymentState { return &s }

// buildFrame turns the world into a TelemetryStreamResponse.
func buildFrame(w *World, o frameOptions) *telemetry.Frame {
	f := &telemetry.Frame{
		Header: &telemetry.FrameHeader{Sequence: o.seq, GameTimeUnixMs: o.gameTime.UnixMilli()},
		Game: &telemetry.GameFrame{State: w.GameState, MenuOpen: w.MenuOpen, GameMode: w.GameMode,
			Debug: o.debug},
	}
	if !w.DebugInfo {
		f.Game.Debug = nil
	}
	if len(o.events) > 0 {
		f.Events = &telemetry.EventsFrame{}
		for _, e := range o.events {
			f.Events.Events = append(f.Events.Events, telemetry.GameEvent{Type: e})
		}
	}
	if w.HasActor {
		f.Actor = buildActor(w, o)
	}
	if w.HasActor && w.Seated() && w.Role == telemetry.Pilot {
		f.Vehicle = &telemetry.VehicleFrame{State: buildVehicle(&w.Ship)}
		f.ForceFeedback = buildFeedback(&w.Ship)
	}
	if w.HasActor && w.Seated() && len(w.Ship.Weapons) > 0 {
		f.Weapons = buildWeapons(&w.Ship)
	}
	if w.HasActor && w.Seated() && w.Role == telemetry.Gunner {
		f.Turret = &telemetry.TurretFrame{LightAmplification: w.Ship.LightAmp}
	}
	return f
}

func buildActor(w *World, o frameOptions) *telemetry.ActorFrame {
	a := &telemetry.ActorFrame{
		Vitals: &telemetry.ActorVitals{
			Health:            gauge(100*w.Health, 100),
			Oxygen:            gauge(100*w.Oxygen, 100),
			Hunger:            gauge(100*w.Hunger, 100),
			Thirst:            gauge(100*w.Thirst, 100),
			BodyTemperature:   gauge(w.BodyTemp, 40),
			HeartRate:         float32(w.HeartRate),
			Gravity:           float32(w.Gravity),
			Pressure:          float32(w.Pressure),
			IntoxicationLevel: w.Intoxication,
		},
		State: &telemetry.ActorState{
			Locomotion: w.Locomotion,
			UECBalance: w.UEC,
			CrimeStat:  w.CrimeStat,
			PlayerName: w.PlayerName,
		},
		Environment: &telemetry.ActorEnvironment{
			ExternalTemperature:  float32(w.ExtTemp),
			AmbientRadiationRate: float32(w.Radiation),
			BreathableAtmosphere: w.Breathable,
		},
	}
	st := a.State
	if w.Seated() {
		st.CrewRole = w.Role
		st.SeatName = w.SeatName
		op := w.Operator
		st.OperatorMode = &op
	}
	if len(w.Location) > 0 {
		loc := &telemetry.ActorLocation{Armistice: w.Armistice}
		for _, p := range w.Location {
			loc.Hierarchy = append(loc.Hierarchy, telemetry.LocationName{ID: p.ID, DisplayName: p.Name})
		}
		if w.Jurisdiction != nil {
			loc.Jurisdiction = &telemetry.LocationName{ID: w.Jurisdiction.ID, DisplayName: w.Jurisdiction.Name}
		}
		st.Location = loc
	}
	if c := w.Contract; c != nil {
		ac := &telemetry.ActorContract{Revision: o.rev}
		if o.details {
			d := &telemetry.ContractDetails{ContractID: c.ID, Title: c.Title, GiverName: c.Giver,
				ObjectivesCompleted: c.Done, ObjectivesTotal: c.Total}
			if c.Objective != "" {
				d.CurrentObjective = &telemetry.ContractObjective{Text: c.Objective}
			}
			if c.EndsAtUnixMs != 0 {
				ends := c.EndsAtUnixMs
				d.EndsAtUnixMs = &ends
			}
			ac.Details = d
		}
		st.TrackedContract = ac
	}
	return a
}

func buildVehicle(s *Ship) *telemetry.VehicleState {
	v := &telemetry.VehicleState{
		Name: s.Name, ClassName: s.Class, Manufacturer: s.Maker, Type: s.Type, Lights: s.Lights,
		Health: f32(s.Hull),
	}
	if s.HasDoors {
		d := &telemetry.VehicleDoorState{Open: telemetry.DoorClosed, Lock: telemetry.DoorUnlocked}
		if s.DoorsOpen {
			d.Open = telemetry.DoorOpened
		}
		if s.DoorsLocked {
			d.Lock = telemetry.DoorLocked
		}
		v.Doors = d
	}
	v.Annunciators = annunciators(s)

	fs := &telemetry.VehicleFlightState{Landed: s.Landed, Gear: deploy(s.Gear)}
	if s.HasVTOL {
		fs.VTOL = deploy(s.VTOL)
	}
	c := s.IFCS
	core := c.Core
	settings := &telemetry.VehicleFlightSettings{
		Coupled:                avail(true, c.Coupled, core),
		ESP:                    avail(true, c.ESP, core),
		GravityCompensation:    avail(true, c.GComp, core),
		GSafe:                  avail(true, c.GSafe && !(s.Boosting), core),
		CruiseMode:             avail(true, c.Cruise, core),
		SpeedLimiter:           avail(true, c.Limiter, core),
		ProximityAssist:        avail(true, c.Prox, core),
		ProximityAssistLanding: avail(true, c.ProxLanding, core),
		Stability:              avail(true, c.Stability, core),
		Core:                   avail(true, c.Core, true),
		WindCompensation:       avail(c.HasWind, c.Wind, core),
		CommandBehavior:        avail(c.HasCommand, c.Command, core),
		SpacebrakeEnablesBoost: true,
		AdvancedHUDSCM:         s.AdvHUDSCM,
		AdvancedHUDNav:         s.AdvHUDNav,
		AdvancedHUDLabels:      s.AdvHUDLabels,
		CoursePrediction:       s.CoursePrediction,
		GSafeDisabledByBoost:   true,
		LightAmplification:     s.LightAmp,
	}
	inst := &telemetry.VehicleFlightInstruments{
		Speed:         float32(s.Speed),
		HydrogenFuel:  float32(s.Fuel),
		QuantumFuel:   f32(s.QFuel),
		GMeter:        gauge(s.G, s.GMax),
		Boost:         &telemetry.VehicleThrusterBoost{Engaged: s.Boosting, Output: float32(s.BoostOut), Reserves: float32(s.BoostRes), Critical: s.BoostCrit},
		RadarAltitude: float32(math.Max(0, s.Altitude-s.Ground)),
		VerticalSpeed: float32(s.VSpeed),
		Heading:       float32(s.Heading),
	}
	if s.NearPlanet {
		inst.Altitude = f32(s.Altitude)
		inst.AtmosphericDensity = float32(1.225 * math.Exp(-s.Altitude/8500))
	} else {
		inst.RadarAltitude = 0
	}
	v.Flight = &telemetry.VehicleFlight{State: fs, Settings: settings, Instruments: inst}

	p := s.Power
	v.Power = &telemetry.VehiclePowerState{Powerplants: p.Plants, Engines: p.Engines, Weapons: p.Weapons,
		Coolers: p.Coolers, LifeSupport: p.Life, GravityGenerators: p.Grav, Sensors: p.Sensors,
		ShieldGenerators: p.ShieldGen, ShieldEmitters: p.ShieldEmit}

	if len(s.Shields) > 0 {
		sh := &telemetry.VehicleShields{}
		var sum float64
		for _, f := range s.Shields {
			sh.Faces = append(sh.Faces, float32(f))
			sum += f
		}
		sh.Level = float32(sum / float64(len(s.Shields)))
		v.Shields = sh
	}
	v.MasterMode = &telemetry.VehicleMasterModeState{Mode: s.Mode, Spooled: s.Spooled}

	q := &telemetry.VehicleQuantumTravel{State: s.Q.State, SpoolRatio: float32(s.Q.Spool), CalibrationRatio: float32(s.Q.Cal)}
	if (s.Q.State == telemetry.QuantumAligning || s.Q.State == telemetry.QuantumTraveling) && s.Q.Target != nil {
		q.Destination = &telemetry.LocationName{ID: s.Q.Target.ID, DisplayName: s.Q.Target.Name}
	}
	if s.Q.State == telemetry.QuantumTraveling {
		q.ETASeconds = f32(s.Q.ETA)
		d := s.Q.Distance
		q.RemainingDistanceM = &d
	}
	v.QuantumTravel = q
	return v
}

func annunciators(s *Ship) *telemetry.VehicleAnnunciator {
	on := func(powered bool) telemetry.AnnunciatorState {
		if powered && s.Power.Plants {
			return telemetry.AnnNominal
		}
		return telemetry.AnnOff
	}
	a := &telemetry.VehicleAnnunciator{
		Pwr:  on(true),
		Wpn:  on(s.Power.Weapons),
		Thr:  on(s.Power.Engines),
		Shld: on(s.Power.ShieldGen && s.Power.ShieldEmit),
		Cool: on(s.Power.Coolers),
		Qdrv: on(s.Q.State != telemetry.QuantumOff),
		Radr: on(s.Power.Sensors),
		Prox: telemetry.AnnNominal,
		Hit:  telemetry.AnnNominal,
		Misl: telemetry.AnnNominal,
	}
	if s.Hull < 0.5 && s.Power.Plants {
		a.Pwr = telemetry.AnnMinorOn
	}
	if s.BoostCrit && a.Thr == telemetry.AnnNominal {
		a.Thr = telemetry.AnnMinorFlashing
	}
	if a.Shld == telemetry.AnnNominal && len(s.Shields) > 0 {
		low := 1.0
		for _, f := range s.Shields {
			low = math.Min(low, f)
		}
		switch {
		case low < 0.15:
			a.Shld = telemetry.AnnMajorOn
		case low < 0.5:
			a.Shld = telemetry.AnnMinorOn
		}
	}
	if a.Qdrv == telemetry.AnnNominal && s.Q.State == telemetry.QuantumCooldown {
		a.Qdrv = telemetry.AnnMinorOn
	}
	if !s.Landed && s.NearPlanet && s.Altitude-s.Ground < 25 && s.Speed > 40 {
		a.Prox = telemetry.AnnMajorFlashing
	}
	if s.HitFlash > 0 {
		a.Hit = telemetry.AnnMajorFlashing
	}
	if s.Missile {
		a.Misl = telemetry.AnnMajorFlashing
	}
	return a
}

func buildWeapons(s *Ship) *telemetry.WeaponsFrame {
	wf := &telemetry.WeaponsFrame{
		Settings: &telemetry.WeaponsSettings{
			FallbackConvergenceDistance: s.FallbackConvergence,
			MagnifiedUI:                 s.MagnifiedUI,
			PrecisionLines:              s.PrecisionLines,
			StaggeredFire:               s.Staggered,
			LagPips:                     s.LagPips,
			SinglePips:                  s.SinglePip,
			FadingPips:                  s.FadingPips,
			GimbalsLocked:               s.GimbalsLocked,
		},
		PresetIndex: s.Preset,
		PresetName:  s.PresetName,
	}
	powered := s.Power.Plants && s.Power.Weapons
	ready := powered && s.Mode == telemetry.ModeSCM && s.Spooled
	for _, gun := range s.Weapons {
		wf.Weapons = append(wf.Weapons, telemetry.WeaponState{Name: gun.Name, Powered: powered, Ready: ready, InPreset: gun.InPreset})
	}
	wf.Countermeasures = []telemetry.Countermeasures{
		{Type: telemetry.Decoy, Amount: s.Decoys},
		{Type: telemetry.Noise, Amount: s.Noise},
	}
	return wf
}

func buildFeedback(s *Ship) *telemetry.ForceFeedbackFrame {
	load := float32(math.Min(1, s.Speed/1200))
	shake := float32(0)
	if s.G > 5 || s.BoostCrit {
		shake = float32(math.Min(1, (s.G-4)/4))
		if s.BoostCrit && shake < 0.3 {
			shake = 0.3
		}
	}
	axis := func(r float32) *telemetry.AxisFeedback {
		return &telemetry.AxisFeedback{Resistance: r, Damping: r * 0.6}
	}
	return &telemetry.ForceFeedbackFrame{
		Angular:     &telemetry.FeedbackAxes{X: axis(0.2 + 0.6*load), Y: axis(0.15 + 0.5*load), Z: axis(0.2 + 0.4*load)},
		Linear:      &telemetry.FeedbackAxes{X: axis(0.1), Y: axis(0.1 + 0.3*load), Z: axis(0.1)},
		Gunfire:     float32(s.Gunfire),
		StickShaker: shake,
	}
}
