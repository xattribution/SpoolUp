// Package telemetry is a client for Star Citizen's local Game Telemetry
// service (gRPC package sc.game.telemetry.v1 on 127.0.0.1:2942), written on
// net/http alone: gRPC over cleartext HTTP/2 with prior knowledge, which is
// how gRPC clients talk to an http:// address.
package telemetry

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultAddr is where the game listens unless grpc.client.server.port says otherwise.
const DefaultAddr = "127.0.0.1:2942"

const (
	servicePath = "/sc.game.telemetry.v1.GameTelemetryService/"

	maxMessage = 4 << 20

	// maxFrame caps one stream frame. The game's are under 1 KiB; anything far
	// bigger is not the game we know (another program on the port, or a build
	// whose frames SpoolUp would only choke on), so the stream is dropped.
	maxFrame = 64 << 10
	// unsupportedRetry is how long the client waits after such a frame.
	unsupportedRetry = time.Minute
	// minFrameGap: at most 60 frames a second reach OnFrame. The game sends
	// 20 by default; a player who sets a 1 ms interval gets the newest frame
	// every 1/60 s and the rest are only counted.
	minFrameGap = time.Second / 60

	// staleAfter: a live game sends a new sequence every 50 ms, so five
	// seconds without one means it has stopped building frames (paused in a
	// debugger, hung, or the mock is paused) even if the stream stays open.
	staleAfter = 5 * time.Second
	// silentLimit: with not even a repeated frame for this long the
	// connection is presumed dead (a half-open socket, a sleeping PC) and is
	// redialed.
	silentLimit = 20 * time.Second

	rpcTimeout = 5 * time.Second

	// pollOff is the retry while nothing listens or the game has no
	// passphrase yet: often enough to notice the game quickly, rarely
	// enough to cost nothing.
	pollOff = 2 * time.Second
	// throttleGap: the game refuses every call for up to a second after a
	// burst of wrong passphrases.
	throttleGap = 1200 * time.Millisecond
	// deniedRetry: a refused passphrase is retried this often even unchanged,
	// in case the player types ours into the game. One try per ten seconds is
	// far from a burst.
	deniedRetry = 10 * time.Second
	// fastRetry doubles up to fastRetryMax while the game answers but the
	// stream keeps ending.
	fastRetry    = 100 * time.Millisecond
	fastRetryMax = 2 * time.Second
)

// Status is the state of the telemetry link.
type Status int32

const (
	// Off: nothing listens at the address. The game isn't running or its
	// telemetry is turned off.
	Off Status = iota
	// Unavailable: the game answers but has no passphrase yet.
	Unavailable
	// Denied: the game refused the passphrase.
	Denied
	// Connecting: the game answers and a stream is being opened.
	Connecting
	// Live: frames with new sequence numbers are arriving.
	Live
	// Stale: the stream is open but no new sequence number for five seconds.
	Stale
	// Unsupported: what answers sent a frame far bigger than the game's; the
	// client tries again a minute later.
	Unsupported
)

var statusNames = [...]string{"off", "unavailable", "denied", "connecting", "live", "stale", "unsupported"}

// ErrFrameTooBig ends a stream whose frame is over 64 KiB.
var ErrFrameTooBig = errors.New("telemetry: a frame far bigger than the game's (over 64 KiB)")

func (s Status) String() string {
	if s >= 0 && int(s) < len(statusNames) {
		return statusNames[s]
	}
	return fmt.Sprintf("Status(%d)", int(s))
}

// Options configure a Client. Every field is optional.
type Options struct {
	// Addr is host:port, DefaultAddr when empty.
	Addr string
	// Passphrase is read before every call, so a new passphrase from the
	// player is picked up without restarting anything.
	Passphrase func() string
	// OnStatus is called on every change, one call at a time.
	OnStatus func(Status)
	// OnDenied is called after every refusal, before the wait for the next
	// try: a new Passphrase by then is tried as soon as the game allows.
	OnDenied func()
	// OnFrame is called for frames with a new sequence number, one call at a
	// time, at most 60 a second: a frame that comes sooner after the last one
	// is held back and only the newest held one is delivered, carrying the
	// events of those it replaced. The frame and everything it points to may
	// be reused for the next frame: copy what you need (or use Frame.Clone)
	// before returning, and return quickly, because the stream waits
	// meanwhile.
	OnFrame func(*Frame)
	// Logf receives connection news; nil discards it.
	Logf func(format string, args ...any)
}

