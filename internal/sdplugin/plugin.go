// Package sdplugin is SpoolUp's Stream Deck plugin: keys and dials that show
// the game's live state from the SpoolUp core and press its actions.
//
// Everything runs on one loop goroutine: Stream Deck events, core messages
// and the plugin's own timers are queued to it, so the plugin's state needs
// no locks. Nothing polls: a key is redrawn when what it shows changes, and
// the only timer is for the next moment some key will look different (a
// transition frame, a flashing lamp, a word that times out).
//
// The rules that keep it safe next to an online game (PROTOCOL §7): one
// press per deliberate key press or dial push; a dial's rotation only
// chooses; following the game only changes the page shown; nothing presses
// on a timer, except that a danger action fires once its key has been held
// for armFor, which is the player's own deliberate hold.
package sdplugin

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"spoolup/internal/sdplugin/core"
	"spoolup/internal/sdplugin/render"
	"spoolup/internal/sdplugin/streamdeck"
)

// PluginUUID is the plugin; action UUIDs are PluginUUID + "." + a kind.
const PluginUUID = "com.spoolup.deck"

// The action kinds (the last part of each action UUID).
const (
	KindAction      = "action"
	KindGauge       = "gauge"
	KindLamp        = "lamp"
	KindAlerts      = "alerts"
	KindQuantum     = "quantum"
	KindShields     = "shields"
	KindInfo        = "info"
	KindStation     = "station"
	KindStatus      = "status"
	DialInstruments = "dial.instruments"
	DialShip        = "dial.ship"
	DialPower       = "dial.power"
	DialQuantum     = "dial.quantum"
	DialOpmode      = "dial.opmode"
	DialCamera      = "dial.camera"
	KindView        = "view"
)

// minPaint keeps every key and strip segment within Stream Deck's limit of
// ten image updates a second.
const minPaint = 100 * time.Millisecond

// Sender sends a command to the Stream Deck app.
type Sender interface{ Send(v any) error }

// Link is the plugin's side of the core client.
type Link interface {
	Act(id, ph string) (int64, error)
	AckAlert(id string) error
}

// Options wire a Plugin.
type Options struct {
	SD         Sender
	PluginUUID string // the registration UUID: the context of plugin-wide commands
	Info       streamdeck.Info
	Data       *Data
	Core       Link
	Logf       func(format string, args ...any)
	Now        func() time.Time
}

// profileFor names the bundled SpoolUp profile for each Stream Deck model
// (its DeviceType); the manifest's Profiles list the same names.
var profileFor = map[int]string{
	0:  "profiles/SpoolUp",
	1:  "profiles/SpoolUp Mini",
	2:  "profiles/SpoolUp XL",
	7:  "profiles/SpoolUp Plus",
	9:  "profiles/SpoolUp Neo",
	13: "profiles/SpoolUp Plus XL",
}

// ProfileFor is the bundled profile for a DeviceType ("" when there is none).
func ProfileFor(deviceType int) string { return profileFor[deviceType] }

type settings struct {
	Action  string   `json:"action"`
	Field   string   `json:"field"`
	Low     *float64 `json:"low"`
	Crit    *float64 `json:"crit"`
	Press   string   `json:"press"`
	Lamp    string   `json:"lamp"`
	Station string   `json:"station"`
	// Page is set by the profile generator on every key of the SpoolUp
	// profile, so a key appearing tells the plugin which page its deck shows.
	Page *int `json:"page"`
	// Sel is the choice a dial starts on.
	Sel *int `json:"sel"`
	// Fn is what a Camera dial does (cameraFns' ids).
	Fn string `json:"fn"`
	// Slot is a View key's saved view, "1" to "9".
	Slot string `json:"slot"`
}

type key struct {
	ctx     string
	kind    string
	device  string
	encoder bool
	s       settings
	run     keyRun
	sel     int

	shown     string // the image last sent
	pending   string // an image waiting for its turn
	lastPaint time.Time
	due       time.Time // the face changes on its own at this time
}

