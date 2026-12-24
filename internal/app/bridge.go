package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"spoolup/internal/auth"
	"spoolup/internal/config"
	"spoolup/internal/discovery"
	"spoolup/internal/profile"
	"spoolup/internal/qr"
	"spoolup/internal/scfiles"
	"spoolup/internal/telemetry"
	"spoolup/internal/update"
	"spoolup/internal/web"
)

// bridgeState is what the window needs that lives nowhere else: the pair
// code on show, its QR code, the network check, and the change signal for
// the event stream.
type bridgeState struct {
	mu       sync.Mutex
	code     string
	codeAt   time.Time
	qrURL    string
	qrSVG    string
	notified map[string]bool

	ver     uint64
	changed chan struct{} // closed and replaced on every change
	pending bool          // a change is waiting for the debounce

	net netStatus
}

// netStatus is the network check (Windows only), cached: it runs PowerShell.
type netStatus struct {
	Public   bool   `json:"public"`
	Firewall string `json:"firewall"` // ok, blocked, unknown
	Name     string `json:"name"`     // the connected network's name ("Home Wi-Fi"), "" unknown
	at       time.Time
	running  bool
	hasRule  bool // an inbound firewall rule names the executable
}

// codeLife: the code on show is replaced before auth.CodeTTL runs out, so a
// QR code someone is about to scan is never one minute from expiring.
const codeLife = auth.CodeTTL - time.Minute

func (b *bridgeState) init(a *App) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.changed == nil {
		b.changed = make(chan struct{})
	}
	b.notified = map[string]bool{}
	b.net.Firewall = "unknown"
	b.code, b.codeAt = a.devices.MintCode(), time.Now()
}

// bridgeChanged tells the event stream, at most every 200 ms.
func (a *App) bridgeChanged() {
	b := &a.bridge
	b.mu.Lock()
	if b.changed == nil || b.pending {
		b.mu.Unlock()
		return
	}
	b.pending = true
	b.mu.Unlock()
	time.AfterFunc(200*time.Millisecond, func() {
		b.mu.Lock()
		b.pending = false
		b.ver++
		close(b.changed)
		b.changed = make(chan struct{})
		b.mu.Unlock()
	})
}

func (a *App) pairCode() string {
	b := &a.bridge
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.code == "" || time.Since(b.codeAt) > codeLife {
		b.code, b.codeAt = a.devices.MintCode(), time.Now()
	}
	return b.code
}

// lanURLs are the addresses decks can reach this PC at, best first.
func (a *App) lanURLs() []string {
	// Listening on one address (--listen 127.0.0.1), that's the only one
	// that answers.
	if ip := net.ParseIP(a.o.Listen); ip != nil && !ip.IsUnspecified() {
		return []string{"http://" + net.JoinHostPort(ip.String(), strconv.Itoa(a.port))}
	}
	var out []string
	for _, ip := range discovery.LANAddrs() {
		if ip.To4() == nil {
			continue
		}
		out = append(out, "http://"+ip.String()+":"+strconv.Itoa(a.port))
	}
	if len(out) == 0 {
		out = append(out, a.LocalURL())
	}
	return out
}

// qrFor draws the pair link with no quiet zone: the Bridge sets the code on a
// light tile of its own, which is the margin scanners need.
func (a *App) qrFor(u string) string {
	b := &a.bridge
	b.mu.Lock()
	if b.qrURL == u {
		s := b.qrSVG
		b.mu.Unlock()
		return s
	}
	b.mu.Unlock()
	code, err := qr.Encode(u)
	if err != nil {
		return ""
	}
	svg := code.SVG(qr.SVGOptions{Quiet: -1})
	b.mu.Lock()
	b.qrURL, b.qrSVG = u, svg
	b.mu.Unlock()
	return svg
}

// ---------- status ----------

type StatusInstall struct {
	Channel string `json:"channel"`
	Version string `json:"version"`
	Running bool   `json:"running"`
}

type StatusDevice struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Local    bool   `json:"local"`
	Online   bool   `json:"online"`
	LastSeen int64  `json:"lastSeen"`
}

type StatusPending struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	PIN  string `json:"pin"`
	Addr string `json:"addr"`
}

