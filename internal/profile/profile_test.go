package profile

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// A synthetic actionmaps.xml: every device, a cleared bind, self-closing tags, and a
// second profile whose binds must not count.
const fixture = "\uFEFF" + `<?xml version="1.0" encoding="UTF-8"?>
<ActionMaps>
 <ActionProfiles version="1" optionsVersion="2" rebindVersion="2" profileName="other">
  <actionmap name="spaceship_movement">
   <action name="v_ifcs_speed_limiter_decrement">
    <rebind input="kb1_x"/>
   </action>
  </actionmap>
 </ActionProfiles>
 <ActionProfiles version="1" optionsVersion="2" rebindVersion="2" profileName="default">
  <deviceoptions name="Stick">
   <option input="x" deadzone="0.02"/>
  </deviceoptions>
  <options type="keyboard" instance="1" Product="Keyboard  {6F1D2B61}"/>
  <options type="joystick" instance="1" Product=" Gladiator {0200231D}">
   <flight_move_pitch invert="1"/>
  </options>
  <options type="gamepad" instance="1" Product="Controller (Gamepad)"/>
  <modifiers />
  <actionmap name="spaceship_movement">
   <action name="v_atc_request">
    <rebind input="kb1_lalt+m"/>
   </action>
   <action name="v_ifcs_speed_limiter_increment">
    <rebind input="js1_button5"/>
   </action>
   <action name="v_strafe_up">
    <rebind input="gp1_shoulderl" activationMode="press"/>
   </action>
   <action name="v_ifcs_speed_limiter_decrement">
    <rebind input="kb1_ "/>
   </action>
   <action name="v_empty_action"/>
  </actionmap>
  <actionmap name="spaceship_weapons">
   <action name="v_attack1"><rebind input="mo1_mouse1"/></action>
  </actionmap>
  <actionmap name="spaceship_scanning"/>
 </ActionProfiles>
</ActionMaps>
`

var testContexts = map[string]string{
	"spaceship_movement": "vehicle",
	"spaceship_weapons":  "vehicle",
	"spaceship_scanning": "vehicle",
	"spaceship_general":  "vehicle",
	"player":             "foot",
}

type rb struct{ actionMap, action, attrs string }

// rebinds lists every rebind in a document: with profile set, only that ActionProfiles'.
func rebinds(t *testing.T, raw []byte, profile string) []rb {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\uFEFF"))))
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	var out []rb
	inProfile, actionMap, action := profile == "", "", ""
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("XML: %v", err)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "ActionProfiles":
				for _, a := range e.Attr {
					if a.Name.Local == "profileName" {
						inProfile = a.Value == profile
					}
				}
			case "actionmap":
				actionMap = attrOf(e, "name")
			case "action":
				action = attrOf(e, "name")
			case "rebind", "addbind":
				if !inProfile {
					continue
				}
				var as []string
				for _, a := range e.Attr {
					as = append(as, a.Name.Local+"="+a.Value)
				}
				sort.Strings(as)
				out = append(out, rb{actionMap, action, strings.Join(as, ";")})
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "ActionProfiles":
				inProfile = profile == ""
			case "actionmap":
				actionMap = ""
			case "action":
				action = ""
			}
		}
	}
	return out
}

func attrOf(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func count(list []rb) map[rb]int {
	m := map[rb]int{}
	for _, r := range list {
		m[r]++
	}
	return m
}

func mustBuild(t *testing.T, in Input) *Result {
	t.Helper()
	res, err := Build(in)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	checkXML(t, res.XML)
	return res
}

// checkXML: the whole output decodes, its root is a named ActionMaps, and every line ends
// in CRLF.
func checkXML(t *testing.T, raw []byte) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(raw))
	root := true
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("output is not XML: %v\n%s", err, raw)
		}
		if e, ok := tok.(xml.StartElement); ok && root {
			root = false
			if e.Name.Local != "ActionMaps" || attrOf(e, "profileName") != Name {
				t.Fatalf("root = %s profileName=%q", e.Name.Local, attrOf(e, "profileName"))
			}
		}
	}
	if bytes.Count(raw, []byte("\n")) != bytes.Count(raw, []byte("\r\n")) || !bytes.HasSuffix(raw, []byte("\r\n")) {
		t.Fatal("output has bare LF line endings")
	}
}