// Client talks to one game. Run streams frames; ListActions and Trigger may
// be called from any goroutine, while Run runs or not.
type Client struct {
	opt  Options
	base string
	hc   *http.Client

	mu     sync.Mutex // serializes status changes and OnStatus calls
	status atomic.Int32

	lastFrame atomic.Int64 // unix nanos of the last message of any kind
	lastErr   atomic.Value // string: the last reason the stream failed, for diagnostics
	lastNew   atomic.Int64 // unix nanos of the last new sequence number

	staleAfter, silentLimit time.Duration // the constants, shortened by tests

	// Owned by Run.
	frame     Frame
	buf       []byte
	badFrames int

	// The frame-rate cap: dmu serializes OnFrame calls between Run and the
	// timer that delivers a held-back frame.
	dmu         sync.Mutex
	lastDeliver time.Time
	held        *Frame // the newest frame held back, nil when none
	heldTimer   *time.Timer
	skipped     atomic.Int64
}

// Skipped is how many frames were held back and never delivered because a
// newer one replaced them (the 60-a-second cap).
func (c *Client) Skipped() int64 { return c.skipped.Load() }

// New makes a Client. It starts Connecting; nothing happens until Run.
func New(opt Options) *Client {
	addr := opt.Addr
	if addr == "" {
		addr = DefaultAddr
	}
	addr = strings.TrimSuffix(strings.TrimPrefix(addr, "http://"), "/")
	var protos http.Protocols
	protos.SetUnencryptedHTTP2(true)
	dialer := &net.Dialer{Timeout: 3 * time.Second, KeepAlive: 15 * time.Second}
	tr := &http.Transport{
		Protocols: &protos,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := dialer.DialContext(ctx, network, address)
			if err != nil {
				return nil, &dialError{err}
			}
			return conn, nil
		},
		// gRPC negotiates its own compression; HTTP-level gzip would only
		// confuse a gRPC server.
		DisableCompression: true,
		// Something that accepts the connection but never answers (a hung
		// game, another program on the port) mustn't hold a call forever.
		ResponseHeaderTimeout: 10 * time.Second,
		MaxIdleConns:          2,
		IdleConnTimeout:       30 * time.Second,
	}
	c := &Client{opt: opt, base: "http://" + addr + servicePath, hc: &http.Client{Transport: tr},
		staleAfter: staleAfter, silentLimit: silentLimit}
	c.status.Store(int32(Connecting))
	return c
}

// LastError is the last reason the stream failed ("" if it never did), for
// diagnostics: what the game or the network said, word for word.
func (c *Client) LastError() string {
	s, _ := c.lastErr.Load().(string)
	return s
}

// Status is the current state of the link.
func (c *Client) Status() Status { return Status(c.status.Load()) }

func (c *Client) setStatus(s Status) {
	if c.Status() == s {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if Status(c.status.Load()) == s {
		return
	}
	c.status.Store(int32(s))
	c.logf("telemetry: %s", s)
	if c.opt.OnStatus != nil {
		c.opt.OnStatus(s)
	}
}

func (c *Client) logf(format string, args ...any) {
	if c.opt.Logf != nil {
		c.opt.Logf(format, args...)
	}
}

func (c *Client) passphrase() string {
	if c.opt.Passphrase == nil {
		return ""
	}
	return strings.TrimSpace(c.opt.Passphrase())
}

// Run connects, streams and reconnects until ctx ends. Call it once.
func (c *Client) Run(ctx context.Context) {
	defer c.hc.CloseIdleConnections()
	var (
		quick    int
		denied   bool
		refused  string
		deniedAt time.Time
	)
	for ctx.Err() == nil {
		if denied {
			if !c.waitAfterDenied(ctx, refused, deniedAt) {
				return
			}
			denied = false
		}
		pass := c.passphrase()
		started := time.Now()
		gotFrames, err := c.stream(ctx, pass)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			c.lastErr.Store(err.Error())
		}

		var delay time.Duration
		code := CodeOf(err)
		switch {
		case errors.Is(err, ErrFrameTooBig):
			c.setStatus(Unsupported)
			c.logf("telemetry: %v; trying again in a minute", err)
			quick = 0
			delay = unsupportedRetry
		case IsOffline(err):
			c.setStatus(Off)
			quick = 0
			delay = pollOff
		case code == CodeUnauthenticated:
			c.setStatus(Denied)
			denied, refused, deniedAt = true, pass, time.Now()
			if c.opt.OnDenied != nil {
				c.opt.OnDenied()
			}
			continue
		case code == CodeUnavailable:
			c.setStatus(Unavailable)
			delay = pollOff
		case code == CodeResourceExhausted:
			if s := c.Status(); s == Live || s == Stale {
				c.setStatus(Connecting)
			}
			delay = throttleGap
		default:
			// The game answered but the stream ended or broke: it is
			// probably still there, so come back quickly.
			if gotFrames && time.Since(started) > 10*time.Second {
				quick = 0
			}
			delay = fastRetry << min(quick, 5)
			if delay > fastRetryMax {
				delay = fastRetryMax
			}
			quick++
			c.setStatus(Connecting)
			if err != nil {
				c.logf("telemetry: stream ended: %v", err)
			} else {
				c.logf("telemetry: stream ended")
			}
		}
		if !sleep(ctx, delay) {
			return
		}
	}
}