// Status is the Bridge's whole picture (PROTOCOL §8).
type Status struct {
	Core string   `json:"core"`
	PC   pcInfo   `json:"pc"`
	Port int      `json:"port"`
	URLs []string `json:"urls"`
	Pair struct {
		URL string `json:"url"`
		QR  string `json:"qr"`
	} `json:"pair"`
	Game struct {
		Installs []StatusInstall `json:"installs"`
		Channel  string          `json:"channel"`
		Version  string          `json:"version"`
		Running  bool            `json:"running"`
	} `json:"game"`
	Telemetry struct {
		State         string `json:"state"`
		Supported     *bool  `json:"supported"` // null: can't tell yet
		EnabledInFile bool   `json:"enabledInFile"`
		ActionsInFile bool   `json:"actionsInFile"`
		HasPassphrase bool   `json:"hasPassphrase"`
		// SavedPassphrase: the player pasted one (SavePassphrase).
		SavedPassphrase bool `json:"savedPassphrase"`
		// NeedPassphrase: the game runs with telemetry on, and neither its
		// files nor the player gave SpoolUp the passphrase.
		NeedPassphrase bool `json:"needPassphrase"`
		// Restart: SpoolUp changed the game's settings while it ran; they count
		// from its next start.
		Restart     bool `json:"restart"`
		Triggerable int  `json:"triggerable"`
		// Detail says more about the state, as a word the Bridge translates:
		// see telemetryDetail.
		Detail string `json:"detail"`
		// Service is what this session's Game.log says about the game's
		// telemetry service: "" (nothing), running, none, stopped.
		Service string `json:"service"`
		// Port is the port on 127.0.0.1 the telemetry client connects to.
		Port int `json:"port"`
	} `json:"telemetry"`
	Keys struct {
		OK               bool `json:"ok"`
		Binds            int  `json:"binds"`
		Custom           int  `json:"custom"`
		Cleared          int  `json:"cleared"`
		Focus            bool `json:"focus"`
		AdminMismatch    bool `json:"adminMismatch"`
		DryRun           bool `json:"dryRun"`
		NeedProfile      int  `json:"needProfile"`
		ProfileInstalled bool `json:"profileInstalled"`
	} `json:"keys"`
	Devices  []StatusDevice  `json:"devices"`
	Pending  []StatusPending `json:"pending"`
	Network  netStatus       `json:"network"`
	Lights   LightsStatus    `json:"lights"`
	Settings struct {
		Language     string `json:"language"`
		Discoverable bool   `json:"discoverable"`
		Autostart    bool   `json:"autostart"`
		UpdateCheck  bool   `json:"updateCheck"`
		GameDir      string `json:"gameDir"`
		PCName       string `json:"pcName"`
		Cargo        struct {
			On        bool `json:"on"`
			Log       bool `json:"log"`
			Wallet    bool `json:"wallet"`
			Community bool `json:"community"`
		} `json:"cargo"`
		Assistant struct {
			On       bool `json:"on"`
			Run      bool `json:"run"`
			Location bool `json:"location"`
			Wallet   bool `json:"wallet"`
			Player   bool `json:"player"`
			Propose  bool `json:"propose"`
			// File is where an MCP client finds the port and token (when on).
			File string `json:"file,omitempty"`
		} `json:"assistant"`
	} `json:"settings"`
	// Fleet: SpoolUp Cargo's ship count and the RSI hangar window.
	Fleet struct {
		On         bool          `json:"on"`
		Ships      int           `json:"ships"`
		HangarOpen bool          `json:"hangarOpen"`
		Last       *HangarResult `json:"last,omitempty"`
	} `json:"fleet"`
	Update update.Info `json:"update"`
	Log    []LogLine   `json:"log"`
}

