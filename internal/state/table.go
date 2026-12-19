package state

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"spoolup/internal/rules"
)

type vkind uint8

const (
	absent vkind = iota
	vBool
	vNum
	vStr
	vStrs    // a list of strings (the location path)
	vNums    // up to four numbers (the shield faces), kept inline
	vWeapons // the gun list
	vRaw     // a JSON value encoded whole by its owner (the cargo root)
)

// Weapon is one gun of weapons.list.
type Weapon struct {
	Name     string
	Powered  bool
	Ready    bool
	InPreset bool
}

// Value is one leaf. Lists are never changed once stored: a different list is
// a new slice, so tables can share them.
type Value struct {
	k    vkind
	b    bool
	n    float64
	s    string
	strs []string
	weap []Weapon
	fl   uint8
	fn   [4]float64
}

// Present reports whether the leaf is known.
func (v Value) Present() bool { return v.k != absent }

// Bool, Num and Str read a leaf; the second result is false when it is absent
// or of another kind.
func (v Value) Bool() (bool, bool)   { return v.b, v.k == vBool }
func (v Value) Num() (float64, bool) { return v.n, v.k == vNum }
func (v Value) Str() (string, bool)  { return v.s, v.k == vStr }
func (v Value) Strs() []string       { return v.strs }
func (v Value) Weapons() []Weapon    { return v.weap }
func (v Value) Faces() []float64     { return v.fn[:v.fl:v.fl] }
func BoolValue(b bool) Value         { return Value{k: vBool, b: b} }
func NumValue(n float64) Value       { return Value{k: vNum, n: n} }
func StrValue(s string) Value        { return Value{k: vStr, s: s} }

// RawValue is a leaf holding JSON as it is (valid JSON; the caller checks).
// Empty is unknown.
func RawValue(j []byte) Value {
	if len(j) == 0 {
		return Value{}
	}
	return Value{k: vRaw, s: string(j)}
}
func equalStrs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalWeapons(a, b []Weapon) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// same compares two values exactly (after any rounding the caller did).
func same(a, b *Value) bool {
	if a.k != b.k {
		return false
	}
	switch a.k {
	case absent:
		return true
	case vBool:
		return a.b == b.b
	case vNum:
		return a.n == b.n
	case vStr:
		return a.s == b.s
	case vStrs:
		return equalStrs(a.strs, b.strs)
	case vNums:
		return a.fl == b.fl && a.fn == b.fn
	case vWeapons:
		return equalWeapons(a.weap, b.weap)
	case vRaw:
		return a.s == b.s
	}
	return false
}

var pow10 = [...]float64{1, 10, 100, 1000, 10000, 100000, 1000000}

// rounded returns v as it is sent: analog numbers rounded to the field's
// decimals, so "changed" means "changed at the precision decks see".
func rounded(leaf int, v *Value) Value {
	f := &fields[leaf]
	if !f.analog || f.dec < 0 {
		return *v
	}
	out := *v
	p := pow10[f.dec]
	switch v.k {
	case vNum:
		out.n = math.Round(v.n*p) / p
	case vNums:
		for i := 0; i < int(v.fl); i++ {
			out.fn[i] = math.Round(v.fn[i]*p) / p
		}
	}
	return out
}

// Table is one state tree: the leaves plus the assumed toggles.
type Table struct {
	v       [NumLeaves]Value
	assumed map[string]bool
}

// NewTable returns an empty tree (everything unknown, no assumed toggles).
func NewTable() *Table { return &Table{assumed: map[string]bool{}} }

// Get returns a leaf.
func (t *Table) Get(leaf int) Value { return t.v[leaf] }

// Set stores a leaf.
func (t *Table) Set(leaf int, v Value) { t.v[leaf] = v }

// Assumed returns an assumed toggle and whether it is known.
func (t *Table) Assumed(group string) (on, ok bool) {
	on, ok = t.assumed[group]
	return
}

func (t *Table) setBool(leaf int, b bool)  { t.v[leaf] = Value{k: vBool, b: b} }
func (t *Table) setStr(leaf int, s string) { t.v[leaf] = Value{k: vStr, s: s} }
func (t *Table) clear(leaf int)            { t.v[leaf] = Value{} }
func (t *Table) setNum(leaf int, n float64) {
	// NaN or an infinity can't be written as JSON and means nothing to a deck,
	// and the game sends float32's largest number for "can't measure" (radar
	// altitude far from any ground): all of them are unknown, not readings.
	if math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) >= absurd {
		t.v[leaf] = Value{}
		return
	}
	t.v[leaf] = Value{k: vNum, n: n}
}

// setStrNonEmpty stores s, or clears the leaf when the game sent nothing.
func (t *Table) setStrNonEmpty(leaf int, s string) {
	if s == "" {
		t.clear(leaf)
		return
	}
	t.setStr(leaf, s)
}

