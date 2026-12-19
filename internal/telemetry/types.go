package telemetry

// The messages of sc.game.telemetry.v1 (types.proto and api.proto).
//
// Each field's `pb` tag is its proto field number; the codec in codec.go reads
// the tags, and schema_test.go checks them against the .proto files. Presence
// follows proto3: a message field or an `optional` scalar is a pointer, nil
// when the game did not send it, so "absent" never looks like zero. Enums are
// int32 types, so a value added in a later game patch survives as its number.

// Frame is one TelemetryStreamResponse: a header and the sub-frames that apply
// right now.
type Frame struct {
	Header        *FrameHeader        `pb:"1"`
	Vehicle       *VehicleFrame       `pb:"3"`
	Weapons       *WeaponsFrame       `pb:"4"`
	Events        *EventsFrame        `pb:"5"`
	Actor         *ActorFrame         `pb:"6"`
	ForceFeedback *ForceFeedbackFrame `pb:"7"`
	Turret        *TurretFrame        `pb:"8"`
	Game          *GameFrame          `pb:"9"`
}

// FrameHeader identifies one built frame. Sequence repeats when the game sends
// the same frame again.
type FrameHeader struct {
	Sequence       uint64 `pb:"1"`
	GameTimeUnixMs int64  `pb:"2"`
}

// Availability is a flight setting: Enabled means the ship has it and the
// pilot can toggle it, Active that it is in effect.
type Availability struct {
	Enabled bool `pb:"1"`
	Active  bool `pb:"2"`
}

// Tri folds an Availability into -1 (not sent), 0 off, 1 on.
//
// Seen on the real game (5.0, a Prospector): Enabled is the pilot's switch
// and Active is whether the setting is in effect right now. Decoupling
// turned Coupled's Enabled off; G-safe stayed Enabled with the engines off
// and only became Active once they ran. So the switch position is Enabled,
// and a setting that is on but waiting for the engines still reads as on.
func (a *Availability) Tri() int {
	switch {
	case a == nil:
		return -1
	case a.Enabled:
		return 1
	}
	return 0
}

// Gauge is a value and its maximum.
type Gauge struct {
	Current float32 `pb:"1"`
	Max     float32 `pb:"2"`
}

// Ratio is Current/Max clamped to 0..1, or 0 when Max is not positive.
func (g *Gauge) Ratio() float32 {
	if g == nil || g.Max <= 0 {
		return 0
	}
	r := g.Current / g.Max
	if r < 0 {
		return 0
	}
	if r > 1 {
		return 1
	}
	return r
}

type VehicleDoorState struct {
	Open DoorOpenState `pb:"1"`
	Lock DoorLockState `pb:"2"`
}

// VehicleFlightSettings are the pilot's flight control settings.
type VehicleFlightSettings struct {
	Coupled                *Availability `pb:"1"`
	ESP                    *Availability `pb:"2"`
	GravityCompensation    *Availability `pb:"3"`
	GSafe                  *Availability `pb:"4"`
	CruiseMode             *Availability `pb:"5"`
	SpacebrakeEnablesBoost bool          `pb:"6"`
	SpeedLimiter           *Availability `pb:"7"`
	ProximityAssist        *Availability `pb:"8"`
	ProximityAssistLanding *Availability `pb:"9"`
	Stability              *Availability `pb:"10"`
	Core                   *Availability `pb:"11"`
	AdvancedHUDSCM         bool          `pb:"12"`
	AdvancedHUDNav         bool          `pb:"13"`
	AdvancedHUDLabels      bool          `pb:"14"`
	CoursePrediction       bool          `pb:"15"`
	WindCompensation       *Availability `pb:"16"`
	GSafeDisabledByBoost   bool          `pb:"17"`
	CommandBehavior        *Availability `pb:"18"`
	LightAmplification     bool          `pb:"19"`
}

type VehicleFlightState struct {
	Landed         bool             `pb:"1"`
	Gear           *DeploymentState `pb:"2"`
	VTOL           *DeploymentState `pb:"3"`
	Transformation *DeploymentState `pb:"4"`
}

type VehicleFlight struct {
	State       *VehicleFlightState       `pb:"1"`
	Settings    *VehicleFlightSettings    `pb:"2"`
	Instruments *VehicleFlightInstruments `pb:"3"`
}

type VehicleFlightInstruments struct {
	Speed              float32               `pb:"1"` // m/s
	HydrogenFuel       float32               `pb:"2"` // 0..1
	QuantumFuel        *float32              `pb:"3"` // 0..1, nil without quantum fuel
	GMeter             *Gauge                `pb:"4"`
	Boost              *VehicleThrusterBoost `pb:"5"`
	Altitude           *float32              `pb:"6"`  // m above sea level, only near a planet
	RadarAltitude      float32               `pb:"7"`  // m above terrain
	VerticalSpeed      float32               `pb:"8"`  // m/s
	AtmosphericDensity float32               `pb:"9"`  // kg/m³
	Heading            float32               `pb:"10"` // degrees
}

