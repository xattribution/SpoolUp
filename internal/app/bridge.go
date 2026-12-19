package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"spoolup/internal/auth"
	"spoolup/internal/config"
	"spoolup/internal/discovery"
	"spoolup/internal/qr"
	"spoolup/internal/scfiles"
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
	at       time.Time
	running  bool
}

// codeLife: the code on show is replaced before auth.CodeTTL runs out, so a
// QR code someone is about to scan is never one minute from expiring.
const codeLife = auth.CodeTTL - time.Minute

func (b *bridgeState) init(a *App) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.changed = make(chan struct{})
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
	svg := code.SVG(qr.SVGOptions{})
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
		EnabledInFile bool   `json:"enabledInFile"`
		ActionsInFile bool   `json:"actionsInFile"`
		HasPassphrase bool   `json:"hasPassphrase"`
		Triggerable   int    `json:"triggerable"`
	} `json:"telemetry"`
	Keys struct {
		OK            bool `json:"ok"`
		Binds         int  `json:"binds"`
		Custom        int  `json:"custom"`
		Cleared       int  `json:"cleared"`
		Focus         bool `json:"focus"`
		AdminMismatch bool `json:"adminMismatch"`
		DryRun        bool `json:"dryRun"`
	} `json:"keys"`
	Devices  []statusDevice  `json:"devices"`
	Pending  []statusPending `json:"pending"`
	Network  netStatus       `json:"network"`
	Lights   any             `json:"lights"`
	Settings struct {
		Language     string `json:"language"`
		Discoverable bool   `json:"discoverable"`
		Autostart    bool   `json:"autostart"`
		UpdateCheck  bool   `json:"updateCheck"`
		GameDir      string `json:"gameDir"`
	} `json:"settings"`
	Update struct {
		Available bool   `json:"available"`
		Version   string `json:"version"`
	} `json:"update"`
	Log []LogLine `json:"log"`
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
	if g.active != nil {
		s.Game.Channel, s.Game.Version = g.active.Channel, g.active.Version
	}
	s.Game.Running = g.running
	s.Telemetry.State = g.link.Telemetry
	s.Telemetry.EnabledInFile, s.Telemetry.ActionsInFile = g.tcfg.Enabled, g.tcfg.Actions
	s.Telemetry.HasPassphrase = g.tcfg.HasPassphrase || a.mock != nil
	s.Keys.Focus = g.focus
	s.Keys.AdminMismatch = g.running && g.elevated
	g.mu.Unlock()
	if s.Telemetry.State == "" {
		s.Telemetry.State = "off"
	}
	s.Telemetry.Triggerable = a.disp.Triggerable()
	bs := a.disp.BindStats()
	s.Keys.OK = a.keysOK
	s.Keys.Binds, s.Keys.Custom, s.Keys.Cleared = bs.Binds, bs.Custom, bs.Cleared
	s.Keys.DryRun = a.o.DryRun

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
	s.Settings.Language, s.Settings.Discoverable, s.Settings.Autostart = cfg.Language, cfg.Discoverable, cfg.Autostart
	s.Settings.UpdateCheck, s.Settings.GameDir = cfg.UpdateCheck, cfg.GameDir
	// SEAM: the update check (GitHub releases, when updateCheck is on) is not
	// part of the core yet; "available" stays false.
	s.Log = a.log.snapshot()
	return s
}

func (a *App) checkNetwork() {
	public, fw := networkStatus()
	a.bridge.mu.Lock()
	changed := a.bridge.net.Public != public || a.bridge.net.Firewall != fw
	a.bridge.net = netStatus{Public: public, Firewall: fw, at: time.Now()}
	a.bridge.mu.Unlock()
	if changed {
		a.bridgeChanged()
	}
}

func (a *App) bridgeStatus(w http.ResponseWriter, r *http.Request) {
	web.JSON(w, http.StatusOK, a.status())
}

// bridgeEvents streams the status as server-sent events whenever it changes.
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

func (a *App) idRoute(w http.ResponseWriter, r *http.Request, fn func(b idBody) error) {
	var b idBody
	if err := readBody(r, &b); err != nil {
		web.WriteError(w, err)
		return
	}
	if err := fn(b); err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			web.Error(w, http.StatusNotFound, "not found")
			return
		}
		web.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.bridgeChanged()
	web.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) bridgeApprove(w http.ResponseWriter, r *http.Request) {
	a.idRoute(w, r, func(b idBody) error { return a.devices.Approve(b.ID) })
}

func (a *App) bridgeDeny(w http.ResponseWriter, r *http.Request) {
	a.idRoute(w, r, func(b idBody) error { return a.devices.Deny(b.ID) })
}

