package state

import (
	"math"
	"strings"
	"time"

	"spoolup/internal/telemetry"
)

// AliveAfter is how long the character must look alive before a death or a
// fall is over without the game's spawn event, which may never come.
const AliveAfter = 3 * time.Second

// SubFrameGrace is how long a part of the frame (game, actor, vehicle,
// weapons) may be missing before what it said becomes unknown. Recordings of
// real sessions show single frames without a part the next frame has again;
// without the grace the ship would blink out of the deck for a frame.
// Leaving the seat or dying clears the ship at once: those are events, not
// a missing part.
const SubFrameGrace = 3 * time.Second

// The parts of a frame, for SubFrameGrace.
const (
	partGame = iota
	partActor
	partVehicle
	partWeapons
	numParts
)

// Normalizer turns telemetry frames into the tree. It remembers what a single
// frame can't say: the tracked contract's details (the game sends them only
// when the contract's revision changes), death (an event, latched until the
// player spawns, sits down or is healthy again) and when each part of the frame was last seen.
type Normalizer struct {
	contractRev  uint32
	haveContract bool
	contract     contractDetails
	dead, downed bool
	aliveSince   time.Time // healthy again since, while dead or downed

	seen [numParts]time.Time
	// forced has a bit per part the last frame cleared on purpose (an event,
	// or missing for SubFrameGrace): the Store shows that at once.
	forced uint8
}

type contractDetails struct {
	title, giver, obj string
	id                string
	done, total       uint32
	ends              int64
	hasEnds           bool
}

// Reset forgets the remembered contract and death, for a new game session.
func (n *Normalizer) Reset() { *n = Normalizer{} }

// frameLeaves is the range of leaves a frame owns: everything after link and
// before cargo.
const frameLo, frameHi = GameMode, WeaponsCMNoise + 1

// FromFrame writes f into t's game, me, ship and weapons leaves (link and
// assumed are the core's own and are left alone). A part the frame lacks
// becomes unknown at once. Nothing in f is kept after it returns except
// strings, which never change; lists are copied when they differ from t's.
func (n *Normalizer) FromFrame(f *telemetry.Frame, t *Table) { n.FromFrameAt(f, t, time.Time{}) }

// FromFrameAt is FromFrame at a time: a part the frame lacks keeps its
// values until it has been missing for SubFrameGrace, unless an event (the
// player left the seat or died) says it is gone. A zero now has no grace.
func (n *Normalizer) FromFrameAt(f *telemetry.Frame, t *Table, now time.Time) {
	n.forced = 0
	gone := false // the player left the seat or died: the ship is gone now
	if f.Events != nil {
		for _, e := range f.Events.Events {
			switch e.Type {
			case telemetry.EventDead:
				n.dead, n.downed, n.aliveSince = true, false, time.Time{}
				gone = true
			case telemetry.EventDowned:
				n.downed, n.aliveSince = true, time.Time{}
			case telemetry.EventSpawn, telemetry.EventRespawn, telemetry.EventEnterSeat:
				n.dead, n.downed = false, false
			case telemetry.EventLeaveSeat:
				gone = true
			}
		}
	}
	n.revive(f.Actor, now)
	if n.keep(partGame, f.Game != nil, false, now) {
		n.game(f.Game, t)
	}
	hasActor := f.Actor != nil && f.Actor.State != nil
	if n.keep(partActor, hasActor, false, now) {
		n.actor(f.Actor, t)
	} else if n.dead || n.downed {
		// a death or a fall comes as an event even while the actor part is late
		t.setBool(MeDead, n.dead)
		t.setBool(MeDowned, n.downed)
	}
	var vs *telemetry.VehicleState
	if f.Vehicle != nil {
		vs = f.Vehicle.State
	}
	if n.keep(partVehicle, vs != nil, gone, now) {
		n.vehicle(vs, t)
		// In a manned turret the turret's own light amplification is the one
		// the player toggles.
		if vs != nil && f.Turret != nil {
			t.setBool(ShipIfcsLamp, f.Turret.LightAmplification)
		}
	}
	if n.keep(partWeapons, f.Weapons != nil, gone, now) {
		n.weapons(f.Weapons, t)
	}
}