type VehicleThrusterBoost struct {
	Engaged  bool    `pb:"1"`
	Output   float32 `pb:"2"`
	Reserves float32 `pb:"3"`
	Critical bool    `pb:"4"`
}

type VehiclePowerState struct {
	Powerplants       bool `pb:"1"`
	Engines           bool `pb:"2"`
	Weapons           bool `pb:"3"`
	Coolers           bool `pb:"4"`
	LifeSupport       bool `pb:"5"`
	GravityGenerators bool `pb:"6"`
	Sensors           bool `pb:"7"`
	ShieldGenerators  bool `pb:"8"`
	ShieldEmitters    bool `pb:"9"`
}

type VehicleAnnunciator struct {
	Pwr  AnnunciatorState `pb:"1"`
	Wpn  AnnunciatorState `pb:"2"`
	Thr  AnnunciatorState `pb:"3"`
	Shld AnnunciatorState `pb:"4"`
	Cool AnnunciatorState `pb:"5"`
	Qdrv AnnunciatorState `pb:"6"`
	Radr AnnunciatorState `pb:"7"`
	Prox AnnunciatorState `pb:"8"`
	Hit  AnnunciatorState `pb:"9"`
	Misl AnnunciatorState `pb:"10"`
}

// VehicleShields: Faces is in the order front, back, left, right, and has 1,
// 2 or 4 entries depending on the ship's shield layout.
type VehicleShields struct {
	Level float32   `pb:"1"`
	Faces []float32 `pb:"2"`
}

type VehicleMasterModeState struct {
	Mode    MasterMode `pb:"1"`
	Spooled bool       `pb:"2"`
}

type VehicleState struct {
	Name          string                  `pb:"1"`
	ClassName     string                  `pb:"2"`
	Manufacturer  string                  `pb:"3"`
	Type          VehicleType             `pb:"4"`
	Lights        bool                    `pb:"5"`
	Doors         *VehicleDoorState       `pb:"6"`
	Annunciators  *VehicleAnnunciator     `pb:"7"`
	Flight        *VehicleFlight          `pb:"8"`
	Power         *VehiclePowerState      `pb:"9"`
	Shields       *VehicleShields         `pb:"10"`
	Health        *float32                `pb:"11"`
	MasterMode    *VehicleMasterModeState `pb:"12"`
	QuantumTravel *VehicleQuantumTravel   `pb:"13"`
}

type VehicleFrame struct {
	State *VehicleState `pb:"2"`
}

type WeaponsSettings struct {
	FallbackConvergenceDistance bool `pb:"1"`
	MagnifiedUI                 bool `pb:"2"`
	PrecisionLines              bool `pb:"3"`
	StaggeredFire               bool `pb:"4"`
	LagPips                     bool `pb:"5"`
	SinglePips                  bool `pb:"6"`
	FadingPips                  bool `pb:"7"`
	GimbalsLocked               bool `pb:"8"`
}

type WeaponState struct {
	Name     string `pb:"1"`
	Powered  bool   `pb:"2"`
	Ready    bool   `pb:"3"`
	InPreset bool   `pb:"4"`
}

type Countermeasures struct {
	Type   CountermeasureType `pb:"1"`
	Amount uint32             `pb:"2"`
}

type WeaponsFrame struct {
	Settings        *WeaponsSettings  `pb:"1"`
	PresetIndex     uint32            `pb:"2"`
	PresetName      string            `pb:"3"`
	Weapons         []WeaponState     `pb:"4"`
	Countermeasures []Countermeasures `pb:"5"`
}

type GameEvent struct {
	Type GameEventType `pb:"1"`
}

type EventsFrame struct {
	Events []GameEvent `pb:"1"`
}

type AxisFeedback struct {
	Resistance float32 `pb:"1"`
	Damping    float32 `pb:"2"`
}

type FeedbackAxes struct {
	X *AxisFeedback `pb:"1"`
	Y *AxisFeedback `pb:"2"`
	Z *AxisFeedback `pb:"3"`
}

type ForceFeedbackFrame struct {
	Angular     *FeedbackAxes `pb:"2"` // x pitch, y roll, z yaw
	Linear      *FeedbackAxes `pb:"3"` // x lateral, y longitudinal, z vertical
	Gunfire     float32       `pb:"4"`
	StickShaker float32       `pb:"5"`
}

type LocationName struct {
	ID          string `pb:"1"`
	DisplayName string `pb:"2"`
}

type ActorLocation struct {
	Hierarchy    []LocationName `pb:"1"` // outermost first
	Jurisdiction *LocationName  `pb:"2"`
	Armistice    bool           `pb:"3"`
}