func (a *App) status() *Status {
	cfg := a.cfg.Get()
	s := &Status{Core: Version, PC: pcInfo{cfg.PCID, cfg.PCName}, Port: a.port, URLs: a.lanURLs()}
	s.Pair.URL = s.URLs[0] + "/?pair=" + a.pairCode()
	s.Pair.QR = a.qrFor(s.Pair.URL)

	g := &a.game
	g.mu.Lock()
	s.Game.Installs = []StatusInstall{}
	for _, in := range g.installs {
		s.Game.Installs = append(s.Game.Installs, StatusInstall{in.Channel, in.Version, in.Running})
	}
	var active *scfiles.Install
	if g.active != nil {
		in := *g.active
		active = &in
		s.Game.Channel, s.Game.Version = in.Channel, in.Version
	}
	// The demo's simulated game is running as far as anything on screen is concerned.
	s.Game.Running = g.running || a.mock != nil
	s.Telemetry.State = g.link.Telemetry
	s.Telemetry.EnabledInFile, s.Telemetry.ActionsInFile = g.tcfg.Enabled, g.tcfg.Actions
	saved := a.savedPassphrase() != ""
	s.Telemetry.SavedPassphrase = saved
	s.Telemetry.HasPassphrase = g.tcfg.HasPassphrase || saved || a.mock != nil
	tstatus := g.status
	facts := g.logFacts
	s.Telemetry.Restart = g.running && g.restart && g.link.Telemetry != "live"
	external := g.tcfg.External || facts.External
	s.Keys.Focus = g.focus
	s.Keys.AdminMismatch = g.running && g.elevated
	g.mu.Unlock()
	if s.Telemetry.State == "" {
		s.Telemetry.State = "off"
	}
	s.Telemetry.NeedPassphrase = a.mock == nil && s.Game.Running && !s.Telemetry.HasPassphrase &&
		(s.Telemetry.EnabledInFile || s.Telemetry.State == "denied" || tstatus == telemetry.Unavailable)
	s.Telemetry.Triggerable = a.disp.Triggerable()
	s.Telemetry.Service = facts.Service
	if _, p, err := net.SplitHostPort(a.telemetryAddr()); err == nil {
		s.Telemetry.Port, _ = strconv.Atoi(p)
	}
	paused, _ := a.disp.Paused()
	s.Telemetry.Detail = telemetryDetail(s.Telemetry.State, tstatus, facts, external, s.Telemetry.Triggerable, paused)
	if s.Telemetry.State == "live" && a.disp.ActionsOff() != "" && (s.Telemetry.Detail == "" || s.Telemetry.Detail == "actions-paused") {
		// the game answers every trigger FAILED: its Game Telemetry Actions option is off
		s.Telemetry.Detail = "actions-off"
	}
	if a.mock != nil {
		yes := true
		s.Telemetry.Supported = &yes
	} else {
		s.Telemetry.Supported = telemetrySupported(s.Game.Version, tstatus, s.Telemetry.Triggerable)
	}
	bs := a.disp.BindStats()
	s.Keys.OK = a.keysOK
	s.Keys.Binds, s.Keys.Custom, s.Keys.Cleared = bs.Binds, bs.Custom, bs.Cleared
	s.Keys.DryRun = a.o.DryRun
	if active != nil {
		s.Keys.NeedProfile = a.needProfile(s.Telemetry.State, s.Telemetry.Supported, s.Telemetry.EnabledInFile && s.Telemetry.ActionsInFile)
		s.Keys.ProfileInstalled = profile.Installed(active.Dir)
	}

	online := map[string]bool{}
	a.sessMu.Lock()
	for _, x := range a.sessions {
		online[x.c.DeviceID] = true
	}
	a.sessMu.Unlock()
	s.Devices = []StatusDevice{}
	for _, d := range a.devices.List() {
		s.Devices = append(s.Devices, StatusDevice{d.ID, d.Name, d.Kind, d.Local, online[d.ID], d.LastSeen.UnixMilli()})
	}
	s.Pending = []StatusPending{}
	for _, p := range a.devices.Pending() {
		s.Pending = append(s.Pending, StatusPending{p.ID, p.Name, p.Kind, p.PIN, p.Remote})
	}
	a.bridge.mu.Lock()
	s.Network = a.bridge.net
	stale := time.Since(a.bridge.net.at) > time.Minute && !a.bridge.net.running
	if stale {
		a.bridge.net.running = true
	}
	a.bridge.mu.Unlock()
	if stale {
		go a.checkNetwork()
	}
	s.Lights = a.o.Lights.Status()
	if s.Lights.Outputs == nil {
		s.Lights.Outputs = []LightOutput{}
	}
	s.Settings.Language, s.Settings.Discoverable, s.Settings.Autostart = cfg.Language, cfg.Discoverable, cfg.Autostart
	s.Settings.UpdateCheck, s.Settings.GameDir, s.Settings.PCName = cfg.UpdateCheck, cfg.GameDir, cfg.PCName
	cg, as := cfg.Cargo, cfg.Assistant
	s.Settings.Cargo.On, s.Settings.Cargo.Log, s.Settings.Cargo.Wallet, s.Settings.Cargo.Community = cg.On, cg.Log, cg.Wallet, cg.Community
	s.Settings.Assistant.On, s.Settings.Assistant.Run, s.Settings.Assistant.Location = as.On, as.Run, as.Location
	s.Settings.Assistant.Wallet, s.Settings.Assistant.Player, s.Settings.Assistant.Propose = as.Wallet, as.Player, as.Propose
	if as.On {
		s.Settings.Assistant.File = filepath.Join(a.cfg.Dir(), AssistantFile)
	}
	if a.upd != nil && cfg.UpdateCheck {
		s.Update = a.upd.Info()
	}
	a.fleetStatus(s)
	s.Log = a.log.snapshot()
	return s
}

