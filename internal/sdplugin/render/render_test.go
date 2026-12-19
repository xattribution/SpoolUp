package render

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden SVGs in testdata")

func testIcons(t *testing.T) Icons {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "data", "icons.json"))
	if err != nil {
		t.Fatal(err)
	}
	ic, err := ParseIcons(raw)
	if err != nil {
		t.Fatal(err)
	}
	return ic
}

// One face per kind and look; their SVG is kept in testdata so any change to
// the design shows up as a reviewed diff (go test ./internal/sdplugin/render -update).
var goldens = map[string]Face{
	"action-plain":    {Kind: KindAction, Icon: "gear", Label: "Gear", Ratio: NoRatio},
	"action-on":       {Kind: KindAction, Icon: "gear", Label: "Gear", Look: On, Ratio: NoRatio},
	"action-off":      {Kind: KindAction, Icon: "power-weapons", Label: "WEP", Look: Off, Ratio: NoRatio},
	"action-moving":   {Kind: KindAction, Icon: "gear", Label: "Gear", Look: Moving, Frame: 3, Ratio: NoRatio},
	"action-assumed":  {Kind: KindAction, Icon: "flight-ready", Label: "Ready", Look: On, Assumed: true, Ratio: NoRatio},
	"action-unknown":  {Kind: KindAction, Icon: "gear", Label: "Gear", Look: Unknown, Ratio: NoRatio},
	"action-offline":  {Kind: KindAction, Icon: "gear", Label: "Gear", Offline: true, Ratio: NoRatio},
	"action-refused":  {Kind: KindAction, Icon: "decoy", Label: "Decoy", Flash: "FOCUS", Ratio: NoRatio},
	"action-danger":   {Kind: KindAction, Icon: "eject", Label: "Eject", Danger: true, Ratio: NoRatio},
	"action-arming":   {Kind: KindAction, Icon: "eject", Label: "Eject", Danger: true, Arm: 4, Note: "HOLD", Pressed: true, Ratio: NoRatio},
	"gauge":           {Kind: KindGauge, Caption: "Hull", Value: "41", Unit: "%", Ratio: 410, Level: Caution},
	"gauge-critical":  {Kind: KindGauge, Caption: "Hydrogen", Value: "8", Unit: "%", Ratio: 80, Level: Critical},
	"gauge-heading":   {Kind: KindGauge, Caption: "Heading", Value: "236", Unit: "°", Ratio: NoRatio},
	"lamp-nominal":    {Kind: KindLamp, Value: "PWR", Ratio: NoRatio},
	"lamp-major":      {Kind: KindLamp, Value: "MISL", Level: Warning, Ratio: NoRatio},
	"lamp-blink-dark": {Kind: KindLamp, Value: "HIT", Level: Warning, Blink: true, Frame: 1, Ratio: NoRatio},
	"alert-clear":     {Kind: KindAlert, Label: "All clear", Ratio: NoRatio},
	"alert-critical":  {Kind: KindAlert, Text: "MISSILE INBOUND", Level: Critical, More: 2, Ratio: NoRatio},
	"quantum-travel":  {Kind: KindQuantum, Value: "0:13", Caption: "Baijini Point", Ratio: 310, Look: On, Accent: Cyan},
	"shields":         {Kind: KindShields, Value: "78", Label: "Shields", Shields: [4]int16{190, 910, 1000, 1000}, Ratio: NoRatio},
	"info-location":   {Kind: KindInfo, Caption: "Armistice", Text: "Riker Memorial Spaceport", Look: On, Accent: Green, Ratio: NoRatio},
	"status-live":     {Kind: KindStatus, Value: "LIVE", Text: "12 ms", Accent: Green, Ratio: NoRatio},
}

var stripGoldens = map[string]Strip{
	"strip-speed":  {Caption: "Speed", Value: "66", Unit: "m/s", Tape: 15, Tabs: 5, Ratio: NoRatio, Sel: -1},
	"strip-power":  {Kind: StripSystems, Items: [3]Item{{"WPN", 0, false}, {"THR", 1, false}, {"SHD", -1, false}}, Sel: 1, Ratio: NoRatio, Tape: -1},
	"strip-opmode": {Kind: StripChoice, Caption: "Operator mode", Hint: "Push to set", Items: [3]Item{{"Scan", 0, false}, {"Mining", 0, true}, {"Salvage", 0, false}}, Ratio: NoRatio, Tape: -1, Sel: -1},
}

func TestGolden(t *testing.T) {
	icons := testIcons(t)
	check := func(name, svg string) {
		path := filepath.Join("testdata", name+".svg")
		if *update {
			os.MkdirAll("testdata", 0o755)
			if err := os.WriteFile(path, []byte(svg), 0o644); err != nil {
				t.Fatal(err)
			}
			return
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v (run with -update to create it)", name, err)
		}
		if string(want) != svg {
			t.Errorf("%s changed; review and run with -update if intended\n got: %.300s", name, svg)
		}
	}
	for name, f := range goldens {
		check(name, Render(icons, f))
	}
	for name, s := range stripGoldens {
		check(name, RenderStrip(icons, s))
	}
}

// The Stream Deck app's SVG renderer handles a Tiny-1.2-class subset; these
// would draw differently there than in a browser, or not at all.
func TestOnlySafeSVG(t *testing.T) {
	icons := testIcons(t)
	var all []string
	for _, f := range goldens {
		all = append(all, Render(icons, f))
	}
	for _, s := range stripGoldens {
		all = append(all, RenderStrip(icons, s))
	}
	for _, svg := range all {
		for _, bad := range []string{"<filter", "<clipPath", "<mask", "<pattern", "<style", "<animate", "<foreignObject", "currentColor", "<image", "dominant-baseline", "letter-spacing"} {
			if strings.Contains(svg, bad) {
				t.Errorf("uses %s: %.120s", bad, svg)
			}
		}
		if !strings.HasPrefix(svg, `<svg xmlns="http://www.w3.org/2000/svg"`) || !strings.HasSuffix(svg, "</svg>") {
			t.Errorf("not a whole SVG document: %.80s", svg)
		}
	}
}

func TestEqualFacesDrawEqualSVG(t *testing.T) {
	icons := testIcons(t)
	f := goldens["gauge"]
	if Render(icons, f) != Render(icons, f) {
		t.Fatal("rendering is not deterministic")
	}
	g := f
	g.Value = "40"
	if Render(icons, f) == Render(icons, g) {
		t.Fatal("a different value drew the same key")
	}
}

func TestTextFitting(t *testing.T) {
	lines, size := wrapFit("GEAR UP — LOW AND SLOW", 126, 30, 15, 3)
	if len(lines) < 2 || len(lines) > 3 || size < 15 {
		t.Fatalf("wrapped %q at %v", lines, size)
	}
	for _, l := range lines {
		if strings.HasSuffix(l, "…") {
			t.Fatalf("clipped a text that fits: %q", lines)
		}
	}
	if got := clip("SUPERCALIFRAGILISTIC", 60, 20); !strings.HasSuffix(got, "…") || width(got, 20) > 60 {
		t.Fatalf("clip gave %q", got)
	}
	if s := fit("GEAR", 128, 23, 15); s != 23 {
		t.Fatalf("a short label shrank to %v", s)
	}
}
