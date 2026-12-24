// Package app is SpoolUp's composition root: it wires the settings, pairing,
// the action catalog, the state tree, the alert rules, the press path, the
// game watcher and the HTTP/WebSocket server into the one running core.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	spoolup "spoolup"
	"spoolup/internal/auth"
	"spoolup/internal/catalog"
	"spoolup/internal/config"
	"spoolup/internal/discovery"
	"spoolup/internal/dispatch"
	"spoolup/internal/hub"
	"spoolup/internal/keys"
	"spoolup/internal/mockgame"
	"spoolup/internal/rules"
	"spoolup/internal/scfiles"
	"spoolup/internal/state"
	"spoolup/internal/update"
	"spoolup/internal/web"
)

// Version is the core's version, sent in `hello`. Release builds set it with
// -ldflags "-X spoolup/internal/app.Version=3.0.0".
var Version = "3.0.0-dev"

// ProtocolVersion is PROTOCOL.md's version.
const ProtocolVersion = 3

// ---------- seams for the desktop side ----------

// Shell is the desktop side of SpoolUp: the tray icon and SpoolUp's window.
// cmd/spoolup wraps internal/tray and internal/winui in one and plugs it in
// through Options.Shell; without one (tests) nothing shows on the desktop.
type Shell interface {
	// Run runs the shell until ctx ends (the tray's message loop). It may call
	// App.Quit to stop SpoolUp.
	Run(ctx context.Context)
	// Notify shows a desktop notification ("Pixel 8 wants to connect · 4821").
	Notify(title, text string)
}

// WindowOpener is optional for a Shell: it shows SpoolUp's window. Without it
// nothing opens.
type WindowOpener interface {
	OpenWindow()
}

// PendingNotifier is optional for a Shell: it tells the player a device asks
// to connect in their own words, instead of Notify's English sentence.
type PendingNotifier interface {
	NotifyPending(name, pin string)
}

type noShell struct{}

func (noShell) Run(ctx context.Context) { <-ctx.Done() }
func (noShell) Notify(string, string)   {}

// ---------- options ----------

// Options configure the core. The zero value is a normal start.
type Options struct {
	// Port to listen on; 0 takes the settings' port, negative any free port
	// (tests). Listen is the host part
	// ("" all interfaces, which decks on the network need; tests use 127.0.0.1).
	Port   int
	Listen string
	// DataDir holds config.json, devices.json and local.json; "" is %APPDATA%\SpoolUp.
	DataDir string
	// DevDir serves deck/ and data/ from this repository folder instead of the
	// copies built into the executable, so front-end edits show at once.
	DevDir string
	// HangarURL opens the RSI hangar window at this page on this PC instead of
	// RSI's (a test page; only with DevDir).
	HangarURL string
	// DryRun presses no keys: the key sender records what it would press.
	DryRun bool
	// Telemetry is the game's telemetry address; "" takes the port from the
	// game's user.cfg on 127.0.0.1.
	Telemetry string
	// Demo starts a simulated game (a mockgame scenario: idle, flight, combat,
	// onfoot, tour) and points telemetry at it; it implies DryRun.
	Demo string
	// NoDiscovery keeps the PC off DNS-SD; NoWindow doesn't open the window at start.
	NoDiscovery bool
	NoWindow    bool
	// Shell and Lights plug in the tray and the lighting outputs.
	Shell  Shell
	Lights Lights
	// Autostart turns "Start with Windows" on or off in the registry when the
	// setting changes in the window; nil uses a built-in Run-key writer.
	Autostart func(on bool) error
	// NoUpdateCheck never asks GitHub for a new version (tests); UpdateURL
	// replaces GitHub's address.
	NoUpdateCheck bool
	UpdateURL     string
	// Log receives the log lines too (stderr when nil).
	Log io.Writer

	// For tests: Sender replaces the key sender; NoGameFiles skips looking for
	// the game's installs and binds on this PC (the defaults still apply) and
	// for a running game, so playing doesn't change what a test sees.
	Sender      keys.Sender
	NoGameFiles bool
	// For tests: rate replaces the acts-a-second limit; demoMock changes the
	// simulated game's options.
	rate     int
	demoMock func(*mockgame.Options)
}

