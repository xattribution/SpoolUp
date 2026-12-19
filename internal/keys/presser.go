package keys

import (
	"errors"
	"sync"
	"time"
)

var (
	// ErrNotFocused: Star Citizen was not the window in front, so nothing was pressed.
	ErrNotFocused = errors.New("keys: Star Citizen is not the window in front")
	// ErrBusy: too many presses are already waiting their turn. The press was refused
	// rather than pressed long after it was asked for.
	ErrBusy = errors.New("keys: too many presses waiting")
	// ErrConflict: a held press holds a key this press needs, or a modifier this press
	// doesn't have, so the game would see another combination. Nothing was pressed.
	ErrConflict = errors.New("keys: a held press would change this combination")
	// ErrCanceled: the press was let go (released, its device left, focus lost) while it
	// waited its turn, so it never went down.
	ErrCanceled = errors.New("keys: let go before it was pressed")
	// ErrNoKeys: the combo is empty.
	ErrNoKeys = errors.New("keys: nothing to press")
)

// Reasons a Presser gives OnReleased when it lets go of a hold by itself. They match the
// protocol's `released` message.
const (
	WhyFocus   = "focus"   // Star Citizen stopped being the window in front
	WhyTimeout = "timeout" // held for MaxHold
	WhyGone    = "gone"    // the device that held it went away
)

// PresserOptions configure a Presser. Zero values take the defaults.
type PresserOptions struct {
	// TapMs is how long a tap holds its keys when the caller gives no time. Default 60.
	TapMs int
	// Focused reports whether Star Citizen is the window in front. It is asked right
	// before every press and, while anything is down, every FocusPoll. Nil means always
	// (a dry run).
	Focused func() bool
	// FocusPoll is how often focus is checked while keys are down. Default 250 ms.
	FocusPoll time.Duration
	// MaxHold is the longest a hold (or a timed tap) stays down. Default 2 minutes.
	MaxHold time.Duration
	// MaxWaiting is how many presses may wait their turn at once. Default 6.
	MaxWaiting int
	// OnReleased is told when the Presser lets go of a hold by itself (focus lost,
	// MaxHold, the owner went away), so the device can be told. It is called without the
	// Presser's lock held and may call back into it.
	OnReleased func(owner, id, why string)
	// Clock is the time source; the real clock when nil.
	Clock Clock
}

const (
	stateWaiting = iota
	stateDown
)

// press is one tap or hold, from when it is asked for until its keys are back up.
type press struct {
	owner, id string
	combo     Combo
	hold      bool
	state     int
	// settled is closed once the press no longer holds up those queued behind it: a tap
	// released, a hold down, or the press dropped.
	settled chan struct{}
	// cut is closed to cut a tap short, cancel a waiting press, or end a hold's timer.
	cut    chan struct{}
	isCut  bool
	isDone bool
}

// Presser schedules taps and holds on a Sender. It is the only path from a deck's press to
// the keyboard: one Tap is one press, it checks focus right before pressing, and it keeps
// overlapping presses from reaching the game as a different combination.
type Presser struct {
	s     Sender
	o     PresserOptions
	clock Clock

	mu      sync.Mutex
	presses []*press // waiting and down, oldest first
	polling bool
}

// NewPresser returns a Presser that presses through s.
func NewPresser(s Sender, opts PresserOptions) *Presser {
	if opts.TapMs <= 0 {
		opts.TapMs = 60
	}
	if opts.FocusPoll <= 0 {
		opts.FocusPoll = 250 * time.Millisecond
	}
	if opts.MaxHold <= 0 {
		opts.MaxHold = 2 * time.Minute
	}
	if opts.MaxWaiting <= 0 {
		opts.MaxWaiting = 6
	}
	clock := opts.Clock
	if clock == nil {
		clock = realClock{}
	}
	return &Presser{s: s, o: opts, clock: clock}
}

