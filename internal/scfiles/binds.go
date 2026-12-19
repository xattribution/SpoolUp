package scfiles

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"spoolup/internal/keys"
)

// BindState says where a bind stands in the player's actionmaps.xml.
type BindState int

const (
	// Default: the file doesn't change this action's keyboard bind; the game's default applies.
	Default BindState = iota
	// Custom: the player bound it to a key.
	Custom
	// Cleared: the player removed the keyboard bind. The action has no key now, and its
	// default key may do something else.
	Cleared
)

func (s BindState) String() string {
	switch s {
	case Custom:
		return "custom"
	case Cleared:
		return "cleared"
	}
	return "default"
}

// Bind is one keyboard bind from actionmaps.xml.
type Bind struct {
	Keys    string // the Star Citizen combo, lowercase ("lalt+n"); "" when Cleared
	Cleared bool
	// ActivationMode and MultiTap are what the player set besides the key: a bind that
	// needs a double tap or a long press doesn't fire on one plain tap.
	ActivationMode string
	MultiTap       int
}

// Binds are the keyboard binds the player set, per action map: the same action name can
// sit in several maps, with different keys. mouse holds the mouse button and wheel binds
// (mo1_mouse3), which SpoolUp presses when the action has no keyboard bind.
type Binds struct {
	maps  map[string]map[string]Bind
	mouse map[string]map[string]string
}

// ReadBinds reads the keyboard binds from an actionmaps.xml (or a profile exported to
// Controls\Mappings). In actionmaps.xml only the "default" profile counts: it is the one
// the game uses.
func ReadBinds(path string) (*Binds, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseBinds(raw)
}

func parseBinds(raw []byte) (*Binds, error) {
	dec := xml.NewDecoder(bytes.NewReader(trimBOM(raw)))
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	profiles := map[string]map[string]map[string]Bind{}
	mice := map[string]map[string]map[string]string{}
	var order []string
	profile := ""
	actionMap, action := "", ""
	add := func(b Bind) {
		maps := profiles[profile]
		if maps == nil {
			maps = map[string]map[string]Bind{}
			profiles[profile] = maps
			order = append(order, profile)
		}
		if maps[actionMap] == nil {
			maps[actionMap] = map[string]Bind{}
		}
		// The first keyboard bind of an action is the one the keybind menu shows.
		if _, ok := maps[actionMap][action]; !ok {
			maps[actionMap][action] = b
		}
	}
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			// The game rewrites the file while saving; a half-written one is read again later.
			return nil, fmt.Errorf("actionmaps: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "ActionProfiles":
				profile = attr(t, "profileName")
			case "actionmap":
				actionMap = attr(t, "name")
			case "action":
				action = attr(t, "name")
			case "rebind":
				if actionMap == "" || action == "" {
					continue
				}
				dev, combo, ok := strings.Cut(attr(t, "input"), "_")
				if ok && isDevice(dev, "mo") {
					// A mouse bind only counts when it names something: an empty one
					// says nothing about the keyboard.
					m := strings.ToLower(strings.TrimSpace(combo))
					if m == "" || attr(t, "multiTap") != "" && attr(t, "multiTap") != "1" {
						continue
					}
					if mice[profile] == nil {
						mice[profile] = map[string]map[string]string{}
					}
					if mice[profile][actionMap] == nil {
						mice[profile][actionMap] = map[string]string{}
					}
					if _, seen := mice[profile][actionMap][action]; !seen {
						mice[profile][actionMap][action] = m
					}
					continue
				}
				if !ok || !isKeyboardDevice(dev) {
					continue
				}
				b := Bind{Keys: strings.ToLower(strings.TrimSpace(combo)), ActivationMode: attr(t, "activationMode")}
				b.Cleared = b.Keys == ""
				b.MultiTap, _ = strconv.Atoi(attr(t, "multiTap"))
				add(b)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "ActionProfiles":
				profile = ""
			case "actionmap":
				actionMap = ""
			case "action":
				action = ""
			}
		}
	}
	pick := ""
	if _, ok := profiles["default"]; ok {
		pick = "default"
	} else if len(order) > 0 {
		pick = order[0]
	}
	maps := profiles[pick]
	if maps == nil {
		maps = map[string]map[string]Bind{}
	}
	if pick == "" && len(order) == 0 {
		for p := range mice {
			pick = p
			break
		}
	}
	mouse := mice[pick]
	if mouse == nil {
		mouse = map[string]map[string]string{}
	}
	return &Binds{maps: maps, mouse: mouse}, nil
}

