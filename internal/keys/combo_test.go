package keys

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseCombo(t *testing.T) {
	cases := []struct {
		in, want string
		keys     []Key
	}{
		{"n", "n", []Key{{"n", 0x31, false, 0}}},
		{"lalt+n", "lalt+n", []Key{{"lalt", 0x38, false, 0}, {"n", 0x31, false, 0}}},
		// Written modifier last, pressed modifier first.
		{"f6+lalt", "lalt+f6", []Key{{"lalt", 0x38, false, 0}, {"f6", 0x40, false, 0}}},
		{"ralt+np_8", "ralt+np_8", []Key{{"ralt", 0x38, true, 0}, {"np_8", 0x48, false, 0}}},
		{"semicolon", "semicolon", []Key{{"semicolon", 0x27, false, 0}}},
		{"pgup", "pgup", []Key{{"pgup", 0x49, true, 0}}},
		{"np_enter", "np_enter", []Key{{"np_enter", 0x1c, true, 0}}},
		{"num1", "np_1", []Key{{"np_1", 0x4f, false, 0}}},
		{" LAlt + N ", "lalt+n", nil},
		{"kb1_lalt+n", "lalt+n", nil},
		{"n+lalt+lctrl", "lctrl+lalt+n", nil},
		{"u+lshift", "lshift+u", nil},
		// Modifiers only: the one written last is the key.
		{"lalt", "lalt", []Key{{"lalt", 0x38, false, 0}}},
		{"lshift+lalt", "lshift+lalt", nil},
		{"lalt+lshift", "lalt+lshift", nil},
	}
	for _, c := range cases {
		got, err := ParseCombo(c.in)
		if err != nil {
			t.Errorf("ParseCombo(%q): %v", c.in, err)
			continue
		}
		if got.String() != c.want {
			t.Errorf("ParseCombo(%q) = %q, want %q", c.in, got, c.want)
		}
		if c.keys != nil {
			if len(got.Keys) != len(c.keys) {
				t.Errorf("ParseCombo(%q) keys = %v, want %v", c.in, got.Keys, c.keys)
				continue
			}
			for i := range c.keys {
				if got.Keys[i] != c.keys[i] {
					t.Errorf("ParseCombo(%q) key %d = %+v, want %+v", c.in, i, got.Keys[i], c.keys[i])
				}
			}
		}
		// The normalized form reads back as itself.
		again, err := ParseCombo(got.String())
		if err != nil || again.String() != got.String() {
			t.Errorf("ParseCombo(%q) does not round-trip: %v %v", got, again, err)
		}
	}
}

// Mouse buttons and wheel notches the player bound are pressed like keys.
func TestParseComboMouse(t *testing.T) {
	cases := []struct {
		in, want string
		button   MouseButton
	}{
		{"mouse3", "mouse3", MouseMiddle}, {"mo1_mouse3", "mouse3", MouseMiddle}, {"MOUSE1", "mouse1", MouseLeft},
		{"mouse5", "mouse5", MouseX2}, {"mwheel_up", "mwheel_up", MouseWheelUp}, {"mo1_mwheel_down", "mwheel_down", MouseWheelDown},
		{"lalt+mouse2", "lalt+mouse2", MouseRight},
	}
	for _, c := range cases {
		got, err := ParseCombo(c.in)
		if err != nil {
			t.Errorf("ParseCombo(%q): %v", c.in, err)
			continue
		}
		last := got.Keys[len(got.Keys)-1]
		if got.String() != c.want || last.Mouse != c.button || last.Scan != 0 || !got.IsMouse() {
			t.Errorf("ParseCombo(%q) = %q %+v, want %q button %d", c.in, got, last, c.want, c.button)
		}
	}
	if MustParseCombo("lalt+n").IsMouse() {
		t.Error("a keyboard combo is not a mouse one")
	}
	// a mouse button and a key with the same scan number are different inputs
	if MustParseCombo("mouse1").Keys[0].id() == (Key{Scan: 1}).id() {
		t.Error("mouse1 shares an id with a key")
	}
}

func TestParseComboRejects(t *testing.T) {
	notKeyboard := []string{"mouse6", "mwheel_left", "maxis_z", "js1_button3", "hmd_pitch", "gp1_a"}
	for _, s := range notKeyboard {
		_, err := ParseCombo(s)
		if !errors.Is(err, ErrNotKeyboard) {
			t.Errorf("ParseCombo(%q) = %v, want ErrNotKeyboard", s, err)
		} else if !strings.Contains(err.Error(), "can't press") {
			t.Errorf("ParseCombo(%q) error is unclear: %v", s, err)
		}
	}
	bad := []string{"", " ", "+", "lalt+", "nosuchkey", "a+b", "lalt+lalt", "num1+np_1", "pause"}
	for _, s := range bad {
		if _, err := ParseCombo(s); err == nil {
			t.Errorf("ParseCombo(%q) succeeded, want an error", s)
		} else if errors.Is(err, ErrNotKeyboard) {
			t.Errorf("ParseCombo(%q) = %v, not a device error", s, err)
		}
	}
}

// Every keyboard default in the game's own bind list must parse; only device binds may not.
func TestParseComboGameDefaults(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "data", "sc-actions-4.10.json"))
	if err != nil {
		t.Skipf("no game data: %v", err)
	}
	var data struct {
		Actions []struct{ Map, Name, Kb string }
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	parsed := 0
	for _, a := range data.Actions {
		if a.Kb == "" {
			continue
		}
		if _, err := ParseCombo(a.Kb); err != nil && !errors.Is(err, ErrNotKeyboard) {
			t.Errorf("%s/%s %q: %v", a.Map, a.Name, a.Kb, err)
		} else if err == nil {
			parsed++
		}
	}
	if parsed < 100 {
		t.Errorf("only %d defaults parsed", parsed)
	}
}

func TestParseComboChord(t *testing.T) {
	for in, want := range map[string]string{"f4+np_add": "f4+np_add", "np_1+f4": "f4+np_1", "lalt+f4+home": "lalt+f4+home"} {
		c, err := ParseCombo(in)
		if err != nil {
			t.Fatalf("ParseCombo(%q): %v", in, err)
		}
		if c.String() != want || !c.Chord() {
			t.Errorf("ParseCombo(%q) = %q chord %v, want %q chord", in, c, c.Chord(), want)
		}
	}
	for _, in := range []string{"f5+np_add", "f4+np_1+np_2", "f4+f4"} {
		if _, err := ParseCombo(in); err == nil {
			t.Errorf("ParseCombo(%q) succeeded, want an error", in)
		}
	}
	if MustParseCombo("lalt+n").Chord() || MustParseCombo("f4").Chord() {
		t.Error("only a held leader makes a chord")
	}
}

func TestComboHelpers(t *testing.T) {
	if !MustParseCombo("lalt+n").HasModifier() || MustParseCombo("n").HasModifier() {
		t.Error("HasModifier")
	}
	if !(Combo{}).IsZero() || MustParseCombo("n").IsZero() {
		t.Error("IsZero")
	}
	if !isGame(`C:\Games\StarCitizen\LIVE\Bin64\StarCitizen.exe`) || !isGame("starcitizen.EXE") || isGame("StarCitizen_Launcher.exe") {
		t.Error("isGame")
	}
}
