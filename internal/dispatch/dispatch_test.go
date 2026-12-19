package dispatch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"spoolup/internal/catalog"
	"spoolup/internal/keys"
	"spoolup/internal/mockgame"
	"spoolup/internal/scfiles"
	"spoolup/internal/telemetry"
)

type call struct {
	name string
	hold uint32
}

type fakeGame struct {
	mu     sync.Mutex
	calls  []call
	status telemetry.TriggerStatus
	err    error
}

func (g *fakeGame) trigger(_ context.Context, name string, hold uint32) (telemetry.TriggerStatus, string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, call{name, hold})
	if g.err != nil {
		return telemetry.TriggerUnspecified, "", g.err
	}
	return g.status, "", nil
}

func (g *fakeGame) Calls() []call {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]call(nil), g.calls...)
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type rig struct {
	d        *Dispatcher
	game     *fakeGame
	rec      *keys.Recorder
	presser  *keys.Presser
	clk      *clock
	focused  bool
	running  bool
	pressed  []string
	released []string
	mu       sync.Mutex
}

var cat = func() *catalog.Catalog {
	c, err := catalog.Load(os.DirFS("../../data"))
	if err != nil {
		panic(err)
	}
	return c
}()

func defaults(t testing.TB) *scfiles.Defaults {
	raw, err := os.ReadFile("../../data/sc-actions-4.10.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := scfiles.LoadDefaults(raw)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func newRig(t testing.TB, dry bool) *rig {
	r := &rig{game: &fakeGame{status: telemetry.TriggerOK}, rec: keys.NewRecorder(), clk: &clock{t: time.Unix(1_766_000_000, 0)}, focused: true, running: true}
	popts := keys.PresserOptions{TapMs: 2, OnReleased: func(owner, id, why string) {
		r.mu.Lock()
		r.released = append(r.released, owner+" "+id+" "+why)
		r.mu.Unlock()
	}}
	var focusCheck func() bool
	if !dry {
		popts.Focused = func() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.focused }
		focusCheck = popts.Focused
	}
	r.presser = keys.NewPresser(r.rec, popts)
	r.d = New(Options{
		Catalog: cat, Trigger: r.game.trigger, Presser: r.presser, DryRun: dry, FocusCheck: focusCheck,
		Focused:     func() bool { return false },
		GameRunning: func() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.running },
		OnPress: func(owner string, a *catalog.Action) {
			r.mu.Lock()
			r.pressed = append(r.pressed, a.ID)
			r.mu.Unlock()
		},
		Now: r.clk.now,
	})
	r.d.SetBinds(defaults(t), nil)
	return r
}

func (r *rig) live(list []telemetry.Action) {
	r.d.SetLive(true)
	r.d.SetTriggerable(list)
}

func (r *rig) press(owner, id string, ph Phase) Result {
	return r.d.Press(context.Background(), owner, id, ph)
}

var gameList = []telemetry.Action{
	{Name: "v_toggle_landing_system"}, {Name: "v_lights"}, {Name: "v_eject"},
	{Name: "v_toggle_qdrive_engagement", Holdable: true}, {Name: "v_self_destruct", Holdable: true},
	{Name: "v_invoke_ping", Holdable: true}, {Name: "v_autoland", Holdable: true}, {Name: "foip_pushtotalk"},
	{Name: "v_flightready"},
}

func expect(t *testing.T, got Result, ok bool, via, err string) {
	t.Helper()
	if got.OK != ok || got.Via != via || got.Err != err {
		t.Fatalf("got %+v, want ok=%v via=%q err=%q", got, ok, via, err)
	}
}

