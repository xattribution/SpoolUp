// Package catalog loads the action catalog (data/actions.json), the deck's
// stations (data/stations.json) and the game's triggerable-action snapshot
// (data/triggerable.json), checks them, and indexes the actions by id for the
// press path (PROTOCOL §5).
//
// The catalog is data the deck and the core share, so a mistake in it should
// stop the core at start (and fail the tests) rather than surface as a button
// that quietly does nothing.
package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"spoolup/internal/keys"
)

// Modes of an action (PROTOCOL §5).
const (
	ModeTap   = "tap"   // one press, released at once
	ModeHold  = "hold"  // down while the player holds the control
	ModeTimed = "timed" // one press held for MS milliseconds
)

// Action is one catalog entry, as far as the core needs it. The deck reads
// the full entry from the raw JSON.
type Action struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Mode  string `json:"mode"`
	MS    int    `json:"ms"`
	Tone  string `json:"tone"`
	// Focus: even through the game's own action path, a press needs Star
	// Citizen to be the window in front, so a device in another room can't
	// eject the pilot while they are alt-tabbed. Set in the file for the
	// listed actions and at load for every "danger" action.
	Focus bool `json:"focus"`
	// Keys is Star Citizen's default keyboard bind, "" when it has none.
	Keys string `json:"keys"`
	// ProfileKey is the key SpoolUp's optional keybind profile gives an action
	// that has no default; it only counts once the player's binds have it.
	ProfileKey string `json:"profileKey"`
	// Map is the action map the action lives in, for reading the player's binds.
	Map string `json:"map"`
	// Trigger says the game's telemetry service lists the action (snapshot).
	Trigger bool       `json:"trigger"`
	State   *StateSpec `json:"state"`
	Pair    *Pair      `json:"pair"`
	// Common marks an action players use all the time: the deck keeps every
	// one within a tap (checked by the deck's reach check).
	Common bool `json:"common"`
}

// StateSpec is how a client tells whether a toggle is on: a state path, or an
// assumed toggle group the core flips when the action is pressed.
type StateSpec struct {
	Path    string          `json:"path"`
	On      json.RawMessage `json:"on"`
	NA      json.RawMessage `json:"na"`
	Assumed string          `json:"assumed"`
	// Set, for explicit on/off actions of an assumed group: true or false.
	Set *bool `json:"set"`
}

// Pair names the explicit on and off actions of a toggle.
type Pair struct {
	On  string `json:"on"`
	Off string `json:"off"`
}

// Catalog is the loaded, checked catalog. It never changes once loaded; a new
// one is loaded instead (dev mode), and Rev tells them apart.
type Catalog struct {
	actions []*Action
	byID    map[string]*Action
	// triggerable is the snapshot of the game's list: name -> category.
	triggerable map[string]string
	rev         string
	message     []byte // the protocol's `catalog` message, encoded once
	stations    int
}

// Files the catalog is read from, relative to the data folder.
const (
	ActionsFile     = "actions.json"
	StationsFile    = "stations.json"
	TriggerableFile = "triggerable.json"
)

// Load reads and checks the catalog from a data folder (the embedded data/ or
// os.DirFS in dev mode).
func Load(data fs.FS) (*Catalog, error) {
	actionsRaw, err := fs.ReadFile(data, ActionsFile)
	if err != nil {
		return nil, err
	}
	stationsRaw, err := fs.ReadFile(data, StationsFile)
	if err != nil {
		return nil, err
	}
	trigRaw, err := fs.ReadFile(data, TriggerableFile)
	if err != nil {
		return nil, err
	}
	return Parse(actionsRaw, stationsRaw, trigRaw)
}

