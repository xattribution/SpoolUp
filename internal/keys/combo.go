// Package keys turns Star Citizen key binds into scancode presses and schedules them so
// that the game only ever sees the combination a press asked for, once, and every key that
// went down comes back up.
package keys

import (
	"errors"
	"fmt"
	"strings"
)

// Key is one physical key: a set-1 scancode and whether it carries the E0 (extended)
// prefix. Games such as Star Citizen read scancodes, not virtual keys, so this is what
// gets sent. A mouse button or a wheel notch is a Key too (Mouse set, Scan 0): the player
// may bind an action to one, and it goes down and up like a key, through the same counts.
type Key struct {
	Name     string // Star Citizen's name for it, e.g. "lalt", "np_8", "mouse3"
	Scan     uint16
	Extended bool
	Mouse    MouseButton // 0 for a keyboard key
}

// MouseButton is a mouse input SpoolUp can press: a button, or one notch of the wheel.
type MouseButton uint8

const (
	MouseLeft      MouseButton = 1 + iota // mouse1
	MouseRight                            // mouse2
	MouseMiddle                           // mouse3
	MouseX1                               // mouse4
	MouseX2                               // mouse5
	MouseWheelUp                          // mwheel_up: one notch, sent when it goes down
	MouseWheelDown                        // mwheel_down
)

// Wheel reports whether the input is a wheel notch: it has no "up", so only its press sends.
func (m MouseButton) Wheel() bool { return m == MouseWheelUp || m == MouseWheelDown }

// id identifies the physical key. Two names can share one (num1 and np_1).
func (k Key) id() uint32 {
	if k.Mouse != 0 {
		return 1<<20 | uint32(k.Mouse)
	}
	if k.Extended {
		return uint32(k.Scan) | 1<<16
	}
	return uint32(k.Scan)
}

// IsMouse reports whether the combo presses a mouse button or the wheel.
func (c Combo) IsMouse() bool {
	for _, k := range c.Keys {
		if k.Mouse != 0 {
			return true
		}
	}
	return false
}

// Modifier reports whether the key is one of the six modifier keys Star Citizen combines
// with other keys.
func (k Key) Modifier() bool {
	_, ok := modifierRank[k.Name]
	return ok
}

// Combo is a parsed bind: the modifiers first, then the key. Keys is the press order;
// releases go in reverse, so the modifiers are the last to come up.
type Combo struct {
	Keys []Key
}

// ErrNotKeyboard is wrapped by ParseCombo for binds on a mouse, joystick or other device,
// which the key sender can't press.
var ErrNotKeyboard = errors.New("not a keyboard key")

// modifierRank is the press order of the modifiers in a normalized combo. The game doesn't
// care which modifier goes down first, only that they are all down before the key.
var modifierRank = map[string]int{"lctrl": 0, "rctrl": 1, "lshift": 2, "rshift": 3, "lalt": 4, "ralt": 5}

// scancodes maps Star Citizen's keyboard names (as written in actionmaps.xml and
// defaultProfile.xml) to set-1 scancodes.
var scancodes = map[string]Key{}