func TestGamePath(t *testing.T) {
	r := newRig(t, false)
	r.live(gameList)
	if !r.d.ActionsOn() {
		t.Fatal("actions should be on")
	}
	expect(t, r.press("a", "v_toggle_landing_system", Tap), true, ViaGame, "")
	// timed + holdable: one trigger with the catalog's hold time
	expect(t, r.press("a", "v_autoland", Tap), true, ViaGame, "")
	// timed, not holdable: a plain trigger
	expect(t, r.press("a", "v_eject", Tap), true, ViaGame, "")
	want := []call{{"v_toggle_landing_system", 0}, {"v_autoland", 1500}, {"v_eject", 0}}
	if got := r.game.Calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls %v, want %v", got, want)
	}
	if len(r.rec.Events()) != 0 {
		t.Fatalf("keys pressed on the game path: %v", r.rec.Log())
	}
	if !reflect.DeepEqual(r.pressed, []string{"v_toggle_landing_system", "v_autoland", "v_eject"}) {
		t.Fatalf("OnPress %v", r.pressed)
	}
}

func TestGameStatuses(t *testing.T) {
	cases := []struct {
		st  telemetry.TriggerStatus
		ok  bool
		via string
		err string
	}{
		{telemetry.TriggerFiltered, false, ViaGame, ErrFiltered},   // a menu is open: no keys either
		{telemetry.TriggerRateLimited, false, ViaGame, ErrRate},    // too soon: no keys
		{telemetry.TriggerUnspecified, false, ViaGame, ErrUnknown}, // unclear: never keys
		{telemetry.TriggerStatus(42), false, ViaGame, ErrUnknown},  // a status this build doesn't know
		{telemetry.TriggerMapInactive, true, ViaKeys, ""},          // the game did nothing: the bind, once
		{telemetry.TriggerFailed, true, ViaKeys, ""},               // the same
		{telemetry.TriggerUnknownAction, true, ViaKeys, ""},        // not the game's any more
		{telemetry.TriggerHoldNotAllowed, true, ViaKeys, ""},       // the game won't hold it
	}
	for _, c := range cases {
		r := newRig(t, false)
		r.live(gameList)
		r.game.status = c.st
		expect(t, r.press("a", "v_lights", Tap), c.ok, c.via, c.err)
		keys := r.rec.Log()
		if c.ok && !reflect.DeepEqual(keys, []string{"+l", "-l"}) || !c.ok && (len(keys) != 0 || len(r.pressed) != 0) {
			t.Fatalf("%v: keys %v, OnPress %v", c.st, keys, r.pressed)
		}
		if len(r.game.Calls()) != 1 {
			t.Fatalf("%v: the game was asked %d times for one press", c.st, len(r.game.Calls()))
		}
	}
}

func TestDidNothingGoesByKeysForTheSession(t *testing.T) {
	for _, st := range []telemetry.TriggerStatus{telemetry.TriggerMapInactive, telemetry.TriggerFailed} {
		r := newRig(t, false)
		r.live(gameList)
		r.game.status = st
		expect(t, r.press("a", "v_lights", Tap), true, ViaKeys, "")
		// remembered: the next press doesn't ask the game
		expect(t, r.press("a", "v_lights", Tap), true, ViaKeys, "")
		if len(r.game.Calls()) != 1 || r.d.ByKeys() != 1 || r.d.Listed("v_lights") {
			t.Fatalf("%v: calls %v, by keys %d", st, r.game.Calls(), r.d.ByKeys())
		}
		// other actions still go to the game
		r.game.status = telemetry.TriggerOK
		expect(t, r.press("a", "v_toggle_landing_system", Tap), true, ViaGame, "")
		// a reconnect forgets it
		r.d.NewSession(false)
		expect(t, r.press("a", "v_lights", Tap), true, ViaGame, "")
		if got := r.rec.Log(); !reflect.DeepEqual(got, []string{"+l", "-l", "+l", "-l"}) {
			t.Fatalf("%v: keys %v", st, got)
		}
	}
}

func TestDidNothingWithoutABind(t *testing.T) {
	r := newRig(t, false)
	r.d.SetBinds(nil, nil)
	r.live([]telemetry.Action{{Name: "v_ifcs_speed_limiter_decrement"}})
	r.game.status = telemetry.TriggerMapInactive
	expect(t, r.press("a", "v_ifcs_speed_limiter_decrement", Tap), false, ViaGame, ErrInactive)
	r.game.status = telemetry.TriggerFailed
	expect(t, r.press("a", "v_ifcs_speed_limiter_decrement", Tap), false, ViaGame, ErrUnknown)
	// not remembered: with no key to press, the game is asked each time
	if len(r.game.Calls()) != 2 || r.d.ByKeys() != 0 || len(r.rec.Events()) != 0 {
		t.Fatalf("calls %v by keys %d keys %v", r.game.Calls(), r.d.ByKeys(), r.rec.Log())
	}
}