// revive ends a death or a fall once the character's health has been back for
// AliveAfter: any health after a death, a fair share of it after a fall (a
// downed character still has a little).
func (n *Normalizer) revive(a *telemetry.ActorFrame, now time.Time) {
	if !n.dead && !n.downed || now.IsZero() || a == nil || a.Vitals == nil || a.Vitals.Health == nil {
		return
	}
	h := a.Vitals.Health
	top, need := float64(h.Max), 0.0
	if !(top > 0) || !sane(top) {
		top = 100
	}
	if n.downed {
		need = 0.45
	}
	hp := float64(h.Current) / top
	switch {
	case !sane(hp) || hp <= need:
		n.aliveSince = time.Time{}
	case n.aliveSince.IsZero():
		n.aliveSince = now
	case now.Sub(n.aliveSince) >= AliveAfter:
		n.dead, n.downed, n.aliveSince = false, false, time.Time{}
	}
}

// keep decides whether a part is written this frame: it is when the frame
// has it, and when it has been missing too long or an event cleared it (then
// it is written as missing, which clears it, and marked forced). It isn't
// while it has been missing for less than SubFrameGrace.
func (n *Normalizer) keep(part int, has, cleared bool, now time.Time) bool {
	switch {
	case has:
		n.seen[part] = now
		return true
	case cleared, now.IsZero(), n.seen[part].IsZero(), now.Sub(n.seen[part]) >= SubFrameGrace:
		n.forced |= 1 << part
		n.seen[part] = time.Time{}
		return true
	}
	return false
}

// partLeaves is the range of leaves each part writes.
var partLeaves = [numParts][2]int{
	partGame:    {GameMode, GameShard + 1},
	partActor:   {MeName, MeContractRev + 1},
	partVehicle: {ShipName, ShipIfcsLamp + 1},
	partWeapons: {WeaponsPreset, WeaponsCMNoise + 1},
}

// Clear makes every frame leaf unknown: telemetry went off.
func (n *Normalizer) Clear(t *Table) {
	for i := frameLo; i < frameHi; i++ {
		t.clear(i)
	}
	n.Reset()
}

func (n *Normalizer) game(g *telemetry.GameFrame, t *Table) {
	if g == nil {
		for i := GameMode; i <= GameShard; i++ {
			t.clear(i)
		}
		return
	}
	t.setStrNonEmpty(GameMode, g.GameMode)
	t.setBool(GameMenu, g.MenuOpen)
	d := g.Debug
	if d == nil {
		t.clear(GameFPS)
		t.clear(GamePing)
		t.clear(GameLoss)
		t.clear(GameSFPS)
		t.clear(GameShard)
		return
	}
	t.setNum(GameFPS, float64(d.FPS))
	if d.Network != nil {
		t.setNum(GamePing, float64(d.Network.PingMs))
		t.setNum(GameLoss, float64(d.Network.PacketLossPercent))
	} else {
		t.clear(GamePing)
		t.clear(GameLoss)
	}
	if d.Server != nil {
		t.setNum(GameSFPS, float64(d.Server.FPS))
	} else {
		t.clear(GameSFPS)
	}
	switch {
	case d.ShardName != nil && *d.ShardName != "":
		t.setStr(GameShard, *d.ShardName)
	case d.ShardID != nil && *d.ShardID != "":
		t.setStr(GameShard, *d.ShardID)
	default:
		t.clear(GameShard)
	}
}