func TestMergeKeepsEverything(t *testing.T) {
	wants := []Want{
		{"v_ifcs_speed_limiter_increment", "spaceship_movement", "lalt+pgup"}, // beside the joystick bind
		{"v_ifcs_speed_limiter_decrement", "spaceship_movement", "lalt+pgdn"}, // cleared: stays cleared
		{"v_atc_request", "spaceship_movement", "ralt+q"},                     // the player's key stays
		{"v_empty_action", "spaceship_movement", "ralt+w"},                    // self-closing action
		{"v_scan_ping", "spaceship_scanning", "ralt+e"},                       // self-closing map
		{"v_new_thing", "spaceship_mining", "ralt+t"},                         // a map the player lacks
	}
	res := mustBuild(t, Input{Current: []byte(fixture), Wants: wants, Contexts: testContexts})
	before := rebinds(t, []byte(fixture), "default")
	after := rebinds(t, res.XML, "")
	if res.Kept != len(before) {
		t.Errorf("Kept = %d, want %d", res.Kept, len(before))
	}
	a := count(after)
	for r, n := range count(before) {
		if a[r] < n {
			t.Errorf("lost %+v", r)
		}
		a[r] -= n
	}
	added := map[rb]bool{}
	for r, n := range a {
		if n > 0 {
			added[r] = true
		}
	}
	wantAdded := map[rb]bool{
		{"spaceship_movement", "v_ifcs_speed_limiter_increment", "input=kb1_lalt+pgup"}: true,
		{"spaceship_movement", "v_empty_action", "input=kb1_ralt+w"}:                    true,
		{"spaceship_scanning", "v_scan_ping", "input=kb1_ralt+e"}:                       true,
		{"spaceship_mining", "v_new_thing", "input=kb1_ralt+t"}:                         true,
	}
	if len(added) != len(wantAdded) || res.Added != len(wantAdded) || len(res.Binds) != len(wantAdded) {
		t.Errorf("added %v (Added %d), want %v", added, res.Added, wantAdded)
	}
	for r := range wantAdded {
		if !added[r] {
			t.Errorf("missing added %+v", r)
		}
	}
	if len(res.Moved) != 0 {
		t.Errorf("Moved = %v", res.Moved)
	}
	out := string(res.XML)
	for _, s := range []string{`<keyboard instance="1"/>`, `<joystick instance="1"/>`, `<gamepad instance="1"/>`,
		`<flight_move_pitch invert="1"/>`, `deadzone="0.02"`} {
		if !strings.Contains(out, s) {
			t.Errorf("output lacks %s", s)
		}
	}
	if strings.Contains(out, "kb1_x") || strings.Contains(out, `profileName="other"`) {
		t.Error("the other profile leaked into the output")
	}
	// The kb bind goes in the same <action> as the joystick bind.
	if !strings.Contains(out, "<action name=\"v_ifcs_speed_limiter_increment\">\r\n    <rebind input=\"kb1_lalt+pgup\"/>\r\n    <rebind input=\"js1_button5\"/>") {
		t.Errorf("kb bind not beside the joystick bind:\n%s", out)
	}
	if strings.Count(out, `<actionmap name="spaceship_movement"`) != 1 {
		t.Error("spaceship_movement written twice")
	}
}