func TestUnknownActionLeavesTheList(t *testing.T) {
	r := newRig(t, false)
	r.live(gameList)
	n := r.d.Triggerable()
	r.game.status = telemetry.TriggerUnknownAction
	expect(t, r.press("a", "v_lights", Tap), true, ViaKeys, "")
	expect(t, r.press("a", "v_lights", Tap), true, ViaKeys, "")
	if r.d.Triggerable() != n-1 || len(r.game.Calls()) != 1 {
		t.Fatalf("triggerable %d (was %d), calls %v", r.d.Triggerable(), n, r.game.Calls())
	}
}

func TestUnclearAnswerPausesTheGamePath(t *testing.T) {
	r := newRig(t, false)
	r.live(gameList)
	r.game.err = context.DeadlineExceeded
	expect(t, r.press("a", "v_toggle_landing_system", Tap), false, ViaGame, ErrUnknown)
	if len(r.rec.Events()) != 0 {
		t.Fatal("keys pressed after a call that may have reached the game")
	}
	// for 30 s every press goes by keys, without asking the game
	r.game.err = nil
	expect(t, r.press("a", "v_lights", Tap), true, ViaKeys, "")
	if p, _ := r.d.Paused(); !p || len(r.game.Calls()) != 1 || r.d.ActionsOn() != true {
		t.Fatalf("paused %v calls %v", p, r.game.Calls())
	}
	r.clk.add(PauseFirst)
	expect(t, r.press("a", "v_lights", Tap), true, ViaGame, "")
	// a second unclear answer right after a clean one: 30 s again
	r.game.status = telemetry.TriggerUnspecified
	expect(t, r.press("a", "v_toggle_landing_system", Tap), false, ViaGame, ErrUnknown)
	if _, until := r.d.Paused(); until.Sub(r.clk.now()) != PauseFirst {
		t.Fatalf("pause %v after a clean answer", until.Sub(r.clk.now()))
	}
	// unclear twice in a row: it doubles, up to 8 minutes
	want := PauseFirst
	for i := 0; i < 6; i++ {
		r.clk.add(want)
		want = min(want*2, PauseMax)
		expect(t, r.press("a", "v_toggle_landing_system", Tap), false, ViaGame, ErrUnknown)
		if _, until := r.d.Paused(); until.Sub(r.clk.now()) != want {
			t.Fatalf("pause %d: %v, want %v", i, until.Sub(r.clk.now()), want)
		}
	}
	// the game restarting ends it
	r.d.NewSession(true)
	r.game.status = telemetry.TriggerOK
	expect(t, r.press("a", "v_lights", Tap), true, ViaGame, "")
}

func TestTriggerTimeout(t *testing.T) {
	r := newRig(t, false)
	blocked := func(ctx context.Context, name string, hold uint32) (telemetry.TriggerStatus, string, error) {
		<-ctx.Done()
		return telemetry.TriggerUnspecified, "", ctx.Err()
	}
	r.d = New(Options{Catalog: cat, Trigger: blocked, Presser: r.presser, GameRunning: func() bool { return true }})
	r.d.SetBinds(defaults(t), nil)
	r.live(gameList)
	start := time.Now()
	expect(t, r.press("a", "v_toggle_landing_system", Tap), false, ViaGame, ErrUnknown)
	if el := time.Since(start); el < TriggerTimeout || el > TriggerTimeout+time.Second {
		t.Fatalf("a press waited %v for the game", el)
	}
	if len(r.rec.Events()) != 0 {
		t.Fatal("keys after a timeout")
	}
}

