package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"spoolup/internal/keys"
	"spoolup/internal/rules"
	"spoolup/internal/scfiles"
	"spoolup/internal/state"
	"spoolup/internal/telemetry"
)

// gameWatch is what the core knows about the game on this PC.
type gameWatch struct {
	mu        sync.Mutex
	installs  []scfiles.Install
	active    *scfiles.Install // the running install, else the first
	tcfg      scfiles.TelemetryConfig
	running   bool
	pid       uint32
	exe       string
	elevated  bool // the game runs above SpoolUp, so Windows drops our keys
	focus     bool
	status    telemetry.Status
	gameState telemetry.GameState
	link      state.Link

	client     *telemetry.Client
	clientAddr string
	stopClient context.CancelFunc
	clientDone chan struct{}

	bindsPath   string
	stopBinds   context.CancelFunc
	passReadAt  time.Time
	installsSet bool

	// lastTelErr is the last telemetry failure of a client that has gone (or
	// of the action list), for diagnostics.
	lastTelErr string

	// The action list: one ask at a time (listing), another right after it
	// when one was wanted meanwhile (listAgain); listGen ends an old retry
	// loop when the stream reconnects; body: the last frame had an actor or
	// a vehicle.
	listing, listAgain bool
	listGen            int
	listCount          int
	body               bool

	// gameLog follows the running session's Game.log; logFacts is what it
	// said (zero while the game isn't running).
	gameLog        *scfiles.GameLog
	logFacts       scfiles.GameLogFacts
	externalWarned bool

	// restart: SpoolUp changed user.cfg while the game ran; the game reads it
	// when it starts.
	restart bool

	// refusals counts the passphrases the game refused since live data last ran.
	refusals int
}

// actionListRetry: while the stream is live and the game lists no actions
// (it lists none until the character is in the world), the list is asked
// for again this often. A var for tests.
var actionListRetry = 20 * time.Second

// alertEvery: the alert rules run at most this often (about 20 times a
// second), however many frames arrive.
const alertEvery = 50 * time.Millisecond

func hex16() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func (a *App) gameRunning() bool {
	a.game.mu.Lock()
	defer a.game.mu.Unlock()
	return a.game.running
}

func (a *App) focused() bool {
	a.game.mu.Lock()
	defer a.game.mu.Unlock()
	return a.game.focus
}

// trigger is the press path's way into the game: the current telemetry client.
func (a *App) trigger(ctx context.Context, name string, holdMs uint32) (telemetry.TriggerStatus, string, error) {
	a.game.mu.Lock()
	c := a.game.client
	a.game.mu.Unlock()
	if c == nil {
		return telemetry.TriggerUnspecified, "", &telemetry.RPCError{Code: telemetry.CodeUnavailable, Message: "no telemetry"}
	}
	return c.Trigger(ctx, name, holdMs)
}

// superviseGame looks for the game every few seconds (slowly when nothing is
// connected and the game isn't running), and keeps the installs, binds,
// passphrase and telemetry client in step with it.
func (a *App) superviseGame() {
	a.refreshInstalls()
	for {
		a.checkGame()
		every := 10 * time.Second
		if a.gameRunning() || a.hub.Len() > 0 || a.o.Demo != "" {
			every = 2 * time.Second
		}
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(every):
		case <-a.wake:
			a.refreshInstalls()
		}
	}
}

func (a *App) checkGame() {
	g := &a.game
	var pid uint32
	var exe string
	var ok bool
	if a.o.Demo == "" && !a.o.NoGameFiles {
		pid, exe, ok = keys.FindGame()
	}
	g.mu.Lock()
	changed := ok != g.running || exe != g.exe
	was := g.running
	g.running, g.pid, g.exe = ok, pid, exe
	if ok && changed {
		g.elevated = keys.ProcessElevated(pid) && !keys.SelfElevated()
	}
	if changed {
		g.restart = false
	}
	needPass := g.status == telemetry.Denied || g.status == telemetry.Unavailable || a.pass.Load().(string) == ""
	passStale := time.Since(g.passReadAt) > 10*time.Second
	g.mu.Unlock()

	if changed {
		switch {
		case ok && !was:
			a.log.infof("Star Citizen is running")
		case !ok && was:
			a.log.infof("Star Citizen quit")
			a.store.ResetAssumed()
			a.disp.ReleaseAll("gone")
		}
		// A new game session: what the game did with actions last time
		// (and a pause after an unclear answer) no longer holds.
		a.disp.NewSession(true)
		a.refreshInstalls()
	} else if ok && needPass && passStale {
		a.readPassphrase()
	}
	a.followGameLog(ok)

	// Telemetry runs while the game does, for the demo, or at an address
	// given on the command line; otherwise nothing is polled.
	want := ok || a.o.Demo != "" || a.o.Telemetry != ""
	addr := a.telemetryAddr()
	g.mu.Lock()
	running, curAddr := g.client != nil, g.clientAddr
	g.mu.Unlock()
	switch {
	case want && (!running || curAddr != addr):
		a.stopTelemetry()
		a.startTelemetry(addr)
	case !want && running:
		a.stopTelemetry()
	}
	a.updateLink()
}