// anyPresent reports whether any leaf in [lo, hi) is known.
func (t *Table) anyPresent(lo, hi int) bool {
	for i := lo; i < hi; i++ {
		if t.v[i].k != absent {
			return true
		}
	}
	return false
}

// ---------- reading by path (rules.Source) ----------

// Lookup reads a value by dotted path with the rules' semantics: a leaf, an
// object (known when any leaf under it is), an assumed toggle, or a list
// element ("me.loc.path.2"). It does not allocate.
func (t *Table) Lookup(path string) rules.Value {
	if i, ok := byPath[path]; ok {
		n := &nodes[i]
		if n.leaf >= 0 {
			return toRules(&t.v[n.leaf])
		}
		if t.anyPresent(n.lo, n.hi) {
			return rules.Value{Kind: rules.Object}
		}
		return rules.Value{}
	}
	if g, ok := strings.CutPrefix(path, "assumed."); ok {
		if on, ok := t.assumed[g]; ok {
			return rules.Value{Kind: rules.Bool, B: on}
		}
		return rules.Value{}
	}
	if path == "assumed" {
		return rules.Value{Kind: rules.Object}
	}
	// a list element: "<leaf>.<index>"
	j := strings.LastIndexByte(path, '.')
	if j < 0 {
		return rules.Value{}
	}
	i, ok := byPath[path[:j]]
	if !ok || nodes[i].leaf < 0 {
		return rules.Value{}
	}
	idx, err := strconv.Atoi(path[j+1:])
	if err != nil || idx < 0 || strconv.Itoa(idx) != path[j+1:] {
		return rules.Value{}
	}
	v := &t.v[nodes[i].leaf]
	switch v.k {
	case vStrs:
		if idx < len(v.strs) {
			return rules.Value{Kind: rules.String, S: v.strs[idx]}
		}
	case vNums:
		if idx < int(v.fl) {
			return rules.Value{Kind: rules.Number, N: v.fn[idx]}
		}
	case vWeapons:
		if idx < len(v.weap) {
			return rules.Value{Kind: rules.Object}
		}
	}
	return rules.Value{}
}

func toRules(v *Value) rules.Value {
	switch v.k {
	case vBool:
		return rules.Value{Kind: rules.Bool, B: v.b}
	case vNum:
		return rules.Value{Kind: rules.Number, N: v.n}
	case vStr:
		return rules.Value{Kind: rules.String, S: v.s}
	case vStrs, vNums, vWeapons, vRaw:
		return rules.Value{Kind: rules.Object}
	}
	return rules.Value{}
}

// Raw reads a value by path as plain Go data for JSON (alert args); nil when
// unknown.
func (t *Table) Raw(path string) any {
	if i, ok := byPath[path]; ok {
		n := &nodes[i]
		if n.leaf >= 0 {
			return rawOf(&t.v[n.leaf])
		}
		if !t.anyPresent(n.lo, n.hi) {
			return nil
		}
		return t.rawObject(i)
	}
	switch v := t.Lookup(path); v.Kind {
	case rules.Bool:
		return v.B
	case rules.Number:
		return v.N
	case rules.String:
		return v.S
	}
	return nil
}

func rawOf(v *Value) any {
	switch v.k {
	case vBool:
		return v.b
	case vNum:
		return v.n
	case vStr:
		return v.s
	case vStrs:
		return append([]string(nil), v.strs...)
	case vNums:
		return append([]float64(nil), v.fn[:v.fl]...)
	case vWeapons:
		out := make([]map[string]any, len(v.weap))
		for i, w := range v.weap {
			out[i] = map[string]any{"name": w.Name, "powered": w.Powered, "ready": w.Ready, "inPreset": w.InPreset}
		}
		return out
	case vRaw:
		return json.RawMessage(v.s)
	}
	return nil
}

func (t *Table) rawObject(i int) map[string]any {
	out := map[string]any{}
	for _, c := range nodes[i].children {
		n := &nodes[c]
		if n.leaf >= 0 {
			if v := rawOf(&t.v[n.leaf]); v != nil {
				out[n.name] = v
			}
		} else if t.anyPresent(n.lo, n.hi) {
			out[n.name] = t.rawObject(c)
		}
	}
	return out
}

// ---------- JSON ----------

