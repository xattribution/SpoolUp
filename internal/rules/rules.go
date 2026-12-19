// Package rules is the alert engine: it watches the state tree and turns
// alerts on and off by the rules in data/alerts.json. The semantics are the
// contract written at the top of deck/js/core/rules.js (the deck's demo runs
// that file over the same rules), and data/alerts.tests.json holds vectors that
// both implementations must pass. An alert never presses anything.
package rules

import (
	"math"
	"strconv"
	"strings"
)

// Kind is the JSON type of a state value. Undefined (absent) and Null both
// mean "not known", and every operator is false on them.
type Kind uint8

const (
	Undefined Kind = iota
	Null
	Bool
	Number
	String
	// Object is any JSON object or array: truthy, and never equal to anything,
	// since in the deck's JavaScript two trees never share one object.
	Object
)

// Value is one state value as the rules see it.
type Value struct {
	Kind Kind
	B    bool
	N    float64
	S    string
}

func (v Value) unknown() bool { return v.Kind == Undefined || v.Kind == Null }

// Source is the state the rules read. Lookup is called for every condition on
// every step, so it must not allocate. Raw gives a JSON-encodable value for an
// alert's args (nil when absent or null); it runs only when an alert turns on.
type Source interface {
	Lookup(path string) Value
	Raw(path string) any
}

// Alert is one alert turning on or off (PROTOCOL §6).
type Alert struct {
	ID   string            `json:"id"`
	Key  string            `json:"key"`
	Sev  string            `json:"sev"`
	On   bool              `json:"on"`
	Text string            `json:"text"`
	I18n map[string]string `json:"i18n"` // shared with the rule: read only
	Args map[string]any    `json:"args"`
	At   int64             `json:"at"`
	TTL  int64             `json:"ttl"`
}

// ---------- the state of a decoded JSON tree ----------

type jsonSource struct{ root any }

// JSONSource reads a decoded JSON tree (map[string]any, []any, float64, string,
// bool, nil) the way rules.js's getPath does: a dotted path, array elements by
// their decimal index, and stepping into anything that isn't an object or
// array gives Undefined.
func JSONSource(tree any) Source { return jsonSource{tree} }

func (j jsonSource) find(path string) (any, bool) {
	v := j.root
	for {
		seg, rest, more := strings.Cut(path, ".")
		switch t := v.(type) {
		case map[string]any:
			x, ok := t[seg]
			if !ok {
				return nil, false
			}
			v = x
		case []any:
			i, ok := arrayIndex(seg)
			if !ok || i >= len(t) {
				return nil, false
			}
			v = t[i]
		default:
			return nil, false
		}
		if !more {
			return v, true
		}
		path = rest
	}
}

// arrayIndex accepts what JavaScript treats as an array index: decimal digits
// without a leading zero ("02" is a property no array has).
func arrayIndex(s string) (int, bool) {
	if s == "" || len(s) > 9 || (len(s) > 1 && s[0] == '0') {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

func (j jsonSource) Lookup(path string) Value {
	v, ok := j.find(path)
	if !ok {
		return Value{}
	}
	return ValueOf(v)
}

func (j jsonSource) Raw(path string) any {
	v, _ := j.find(path)
	return v
}

// ValueOf converts a decoded JSON value (or a Go number) to a Value.
func ValueOf(v any) Value {
	switch t := v.(type) {
	case nil:
		return Value{Kind: Null}
	case bool:
		return Value{Kind: Bool, B: t}
	case float64:
		return Value{Kind: Number, N: t}
	case string:
		return Value{Kind: String, S: t}
	case int:
		return Value{Kind: Number, N: float64(t)}
	case int64:
		return Value{Kind: Number, N: float64(t)}
	case float32:
		return Value{Kind: Number, N: float64(t)}
	}
	return Value{Kind: Object}
}

// ---------- conditions ----------

type condKind uint8

const (
	cLeaf condKind = iota
	cAll
	cAny
	cNot
)

type op uint8

const (
	opEq op = iota
	opNe
	opLt
	opLe
	opGt
	opGe
	opIn
	opTruthy
	opFalsy
	opSoon
)

var opNames = map[string]op{"eq": opEq, "ne": opNe, "lt": opLt, "le": opLe, "gt": opGt, "ge": opGe,
	"in": opIn, "truthy": opTruthy, "falsy": opFalsy, "soon": opSoon}

type cond struct {
	kind condKind
	kids []cond
	path string
	op   op
	val  Value   // eq, ne
	num  float64 // lt le gt ge soon
	list []Value // in
}

// strictEq is JavaScript's ===: same type and value; objects are never equal.
func strictEq(a, b Value) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case Bool:
		return a.B == b.B
	case Number:
		return a.N == b.N
	case String:
		return a.S == b.S
	case Object:
		return false
	}
	return true // undefined === undefined, null === null
}

