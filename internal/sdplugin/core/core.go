// Package core is the Stream Deck plugin's link to the SpoolUp core on the
// same PC (docs/PROTOCOL.md). It needs no setup: the core writes its port and
// a local token to %APPDATA%\SpoolUp\local.json, which only the player's
// Windows account can read, and the plugin reads them. The core mints a new
// local token at every start, so the file is read again before every
// connection attempt; a refused token (HTTP 401, or close 4401) simply
// leads to the next attempt with what the file says now.
//
// The client keeps one connection, sends heartbeats, measures the round
// trip from their echoes, and reconnects with a backoff that tops out at a
// few seconds. It hands every message to the plugin undecoded.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"spoolup/internal/wsclient"
)

// ProtocolVersion is PROTOCOL.md's version this client speaks.
const ProtocolVersion = 3

const (
	heartbeat  = 1500 * time.Millisecond
	silentFor  = 6 * time.Second // no message at all (not even an hb echo): the link is dead
	minBackoff = 300 * time.Millisecond
	maxBackoff = 4 * time.Second
)

// EventKind says what happened.
type EventKind int

const (
	Connected    EventKind = iota // a fresh connection; a snap follows
	Disconnected                  // the link is down (SpoolUp quit or isn't running)
	Message                       // one message from the core, in Raw
	RTT                           // a heartbeat came back; the round trip is in RTT
)

// Event is one thing the client tells the plugin.
type Event struct {
	Kind EventKind
	Raw  []byte
	RTT  time.Duration
}

// Options configure a Client.
type Options struct {
	// LocalFile is local.json; "" is %APPDATA%\SpoolUp\local.json.
	LocalFile string
	// Host is where the core listens for this PC; default 127.0.0.1.
	Host string
	// Name is the device name the core shows in the Bridge.
	Name string
	// OnEvent gets every event, one at a time, in order.
	OnEvent func(Event)
	Logf    func(format string, args ...any)
}

// Client is the link to the core.
type Client struct {
	o Options

	mu   sync.Mutex
	conn *wsclient.Conn

	n      atomic.Int64 // act counter
	hbN    atomic.Int64
	hbSent sync.Map // n → time sent
}

// DefaultLocalFile is %APPDATA%\SpoolUp\local.json.
func DefaultLocalFile() string {
	dir := os.Getenv("APPDATA")
	if dir == "" {
		if d, err := os.UserConfigDir(); err == nil {
			dir = d
		}
	}
	return filepath.Join(dir, "SpoolUp", "local.json")
}