// telemetryAddr is where the telemetry client connects: always 127.0.0.1,
// on the port this session's Game.log names, else user.cfg's
// grpc.client.server.port, else 2942.
func (a *App) telemetryAddr() string {
	if a.mock != nil {
		return a.mock.Addr()
	}
	if a.o.Telemetry != "" {
		return a.o.Telemetry
	}
	a.game.mu.Lock()
	port := a.game.tcfg.Port
	if p := a.game.logFacts.Port; p != 0 {
		port = p
	}
	a.game.mu.Unlock()
	if port == 0 {
		return telemetry.DefaultAddr
	}
	return "127.0.0.1:" + strconv.Itoa(port)
}

// followGameLog reads what the running game added to its Game.log (only
// that: the log is followed, never read again from the start) for the lines
// about its telemetry service. Nothing is read while the game isn't running.
func (a *App) followGameLog(running bool) {
	demoLog := ""
	if a.cargo != nil {
		demoLog = a.cargo.demoLog
	}
	if (a.mock != nil || a.o.NoGameFiles) && demoLog == "" {
		return
	}
	g := &a.game
	g.mu.Lock()
	var path string
	switch {
	case demoLog != "":
		path = demoLog // the haul demo's own Game.log
	case running && g.active != nil && g.active.Running:
		path = g.active.GameLogPath()
	}
	gl := g.gameLog
	if gl == nil || gl.Path() != path {
		gl = nil
		if path != "" {
			gl = scfiles.NewGameLog(path)
			gl.OnLine(a.onGameLogLine)
		}
		g.gameLog, g.logFacts, g.externalWarned = gl, scfiles.GameLogFacts{}, false
	}
	g.mu.Unlock()
	if gl == nil {
		return
	}
	// Only this goroutine (the game watcher) uses gl.
	facts, changed := gl.Poll()
	if !changed {
		return
	}
	g.mu.Lock()
	was := g.logFacts
	g.logFacts = facts
	warn := facts.External && !g.externalWarned
	if warn {
		g.externalWarned = true
	}
	g.mu.Unlock()
	switch {
	case facts.Service == scfiles.ServiceRunning && (was.Service != facts.Service || was.Port != facts.Port) && facts.Port != 0:
		a.log.infof("Game.log: the game's telemetry service is running on port %d", facts.Port)
	case facts.Service == scfiles.ServiceNone && was.Service != facts.Service:
		a.log.infof("Game.log: this build of the game has no telemetry service")
	}
	if warn {
		a.log.warnf("Game.log: the game's telemetry service accepts connections from the whole network, not only this PC (grpc.client.server.external). Anyone there with the passphrase can read your game data.")
	}
	a.bridgeChanged()
}

// refreshInstalls finds the game's installs (the running one first) and
// reloads what depends on the active one: telemetry settings, passphrase,
// binds.
func (a *App) refreshInstalls() {
	dir := a.cfg.Get().GameDir
	if a.o.NoGameFiles && dir == "" {
		return
	}
	g := &a.game
	g.mu.Lock()
	exe := g.exe
	g.mu.Unlock()
	var list []scfiles.Install
	if dir != "" {
		list = scfiles.FindInstallsIn(dir, exe)
	} else {
		list = scfiles.FindInstalls()
	}
	var active *scfiles.Install
	if len(list) > 0 {
		in := list[0] // running first, then LIVE
		active = &in
	}
	var tcfg scfiles.TelemetryConfig
	if active != nil {
		tcfg = scfiles.ReadTelemetryConfig(*active)
	}
	g.mu.Lock()
	first := !g.installsSet
	prev := g.active
	g.installs, g.active, g.tcfg, g.installsSet = list, active, tcfg, true
	g.mu.Unlock()
	if first || (prev == nil) != (active == nil) || (prev != nil && active != nil && prev.Dir != active.Dir) {
		if active != nil {
			a.log.infof("Star Citizen %s %s", active.Channel, active.Version)
		} else if first {
			a.log.infof("no Star Citizen install found; keys use the game's default binds")
		}
	}
	a.readPassphrase()
	a.loadBinds()
	a.bridgeChanged()
}

