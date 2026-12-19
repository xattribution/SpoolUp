package lights

import (
	"math"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 18, 20, 0, 0, 0, time.UTC)

func testEngine(t *testing.T, calm bool, user map[string]Look) *engine {
	t.Helper()
	pal, errs := compilePalette(user)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	return newEngine(pal, calm)
}

func near(a, b Color) bool {
	return math.Abs(a.R-b.R) < 1e-9 && math.Abs(a.G-b.G) < 1e-9 && math.Abs(a.B-b.B) < 1e-9
}

func TestCrossFadeMath(t *testing.T) {
	e := testEngine(t, false, nil)
	flight, armistice := e.pal["flight"].base, e.pal["armistice"].base

	e.setSignal(Signal{Context: "flight", Shields: -1}, t0)
	if c, _, rel := e.render(t0, false); rel || !near(c, flight) {
		t.Fatalf("from hands-off the look shows at once, got %+v released=%v", c, rel)
	}
	t1 := t0.Add(5 * time.Second)
	e.setSignal(Signal{Context: "armistice", Shields: -1}, t1)
	for _, tc := range []struct {
		at   time.Duration
		want Color
	}{
		{0, flight},
		{100 * time.Millisecond, lerp(flight, armistice, smoothstep(0.25))},
		{200 * time.Millisecond, lerp(flight, armistice, 0.5)},
		{300 * time.Millisecond, lerp(flight, armistice, smoothstep(0.75))},
		{400 * time.Millisecond, armistice},
		{time.Second, armistice},
	} {
		c, animated, _ := e.render(t1.Add(tc.at), false)
		if !near(c, tc.want) {
			t.Errorf("at %v: got %+v want %+v", tc.at, c, tc.want)
		}
		if tc.at >= fadeTime && animated {
			t.Errorf("at %v a steady look still says animated", tc.at)
		}
	}
	if smoothstep(0.5) != 0.5 || smoothstep(0) != 0 || smoothstep(1) != 1 {
		t.Fatal("smoothstep endpoints")
	}

	// A change mid-fade starts from what is showing, so there is no jump.
	t2 := t1.Add(10 * time.Second)
	e.setSignal(Signal{Context: "flight", Shields: -1}, t2)
	mid, _, _ := e.render(t2.Add(200*time.Millisecond), false)
	e.setSignal(Signal{Context: "onfoot", Shields: -1}, t2.Add(200*time.Millisecond))
	after, _, _ := e.render(t2.Add(200*time.Millisecond), false)
	if !near(mid, after) {
		t.Fatalf("retarget mid-fade jumped: %+v â†’ %+v", mid, after)
	}
}

func TestPriorities(t *testing.T) {
	e := testEngine(t, false, nil)
	now := t0
	for _, tc := range []struct {
		sig  Signal
		mode string
	}{
		{Signal{Context: "offline"}, "off"},
		{Signal{Context: ""}, "off"},
		{Signal{Context: "flight"}, "flight"},
		{Signal{Context: "flight", Severity: "info"}, "flight"},
		{Signal{Context: "combat", Severity: "caution"}, "caution"},
		{Signal{Context: "combat", Severity: "warning"}, "warning"},
		{Signal{Context: "dead", Severity: "critical"}, "critical"},
		{Signal{Context: "dead"}, "dead"},
		{Signal{Context: "mystery"}, "idle"},
	} {
		now = now.Add(time.Second)
		e.setSignal(tc.sig, now)
		if m := e.mode(); m != tc.mode {
			t.Errorf("%+v: mode %q want %q", tc.sig, m, tc.mode)
		}
	}

	// A hit flashes over caution and context, never over warning or critical.
	for _, tc := range []struct {
		sev   string
		flash bool
	}{{"", true}, {"caution", true}, {"warning", false}, {"critical", false}} {
		e := testEngine(t, false, nil)
		e.setSignal(Signal{Context: "combat", Severity: tc.sev}, t0)
		e.setSignal(Signal{Context: "combat", Severity: tc.sev, Hit: true}, t0.Add(time.Second))
		if got := e.flashes == 1; got != tc.flash {
			t.Errorf("severity %q: flashed=%v want %v", tc.sev, got, tc.flash)
		}
	}
}