// telemetryDetail is the Bridge's telemetry.detail (PROTOCOL §8): the one
// thing worth a sentence beside the state, most important first.
//
//	unsupported      what answers on the port sent frames far bigger than the game's
//	no-service       Game.log says this build of the game has no telemetry service
//	external         the service accepts connections from the whole network
//	actions-off      the game answers every trigger FAILED (its Game Telemetry Actions
//	                 option is off); presses go by keys (set by Status, not here)
//	actions-paused   the game left a press unanswered; presses go by keys for a while
//	no-actions-yet   live, but the game lists no actions yet (not in the world)
func telemetryDetail(state string, client telemetry.Status, facts scfiles.GameLogFacts, external bool, triggerable int, paused bool) string {
	live := state == "live" || state == "stale"
	switch {
	case client == telemetry.Unsupported:
		return "unsupported"
	case facts.Service == scfiles.ServiceNone && !live:
		return "no-service"
	case external:
		return "external"
	case state == "live" && paused:
		return "actions-paused"
	case state == "live" && triggerable == 0:
		return "no-actions-yet"
	}
	return ""
}

// needProfile counts the buttons the SpoolUp keybind profile would make work:
// catalog actions with a profile key that no route reaches now. An action
// the game lists counts as reached while telemetry is live, and, while it
// isn't, when the player turned telemetry and its actions on for a game that
// has them (it will be reached once the game runs).
func (a *App) needProfile(tstate string, supported *bool, actionsInFile bool) int {
	soon := tstate != "live" && supported != nil && *supported && actionsInFile
	n := 0
	for _, act := range a.cat.Actions() {
		if act.ProfileKey == "" {
			continue
		}
		if combo, _ := a.disp.Bind(act.ID); combo != "" {
			continue
		}
		if a.disp.Listed(act.ID) || (soon && act.Trigger) {
			continue
		}
		n++
	}
	return n
}

func (a *App) checkNetwork() {
	ns := networkStatus()
	if ns.hasRule {
		if exe, err := os.Executable(); err == nil {
			a.rememberRule(exe)
		}
	}
	if a.loopbackOnly() {
		// Listening on this PC only (a quiet first start): once a rule lets decks in,
		// move to the network; until then decks can't reach it, whatever the profile.
		// A check that can't tell doesn't undo the player's yes in Windows' prompt.
		if ns.Firewall == "ok" || (ns.Firewall == "unknown" && a.netAllowed.Load()) {
			if err := a.listenAll(); err != nil {
				a.log.warnf("network: %v", err)
			}
		} else if ns.Firewall != "blocked" {
			ns.Firewall = "blocked"
		}
	}
	a.bridge.mu.Lock()
	old := a.bridge.net
	changed := old.Public != ns.Public || old.Firewall != ns.Firewall || old.Name != ns.Name
	ns.at = time.Now()
	a.bridge.net = ns
	a.bridge.mu.Unlock()
	if changed {
		a.bridgeChanged()
	}
}

func (a *App) bridgeStatus(w http.ResponseWriter, r *http.Request) {
	web.JSON(w, http.StatusOK, a.status())
}

// bridgeEvents streams the whole status as server-sent events whenever it
// changes: every message is complete, so a page never merges partial data.
func (a *App) bridgeEvents(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()
	for {
		a.bridge.mu.Lock()
		next := a.bridge.changed
		a.bridge.mu.Unlock()
		data, err := json.Marshal(a.status())
		if err != nil {
			return
		}
		_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return
		}
		if rc.Flush() != nil {
			return
		}
	wait:
		select {
		case <-r.Context().Done():
			return
		case <-a.ctx.Done():
			return
		case <-next:
		case <-keepAlive.C:
			_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil || rc.Flush() != nil {
				return
			}
			goto wait
		}
	}
}

func (a *App) bridgeQR(w http.ResponseWriter, r *http.Request) {
	u := a.lanURLs()[0] + "/?pair=" + a.pairCode()
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(a.qrFor(u)))
}

// NewPairCode replaces the code on show, so the QR code a stranger may have
// seen stops working.
func (a *App) NewPairCode() {
	a.bridge.mu.Lock()
	a.bridge.code, a.bridge.codeAt = a.devices.MintCode(), time.Now()
	a.bridge.mu.Unlock()
	a.bridgeChanged()
}

func (a *App) bridgePairNew(w http.ResponseWriter, r *http.Request) {
	a.NewPairCode()
	u := a.lanURLs()[0] + "/?pair=" + a.pairCode()
	web.JSON(w, http.StatusOK, map[string]string{"url": u, "qr": a.qrFor(u)})
}

type idBody struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// idRoute runs fn on a body with an id.
func (a *App) idRoute(w http.ResponseWriter, r *http.Request, fn func(b idBody) error) {
	var b idBody
	if !readBody(w, r, &b) {
		return
	}
	answer(w, fn(b), okBody)
}

