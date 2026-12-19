// Package hub is SpoolUp's WebSocket server (RFC 6455), written on net/http's
// hijack so the core needs nothing beyond the standard library.
//
// Every connection gets its own send queue and writer goroutine, so a slow or
// stalled device never holds up the others: when its queue overflows it is
// dropped (close 1013) and reconnects to a fresh snapshot. SendLatest
// replaces a still-queued message with the same key instead of queueing
// another, so a device that falls a little behind gets the newest state
// rather than every step in between.
//
// The hub knows nothing about what the messages mean; the composition root
// wires Authenticate and the callbacks.
package hub

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	DefaultMaxMessage   = 64 << 10
	DefaultPingInterval = 20 * time.Second
	DefaultQueueLen     = 256
	DefaultQueueBytes   = 8 << 20

	writeWait = 10 * time.Second
	// closeWait is how long a closing connection waits for the peer's close
	// frame before hanging up anyway.
	closeWait = 2 * time.Second
)

// Close codes used by the hub.
const (
	CloseNormal          = 1000
	CloseGoingAway       = 1001
	CloseProtocolError   = 1002
	CloseUnsupportedData = 1003
	CloseTooBig          = 1009
	CloseTryAgainLater   = 1013
)

var (
	// Authenticate returns these (or wraps them) to choose the HTTP answer:
	// ErrRateLimited gives 429, anything else 401.
	ErrUnauthorized = errors.New("hub: unauthorized")
	ErrRateLimited  = errors.New("hub: too many attempts")
	// ErrClosed is returned by sends to a connection that is closing or gone.
	ErrClosed = errors.New("hub: connection closed")
)

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// Options wire a Hub to the application. Only Authenticate is required.
type Options struct {
	// Authenticate runs before the upgrade, so a refused client gets a plain
	// HTTP 401 or 429 and never a WebSocket. deviceID and meta end up on the
	// Client.
	Authenticate func(r *http.Request) (deviceID string, meta any, err error)
	// OnOpen runs once per connection before any of its messages are read;
	// it may send.
	OnOpen func(*Client)
	// OnMessage gets each complete text message, one at a time per client,
	// on that client's reader goroutine. The slice is the caller's to keep.
	OnMessage func(*Client, []byte)
	// OnClose runs once, after the last OnMessage.
	OnClose func(*Client)
	Logf    func(format string, args ...any)

	MaxMessage   int           // bytes in one message, after reassembly; default 64 KiB
	PingInterval time.Duration // default 20 s; a peer silent for two intervals is dropped
	QueueLen     int           // messages waiting per client before it's dropped; default 256
	QueueBytes   int           // bytes waiting per client before it's dropped; default 8 MiB
}

// Hub accepts WebSocket connections and keeps track of them.
type Hub struct {
	opts    Options
	nextID  atomic.Uint64
	mu      sync.RWMutex
	clients map[*Client]struct{}
	closed  bool
}

// New returns a Hub. It panics without Authenticate: an open WebSocket would
// let anyone on the network press keys.
func New(opts Options) *Hub {
	if opts.Authenticate == nil {
		panic("hub: Options.Authenticate is required")
	}
	if opts.MaxMessage <= 0 {
		opts.MaxMessage = DefaultMaxMessage
	}
	if opts.PingInterval <= 0 {
		opts.PingInterval = DefaultPingInterval
	}
	if opts.QueueLen <= 0 {
		opts.QueueLen = DefaultQueueLen
	}
	if opts.QueueBytes <= 0 {
		opts.QueueBytes = DefaultQueueBytes
	}
	if opts.Logf == nil {
		opts.Logf = func(string, ...any) {}
	}
	return &Hub{opts: opts, clients: map[*Client]struct{}{}}
}

// Clients returns the open connections.
func (h *Hub) Clients() []*Client {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]*Client, 0, len(h.clients))
	for c := range h.clients {
		out = append(out, c)
	}
	return out
}

// Len is the number of open connections.
func (h *Hub) Len() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// Broadcast sends v to every client, marshaled once.
func (h *Hub) Broadcast(v any) error { return h.BroadcastFunc(nil, v) }