// ---------- the app ----------

// App is the running core.
type App struct {
	o   Options
	log *logRing

	cfg     *config.Store
	devices *auth.Store
	deckFS  fs.FS
	dataFS  fs.FS
	build   string // web.TreeHash of the deck and data: hello's build
	cat     *catalog.Catalog

	store     *state.Store
	alertsMu  sync.Mutex // serializes the engine and the alert messages
	engine    *rules.Engine
	topSev    string
	alertRate alertRate

	sender   keys.Sender
	recorder *keys.Recorder
	keysOK   bool
	presser  *keys.Presser
	disp     *dispatch.Dispatcher
	defaults *scfiles.Defaults

	hub  *hub.Hub
	srv  *http.Server
	ln   net.Listener
	errc chan error // the server failed
	lnMu sync.Mutex // ln and loopback, once the core may move to the network
	// loopback: listening on 127.0.0.1 only until a firewall rule lets decks in (quiet.go)
	loopback bool
	port     int

	ctx    context.Context
	cancel context.CancelFunc

	sessMu   sync.Mutex
	sessions map[string]*session // by connection id

	game gameWatch
	mock *mockgame.Server
	pass atomic.Value // string: the telemetry passphrase; never logged
	// netAllowed: the player said yes to the firewall rule in this run.
	netAllowed atomic.Bool
	// saved is the passphrase the player pasted (passphrase.go); never logged.
	saved struct {
		once sync.Once
		v    atomic.Value // string
	}

	bridge bridgeState
	disc   *discovery.Responder
	discMu sync.Mutex

	lights  lightsFeed
	started time.Time
	upd     *update.Checker
	picking sync.Mutex // one folder picker at a time

	cargo  *cargoCore // SpoolUp Cargo, nil when it couldn't start
	hangar hangarState

	releaseOnce sync.Once
	wake        chan struct{} // nudges the game watcher (a setting changed)
	alertWake   chan struct{}
}

// errCanceled: the player closed a dialog without choosing.
var errCanceled = errors.New("canceled")