func truthy(v Value) bool {
	switch v.Kind {
	case Bool:
		return v.B
	case Number:
		return v.N != 0 && !math.IsNaN(v.N)
	case String:
		return v.S != ""
	case Object:
		return true
	}
	return false
}

// test reports whether c holds. A nil condition holds.
func (c *cond) test(src Source, now int64) bool {
	if c == nil {
		return true
	}
	switch c.kind {
	case cAll:
		for i := range c.kids {
			if !c.kids[i].test(src, now) {
				return false
			}
		}
		return true
	case cAny:
		for i := range c.kids {
			if c.kids[i].test(src, now) {
				return true
			}
		}
		return false
	case cNot:
		return !c.kids[0].test(src, now)
	}
	v := src.Lookup(c.path)
	if v.unknown() {
		return false // unknown never raises an alert, whatever the operator
	}
	switch c.op {
	case opEq:
		return strictEq(v, c.val)
	case opNe:
		return !strictEq(v, c.val)
	case opLt:
		return v.Kind == Number && v.N < c.num
	case opLe:
		return v.Kind == Number && v.N <= c.num
	case opGt:
		return v.Kind == Number && v.N > c.num
	case opGe:
		return v.Kind == Number && v.N >= c.num
	case opIn:
		for _, w := range c.list {
			if strictEq(v, w) {
				return true
			}
		}
		return false
	case opTruthy:
		return truthy(v)
	case opFalsy:
		return (v.Kind == Bool && !v.B) || (v.Kind == Number && v.N == 0) || (v.Kind == String && v.S == "")
	case opSoon:
		if v.Kind != Number {
			return false
		}
		d := v.N - float64(now)
		return d >= 0 && d <= c.num
	}
	return false
}

// match is an edge's from or to: any value when absent, else one of a list.
type match struct {
	any  bool
	list []Value
}

func (m *match) ok(v Value) bool {
	if m.any {
		return true
	}
	for _, w := range m.list {
		if strictEq(v, w) {
			return true
		}
	}
	return false
}

// ---------- rules and the engine ----------

type edge struct {
	path     string
	from, to match
}

type arg struct{ name, path string }

// Rule is one compiled rule of alerts.json.
type Rule struct {
	id, key, sev, text string
	i18n               map[string]string
	args               []arg
	when, clear        *cond
	edge               *edge
	forMs, ttl, cool   int64
	outTTL             int64 // the ttl alerts carry: edge ? (ttl || 5000) : ttl
}

// ID is the rule's alert id (its key unless it has its own).
func (r *Rule) ID() string { return r.id }

// Key is the alert's kind.
func (r *Rule) Key() string { return r.key }

type ruleState struct {
	since, offAt, coolUntil int64
	on, latched, seen       bool
	prev                    Value
	alert                   Alert
}

// Engine evaluates a ruleset step by step. It is not safe for concurrent use.
type Engine struct {
	rules []Rule
	st    []ruleState
}

// New makes an engine over rules.
func New(rules []Rule) *Engine {
	return &Engine{rules: append([]Rule(nil), rules...), st: make([]ruleState, len(rules))}
}

// Reset forgets every alert and edge, as after a reconnect to a new game.
func (e *Engine) Reset() {
	for i := range e.st {
		e.st[i] = ruleState{}
	}
}

// Active lists the alerts that are on, in rule order.
func (e *Engine) Active() []Alert {
	var out []Alert
	for i := range e.st {
		if e.st[i].on {
			out = append(out, e.st[i].alert)
		}
	}
	return out
}

func (r *Rule) turnOn(s *ruleState, src Source, now int64) Alert {
	args := make(map[string]any, len(r.args))
	for _, a := range r.args {
		args[a.name] = src.Raw(a.path)
	}
	s.alert = Alert{ID: r.id, Key: r.key, Sev: r.sev, On: true, Text: fill(r.text, args), I18n: r.i18n,
		Args: args, At: now, TTL: r.outTTL}
	return s.alert
}

