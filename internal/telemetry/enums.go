package telemetry

import "strconv"

// The enums of the telemetry schema. Each String gives the proto value name
// without its type prefix, or "Type(n)" for a value this build doesn't know.

func enumString(names []string, typ string, v int32) string {
	if v >= 0 && int(v) < len(names) {
		return names[v]
	}
	return typ + "(" + strconv.Itoa(int(v)) + ")"
}

type DeploymentState int32

const (
	DeploymentUnspecified DeploymentState = iota
	Retracted
	Deploying
	Deployed
	Retracting
)

var deploymentNames = []string{"UNSPECIFIED", "RETRACTED", "DEPLOYING", "DEPLOYED", "RETRACTING"}

func (v DeploymentState) String() string {
	return enumString(deploymentNames, "DeploymentState", int32(v))
}

type DoorOpenState int32

const (
	DoorOpenUnspecified DoorOpenState = iota
	DoorOpened
	DoorClosed
)

var doorOpenNames = []string{"UNSPECIFIED", "OPENED", "CLOSED"}

func (v DoorOpenState) String() string { return enumString(doorOpenNames, "DoorOpenState", int32(v)) }

type DoorLockState int32

const (
	DoorLockUnspecified DoorLockState = iota
	DoorUnlocked
	DoorLocked
)

var doorLockNames = []string{"UNSPECIFIED", "UNLOCKED", "LOCKED"}

func (v DoorLockState) String() string { return enumString(doorLockNames, "DoorLockState", int32(v)) }

type VehicleType int32

const (
	VehicleTypeUnspecified VehicleType = iota
	Spaceship
	GroundVehicle
	Gravlev
	Boat
)

var vehicleTypeNames = []string{"UNSPECIFIED", "SPACESHIP", "GROUND", "GRAVLEV", "BOAT"}

func (v VehicleType) String() string { return enumString(vehicleTypeNames, "VehicleType", int32(v)) }

type MasterMode int32

const (
	MasterModeUnspecified MasterMode = iota
	ModeNav
	ModeSCM
	ModeStealth
)

var masterModeNames = []string{"UNSPECIFIED", "NAVIGATION", "SCM", "STEALTH"}

func (v MasterMode) String() string { return enumString(masterModeNames, "MasterMode", int32(v)) }

type AnnunciatorState int32

const (
	AnnunciatorUnspecified AnnunciatorState = iota
	AnnNominal
	AnnOff
	AnnMinorFlashing
	AnnMinorOn
	AnnMajorFlashing
	AnnMajorOn
)

var annunciatorNames = []string{"UNSPECIFIED", "NOMINAL", "OFF", "MINOR_FLASHING", "MINOR_ON", "MAJOR_FLASHING", "MAJOR_ON"}

func (v AnnunciatorState) String() string {
	return enumString(annunciatorNames, "AnnunciatorState", int32(v))
}

type CountermeasureType int32

const (
	CountermeasureUnspecified CountermeasureType = iota
	Decoy
	Noise
)

var countermeasureNames = []string{"UNSPECIFIED", "DECOY", "NOISE"}

func (v CountermeasureType) String() string {
	return enumString(countermeasureNames, "CountermeasureType", int32(v))
}

type GameEventType int32

const (
	EventUnspecified GameEventType = iota
	EventSpawn
	EventDead
	EventEnterSeat
	EventLeaveSeat
	EventRespawn
	EventDowned
)

var gameEventNames = []string{"UNSPECIFIED", "ACTOR_SPAWN", "ACTOR_DEAD", "ACTOR_ENTER_SEAT", "ACTOR_LEAVE_SEAT", "ACTOR_RESPAWN", "ACTOR_DOWNED"}

func (v GameEventType) String() string { return enumString(gameEventNames, "GameEventType", int32(v)) }

type LocomotionState int32

const (
	LocomotionUnspecified LocomotionState = iota
	OnFoot
	EVA
	Seated
)

var locomotionNames = []string{"UNSPECIFIED", "ON_FOOT", "EVA", "SEATED"}

func (v LocomotionState) String() string {
	return enumString(locomotionNames, "LocomotionState", int32(v))
}

type CrewRole int32

const (
	CrewRoleUnspecified CrewRole = iota
	Pilot
	Gunner
	Crew
)

var crewRoleNames = []string{"UNSPECIFIED", "PILOT", "GUNNER", "CREW"}

func (v CrewRole) String() string { return enumString(crewRoleNames, "CrewRole", int32(v)) }

type OperatorMode int32

const (
	OperatorUnspecified OperatorMode = iota
	OperatorInactive
	OperatorFlight
	OperatorCombat
	OperatorTurret
	OperatorMissile
	OperatorScanning
	OperatorMining
	OperatorQuantum
	OperatorRefuel
	_ // 10 is reserved in the schema
	OperatorSalvage
)

var operatorModeNames = []string{"UNSPECIFIED", "INACTIVE", "FLIGHT", "COMBAT", "TURRET", "MISSILE", "SCANNING", "MINING", "QUANTUM_NAVIGATION", "REFUEL", "OperatorMode(10)", "SALVAGE"}

func (v OperatorMode) String() string { return enumString(operatorModeNames, "OperatorMode", int32(v)) }

type QuantumState int32

const (
	QuantumUnspecified QuantumState = iota
	QuantumOff
	QuantumIdle
	QuantumAligning
	QuantumTraveling
	QuantumCooldown
)

var quantumNames = []string{"UNSPECIFIED", "OFF", "IDLE", "ALIGNING", "TRAVELING", "COOLDOWN"}

func (v QuantumState) String() string { return enumString(quantumNames, "QuantumState", int32(v)) }

type GameState int32

const (
	GameStateUnspecified GameState = iota
	FrontEnd
	Loading
	InGame
)

var gameStateNames = []string{"UNSPECIFIED", "FRONT_END", "LOADING", "IN_GAME"}

func (v GameState) String() string { return enumString(gameStateNames, "GameState", int32(v)) }

// TriggerStatus is TriggerGameActionStatus: how the game answered one press.
type TriggerStatus int32

const (
	TriggerUnspecified TriggerStatus = iota
	TriggerOK
	TriggerUnknownAction
	TriggerMapInactive
	TriggerRateLimited
	TriggerFailed
	TriggerHoldNotAllowed
	TriggerFiltered
)

var triggerStatusNames = []string{"UNSPECIFIED", "OK", "UNKNOWN_ACTION", "MAP_INACTIVE", "RATE_LIMITED", "FAILED", "HOLD_NOT_ALLOWED", "FILTERED"}

func (v TriggerStatus) String() string {
	return enumString(triggerStatusNames, "TriggerStatus", int32(v))
}