type device struct {
	id      string
	typ     int
	page    int // the SpoolUp profile page shown, -1 unknown
	visible int // SpoolUp keys of the profile on screen
	follow  bool
}

// sent is an act waiting for its ack: the key that sent it and the action.
type sent struct{ ctx, id string }

// Plugin is the running plugin.
type Plugin struct {
	o  Options
	in chan func()

	keys     map[string]*key
	devices  map[string]*device
	cat      *Catalog
	tree     *Tree
	online   bool
	rtt      time.Duration
	alerts   map[string]*alertEntry
	acks     map[int64]sent // act counter → the key and action it pressed
	trip     float64
	context  string // the station the game's context asked for last
	noFollow map[string]bool
	build    string // the core's build (hello), to notice an update

	cache      map[render.Face]string
	stripCache map[render.Strip]string

	timer   *time.Timer
	timerAt time.Time
}

// New returns a plugin; Run serves it.
func New(o Options) *Plugin {
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Data == nil {
		o.Data = &Data{Icons: render.Icons{}, Catalog: newCatalog(nil, nil, "")}
	}
	if o.PluginUUID == "" {
		o.PluginUUID = PluginUUID
	}
	p := &Plugin{o: o, in: make(chan func(), 1024), keys: map[string]*key{}, devices: map[string]*device{},
		cat: o.Data.Catalog, tree: NewTree(), alerts: map[string]*alertEntry{}, acks: map[int64]sent{},
		noFollow: map[string]bool{}, cache: map[render.Face]string{}, stripCache: map[render.Strip]string{}}
	for _, d := range o.Info.Devices {
		p.devices[d.ID] = &device{id: d.ID, typ: d.Type, page: -1, follow: true}
	}
	return p
}

// Run processes events until ctx ends.
func (p *Plugin) Run(ctx context.Context) {
	p.send(streamdeck.GetGlobalSettings(p.o.PluginUUID))
	for {
		var wake <-chan time.Time
		if p.timer != nil {
			wake = p.timer.C
		}
		select {
		case <-ctx.Done():
			p.releaseAll()
			return
		case fn := <-p.in:
			fn()
		case <-wake:
			p.timer, p.timerAt = nil, time.Time{}
			p.tick()
		}
		p.schedule()
	}
}

// post queues fn on the loop; safe from any goroutine.
func (p *Plugin) post(fn func()) { p.in <- fn }

// HandleSD queues one Stream Deck event.
func (p *Plugin) HandleSD(e streamdeck.Event) { p.post(func() { p.onSD(e) }) }

// HandleCore queues one core event.
func (p *Plugin) HandleCore(e core.Event) { p.post(func() { p.onCore(e) }) }

func (p *Plugin) send(v any) {
	if err := p.o.SD.Send(v); err != nil {
		p.o.Logf("stream deck: %v", err)
	}
}

func (p *Plugin) log(format string, args ...any) {
	p.o.Logf(format, args...)
	p.send(streamdeck.LogMessage("SpoolUp: "+format, args...))
}

// ---------- Stream Deck events ----------

func kindOf(action string) string { return strings.TrimPrefix(action, PluginUUID+".") }