// setGauge stores a gauge as 0..1, or unknown when the game sent none. A
// gauge without a maximum (absent or 0) is read against fallbackMax, the
// scale the game uses for it (health in percent, oxygen as a fraction);
// without one it is unknown.
func setGauge(t *Table, leaf int, g *telemetry.Gauge, fallbackMax float64) {
	if g == nil {
		t.clear(leaf)
		return
	}
	max := float64(g.Max)
	if !(max > 0) || !sane(max) {
		max = fallbackMax
	}
	if max <= 0 || !sane(float64(g.Current)) {
		t.clear(leaf)
		return
	}
	setRatio(t, leaf, float64(g.Current)/max)
}

// absurd is where a float stops being a reading: the game fills a value it
// can't measure (radar altitude in space) with float32's largest number.
const absurd = 3e38

// sane reports whether v is a real reading: not NaN, not infinite, not absurd.
func sane(v float64) bool { return !math.IsNaN(v) && math.Abs(v) < absurd }

// setRatio stores a 0..1 ratio, clamped, or unknown when it isn't a reading.
func setRatio(t *Table, leaf int, v float64) {
	if !sane(v) {
		t.clear(leaf)
		return
	}
	t.setNum(leaf, min(max(v, 0), 1))
}

var locoNames = [...]string{telemetry.OnFoot: "foot", telemetry.EVA: "eva", telemetry.Seated: "seat"}
var roleNames = [...]string{telemetry.Pilot: "pilot", telemetry.Gunner: "gunner", telemetry.Crew: "crew"}
var opNames = [...]string{
	telemetry.OperatorInactive: "inactive", telemetry.OperatorFlight: "flight", telemetry.OperatorCombat: "combat",
	telemetry.OperatorTurret: "turret", telemetry.OperatorMissile: "missile", telemetry.OperatorScanning: "scan",
	telemetry.OperatorMining: "mining", telemetry.OperatorQuantum: "qnav", telemetry.OperatorRefuel: "refuel",
	telemetry.OperatorSalvage: "salvage",
}

// enumName is names[v], or "" for a value this build doesn't know.
func enumName[E ~int32](names []string, v E) string {
	if v >= 0 && int(v) < len(names) {
		return names[v]
	}
	return ""
}

func (n *Normalizer) actor(a *telemetry.ActorFrame, t *Table) {
	if a == nil || a.State == nil {
		for i := MeName; i <= MeContractRev; i++ {
			t.clear(i)
		}
		return
	}
	s := a.State
	t.setStrNonEmpty(MeName, s.PlayerName)
	if l := enumName(locoNames[:], s.Locomotion); l != "" {
		t.setStr(MeLoco, l)
	} else {
		t.clear(MeLoco)
	}
	// Out of a seat there is no role, seat or operator mode: "" says so.
	t.setStr(MeRole, enumName(roleNames[:], s.CrewRole))
	t.setStr(MeSeat, s.SeatName)
	op := ""
	if s.OperatorMode != nil {
		op = enumName(opNames[:], *s.OperatorMode)
	}
	t.setStr(MeOp, op)
	t.setNum(MeUEC, float64(s.UECBalance))
	t.setNum(MeCrime, float64(s.CrimeStat))
	t.setBool(MeDead, n.dead)
	t.setBool(MeDowned, n.downed)

	if v := a.Vitals; v != nil {
		setGauge(t, MeHP, v.Health, 100)
		setGauge(t, MeO2, v.Oxygen, 1)
		setGauge(t, MeFood, v.Hunger, 0)
		setGauge(t, MeWater, v.Thirst, 0)
		if v.BodyTemperature != nil {
			t.setNum(MeTemp, float64(v.BodyTemperature.Current))
		} else {
			t.clear(MeTemp)
		}
		t.setNum(MeBPM, float64(v.HeartRate))
		t.setNum(MeGrav, float64(v.Gravity))
		t.setNum(MePres, float64(v.Pressure))
		t.setNum(MeTox, float64(v.IntoxicationLevel))
	} else {
		for i := MeHP; i <= MeTox; i++ {
			t.clear(i)
		}
	}
	if e := a.Environment; e != nil {
		t.setNum(MeEnvTemp, float64(e.ExternalTemperature))
		t.setNum(MeEnvRad, float64(e.AmbientRadiationRate))
		t.setBool(MeEnvAir, e.BreathableAtmosphere)
	} else {
		t.clear(MeEnvTemp)
		t.clear(MeEnvRad)
		t.clear(MeEnvAir)
	}

	if loc := s.Location; loc != nil && len(loc.Hierarchy) > 0 {
		setLocation(t, loc.Hierarchy)
		t.setStr(MeLocID, loc.Hierarchy[len(loc.Hierarchy)-1].ID)
		if loc.Jurisdiction != nil && loc.Jurisdiction.DisplayName != "" {
			t.setStr(MeLocJuris, loc.Jurisdiction.DisplayName)
		} else {
			t.clear(MeLocJuris)
		}
		t.setBool(MeLocArmistice, loc.Armistice)
	} else {
		for i := MeLocPath; i <= MeLocArmistice; i++ {
			t.clear(i)
		}
	}
	n.trackContract(s.TrackedContract, t)
}

