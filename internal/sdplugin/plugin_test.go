package sdplugin_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"spoolup/internal/sdplugin"
	"spoolup/internal/sdplugin/core"
	"spoolup/internal/sdplugin/sdtest"
	"spoolup/internal/sdplugin/streamdeck"
)

const (
	actionUUID  = "com.spoolup.deck.action"
	stationUUID = "com.spoolup.deck.station"
	dev         = "DEV1"
)

// fakeLink stands in for the core: it records presses.
type fakeLink struct {
	mu   sync.Mutex
	acts []string
	acks []string
	n    int64
}

func (f *fakeLink) Act(id, ph string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	f.acts = append(f.acts, id+" "+ph)
	return f.n, nil
}

func (f *fakeLink) AckAlert(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.acks = append(f.acks, id)
	return nil
}

func (f *fakeLink) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.acts...)
}

type rig struct {
	t    *testing.T
	app  *sdtest.App
	link *fakeLink
	p    *sdplugin.Plugin
}

// start runs the plugin against the fake app and a fake core, with one
// Stream Deck (type 0, 5×3) attached.
func start(t *testing.T) *rig {
	t.Helper()
	app := sdtest.Start(t)
	link := &fakeLink{}
	got := make(chan *sdplugin.Plugin, 1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	d := streamdeck.Device{ID: dev, Name: "Deck", Type: 0}
	d.Size.Columns, d.Size.Rows = 5, 3
	go func() {
		defer close(done)
		err := sdplugin.Serve(ctx, sdplugin.RunOptions{Args: app.Args(d), DataDir: filepath.Join("..", "..", "data"),
			Link: link, OnPlugin: func(p *sdplugin.Plugin) { got <- p }})
		if err != nil {
			t.Error(err)
		}
	}()
	t.Cleanup(func() { cancel(); <-done })
	app.Registered(3 * time.Second)
	return &rig{t: t, app: app, link: link, p: <-got}
}

// online plays the core connecting with a snapshot.
func (r *rig) online(state string) {
	r.p.HandleCore(core.Event{Kind: core.Connected})
	r.p.HandleCore(core.Event{Kind: core.Message, Raw: []byte(`{"t":"snap","s":` + state + `,"alerts":[]}`)})
}

func (r *rig) patch(d map[string]any) {
	raw, _ := json.Marshal(map[string]any{"t": "p", "d": d})
	r.p.HandleCore(core.Event{Kind: core.Message, Raw: raw})
}

// image waits for a setImage on ctx after message index from whose SVG
// contains want, and returns the index after it.
func (r *rig) image(ctx string, from int, want string) int {
	r.t.Helper()
	_, next := r.app.WaitFor(fmt.Sprintf("an image of %s with %q", ctx, want), from, 3*time.Second, func(m map[string]any) bool {
		return m["event"] == "setImage" && m["context"] == ctx && strings.Contains(svgOf(m), want)
	})
	return next
}

func svgOf(m map[string]any) string {
	pl, _ := m["payload"].(map[string]any)
	img, _ := pl["image"].(string)
	if pl == nil {
		img = ""
	}
	if fb, ok := pl["canvas"].(string); ok {
		img = fb
	}
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(img, "data:image/svg+xml;base64,"))
	return string(raw)
}

const flying = `{"link":{"game":"ingame","telemetry":"live","actions":true,"keys":true},
 "me":{"loco":"seat","role":"pilot","op":"flight"},
 "ship":{"gear":"up","power":{"weapons":true,"engines":true,"shgen":false},"mm":"nav","ann":{"pwr":0}}}`

func TestRegistersAndPaintsOffline(t *testing.T) {
	r := start(t)
	r.app.Send(sdtest.Key("willAppear", actionUUID, "K1", dev, map[string]any{"action": "v_toggle_landing_system"}, 0, 0))
	r.image("K1", 0, "GEAR")
	// SpoolUp isn't running: a press offers nothing
	r.app.Send(sdtest.Key("keyDown", actionUUID, "K1", dev, nil, 0, 0))
	r.app.Send(sdtest.Key("keyUp", actionUUID, "K1", dev, nil, 0, 0))
	r.image("K1", 0, "OFFLINE")
	if got := r.link.got(); len(got) != 0 {
		t.Fatalf("pressed while SpoolUp was away: %v", got)
	}
}

