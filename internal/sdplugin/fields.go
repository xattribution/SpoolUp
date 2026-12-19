package sdplugin

import (
	"math"
	"strconv"
	"time"
)

// A gauge field is one live number a Gauge key or a dial can show.
type field struct {
	ID      string
	Label   string // for the property inspector
	Caption string // on the key
	Path    string
	Ratio   bool // the value is 0..1, shown as a percentage with a bar
	HighBad bool // a high value is the bad one (ping)
	// Low and Crit are the default thresholds in shown units (percent for a
	// ratio); 0 is none.
	Low, Crit float64
	// TapeStep is the dial tape's units per tick; 0 is no tape.
	TapeStep float64
	format   func(v float64) (value, unit string)
}

func pct(v float64) (string, string) {
	return strconv.Itoa(int(math.Round(v * 100))), "%"
}

func whole(unit string) func(float64) (string, string) {
	return func(v float64) (string, string) { return strconv.Itoa(int(math.Round(v))), unit }
}

func oneDecimal(unit string) func(float64) (string, string) {
	return func(v float64) (string, string) { return strconv.FormatFloat(v, 'f', 1, 64), unit }
}

// meters shows a distance in m up to 10 km, then in km.
func meters(v float64) (string, string) {
	switch a := math.Abs(v); {
	case a < 10000:
		return strconv.Itoa(int(math.Round(v))), "m"
	case a < 100000:
		return strconv.FormatFloat(v/1000, 'f', 1, 64), "km"
	case a < 1e7:
		return strconv.Itoa(int(math.Round(v / 1000))), "km"
	}
	return strconv.FormatFloat(v/1e6, 'f', 1, 64), "Mm"
}

func signed(unit string) func(float64) (string, string) {
	return func(v float64) (string, string) {
		n := int(math.Round(v))
		if n > 0 {
			return "+" + strconv.Itoa(n), unit
		}
		return strconv.Itoa(n), unit
	}
}

func heading(v float64) (string, string) {
	n := int(math.Round(v)) % 360
	if n < 0 {
		n += 360
	}
	return strconv.Itoa(n), "°"
}

func money(v float64) (string, string) {
	switch a := math.Abs(v); {
	case a >= 1e9:
		return strconv.FormatFloat(v/1e9, 'f', 2, 64) + "B", "aUEC"
	case a >= 1e6:
		return strconv.FormatFloat(v/1e6, 'f', 2, 64) + "M", "aUEC"
	case a >= 1e5:
		return strconv.FormatFloat(v/1e3, 'f', 0, 64) + "k", "aUEC"
	}
	return strconv.Itoa(int(math.Round(v))), "aUEC"
}

