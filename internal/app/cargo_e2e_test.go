package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spoolup/internal/mockgame"
	"spoolup/internal/store"
)

// The core with the simulated hauling run, six times faster than real time:
// contracts come in from Game.log and telemetry, the plan follows, stops
// tick, payouts reconcile (one SHORT), the leg book learns; the assistant
// reads it over MCP; a bundle exported from it imports into a fresh store.
func TestCargoHaulEndToEnd(t *testing.T) {
	c := startCoreWith(t, "haul", func(o *Options) { o.demoMock = func(mo *mockgame.Options) { mo.Speed = 6 } })
	t.Cleanup(func() {
		if t.Failed() {
			if v := c.a.cargo.eng.View(); v != nil && v.Run != nil {
				var j []string
				for _, e := range v.Run.Journal {
					j = append(j, e.Text)
				}
				t.Logf("cargo journal: %s", strings.Join(j, " | "))
			}
		}
	})
	token, _ := c.pair("Hauler Tablet")
	ws := c.connect(token)
	ws.send(map[string]any{"t": "hello", "kind": "deck", "name": "Hauler Tablet", "v": 3, "want": []string{"me", "cargo"}})
	snap := ws.waitFor("snap", 3*time.Second, isT("snap"))
	if dig(snap, "s.cargo.on") != true {
		t.Fatalf("cargo root in the snapshot: %v", dig(snap, "s.cargo"))
	}
	ws.waitFor("cargo.fleet", 5*time.Second, isT("cargo.fleet"))

	// A plan with all three contracts, from the state tree's patches.
	ws.waitFor("a plan of three", 15*time.Second, func(m map[string]any) bool {
		d, _ := m["d"].(map[string]any)
		p, _ := d["cargo.plan"].(map[string]any)
		st, _ := p["stops"].([]any)
		return m["t"] == "p" && len(st) >= 3
	})

	// The death at GrimHEX asks; the player answers YES (cargo still aboard).
	ask := ws.waitFor("the aboard question", 25*time.Second, func(m map[string]any) bool {
		d, _ := m["d"].(map[string]any)
		a, _ := d["cargo.ask"].(map[string]any)
		return m["t"] == "p" && a != nil && a["kind"] == "aboard"
	})
	askID := ask["d"].(map[string]any)["cargo.ask"].(map[string]any)["id"]
	ws.send(map[string]any{"t": "cargo", "op": "answer", "ask": askID, "option": "yes", "n": 41})
	if ack := ws.waitFor("cack", 3*time.Second, func(m map[string]any) bool { return m["t"] == "cack" && m["n"] == 41.0 }); ack["ok"] != true {
		t.Fatalf("answer: %v", ack)
	}

	// The run: A paid, B short, C failed, with evidence tags.
	var run map[string]any
	ws.waitFor("B paid short", 20*time.Second, func(m map[string]any) bool {
		if m["t"] != "cargo.run" {
			return false
		}
		run, _ = m["run"].(map[string]any)
		for _, cc := range asList(run["contracts"]) {
			if cc["title"] == "Ardent Supply - Scrap Run" && cc["short"] == true {
				return true
			}
		}
		return false
	})
	byTitle := map[string]map[string]any{}
	for _, cc := range asList(run["contracts"]) {
		byTitle[cc["title"].(string)] = cc
	}
	a := byTitle["Kestrel Freight - Medical Haul"]
	if a["state"] != "paid" || a["short"] == true || dig(a, "t.title") != "seen" {
		t.Errorf("A: %v", a)
	}
	if cc := byTitle["Hollis Courier - Waste Run"]; cc["state"] != "failed" || dig(cc, "t.state") != "logged" {
		t.Errorf("C: %v", cc)
	}
	stops := []string{}
	for _, s := range asList(run["stops"]) {
		stops = append(stops, s["code"].(string))
	}
	if j := strings.Join(stops, ","); !strings.Contains(j, "BJP") || !strings.Contains(j, "GHX") {
		t.Errorf("stops %s", j)
	}
	if st := c.a.cargo.st; st.Count(store.KLeg) < 2 {
		t.Errorf("leg book: %d legs", st.Count(store.KLeg))
	}

	// The player's commands: a told correction, a fleet upload.
	ws.send(map[string]any{"t": "cargo", "op": "pref", "kind": "place", "key": "GrimHEX", "level": "avoid", "n": 42})
	if ack := ws.waitFor("cack 42", 3*time.Second, func(m map[string]any) bool { return m["t"] == "cack" && m["n"] == 42.0 }); ack["ok"] != true {
		t.Fatalf("pref: %v", ack)
	}
	req, _ := http.NewRequest(http.MethodPost, c.base+"/api/cargo/fleet?format=paste", strings.NewReader("C2 Hercules \"Big Sky\"\n"))
	req.Header.Set("Authorization", "Bearer "+token)
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != 200 {
		t.Fatalf("fleet upload: %v %v", resp, err)
	}
	req, _ = http.NewRequest(http.MethodPost, c.base+"/api/cargo/fleet", strings.NewReader("x"))
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("fleet upload without a token: %d", resp.StatusCode)
	}

	// The assistant: off, nothing answers; on, it reads (without wallet).
	mcpPost := func(tok, body string) (int, string, string) {
		req, _ := http.NewRequest(http.MethodPost, c.base+"/mcp", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), resp.Header.Get("Mcp-Session-Id")
	}
	if code, _, _ := mcpPost("whatever", `{"jsonrpc":"2.0","id":1,"method":"ping"}`); code != http.StatusForbidden {
		t.Errorf("assistant off: %d", code)
	}
	if code, m := c.do(http.MethodPost, "/api/bridge/settings", map[string]any{"assistant": map[string]any{"on": true}}, nil); code != 200 {
		t.Fatalf("settings: %d %v", code, m)
	}
	raw, err := os.ReadFile(filepath.Join(c.a.cfg.Dir(), AssistantFile))
	if err != nil {
		t.Fatal(err)
	}
	var af assistantFile
	json.Unmarshal(raw, &af)
	if af.Token == "" || af.Port != c.a.port {
		t.Fatalf("assistant.json %s", raw)
	}
	code, body, sid := mcpPost(af.Token, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	if code != 200 || sid == "" || !strings.Contains(body, "SpoolUp") {
		t.Fatalf("initialize: %d %s", code, body)
	}
	_, body, _ = mcpPost(af.Token, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"cargo.get_run"}}`)
	if !strings.Contains(body, "Kestrel Freight") || strings.Contains(body, "41500") {
		t.Errorf("get_run (wallet off): %.300s", body)
	}
	if code, _, _ := mcpPost("wrong", `{"jsonrpc":"2.0","id":3,"method":"ping"}`); code != http.StatusUnauthorized {
		t.Errorf("wrong token: %d", code)
	}
	// The assistant's token opens nothing else: no WebSocket, so no `act`.
	if _, err := dialWS(t, c.addr, "/ws?k="+af.Token, ""); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("the assistant token opened a socket: %v", err)
	}

	// Export (this PC only), then import into a fresh store: the same run.
	resp, err := http.Get(c.base + "/api/bridge/cargo/export?wallet=1")
	if err != nil || resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("export: %v %v", resp, err)
	}
	bundle, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	fresh, err := store.Open(store.Options{Dir: filepath.Join(t.TempDir(), "data")})
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	rep, err := fresh.Import(bytes.NewReader(bundle), int64(len(bundle)), store.ImportOptions{})
	if err != nil || !rep.Applied {
		t.Fatalf("import: %v %+v", err, rep)
	}
	for _, k := range []string{store.KRun, store.KContract, store.KLine, store.KPayout, store.KLeg} {
		if fresh.Count(k) == 0 || fresh.Count(k) > c.a.cargo.st.Count(k) {
			t.Errorf("%s: %d imported of %d", k, fresh.Count(k), c.a.cargo.st.Count(k))
		}
	}
	// Re-importing the export into the core itself changes nothing new.
	req, _ = http.NewRequest(http.MethodPost, c.base+"/api/bridge/cargo/import?dry=1", bytes.NewReader(bundle))
	req.Header.Set("Content-Type", "application/zip")
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("dry import: %v %v", resp, err)
	}
	var dry store.ImportReport
	json.NewDecoder(resp.Body).Decode(&dry)
	resp.Body.Close()
	if dry.Applied || dry.Skipped == 0 {
		t.Errorf("dry run %+v", dry)
	}
}

func asList(v any) []map[string]any {
	var out []map[string]any
	for _, x := range v.([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}
