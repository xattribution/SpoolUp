package sdplugin

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// Tree is the core's state (PROTOCOL §4), kept from `snap` and `p`.
type Tree struct {
	root map[string]any
}

// NewTree returns an empty tree: everything unknown.
func NewTree() *Tree { return &Tree{root: map[string]any{}} }

// Reset replaces the tree with a snapshot.
func (t *Tree) Reset(s map[string]any) {
	if s == nil {
		s = map[string]any{}
	}
	t.root = s
}

// Clear forgets everything (SpoolUp went away).
func (t *Tree) Clear() { t.root = map[string]any{} }

// Patch applies one `p` message: dotted paths to new values; null removes.
func (t *Tree) Patch(d map[string]any) {
	for path, v := range d {
		t.Set(path, v)
	}
}

// Set puts v at a dotted path, making the objects on the way; nil removes
// the subtree.
func (t *Tree) Set(path string, v any) {
	parts := strings.Split(path, ".")
	m := t.root
	for _, p := range parts[:len(parts)-1] {
		next, ok := m[p].(map[string]any)
		if !ok {
			if v == nil {
				return
			}
			next = map[string]any{}
			m[p] = next
		}
		m = next
	}
	last := parts[len(parts)-1]
	if v == nil {
		delete(m, last)
	} else {
		m[last] = v
	}
}

// Get returns the value at a dotted path; a number step indexes a list.
// Absent and null are both nil.
func (t *Tree) Get(path string) any {
	var v any = t.root
	for _, p := range strings.Split(path, ".") {
		switch c := v.(type) {
		case map[string]any:
			v = c[p]
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(c) {
				return nil
			}
			v = c[i]
		default:
			return nil
		}
	}
	return v
}

// Num is the number at path, and whether there is one.
func (t *Tree) Num(path string) (float64, bool) {
	switch v := t.Get(path).(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	}
	return 0, false
}

// Str is the string at path ("" when absent).
func (t *Tree) Str(path string) string {
	s, _ := t.Get(path).(string)
	return s
}

// Bool is the bool at path, and whether there is one.
func (t *Tree) Bool(path string) (bool, bool) {
	b, ok := t.Get(path).(bool)
	return b, ok
}

// ---------- conditions (data/stations.json `context`) ----------

// cond is the rules.js condition language: {all}, {any}, {not}, or
// {path, op, value}. Unknown values make every operator false.
type cond struct {
	all, anyOf []*cond
	not        *cond
	path, op   string
	value      any
}

func parseCond(raw json.RawMessage) (*cond, error) {
	var m struct {
		All   []json.RawMessage `json:"all"`
		Any   []json.RawMessage `json:"any"`
		Not   json.RawMessage   `json:"not"`
		Path  string            `json:"path"`
		Op    string            `json:"op"`
		Value any               `json:"value"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	c := &cond{path: m.Path, op: m.Op, value: m.Value}
	for _, r := range m.All {
		k, err := parseCond(r)
		if err != nil {
			return nil, err
		}
		c.all = append(c.all, k)
	}
	for _, r := range m.Any {
		k, err := parseCond(r)
		if err != nil {
			return nil, err
		}
		c.anyOf = append(c.anyOf, k)
	}
	if len(m.Not) > 0 {
		k, err := parseCond(m.Not)
		if err != nil {
			return nil, err
		}
		c.not = k
	}
	if c.path == "" && c.all == nil && c.anyOf == nil && c.not == nil {
		return nil, errors.New("an empty condition")
	}
	return c, nil
}

func (c *cond) test(t *Tree) bool {
	switch {
	case c == nil:
		return false
	case c.all != nil:
		for _, k := range c.all {
			if !k.test(t) {
				return false
			}
		}
		return true
	case c.anyOf != nil:
		for _, k := range c.anyOf {
			if k.test(t) {
				return true
			}
		}
		return false
	case c.not != nil:
		return !c.not.test(t)
	}
	v := t.Get(c.path)
	if v == nil {
		return false
	}
	switch c.op {
	case "eq":
		return v == c.value
	case "ne":
		return v != c.value
	case "in":
		list, _ := c.value.([]any)
		for _, w := range list {
			if v == w {
				return true
			}
		}
		return false
	case "lt", "le", "gt", "ge":
		a, ok1 := v.(float64)
		b, ok2 := c.value.(float64)
		if !ok1 || !ok2 {
			return false
		}
		switch c.op {
		case "lt":
			return a < b
		case "le":
			return a <= b
		case "gt":
			return a > b
		}
		return a >= b
	case "truthy":
		switch x := v.(type) {
		case bool:
			return x
		case float64:
			return x != 0
		case string:
			return x != ""
		}
		return true
	case "falsy":
		switch x := v.(type) {
		case bool:
			return !x
		case float64:
			return x == 0
		case string:
			return x == ""
		}
	}
	return false
}

// contextStation is the station the game's context asks for: of the
// stations whose context holds, the one with the highest prio ("" when none).
func contextStation(c *Catalog, t *Tree) string {
	best, prio := "", -1
	for _, s := range c.Stations {
		if s.when != nil && s.Prio > prio && s.when.test(t) {
			best, prio = s.ID, s.Prio
		}
	}
	return best
}
