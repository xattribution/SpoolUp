package mockgame

import (
	"fmt"
	"math"
	"math/rand"
	"sync"
	"time"

	"spoolup/internal/telemetry"
)

const (
	gearTime    = 2.5 // s for the landing gear to go up or down
	vtolTime    = 1.5
	navSpool    = 3.0 // s to spool into NAV
	scmSpool    = 2.0
	qSpoolTime  = 4.0 // s for the quantum drive to spool
	qCalTime    = 3.0 // s to calibrate once the spool passes 30 %
	qCooldown   = 5.0
	rateLimit   = 200 * time.Millisecond
	maxHold     = 10 * time.Second
	minQHoldMs  = 500 // a shorter hold of the quantum key is a tap
	shieldDelay = 4.0 // s after a hit before shields regenerate
)

// Sim is the mock game's world and its clock. Every method is safe to call
// from any goroutine.
type Sim struct {
	mu      sync.Mutex
	w       World
	rng     *rand.Rand
	sc      *script
	t       float64 // seconds into the scenario's loop
	cue     int     // next cue of the scenario
	elapsed float64 // simulated seconds since the start
	start   time.Time
	seq     uint64
	paused  bool

	frameEvents []telemetry.GameEventType

	rev          uint32
	lastContract *Contract

	debug    telemetry.GameDebugInfo
	debugAge float64

	lastPress map[string]time.Time
	holdUntil map[string]time.Time

	// the haul scenario: its Game.log, its loop count (new mission ids each
	// loop) and when the loop started (deadlines count from there)
	glog      *gameLog
	loops     int
	haulStart time.Time
}

// NewSim starts a simulation of the named scenario (see Scenarios); "" is idle.
func NewSim(scenario string) (*Sim, error) {
	s := &Sim{
		rng:       rand.New(rand.NewSource(3)),
		start:     time.Now(),
		lastPress: map[string]time.Time{},
		holdUntil: map[string]time.Time{},
	}
	if err := s.SetScenario(scenario); err != nil {
		return nil, err
	}
	s.w.events = append([]telemetry.GameEventType{telemetry.EventSpawn}, s.w.events...)
	s.refreshDebug()
	return s, nil
}

// SetScenario restarts the world with another scenario.
func (s *Sim) SetScenario(name string) error {
	if name == "" {
		name = "idle"
	}
	sc, ok := scenarios[name]
	if !ok {
		return fmt.Errorf("mockgame: no scenario %q (have %v)", name, Scenarios())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sc = sc
	s.t, s.cue = 0, 0
	s.runCues()
	return nil
}

// Scenario is the name of the running scenario.
func (s *Sim) Scenario() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sc.name
}

// Set changes the world. fn runs with the sim locked; don't keep w.
func (s *Sim) Set(fn func(w *World)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.w)
}

// Snapshot returns a copy of the world.
func (s *Sim) Snapshot() World {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.w
	w.Location = append([]Place(nil), w.Location...)
	w.Ship.Shields = append([]float64(nil), w.Ship.Shields...)
	w.Ship.Weapons = append([]Weapon(nil), w.Ship.Weapons...)
	w.events = nil
	return w
}

// Pause stops the clock: frames keep going out, but as the same frame with
// the same sequence number, as a stalled game would send them.
func (s *Sim) Pause(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paused = on
}

// Paused reports whether the clock is stopped.
func (s *Sim) Paused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused
}

// Hit lands one hit on the ship: a shield face drops, the hull takes what
// the shield can't, and the hit light flashes.
func (s *Sim) Hit() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hit(-1, 0.18+0.17*s.rng.Float64())
}

// Missile turns the missile warning on or off.
func (s *Sim) Missile(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.w.Ship.Missile = on
}

// Seq is the sequence number of the current frame.
func (s *Sim) Seq() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seq
}

// Step advances the world by dt and builds a new frame, unless paused.
func (s *Sim) Step(dt time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.paused {
		return
	}
	s.step(dt.Seconds())
}

// Frame builds the current frame. withDetails includes the tracked
// contract's details, as the game does once per revision for each client.
func (s *Sim) Frame(withDetails bool) *telemetry.Frame {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.frame(withDetails)
}

func (s *Sim) frame(withDetails bool) *telemetry.Frame {
	debug := s.debug
	return buildFrame(&s.w, frameOptions{
		seq:      s.seq,
		gameTime: s.gameTime(),
		details:  withDetails,
		rev:      s.rev,
		events:   s.frameEvents,
		debug:    &debug,
	})
}

