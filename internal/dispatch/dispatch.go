// Package dispatch is the one press path (PROTOCOL §5): every `act` from a
// deck, the Stream Deck or a plugin goes through Press, and Press is the only
// code that makes the game do something.
//
//  1. When telemetry is live, the game's trigger actions are on and the game
//     lists the action, Press asks the game to do it (TriggerGameAction).
//     No keys and, except for the catalog's focus actions (eject,
//     self-destruct…), no focus needed.
//  2. Otherwise it presses the player's own bind for the action with the key
//     sender, and only while Star Citizen is the window in front. This is
//     also where a press goes when the game answered that it did nothing
//     (MAP_INACTIVE, FAILED, UNKNOWN_ACTION).
//  3. Otherwise the press is refused: unbound, or offline.
//
// One Press is one press. Nothing here repeats, chains or times presses; a
// press goes by keys after the game only when the game said it did nothing,
// never after an answer that may hide a press (a timeout). A hold is let go
// when its device lets go, disconnects or goes silent.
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

// TriggerTimeout is one press's call to the game. The game answers on
// loopback in milliseconds; past this the press is answered `unknown`
// rather than keeping the player waiting.
const TriggerTimeout = 1500 * time.Millisecond

// After an answer that leaves it open whether the game acted (a timeout, a
// connection lost after the request went out, a status SpoolUp can't read),
// every press goes by keys for PauseFirst, doubling with each such answer up
// to PauseMax. A clean answer from the game starts the count over. A game
// that lists actions and answers none would otherwise make every press wait
// out the timeout.
const (
	PauseFirst = 30 * time.Second
	PauseMax   = 8 * time.Minute
)

// With the game's "Game Telemetry Actions" option off (user.cfg
// server.game.telemetry.trigger.actions.enabled = 0), the game still lists its
// actions but answers every TriggerGameAction FAILED. Once OffAfter different
// actions have answered FAILED and none has answered OK this game session, the
// game path is off ("off in game"): presses go by keys without asking the game
// first. It is asked again when the game restarts, and at most every
// ProbeEvery with the player's own next press of a plain action (never a press
// SpoolUp makes up: the probe is the press the player asked for, and FAILED
// proves the game did nothing, so its keys still go once).
const (
	OffAfter   = 3
	ProbeEvery = 3 * time.Minute
)

// Why the game path is off, for link.actionsOff.
const OffInGame = "game"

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
	// FocusCheck is the keys path's own focus check, asked at the moment a
	// focus action (catalog `focus`) would go to the game; nil skips it (a
	// dry run).
	FocusCheck func() bool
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

	// byKeys: actions the game answered MAP_INACTIVE or FAILED for in this
	// game session, which go by keys until the session ends. Field reports:
	// mobiGlas, the Star Map, visor wipe and emotes answer MAP_INACTIVE from
	// a seat, and the door, lock and port actions FAILED on several ships,
	// while their keys worked.
	byKeys map[string]bool
	// pauseUntil: presses go by keys until then (see PauseFirst).
	pauseUntil time.Time
	pauseLen   time.Duration

	// The game's trigger actions turned off in its settings (see OffAfter).
	everOK    bool            // a trigger answered OK this game session
	failedIDs map[string]bool // actions answered FAILED while none answered OK
	offInGame bool
	offAt     time.Time // when it went off, or the last probe
	// OnOff is told when the game path turns off or on again (link.actionsOff).
	onOff func()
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
	d := &Dispatcher{o: o, gameHolds: map[holdKey]time.Time{}, buckets: map[string]*bucket{}, byKeys: map[string]bool{}, failedIDs: map[string]bool{}}
	d.SetBinds(nil, nil)
	return d
}

// NewSession forgets which actions go by keys because the game did nothing
// with them: the telemetry stream reconnected, or the game restarted. A
// restart also ends a pause after an unclear answer.
func (d *Dispatcher) NewSession(gameRestarted bool) {
	d.mu.Lock()
	clear(d.byKeys)
	wasOff := false
	if gameRestarted {
		d.pauseUntil, d.pauseLen = time.Time{}, 0
		// A restarted game has read its settings again: ask it afresh.
		wasOff = d.offInGame
		d.everOK, d.offInGame = false, false
		clear(d.failedIDs)
	}
	notify := d.onOff
	d.mu.Unlock()
	if wasOff && notify != nil {
		notify()
	}
}

