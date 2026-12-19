package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"spoolup/internal/auth"
	"spoolup/internal/dispatch"
	"spoolup/internal/hub"
	"spoolup/internal/keys"
	"spoolup/internal/rules"
	"spoolup/internal/state"
)

// CloseRevoked closes a connection whose token stopped working (PROTOCOL §8).
const CloseRevoked = 4401

// silentAfter: a client that sends nothing (not even a heartbeat) for this
// long has its holds released (PROTOCOL §2).
const silentAfter = 5 * time.Second

// actQueue is how many acts of one connection may wait for the one before
// them. A person can't get near it; past it a press is answered `rate`.
const actQueue = 64

// session is one WebSocket connection of a paired device.
type session struct {
	c   *hub.Client
	dev auth.Device

	mu        sync.Mutex
	hello     bool
	kind      string
	cancel    func()
	wantCargo bool // asked for the cargo root: gets the cargo.* messages too

	lastSeen atomic.Int64 // unix nanos
	silent   atomic.Bool  // its holds were released for silence

	// acts are this connection's presses, done one at a time and in the
	// order they came, so a quick tap's `up` can never overtake its `down`
	// (which would leave the key held). Other connections have their own.
	acts     chan inMsg
	done     chan struct{}
	doneOnce sync.Once
}

func (s *session) close() { s.doneOnce.Do(func() { close(s.done) }) }

// inMsg is any client message (PROTOCOL §2); each type uses its own fields.
type inMsg struct {
	T       string          `json:"t"`
	Kind    string          `json:"kind"`
	Name    string          `json:"name"`
	V       int             `json:"v"`
	Want    []string        `json:"want"`
	Catalog bool            `json:"catalog"`
	ID      string          `json:"id"`
	Ph      string          `json:"ph"`
	N       json.RawMessage `json:"n"`
	Station string          `json:"station"`
}

func (a *App) authenticate(r *http.Request) (string, any, error) {
	d, err := a.devices.CheckFrom(r.RemoteAddr, auth.Token(r))
	switch {
	case errors.Is(err, auth.ErrRateLimited):
		return "", nil, hub.ErrRateLimited
	case err != nil:
		return "", nil, hub.ErrUnauthorized
	}
	return d.ID, *d, nil
}

func (a *App) onOpen(c *hub.Client) {
	s := &session{c: c, dev: c.Meta.(auth.Device), acts: make(chan inMsg, actQueue), done: make(chan struct{})}
	s.lastSeen.Store(time.Now().UnixNano())
	a.sessMu.Lock()
	a.sessions[c.ID] = s
	a.sessMu.Unlock()
	go a.actWorker(s)
	a.log.infof("%s connected", s.dev.Name)
	a.bridgeChanged()
}

func (a *App) onClose(c *hub.Client) {
	a.sessMu.Lock()
	s := a.sessions[c.ID]
	delete(a.sessions, c.ID)
	a.sessMu.Unlock()
	if s == nil {
		return
	}
	s.mu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.close() // acts still queued are dropped, never pressed
	a.disp.ReleaseOwner(c.ID, keys.WhyGone)
	a.log.infof("%s disconnected", s.dev.Name)
	a.bridgeChanged()
}

func (a *App) session(id string) *session {
	a.sessMu.Lock()
	defer a.sessMu.Unlock()
	return a.sessions[id]
}

