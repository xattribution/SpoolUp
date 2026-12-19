package store

import (
	"bytes"
	"encoding/json"
	"sort"
)

// Tag says where a field's value came from. Every field of every entity
// carries one, so a deck can draw it and an import can decide which side of a
// disagreement to keep.
type Tag string

const (
	Seen    Tag = "seen"    // the game's telemetry
	Logged  Tag = "logged"  // a line in Game.log (or a community data file)
	Told    Tag = "told"    // the player: a tap, a correction, a file they imported
	Est     Tag = "est"     // SpoolUp's own inference
	Unknown Tag = "unknown" // nothing yet
)

// Rank orders tags for merging: TOLD > SEEN > LOGGED > EST > UNKNOWN. The
// player's word beats the game's because the player is the one who sees the
// hold; telemetry beats the log because it is the game's state, not a
// notification about it.
func Rank(t Tag) int {
	switch t {
	case Told:
		return 4
	case Seen:
		return 3
	case Logged:
		return 2
	case Est:
		return 1
	}
	return 0
}

// ValidTag reports whether t is one of the five tags.
func ValidTag(t Tag) bool {
	switch t {
	case Seen, Logged, Told, Est, Unknown:
		return true
	}
	return false
}

// Field is one value with its evidence: where it came from (T, Src) and when
// (At, game time in ms).
type Field struct {
	V   json.RawMessage `json:"v"`
	T   Tag             `json:"t,omitempty"`
	Src string          `json:"src,omitempty"`
	At  int64           `json:"at,omitempty"`
}

// Same reports whether two fields hold the same value (evidence aside).
func (f Field) Same(o Field) bool { return bytes.Equal(f.V, o.V) }

// Was is a value a field had before something replaced it: the trail a deck
// shows when the player asks why a value changed.
type Was struct {
	F string `json:"f"`
	Field
}

// Entity is one record of any kind: a ship, a place, a contract… Fields are
// evidence-tagged values; Trail keeps the last few replaced values.
type Entity struct {
	Kind    string           `json:"k"`
	ID      string           `json:"id"`
	F       map[string]Field `json:"f"`
	Trail   []Was            `json:"trail,omitempty"`
	Created uint64           `json:"c"` // the seq that created it: eviction order
}

// Get returns a field and whether it is there.
func (e *Entity) Get(name string) (Field, bool) {
	f, ok := e.F[name]
	return f, ok
}

// Str, Num, Bool read a field's value; the zero value when absent or of another type.
func (e *Entity) Str(name string) string {
	var s string
	if f, ok := e.F[name]; ok {
		_ = json.Unmarshal(f.V, &s)
	}
	return s
}

func (e *Entity) Num(name string) float64 {
	var n float64
	if f, ok := e.F[name]; ok {
		_ = json.Unmarshal(f.V, &n)
	}
	return n
}

func (e *Entity) Bool(name string) bool {
	var b bool
	if f, ok := e.F[name]; ok {
		_ = json.Unmarshal(f.V, &b)
	}
	return b
}

// TagOf is a field's tag, Unknown when absent.
func (e *Entity) TagOf(name string) Tag {
	if f, ok := e.F[name]; ok && f.T != "" {
		return f.T
	}
	return Unknown
}

// Clone copies e so the copy shares nothing mutable with it.
func (e *Entity) Clone() Entity {
	out := Entity{Kind: e.Kind, ID: e.ID, Created: e.Created, F: make(map[string]Field, len(e.F))}
	for k, f := range e.F {
		out.F[k] = f // RawMessages are never changed in place, only replaced
	}
	if len(e.Trail) > 0 {
		out.Trail = append([]Was(nil), e.Trail...)
	}
	return out
}

// Decode fills v (a pointer to a struct with json tags named after the fields)
// from the entity's values, ignoring the evidence.
func (e *Entity) Decode(v any) error {
	b := make([]byte, 0, 256)
	b = append(b, '{')
	names := make([]string, 0, len(e.F))
	for k := range e.F {
		names = append(names, k)
	}
	sort.Strings(names)
	for i, k := range names {
		if i > 0 {
			b = append(b, ',')
		}
		kb, _ := json.Marshal(k)
		b = append(b, kb...)
		b = append(b, ':')
		if len(e.F[k].V) == 0 {
			b = append(b, "null"...)
		} else {
			b = append(b, e.F[k].V...)
		}
	}
	b = append(b, '}')
	return json.Unmarshal(b, v)
}

