package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"spoolup/internal/cargo"
)

type fakeBackend struct {
	proposals []string
	notes     []string
}

func (f *fakeBackend) CargoView() *cargo.View {
	return &cargo.View{
		Run: &cargo.RunView{ID: "R1", State: "open", Earned: 41500,
			Contracts: []cargo.ContractView{{ID: "C1", Tag: "A", Title: "Kestrel Freight - Medical Haul", State: "paid", Pay: 41500, Paid: 41500}},
			Lines:     []cargo.LineView{{ID: "L1", Tag: "A", SCU: 32, Pay: 41500, T: map[string]string{"scu": "logged"}}},
			Journal:   []cargo.JournalEntry{{Text: "ACCEPT A"}, {Text: "PAID A 41500"}}},
		Plan:  &cargo.PlanView{Rev: 1, OK: true, Pay: 41500, PerHour: 90000, Slack: map[string]float64{"A": 600}},
		Now:   cargo.NowView{Phase: "route", Place: "Baijini Point", PlaceCode: "BJP", Next: "GrimHEX", QT: "travel"},
		Fleet: cargo.FleetView{Ships: []cargo.ShipView{{ID: "S1", Name: "Cutlass Black", Cap: 46}}},
	}
}
func (f *fakeBackend) CheckOffer(o cargo.Offer) (cargo.OfferResult, error) {
	return cargo.OfferResult{Verdict: "TAKE", PerHour: 90000, PerHourWith: 95000, DPerHour: 5000, Offer: o}, nil
}
func (f *fakeBackend) Recover(cargo.Assume) ([]cargo.RecoveryOption, error) {
	return []cargo.RecoveryOption{{ID: "keep", Pay: 1000}}, nil
}
func (f *fakeBackend) Legs(from, to, class string) (cargo.LegEstimate, error) {
	return cargo.LegEstimate{Sec: 300, Tag: "est"}, nil
}
func (f *fakeBackend) EvaluateOrder(tags []string) (map[string]any, []cargo.PinEvent, error) {
	return map[string]any{"time": 100.0}, []cargo.PinEvent{{Line: "L1"}}, nil
}
func (f *fakeBackend) Propose(kind, summary string, data any) (string, error) {
	f.proposals = append(f.proposals, kind+":"+summary)
	return "P" + strconv.Itoa(len(f.proposals)), nil
}
func (f *fakeBackend) Note(text, about string) (string, error) {
	f.notes = append(f.notes, text)
	return "N1", nil
}
func (f *fakeBackend) StateJSON() []byte {
	return []byte(`{"link":{"game":"ingame"},"me":{"name":"Mock_Citizen","uec":1284350,"loc":{"path":["Stanton","ArcCorp"]},"hp":1},
"ship":{"name":"Drake Cutlass Black","q":{"state":"travel","dest":"GrimHEX","eta":12}},"cargo":{"on":true,"now":{"phase":"route","place":"BJP"}}}`)
}

func server(b Backend, sw Switches, on bool) *Server {
	return New(Options{Version: "test", Tools: CargoTools(b), Resources: CargoResources(b), Prompts: CargoPrompts(),
		Switches: func() Switches { return sw }, Enabled: func() bool { return on }, Instructions: Instructions})
}

func call(t *testing.T, s *Server, method string, params any) map[string]any {
	t.Helper()
	p, _ := json.Marshal(params)
	msg, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": json.RawMessage(p)})
	out := s.Handle(context.Background(), msg)
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatalf("%s: %s", method, out)
	}
	return m
}

func toolResult(t *testing.T, s *Server, name string, args any) (map[string]any, string) {
	t.Helper()
	m := call(t, s, "tools/call", map[string]any{"name": name, "arguments": args})
	res, _ := m["result"].(map[string]any)
	if res == nil {
		t.Fatalf("%s: %v", name, m)
	}
	text := res["content"].([]any)[0].(map[string]any)["text"].(string)
	return res, text
}

var allOn = Switches{Run: true, Location: true, Wallet: true, Player: true, Propose: true}

// The tool list is fixed: exactly these, and nothing that acts.
func TestToolListIsExact(t *testing.T) {
	s := server(&fakeBackend{}, allOn, true)
	got := s.ToolNames()
	want := append([]string(nil), ToolList...)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("tools %v\nwant %v", got, want)
	}
	forbidden := map[string]bool{"act": true, "press": true, "accept": true, "track": true, "buy": true, "sell": true, "transfer": true,
		"fly": true, "trigger": true, "key": true, "keys": true, "bind": true, "send": true, "dispatch": true, "tap": true, "hold": true}
	for _, n := range got {
		for _, word := range strings.FieldsFunc(n, func(r rune) bool { return r == '.' || r == '_' }) {
			if forbidden[word] {
				t.Errorf("tool %q sounds like it acts", n)
			}
		}
	}
	m := call(t, s, "tools/list", nil)
	if n := len(m["result"].(map[string]any)["tools"].([]any)); n != len(ToolList) {
		t.Errorf("tools/list: %d", n)
	}
}