func TestClashes(t *testing.T) {
	current := `<ActionMaps><ActionProfiles profileName="default">
  <actionmap name="spaceship_movement">
   <action name="v_other"><rebind input="kb1_pgup+lalt"/></action>
  </actionmap>
  <actionmap name="player">
   <action name="foot_thing"><rebind input="kb1_ralt+k"/></action>
  </actionmap>
  <actionmap name="spaceship_general">
   <action name="v_overridden"><rebind input="kb1_f1"/></action>
  </actionmap>
 </ActionProfiles></ActionMaps>`
	wants := []Want{
		{"v_ifcs_speed_limiter_increment", "spaceship_movement", "lalt+pgup"}, // the player's v_other has it
		{"v_vehicle_thing", "spaceship_movement", "ralt+k"},                   // only used on foot: no clash
		{"v_default_clash", "spaceship_movement", "ralt+j"},                   // a kept game default has it
		{"v_free_default", "spaceship_movement", "ralt+l"},                    // the default the player rebound
	}
	defaults := []GameDefault{
		{"spaceship_general", "v_kept", "ralt+j"},
		{"spaceship_general", "v_overridden", "ralt+l"},
		{"player", "foot_default", "ralt+rctrl+a"},
	}
	res := mustBuild(t, Input{Current: []byte(current), Wants: wants, Defaults: defaults, Contexts: testContexts})
	got := map[string]string{}
	for _, b := range res.Binds {
		got[b.Action] = b.Keys
	}
	if got["v_vehicle_thing"] != "ralt+k" || got["v_free_default"] != "ralt+l" {
		t.Errorf("binds = %v", got)
	}
	if len(res.Moved) != 2 || res.Moved[0].Action != "v_default_clash" || res.Moved[1].Action != "v_ifcs_speed_limiter_increment" {
		t.Fatalf("Moved = %+v", res.Moved)
	}
	for _, m := range res.Moved {
		if m.To == "" || m.To == m.From || got[m.Action] != m.To {
			t.Errorf("bad move %+v", m)
		}
		if m.To == "ralt+j" || comboKey(m.To) == comboKey("lalt+pgup") || m.To == "ralt+k" || m.To == "ralt+l" {
			t.Errorf("moved onto a used key: %+v", m)
		}
	}
	if res.Moved[0].To == res.Moved[1].To {
		t.Error("two moved binds share a key")
	}
	if res.Moved[0].From != "ralt+j" || res.Moved[1].From != "lalt+pgup" {
		t.Errorf("Moved From = %+v", res.Moved)
	}
}

// A global map (not in contexts) clashes with every context.
func TestGlobalClash(t *testing.T) {
	current := `<ActionMaps><ActionProfiles profileName="default">
  <actionmap name="unlisted_map"><action name="g"><rebind input="kb1_ralt+k"/></action></actionmap>
 </ActionProfiles></ActionMaps>`
	res := mustBuild(t, Input{Current: []byte(current), Wants: []Want{{"v", "player", "ralt+k"}}, Contexts: testContexts})
	if len(res.Moved) != 1 {
		t.Errorf("Moved = %+v", res.Moved)
	}
}

func TestIdempotent(t *testing.T) {
	wants := []Want{
		{"v_ifcs_speed_limiter_increment", "spaceship_movement", "lalt+m"}, // clashes with v_atc_request
		{"v_empty_action", "spaceship_movement", "ralt+w"},
		{"v_new_thing", "spaceship_mining", "ralt+t"},
		{"v_two_maps", "spaceship_mining", "ralt+u"},
		{"v_two_maps", "spaceship_scanning", "ralt+u"},
	}
	in := Input{Current: []byte(fixture), Wants: wants, Contexts: testContexts}
	first := mustBuild(t, in)
	if first.Added != 5 || len(first.Moved) != 1 {
		t.Fatalf("first: Added %d Moved %+v", first.Added, first.Moved)
	}
	in.Current = first.XML
	second := mustBuild(t, in)
	if second.Added != 0 || len(second.Moved) != 0 {
		t.Fatalf("second: Added %d Moved %+v", second.Added, second.Moved)
	}
	if second.Kept != first.Kept+first.Added {
		t.Errorf("second Kept = %d, want %d", second.Kept, first.Kept+first.Added)
	}
	if !bytes.Equal(first.XML, second.XML) {
		a, b := strings.Split(string(first.XML), "\n"), strings.Split(string(second.XML), "\n")
		for i := 0; i < len(a) && i < len(b); i++ {
			if a[i] != b[i] {
				t.Fatalf("second build differs at line %d: %q vs %q", i+1, a[i], b[i])
			}
		}
		t.Errorf("second build is %d lines, first %d", len(b), len(a))
	}
}