// OnActionsOff sets fn to be called when the game path turns off in the game's
// settings or back on.
func (d *Dispatcher) OnActionsOff(fn func()) {
	d.mu.Lock()
	d.onOff = fn
	d.mu.Unlock()
}

// ActionsOff says why the game path is off when the game itself refuses it
// (OffInGame), or "".
func (d *Dispatcher) ActionsOff() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.offInGame {
		return OffInGame
	}
	return ""
}

// Paused reports whether presses go by keys for now after an unclear answer
// from the game, and until when.
func (d *Dispatcher) Paused() (bool, time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.o.Now().Before(d.pauseUntil), d.pauseUntil
}

// ByKeys is how many actions go by keys this session because the game did
// nothing with them.
func (d *Dispatcher) ByKeys() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.byKeys)
}

// gameWay reports whether a press of a would go to the game now; d.mu held.
func (d *Dispatcher) gameWay(id string) (gameAction, bool) {
	ga, listed := d.triggerable[id]
	return ga, listed && d.o.Trigger != nil && d.live && d.actionsOn && !d.offInGame && !d.byKeys[id] && !d.o.Now().Before(d.pauseUntil)
}

// probeWay reports whether this press may go to the game as the probe while
// the game path is off in the game: a plain tap of a listed action, at most
// every ProbeEvery. It counts as the probe; d.mu held.
func (d *Dispatcher) probeWay(a *catalog.Action, ph Phase) (gameAction, bool) {
	if !d.offInGame || a.Focus || a.Tone == "danger" || a.Mode == catalog.ModeHold || ph != Tap {
		return gameAction{}, false
	}
	if d.o.Now().Sub(d.offAt) < ProbeEvery {
		return gameAction{}, false
	}
	d.offInGame = false
	ga, ok := d.gameWay(a.ID)
	d.offInGame = true
	if ok {
		d.offAt = d.o.Now()
	}
	return ga, ok
}

// gameFocus is the focus check for a focus action on the game path.
func (d *Dispatcher) gameFocus() bool {
	return d.o.DryRun || d.o.FocusCheck == nil || d.o.FocusCheck()
}

func (d *Dispatcher) hasBind(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return !d.binds[id].combo.IsZero()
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
	return d.live && d.actionsOn && !d.offInGame && len(d.triggerable) > 0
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
				// a joystick, gamepad or mouse-axis bind: not ours to press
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
// telemetry is live, trigger actions are on, the game listed it, and neither
// the game's earlier answers nor a pause send it by keys.
func (d *Dispatcher) Listed(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := d.gameWay(id)
	return ok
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
	ga, useGame := d.gameWay(a.ID)
	if !useGame {
		ga, useGame = d.probeWay(a, ph)
	}
	d.mu.Unlock()

	if useGame {
		if a.Focus && !d.gameFocus() {
			return Result{Via: ViaGame, Err: ErrFocus}
		}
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
			r, fallback, remember := d.trigger(ctx, owner, a, ms)
			if !fallback {
				return r
			}
			if r.Err != "" {
				// The game said it did nothing. Its keys go instead, once,
				// when the player has a bind; otherwise its answer stands.
				if !d.hasBind(a.ID) {
					return r
				}
				if remember {
					d.goByKeys(a, r.Err)
				}
			}
		}
	}
	return d.pressKeys(owner, a, ph)
}

// goByKeys sends a's later presses by keys for the rest of the session.
func (d *Dispatcher) goByKeys(a *catalog.Action, why string) {
	d.mu.Lock()
	known := d.byKeys[a.ID]
	d.byKeys[a.ID] = true
	d.mu.Unlock()
	if !known {
		d.o.Logf("press: the game did nothing with %s (%s); it goes by keys until the game restarts", a.ID, why)
	}
}

