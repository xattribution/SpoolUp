package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

type logBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuf) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *logBuf) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

type core struct {
	t    *testing.T
	a    *App
	base string
	addr string
	log  *logBuf
	done chan error
}

// startCore runs the whole core with a simulated game, as --demo does, on a
// free loopback port with a fresh data folder.
func startCore(t *testing.T, scenario string) *core { return startCoreWith(t, scenario, nil) }

// startCoreWith is startCore with options changed by more.
func startCoreWith(t *testing.T, scenario string, more func(*Options)) *core {
	t.Helper()
	lb := &logBuf{}
	o := Options{Port: -1, Listen: "127.0.0.1", DataDir: t.TempDir(), Demo: scenario,
		NoDiscovery: true, NoWindow: true, NoGameFiles: true, NoUpdateCheck: true, Log: lb}
	if more != nil {
		more(&o)
	}
	a, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	c := &core{t: t, a: a, addr: a.ln.Addr().String(), log: lb, done: make(chan error, 1)}
	c.base = "http://" + c.addr
	ctx, cancel := context.WithCancel(context.Background())
	go func() { c.done <- a.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-c.done:
		case <-time.After(5 * time.Second):
			t.Error("the core didn't stop")
		}
		if t.Failed() {
			t.Logf("core log:\n%s", lb.String())
		}
	})
	return c
}

func (c *core) do(method, path string, body any, hdr map[string]string) (int, map[string]any) {
	c.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, r)
	if body != nil || method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		if k == "Host" {
			req.Host = v
		} else {
			req.Header.Set(k, v)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m
}

func (c *core) status() map[string]any {
	c.t.Helper()
	code, m := c.do(http.MethodGet, "/api/bridge/status", nil, nil)
	if code != http.StatusOK {
		c.t.Fatalf("status: %d %v", code, m)
	}
	return m
}

func dig(m any, path string) any {
	for _, k := range strings.Split(path, ".") {
		mm, ok := m.(map[string]any)
		if !ok {
			return nil
		}
		m = mm[k]
	}
	return m
}

func (c *core) waitStatus(what string, pred func(m map[string]any) bool) map[string]any {
	c.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if m := c.status(); pred(m) {
			return m
		}
		time.Sleep(50 * time.Millisecond)
	}
	c.t.Fatalf("status never showed %s: %v", what, c.status())
	return nil
}

func (c *core) pair(name string) (token, id string) {
	c.t.Helper()
	st := c.status()
	u, _ := url.Parse(dig(st, "pair.url").(string))
	code, m := c.do(http.MethodPost, "/api/pair", map[string]string{"code": u.Query().Get("pair"), "name": name, "kind": "deck"}, nil)
	if code != http.StatusOK || m["token"] == nil {
		c.t.Fatalf("pairing with the code: %d %v", code, m)
	}
	return m["token"].(string), dig(m, "device.id").(string)
}

func (c *core) connect(token string) *wsClient {
	c.t.Helper()
	ws, err := dialWS(c.t, c.addr, "/ws?k="+url.QueryEscape(token), c.base)
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(ws.close)
	return ws
}

func isT(t string) func(map[string]any) bool {
	return func(m map[string]any) bool { return m["t"] == t }
}

