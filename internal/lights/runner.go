package lights

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	setTimeout     = 2 * time.Second
	restoreTimeout = 3 * time.Second
	probeTimeout   = 4 * time.Second
	probeEvery     = time.Minute
	probeBackoff   = 5 * time.Second
	probeMax       = 2 * time.Minute
	setBackoff     = 250 * time.Millisecond
	setBackoffMax  = 30 * time.Second
	testLength     = 3 * time.Second
	slowInterval   = 250 * time.Millisecond // slower than this, a 350 ms flash can't be shown
)

type testReq struct {
	key   string
	reply chan error
}

// runner drives one output from its own goroutine: it renders the shared
// engine at its device's pace, so the engine's latest state always wins and a
// slow device only ever falls behind itself.
type runner struct {
	cfg     Config
	drv     driver
	eng     *engine
	logf    func(string, ...any)
	secrets []string

	poke  chan struct{}
	tests chan testReq
	quit  chan struct{}
	done  chan struct{}
	once  sync.Once

	mu     sync.Mutex
	ok     bool
	errMsg string

	// Owned by the goroutine.
	active     bool // we have taken the device over (Capture succeeded)
	haveLast   bool
	last       [3]int
	lastSent   time.Time
	notBefore  time.Time
	fails      int
	nextProbe  time.Time
	probeFails int
	test       *testState
	sinkSig    Signal
	sinkHits   int
	sinkSent   bool
}

type testState struct {
	eng   *engine
	key   string
	until time.Time
	reply chan error
}

func newRunner(cfg Config, drv driver, eng *engine, logf func(string, ...any)) *runner {
	r := &runner{
		cfg: cfg, drv: drv, eng: eng, logf: logf,
		poke:  make(chan struct{}, 1),
		tests: make(chan testReq),
		quit:  make(chan struct{}),
		done:  make(chan struct{}),
	}
	for _, s := range []string{cfg.Token, webhookSecret(cfg.URL)} {
		if len(s) >= 4 {
			r.secrets = append(r.secrets, s)
		}
	}
	return r
}

// wake asks for a render; latest wins, so a full channel is already enough.
func (r *runner) wake() {
	select {
	case r.poke <- struct{}{}:
	default:
	}
}

func (r *runner) stop() {
	r.once.Do(func() { close(r.quit) })
	<-r.done
}

func (r *runner) status() (bool, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ok, r.errMsg
}

func (r *runner) setStatus(err error) {
	msg := ""
	if err != nil {
		msg = r.redact(err.Error())
	}
	r.mu.Lock()
	was := r.errMsg
	r.ok, r.errMsg = err == nil, msg
	r.mu.Unlock()
	if msg != was {
		if msg == "" {
			r.logf("lights: %s is working", r.cfg.Name)
		} else {
			r.logf("lights: %s: %s", r.cfg.Name, msg)
		}
	}
}

// redact keeps tokens and webhook ids out of anything shown or logged, even if
// a device echoes them back.
func (r *runner) redact(s string) string {
	for _, sec := range r.secrets {
		s = strings.ReplaceAll(s, sec, "â€¦")
	}
	return s
}

func (r *runner) runTest(ctx context.Context, key string) error {
	req := testReq{key: key, reply: make(chan error, 1)}
	select {
	case r.tests <- req:
	case <-r.done:
		return errClosed
	case <-ctx.Done():
		return errTimeout
	}
	select {
	case err := <-req.reply:
		if err != nil {
			return errors.New(r.redact(err.Error()))
		}
		return nil
	case <-r.done:
		return errClosed
	case <-ctx.Done():
		return errTimeout
	}
}

func (r *runner) interval() time.Duration { return max(r.drv.Interval(), 20*time.Millisecond) }

func (r *runner) run() {
	defer close(r.done)
	defer r.drv.Close()
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	r.nextProbe = time.Now()
	for {
		now := time.Now()
		if !now.Before(r.nextProbe) {
			r.probe(now)
			now = time.Now()
		}
		wake := r.step(now)
		if wake.IsZero() || r.nextProbe.Before(wake) {
			wake = r.nextProbe
		}
		timer.Reset(max(time.Until(wake), time.Millisecond))
		select {
		case <-r.quit:
			r.shutdown()
			return
		case <-r.poke:
		case req := <-r.tests:
			r.beginTest(req)
		case <-timer.C:
		}
	}
}

