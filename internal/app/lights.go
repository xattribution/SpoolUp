package app

import (
	"context"
	"errors"
	"sync"

	"spoolup/internal/state"
	"spoolup/internal/telemetry"
)

// Lights is the lighting outputs (WLED, Hue, Govee, Razer Chroma, OpenRGB,
// Home Assistant) that follow the game: the internal/lights package
// implements it and cmd/spoolup plugs it in through Options.Lights. The
// Bridge's lights routes (PROTOCOL §8) call it; the core tells it about the
// game through Apply. It never presses anything.
type Lights interface {
	// Status is the Bridge's `lights` object.
	Status() LightsStatus
	// Discover looks for lights on the network and on this PC.
	Discover(ctx context.Context) ([]LightFound, error)
	// Save adds an output (empty ID) or updates one, and returns its id.
	Save(o LightConfig) (id string, err error)
	Remove(id string) error
	// Test shows a scene on one output: "identify", "calm", "caution",
	// "warning" or "critical".
	Test(ctx context.Context, id, scene string) error
	// Apply is told whenever the game's context or the alert severity
	// changes. It must not block: the core calls it from its alert path.
	Apply(sig LightSignal)
	Close()
}

// LightsStatus is the Bridge's `lights` object.
type LightsStatus struct {
	Outputs []LightOutput `json:"outputs"`
	// Mode is what the lights show now ("calm", "caution", "off", …), for
	// the Bridge; the lights package names it.
	Mode string `json:"mode"`
}

// LightOutput is one configured output.
type LightOutput struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Error   string `json:"error"` // a plain sentence when !OK, "" otherwise
	Enabled bool   `json:"enabled"`
}

// LightFound is a light Discover found, not yet saved.
type LightFound struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Host string `json:"host"`
	Port int    `json:"port"`
}

// LightConfig is what lights/save sends. Kinds: wled hue govee chroma openrgb
// homeassistant. Token is a secret (Home Assistant): never logged, never in
// the status.
type LightConfig struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Name       string   `json:"name"`
	Host       string   `json:"host"`
	Port       int      `json:"port"`
	URL        string   `json:"url"`
	Token      string   `json:"token"`
	Entities   []string `json:"entities"`
	Enabled    bool     `json:"enabled"`
	Brightness float64  `json:"brightness"` // 0..1; 0 means the output's own default
}

// LightSignal is the game as the lights see it.
type LightSignal struct {
	// Severity is the highest active alert: "", info, caution, warning, critical.
	Severity string `json:"severity"`
	// Context: offline, idle (menus, loading), armistice, flight, quantum,
	// combat, onfoot, dead.
	Context string `json:"context"`
	// Hit is true while the player's ship or body is taking hits.
	Hit bool `json:"hit"`
	// Shields is the shield level 0..1, -1 when unknown or not in a ship.
	Shields float64 `json:"shields"`
}

// LightScenes are the scenes lights/test takes.
var LightScenes = []string{"identify", "calm", "caution", "warning", "critical"}

// LightKinds are the kinds lights/save takes.
var LightKinds = []string{"wled", "hue", "govee", "chroma", "openrgb", "homeassistant"}

// errNoLights answers the lights routes when no lights package is plugged in.
var errNoLights = errors.New("Lighting isn't available in this build of SpoolUp.")

type noLights struct{}

func (noLights) Status() LightsStatus                           { return LightsStatus{Outputs: []LightOutput{}, Mode: "off"} }
func (noLights) Discover(context.Context) ([]LightFound, error) { return nil, errNoLights }
func (noLights) Save(LightConfig) (string, error)               { return "", errNoLights }
func (noLights) Remove(string) error                            { return errNoLights }
func (noLights) Test(context.Context, string, string) error     { return errNoLights }
func (noLights) Apply(LightSignal)                              {}
func (noLights) Close()                                         {}

// lightsFeed remembers the last signal sent, so Apply is called on change only.
type lightsFeed struct {
	mu   sync.Mutex
	last LightSignal
	sent bool
}

// alertKeys the lights read as "taking hits" and as combat.
var (
	hitAlertKeys    = map[string]bool{"hit": true}
	combatAlertKeys = map[string]bool{"hit": true, "missile": true}
)

// lightSignal derives the lights' view from the state tree and the active
// alerts. Pure, so it is tested on its own.
//
//	offline    the game isn't running (or telemetry is off and nothing is known)
//	idle       the front end, loading, or in game with nothing known yet
//	dead       the character died or is downed
//	combat     a hit or missile alert or annunciator, or any warning+ alert
//	quantum    quantum travel
//	armistice  inside an armistice zone
//	flight     in a vehicle seat
//	onfoot     otherwise in game
func lightSignal(link state.Link, t lightView, severity string, alerts []string) LightSignal {
	sig := LightSignal{Severity: severity, Shields: -1}
	for _, k := range alerts {
		if hitAlertKeys[k] {
			sig.Hit = true
		}
	}
	if t.shieldsKnown {
		sig.Shields = t.shields
	}
	switch {
	case link.Game == "" || link.Game == "offline":
		sig.Context = "offline"
		return sig
	case link.Game == "frontend" || link.Game == "loading":
		sig.Context = "idle"
		return sig
	}
	combat := sevRank[severity] >= sevRank["warning"] || t.annHit || t.annMissile
	for _, k := range alerts {
		if combatAlertKeys[k] {
			combat = true
		}
	}
	switch {
	case !t.meKnown:
		// In game by the process, but telemetry knows nothing about the
		// character: nothing to show but "the game is on".
		sig.Context = "idle"
		if combat {
			sig.Context = "combat"
		}
	case t.dead:
		sig.Context = "dead"
	case combat:
		sig.Context = "combat"
	case t.quantum:
		sig.Context = "quantum"
	case t.armistice:
		sig.Context = "armistice"
	case t.inShip || t.seated:
		sig.Context = "flight"
	default:
		sig.Context = "onfoot"
	}
	return sig
}

// lightView is what lightSignal reads from the state tree.
type lightView struct {
	meKnown, dead, armistice, seated, inShip, quantum bool
	annHit, annMissile                                bool
	shieldsKnown                                      bool
	shields                                           float64
}

// annActive: an annunciator other than nominal (0) or off (1) is lit.
func annActive(v any) bool {
	n, ok := v.(float64)
	if !ok {
		if i, ok2 := v.(int); ok2 {
			n, ok = float64(i), true
		}
	}
	return ok && n >= 2
}

// telemetrySupported: the game has Game Telemetry from 5.0 on; a game that
// listed actions or answered the stream has it whatever its version says.
func telemetrySupported(version string, st telemetry.Status, listed int) *bool {
	yes, no := true, false
	if listed > 0 {
		return &yes
	}
	switch st {
	case telemetry.Live, telemetry.Stale, telemetry.Denied:
		return &yes
	}
	major, ok := majorOf(version)
	if !ok {
		return nil
	}
	if major >= 5 {
		return &yes
	}
	return &no
}

func majorOf(v string) (int, bool) {
	n, digits := 0, 0
	for _, r := range v {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
		digits++
	}
	return n, digits > 0
}
