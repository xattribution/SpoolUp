package state

import (
	"math"
	"sync"
	"time"

	"spoolup/internal/rules"
	"spoolup/internal/telemetry"
)

// AnalogEvery is the shortest time between two sends of one analog leaf: ten
// a second is smooth on a deck and leaves Wi-Fi alone.
const AnalogEvery = 100 * time.Millisecond

// Settling: a discrete reading (a state, a flag, a count) from the game
// counts once SettleFrames frames in a row agree, or once it has held for
// SettleTime, whichever comes first. Recordings of real sessions have single
// frames where the landed flag, the crew role or a gun's readiness flicks and
// comes back; settled, that never reaches a lamp or an alert. Analog readings
// are not settled (they are rate-limited instead), nor is anything that
// appears where nothing was known, nor a part the frame cleared on purpose.
const (
	SettleFrames = 3
	SettleTime   = 150 * time.Millisecond
	// ExpectFor is how long after SpoolUp's own press of an action the leaf
	// its catalog state names may change at once, unsettled: the player just
	// asked for that change, so the first frame that shows it is believed.
	ExpectFor = 3 * time.Second
)

// candidate is a discrete reading that differs from the settled one.
type candidate struct {
	v     Value
	n     int
	since int64
}

// Link is the core's own part of the tree (PROTOCOL §4 link). Empty strings
// are unknown.
type Link struct {
	Game      string // offline, frontend, loading, ingame
	Telemetry string // off, disabled, denied, connecting, live, stale
	Actions   bool
	// ActionsOff says why the game path is off when the game refuses it ("game": its Game
	// Telemetry Actions option), or "".
	ActionsOff string
	Keys       bool
	Focus      bool
	Channel    string
	Version    string
}

// Assumed toggle groups that belong to a ship or to the character: they are
// forgotten when the ship goes away or the character dies, since the game
// starts those over. Every other group lasts until the game quits.
var (
	ShipGroups = []string{"flight-ready", "port-locks"}
	BodyGroups = []string{"flashlight", "helmet"}
)

// Store holds the current tree and what decks have been sent. Every change
// is compared with what was sent: discrete changes go out at once, analog
// ones at most every AnalogEvery per leaf. Subscribers get a snapshot and
// then every patch, in order, with nothing missed or repeated.
type Store struct {
	mu   sync.Mutex
	now  func() time.Time
	norm Normalizer
	raw  *Table // the frames as they came, before settling
	cur  *Table
	sent *Table

	cand   [NumLeaves]candidate
	expect [NumLeaves]int64 // unix nanos until which a leaf changes unsettled

	lastSent [NumLeaves]int64 // unix nanos

	subs     []*sub
	nextSub  int
	watchers []watcher

	timer   *time.Timer
	timerAt int64

	// scratch, reused by every flush
	entries []entry
	buf     []byte
	masks   []encoded

	shipName string
	hadShip  bool
	wasDead  bool
}

type sub struct {
	id   int
	mask int
	fn   func([]byte)
}

type entry struct {
	leaf  int    // >= 0: a leaf
	node  int    // >= 0 with leaf < 0: an object that went away (null)
	group string // an assumed toggle, when leaf and node are -1
	null  bool
}

type encoded struct {
	mask int
	data []byte
}

// NewStore returns a store with an empty tree. now is the clock (nil: time.Now).
func NewStore(now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{now: now, raw: NewTable(), cur: NewTable(), sent: NewTable()}
}

// ApplyFrame folds a telemetry frame into the tree and sends what changed.
func (s *Store) ApplyFrame(f *telemetry.Frame) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.norm.FromFrameAt(f, s.raw, now)
	s.settle(now.UnixNano())
	s.scopes()
	s.flushLocked()
}

// immediate leaves skip settling: death and falling come from the game's
// events, which say exactly once what happened.
var immediate = [NumLeaves]bool{MeDead: true, MeDowned: true}

// forcedLeaf reports whether the last frame cleared leaf on purpose.
func (s *Store) forcedLeaf(leaf int) bool {
	for p := 0; p < numParts; p++ {
		if s.norm.forced&(1<<p) != 0 && leaf >= partLeaves[p][0] && leaf < partLeaves[p][1] {
			return true
		}
	}
	return false
}

