package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
)

// Parse reads a whole alerts.json ({"version": 1, "rules": [...]}) and
// compiles its rules. It is stricter than rules.js, which would quietly
// evaluate a malformed rule as never true (or throw): a rule with a missing
// key, an unknown sev or op, a comparison against something other than a
// number, an `in` without a list, a duplicate id or a negative or fractional
// time is an error here, so a mistake in the file shows when it loads.
func Parse(data []byte) ([]Rule, error) {
	var file struct {
		Version *int              `json:"version"`
		Rules   []json.RawMessage `json:"rules"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("alerts: %w", err)
	}
	if file.Version != nil && *file.Version != 1 {
		return nil, fmt.Errorf("alerts: version %d is not supported (this build reads version 1)", *file.Version)
	}
	out := make([]Rule, 0, len(file.Rules))
	seen := map[string]bool{}
	for i, raw := range file.Rules {
		r, err := parseRule(raw)
		if err != nil {
			return nil, fmt.Errorf("alerts: rule %d: %w", i, err)
		}
		if seen[r.id] {
			return nil, fmt.Errorf("alerts: rule %d: duplicate id %q", i, r.id)
		}
		seen[r.id] = true
		out = append(out, r)
	}
	return out, nil
}

var sevs = map[string]bool{"info": true, "caution": true, "warning": true, "critical": true}

func isNull(raw json.RawMessage) bool {
	return len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func parseRule(raw json.RawMessage) (Rule, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return Rule{}, err
	}
	var r Rule
	str := func(name string, dst *string) error {
		if v, ok := m[name]; ok && !isNull(v) {
			if err := json.Unmarshal(v, dst); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
		return nil
	}
	for _, f := range []struct {
		name string
		dst  *string
	}{{"key", &r.key}, {"id", &r.id}, {"sev", &r.sev}, {"text", &r.text}} {
		if err := str(f.name, f.dst); err != nil {
			return r, err
		}
	}
	if r.key == "" {
		return r, fmt.Errorf("no key")
	}
	if r.id == "" {
		r.id = r.key
	}
	if !sevs[r.sev] {
		return r, fmt.Errorf("%s: sev %q is not info, caution, warning or critical", r.id, r.sev)
	}
	if v, ok := m["i18n"]; ok && !isNull(v) {
		if err := json.Unmarshal(v, &r.i18n); err != nil {
			return r, fmt.Errorf("%s: i18n: %w", r.id, err)
		}
	}
	if v, ok := m["args"]; ok && !isNull(v) {
		var args map[string]string
		if err := json.Unmarshal(v, &args); err != nil {
			return r, fmt.Errorf("%s: args: %w", r.id, err)
		}
		for name, path := range args {
			if path == "" {
				return r, fmt.Errorf("%s: args: %s has no path", r.id, name)
			}
			r.args = append(r.args, arg{name, path})
		}
	}
	for _, f := range []struct {
		name string
		dst  *int64
	}{{"for", &r.forMs}, {"ttl", &r.ttl}, {"cooldown", &r.cool}} {
		v, ok := m[f.name]
		if !ok || isNull(v) {
			continue
		}
		var n float64
		if err := json.Unmarshal(v, &n); err != nil || n < 0 || n != math.Trunc(n) || n > 1<<40 {
			return r, fmt.Errorf("%s: %s must be a whole number of milliseconds", r.id, f.name)
		}
		*f.dst = int64(n)
	}
	var err error
	if r.when, err = parseCondRaw(m["when"]); err != nil {
		return r, fmt.Errorf("%s: when: %w", r.id, err)
	}
	if r.clear, err = parseCondRaw(m["clear"]); err != nil {
		return r, fmt.Errorf("%s: clear: %w", r.id, err)
	}
	if v, ok := m["edge"]; ok && !isNull(v) {
		var em map[string]json.RawMessage
		if err := json.Unmarshal(v, &em); err != nil {
			return r, fmt.Errorf("%s: edge: %w", r.id, err)
		}
		e := &edge{}
		if p, ok := em["path"]; !ok || json.Unmarshal(p, &e.path) != nil || e.path == "" {
			return r, fmt.Errorf("%s: edge has no path", r.id)
		}
		if e.from, err = parseMatch(em, "from"); err != nil {
			return r, fmt.Errorf("%s: edge: %w", r.id, err)
		}
		if e.to, err = parseMatch(em, "to"); err != nil {
			return r, fmt.Errorf("%s: edge: %w", r.id, err)
		}
		r.edge = e
	}
	r.outTTL = r.ttl
	if r.edge != nil && r.outTTL == 0 {
		r.outTTL = 5000 // an edge alert is always momentary
	}
	return r, nil
}

// parseMatch reads an edge's from or to. Absent matches anything; a list
// matches any of its values; anything else (null included) matches itself.
func parseMatch(em map[string]json.RawMessage, name string) (match, error) {
	v, ok := em[name]
	if !ok {
		return match{any: true}, nil
	}
	var x any
	if err := json.Unmarshal(v, &x); err != nil {
		return match{}, fmt.Errorf("%s: %w", name, err)
	}
	if list, ok := x.([]any); ok {
		out := match{list: make([]Value, len(list))}
		for i, e := range list {
			out.list[i] = ValueOf(e)
		}
		return out, nil
	}
	return match{list: []Value{ValueOf(x)}}, nil
}

func parseCondRaw(raw json.RawMessage) (*cond, error) {
	if isNull(raw) {
		return nil, nil // no condition holds, as test(undefined) does
	}
	c, err := parseCond(raw)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func parseCond(raw json.RawMessage) (cond, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return cond{}, fmt.Errorf("a condition must be an object: %w", err)
	}
	// The same precedence as rules.js: all, then any, then not, then a test.
	for _, k := range []struct {
		name string
		kind condKind
	}{{"all", cAll}, {"any", cAny}} {
		v, ok := m[k.name]
		if !ok || isNull(v) {
			continue
		}
		var list []json.RawMessage
		if err := json.Unmarshal(v, &list); err != nil {
			return cond{}, fmt.Errorf("%s must be a list", k.name)
		}
		c := cond{kind: k.kind, kids: make([]cond, len(list))}
		for i, item := range list {
			kid, err := parseCond(item)
			if err != nil {
				return cond{}, fmt.Errorf("%s[%d]: %w", k.name, i, err)
			}
			c.kids[i] = kid
		}
		return c, nil
	}
	if v, ok := m["not"]; ok && !isNull(v) {
		kid, err := parseCond(v)
		if err != nil {
			return cond{}, fmt.Errorf("not: %w", err)
		}
		return cond{kind: cNot, kids: []cond{kid}}, nil
	}
	var c cond
	if p, ok := m["path"]; !ok || json.Unmarshal(p, &c.path) != nil || c.path == "" {
		return cond{}, fmt.Errorf("a test needs a path")
	}
	var opName string
	if o, ok := m["op"]; ok {
		_ = json.Unmarshal(o, &opName)
	}
	o, ok := opNames[opName]
	if !ok {
		return cond{}, fmt.Errorf("%s: unknown op %q", c.path, opName)
	}
	c.op = o
	var val any
	rawVal, hasVal := m["value"]
	if hasVal {
		if err := json.Unmarshal(rawVal, &val); err != nil {
			return cond{}, fmt.Errorf("%s: value: %w", c.path, err)
		}
	}
	switch o {
	case opEq, opNe:
		if hasVal {
			c.val = ValueOf(val)
		} // else Undefined: eq is never true, ne always (on a known value)
	case opLt, opLe, opGt, opGe, opSoon:
		n, ok := val.(float64)
		if !ok {
			return cond{}, fmt.Errorf("%s: %s needs a number value", c.path, opName)
		}
		c.num = n
	case opIn:
		list, ok := val.([]any)
		if !ok {
			return cond{}, fmt.Errorf("%s: in needs a list value", c.path)
		}
		c.list = make([]Value, len(list))
		for i, e := range list {
			c.list[i] = ValueOf(e)
		}
	}
	return c, nil
}
