package keys

import (
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeClock runs a Presser's timers by hand.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
}

type fakeTimer struct {
	clock *fakeClock
	at    time.Time
	c     chan time.Time
}

func newFakeClock() *fakeClock { return &fakeClock{now: time.Unix(1_700_000_000, 0)} }

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fakeClock) NewTimer(d time.Duration) Timer {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := &fakeTimer{clock: f, at: f.now.Add(d), c: make(chan time.Time, 1)}
	if d <= 0 {
		t.c <- f.now
		return t
	}
	f.timers = append(f.timers, t)
	return t
}

func (t *fakeTimer) C() <-chan time.Time { return t.c }

func (t *fakeTimer) Stop() bool {
	f := t.clock
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, o := range f.timers {
		if o == t {
			f.timers = append(f.timers[:i], f.timers[i+1:]...)
			return true
		}
	}
	return false
}

func (f *fakeClock) pending() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.timers)
}

// advance moves time on, firing due timers in order.
func (f *fakeClock) advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	end := f.now.Add(d)
	for {
		next := -1
		for i, t := range f.timers {
			if !t.at.After(end) && (next < 0 || t.at.Before(f.timers[next].at)) {
				next = i
			}
		}
		if next < 0 {
			break
		}
		t := f.timers[next]
		f.timers = append(f.timers[:next], f.timers[next+1:]...)
		f.now = t.at
		t.c <- t.at
	}
	f.now = end
}

// waitFor polls cond in real time; the presser's goroutines need a moment to react.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

type rig struct {
	t      *testing.T
	clock  *fakeClock
	rec    *Recorder
	p      *Presser
	focus  atomic.Bool
	mu     sync.Mutex
	freed  []string // "owner/id why" from OnReleased
	useFoc bool
}

func newRig(t *testing.T, withFocus bool, opts PresserOptions) *rig {
	r := &rig{t: t, clock: newFakeClock(), rec: NewRecorder(), useFoc: withFocus}
	r.focus.Store(true)
	r.rec.Now = r.clock.Now
	opts.Clock = r.clock
	if withFocus {
		opts.Focused = r.focus.Load
	}
	opts.OnReleased = func(owner, id, why string) {
		r.mu.Lock()
		r.freed = append(r.freed, owner+"/"+id+" "+why)
		r.mu.Unlock()
	}
	r.p = NewPresser(r.rec, opts)
	t.Cleanup(func() { r.p.ReleaseAll("test over") })
	return r
}

func (r *rig) released() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.freed...)
}

// tap runs a Tap in the background; its result arrives on the channel.
func (r *rig) tap(owner, id, combo string, ms int) <-chan error {
	done := make(chan error, 1)
	go func() { done <- r.p.Tap(owner, id, MustParseCombo(combo), ms) }()
	return done
}

func (r *rig) events(n int) {
	r.t.Helper()
	waitFor(r.t, "key events", func() bool { return len(r.rec.Events()) >= n })
	if got := len(r.rec.Events()); got != n {
		r.t.Fatalf("got %d key events, want %d: %v", got, n, r.rec.Log())
	}
}

func (r *rig) timers(n int) {
	r.t.Helper()
	waitFor(r.t, "timers", func() bool { return r.clock.pending() == n })
}

func (r *rig) pressing(n int) {
	r.t.Helper()
	waitFor(r.t, "presses", func() bool { return r.p.Pressing() == n })
}

func result(t *testing.T, ch <-chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(3 * time.Second):
		t.Fatal("press never finished")
		return nil
	}
}