// BroadcastFunc sends v to every client pred accepts (nil accepts all).
func (h *Hub) BroadcastFunc(pred func(*Client) bool, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	for _, c := range h.Clients() {
		if pred == nil || pred(c) {
			c.SendRaw(data)
		}
	}
	return nil
}

// Shutdown closes every connection with 1001 and refuses new ones.
func (h *Hub) Shutdown() {
	h.mu.Lock()
	h.closed = true
	h.mu.Unlock()
	for _, c := range h.Clients() {
		c.Close(CloseGoingAway, "shutting down")
	}
}

func (h *Hub) add(c *Client) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return false
	}
	h.clients[c] = struct{}{}
	return true
}

func (h *Hub) remove(c *Client) {
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
}

// ServeHTTP checks and upgrades a request, then serves the connection until
// it closes.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !headerHasToken(r.Header, "Connection", "upgrade") || !headerHasToken(r.Header, "Upgrade", "websocket") {
		w.Header().Set("Upgrade", "websocket")
		http.Error(w, "expected a WebSocket upgrade", http.StatusUpgradeRequired)
		return
	}
	if r.Header.Get("Sec-WebSocket-Version") != "13" {
		w.Header().Set("Sec-WebSocket-Version", "13")
		http.Error(w, "unsupported WebSocket version", http.StatusUpgradeRequired)
		return
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if k, err := base64.StdEncoding.DecodeString(key); err != nil || len(k) != 16 {
		http.Error(w, "bad Sec-WebSocket-Key", http.StatusBadRequest)
		return
	}
	if !sameOrigin(r) {
		// A web page on another site, running in a browser on the network.
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return
	}
	deviceID, meta, err := h.opts.Authenticate(r)
	if err != nil {
		if errors.Is(err, ErrRateLimited) {
			http.Error(w, "too many attempts, try again in a minute", http.StatusTooManyRequests)
		} else {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}
		return
	}
	h.mu.RLock()
	closed := h.closed
	h.mu.RUnlock()
	if closed {
		http.Error(w, "shutting down", http.StatusServiceUnavailable)
		return
	}

	conn, brw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		http.Error(w, "can't upgrade", http.StatusInternalServerError)
		return
	}
	// Drop the deadlines net/http set for reading the request.
	conn.SetDeadline(time.Time{})
	accept := acceptKey(key)
	brw.Writer.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + accept + "\r\n\r\n")
	conn.SetWriteDeadline(time.Now().Add(writeWait))
	if err := brw.Writer.Flush(); err != nil {
		conn.Close()
		return
	}

	c := &Client{
		ID:       "c" + strconv.FormatUint(h.nextID.Add(1), 10),
		DeviceID: deviceID,
		Meta:     meta,
		Remote:   r.RemoteAddr,
		hub:      h,
		conn:     conn,
		br:       brw.Reader,
		keyed:    map[string]*outMsg{},
		wake:     make(chan struct{}, 1),
		done:     make(chan struct{}),
	}
	if !h.add(c) {
		conn.Close()
		return
	}
	go c.writeLoop()
	if h.opts.OnOpen != nil {
		h.opts.OnOpen(c)
	}
	c.readLoop()
}

func acceptKey(key string) string {
	sum := sha1.Sum([]byte(key + wsGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func headerHasToken(h http.Header, name, token string) bool {
	for _, v := range h.Values(name) {
		for _, t := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(t), token) {
				return true
			}
		}
	}
	return false
}

// sameOrigin allows clients without Origin (native apps, the Stream Deck
// plugin) and browsers whose page came from the address they connect to.
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false // includes "null" from sandboxed and file:// pages
	}
	return strings.EqualFold(u.Host, r.Host)
}

// ---------- the client ----------

