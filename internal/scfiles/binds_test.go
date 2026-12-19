package scfiles

import (
	"os"
	"path/filepath"
	"testing"
)

// A made-up actionmaps.xml in the game's layout: options, two profiles, the same action
// in two maps, a cleared bind, joystick binds and attributes on rebinds.
const sampleActionmaps = "\xEF\xBB\xBF" + `<ActionMaps>
 <ActionProfiles version="1" optionsVersion="2" rebindVersion="2" profileName="default">
  <options type="keyboard" instance="1" Product="Keyboard  {00000000-0000-0000-0000-000000000000}"/>
  <modifiers />
  <actionmap name="spaceship_general">
   <action name="v_toggle_all_doors">
    <rebind input="kb1_F6+LAlt"/>
   </action>
   <action name="v_eject">
    <rebind input="kb1_ "/>
   </action>
   <action name="v_lock_all_doors">
    <rebind input="js1_button5"/>
   </action>
   <action name="v_open_all_doors"/>
  </actionmap>
  <actionmap name="spaceship_movement">
   <action name="v_toggle_landing_system">
    <rebind input="js2_button1"/>
    <rebind input="kb1_np_8" multiTap="2"/>
    <rebind input="kb1_n"/>
   </action>
  </actionmap>
  <actionmap name="vehicle_general">
   <action name="v_toggle_all_doors">
    <rebind input="kb1_lalt+d" activationMode="delayed_press"/>
   </action>
  </actionmap>
 </ActionProfiles>
 <ActionProfiles version="1" optionsVersion="2" rebindVersion="2" profileName="other">
  <actionmap name="spaceship_general">
   <action name="v_toggle_all_doors">
    <rebind input="kb1_z"/>
   </action>
  </actionmap>
 </ActionProfiles>
</ActionMaps>
`

func TestReadBinds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "actionmaps.xml")
	write(t, path, sampleActionmaps)
	b, err := ReadBinds(path)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		m, a  string
		combo string
		state BindState
	}{
		{"spaceship_general", "v_toggle_all_doors", "f6+lalt", Custom},
		{"vehicle_general", "v_toggle_all_doors", "lalt+d", Custom},
		{"spaceship_general", "v_eject", "", Cleared},
		{"spaceship_general", "v_lock_all_doors", "", Default}, // joystick only
		{"spaceship_general", "v_open_all_doors", "", Default},
		{"spaceship_general", "v_nothing", "", Default},
		{"spaceship_movement", "v_toggle_landing_system", "np_8", Custom},
		{"seat_general", "v_toggle_all_doors", "", Default},
		{"", "v_toggle_all_doors", "f6+lalt", Custom}, // any map: the first by name
	}
	for _, c := range cases {
		combo, state := b.Lookup(c.m, c.a)
		if combo != c.combo || state != c.state {
			t.Errorf("Lookup(%q, %q) = %q %v, want %q %v", c.m, c.a, combo, state, c.combo, c.state)
		}
	}
	if d, _ := b.Detail("spaceship_movement", "v_toggle_landing_system"); d.MultiTap != 2 {
		t.Errorf("multiTap = %d", d.MultiTap)
	}
	if d, _ := b.Detail("vehicle_general", "v_toggle_all_doors"); d.ActivationMode != "delayed_press" {
		t.Errorf("activationMode = %q", d.ActivationMode)
	}
	if b.Len() != 4 {
		t.Errorf("Len = %d", b.Len())
	}
	n := 0
	b.Each(func(string, string, Bind) { n++ })
	if n != 4 {
		t.Errorf("Each saw %d", n)
	}
}

func TestReadBindsExportedProfile(t *testing.T) {
	// A profile exported to Controls\Mappings: no ActionProfiles element.
	b, err := parseBinds([]byte(`<?xml version="1.0" encoding="utf-8"?>
<ActionMaps version="1" optionsVersion="2" rebindVersion="2" profileName="SpoolUp">
 <CustomisationUIHeader label="SpoolUp" description="" image="">
  <devices><keyboard instance="1"/></devices>
 </CustomisationUIHeader>
 <actionmap name="spaceship_general">
  <action name="v_toggle_all_doors">
   <rebind input="kb1_lalt+f6"/>
  </action>
 </actionmap>
</ActionMaps>`))
	if err != nil {
		t.Fatal(err)
	}
	if combo, state := b.Lookup("spaceship_general", "v_toggle_all_doors"); combo != "lalt+f6" || state != Custom {
		t.Fatalf("Lookup = %q %v", combo, state)
	}
}

func TestReadBindsErrors(t *testing.T) {
	if _, err := ReadBinds(filepath.Join(t.TempDir(), "missing.xml")); !os.IsNotExist(err) {
		t.Errorf("missing file: %v", err)
	}
	if _, err := parseBinds([]byte(`<ActionMaps><ActionProfiles><actionmap name="a"><action name="b"><rebind input="kb1_n"/>`)); err == nil {
		t.Error("a half-written file should be an error")
	}
	b, err := parseBinds([]byte(`<ActionMaps/>`))
	if err != nil || b.Len() != 0 {
		t.Errorf("empty: %v %v", b, err)
	}
	var none *Binds
	if _, state := none.Lookup("a", "b"); state != Default {
		t.Error("nil Binds")
	}
}

const sampleDefaults = `{
  "game": "9.9",
  "actions": [
    {"map":"spaceship_general","name":"v_toggle_all_doors","label":"Doors","kb":"","mode":"press"},
    {"map":"spaceship_movement","name":"v_toggle_landing_system","label":"Gear","kb":"n","mode":"press"},
    {"map":"spaceship_weapons","name":"v_attack1","label":"Fire","kb":"mouse1","mode":"hold"},
    {"map":"spaceship_general","name":"v_eject","label":"Eject","kb":"RAlt+Y","mode":"press"},
    {"map":"vehicle_general","name":"v_toggle_all_doors","label":"Doors","kb":"lalt+d","mode":"press"}
  ]
}`

