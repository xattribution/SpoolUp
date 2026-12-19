package qr

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The golden matrices come from the 2.x qr.js (testdata/gen.js), so these
// tests prove the port draws the same code, mask choice included.
func TestMatchesQRJS(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]string
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 8 {
		t.Fatalf("only %d golden cases", len(cases))
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			gold, err := os.ReadFile(filepath.Join("testdata", name+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			rows := strings.Fields(string(gold))
			c, err := Encode(text)
			if err != nil {
				t.Fatal(err)
			}
			if c.Size != len(rows) {
				t.Fatalf("size %d (version %d), qr.js made %d", c.Size, c.Version, len(rows))
			}
			for y, row := range rows {
				for x := range row {
					if c.At(x, y) != (row[x] == '1') {
						t.Fatalf("module (%d,%d) differs from qr.js (version %d, mask %d)", x, y, c.Version, c.Mask)
					}
				}
			}
		})
	}
}

func TestVersionBoundaries(t *testing.T) {
	for _, tc := range []struct{ n, ver int }{
		{1, 1}, {14, 1}, {15, 2}, {26, 2}, {27, 3}, {180, 9}, {181, 10}, {2331, 40},
	} {
		c, err := Encode(strings.Repeat("a", tc.n))
		if err != nil {
			t.Fatalf("%d bytes: %v", tc.n, err)
		}
		if c.Version != tc.ver || c.Size != tc.ver*4+17 {
			t.Errorf("%d bytes: version %d size %d, want version %d", tc.n, c.Version, c.Size, tc.ver)
		}
	}
	if _, err := Encode(strings.Repeat("a", 2332)); !errors.Is(err, ErrTooLong) {
		t.Errorf("2332 bytes: err %v, want ErrTooLong", err)
	}
}

func TestFinderPatternsAndQuietZone(t *testing.T) {
	c, err := Encode("http://192.168.1.20:8765/?pair=k3j9x2mq7a")
	if err != nil {
		t.Fatal(err)
	}
	// Top-left finder: dark ring at distance 3, light ring at 2, dark core.
	for _, p := range []struct {
		x, y int
		dark bool
	}{{0, 0, true}, {6, 6, true}, {1, 1, false}, {3, 3, true}, {7, 7, false}, {-1, 0, false}, {c.Size, 0, false}} {
		if c.At(p.x, p.y) != p.dark {
			t.Errorf("At(%d,%d) = %v", p.x, p.y, !p.dark)
		}
	}
}

func TestSVG(t *testing.T) {
	c, err := Encode("hello")
	if err != nil {
		t.Fatal(err)
	}
	svg := c.SVG(SVGOptions{})
	if !strings.HasPrefix(svg, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 29 29"`) || !strings.HasSuffix(svg, "</svg>") {
		t.Fatalf("unexpected svg frame: %.120s", svg)
	}
	if !strings.Contains(svg, `fill="#fff"`) || !strings.Contains(svg, `<path fill="#000"`) {
		t.Errorf("default colors missing")
	}
	// Re-draw the path into a grid and compare with the code.
	runs := regexp.MustCompile(`M(\d+) (\d+)h(\d+)v1h-(\d+)z`).FindAllStringSubmatch(svg, -1)
	grid := map[[2]int]bool{}
	for _, r := range runs {
		x, y, w := atoi(r[1]), atoi(r[2]), atoi(r[3])
		if r[3] != r[4] {
			t.Fatalf("run %q does not close", r[0])
		}
		for i := 0; i < w; i++ {
			grid[[2]int{x + i - 4, y - 4}] = true
		}
	}
	for y := -4; y < c.Size+4; y++ {
		for x := -4; x < c.Size+4; x++ {
			if grid[[2]int{x, y}] != c.At(x, y) {
				t.Fatalf("svg module (%d,%d) wrong", x, y)
			}
		}
	}

	bare := c.SVG(SVGOptions{Quiet: -1, Light: "none", Dark: `"><script>`, Width: "240"})
	if strings.Contains(bare, "<rect") || !strings.Contains(bare, `viewBox="0 0 21 21"`) || !strings.Contains(bare, `width="240"`) {
		t.Errorf("options ignored: %.160s", bare)
	}
	if strings.Contains(bare, "<script>") {
		t.Errorf("color not escaped")
	}
}

func TestTerminal(t *testing.T) {
	c, _ := Encode("hi")
	lines := strings.Split(c.Terminal(2), "\n")
	if len(lines) != (c.Size+4+1)/2 {
		t.Fatalf("%d lines", len(lines))
	}
	if strings.Count(lines[0], "█") != c.Size+4 {
		t.Errorf("first line should be all quiet zone: %q", lines[0])
	}
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

func BenchmarkEncodeURL(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if _, err := Encode("http://192.168.1.20:8765/?pair=k3j9x2mq7a"); err != nil {
			b.Fatal(err)
		}
	}
}