// New opens the settings and devices, loads the catalog and rules, and
// starts listening, so Port is known when it returns. Run serves.
func New(o Options) (*App, error) {
	if o.Log == nil {
		o.Log = os.Stderr
	}
	if o.Shell == nil {
		o.Shell = noShell{}
	}
	if o.Lights == nil {
		o.Lights = noLights{}
	}
	if o.Demo != "" {
		o.DryRun = true
	}
	a := &App{o: o, log: newLogRing(o.Log), sessions: map[string]*session{}, started: time.Now(),
		wake: make(chan struct{}, 1), alertWake: make(chan struct{}, 1)}
	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.log.onChange = a.bridgeChanged
	a.pass.Store("")

	if o.DevDir != "" {
		a.deckFS = os.DirFS(filepath.Join(o.DevDir, "deck"))
		a.dataFS = os.DirFS(filepath.Join(o.DevDir, "data"))
	} else {
		a.deckFS, a.dataFS = spoolup.Deck(), spoolup.Data()
	}
	a.deckFS = devOnlyFS{a.deckFS}
	a.build = web.TreeHash(a.deckFS, a.dataFS)

	var err error
	if a.cfg, err = config.Open(o.DataDir); err != nil {
		return nil, fmt.Errorf("settings: %w", err)
	}
	a.devices, err = auth.Open(auth.Options{Dir: a.cfg.Dir(), OnPending: a.onPending, OnChange: a.onDevicesChanged})
	if err != nil {
		return nil, fmt.Errorf("devices: %w", err)
	}
	if a.cat, err = catalog.Load(a.dataFS); err != nil {
		return nil, err
	}
	raw, err := fs.ReadFile(a.dataFS, "alerts.json")
	if err != nil {
		return nil, err
	}
	rs, err := rules.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("alerts.json: %w", err)
	}
	a.engine = rules.New(rs)
	a.defaults = loadDefaults(a.dataFS, a.log)

	a.store = state.NewStore(nil)
	a.setupCargo()
	a.setupKeys()
	var focusCheck func() bool
	if !o.DryRun {
		// The keys path's own check, for the few actions that need Star
		// Citizen in front even through the game (eject, self-destruct…).
		focusCheck = keys.GameFocused
	}
	a.disp = dispatch.New(dispatch.Options{
		Catalog: a.cat, Trigger: a.trigger, Presser: a.presser, DryRun: o.DryRun, FocusCheck: focusCheck,
		Focused: a.focused, GameRunning: a.gameRunning, OnPress: a.onPress, Logf: a.log.infof, Rate: o.rate,
	})
	a.disp.SetBinds(a.defaults, nil)
	// the game's own Game Telemetry Actions option off (or on again): link.actionsOff
	a.disp.OnActionsOff(func() { a.updateLink() })

	a.hub = hub.New(hub.Options{
		Authenticate: a.authenticate, OnOpen: a.onOpen, OnMessage: a.onMessage, OnClose: a.onClose,
		Logf: a.log.infof,
	})

	port := o.Port
	switch {
	case port == 0:
		port = a.cfg.Get().Port
	case port < 0:
		port = 0 // any free port (tests)
	}
	// A quiet first start (quiet.go): no Windows prompt before the player asks for one.
	exe, _ := os.Executable()
	cached := exe != "" && strings.EqualFold(a.cfg.Get().FirewallRule, exe)
	host, loopback, seen := quietListen(o.Listen, runtime.GOOS == "windows", cached, firewallFacts)
	a.loopback = loopback
	if seen {
		a.rememberRule(exe)
	}
	if loopback {
		a.log.infof("network: no firewall rule for SpoolUp yet: listening on this PC only until Network > Fix")
	}
	a.ln, err = net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, fmt.Errorf("can't listen on port %d (is another program using it?): %w", port, err)
	}
	a.port = a.ln.Addr().(*net.TCPAddr).Port
	a.srv = &http.Server{Handler: a.routes(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute,
		MaxHeaderBytes: 64 << 10, ErrorLog: nil}
	if !o.NoUpdateCheck {
		a.upd = update.New(update.Options{Current: Version, URL: o.UpdateURL,
			Enabled: func() bool { return a.cfg.Get().UpdateCheck },
			OnChange: func(i update.Info) {
				if i.Available {
					a.log.infof("SpoolUp %s is available", i.Version)
				}
				a.bridgeChanged()
			}})
	}
	return a, nil
}

// loadDefaults reads the newest data/sc-actions-<version>.json: the game's
// default keyboard binds.
func loadDefaults(data fs.FS, log *logRing) *scfiles.Defaults {
	names, _ := fs.Glob(data, "sc-actions-*.json")
	sort.Slice(names, func(i, j int) bool { return versionLess(names[i], names[j]) })
	for i := len(names) - 1; i >= 0; i-- {
		raw, err := fs.ReadFile(data, names[i])
		if err != nil {
			continue
		}
		d, err := scfiles.LoadDefaults(raw)
		if err != nil {
			log.warnf("%s: %v", names[i], err)
			continue
		}
		return d
	}
	log.warnf("no default keybinds (data/sc-actions-*.json)")
	return nil
}

// versionLess orders "sc-actions-4.9.json" before "sc-actions-4.10.json".
func versionLess(a, b string) bool {
	num := func(s string) []int {
		s = path.Base(s)
		var out []int
		n, in := 0, false
		for _, r := range s {
			if r >= '0' && r <= '9' {
				n, in = n*10+int(r-'0'), true
			} else if in {
				out, n, in = append(out, n), 0, false
			}
		}
		return out
	}
	x, y := num(a), num(b)
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return len(x) < len(y)
}