func TestFocusActionsNeedTheGameInFront(t *testing.T) {
	r := newRig(t, false)
	r.live(gameList)
	r.focused = false
	// ordinary actions go to the game wherever the focus is
	expect(t, r.press("a", "v_lights", Tap), true, ViaGame, "")
	// eject, self-destruct, quantum: not while another window is in front
	expect(t, r.press("a", "v_eject", Tap), false, ViaGame, ErrFocus)
	expect(t, r.press("a", "v_toggle_qdrive_engagement", Tap), false, ViaGame, ErrFocus)
	expect(t, r.press("a", "v_self_destruct", Down), false, ViaGame, ErrFocus)
	if got := r.game.Calls(); len(got) != 1 {
		t.Fatalf("calls %v", got)
	}
	// a game hold checks again when it is sent, at the release
	r.focused = true
	expect(t, r.press("a", "v_self_destruct", Down), true, ViaGame, "")
	r.focused = false
	r.clk.add(time.Second)
	expect(t, r.press("a", "v_self_destruct", Up), false, ViaGame, ErrFocus)
	r.focused = true
	expect(t, r.press("a", "v_eject", Tap), true, ViaGame, "")
	if got := r.game.Calls(); len(got) != 2 || got[1].name != "v_eject" {
		t.Fatalf("calls %v", got)
	}
	if len(r.rec.Events()) != 0 {
		t.Fatalf("keys %v", r.rec.Log())
	}
	// a dry run has no focus check
	d := newRig(t, true)
	d.live(gameList)
	d.focused = false
	expect(t, d.press("a", "v_eject", Tap), true, ViaGame, "")
}

func TestHoldReleaseDidNothing(t *testing.T) {
	r := newRig(t, false)
	r.live(gameList)
	expect(t, r.press("a", "v_invoke_ping", Down), true, ViaGame, "")
	r.clk.add(500 * time.Millisecond)
	r.game.status = telemetry.TriggerMapInactive
	expect(t, r.press("a", "v_invoke_ping", Up), false, ViaGame, ErrInactive)
	if len(r.rec.Events()) != 0 {
		t.Fatal("a released game hold pressed keys afterward")
	}
	// the next hold is a key hold from the start
	expect(t, r.press("a", "v_invoke_ping", Down), true, ViaKeys, "")
	expect(t, r.press("a", "v_invoke_ping", Up), true, ViaKeys, "")
	if got := r.rec.Log(); !reflect.DeepEqual(got, []string{"+tab", "-tab"}) {
		t.Fatalf("keys %v", got)
	}
}

func TestUnknownActionFallsBackToKeys(t *testing.T) {
	r := newRig(t, false)
	r.live(gameList)
	r.game.status = telemetry.TriggerUnknownAction
	expect(t, r.press("a", "v_toggle_landing_system", Tap), true, ViaKeys, "")
	if got := r.rec.Log(); !reflect.DeepEqual(got, []string{"+n", "-n"}) {
		t.Fatalf("keys %v", got)
	}
	// unknown to the game and no bind anywhere: unbound
	expect(t, r.press("a", "v_flightready", Tap), true, ViaKeys, "") // ralt+r default
	r2 := newRig(t, false)
	r2.d.SetBinds(nil, nil)
	r2.live([]telemetry.Action{{Name: "v_ifcs_speed_limiter_decrement"}})
	r2.game.status = telemetry.TriggerUnknownAction
	expect(t, r2.press("a", "v_ifcs_speed_limiter_decrement", Tap), false, ViaKeys, ErrUnbound)
}

func TestPermissionDeniedTurnsActionsOff(t *testing.T) {
	r := newRig(t, false)
	r.live(gameList)
	r.game.err = &telemetry.RPCError{Code: telemetry.CodePermissionDenied}
	expect(t, r.press("a", "v_toggle_landing_system", Tap), true, ViaKeys, "")
	if r.d.ActionsOn() {
		t.Fatal("actions still on after a refusal")
	}
	r.game.err = nil
	expect(t, r.press("a", "v_toggle_landing_system", Tap), true, ViaKeys, "")
	if len(r.game.Calls()) != 1 {
		t.Fatalf("asked the game again: %v", r.game.Calls())
	}
	r.d.SetTriggerable(gameList) // the stream reconnected
	expect(t, r.press("a", "v_toggle_landing_system", Tap), true, ViaGame, "")
}