func (a *App) readPassphrase() { a.choosePassphrase(0) }

// onDenied moves on to the next passphrase it could be.
func (a *App) onDenied(c *telemetry.Client) {
	if !a.current(c) {
		return
	}
	a.game.mu.Lock()
	if a.pass.Load().(string) != "" {
		a.game.refusals++ // a try with none says nothing about those it could be
	}
	n := a.game.refusals
	a.game.mu.Unlock()
	a.choosePassphrase(n)
}

// choosePassphrase reads every passphrase there is and picks one; refusals is
// how many the game has refused in a row (0 for a plain read).
func (a *App) choosePassphrase(refusals int) {
	if a.mock != nil {
		return
	}
	g := &a.game
	g.mu.Lock()
	active := g.active
	g.passReadAt = time.Now()
	g.mu.Unlock()
	var all []string
	if active != nil {
		all, _ = scfiles.ReadPassphrases(*active)
	}
	// The game's own files win; the one the player pasted fills in.
	if p := a.savedPassphrase(); p != "" {
		all = append(all, p)
	}
	old := a.pass.Load().(string)
	if p := pickPassphrase(all, old, refusals); old != p {
		a.pass.Store(p)
		if p != "" {
			a.log.infof("telemetry passphrase found")
		}
	}
}

// pickPassphrase keeps the passphrase in use while it is still a known one and
// the game hasn't refused it. A refused one gives way to the next. After each
// full round it stays put once, so the client's own slow retry spaces the
// rounds and the game never sees a burst of wrong ones.
func pickPassphrase(all []string, current string, refusals int) string {
	if len(all) == 0 {
		return ""
	}
	for i, p := range all {
		if p != current {
			continue
		}
		if refusals%len(all) == 0 {
			return p
		}
		return all[(i+1)%len(all)]
	}
	return all[0]
}