func (p *Plugin) onSD(e streamdeck.Event) {
	var pl streamdeck.Payload
	if len(e.Payload) > 0 {
		_ = json.Unmarshal(e.Payload, &pl)
	}
	k := p.keys[e.Context]
	switch e.Event {
	case "willAppear":
		if k == nil {
			k = &key{ctx: e.Context, kind: kindOf(e.Action), device: e.Device, encoder: pl.Controller == "Encoder"}
			p.keys[e.Context] = k
			p.applySettings(k, pl.Settings)
			if k.s.Sel != nil {
				k.sel = *k.s.Sel
			}
			if i := cameraFnIndex(k.s.Fn); i >= 0 {
				k.sel = i
			}
		} else {
			p.applySettings(k, pl.Settings)
		}
		if k.s.Page != nil {
			if d := p.device(e.Device); d != nil {
				d.visible++
				d.page = *k.s.Page
				p.refreshDevice(e.Device)
			}
		}
		k.shown = "" // a key that (re)appears shows its manifest image until drawn
		p.refresh(k)
	case "willDisappear":
		if k == nil {
			return
		}
		p.letGo(k)
		if k.s.Page != nil {
			if d := p.device(k.device); d != nil && d.visible > 0 {
				d.visible--
			}
		}
		delete(p.keys, e.Context)
	case "didReceiveSettings":
		if k != nil {
			p.applySettings(k, pl.Settings)
			if i := cameraFnIndex(k.s.Fn); i >= 0 {
				k.sel = i
			}
			p.refresh(k)
		}
	case "keyDown", "dialDown":
		if k != nil {
			p.down(k)
		}
	case "keyUp", "dialUp":
		if k != nil {
			p.up(k)
		}
	case "dialRotate":
		// Rotation only chooses what the dial shows or would press, except
		// on a Camera dial, whose detents are steps the player turns: one
		// press per detent, at most ten a second.
		if k == nil || pl.Ticks == 0 {
			return
		}
		if k.kind == DialCamera {
			p.step(k, pl.Ticks)
			return
		}
		k.sel += pl.Ticks
		p.refresh(k)
	case "touchTap":
		if k != nil {
			k.sel++
			p.refresh(k)
		}
	case "deviceDidConnect", "deviceDidChange":
		d := p.device(e.Device)
		if d == nil {
			d = &device{id: e.Device, page: -1, follow: !p.noFollow[e.Device]}
			p.devices[e.Device] = d
		}
		if e.DeviceInfo != nil {
			d.typ = e.DeviceInfo.Type
		}
	case "didReceiveGlobalSettings":
		var g struct {
			Settings struct {
				NoFollow map[string]bool `json:"noFollow"`
			} `json:"settings"`
		}
		_ = json.Unmarshal(e.Payload, &g)
		if g.Settings.NoFollow != nil {
			p.noFollow = g.Settings.NoFollow
		}
		for id, d := range p.devices {
			d.follow = !p.noFollow[id]
		}
		p.refreshAll()
	case "propertyInspectorDidAppear":
		p.sendPI(e.Context, e.Action)
	case "sendToPlugin":
		var m struct {
			T string `json:"t"`
		}
		_ = json.Unmarshal(e.Payload, &m)
		if m.T == "catalog" {
			p.sendPI(e.Context, e.Action)
		}
	case "systemDidWakeUp":
		for _, k := range p.keys {
			k.shown = ""
		}
		p.refreshAll()
	}
}

func (p *Plugin) device(id string) *device { return p.devices[id] }

func (p *Plugin) applySettings(k *key, raw json.RawMessage) {
	var s settings
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &s)
	}
	// a key keeps the page it was placed on even if the inspector saves
	// settings without it
	if s.Page == nil {
		s.Page = k.s.Page
	}
	// the choices the property inspector shows before anything is picked
	switch {
	case k.kind == KindGauge && s.Field == "":
		s.Field = "hull"
	case k.kind == KindInfo && s.Field == "":
		s.Field = "location"
	case k.kind == KindLamp && s.Lamp == "":
		s.Lamp = "pwr"
	case k.kind == KindStation && s.Station == "":
		s.Station = "follow"
	case k.kind == KindView && s.Slot == "":
		s.Slot = "1"
	}
	k.s = s
}