func TestHitFlashIsSoft(t *testing.T) {
	e := testEngine(t, false, nil)
	e.setSignal(Signal{Context: "flight", Shields: -1}, t0)
	hit := t0.Add(time.Second)
	e.setSignal(Signal{Context: "flight", Shields: -1, Hit: true}, hit)
	base := e.pal["flight"].base
	start, _, _ := e.render(hit, false)
	if !near(start, base) {
		t.Fatalf("a flash must start from the base color, got %+v", start)
	}
	peak, animated, _ := e.render(hit.Add(flashTime/2), false)
	if !animated || peak.R < 0.8 {
		t.Fatalf("no flash at its peak: %+v", peak)
	}
	// No step bigger than a gentle ramp between 10 ms samples.
	prev := start
	for d := 10 * time.Millisecond; d <= flashTime+20*time.Millisecond; d += 10 * time.Millisecond {
		c, _, _ := e.render(hit.Add(d), false)
		if math.Abs(c.R-prev.R) > 0.1 || math.Abs(c.G-prev.G) > 0.1 || math.Abs(c.B-prev.B) > 0.1 {
			t.Fatalf("hard edge at %v: %+v â†’ %+v", d, prev, c)
		}
		prev = c
	}
	if !near(prev, base) {
		t.Fatalf("the flash didn't end: %+v", prev)
	}
	// Slow outputs leave the flash out.
	e.setSignal(Signal{Context: "flight", Shields: -1}, hit.Add(2*time.Second))
	e.setSignal(Signal{Context: "flight", Shields: -1, Hit: true}, hit.Add(3*time.Second))
	if c, _, _ := e.render(hit.Add(3*time.Second+flashTime/2), true); !near(c, base) {
		t.Fatalf("noFlash still flashed: %+v", c)
	}
}

// Hits hammered at 20 Hz for ten seconds never make more than two flashes in
// any one-second window.
func TestFlashCeiling(t *testing.T) {
	e := testEngine(t, false, nil)
	e.setSignal(Signal{Context: "combat", Shields: 0.5}, t0)
	var starts []time.Time
	now := t0
	for i := 0; i < 400; i++ {
		now = now.Add(25 * time.Millisecond)
		before := e.flashes
		e.setSignal(Signal{Context: "combat", Shields: 0.5, Hit: i%2 == 0}, now)
		if e.flashes > before {
			starts = append(starts, now)
		}
	}
	if len(starts) < 15 {
		t.Fatalf("only %d flashes in 10 s of hits; the limiter is too strict", len(starts))
	}
	for i := range starts {
		n := 0
		for _, s := range starts[i:] {
			if s.Sub(starts[i]) <= time.Second {
				n++
			}
		}
		if n > 2 {
			t.Fatalf("%d flashes within one second starting at %v", n, starts[i].Sub(t0))
		}
	}
}

// countPeaks counts the local maxima of an output's level, sampled every 5 ms.
func countPeaks(e *engine, from time.Time, span time.Duration) int {
	var prev, prev2 float64 = -1, -1
	peaks := 0
	for d := time.Duration(0); d <= span; d += 5 * time.Millisecond {
		c, _, _ := e.render(from.Add(d), false)
		l := c.Level()
		if prev2 >= 0 && prev > prev2 && prev >= l {
			peaks++
		}
		prev2, prev = prev, l
	}
	return peaks
}

func TestPulseCeiling(t *testing.T) {
	// Even a palette asking for a 10 Hz strobe gets 2 Hz at most.
	e := testEngine(t, false, map[string]Look{"critical": {Color: "#ff0000", Level: 1, Anim: "pulse", PeriodMs: 100}})
	if p := e.pal["critical"].period; p != minPulse {
		t.Fatalf("pulse period %v, want it clamped to %v", p, minPulse)
	}
	e.setSignal(Signal{Context: "combat", Severity: "critical"}, t0)
	if n := countPeaks(e, t0.Add(time.Second), 10*time.Second); n > 20 {
		t.Fatalf("%d pulse peaks in 10 s", n)
	}
	// The default critical pulse is 1 Hz, and every step is gentle.
	e = testEngine(t, false, nil)
	e.setSignal(Signal{Context: "combat", Severity: "critical"}, t0)
	if n := countPeaks(e, t0.Add(time.Second), 10*time.Second); n < 9 || n > 11 {
		t.Fatalf("%d peaks in 10 s, want about 10", n)
	}
}