func TestEndToEnd(t *testing.T) {
	c := startCore(t, "combat")

	// the probe, before any pairing
	code, m := c.do(http.MethodGet, "/api/pair?request=probe", nil, nil)
	if code != 200 || m["core"] != Version || dig(m, "pc.id") == "" {
		t.Fatalf("probe: %d %v", code, m)
	}
	c.waitStatus("live telemetry", func(m map[string]any) bool {
		return dig(m, "telemetry.state") == "live" && dig(m, "telemetry.triggerable").(float64) > 0
	})

	// pairing: a wrong code, then the QR code's
	if code, _ := c.do(http.MethodPost, "/api/pair", map[string]string{"code": "nope", "name": "x"}, nil); code != http.StatusForbidden {
		t.Fatalf("wrong code: %d", code)
	}
	token, devID := c.pair("Test Tablet")
	if code, _ := c.do(http.MethodGet, "/api/pair?check=1", nil, map[string]string{"Authorization": "Bearer " + token}); code != 200 {
		t.Fatalf("check with a good token: %d", code)
	}
	if code, _ := c.do(http.MethodGet, "/api/pair?check=1", nil, map[string]string{"Authorization": "Bearer wrong"}); code != 401 {
		t.Fatalf("check with a bad token: %d", code)
	}
	if _, err := dialWS(t, c.addr, "/ws?k=wrong", ""); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("a bad token opened a socket: %v", err)
	}

	// hello → hello, catalog, snap
	ws := c.connect(token)
	ws.send(map[string]any{"t": "hello", "kind": "deck", "name": "Test Tablet", "v": 3, "catalog": true})
	h := ws.waitFor("hello", 3*time.Second, isT("hello"))
	if h["v"] != 3.0 || dig(h, "device.id") != devID || dig(h, "device.name") != "Test Tablet" {
		t.Fatalf("hello: %v", h)
	}
	cat := ws.waitFor("catalog", 3*time.Second, isT("catalog"))
	if acts, _ := cat["actions"].([]any); len(acts) < 200 || cat["rev"] == "" || cat["stations"] == nil {
		t.Fatalf("catalog: %d actions, rev %v", len(acts), cat["rev"])
	}
	snap := ws.waitFor("snap", 3*time.Second, isT("snap"))
	if dig(snap, "s.link.telemetry") != "live" || dig(snap, "s.link.actions") != true || dig(snap, "s.me.role") != "pilot" ||
		dig(snap, "s.ship.gear") != "up" || snap["alerts"] == nil {
		t.Fatalf("snap: %v", snap)
	}

	// patches flow as the scenario runs
	ws.waitFor("a speed patch", 3*time.Second, func(m map[string]any) bool {
		return m["t"] == "p" && dig(m, "d") != nil && m["d"].(map[string]any)["ship.speed"] != nil
	})

	// heartbeat echo
	ws.send(map[string]any{"t": "hb", "n": 7})
	ws.waitFor("hb echo", 2*time.Second, func(m map[string]any) bool { return m["t"] == "hb" && m["n"] == 7.0 })

	// the game path: the gear goes down
	ws.send(map[string]any{"t": "act", "id": "v_toggle_landing_system", "ph": "tap", "n": 1})
	ack := ws.waitFor("ack 1", 3*time.Second, func(m map[string]any) bool { return m["t"] == "ack" && m["n"] == 1.0 })
	if ack["ok"] != true || ack["via"] != "game" {
		t.Fatalf("gear ack: %v", ack)
	}
	gearPatch := func(v string) func(map[string]any) bool {
		return func(m map[string]any) bool {
			d, _ := m["d"].(map[string]any)
			return m["t"] == "p" && d["ship.gear"] == v
		}
	}
	ws.waitFor("gear lowering", 2*time.Second, gearPatch("lowering"))
	ws.waitFor("gear down", 8*time.Second, gearPatch("down"))

	// the keys path: countermeasures aren't triggerable, so the default key
	before := len(c.a.Recorder().Log())
	ws.send(map[string]any{"t": "act", "id": "v_weapon_countermeasure_decoy_launch", "ph": "tap", "n": 2})
	ack = ws.waitFor("ack 2", 3*time.Second, func(m map[string]any) bool { return m["t"] == "ack" && m["n"] == 2.0 })
	if ack["ok"] != true || ack["via"] != "keys" {
		t.Fatalf("decoy ack: %v", ack)
	}
	if got := c.a.Recorder().Log()[before:]; !reflect.DeepEqual(got, []string{"+h", "-h"}) {
		t.Fatalf("recorded %v, want +h -h", got)
	}
	// refused presses say why
	ws.send(map[string]any{"t": "act", "id": "emote_wave", "ph": "tap", "n": 3})
	ack = ws.waitFor("ack 3", 3*time.Second, func(m map[string]any) bool { return m["t"] == "ack" && m["n"] == 3.0 })
	if ack["ok"] != false || ack["err"] != "inactive" || ack["via"] != "game" {
		t.Fatalf("emote while seated: %v", ack)
	}
	ws.send(map[string]any{"t": "act", "id": "no_such_action", "n": 4})
	ack = ws.waitFor("ack 4", 3*time.Second, func(m map[string]any) bool { return m["t"] == "ack" && m["n"] == 4.0 })
	if ack["ok"] != false || ack["err"] != "unknown" {
		t.Fatalf("unknown action: %v", ack)
	}

	// an assumed toggle flips on a press that reached the game
	ws.send(map[string]any{"t": "act", "id": "v_flightready", "ph": "tap", "n": 5})
	ws.waitFor("assumed flight-ready", 3*time.Second, func(m map[string]any) bool {
		d, _ := m["d"].(map[string]any)
		return m["t"] == "p" && d["assumed.flight-ready"] == true
	})

	// combat: an alert turns on (hits from 3 s, a missile at 13 s)
	al := ws.waitFor("a combat alert", 15*time.Second, func(m map[string]any) bool {
		return m["t"] == "alert" && dig(m, "a.on") == true && (dig(m, "a.key") == "hit" || dig(m, "a.key") == "missile")
	})
	if dig(al, "a.sev") == nil || dig(al, "a.text") == "" || dig(al, "a.at") == nil {
		t.Fatalf("alert: %v", al)
	}

	// a held key comes up when its device goes away
	ws2tok, _ := c.pair("Phone")
	ws2 := c.connect(ws2tok)
	ws2.send(map[string]any{"t": "hello", "kind": "deck", "name": "Phone", "v": 3})
	ws2.waitFor("snap", 3*time.Second, isT("snap"))
	ws2.send(map[string]any{"t": "act", "id": "v_view_look_behind", "ph": "down", "n": 1})
	ack = ws2.waitFor("hold ack", 3*time.Second, isT("ack"))
	if ack["ok"] != true || ack["via"] != "keys" {
		t.Fatalf("hold ack: %v", ack)
	}
	if held := c.a.Recorder().Held(); !reflect.DeepEqual(held, []string{"comma"}) {
		t.Fatalf("held %v", held)
	}
	// view relays to the other device
	ws2.send(map[string]any{"t": "view", "station": "combat"})
	v := ws.waitFor("view", 3*time.Second, isT("view"))
	if v["station"] != "combat" || v["from"] != "Phone" {
		t.Fatalf("view: %v", v)
	}
	ws2.close()
	deadline := time.Now().Add(3 * time.Second)
	for len(c.a.Recorder().Held()) > 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if held := c.a.Recorder().Held(); len(held) != 0 {
		t.Fatalf("a disconnected device's hold stayed down: %v", held)
	}

	// the Bridge: its shape, and only from the PC itself
	st := c.status()
	for _, k := range []string{"core", "pc.id", "pc.name", "port", "urls", "pair.url", "pair.qr", "game.installs", "game.running",
		"telemetry.state", "telemetry.enabledInFile", "telemetry.actionsInFile", "telemetry.hasPassphrase", "telemetry.triggerable",
		"keys.ok", "keys.binds", "keys.custom", "keys.cleared", "keys.focus", "keys.adminMismatch", "keys.dryRun",
		"devices", "pending", "network.public", "network.firewall", "lights.outputs", "settings.language", "settings.discoverable",
		"settings.autostart", "settings.updateCheck", "settings.gameDir", "update.available", "update.version", "log"} {
		if v, ok := lookup(st, k); !ok || v == nil && k != "game.installs" {
			t.Errorf("status has no %s", k)
		}
	}
	if !strings.HasPrefix(dig(st, "pair.qr").(string), "<svg") || dig(st, "keys.dryRun") != true {
		t.Errorf("status: qr %.20v dryRun %v", dig(st, "pair.qr"), dig(st, "keys.dryRun"))
	}
	online := false
	for _, d := range st["devices"].([]any) {
		if dm := d.(map[string]any); dm["id"] == devID {
			online = dm["online"] == true && dm["name"] == "Test Tablet" && dm["lastSeen"].(float64) > 0
		}
	}
	if !online {
		t.Errorf("devices: %v", st["devices"])
	}
	for _, path := range []string{"/api/bridge/status", "/bridge/"} {
		if code, _ := c.do(http.MethodGet, path, nil, map[string]string{"Host": "192.168.1.20:8765"}); code != http.StatusForbidden {
			t.Errorf("%s with a LAN Host: %d, want 403", path, code)
		}
	}
	if code, _ := c.do(http.MethodPost, "/api/bridge/pair/new", nil, map[string]string{"Origin": "http://evil.example"}); code != http.StatusForbidden {
		t.Errorf("a cross-site post: %d", code)
	}
	req, _ := http.NewRequest(http.MethodPost, c.base+"/api/bridge/quit", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "text/plain")
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("a text/plain post: %v %v", resp.StatusCode, err)
	}

	// revoking the device closes its socket with 4401
	if code, m := c.do(http.MethodPost, "/api/bridge/devices/revoke", map[string]string{"id": devID}, nil); code != 200 {
		t.Fatalf("revoke: %d %v", code, m)
	}
	select {
	case <-ws.closed:
	case <-time.After(3 * time.Second):
		t.Fatal("the revoked device's socket stayed open")
	}
	if ws.code() != CloseRevoked {
		t.Fatalf("closed with %d, want 4401", ws.code())
	}
	if code, _ := c.do(http.MethodGet, "/api/pair?check=1", nil, map[string]string{"Authorization": "Bearer " + token}); code != 401 {
		t.Fatalf("a revoked token still checks: %d", code)
	}
}