// sendPI gives a property inspector what it needs to offer choices.
func (p *Plugin) sendPI(ctx, action string) {
	type pa struct {
		ID    string            `json:"id"`
		Label string            `json:"label"`
		Short string            `json:"short"`
		Cat   string            `json:"cat"`
		Tone  string            `json:"tone,omitempty"`
		Mode  string            `json:"mode,omitempty"`
		I18n  map[string]string `json:"i18n,omitempty"`
	}
	acts := make([]pa, 0, len(p.cat.Actions))
	for _, a := range p.cat.Actions {
		acts = append(acts, pa{a.ID, a.Label, a.Short, a.Cat, a.Tone, a.Mode, a.I18n})
	}
	type opt struct {
		ID    string          `json:"id"`
		Label string          `json:"label"`
		I18n  json.RawMessage `json:"i18n,omitempty"`
		Low   float64         `json:"low,omitempty"`
		Crit  float64         `json:"crit,omitempty"`
		Unit  string          `json:"unit,omitempty"`
	}
	var fs, ls, is, ss []opt
	for _, f := range fields {
		unit := ""
		if f.Ratio {
			unit = "%"
		}
		fs = append(fs, opt{ID: f.ID, Label: f.Label, Low: f.Low, Crit: f.Crit, Unit: unit})
	}
	for _, l := range lamps {
		ls = append(ls, opt{ID: l.ID, Label: l.Code + " · " + l.Label})
	}
	for _, i := range infoFields {
		is = append(is, opt{ID: i.ID, Label: i.Label})
	}
	for _, s := range p.cat.Stations {
		ss = append(ss, opt{ID: s.ID, Label: s.Label, I18n: s.I18n})
	}
	for _, e := range extraPages {
		ss = append(ss, opt{ID: e.ID, Label: e.Label})
	}
	var cams []opt
	for _, f := range cameraFns {
		cams = append(cams, opt{ID: f.ID, Label: f.Name})
	}
	lang := p.o.Info.Application.Language
	words := map[string]string{}
	if d := p.o.Data.I18n[lang]; d != nil {
		for _, c := range p.cat.categories() {
			if w, ok := d[catName(c)]; ok {
				words[catName(c)] = w
			}
		}
	}
	p.send(streamdeck.SendToPropertyInspector(ctx, action, map[string]any{
		"t": "catalog", "actions": acts, "fields": fs, "lamps": ls, "info": is, "stations": ss, "camera": cams,
		"words": words, "online": p.online,
	}))
}

// catName is a category's English name, as data/i18n.json keys it.
func catName(c string) string {
	switch c {
	case "ifcs":
		return "Flight assists"
	case "foot":
		return "On foot"
	}
	if c == "" {
		return ""
	}
	return strings.ToUpper(c[:1]) + c[1:]
}

// ---------- presses ----------

// pressAction is the catalog action a key presses, "" for none.
func (p *Plugin) pressAction(k *key) string {
	switch k.kind {
	case KindAction:
		return k.s.Action
	case KindGauge, KindShields, KindInfo, KindLamp:
		return k.s.Press
	case KindQuantum, DialQuantum:
		return engageAction
	case DialPower:
		return powerSystems[((k.sel%3)+3)%3].Action
	case DialOpmode:
		n := len(opModes)
		return opModes[((k.sel%n)+n)%n].Action
	case DialCamera:
		return cameraFn(k.sel).Push
	}
	return ""
}

// slot is a View key's saved view, "" when it has none.
func (k *key) slot() string {
	if len(k.s.Slot) == 1 && k.s.Slot[0] >= '1' && k.s.Slot[0] <= '9' {
		return k.s.Slot
	}
	return ""
}

// armedAt is when a key held down presses by itself: a danger action once
// held for armFor, a View key's save once held for saveAfter. Zero: never.
// Either is the player's own deliberate hold, the only press not started by
// a key going down or up.
func (p *Plugin) armedAt(k *key) time.Time {
	if !k.run.down || k.run.fired || !p.online {
		return time.Time{}
	}
	if k.kind == KindView {
		if k.slot() == "" {
			return time.Time{}
		}
		return k.run.downAt.Add(saveAfter)
	}
	if a := p.cat.Get(k.run.pressID); a != nil && a.Tone == "danger" {
		return k.run.downAt.Add(armFor)
	}
	return time.Time{}
}