func (a *App) bridgeRevoke(w http.ResponseWriter, r *http.Request) {
	a.idRoute(w, r, func(b idBody) error {
		if err := a.devices.Revoke(b.ID); err != nil {
			return err
		}
		a.closeDevice(b.ID)
		a.log.infof("a device was removed")
		return nil
	})
}

func (a *App) bridgeRename(w http.ResponseWriter, r *http.Request) {
	a.idRoute(w, r, func(b idBody) error { return a.devices.Rename(b.ID, b.Name) })
}

// bridgeTelemetry turns the game's telemetry lines in user.cfg on or off. It
// is the only code that writes a game file, and only on this click.
func (a *App) bridgeTelemetry(on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Channel string `json:"channel"`
		}
		if err := readBody(r, &b); err != nil {
			web.WriteError(w, err)
			return
		}
		a.game.mu.Lock()
		var in *scfiles.Install
		for i := range a.game.installs {
			x := a.game.installs[i]
			if x.Channel == b.Channel || (b.Channel == "" && in == nil) {
				in = &x
			}
		}
		a.game.mu.Unlock()
		if in == nil {
			web.Error(w, http.StatusNotFound, "no such Star Citizen install")
			return
		}
		var changed bool
		var backup string
		var err error
		if on {
			changed, backup, err = scfiles.EnableTelemetry(*in, scfiles.EnableOptions{DebugInfo: true})
		} else {
			changed, err = scfiles.DisableTelemetry(*in)
		}
		if err != nil {
			a.log.warnf("telemetry settings for %s: %v", in.Channel, err)
			web.Error(w, http.StatusInternalServerError, err.Error())
			return
		}
		if changed {
			verb := map[bool]string{true: "turned on", false: "turned off"}[on]
			a.log.infof("game telemetry %s in %s's user.cfg; the game reads it when it starts", verb, in.Channel)
		}
		a.nudge(a.wake)
		a.bridgeChanged()
		web.JSON(w, http.StatusOK, map[string]any{"ok": true, "changed": changed, "backup": backup != ""})
	}
}

func (a *App) bridgeSettings(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Language     *string `json:"language"`
		Discoverable *bool   `json:"discoverable"`
		Autostart    *bool   `json:"autostart"`
		UpdateCheck  *bool   `json:"updateCheck"`
		GameDir      *string `json:"gameDir"`
		PCName       *string `json:"pcName"`
	}
	if err := readBody(r, &b); err != nil {
		web.WriteError(w, err)
		return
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
	if err != nil {
		a.log.warnf("settings: %v", err)
	}
	if cfg.Discoverable != old.Discoverable || cfg.PCName != old.PCName {
		a.stopDiscovery()
		if cfg.Discoverable && !a.o.NoDiscovery {
			a.startDiscovery()
		}
	}
	if cfg.Autostart != old.Autostart {
		if err := setAutostart(cfg.Autostart); err != nil {
			a.log.warnf("start with Windows: %v", err)
		}
	}
	if cfg.GameDir != old.GameDir {
		a.nudge(a.wake)
	}
	a.bridgeChanged()
	web.JSON(w, http.StatusOK, map[string]bool{"ok": err == nil})
}

func (a *App) bridgeNetworkFix(w http.ResponseWriter, r *http.Request) {
	if err := fixFirewall(); err != nil {
		a.log.warnf("network: %v", err)
		web.Error(w, http.StatusInternalServerError, err.Error())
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

// SEAM: the lights routes go to Options.Lights, which does nothing until the
// lights package exists.
func (a *App) bridgeLightsDiscover(w http.ResponseWriter, r *http.Request) {
	if err := a.o.Lights.Discover(r.Context()); err != nil {
		web.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.bridgeChanged()
	web.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) bridgeLightsSave(w http.ResponseWriter, r *http.Request) {
	var raw json.RawMessage
	if err := readBody(r, &raw); err != nil {
		web.WriteError(w, err)
		return
	}
	if err := a.o.Lights.Save(raw); err != nil {
		web.Error(w, http.StatusBadRequest, err.Error())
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
	if err := readBody(r, &b); err != nil {
		web.WriteError(w, err)
		return
	}
	if err := a.o.Lights.Test(b.ID, b.Scene); err != nil {
		web.Error(w, http.StatusNotImplemented, err.Error())
		return
	}
	web.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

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
	if a.o.NoWindow {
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
		a.log.infof("%s wants to connect (PIN %s)", p.Name, p.PIN)
		a.o.Shell.Notify("SpoolUp", p.Name+" wants to connect · "+p.PIN)
	}
	a.bridgeChanged()
}
