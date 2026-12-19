package app

import (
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

// bridgeState is what the Bridge page needs that lives nowhere else: the pair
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

type statusInstall struct {
	Channel string `json:"channel"`
	Version string `json:"version"`
	Running bool   `json:"running"`
}

type statusDevice struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Local    bool   `json:"local"`
	Online   bool   `json:"online"`
	LastSeen int64  `json:"lastSeen"`
}

type statusPending struct {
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
		Installs []statusInstall `json:"installs"`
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
		Triggerable   int    `json:"triggerable"`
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
	Devices  []statusDevice  `json:"devices"`
	Pending  []statusPending `json:"pending"`
	Network  netStatus       `json:"network"`
	Lights   LightsStatus    `json:"lights"`
	Settings struct {
		Language     string `json:"language"`
		Discoverable bool   `json:"discoverable"`
		Autostart    bool   `json:"autostart"`
		UpdateCheck  bool   `json:"updateCheck"`
		GameDir      string `json:"gameDir"`
		PCName       string `json:"pcName"`
	} `json:"settings"`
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
	s.Game.Installs = []statusInstall{}
	for _, in := range g.installs {
		s.Game.Installs = append(s.Game.Installs, statusInstall{in.Channel, in.Version, in.Running})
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
	s.Telemetry.HasPassphrase = g.tcfg.HasPassphrase || a.mock != nil
	tstatus := g.status
	facts := g.logFacts
	external := g.tcfg.External || facts.External
	s.Keys.Focus = g.focus
	s.Keys.AdminMismatch = g.running && g.elevated
	g.mu.Unlock()
	if s.Telemetry.State == "" {
		s.Telemetry.State = "off"
	}
	s.Telemetry.Triggerable = a.disp.Triggerable()
	s.Telemetry.Service = facts.Service
	if _, p, err := net.SplitHostPort(a.telemetryAddr()); err == nil {
		s.Telemetry.Port, _ = strconv.Atoi(p)
	}
	paused, _ := a.disp.Paused()
	s.Telemetry.Detail = telemetryDetail(s.Telemetry.State, tstatus, facts, external, s.Telemetry.Triggerable, paused)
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
	s.Devices = []statusDevice{}
	for _, d := range a.devices.List() {
		s.Devices = append(s.Devices, statusDevice{d.ID, d.Name, d.Kind, d.Local, online[d.ID], d.LastSeen.UnixMilli()})
	}
	s.Pending = []statusPending{}
	for _, p := range a.devices.Pending() {
		s.Pending = append(s.Pending, statusPending{p.ID, p.Name, p.Kind, p.PIN, p.Remote})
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
	if a.upd != nil && cfg.UpdateCheck {
		s.Update = a.upd.Info()
	}
	s.Log = a.log.snapshot()
	return s
}

// telemetryDetail is the Bridge's telemetry.detail (PROTOCOL §8): the one
// thing worth a sentence beside the state, most important first.
//
//	unsupported      what answers on the port sent frames far bigger than the game's
//	no-service       Game.log says this build of the game has no telemetry service
//	external         the service accepts connections from the whole network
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

func (a *App) bridgePairNew(w http.ResponseWriter, r *http.Request) {
	a.bridge.mu.Lock()
	a.bridge.code, a.bridge.codeAt = a.devices.MintCode(), time.Now()
	a.bridge.mu.Unlock()
	a.bridgeChanged()
	u := a.lanURLs()[0] + "/?pair=" + a.pairCode()
	web.JSON(w, http.StatusOK, map[string]string{"url": u, "qr": a.qrFor(u)})
}

type idBody struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// idRoute runs fn on a body with an id; gone is the sentence for an unknown id.
func (a *App) idRoute(w http.ResponseWriter, r *http.Request, gone string, fn func(b idBody) error) {
	var b idBody
	if !readBody(w, r, &b) {
		return
	}
	if err := fn(b); err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			web.Error(w, http.StatusNotFound, gone)
			return
		}
		var ue userError
		if errors.As(err, &ue) {
			web.Error(w, http.StatusBadRequest, ue.Error())
			return
		}
		a.log.warnf("%v", err)
		web.Error(w, http.StatusInternalServerError, "SpoolUp couldn't save that change. Check that its folder isn't full or read-only.")
		return
	}
	a.bridgeChanged()
	web.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// userError is a plain sentence for the player, answered with 400.
type userError string

func (e userError) Error() string { return string(e) }

func (a *App) bridgeApprove(w http.ResponseWriter, r *http.Request) {
	a.idRoute(w, r, "That request has expired. Ask the device to try again.", func(b idBody) error { return a.devices.Approve(b.ID) })
}

func (a *App) bridgeDeny(w http.ResponseWriter, r *http.Request) {
	a.idRoute(w, r, "That request has already gone.", func(b idBody) error { return a.devices.Deny(b.ID) })
}

func (a *App) bridgeRevoke(w http.ResponseWriter, r *http.Request) {
	a.idRoute(w, r, "That device is already gone.", func(b idBody) error {
		if err := a.devices.Revoke(b.ID); err != nil {
			return err
		}
		a.closeDevice(b.ID)
		a.log.infof("a device was removed; it has to pair again")
		return nil
	})
}

func (a *App) bridgeRename(w http.ResponseWriter, r *http.Request) {
	a.idRoute(w, r, "That device is gone.", func(b idBody) error {
		name := strings.TrimSpace(b.Name)
		if n := utf8.RuneCountInString(name); n == 0 || n > 40 {
			return userError("Use a name of 1 to 40 characters.")
		}
		return a.devices.Rename(b.ID, name)
	})
}

// installToChange is installFor for the routes that write into the game's
// folder; it answers the request itself when there is nothing to change. The
// demo plays a simulated game but still finds the real install, so it only
// changes files in a game folder the player chose in Settings.
func (a *App) installToChange(w http.ResponseWriter, channel string) (scfiles.Install, bool) {
	in, ok := a.installFor(channel)
	switch {
	case !ok:
		web.Error(w, http.StatusNotFound, noInstall)
	case a.o.Demo != "" && a.cfg.Get().GameDir == "":
		web.Error(w, http.StatusConflict, "The demo leaves Star Citizen's files alone. To try this, choose a game folder in Settings.")
		return scfiles.Install{}, false
	}
	return in, ok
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

// bridgeTelemetry turns the game's telemetry lines in user.cfg on or off. It
// writes a game file only on this click.
func (a *App) bridgeTelemetry(on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Channel string `json:"channel"`
		}
		if !readBody(w, r, &b) {
			return
		}
		in, ok := a.installToChange(w, b.Channel)
		if !ok {
			return
		}
		var changed bool
		var backup, warning string
		var err error
		if on {
			changed, backup, warning, err = scfiles.EnableTelemetry(in, scfiles.EnableOptions{DebugInfo: true})
		} else {
			changed, err = scfiles.DisableTelemetry(in)
		}
		if warning != "" {
			a.log.warnf("%s", warning)
		}
		if err != nil {
			a.log.warnf("telemetry settings for %s: %v", in.Channel, err)
			web.Error(w, http.StatusInternalServerError, "SpoolUp couldn't change Star Citizen's user.cfg: "+plainErr(err))
			return
		}
		if changed {
			verb := map[bool]string{true: "turned on", false: "turned off"}[on]
			a.log.infof("game telemetry %s in %s's user.cfg; the game reads it when it starts", verb, in.Channel)
		}
		a.nudge(a.wake)
		a.bridgeChanged()
		web.JSON(w, http.StatusOK, map[string]any{"ok": true, "changed": changed, "backup": backup != "", "warning": warning})
	}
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

func (a *App) bridgeSettings(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Language     *string `json:"language"`
		Discoverable *bool   `json:"discoverable"`
		Autostart    *bool   `json:"autostart"`
		UpdateCheck  *bool   `json:"updateCheck"`
		GameDir      *string `json:"gameDir"`
		PCName       *string `json:"pcName"`
	}
	if !readBody(w, r, &b) {
		return
	}
	if b.Language != nil && !languages[*b.Language] {
		web.Error(w, http.StatusBadRequest, "SpoolUp speaks English, Spanish, French and German.")
		return
	}
	if b.PCName != nil {
		name := strings.TrimSpace(*b.PCName)
		if n := utf8.RuneCountInString(name); n == 0 || n > 40 {
			web.Error(w, http.StatusBadRequest, "Use a name of 1 to 40 characters.")
			return
		}
		b.PCName = &name
	}
	if b.GameDir != nil {
		dir := strings.TrimSpace(*b.GameDir)
		if dir != "" {
			found, ok := gameFolder(dir)
			if !ok {
				web.Error(w, http.StatusBadRequest, notGameFolder)
				return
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
	})
	a.applySettings(old, cfg)
	if err != nil {
		a.log.warnf("settings: %v", err)
		web.Error(w, http.StatusInternalServerError, "The change works until SpoolUp quits, but it couldn't be saved: "+plainErr(err))
		return
	}
	web.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// applySettings makes a settings change take effect.
func (a *App) applySettings(old, cfg config.Config) {
	if cfg.Discoverable != old.Discoverable || cfg.PCName != old.PCName {
		a.stopDiscovery()
		if cfg.Discoverable && !a.o.NoDiscovery {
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
	a.bridgeChanged()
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

func (a *App) bridgeNetworkFix(w http.ResponseWriter, r *http.Request) {
	if err := fixFirewall(); err != nil {
		a.log.warnf("network: %v", err)
		web.Error(w, http.StatusInternalServerError, sentence(err))
		return
	}
	a.log.infof("network: asked Windows to allow SpoolUp on this network")
	// look again once the player has had time to answer the prompt
	go func() {
		for _, d := range []time.Duration{5 * time.Second, 15 * time.Second} {
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(d):
				a.checkNetwork()
			}
		}
	}()
	web.JSON(w, http.StatusOK, map[string]bool{"ok": true})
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

func (a *App) bridgeLightsDiscover(w http.ResponseWriter, r *http.Request) {
	found, err := a.o.Lights.Discover(r.Context())
	if err != nil {
		web.Error(w, http.StatusBadGateway, sentence(err))
		return
	}
	if found == nil {
		found = []LightFound{}
	}
	web.JSON(w, http.StatusOK, map[string]any{"found": found})
}

func (a *App) bridgeLightsSave(w http.ResponseWriter, r *http.Request) {
	var c LightConfig
	if !readBody(w, r, &c) {
		return
	}
	known := false
	for _, k := range LightKinds {
		known = known || k == c.Kind
	}
	if !known {
		web.Error(w, http.StatusBadRequest, "Choose what kind of light this is.")
		return
	}
	id, err := a.o.Lights.Save(c)
	if err != nil {
		web.Error(w, http.StatusBadRequest, sentence(err))
		return
	}
	a.log.infof("lights: %s saved", c.Kind)
	a.bridgeChanged()
	web.JSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (a *App) bridgeLightsRemove(w http.ResponseWriter, r *http.Request) {
	var b idBody
	if !readBody(w, r, &b) {
		return
	}
	if err := a.o.Lights.Remove(b.ID); err != nil {
		web.Error(w, http.StatusNotFound, sentence(err))
		return
	}
	a.bridgeChanged()
	web.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) bridgeLightsTest(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ID    string `json:"id"`
		Scene string `json:"scene"`
	}
	if !readBody(w, r, &b) {
		return
	}
	if b.Scene == "" {
		b.Scene = "identify"
	}
	ok := false
	for _, s := range LightScenes {
		ok = ok || s == b.Scene
	}
	if !ok {
		web.Error(w, http.StatusBadRequest, "That isn't a scene SpoolUp knows.")
		return
	}
	if err := a.o.Lights.Test(r.Context(), b.ID, b.Scene); err != nil {
		web.Error(w, http.StatusBadGateway, sentence(err))
		return
	}
	web.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------- the PC's own buttons ----------

// bridgeRelease is the Bridge's "release every key" button.
func (a *App) bridgeRelease(w http.ResponseWriter, r *http.Request) {
	a.releaseAll("released")
	a.log.infof("every key released")
	web.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// bridgeShow opens the Bridge window: a second start of SpoolUp asks the
// running one to do this instead of starting again.
func (a *App) bridgeShow(w http.ResponseWriter, r *http.Request) {
	web.JSON(w, http.StatusOK, map[string]any{"ok": true, "core": Version})
	if _, ok := a.o.Shell.(BridgeOpener); !ok && a.o.NoWindow {
		a.log.infof("asked to show the Bridge (started with --no-window): %s", a.BridgeURL())
		return
	}
	go a.openBridge()
}

func (a *App) bridgeQuit(w http.ResponseWriter, r *http.Request) {
	web.JSON(w, http.StatusOK, map[string]bool{"ok": true})
	go func() {
		time.Sleep(100 * time.Millisecond) // let the answer go out
		a.Quit()
	}()
}

// bridgeDeckOpen opens the deck on this PC, already paired: a fresh one-time
// code in the link, as the QR code carries.
func (a *App) bridgeDeckOpen(w http.ResponseWriter, r *http.Request) {
	if err := a.OpenDeck(); err != nil {
		web.Error(w, http.StatusInternalServerError, "SpoolUp couldn't open the deck: "+plainErr(err))
		return
	}
	web.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// OpenDeck opens the deck in the default browser, paired by a one-time code.
func (a *App) OpenDeck() error {
	u := "http://127.0.0.1:" + strconv.Itoa(a.port) + "/?pair=" + a.devices.MintCode()
	if err := openURL(u); err != nil {
		return err
	}
	a.log.infof("opened the deck on this PC")
	return nil
}

// bridgeGameLocate asks Windows for the game's folder (its folder picker, on
// the PC) and remembers it when it holds Star Citizen.
func (a *App) bridgeGameLocate(w http.ResponseWriter, r *http.Request) {
	if !a.picking.TryLock() {
		web.Error(w, http.StatusConflict, "The folder picker is already open. Look for it behind this window.")
		return
	}
	defer a.picking.Unlock()
	dir, err := pickFolder("Choose the StarCitizen folder (the one with LIVE in it)", a.cfg.Get().GameDir)
	switch {
	case errors.Is(err, errCanceled):
		web.JSON(w, http.StatusOK, map[string]any{"ok": true, "gameDir": "", "canceled": true})
		return
	case err != nil:
		web.Error(w, http.StatusInternalServerError, "Windows couldn't show the folder picker. Type the folder in Settings instead.")
		return
	}
	found, ok := gameFolder(dir)
	if !ok {
		web.Error(w, http.StatusBadRequest, notGameFolder)
		return
	}
	old := a.cfg.Get()
	cfg, err := a.cfg.Update(func(c *config.Config) { c.GameDir = found })
	a.applySettings(old, cfg)
	if err != nil {
		a.log.warnf("settings: %v", err)
	}
	a.log.infof("Star Citizen folder chosen")
	web.JSON(w, http.StatusOK, map[string]any{"ok": true, "gameDir": found})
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
		a.log.infof("%s asks to connect; allow or deny it in the Bridge", p.Name)
		a.o.Shell.Notify("SpoolUp", p.Name+" wants to connect · "+p.PIN)
	}
	a.bridgeChanged()
}
