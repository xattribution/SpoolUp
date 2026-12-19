package sdplugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"

	"spoolup/internal/sdplugin/render"
)

// Action is one entry of the action catalog (data/actions.json, or the
// catalog the core sends). Only what the plugin uses is read.
type Action struct {
	ID    string            `json:"id"`
	Label string            `json:"label"`
	Short string            `json:"short"`
	I18n  map[string]string `json:"i18n"`
	Icon  string            `json:"icon"`
	Cat   string            `json:"cat"`
	Mode  string            `json:"mode"` // tap, hold, timed
	Tone  string            `json:"tone"` // neutral, go, caution, danger
	State *StateSpec        `json:"state"`
}

// StateSpec ties an action to the state it shows (PROTOCOL §5).
type StateSpec struct {
	Path    string `json:"path"`
	On      []any  `json:"on"`
	NA      []any  `json:"na"`
	Assumed string `json:"assumed"`
	Set     *bool  `json:"set"`
}

// Station is one of data/stations.json's stations, in profile page order.
type Station struct {
	ID      string          `json:"id"`
	Label   string          `json:"label"`
	Short   string          `json:"short"`
	Icon    string          `json:"icon"`
	I18n    json.RawMessage `json:"i18n"`
	Context json.RawMessage `json:"context"`
	Prio    int             `json:"prio"`
	// Was lists the station ids this one replaced: a key saved with one of them shows this one.
	Was []string `json:"was"`

	when *cond
}

// Name is the station's short name, for a key.
func (s *Station) Name() string {
	if s.Short != "" {
		return s.Short
	}
	return s.Label
}

// Catalog is the actions and stations, looked up by id.
type Catalog struct {
	Actions  []*Action
	Stations []*Station
	Rev      string

	byID map[string]*Action
}

// Get returns an action, or nil.
func (c *Catalog) Get(id string) *Action {
	if c == nil {
		return nil
	}
	return c.byID[id]
}

// StationIndex is the station's page in the SpoolUp profile, or -1.
// An id a station replaced (its `was`) finds that station.
func (c *Catalog) StationIndex(id string) int {
	for i, s := range c.Stations {
		if s.ID == id {
			return i
		}
	}
	for i, s := range c.Stations {
		for _, old := range s.Was {
			if old == id {
				return i
			}
		}
	}
	return -1
}

func newCatalog(actions []*Action, stations []*Station, rev string) *Catalog {
	c := &Catalog{Actions: actions, Stations: stations, Rev: rev, byID: map[string]*Action{}}
	for _, a := range actions {
		c.byID[a.ID] = a
	}
	for _, s := range stations {
		if len(s.Context) > 0 && string(s.Context) != "null" {
			s.when, _ = parseCond(s.Context)
		}
	}
	return c
}

// ParseCatalog reads the core's catalog message (or the two data files'
// contents put together the same way).
func ParseCatalog(raw []byte) (*Catalog, error) {
	var m struct {
		Actions  []*Action  `json:"actions"`
		Stations []*Station `json:"stations"`
		Rev      string     `json:"rev"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	// The core may send stations as the whole stations.json object.
	return newCatalog(m.Actions, m.Stations, m.Rev), nil
}

// Data is what the plugin bundle carries next to the executable: the icons,
// the catalog as of the build (used until the core sends its own, and by the
// property inspector when SpoolUp isn't running) and the UI words.
type Data struct {
	Icons   render.Icons
	Catalog *Catalog
	I18n    map[string]map[string]string // language → English → word
}

// LoadIcons reads icons.json from dir.
func LoadIcons(dir string) (render.Icons, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "icons.json"))
	if err != nil {
		return nil, err
	}
	return render.ParseIcons(raw)
}

// LoadData reads icons.json, actions.json, stations.json and i18n.json from
// dir. A missing file leaves its part empty rather than stopping the plugin.
func LoadData(dir string) *Data {
	d := &Data{Icons: render.Icons{}, I18n: map[string]map[string]string{}}
	if ic, err := LoadIcons(dir); err == nil {
		d.Icons = ic
	}
	var acts struct {
		Rev     json.RawMessage `json:"rev"` // a number in the file, a string from the core
		Actions []*Action       `json:"actions"`
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "actions.json")); err == nil {
		_ = json.Unmarshal(raw, &acts)
	}
	var sts struct {
		Stations []*Station `json:"stations"`
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "stations.json")); err == nil {
		_ = json.Unmarshal(raw, &sts)
	}
	d.Catalog = newCatalog(acts.Actions, sts.Stations, "file-"+string(acts.Rev))
	if raw, err := os.ReadFile(filepath.Join(dir, "i18n.json")); err == nil {
		_ = json.Unmarshal(raw, &d.I18n)
	}
	return d
}

// categories lists the catalog's categories in first-seen order.
func (c *Catalog) categories() []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range c.Actions {
		if !seen[a.Cat] {
			seen[a.Cat] = true
			out = append(out, a.Cat)
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
