// Package dispatch is the one press path (PROTOCOL §5): every `act` from a
// deck, the Stream Deck or a plugin goes through Press, and Press is the only
// code that makes the game do something.
//
//  1. When telemetry is live, the game's trigger actions are on and the game
//     lists the action, Press asks the game to do it (TriggerGameAction).
//     No keys, no focus needed.
//  2. Otherwise it presses the player's own bind for the action with the key
//     sender, and only while Star Citizen is the window in front.
//  3. Otherwise the press is refused: unbound, or offline.
//
// One Press is one press. Nothing here repeats, chains or times presses; a
// hold is let go when its device lets go, disconnects or goes silent.
package dispatch

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"spoolup/internal/catalog"
	"spoolup/internal/keys"
	"spoolup/internal/scfiles"
	"spoolup/internal/telemetry"
)

// Phase is the `ph` of an act.
type Phase string

const (
	Tap  Phase = "tap"
	Down Phase = "down"
	Up   Phase = "up"
)

// Ways a press can travel (the ack's `via`).
const (
	ViaGame = "game"
	ViaKeys = "keys"
)

// Reasons a press was refused (the ack's `err`, PROTOCOL §3).
const (
	ErrOffline  = "offline"
	ErrUnbound  = "unbound"
	ErrFocus    = "focus"
	ErrFiltered = "filtered"
	ErrInactive = "inactive"
	ErrRate     = "rate"
	ErrUnknown  = "unknown"
)

// Result is the answer to one act.
type Result struct {
	OK  bool
	Via string // "" when the press never got as far as a path
	Err string // "" when OK
}

// MaxGameHold caps a hold sent to the game: TriggerGameAction holds for a
// fixed time, and the game caps it at ten seconds too.
const MaxGameHold = 10 * time.Second

// Trigger is the telemetry client's Trigger: one TriggerGameAction call.
type Trigger func(ctx context.Context, name string, holdMs uint32) (telemetry.TriggerStatus, string, error)

// Options wire a Dispatcher. Catalog is required.
type Options struct {
	Catalog *catalog.Catalog
	// Trigger reaches the game; nil disables the game path.
	Trigger Trigger
	// Presser presses keys; nil disables the keys path. Its own Focused option
	// does the focus check (nil there in a dry run).
	Presser *keys.Presser
	// DryRun: the Presser's sender is a Recorder. Presses go through without
	// the game running and without focus; Focused is still asked, for the log.
	DryRun bool
	// Focused reports whether Star Citizen is in front (for the dry-run log).
	Focused func() bool
	// GameRunning reports whether the game's process runs; nil means never.
	GameRunning func() bool
	// OnPress is told about every press that reached the game (once per press:
	// a tap, a held key going down, a game hold on its release), for the
	// assumed toggles.
	OnPress func(owner string, a *catalog.Action)
	// Rate is how many acts one owner may send a second (default 30); a burst
	// past it is refused with "rate". Releases are never refused.
	Rate int
	Logf func(format string, args ...any)
	Now  func() time.Time
}

// gameAction is what the game said about an action in ListTriggerableActions.
type gameAction struct {
	holdable bool
}

type bind struct {
	combo  keys.Combo
	text   string
	source string // scfiles.Resolve's: player, default, fallback, cleared, none
}

type holdKey struct{ owner, id string }

// Dispatcher routes presses. Safe for concurrent use.
type Dispatcher struct {
	o Options

	mu          sync.Mutex
	live        bool
	actionsOn   bool // the game hasn't refused trigger actions since the last list
	triggerable map[string]gameAction
	binds       map[string]bind
	bindStats   BindStats
	gameHolds   map[holdKey]time.Time
	buckets     map[string]*bucket
}

// BindStats summarize the player's binds for the Bridge.
type BindStats struct {
	Loaded  bool // a defaults file or the player's binds were read
	Binds   int  // actions SpoolUp can press by keys
	Custom  int  // of those, the player's own binds
	Cleared int  // catalog actions whose bind the player removed
}