func TestTapPressesModifiersFirstAndReleasesThemLast(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	done := r.tap("deck", "gear", "f6+lalt", 0)
	r.events(2)
	r.timers(1)
	r.clock.advance(59 * time.Millisecond)
	time.Sleep(5 * time.Millisecond)
	if len(r.rec.Events()) != 2 {
		t.Fatalf("released before TapMs: %v", r.rec.Log())
	}
	r.clock.advance(time.Millisecond)
	if err := result(t, done); err != nil {
		t.Fatal(err)
	}
	checkLog(t, r.rec, "+lalt", "+f6", "-f6", "-lalt")
	ev := r.rec.Events()
	if ev[0].Batch != ev[1].Batch || ev[2].Batch != ev[3].Batch {
		t.Errorf("each half of a tap should be one SendInput call: %+v", ev)
	}
	if d := ev[2].At.Sub(ev[1].At); d != 60*time.Millisecond {
		t.Errorf("held %v, want 60ms", d)
	}
}

func TestChordTapHoldsItsLeaderPastTheTapTime(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	done := r.tap("deck", "fov", "f4+np_add", 0)
	r.events(2)
	r.timers(1)
	r.clock.advance(60 * time.Millisecond)
	r.events(3) // np_add up, F4 still down
	r.timers(1)
	r.clock.advance(ChordLead - 61*time.Millisecond)
	time.Sleep(5 * time.Millisecond)
	r.events(3)
	r.clock.advance(time.Millisecond)
	if err := result(t, done); err != nil {
		t.Fatal(err)
	}
	checkLog(t, r.rec, "+f4", "+np_add", "-np_add", "-f4")
	ev := r.rec.Events()
	if d := ev[3].At.Sub(ev[0].At); d != ChordLead {
		t.Errorf("F4 held %v, want %v", d, ChordLead)
	}
}

func TestTapUsesGivenTimeCappedAtMaxHold(t *testing.T) {
	r := newRig(t, false, PresserOptions{MaxHold: time.Second})
	done := r.tap("deck", "land", "n", 1500)
	r.events(1)
	r.timers(1)
	r.clock.advance(999 * time.Millisecond)
	time.Sleep(5 * time.Millisecond)
	r.events(1)
	r.clock.advance(time.Millisecond)
	if err := result(t, done); err != nil {
		t.Fatal(err)
	}
	checkLog(t, r.rec, "+n", "-n")
}

func TestTapNotFocusedPressesNothing(t *testing.T) {
	r := newRig(t, true, PresserOptions{})
	r.focus.Store(false)
	if err := result(t, r.tap("deck", "gear", "n", 0)); !errors.Is(err, ErrNotFocused) {
		t.Fatalf("Tap = %v, want ErrNotFocused", err)
	}
	if err := r.p.Hold("deck", "ptt", MustParseCombo("np_add")); !errors.Is(err, ErrNotFocused) {
		t.Fatalf("Hold = %v, want ErrNotFocused", err)
	}
	checkLog(t, r.rec)
	if r.p.Pressing() != 0 {
		t.Fatal("a refused press stayed queued")
	}
}

func TestPlainTapsOfDifferentKeysOverlap(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	long := r.tap("deck", "autoland", "n", 1000)
	r.events(1)
	r.timers(1)
	short := r.tap("deck", "lights", "l", 0)
	r.events(2)
	r.timers(2)
	r.clock.advance(60 * time.Millisecond)
	if err := result(t, short); err != nil {
		t.Fatal(err)
	}
	r.clock.advance(940 * time.Millisecond)
	if err := result(t, long); err != nil {
		t.Fatal(err)
	}
	checkLog(t, r.rec, "+n", "+l", "-l", "-n")
}

func TestTapsSharingAKeyTakeTurns(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	first := r.tap("deck", "a", "n", 0)
	r.events(1)
	r.timers(1)
	second := r.tap("other", "b", "n", 0)
	r.pressing(2)
	r.clock.advance(60 * time.Millisecond)
	if err := result(t, first); err != nil {
		t.Fatal(err)
	}
	r.events(3)
	r.timers(1)
	r.clock.advance(60 * time.Millisecond)
	if err := result(t, second); err != nil {
		t.Fatal(err)
	}
	// Two separate presses, never one shared key-down.
	checkLog(t, r.rec, "+n", "-n", "+n", "-n")
}

