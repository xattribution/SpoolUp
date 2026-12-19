// Package profile builds the optional "SpoolUp Keyboard" control profile: the player's own
// binds with a keyboard bind added for each catalog action the game leaves without one. It
// is written only to the game's Controls\Mappings folder, where Star Citizen imports profiles
// from; the player loads it in game. The player's actionmaps.xml is only read.
//
// Loading a profile in game replaces every bind with the profile's, so the profile carries
// the player's whole default profile over verbatim (keyboard, mouse, joystick and gamepad
// binds, device options, binds they cleared on purpose) and only adds keyboard binds: one
// for each wanted action the player has no keyboard bind for in that map. A new bind keeps
// SpoolUp's key when nothing active at the same time uses it (the player's binds and the
// game's defaults they kept, by data/sc-contexts.json), else it takes the first free
// right-hand combo.
package profile

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
)

// Name is the profile's name in the game's keybind menu.
const Name = "SpoolUp Keyboard"

// FileName is the profile's file in Controls\Mappings.
const FileName = "SpoolUp-Keyboard.xml"

// Want is a keyboard bind SpoolUp wants: a catalog action, its action map and its profileKey.
type Want struct{ Action, Map, Keys string }

// GameDefault is one of the game's default keyboard binds (data/sc-actions-*.json).
type GameDefault struct{ Map, Action, Keys string }

// Input is what Build merges.
type Input struct {
	Current  []byte // the player's actionmaps.xml; nil or empty when they have none
	Wants    []Want
	Defaults []GameDefault
	Contexts map[string]string // action map → context, from data/sc-contexts.json
}

// Moved is a bind that could not take SpoolUp's usual key because the player's binds use it.
type Moved struct {
	Action string `json:"action"`
	From   string `json:"from"` // the profileKey
	To     string `json:"to"`   // the combo chosen instead
}

// Result is the built profile and what went into it.
type Result struct {
	XML   []byte
	Added int     // keyboard binds added (one per action per map)
	Kept  int     // the player's binds carried over (every rebind element, any device)
	Moved []Moved // sorted by action
	Binds []Want  // what was added, with the keys actually used
}

// comboPool lists the free combos in the order they're handed out: right-hand modifiers,
// which the game leaves almost unused, on ordinary keys. F4 is left out (Alt+F4 closes
// windows).
func comboPool() []string {
	mods := []string{"rctrl", "ralt", "rctrl+rshift", "ralt+rshift", "ralt+rctrl", "ralt+rctrl+rshift"}
	keys := strings.Split("abcdefghijklmnopqrstuvwxyz0123456789", "")
	for i := 0; i <= 9; i++ {
		keys = append(keys, fmt.Sprintf("np_%d", i))
	}
	for i := 1; i <= 12; i++ {
		if i != 4 {
			keys = append(keys, fmt.Sprintf("f%d", i))
		}
	}
	keys = append(keys, "comma", "period", "slash", "semicolon", "apostrophe", "lbracket", "rbracket", "backslash", "minus", "equals",
		"insert", "home", "pgup", "delete", "end", "pgdn", "np_add", "np_subtract", "np_multiply", "np_divide", "np_period",
		"up", "down", "left", "right")
	out := make([]string, 0, len(mods)*len(keys))
	for _, m := range mods {
		for _, k := range keys {
			out = append(out, m+"+"+k)
		}
	}
	return out
}

// comboKey: modifier order doesn't matter to the game, lalt+n == n+lalt.
func comboKey(keys string) string {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(keys)), "+")
	sort.Strings(parts)
	return strings.Join(parts, "+")
}

var notKeyboardRe = regexp.MustCompile(`(?i)(^|\+)(mouse|mwheel|maxis|hmd)`)

// isKeyboard: a key combination, not a mouse button, wheel or axis.
func isKeyboard(keys string) bool {
	return strings.TrimSpace(keys) != "" && !notKeyboardRe.MatchString(keys)
}

var (
	attrRe       = regexp.MustCompile(`([\w:-]+)\s*=\s*"([^"]*)"`)
	bindTagRe    = regexp.MustCompile(`<(/?)(actionmap|action|rebind|addbind)\b([^>]*?)/?>`)
	profilesRe   = regexp.MustCompile(`<ActionProfiles\b([^>]*?)(?:/>|>([\s\S]*?)</ActionProfiles>)`)
	rootRe       = regexp.MustCompile(`<ActionMaps\b[^>]*>`)
	headerRe     = regexp.MustCompile(`<CustomisationUIHeader\b[\s\S]*?</CustomisationUIHeader>|<CustomisationUIHeader\b[^>]*/>`)
	optionsRe    = regexp.MustCompile(`<options\b([^>]*?)/?>`)
	modsRe       = regexp.MustCompile(`<modifiers\b`)
	xmlDeclRe    = regexp.MustCompile(`^\s*<\?xml[^>]*\?>`)
	wordRe       = regexp.MustCompile(`^\w+$`)
	digitsRe     = regexp.MustCompile(`^\d+$`)
	kbInputRe    = regexp.MustCompile(`^kb\d*_`)
	blankLinesRe = regexp.MustCompile(`^(?:[ \t]*\r?\n)+`)
)

