package app

import "testing"

// A first start must not make Windows ask about the network by itself.
func TestQuietListen(t *testing.T) {
	asked := 0
	facts := func(f fwFacts) func() fwFacts { return func() fwFacts { asked++; return f } }
	cases := []struct {
		name            string
		listen          string
		windows, cached bool
		f               fwFacts
		addr            string
		loopback, seen  bool
		asks            int
	}{
		{"--listen wins", "127.0.0.1", true, false, fwFacts{}, "127.0.0.1", false, false, 0},
		{"--listen 0.0.0.0 wins", "0.0.0.0", true, false, fwFacts{}, "0.0.0.0", false, false, 0},
		{"not Windows", "", false, false, fwFacts{}, "", false, false, 0},
		{"a rule seen before", "", true, true, fwFacts{}, "", false, false, 0},
		{"a rule now", "", true, false, fwFacts{Known: true, On: true, Rule: true}, "", false, true, 1},
		{"no rule, firewall on: this PC only", "", true, false, fwFacts{Known: true, On: true}, "127.0.0.1", true, false, 1},
		{"no rule, firewall off", "", true, false, fwFacts{Known: true}, "", false, false, 1},
		{"can't tell: this PC only", "", true, false, fwFacts{}, "127.0.0.1", true, false, 1},
	}
	for _, c := range cases {
		asked = 0
		addr, loop, seen := quietListen(c.listen, c.windows, c.cached, facts(c.f))
		if addr != c.addr || loop != c.loopback || seen != c.seen || asked != c.asks {
			t.Errorf("%s: %q %v %v (asked %d), want %q %v %v (asked %d)", c.name, addr, loop, seen, asked, c.addr, c.loopback, c.seen, c.asks)
		}
	}
}