// Key is kind|id, unique across the store.
func Key(kind, id string) string { return kind + "|" + id }

// ---------- kinds ----------

// Privacy classes of fields a bundle leaves out unless asked (§8.4).
type Privacy string

const (
	Public Privacy = ""
	Player Privacy = "player" // the player's handle
	Wallet Privacy = "wallet" // balances and payout amounts
	Notes  Privacy = "notes"  // notes, the player's and the assistant's
)

// KindSpec describes one kind of entity: how many are kept (the oldest go
// first, so memory and the snapshot stay bounded), which fields are private,
// and the longest a list field may grow.
type KindSpec struct {
	Name    string
	Cap     int
	Private map[string]Privacy // field → class
	All     Privacy            // the whole kind (notes)
	Lists   map[string]int     // list field → most elements kept
	// Text fields are cut to this many bytes (0: 4096).
	MaxText int
}

// Kinds every SpoolUp module shares. Modules add their own with Register.
const (
	KShip     = "ship"
	KPlace    = "place"
	KLeg      = "leg"
	KContract = "contract"
	KLine     = "line" // a cargo line: one commodity, one pickup, one drop
	KRun      = "run"
	KStop     = "stop"
	KPayout   = "payout"
	KPref     = "pref"
	KNote     = "note"
	KProposal = "proposal"
	KMeta     = "meta" // cursors and module bookkeeping
)

var kinds = map[string]*KindSpec{}

// Register adds a kind; registering a name twice replaces it (tests).
func Register(k KindSpec) {
	if k.MaxText == 0 {
		k.MaxText = 4096
	}
	kinds[k.Name] = &k
}

// Spec returns a kind's description, nil for a kind nobody registered.
func Spec(kind string) *KindSpec { return kinds[kind] }

