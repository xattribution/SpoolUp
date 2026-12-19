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
		{"n", "n", []Key{{"n", 0x31, false}}},
		{"lalt+n", "lalt+n", []Key{{"lalt", 0x38, false}, {"n", 0x31, false}}},
		// Written modifier last, pressed modifier first.
		{"f6+lalt", "lalt+f6", []Key{{"lalt", 0x38, false}, {"f6", 0x40, false}}},
		{"ralt+np_8", "ralt+np_8", []Key{{"ralt", 0x38, true}, {"np_8", 0x48, false}}},
		{"semicolon", "semicolon", []Key{{"semicolon", 0x27, false}}},
		{"pgup", "pgup", []Key{{"pgup", 0x49, true}}},
		{"np_enter", "np_enter", []Key{{"np_enter", 0x1c, true}}},
		{"num1", "np_1", []Key{{"np_1", 0x4f, false}}},
		{" LAlt + N ", "lalt+n", nil},
		{"kb1_lalt+n", "lalt+n", nil},
		{"n+lalt+lctrl", "lctrl+lalt+n", nil},
		{"u+lshift", "lshift+u", nil},
		// Modifiers only: the one written last is the key.
		{"lalt", "lalt", []Key{{"lalt", 0x38, false}}},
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

func TestParseComboRejects(t *testing.T) {
	notKeyboard := []string{"mouse1", "lalt+mouse2", "mwheel_up", "maxis_z", "js1_button3", "hmd_pitch", "gp1_a"}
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