// New returns a Dispatcher with no binds and nothing triggerable yet.
func New(o Options) *Dispatcher {
	if o.Catalog == nil {
		panic("dispatch: Options.Catalog is required")
	}
	if o.Rate <= 0 {
		o.Rate = 30
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	d := &Dispatcher{o: o, gameHolds: map[holdKey]time.Time{}, buckets: map[string]*bucket{}}
	d.SetBinds(nil, nil)
	return d
}

// SetLive tells the dispatcher whether telemetry is live.
func (d *Dispatcher) SetLive(live bool) {
	d.mu.Lock()
	d.live = live
	d.mu.Unlock()
}

// SetTriggerable installs the game's ListTriggerableActions answer, fetched
// whenever the stream (re)connects; nil forgets it (telemetry went away).
// A fresh list also turns the game path back on after a refusal.
func (d *Dispatcher) SetTriggerable(list []telemetry.Action) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if list == nil {
		d.triggerable, d.actionsOn = nil, false
		return
	}
	d.triggerable = make(map[string]gameAction, len(list))
	for _, a := range list {
		d.triggerable[a.Name] = gameAction{holdable: a.Holdable}
	}
	d.actionsOn = true
}

// Triggerable is how many actions the game listed (0 before it answered).
func (d *Dispatcher) Triggerable() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.triggerable)
}

// ActionsOn is link.actions: telemetry is live and the game takes trigger
// actions.
func (d *Dispatcher) ActionsOn() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.live && d.actionsOn && len(d.triggerable) > 0
}

// SetBinds resolves every catalog action's key from the game's defaults and
// the player's binds (either may be nil). Called at start and whenever
// actionmaps.xml or the running channel changes.
func (d *Dispatcher) SetBinds(defaults *scfiles.Defaults, player *scfiles.Binds) {
	out := make(map[string]bind, d.o.Catalog.Len())
	var st BindStats
	st.Loaded = defaults != nil || player != nil
	for _, a := range d.o.Catalog.Actions() {
		text, source := scfiles.Resolve(defaults, player, a.Map, a.ID, a.Keys)
		b := bind{text: text, source: source}
		if text != "" {
			c, err := keys.ParseCombo(text)
			if err != nil {
				// a mouse or joystick bind: not ours to press
				b.source = "none"
			} else {
				b.combo = c
			}
		}
		switch b.source {
		case "player":
			st.Custom++
		case "cleared":
			st.Cleared++
		}
		if !b.combo.IsZero() {
			st.Binds++
		}
		out[a.ID] = b
	}
	d.mu.Lock()
	d.binds, d.bindStats = out, st
	d.mu.Unlock()
}

// BindStats describes the binds now in use.
func (d *Dispatcher) BindStats() BindStats {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.bindStats
}

// Bind returns the keys an action would be pressed with and where they come
// from ("player", "default", "fallback", "cleared", "none").
func (d *Dispatcher) Bind(id string) (combo, source string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	b, ok := d.binds[id]
	if !ok {
		return "", "none"
	}
	return b.combo.String(), b.source
}

// Listed reports whether a press of the action would go to the game now:
// telemetry is live, trigger actions are on and the game listed it.
func (d *Dispatcher) Listed(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := d.triggerable[id]
	return ok && d.live && d.actionsOn && d.o.Trigger != nil
}