// waitAfterDenied waits out the game's throttle, then until the passphrase
// changes or deniedRetry passes. It reports false when ctx ends.
func (c *Client) waitAfterDenied(ctx context.Context, refused string, at time.Time) bool {
	for {
		since := time.Since(at)
		if since >= deniedRetry || (since >= throttleGap && c.passphrase() != refused) {
			return true
		}
		if !sleep(ctx, 250*time.Millisecond) {
			return false
		}
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

var emptyRequest = grpcFrame(nil)

func (c *Client) newRequest(ctx context.Context, method, pass string, body []byte) *http.Request {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+method, bytes.NewReader(body))
	if err != nil {
		// Only a malformed Addr gets here, and Do reports it again.
		req, _ = http.NewRequestWithContext(ctx, http.MethodPost, "http://invalid.invalid/", nil)
	}
	req.Header.Set("Content-Type", "application/grpc")
	req.Header.Set("Te", "trailers")
	req.Header.Set("User-Agent", "spoolup-telemetry/3")
	if pass != "" {
		req.Header.Set("Authorization", "Bearer "+pass)
	}
	return req
}

// stream runs one TelemetryStream call. It returns nil when the game ended
// the stream with OK.
func (c *Client) stream(parent context.Context, pass string) (gotFrames bool, err error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	resp, err := c.hc.Do(c.newRequest(ctx, "TelemetryStream", pass, emptyRequest))
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if done, err := headerStatus(resp); done {
		return false, err
	}

	now := time.Now().UnixNano()
	c.lastFrame.Store(now)
	c.lastNew.Store(now)
	stop := make(chan struct{})
	defer close(stop)
	go c.watch(stop, cancel)
	defer c.flushHeld()

	var (
		hdr     [5]byte
		lastSeq uint64
		haveSeq bool
	)
	for {
		if _, err := io.ReadFull(resp.Body, hdr[:]); err != nil {
			if err == io.EOF {
				return gotFrames, trailerStatus(resp)
			}
			return gotFrames, err
		}
		if hdr[0] != 0 {
			return gotFrames, &RPCError{Code: CodeInternal, Message: "compressed message, but no compression was offered"}
		}
		n := binary.BigEndian.Uint32(hdr[1:])
		if n > maxFrame {
			// Unread: the connection is dropped rather than drained.
			return gotFrames, fmt.Errorf("%w: %d bytes", ErrFrameTooBig, n)
		}
		if cap(c.buf) < int(n) {
			c.buf = make([]byte, n, n+n/2)
		}
		msg := c.buf[:n]
		if _, err := io.ReadFull(resp.Body, msg); err != nil {
			return gotFrames, err
		}
		now := time.Now().UnixNano()
		c.lastFrame.Store(now)

		// A frame that doesn't decode is dropped on its own: the gRPC
		// framing around it is intact, so the next one is fine.
		if err := c.frame.Unmarshal(msg); err != nil {
			c.badFrames++
			if c.badFrames == 1 || c.badFrames%100 == 0 {
				c.logf("telemetry: dropped %d undecodable frame(s), last: %v", c.badFrames, err)
			}
			continue
		}
		gotFrames = true
		if h := c.frame.Header; h != nil {
			if haveSeq && h.Sequence == lastSeq {
				continue // the same frame sent again
			}
			lastSeq, haveSeq = h.Sequence, true
		}
		c.lastNew.Store(now)
		if c.Status() != Live {
			c.setStatus(Live)
		}
		if c.opt.OnFrame != nil {
			c.deliver()
		}
	}
}

// deliver hands c.frame to OnFrame, or holds a copy back when the last frame
// went out less than minFrameGap ago (see Options.OnFrame).
func (c *Client) deliver() {
	c.dmu.Lock()
	defer c.dmu.Unlock()
	now := time.Now()
	if wait := c.lastDeliver.Add(minFrameGap).Sub(now); wait > 0 {
		f := c.frame.Clone()
		if c.held != nil {
			c.skipped.Add(1)
			f.Events = mergeEvents(c.held.Events, f.Events)
		} else {
			c.heldTimer = time.AfterFunc(wait, c.deliverHeld)
		}
		c.held = f
		return
	}
	if c.held != nil {
		// The held frame is older than this one: only its events still count.
		c.skipped.Add(1)
		c.frame.Events = mergeEvents(c.held.Events, c.frame.Events)
		c.held = nil
		c.heldTimer.Stop()
	}
	c.lastDeliver = now
	c.opt.OnFrame(&c.frame)
}

func (c *Client) deliverHeld() {
	c.dmu.Lock()
	defer c.dmu.Unlock()
	f := c.held
	if f == nil {
		return
	}
	c.held = nil
	c.lastDeliver = time.Now()
	c.opt.OnFrame(f)
}

// flushHeld delivers a held frame when its stream ends, at once: it is the
// newest the game sent, and no later one is coming on this stream.
func (c *Client) flushHeld() {
	c.dmu.Lock()
	defer c.dmu.Unlock()
	if f := c.held; f != nil {
		c.held = nil
		c.heldTimer.Stop()
		c.lastDeliver = time.Now()
		c.opt.OnFrame(f)
	}
}

// mergeEvents keeps the events of a frame that is replaced, so a death or a
// spawn between two delivered frames is never lost.
func mergeEvents(older, newer *EventsFrame) *EventsFrame {
	if older == nil || len(older.Events) == 0 {
		return newer
	}
	out := &EventsFrame{Events: append([]GameEvent(nil), older.Events...)}
	if newer != nil {
		out.Events = append(out.Events, newer.Events...)
	}
	return out
}

// watch marks the link Stale and drops a silent connection; see staleAfter
// and silentLimit.
func (c *Client) watch(stop <-chan struct{}, cancel context.CancelFunc) {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		now := time.Now().UnixNano()
		if now-c.lastFrame.Load() > int64(c.silentLimit) {
			c.logf("telemetry: nothing received for %s, reconnecting", c.silentLimit)
			cancel()
			return
		}
		if c.Status() == Live && now-c.lastNew.Load() > int64(c.staleAfter) {
			c.mu.Lock()
			if Status(c.status.Load()) == Live && time.Now().UnixNano()-c.lastNew.Load() > int64(c.staleAfter) {
				c.status.Store(int32(Stale))
				c.logf("telemetry: %s", Stale)
				if c.opt.OnStatus != nil {
					c.opt.OnStatus(Stale)
				}
			}
			c.mu.Unlock()
		}
	}
}