// attrs reads a tag's attributes. The values stay as the file has them (escaped), which is
// all the names and inputs SpoolUp compares need.
func attrs(tag string) map[string]string {
	out := map[string]string{}
	for _, m := range attrRe.FindAllStringSubmatch(tag, -1) {
		out[m[1]] = m[2]
	}
	return out
}

type bind struct{ actionMap, action, input string }

// readBinds lists every bind in a profile body, any device.
func readBinds(body string) []bind {
	var out []bind
	actionMap, action := "", ""
	for _, m := range bindTagRe.FindAllStringSubmatch(body, -1) {
		whole, closing, tag, rest := m[0], m[1] != "", m[2], m[3]
		empty := strings.HasSuffix(whole, "/>")
		switch tag {
		case "actionmap":
			actionMap = ""
			if !closing && !empty {
				actionMap = attrs(rest)["name"]
			}
		case "action":
			action = ""
			if !closing && !empty {
				action = attrs(rest)["name"]
			}
		default:
			if input, ok := attrs(rest)["input"]; ok && !closing && actionMap != "" && action != "" {
				out = append(out, bind{actionMap, action, input})
			}
		}
	}
	return out
}

type device struct{ kind, instance string }

// profileBody cuts out what goes inside the profile's ActionMaps element: the player's
// default profile from actionmaps.xml (or an exported profile's content), and the devices
// its options name. ok is false when the file isn't a Star Citizen profile.
func profileBody(current string) (body string, devices []device, ok bool) {
	src := strings.TrimPrefix(current, "\uFEFF")
	src = xmlDeclRe.ReplaceAllString(src, "")
	found := false
	if profiles := profilesRe.FindAllStringSubmatch(src, -1); len(profiles) > 0 {
		pick := profiles[0]
		for _, p := range profiles {
			if attrs(p[1])["profileName"] == "default" {
				pick = p
				break
			}
		}
		body, found = pick[2], true
	} else if loc := rootRe.FindStringIndex(src); loc != nil {
		body, found = src[loc[1]:], true
		if end := strings.LastIndex(body, "</ActionMaps>"); end >= 0 {
			body = body[:end]
		}
		// A profile made by this package (or exported by the game) gets a fresh header.
		body = headerRe.ReplaceAllString(body, "")
	}
	if !found {
		return "", nil, false
	}
	devices = []device{{"keyboard", "1"}}
	for _, m := range optionsRe.FindAllStringSubmatch(body, -1) {
		a := attrs(m[1])
		_, hasProduct := a["Product"]
		d := device{a["type"], a["instance"]}
		if !hasProduct || !wordRe.MatchString(d.kind) || !digitsRe.MatchString(d.instance) {
			continue
		}
		dup := false
		for _, have := range devices {
			dup = dup || have == d
		}
		if !dup {
			devices = append(devices, d)
		}
	}
	if !modsRe.MatchString(body) {
		body = " <modifiers />\n" + body
	}
	// Blank lines left where the old header was would pile up on every rebuild.
	return strings.TrimRight(blankLinesRe.ReplaceAllString(body, ""), " \t\r\n"), devices, true
}

func escape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s)) // quotes too, so it is safe in an attribute
	return b.String()
}

type row struct{ action, keys string }

func rebindLine(keys string) string { return "\n    <rebind input=\"kb1_" + escape(keys) + "\"/>" }