func TestOnePressPerPressUnderBounce(t *testing.T) {
	r := start(t)
	r.online(flying)
	r.app.Send(sdtest.Key("willAppear", actionUUID, "K1", dev, map[string]any{"action": "v_toggle_landing_system"}, 0, 0))
	r.image("K1", 0, "GEAR")
	for i := 0; i < 3; i++ {
		r.app.Send(sdtest.Key("keyDown", actionUUID, "K1", dev, nil, 0, 0))
	}
	r.app.Send(sdtest.Key("keyUp", actionUUID, "K1", dev, nil, 0, 0))
	r.app.Send(sdtest.Key("keyUp", actionUUID, "K1", dev, nil, 0, 0))
	time.Sleep(200 * time.Millisecond)
	if got := r.link.got(); len(got) != 1 || got[0] != "v_toggle_landing_system tap" {
		t.Fatalf("acts %v, want exactly one tap", got)
	}
}

func TestHoldActionsComeUp(t *testing.T) {
	r := start(t)
	r.online(flying)
	r.app.Send(sdtest.Key("willAppear", actionUUID, "H", dev, map[string]any{"action": "v_view_look_behind"}, 0, 0))
	r.image("H", 0, "BEHIND")
	r.app.Send(sdtest.Key("keyDown", actionUUID, "H", dev, nil, 0, 0))
	r.app.Send(sdtest.Key("keyUp", actionUUID, "H", dev, nil, 0, 0))
	// a hold whose key goes away while down still comes up
	r.app.Send(sdtest.Key("keyDown", actionUUID, "H", dev, nil, 0, 0))
	r.app.Send(sdtest.Key("willDisappear", actionUUID, "H", dev, nil, 0, 0))
	time.Sleep(200 * time.Millisecond)
	want := []string{"v_view_look_behind down", "v_view_look_behind up", "v_view_look_behind down", "v_view_look_behind up"}
	if got := r.link.got(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("acts %v, want %v", got, want)
	}
}

func TestDangerNeedsAHold(t *testing.T) {
	r := start(t)
	r.online(flying)
	r.app.Send(sdtest.Key("willAppear", actionUUID, "D", dev, map[string]any{"action": "v_eject"}, 0, 0))
	r.image("D", 0, "EJECT")
	from := len(r.app.Messages())
	r.app.Send(sdtest.Key("keyDown", actionUUID, "D", dev, nil, 0, 0))
	time.Sleep(150 * time.Millisecond)
	r.app.Send(sdtest.Key("keyUp", actionUUID, "D", dev, nil, 0, 0))
	r.image("D", from, "HOLD")
	time.Sleep(900 * time.Millisecond)
	if got := r.link.got(); len(got) != 0 {
		t.Fatalf("a quick press of a danger key sent %v", got)
	}
	r.app.Send(sdtest.Key("keyDown", actionUUID, "D", dev, nil, 0, 0))
	time.Sleep(1100 * time.Millisecond) // held past the arming time, and longer
	r.app.Send(sdtest.Key("keyUp", actionUUID, "D", dev, nil, 0, 0))
	time.Sleep(100 * time.Millisecond)
	if got := r.link.got(); len(got) != 1 || got[0] != "v_eject tap" {
		t.Fatalf("held danger key sent %v, want one tap", got)
	}
}

func TestRefusedPressFlashes(t *testing.T) {
	r := start(t)
	r.online(flying)
	r.app.Send(sdtest.Key("willAppear", actionUUID, "C", dev, map[string]any{"action": "v_weapon_countermeasure_decoy_launch"}, 0, 0))
	r.image("C", 0, "DECOY")
	r.app.Send(sdtest.Key("keyDown", actionUUID, "C", dev, nil, 0, 0))
	r.app.Send(sdtest.Key("keyUp", actionUUID, "C", dev, nil, 0, 0))
	time.Sleep(100 * time.Millisecond)
	r.p.HandleCore(core.Event{Kind: core.Message, Raw: []byte(`{"t":"ack","n":1,"ok":false,"via":"keys","err":"focus"}`)})
	next := r.image("C", 0, "FOCUS")
	r.image("C", next, "DECOY") // and back, once the flash is over
}