// deviceChange turns a devices-store error into the player's sentence; gone
// is the one for an id that no longer exists.
func (a *App) deviceChange(err error, gone string) error {
	switch {
	case err == nil:
		a.bridgeChanged()
		return nil
	case errors.Is(err, auth.ErrNotFound):
		return fail(http.StatusNotFound, gone)
	}
	var f *Failure
	if errors.As(err, &f) {
		return err
	}
	a.log.warnf("%v", err)
	return fail(http.StatusInternalServerError, "Couldn't save. Check that SpoolUp's folder isn't full or read-only.")
}

// ApproveDevice lets a device that asked to connect in.
func (a *App) ApproveDevice(id string) error {
	return a.deviceChange(a.devices.Approve(id), "Request expired. Connect the device again.")
}

// DenyDevice turns a device's request down.
func (a *App) DenyDevice(id string) error {
	return a.deviceChange(a.devices.Deny(id), "Request already answered.")
}

// RemoveDevice forgets a paired device and closes its connections.
func (a *App) RemoveDevice(id string) error {
	err := a.devices.Revoke(id)
	if err == nil {
		a.closeDevice(id)
		a.log.infof("a device was removed; it has to pair again")
	}
	return a.deviceChange(err, "Device already removed.")
}

// RenameDevice gives a paired device a new name (1 to 40 characters).
func (a *App) RenameDevice(id, name string) error {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > 40 {
		return fail(http.StatusBadRequest, "Use a name of 1 to 40 characters.")
	}
	return a.deviceChange(a.devices.Rename(id, name), "That device is gone.")
}

func (a *App) bridgeApprove(w http.ResponseWriter, r *http.Request) {
	a.idRoute(w, r, func(b idBody) error { return a.ApproveDevice(b.ID) })
}

func (a *App) bridgeDeny(w http.ResponseWriter, r *http.Request) {
	a.idRoute(w, r, func(b idBody) error { return a.DenyDevice(b.ID) })
}

func (a *App) bridgeRevoke(w http.ResponseWriter, r *http.Request) {
	a.idRoute(w, r, func(b idBody) error { return a.RemoveDevice(b.ID) })
}

func (a *App) bridgeRename(w http.ResponseWriter, r *http.Request) {
	a.idRoute(w, r, func(b idBody) error { return a.RenameDevice(b.ID, b.Name) })
}

// installToChange is installFor for the actions that write into the game's
// folder. The demo plays a simulated game but still finds the real install,
// so it only changes files in a game folder the player chose in Settings.
func (a *App) installToChange(channel string) (scfiles.Install, error) {
	in, ok := a.installFor(channel)
	switch {
	case !ok:
		return in, fail(http.StatusNotFound, noInstall)
	case a.o.Demo != "" && a.cfg.Get().GameDir == "":
		return scfiles.Install{}, fail(http.StatusConflict, "Not in the demo. Choose a game folder in Settings.")
	}
	return in, nil
}

// installFor picks the install a route means: the channel named, or with no
// channel the active one (the running one, else the first).
func (a *App) installFor(channel string) (scfiles.Install, bool) {
	a.game.mu.Lock()
	defer a.game.mu.Unlock()
	if channel == "" {
		if a.game.active != nil {
			return *a.game.active, true
		}
		return scfiles.Install{}, false
	}
	for _, x := range a.game.installs {
		if strings.EqualFold(x.Channel, channel) {
			return x, true
		}
	}
	return scfiles.Install{}, false
}

const noInstall = "SpoolUp can't find that copy of Star Citizen. Choose its folder in Settings."

// SetTelemetry turns the game's telemetry lines in user.cfg on or off. It
// writes a game file only on the player's click.
func (a *App) SetTelemetry(channel string, on bool) (TelemetryResult, error) {
	in, err := a.installToChange(channel)
	if err != nil {
		return TelemetryResult{}, err
	}
	var res TelemetryResult
	var backup string
	if on {
		res.Changed, backup, res.Warning, err = scfiles.EnableTelemetry(in, scfiles.EnableOptions{DebugInfo: true})
	} else {
		res.Changed, err = scfiles.DisableTelemetry(in)
	}
	res.Backup = backup != ""
	if res.Warning != "" {
		a.log.warnf("%s", res.Warning)
	}
	if err != nil {
		a.log.warnf("telemetry settings for %s: %v", in.Channel, err)
		return res, fail(http.StatusInternalServerError, "SpoolUp couldn't change Star Citizen's user.cfg: "+plainErr(err))
	}
	if res.Changed {
		a.game.mu.Lock()
		a.game.restart = on && a.game.running
		a.game.mu.Unlock()
		verb := map[bool]string{true: "turned on", false: "turned off"}[on]
		a.log.infof("game telemetry %s in %s's user.cfg; the game reads it when it starts", verb, in.Channel)
	}
	a.nudge(a.wake)
	a.bridgeChanged()
	return res, nil
}