// setLocation stores the location names, reusing the stored list when it is
// the same place (the usual case: no garbage per frame).
func setLocation(t *Table, h []telemetry.LocationName) {
	cur := &t.v[MeLocPath]
	if cur.k == vStrs && len(cur.strs) == len(h) {
		same := true
		for i := range h {
			if cur.strs[i] != h[i].DisplayName {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	names := make([]string, len(h))
	for i := range h {
		names[i] = h[i].DisplayName
	}
	t.v[MeLocPath] = Value{k: vStrs, strs: names}
}

func (n *Normalizer) trackContract(c *telemetry.ActorContract, t *Table) {
	if c == nil {
		n.haveContract = false
		for i := MeContractTitle; i <= MeContractRev; i++ {
			t.clear(i)
		}
		return
	}
	if d := c.Details; d != nil {
		n.contractRev, n.haveContract = c.Revision, true
		n.contract = contractDetails{title: d.Title, giver: d.GiverName, id: d.ContractID, done: d.ObjectivesCompleted, total: d.ObjectivesTotal}
		if d.CurrentObjective != nil {
			n.contract.obj = d.CurrentObjective.Text
		}
		if d.EndsAtUnixMs != nil {
			n.contract.ends, n.contract.hasEnds = *d.EndsAtUnixMs, true
		}
	}
	// A revision without details (we joined mid-revision, or missed the frame
	// that had them) keeps the last details: better slightly old than blank.
	if !n.haveContract {
		for i := MeContractTitle; i <= MeContractRev; i++ {
			t.clear(i)
		}
		return
	}
	k := &n.contract
	t.setStrNonEmpty(MeContractTitle, k.title)
	t.setStrNonEmpty(MeContractGiver, k.giver)
	t.setStrNonEmpty(MeContractObj, k.obj)
	t.setNum(MeContractDone, float64(k.done))
	t.setNum(MeContractTotal, float64(k.total))
	if k.hasEnds {
		t.setNum(MeContractEnds, float64(k.ends))
	} else {
		t.clear(MeContractEnds)
	}
	// The definition id (repeat accepts share it) and the revision: a new
	// revision is when SpoolUp Cargo reads the details again.
	t.setStrNonEmpty(MeContractID, k.id)
	t.setNum(MeContractRev, float64(n.contractRev))
}

var vehicleTypes = [...]string{telemetry.Spaceship: "ship", telemetry.GroundVehicle: "ground", telemetry.Gravlev: "gravlev", telemetry.Boat: "boat"}
var deployNames = [...]string{telemetry.Retracted: "up", telemetry.Deploying: "lowering", telemetry.Deployed: "down", telemetry.Retracting: "raising"}
var mmNames = [...]string{telemetry.ModeNav: "nav", telemetry.ModeSCM: "scm", telemetry.ModeStealth: "stealth"}
var qNames = [...]string{telemetry.QuantumOff: "off", telemetry.QuantumIdle: "idle", telemetry.QuantumAligning: "align", telemetry.QuantumTraveling: "travel", telemetry.QuantumCooldown: "cool"}

func setEnum(t *Table, leaf int, name string) {
	if name == "" {
		t.clear(leaf)
		return
	}
	t.setStr(leaf, name)
}

func setDeploy(t *Table, leaf int, d *telemetry.DeploymentState) {
	if d == nil {
		t.clear(leaf)
		return
	}
	setEnum(t, leaf, enumName(deployNames[:], *d))
}

// annLevel maps an annunciator to PROTOCOL's 0 nominal .. 5 major; -1 unknown.
func annLevel(a telemetry.AnnunciatorState) int {
	if a >= telemetry.AnnNominal && a <= telemetry.AnnMajorOn {
		return int(a - telemetry.AnnNominal)
	}
	return -1
}

func (n *Normalizer) vehicle(v *telemetry.VehicleState, t *Table) {
	if v == nil {
		for i := ShipName; i <= ShipIfcsLamp; i++ {
			t.clear(i)
		}
		return
	}
	t.setStrNonEmpty(ShipName, v.Name)
	t.setStrNonEmpty(ShipCls, v.ClassName)
	t.setStrNonEmpty(ShipMfr, v.Manufacturer)
	setEnum(t, ShipType, enumName(vehicleTypes[:], v.Type))
	t.setBool(ShipLights, v.Lights)
	if d := v.Doors; d != nil && d.Open != telemetry.DoorOpenUnspecified {
		t.setBool(ShipDoorsOpen, d.Open == telemetry.DoorOpened)
	} else {
		t.clear(ShipDoorsOpen)
	}
	if d := v.Doors; d != nil && d.Lock != telemetry.DoorLockUnspecified {
		t.setBool(ShipDoorsLocked, d.Lock == telemetry.DoorLocked)
	} else {
		t.clear(ShipDoorsLocked)
	}

	var fs *telemetry.VehicleFlightState
	var set *telemetry.VehicleFlightSettings
	var in *telemetry.VehicleFlightInstruments
	if fl := v.Flight; fl != nil {
		fs, set, in = fl.State, fl.Settings, fl.Instruments
	}
	if fs != nil {
		t.setBool(ShipLanded, fs.Landed)
		setDeploy(t, ShipGear, fs.Gear)
		setDeploy(t, ShipVTOL, fs.VTOL)
		setDeploy(t, ShipXform, fs.Transformation)
	} else {
		for i := ShipLanded; i <= ShipXform; i++ {
			t.clear(i)
		}
	}
	if in != nil {
		t.setNum(ShipSpeed, float64(in.Speed))
		setRatio(t, ShipH2, float64(in.HydrogenFuel))
		if in.QuantumFuel != nil {
			setRatio(t, ShipQT, float64(*in.QuantumFuel))
		} else {
			t.clear(ShipQT)
		}
		if in.GMeter != nil {
			t.setNum(ShipG, float64(in.GMeter.Current))
			t.setNum(ShipGMax, float64(in.GMeter.Max))
		} else {
			t.clear(ShipG)
			t.clear(ShipGMax)
		}
		if in.Altitude != nil {
			t.setNum(ShipAlt, float64(*in.Altitude))
		} else {
			t.clear(ShipAlt)
		}
		t.setNum(ShipRAlt, float64(in.RadarAltitude))
		t.setNum(ShipVS, float64(in.VerticalSpeed))
		t.setNum(ShipAtm, float64(in.AtmosphericDensity))
		t.setNum(ShipHdg, float64(in.Heading))
		if b := in.Boost; b != nil {
			t.setBool(ShipBoostOn, b.Engaged)
			t.setNum(ShipBoostOut, float64(b.Output))
			setRatio(t, ShipBoostRes, float64(b.Reserves))
			t.setBool(ShipBoostCrit, b.Critical)
		} else {
			for i := ShipBoostOn; i <= ShipBoostCrit; i++ {
				t.clear(i)
			}
		}
	} else {
		for i := ShipSpeed; i <= ShipBoostCrit; i++ {
			t.clear(i)
		}
	}
	if p := v.Power; p != nil {
		t.setBool(ShipPowerPlants, p.Powerplants)
		t.setBool(ShipPowerEngines, p.Engines)
		t.setBool(ShipPowerWeapons, p.Weapons)
		t.setBool(ShipPowerCoolers, p.Coolers)
		t.setBool(ShipPowerLife, p.LifeSupport)
		t.setBool(ShipPowerGrav, p.GravityGenerators)
		t.setBool(ShipPowerSensors, p.Sensors)
		t.setBool(ShipPowerShGen, p.ShieldGenerators)
		t.setBool(ShipPowerShEmit, p.ShieldEmitters)
	} else {
		for i := ShipPowerPlants; i <= ShipPowerShEmit; i++ {
			t.clear(i)
		}
	}
	if sh := v.Shields; sh != nil {
		setRatio(t, ShipShieldsLevel, float64(sh.Level))
		fv := Value{k: vNums}
		for i, f := range sh.Faces {
			if i == len(fv.fn) {
				break
			}
			if !sane(float64(f)) {
				fv = Value{}
				break
			}
			fv.fn[i] = min(max(float64(f), 0), 1)
			fv.fl++
		}
		t.v[ShipShieldsFaces] = fv
	} else {
		t.clear(ShipShieldsLevel)
		t.clear(ShipShieldsFaces)
	}
	if v.Health != nil {
		setRatio(t, ShipHull, float64(*v.Health))
	} else {
		t.clear(ShipHull)
	}
	if m := v.MasterMode; m != nil {
		setEnum(t, ShipMM, enumName(mmNames[:], m.Mode))
		t.setBool(ShipMMReady, m.Spooled)
	} else {
		t.clear(ShipMM)
		t.clear(ShipMMReady)
	}
	if q := v.QuantumTravel; q != nil && enumName(qNames[:], q.State) != "" {
		t.setStr(ShipQState, enumName(qNames[:], q.State))
		setRatio(t, ShipQSpool, float64(q.SpoolRatio))
		setRatio(t, ShipQCal, float64(q.CalibrationRatio))
		if q.Destination != nil && q.Destination.DisplayName != "" {
			t.setStr(ShipQDest, q.Destination.DisplayName)
		} else {
			t.clear(ShipQDest)
		}
		if q.ETASeconds != nil {
			t.setNum(ShipQETA, float64(*q.ETASeconds))
		} else {
			t.clear(ShipQETA)
		}
		if q.RemainingDistanceM != nil {
			t.setNum(ShipQDist, *q.RemainingDistanceM)
		} else {
			t.clear(ShipQDist)
		}
	} else {
		for i := ShipQState; i <= ShipQDist; i++ {
			t.clear(i)
		}
	}
	if a := v.Annunciators; a != nil {
		for i, s := range [...]telemetry.AnnunciatorState{a.Pwr, a.Wpn, a.Thr, a.Shld, a.Cool, a.Qdrv, a.Radr, a.Prox, a.Hit, a.Misl} {
			if l := annLevel(s); l >= 0 {
				t.setNum(ShipAnnPwr+i, float64(l))
			} else {
				t.clear(ShipAnnPwr + i)
			}
		}
	} else {
		for i := ShipAnnPwr; i <= ShipAnnMisl; i++ {
			t.clear(i)
		}
	}
	if set != nil {
		for i, a := range [...]*telemetry.Availability{set.Coupled, set.ESP, set.GravityCompensation, set.GSafe,
			set.CruiseMode, set.SpeedLimiter, set.ProximityAssist, set.ProximityAssistLanding, set.Stability,
			set.Core, set.WindCompensation, set.CommandBehavior} {
			t.setNum(ShipIfcsCoupled+i, float64(a.Tri()))
		}
		t.setBool(ShipIfcsLamp, set.LightAmplification)
	} else {
		for i := ShipIfcsCoupled; i <= ShipIfcsLamp; i++ {
			t.clear(i)
		}
	}
}

func (n *Normalizer) weapons(w *telemetry.WeaponsFrame, t *Table) {
	if w == nil {
		for i := WeaponsPreset; i <= WeaponsCMNoise; i++ {
			t.clear(i)
		}
		return
	}
	t.setNum(WeaponsPreset, float64(w.PresetIndex))
	t.setStr(WeaponsPresetName, w.PresetName)
	if s := w.Settings; s != nil {
		t.setBool(WeaponsGimbals, s.GimbalsLocked)
		t.setBool(WeaponsStaggered, s.StaggeredFire)
	} else {
		t.clear(WeaponsGimbals)
		t.clear(WeaponsStaggered)
	}
	setWeapons(t, w.Weapons)
	t.clear(WeaponsCMDecoy)
	t.clear(WeaponsCMNoise)
	for _, c := range w.Countermeasures {
		switch c.Type {
		case telemetry.Decoy:
			t.setNum(WeaponsCMDecoy, float64(c.Amount))
		case telemetry.Noise:
			t.setNum(WeaponsCMNoise, float64(c.Amount))
		}
	}
}

func setWeapons(t *Table, list []telemetry.WeaponState) {
	cur := &t.v[WeaponsList]
	if cur.k == vWeapons && len(cur.weap) == len(list) {
		same := true
		for i, w := range list {
			c := cur.weap[i]
			if c.Name != WeaponName(w.Name) || c.Powered != w.Powered || c.Ready != w.Ready || c.InPreset != w.InPreset {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	out := make([]Weapon, len(list))
	for i, w := range list {
		out[i] = Weapon{Name: WeaponName(w.Name), Powered: w.Powered, Ready: w.Ready, InPreset: w.InPreset}
	}
	t.v[WeaponsList] = Value{k: vWeapons, weap: out}
}

// WeaponName turns the game's class name for a gun into what a player reads:
// "KLWE_LaserRepeater_S1_1002346345188" → "KLWE Laser Repeater S1". The trailing
// entity id goes, CamelCase words split, and the manufacturer code and size stay. A
// name that is already readable (it has spaces) is kept as it is.
func WeaponName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.Contains(s, " ") || !strings.Contains(s, "_") {
		return s
	}
	parts := strings.Split(s, "_")
	// the entity id: a long run of digits at the end
	for len(parts) > 1 {
		last := parts[len(parts)-1]
		if len(last) >= 6 && strings.Trim(last, "0123456789") == "" {
			parts = parts[:len(parts)-1]
			continue
		}
		break
	}
	var words []string
	for _, p := range parts {
		if p == "" {
			continue
		}
		words = append(words, splitCamel(p)...)
	}
	return strings.Join(words, " ")
}

// splitCamel splits "LaserRepeater" into "Laser", "Repeater"; an all-caps code ("KLWE"),
// a size ("S1") or a number stays one word.
func splitCamel(s string) []string {
	if strings.ToUpper(s) == s {
		return []string{s}
	}
	var out []string
	start := 0
	r := []rune(s)
	for i := 1; i < len(r); i++ {
		lower := func(c rune) bool { return c >= 'a' && c <= 'z' }
		upper := func(c rune) bool { return c >= 'A' && c <= 'Z' }
		if upper(r[i]) && (lower(r[i-1]) || (i+1 < len(r) && lower(r[i+1]) && upper(r[i-1]))) {
			out = append(out, string(r[start:i]))
			start = i
		}
	}
	out = append(out, string(r[start:]))
	return out
}