// settle copies the frame's readings from raw to cur, holding back a
// discrete change until it has settled (see SettleFrames).
func (s *Store) settle(now int64) {
	for i := frameLo; i < frameHi; i++ {
		r, c, cd := &s.raw.v[i], &s.cur.v[i], &s.cand[i]
		if same(r, c) {
			cd.n = 0
			continue
		}
		if fields[i].analog || immediate[i] || c.k == absent || now < s.expect[i] || s.forcedLeaf(i) {
			*c, cd.n = *r, 0
			continue
		}
		if cd.n > 0 && same(&cd.v, r) {
			cd.n++
		} else {
			cd.v, cd.n, cd.since = *r, 1, now
		}
		if cd.n >= SettleFrames || now-cd.since >= int64(SettleTime) {
			*c, cd.n = *r, 0
		}
	}
}

// Expect lets the leaf at path (a catalog state path) change at once for
// ExpectFor: SpoolUp has just pressed the action that changes it.
func (s *Store) Expect(path string) {
	i, ok := byPath[path]
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	until := s.now().Add(ExpectFor).UnixNano()
	for l := nodes[i].lo; l < nodes[i].hi; l++ {
		s.expect[l] = until
	}
}

// scopes forgets the assumed toggles of a ship that went away and of a
// character that died.
func (s *Store) scopes() {
	name, hasShip := s.cur.v[ShipName].s, s.cur.anyPresent(ShipName, ShipIfcsLamp+1)
	if s.hadShip && (!hasShip || name != s.shipName) {
		s.dropGroups(ShipGroups)
	}
	s.hadShip, s.shipName = hasShip, name
	dead := s.cur.v[MeDead].b
	if dead && !s.wasDead {
		s.dropGroups(BodyGroups)
		s.dropGroups(ShipGroups)
	}
	s.wasDead = dead
}

func (s *Store) dropGroups(groups []string) {
	for _, g := range groups {
		delete(s.cur.assumed, g)
	}
}

// ClearGame makes game, me, ship and weapons unknown: telemetry is off.
func (s *Store) ClearGame() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.norm.Clear(s.raw)
	for i := frameLo; i < frameHi; i++ {
		s.cur.clear(i)
		s.cand[i].n = 0
	}
	s.scopes()
	s.flushLocked()
}

// SetLink replaces the link part of the tree.
func (s *Store) SetLink(l Link) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.cur
	t.setStrNonEmpty(LinkGame, l.Game)
	t.setStrNonEmpty(LinkTelemetry, l.Telemetry)
	t.setBool(LinkActions, l.Actions)
	t.setStrNonEmpty(LinkActionsOff, l.ActionsOff)
	t.setBool(LinkKeys, l.Keys)
	t.setBool(LinkFocus, l.Focus)
	t.setStrNonEmpty(LinkChannel, l.Channel)
	t.setStrNonEmpty(LinkVersion, l.Version)
	s.flushLocked()
}

// CargoLeaves maps the cargo root's leaf names (cargo.Leaves) to leaves.
var CargoLeaves = map[string]int{"on": CargoOn, "run": CargoRun, "now": CargoNow, "lines": CargoLines, "plan": CargoPlan,
	"offer": CargoOffer, "fleet": CargoFleet, "prefs": CargoPrefs, "ask": CargoAsk, "proposals": CargoProposals}

// SetCargo replaces the cargo root: name → JSON (a leaf not in the map
// becomes unknown; nil makes the whole root null, as when cargo is off).
// A leaf that didn't change sends nothing.
func (s *Store) SetCargo(leaves map[string][]byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for name, leaf := range CargoLeaves {
		s.cur.v[leaf] = RawValue(leaves[name])
	}
	s.flushLocked()
}

// SetAssumed sets an assumed toggle (an explicit on or off action).
func (s *Store) SetAssumed(group string, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cur.assumed[group] = on
	s.flushLocked()
}