// New returns a client; Run connects it.
func New(o Options) *Client {
	if o.LocalFile == "" {
		o.LocalFile = DefaultLocalFile()
	}
	if o.Host == "" {
		o.Host = "127.0.0.1"
	}
	if o.Name == "" {
		o.Name = "Stream Deck"
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	if o.OnEvent == nil {
		o.OnEvent = func(Event) {}
	}
	return &Client{o: o}
}

type local struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

func (c *Client) readLocal() (local, error) {
	var l local
	raw, err := os.ReadFile(c.o.LocalFile)
	if err != nil {
		return l, err
	}
	if err := json.Unmarshal(raw, &l); err != nil {
		return l, err
	}
	if l.Port <= 0 || l.Token == "" {
		return l, errors.New("local.json has no port or token")
	}
	return l, nil
}

// Run keeps the link up until ctx ends.
func (c *Client) Run(ctx context.Context) {
	backoff := minBackoff
	lastErr := ""
	for ctx.Err() == nil {
		err := c.session(ctx)
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			backoff = minBackoff // it was up; try again soon
		} else if msg := err.Error(); msg != lastErr {
			// log a reason once, not every few seconds while SpoolUp is closed
			c.o.Logf("core link: %v", err)
			lastErr = msg
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if err != nil {
			backoff = min(backoff*2, maxBackoff)
		}
	}
}

// session is one connection from dial to drop. It returns nil when a
// connection was made and later ended.
func (c *Client) session(ctx context.Context) error {
	l, err := c.readLocal()
	if err != nil {
		return fmt.Errorf("SpoolUp isn't running (%v)", err)
	}
	url := "ws://" + c.o.Host + ":" + strconv.Itoa(l.Port) + "/ws?k=" + l.Token
	conn, err := wsclient.Dial(ctx, url, wsclient.Options{HandshakeTimeout: 3 * time.Second})
	if err != nil {
		var he *wsclient.HandshakeError
		if errors.As(err, &he) && he.Status == 401 {
			return errors.New("the local token was refused; reading local.json again")
		}
		return err
	}
	hello, _ := json.Marshal(map[string]any{"t": "hello", "kind": "streamdeck", "name": c.o.Name, "v": ProtocolVersion, "catalog": true})
	if err := conn.WriteText(hello); err != nil {
		conn.Close(wsclient.CloseGoingAway, "")
		return err
	}
	c.mu.Lock()
	c.conn = conn
	c.mu.Unlock()
	c.o.Logf("core link: connected on port %d", l.Port)
	c.o.OnEvent(Event{Kind: Connected})

	done := make(chan struct{})
	var last atomic.Int64
	last.Store(time.Now().UnixNano())
	go func() {
		t := time.NewTicker(heartbeat)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				conn.Close(wsclient.CloseGoingAway, "")
				return
			case now := <-t.C:
				if now.UnixNano()-last.Load() > int64(silentFor) {
					c.o.Logf("core link: silent for %v, reconnecting", silentFor)
					conn.Close(wsclient.CloseGoingAway, "silent")
					return
				}
				n := c.hbN.Add(1)
				c.hbSent.Store(n, now)
				_ = conn.WriteText([]byte(`{"t":"hb","n":` + strconv.FormatInt(n, 10) + `}`))
			}
		}
	}()
	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			close(done)
			c.mu.Lock()
			c.conn = nil
			c.mu.Unlock()
			conn.Close(wsclient.CloseGoingAway, "")
			c.hbSent.Clear()
			c.o.OnEvent(Event{Kind: Disconnected})
			var ce *wsclient.CloseError
			if errors.As(err, &ce) && ce.Code == 4401 {
				c.o.Logf("core link: the token was revoked; reading local.json again")
			}
			return nil
		}
		last.Store(time.Now().UnixNano())
		if rtt, ok := c.heartbeatEcho(msg); ok {
			c.o.OnEvent(Event{Kind: RTT, RTT: rtt})
			continue
		}
		c.o.OnEvent(Event{Kind: Message, Raw: msg})
	}
}

// heartbeatEcho recognizes {"t":"hb","n":N} cheaply and times it.
func (c *Client) heartbeatEcho(msg []byte) (time.Duration, bool) {
	if len(msg) > 40 || len(msg) < 12 || string(msg[:12]) != `{"t":"hb","n` {
		return 0, false
	}
	var m struct {
		N int64 `json:"n"`
	}
	if json.Unmarshal(msg, &m) != nil {
		return 0, true
	}
	if v, ok := c.hbSent.LoadAndDelete(m.N); ok {
		return time.Since(v.(time.Time)), true
	}
	return 0, true
}

// Online reports whether the link is up.
func (c *Client) Online() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn != nil
}

func (c *Client) send(v any) error {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return errors.New("SpoolUp isn't connected")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return conn.WriteText(b)
}

// Act sends one press (ph: tap, down or up) and returns its counter, which
// the core echoes in the ack.
func (c *Client) Act(id, ph string) (int64, error) {
	n := c.n.Add(1)
	return n, c.send(map[string]any{"t": "act", "id": id, "ph": ph, "n": n})
}

// AckAlert tells the core the player dismissed an alert here.
func (c *Client) AckAlert(id string) error {
	return c.send(map[string]any{"t": "ack-alert", "id": id})
}

// View tells other devices which station this deck shows (display only).
func (c *Client) View(station string) error {
	return c.send(map[string]any{"t": "view", "station": station})
}