func TestStateRepaintsAndRateLimit(t *testing.T) {
	r := start(t)
	r.online(flying)
	r.app.Send(sdtest.Key("willAppear", actionUUID, "G", dev, map[string]any{"action": "v_toggle_landing_system"}, 0, 0))
	r.app.Send(sdtest.Key("willAppear", "com.spoolup.deck.gauge", "S", dev, map[string]any{"field": "speed"}, 1, 0))
	r.image("S", 0, "SPEED")
	r.patch(map[string]any{"ship.gear": "down"})
	r.image("G", 0, cGreen)
	// 60 changes in about 300 ms: at most a few paints, never two within 100 ms
	start := len(r.app.Messages())
	for i := 0; i < 60; i++ {
		r.patch(map[string]any{"ship.speed": float64(100 + i)})
		time.Sleep(5 * time.Millisecond)
	}
	r.image("S", start, ">159<") // the last value arrives
	n := 0
	for _, m := range r.app.Messages()[start:] {
		if m["event"] == "setImage" && m["context"] == "S" {
			n++
		}
	}
	if n > 6 {
		t.Fatalf("%d paints of one key in ~0.4 s; the limit is 10 a second", n)
	}
}

const cGreen = "#3ee08f"

func TestStationsAndFollow(t *testing.T) {
	r := start(t)
	r.online(flying)
	// a key of the SpoolUp profile's Pilot page (page 0) is on screen
	r.app.Send(sdtest.Key("willAppear", stationUUID, "F", dev, map[string]any{"station": "follow", "page": 0}, 2, 2))
	r.app.Send(sdtest.Key("willAppear", stationUUID, "N", dev, map[string]any{"station": "combat", "page": 0}, 3, 2))
	r.image("N", 0, "FIGHT") // a key saved with the old Combat station shows Fight
	from := len(r.app.Messages())
	r.app.Send(sdtest.Key("keyDown", stationUUID, "N", dev, nil, 3, 2))
	m, _ := r.app.WaitFor("switchToProfile", from, 2*time.Second, sdtest.Is("switchToProfile", sdtest.PluginUUID))
	pl := m["payload"].(map[string]any)
	if m["device"] != dev || pl["profile"] != "profiles/SpoolUp" || pl["page"] != 1.0 {
		t.Fatalf("switch: %v", m)
	}
	r.app.Send(sdtest.Key("keyUp", stationUUID, "N", dev, nil, 3, 2))
	// following: the game's context changes to mining: the Work page (2)
	from = len(r.app.Messages())
	r.patch(map[string]any{"me.op": "mining"})
	m, _ = r.app.WaitFor("a follow switch", from, 2*time.Second, sdtest.Is("switchToProfile", ""))
	if m["payload"].(map[string]any)["page"] != 2.0 { // Work
		t.Fatalf("follow: %v", m)
	}
	// Follow off: a context change no longer moves the deck
	r.app.Send(sdtest.Key("keyDown", stationUUID, "F", dev, nil, 2, 2))
	r.app.Send(sdtest.Key("keyUp", stationUUID, "F", dev, nil, 2, 2))
	r.app.WaitFor("global settings", from, 2*time.Second, sdtest.Is("setGlobalSettings", ""))
	from = len(r.app.Messages())
	r.patch(map[string]any{"me.op": "salvage"})
	time.Sleep(300 * time.Millisecond)
	for _, m := range r.app.Messages()[from:] {
		if m["event"] == "switchToProfile" {
			t.Fatalf("switched while not following: %v", m)
		}
	}
	if got := r.link.got(); len(got) != 0 {
		t.Fatalf("stations and following pressed %v", got)
	}
}

func TestDials(t *testing.T) {
	r := start(t)
	r.online(flying)
	const power = "com.spoolup.deck.dial.power"
	r.app.Send(sdtest.Dial("willAppear", power, "P", dev, nil, 0, 0))
	r.app.WaitFor("a strip", 0, 2*time.Second, sdtest.Is("setFeedback", "P"))
	// turning only chooses
	for i := 0; i < 5; i++ {
		r.app.Send(sdtest.Dial("dialRotate", power, "P", dev, nil, 0, 1))
	}
	r.app.Send(map[string]any{"event": "touchTap", "action": power, "context": "P", "device": dev, "payload": map[string]any{"controller": "Encoder"}})
	time.Sleep(200 * time.Millisecond)
	if got := r.link.got(); len(got) != 0 {
		t.Fatalf("rotation pressed %v", got)
	}
	// 6 steps from weapons: back to weapons; one push, one press
	r.app.Send(sdtest.Dial("dialDown", power, "P", dev, nil, 0, 0))
	r.app.Send(sdtest.Dial("dialUp", power, "P", dev, nil, 0, 0))
	time.Sleep(150 * time.Millisecond)
	if got := r.link.got(); len(got) != 1 || got[0] != "v_power_toggle_weapons tap" {
		t.Fatalf("push sent %v", got)
	}
}