func TestPlainProfile(t *testing.T) {
	wants := []Want{{"v_a", "spaceship_movement", "ralt+q"}, {"v_b", "player", "ralt+q"}, {"v_c", "spaceship_movement", "ralt+q"}}
	for _, cur := range [][]byte{nil, []byte("  \r\n")} {
		res := mustBuild(t, Input{Current: cur, Wants: wants, Contexts: testContexts})
		if res.Added != 3 || res.Kept != 0 {
			t.Errorf("Added %d Kept %d", res.Added, res.Kept)
		}
		// v_c can't share v_a's key in the same context; v_b on foot can.
		if len(res.Moved) != 1 || res.Moved[0].Action != "v_c" {
			t.Errorf("Moved = %+v", res.Moved)
		}
		if !strings.Contains(string(res.XML), "<modifiers />") {
			t.Error("no modifiers element")
		}
	}
}

func TestNotAProfile(t *testing.T) {
	for _, s := range []string{"<html><body/></html>", "<ActionMaps><ActionProfiles profileName=\"default\">", "not xml at all"} {
		if _, err := Build(Input{Current: []byte(s)}); err == nil {
			t.Errorf("no error for %q", s)
		}
	}
}

func TestComboHelpers(t *testing.T) {
	if comboKey("lalt+n") != comboKey(" N+LALT ") {
		t.Error("modifier order matters")
	}
	for _, k := range []string{"mouse1", "lalt+mwheel_up", "maxis_x", "hmd_pitch", "", " "} {
		if isKeyboard(k) {
			t.Errorf("%q counted as keyboard", k)
		}
	}
	pool := comboPool()
	if pool[0] != "rctrl+a" || len(pool) != 6*(36+10+11+25) {
		t.Errorf("pool starts %q, %d long", pool[0], len(pool))
	}
	for _, k := range pool {
		if strings.HasSuffix(k, "+f4") {
			t.Error("pool has f4")
		}
	}
}

func TestFiles(t *testing.T) {
	install := t.TempDir()
	if err := os.MkdirAll(filepath.Join(install, "user", "client", "0"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(install, "user", "client", "0", "Controls", "Mappings", FileName)
	if p := Path(install); p != want {
		t.Errorf("Path = %s, want %s", p, want)
	}
	if Installed(install) {
		t.Error("installed before writing")
	}
	if err := Remove(install); err != nil {
		t.Errorf("Remove of a missing profile: %v", err)
	}
	for _, body := range []string{"one", "two"} {
		p, err := Write(install, []byte(body))
		if err != nil || p != want {
			t.Fatalf("Write = %s, %v", p, err)
		}
		if got, _ := os.ReadFile(want); string(got) != body {
			t.Errorf("file holds %q", got)
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(want))
	if len(entries) != 1 {
		t.Errorf("Mappings holds %d entries, want only the profile", len(entries))
	}
	if !Installed(install) {
		t.Error("not installed after writing")
	}
	if err := Remove(install); err != nil || Installed(install) {
		t.Errorf("Remove: %v", err)
	}
	entries, _ = os.ReadDir(install)
	if len(entries) != 1 || entries[0].Name() != "user" {
		t.Errorf("install holds %v", entries)
	}
}

// The repo's own data: every catalog action without a default key gets one.
func TestRealData(t *testing.T) {
	read := func(name string) []byte {
		raw, err := os.ReadFile(filepath.Join("..", "..", "data", name))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	var catalog struct {
		Actions []struct {
			ID, Keys, ProfileKey, Map string
		} `json:"actions"`
	}
	if err := json.Unmarshal(read("actions.json"), &catalog); err != nil {
		t.Fatal(err)
	}
	var wants []Want
	for _, a := range catalog.Actions {
		if a.ProfileKey != "" && a.Keys == "" {
			wants = append(wants, Want{Action: a.ID, Map: a.Map, Keys: a.ProfileKey})
		}
	}
	defaults, err := LoadDefaults(read("sc-actions-4.10.json"))
	if err != nil {
		t.Fatal(err)
	}
	contexts, err := LoadContexts(read("sc-contexts.json"))
	if err != nil {
		t.Fatal(err)
	}
	res := mustBuild(t, Input{Wants: wants, Defaults: defaults, Contexts: contexts})
	if res.Added != len(wants) {
		t.Errorf("Added = %d, want %d", res.Added, len(wants))
	}
	t.Logf("%d wants, %d added, %d moved: %+v", len(wants), res.Added, len(res.Moved), res.Moved)
	if len(res.Moved) > 3 {
		t.Errorf("%d binds moved off their profileKey", len(res.Moved))
	}
}