// loadBinds reads the active install's actionmaps.xml and watches it.
func (a *App) loadBinds() {
	g := &a.game
	g.mu.Lock()
	active := g.active
	g.mu.Unlock()
	var path string
	if active != nil {
		path = active.ActionmapsPath()
	}
	a.readBinds(path)
	g.mu.Lock()
	defer g.mu.Unlock()
	if path == g.bindsPath {
		return
	}
	if g.stopBinds != nil {
		g.stopBinds()
		g.stopBinds = nil
	}
	g.bindsPath = path
	if path == "" {
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	g.stopBinds = cancel
	go scfiles.Watch(ctx, path, func() {
		a.log.infof("keybinds changed; reloaded")
		a.readBinds(path)
	})
}

func (a *App) readBinds(path string) {
	if path == "" {
		a.disp.SetBinds(a.defaults, nil)
		a.bridgeChanged()
		return
	}
	b, err := scfiles.ReadBinds(path)
	if err != nil {
		// No actionmaps.xml yet means the player never changed a bind.
		b = nil
	}
	a.disp.SetBinds(a.defaults, b)
	a.updateLink()
	a.bridgeChanged()
}

func (a *App) startTelemetry(addr string) {
	ctx, cancel := context.WithCancel(a.ctx)
	done := make(chan struct{})
	var c *telemetry.Client
	c = telemetry.New(telemetry.Options{
		Addr:       addr,
		Passphrase: func() string { return a.pass.Load().(string) },
		OnStatus:   func(s telemetry.Status) { a.onTelemetryStatus(c, s) },
		OnDenied:   func() { a.onDenied(c) },
		OnFrame:    func(f *telemetry.Frame) { a.onFrame(c, f) },
		Logf:       a.log.infof,
	})
	g := &a.game
	g.mu.Lock()
	g.client, g.clientAddr, g.stopClient, g.clientDone, g.status = c, addr, cancel, done, telemetry.Connecting
	g.mu.Unlock()
	a.goSafe(func() { defer close(done); c.Run(ctx) })
}

func (a *App) stopTelemetry() {
	g := &a.game
	g.mu.Lock()
	stop, done := g.stopClient, g.clientDone
	if g.client != nil {
		if e := g.client.LastError(); e != "" {
			g.lastTelErr = e
		}
	}
	g.client, g.stopClient, g.clientDone, g.clientAddr = nil, nil, nil, ""
	g.status, g.gameState = telemetry.Off, telemetry.GameStateUnspecified
	g.mu.Unlock()
	if stop == nil {
		return
	}
	stop()
	<-done
	a.disp.SetLive(false)
	a.disp.SetTriggerable(nil)
	a.store.ClearGame()
	a.updateLink()
	a.evalAlerts()
}

func (a *App) current(c *telemetry.Client) bool {
	a.game.mu.Lock()
	defer a.game.mu.Unlock()
	return a.game.client == c
}

func (a *App) onTelemetryStatus(c *telemetry.Client, s telemetry.Status) {
	if !a.current(c) {
		return
	}
	g := &a.game
	g.mu.Lock()
	prev := g.status
	g.status = s
	g.mu.Unlock()
	switch s {
	case telemetry.Live:
		g.mu.Lock()
		g.refusals = 0
		g.mu.Unlock()
		a.disp.SetLive(true)
		if prev != telemetry.Stale {
			// A (re)connect, not a hitch: the game may have restarted or
			// been patched, so what it did with actions last time is
			// forgotten and its list is asked for again, until it has one.
			a.disp.NewSession(false)
			g.mu.Lock()
			g.body, g.listCount = false, -1
			g.listGen++
			gen := g.listGen
			g.mu.Unlock()
			a.refreshActions(c)
			go a.retryActions(c, gen)
		}
	case telemetry.Stale, telemetry.Connecting:
		// Keep the last values: the game may only have hitched.
		a.disp.SetLive(false)
	default: // off, unavailable, denied, unsupported: nothing we know is current
		if s == telemetry.Unsupported {
			a.log.warnf("telemetry: what answers on %s sent a frame far bigger than the game's; SpoolUp stopped reading it and tries again in a minute", a.telemetryAddr())
		}
		a.disp.SetLive(false)
		a.disp.SetTriggerable(nil)
		a.store.ClearGame()
		g.mu.Lock()
		g.gameState = telemetry.GameStateUnspecified
		g.mu.Unlock()
	}
	a.updateLink()
	a.nudge(a.alertWake)
	a.bridgeChanged()
}

// refreshActions asks the game for its action list (ListTriggerableActions),
// one ask at a time: asked again meanwhile, it asks once more after.
func (a *App) refreshActions(c *telemetry.Client) {
	g := &a.game
	g.mu.Lock()
	if g.client != c {
		g.mu.Unlock()
		return
	}
	if g.listing {
		g.listAgain = true
		g.mu.Unlock()
		return
	}
	g.listing = true
	g.mu.Unlock()
	go func() {
		for {
			ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
			list, err := c.ListActions(ctx)
			cancel()
			if !a.current(c) {
				g.mu.Lock()
				g.listing, g.listAgain = false, false
				g.mu.Unlock()
				return
			}
			if err != nil {
				a.log.warnf("telemetry: the game's action list: %v", err)
				g.mu.Lock()
				g.lastTelErr = "the action list: " + err.Error()
				g.mu.Unlock()
				a.disp.SetTriggerable(nil)
			} else {
				a.disp.SetTriggerable(list)
			}
			g.mu.Lock()
			again := g.listAgain
			g.listAgain = false
			g.listing = again
			n, was := len(list), g.listCount
			g.listCount = n
			g.mu.Unlock()
			if err == nil && n != was {
				if n == 0 {
					a.log.infof("telemetry: live; the game lists no actions yet (it does once your character is in the world)")
				} else {
					a.log.infof("telemetry: live, %d game actions", n)
				}
			}
			a.updateLink()
			a.bridgeChanged()
			if !again {
				return
			}
		}
	}()
}

// retryActions asks for the action list every actionListRetry while the
// stream is live and the list is still empty. It ends once the game lists
// actions, or when the stream reconnects (which starts a new one).
func (a *App) retryActions(c *telemetry.Client, gen int) {
	t := time.NewTicker(actionListRetry)
	defer t.Stop()
	g := &a.game
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
		}
		g.mu.Lock()
		stop := g.client != c || g.listGen != gen
		live := g.status == telemetry.Live
		g.mu.Unlock()
		if stop || a.disp.Triggerable() > 0 {
			return
		}
		if live {
			a.refreshActions(c)
		}
	}
}