func (a *App) bridgeTelemetry(on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Channel string `json:"channel"`
		}
		if !readBody(w, r, &b) {
			return
		}
		res, err := a.SetTelemetry(b.Channel, on)
		answer(w, err, map[string]any{"ok": true, "changed": res.Changed, "backup": res.Backup, "warning": res.Warning})
	}
}

func (a *App) bridgePassphrase(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Passphrase string `json:"passphrase"`
	}
	if !readBody(w, r, &b) {
		return
	}
	answer(w, a.SavePassphrase(b.Passphrase), okBody)
}

// plainErr turns a file error into the end of a sentence without the path
// details a player can't act on.
func plainErr(err error) string {
	switch {
	case errors.Is(err, os.ErrPermission):
		return "Windows didn't allow it. Close Star Citizen and try again."
	case errors.Is(err, os.ErrNotExist):
		return "the folder is gone."
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error() + "."
	}
	s := strings.TrimPrefix(err.Error(), "scfiles: ")
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

var languages = map[string]bool{"": true, "en": true, "es": true, "fr": true, "de": true}

// ChangeSettings checks and applies a settings change. A change that works
// but couldn't be saved still takes effect for this session.
func (a *App) ChangeSettings(b SettingsChange) error {
	if b.Language != nil && !languages[*b.Language] {
		return fail(http.StatusBadRequest, "Language not available. Use en, es, fr or de.")
	}
	if b.PCName != nil {
		name := strings.TrimSpace(*b.PCName)
		if n := utf8.RuneCountInString(name); n == 0 || n > 40 {
			return fail(http.StatusBadRequest, "Use a name of 1 to 40 characters.")
		}
		b.PCName = &name
	}
	if b.GameDir != nil {
		dir := strings.TrimSpace(*b.GameDir)
		if dir != "" {
			found, ok := gameFolder(dir)
			if !ok {
				return fail(http.StatusBadRequest, notGameFolder)
			}
			dir = found
		}
		b.GameDir = &dir
	}
	old := a.cfg.Get()
	cfg, err := a.cfg.Update(func(c *config.Config) {
		if b.Language != nil {
			c.Language = *b.Language
		}
		if b.Discoverable != nil {
			c.Discoverable = *b.Discoverable
		}
		if b.Autostart != nil {
			c.Autostart = *b.Autostart
		}
		if b.UpdateCheck != nil {
			c.UpdateCheck = *b.UpdateCheck
		}
		if b.GameDir != nil {
			c.GameDir = *b.GameDir
		}
		if b.PCName != nil {
			c.PCName = *b.PCName
		}
		if g := b.Cargo; g != nil {
			setIf(&c.Cargo.On, g.On)
			setIf(&c.Cargo.Log, g.Log)
			setIf(&c.Cargo.Wallet, g.Wallet)
			setIf(&c.Cargo.Community, g.Community)
		}
		if s := b.Assistant; s != nil {
			setIf(&c.Assistant.On, s.On)
			setIf(&c.Assistant.Run, s.Run)
			setIf(&c.Assistant.Location, s.Location)
			setIf(&c.Assistant.Wallet, s.Wallet)
			setIf(&c.Assistant.Player, s.Player)
			setIf(&c.Assistant.Propose, s.Propose)
		}
	})
	a.applySettings(old, cfg)
	if err != nil {
		a.log.warnf("settings: %v", err)
		return fail(http.StatusInternalServerError, "Applied until SpoolUp quits; not saved: "+plainErr(err))
	}
	return nil
}

func (a *App) bridgeSettings(w http.ResponseWriter, r *http.Request) {
	var b SettingsChange
	if !readBody(w, r, &b) {
		return
	}
	answer(w, a.ChangeSettings(b), okBody)
}

// applySettings makes a settings change take effect.
func (a *App) applySettings(old, cfg config.Config) {
	if cfg.Discoverable != old.Discoverable || cfg.PCName != old.PCName {
		a.stopDiscovery()
		if cfg.Discoverable && !a.o.NoDiscovery && !a.loopbackOnly() {
			a.startDiscovery()
		}
	}
	if cfg.Autostart != old.Autostart {
		if err := a.setAutostart(cfg.Autostart); err != nil {
			a.log.warnf("start with Windows: %v", err)
		}
	}
	if cfg.GameDir != old.GameDir {
		a.nudge(a.wake)
	}
	if cfg.UpdateCheck && !old.UpdateCheck && a.upd != nil {
		a.upd.Nudge()
	}
	if cfg.Assistant.On != old.Assistant.On {
		if err := a.writeAssistantFile(cfg.Assistant.On); err != nil {
			a.log.warnf("assistant: %v", err)
		}
		a.log.infof("assistant (MCP): %s", map[bool]string{true: "on", false: "off"}[cfg.Assistant.On])
	}
	if cfg.Cargo != old.Cargo && a.cargo != nil {
		// On or off, the cargo root follows at once (published, as always, from
		// cargo's own goroutine).
		a.cargo.eng.Refresh()
	}
	a.bridgeChanged()
}

func setIf(dst *bool, v *bool) {
	if v != nil {
		*dst = *v
	}
}

func (a *App) setAutostart(on bool) error {
	if a.o.Autostart != nil {
		return a.o.Autostart(on)
	}
	return setAutostart(on)
}

const notGameFolder = "That folder doesn't hold Star Citizen. Choose the StarCitizen folder (the one with LIVE in it)."

// gameFolder checks that dir holds the game: a channel folder, the StarCitizen
// folder, or the Roberts Space Industries folder above it. It returns the
// folder to remember.
func gameFolder(dir string) (string, bool) {
	dir = filepath.Clean(dir)
	if len(scfiles.FindInstallsIn(dir, "")) > 0 {
		return dir, true
	}
	if sc := filepath.Join(dir, "StarCitizen"); len(scfiles.FindInstallsIn(sc, "")) > 0 {
		return sc, true
	}
	return "", false
}

// FixNetwork asks Windows (one elevation prompt) to let decks reach SpoolUp,
// then looks at the network again once the player has had time to answer.
func (a *App) FixNetwork() error {
	if err := fixFirewall(); err != nil {
		a.log.warnf("network: %v", err)
		return fail(http.StatusInternalServerError, sentence(err))
	}
	a.log.infof("network: asked Windows to allow SpoolUp on this network")
	a.netAllowed.Store(true)
	if exe, err := os.Executable(); err == nil {
		a.rememberRule(exe)
	}
	go func() {
		for _, d := range []time.Duration{time.Second, 4 * time.Second, 15 * time.Second} {
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(d):
				a.checkNetwork()
			}
		}
	}()
	return nil
}