// Parse is Load on bytes already read.
func Parse(actionsRaw, stationsRaw, triggerableRaw []byte) (*Catalog, error) {
	var af struct {
		Rev     int               `json:"rev"`
		Actions []json.RawMessage `json:"actions"`
	}
	if err := json.Unmarshal(actionsRaw, &af); err != nil {
		return nil, fmt.Errorf("catalog: %s: %w", ActionsFile, err)
	}
	if len(af.Actions) == 0 {
		return nil, fmt.Errorf("catalog: %s has no actions", ActionsFile)
	}
	c := &Catalog{byID: make(map[string]*Action, len(af.Actions)), triggerable: map[string]string{}}
	var errs []error
	for i, raw := range af.Actions {
		var a Action
		if err := json.Unmarshal(raw, &a); err != nil {
			errs = append(errs, fmt.Errorf("action %d: %w", i, err))
			continue
		}
		if err := a.check(); err != nil {
			errs = append(errs, err)
			continue
		}
		if c.byID[a.ID] != nil {
			errs = append(errs, fmt.Errorf("action %s: listed twice", a.ID))
			continue
		}
		if a.Tone == "danger" {
			a.Focus = true
		}
		c.byID[a.ID] = &a
		c.actions = append(c.actions, &a)
	}
	for _, a := range c.actions {
		if a.Pair == nil {
			continue
		}
		for _, id := range []string{a.Pair.On, a.Pair.Off} {
			if id != "" && c.byID[id] == nil {
				errs = append(errs, fmt.Errorf("action %s: pair names unknown action %q", a.ID, id))
			}
		}
	}

	var tf struct {
		Actions []struct {
			Name     string `json:"name"`
			Category string `json:"category"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(triggerableRaw, &tf); err != nil {
		errs = append(errs, fmt.Errorf("%s: %w", TriggerableFile, err))
	}
	for _, t := range tf.Actions {
		c.triggerable[t.Name] = t.Category
	}

	var sf struct {
		Stations []struct {
			ID      string `json:"id"`
			Widgets []struct {
				Kind    string          `json:"kind"`
				Actions json.RawMessage `json:"actions"`
				Groups  []struct {
					Actions json.RawMessage `json:"actions"`
				} `json:"groups"`
			} `json:"widgets"`
		} `json:"stations"`
		Quickbar map[string][]string `json:"quickbar"`
	}
	if err := json.Unmarshal(stationsRaw, &sf); err != nil {
		errs = append(errs, fmt.Errorf("%s: %w", StationsFile, err))
	}
	if len(sf.Stations) == 0 {
		errs = append(errs, fmt.Errorf("%s has no stations", StationsFile))
	}
	seen := map[string]bool{}
	for _, st := range sf.Stations {
		if st.ID == "" || seen[st.ID] {
			errs = append(errs, fmt.Errorf("%s: station id %q missing or repeated", StationsFile, st.ID))
		}
		seen[st.ID] = true
		for _, w := range st.Widgets {
			if w.Kind == "" {
				errs = append(errs, fmt.Errorf("station %s: a widget without a kind", st.ID))
			}
			lists := []json.RawMessage{w.Actions}
			for _, g := range w.Groups {
				lists = append(lists, g.Actions)
			}
			for _, l := range lists {
				for _, id := range widgetActions(l) {
					if c.byID[id] == nil {
						errs = append(errs, fmt.Errorf("station %s: widget %s names unknown action %q", st.ID, w.Kind, id))
					}
				}
			}
		}
	}
	for where, ids := range sf.Quickbar {
		for _, id := range ids {
			if c.byID[id] == nil {
				errs = append(errs, fmt.Errorf("%s: quickbar.%s names unknown action %q", StationsFile, where, id))
			}
		}
	}
	c.stations = len(sf.Stations)
	if len(errs) > 0 {
		return nil, fmt.Errorf("catalog: %w", errors.Join(errs...))
	}

	// rev changes whenever any of the three files does, so a client can tell
	// a reloaded catalog from the one it has.
	sum := sha256.New()
	sum.Write(actionsRaw)
	sum.Write(stationsRaw)
	sum.Write(triggerableRaw)
	c.rev = fmt.Sprintf("%d-%s", af.Rev, hex.EncodeToString(sum.Sum(nil)[:6]))

	var stations struct {
		Stations  json.RawMessage `json:"stations"`
		Quickbar  json.RawMessage `json:"quickbar"`
		Shortcuts json.RawMessage `json:"shortcuts"`
	}
	_ = json.Unmarshal(stationsRaw, &stations)
	actionsList, err := compact(actionsRaw, "actions")
	if err != nil {
		return nil, err
	}
	stationsList, err := compactRaw(stations.Stations)
	if err != nil {
		return nil, err
	}
	// the quick bar and the lamp shortcuts travel beside the stations (PROTOCOL §3)
	quickbar, shortcuts := json.RawMessage("null"), json.RawMessage("null")
	if len(stations.Quickbar) > 0 {
		if quickbar, err = compactRaw(stations.Quickbar); err != nil {
			return nil, err
		}
	}
	if len(stations.Shortcuts) > 0 {
		if shortcuts, err = compactRaw(stations.Shortcuts); err != nil {
			return nil, err
		}
	}
	msg, err := json.Marshal(struct {
		T         string          `json:"t"`
		Actions   json.RawMessage `json:"actions"`
		Stations  json.RawMessage `json:"stations"`
		Quickbar  json.RawMessage `json:"quickbar"`
		Shortcuts json.RawMessage `json:"shortcuts"`
		Rev       string          `json:"rev"`
	}{"catalog", actionsList, stationsList, quickbar, shortcuts, c.rev})
	if err != nil {
		return nil, err
	}
	c.message = msg
	return c, nil
}

// widgetActions lists the action ids a widget names: a list of ids or an
// object of key -> id.
func widgetActions(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return list
	}
	var m map[string]string
	if json.Unmarshal(raw, &m) == nil {
		out := make([]string, 0, len(m))
		for _, id := range m {
			out = append(out, id)
		}
		return out
	}
	return nil
}

func compact(raw []byte, field string) (json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return compactRaw(m[field])
}

func compactRaw(raw json.RawMessage) (json.RawMessage, error) {
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func (a *Action) check() error {
	if a.ID == "" {
		return errors.New("an action without an id")
	}
	bad := func(format string, args ...any) error {
		return fmt.Errorf("action %s: %s", a.ID, fmt.Sprintf(format, args...))
	}
	switch a.Mode {
	case ModeTap, ModeHold:
	case ModeTimed:
		if a.MS <= 0 {
			return bad("timed without ms")
		}
	default:
		return bad("unknown mode %q", a.Mode)
	}
	if a.MS < 0 || a.MS > 10000 {
		return bad("ms %d out of range", a.MS)
	}
	switch a.Tone {
	case "neutral", "go", "caution", "danger":
	default:
		return bad("unknown tone %q", a.Tone)
	}
	for _, k := range []string{a.Keys, a.ProfileKey} {
		if strings.TrimSpace(k) == "" {
			continue
		}
		if combo, err := keys.ParseCombo(k); err != nil {
			return bad("keys %q: %v", k, err)
		} else if combo.IsMouse() {
			// the catalog names keyboard keys; a mouse bind is the player's own
			return bad("keys %q: a mouse button, not a key", k)
		}
	}
	if s := a.State; s != nil {
		switch {
		case s.Path != "" && s.Assumed != "":
			return bad("state has both a path and an assumed group")
		case s.Path == "" && s.Assumed == "":
			return bad("state has neither a path nor an assumed group")
		case s.Set != nil && s.Assumed == "":
			return bad("state.set without an assumed group")
		}
	}
	return nil
}

// Get returns an action by id, nil when the catalog has none.
func (c *Catalog) Get(id string) *Action { return c.byID[id] }

// Actions lists the actions in catalog order.
func (c *Catalog) Actions() []*Action { return c.actions }

// Len is the number of actions.
func (c *Catalog) Len() int { return len(c.actions) }

// Stations is the number of stations.
func (c *Catalog) Stations() int { return c.stations }

// Rev identifies this catalog's content.
func (c *Catalog) Rev() string { return c.rev }

// Message is the protocol's `catalog` message ({t, actions, stations, rev}),
// encoded once. Don't modify it.
func (c *Catalog) Message() []byte { return c.message }

// SnapshotTriggerable reports whether the shipped snapshot of the game's list
// has the action. The game's own ListTriggerableActions answer wins once
// telemetry is live; this is for showing what to expect before then.
func (c *Catalog) SnapshotTriggerable(id string) bool {
	_, ok := c.triggerable[id]
	return ok
}

// SnapshotTriggerableCount is the size of the shipped snapshot.
func (c *Catalog) SnapshotTriggerableCount() int { return len(c.triggerable) }

// AssumedGroups lists the assumed toggle groups the catalog uses.
func (c *Catalog) AssumedGroups() []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range c.actions {
		if a.State != nil && a.State.Assumed != "" && !seen[a.State.Assumed] {
			seen[a.State.Assumed] = true
			out = append(out, a.State.Assumed)
		}
	}
	return out
}