func init() {
	plain := map[string]uint16{
		"escape": 0x01, "1": 0x02, "2": 0x03, "3": 0x04, "4": 0x05, "5": 0x06, "6": 0x07, "7": 0x08,
		"8": 0x09, "9": 0x0a, "0": 0x0b, "minus": 0x0c, "equals": 0x0d, "backspace": 0x0e, "tab": 0x0f,
		"q": 0x10, "w": 0x11, "e": 0x12, "r": 0x13, "t": 0x14, "y": 0x15, "u": 0x16, "i": 0x17, "o": 0x18,
		"p": 0x19, "lbracket": 0x1a, "rbracket": 0x1b, "enter": 0x1c, "lctrl": 0x1d, "a": 0x1e, "s": 0x1f,
		"d": 0x20, "f": 0x21, "g": 0x22, "h": 0x23, "j": 0x24, "k": 0x25, "l": 0x26, "semicolon": 0x27,
		"apostrophe": 0x28, "grave": 0x29, "lshift": 0x2a, "backslash": 0x2b, "z": 0x2c, "x": 0x2d,
		"c": 0x2e, "v": 0x2f, "b": 0x30, "n": 0x31, "m": 0x32, "comma": 0x33, "period": 0x34, "slash": 0x35,
		"rshift": 0x36, "np_multiply": 0x37, "lalt": 0x38, "space": 0x39, "capslock": 0x3a,
		"f1": 0x3b, "f2": 0x3c, "f3": 0x3d, "f4": 0x3e, "f5": 0x3f, "f6": 0x40, "f7": 0x41, "f8": 0x42,
		"f9": 0x43, "f10": 0x44, "numlock": 0x45, "scrolllock": 0x46, "np_7": 0x47, "np_8": 0x48,
		"np_9": 0x49, "np_subtract": 0x4a, "np_4": 0x4b, "np_5": 0x4c, "np_6": 0x4d, "np_add": 0x4e,
		"np_1": 0x4f, "np_2": 0x50, "np_3": 0x51, "np_0": 0x52, "np_period": 0x53, "f11": 0x57, "f12": 0x58,
		"f13": 0x64, "f14": 0x65, "f15": 0x66, "f16": 0x67, "f17": 0x68, "f18": 0x69, "f19": 0x6a,
		"f20": 0x6b, "f21": 0x6c, "f22": 0x6d, "f23": 0x6e, "f24": 0x76,
	}
	extended := map[string]uint16{
		"np_enter": 0x1c, "rctrl": 0x1d, "np_divide": 0x35, "print": 0x37, "ralt": 0x38, "home": 0x47,
		"up": 0x48, "pgup": 0x49, "left": 0x4b, "right": 0x4d, "end": 0x4f, "down": 0x50, "pgdn": 0x51,
		"insert": 0x52, "delete": 0x53, "lwin": 0x5b, "rwin": 0x5c, "apps": 0x5d,
	}
	for name, sc := range plain {
		scancodes[name] = Key{Name: name, Scan: sc}
	}
	for name, sc := range extended {
		scancodes[name] = Key{Name: name, Scan: sc, Extended: true}
	}
	mouse := map[string]MouseButton{
		"mouse1": MouseLeft, "mouse2": MouseRight, "mouse3": MouseMiddle, "mouse4": MouseX1, "mouse5": MouseX2,
		"mwheel_up": MouseWheelUp, "mwheel_down": MouseWheelDown,
	}
	for name, b := range mouse {
		scancodes[name] = Key{Name: name, Mouse: b}
	}
}

// aliases are other spellings found in Star Citizen profiles, mapped to the name the game
// writes today. Some exported profiles write numpad keys as num1 instead of np_1.
var aliases = map[string]string{
	"num0": "np_0", "num1": "np_1", "num2": "np_2", "num3": "np_3", "num4": "np_4",
	"num5": "np_5", "num6": "np_6", "num7": "np_7", "num8": "np_8", "num9": "np_9",
	"pageup": "pgup", "pagedown": "pgdn", "esc": "escape", "return": "enter",
}

// notKeyboard are the prefixes of Star Citizen's names for the inputs SpoolUp can't press:
// mouse axes and other mouse names, joystick, gamepad and headset inputs. (mouse1–mouse5
// and the wheel notches are in scancodes and parse.)
var notKeyboard = []string{"mouse", "mwheel", "maxis", "hmd", "js", "gp", "xi_", "mo"}