// FlipAssumed flips an assumed toggle. One never seen counts as off, so the
// first press makes it on: the usual state of these toggles at spawn.
func (s *Store) FlipAssumed(group string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cur.assumed[group] = !s.cur.assumed[group]
	s.flushLocked()
}

// ResetAssumed forgets every assumed toggle: the game quit.
func (s *Store) ResetAssumed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.cur.assumed)
	s.flushLocked()
}

// Read runs fn with the current tree (rules, the Bridge). fn must not keep
// src or call back into the store.
func (s *Store) Read(fn func(src *Table)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.cur)
}

// Source returns a rules.Source over the current tree that locks the store
// for each read; for occasional reads. Read is cheaper for many.
func (s *Store) Source() rules.Source { return lockedSource{s} }

type lockedSource struct{ s *Store }

func (l lockedSource) Lookup(path string) rules.Value {
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	return l.s.cur.Lookup(path)
}

func (l lockedSource) Raw(path string) any {
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	return l.s.cur.Raw(path)
}

// Subscribe calls snap with the tree as decks have been sent it (JSON, roots
// in mask), then fn with every later patch message ({"t":"p","d":{...}})
// whose paths touch mask. Both are called with the store locked, so no patch
// can overtake the snapshot: they must only queue the bytes (which are theirs
// to keep) and return.
func (s *Store) Subscribe(mask int, snap func([]byte), fn func(patch []byte)) (cancel func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextSub++
	sb := &sub{id: s.nextSub, mask: mask, fn: fn}
	s.subs = append(s.subs, sb)
	snap(s.sent.AppendJSON(nil, mask))
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		for i, x := range s.subs {
			if x == sb {
				s.subs = append(s.subs[:i], s.subs[i+1:]...)
				break
			}
		}
	}
}

type watcher struct {
	mask int
	fn   func()
}

// Watch calls fn (with the store locked: it must only nudge) when a flush
// sends a change under mask. Unlike Subscribe it costs no encoding, so a
// reader inside the core (SpoolUp Cargo) adds nothing per frame when no
// deck is connected.
func (s *Store) Watch(mask int, fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watchers = append(s.watchers, watcher{mask, fn})
}

func (s *Store) notifyWatchers() {
	for _, w := range s.watchers {
		for i := range s.entries {
			if w.mask&entryRoot(&s.entries[i]) != 0 {
				w.fn()
				break
			}
		}
	}
}

// Subscribers is how many are subscribed.
func (s *Store) Subscribers() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.subs)
}

// Snapshot is the current tree as JSON (not what was sent): for the Bridge
// and tests.
func (s *Store) Snapshot() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cur.AppendJSON(nil, EveryRoot)
}

func (s *Store) onTimer() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.timerAt = 0
	s.flushLocked()
}

// flushLocked compares the current tree with what was sent, records and sends
// the differences that are due, and arms the timer for those that are not.
func (s *Store) flushLocked() {
	now := s.now().UnixNano()
	s.entries = s.entries[:0]
	var due int64
	for _, r := range roots {
		s.walk(r, now, &due)
	}
	s.diffAssumed()
	if due != 0 && (s.timerAt == 0 || due < s.timerAt) {
		s.timerAt = due
		d := time.Duration(due - now)
		if s.timer == nil {
			s.timer = time.AfterFunc(d, s.onTimer)
		} else {
			s.timer.Reset(d)
		}
	}
	if len(s.entries) > 0 && len(s.watchers) > 0 {
		s.notifyWatchers()
	}
	if len(s.entries) == 0 || len(s.subs) == 0 {
		return
	}
	s.masks = s.masks[:0]
	for _, sb := range s.subs {
		data, ok := s.encode(sb.mask)
		if ok {
			sb.fn(data)
		}
	}
}

func (s *Store) walk(i int, now int64, due *int64) {
	n := &nodes[i]
	if n.leaf >= 0 {
		s.leafDiff(n.leaf, now, due)
		return
	}
	if !s.cur.anyPresent(n.lo, n.hi) {
		if s.sent.anyPresent(n.lo, n.hi) {
			for l := n.lo; l < n.hi; l++ {
				s.sent.v[l] = Value{}
			}
			s.entries = append(s.entries, entry{leaf: -1, node: i, null: true})
		}
		return
	}
	for _, c := range n.children {
		s.walk(c, now, due)
	}
}