var fields = []*field{
	{ID: "hull", Label: "Hull", Caption: "Hull", Path: "ship.hull", Ratio: true, Low: 50, Crit: 25, format: pct},
	{ID: "shields", Label: "Shields", Caption: "Shields", Path: "ship.shields.level", Ratio: true, Low: 50, Crit: 25, format: pct},
	{ID: "h2", Label: "Hydrogen fuel", Caption: "Hydrogen", Path: "ship.h2", Ratio: true, Low: 25, Crit: 10, format: pct},
	{ID: "qt", Label: "Quantum fuel", Caption: "Quantum", Path: "ship.qt", Ratio: true, Low: 25, Crit: 10, format: pct},
	{ID: "boost", Label: "Boost", Caption: "Boost", Path: "ship.boost.res", Ratio: true, Low: 25, Crit: 10, format: pct},
	{ID: "speed", Label: "Speed", Caption: "Speed", Path: "ship.speed", TapeStep: 10, format: whole("m/s")},
	{ID: "alt", Label: "Altitude", Caption: "Altitude", Path: "ship.alt", TapeStep: 50, format: meters},
	{ID: "ralt", Label: "Radar altitude", Caption: "Radar alt", Path: "ship.ralt", TapeStep: 10, format: meters},
	{ID: "vs", Label: "Vertical speed", Caption: "Vertical", Path: "ship.vs", TapeStep: 5, format: signed("m/s")},
	{ID: "hdg", Label: "Heading", Caption: "Heading", Path: "ship.hdg", TapeStep: 10, format: heading},
	{ID: "g", Label: "G-force", Caption: "G", Path: "ship.g", format: oneDecimal("G")},
	{ID: "hp", Label: "Health", Caption: "Health", Path: "me.hp", Ratio: true, Low: 50, Crit: 25, format: pct},
	{ID: "o2", Label: "Oxygen", Caption: "Oxygen", Path: "me.o2", Ratio: true, Low: 35, Crit: 20, format: pct},
	{ID: "food", Label: "Hunger", Caption: "Food", Path: "me.food", Ratio: true, Low: 30, Crit: 15, format: pct},
	{ID: "water", Label: "Thirst", Caption: "Water", Path: "me.water", Ratio: true, Low: 30, Crit: 15, format: pct},
	{ID: "decoy", Label: "Decoys", Caption: "Decoys", Path: "weapons.cm.decoy", Low: 4, Crit: 0.5, format: whole("")},
	{ID: "noise", Label: "Noise", Caption: "Noise", Path: "weapons.cm.noise", Low: 2, Crit: 0.5, format: whole("")},
	{ID: "uec", Label: "aUEC wallet", Caption: "Wallet", Path: "me.uec", format: money},
	{ID: "fps", Label: "Frame rate", Caption: "Frame rate", Path: "game.fps", Low: 30, Crit: 20, format: whole("fps")},
	{ID: "ping", Label: "Ping", Caption: "Ping", Path: "game.ping", HighBad: true, Low: 120, Crit: 250, format: whole("ms")},
	{ID: "sfps", Label: "Server frame rate", Caption: "Server", Path: "game.sfps", Low: 10, Crit: 5, format: oneDecimal("fps")},
	{ID: "temp", Label: "Body temperature", Caption: "Body temp", Path: "me.temp", format: oneDecimal("°C")},
	{ID: "bpm", Label: "Heart rate", Caption: "Heart", Path: "me.bpm", HighBad: true, Low: 140, Crit: 170, format: whole("bpm")},
}

func fieldByID(id string) *field {
	for _, f := range fields {
		if f.ID == id {
			return f
		}
	}
	return nil
}

// lamps are the ten annunciators of ship.ann, in the game's panel order.
var lamps = []struct{ ID, Code, Label string }{
	{"pwr", "PWR", "Power"}, {"wpn", "WPN", "Weapons"}, {"thr", "THR", "Thrusters"}, {"shld", "SHLD", "Shields"},
	{"cool", "COOL", "Coolers"}, {"qdrv", "QDRV", "Quantum drive"}, {"radr", "RADR", "Radar"},
	{"prox", "PROX", "Proximity"}, {"hit", "HIT", "Hit"}, {"misl", "MISL", "Missile"},
}

// infoFields are what an Info key can show.
var infoFields = []struct{ ID, Label string }{
	{"location", "Location"}, {"juris", "Jurisdiction"}, {"crime", "CrimeStat"}, {"contract", "Contract"},
	{"ship", "Ship name"}, {"op", "Operator mode"}, {"mm", "Master mode"},
}

// opModes are the operator modes the Operator mode dial offers, with the
// action that asks for each.
var opModes = []struct{ ID, Name, Action string }{
	{"flight", "Flight", "v_set_flight_mode"}, {"combat", "Guns", "v_set_guns_mode"},
	{"missile", "Missiles", "v_set_missile_mode"}, {"scan", "Scan", "v_set_scan_mode"},
	{"mining", "Mining", "v_set_mining_mode"}, {"salvage", "Salvage", "v_set_salvage_mode"},
	{"qnav", "Quantum", "v_set_quantum_mode"}, {"refuel", "Refuel", "v_set_refuel_mode"},
}