// addToMap adds keyboard binds to an action map in body: beside an action's other binds (a
// joystick button, say), as a new action, or in a new map.
func addToMap(body, actionMap string, rows []row) string {
	// Other attributes after the name are allowed, so the map is never written twice.
	mapRe := regexp.MustCompile(`<actionmap\s+name="` + regexp.QuoteMeta(actionMap) + `"[^>]*?(/>|>([\s\S]*?)</actionmap>)`)
	found := mapRe.FindStringSubmatchIndex(body)
	if found == nil {
		var b strings.Builder
		b.WriteString(body + "\n  <actionmap name=\"" + escape(actionMap) + "\">\n")
		for _, r := range rows {
			b.WriteString("   <action name=\"" + escape(r.action) + "\">" + rebindLine(r.keys) + "\n   </action>\n")
		}
		b.WriteString("  </actionmap>")
		return b.String()
	}
	whole := body[found[0]:found[1]]
	closing := body[found[2]:found[3]]
	inner := ""
	if closing != "/>" && found[4] >= 0 {
		inner = body[found[4]:found[5]]
	}
	// The map's and an action's own opening tags are kept as the player's file has them.
	opening := func(whole, closing string) string {
		return strings.TrimRight(whole[:len(whole)-len(closing)], " \t\r\n") + ">"
	}
	for _, r := range rows {
		actionRe := regexp.MustCompile(`<action\s+name="` + regexp.QuoteMeta(r.action) + `"[^>]*>`)
		var empty, open []int
		for _, loc := range actionRe.FindAllStringIndex(inner, -1) {
			if strings.HasSuffix(inner[loc[0]:loc[1]], "/>") {
				if empty == nil {
					empty = loc
				}
			} else if open == nil {
				open = loc
			}
		}
		switch {
		case empty != nil:
			tag := opening(inner[empty[0]:empty[1]], "/>")
			inner = inner[:empty[0]] + tag + rebindLine(r.keys) + "\n   </action>" + inner[empty[1]:]
		case open != nil:
			inner = inner[:open[1]] + rebindLine(r.keys) + inner[open[1]:]
		default:
			inner = strings.TrimRight(inner, " \t\r\n") + "\n   <action name=\"" + escape(r.action) + "\">" + rebindLine(r.keys) + "\n   </action>\n  "
		}
	}
	return body[:found[0]] + opening(whole, closing) + inner + "</actionmap>" + body[found[1]:]
}

// Build merges SpoolUp's wanted binds into the player's actionmaps.xml. With no
// actionmaps.xml it builds the plain profile. It fails when Current is not a Star Citizen
// keybind file.
func Build(in Input) (*Result, error) {
	current := ""
	if len(bytes.TrimSpace(in.Current)) > 0 {
		if err := wellFormed(in.Current); err != nil {
			return nil, err
		}
		current = string(in.Current)
	}
	body, devices, ok := " <modifiers />", []device{{"keyboard", "1"}}, true
	if current != "" {
		body, devices, ok = profileBody(current)
		if !ok {
			return nil, errors.New("profile: not a Star Citizen keybind file")
		}
	}
	contextOf := func(m string) string {
		if c := in.Contexts[m]; c != "" {
			return c
		}
		return "global"
	}
	where := func(m, a string) string { return m + "\x00" + a }

	mine := readBinds(body)
	// The player's keyboard binds by map and action ("" when they cleared it on purpose).
	theirs := map[string]string{}
	for _, b := range mine {
		if kbInputRe.MatchString(b.input) {
			theirs[where(b.actionMap, b.action)] = strings.ToLower(strings.TrimSpace(b.input[strings.Index(b.input, "_")+1:]))
		}
	}

	// SpoolUp's wants by action: its key and the maps it goes in.
	type need struct {
		action, keys, own string
		maps              []string
	}
	needs := map[string]*need{}
	for _, w := range in.Wants {
		keys := strings.ToLower(strings.TrimSpace(w.Keys))
		if keys == "" || w.Action == "" || w.Map == "" {
			continue
		}
		n := needs[w.Action]
		if n == nil {
			n = &need{action: w.Action, keys: keys}
			needs[w.Action] = n
		}
		dup := false
		for _, m := range n.maps {
			dup = dup || m == w.Map
		}
		if !dup {
			n.maps = append(n.maps, w.Map)
		}
	}
	names := make([]string, 0, len(needs))
	for a := range needs {
		names = append(names, a)
	}
	sort.Strings(names)
	var todo []*need
	adding := map[string]bool{}
	for _, a := range names {
		n := needs[a]
		var maps []string
		for _, m := range n.maps {
			if _, has := theirs[where(m, a)]; !has {
				maps = append(maps, m)
			}
		}
		if len(maps) == 0 {
			continue // the player's own bind (or none, on purpose) stays
		}
		for _, m := range n.maps {
			if k, has := theirs[where(m, a)]; has && isKeyboard(k) {
				n.own = k
				break
			}
		}
		n.maps = maps
		todo = append(todo, n)
		for _, m := range maps {
			adding[where(m, a)] = true
		}
	}

	// Combos in use, per context: the player's keyboard binds and the game's defaults they
	// kept. Each combo maps to the actions using it, so an action may share its own key.
	used := map[string]map[string]map[string]bool{}
	use := func(m, action, keys string) {
		c := contextOf(m)
		if used[c] == nil {
			used[c] = map[string]map[string]bool{}
		}
		k := comboKey(keys)
		if used[c][k] == nil {
			used[c][k] = map[string]bool{}
		}
		used[c][k][action] = true
	}
	for _, b := range mine {
		if keys, has := theirs[where(b.actionMap, b.action)]; has && isKeyboard(keys) {
			use(b.actionMap, b.action, keys)
		}
	}
	for _, g := range in.Defaults {
		w := where(g.Map, g.Action)
		if _, has := theirs[w]; isKeyboard(g.Keys) && !has && !adding[w] {
			use(g.Map, g.Action, g.Keys)
		}
	}
	taken := func(keys string, maps []string, action string) bool {
		k := comboKey(keys)
		other := func(set map[string]map[string]bool) bool {
			for a := range set[k] {
				if a != action {
					return true
				}
			}
			return false
		}
		for _, m := range maps {
			c := contextOf(m)
			if c == "global" {
				for _, set := range used {
					if other(set) {
						return true
					}
				}
			} else if other(used[c]) || other(used["global"]) {
				return true
			}
		}
		return false
	}

	// First the player's own key for the action (from another map) or SpoolUp's, then the
	// pool, so a wanted key is never handed to another action as a free combo first.
	chosen := map[string]string{}
	for _, t := range todo {
		for _, k := range []string{t.own, t.keys} {
			if isKeyboard(k) && !taken(k, t.maps, t.action) {
				chosen[t.action] = k
				for _, m := range t.maps {
					use(m, t.action, k)
				}
				break
			}
		}
	}
	pool := comboPool()
	for _, t := range todo {
		if _, done := chosen[t.action]; done {
			continue
		}
		for _, k := range pool {
			if !taken(k, t.maps, t.action) {
				chosen[t.action] = k
				for _, m := range t.maps {
					use(m, t.action, k)
				}
				break
			}
		}
	}

	res := &Result{Kept: len(mine), Moved: []Moved{}, Binds: []Want{}}
	var mapOrder []string
	byMap := map[string][]row{}
	for _, t := range todo {
		keys, ok := chosen[t.action]
		if !ok {
			continue
		}
		if comboKey(keys) != comboKey(t.keys) {
			res.Moved = append(res.Moved, Moved{Action: t.action, From: t.keys, To: keys})
		}
		for _, m := range t.maps {
			if byMap[m] == nil {
				mapOrder = append(mapOrder, m)
			}
			byMap[m] = append(byMap[m], row{t.action, keys})
			res.Binds = append(res.Binds, Want{Action: t.action, Map: m, Keys: keys})
			res.Added++
		}
	}
	for _, m := range mapOrder {
		body = addToMap(body, m, byMap[m])
	}

	lines := []string{
		`<ActionMaps version="1" optionsVersion="2" rebindVersion="2" profileName="` + Name + `">`,
		` <CustomisationUIHeader label="` + Name + `" description="" image="">`,
		"  <devices>",
	}
	for _, d := range devices {
		lines = append(lines, "   <"+d.kind+` instance="`+d.instance+`"/>`)
	}
	lines = append(lines, "  </devices>", "  <categories />", " </CustomisationUIHeader>", body, "</ActionMaps>", "")
	// The player's part may have either line ending; the game's own profiles use CRLF.
	out := strings.ReplaceAll(strings.Join(lines, "\n"), "\r\n", "\n")
	res.XML = []byte(strings.ReplaceAll(out, "\n", "\r\n"))
	return res, nil
}

