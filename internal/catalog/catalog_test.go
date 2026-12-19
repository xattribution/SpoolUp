package catalog

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func load(t *testing.T) *Catalog {
	t.Helper()
	c, err := Load(os.DirFS("../../data"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLoadRealCatalog(t *testing.T) {
	c := load(t)
	if c.Len() < 200 {
		t.Fatalf("only %d actions", c.Len())
	}
	gear := c.Get("v_toggle_landing_system")
	if gear == nil || gear.Mode != ModeTap || gear.Map != "spaceship_movement" || gear.Keys != "n" || !gear.Trigger {
		t.Fatalf("gear: %+v", gear)
	}
	if gear.State == nil || gear.State.Path != "ship.gear" {
		t.Fatalf("gear state: %+v", gear.State)
	}
	if a := c.Get("v_autoland"); a == nil || a.Mode != ModeTimed || a.MS != 1500 {
		t.Fatalf("autoland: %+v", a)
	}
	if a := c.Get("v_weapon_pip_fade_on"); a == nil || a.State == nil || a.State.Set == nil || !*a.State.Set || a.State.Assumed != "pip-fade" {
		t.Fatalf("pip fade on: %+v", a.State)
	}
	if !c.SnapshotTriggerable("v_toggle_landing_system") || c.SnapshotTriggerable("v_weapon_countermeasure_decoy_launch") {
		t.Fatal("snapshot triggerable set is wrong")
	}
	// trigger:true in actions.json must agree with the snapshot
	for _, a := range c.Actions() {
		if a.Trigger != c.SnapshotTriggerable(a.ID) {
			t.Errorf("%s: trigger %v but snapshot says %v", a.ID, a.Trigger, c.SnapshotTriggerable(a.ID))
		}
	}
	if len(c.AssumedGroups()) == 0 {
		t.Fatal("no assumed groups")
	}
}

func TestMessage(t *testing.T) {
	c := load(t)
	var m struct {
		T        string            `json:"t"`
		Actions  []json.RawMessage `json:"actions"`
		Stations []json.RawMessage `json:"stations"`
		Rev      string            `json:"rev"`
	}
	if err := json.Unmarshal(c.Message(), &m); err != nil {
		t.Fatal(err)
	}
	if m.T != "catalog" || len(m.Actions) != c.Len() || len(m.Stations) != c.Stations() || m.Rev != c.Rev() || m.Rev == "" {
		t.Fatalf("catalog message: t=%q actions=%d stations=%d rev=%q", m.T, len(m.Actions), len(m.Stations), m.Rev)
	}
}

func TestRejects(t *testing.T) {
	stations := []byte(`{"stations":[{"id":"a","widgets":[{"kind":"actions","actions":["x"]}]}]}`)
	trig := []byte(`{"actions":[]}`)
	cases := map[string]string{
		"mode":      `{"actions":[{"id":"x","mode":"spin","tone":"neutral"}]}`,
		"timed":     `{"actions":[{"id":"x","mode":"timed","tone":"neutral"}]}`,
		"tone":      `{"actions":[{"id":"x","mode":"tap","tone":"loud"}]}`,
		"keys":      `{"actions":[{"id":"x","mode":"tap","tone":"neutral","keys":"mouse1"}]}`,
		"duplicate": `{"actions":[{"id":"x","mode":"tap","tone":"neutral"},{"id":"x","mode":"tap","tone":"neutral"}]}`,
		"state":     `{"actions":[{"id":"x","mode":"tap","tone":"neutral","state":{"set":true}}]}`,
		"pair":      `{"actions":[{"id":"x","mode":"tap","tone":"neutral","pair":{"on":"nope"}}]}`,
		"station":   `{"actions":[{"id":"y","mode":"tap","tone":"neutral"}]}`,
	}
	for name, actions := range cases {
		if _, err := Parse([]byte(actions), stations, trig); err == nil {
			t.Errorf("%s: accepted", name)
		} else if !strings.Contains(err.Error(), "catalog") {
			t.Errorf("%s: %v", name, err)
		}
	}
	ok := `{"rev":3,"actions":[{"id":"x","mode":"tap","tone":"neutral","keys":"lalt+n"}]}`
	c, err := Parse([]byte(ok), stations, trig)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(c.Rev(), "3-") {
		t.Fatalf("rev %q", c.Rev())
	}
}

func TestFocusActions(t *testing.T) {
	c := load(t)
	for _, id := range []string{"v_eject", "v_self_destruct", "v_emergency_exit", "v_toggle_qdrive_engagement", "v_power_set_off"} {
		if a := c.Get(id); a == nil || !a.Focus {
			t.Errorf("%s should need Star Citizen in front", id)
		}
	}
	for _, a := range c.Actions() {
		if a.Tone == "danger" && !a.Focus {
			t.Errorf("%s is danger without focus", a.ID)
		}
	}
	if c.Get("v_lights").Focus || c.Get("v_toggle_landing_system").Focus {
		t.Error("ordinary actions need no focus")
	}
}