// trigger calls TriggerGameAction once. fallback is true when the game
// proved it did nothing, so the keys path may try instead: with r.Err set
// (MAP_INACTIVE, FAILED) that is the answer when no bind resolves, and
// remember says the action should go by keys from now on; with r.Err empty
// (the call never reached the game, or the game doesn't know the action)
// the keys path answers whatever it does.
func (d *Dispatcher) trigger(ctx context.Context, owner string, a *catalog.Action, holdMs uint32) (r Result, fallback, remember bool) {
	ctx, cancel := context.WithTimeout(ctx, TriggerTimeout)
	defer cancel()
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
			return Result{}, true, false
		case telemetry.IsOffline(err), code == telemetry.CodeUnauthenticated, code == telemetry.CodeUnavailable:
			return Result{}, true, false // it never reached the game
		default:
			// It may have reached the game (a timeout): pressing keys too
			// could make it twice.
			d.unclear(a, err.Error())
			return Result{Via: ViaGame, Err: ErrUnknown}, false, false
		}
	}
	switch st {
	case telemetry.TriggerOK:
		d.clean()
		d.answeredOK()
		if d.o.OnPress != nil {
			d.o.OnPress(owner, a)
		}
		return Result{OK: true, Via: ViaGame}, false, false
	case telemetry.TriggerFiltered:
		// A menu or a cutscene has the game: its keys would land there too.
		d.clean()
		return Result{Via: ViaGame, Err: ErrFiltered}, false, false
	case telemetry.TriggerRateLimited:
		d.clean()
		return Result{Via: ViaGame, Err: ErrRate}, false, false
	case telemetry.TriggerMapInactive:
		d.clean()
		return Result{Via: ViaGame, Err: ErrInactive}, true, true
	case telemetry.TriggerFailed:
		d.clean()
		d.o.Logf("press: %s: the game answered FAILED %s", a.ID, msg)
		d.answeredFailed(a.ID)
		return Result{Via: ViaGame, Err: ErrUnknown}, true, true
	case telemetry.TriggerUnknownAction:
		// The game's list was out of date: it isn't listed any more.
		d.clean()
		d.mu.Lock()
		delete(d.triggerable, a.ID)
		d.mu.Unlock()
		return Result{}, true, false
	case telemetry.TriggerHoldNotAllowed:
		d.clean()
		d.mu.Lock()
		if ga, ok := d.triggerable[a.ID]; ok {
			ga.holdable = false
			d.triggerable[a.ID] = ga
		}
		d.mu.Unlock()
		return Result{}, true, false
	}
	d.unclear(a, "the game answered "+st.String()+" "+msg)
	return Result{Via: ViaGame, Err: ErrUnknown}, false, false
}

// answeredOK notes that the game took a trigger: its actions are on.
func (d *Dispatcher) answeredOK() {
	d.mu.Lock()
	d.everOK = true
	clear(d.failedIDs)
	was := d.offInGame
	d.offInGame = false
	notify := d.onOff
	d.mu.Unlock()
	if was {
		d.o.Logf("press: the game takes trigger actions again")
		if notify != nil {
			notify()
		}
	}
}

// answeredFailed counts a FAILED answer toward "off in game" (see OffAfter).
func (d *Dispatcher) answeredFailed(id string) {
	d.mu.Lock()
	if d.everOK || d.offInGame {
		d.mu.Unlock()
		return
	}
	d.failedIDs[id] = true
	off := len(d.failedIDs) >= OffAfter
	if off {
		d.offInGame, d.offAt = true, d.o.Now()
	}
	notify := d.onOff
	d.mu.Unlock()
	if off {
		d.o.Logf("press: the game answered FAILED to %d different actions and OK to none: its Game Telemetry Actions option looks off (user.cfg server.game.telemetry.trigger.actions.enabled = 1, then restart the game); presses go by keys", OffAfter)
		if notify != nil {
			notify()
		}
	}
}

// unclear starts or lengthens the pause after an answer that may hide a press.
func (d *Dispatcher) unclear(a *catalog.Action, why string) {
	d.mu.Lock()
	if d.pauseLen == 0 {
		d.pauseLen = PauseFirst
	} else {
		d.pauseLen = min(d.pauseLen*2, PauseMax)
	}
	d.pauseUntil = d.o.Now().Add(d.pauseLen)
	n := d.pauseLen
	d.mu.Unlock()
	d.o.Logf("press: %s: no clear answer from the game (%s); presses go by keys for %s", a.ID, why, n)
}

// clean notes a clear answer from the game: the next pause starts short again.
func (d *Dispatcher) clean() {
	d.mu.Lock()
	d.pauseLen = 0
	d.mu.Unlock()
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
		// The hold is sent now, so the focus check is now too.
		if a.Focus && !d.gameFocus() {
			return Result{Via: ViaGame, Err: ErrFocus}
		}
		r, fallback, remember := d.trigger(ctx, owner, a, n)
		if fallback {
			// The game can't take it now; a hold made of keys would start
			// only at the release, which is not what the player did. The
			// next hold goes by keys from the start when the game said so.
			if remember && d.hasBind(a.ID) {
				d.goByKeys(a, r.Err)
			}
			if r.Err != "" {
				return r
			}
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