// Press is one act. owner identifies who holds what (one connection), so its
// holds can be let go when it goes away.
func (d *Dispatcher) Press(ctx context.Context, owner, id string, ph Phase) Result {
	a := d.o.Catalog.Get(id)
	if a == nil {
		return Result{Err: ErrUnknown}
	}
	switch ph {
	case Tap, Down, Up:
	default:
		return Result{Err: ErrUnknown}
	}
	if ph == Up {
		return d.release(ctx, owner, a)
	}
	if !d.allow(owner) {
		return Result{Err: ErrRate}
	}

	d.mu.Lock()
	ga, listed := d.triggerable[a.ID]
	useGame := d.o.Trigger != nil && d.live && d.actionsOn && listed
	d.mu.Unlock()

	if useGame {
		hold := a.Mode == catalog.ModeHold && ph == Down
		switch {
		case hold && ga.holdable:
			// The game can only be told "hold for N ms", so the hold is sent
			// when the player lets go, for as long as they held: an early
			// release then really is a short press, never a ten-second one.
			d.mu.Lock()
			d.gameHolds[holdKey{owner, a.ID}] = d.o.Now()
			d.mu.Unlock()
			return Result{OK: true, Via: ViaGame}
		case hold:
			// listed but not holdable: a key held down is the only real hold
		default:
			var ms uint32
			if a.Mode == catalog.ModeTimed && ga.holdable {
				ms = uint32(a.MS)
			}
			if r, fallback := d.trigger(ctx, owner, a, ms); !fallback {
				return r
			}
		}
	}
	return d.pressKeys(owner, a, ph)
}

// trigger calls TriggerGameAction once. fallback is true when the game did
// nothing and the keys path may try instead.
func (d *Dispatcher) trigger(ctx context.Context, owner string, a *catalog.Action, holdMs uint32) (r Result, fallback bool) {
	st, msg, err := d.o.Trigger(ctx, a.ID, holdMs)
	if err != nil {
		switch code := telemetry.CodeOf(err); {
		case code == telemetry.CodePermissionDenied:
			// The player turned the game's trigger actions off: use keys
			// until the next action list says otherwise.
			d.mu.Lock()
			d.actionsOn = false
			d.mu.Unlock()
			d.o.Logf("press: the game refuses trigger actions; using keys")
			return Result{}, true
		case telemetry.IsOffline(err), code == telemetry.CodeUnauthenticated, code == telemetry.CodeUnavailable:
			return Result{}, true // it never reached the game
		default:
			// It may have reached the game (a timeout): pressing keys too
			// could make it twice.
			d.o.Logf("press: %s: %v", a.ID, err)
			return Result{Via: ViaGame, Err: ErrUnknown}, false
		}
	}
	switch st {
	case telemetry.TriggerOK:
		if d.o.OnPress != nil {
			d.o.OnPress(owner, a)
		}
		return Result{OK: true, Via: ViaGame}, false
	case telemetry.TriggerFiltered:
		return Result{Via: ViaGame, Err: ErrFiltered}, false
	case telemetry.TriggerMapInactive:
		return Result{Via: ViaGame, Err: ErrInactive}, false
	case telemetry.TriggerRateLimited:
		return Result{Via: ViaGame, Err: ErrRate}, false
	case telemetry.TriggerUnknownAction, telemetry.TriggerHoldNotAllowed:
		// The game's list was out of date; the keys path may know it.
		return Result{}, true
	}
	d.o.Logf("press: %s: the game answered %s %s", a.ID, st, msg)
	return Result{Via: ViaGame, Err: ErrUnknown}, false
}

