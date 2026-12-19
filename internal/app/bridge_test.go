package app

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"spoolup/internal/scfiles"
	"spoolup/internal/state"
)

func TestLightSignal(t *testing.T) {
	ingame := state.Link{Game: "ingame", Telemetry: "live"}
	for _, c := range []struct {
		name   string
		link   state.Link
		view   lightView
		sev    string
		alerts []string
		want   LightSignal
	}{
		{"offline", state.Link{Game: "offline"}, lightView{}, "", nil, LightSignal{Context: "offline", Shields: -1}},
		{"menus", state.Link{Game: "frontend"}, lightView{}, "", nil, LightSignal{Context: "idle", Shields: -1}},
		{"keys only", state.Link{Game: "ingame", Telemetry: "disabled"}, lightView{}, "", nil, LightSignal{Context: "idle", Shields: -1}},
		{"on foot", ingame, lightView{meKnown: true}, "", nil, LightSignal{Context: "onfoot", Shields: -1}},
		{"armistice", ingame, lightView{meKnown: true, armistice: true}, "info", nil, LightSignal{Severity: "info", Context: "armistice", Shields: -1}},
		{"flight", ingame, lightView{meKnown: true, seated: true, inShip: true, shieldsKnown: true, shields: 0.8}, "", nil,
			LightSignal{Context: "flight", Shields: 0.8}},
		{"quantum", ingame, lightView{meKnown: true, seated: true, inShip: true, quantum: true}, "", nil, LightSignal{Context: "quantum", Shields: -1}},
		{"hit", ingame, lightView{meKnown: true, inShip: true}, "caution", []string{"hit"}, LightSignal{Severity: "caution", Context: "combat", Hit: true, Shields: -1}},
		{"missile lamp", ingame, lightView{meKnown: true, inShip: true, annMissile: true}, "", nil, LightSignal{Context: "combat", Shields: -1}},
		{"warning alert", ingame, lightView{meKnown: true, inShip: true}, "warning", []string{"fuel-low"}, LightSignal{Severity: "warning", Context: "combat", Shields: -1}},
		{"dead beats combat", ingame, lightView{meKnown: true, dead: true}, "critical", []string{"dead"}, LightSignal{Severity: "critical", Context: "dead", Shields: -1}},
	} {
		if got := lightSignal(c.link, c.view, c.sev, c.alerts); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// recLights records what the core tells the lights.
type recLights struct {
	noLights
	ch chan LightSignal
}

func (r *recLights) Apply(s LightSignal) {
	select {
	case r.ch <- s:
	default:
	}
}

func TestLightsFollowTheGame(t *testing.T) {
	rec := &recLights{ch: make(chan LightSignal, 256)}
	a, err := New(Options{Port: -1, Listen: "127.0.0.1", DataDir: t.TempDir(), Demo: "combat",
		NoDiscovery: true, NoWindow: true, NoGameFiles: true, NoUpdateCheck: true, Log: io.Discard, Lights: rec})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	stop := make(chan struct{})
	go func() { done <- a.Run(ctxUntil(stop)) }()
	defer func() { close(stop); <-done }()
	seen := map[string]bool{}
	deadline := time.After(15 * time.Second)
	for !(seen["flight"] || seen["combat"]) {
		select {
		case s := <-rec.ch:
			seen[s.Context] = true
		case <-deadline:
			t.Fatalf("the lights never heard of the flight: %v", seen)
		}
	}
}

// TestDemoLeavesGameFilesAlone: without a game folder chosen in Settings, the
// demo refuses the routes that write into the game's folder, because it
// would otherwise change the real install it finds.
func TestDemoLeavesGameFilesAlone(t *testing.T) {
	c := startCore(t, "idle")
	// as if the demo had found the player's real install
	dir := t.TempDir()
	cfg := filepath.Join(dir, "user.cfg")
	if err := os.WriteFile(cfg, []byte("g_language = english\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	in := scfiles.Install{Channel: "LIVE", Dir: dir}
	c.a.game.mu.Lock()
	c.a.game.installs, c.a.game.active = []scfiles.Install{in}, &in
	c.a.game.mu.Unlock()
	for _, p := range []string{"telemetry/enable", "telemetry/disable", "profile/install", "profile/remove"} {
		if code, m := c.do(http.MethodPost, "/api/bridge/"+p, map[string]any{}, nil); code != http.StatusConflict {
			t.Errorf("%s: %d %v, want 409", p, code, m)
		}
	}
	if b, _ := os.ReadFile(cfg); string(b) != "g_language = english\r\n" {
		t.Errorf("user.cfg changed: %q", b)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("files written next to user.cfg: %d entries", len(left))
	}
}

// TestClientChurn: devices coming and going leave nothing behind.
func TestClientChurn(t *testing.T) {
	c := startCore(t, "idle")
	token, _ := c.pair("Churn")
	settle := func() int {
		var n int
		for i := 0; i < 50; i++ {
			runtime.GC()
			n = runtime.NumGoroutine()
			time.Sleep(20 * time.Millisecond)
		}
		return n
	}
	// one round first, so lazily started goroutines (the HTTP client's,
	// the store's timer) are part of the baseline
	ws := c.connect(token)
	ws.send(map[string]any{"t": "hello", "kind": "deck", "name": "Churn", "v": 3})
	ws.waitFor("snap", 3*time.Second, isT("snap"))
	ws.close()
	base := settle()
	for i := 0; i < 500; i++ {
		ws, err := dialWS(t, c.addr, "/ws?k="+url.QueryEscape(token), c.base)
		if err != nil {
			t.Fatalf("client %d: %v", i, err)
		}
		if i%2 == 0 {
			ws.send(map[string]any{"t": "hello", "kind": "deck", "name": "Churn", "v": 3})
			ws.waitFor("snap", 3*time.Second, isT("snap"))
			ws.send(map[string]any{"t": "act", "id": "v_view_look_behind", "ph": "down", "n": 1})
		}
		ws.close()
	}
	deadline := time.Now().Add(10 * time.Second)
	var now int
	for {
		now = settle()
		if now <= base+5 || time.Now().After(deadline) {
			break
		}
	}
	if now > base+5 {
		buf := make([]byte, 1<<20)
		n := runtime.Stack(buf, true)
		t.Fatalf("goroutines: %d before, %d after 500 clients\n%s", base, now, buf[:n])
	}
	c.a.sessMu.Lock()
	left := len(c.a.sessions)
	c.a.sessMu.Unlock()
	if left != 0 || c.a.hub.Len() != 0 {
		t.Fatalf("%d sessions, %d hub clients left", left, c.a.hub.Len())
	}
	if held := c.a.Recorder().Held(); len(held) != 0 {
		t.Fatalf("keys left down: %v", held)
	}
}

func TestBridgeErrorsAreSentences(t *testing.T) {
	c := startCore(t, "idle")
	check := func(name string, code, want int, m map[string]any) {
		t.Helper()
		msg, _ := m["error"].(string)
		if code != want || len(msg) < 8 || !strings.HasSuffix(msg, ".") || strings.ToUpper(msg[:1]) != msg[:1] {
			t.Errorf("%s: %d %q, want %d and a sentence", name, code, msg, want)
		}
	}
	code, m := c.do(http.MethodPost, "/api/bridge/no/such", map[string]any{}, nil)
	check("unknown route", code, 404, m)
	code, m = c.do(http.MethodGet, "/api/nothing", nil, nil)
	check("unknown api", code, 404, m)
	code, m = c.do(http.MethodPost, "/api/bridge/devices/revoke", map[string]string{"id": "nope"}, nil)
	check("revoke unknown", code, 404, m)
	code, m = c.do(http.MethodPost, "/api/bridge/settings", map[string]string{"pcName": strings.Repeat("x", 41)}, nil)
	check("long PC name", code, 400, m)
	code, m = c.do(http.MethodPost, "/api/bridge/settings", map[string]string{"language": "tlh"}, nil)
	check("language", code, 400, m)
	code, m = c.do(http.MethodPost, "/api/bridge/settings", map[string]string{"gameDir": t.TempDir()}, nil)
	check("not a game folder", code, 400, m)
	code, m = c.do(http.MethodPost, "/api/bridge/telemetry/enable", map[string]string{"channel": "PTU"}, nil)
	check("no install", code, 404, m)
	code, m = c.do(http.MethodPost, "/api/bridge/lights/test", map[string]string{"id": "x"}, nil)
	check("no lights", code, 502, m)
	code, m = c.do(http.MethodPost, "/api/bridge/lights/save", map[string]string{"kind": "lava-lamp"}, nil)
	check("lights kind", code, 400, m)

	big := bytes.Repeat([]byte("x"), maxBody+10)
	req, _ := http.NewRequest(http.MethodPost, c.base+"/api/bridge/settings", bytes.NewReader(append(append([]byte(`{"pcName":"`), big...), '"', '}')))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("a huge body: %d", resp.StatusCode)
	}
	// a cross-site GET of the status (a page reading the pairing QR code)
	code, _ = c.do(http.MethodGet, "/api/bridge/status", nil, map[string]string{"Origin": "http://evil.example"})
	if code != http.StatusForbidden {
		t.Errorf("a cross-site status read: %d", code)
	}
	// settings round trip
	if code, m := c.do(http.MethodPost, "/api/bridge/settings", map[string]any{"pcName": "Test Rig", "language": "de", "updateCheck": false}, nil); code != 200 {
		t.Fatalf("settings: %d %v", code, m)
	}
	st := c.status()
	if dig(st, "pc.name") != "Test Rig" || dig(st, "settings.pcName") != "Test Rig" || dig(st, "settings.language") != "de" || dig(st, "settings.updateCheck") != false {
		t.Errorf("settings didn't stick: %v %v", st["pc"], st["settings"])
	}
	for _, k := range []string{"telemetry.supported", "network.name", "keys.needProfile", "keys.profileInstalled", "update.url", "update.notes", "lights.mode"} {
		if _, ok := lookup(st, k); !ok {
			t.Errorf("status has no %s", k)
		}
	}
	if q := dig(st, "pair.qr").(string); !strings.Contains(q, `viewBox="0 0 `) || strings.Contains(q, "M4 4") {
		t.Errorf("the QR code should have no quiet zone: %.80s", q)
	}
}

// fakeInstall makes a synthetic Star Citizen folder: never the real game.
func fakeInstall(t *testing.T, actionmaps string) (root, live string) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "StarCitizen")
	live = filepath.Join(root, "LIVE")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(live, "USER", "Client", "0", "Profiles", "default"), 0o755))
	must(os.WriteFile(filepath.Join(live, "build_manifest.id"), []byte(`{"Data":{"Branch":"sc-alpha-4.10.0","RequestedP4ChangeNum":"1"}}`), 0o644))
	if actionmaps != "" {
		must(os.WriteFile(filepath.Join(live, "USER", "Client", "0", "Profiles", "default", "actionmaps.xml"), []byte(actionmaps), 0o644))
	}
	return root, live
}