func (s *Sim) gameTime() time.Time {
	return s.start.Add(time.Duration(s.elapsed * float64(time.Second)))
}

func (s *Sim) runCues() {
	for s.cue < len(s.sc.cues) && s.sc.cues[s.cue].at <= s.t {
		s.sc.cues[s.cue].do(s)
		s.cue++
	}
}

func (s *Sim) step(dt float64) {
	s.elapsed += dt
	s.t += dt
	if s.t >= s.sc.length {
		s.t -= s.sc.length
		s.cue = 0
	}
	s.runCues()
	s.dynamics(dt)

	s.seq++
	s.frameEvents = s.w.events
	s.w.events = nil

	switch c := s.w.Contract; {
	case c == nil:
		s.lastContract = nil
	case s.lastContract == nil || *c != *s.lastContract:
		s.rev++
		cp := *c
		s.lastContract = &cp
	}

	s.debugAge += dt
	if s.debugAge >= 1 {
		s.debugAge = 0
		s.refreshDebug()
	}
}

func (s *Sim) refreshDebug() {
	r := s.rng
	fps := 55 + 10*r.Float64()
	gpu := float32(11 + 4*r.Float64())
	shardID := "use1b-09-4417"
	shardName := "US East 1 · Shard 09"
	s.debug = telemetry.GameDebugInfo{
		FPS:            float32(fps),
		FrameTimeMs:    float32(1000 / fps),
		MainThreadMs:   float32(9 + 3*r.Float64()),
		RenderThreadMs: float32(8 + 3*r.Float64()),
		GPUMs:          &gpu,
		VRAM:           &telemetry.VideoMemory{UsedMB: uint32(9600 + r.Intn(400)), BudgetMB: 16384},
		Network: &telemetry.NetworkStats{PingMs: float32(38 + 17*r.Float64()), PacketLossPercent: float32(0.4 * r.Float64() * r.Float64()),
			BitsPerSecondIn: uint32(180_000 + r.Intn(140_000)), BitsPerSecondOut: uint32(40_000 + r.Intn(30_000))},
		Server: &telemetry.ServerPerformance{FPS: float32(28 + 3*r.Float64()), MinFrameTimeMs: float32(25 + 5*r.Float64()),
			MaxFrameTimeMs: float32(45 + 30*r.Float64()), HitchCount: uint32(r.Intn(3))},
		// The universe runs 930 years ahead of us.
		UniverseTimeUnixMs: s.gameTime().AddDate(930, 0, 0).UnixMilli(),
		ShardID:            &shardID,
		ShardName:          &shardName,
	}
}