// What the tools are given can't press anything: no method of Backend is
// named for it, and nothing internal/mcp imports reaches the press path.
func TestNoToolReachesThePressPath(t *testing.T) {
	bt := reflect.TypeOf((*Backend)(nil)).Elem()
	bad := regexp.MustCompile(`(?i)press|act$|^act|trigger|key|dispatch|release|hold|send|accept|buy|sell|fly`)
	for i := 0; i < bt.NumMethod(); i++ {
		if bad.MatchString(bt.Method(i).Name) {
			t.Errorf("Backend.%s", bt.Method(i).Name)
		}
	}
	forbidden := map[string]bool{"spoolup/internal/dispatch": true, "spoolup/internal/keys": true, "spoolup/internal/hub": true,
		"spoolup/internal/app": true, "spoolup/internal/telemetry": true, "spoolup/internal/wsclient": true, "spoolup/internal/sdplugin": true}
	seen := map[string]bool{}
	var walk func(pkg, chain string)
	walk = func(pkg, chain string) {
		if seen[pkg] {
			return
		}
		seen[pkg] = true
		if forbidden[pkg] {
			t.Errorf("internal/mcp reaches %s (%s)", pkg, chain)
			return
		}
		dir := filepath.Join("..", "..", strings.TrimPrefix(pkg, "spoolup/"))
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			af, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, im := range af.Imports {
				p, _ := strconv.Unquote(im.Path.Value)
				if strings.HasPrefix(p, "spoolup/") {
					walk(p, chain+" → "+p)
				}
			}
		}
	}
	walk("spoolup/internal/mcp", "mcp")
	if !seen["spoolup/internal/cargo"] || !seen["spoolup/internal/store"] {
		t.Fatal("the walk didn't follow imports")
	}
}

func TestSwitches(t *testing.T) {
	b := &fakeBackend{}
	// Wallet, player and location off; propose off.
	s := server(b, Switches{Run: true}, true)
	m := call(t, s, "tools/list", nil)
	for _, tl := range m["result"].(map[string]any)["tools"].([]any) {
		if strings.Contains(tl.(map[string]any)["name"].(string), "propose") || strings.Contains(tl.(map[string]any)["name"].(string), "note") {
			t.Errorf("propose tool listed with Propose off: %v", tl.(map[string]any)["name"])
		}
	}
	if m := call(t, s, "tools/call", map[string]any{"name": "cargo.add_note", "arguments": map[string]any{"text": "x"}}); m["error"] == nil || len(b.notes) != 0 {
		t.Error("a propose tool ran with Propose off")
	}
	_, text := toolResult(t, s, "cargo.get_run", nil)
	if strings.Contains(text, "41500") || strings.Contains(text, `"pay"`) || strings.Contains(text, "PAID") {
		t.Errorf("wallet off, run has money: %s", text)
	}
	_, text = toolResult(t, s, "cargo.get_now", nil)
	if strings.Contains(text, "Baijini") || strings.Contains(text, `"qt"`) || !strings.Contains(text, "GrimHEX") {
		t.Errorf("location off, now: %s", text)
	}
	_, text = toolResult(t, s, "spoolup.get_state", nil)
	for _, gone := range []string{"Mock_Citizen", "1284350", "ArcCorp", `"dest"`, `"link"`, `"place"`} {
		if strings.Contains(text, gone) {
			t.Errorf("state shows %s: %s", gone, text)
		}
	}
	if !strings.Contains(text, `"hp"`) || !strings.Contains(text, `"phase"`) {
		t.Errorf("state lost what is allowed: %s", text)
	}
	_, text = toolResult(t, s, "cargo.check_offer", map[string]any{"offer": map[string]any{"scu": 4, "from": "A", "to": "B", "pay": 9000}})
	if !strings.Contains(text, "TAKE") || strings.Contains(text, "per_hour") {
		t.Errorf("offer without wallet: %s", text)
	}
	// Everything on.
	s = server(b, allOn, true)
	_, text = toolResult(t, s, "spoolup.get_state", nil)
	if !strings.Contains(text, "Mock_Citizen") || !strings.Contains(text, "1284350") {
		t.Errorf("all on: %s", text)
	}
	res, _ := toolResult(t, s, "cargo.propose_plan", map[string]any{"order": []string{"a"}})
	if res["isError"] == true || len(b.proposals) != 1 || !strings.HasPrefix(b.proposals[0], "plan:PLAN A") {
		t.Errorf("proposal %v %v", res, b.proposals)
	}
	if _, text := toolResult(t, s, "cargo.add_note", map[string]any{"text": "BJP elevator slow"}); !strings.Contains(text, "N1") {
		t.Error(text)
	}
	// Resources and prompts.
	m = call(t, s, "resources/read", map[string]any{"uri": "cargo://glossary"})
	if !strings.Contains(m["result"].(map[string]any)["contents"].([]any)[0].(map[string]any)["text"].(string), "told") {
		t.Errorf("glossary %v", m)
	}
	m = call(t, s, "prompts/get", map[string]any{"name": "plan-session", "arguments": map[string]string{"hours": "2"}})
	if !strings.Contains(string(mustJSON(m)), "2 hours") {
		t.Errorf("prompt %v", m)
	}
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func TestOffAndProtocolErrors(t *testing.T) {
	s := server(&fakeBackend{}, allOn, false)
	if m := call(t, s, "tools/list", nil); m["error"].(map[string]any)["code"].(float64) != codeOff {
		t.Errorf("off: %v", m)
	}
	s = server(&fakeBackend{}, allOn, true)
	m := call(t, s, "initialize", map[string]any{"protocolVersion": "2025-03-26"})
	if r := m["result"].(map[string]any); r["protocolVersion"] != "2025-03-26" || r["serverInfo"].(map[string]any)["name"] != "SpoolUp" {
		t.Errorf("initialize %v", m)
	}
	if m := call(t, s, "initialize", map[string]any{"protocolVersion": "1999-01-01"}); m["result"].(map[string]any)["protocolVersion"] != ProtocolVersion {
		t.Errorf("unknown version: %v", m)
	}
	if m := call(t, s, "nope/nope", nil); m["error"].(map[string]any)["code"].(float64) != codeMethod {
		t.Errorf("unknown method %v", m)
	}
	if out := s.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); out != nil {
		t.Errorf("a notification was answered: %s", out)
	}
	if out := s.Handle(context.Background(), []byte(`{not json`)); !bytes.Contains(out, []byte("-32700")) {
		t.Errorf("parse error: %s", out)
	}
	if m := call(t, s, "tools/call", map[string]any{"name": "act", "arguments": map[string]any{"id": "v_eject"}}); m["error"] == nil {
		t.Error("an undefined tool ran")
	}
}