const fakeActionmaps = `<ActionMaps>
 <ActionProfiles version="1" optionsVersion="2" rebindVersion="2" profileName="default">
  <deviceoptions name="Joystick"/>
  <options type="keyboard" instance="1" Product="Keyboard"/>
  <options type="joystick" instance="1" Product="Stick {0000}"/>
  <modifiers />
  <actionmap name="spaceship_movement">
   <action name="v_toggle_landing_system">
    <rebind input="kb1_g"/>
   </action>
   <action name="v_ifcs_speed_limiter_increment">
    <rebind input="js1_button5"/>
   </action>
  </actionmap>
  <actionmap name="spaceship_defensive">
   <action name="v_shield_reset_level">
    <rebind input="kb1_ "/>
   </action>
  </actionmap>
 </ActionProfiles>
</ActionMaps>
`

func TestGameFolderTelemetryAndProfile(t *testing.T) {
	c := startCore(t, "idle")
	root, live := fakeInstall(t, fakeActionmaps)
	if code, m := c.do(http.MethodPost, "/api/bridge/settings", map[string]string{"gameDir": root}, nil); code != 200 {
		t.Fatalf("gameDir: %d %v", code, m)
	}
	st := c.waitStatus("the fake install", func(m map[string]any) bool {
		in, _ := dig(m, "game.installs").([]any)
		return len(in) == 1 && dig(in[0], "channel") == "LIVE"
	})
	if n, _ := dig(st, "keys.needProfile").(float64); n == 0 || dig(st, "keys.profileInstalled") != false {
		t.Errorf("needProfile %v installed %v", dig(st, "keys.needProfile"), dig(st, "keys.profileInstalled"))
	}
	if dig(st, "keys.cleared").(float64) < 1 {
		t.Errorf("the cleared bind wasn't read: %v", st["keys"])
	}

	// telemetry lines in the fake install's user.cfg, then undone
	if code, m := c.do(http.MethodPost, "/api/bridge/telemetry/enable", map[string]string{"channel": "LIVE"}, nil); code != 200 || m["changed"] != true {
		t.Fatalf("enable: %d %v", code, m)
	}
	cfg, err := os.ReadFile(filepath.Join(live, "user.cfg"))
	if err != nil || !bytes.Contains(bytes.ToLower(cfg), []byte("telemetry")) {
		t.Fatalf("user.cfg: %v %q", err, cfg)
	}
	c.waitStatus("telemetry on in the file", func(m map[string]any) bool { return dig(m, "telemetry.enabledInFile") == true })
	if code, m := c.do(http.MethodPost, "/api/bridge/telemetry/disable", map[string]string{"channel": "LIVE"}, nil); code != 200 {
		t.Fatalf("disable: %d %v", code, m)
	}
	c.waitStatus("telemetry off in the file", func(m map[string]any) bool { return dig(m, "telemetry.enabledInFile") == false })

	// the keybind profile goes to Controls\Mappings and nowhere else
	code, m := c.do(http.MethodPost, "/api/bridge/profile/install", map[string]string{"channel": "LIVE"}, nil)
	if code != 200 || m["added"].(float64) < 1 || m["kept"].(float64) != 3 {
		t.Fatalf("install: %d %v", code, m)
	}
	want := filepath.Join(live, "USER", "Client", "0", "Controls", "Mappings", "SpoolUp-Keyboard.xml")
	if m["path"] != want {
		t.Fatalf("path %v, want %s", m["path"], want)
	}
	xml, err := os.ReadFile(want)
	if err != nil || !bytes.Contains(xml, []byte(`js1_button5`)) || !bytes.Contains(xml, []byte(`profileName="SpoolUp Keyboard"`)) {
		t.Fatalf("profile: %v\n%s", err, xml)
	}
	st = c.waitStatus("profile installed", func(m map[string]any) bool { return dig(m, "keys.profileInstalled") == true })
	before := dig(st, "keys.needProfile").(float64)
	if before == 0 {
		t.Fatal("installing the file alone must not count: the game hasn't loaded it")
	}

	// The player loads it in game: the game writes the binds into actionmaps.xml.
	am := filepath.Join(live, "USER", "Client", "0", "Profiles", "default", "actionmaps.xml")
	if err := os.WriteFile(am, xml, 0o644); err != nil {
		t.Fatal(err)
	}
	c.waitStatus("binds from the loaded profile", func(m map[string]any) bool { return dig(m, "keys.needProfile").(float64) < before })

	if code, m := c.do(http.MethodPost, "/api/bridge/profile/remove", map[string]string{"channel": "LIVE"}, nil); code != 200 {
		t.Fatalf("remove: %d %v", code, m)
	}
	if _, err := os.Stat(want); !os.IsNotExist(err) {
		t.Fatalf("profile still there: %v", err)
	}

	// diagnostics: no home folder, no addresses, no PC name
	diag := c.a.Diagnostics()
	home, _ := os.UserHomeDir()
	if strings.Contains(strings.ToLower(diag), strings.ToLower(home)) || ipv4Re.MatchString(strings.ReplaceAll(diag, "127.0.0.1", "")) {
		t.Errorf("diagnostics leak:\n%s", diag)
	}
	if !strings.Contains(diag, "LIVE 4.10.0") || !strings.Contains(diag, "passphrase found") {
		t.Errorf("diagnostics:\n%s", diag)
	}
}