func (a *App) bridgeNetworkFix(w http.ResponseWriter, r *http.Request) {
	answer(w, a.FixNetwork(), okBody)
}

// sentence makes an error read as a sentence.
func sentence(err error) string {
	s := strings.TrimSpace(err.Error())
	if s == "" {
		return "Something went wrong."
	}
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ---------- lights ----------

// DiscoverLights looks for lights on the network and on this PC.
func (a *App) DiscoverLights(ctx context.Context) ([]LightFound, error) {
	found, err := a.o.Lights.Discover(ctx)
	if err != nil {
		return nil, fail(http.StatusBadGateway, sentence(err))
	}
	if found == nil {
		found = []LightFound{}
	}
	return found, nil
}

// SaveLight adds a light (empty ID) or changes one, and returns its id.
func (a *App) SaveLight(c LightConfig) (string, error) {
	known := false
	for _, k := range LightKinds {
		known = known || k == c.Kind
	}
	if !known {
		return "", fail(http.StatusBadRequest, "Choose what kind of light this is.")
	}
	id, err := a.o.Lights.Save(c)
	if err != nil {
		return "", fail(http.StatusBadRequest, sentence(err))
	}
	a.log.infof("lights: %s saved", c.Kind)
	a.bridgeChanged()
	return id, nil
}

// RemoveLight forgets a light.
func (a *App) RemoveLight(id string) error {
	if err := a.o.Lights.Remove(id); err != nil {
		return fail(http.StatusNotFound, sentence(err))
	}
	a.bridgeChanged()
	return nil
}

// TestLight shows a scene on one light ("" is identify).
func (a *App) TestLight(ctx context.Context, id, scene string) error {
	if scene == "" {
		scene = "identify"
	}
	ok := false
	for _, s := range LightScenes {
		ok = ok || s == scene
	}
	if !ok {
		return fail(http.StatusBadRequest, "Unknown scene.")
	}
	if err := a.o.Lights.Test(ctx, id, scene); err != nil {
		return fail(http.StatusBadGateway, sentence(err))
	}
	return nil
}

func (a *App) bridgeLightsDiscover(w http.ResponseWriter, r *http.Request) {
	found, err := a.DiscoverLights(r.Context())
	answer(w, err, map[string]any{"found": found})
}

func (a *App) bridgeLightsSave(w http.ResponseWriter, r *http.Request) {
	var c LightConfig
	if !readBody(w, r, &c) {
		return
	}
	id, err := a.SaveLight(c)
	answer(w, err, map[string]any{"ok": true, "id": id})
}

func (a *App) bridgeLightsRemove(w http.ResponseWriter, r *http.Request) {
	var b idBody
	if !readBody(w, r, &b) {
		return
	}
	answer(w, a.RemoveLight(b.ID), okBody)
}

func (a *App) bridgeLightsTest(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ID    string `json:"id"`
		Scene string `json:"scene"`
	}
	if !readBody(w, r, &b) {
		return
	}
	answer(w, a.TestLight(r.Context(), b.ID, b.Scene), okBody)
}