func TestResolve(t *testing.T) {
	d, err := LoadDefaults([]byte(sampleDefaults))
	if err != nil {
		t.Fatal(err)
	}
	if d.Game != "9.9" {
		t.Errorf("Game = %q", d.Game)
	}
	b, err := parseBinds([]byte(sampleActionmaps))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		m, a, fallback string
		combo, source  string
	}{
		{"spaceship_general", "v_toggle_all_doors", "lalt+o", "f6+lalt", "player"},
		{"spaceship_general", "v_eject", "ralt+y", "", "cleared"},
		{"spaceship_movement", "v_toggle_landing_system", "x", "np_8", "player"},
		{"vehicle_general", "v_toggle_all_doors", "", "lalt+d", "player"},
		{"spaceship_weapons", "v_attack1", "", "mouse1", "default"},    // a mouse default is pressed...
		{"spaceship_weapons", "v_attack1", "np_0", "np_0", "fallback"}, // ...after a keyboard fallback
		{"spaceship_general", "v_unknown", "LAlt+K", "lalt+k", "fallback"},
		{"spaceship_general", "v_unknown", "", "", "none"},
		// 5.0 removed duplicate entries: a bind in another map still counts.
		{"seat_general", "v_toggle_all_doors", "", "f6+lalt", "player"},
		// ...but only for actions the game listed in several maps.
		{"seat_general", "v_toggle_landing_system", "", "", "none"},
	}
	for _, c := range cases {
		combo, source := Resolve(d, b, c.m, c.a, c.fallback)
		if combo != c.combo || source != c.source {
			t.Errorf("Resolve(%q, %q) = %q %q, want %q %q", c.m, c.a, combo, source, c.combo, c.source)
		}
	}
	// Without the player's binds, the game's defaults.
	if combo, source := Resolve(d, nil, "spaceship_general", "v_eject", ""); combo != "ralt+y" || source != "default" {
		t.Errorf("no binds: %q %q", combo, source)
	}
	if combo, source := Resolve(nil, nil, "", "v_eject", "u"); combo != "u" || source != "fallback" {
		t.Errorf("nothing: %q %q", combo, source)
	}
	if _, err := LoadDefaults([]byte(`{"actions":[]}`)); err == nil {
		t.Error("no actions should be an error")
	}
	if _, err := LoadDefaults([]byte(`nope`)); err == nil {
		t.Error("bad JSON should be an error")
	}
}

func TestLoadDefaultsShippedData(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "data", "sc-actions-4.10.json"))
	if err != nil {
		t.Skipf("no game data: %v", err)
	}
	d, err := LoadDefaults(raw)
	if err != nil {
		t.Fatal(err)
	}
	if def, ok := d.Lookup("seat_general", "v_eject"); !ok || def.Keys == "" {
		t.Errorf("v_eject default = %+v %v", def, ok)
	}
}

// The owner's missile mode on the middle mouse button: the keyboard bind is cleared and a
// mouse bind is set. SpoolUp presses the mouse button; a keyboard key still wins when there
// is one, and a double-click mouse bind is not a plain press.
func TestResolveMouseBinds(t *testing.T) {
	b, err := parseBinds([]byte(`<ActionMaps><ActionProfiles profileName="default">
  <actionmap name="spaceship_weapons">
   <action name="v_set_missile_mode"><rebind input="kb1_ "/><rebind input="mo1_mouse3"/></action>
   <action name="v_weapon_launch_missile"><rebind input="mo1_mouse5"/></action>
   <action name="v_weapon_pip_toggle_lead_lag"><rebind input="mo1_mouse4" multiTap="2"/></action>
   <action name="v_weapon_gimbals_state_toggle"><rebind input="kb1_g"/><rebind input="mo1_mouse4"/></action>
   <action name="v_weapon_cycle_fwd"><rebind input="mo1_maxis_z"/></action>
  </actionmap>
 </ActionProfiles></ActionMaps>`))
	if err != nil {
		t.Fatal(err)
	}
	d := &Defaults{maps: map[string]map[string]DefaultBind{"spaceship_weapons": {
		"v_set_missile_mode":      {Keys: "m"},
		"v_weapon_launch_missile": {Keys: "mouse1"},
		"v_weapon_zoom":           {Keys: "mouse2"},
	}}}
	cases := []struct{ action, combo, source string }{
		{"v_set_missile_mode", "mouse3", "player"},       // cleared key, mouse bind
		{"v_weapon_launch_missile", "mouse5", "player"},  // the player's mouse beats a mouse default
		{"v_weapon_pip_toggle_lead_lag", "", "none"},     // double click only
		{"v_weapon_gimbals_state_toggle", "g", "player"}, // a key wins over a button
		{"v_weapon_cycle_fwd", "", "none"},               // an axis can't be pressed
		{"v_weapon_zoom", "mouse2", "default"},           // a default mouse button
	}
	for _, c := range cases {
		combo, source := Resolve(d, b, "spaceship_weapons", c.action, "")
		if combo != c.combo || source != c.source {
			t.Errorf("Resolve(%s) = %q %s, want %q %s", c.action, combo, source, c.combo, c.source)
		}
	}
	if m := b.Mouse("", "v_set_missile_mode"); m != "mouse3" {
		t.Errorf("Mouse(any map) = %q", m)
	}
}
