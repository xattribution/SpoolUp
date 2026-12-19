package tray

import (
	"bytes"
	"strings"
	"testing"
)

func TestEmbeddedIcon(t *testing.T) {
	imgs, err := parseICO(iconICO)
	if err != nil {
		t.Fatal(err)
	}
	var sizes []int
	for _, im := range imgs {
		sizes = append(sizes, im.Size)
		if !im.PNG || !bytes.HasPrefix(im.Data, pngSignature) {
			t.Errorf("%d px entry is not a PNG", im.Size)
		}
	}
	want := []int{16, 20, 24, 32, 48, 256}
	if len(sizes) != len(want) {
		t.Fatalf("sizes %v, want %v", sizes, want)
	}
	for i := range want {
		if sizes[i] != want[i] {
			t.Fatalf("sizes %v, want %v", sizes, want)
		}
	}
	for _, c := range []struct{ want, got int }{{16, 16}, {18, 20}, {24, 24}, {40, 48}, {64, 256}, {512, 256}} {
		if g := pickIcon(imgs, c.want).Size; g != c.got {
			t.Errorf("pickIcon(%d) = %d, want %d", c.want, g, c.got)
		}
	}
}

func TestParseICORejectsBadFiles(t *testing.T) {
	for _, b := range [][]byte{nil, {0, 0, 1, 0}, {0, 0, 2, 0, 1, 0}, {0, 0, 1, 0, 1, 0}} {
		if _, err := parseICO(b); err == nil {
			t.Errorf("parseICO(%v) accepted", b)
		}
	}
	// An entry pointing past the end of the file.
	bad := append([]byte(nil), iconICO[:6+16]...)
	bad[4] = 1
	if _, err := parseICO(bad); err == nil {
		t.Error("entry outside the file accepted")
	}
}

func TestCommandLine(t *testing.T) {
	cases := []struct {
		exe  string
		args []string
		want string
	}{
		{`C:\Program Files\SpoolUp\SpoolUp.exe`, []string{"--background"}, `"C:\Program Files\SpoolUp\SpoolUp.exe" --background`},
		{`C:\S.exe`, []string{"a b", ""}, `"C:\S.exe" "a b" ""`},
		{`C:\S.exe`, []string{`say "hi"`, `C:\dir\`}, `"C:\S.exe" "say \"hi\"" C:\dir\`},
		{`C:\S.exe`, []string{`C:\my dir\`}, `"C:\S.exe" "C:\my dir\\"`},
	}
	for _, c := range cases {
		if g := commandLine(c.exe, c.args...); g != c.want {
			t.Errorf("commandLine(%q, %q) = %s, want %s", c.exe, c.args, g, c.want)
		}
	}
}

func TestTruncateUTF16(t *testing.T) {
	if g := truncateUTF16("abcdef", 4); g != "abc" {
		t.Errorf("got %q", g)
	}
	// A character outside the BMP takes two units and is never split.
	if g := truncateUTF16("ab\U0001F680", 4); g != "ab" {
		t.Errorf("got %q", g)
	}
	long := strings.Repeat("x", 300)
	if g := truncateUTF16(long, 128); len(g) != 127 {
		t.Errorf("len %d", len(g))
	}
}

func TestMenuLabels(t *testing.T) {
	for key, row := range menuText {
		for i, s := range row {
			if s == "" {
				t.Errorf("%s[%d] empty", key, i)
			}
		}
	}
	if menuLabel("de", "quit") != "SpoolUp beenden" || menuLabel("xx", "quit") != "Quit SpoolUp" {
		t.Error("menuLabel picks the wrong language")
	}
}

func TestInstanceNames(t *testing.T) {
	defer SetInstance("")
	SetInstance("test")
	if mutexName != `Local\SpoolUp3.test` || className != "SpoolUp3Tray.test" || showMessageName != "SpoolUp3.Show.test" || runValue != "SpoolUp.test" {
		t.Errorf("instance names: %s %s %s %s", mutexName, className, showMessageName, runValue)
	}
	SetInstance("")
	if mutexName != `Local\SpoolUp3` || runValue != "SpoolUp" {
		t.Error("SetInstance(\"\") didn't restore the names")
	}
}
