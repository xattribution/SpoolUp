package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spoolup/internal/mockgame"
	"spoolup/internal/profile"
	"spoolup/internal/scfiles"
	"spoolup/internal/telemetry"
)

func unspawned(o *Options) {
	o.demoMock = func(m *mockgame.Options) { m.Unspawned = true }
}

func num(v any) float64 { f, _ := v.(float64); return f }

// The game lists no actions until the character is in the world; the core
// asks again when it gets there.
func TestActionListAfterSpawn(t *testing.T) {
	c := startCoreWith(t, "flight", unspawned)
	c.waitStatus("live with no actions yet", func(m map[string]any) bool {
		return dig(m, "telemetry.state") == "live" && num(dig(m, "telemetry.triggerable")) == 0 &&
			dig(m, "telemetry.detail") == "no-actions-yet"
	})
	c.a.MockGame().Spawn()
	c.waitStatus("the actions after spawning", func(m map[string]any) bool {
		return num(dig(m, "telemetry.triggerable")) > 100 && dig(m, "telemetry.detail") == ""
	})
}

// While the list stays empty it is asked for again on a timer, and the
// timer stops once the game lists actions.
func TestActionListRetry(t *testing.T) {
	old := actionListRetry
	actionListRetry = 150 * time.Millisecond
	t.Cleanup(func() { actionListRetry = old })
	c := startCoreWith(t, "flight", unspawned)
	c.waitStatus("live", func(m map[string]any) bool { return dig(m, "telemetry.state") == "live" })
	srv := c.a.MockGame()
	srv.SetListEmpty(true)
	srv.Spawn()
	time.Sleep(700 * time.Millisecond)
	if n := srv.ListCalls(); n < 4 {
		t.Fatalf("the empty list was asked for %d times in 0.7 s", n)
	}
	srv.SetListEmpty(false)
	c.waitStatus("the actions", func(m map[string]any) bool { return num(dig(m, "telemetry.triggerable")) > 100 })
	time.Sleep(300 * time.Millisecond)
	n := srv.ListCalls()
	time.Sleep(700 * time.Millisecond)
	if srv.ListCalls() != n {
		t.Fatalf("still asking once the list came: %d, then %d", n, srv.ListCalls())
	}
}

// A connection's acts are pressed in the order they came: a quick tap's
// release never overtakes its press.
func TestActsInOrder(t *testing.T) {
	c := startCoreWith(t, "idle", func(o *Options) { o.rate = 1 << 20 })
	c.waitStatus("live", func(m map[string]any) bool { return dig(m, "telemetry.state") == "live" })
	token, _ := c.pair("Tablet")
	ws := c.connect(token)
	ws.send(map[string]any{"t": "hello", "kind": "deck", "name": "Tablet", "v": 3})
	ws.waitFor("snap", 3*time.Second, isT("snap"))
	before := len(c.a.Recorder().Log())
	const pairs = 200
	for i := 0; i < pairs; i++ {
		ws.send(map[string]any{"t": "act", "id": "v_view_look_behind", "ph": "down", "n": 2 * i})
		ws.send(map[string]any{"t": "act", "id": "v_view_look_behind", "ph": "up", "n": 2*i + 1})
	}
	acks, ok := 0, 0
	for acks < 2*pairs {
		m := ws.waitFor("acks", 10*time.Second, isT("ack"))
		acks++
		if m["ok"] == true {
			ok++
		}
	}
	got := c.a.Recorder().Log()[before:]
	if len(got) == 0 || len(got)%2 != 0 {
		t.Fatalf("%d key events", len(got))
	}
	for i, e := range got {
		want := "+comma"
		if i%2 == 1 {
			want = "-comma"
		}
		if e != want {
			t.Fatalf("event %d is %s, want %s: %v", i, e, want, got)
		}
	}
	if held := c.a.Recorder().Held(); len(held) != 0 {
		t.Fatalf("left held: %v", held)
	}
	t.Logf("%d presses, %d acks ok", len(got)/2, ok)
}