func lookup(m map[string]any, path string) (any, bool) {
	var v any = m
	for _, k := range strings.Split(path, ".") {
		mm, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		if v, ok = mm[k]; !ok {
			return nil, false
		}
	}
	return v, true
}

func TestApproveOnPC(t *testing.T) {
	c := startCore(t, "idle")
	code, m := c.do(http.MethodPost, "/api/pair", map[string]string{"name": "Pixel 8", "kind": "deck"}, nil)
	if code != 200 || m["request"] == nil || len(m["pin"].(string)) != 4 {
		t.Fatalf("request: %d %v", code, m)
	}
	id := m["request"].(string)
	if _, p := c.do(http.MethodGet, "/api/pair?request="+id, nil, nil); p["state"] != "waiting" {
		t.Fatalf("poll: %v", p)
	}
	st := c.status()
	pending := st["pending"].([]any)
	if len(pending) != 1 || dig(pending[0], "name") != "Pixel 8" || dig(pending[0], "pin") != m["pin"] {
		t.Fatalf("pending: %v", pending)
	}
	if code, _ := c.do(http.MethodPost, "/api/bridge/pair/approve", map[string]string{"id": id}, nil); code != 200 {
		t.Fatalf("approve: %d", code)
	}
	_, p := c.do(http.MethodGet, "/api/pair?request="+id, nil, nil)
	if p["state"] != "ok" || p["token"] == nil || dig(p, "pc.id") == nil {
		t.Fatalf("poll after approve: %v", p)
	}
	ws := c.connect(p["token"].(string))
	ws.send(map[string]any{"t": "hello", "kind": "deck", "name": "Pixel 8", "v": 3, "want": []string{"link"}})
	snap := ws.waitFor("snap", 3*time.Second, isT("snap"))
	if s := snap["s"].(map[string]any); len(s) != 1 || s["link"] == nil {
		t.Fatalf("want [link]: %v", s)
	}
	// deny
	_, m = c.do(http.MethodPost, "/api/pair", map[string]string{"name": "Stranger"}, nil)
	c.do(http.MethodPost, "/api/bridge/pair/deny", map[string]string{"id": m["request"].(string)}, nil)
	if _, p := c.do(http.MethodGet, "/api/pair?request="+m["request"].(string), nil, nil); p["state"] != "denied" {
		t.Fatalf("denied poll: %v", p)
	}
}

func TestStaticAndSSE(t *testing.T) {
	c := startCore(t, "idle")
	for path, want := range map[string]string{"/": "text/html", "/data/actions.json": "application/json", "/js/core/conn.js": "text/javascript"} {
		resp, err := http.Get(c.base + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), want) {
			t.Errorf("%s: %d %s", path, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
	}
	req, _ := http.NewRequest(http.MethodGet, c.base+"/api/bridge/events", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	resp, err := http.DefaultClient.Do(req.WithContext(ctx))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 64<<10)
	n, _ := io.ReadAtLeast(resp.Body, buf, 16)
	if !strings.HasPrefix(string(buf[:n]), "data: {") {
		t.Fatalf("events: %.60q", buf[:n])
	}
}