// Tap presses c once, keeps it down for holdMs (TapMs when holdMs <= 0, at most MaxHold)
// and releases it. It returns once the keys are back up.
//
// The keyboard is shared, so presses that overlap can mix: F5 pressed while another tap
// holds LAlt reaches the game as LAlt+F5, and two taps of one key share a single key-down.
// So a tap waits for the earlier taps it could mix with: those sharing a key, and any
// with a modifier when it has one or they do. Plain taps of different keys still overlap,
// so a long timed press doesn't hold up the lights. A tap against a key or modifier a hold
// keeps down is refused (ErrConflict): a hold can last minutes. At most MaxWaiting presses
// wait; past that, ErrBusy. A tap is cut short when Star Citizen loses focus, and
// ReleaseOwner(owner) drops it.
func (p *Presser) Tap(owner, id string, c Combo, holdMs int) error {
	if c.IsZero() {
		return ErrNoKeys
	}
	d := time.Duration(holdMs) * time.Millisecond
	if holdMs <= 0 {
		d = time.Duration(p.o.TapMs) * time.Millisecond
	}
	if d > p.o.MaxHold {
		d = p.o.MaxHold
	}
	pr := p.newPress(owner, id, c, false)
	if err := p.start(pr, nil); err != nil {
		return err
	}
	t := p.clock.NewTimer(d)
	cut := false
	select {
	case <-t.C():
	case <-pr.cut:
		t.Stop()
		cut = true
	}
	if c.Chord() && !cut && d < ChordLead {
		// The key comes up after the tap time as usual; the leader stays down until
		// ChordLead, so the game doesn't read its release as a tap of its own.
		n := len(pr.combo.Keys) - 1
		p.mu.Lock()
		err := p.s.Up(Combo{Keys: pr.combo.Keys[n:]})
		p.mu.Unlock()
		t := p.clock.NewTimer(ChordLead - d)
		select {
		case <-t.C():
		case <-pr.cut:
			t.Stop()
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if e := p.s.Up(Combo{Keys: pr.combo.Keys[:n]}); err == nil {
			err = e
		}
		p.finish(pr)
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	err := p.s.Up(pr.combo)
	p.finish(pr)
	return err
}

// ChordLead is the least time a chord's leading key stays down in a tap. Star Citizen
// reads a key released within 0.25 s as a tap of the key's own action (F4 alone cycles
// the camera), so F4 of "f4+np_add" is held past that while np_add is tapped.
const ChordLead = 350 * time.Millisecond

// Hold presses c and keeps it down until Release(owner, id). It returns once the keys are
// down. The Presser lets go by itself, telling OnReleased, when Star Citizen loses focus,
// after MaxHold, or on ReleaseOwner. Holding what the owner already holds does nothing.
func (p *Presser) Hold(owner, id string, c Combo) error {
	if c.IsZero() {
		return ErrNoKeys
	}
	pr := p.newPress(owner, id, c, true)
	return p.start(pr, func() {
		// Started under the lock, so a Release can't slip in before the limit is set.
		limit := p.clock.NewTimer(p.o.MaxHold)
		go func() {
			select {
			case <-limit.C():
				p.letGo(func(q *press) bool { return q == pr }, WhyTimeout, true)
			case <-pr.cut:
				limit.Stop()
			}
		}()
	})
}

// Release lets go of a hold. A release always goes through, focus or not, so no key stays
// stuck. A hold still waiting its turn is canceled.
func (p *Presser) Release(owner, id string) {
	p.letGo(func(q *press) bool { return q.hold && q.owner == owner && q.id == id }, "", false)
}

// ReleaseOwner lets go of everything owner holds and drops its waiting and running taps:
// its device disconnected or went silent. OnReleased is told about each hold, with why.
func (p *Presser) ReleaseOwner(owner string, why string) {
	p.letGo(func(q *press) bool { return q.owner == owner }, why, true)
}

// ReleaseAll lets go of every press, then tells the Sender to release every key it holds,
// whatever pressed it. For shutdown and for "release everything" in the app window.
func (p *Presser) ReleaseAll(why string) {
	p.letGo(func(*press) bool { return true }, why, true)
	p.s.ReleaseAll()
}

// Pressing reports how many presses are waiting or down.
func (p *Presser) Pressing() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.presses)
}

func (p *Presser) newPress(owner, id string, c Combo, hold bool) *press {
	return &press{owner: owner, id: id, combo: c, hold: hold, settled: make(chan struct{}), cut: make(chan struct{})}
}