func (r *runner) probe(now time.Time) {
	// A device that took a color in the last minute is plainly there.
	if r.active && r.fails == 0 && now.Sub(r.lastSent) < probeEvery {
		r.nextProbe = now.Add(probeEvery)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	err := r.drv.Probe(ctx)
	cancel()
	r.setStatus(err)
	if err == nil {
		r.probeFails = 0
		r.nextProbe = time.Now().Add(probeEvery)
		return
	}
	r.probeFails++
	r.nextProbe = time.Now().Add(min(probeBackoff<<min(r.probeFails-1, 6), probeMax))
}

func (r *runner) beginTest(req testReq) {
	if r.test != nil && r.test.reply != nil {
		r.test.reply <- errors.New("another test started")
	}
	pal := r.eng.palette()
	e := newEngine(pal, r.eng.isCalm())
	now := time.Now()
	e.show(req.key, now)
	r.test = &testState{eng: e, key: req.key, until: now.Add(testLength), reply: req.reply}
	r.notBefore = time.Time{} // a test is tried even while backing off
	r.haveLast = false
}

func (r *runner) finishTest(err error) {
	if r.test != nil && r.test.reply != nil {
		r.test.reply <- err
		r.test.reply = nil
	}
}

// step sends what should be showing now and returns when to look again (zero:
// only on a new signal).
func (r *runner) step(now time.Time) time.Time {
	if r.test != nil && !now.Before(r.test.until) {
		r.finishTest(nil)
		r.test = nil
		r.haveLast = false
	}
	if sink, ok := r.drv.(signalSink); ok {
		return r.stepSink(now, sink)
	}

	iv := r.interval()
	slow := iv > slowInterval
	var lead time.Duration
	if iv > 100*time.Millisecond {
		// A slow device glides over iv to the color we send, so send the
		// color for when it arrives.
		lead = iv
	}
	var c Color
	var animated, released bool
	if r.test != nil {
		c, _, _ = r.test.eng.render(now.Add(lead), slow)
		animated = true
	} else if !r.cfg.Enabled {
		released = true
	} else {
		c, animated, released = r.eng.render(now.Add(lead), slow)
	}

	if released {
		if r.active {
			r.restore()
		}
		return time.Time{}
	}
	if now.Before(r.notBefore) {
		return r.notBefore
	}
	if !r.active {
		ctx, cancel := context.WithTimeout(context.Background(), setTimeout)
		err := r.drv.Capture(ctx)
		cancel()
		if err != nil {
			// Without knowing what was there we couldn't put it back, so
			// leave the device alone and try again later.
			r.failed(now, err)
			r.finishTest(err)
			return r.notBefore
		}
		r.active = true
	}

	c = c.Scale(r.cfg.Brightness)
	refreshDue := false
	if rf, ok := r.drv.(refresher); ok && now.Sub(r.lastSent) >= rf.RefreshEvery() {
		refreshDue = true
	}
	if r.haveLast && c.key() == r.last && !refreshDue {
		return r.nextWake(now, animated)
	}
	ctx, cancel := context.WithTimeout(context.Background(), setTimeout)
	err := r.drv.Set(ctx, Frame{C: c, Transition: max(lead, 0)})
	cancel()
	r.finishTest(err)
	if err != nil {
		r.failed(now, err)
		return r.notBefore
	}
	// The pace counts from when the device was done, not from when we began:
	// a Set that waited on a shared budget mustn't let the next one crowd it.
	now = time.Now()
	r.succeeded(now)
	r.haveLast, r.last = true, c.key()
	return r.nextWake(now, animated)
}

func (r *runner) nextWake(now time.Time, animated bool) time.Time {
	if r.test != nil {
		return now.Add(r.interval())
	}
	if animated {
		return now.Add(r.interval())
	}
	if rf, ok := r.drv.(refresher); ok && r.active {
		return r.lastSent.Add(rf.RefreshEvery())
	}
	return time.Time{}
}

func (r *runner) failed(now time.Time, err error) {
	r.fails++
	r.notBefore = now.Add(min(setBackoff<<min(r.fails-1, 8), setBackoffMax))
	r.haveLast = false
	r.setStatus(err)
}

func (r *runner) succeeded(now time.Time) {
	if ok, _ := r.status(); r.fails > 0 || !ok {
		r.setStatus(nil)
	}
	r.fails = 0
	r.lastSent = now
	r.notBefore = now.Add(r.interval())
}

func (r *runner) restore() {
	ctx, cancel := context.WithTimeout(context.Background(), restoreTimeout)
	err := r.drv.Restore(ctx)
	cancel()
	if err != nil {
		r.logf("lights: %s: couldn't put the lights back: %s", r.cfg.Name, r.redact(err.Error()))
	}
	r.active, r.haveLast = false, false
	r.notBefore = time.Time{}
}

// stepSink feeds a signal output (a webhook): it gets the game's signal, not
// colors, and only on a change.
func (r *runner) stepSink(now time.Time, sink signalSink) time.Time {
	sig, hits := r.eng.signal()
	if !r.cfg.Enabled {
		sig = Signal{Context: "offline", Shields: -1}
	}
	if r.test != nil {
		sig = Signal{Severity: r.test.key, Context: "test", Shields: -1}
		if r.test.key == "identify" || r.test.key == "armistice" {
			sig = Signal{Severity: "info", Context: r.test.key, Shields: -1}
		}
	}
	hit := hits != r.sinkHits
	if r.sinkSent && sig == r.sinkSig && !hit {
		if r.test != nil {
			return r.test.until
		}
		return time.Time{}
	}
	if !r.sinkSent && sig.Context == "offline" && r.test == nil {
		return time.Time{} // nothing to say until the game shows up
	}
	if now.Before(r.notBefore) {
		return r.notBefore
	}
	send := sig
	if hit {
		send.Hit = true // a hit between two sends still reaches the player's automation
	}
	ctx, cancel := context.WithTimeout(context.Background(), setTimeout)
	err := sink.SendSignal(ctx, send)
	cancel()
	r.finishTest(err)
	if err != nil {
		r.failed(now, err)
		return r.notBefore
	}
	r.succeeded(now)
	r.sinkSig, r.sinkHits, r.sinkSent = sig, hits, true
	r.active = sig.Context != "offline"
	if r.test != nil {
		return r.test.until
	}
	return r.notBefore
}

func (r *runner) shutdown() {
	r.finishTest(errClosed)
	if sink, ok := r.drv.(signalSink); ok {
		if r.sinkSent && r.sinkSig.Context != "offline" {
			ctx, cancel := context.WithTimeout(context.Background(), restoreTimeout)
			_ = sink.SendSignal(ctx, Signal{Context: "offline", Shields: -1})
			cancel()
		}
		return
	}
	if r.active {
		r.restore()
	}
}