func TestKeysPath(t *testing.T) {
	r := newRig(t, false)
	// not live: keys
	expect(t, r.press("a", "v_weapon_countermeasure_decoy_launch", Tap), true, ViaKeys, "")
	expect(t, r.press("a", "v_flightready", Tap), true, ViaKeys, "")
	want := []string{"+h", "-h", "+ralt", "+r", "-r", "-ralt"}
	if got := r.rec.Log(); !reflect.DeepEqual(got, want) {
		t.Fatalf("keys %v, want %v", got, want)
	}
	// live, but the action isn't triggerable: keys
	r.live(gameList)
	r.rec.Reset()
	expect(t, r.press("a", "v_weapon_countermeasure_decoy_launch", Tap), true, ViaKeys, "")
	if got := r.rec.Log(); !reflect.DeepEqual(got, []string{"+h", "-h"}) {
		t.Fatalf("keys %v", got)
	}
	if len(r.game.Calls()) != 0 {
		t.Fatal("asked the game for a non-triggerable action")
	}
}

func TestTimedKeys(t *testing.T) {
	r := newRig(t, false)
	start := time.Now()
	expect(t, r.press("a", "v_dock_toggle_view", Tap), true, ViaKeys, "")
	if el := time.Since(start); el < 380*time.Millisecond {
		t.Fatalf("a 400 ms timed press took %v", el)
	}
}

func TestFocusOfflineUnbound(t *testing.T) {
	r := newRig(t, false)
	r.focused = false
	expect(t, r.press("a", "v_weapon_countermeasure_decoy_launch", Tap), false, ViaKeys, ErrFocus)
	r.focused, r.running = true, false
	expect(t, r.press("a", "v_weapon_countermeasure_decoy_launch", Tap), false, "", ErrOffline)
	r.running = true
	// no default key, no player bind: unbound
	expect(t, r.press("a", "v_ifcs_speed_limiter_down", Tap), false, ViaKeys, ErrUnbound)
	expect(t, r.press("a", "no_such_action", Tap), false, "", ErrUnknown)
	expect(t, r.press("a", "v_lights", "spin"), false, "", ErrUnknown)
	if len(r.rec.Events()) != 0 {
		t.Fatalf("pressed %v", r.rec.Log())
	}
}

func TestDryRunIgnoresFocusAndGame(t *testing.T) {
	r := newRig(t, true)
	r.focused, r.running = false, false
	expect(t, r.press("a", "v_weapon_countermeasure_decoy_launch", Tap), true, ViaKeys, "")
	if got := r.rec.Log(); !reflect.DeepEqual(got, []string{"+h", "-h"}) {
		t.Fatalf("keys %v", got)
	}
}