// isKeyboardDevice: "kb1", "kb2"... Joystick (js) and gamepad (gp) binds are not SpoolUp's
// to press; mouse (mo) binds are read separately.
func isKeyboardDevice(dev string) bool { return isDevice(dev, "kb") }

func isDevice(dev, kind string) bool {
	if !strings.HasPrefix(dev, kind) {
		return false
	}
	_, err := strconv.Atoi(dev[len(kind):])
	return err == nil
}

// Mouse returns the player's mouse bind for an action ("mouse3", "lalt+mouse1"), or "".
// With an empty actionMap, any map's (the first in name order).
func (b *Binds) Mouse(actionMap, action string) string {
	if b == nil {
		return ""
	}
	if actionMap != "" {
		return b.mouse[actionMap][action]
	}
	maps := make([]string, 0, len(b.mouse))
	for m := range b.mouse {
		maps = append(maps, m)
	}
	sort.Strings(maps)
	for _, m := range maps {
		if s := b.mouse[m][action]; s != "" {
			return s
		}
	}
	return ""
}

func attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// Lookup returns the player's keyboard bind for an action in an action map. With an empty
// actionMap, any map's bind of that action (the first map in name order).
func (b *Binds) Lookup(actionMap, action string) (combo string, state BindState) {
	bind, ok := b.Detail(actionMap, action)
	switch {
	case !ok:
		return "", Default
	case bind.Cleared:
		return "", Cleared
	}
	return bind.Keys, Custom
}

// Detail is Lookup with the activation mode and multi-tap count.
func (b *Binds) Detail(actionMap, action string) (Bind, bool) {
	if b == nil {
		return Bind{}, false
	}
	if actionMap != "" {
		bind, ok := b.maps[actionMap][action]
		return bind, ok
	}
	for _, m := range b.Maps() {
		if bind, ok := b.maps[m][action]; ok {
			return bind, true
		}
	}
	return Bind{}, false
}

