package rules

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

type vectorStep struct {
	T      int64                        `json:"t"`
	State  json.RawMessage              `json:"state"`
	Same   bool                         `json:"same"`
	Expect []map[string]json.RawMessage `json:"expect"`
	Active []string                     `json:"active"`
}

type vectorCase struct {
	Name    string            `json:"name"`
	Rules   []json.RawMessage `json:"rules"`
	Ruleset string            `json:"ruleset"`
	Steps   []vectorStep      `json:"steps"`
}

func readFile(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../data/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func realRules(t testing.TB) []Rule {
	t.Helper()
	rs, err := Parse(readFile(t, "alerts.json"))
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// canon re-encodes JSON so values compare regardless of spacing and key order.
func canon(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var x any
	if err := json.Unmarshal(b, &x); err != nil {
		t.Fatal(err)
	}
	b, _ = json.Marshal(x)
	return string(b)
}

// TestVectors runs data/alerts.tests.json, the same file deck/js/core/rules.test.mjs runs
// through rules.js.
func TestVectors(t *testing.T) {
	var file struct {
		Cases []vectorCase `json:"cases"`
	}
	if err := json.Unmarshal(readFile(t, "alerts.tests.json"), &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) < 40 {
		t.Fatalf("only %d cases", len(file.Cases))
	}
	real := realRules(t)
	for _, c := range file.Cases {
		t.Run(c.Name, func(t *testing.T) {
			var rs []Rule
			switch {
			case c.Ruleset == "alerts":
				rs = real
			case c.Ruleset != "":
				t.Fatalf("unknown ruleset %q", c.Ruleset)
			default:
				raw, _ := json.Marshal(map[string]any{"version": 1, "rules": c.Rules})
				var err error
				if rs, err = Parse(raw); err != nil {
					t.Fatal(err)
				}
			}
			e := New(rs)
			var state any
			for i, s := range c.Steps {
				if !s.Same {
					state = nil
					if err := json.Unmarshal(s.State, &state); err != nil {
						t.Fatal(err)
					}
				}
				got := e.Step(JSONSource(state), s.T)
				if len(got) != len(s.Expect) {
					t.Fatalf("step %d (t=%d): %d changes %v, want %d", i, s.T, len(got), summary(got), len(s.Expect))
				}
				for j, want := range s.Expect {
					have := map[string]any{}
					b, _ := json.Marshal(got[j])
					json.Unmarshal(b, &have)
					for k, w := range want {
						var wv any
						json.Unmarshal(w, &wv)
						if canon(t, have[k]) != canon(t, wv) {
							t.Errorf("step %d (t=%d), change %d: %s = %s, want %s", i, s.T, j, k, canon(t, have[k]), canon(t, wv))
						}
					}
				}
				if s.Active != nil {
					ids := []string{}
					for _, a := range e.Active() {
						ids = append(ids, a.ID)
					}
					if !reflect.DeepEqual(ids, s.Active) {
						t.Errorf("step %d (t=%d): active %v, want %v", i, s.T, ids, s.Active)
					}
				}
			}
		})
	}
}

func summary(as []Alert) string {
	var parts []string
	for _, a := range as {
		on := "off"
		if a.On {
			on = "on"
		}
		parts = append(parts, a.ID+":"+on)
	}
	return "[" + strings.Join(parts, " ") + "]"
}

func TestParseRealFile(t *testing.T) {
	rs := realRules(t)
	if len(rs) < 25 {
		t.Fatalf("only %d rules", len(rs))
	}
	if rs[0].ID() != "missile" || rs[0].Key() != "missile" {
		t.Errorf("first rule %s/%s", rs[0].ID(), rs[0].Key())
	}
}

func TestParseErrors(t *testing.T) {
	for name, body := range map[string]string{
		"no key":        `{"rules":[{"sev":"info"}]}`,
		"bad sev":       `{"rules":[{"key":"a","sev":"loud"}]}`,
		"unknown op":    `{"rules":[{"key":"a","sev":"info","when":{"path":"x","op":"like","value":1}}]}`,
		"no path":       `{"rules":[{"key":"a","sev":"info","when":{"op":"eq","value":1}}]}`,
		"lt string":     `{"rules":[{"key":"a","sev":"info","when":{"path":"x","op":"lt","value":"5"}}]}`,
		"in not list":   `{"rules":[{"key":"a","sev":"info","when":{"path":"x","op":"in","value":"up"}}]}`,
		"edge no path":  `{"rules":[{"key":"a","sev":"info","edge":{"from":1}}]}`,
		"duplicate id":  `{"rules":[{"key":"a","sev":"info"},{"key":"a","sev":"info"}]}`,
		"negative ttl":  `{"rules":[{"key":"a","sev":"info","ttl":-1}]}`,
		"fraction for":  `{"rules":[{"key":"a","sev":"info","for":1.5}]}`,
		"all not list":  `{"rules":[{"key":"a","sev":"info","when":{"all":{"path":"x","op":"truthy"}}}]}`,
		"version 2":     `{"version":2,"rules":[]}`,
		"not json":      `{"rules":[`,
		"nested bad op": `{"rules":[{"key":"a","sev":"info","clear":{"any":[{"not":{"path":"x","op":"?"}}]}}]}`,
	} {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestJSNumber(t *testing.T) {
	for f, want := range map[float64]string{
		0: "0", 1: "1", -1: "-1", 0.5: "0.5", 3: "3", 1e21: "1e+21", 1e20: "100000000000000000000",
		1e-6: "0.000001", 1e-7: "1e-7", 1.25e-7: "1.25e-7", 123.456: "123.456", 2.5e25: "2.5e+25",
	} {
		if got := jsNumber(f); got != want {
			t.Errorf("jsNumber(%v) = %q, want %q", f, got, want)
		}
	}
}

// steady is a realistic state with nothing alarming in it.
func steady(t testing.TB) Source {
	var tree any
	err := json.Unmarshal([]byte(`{
	  "link": {"game": "ingame", "telemetry": "live"},
	  "game": {"ping": 42, "loss": 0, "fps": 60},
	  "me": {"hp": 1, "o2": 1, "food": 0.7, "water": 0.6, "dead": false, "downed": false, "crime": 0, "loco": "seat",
	         "env": {"temp": 20, "rad": 0, "air": true},
	         "loc": {"path": ["Stanton", "ArcCorp", "Area18"], "armistice": true},
	         "contract": {"title": "Delivery", "ends": 99999999999999}},
	  "ship": {"landed": false, "gear": "up", "alt": 4000, "ralt": 3000, "speed": 200, "vs": 1, "h2": 0.9, "qt": 0.8, "hull": 1,
	           "boost": {"crit": false}, "power": {"shgen": true}, "shields": {"level": 0.9},
	           "q": {"state": "idle", "spool": 0, "cal": 0},
	           "ann": {"pwr": 0, "wpn": 0, "thr": 0, "shld": 0, "cool": 0, "qdrv": 0, "radr": 0, "prox": 0, "hit": 0, "misl": 0}}
	}`), &tree)
	if err != nil {
		t.Fatal(err)
	}
	return JSONSource(tree)
}

func TestStepSteadyStateAllocatesNothing(t *testing.T) {
	e := New(realRules(t))
	src := steady(t)
	now := int64(1_000_000)
	e.Step(src, now) // the first sight of each edge path
	allocs := testing.AllocsPerRun(200, func() {
		now += 50
		if got := e.Step(src, now); got != nil {
			t.Fatalf("changes in a steady state: %v", summary(got))
		}
	})
	if allocs != 0 {
		t.Errorf("Step allocates %.1f times per call in a steady state", allocs)
	}
}

func BenchmarkStep(b *testing.B) {
	e := New(realRules(b))
	src := steady(b)
	now := int64(1_000_000)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		now += 50
		e.Step(src, now)
	}
}