func TestTapWaitsForAModifierTap(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	shields := r.tap("deck", "shields-down", "lalt+f7", 200)
	r.events(2)
	r.timers(1)
	// Weapons + (F5) must not reach the game as LAlt+F5.
	weapons := r.tap("deck", "weapons-up", "f5", 0)
	r.pressing(2)
	time.Sleep(5 * time.Millisecond)
	r.events(2)
	r.clock.advance(200 * time.Millisecond)
	if err := result(t, shields); err != nil {
		t.Fatal(err)
	}
	r.events(5)
	r.timers(1)
	r.clock.advance(60 * time.Millisecond)
	if err := result(t, weapons); err != nil {
		t.Fatal(err)
	}
	checkLog(t, r.rec, "+lalt", "+f7", "-f7", "-lalt", "+f5", "-f5")
	// And the other way round: a modifier tap waits for a plain one.
	r.rec.Reset()
	plain := r.tap("deck", "weapons-up", "f5", 100)
	r.events(1)
	r.timers(1)
	mod := r.tap("deck", "shields-down", "lalt+f7", 0)
	r.pressing(2)
	r.clock.advance(100 * time.Millisecond)
	if err := result(t, plain); err != nil {
		t.Fatal(err)
	}
	r.events(4)
	r.timers(1)
	r.clock.advance(60 * time.Millisecond)
	if err := result(t, mod); err != nil {
		t.Fatal(err)
	}
	checkLog(t, r.rec, "+f5", "-f5", "+lalt", "+f7", "-f7", "-lalt")
}