// Client is one open connection.
type Client struct {
	ID       string // connection id, unique while the process runs
	DeviceID string // from Authenticate
	Meta     any    // from Authenticate
	Remote   string // the peer's address
	// Data is the application's per-connection state.
	Data sync.Map

	hub  *Hub
	conn net.Conn
	br   *bufio.Reader

	mu          sync.Mutex
	queue       []*outMsg
	keyed       map[string]*outMsg // SendLatest messages still queued
	queuedBytes int
	ctrl        []frame // pongs waiting, ahead of data
	closing     bool    // no more sends; a close frame is due or sent
	closeCode   int
	closeReason string
	closeSent   bool
	hangUp      bool // tear down right after the close frame, without waiting for the peer's
	peerClosed  bool

	// dropping shortens write deadlines so a writer stuck on a full socket
	// gives up within a second once the client is being dropped.
	dropping  atomic.Bool
	wake      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

type outMsg struct {
	key  string
	data []byte
}

type frame struct {
	op      byte
	payload []byte
}

// Send queues v as JSON.
func (c *Client) Send(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.SendRaw(data)
}

// SendRaw queues an already-encoded message. data must not change afterward
// (Broadcast shares one slice between clients).
func (c *Client) SendRaw(data []byte) error { return c.enqueue("", data) }

// SendLatest queues v as JSON, replacing a message with the same key that is
// still waiting (it keeps that message's place in line). For state the
// device only needs the newest of.
func (c *Client) SendLatest(key string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.enqueue(key, data)
}

func (c *Client) enqueue(key string, data []byte) error {
	c.mu.Lock()
	if c.closing {
		c.mu.Unlock()
		return ErrClosed
	}
	if key != "" {
		if m := c.keyed[key]; m != nil {
			c.queuedBytes += len(data) - len(m.data)
			m.data = data
			c.mu.Unlock()
			return nil
		}
	}
	opts := &c.hub.opts
	if len(c.queue) >= opts.QueueLen || c.queuedBytes+len(data) > opts.QueueBytes {
		c.mu.Unlock()
		c.hub.opts.Logf("hub: %s (%s) is too slow, dropping it", c.ID, c.Remote)
		c.closeWith(CloseTryAgainLater, "too slow", true)
		c.dropping.Store(true)
		c.conn.SetWriteDeadline(c.writeDeadline())
		return ErrClosed
	}
	m := &outMsg{key: key, data: data}
	c.queue = append(c.queue, m)
	c.queuedBytes += len(data)
	if key != "" {
		c.keyed[key] = m
	}
	c.mu.Unlock()
	c.poke()
	return nil
}

func (c *Client) poke() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Close sends a close frame with code and reason (dropping anything still
// queued) and hangs up once the peer answers or after two seconds.
func (c *Client) Close(code int, reason string) { c.closeWith(code, reason, false) }

func (c *Client) closeWith(code int, reason string, hangUp bool) {
	c.mu.Lock()
	if c.closing {
		c.mu.Unlock()
		return
	}
	c.closing = true
	c.closeCode, c.closeReason, c.hangUp = code, reason, hangUp
	c.queue, c.keyed, c.queuedBytes = nil, map[string]*outMsg{}, 0
	c.mu.Unlock()
	c.poke()
}

// Done is closed when the connection is gone.
func (c *Client) Done() <-chan struct{} { return c.done }

// teardown closes the socket once; the reader then returns and runs OnClose.
func (c *Client) teardown() {
	c.closeOnce.Do(func() {
		close(c.done)
		c.conn.Close()
	})
}

// ---------- writing ----------

func (c *Client) writeLoop() {
	ticker := time.NewTicker(c.hub.opts.PingInterval)
	defer ticker.Stop()
	bw := bufio.NewWriterSize(c.conn, 16<<10)
	for {
		select {
		case <-c.done:
			return
		case <-ticker.C:
			c.mu.Lock()
			sent := c.closeSent
			c.mu.Unlock()
			if !sent {
				if c.writeFrame(bw, opPing, nil) != nil || c.flush(bw) != nil {
					c.teardown()
					return
				}
			}
			continue
		case <-c.wake:
		}
		if err := c.drain(bw); err != nil {
			c.teardown()
			return
		}
	}
}

// drain writes control frames, then queued messages, then the close frame if
// one is due, and flushes.
func (c *Client) drain(bw *bufio.Writer) error {
	for {
		c.mu.Lock()
		if c.closeSent {
			c.mu.Unlock()
			return nil
		}
		if c.closing {
			c.closeSent = true
			code, reason, hangUp, peer := c.closeCode, c.closeReason, c.hangUp, c.peerClosed
			c.mu.Unlock()
			err := c.writeFrame(bw, opClose, closePayload(code, reason))
			if err == nil {
				err = c.flush(bw)
			}
			if err != nil || hangUp || peer {
				c.teardown()
			} else {
				time.AfterFunc(closeWait, c.teardown)
			}
			return nil
		}
		if len(c.ctrl) > 0 {
			f := c.ctrl[0]
			c.ctrl = c.ctrl[1:]
			c.mu.Unlock()
			if err := c.writeFrame(bw, f.op, f.payload); err != nil {
				return err
			}
			continue
		}
		if len(c.queue) > 0 {
			m := c.queue[0]
			c.queue[0] = nil
			c.queue = c.queue[1:]
			if m.key != "" && c.keyed[m.key] == m {
				delete(c.keyed, m.key)
			}
			c.queuedBytes -= len(m.data)
			data := m.data
			c.mu.Unlock()
			if err := c.writeFrame(bw, opText, data); err != nil {
				return err
			}
			continue
		}
		c.mu.Unlock()
		return c.flush(bw)
	}
}

func (c *Client) writeDeadline() time.Time {
	if c.dropping.Load() {
		return time.Now().Add(time.Second)
	}
	return time.Now().Add(writeWait)
}

func (c *Client) flush(bw *bufio.Writer) error {
	c.conn.SetWriteDeadline(c.writeDeadline())
	return bw.Flush()
}

// writeFrame writes one unfragmented, unmasked frame (servers never mask).
func (c *Client) writeFrame(bw *bufio.Writer, op byte, payload []byte) error {
	var head [10]byte
	head[0] = 0x80 | op
	n := 2
	switch l := len(payload); {
	case l <= 125:
		head[1] = byte(l)
	case l <= 0xffff:
		head[1] = 126
		binary.BigEndian.PutUint16(head[2:], uint16(l))
		n = 4
	default:
		head[1] = 127
		binary.BigEndian.PutUint64(head[2:], uint64(l))
		n = 10
	}
	c.conn.SetWriteDeadline(c.writeDeadline())
	if _, err := bw.Write(head[:n]); err != nil {
		return err
	}
	_, err := bw.Write(payload)
	return err
}

func closePayload(code int, reason string) []byte {
	if len(reason) > 123 {
		reason = reason[:123]
	}
	p := make([]byte, 2, 2+len(reason))
	binary.BigEndian.PutUint16(p, uint16(code))
	return append(p, reason...)
}

// ---------- reading ----------

const (
	opContinuation = 0x0
	opText         = 0x1
	opBinary       = 0x2
	opClose        = 0x8
	opPing         = 0x9
	opPong         = 0xa
)

// protocolError closes the connection with a code after a frame the peer
// should not have sent.
type protocolError struct {
	code   int
	reason string
}

func (e *protocolError) Error() string { return e.reason }

func (c *Client) readLoop() {
	err := c.readFrames()
	var pe *protocolError
	switch {
	case errors.As(err, &pe):
		c.hub.opts.Logf("hub: %s: %s", c.ID, pe.reason)
		c.closeWith(pe.code, pe.reason, false)
		// Closing a socket with unread input makes TCP send a reset, which
		// can destroy the close frame before the peer reads it (an
		// oversized message is refused from its header, with its payload
		// still on the way). So read and discard until the peer hangs up,
		// closeWait passes or a megabyte has gone by.
		c.conn.SetReadDeadline(time.Now().Add(closeWait))
		io.Copy(io.Discard, io.LimitReader(c.br, 1<<20))
		c.teardown()
	case isTimeout(err):
		c.hub.opts.Logf("hub: %s (%s) stopped answering, dropping it", c.ID, c.Remote)
	}
	// Give a close frame on its way the moment it needs; the writer hangs
	// up after it.
	c.mu.Lock()
	closing := c.closing
	c.mu.Unlock()
	if closing && !isTimeout(err) {
		select {
		case <-c.done:
		case <-time.After(closeWait):
		}
	}
	c.teardown()
	c.hub.remove(c)
	if c.hub.opts.OnClose != nil {
		c.hub.opts.OnClose(c)
	}
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// readFrames reads until the connection ends, delivering whole messages.
// It returns a *protocolError for frames that break the rules.
func (c *Client) readFrames() error {
	max := c.hub.opts.MaxMessage
	pongWait := 2 * c.hub.opts.PingInterval
	var msg []byte
	inMessage := false
	var head [14]byte
	for {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		if _, err := io.ReadFull(c.br, head[:2]); err != nil {
			return err
		}
		fin := head[0]&0x80 != 0
		if head[0]&0x70 != 0 {
			return &protocolError{CloseProtocolError, "reserved bits set"}
		}
		op := head[0] & 0x0f
		if head[1]&0x80 == 0 {
			return &protocolError{CloseProtocolError, "unmasked client frame"}
		}
		length := uint64(head[1] & 0x7f)
		switch length {
		case 126:
			if _, err := io.ReadFull(c.br, head[2:4]); err != nil {
				return err
			}
			length = uint64(binary.BigEndian.Uint16(head[2:4]))
		case 127:
			if _, err := io.ReadFull(c.br, head[2:10]); err != nil {
				return err
			}
			length = binary.BigEndian.Uint64(head[2:10])
			if length>>63 != 0 {
				return &protocolError{CloseProtocolError, "bad frame length"}
			}
		}
		var mask [4]byte
		if _, err := io.ReadFull(c.br, mask[:]); err != nil {
			return err
		}

		control := op >= 0x8
		if control {
			if !fin || length > 125 {
				return &protocolError{CloseProtocolError, "bad control frame"}
			}
		} else if length > uint64(max-len(msg)) {
			// Decided from the header, before reading (or allocating) the payload.
			return &protocolError{CloseTooBig, "message too big"}
		}
		payload := make([]byte, length)
		if _, err := io.ReadFull(c.br, payload); err != nil {
			return err
		}
		for i := range payload {
			payload[i] ^= mask[i&3]
		}

		switch op {
		case opPing:
			c.mu.Lock()
			if len(c.ctrl) < 4 { // a flood of pings needn't be answered one by one
				c.ctrl = append(c.ctrl, frame{opPong, payload})
			}
			c.mu.Unlock()
			c.poke()
		case opPong:
			// The read deadline moved; that's all a pong is for.
		case opClose:
			return c.peerClose(payload)
		case opText:
			if inMessage {
				return &protocolError{CloseProtocolError, "new message inside a fragmented one"}
			}
			if fin {
				c.deliver(payload)
			} else {
				msg, inMessage = payload, true
			}
		case opContinuation:
			if !inMessage {
				return &protocolError{CloseProtocolError, "continuation without a message"}
			}
			msg = append(msg, payload...)
			if fin {
				c.deliver(msg)
				msg, inMessage = nil, false
			}
		case opBinary:
			return &protocolError{CloseUnsupportedData, "text frames only"}
		default:
			return &protocolError{CloseProtocolError, "unknown opcode"}
		}
	}
}

func (c *Client) deliver(msg []byte) {
	if c.hub.opts.OnMessage != nil {
		c.hub.opts.OnMessage(c, msg)
	}
}

// peerClose answers the peer's close frame with the same code (if valid) and
// lets the writer hang up after sending it.
func (c *Client) peerClose(payload []byte) error {
	code := CloseNormal
	if len(payload) == 1 {
		code = CloseProtocolError
	} else if len(payload) >= 2 {
		if pc := int(binary.BigEndian.Uint16(payload)); validCloseCode(pc) {
			code = pc
		} else {
			code = CloseProtocolError
		}
	}
	c.mu.Lock()
	c.peerClosed = true
	sent := c.closeSent
	c.mu.Unlock()
	if sent {
		c.teardown() // the peer answered our close
		return nil
	}
	c.closeWith(code, "", true)
	return nil
}

func validCloseCode(code int) bool {
	switch {
	case code >= 1000 && code <= 1003, code >= 1007 && code <= 1014, code >= 3000 && code <= 4999:
		return true
	}
	return false
}