func TestPlayerBinds(t *testing.T) {
	dir := t.TempDir()
	xml := `<ActionMaps><ActionProfiles profileName="default">
 <actionmap name="spaceship_defensive"><action name="v_weapon_countermeasure_decoy_launch"><rebind input="kb1_lalt+g"/></action></actionmap>
 <actionmap name="spaceship_movement"><action name="v_toggle_landing_system"><rebind input="kb1_ "/></action>
  <action name="v_ifcs_speed_limiter_decrement"><rebind input="kb1_lalt+pgdn"/></action></actionmap>
 <actionmap name="other_map"><action name="v_lights"><rebind input="kb1_f9"/></action></actionmap>
</ActionProfiles></ActionMaps>`
	path := filepath.Join(dir, "actionmaps.xml")
	if err := os.WriteFile(path, []byte(xml), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := scfiles.ReadBinds(path)
	if err != nil {
		t.Fatal(err)
	}
	r := newRig(t, false)
	r.d.SetBinds(defaults(t), b)
	cases := map[string][2]string{
		"v_weapon_countermeasure_decoy_launch": {"lalt+g", "player"},
		"v_toggle_landing_system":              {"", "cleared"},
		"v_ifcs_speed_limiter_decrement":       {"lalt+pgdn", "player"}, // the profile key, once bound
		"v_lights":                             {"l", "default"},        // bound in another map: not this action
	}
	for id, w := range cases {
		if c, src := r.d.Bind(id); c != w[0] || src != w[1] {
			t.Errorf("%s: %q from %s, want %q from %s", id, c, src, w[0], w[1])
		}
	}
	expect(t, r.press("a", "v_toggle_landing_system", Tap), false, ViaKeys, ErrUnbound)
	expect(t, r.press("a", "v_weapon_countermeasure_decoy_launch", Tap), true, ViaKeys, "")
	if got := r.rec.Log(); !reflect.DeepEqual(got, []string{"+lalt", "+g", "-g", "-lalt"}) {
		t.Fatalf("keys %v", got)
	}
	st := r.d.BindStats()
	if !st.Loaded || st.Custom != 2 || st.Cleared != 1 || st.Binds < 50 {
		t.Fatalf("stats %+v", st)
	}
}

func TestKeyHoldAndRelease(t *testing.T) {
	r := newRig(t, false)
	expect(t, r.press("a", "v_invoke_ping", Down), true, ViaKeys, "")
	if got := keys.HeldSorted(r.rec); !reflect.DeepEqual(got, []string{"tab"}) {
		t.Fatalf("held %v", got)
	}
	expect(t, r.press("a", "v_invoke_ping", Up), true, ViaKeys, "")
	if got := r.rec.Held(); len(got) != 0 {
		t.Fatalf("still held %v", got)
	}
	// a device that goes away lets go of its holds, and is told why
	expect(t, r.press("b", "v_invoke_ping", Down), true, ViaKeys, "")
	r.d.ReleaseOwner("b", keys.WhyGone)
	if got := r.rec.Held(); len(got) != 0 {
		t.Fatalf("still held after its owner left: %v", got)
	}
	if !reflect.DeepEqual(r.released, []string{"b v_invoke_ping gone"}) {
		t.Fatalf("released %v", r.released)
	}
	// someone else's release does nothing to a hold
	expect(t, r.press("c", "v_invoke_ping", Down), true, ViaKeys, "")
	expect(t, r.press("d", "v_invoke_ping", Up), true, ViaKeys, "")
	if got := r.rec.Held(); len(got) != 1 {
		t.Fatalf("another owner released c's hold: %v", got)
	}
	r.d.ReleaseAll("quit")
	if got := r.rec.Held(); len(got) != 0 {
		t.Fatalf("ReleaseAll left %v", got)
	}
}

func TestGameHoldSentOnRelease(t *testing.T) {
	r := newRig(t, false)
	r.live(gameList)
	expect(t, r.press("a", "v_invoke_ping", Down), true, ViaGame, "")
	if len(r.game.Calls()) != 0 {
		t.Fatal("a game hold was sent before the release")
	}
	r.clk.add(1234 * time.Millisecond)
	expect(t, r.press("a", "v_invoke_ping", Up), true, ViaGame, "")
	// capped at ten seconds
	expect(t, r.press("a", "v_self_destruct", Down), true, ViaGame, "")
	r.clk.add(30 * time.Second)
	expect(t, r.press("a", "v_self_destruct", Up), true, ViaGame, "")
	want := []call{{"v_invoke_ping", 1234}, {"v_self_destruct", 10000}}
	if got := r.game.Calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls %v, want %v", got, want)
	}
	// a hold whose device went away is dropped, never sent
	expect(t, r.press("b", "v_self_destruct", Down), true, ViaGame, "")
	r.d.ReleaseOwner("b", keys.WhyGone)
	expect(t, r.press("b", "v_self_destruct", Up), true, ViaKeys, "")
	if len(r.game.Calls()) != 2 {
		t.Fatalf("a dropped hold reached the game: %v", r.game.Calls())
	}
	// holdable not listed as holdable: a real key hold instead
	expect(t, r.press("a", "foip_pushtotalk", Down), true, ViaKeys, "")
	expect(t, r.press("a", "foip_pushtotalk", Up), true, ViaKeys, "")
	if got := r.rec.Log(); !reflect.DeepEqual(got, []string{"+np_add", "-np_add"}) {
		t.Fatalf("keys %v", got)
	}
	// a tap of a hold action is a plain trigger
	expect(t, r.press("a", "v_toggle_qdrive_engagement", Tap), true, ViaGame, "")
	if c := r.game.Calls(); c[len(c)-1] != (call{"v_toggle_qdrive_engagement", 0}) {
		t.Fatalf("calls %v", c)
	}
}