// unary runs one unary call: in is the request message, out the response.
func (c *Client) unary(ctx context.Context, method string, in, out any) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, rpcTimeout)
		defer cancel()
	}
	resp, err := c.hc.Do(c.newRequest(ctx, method, c.passphrase(), grpcFrame(Marshal(in))))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if done, err := headerStatus(resp); done {
		if err == nil {
			err = &RPCError{Code: CodeInternal, Message: "OK with no response message"}
		}
		return err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxMessage+6))
	if err != nil {
		return err
	}
	if err := trailerStatus(resp); err != nil {
		return err
	}
	if len(body) < 5 {
		return &RPCError{Code: CodeInternal, Message: "OK with no response message"}
	}
	if body[0] != 0 {
		return &RPCError{Code: CodeInternal, Message: "compressed message, but no compression was offered"}
	}
	n := binary.BigEndian.Uint32(body[1:5])
	if uint64(n) > uint64(len(body)-5) {
		return &RPCError{Code: CodeInternal, Message: "truncated response message"}
	}
	if err := Unmarshal(body[5:5+n], out); err != nil {
		return &RPCError{Code: CodeInternal, Message: "bad response message: " + err.Error()}
	}
	return nil
}

// ListActions asks the game which actions Trigger accepts.
func (c *Client) ListActions(ctx context.Context) ([]Action, error) {
	var resp ListActionsResponse
	if err := c.unary(ctx, "ListTriggerableActions", &ListActionsRequest{}, &resp); err != nil {
		return nil, err
	}
	return resp.Actions, nil
}

// Trigger presses a game action once, or holds it for holdMs milliseconds
// (holdable actions only; 0 is a tap). The status says what the game did with
// the press; err is for calls that failed outright (for example
// PERMISSION_DENIED while the game's trigger actions are turned off).
func (c *Client) Trigger(ctx context.Context, name string, holdMs uint32) (TriggerStatus, string, error) {
	req := TriggerRequest{ActionName: name}
	if holdMs > 0 {
		req.HoldMs = &holdMs
	}
	var resp TriggerResponse
	if err := c.unary(ctx, "TriggerGameAction", &req, &resp); err != nil {
		return TriggerUnspecified, "", err
	}
	return resp.Status, resp.Message, nil
}