func (a *App) onMessage(c *hub.Client, data []byte) {
	defer a.recoverConn(c)
	s := a.session(c.ID)
	if s == nil {
		return
	}
	s.lastSeen.Store(time.Now().UnixNano())
	s.silent.Store(false)
	var m inMsg
	if err := json.Unmarshal(data, &m); err != nil {
		return
	}
	// n is echoed back verbatim; keep it a small JSON value
	if len(m.N) > 32 {
		m.N = nil
	}
	switch m.T {
	case "hello":
		a.hello(s, &m)
	case "act":
		if dispatch.PhaseOf(m.Ph) == dispatch.Up {
			// A release is never refused: it waits for room in the queue
			// (this connection's reader waits with it, no one else's).
			select {
			case s.acts <- m:
			case <-s.done:
			}
			return
		}
		select {
		case s.acts <- m:
		default:
			_ = c.SendRaw(ackMessage(m.N, dispatch.Result{Err: dispatch.ErrRate}))
		}
	case "hb":
		_ = c.SendRaw(append(append([]byte(`{"t":"hb","n":`), rawOrNull(m.N)...), '}'))
	case "view":
		if len(m.Station) > 64 {
			return
		}
		data, _ := json.Marshal(struct {
			T       string `json:"t"`
			Station string `json:"station"`
			From    string `json:"from"`
		}{"view", m.Station, s.dev.Name})
		a.sessMu.Lock()
		for _, o := range a.sessions {
			if o != s {
				_ = o.c.SendRaw(data)
			}
		}
		a.sessMu.Unlock()
	case "cargo":
		// A player's cargo input (a correction, an offer, a tick…): never a
		// press. Answered with cack, off the reader's goroutine.
		raw := append([]byte(nil), data...)
		go func() {
			defer a.recoverConn(c)
			a.cargoMessage(s, raw, m.N)
		}()
	case "ack-alert":
		// The player dismissed an alert on that device; nothing on the PC
		// depends on it yet.
	}
}

// actWorker presses one connection's acts in order until it closes. A slow
// press (the game has 1.5 s to answer) holds up only this connection.
func (a *App) actWorker(s *session) {
	c := s.c
	defer a.recoverConn(c)
	for {
		var m inMsg
		select {
		case <-s.done:
			return
		case <-a.ctx.Done():
			return
		case m = <-s.acts:
		}
		select {
		case <-s.done:
			return
		default:
		}
		owner := c.ID
		r := a.disp.Press(a.ctx, owner, m.ID, dispatch.PhaseOf(m.Ph))
		// The device may have gone while this press was on its way: its
		// close already let go of what it held, so a hold made after that
		// must come up here or it would stay down.
		if a.session(owner) == nil {
			a.disp.ReleaseOwner(owner, keys.WhyGone)
			return
		}
		// One line per press that the game or the key path refused: the
		// first thing to look at when a button does nothing.
		if !r.OK {
			a.log.infof("press: %s %s refused: %s (via %s)", m.ID, m.Ph, r.Err, r.Via)
		}
		_ = c.SendRaw(ackMessage(m.N, r))
	}
}

// recoverConn contains a panic to the one connection it happened on: that
// connection's keys come up, it is closed, and the core and every other
// device carry on.
func (a *App) recoverConn(c *hub.Client) {
	r := recover()
	if r == nil {
		return
	}
	a.disp.ReleaseOwner(c.ID, keys.WhyGone)
	a.log.errorf("a message from a device failed (%v); its keys were released and it was disconnected", r)
	c.Close(closeInternal, "internal error")
}

// closeInternal is WebSocket's "internal error" close code.
const closeInternal = 1011

func rawOrNull(n json.RawMessage) []byte {
	if len(n) == 0 {
		return []byte("null")
	}
	return n
}

func ackMessage(n json.RawMessage, r dispatch.Result) []byte {
	b := append([]byte(`{"t":"ack","n":`), rawOrNull(n)...)
	b = append(b, `,"ok":`...)
	if r.OK {
		b = append(b, "true"...)
	} else {
		b = append(b, "false"...)
	}
	if r.Via != "" {
		b = append(b, `,"via":"`...)
		b = append(b, r.Via...)
		b = append(b, '"')
	}
	if r.Err != "" {
		b = append(b, `,"err":"`...)
		b = append(b, r.Err...)
		b = append(b, '"')
	}
	return append(b, '}')
}