func (a *App) onFrame(c *telemetry.Client, f *telemetry.Frame) {
	if !a.current(c) {
		return
	}
	if a.cargo != nil && f.Header != nil && f.Header.GameTimeUnixMs > 0 {
		a.cargo.gameAt.Store(f.Header.GameTimeUnixMs)
	}
	a.store.ApplyFrame(f)
	// The game lists no actions until the character is in the world: ask
	// again when it gets there.
	ask := false
	if f.Events != nil {
		for _, e := range f.Events.Events {
			if e.Type == telemetry.EventSpawn || e.Type == telemetry.EventRespawn {
				ask = true
			}
		}
	}
	g := &a.game
	body := f.Actor != nil || f.Vehicle != nil
	g.mu.Lock()
	newBody := body && !g.body
	g.body = body
	stateChanged := f.Game != nil && g.gameState != f.Game.State
	if f.Game != nil {
		g.gameState = f.Game.State
	}
	g.mu.Unlock()
	if stateChanged {
		a.updateLink()
		ask = ask || f.Game.State == telemetry.InGame
	}
	if newBody && a.disp.Triggerable() == 0 {
		ask = true
	}
	if ask {
		a.refreshActions(c)
	}
	a.evalAlertsSoon()
}

var telemetryNames = map[telemetry.Status]string{
	telemetry.Unavailable: "disabled", telemetry.Denied: "denied", telemetry.Connecting: "connecting",
	telemetry.Live: "live", telemetry.Stale: "stale", telemetry.Unsupported: "disabled",
}

var gameStateNames = map[telemetry.GameState]string{
	telemetry.FrontEnd: "frontend", telemetry.Loading: "loading", telemetry.InGame: "ingame",
}

// updateLink recomputes PROTOCOL §4 link from what the core knows.
func (a *App) updateLink() {
	g := &a.game
	g.mu.Lock()
	running := g.running
	l := state.Link{Focus: g.focus}
	status := g.status
	if g.client == nil {
		status = telemetry.Off
	}
	switch {
	case status == telemetry.Off && running:
		// The game runs but nothing listens on its telemetry port.
		l.Telemetry = "disabled"
	case status == telemetry.Off:
		l.Telemetry = "off"
	default:
		l.Telemetry = telemetryNames[status]
	}
	switch {
	case (status == telemetry.Live || status == telemetry.Stale) && gameStateNames[g.gameState] != "":
		l.Game = gameStateNames[g.gameState]
	case running:
		// Without telemetry the game's screen is unknown; keys work in game.
		l.Game = "ingame"
	case a.mock != nil && status != telemetry.Off:
		l.Game = "loading"
	default:
		l.Game = "offline"
	}
	if a.mock != nil {
		l.Channel = "DEMO"
	} else if g.active != nil {
		l.Channel, l.Version = g.active.Channel, g.active.Version
	}
	g.mu.Unlock()
	l.Actions = a.disp.ActionsOn()
	l.ActionsOff = a.disp.ActionsOff()
	l.Keys = a.keysOK && a.disp.BindStats().Loaded
	g.mu.Lock()
	changed := l != g.link
	g.link = l
	g.mu.Unlock()
	if changed {
		a.store.SetLink(l)
		a.updateLights()
		a.bridgeChanged()
	}
}

