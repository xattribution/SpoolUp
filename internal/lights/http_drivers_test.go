package lights

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func splitHostPort(t *testing.T, raw string) (string, int) {
	t.Helper()
	u, _ := url.Parse(raw)
	p, _ := strconv.Atoi(u.Port())
	return u.Hostname(), p
}

const wledSaved = `{"on":false,"bri":77,"transition":7,"ps":-1,"seg":[{"id":0,"col":[[1,2,3]],"fx":9},{"id":1,"col":[[4,5,6]],"fx":0}]}`

func fakeWLED(rec *recorder) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r)
		switch r.Method + " " + r.URL.Path {
		case "GET /json/info":
			w.Write([]byte(`{"name":"Desk strip","ver":"0.15.0"}`))
		case "GET /json/state":
			w.Write([]byte(wledSaved))
		case "POST /json/state":
			w.Write([]byte(`{"success":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestWLED(t *testing.T) {
	rec := &recorder{}
	srv := fakeWLED(rec)
	defer srv.Close()
	host, port := splitHostPort(t, srv.URL)
	m, _ := newTestManager(t, false, nil, Config{Kind: "wled", Host: host, Port: port, Enabled: true})

	waitFor(t, 2*time.Second, "probe", func() bool { return len(rec.match("GET", "/json/info")) > 0 })
	if posts := rec.match("POST", ""); len(posts) != 0 {
		t.Fatal("lights must stay untouched before the game shows up")
	}
	waitFor(t, time.Second, "status ok", func() bool { return m.Status().Outputs[0].OK })

	m.Apply(Signal{Context: "flight", Shields: -1})
	waitFor(t, 2*time.Second, "a color", func() bool { return len(rec.match("POST", "/json/state")) > 0 })
	got := jsonOf(t, rec.match("POST", "/json/state")[0].body)
	want := `{"bri":140,"on":true,"seg":[{"col":[[20,56,255]],"fx":0,"id":0},{"col":[[20,56,255]],"fx":0,"id":1}],"tt":0}`
	if compact(got) != want {
		t.Fatalf("frame\n got %s\nwant %s", compact(got), want)
	}
	if gets := rec.match("GET", "/json/state"); len(gets) != 1 {
		t.Fatalf("state captured %d times before takeover, want 1", len(gets))
	}
	if st := m.Status(); st.Mode != "flight" {
		t.Fatalf("mode %q", st.Mode)
	}

	// An animation runs at no more than 10 frames a second.
	rec.reset()
	m.Apply(Signal{Context: "combat", Severity: "critical", Shields: 0.2})
	time.Sleep(1500 * time.Millisecond)
	posts := rec.match("POST", "/json/state")
	if len(posts) < 8 {
		t.Fatalf("critical pulse sent only %d frames in 1.5 s", len(posts))
	}
	if n := maxInWindow(times(posts), time.Second); n > 11 {
		t.Fatalf("%d frames in one second; WLED's pace is 10", n)
	}

	// Offline hands the strip back exactly as it was.
	rec.reset()
	m.Apply(Signal{Context: "offline"})
	waitFor(t, 2*time.Second, "restore", func() bool { return len(rec.match("POST", "/json/state")) > 0 })
	restored := jsonOf(t, rec.match("POST", "/json/state")[0].body)
	saved := jsonOf(t, []byte(wledSaved))
	delete(saved, "transition")
	saved["tt"] = 7.0
	if compact(restored) != compact(saved) {
		t.Fatalf("restore\n got %s\nwant %s", compact(restored), compact(saved))
	}
	time.Sleep(300 * time.Millisecond)
	if n := len(rec.match("POST", "/json/state")); n != 1 {
		t.Fatalf("%d posts after going offline, want just the restore", n)
	}
	m.Close()
	checkNoLeaks(t)
}

func TestRestoreOnClose(t *testing.T) {
	rec := &recorder{}
	srv := fakeWLED(rec)
	defer srv.Close()
	host, port := splitHostPort(t, srv.URL)
	m, _ := newTestManager(t, false, nil, Config{Kind: "wled", Host: host, Port: port, Enabled: true})
	m.Apply(Signal{Context: "combat", Severity: "warning", Shields: -1})
	waitFor(t, 2*time.Second, "a color", func() bool { return len(rec.match("POST", "/json/state")) > 0 })
	m.Close()
	posts := rec.match("POST", "/json/state")
	last := jsonOf(t, posts[len(posts)-1].body)
	if last["bri"] != 77.0 || last["on"] != false {
		t.Fatalf("Close didn't restore, last post %s", compact(last))
	}
	m.Apply(Signal{Context: "flight"}) // after Close: ignored, no panic
	time.Sleep(100 * time.Millisecond)
	if len(rec.match("POST", "/json/state")) != len(posts) {
		t.Fatal("Apply after Close reached a device")
	}
	checkNoLeaks(t)
}

// A device that never answers must not delay Apply or any other output.
func TestDeadOutputDoesNotBlock(t *testing.T) {
	stop := make(chan struct{})
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-stop:
		}
	}))
	defer dead.Close()
	defer close(stop)
	rec := &recorder{}
	live := fakeWLED(rec)
	defer live.Close()
	dh, dp := splitHostPort(t, dead.URL)
	lh, lp := splitHostPort(t, live.URL)
	m, _ := newTestManager(t, false, nil,
		Config{Kind: "wled", Name: "dead", Host: dh, Port: dp, Enabled: true},
		Config{Kind: "homeassistant", Name: "dead too", URL: dead.URL, Token: "x", Entities: []string{"light.a"}, Enabled: true},
		Config{Kind: "wled", Name: "live", Host: lh, Port: lp, Enabled: true})
	time.Sleep(50 * time.Millisecond) // the dead outputs are now stuck in their probes
	start := time.Now()
	for i := 0; i < 100; i++ {
		m.Apply(Signal{Context: "flight", Shields: float64(i) / 100})
	}
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Fatalf("100 Applies took %v", d)
	}
	waitFor(t, 1500*time.Millisecond, "the live output", func() bool { return len(rec.match("POST", "/json/state")) > 0 })
	waitFor(t, 5*time.Second, "the dead output's error", func() bool {
		o := m.Status().Outputs[0]
		return !o.OK && o.Error != ""
	})
	if e := m.Status().Outputs[0].Error; !strings.Contains(e, "in time") {
		t.Fatalf("dead output error %q", e)
	}
	m.Close()
	checkNoLeaks(t)
}

func TestHomeAssistant(t *testing.T) {
	const token = "TOKEN-SECRET-abcdef123456"
	rec := &recorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r)
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(401)
			w.Write([]byte("bad " + r.Header.Get("Authorization")))
			return
		}
		switch r.URL.Path {
		case "/api/":
			w.Write([]byte(`{"message":"API running."}`))
		case "/api/states":
			w.Write([]byte(`[{"entity_id":"light.desk","attributes":{"friendly_name":"Desk"}},{"entity_id":"switch.fan","attributes":{}}]`))
		default:
			w.Write([]byte(`[]`))
		}
	}))
	defer srv.Close()
	m, logs := newTestManager(t, false, nil,
		Config{Kind: "homeassistant", URL: srv.URL + "/", Token: token, Entities: []string{"light.desk", "light.shelf"}, Enabled: true})
	id := m.Status().Outputs[0].ID

	ents, err := m.Entities(context.Background(), id)
	if err != nil || len(ents) != 1 || ents[0].ID != "light.desk" || ents[0].Name != "Desk" {
		t.Fatalf("entities %+v %v", ents, err)
	}

	m.Apply(Signal{Context: "flight", Shields: -1})
	waitFor(t, 2*time.Second, "turn_on", func() bool { return len(rec.match("POST", "/api/services/light/turn_on")) > 0 })
	create := rec.match("POST", "/api/services/scene/create")
	if len(create) != 1 || compact(jsonOf(t, create[0].body)) != `{"scene_id":"spoolup_restore_homeassistant_0","snapshot_entities":["light.desk","light.shelf"]}` {
		t.Fatalf("snapshot %+v", create)
	}
	on := rec.match("POST", "/api/services/light/turn_on")[0]
	if want := `{"brightness":140,"entity_id":["light.desk","light.shelf"],"rgb_color":[20,56,255],"transition":0.5}`; compact(jsonOf(t, on.body)) != want {
		t.Fatalf("turn_on\n got %s\nwant %s", on.body, want)
	}
	if on.at.Before(create[0].at) {
		t.Fatal("changed the lights before snapshotting them")
	}

	rec.reset()
	m.Apply(Signal{Context: "combat", Severity: "critical", Shields: -1})
	time.Sleep(2100 * time.Millisecond)
	calls := rec.match("POST", "/api/services/light/turn_on")
	if n := maxInWindow(times(calls), time.Second); n > 2 || len(calls) < 3 {
		t.Fatalf("%d calls in a second (%d in all); Home Assistant's pace is 2", n, len(calls))
	}

	m.Close()
	restore := rec.match("POST", "/api/services/scene/turn_on")
	if len(restore) != 1 || compact(jsonOf(t, restore[0].body)) != `{"entity_id":"scene.spoolup_restore_homeassistant_0","transition":0.5}` {
		t.Fatalf("restore %+v", restore)
	}
	if strings.Contains(logs.String(), token) {
		t.Fatal("the token reached the log")
	}
	checkNoLeaks(t)
}

func TestHomeAssistantBadToken(t *testing.T) {
	const token = "TOKEN-WRONG-9876543210"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A server that echoes the header back must not leak it through us.
		w.WriteHeader(401)
		w.Write([]byte(`{"message":"` + r.Header.Get("Authorization") + `"}`))
	}))
	defer srv.Close()
	m, logs := newTestManager(t, false, nil,
		Config{Kind: "homeassistant", URL: srv.URL, Token: token, Entities: []string{"light.desk"}, Enabled: true})
	waitFor(t, 2*time.Second, "error", func() bool { return m.Status().Outputs[0].Error != "" })
	if e := m.Status().Outputs[0].Error; e != errHAToken.Error() {
		t.Fatalf("error %q", e)
	}
	m.Apply(Signal{Context: "flight"})
	err := m.Test(context.Background(), m.Status().Outputs[0].ID, "critical")
	if err == nil || strings.Contains(err.Error(), token) {
		t.Fatalf("test error %v", err)
	}
	m.Close()
	b, _ := json.Marshal(m.Status())
	if strings.Contains(logs.String(), token) || strings.Contains(string(b), token) {
		t.Fatal("token leaked into logs or status")
	}
	for _, c := range m.Outputs() {
		if c.Token != "" {
			t.Fatal("Outputs returned a token")
		}
	}
}

func TestHomeAssistantWebhook(t *testing.T) {
	const hookID = "secret-hook-id-123456"
	rec := &recorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r)
	}))
	defer srv.Close()
	m, logs := newTestManager(t, false, nil,
		Config{Kind: "homeassistant", URL: srv.URL + "/api/webhook/" + hookID, Enabled: true})
	hook := "/api/webhook/" + hookID
	time.Sleep(100 * time.Millisecond)
	if len(rec.match("POST", hook)) != 0 {
		t.Fatal("posted before the game showed up")
	}
	m.Apply(Signal{Context: "flight", Shields: -1})
	waitFor(t, time.Second, "first post", func() bool { return len(rec.match("POST", hook)) == 1 })
	if b := rec.match("POST", hook)[0].body; compact(jsonOf(t, b)) != `{"context":"flight","hit":false,"severity":"","shields":-1}` {
		t.Fatalf("signal %s", b)
	}
	// A hit that is over before the next send still arrives as a hit.
	m.Apply(Signal{Context: "flight", Shields: -1, Hit: true})
	m.Apply(Signal{Context: "flight", Shields: -1})
	waitFor(t, 2*time.Second, "hit post", func() bool { return len(rec.match("POST", hook)) == 2 })
	if b := rec.match("POST", hook)[1].body; jsonOf(t, b)["hit"] != true {
		t.Fatalf("hit lost: %s", b)
	}
	m.Close()
	posts := rec.match("POST", hook)
	if b := posts[len(posts)-1].body; jsonOf(t, b)["context"] != "offline" {
		t.Fatalf("Close didn't say offline: %s", b)
	}
	for _, c := range m.Outputs() {
		if c.URL != "" {
			t.Fatal("Outputs returned the webhook URL")
		}
	}
	if strings.Contains(logs.String(), hookID) {
		t.Fatal("webhook id logged")
	}
	checkNoLeaks(t)
}

// fakeHue is a bridge with a room of two lights and a third light alone.
type fakeHue struct {
	rec     recorder
	pressed atomic.Bool
	srv     *httptest.Server
}

const hueKey = "KEY-abcdef0123456789"

func newFakeHue() *fakeHue {
	f := &fakeHue{}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(f.serve))
	return f
}

func (f *fakeHue) serve(w http.ResponseWriter, r *http.Request) {
	req := f.rec.add(r)
	if r.Method == "POST" && r.URL.Path == "/api" {
		var body map[string]any
		json.Unmarshal(req.body, &body)
		if dt, _ := body["devicetype"].(string); !strings.HasPrefix(dt, "SpoolUp#") {
			w.Write([]byte(`[{"error":{"type":2,"description":"body contains invalid json"}}]`))
			return
		}
		if !f.pressed.Load() {
			w.Write([]byte(`[{"error":{"type":101,"address":"","description":"link button not pressed"}}]`))
			return
		}
		w.Write([]byte(`[{"success":{"username":"` + hueKey + `"}}]`))
		return
	}
	if r.Header.Get("hue-application-key") != hueKey {
		w.WriteHeader(403)
		w.Write([]byte(`{"errors":[{"description":"unauthorized user"}],"data":[]}`))
		return
	}
	if r.Method == "PUT" {
		w.Write([]byte(`{"errors":[],"data":[]}`))
		return
	}
	data := map[string]string{
		"/clip/v2/resource/light": `[
			{"id":"L1","metadata":{"name":"Desk"},"owner":{"rid":"D1","rtype":"device"},"on":{"on":true},"dimming":{"brightness":40},
			 "color":{"xy":{"x":0.3,"y":0.3},"gamut":{"red":{"x":0.6915,"y":0.3083},"green":{"x":0.17,"y":0.7},"blue":{"x":0.1532,"y":0.0475}}},
			 "color_temperature":{"mirek":null,"mirek_valid":false}},
			{"id":"L2","metadata":{"name":"Shelf"},"owner":{"rid":"D2","rtype":"device"},"on":{"on":false},"dimming":{"brightness":100},
			 "color":{"xy":{"x":0.5,"y":0.4}}},
			{"id":"L3","metadata":{"name":"Hall"},"owner":{"rid":"D3","rtype":"device"},"on":{"on":true},"dimming":{"brightness":80},
			 "color":{"xy":{"x":0.45,"y":0.41}},"color_temperature":{"mirek":366,"mirek_valid":true}},
			{"id":"L4","metadata":{"name":"Kitchen"},"owner":{"rid":"D4","rtype":"device"},"on":{"on":true}}]`,
		"/clip/v2/resource/grouped_light": `[{"id":"G1","owner":{"rid":"R1","rtype":"room"}},{"id":"G0","owner":{"rid":"B","rtype":"bridge_home"}}]`,
		"/clip/v2/resource/room":          `[{"id":"R1","metadata":{"name":"Office"},"children":[{"rid":"D1","rtype":"device"},{"rid":"D2","rtype":"device"}],"services":[{"rid":"G1","rtype":"grouped_light"}]}]`,
		"/clip/v2/resource/zone":          `[]`,
	}[r.URL.Path]
	if data == "" {
		w.WriteHeader(404)
		return
	}
	w.Write([]byte(`{"errors":[],"data":` + data + `}`))
}

func TestHuePairingAndRestore(t *testing.T) {
	f := newFakeHue()
	defer f.srv.Close()
	host, port := splitHostPort(t, f.srv.URL)
	m, logs := newTestManager(t, false, nil)

	_, err := m.Save(Config{Kind: "hue", Host: host, Port: port})
	if !errors.Is(err, ErrHueLinkButton) || err.Error() != "Press the round button on the Hue bridge, then try again" {
		t.Fatalf("before the button: %v", err)
	}
	if len(m.Status().Outputs) != 0 {
		t.Fatal("an unpaired bridge was saved")
	}
	f.pressed.Store(true)
	id, err := m.Save(Config{Kind: "hue", Host: host, Port: port})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(m.opts.Dir, FileName))
	if !strings.Contains(string(b), hueKey) {
		t.Fatal("the key wasn't kept in lights.json")
	}
	if st, _ := json.Marshal(m.Status()); strings.Contains(string(st), hueKey) {
		t.Fatal("Status shows the key")
	}
	waitFor(t, 2*time.Second, "no-entities error", func() bool { return m.Status().Outputs[0].Error == errHueNoEnts.Error() })

	ents, err := m.Entities(context.Background(), id)
	if err != nil || len(ents) != 5 || ents[0] != (Entity{ID: "grouped_light/G1", Name: "Office", Kind: "room"}) {
		t.Fatalf("entities %+v %v", ents, err)
	}

	// The key stays when the form sends none back.
	if _, err := m.Save(Config{ID: id, Kind: "hue", Host: host, Port: port, Enabled: true,
		Entities: []string{"grouped_light/G1", "light/L3"}}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, "ok", func() bool { return m.Status().Outputs[0].OK })
	f.rec.reset()
	m.Apply(Signal{Context: "combat", Severity: "critical", Shields: -1})
	time.Sleep(2500 * time.Millisecond)

	all := f.rec.all()
	if n := maxInWindow(times(all), time.Second); n > 6 {
		t.Fatalf("%d bridge requests in one second; the budget is 5", n)
	}
	groupPuts := f.rec.match("PUT", "/clip/v2/resource/grouped_light/G1")
	if len(groupPuts) < 2 {
		t.Fatalf("only %d room commands", len(groupPuts))
	}
	for i := 1; i < len(groupPuts); i++ {
		if d := groupPuts[i].at.Sub(groupPuts[i-1].at); d < 900*time.Millisecond {
			t.Fatalf("room commands %v apart; the bridge wants one a second", d)
		}
	}
	first := jsonOf(t, groupPuts[0].body)
	if compact(first["on"]) != `{"on":true}` || first["dynamics"].(map[string]any)["duration"] != 1000.0 {
		t.Fatalf("room command %s", groupPuts[0].body)
	}
	xyv := first["color"].(map[string]any)["xy"].(map[string]any)
	if x := xyv["x"].(float64); x < 0.6 {
		t.Fatalf("red should be near x 0.69, got %v", x)
	}

	f.rec.reset()
	m.Close()
	puts := f.rec.match("PUT", "")
	got := map[string]string{}
	for _, p := range puts {
		got[p.path] = compact(jsonOf(t, p.body))
	}
	want := map[string]string{
		"/clip/v2/resource/light/L1": `{"color":{"xy":{"x":0.3,"y":0.3}},"dimming":{"brightness":40},"dynamics":{"duration":400},"on":{"on":true}}`,
		"/clip/v2/resource/light/L2": `{"dynamics":{"duration":400},"on":{"on":false}}`,
		"/clip/v2/resource/light/L3": `{"color_temperature":{"mirek":366},"dimming":{"brightness":80},"dynamics":{"duration":400},"on":{"on":true}}`,
	}
	if len(got) != len(want) {
		t.Fatalf("restored %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("restore %s\n got %s\nwant %s", k, got[k], v)
		}
	}
	if strings.Contains(logs.String(), hueKey) {
		t.Fatal("the key reached the log")
	}
	checkNoLeaks(t)
}

func TestHueRefusedKey(t *testing.T) {
	f := newFakeHue()
	defer f.srv.Close()
	host, port := splitHostPort(t, f.srv.URL)
	m, _ := newTestManager(t, false, nil,
		Config{Kind: "hue", Host: host, Port: port, Token: "stale-key-000", Entities: []string{"light/L1"}, Enabled: true})
	defer m.Close()
	waitFor(t, 2*time.Second, "error", func() bool { return m.Status().Outputs[0].Error != "" })
	if e := m.Status().Outputs[0].Error; e != "Hue bridge refused the key; pair again" {
		t.Fatalf("error %q", e)
	}
}

func TestHueClientOnlyDialsTheBridge(t *testing.T) {
	c := hueClient("127.0.0.1:1", time.Second)
	_, err := c.Get("https://127.0.0.2:1/")
	if err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("the bridge client reached another host: %v", err)
	}
}

func TestChroma(t *testing.T) {
	rec := &recorder{}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := rec.add(r)
		switch {
		case r.Method == "GET" && r.URL.Path == "/razer/chromasdk":
			w.Write([]byte(`{"core":"3.1","device":"3.1","version":"3.1.0"}`))
		case r.Method == "POST" && r.URL.Path == "/razer/chromasdk":
			app := jsonOf(t, req.body)
			if app["title"] != "SpoolUp" || app["category"] != "application" {
				w.Write([]byte(`{"result":87}`))
				return
			}
			w.Write([]byte(`{"sessionid":1234,"uri":"` + srv.URL + `/sess"}`))
		case r.Method == "PUT" && r.URL.Path == "/sess/heartbeat":
			w.Write([]byte(`{"tick":1}`))
		case strings.HasPrefix(r.URL.Path, "/sess"):
			w.Write([]byte(`{"result":0}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	host, port := splitHostPort(t, srv.URL)
	m, _ := newTestManager(t, false, map[string]Look{"flight": {Color: "#102030", Level: 1}},
		Config{Kind: "chroma", Host: host, Port: port, Enabled: true})
	m.Apply(Signal{Context: "flight", Shields: -1})
	waitFor(t, 2*time.Second, "all five devices", func() bool { return len(rec.match("PUT", "")) >= 5 })
	puts := rec.match("PUT", "")[:5]
	for i, d := range chromaDevices {
		if puts[i].path != "/sess/"+d {
			t.Fatalf("put %d went to %s", i, puts[i].path)
		}
		// #102030 in Chroma's BGR order is 0x302010.
		if b := compact(jsonOf(t, puts[i].body)); b != `{"effect":"CHROMA_STATIC","param":{"color":3153936}}` {
			t.Fatalf("%s got %s", d, b)
		}
	}
	m.Close()
	if del := rec.match("DELETE", "/sess"); len(del) != 1 {
		t.Fatal("Close didn't end the Chroma session")
	}
	checkNoLeaks(t)
}

func TestChromaRefusesRemoteSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"sessionid":1,"uri":"http://192.168.1.20:5555/chromasdk"}`))
	}))
	defer srv.Close()
	host, port := splitHostPort(t, srv.URL)
	ch := newChroma(Config{Host: host, Port: port})
	defer ch.Close()
	if err := ch.Capture(context.Background()); err == nil {
		t.Fatal("followed a session address off this PC")
	}
}

func TestIdentify(t *testing.T) {
	rec := &recorder{}
	srv := fakeWLED(rec)
	defer srv.Close()
	host, port := splitHostPort(t, srv.URL)
	// Disabled and the game offline: Test still shows, then hands back.
	m, _ := newTestManager(t, false, nil, Config{Kind: "wled", Host: host, Port: port})
	id := m.Status().Outputs[0].ID
	if err := m.Test(context.Background(), id, "identify"); err != nil {
		t.Fatal(err)
	}
	if err := m.Test(context.Background(), id, "rainbow"); err == nil {
		t.Fatal("unknown scene accepted")
	}
	waitFor(t, 5*time.Second, "the hand-back", func() bool {
		posts := rec.match("POST", "/json/state")
		return len(posts) > 5 && jsonOf(t, posts[len(posts)-1].body)["bri"] == 77.0
	})
	first := jsonOf(t, rec.match("POST", "/json/state")[0].body)
	if compact(first["seg"]) != `[{"col":[[255,255,255]],"fx":0,"id":0},{"col":[[255,255,255]],"fx":0,"id":1}]` {
		t.Fatalf("identify color %s", compact(first))
	}
	m.Close()
	checkNoLeaks(t)
}