func (s *Store) leafDiff(leaf int, now int64, due *int64) {
	c := rounded(leaf, &s.cur.v[leaf])
	sent := &s.sent.v[leaf]
	if same(&c, sent) || withinBand(leaf, &c, sent) {
		return
	}
	if fields[leaf].analog && c.k != absent && sent.k == c.k && (c.k != vNums || c.fl == sent.fl) {
		if at := s.lastSent[leaf] + int64(AnalogEvery); now < at {
			if *due == 0 || at < *due {
				*due = at
			}
			return
		}
	}
	*sent = c
	s.lastSent[leaf] = now
	s.entries = append(s.entries, entry{leaf: leaf, node: -1, null: c.k == absent})
}

func (s *Store) diffAssumed() {
	for g, on := range s.cur.assumed {
		if was, ok := s.sent.assumed[g]; !ok || was != on {
			s.sent.assumed[g] = on
			s.entries = append(s.entries, entry{leaf: -1, node: -1, group: g})
		}
	}
	for g := range s.sent.assumed {
		if _, ok := s.cur.assumed[g]; !ok {
			delete(s.sent.assumed, g)
			s.entries = append(s.entries, entry{leaf: -1, node: -1, group: g, null: true})
		}
	}
}

func entryRoot(e *entry) int {
	switch {
	case e.leaf >= 0:
		return nodes[leafNode[e.leaf]].root
	case e.node >= 0:
		return nodes[e.node].root
	}
	return RootAssumed
}

// encode writes the patch message for one mask, once per flush per mask. The
// bytes are new: subscribers keep them.
func (s *Store) encode(mask int) ([]byte, bool) {
	for _, m := range s.masks {
		if m.mask == mask {
			return m.data, m.data != nil
		}
	}
	b := append(s.buf[:0], `{"t":"p","d":{`...)
	n := 0
	for i := range s.entries {
		e := &s.entries[i]
		if mask&entryRoot(e) == 0 {
			continue
		}
		if n > 0 {
			b = append(b, ',')
		}
		n++
		switch {
		case e.leaf >= 0:
			b = appendString(b, fields[e.leaf].path)
			b = append(b, ':')
			b = appendValue(b, e.leaf, &s.sent.v[e.leaf])
		case e.node >= 0:
			b = appendString(b, nodes[e.node].path)
			b = append(b, ":null"...)
		default:
			// assumed toggles change only on a press, so this concatenation is rare
			b = appendString(b, "assumed."+e.group)
			if e.null {
				b = append(b, ":null"...)
			} else {
				b = append(b, ':')
				b = appendBool(b, s.sent.assumed[e.group])
			}
		}
	}
	b = append(b, "}}"...)
	s.buf = b
	var data []byte
	if n > 0 {
		data = append([]byte(nil), b...)
	}
	s.masks = append(s.masks, encoded{mask, data})
	return data, data != nil
}

func appendBool(b []byte, v bool) []byte {
	if v {
		return append(b, "true"...)
	}
	return append(b, "false"...)
}

// withinBand reports whether c differs from what was sent by less than the leaf's band
// (ratios: a hundredth) in every number, without reaching 0 or 1 where it wasn't: such
// a change waits until it adds up. Unknown, a new kind of value and a list of another
// length always go out.
func withinBand(leaf int, c, sent *Value) bool {
	band := fields[leaf].band
	if band == 0 || c.k != sent.k {
		return false
	}
	near := func(a, b float64) bool {
		if a != b && (a <= 0 || a >= 1) {
			return false
		}
		return math.Abs(a-b) < band
	}
	switch c.k {
	case vNum:
		return near(c.n, sent.n)
	case vNums:
		if c.fl != sent.fl {
			return false
		}
		for i := 0; i < int(c.fl); i++ {
			if !near(c.fn[i], sent.fn[i]) {
				return false
			}
		}
		return true
	}
	return false
}