// watchFocus polls which window is in front, for link.focus, while the game
// runs: twice a second with a deck connected, every two seconds without.
func (a *App) watchFocus() {
	for {
		every := 2 * time.Second
		if a.gameRunning() {
			f := keys.GameFocused()
			a.game.mu.Lock()
			changed := f != a.game.focus
			a.game.focus = f
			a.game.mu.Unlock()
			if changed {
				a.updateLink()
			}
			if a.hub.Len() > 0 {
				every = 500 * time.Millisecond
			}
		} else {
			a.game.mu.Lock()
			changed := a.game.focus
			a.game.focus = false
			a.game.mu.Unlock()
			if changed {
				a.updateLink()
			}
		}
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// ---------- alerts ----------

// evalAlertsSoon runs the alert rules now, or, when they ran less than
// alertEvery ago, once when that has passed: frames can come 60 a second,
// and the rules need not run that often.
func (a *App) evalAlertsSoon() {
	t := &a.alertRate
	t.mu.Lock()
	if t.pending {
		t.mu.Unlock()
		return
	}
	wait := alertEvery - time.Since(t.last)
	if wait <= 0 {
		t.mu.Unlock()
		a.evalAlerts()
		return
	}
	t.pending = true
	t.mu.Unlock()
	time.AfterFunc(wait, func() {
		t.mu.Lock()
		t.pending = false
		t.mu.Unlock()
		a.evalAlerts()
	})
}

// alertRate is evalAlertsSoon's state.
type alertRate struct {
	mu      sync.Mutex
	last    time.Time
	pending bool
	runs    atomic.Int64
}

// evalAlerts runs the alert rules over the current tree and sends what
// changed. Called for frames (through evalAlertsSoon) and by alertClock.
func (a *App) evalAlerts() {
	a.alertRate.mu.Lock()
	a.alertRate.last = time.Now()
	a.alertRate.mu.Unlock()
	a.alertRate.runs.Add(1)
	a.alertsMu.Lock()
	defer a.alertsMu.Unlock()
	var changes []rules.Alert
	now := time.Now().UnixMilli()
	a.store.Read(func(t *state.Table) { changes = a.engine.Step(t, now) })
	// The lights follow the game's context too, which changes without alerts.
	defer a.updateLightsLocked()
	if len(changes) == 0 {
		return
	}
	for i := range changes {
		al := &changes[i]
		if al.On {
			a.log.infof("alert: %s", al.Text)
		}
		data, err := json.Marshal(struct {
			T string       `json:"t"`
			A *rules.Alert `json:"a"`
		}{"alert", al})
		if err == nil {
			a.broadcast(data)
		}
	}
}

var sevRank = map[string]int{"info": 1, "caution": 2, "warning": 3, "critical": 4}

// updateLightsLocked tells the lights what the game looks like now, when it
// changed. Callers hold alertsMu, so the alerts it reads are the ones sent.
func (a *App) updateLightsLocked() {
	top := ""
	var keys []string
	for _, al := range a.engine.Active() {
		if sevRank[al.Sev] > sevRank[top] {
			top = al.Sev
		}
		keys = append(keys, al.Key)
	}
	a.topSev = top
	a.game.mu.Lock()
	link := a.game.link
	a.game.mu.Unlock()
	var v lightView
	a.store.Read(func(t *state.Table) { v = readLightView(t) })
	sig := lightSignal(link, v, top, keys)
	f := &a.lights
	f.mu.Lock()
	changed := !f.sent || f.last != sig
	f.last, f.sent = sig, true
	f.mu.Unlock()
	if changed {
		a.o.Lights.Apply(sig)
	}
}

func (a *App) updateLights() {
	a.alertsMu.Lock()
	defer a.alertsMu.Unlock()
	a.updateLightsLocked()
}

func readLightView(t *state.Table) lightView {
	b := func(p string) bool { v := t.Lookup(p); return v.Kind == rules.Bool && v.B }
	s := func(p string) string { return t.Lookup(p).S }
	var v lightView
	v.meKnown = t.Lookup("me").Kind == rules.Object
	v.dead = b("me.dead") || b("me.downed")
	v.armistice = b("me.loc.armistice")
	v.seated = s("me.loco") == "seat"
	v.inShip = t.Lookup("ship").Kind == rules.Object
	v.quantum = s("ship.q.state") == "travel"
	v.annHit = annActive(rawNumber(t.Lookup("ship.ann.hit")))
	v.annMissile = annActive(rawNumber(t.Lookup("ship.ann.misl")))
	if lv := t.Lookup("ship.shields.level"); lv.Kind == rules.Number {
		v.shieldsKnown, v.shields = true, lv.N
	}
	return v
}

func rawNumber(v rules.Value) any {
	if v.Kind == rules.Number {
		return v.N
	}
	return nil
}

// alertClock evaluates the rules four times a second while telemetry is up
// or an alert is on, for `for` and `ttl`; otherwise it sleeps.
func (a *App) alertClock() {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		a.game.mu.Lock()
		busy := a.game.status == telemetry.Live || a.game.status == telemetry.Stale
		a.game.mu.Unlock()
		if !busy {
			a.alertsMu.Lock()
			busy = len(a.engine.Active()) > 0
			a.alertsMu.Unlock()
		}
		if busy {
			select {
			case <-a.ctx.Done():
				return
			case <-t.C:
				a.evalAlertsSoon()
			}
			continue
		}
		select {
		case <-a.ctx.Done():
			return
		case <-a.alertWake:
		case <-time.After(5 * time.Second):
		}
	}
}