func TestPropertyInspectorGetsTheCatalog(t *testing.T) {
	r := start(t)
	r.app.Send(sdtest.Key("willAppear", actionUUID, "K", dev, nil, 0, 0))
	r.app.Send(map[string]any{"event": "sendToPlugin", "action": actionUUID, "context": "K", "payload": map[string]any{"t": "catalog"}})
	m, _ := r.app.WaitFor("the catalog", 0, 2*time.Second, sdtest.Is("sendToPropertyInspector", "K"))
	pl := m["payload"].(map[string]any)
	if acts, _ := pl["actions"].([]any); len(acts) < 200 || len(pl["stations"].([]any)) != 6 || len(pl["camera"].([]any)) != 6 || len(pl["lamps"].([]any)) != 10 {
		t.Fatalf("catalog for the inspector: %d actions", len(acts))
	}
}

// The Camera dial presses one step per detent the player turns, at most ten
// a second: detents that come sooner are dropped, never queued. Its push
// presses once; touching the strip only changes what it does.
func TestCameraDialStepsAndRateCap(t *testing.T) {
	r := start(t)
	r.online(flying)
	const cam = "com.spoolup.deck.dial.camera"
	r.app.Send(sdtest.Dial("willAppear", cam, "C", dev, map[string]any{"fn": "zoom"}, 0, 0))
	r.app.WaitFor("a strip", 0, 2*time.Second, sdtest.Is("setFeedback", "C"))
	r.app.Send(sdtest.Dial("dialRotate", cam, "C", dev, nil, 0, 1))
	time.Sleep(150 * time.Millisecond)
	r.app.Send(sdtest.Dial("dialRotate", cam, "C", dev, nil, 0, -1))
	time.Sleep(150 * time.Millisecond)
	if got := r.link.got(); strings.Join(got, ",") != "v_view_zoom_in tap,v_view_zoom_out tap" {
		t.Fatalf("two detents 150 ms apart sent %v, want one zoom in and one zoom out", got)
	}
	// a fast spin: twenty detents within ~40 ms, and one event of five
	for i := 0; i < 20; i++ {
		r.app.Send(sdtest.Dial("dialRotate", cam, "C", dev, nil, 0, 1))
	}
	r.app.Send(sdtest.Dial("dialRotate", cam, "C", dev, nil, 0, 5))
	time.Sleep(400 * time.Millisecond)
	got := r.link.got()
	if n := len(got) - 2; n < 1 || n > 2 {
		t.Fatalf("a fast spin sent %d presses (%v); want one, or two if it crossed 100 ms", n, got[2:])
	}
	// nothing more arrives later: no backlog
	time.Sleep(300 * time.Millisecond)
	if len(r.link.got()) != len(got) {
		t.Fatalf("presses kept coming after the spin: %v", r.link.got())
	}
	// touch: the next function (FOV) presses nothing; then a detent is FOV
	r.app.Send(map[string]any{"event": "touchTap", "action": cam, "context": "C", "device": dev, "payload": map[string]any{"controller": "Encoder"}})
	time.Sleep(150 * time.Millisecond)
	r.app.Send(sdtest.Dial("dialRotate", cam, "C", dev, nil, 0, 1))
	r.app.Send(sdtest.Dial("dialDown", cam, "C", dev, nil, 0, 0))
	r.app.Send(sdtest.Dial("dialUp", cam, "C", dev, nil, 0, 0))
	time.Sleep(150 * time.Millisecond)
	all := r.link.got()
	if tail := strings.Join(all[len(got):], ","); tail != "view_fov_in tap,view_restore_defaults tap" {
		t.Fatalf("after touch: %s", tail)
	}
}

// Other dials still only choose as they turn.
func TestOnlyStepDialsPressWhenTurned(t *testing.T) {
	r := start(t)
	r.online(flying)
	for _, kind := range []string{"instruments", "ship", "power", "quantum", "opmode"} {
		uuid := "com.spoolup.deck.dial." + kind
		r.app.Send(sdtest.Dial("willAppear", uuid, kind, dev, nil, 0, 0))
		for i := 0; i < 3; i++ {
			r.app.Send(sdtest.Dial("dialRotate", uuid, kind, dev, nil, 0, 1))
		}
	}
	time.Sleep(200 * time.Millisecond)
	if got := r.link.got(); len(got) != 0 {
		t.Fatalf("turning pressed %v", got)
	}
}