func approach(v, target, rate, dt float64) float64 {
	d := target - v
	max := rate * dt
	if d > max {
		d = max
	} else if d < -max {
		d = -max
	}
	return v + d
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func advance(state *telemetry.DeploymentState, left *float64, dt float64) {
	if *state != telemetry.Deploying && *state != telemetry.Retracting {
		return
	}
	*left -= dt
	if *left > 0 {
		return
	}
	*left = 0
	if *state == telemetry.Deploying {
		*state = telemetry.Deployed
	} else {
		*state = telemetry.Retracted
	}
}

func (s *Sim) dynamics(dt float64) {
	w := &s.w
	sh := &w.Ship
	advance(&sh.Gear, &sh.gearLeft, dt)
	advance(&sh.VTOL, &sh.vtolLeft, dt)
	if !sh.Spooled {
		sh.spoolLeft -= dt
		if sh.spoolLeft <= 0 {
			sh.Spooled = true
		}
	}
	s.quantum(dt)

	prevSpeed := sh.Speed
	switch {
	case sh.Landed:
		sh.Speed, sh.VSpeed, sh.Altitude = 0, 0, sh.Ground
		sh.G = w.Gravity
	case sh.Q.State == telemetry.QuantumTraveling:
		// quantum() sets the speed.
		sh.VSpeed = 0
	default:
		target := sh.TargetSpeed
		if sh.IFCS.Limiter && sh.Mode == telemetry.ModeSCM {
			target = math.Min(target, sh.SpeedLimit)
		}
		accel := 25.0
		if sh.Mode == telemetry.ModeNav {
			accel = 70
		}
		if sh.Boosting {
			accel *= 1.8
		}
		if !(sh.Power.Plants && sh.Power.Engines) {
			target, accel = sh.Speed, 0
		}
		sh.Speed = math.Max(0, approach(sh.Speed, target, accel, dt))
		if sh.NearPlanet {
			climb := 15 + sh.Speed*0.4
			alt := approach(sh.Altitude, sh.TargetAlt, climb, dt)
			sh.VSpeed = (alt - sh.Altitude) / dt
			sh.Altitude = alt
		} else {
			sh.VSpeed = 0
		}
		sh.Heading = math.Mod(sh.Heading+sh.TurnRate*dt+360, 360)
		turnAccel := math.Abs(sh.TurnRate) * math.Pi / 180 * sh.Speed
		linAccel := math.Abs(sh.Speed-prevSpeed) / dt
		grav := 0.0
		if sh.NearPlanet {
			grav = 1
		}
		sh.G = grav + (turnAccel+linAccel)/9.81 + 0.05*s.rng.NormFloat64()
		sh.G = math.Max(0, sh.G)
	}
	sh.GMax = math.Max(sh.GMax, sh.G)

	// Boost burns reserves; when they run low it cuts out and can't come
	// back until they recover.
	if sh.Boosting && !sh.BoostCrit && !sh.Landed {
		sh.BoostOut = approach(sh.BoostOut, 1, 3, dt)
		sh.BoostRes = math.Max(0, sh.BoostRes-0.11*dt)
		if sh.BoostRes < 0.08 {
			sh.BoostCrit = true
			sh.Boosting = false
		}
	} else {
		sh.Boosting = sh.Boosting && !sh.BoostCrit && !sh.Landed
		sh.BoostOut = approach(sh.BoostOut, 0, 3, dt)
		sh.BoostRes = math.Min(1, sh.BoostRes+0.035*dt)
		if sh.BoostCrit && sh.BoostRes > 0.35 {
			sh.BoostCrit = false
		}
	}

	if !sh.Landed && sh.Power.Engines && sh.Q.State != telemetry.QuantumTraveling {
		burn := 0.0004 + 0.003*sh.BoostOut + 0.00002*math.Abs(sh.Speed-prevSpeed)/dt
		sh.Fuel = math.Max(0, sh.Fuel-burn*dt)
	}

	up := sh.Power.Plants && sh.Power.ShieldGen && sh.Power.ShieldEmit
	regen := 0.04
	if sh.Mode == telemetry.ModeSCM {
		regen = 0.07
	}
	for i := range sh.Shields {
		switch {
		case !up:
			sh.Shields[i] = math.Max(0, sh.Shields[i]-0.4*dt)
		case s.elapsed-sh.lastHit > shieldDelay:
			sh.Shields[i] = math.Min(1, sh.Shields[i]+regen*dt)
		}
	}
	sh.HitFlash = math.Max(0, sh.HitFlash-dt)
	sh.Gunfire = math.Max(0, sh.Gunfire-1.5*dt)

	// The body follows its targets; the scenarios move the targets.
	w.Oxygen = clamp01(approach(w.Oxygen, w.TargetOxygen, 0.06, dt))
	hr := w.TargetHeartRate
	if w.Oxygen < 0.35 {
		hr += 30
	}
	if w.Dead {
		hr = 0
	}
	w.HeartRate = math.Max(0, approach(w.HeartRate, hr, 8, dt)+0.3*s.rng.NormFloat64())
	w.Hunger = clamp01(w.Hunger - 0.00015*dt)
	w.Thirst = clamp01(w.Thirst - 0.00025*dt)
	bodyTarget := 36.9
	if w.ExtTemp < -100 && w.Locomotion == telemetry.EVA {
		bodyTarget = 36.4
	}
	w.BodyTemp = approach(w.BodyTemp, bodyTarget, 0.05, dt)
}

func (s *Sim) quantum(dt float64) {
	sh := &s.w.Ship
	q := &sh.Q
	if !sh.Power.Plants {
		q.State, q.Spool, q.Cal = telemetry.QuantumOff, 0, 0
		return
	}
	switch q.State {
	case telemetry.QuantumOff:
		q.State = telemetry.QuantumIdle
	case telemetry.QuantumAligning:
		q.Spool = math.Min(1, q.Spool+dt/qSpoolTime)
		if q.Target != nil && q.Spool > 0.3 {
			q.Cal = math.Min(1, q.Cal+dt/qCalTime)
		}
	case telemetry.QuantumTraveling:
		q.ETA = math.Max(0, q.ETA-dt)
		f := q.ETA / q.TravelTime // share of the trip time left
		q.Distance = q.TargetDistance * f * f * (3 - 2*f)
		sh.Speed = q.TargetDistance * 6 * f * (1 - f) / q.TravelTime
		sh.QFuel = math.Max(0, sh.QFuel-0.004*dt)
		if q.ETA <= 0 {
			s.arrive()
		}
	case telemetry.QuantumCooldown:
		q.cooldown -= dt
		if q.cooldown <= 0 {
			q.State = telemetry.QuantumIdle
		}
	}
}

// arrive ends a quantum jump at the target.
func (s *Sim) arrive() {
	w := &s.w
	sh := &w.Ship
	q := &sh.Q
	q.State, q.Spool, q.Cal, q.cooldown = telemetry.QuantumCooldown, 0, 0, qCooldown
	q.ETA, q.Distance = 0, 0
	sh.Speed, sh.TargetSpeed = 120, 120
	if q.Target != nil {
		if p, ok := destinations[q.Target.ID]; ok {
			p.apply(w)
		}
	}
	q.Target = nil
}

// startAlign is a tap of the quantum key with the drive idle: it spools only
// in NAV mode, off the ground.
func (s *Sim) startAlign() {
	sh := &s.w.Ship
	if sh.Q.State != telemetry.QuantumIdle || sh.Mode != telemetry.ModeNav || !sh.Spooled || sh.Landed {
		return
	}
	sh.Q.State, sh.Q.Spool, sh.Q.Cal = telemetry.QuantumAligning, 0, 0
}

func (s *Sim) cancelAlign() {
	q := &s.w.Ship.Q
	if q.State == telemetry.QuantumAligning {
		q.State, q.Spool, q.Cal = telemetry.QuantumIdle, 0, 0
	}
}

// engage starts the jump once spooled and calibrated.
func (s *Sim) engage() {
	q := &s.w.Ship.Q
	if q.State != telemetry.QuantumAligning || q.Spool < 1 || q.Cal < 1 || q.Target == nil {
		return
	}
	q.State = telemetry.QuantumTraveling
	q.ETA, q.Distance = q.TravelTime, q.TargetDistance
	s.w.Armistice = false
}

func (s *Sim) hit(face int, dmg float64) {
	sh := &s.w.Ship
	if len(sh.Shields) > 0 {
		if face < 0 || face >= len(sh.Shields) {
			face = s.rng.Intn(len(sh.Shields))
		}
		if sh.Shields[face] >= dmg {
			sh.Shields[face] -= dmg
		} else {
			over := dmg - sh.Shields[face]
			sh.Shields[face] = 0
			sh.Hull = math.Max(0, sh.Hull-over*0.4)
		}
	} else {
		sh.Hull = math.Max(0, sh.Hull-dmg*0.4)
	}
	sh.HitFlash = 1.5
	sh.lastHit = s.elapsed
}

func (s *Sim) setGear(down bool) {
	sh := &s.w.Ship
	switch {
	case down && (sh.Gear == telemetry.Retracted || sh.Gear == telemetry.Retracting):
		sh.gearLeft = reverse(sh.Gear == telemetry.Retracting, sh.gearLeft, gearTime)
		sh.Gear = telemetry.Deploying
	case !down && !sh.Landed && (sh.Gear == telemetry.Deployed || sh.Gear == telemetry.Deploying):
		sh.gearLeft = reverse(sh.Gear == telemetry.Deploying, sh.gearLeft, gearTime)
		sh.Gear = telemetry.Retracting
	}
}

func (s *Sim) setVTOL(on bool) {
	sh := &s.w.Ship
	if !sh.HasVTOL {
		return
	}
	switch {
	case on && (sh.VTOL == telemetry.Retracted || sh.VTOL == telemetry.Retracting):
		sh.vtolLeft = reverse(sh.VTOL == telemetry.Retracting, sh.vtolLeft, vtolTime)
		sh.VTOL = telemetry.Deploying
	case !on && (sh.VTOL == telemetry.Deployed || sh.VTOL == telemetry.Deploying):
		sh.vtolLeft = reverse(sh.VTOL == telemetry.Deploying, sh.vtolLeft, vtolTime)
		sh.VTOL = telemetry.Retracting
	}
}

// reverse is the time a reversed transition takes: what the other direction
// had already done.
func reverse(midway bool, left, full float64) float64 {
	if midway {
		return full - left
	}
	return full
}

func (s *Sim) setMode(m telemetry.MasterMode) {
	sh := &s.w.Ship
	if sh.Mode == m {
		return
	}
	sh.Mode, sh.Spooled = m, false
	sh.spoolLeft = scmSpool
	if m == telemetry.ModeNav {
		sh.spoolLeft = navSpool
	}
	if m != telemetry.ModeNav {
		s.cancelAlign()
	}
}

func (s *Sim) setAllPower(on bool) {
	s.w.Ship.Power = Power{Plants: on, Engines: on, Weapons: on, Coolers: on, Life: on, Grav: on,
		Sensors: on, ShieldGen: on, ShieldEmit: on}
}

var operatorCycle = []telemetry.OperatorMode{telemetry.OperatorFlight, telemetry.OperatorCombat,
	telemetry.OperatorMissile, telemetry.OperatorScanning, telemetry.OperatorQuantum}

// Trigger is TriggerGameAction: it checks the press the way the game does,
// then applies it to the world.
func (s *Sim) Trigger(name string, holdMs uint32) (telemetry.TriggerStatus, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	a, ok := actionByName[name]
	if !ok {
		return telemetry.TriggerUnknownAction, "not a triggerable action"
	}
	if holdMs > 0 && !a.Holdable {
		return telemetry.TriggerHoldNotAllowed, "action is not holdable"
	}
	hold := time.Duration(holdMs) * time.Millisecond
	if hold > maxHold {
		hold = maxHold
	}
	if until, ok := s.holdUntil[name]; ok && now.Before(until) {
		return telemetry.TriggerRateLimited, "a hold of this action is still active"
	}
	if last, ok := s.lastPress[name]; ok && now.Sub(last) < rateLimit {
		return telemetry.TriggerRateLimited, "triggered too recently"
	}
	w := &s.w
	if w.GameState != telemetry.InGame || w.MenuOpen || w.Dead || w.Downed {
		return telemetry.TriggerFiltered, "the game is blocking actions right now"
	}
	if needsSeat(a.Category) && !w.Seated() {
		return telemetry.TriggerMapInactive, "action map " + a.Category + " is not active"
	}
	if needsPilot(a.Category) && w.Role != telemetry.Pilot {
		return telemetry.TriggerMapInactive, "action map " + a.Category + " is not active"
	}
	if a.Category == "player_emotes" && w.Seated() {
		return telemetry.TriggerMapInactive, "action map " + a.Category + " is not active"
	}
	s.lastPress[name] = now
	if hold > 0 {
		s.holdUntil[name] = now.Add(hold)
	}
	s.apply(name, hold)
	return telemetry.TriggerOK, ""
}

// apply makes one accepted press change the world. Actions with nothing to
// show in telemetry (emotes, mobiGlas, mining, salvage…) change nothing.
func (s *Sim) apply(name string, hold time.Duration) {
	w := &s.w
	sh := &w.Ship
	c := &sh.IFCS
	switch name {
	case "v_lights":
		sh.Lights = !sh.Lights
	case "v_lights_on":
		sh.Lights = true
	case "v_lights_off":
		sh.Lights = false

	case "v_open_all_doors":
		if !sh.DoorsLocked {
			sh.DoorsOpen = true
		}
	case "v_close_all_doors":
		sh.DoorsOpen = false
	case "v_toggle_all_doors":
		if sh.DoorsOpen || !sh.DoorsLocked {
			sh.DoorsOpen = !sh.DoorsOpen
		}
	case "v_lock_all_doors":
		sh.DoorsLocked = true
	case "v_unlock_all_doors":
		sh.DoorsLocked = false
	case "v_toggle_all_doorlocks":
		sh.DoorsLocked = !sh.DoorsLocked
	case "v_lock_all_ports":
		sh.PortsLocked = true
	case "v_unlock_all_ports":
		sh.PortsLocked = false
	case "v_toggle_all_portlocks":
		sh.PortsLocked = !sh.PortsLocked

	case "v_eject":
		w.Stand(!sh.NearPlanet)
	case "v_emergency_exit":
		if w.Role == telemetry.Gunner {
			w.Role, w.SeatName, w.Operator = telemetry.Pilot, "Pilot Seat", telemetry.OperatorFlight
		} else {
			w.Stand(false)
		}
	case "v_enter_remote_turret_1", "v_enter_remote_turret_2", "v_enter_remote_turret_3":
		w.Role = telemetry.Gunner
		w.SeatName = "Remote Turret " + name[len(name)-1:]
		w.Operator = telemetry.OperatorTurret

	case "v_light_amplification_on":
		sh.LightAmp = true
	case "v_light_amplification_off":
		sh.LightAmp = false
	case "v_light_amplification_toggle":
		sh.LightAmp = !sh.LightAmp

	case "v_set_flight_mode":
		w.Operator = telemetry.OperatorFlight
	case "v_set_guns_mode":
		w.Operator = telemetry.OperatorCombat
	case "v_set_mining_mode":
		w.Operator = telemetry.OperatorMining
	case "v_set_quantum_mode":
		w.Operator = telemetry.OperatorQuantum
	case "v_set_refuel_mode":
		w.Operator = telemetry.OperatorRefuel
	case "v_set_salvage_mode":
		w.Operator = telemetry.OperatorSalvage
	case "v_set_scan_mode":
		w.Operator = telemetry.OperatorScanning
	case "v_operator_mode_cycle_forward", "v_operator_mode_cycle_back":
		i := 0
		for j, m := range operatorCycle {
			if m == w.Operator {
				i = j
			}
		}
		if name == "v_operator_mode_cycle_forward" {
			i = (i + 1) % len(operatorCycle)
		} else {
			i = (i + len(operatorCycle) - 1) % len(operatorCycle)
		}
		w.Operator = operatorCycle[i]

	case "v_flightready":
		if !sh.Power.Plants {
			s.setAllPower(true)
		}
	case "v_power_set_on":
		s.setAllPower(true)
	case "v_power_set_off":
		s.setAllPower(false)
	case "v_power_toggle":
		s.setAllPower(!sh.Power.Plants)
	case "v_power_set_shields_on":
		sh.Power.ShieldGen, sh.Power.ShieldEmit = true, true
	case "v_power_set_shields_off":
		sh.Power.ShieldGen, sh.Power.ShieldEmit = false, false
	case "v_power_toggle_shields":
		on := !(sh.Power.ShieldGen && sh.Power.ShieldEmit)
		sh.Power.ShieldGen, sh.Power.ShieldEmit = on, on
	case "v_power_set_thrusters_on":
		sh.Power.Engines = true
	case "v_power_set_thrusters_off":
		sh.Power.Engines = false
	case "v_power_toggle_thrusters":
		sh.Power.Engines = !sh.Power.Engines
	case "v_power_set_weapons_on":
		sh.Power.Weapons = true
	case "v_power_set_weapons_off":
		sh.Power.Weapons = false
	case "v_power_toggle_weapons":
		sh.Power.Weapons = !sh.Power.Weapons

	case "v_toggle_landing_system":
		s.setGear(sh.Gear == telemetry.Retracted || sh.Gear == telemetry.Retracting)
	case "v_deploy_landing_system":
		s.setGear(true)
	case "v_retract_landing_system":
		s.setGear(false)
	case "v_vtol_toggle":
		s.setVTOL(sh.VTOL == telemetry.Retracted || sh.VTOL == telemetry.Retracting)
	case "v_vtol_on":
		s.setVTOL(true)
	case "v_vtol_off":
		s.setVTOL(false)

	case "v_master_mode_set_nav":
		s.setMode(telemetry.ModeNav)
	case "v_master_mode_set_scm":
		s.setMode(telemetry.ModeSCM)
	case "v_master_mode_cycle":
		if sh.Mode == telemetry.ModeNav {
			s.setMode(telemetry.ModeSCM)
		} else {
			s.setMode(telemetry.ModeNav)
		}

	case "v_flight_advanced_hud_on", "v_flight_advanced_hud_off", "v_flight_advanced_hud_toggle":
		p := &sh.AdvHUDNav
		if sh.Mode == telemetry.ModeSCM {
			p = &sh.AdvHUDSCM
		}
		onOff(name, p)
	case "v_ifcs_toggle_gforce_safety":
		c.GSafe = !c.GSafe
	case "v_ifcs_gsafe_on":
		c.GSafe = true
	case "v_ifcs_gsafe_off":
		c.GSafe = false
	case "v_ifcs_command_on", "v_ifcs_command_off", "v_ifcs_command_toggle":
		if c.HasCommand {
			onOff(name, &c.Command)
		}
	case "v_ifcs_core_on", "v_ifcs_core_off", "v_ifcs_core_toggle":
		onOff(name, &c.Core)
	case "v_ifcs_gravity_compensation_on", "v_ifcs_gravity_compensation_off", "v_ifcs_gravity_compensation_toggle":
		onOff(name, &c.GComp)
	case "v_ifcs_proximity_assist_on", "v_ifcs_proximity_assist_off", "v_ifcs_proximity_assist_toggle":
		onOff(name, &c.Prox)
	case "v_ifcs_speed_limiter_on", "v_ifcs_speed_limiter_off", "v_ifcs_speed_limiter_toggle":
		onOff(name, &c.Limiter)
	case "v_ifcs_stability_on", "v_ifcs_stability_off", "v_ifcs_stability_toggle":
		onOff(name, &c.Stability)
	case "v_ifcs_wind_compensation_on", "v_ifcs_wind_compensation_off", "v_ifcs_wind_compensation_toggle":
		if c.HasWind {
			onOff(name, &c.Wind)
		}
	case "v_ifcs_toggle_esp":
		c.ESP = !c.ESP
	case "v_ifcs_vector_decoupling_on":
		c.Coupled = false
	case "v_ifcs_vector_decoupling_off":
		c.Coupled = true
	case "v_ifcs_vector_decoupling_toggle":
		c.Coupled = !c.Coupled
	case "v_ifcs_speed_limiter_up", "v_ifcs_speed_limiter_down":
		step := 10.0
		if hold > 0 {
			step = 100 * hold.Seconds()
		}
		if name == "v_ifcs_speed_limiter_down" {
			step = -step
		}
		sh.SpeedLimit = math.Max(10, math.Min(1200, sh.SpeedLimit+step))
	case "v_ifcs_reset_gmeter_max":
		sh.GMax = sh.G

	case "v_toggle_qdrive_engagement":
		switch {
		case hold >= minQHoldMs*time.Millisecond:
			s.engage()
		case sh.Q.State == telemetry.QuantumIdle:
			s.startAlign()
		case sh.Q.State == telemetry.QuantumAligning:
			s.cancelAlign()
		}

	case "v_weapon_gimbals_state_set_locked":
		sh.GimbalsLocked = true
	case "v_weapon_gimbals_state_set_unlocked":
		sh.GimbalsLocked = false
	case "v_weapon_gimbals_state_toggle":
		sh.GimbalsLocked = !sh.GimbalsLocked
	case "v_weapon_pip_combination_type_set_single":
		sh.SinglePip = true
	case "v_weapon_pip_combination_type_set_combined_weapon_group":
		sh.SinglePip = false
	case "v_weapon_pip_combination_type_toggle":
		sh.SinglePip = !sh.SinglePip
	case "v_weapon_pip_fade_on", "v_weapon_pip_fade_off", "v_weapon_pip_fade_toggle":
		onOff(name, &sh.FadingPips)
	case "v_weapon_pip_prec_line_on", "v_weapon_pip_prec_line_off", "v_weapon_pip_prec_line_toggle":
		onOff(name, &sh.PrecisionLines)
	case "v_weapon_pip_set_lag":
		sh.LagPips = true
	case "v_weapon_pip_set_lead":
		sh.LagPips = false
	case "v_weapon_pip_toggle_lead_lag":
		sh.LagPips = !sh.LagPips
	case "v_weapon_staggered_fire_on", "v_weapon_staggered_fire_off", "v_weapon_staggered_fire_toggle":
		onOff(name, &sh.Staggered)
	case "v_weapon_ui_scale_on", "v_weapon_ui_scale_off", "v_weapon_ui_scale_toggle":
		onOff(name, &sh.MagnifiedUI)
	}
}

// onOff applies an action named …_on, …_off or …_toggle to a flag.
func onOff(name string, p *bool) {
	switch {
	case len(name) > 3 && name[len(name)-3:] == "_on":
		*p = true
	case len(name) > 4 && name[len(name)-4:] == "_off":
		*p = false
	default:
		*p = !*p
	}
}