func TestRateGuard(t *testing.T) {
	r := newRig(t, false)
	r.live(gameList)
	ok, refused := 0, 0
	for i := 0; i < 40; i++ {
		if res := r.press("a", "v_lights", Tap); res.OK {
			ok++
		} else if res.Err == ErrRate {
			refused++
		}
	}
	if ok != 30 || refused != 10 {
		t.Fatalf("ok %d refused %d", ok, refused)
	}
	// releases always go through
	expect(t, r.press("a", "v_invoke_ping", Up), true, ViaKeys, "")
	// another device has its own budget
	expect(t, r.press("b", "v_lights", Tap), true, ViaGame, "")
	r.clk.add(100 * time.Millisecond)
	expect(t, r.press("a", "v_lights", Tap), true, ViaGame, "")
}

func TestNotListedNotLive(t *testing.T) {
	r := newRig(t, false)
	r.d.SetTriggerable(gameList) // listed, but the stream isn't live
	expect(t, r.press("a", "v_toggle_landing_system", Tap), true, ViaKeys, "")
	if len(r.game.Calls()) != 0 || r.d.ActionsOn() {
		t.Fatal("used the game while not live")
	}
	r.d.SetLive(true)
	r.d.SetTriggerable(nil)
	expect(t, r.press("a", "v_toggle_landing_system", Tap), true, ViaKeys, "")
}

// The real thing on loopback: the mock game behind the telemetry client.
func TestAgainstMockGame(t *testing.T) {
	srv, err := mockgame.Start("127.0.0.1:0", mockgame.Options{Passphrase: "pw", Scenario: "flight", Actions: true})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	c := telemetry.New(telemetry.Options{Addr: srv.Addr(), Passphrase: func() string { return "pw" }})
	list, err := c.ListActions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	r := newRig(t, false)
	r.d = New(Options{Catalog: cat, Trigger: c.Trigger, Presser: r.presser, GameRunning: func() bool { return true }})
	r.d.SetBinds(defaults(t), nil)
	r.live(list)
	expect(t, r.press("a", "v_lights", Tap), true, ViaGame, "")
	time.Sleep(250 * time.Millisecond) // the game's own per-action rate limit
	if !srv.Sim().Snapshot().Ship.Lights {
		// flight turns lights on at 2 s; at the start they're off, so the press turned them on
		t.Fatal("the press didn't reach the mock game")
	}
	expect(t, r.press("a", "emote_wave", Tap), false, ViaGame, ErrInactive) // seated: emotes are inactive
	srv.SetActions(false)
	time.Sleep(250 * time.Millisecond)
	expect(t, r.press("a", "v_lights", Tap), true, ViaKeys, "")
	if r.d.ActionsOn() {
		t.Fatal("actions on after PERMISSION_DENIED")
	}
}