func opName(id string) string {
	for _, m := range opModes {
		if m.ID == id {
			return m.Name
		}
	}
	switch id {
	case "turret":
		return "Turret"
	case "inactive":
		return "Inactive"
	}
	return id
}

// powerSystems are the Power dial's three switches.
var powerSystems = []struct{ Label, Path, Action string }{
	{"WPN", "ship.power.weapons", "v_power_toggle_weapons"},
	{"THR", "ship.power.engines", "v_power_toggle_thrusters"},
	{"SHD", "ship.power.shgen", "v_power_toggle_shields"},
}

// The dials and what they rotate through.
var (
	instrumentTabs = []string{"speed", "alt", "hdg", "vs", "g"}
	shipTabs       = []string{"hull", "shields", "h2", "qt", "boost"}
)

// engageAction starts, aligns and jumps the quantum drive; it is a hold.
const engageAction = "v_toggle_qdrive_engagement"

// stepFn is one thing the Camera dial does. Its rotation presses Dec or Inc
// once per detent the player turns (PROTOCOL §7): these are the only actions
// a dial's rotation ever presses. Push presses Push once (or holds it, for a
// hold action, while the dial stays in).
type stepFn struct {
	ID, Name         string
	Dec, Inc         string
	DecWord, IncWord string
	Push, PushWord   string
}

var cameraFns = []stepFn{
	{"zoom", "Zoom", "v_view_zoom_out", "v_view_zoom_in", "Out", "In", "v_view_cycle_fwd", "View"},
	{"fov", "FOV", "view_fov_out", "view_fov_in", "Out", "In", "view_restore_defaults", "Reset"},
	{"orbit", "Orbit", "v_view_yaw_left", "v_view_yaw_right", "Left", "Right", "v_view_mode", "Mode"},
	{"tilt", "Tilt", "v_view_pitch_down", "v_view_pitch_up", "Down", "Up", "v_view_freelook_mode", "Freelook"},
	{"dof", "Depth of field", "view_fstop_out", "view_fstop_in", "Less", "More", "view_restore_defaults", "Reset"},
	{"height", "Height", "view_move_target_z_neg", "view_move_target_z_pos", "Down", "Up", "view_restore_defaults", "Reset"},
}

func cameraFn(sel int) stepFn {
	n := len(cameraFns)
	return cameraFns[((sel%n)+n)%n]
}

func cameraFnIndex(id string) int {
	for i, f := range cameraFns {
		if f.ID == id {
			return i
		}
	}
	return -1
}

// stepEvery is the fastest a dial presses: ten detents a second. A detent
// that comes sooner is dropped, never queued, so a fast spin can't leave a
// backlog of presses behind it.
const stepEvery = 100 * time.Millisecond

// The saved camera views: a View key loads its view on a short press and
// saves the current one into it once held for saveAfter.
const (
	loadViewAction = "view_load_view_"
	saveViewAction = "view_save_view_"
	saveAfter      = 700 * time.Millisecond
)

// countOf names the count a countermeasure key shows after its label.
var countOf = map[string]string{
	"v_weapon_countermeasure_decoy_launch": "weapons.cm.decoy",
	"v_weapon_countermeasure_noise_launch": "weapons.cm.noise",
}

// morePages are the pages a More key goes through in turn: the ones the
// 15-key's page row has no key for.
var morePages = []string{"systems", "camera"}

// morePage is where a More key goes from page: the next of morePages.
func morePage(page int, c *Catalog) string {
	for i, id := range morePages {
		if c.PageIndex(id) == page {
			return morePages[(i+1)%len(morePages)]
		}
	}
	return morePages[0]
}

// extraPages follow the stations in every SpoolUp profile: pages the
// player chooses by hand and following never picks.
var extraPages = []struct{ ID, Label, Icon string }{
	{"camera", "Camera", "camera-controls"},
}