// hello answers a client's hello: hello, the catalog when asked, then the
// snapshot and from then on every patch and alert, in order.
func (a *App) hello(s *session, m *inMsg) {
	s.mu.Lock()
	if s.hello {
		s.mu.Unlock()
		return
	}
	s.hello = true
	s.kind = m.Kind
	for _, w := range m.Want {
		if w == "cargo" {
			s.wantCargo = true
		}
	}
	s.mu.Unlock()

	cfg := a.cfg.Get()
	type idName struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	h, _ := json.Marshal(struct {
		T      string `json:"t"`
		V      int    `json:"v"`
		Core   string `json:"core"`
		PC     idName `json:"pc"`
		Device idName `json:"device"`
		Build  string `json:"build"`
	}{"hello", ProtocolVersion, Version, idName{cfg.PCID, cfg.PCName}, idName{s.dev.ID, s.dev.Name}, a.build})
	_ = s.c.SendRaw(h)
	if m.Catalog {
		_ = s.c.SendRaw(a.cat.Message())
	}

	// Under alertsMu no alert can change between the snapshot's alert list
	// and the subscription; the store sends the snapshot before any patch.
	a.alertsMu.Lock()
	active := a.engine.Active()
	if active == nil {
		active = []rules.Alert{}
	}
	alerts, _ := json.Marshal(active)
	c := s.c
	cancel := a.store.Subscribe(state.RootMask(m.Want), func(snap []byte) {
		b := make([]byte, 0, len(snap)+len(alerts)+32)
		b = append(b, `{"t":"snap","s":`...)
		b = append(b, snap...)
		b = append(b, `,"alerts":`...)
		b = append(b, alerts...)
		_ = c.SendRaw(append(b, '}'))
	}, func(p []byte) { _ = c.SendRaw(p) })
	s.mu.Lock()
	s.cancel = cancel
	wantCargo := s.wantCargo
	s.mu.Unlock()
	a.alertsMu.Unlock()
	if wantCargo {
		a.cargoHello(s)
	}
	a.bridgeChanged()
}

// broadcast sends data to every client past its hello. Callers hold alertsMu
// for alerts, which keeps them in order with the snapshots.
func (a *App) broadcast(data []byte) {
	a.sessMu.Lock()
	defer a.sessMu.Unlock()
	for _, s := range a.sessions {
		s.mu.Lock()
		ok := s.hello
		s.mu.Unlock()
		if ok {
			_ = s.c.SendRaw(data)
		}
	}
}

// onReleased tells a client that the core let go of its hold.
func (a *App) onReleased(owner, id, why string) {
	s := a.session(owner)
	if s == nil {
		return
	}
	data, _ := json.Marshal(struct {
		T   string `json:"t"`
		ID  string `json:"id"`
		Why string `json:"why"`
	}{"released", id, why})
	_ = s.c.SendRaw(data)
}

// watchdog releases the holds of clients that went silent.
func (a *App) watchdog() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
		}
		now := time.Now().UnixNano()
		a.sessMu.Lock()
		var quiet []*session
		for _, s := range a.sessions {
			if now-s.lastSeen.Load() > int64(silentAfter) && !s.silent.Load() {
				s.silent.Store(true)
				quiet = append(quiet, s)
			}
		}
		a.sessMu.Unlock()
		for _, s := range quiet {
			a.disp.ReleaseOwner(s.c.ID, keys.WhyGone)
		}
	}
}

// closeDevice closes every connection of a device whose token was revoked.
func (a *App) closeDevice(id string) {
	a.sessMu.Lock()
	defer a.sessMu.Unlock()
	for _, s := range a.sessions {
		if s.c.DeviceID == id {
			s.c.Close(CloseRevoked, "revoked")
		}
	}
}

// onDevicesChanged closes the connections of devices that no longer exist.
func (a *App) onDevicesChanged() {
	known := map[string]bool{}
	for _, d := range a.devices.List() {
		known[d.ID] = true
	}
	a.sessMu.Lock()
	var gone []string
	for _, s := range a.sessions {
		if !known[s.c.DeviceID] {
			gone = append(gone, s.c.DeviceID)
		}
	}
	a.sessMu.Unlock()
	for _, id := range gone {
		a.closeDevice(id)
	}
	a.bridgeChanged()
}
