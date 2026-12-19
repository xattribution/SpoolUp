package sdplugin_test

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"spoolup/internal/sdplugin"
	"spoolup/internal/sdplugin/core"
	"spoolup/internal/sdplugin/sdtest"
	"spoolup/internal/sdplugin/streamdeck"
)

// countLink is the real core client with every press counted.
type countLink struct {
	c    *core.Client
	mu   sync.Mutex
	acts []string
}

func (l *countLink) Act(id, ph string) (int64, error) {
	l.mu.Lock()
	l.acts = append(l.acts, id+" "+ph)
	l.mu.Unlock()
	return l.c.Act(id, ph)
}

func (l *countLink) AckAlert(id string) error { return l.c.AckAlert(id) }

func (l *countLink) count(prefix string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, a := range l.acts {
		if strings.HasPrefix(a, prefix) {
			n++
		}
	}
	return n
}

// coreExe builds SpoolUp.exe from this tree, or falls back to bin/SpoolUp.exe
// when the core doesn't build right now (other work in progress).
func coreExe(t *testing.T) string {
	t.Helper()
	root := filepath.Join("..", "..")
	out := filepath.Join(t.TempDir(), "SpoolUp.exe")
	gobin := filepath.Join(runtime.GOROOT(), "bin", "go")
	cmd := exec.Command(gobin, "build", "-o", out, "./cmd/spoolup")
	cmd.Dir = root
	if msg, err := cmd.CombinedOutput(); err == nil {
		return out
	} else {
		t.Logf("the core doesn't build now (%v); using bin/SpoolUp.exe\n%s", err, msg)
	}
	prebuilt, _ := filepath.Abs(filepath.Join(root, "bin", "SpoolUp.exe"))
	if _, err := os.Stat(prebuilt); err != nil {
		t.Skip("no SpoolUp core to test against")
	}
	return prebuilt
}

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// TestEndToEnd: the fake Stream Deck app ↔ the plugin ↔ the real SpoolUp
// core running its simulated game.
func TestEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the SpoolUp core")
	}
	exe := coreExe(t)
	dataDir := t.TempDir()
	port := freePort(t)
	// --no-tray: no single-instance lock, so a SpoolUp the developer has
	// running doesn't turn this one away, and no tray icon flashes up
	coreCmd := exec.Command(exe, "--demo", "combat", "--no-window", "--no-discovery", "--no-tray",
		"--port", strconv.Itoa(port), "--data-dir", dataDir)
	var coreLog strings.Builder
	coreCmd.Stdout, coreCmd.Stderr = &coreLog, &coreLog
	if err := coreCmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		coreCmd.Process.Kill()
		coreCmd.Wait()
		if t.Failed() {
			t.Logf("core log:\n%s", coreLog.String())
		}
	})
	local := filepath.Join(dataDir, "local.json")

	app := sdtest.Start(t)
	d := streamdeck.Device{ID: dev, Name: "Deck", Type: 0}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	gotP := make(chan *sdplugin.Plugin, 1)
	var p *sdplugin.Plugin
	client := core.New(core.Options{LocalFile: local, OnEvent: func(e core.Event) { p.HandleCore(e) }})
	link := &countLink{c: client}
	go func() {
		defer close(done)
		sdplugin.Serve(ctx, sdplugin.RunOptions{Args: app.Args(d), DataDir: filepath.Join("..", "..", "data"),
			Link: link, OnPlugin: func(pp *sdplugin.Plugin) { gotP <- pp }})
	}()
	t.Cleanup(func() { cancel(); <-done })
	app.Registered(3 * time.Second)
	p = <-gotP
	go client.Run(ctx)

	r := &rig{t: t, app: app, p: p}
	// the SpoolUp profile's Pilot page: gear, a danger key, mining mode, Follow
	app.Send(sdtest.Key("willAppear", actionUUID, "GEAR", dev, map[string]any{"action": "v_toggle_landing_system", "page": 0}, 0, 1))
	app.Send(sdtest.Key("willAppear", actionUUID, "EJECT", dev, map[string]any{"action": "v_eject", "page": 0}, 1, 1))
	app.Send(sdtest.Key("willAppear", actionUUID, "MINE", dev, map[string]any{"action": "v_set_mining_mode", "page": 0}, 2, 1))
	app.Send(sdtest.Key("willAppear", stationUUID, "FOLLOW", dev, map[string]any{"station": "follow", "page": 0}, 2, 2))
	app.Send(sdtest.Key("willAppear", "com.spoolup.deck.status", "STATUS", dev, map[string]any{"page": 0}, 4, 2))

	// zero setup: the plugin finds the core through local.json and goes live
	r.image("STATUS", 0, ">LIVE<")
	t.Log("status LIVE: linked to the core through local.json")

	// the gear key shows the real gear; get it up first if the demo starts down
	gearOn := func(m map[string]any) bool { return strings.Contains(svgOf(m), `fill="`+cGreen+`"/>`) }
	isGear := func(m map[string]any) bool { return m["event"] == "setImage" && m["context"] == "GEAR" }
	last := func() map[string]any {
		var g map[string]any
		for _, m := range app.Messages() {
			if isGear(m) {
				g = m
			}
		}
		return g
	}
	press := func(ctxID string) {
		app.Send(sdtest.Key("keyDown", actionUUID, ctxID, dev, nil, 0, 1))
		app.Send(sdtest.Key("keyUp", actionUUID, ctxID, dev, nil, 0, 1))
	}
	app.WaitFor("a gear image after live", 0, 5*time.Second, func(m map[string]any) bool {
		return isGear(m) && !strings.Contains(svgOf(m), "#9fb6dd") // not hatched any more
	})
	if g := last(); gearOn(g) {
		from := len(app.Messages())
		press("GEAR")
		_, next := app.WaitFor("the gear raising", from, 5*time.Second, func(m map[string]any) bool {
			return isGear(m) && strings.Contains(svgOf(m), `fill="#ffb340"`)
		})
		app.WaitFor("gear up", next, 15*time.Second, func(m map[string]any) bool {
			return isGear(m) && !gearOn(m) && !strings.Contains(svgOf(m), `fill="#ffb340"`)
		})
	}
	from := len(app.Messages())
	before := link.count("v_toggle_landing_system")
	press("GEAR")
	_, next := app.WaitFor("the gear in TRANSITION (amber segment)", from, 5*time.Second, func(m map[string]any) bool {
		return isGear(m) && strings.Contains(svgOf(m), `fill="#ffb340"`)
	})
	app.WaitFor("the gear ON (down, green bar)", next, 15*time.Second, func(m map[string]any) bool { return isGear(m) && gearOn(m) })
	if n := link.count("v_toggle_landing_system") - before; n != 1 {
		t.Fatalf("one gear press sent %d acts", n)
	}
	t.Log("gear: TRANSITION then ON")

	// a danger key, pressed quickly, sends nothing
	from = len(app.Messages())
	press("EJECT")
	r.image("EJECT", from, ">HOLD<")
	time.Sleep(time.Second)
	if n := link.count("v_eject"); n != 0 {
		t.Fatalf("a quick press of Eject sent %d acts", n)
	}

	// key bounce on mining mode: exactly one act; following then moves the
	// deck to the Mining page (4) as the game's context changes
	from = len(app.Messages())
	app.Send(sdtest.Key("keyDown", actionUUID, "MINE", dev, nil, 2, 1))
	app.Send(sdtest.Key("keyDown", actionUUID, "MINE", dev, nil, 2, 1))
	app.Send(sdtest.Key("keyUp", actionUUID, "MINE", dev, nil, 2, 1))
	m, _ := app.WaitFor("Follow game switching to Mining", from, 10*time.Second, func(m map[string]any) bool {
		pl, _ := m["payload"].(map[string]any)
		return m["event"] == "switchToProfile" && pl["page"] == 4.0
	})
	if pl := m["payload"].(map[string]any); pl["profile"] != "profiles/SpoolUp" || m["device"] != dev {
		t.Fatalf("switch: %v", m)
	}
	if n := link.count("v_set_mining_mode"); n != 1 {
		t.Fatalf("a bounced press sent %d acts", n)
	}
	t.Log("bounce: one act; Follow game switched to the Mining page")
}