// A View key loads its view on a short press and saves into it once held.
func TestViewKeyLoadsAndSaves(t *testing.T) {
	r := start(t)
	r.online(flying)
	const view = "com.spoolup.deck.view"
	r.app.Send(sdtest.Key("willAppear", view, "V", dev, map[string]any{"slot": "3"}, 0, 0))
	r.image("V", 0, "VIEW 3")
	r.app.Send(sdtest.Key("keyDown", view, "V", dev, nil, 0, 0))
	time.Sleep(100 * time.Millisecond)
	if got := r.link.got(); len(got) != 0 {
		t.Fatalf("a View key pressed on the way down: %v", got)
	}
	r.app.Send(sdtest.Key("keyUp", view, "V", dev, nil, 0, 0))
	time.Sleep(100 * time.Millisecond)
	from := len(r.app.Messages())
	r.app.Send(sdtest.Key("keyDown", view, "V", dev, nil, 0, 0))
	r.image("V", from, "SAVE")
	time.Sleep(1000 * time.Millisecond)
	r.app.Send(sdtest.Key("keyUp", view, "V", dev, nil, 0, 0))
	time.Sleep(100 * time.Millisecond)
	if got := strings.Join(r.link.got(), ","); got != "view_load_view_3 tap,view_save_view_3 tap" {
		t.Fatalf("view key sent %s", got)
	}
}

// A refused press says why in one word.
func TestRefusalWords(t *testing.T) {
	r := start(t)
	r.online(`{"link":{"game":"ingame","telemetry":"live","actions":false,"actionsOff":"game","keys":true},"me":{"loco":"seat","role":"pilot"},"ship":{}}`)
	r.app.Send(sdtest.Key("willAppear", actionUUID, "E", dev, map[string]any{"action": "emote_wave"}, 0, 0))
	r.app.Send(sdtest.Key("willAppear", actionUUID, "L", dev, map[string]any{"action": "v_lights"}, 1, 0))
	r.app.Send(sdtest.Key("willAppear", "com.spoolup.deck.status", "S", dev, nil, 2, 0))
	r.image("S", 0, "Actions off")
	for _, k := range []string{"E", "L"} {
		r.app.Send(sdtest.Key("keyDown", actionUUID, k, dev, nil, 0, 0))
		r.app.Send(sdtest.Key("keyUp", actionUUID, k, dev, nil, 0, 0))
	}
	time.Sleep(100 * time.Millisecond)
	r.p.HandleCore(core.Event{Kind: core.Message, Raw: []byte(`{"t":"ack","n":1,"ok":false,"via":"game","err":"inactive"}`)})
	r.p.HandleCore(core.Event{Kind: core.Message, Raw: []byte(`{"t":"ack","n":2,"ok":false,"err":"unbound"}`)})
	r.image("E", 0, ">SEAT<")
	r.image("L", 0, ">OFF<")
}

// Following never takes a deck off the Camera page.
func TestFollowLeavesTheCameraPage(t *testing.T) {
	r := start(t)
	r.online(flying)
	r.app.Send(sdtest.Key("willAppear", stationUUID, "C", dev, map[string]any{"station": "camera", "page": 0}, 0, 2))
	r.image("C", 0, "CAMERA")
	from := len(r.app.Messages())
	r.app.Send(sdtest.Key("keyDown", stationUUID, "C", dev, nil, 0, 2))
	m, _ := r.app.WaitFor("switchToProfile", from, 2*time.Second, sdtest.Is("switchToProfile", ""))
	if m["payload"].(map[string]any)["page"] != 5.0 {
		t.Fatalf("camera page: %v", m)
	}
	r.app.Send(sdtest.Key("keyUp", stationUUID, "C", dev, nil, 0, 2))
	from = len(r.app.Messages())
	r.patch(map[string]any{"me.op": "mining"})
	time.Sleep(300 * time.Millisecond)
	for _, m := range r.app.Messages()[from:] {
		if m["event"] == "switchToProfile" {
			t.Fatalf("following took the deck off the Camera page: %v", m)
		}
	}
}

// An older SpoolUp's catalog without the camera actions still draws them
// from the plugin's own catalog.
func TestOlderCoreCatalogKeepsBundledActions(t *testing.T) {
	r := start(t)
	r.online(flying)
	r.p.HandleCore(core.Event{Kind: core.Message, Raw: []byte(`{"t":"catalog","rev":"old","actions":[{"id":"v_lights","label":"Lights","short":"Lights","icon":"lights","cat":"lights","mode":"tap"}],"stations":[{"id":"fly","label":"Fly","icon":"pilot"}]}`)})
	r.app.Send(sdtest.Key("willAppear", actionUUID, "Z", dev, map[string]any{"action": "v_view_zoom_in"}, 0, 0))
	r.image("Z", 0, "ZOOM IN")
}