// step is one detent of a Camera dial: one press of the way it turned,
// unless the last one was less than stepEvery ago (then it is dropped).
func (p *Plugin) step(k *key, ticks int) {
	now := p.o.Now()
	f := cameraFn(k.sel)
	id, dir := f.Inc, int8(1)
	if ticks < 0 {
		id, dir = f.Dec, -1
	}
	k.run.stepDir, k.run.stepUntil = dir, now.Add(stepShow)
	switch {
	case !p.online:
		k.run.flash, k.run.flashUntil = "OFFLINE", now.Add(flashFor)
	case !k.run.lastStep.IsZero() && now.Sub(k.run.lastStep) < stepEvery:
		// too soon after the last: dropped, not queued
	default:
		k.run.lastStep = now
		if n, err := p.o.Core.Act(id, "tap"); err != nil {
			k.run.flash, k.run.flashUntil = "OFFLINE", now.Add(flashFor)
		} else {
			p.acks[n] = sent{k.ctx, id}
		}
	}
	p.refresh(k)
}

func (p *Plugin) down(k *key) {
	now := p.o.Now()
	if k.run.down {
		return // a bounce: one press per press, however many downs arrive
	}
	k.run.down, k.run.downAt, k.run.fired, k.run.holdSent = true, now, false, false
	switch k.kind {
	case KindAlerts:
		w := p.world()
		if top, _ := topAlert(w); top != nil {
			top.Acked = true
			if p.online {
				_ = p.o.Core.AckAlert(top.ID)
			}
		}
		p.refreshKind(KindAlerts)
	case KindStation:
		p.station(k)
	case KindView:
		// pressed when it comes up (load) or once held (save)
		k.run.pressID = ""
		if !p.online {
			k.run.note, k.run.noteUntil = "Offline", now.Add(noteFor)
		}
		p.refresh(k)
		return
	}
	id := p.pressAction(k)
	k.run.pressID = id
	if id == "" {
		p.refresh(k)
		return
	}
	a := p.cat.Get(id)
	if !p.online {
		k.run.note, k.run.noteUntil = "Offline", now.Add(noteFor)
		p.refresh(k)
		return
	}
	if a != nil && a.Tone == "danger" {
		// armed now, pressed once the hold reaches armFor (tick)
		p.refresh(k)
		return
	}
	p.fire(k, a, id)
}

// fire sends the one press of a key: a tap, or the start of a hold.
func (p *Plugin) fire(k *key, a *Action, id string) {
	k.run.fired = true
	ph := "tap"
	if a != nil && a.Mode == "hold" {
		ph = "down"
	}
	n, err := p.o.Core.Act(id, ph)
	if err != nil {
		k.run.note, k.run.noteUntil = "Offline", p.o.Now().Add(noteFor)
	} else {
		p.acks[n] = sent{k.ctx, id}
		k.run.holdSent = ph == "down"
	}
	p.refresh(k)
}

func (p *Plugin) up(k *key) {
	if !k.run.down {
		return
	}
	k.run.down = false
	if k.kind == KindView {
		// a short press loads the view; a long one already saved it
		if !k.run.fired && p.online && k.slot() != "" {
			p.fire(k, p.cat.Get(loadViewAction+k.slot()), loadViewAction+k.slot())
		}
		p.refresh(k)
		return
	}
	id := k.run.pressID
	a := p.cat.Get(id)
	if a != nil && a.Tone == "danger" && !k.run.fired && p.online {
		k.run.note, k.run.noteUntil = "Hold", p.o.Now().Add(noteFor)
	}
	p.letGo(k)
	p.refresh(k)
}

// letGo ends a hold that is still down: a key that went down must come up.
func (p *Plugin) letGo(k *key) {
	if k.run.holdSent {
		k.run.holdSent = false
		if _, err := p.o.Core.Act(k.run.pressID, "up"); err != nil {
			p.o.Logf("release of %s: %v (the core releases it when the link drops)", k.run.pressID, err)
		}
	}
	k.run.down = false
}

func (p *Plugin) releaseAll() {
	for _, k := range p.keys {
		p.letGo(k)
	}
}