func offAlert(s *ruleState, now int64) Alert {
	a := s.alert
	a.On, a.At = false, now
	return a
}

// Step evaluates every rule against src at time nowMs (unix ms) and returns
// the alerts that changed, in rule order; nil when none did. Call it on every
// state change and at least every 250 ms, for `for` and `ttl`.
func (e *Engine) Step(src Source, nowMs int64) []Alert {
	now := nowMs
	var changes []Alert
	for i := range e.rules {
		r, s := &e.rules[i], &e.st[i]

		// A momentary alert's time is up: it turns off, but a level rule stays latched.
		if s.on && s.offAt != 0 && now >= s.offAt {
			s.on, s.offAt, s.coolUntil = false, 0, now+r.cool
			changes = append(changes, offAlert(s, now))
		}

		if r.edge != nil {
			v := src.Lookup(r.edge.path)
			had, prev := s.seen, s.prev
			s.prev, s.seen = v, true
			if !had || strictEq(v, prev) || v.unknown() || prev.unknown() {
				continue
			}
			if !r.edge.from.ok(prev) || !r.edge.to.ok(v) {
				continue
			}
			if r.when != nil && !r.when.test(src, now) {
				continue
			}
			if now < s.coolUntil {
				continue
			}
			if s.on {
				changes = append(changes, offAlert(s, now))
			}
			s.on, s.offAt = true, now+r.outTTL
			changes = append(changes, r.turnOn(s, src, now))
			continue
		}

		w := r.when.test(src, now)
		if !(s.on || s.latched) {
			if !w {
				s.since = 0
				continue
			}
			if s.since == 0 { // as rules.js: 0 means "not started"
				s.since = now
			}
			if now-s.since < r.forMs || now < s.coolUntil {
				continue
			}
			s.latched, s.on = true, true
			s.offAt = 0
			if r.ttl != 0 {
				s.offAt = now + r.ttl
			}
			changes = append(changes, r.turnOn(s, src, now))
			continue
		}
		release := !w
		if r.clear != nil {
			release = r.clear.test(src, now)
		}
		if !release {
			continue
		}
		s.latched, s.since = false, 0
		if s.on {
			s.on, s.offAt, s.coolUntil = false, 0, now+r.cool
			changes = append(changes, offAlert(s, now))
		}
	}
	return changes
}

// ---------- text ----------

func isWord(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// fill replaces {name} with args[name] as JavaScript's String() writes it; an
// absent or null arg becomes "" (rules.js's fill).
func fill(text string, args map[string]any) string {
	if strings.IndexByte(text, '{') < 0 {
		return text
	}
	var b strings.Builder
	for i := 0; i < len(text); {
		if text[i] == '{' {
			j := i + 1
			for j < len(text) && isWord(text[j]) {
				j++
			}
			if j > i+1 && j < len(text) && text[j] == '}' {
				if v, ok := args[text[i+1:j]]; ok && v != nil {
					b.WriteString(jsString(v))
				}
				i = j + 1
				continue
			}
		}
		b.WriteByte(text[i])
		i++
	}
	return b.String()
}

// jsString is JavaScript's String(v) for JSON values.
func jsString(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case float64:
		return jsNumber(t)
	case float32:
		return jsNumber(float64(t))
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case []any:
		parts := make([]string, len(t))
		for i, x := range t {
			if x != nil {
				parts[i] = jsString(x)
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}

// jsNumber formats like JavaScript's Number.prototype.toString: the shortest
// round-trip digits, plain notation from 1e-6 up to 1e21, exponent otherwise.
func jsNumber(f float64) string {
	switch {
	case f == 0:
		return "0"
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	sign := ""
	if f < 0 {
		sign, f = "-", -f
	}
	mant, expStr, _ := strings.Cut(strconv.FormatFloat(f, 'e', -1, 64), "e")
	e, _ := strconv.Atoi(expStr)
	digits := strings.Replace(mant, ".", "", 1)
	k, n := len(digits), e+1
	switch {
	case k <= n && n <= 21:
		return sign + digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		return sign + digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		return sign + "0." + strings.Repeat("0", -n) + digits
	}
	exp := n - 1
	es := "+"
	if exp < 0 {
		es, exp = "-", -exp
	}
	if k == 1 {
		return sign + digits + "e" + es + strconv.Itoa(exp)
	}
	return sign + digits[:1] + "." + digits[1:] + "e" + es + strconv.Itoa(exp)
}