// KindNames lists the registered kinds, sorted.
func KindNames() []string {
	out := make([]string, 0, len(kinds))
	for k := range kinds {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func init() {
	Register(KindSpec{Name: KShip, Cap: 500})
	Register(KindSpec{Name: KPlace, Cap: 5000})
	Register(KindSpec{Name: KLeg, Cap: 20000, Lists: map[string]int{"samples": 32}})
	Register(KindSpec{Name: KContract, Cap: 5000, Private: map[string]Privacy{"player": Player}})
	Register(KindSpec{Name: KLine, Cap: 20000})
	Register(KindSpec{Name: KRun, Cap: 2000, Private: map[string]Privacy{
		"player": Player, "uecStart": Wallet, "uecEnd": Wallet, "earned": Wallet}, Lists: map[string]int{"journal": 200}})
	Register(KindSpec{Name: KStop, Cap: 20000})
	Register(KindSpec{Name: KPayout, Cap: 10000, Private: map[string]Privacy{"amount": Wallet, "balance": Wallet}})
	Register(KindSpec{Name: KPref, Cap: 2000})
	Register(KindSpec{Name: KNote, Cap: 2000, All: Notes, MaxText: 2000})
	Register(KindSpec{Name: KProposal, Cap: 200})
	Register(KindSpec{Name: KMeta, Cap: 100})
}

// ---------- typed views ----------
//
// The shapes modules read entities into with Entity.Decode. The store itself
// never needs them: it keeps fields, so a newer module's fields survive an
// older one's round trip.

// Ship is a hull in the player's fleet.
type Ship struct {
	Class    string `json:"class"`    // the game's class name when known (telemetry), else ""
	Name     string `json:"name"`     // display name ("Crusader C2 Hercules Starlifter")
	Maker    string `json:"maker"`    // manufacturer
	Nickname string `json:"nickname"` // the player's name for it
	Cap      int    `json:"cap"`      // cargo SCU
	Grid     string `json:"grid"`     // grid notes ("2×4×2 + 1×1×1")
	Source   string `json:"source"`   // file, paste, tick, live
	Selected bool   `json:"selected"`
}

// Place is a location: a station, a city, an outpost, a body.
type Place struct {
	Name     string   `json:"name"`
	Code     string   `json:"code"`
	Body     string   `json:"body"`   // the planet or moon it is on or near
	System   string   `json:"system"` // star system
	Kind     string   `json:"kind"`   // station, city, outpost, body, system
	Parent   string   `json:"parent"` // the next place up the game's hierarchy
	Aliases  []string `json:"aliases"`
	Elevator bool     `json:"elevator"`
	Juris    string   `json:"juris"`
}

// Sample is one measured leg: when, and how many seconds it took.
type Sample struct {
	At int64   `json:"at"`
	S  float64 `json:"s"`
	D  float64 `json:"d,omitempty"` // quantum distance in m when known
}

// Leg is a learned travel time between two places for one ship class.
type Leg struct {
	From    string   `json:"from"`
	To      string   `json:"to"`
	Class   string   `json:"class"`
	Samples []Sample `json:"samples"`
	QTDist  float64  `json:"qtDist"`
}

// Contract is one accepted contract.
type Contract struct {
	CID    string `json:"cid"`    // the game's contract (definition) id from telemetry
	MID    string `json:"mid"`    // Game.log MissionId: one per accepted instance
	Tag    string `json:"tag"`    // the line letter shown on decks (A, B…)
	Title  string `json:"title"`  //
	Giver  string `json:"giver"`  //
	Type   string `json:"type"`   // hauling, delivery…
	Pay    int64  `json:"pay"`    // aUEC promised
	Due    int64  `json:"due"`    // unix ms, 0 none
	State  string `json:"state"`  // open, aboard, delivered, paid, failed, abandoned, held
	Run    string `json:"run"`    // the run it belongs to
	Obj    string `json:"obj"`    // the current objective text as last seen
	Done   int    `json:"done"`   // objectives done
	Total  int    `json:"total"`  // objectives total
	Accept int64  `json:"accept"` // when it was accepted (unix ms)
	Link   string `json:"link"`   // how it was matched to telemetry: id, mid, title, time
	Conf   int    `json:"conf"`   // that match's confidence, 0..100
	Player string `json:"player"` // private
}

// Line is one cargo movement of a contract: N SCU of one commodity from a
// pickup to a drop.
type Line struct {
	Contract string `json:"contract"`
	Cargo    string `json:"cargo"`
	SCU      int    `json:"scu"`
	Boxes    int    `json:"boxes"`
	From     string `json:"from"` // place id ("" unknown)
	To       string `json:"to"`
	FromName string `json:"fromName"`
	ToName   string `json:"toName"`
	Moved    int    `json:"moved"` // SCU delivered so far
	State    string `json:"state"` // waiting, aboard, delivered, lost
	Raw      string `json:"raw"`   // objective text it was parsed from
}

// Run is one session of hauling.
type Run struct {
	Ship     string `json:"ship"` // fleet entity id
	Class    string `json:"class"`
	Cap      int    `json:"cap"`
	Started  int64  `json:"started"`
	Ended    int64  `json:"ended"`
	PlanRev  int    `json:"planRev"`
	State    string `json:"state"` // open, ended, recovery
	Player   string `json:"player"`
	UECStart int64  `json:"uecStart"`
	UECEnd   int64  `json:"uecEnd"`
	Earned   int64  `json:"earned"`
}

// Stop is a place a run visited or will visit.
type Stop struct {
	Run    string `json:"run"`
	Place  string `json:"place"`
	N      int    `json:"n"` // order in the run
	Arrive int64  `json:"arrive"`
	Depart int64  `json:"depart"`
	Ticked bool   `json:"ticked"` // the player ticked it done
}

// Payout is a balance change matched (or not) to a contract.
type Payout struct {
	Amount   int64  `json:"amount"`
	At       int64  `json:"at"`
	Contract string `json:"contract"` // "" unmatched
	Expected int64  `json:"expected"`
	Short    bool   `json:"short"`
	Balance  int64  `json:"balance"`
}

// Pref is a PREFER / AVOID / NEVER on a ship, place, leg, giver, type…
type Pref struct {
	Kind  string `json:"kind"`
	Key   string `json:"key"`
	Level string `json:"level"`
	Src   string `json:"src"`
}

// Note is free text the player or the assistant wrote.
type Note struct {
	Text   string `json:"text"`
	About  string `json:"about"` // kind|id it is attached to, "" none
	Author string `json:"author"`
}
