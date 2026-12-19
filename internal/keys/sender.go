package keys

import (
	"errors"
	"sort"
	"sync"
	"time"
)

// errShortSend is returned when a sender got only some of a batch through without saying
// why (SendInput blocked by another program, or by Windows' integrity levels).
var errShortSend = errors.New("keys: the system took only part of the key events")

// Sender presses and releases physical keys. Every implementation counts references per
// physical key: two held combos can share a modifier, and the first to let go must not
// release it under the other. A key goes down when its count leaves zero and up when it
// returns to zero.
type Sender interface {
	// Down presses the combo's keys in order (modifiers first) that aren't already down,
	// in one batch where the sender can.
	Down(c Combo) error
	// Up releases the combo's keys in reverse order, each only when no other press still
	// holds it. Releasing a key that isn't held does nothing.
	Up(c Combo) error
	// ReleaseAll lets go of every key the sender holds, whatever its count. It is safe to
	// call at any time, more than once, and from an exit path.
	ReleaseAll()
	// Held lists the names of the keys currently down, in the order they went down.
	Held() []string
}

// KeyEvent is one key going down or up, as handed to a sender's backend.
type KeyEvent struct {
	Key  Key
	Down bool
}

// counter is the reference counting every Sender shares. send does the actual pressing
// and returns how many of the events it got through, in order.
type counter struct {
	mu    sync.Mutex
	count map[uint32]int
	keys  map[uint32]Key
	order []uint32 // press order of the keys down, for Held and ReleaseAll
	// stuck are keys whose release failed. They stay listed as held so ReleaseAll tries
	// again: a key that went down must come up.
	stuck map[uint32]bool
	send  func([]KeyEvent) (int, error)
}

func newCounter(send func([]KeyEvent) (int, error)) *counter {
	return &counter{count: map[uint32]int{}, keys: map[uint32]Key{}, stuck: map[uint32]bool{}, send: send}
}

func (s *counter) Down(c Combo) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var events []KeyEvent
	for _, k := range c.Keys {
		id := k.id()
		if s.count[id] == 0 && !s.stuck[id] {
			events = append(events, KeyEvent{Key: k, Down: true})
		}
		s.count[id]++
		if _, ok := s.keys[id]; !ok {
			s.keys[id] = k
			s.order = append(s.order, id)
		}
	}
	if len(events) == 0 {
		return nil
	}
	sent, err := s.send(events)
	if sent > len(events) {
		sent = len(events)
	}
	if err == nil && sent < len(events) {
		err = errShortSend
	}
	if err != nil {
		// The press failed, so it holds nothing: undo its counts. What did go down comes
		// straight back up, newest first, since a half-pressed combo is a different one.
		for _, k := range c.Keys {
			id := k.id()
			if s.count[id] > 1 {
				s.count[id]--
			} else {
				delete(s.count, id)
			}
		}
		var undo []KeyEvent
		for i := sent - 1; i >= 0; i-- {
			undo = append(undo, KeyEvent{Key: events[i].Key})
		}
		_ = s.release(undo)
		for _, k := range c.Keys {
			if id := k.id(); s.count[id] == 0 && !s.stuck[id] {
				s.forget(id)
			}
		}
		return err
	}
	return nil
}

func (s *counter) forget(id uint32) {
	delete(s.keys, id)
	for i, o := range s.order {
		if o == id {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
}

// release sends key-ups and records the ones that didn't go through as stuck.
func (s *counter) release(events []KeyEvent) error {
	if len(events) == 0 {
		return nil
	}
	sent, err := s.send(events)
	if err == nil && sent < len(events) {
		err = errShortSend
	}
	for i, e := range events {
		id := e.Key.id()
		if i < sent {
			delete(s.stuck, id)
			if s.count[id] == 0 {
				s.forget(id)
			}
		} else {
			s.stuck[id] = true
		}
	}
	return err
}

func (s *counter) Up(c Combo) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var events []KeyEvent
	for i := len(c.Keys) - 1; i >= 0; i-- {
		k := c.Keys[i]
		id := k.id()
		n := s.count[id]
		switch {
		case n > 1:
			s.count[id] = n - 1
		case n == 1:
			delete(s.count, id)
			events = append(events, KeyEvent{Key: s.keys[id]})
		}
	}
	return s.release(events)
}

func (s *counter) ReleaseAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Non-modifiers first, then modifiers, each newest first, so no key is ever seen with
	// a modifier it wasn't pressed with.
	var plain, mods []KeyEvent
	for i := len(s.order) - 1; i >= 0; i-- {
		k := s.keys[s.order[i]]
		if k.Modifier() {
			mods = append(mods, KeyEvent{Key: k})
		} else {
			plain = append(plain, KeyEvent{Key: k})
		}
	}
	s.count = map[uint32]int{}
	_ = s.release(append(plain, mods...))
}

func (s *counter) Held() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.keys[id].Name)
	}
	return out
}

// Event is one key event a Recorder saw.
type Event struct {
	At    time.Time
	Key   string // Star Citizen's name, e.g. "lalt"
	Scan  uint16
	Ext   bool
	Down  bool
	Batch int // events sent together share a batch number (one SendInput call)
}

// String is "+lalt" for a key going down and "-lalt" for one coming up.
func (e Event) String() string {
	if e.Down {
		return "+" + e.Key
	}
	return "-" + e.Key
}

// Recorder is a Sender that presses nothing and records every key event with its time.
// It is the sender for tests and for --dry-run.
type Recorder struct {
	*counter
	mu      sync.Mutex
	events  []Event
	batches int
	// Now stamps the events; time.Now when nil.
	Now func() time.Time
	// Fail, when set, is asked before each batch; an error stops the batch after the
	// events it says went through. For testing a sender that Windows refuses.
	Fail func(events []KeyEvent) (sent int, err error)
	// OnEvents, when set, is called with each batch after it is recorded (the dry-run
	// log). It must not call back into the Recorder.
	OnEvents func([]Event)
}

// NewRecorder returns an empty Recorder.
func NewRecorder() *Recorder {
	r := &Recorder{}
	r.counter = newCounter(r.record)
	return r
}

func (r *Recorder) record(events []KeyEvent) (int, error) {
	sent, err := len(events), error(nil)
	if r.Fail != nil {
		sent, err = r.Fail(events)
		if sent > len(events) {
			sent = len(events)
		}
	}
	now := time.Now
	if r.Now != nil {
		now = r.Now
	}
	at := now()
	r.mu.Lock()
	r.batches++
	batch := make([]Event, 0, sent)
	for _, e := range events[:sent] {
		batch = append(batch, Event{At: at, Key: e.Key.Name, Scan: e.Key.Scan, Ext: e.Key.Extended, Down: e.Down, Batch: r.batches})
	}
	r.events = append(r.events, batch...)
	notify := r.OnEvents
	r.mu.Unlock()
	if notify != nil && len(batch) > 0 {
		notify(batch)
	}
	return sent, err
}

// Events returns a copy of everything recorded so far.
func (r *Recorder) Events() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Event(nil), r.events...)
}

// Log returns the recorded events as strings ("+lalt", "+n", "-n", "-lalt").
func (r *Recorder) Log() []string {
	events := r.Events()
	out := make([]string, len(events))
	for i, e := range events {
		out[i] = e.String()
	}
	return out
}

// Reset forgets the recorded events (not the keys held).
func (r *Recorder) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = nil
}

// HeldSorted is Held in name order, for comparing in tests.
func HeldSorted(s Sender) []string {
	h := s.Held()
	sort.Strings(h)
	return h
}