func (a *App) setupKeys() {
	switch {
	case a.o.Sender != nil:
		a.sender, a.keysOK = a.o.Sender, true
		if r, ok := a.o.Sender.(*keys.Recorder); ok {
			a.recorder = r
		}
	case a.o.DryRun:
		a.recorder = keys.NewRecorder()
		a.recorder.OnEvents = func(ev []keys.Event) {
			s := ""
			for i, e := range ev {
				if i > 0 {
					s += " "
				}
				s += e.String()
			}
			a.log.infof("dry run: keys %s", s)
		}
		a.sender, a.keysOK = a.recorder, true
	default:
		s, err := keys.NewSendInput()
		if err != nil {
			a.log.warnf("the key sender can't start: %v", err)
			a.recorder = keys.NewRecorder() // presses nothing; keeps the path whole
			a.sender = a.recorder
		} else {
			a.sender, a.keysOK = s, true
		}
	}
	opts := keys.PresserOptions{OnReleased: a.onReleased}
	if !a.o.DryRun {
		// The focus check of every press: keys only ever reach Star Citizen.
		opts.Focused = keys.GameFocused
	}
	a.presser = keys.NewPresser(a.sender, opts)
}

// Port is the port the core listens on.
func (a *App) Port() int { return a.port }

// LocalURL is the core on this PC.
func (a *App) LocalURL() string { return "http://localhost:" + strconv.Itoa(a.port) }

// Recorder is the key recorder in a dry run (nil otherwise).
func (a *App) Recorder() *keys.Recorder { return a.recorder }

// Quit stops Run.
func (a *App) Quit() { a.cancel() }

// MockGame is the simulated game in demo mode (nil otherwise).
func (a *App) MockGame() *mockgame.Server { return a.mock }

// Run serves until ctx ends or Quit. Every held key is released before it
// returns, also when something panics.
func (a *App) Run(ctx context.Context) error {
	defer a.releaseAll("quit")
	defer func() {
		if r := recover(); r != nil {
			a.releaseAll("crash")
			panic(r)
		}
	}()
	stop := context.AfterFunc(ctx, a.cancel)
	defer stop()

	cfg := a.cfg.Get()
	a.log.infof("SpoolUp %s on port %d%s", Version, a.port, map[bool]string{true: " (dry run: no keys are pressed)", false: ""}[a.o.DryRun])
	if tok, err := a.devices.LocalToken(); err != nil {
		a.log.warnf("local.json: %v", err)
	} else if err := a.cfg.WriteLocal(a.port, tok); err != nil {
		a.log.warnf("local.json: %v", err)
	}
	a.bridge.init(a)

	if a.o.Demo != "" {
		if err := a.startDemo(a.o.Demo); err != nil {
			return err
		}
	}
	a.runCargo()
	// discovery listens on the network too, so it waits as the server does (quiet.go)
	if cfg.Discoverable && !a.o.NoDiscovery && !a.loopbackOnly() {
		a.startDiscovery()
	}

	a.errc = make(chan error, 1)
	a.lnMu.Lock()
	go a.serve(a.ln)
	a.lnMu.Unlock()
	errc := a.errc
	a.goSafe(a.superviseGame)
	a.goSafe(a.watchFocus)
	a.goSafe(a.alertClock)
	a.goSafe(a.watchdog)
	if a.upd != nil {
		go a.upd.Run(a.ctx)
	}
	shellDone := make(chan struct{})
	go func() { defer close(shellDone); a.o.Shell.Run(a.ctx) }()
	if !a.o.NoWindow {
		a.openWindow()
	}

	var err error
	select {
	case <-a.ctx.Done():
	case err = <-errc:
		a.cancel()
	}
	a.shutdown()
	<-shellDone
	return err
}