// station switches the key's deck to a page of the SpoolUp profile.
func (p *Plugin) station(k *key) {
	d := p.device(k.device)
	if d == nil {
		return
	}
	n := p.cat.Pages()
	switch k.s.Station {
	case "follow":
		d.follow = !d.follow
		if d.follow {
			delete(p.noFollow, d.id)
			// following again: go where the game is now
			if i := p.cat.StationIndex(p.context); i >= 0 && i != d.page {
				p.switchPage(d, i)
			}
		} else {
			p.noFollow[d.id] = true
		}
		p.send(streamdeck.SetGlobalSettings(p.o.PluginUUID, map[string]any{"noFollow": p.noFollow}))
		p.refreshDevice(d.id)
	case "next", "prev":
		if n == 0 {
			return
		}
		cur := max(d.page, 0)
		step := 1
		if k.s.Station == "prev" {
			step = -1
		}
		p.switchPage(d, ((cur+step)%n+n)%n)
	case "more":
		if i := p.cat.PageIndex(morePage(d.page, p.cat)); i >= 0 {
			p.switchPage(d, i)
		}
	default:
		if i := p.cat.PageIndex(k.s.Station); i >= 0 {
			p.switchPage(d, i)
		}
	}
}

func (p *Plugin) switchPage(d *device, page int) {
	prof := ProfileFor(d.typ)
	if prof == "" {
		return
	}
	p.send(streamdeck.SwitchToProfile(p.o.PluginUUID, d.id, prof, page))
	d.page = page
	p.refreshDevice(d.id)
}

// follow moves following decks to the station the game's context asks for,
// when that changes. A page the player chose stays until the context does.
func (p *Plugin) follow() {
	cs := contextStation(p.cat, p.tree)
	if cs == p.context {
		return
	}
	p.context = cs
	i := p.cat.StationIndex(cs)
	if i < 0 {
		return
	}
	for _, d := range p.devices {
		// only decks showing the SpoolUp profile: following never takes a
		// deck away from another profile, nor from the Camera page, where
		// the player is filming
		if d.follow && d.visible > 0 && d.page != i && !p.cat.extra(d.page) {
			p.switchPage(d, i)
		}
	}
}

// ---------- core events ----------

func (p *Plugin) onCore(e core.Event) {
	switch e.Kind {
	case core.Connected:
		p.online = true
		p.acks = map[int64]sent{}
	case core.Disconnected:
		p.online = false
		p.tree.Clear()
		p.alerts = map[string]*alertEntry{}
		p.rtt = 0
		p.context = ""
		for _, k := range p.keys {
			// the core released our holds when the link dropped
			k.run.holdSent = false
		}
	case core.RTT:
		p.rtt = e.RTT
		p.refreshKind(KindStatus)
		return
	case core.Message:
		if !p.message(e.Raw) {
			return
		}
	}
	p.refreshAll()
	if p.online {
		p.follow()
	}
}