// BenchmarkTriggerLoopback times one act through the game path on loopback:
// Press → TriggerGameAction → the mock game's answer.
func BenchmarkTriggerLoopback(b *testing.B) {
	srv, err := mockgame.Start("127.0.0.1:0", mockgame.Options{Passphrase: "pw", Scenario: "idle", Actions: true})
	if err != nil {
		b.Fatal(err)
	}
	defer srv.Close()
	c := telemetry.New(telemetry.Options{Addr: srv.Addr(), Passphrase: func() string { return "pw" }})
	list, err := c.ListActions(context.Background())
	if err != nil {
		b.Fatal(err)
	}
	d := New(Options{Catalog: cat, Trigger: c.Trigger, Rate: 1 << 30})
	d.SetLive(true)
	d.SetTriggerable(list)
	// emotes need no seat change and hit the mock's per-action limit; rotate
	ids := []string{"emote_wave", "emote_cheer", "emote_clap", "emote_bow", "emote_salute", "emote_point", "emote_laugh", "emote_flex"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := d.Press(context.Background(), "a", ids[i%len(ids)], Tap)
		if res.Via != ViaGame {
			b.Fatalf("%+v", res)
		}
	}
}

var _ = errors.New

// The game's Game Telemetry Actions option off: it lists actions but answers every trigger
// FAILED. After three different actions fail (and none worked) the game path is off: presses
// go by keys straight away, link.actions is false with the reason "game". The player's own
// next plain press probes the game again after ProbeEvery; a game restart asks afresh.
func TestActionsOffInGame(t *testing.T) {
	r := newRig(t, false)
	list := append(append([]telemetry.Action(nil), gameList...), telemetry.Action{Name: "v_weapon_countermeasure_decoy_launch"}, telemetry.Action{Name: "v_weapon_countermeasure_noise_launch"})
	r.live(list)
	notified := 0
	r.d.OnActionsOff(func() { notified++ })
	r.game.status = telemetry.TriggerFailed
	// each FAILED action falls back to its keys once (the game did nothing)
	for _, id := range []string{"v_lights", "v_lights", "v_toggle_landing_system"} {
		expect(t, r.press("a", id, Tap), true, ViaKeys, "")
	}
	if r.d.ActionsOff() != "" || !r.d.ActionsOn() {
		t.Fatal("off after two different actions")
	}
	expect(t, r.press("a", "v_weapon_countermeasure_decoy_launch", Tap), true, ViaKeys, "")
	if r.d.ActionsOff() != OffInGame || r.d.ActionsOn() || notified != 1 {
		t.Fatalf("after three: off=%q on=%v notified=%d", r.d.ActionsOff(), r.d.ActionsOn(), notified)
	}
	calls := len(r.game.Calls())
	// now straight to keys, the game isn't asked
	expect(t, r.press("a", "v_weapon_countermeasure_noise_launch", Tap), true, ViaKeys, "")
	if len(r.game.Calls()) != calls {
		t.Fatal("asked the game while its actions are off")
	}
	// a probe: only the player's own plain press, only after ProbeEvery, never a danger action
	r.clk.add(ProbeEvery)
	r.game.status = telemetry.TriggerOK
	expect(t, r.press("a", "v_eject", Tap), true, ViaKeys, "") // focus + danger: not a probe
	if len(r.game.Calls()) != calls {
		t.Fatal("probed with a danger action")
	}
	expect(t, r.press("a", "v_flightready", Tap), true, ViaGame, "")
	if len(r.game.Calls()) != calls+1 || r.d.ActionsOff() != "" || notified != 2 {
		t.Fatalf("probe: calls %d, off %q, notified %d", len(r.game.Calls())-calls, r.d.ActionsOff(), notified)
	}
	// once an action worked, FAILED answers no longer count toward "off"
	r.game.status = telemetry.TriggerFailed
	for _, id := range []string{"v_autoland", "foip_pushtotalk", "v_invoke_ping", "v_toggle_qdrive_engagement"} {
		r.press("a", id, Tap)
	}
	if r.d.ActionsOff() != "" {
		t.Fatal("off after an OK answer")
	}
	// a restarted game starts the count over
	r.d.NewSession(true)
	for _, id := range []string{"v_lights", "v_toggle_landing_system", "v_weapon_countermeasure_decoy_launch"} {
		r.press("a", id, Tap)
	}
	if r.d.ActionsOff() != OffInGame {
		t.Fatal("not off again after a restart")
	}
	r.d.NewSession(true)
	if r.d.ActionsOff() != "" {
		t.Fatal("a restart keeps the game path off")
	}
}