// appendValue writes a leaf as JSON, rounded as it is sent.
func appendValue(b []byte, leaf int, v *Value) []byte {
	dec := fields[leaf].dec
	switch v.k {
	case vBool:
		return strconv.AppendBool(b, v.b)
	case vNum:
		return appendNum(b, v.n, dec)
	case vStr:
		return appendString(b, v.s)
	case vStrs:
		b = append(b, '[')
		for i, s := range v.strs {
			if i > 0 {
				b = append(b, ',')
			}
			b = appendString(b, s)
		}
		return append(b, ']')
	case vNums:
		b = append(b, '[')
		for i := 0; i < int(v.fl); i++ {
			if i > 0 {
				b = append(b, ',')
			}
			b = appendNum(b, v.fn[i], dec)
		}
		return append(b, ']')
	case vWeapons:
		b = append(b, '[')
		for i, w := range v.weap {
			if i > 0 {
				b = append(b, ',')
			}
			b = append(b, `{"name":`...)
			b = appendString(b, w.Name)
			b = append(b, `,"powered":`...)
			b = strconv.AppendBool(b, w.Powered)
			b = append(b, `,"ready":`...)
			b = strconv.AppendBool(b, w.Ready)
			b = append(b, `,"inPreset":`...)
			b = strconv.AppendBool(b, w.InPreset)
			b = append(b, '}')
		}
		return append(b, ']')
	case vRaw:
		return append(b, v.s...)
	}
	return append(b, "null"...)
}

func appendNum(b []byte, n float64, dec int) []byte {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return append(b, "null"...)
	}
	if dec < 0 {
		return strconv.AppendFloat(b, n, 'f', -1, 64)
	}
	n = math.Round(n*pow10[dec]) / pow10[dec]
	if n == 0 {
		return append(b, '0') // not "-0"
	}
	start := len(b)
	b = strconv.AppendFloat(b, n, 'f', dec, 64)
	if dec > 0 {
		// trailing zeros say nothing a deck needs: 0.500 → 0.5, 12.0 → 12
		end := len(b)
		for end > start && b[end-1] == '0' {
			end--
		}
		if end > start && b[end-1] == '.' {
			end--
		}
		b = b[:end]
	}
	return b
}

const hexDigits = "0123456789abcdef"

// appendString writes s as a JSON string. Valid UTF-8 passes through; bad
// bytes become U+FFFD so a deck's JSON.parse never fails on a player name.
func appendString(b []byte, s string) []byte {
	b = append(b, '"')
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			switch {
			case c == '"' || c == '\\':
				b = append(b, '\\', c)
			case c == '\n':
				b = append(b, '\\', 'n')
			case c == '\r':
				b = append(b, '\\', 'r')
			case c == '\t':
				b = append(b, '\\', 't')
			case c < 0x20 || c == 0x7f:
				b = append(b, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&15])
			default:
				b = append(b, c)
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			b = append(b, `\ufffd`...)
		case r == '\u2028' || r == '\u2029':
			b = append(b, '\\', 'u', '2', '0', '2', hexDigits[r&15])
		default:
			b = append(b, s[i:i+size]...)
		}
		i += size
	}
	return append(b, '"')
}

// appendObject writes the object node i of t ({} members of known leaves).
func (t *Table) appendObject(b []byte, i int) []byte {
	b = append(b, '{')
	first := true
	for _, c := range nodes[i].children {
		n := &nodes[c]
		if !t.anyPresent(n.lo, n.hi) {
			continue
		}
		if !first {
			b = append(b, ',')
		}
		first = false
		b = appendString(b, n.name)
		b = append(b, ':')
		if n.leaf >= 0 {
			b = appendValue(b, n.leaf, &t.v[n.leaf])
		} else {
			b = t.appendObject(b, c)
		}
	}
	return append(b, '}')
}

// AppendJSON writes the whole tree, for a `snap`. Roots that are unknown are
// written as null (a deck shows "no ship" rather than an empty ship), and
// unknown leaves inside a known object are left out.
func (t *Table) AppendJSON(b []byte, mask int) []byte {
	b = append(b, '{')
	first := true
	for _, r := range roots {
		n := &nodes[r]
		if mask&n.root == 0 {
			continue
		}
		if !first {
			b = append(b, ',')
		}
		first = false
		b = appendString(b, n.name)
		b = append(b, ':')
		if t.anyPresent(n.lo, n.hi) {
			b = t.appendObject(b, r)
		} else {
			b = append(b, "null"...)
		}
	}
	if mask&RootAssumed != 0 {
		if !first {
			b = append(b, ',')
		}
		b = append(b, `"assumed":`...)
		b = t.appendAssumed(b)
	}
	return append(b, '}')
}

func (t *Table) appendAssumed(b []byte) []byte {
	keys := make([]string, 0, len(t.assumed))
	for k := range t.assumed {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b = append(b, '{')
	for i, k := range keys {
		if i > 0 {
			b = append(b, ',')
		}
		b = appendString(b, k)
		b = append(b, ':')
		b = strconv.AppendBool(b, t.assumed[k])
	}
	return append(b, '}')
}