// wellFormed rejects a file the game was in the middle of writing, or anything else that
// isn't XML, before a broken copy of it ends up in the player's profile.
func wellFormed(raw []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\uFEFF"))))
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	for {
		_, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("profile: not a Star Citizen keybind file: %w", err)
		}
	}
}

// LoadDefaults reads the game's default keyboard binds from data/sc-actions-<version>.json.
// Actions without a default key are left out.
func LoadDefaults(scActionsJSON []byte) ([]GameDefault, error) {
	var data struct {
		Actions []struct {
			Map  string `json:"map"`
			Name string `json:"name"`
			Kb   string `json:"kb"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(bytes.TrimPrefix(scActionsJSON, []byte("\uFEFF")), &data); err != nil {
		return nil, fmt.Errorf("game actions: %w", err)
	}
	if len(data.Actions) == 0 {
		return nil, errors.New("game actions: no actions")
	}
	out := make([]GameDefault, 0, len(data.Actions))
	for _, a := range data.Actions {
		kb := strings.ToLower(strings.TrimSpace(a.Kb))
		if a.Map == "" || a.Name == "" || kb == "" {
			continue
		}
		out = append(out, GameDefault{Map: a.Map, Action: a.Name, Keys: kb})
	}
	return out, nil
}

// LoadContexts reads data/sc-contexts.json: which action maps are active together.
func LoadContexts(scContextsJSON []byte) (map[string]string, error) {
	var data struct {
		Contexts map[string]string `json:"contexts"`
	}
	if err := json.Unmarshal(bytes.TrimPrefix(scContextsJSON, []byte("\uFEFF")), &data); err != nil {
		return nil, fmt.Errorf("game contexts: %w", err)
	}
	if data.Contexts == nil {
		return nil, errors.New("game contexts: no contexts")
	}
	return data.Contexts, nil
}