func TestAlertRulesRunAtMost20ASecond(t *testing.T) {
	c := startCore(t, "combat")
	c.waitStatus("live", func(m map[string]any) bool { return dig(m, "telemetry.state") == "live" })
	before := c.a.alertRate.runs.Load()
	start := time.Now()
	for time.Since(start) < time.Second {
		c.a.evalAlertsSoon()
		time.Sleep(time.Millisecond)
	}
	el := time.Since(start)
	if n := c.a.alertRate.runs.Load() - before; n > int64(el/alertEvery)+3 {
		t.Fatalf("the rules ran %d times in %v", n, el)
	}
}

func TestTelemetryDetail(t *testing.T) {
	none := scfiles.GameLogFacts{Service: scfiles.ServiceNone}
	cases := []struct {
		state       string
		client      telemetry.Status
		facts       scfiles.GameLogFacts
		external    bool
		triggerable int
		paused      bool
		want        string
	}{
		{"disabled", telemetry.Unsupported, none, true, 0, false, "unsupported"},
		{"disabled", telemetry.Off, none, false, 0, false, "no-service"},
		{"live", telemetry.Live, none, false, 100, false, ""}, // the log is about an earlier attempt
		{"live", telemetry.Live, scfiles.GameLogFacts{}, true, 100, true, "external"},
		{"live", telemetry.Live, scfiles.GameLogFacts{}, false, 100, true, "actions-paused"},
		{"live", telemetry.Live, scfiles.GameLogFacts{}, false, 0, false, "no-actions-yet"},
		{"stale", telemetry.Stale, scfiles.GameLogFacts{}, false, 0, false, ""},
		{"off", telemetry.Off, scfiles.GameLogFacts{}, false, 0, false, ""},
	}
	for i, c := range cases {
		if got := telemetryDetail(c.state, c.client, c.facts, c.external, c.triggerable, c.paused); got != c.want {
			t.Errorf("%d: %q, want %q", i, got, c.want)
		}
	}
}

// The port comes from this session's Game.log, else user.cfg, else 2942;
// the address is always this PC.
func TestTelemetryPortOrder(t *testing.T) {
	a := &App{}
	if got := a.telemetryAddr(); got != telemetry.DefaultAddr {
		t.Fatalf("nothing known: %s", got)
	}
	a.game.tcfg.Port = 2950
	if got := a.telemetryAddr(); got != "127.0.0.1:2950" {
		t.Fatalf("user.cfg: %s", got)
	}
	a.game.logFacts = scfiles.GameLogFacts{Service: scfiles.ServiceRunning, Port: 3000, External: true}
	if got := a.telemetryAddr(); got != "127.0.0.1:3000" {
		t.Fatalf("Game.log: %s", got)
	}
}

func TestUndoGameSetup(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "user.cfg")
	mine := "; SpoolUp telemetry: begin (SpoolUp removes these lines when you turn telemetry off in it)\r\n" +
		"server.game.telemetry.enabled = 1\r\n; SpoolUp telemetry: end\r\n"
	if err := os.WriteFile(cfg, []byte("g_language = english\r\n"+mine), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := profile.Write(dir, []byte("<ActionMaps/>")); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir() // an install SpoolUp never touched
	var out bytes.Buffer
	failed := UndoGameSetup([]scfiles.Install{{Channel: "LIVE", Version: "4.10", Dir: dir}, {Channel: "PTU", Dir: other}}, &out)
	if failed != 0 {
		t.Fatalf("failed %d:\n%s", failed, out.String())
	}
	if b, _ := os.ReadFile(cfg); string(b) != "g_language = english\r\n" {
		t.Fatalf("user.cfg after: %q", b)
	}
	if profile.Installed(dir) {
		t.Fatal("the profile is still there")
	}
	for _, want := range []string{"LIVE 4.10", "removed SpoolUp's lines", "removed " + profile.FileName, "PTU", "no SpoolUp lines", "none from SpoolUp"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the report lacks %q:\n%s", want, out.String())
		}
	}
	if names, _ := os.ReadDir(other); len(names) != 0 {
		t.Fatalf("an untouched install got files: %v", names)
	}
	out.Reset()
	if UndoGameSetup(nil, &out) != 0 || !strings.Contains(out.String(), "nothing to undo") {
		t.Fatalf("no installs: %s", out.String())
	}
}