func TestQueueOverflowIsErrBusy(t *testing.T) {
	r := newRig(t, false, PresserOptions{MaxWaiting: 2})
	first := r.tap("deck", "a", "lalt+a", 1000)
	r.events(2)
	r.timers(1)
	w1 := r.tap("deck", "b", "lalt+b", 0)
	r.pressing(2)
	w2 := r.tap("deck", "c", "lalt+c", 0)
	r.pressing(3)
	if err := result(t, r.tap("deck", "d", "lalt+d", 0)); !errors.Is(err, ErrBusy) {
		t.Fatalf("fourth tap = %v, want ErrBusy", err)
	}
	if err := result(t, r.tap("deck", "e", "e", 0)); !errors.Is(err, ErrBusy) {
		t.Fatalf("plain tap behind a modifier tap with a full queue = %v, want ErrBusy", err)
	}
	r.clock.advance(1000 * time.Millisecond)
	if err := result(t, first); err != nil {
		t.Fatal(err)
	}
	for _, ch := range []<-chan error{w1, w2} {
		r.timers(1)
		r.clock.advance(60 * time.Millisecond)
		if err := result(t, ch); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(r.rec.Events()); n != 12 {
		t.Fatalf("events = %v", r.rec.Log())
	}
	for _, e := range r.rec.Events() {
		if e.Key == "d" || e.Key == "e" {
			t.Fatal("a refused tap was pressed")
		}
	}
}

func TestHeldModifierRefusesOtherPresses(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	// Proximity push-to-talk holds LAlt.
	if err := r.p.Hold("deck", "prox-ptt", MustParseCombo("lalt+x")); err != nil {
		t.Fatal(err)
	}
	r.events(2)
	if err := result(t, r.tap("deck", "weapons-up", "f5", 0)); !errors.Is(err, ErrConflict) {
		t.Fatalf("plain tap under a held modifier = %v, want ErrConflict", err)
	}
	if err := r.p.Hold("deck", "ptt", MustParseCombo("np_add")); !errors.Is(err, ErrConflict) {
		t.Fatalf("plain hold under a held modifier = %v, want ErrConflict", err)
	}
	if err := result(t, r.tap("deck", "x-again", "lalt+x", 0)); !errors.Is(err, ErrConflict) {
		t.Fatalf("tap of a held key = %v, want ErrConflict", err)
	}
	// A press with the same modifier is what the game expects to see.
	ok := r.tap("deck", "y", "lalt+y", 0)
	r.events(3)
	r.timers(2) // the tap and the hold's limit
	r.clock.advance(60 * time.Millisecond)
	if err := result(t, ok); err != nil {
		t.Fatal(err)
	}
	checkLog(t, r.rec, "+lalt", "+x", "+y", "-y")
	r.p.Release("deck", "prox-ptt")
	checkLog(t, r.rec, "+lalt", "+x", "+y", "-y", "-x", "-lalt")
	if len(r.released()) != 0 {
		t.Errorf("a player's release is not reported: %v", r.released())
	}
}

func TestPlainHoldAllowsModifierTap(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	if err := r.p.Hold("deck", "ptt", MustParseCombo("np_add")); err != nil {
		t.Fatal(err)
	}
	done := r.tap("deck", "doors", "lalt+n", 0)
	r.events(3)
	r.timers(2)
	r.clock.advance(60 * time.Millisecond)
	if err := result(t, done); err != nil {
		t.Fatal(err)
	}
	if err := result(t, r.tap("deck", "ptt-tap", "np_add", 0)); !errors.Is(err, ErrConflict) {
		t.Fatalf("tap of the held key = %v, want ErrConflict", err)
	}
	r.p.Release("deck", "ptt")
	checkLog(t, r.rec, "+np_add", "+lalt", "+n", "-n", "-lalt", "-np_add")
}

func TestHoldsShareAModifier(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	if err := r.p.Hold("a", "one", MustParseCombo("lalt+x")); err != nil {
		t.Fatal(err)
	}
	if err := r.p.Hold("b", "two", MustParseCombo("lalt+y")); err != nil {
		t.Fatal(err)
	}
	r.p.Release("a", "one")
	if got := HeldSorted(r.rec); !reflect.DeepEqual(got, []string{"lalt", "y"}) {
		t.Fatalf("Held = %v", got)
	}
	r.p.Release("b", "two")
	checkLog(t, r.rec, "+lalt", "+x", "+y", "-x", "-y", "-lalt")
}

func TestHoldTwiceAndReleaseUnknown(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	c := MustParseCombo("np_add")
	if err := r.p.Hold("deck", "ptt", c); err != nil {
		t.Fatal(err)
	}
	if err := r.p.Hold("deck", "ptt", c); err != nil {
		t.Fatal(err)
	}
	r.p.Release("deck", "nothing")
	r.p.Release("other", "ptt")
	r.p.Release("deck", "ptt")
	r.p.Release("deck", "ptt")
	checkLog(t, r.rec, "+np_add", "-np_add")
}

func TestHoldWaitsForTapAndCanBeCanceled(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	tap := r.tap("deck", "boost", "lshift+b", 100)
	r.events(2)
	r.timers(1)
	held := make(chan error, 1)
	go func() { held <- r.p.Hold("deck", "ptt", MustParseCombo("np_add")) }()
	r.pressing(2)
	// Let go before it got its turn: it never goes down.
	r.p.Release("deck", "ptt")
	if err := result(t, held); !errors.Is(err, ErrCanceled) {
		t.Fatalf("Hold = %v, want ErrCanceled", err)
	}
	r.clock.advance(100 * time.Millisecond)
	if err := result(t, tap); err != nil {
		t.Fatal(err)
	}
	checkLog(t, r.rec, "+lshift", "+b", "-b", "-lshift")

	// Not canceled: it goes down once the tap is up.
	tap = r.tap("deck", "boost", "lshift+b", 100)
	r.events(6)
	r.timers(1)
	go func() { held <- r.p.Hold("deck", "ptt", MustParseCombo("np_add")) }()
	r.pressing(2)
	time.Sleep(5 * time.Millisecond)
	r.events(6)
	r.clock.advance(100 * time.Millisecond)
	if err := result(t, tap); err != nil {
		t.Fatal(err)
	}
	if err := result(t, held); err != nil {
		t.Fatal(err)
	}
	r.p.Release("deck", "ptt")
	checkLog(t, r.rec, "+lshift", "+b", "-b", "-lshift", "+lshift", "+b", "-b", "-lshift", "+np_add", "-np_add")
}

func TestFocusLossReleasesHold(t *testing.T) {
	r := newRig(t, true, PresserOptions{})
	if err := r.p.Hold("deck", "ptt", MustParseCombo("ralt+np_add")); err != nil {
		t.Fatal(err)
	}
	r.events(2)
	r.timers(2) // the hold limit and the focus poll
	r.clock.advance(250 * time.Millisecond)
	r.timers(2) // still focused: polling goes on
	r.events(2)
	r.focus.Store(false)
	r.clock.advance(250 * time.Millisecond)
	r.events(4)
	checkLog(t, r.rec, "+ralt", "+np_add", "-np_add", "-ralt")
	waitFor(t, "OnReleased", func() bool { return len(r.released()) == 1 })
	if got := r.released(); got[0] != "deck/ptt focus" {
		t.Fatalf("released = %v", got)
	}
	// Polling stops once nothing is down.
	r.clock.advance(250 * time.Millisecond)
	r.timers(0)
	// The player's own "up" afterwards finds nothing held.
	r.p.Release("deck", "ptt")
	r.events(4)
}

func TestFocusLossCutsATapShort(t *testing.T) {
	r := newRig(t, true, PresserOptions{})
	done := r.tap("deck", "autoland", "n", 5000)
	r.events(1)
	r.timers(2)
	r.focus.Store(false)
	r.clock.advance(250 * time.Millisecond)
	if err := result(t, done); err != nil {
		t.Fatal(err)
	}
	checkLog(t, r.rec, "+n", "-n")
	if d := r.rec.Events()[1].At.Sub(r.rec.Events()[0].At); d != 250*time.Millisecond {
		t.Errorf("cut after %v, want 250ms", d)
	}
	if len(r.released()) != 0 {
		t.Errorf("taps are not reported as released: %v", r.released())
	}
}

func TestWaitingTapChecksFocusWhenItsTurnComes(t *testing.T) {
	r := newRig(t, true, PresserOptions{})
	first := r.tap("deck", "a", "lalt+a", 100)
	r.events(2)
	r.timers(2)
	second := r.tap("deck", "b", "lalt+b", 0)
	r.pressing(2)
	r.focus.Store(false)
	r.clock.advance(100 * time.Millisecond)
	if err := result(t, first); err != nil {
		t.Fatal(err)
	}
	if err := result(t, second); !errors.Is(err, ErrNotFocused) {
		t.Fatalf("second = %v, want ErrNotFocused", err)
	}
	checkLog(t, r.rec, "+lalt", "+a", "-a", "-lalt")
}

func TestMaxHold(t *testing.T) {
	r := newRig(t, false, PresserOptions{MaxHold: 2 * time.Second})
	if err := r.p.Hold("deck", "ptt", MustParseCombo("np_add")); err != nil {
		t.Fatal(err)
	}
	r.timers(1)
	r.clock.advance(1999 * time.Millisecond)
	time.Sleep(5 * time.Millisecond)
	r.events(1)
	r.clock.advance(time.Millisecond)
	r.events(2)
	waitFor(t, "OnReleased", func() bool { return len(r.released()) == 1 })
	if got := r.released(); got[0] != "deck/ptt timeout" {
		t.Fatalf("released = %v", got)
	}
	// A hold released by its player stops its limit timer.
	if err := r.p.Hold("deck", "ptt", MustParseCombo("np_add")); err != nil {
		t.Fatal(err)
	}
	r.timers(1)
	r.p.Release("deck", "ptt")
	r.timers(0)
}

func TestReleaseOwner(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	if err := r.p.Hold("tablet", "ptt", MustParseCombo("np_add")); err != nil {
		t.Fatal(err)
	}
	if err := r.p.Hold("phone", "lights", MustParseCombo("l")); err != nil {
		t.Fatal(err)
	}
	run := r.tap("tablet", "y", "lalt+y", 1000)
	r.events(4)
	waiting := r.tap("tablet", "z", "lalt+z", 0)
	waiting2 := r.tap("tablet", "n", "n", 0)
	r.pressing(5)

	r.p.ReleaseOwner("tablet", WhyGone)
	for _, ch := range []<-chan error{waiting, waiting2} {
		if err := result(t, ch); !errors.Is(err, ErrCanceled) {
			t.Fatalf("waiting tap = %v, want ErrCanceled", err)
		}
	}
	if err := result(t, run); err != nil {
		t.Fatal(err)
	}
	if got := HeldSorted(r.rec); !reflect.DeepEqual(got, []string{"l"}) {
		t.Fatalf("Held = %v", got)
	}
	waitFor(t, "OnReleased", func() bool { return len(r.released()) == 1 })
	if got := r.released(); got[0] != "tablet/ptt gone" {
		t.Fatalf("released = %v", got)
	}
	for _, e := range r.rec.Events() {
		if e.Key == "z" || e.Key == "n" {
			t.Fatal("a canceled tap was pressed")
		}
	}
	r.p.Release("phone", "lights")
	if len(r.rec.Held()) != 0 {
		t.Fatalf("Held = %v", r.rec.Held())
	}
}

func TestReleaseAll(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	_ = r.p.Hold("a", "1", MustParseCombo("lalt+x"))
	_ = r.p.Hold("b", "2", MustParseCombo("lalt+y"))
	tap := r.tap("c", "3", "lalt+z", 5000)
	r.events(4)
	// Something pressed outside the Presser is let go too.
	_ = r.rec.Down(MustParseCombo("rctrl+q"))
	r.p.ReleaseAll(WhyGone)
	if len(r.rec.Held()) != 0 {
		t.Fatalf("Held = %v", r.rec.Held())
	}
	if err := result(t, tap); err != nil {
		t.Fatal(err)
	}
	r.pressing(0)
	waitFor(t, "OnReleased", func() bool { return len(r.released()) == 2 })
	// Every key that went down came up, and modifiers last.
	downs, ups := map[string]int{}, map[string]int{}
	lastPlainUp, firstModUp := -1, -1
	for i, e := range r.rec.Events() {
		if e.Down {
			downs[e.Key]++
			continue
		}
		ups[e.Key]++
		k := scancodes[e.Key]
		if k.Modifier() && firstModUp < 0 {
			firstModUp = i
		}
		if !k.Modifier() {
			lastPlainUp = i
		}
	}
	if !reflect.DeepEqual(downs, ups) {
		t.Fatalf("downs %v ups %v: %v", downs, ups, r.rec.Log())
	}
	if firstModUp < lastPlainUp {
		t.Fatalf("a modifier came up before a key: %v", r.rec.Log())
	}
}

func TestEmptyCombo(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	if err := r.p.Tap("deck", "x", Combo{}, 0); !errors.Is(err, ErrNoKeys) {
		t.Fatal(err)
	}
	if err := r.p.Hold("deck", "x", Combo{}); !errors.Is(err, ErrNoKeys) {
		t.Fatal(err)
	}
}

func TestSenderErrorLeavesNothingQueued(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	r.rec.Fail = func([]KeyEvent) (int, error) { return 0, errRefused }
	if err := result(t, r.tap("deck", "x", "n", 0)); !errors.Is(err, errRefused) {
		t.Fatalf("Tap = %v", err)
	}
	if err := r.p.Hold("deck", "y", MustParseCombo("m")); !errors.Is(err, errRefused) {
		t.Fatalf("Hold = %v", err)
	}
	r.pressing(0)
	r.rec.Fail = nil
	// The failed hold doesn't block the next one.
	if err := r.p.Hold("deck", "y", MustParseCombo("m")); err != nil {
		t.Fatal(err)
	}
}

// Many devices pressing at once: whatever the interleaving, every key that went down comes
// up, and no plain key is ever down while a modifier it wasn't pressed with is down.
func TestConcurrentPressesStayClean(t *testing.T) {
	rec := NewRecorder()
	p := NewPresser(rec, PresserOptions{TapMs: 1, MaxWaiting: 100})
	combos := []string{"n", "l", "lalt+f7", "f5", "lalt+y", "ralt+np_8", "lshift+b", "n"}
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = p.Tap("dev", "x", MustParseCombo(combos[i%len(combos)]), 1)
		}(i)
	}
	wg.Wait()
	if len(rec.Held()) != 0 {
		t.Fatalf("Held = %v", rec.Held())
	}
	down := map[string]bool{}
	for _, e := range rec.Events() {
		down[e.Key] = e.Down
		if !e.Down || scancodes[e.Key].Modifier() {
			continue
		}
		// A plain key going down: count the modifiers down with it.
		for k, d := range down {
			if d && scancodes[k].Modifier() {
				// It must belong to the same combo, i.e. that combo has this key.
				ok := false
				for _, c := range combos {
					cc := MustParseCombo(c)
					if cc.Keys[len(cc.Keys)-1].Name == e.Key {
						for _, m := range cc.Keys {
							if m.Name == k {
								ok = true
							}
						}
					}
				}
				if !ok {
					t.Fatalf("%s went down while %s was held: %v", e.Key, k, rec.Log())
				}
			}
		}
	}
}