func TestHTTPAndBridge(t *testing.T) {
	s := server(&fakeBackend{}, allOn, true)
	auth := func(r *http.Request) (int, string) {
		if r.Header.Get("Authorization") != "Bearer good" {
			return http.StatusUnauthorized, "token"
		}
		return 0, ""
	}
	ts := httptest.NewServer(s.HTTP(auth))
	defer ts.Close()
	post := func(body, tok, origin, sid string) *http.Response {
		req, _ := http.NewRequest(http.MethodPost, ts.URL, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if sid != "" {
			req.Header.Set("Mcp-Session-Id", sid)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`
	if r := post(init, "bad", "", ""); r.StatusCode != http.StatusUnauthorized {
		t.Errorf("bad token: %d", r.StatusCode)
	}
	if r := post(init, "good", "https://evil.example", ""); r.StatusCode != http.StatusForbidden {
		t.Errorf("foreign origin: %d", r.StatusCode)
	}
	r := post(init, "good", "http://localhost:8765", "")
	sid := r.Header.Get("Mcp-Session-Id")
	if r.StatusCode != http.StatusOK || sid == "" {
		t.Fatalf("initialize: %d %q", r.StatusCode, sid)
	}
	if r := post(`{"jsonrpc":"2.0","method":"notifications/initialized"}`, "good", "", sid); r.StatusCode != http.StatusAccepted {
		t.Errorf("notification: %d", r.StatusCode)
	}
	if r := post(`{"jsonrpc":"2.0","id":2,"method":"ping"}`, "good", "", "nosuch"); r.StatusCode != http.StatusNotFound {
		t.Errorf("unknown session: %d", r.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodGet, ts.URL, nil)
	req.Header.Set("Authorization", "Bearer good")
	if r, _ := http.DefaultClient.Do(req); r.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", r.StatusCode)
	}

	// The stdio bridge, through the same endpoint.
	in := strings.NewReader(init + "\n" + `{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"cargo.get_now"}}` + "\n")
	var out bytes.Buffer
	if err := Bridge(context.Background(), in, &out, ts.URL, "good", nil); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "protocolVersion") || !strings.Contains(lines[1], "route") {
		t.Fatalf("bridge out %q", out.String())
	}
	// Core gone: requests get an error answer, notifications nothing.
	out.Reset()
	_ = Bridge(context.Background(), strings.NewReader(`{"jsonrpc":"2.0","id":9,"method":"ping"}`+"\n"), &out, "http://127.0.0.1:1/mcp", "good", nil)
	if !strings.Contains(out.String(), `"id":9`) || !strings.Contains(out.String(), "isn't running") {
		t.Errorf("core down: %s", out.String())
	}
	_ = os.Stdout
}