func (d *Dispatcher) pressKeys(owner string, a *catalog.Action, ph Phase) Result {
	p := d.o.Presser
	if p == nil {
		return Result{Err: ErrOffline}
	}
	d.mu.Lock()
	b := d.binds[a.ID]
	live := d.live
	d.mu.Unlock()
	if !d.o.DryRun && !live && (d.o.GameRunning == nil || !d.o.GameRunning()) {
		return Result{Err: ErrOffline}
	}
	if b.combo.IsZero() {
		return Result{Via: ViaKeys, Err: ErrUnbound}
	}
	if d.o.DryRun {
		focus := "not in front"
		if d.o.Focused != nil && d.o.Focused() {
			focus = "in front"
		}
		d.o.Logf("dry run: %s %s → %s (%s bind; Star Citizen %s)", ph, a.ID, b.combo, b.source, focus)
	}
	var err error
	switch {
	case a.Mode == catalog.ModeHold && ph == Down:
		err = p.Hold(owner, a.ID, b.combo)
	case a.Mode == catalog.ModeTimed:
		err = p.Tap(owner, a.ID, b.combo, a.MS)
	default:
		err = p.Tap(owner, a.ID, b.combo, 0)
	}
	switch {
	case err == nil:
		if d.o.OnPress != nil {
			d.o.OnPress(owner, a)
		}
		return Result{OK: true, Via: ViaKeys}
	case errors.Is(err, keys.ErrNotFocused):
		return Result{Via: ViaKeys, Err: ErrFocus}
	case errors.Is(err, keys.ErrBusy), errors.Is(err, keys.ErrConflict):
		return Result{Via: ViaKeys, Err: ErrRate}
	}
	d.o.Logf("press: %s by keys: %v", a.ID, err)
	return Result{Via: ViaKeys, Err: ErrUnknown}
}

// release is an `up`. A release always goes through: it is never rate
// limited and needs no focus.
func (d *Dispatcher) release(ctx context.Context, owner string, a *catalog.Action) Result {
	k := holdKey{owner, a.ID}
	d.mu.Lock()
	start, held := d.gameHolds[k]
	delete(d.gameHolds, k)
	d.mu.Unlock()
	if held {
		ms := d.o.Now().Sub(start)
		if ms > MaxGameHold {
			ms = MaxGameHold
		}
		n := uint32(ms / time.Millisecond)
		if n == 0 {
			n = 1
		}
		r, fallback := d.trigger(ctx, owner, a, n)
		if fallback {
			// The game can't take it now; a hold made of keys would start
			// only at the release, which is not what the player did.
			return Result{Via: ViaGame, Err: ErrOffline}
		}
		return r
	}
	if d.o.Presser != nil {
		d.o.Presser.Release(owner, a.ID)
	}
	return Result{OK: true, Via: ViaKeys}
}

// ReleaseOwner lets go of everything owner holds (it disconnected or went
// silent): held keys come up, and game holds that were never released are
// dropped without pressing anything.
func (d *Dispatcher) ReleaseOwner(owner, why string) {
	d.mu.Lock()
	for k := range d.gameHolds {
		if k.owner == owner {
			delete(d.gameHolds, k)
		}
	}
	delete(d.buckets, owner)
	d.mu.Unlock()
	if d.o.Presser != nil {
		d.o.Presser.ReleaseOwner(owner, why)
	}
}

// ReleaseAll lets go of every hold and every key, for shutdown.
func (d *Dispatcher) ReleaseAll(why string) {
	d.mu.Lock()
	clear(d.gameHolds)
	d.mu.Unlock()
	if d.o.Presser != nil {
		d.o.Presser.ReleaseAll(why)
	}
}

// ---------- abuse guard ----------

type bucket struct {
	tokens float64
	at     time.Time
}

// allow is a token bucket per owner: Rate acts a second, bursts up to Rate.
// A person tapping as fast as they can stays far below it; a runaway client
// does not.
func (d *Dispatcher) allow(owner string) bool {
	now := d.o.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	b := d.buckets[owner]
	if b == nil {
		if len(d.buckets) > 1024 {
			clear(d.buckets)
		}
		b = &bucket{tokens: float64(d.o.Rate), at: now}
		d.buckets[owner] = b
	}
	b.tokens += now.Sub(b.at).Seconds() * float64(d.o.Rate)
	b.at = now
	if max := float64(d.o.Rate); b.tokens > max {
		b.tokens = max
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// PhaseOf parses an act's `ph`; "" is a tap.
func PhaseOf(s string) Phase {
	if s == "" {
		return Tap
	}
	return Phase(strings.ToLower(s))
}