type VehicleQuantumTravel struct {
	State              QuantumState  `pb:"1"`
	SpoolRatio         float32       `pb:"2"`
	CalibrationRatio   float32       `pb:"3"`
	Destination        *LocationName `pb:"4"`
	ETASeconds         *float32      `pb:"5"`
	RemainingDistanceM *float64      `pb:"6"`
}

type ActorVitals struct {
	Health            *Gauge  `pb:"1"`
	Oxygen            *Gauge  `pb:"2"`
	Hunger            *Gauge  `pb:"3"`
	Thirst            *Gauge  `pb:"4"`
	BodyTemperature   *Gauge  `pb:"5"`  // °C
	HeartRate         float32 `pb:"7"`  // bpm
	Gravity           float32 `pb:"8"`  // G
	Pressure          float32 `pb:"9"`  // atm
	IntoxicationLevel int32   `pb:"10"` // 0 sober .. 3 overdosed
}

type ActorEnvironment struct {
	ExternalTemperature  float32 `pb:"1"` // °C
	AmbientRadiationRate float32 `pb:"2"`
	BreathableAtmosphere bool    `pb:"3"`
}

type ContractObjective struct {
	Text string `pb:"1"`
}

type ContractDetails struct {
	ContractID          string             `pb:"1"`
	Title               string             `pb:"2"`
	GiverName           string             `pb:"3"`
	CurrentObjective    *ContractObjective `pb:"4"`
	ObjectivesCompleted uint32             `pb:"5"`
	ObjectivesTotal     uint32             `pb:"6"`
	EndsAtUnixMs        *int64             `pb:"7"`
}

// ActorContract carries Details only in the first frame (or so) of each
// Revision; keep the last Details received until Revision changes.
type ActorContract struct {
	Revision uint32           `pb:"1"`
	Details  *ContractDetails `pb:"2"`
}

type ActorState struct {
	Locomotion      LocomotionState `pb:"1"`
	CrewRole        CrewRole        `pb:"2"`
	SeatName        string          `pb:"3"`
	UECBalance      int64           `pb:"4"`
	OperatorMode    *OperatorMode   `pb:"5"`
	Location        *ActorLocation  `pb:"6"`
	TrackedContract *ActorContract  `pb:"7"`
	CrimeStat       uint32          `pb:"8"`
	PlayerName      string          `pb:"9"`
}

type ActorFrame struct {
	Vitals      *ActorVitals      `pb:"1"`
	State       *ActorState       `pb:"2"`
	Environment *ActorEnvironment `pb:"3"`
}

type TurretFrame struct {
	LightAmplification bool `pb:"1"`
}

type VideoMemory struct {
	UsedMB   uint32 `pb:"1"`
	BudgetMB uint32 `pb:"2"`
}

type NetworkStats struct {
	PingMs            float32 `pb:"1"`
	PacketLossPercent float32 `pb:"2"`
	BitsPerSecondIn   uint32  `pb:"3"`
	BitsPerSecondOut  uint32  `pb:"4"`
}

type ServerPerformance struct {
	FPS            float32 `pb:"1"`
	MinFrameTimeMs float32 `pb:"2"`
	MaxFrameTimeMs float32 `pb:"3"`
	HitchCount     uint32  `pb:"4"`
}

type GameDebugInfo struct {
	FPS                float32            `pb:"1"`
	FrameTimeMs        float32            `pb:"2"`
	MainThreadMs       float32            `pb:"3"`
	RenderThreadMs     float32            `pb:"4"`
	GPUMs              *float32           `pb:"5"`
	VRAM               *VideoMemory       `pb:"6"`
	Network            *NetworkStats      `pb:"7"`
	Server             *ServerPerformance `pb:"8"`
	UniverseTimeUnixMs int64              `pb:"9"`
	ShardID            *string            `pb:"10"`
	ShardName          *string            `pb:"11"`
}

type GameFrame struct {
	State    GameState      `pb:"1"`
	MenuOpen bool           `pb:"2"`
	GameMode string         `pb:"3"`
	Debug    *GameDebugInfo `pb:"5"`
}

// The RPC messages of api.proto.

// StreamRequest is TelemetryStreamRequest; it has no fields.
type StreamRequest struct{}

// ListActionsRequest is ListTriggerableActionsRequest; it has no fields.
type ListActionsRequest struct{}

// TriggerRequest is TriggerGameActionRequest. HoldMs nil or 0 is a tap.
type TriggerRequest struct {
	ActionName string  `pb:"1"`
	HoldMs     *uint32 `pb:"2"`
}

// TriggerResponse is TriggerGameActionResponse.
type TriggerResponse struct {
	Status  TriggerStatus `pb:"1"`
	Message string        `pb:"2"`
}

// Action is a TriggerableAction: a game action TriggerGameAction accepts.
type Action struct {
	Name     string `pb:"1"`
	Category string `pb:"2"`
	Holdable bool   `pb:"3"`
}

// ListActionsResponse is ListTriggerableActionsResponse.
type ListActionsResponse struct {
	Actions []Action `pb:"1"`
}