func TestCalmMode(t *testing.T) {
	now := t0
	e := testEngine(t, true, nil)
	for _, sev := range []string{"critical", "warning", "caution"} {
		e.setSignal(Signal{Context: "combat", Severity: sev}, now)
		want := e.pal[sev].base
		for d := time.Second; d < 5*time.Second; d += 37 * time.Millisecond {
			c, animated, _ := e.render(now.Add(d), false)
			if !near(c, want) || animated {
				t.Fatalf("%s in calm mode moved at %v: %+v", sev, d, c)
			}
		}
		now = now.Add(10 * time.Second)
	}
	e.setSignal(Signal{Context: "quantum"}, now)
	a, _, _ := e.render(now.Add(time.Second), false)
	b, _, _ := e.render(now.Add(2300*time.Millisecond), false)
	if !near(a, b) {
		t.Fatal("quantum shimmer moved in calm mode")
	}
	e.setSignal(Signal{Context: "quantum", Hit: true}, now.Add(3*time.Second))
	if e.flashes != 0 {
		t.Fatal("calm mode flashed")
	}

	// Turning calm on stops a running flash too.
	e = testEngine(t, false, nil)
	e.setSignal(Signal{Context: "flight"}, now)
	e.setSignal(Signal{Context: "flight", Hit: true}, now.Add(time.Second))
	e.setPalette(e.pal, true, now.Add(time.Second+50*time.Millisecond))
	c, _, _ := e.render(now.Add(time.Second+flashTime/2), false)
	if c.R > e.pal["flight"].base.R+0.01 {
		t.Fatalf("flash survived calm mode: %+v", c)
	}
}

func TestShieldsRedden(t *testing.T) {
	e := testEngine(t, false, nil)
	e.setSignal(Signal{Context: "combat", Shields: 1}, t0)
	full, _, _ := e.render(t0, false)
	e.setSignal(Signal{Context: "combat", Shields: 0.1}, t0.Add(time.Second))
	low, _, _ := e.render(t0.Add(2*time.Second), false)
	if !(low.G < full.G) || math.Abs(low.Level()-full.Level()) > 0.01 {
		t.Fatalf("low shields should be redder at the same level: %+v vs %+v", low, full)
	}
}

func TestPaletteErrors(t *testing.T) {
	pal, errs := compilePalette(map[string]Look{
		"flight":  {Color: "blue", Level: 1},
		"nope":    {Color: "#ffffff"},
		"warning": {Color: "#ff0000", Anim: "strobe"},
	})
	if len(errs) != 3 {
		t.Fatalf("want 3 errors, got %v", errs)
	}
	def, _ := compile("flight", DefaultPalette()["flight"])
	if pal["flight"] != def {
		t.Fatal("a broken entry must keep the default")
	}
}

func TestColorSplit(t *testing.T) {
	c := Color{0.5, 0.25, 0}
	r, g, b, l := c.Split()
	if r != 255 || g != 128 || b != 0 || l != 0.5 {
		t.Fatalf("split %d %d %d %v", r, g, b, l)
	}
	if r, g, b := c.RGB8(); r != 128 || g != 64 || b != 0 {
		t.Fatalf("rgb8 %d %d %d", r, g, b)
	}
	if c, ok := parseHex("#1438ff"); !ok || c.Hex() != "#1438ff" {
		t.Fatal("hex round trip")
	}
}

func TestRGBToXY(t *testing.T) {
	for _, tc := range []struct {
		r, g, b uint8
		x, y    float64
	}{
		{255, 0, 0, 0.64, 0.33},
		{0, 255, 0, 0.30, 0.60},
		{0, 0, 255, 0.15, 0.06},
		{255, 255, 255, 0.3127, 0.3290},
	} {
		p := rgbToXY(tc.r, tc.g, tc.b)
		if math.Abs(p.X-tc.x) > 0.005 || math.Abs(p.Y-tc.y) > 0.005 {
			t.Errorf("%d,%d,%d â†’ %+v, want %v,%v", tc.r, tc.g, tc.b, p, tc.x, tc.y)
		}
	}
	// A point beyond the red corner lands on the triangle's edge near it.
	if inTriangle(xy{0.75, 0.25}, gamutC) {
		t.Fatal("test point should be outside gamut C")
	}
	out := clampToGamut(xy{0.75, 0.25}, gamutC)
	if out.X > 0.6915+1e-9 || math.Hypot(out.X-0.6915, out.Y-0.3083) > 0.08 {
		t.Fatalf("clamped far from the red corner: %+v", out)
	}
	in := xy{0.3, 0.3}
	if clampToGamut(in, gamutC) != in {
		t.Fatal("a point inside the gamut must not move")
	}
}