// ParseCombo reads a Star Citizen bind such as "n", "lalt+n", "ralt+np_8", "f6+lalt" or
// "mouse3". The game writes some binds modifier last; the combo still presses the
// modifiers first, or the game would see the key alone. A leading device prefix ("kb1_",
// "mo1_") is accepted. Mouse axes, joystick and other inputs are rejected with an error
// wrapping ErrNotKeyboard.
func ParseCombo(s string) (Combo, error) {
	text := strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexByte(text, '_'); i > 2 && (strings.HasPrefix(text, "kb") || strings.HasPrefix(text, "mo")) && isDigits(text[2:i]) {
		text = text[i+1:]
	}
	if strings.TrimSpace(text) == "" {
		return Combo{}, fmt.Errorf("empty key bind %q", s)
	}
	var mods, plain []Key
	seen := map[uint32]bool{}
	for _, part := range strings.Split(text, "+") {
		name := strings.TrimSpace(part)
		if name == "" {
			return Combo{}, fmt.Errorf("key bind %q has an empty key", s)
		}
		if alias, ok := aliases[name]; ok {
			name = alias
		}
		key, ok := scancodes[name]
		if !ok {
			for _, prefix := range notKeyboard {
				if strings.HasPrefix(name, prefix) {
					return Combo{}, fmt.Errorf("key bind %q uses %q, a mouse, joystick or other device input, which SpoolUp can't press: %w", s, name, ErrNotKeyboard)
				}
			}
			return Combo{}, fmt.Errorf("unknown key %q in key bind %q", name, s)
		}
		if seen[key.id()] {
			return Combo{}, fmt.Errorf("key bind %q names %q twice", s, name)
		}
		seen[key.id()] = true
		if key.Modifier() {
			mods = append(mods, key)
		} else {
			plain = append(plain, key)
		}
	}
	// A chord ("f4+np_add") holds a leading key the game reads as a modifier while the key
	// goes down; the leader is pressed first whatever order the bind was written in.
	if len(plain) == 2 && chordLeads[plain[1].Name] && !chordLeads[plain[0].Name] {
		plain[0], plain[1] = plain[1], plain[0]
	}
	if len(plain) > 2 || (len(plain) == 2 && !chordLeads[plain[0].Name]) {
		return Combo{}, fmt.Errorf("key bind %q has more than one key besides its modifiers", s)
	} // A bind of modifiers only ("lalt", "lshift+lalt") presses the one written last as the
	// key, so it still goes down last and comes up first.
	if len(plain) == 0 {
		last := strings.TrimSpace(text[strings.LastIndexByte(text, '+')+1:])
		if alias, ok := aliases[last]; ok {
			last = alias
		}
		for i, m := range mods {
			if m.Name == last {
				plain = []Key{m}
				mods = append(mods[:i:i], mods[i+1:]...)
				break
			}
		}
	}
	sortModifiers(mods)
	return Combo{Keys: append(mods, plain...)}, nil
}

// MustParseCombo is ParseCombo for binds known at compile time; it panics on an error.
func MustParseCombo(s string) Combo {
	c, err := ParseCombo(s)
	if err != nil {
		panic(err)
	}
	return c
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func sortModifiers(mods []Key) {
	for i := 1; i < len(mods); i++ {
		for j := i; j > 0 && modifierRank[mods[j].Name] < modifierRank[mods[j-1].Name]; j-- {
			mods[j], mods[j-1] = mods[j-1], mods[j]
		}
	}
}

// String is the normalized bind: modifiers first in a fixed order, then the key, in Star
// Citizen's names ("f6+lalt" -> "lalt+f6", "num1" -> "np_1").
func (c Combo) String() string {
	names := make([]string, len(c.Keys))
	for i, k := range c.Keys {
		names[i] = k.Name
	}
	return strings.Join(names, "+")
}

// IsZero reports whether the combo has no keys.
func (c Combo) IsZero() bool { return len(c.Keys) == 0 }

// chordLeads are the keys Star Citizen holds as a modifier although they aren't one: F4
// opens the Advanced Camera Controls while it is down (view_enable_camview_mode).
var chordLeads = map[string]bool{"f4": true}

// Chord reports whether the combo holds a leading key besides its modifiers, as
// "f4+np_add" does. Released within the game's tap time, the leader would also count as
// a tap of its own (F4 alone cycles the camera), so a chord's tap keeps it down for at
// least ChordLead.
func (c Combo) Chord() bool {
	n := 0
	for _, k := range c.Keys {
		if !k.Modifier() {
			n++
		}
	}
	return n > 1
}

// HasModifier reports whether any key of the combo is a modifier.
func (c Combo) HasModifier() bool {
	for _, k := range c.Keys {
		if k.Modifier() {
			return true
		}
	}
	return false
}