// A mouse button bound to an action is tapped, held and let go like a key, with the same
// focus rule and the same counts: a mouse button that went down comes up.
func TestMouseButtonTapAndHold(t *testing.T) {
	r := newRig(t, true, PresserOptions{})
	done := r.tap("deck", "missile-mode", "mo1_mouse3", 0)
	r.events(1)
	r.timers(2) // the tap and the focus poll
	r.clock.advance(60 * time.Millisecond)
	if err := result(t, done); err != nil {
		t.Fatal(err)
	}
	checkLog(t, r.rec, "+mouse3", "-mouse3")

	r.rec.Reset()
	if err := r.p.Hold("deck", "fire", MustParseCombo("lalt+mouse1")); err != nil {
		t.Fatal(err)
	}
	if got := HeldSorted(r.rec); !reflect.DeepEqual(got, []string{"lalt", "mouse1"}) {
		t.Fatalf("Held = %v", got)
	}
	r.p.ReleaseOwner("deck", "gone")
	checkLog(t, r.rec, "+lalt", "+mouse1", "-mouse1", "-lalt")
	if len(r.rec.Held()) != 0 {
		t.Fatalf("still held: %v", r.rec.Held())
	}

	// not in front: nothing goes down
	r.rec.Reset()
	r.focus.Store(false)
	if err := result(t, r.tap("deck", "missile-mode", "mouse3", 0)); !errors.Is(err, ErrNotFocused) {
		t.Fatalf("tap without focus = %v", err)
	}
	if n := len(r.rec.Events()); n != 0 {
		t.Fatalf("pressed without focus: %v", r.rec.Log())
	}
}

// A wheel notch is one event on the way down; its release counts but sends nothing real
// (the Recorder still lists it, as the counter hands it over).
func TestMouseWheelNotch(t *testing.T) {
	r := newRig(t, false, PresserOptions{})
	done := r.tap("deck", "zoom", "mwheel_up", 0)
	r.events(1)
	r.timers(1)
	r.clock.advance(60 * time.Millisecond)
	if err := result(t, done); err != nil {
		t.Fatal(err)
	}
	if len(r.rec.Held()) != 0 {
		t.Fatalf("wheel still counted as held: %v", r.rec.Held())
	}
}