// ---------- the PC's own buttons ----------

// bridgeRelease is the Bridge's "release every key" button.
func (a *App) bridgeRelease(w http.ResponseWriter, r *http.Request) {
	a.releaseAll("released")
	a.log.infof("every key released")
	web.JSON(w, http.StatusOK, okBody)
}

// bridgeShow shows SpoolUp's window: a second start of SpoolUp asks the
// running one to do this instead of starting again.
func (a *App) bridgeShow(w http.ResponseWriter, r *http.Request) {
	web.JSON(w, http.StatusOK, map[string]any{"ok": true, "core": Version})
	go a.openWindow()
}

func (a *App) bridgeQuit(w http.ResponseWriter, r *http.Request) {
	web.JSON(w, http.StatusOK, okBody)
	go func() {
		time.Sleep(100 * time.Millisecond) // let the answer go out
		a.Quit()
	}()
}

// bridgeDeckOpen opens the deck on this PC, already paired: a fresh one-time
// code in the link, as the QR code carries.
func (a *App) bridgeDeckOpen(w http.ResponseWriter, r *http.Request) {
	answer(w, a.OpenDeck(), okBody)
}

// OpenDeck opens the deck in the default browser, paired by a one-time code.
func (a *App) OpenDeck() error {
	u := "http://127.0.0.1:" + strconv.Itoa(a.port) + "/?pair=" + a.devices.MintCode()
	if err := openURL(u); err != nil {
		return fail(http.StatusInternalServerError, "SpoolUp couldn't open the deck: "+plainErr(err))
	}
	a.log.infof("opened the deck on this PC")
	return nil
}

// LocateGame asks Windows for the game's folder (its folder picker, on the
// PC) and remembers it when it holds Star Citizen.
func (a *App) LocateGame() (string, error) {
	if !a.picking.TryLock() {
		return "", fail(http.StatusConflict, "The folder picker is already open.")
	}
	defer a.picking.Unlock()
	dir, err := pickFolder("Choose the StarCitizen folder (the one with LIVE in it)", a.cfg.Get().GameDir)
	switch {
	case errors.Is(err, errCanceled):
		return "", errCanceled
	case err != nil:
		return "", fail(http.StatusInternalServerError, "Couldn't open the folder picker. Type the folder in Settings.")
	}
	found, ok := gameFolder(dir)
	if !ok {
		return "", fail(http.StatusBadRequest, notGameFolder)
	}
	old := a.cfg.Get()
	cfg, err := a.cfg.Update(func(c *config.Config) { c.GameDir = found })
	a.applySettings(old, cfg)
	if err != nil {
		a.log.warnf("settings: %v", err)
	}
	a.log.infof("Star Citizen folder chosen")
	return found, nil
}

func (a *App) bridgeGameLocate(w http.ResponseWriter, r *http.Request) {
	dir, err := a.LocateGame()
	if errors.Is(err, errCanceled) {
		web.JSON(w, http.StatusOK, map[string]any{"ok": true, "gameDir": "", "canceled": true})
		return
	}
	answer(w, err, map[string]any{"ok": true, "gameDir": dir})
}

// onPending tells the shell about a device that asks to connect.
func (a *App) onPending() {
	list := a.devices.Pending()
	b := &a.bridge
	var fresh []auth.PendingRequest
	b.mu.Lock()
	if b.notified == nil {
		b.notified = map[string]bool{}
	}
	live := map[string]bool{}
	for _, p := range list {
		live[p.ID] = true
		if !b.notified[p.ID] {
			b.notified[p.ID] = true
			fresh = append(fresh, p)
		}
	}
	for id := range b.notified {
		if !live[id] {
			delete(b.notified, id)
		}
	}
	b.mu.Unlock()
	for _, p := range fresh {
		a.log.infof("%s asks to connect; allow or deny it in SpoolUp's window", p.Name)
		if pn, ok := a.o.Shell.(PendingNotifier); ok {
			pn.NotifyPending(p.Name, p.PIN)
		} else {
			a.o.Shell.Notify("SpoolUp", p.Name+" wants to connect · "+p.PIN)
		}
	}
	a.bridgeChanged()
}