// serve serves on ln until it closes. A listener closed to move to the network
// (listenAll) is not an error.
func (a *App) serve(ln net.Listener) {
	if err := a.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		a.lnMu.Lock()
		current := a.ln == ln
		a.lnMu.Unlock()
		if current {
			select {
			case a.errc <- err:
			default:
			}
		}
	}
}

// shutdown lets go of every key first, then says goodbye on the network and
// closes the connections.
func (a *App) shutdown() {
	a.releaseAll("quit")
	a.log.infof("SpoolUp is stopping")
	a.stopDiscovery()
	a.hub.Shutdown()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = a.srv.Shutdown(ctx)
	a.stopTelemetry()
	a.o.Lights.Close()
	if a.mock != nil {
		a.mock.Close()
	}
	a.stopCargo()
	if err := a.cfg.RemoveLocal(); err != nil {
		a.log.warnf("local.json: %v", err)
	}
}

// releaseAll lets go of every hold and every key the sender holds. A key that
// went down must come up, whatever else happens.
func (a *App) releaseAll(why string) {
	if a.disp != nil {
		a.disp.ReleaseAll(why)
	}
	if a.sender != nil {
		a.sender.ReleaseAll()
	}
}

// goSafe runs fn on a goroutine that releases every key if fn panics.
func (a *App) goSafe(fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				a.releaseAll("crash")
				panic(r)
			}
		}()
		fn()
	}()
}

func (a *App) openWindow() {
	if op, ok := a.o.Shell.(WindowOpener); ok {
		op.OpenWindow()
	}
}

func (a *App) startDemo(scenario string) error {
	pass := hex16()
	mo := mockgame.Options{Passphrase: pass, Scenario: scenario, Actions: true,
		Logf: func(format string, args ...any) { a.log.add("debug", format, args...) }}
	if scenario == "haul" && a.cargo != nil {
		// The haul run writes a Game.log for cargo to read, in a folder of
		// its own that goes when SpoolUp quits.
		dir, err := os.MkdirTemp("", "spoolup-haul-")
		if err != nil {
			return fmt.Errorf("demo: %w", err)
		}
		a.cargo.demoDir, a.cargo.demoLog = dir, filepath.Join(dir, "Game.log")
		mo.GameLog = a.cargo.demoLog
	}
	if a.o.demoMock != nil {
		a.o.demoMock(&mo)
	}
	srv, err := mockgame.Start("127.0.0.1:0", mo)
	if err != nil {
		return fmt.Errorf("demo: %w", err)
	}
	a.mock = srv
	a.pass.Store(pass)
	a.log.infof("demo: a simulated game (%s) on %s; keys are recorded, not pressed", scenario, srv.Addr())
	return nil
}

func (a *App) startDiscovery() {
	a.discMu.Lock()
	defer a.discMu.Unlock()
	if a.disc != nil {
		return
	}
	cfg := a.cfg.Get()
	r := discovery.New(discovery.Options{Port: a.port, ID: cfg.PCID, Name: cfg.PCName, Logf: a.log.infof})
	if err := r.Start(); err != nil {
		a.log.warnf("discovery is off: %v", err)
		return
	}
	a.disc = r
}

func (a *App) stopDiscovery() {
	a.discMu.Lock()
	r := a.disc
	a.disc = nil
	a.discMu.Unlock()
	if r != nil {
		r.Stop()
	}
}

// onPress flips the assumed toggle of an action that reached the game, or
// lets the state it changes show at once (state.ExpectFor).
func (a *App) onPress(owner string, act *catalog.Action) {
	s := act.State
	if s == nil {
		return
	}
	if s.Path != "" {
		a.store.Expect(s.Path)
		return
	}
	if s.Assumed == "" {
		return
	}
	if s.Set != nil {
		a.store.SetAssumed(s.Assumed, *s.Set)
	} else {
		a.store.FlipAssumed(s.Assumed)
	}
}

func (a *App) nudge(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