// message applies one core message; it reports whether keys may need a redraw.
func (p *Plugin) message(raw []byte) bool {
	var m struct {
		T      string          `json:"t"`
		S      map[string]any  `json:"s"`
		D      map[string]any  `json:"d"`
		Alerts []rawAlert      `json:"alerts"`
		A      *rawAlert       `json:"a"`
		N      json.RawMessage `json:"n"`
		OK     bool            `json:"ok"`
		Err    string          `json:"err"`
		V      int             `json:"v"`
		Core   string          `json:"core"`
		Build  string          `json:"build"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return false
	}
	now := p.o.Now()
	switch m.T {
	case "hello":
		if m.V > core.ProtocolVersion {
			p.log("SpoolUp speaks protocol %d; this plugin knows %d and keeps to it", m.V, core.ProtocolVersion)
		}
		if m.Build != p.build {
			// another SpoolUp than last time (an update): its catalog and
			// words may differ, so every key is drawn again from scratch
			if p.build != "" {
				p.log("SpoolUp %s (build %s) replaced build %s; redrawing every key", m.Core, m.Build, p.build)
			}
			p.build = m.Build
			p.cache = map[render.Face]string{}
			p.stripCache = map[render.Strip]string{}
			for _, k := range p.keys {
				k.shown = ""
			}
			return true
		}
		return false
	case "catalog":
		if c, err := ParseCatalog(raw); err == nil && len(c.Actions) > 0 {
			// An older SpoolUp may not know an action this plugin's profiles
			// use (the camera actions): the key keeps its look from the
			// bundled catalog, and the core answers its press.
			if b := p.o.Data.Catalog; b != nil {
				extra := c.Actions
				for _, a := range b.Actions {
					if c.Get(a.ID) == nil {
						extra = append(extra, a)
					}
				}
				c = newCatalog(extra, c.Stations, c.Rev)
			}
			p.cat = c
		}
	case "snap":
		p.tree.Reset(m.S)
		p.alerts = map[string]*alertEntry{}
		for i := range m.Alerts {
			p.alert(&m.Alerts[i], now)
		}
	case "p":
		p.tree.Patch(m.D)
	case "alert":
		if m.A == nil {
			return false
		}
		p.alert(m.A, now)
	case "ack":
		var n int64
		_ = json.Unmarshal(m.N, &n)
		s, ok := p.acks[n]
		delete(p.acks, n)
		if !ok || m.OK {
			return false
		}
		if k := p.keys[s.ctx]; k != nil {
			k.run.flash, k.run.flashUntil = refusal(m.Err, p.cat.Get(s.id), p.tree), now.Add(flashFor)
			p.refresh(k)
		}
		return false
	default:
		return false
	}
	// the longest ETA of this jump, for the progress ring
	if p.tree.Str("ship.q.state") == "travel" {
		if eta, ok := p.tree.Num("ship.q.eta"); ok && eta > p.trip {
			p.trip = eta
		}
	} else {
		p.trip = 0
	}
	return true
}

type rawAlert struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Sev  string `json:"sev"`
	On   bool   `json:"on"`
	Text string `json:"text"`
	TTL  int64  `json:"ttl"`
}

func (p *Plugin) alert(a *rawAlert, now time.Time) {
	if !a.On {
		delete(p.alerts, a.ID)
		return
	}
	e := &alertEntry{ID: a.ID, Key: a.Key, Sev: sevLevel(a.Sev), Text: a.Text, Since: now}
	if a.TTL > 0 {
		e.Until = now.Add(time.Duration(a.TTL) * time.Millisecond)
	}
	p.alerts[a.ID] = e
}

// ---------- drawing ----------

func (p *Plugin) world() *world {
	w := &world{t: p.tree, cat: p.cat, online: p.online, rtt: p.rtt, now: p.o.Now(), trip: p.trip}
	for _, a := range p.alerts {
		w.alerts = append(w.alerts, a)
	}
	return w
}

func (p *Plugin) refreshAll() {
	w := p.world()
	for _, k := range p.keys {
		p.refreshIn(w, k)
	}
}

func (p *Plugin) refreshKind(kind string) {
	w := p.world()
	for _, k := range p.keys {
		if k.kind == kind {
			p.refreshIn(w, k)
		}
	}
}

func (p *Plugin) refreshDevice(id string) {
	w := p.world()
	for _, k := range p.keys {
		if k.device == id && k.kind == KindStation {
			p.refreshIn(w, k)
		}
	}
}

func (p *Plugin) refresh(k *key) { p.refreshIn(p.world(), k) }

// Face is what a key shows now; exported for tests and the contact sheet.
func (p *Plugin) faceOf(w *world, k *key) (svg string, due time.Time) {
	r := &k.run
	if k.encoder || strings.HasPrefix(k.kind, "dial.") {
		s, due := dialFace(w, strings.TrimPrefix(k.kind, "dial."), k.sel, r)
		svg, ok := p.stripCache[s]
		if !ok {
			if len(p.stripCache) > 256 {
				p.stripCache = map[render.Strip]string{}
			}
			svg = render.DataURL(render.RenderStrip(p.o.Data.Icons, s))
			p.stripCache[s] = svg
		}
		return svg, due
	}
	var f render.Face
	switch k.kind {
	case KindAction:
		f, due = actionFace(w, k.s.Action, r)
	case KindGauge:
		f, due = gaugeFace(w, gaugeSettings{Field: k.s.Field, Low: k.s.Low, Crit: k.s.Crit}, r)
	case KindLamp:
		f, due = lampFace(w, k.s.Lamp, r)
	case KindAlerts:
		f, due = alertFace(w, r)
	case KindQuantum:
		f, due = quantumFace(w, r)
	case KindShields:
		f, due = shieldsFace(w, r)
	case KindInfo:
		f, due = infoFace(w, k.s.Field, r)
	case KindStation:
		dv := stationView{page: -1}
		if d := p.device(k.device); d != nil {
			dv = stationView{page: d.page, follow: d.follow, profile: ProfileFor(d.typ) != ""}
		}
		f, due = stationFace(w, k.s.Station, dv, r)
	case KindStatus:
		f, due = statusFace(w, r)
	case KindView:
		f, due = viewFace(w, k.slot(), r)
	default:
		f, due = actionFace(w, "", r)
	}
	svg, ok := p.cache[f]
	if !ok {
		if len(p.cache) > 512 {
			p.cache = map[render.Face]string{}
		}
		svg = render.DataURL(render.Render(p.o.Data.Icons, f))
		p.cache[f] = svg
	}
	return svg, due
}

func (p *Plugin) refreshIn(w *world, k *key) {
	img, due := p.faceOf(w, k)
	k.due = due
	if img == k.shown && k.pending == "" {
		return
	}
	if img == k.shown {
		k.pending = "" // it changed and changed back before its turn
		return
	}
	k.pending = img
	p.flush(k, w.now)
}

func (p *Plugin) flush(k *key, now time.Time) {
	if k.pending == "" || now.Sub(k.lastPaint) < minPaint {
		return // tick sends it when its turn comes
	}
	if k.encoder || strings.HasPrefix(k.kind, "dial.") {
		p.send(streamdeck.SetFeedback(k.ctx, map[string]any{"canvas": k.pending}))
	} else {
		p.send(streamdeck.SetImage(k.ctx, k.pending))
	}
	k.shown, k.pending, k.lastPaint = k.pending, "", now
}

// tick handles whatever was due: danger holds reaching their press, faces
// changing on their own, paints that waited for their turn.
func (p *Plugin) tick() {
	now := p.o.Now()
	w := p.world()
	for _, k := range p.keys {
		if at := p.armedAt(k); !at.IsZero() && !now.Before(at) {
			if k.kind == KindView {
				id := saveViewAction + k.slot()
				p.fire(k, p.cat.Get(id), id)
				k.run.note, k.run.noteUntil = "Saved", now.Add(noteFor)
				p.refresh(k)
			} else {
				p.fire(k, p.cat.Get(k.run.pressID), k.run.pressID)
			}
			continue
		}
		if !k.due.IsZero() && !now.Before(k.due) {
			p.refreshIn(w, k)
			continue
		}
		p.flush(k, now)
	}
}

// schedule sets the one timer for the earliest thing due.
func (p *Plugin) schedule() {
	var at time.Time
	for _, k := range p.keys {
		cand := k.due
		if k.pending != "" {
			if t := k.lastPaint.Add(minPaint); cand.IsZero() || t.Before(cand) {
				cand = t
			}
		}
		if t := p.armedAt(k); !t.IsZero() && (cand.IsZero() || t.Before(cand)) {
			cand = t
		}
		if !cand.IsZero() && (at.IsZero() || cand.Before(at)) {
			at = cand
		}
	}
	if at.Equal(p.timerAt) {
		return
	}
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	p.timerAt = at
	if !at.IsZero() {
		d := at.Sub(p.o.Now())
		if d < time.Millisecond {
			d = time.Millisecond
		}
		p.timer = time.NewTimer(d)
	}
}