// start queues pr behind the presses it could mix with, then presses it if nothing
// changed meanwhile. onDown runs under the lock right after the keys went down.
func (p *Presser) start(pr *press, onDown func()) error {
	p.mu.Lock()
	if pr.hold {
		for _, q := range p.presses {
			if q.hold && q.owner == pr.owner && q.id == pr.id {
				p.mu.Unlock()
				return nil
			}
		}
	}
	if p.heldConflict(pr) {
		p.mu.Unlock()
		return ErrConflict
	}
	var ahead []*press
	waiting := 0
	for _, q := range p.presses {
		if q.state == stateWaiting {
			waiting++
		}
		if !(q.hold && q.state == stateDown) && mix(q.combo, pr.combo) {
			ahead = append(ahead, q)
		}
	}
	if len(ahead) > 0 && waiting >= p.o.MaxWaiting {
		p.mu.Unlock()
		return ErrBusy
	}
	p.presses = append(p.presses, pr)
	p.mu.Unlock()

	for _, q := range ahead {
		select {
		case <-q.settled:
		case <-pr.cut:
		}
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if pr.isCut {
		p.finish(pr)
		return ErrCanceled
	}
	// A hold may have gone down while this press waited.
	if p.heldConflict(pr) {
		p.finish(pr)
		return ErrConflict
	}
	if p.o.Focused != nil && !p.o.Focused() {
		p.finish(pr)
		return ErrNotFocused
	}
	if err := p.s.Down(pr.combo); err != nil {
		p.finish(pr)
		return err
	}
	pr.state = stateDown
	if pr.hold {
		close(pr.settled)
	}
	if onDown != nil {
		onDown()
	}
	p.startPolling()
	return nil
}

// mix reports whether two presses overlapping in time could reach the game as another
// combination: they share a key, or either has a modifier.
func mix(a, b Combo) bool {
	if a.HasModifier() || b.HasModifier() || a.Chord() || b.Chord() {
		return true
	}
	return shareKey(a, b, false)
}

func shareKey(a, b Combo, plainOnly bool) bool {
	for _, x := range a.Keys {
		if plainOnly && x.Modifier() {
			continue
		}
		for _, y := range b.Keys {
			if x.id() == y.id() {
				return true
			}
		}
	}
	return false
}

// heldConflict reports whether a hold that is down would change pr: it holds a key pr
// presses (other than a modifier pr has too; that one stays down for both, as the game
// expects), or a modifier pr doesn't have.
func (p *Presser) heldConflict(pr *press) bool {
	for _, q := range p.presses {
		if !q.hold || q.state != stateDown || q == pr {
			continue
		}
		if shareKey(q.combo, pr.combo, true) || shareKey(pr.combo, q.combo, true) {
			return true
		}
		for _, k := range q.combo.Keys {
			if !k.Modifier() {
				continue
			}
			has := false
			for _, m := range pr.combo.Keys {
				if m.id() == k.id() {
					has = true
				}
			}
			if !has {
				return true
			}
		}
	}
	return false
}

// finish removes pr from the queue and wakes those waiting on it. Under the lock.
func (p *Presser) finish(pr *press) {
	if pr.isDone {
		return
	}
	pr.isDone = true
	for i, q := range p.presses {
		if q == pr {
			p.presses = append(p.presses[:i], p.presses[i+1:]...)
			break
		}
	}
	if pr.hold && pr.state == stateDown {
		// settled was closed when the hold went down.
	} else {
		close(pr.settled)
	}
	p.cutPress(pr)
}

func (p *Presser) cutPress(pr *press) {
	if !pr.isCut {
		pr.isCut = true
		close(pr.cut)
	}
}

// letGo releases the holds match picks that are down, cancels its waiting presses and
// cuts its running taps short (their own goroutines release them). With notify, each
// released hold is reported to OnReleased with why.
func (p *Presser) letGo(match func(*press) bool, why string, notify bool) {
	type note struct{ owner, id string }
	var notes []note
	p.mu.Lock()
	for _, q := range append([]*press(nil), p.presses...) {
		if !match(q) {
			continue
		}
		if q.hold && q.state == stateDown {
			_ = p.s.Up(q.combo)
			p.finish(q)
			if notify {
				notes = append(notes, note{q.owner, q.id})
			}
			continue
		}
		p.cutPress(q)
	}
	cb := p.o.OnReleased
	p.mu.Unlock()
	if cb != nil {
		for _, n := range notes {
			cb(n.owner, n.id, why)
		}
	}
}

// startPolling watches focus while anything is down. Under the lock.
func (p *Presser) startPolling() {
	if p.o.Focused == nil || p.polling {
		return
	}
	p.polling = true
	go p.poll()
}

func (p *Presser) poll() {
	for {
		t := p.clock.NewTimer(p.o.FocusPoll)
		<-t.C()
		p.mu.Lock()
		down := false
		for _, q := range p.presses {
			if q.state == stateDown {
				down = true
				break
			}
		}
		if !down {
			p.polling = false
			p.mu.Unlock()
			return
		}
		p.mu.Unlock()
		if !p.o.Focused() {
			p.letGo(func(q *press) bool { return q.state == stateDown }, WhyFocus, true)
		}
	}
}