func TestEmbeddedAssetsLeaveDevFilesOut(t *testing.T) {
	c := startCore(t, "idle")
	for _, p := range []string{"/bridge/dev-server.mjs", "/bridge/dev/qr.json", "/dev-server.mjs", "/js/core/rules.test.mjs"} {
		resp, err := http.Get(c.base + p)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 404 {
			t.Errorf("%s: %d, want 404", p, resp.StatusCode)
		}
	}
	resp, err := http.Get(c.base + "/bridge/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("/bridge/: %d", resp.StatusCode)
	}
}

func ctxUntil(stop <-chan struct{}) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-stop; cancel() }()
	return ctx
}

func TestTelemetrySupported(t *testing.T) {
	for _, c := range []struct {
		v    string
		want string
	}{{"4.10.3", "false"}, {"5.0.1", "true"}, {"", "nil"}} {
		got := "nil"
		if p := telemetrySupported(c.v, 0, 0); p != nil {
			got = map[bool]string{true: "true", false: "false"}[*p]
		}
		if got != c.want {
			t.Errorf("%q: %s, want %s", c.v, got, c.want)
		}
	}
	if p := telemetrySupported("4.10", 0, 12); p == nil || !*p {
		t.Error("a game that listed actions has telemetry")
	}
}

func TestRedact(t *testing.T) {
	c := startCore(t, "idle")
	home, _ := os.UserHomeDir()
	in := "18:41:42 info a device at 192.168.1.20 and fe80::1c2b:3a4d%12 and 2001:db8:0:0:1:0:0:1; " + home + `\Games\x; loopback 127.0.0.1`
	out := c.a.redact(in)
	for _, bad := range []string{"192.168.1.20", "fe80::", "2001:db8", home} {
		if strings.Contains(out, bad) {
			t.Errorf("%q left in %q", bad, out)
		}
	}
	for _, keep := range []string{"18:41:42", `~\Games\x`, "127.0.0.1"} {
		if !strings.Contains(out, keep) {
			t.Errorf("%q lost from %q", keep, out)
		}
	}
	if got := scrubSecrets("GET /ws?k=abc123&x=1 Bearer tok/en http://h/?pair=xyz"); strings.Contains(got, "abc123") || strings.Contains(got, "tok/en") || strings.Contains(got, "xyz") {
		t.Errorf("secrets left: %q", got)
	}
}