// Maps lists the action maps with keyboard binds, in name order.
func (b *Binds) Maps() []string {
	if b == nil {
		return nil
	}
	out := make([]string, 0, len(b.maps))
	for m := range b.maps {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

// Len counts the keyboard binds, cleared ones included.
func (b *Binds) Len() int {
	if b == nil {
		return 0
	}
	n := 0
	for _, m := range b.maps {
		n += len(m)
	}
	return n
}

// Each calls fn for every keyboard bind, by map and action name.
func (b *Binds) Each(fn func(actionMap, action string, bind Bind)) {
	for _, m := range b.Maps() {
		actions := make([]string, 0, len(b.maps[m]))
		for a := range b.maps[m] {
			actions = append(actions, a)
		}
		sort.Strings(actions)
		for _, a := range actions {
			fn(m, a, b.maps[m][a])
		}
	}
}

// DefaultBind is the game's default keyboard bind of an action.
type DefaultBind struct {
	Keys  string // "" when the action has no default key
	Label string
	Mode  string // the game's activation mode: press, tap, hold, delayed_press...
}

// Defaults are the game's default keyboard binds, from data/sc-actions-<version>.json.
type Defaults struct {
	Game string // the game version the data is from, e.g. "4.10"
	maps map[string]map[string]DefaultBind
}

// inSeveralMaps reports whether the game listed this action in more than one
// action map.
func (d *Defaults) inSeveralMaps(action string) bool {
	if d == nil {
		return false
	}
	n := 0
	for _, m := range d.maps {
		if _, ok := m[action]; ok {
			n++
		}
	}
	return n > 1
}

// LoadDefaults reads data/sc-actions-<version>.json.
func LoadDefaults(jsonBytes []byte) (*Defaults, error) {
	var data struct {
		Game    string `json:"game"`
		Actions []struct {
			Map   string `json:"map"`
			Name  string `json:"name"`
			Label string `json:"label"`
			Kb    string `json:"kb"`
			Mode  string `json:"mode"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(trimBOM(jsonBytes), &data); err != nil {
		return nil, fmt.Errorf("game actions: %w", err)
	}
	if len(data.Actions) == 0 {
		return nil, errors.New("game actions: no actions")
	}
	d := &Defaults{Game: data.Game, maps: map[string]map[string]DefaultBind{}}
	for _, a := range data.Actions {
		if a.Map == "" || a.Name == "" {
			continue
		}
		if d.maps[a.Map] == nil {
			d.maps[a.Map] = map[string]DefaultBind{}
		}
		d.maps[a.Map][a.Name] = DefaultBind{Keys: strings.ToLower(strings.TrimSpace(a.Kb)), Label: a.Label, Mode: a.Mode}
	}
	return d, nil
}

// Lookup returns the default of an action in an action map; with an empty actionMap, the
// first map in name order that has the action.
func (d *Defaults) Lookup(actionMap, action string) (DefaultBind, bool) {
	if d == nil {
		return DefaultBind{}, false
	}
	if actionMap != "" {
		def, ok := d.maps[actionMap][action]
		return def, ok
	}
	maps := make([]string, 0, len(d.maps))
	for m := range d.maps {
		maps = append(maps, m)
	}
	sort.Strings(maps)
	for _, m := range maps {
		if def, ok := d.maps[m][action]; ok {
			return def, true
		}
	}
	return DefaultBind{}, false
}

// Resolve picks the key combo SpoolUp presses for an action, and says where it came from:
//
//   - "player": the player's own keyboard bind, or, when the action has no keyboard key
//     (none by default, or the player cleared it), their mouse button bind
//   - "cleared": the player removed the keyboard bind and set no mouse button; nothing is
//     pressed, since the default key may do something else in the game now
//   - "default": the game's default keyboard bind; when it has none, its default mouse button
//     (after the player's own mouse bind and the catalog's keys)
//   - "fallback": fallbackKeys (the action catalog's keys), when the game has no default
//     keyboard bind for it
//   - "none": nothing to press
//
// A keyboard key wins over a mouse button (no click lands under the cursor when a key does
// the same). A bind on a mouse axis, a joystick or a gamepad can't be pressed, so it counts
// as none. d and b may be nil.
func Resolve(d *Defaults, b *Binds, actionMap, action, fallbackKeys string) (combo string, source string) {
	player, state := b.Lookup(actionMap, action)
	mouse := b.Mouse(actionMap, action)
	if actionMap != "" && d.inSeveralMaps(action) {
		// Star Citizen 5.0 deleted the second copy of actions that used to be
		// listed in two maps (door and port toggles were in both
		// spaceship_general and vehicle_general). The catalog can name the map
		// that is gone, so for those actions a bind the player set in another
		// map still counts. Other actions stay tied to their own map.
		if state == Default {
			player, state = b.Lookup("", action)
		}
		if mouse == "" {
			mouse = b.Mouse("", action)
		}
	}
	pressable := func(s string) bool { _, err := keys.ParseCombo(s); return s != "" && err == nil }
	if state == Custom {
		return player, "player"
	}
	if state == Cleared {
		if pressable(mouse) {
			return mouse, "player"
		}
		return "", "cleared"
	}
	def, hasDef := d.Lookup(actionMap, action)
	if hasDef && def.Keys != "" && pressable(def.Keys) {
		if c, _ := keys.ParseCombo(def.Keys); !c.IsMouse() {
			return def.Keys, "default"
		}
	}
	if pressable(mouse) {
		return mouse, "player"
	}
	if fb := strings.TrimSpace(fallbackKeys); fb != "" {
		return strings.ToLower(fb), "fallback"
	}
	if hasDef && def.Keys != "" && pressable(def.Keys) {
		return def.Keys, "default"
	}
	return "", "none"
}
