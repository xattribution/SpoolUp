package telemetry_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"spoolup/internal/mockgame"
	"spoolup/internal/telemetry"
)

// These tests run the real Client against the mock game over real sockets.

type recorder struct {
	mu       sync.Mutex
	statuses []telemetry.Status
	frames   []*telemetry.Frame
	changed  chan struct{}
}

func newRecorder() *recorder { return &recorder{changed: make(chan struct{}, 1)} }

func (r *recorder) poke() {
	select {
	case r.changed <- struct{}{}:
	default:
	}
}

func (r *recorder) onStatus(s telemetry.Status) {
	r.mu.Lock()
	r.statuses = append(r.statuses, s)
	r.mu.Unlock()
	r.poke()
}

func (r *recorder) onFrame(f *telemetry.Frame) {
	c := f.Clone()
	r.mu.Lock()
	r.frames = append(r.frames, c)
	r.mu.Unlock()
	r.poke()
}

// waitFor polls cond whenever something arrives, until timeout.
func (r *recorder) waitFor(t *testing.T, what string, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.After(timeout)
	for {
		r.mu.Lock()
		ok := cond()
		r.mu.Unlock()
		if ok {
			return
		}
		select {
		case <-r.changed:
		case <-time.After(50 * time.Millisecond):
		case <-deadline:
			r.mu.Lock()
			defer r.mu.Unlock()
			t.Fatalf("timed out after %s waiting for %s; statuses %v, %d frames", timeout, what, r.statuses, len(r.frames))
		}
	}
}

func (r *recorder) waitStatus(t *testing.T, want telemetry.Status, timeout time.Duration) {
	t.Helper()
	r.waitFor(t, "status "+want.String(), timeout, func() bool {
		return len(r.statuses) > 0 && r.statuses[len(r.statuses)-1] == want
	})
}

// waitFrame waits for a frame, received after the call, that satisfies cond.
func (r *recorder) waitFrame(t *testing.T, what string, timeout time.Duration, cond func(*telemetry.Frame) bool) *telemetry.Frame {
	t.Helper()
	r.mu.Lock()
	from := len(r.frames)
	r.mu.Unlock()
	var found *telemetry.Frame
	r.waitFor(t, what, timeout, func() bool {
		for _, f := range r.frames[from:] {
			if cond(f) {
				found = f
				return true
			}
		}
		from = len(r.frames)
		return false
	})
	return found
}

func startMock(t *testing.T, opt mockgame.Options) *mockgame.Server {
	t.Helper()
	srv, err := mockgame.Start("127.0.0.1:0", opt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

func startClient(t *testing.T, addr string, pass func() string) (*telemetry.Client, *recorder) {
	t.Helper()
	rec := newRecorder()
	c := telemetry.New(telemetry.Options{
		Addr: addr, Passphrase: pass, OnStatus: rec.onStatus, OnFrame: rec.onFrame,
		Logf: t.Logf,
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return c, rec
}

func fixed(s string) func() string { return func() string { return s } }

func gear(f *telemetry.Frame) telemetry.DeploymentState {
	if f.Vehicle == nil || f.Vehicle.State == nil || f.Vehicle.State.Flight == nil ||
		f.Vehicle.State.Flight.State == nil || f.Vehicle.State.Flight.State.Gear == nil {
		return -1
	}
	return *f.Vehicle.State.Flight.State.Gear
}

func TestE2EFramesDecode(t *testing.T) {
	t.Parallel()
	srv := startMock(t, mockgame.Options{Passphrase: "test", Actions: true})
	_, rec := startClient(t, srv.Addr(), fixed("test"))
	rec.waitStatus(t, telemetry.Live, 5*time.Second)
	f := rec.waitFrame(t, "a full frame", 3*time.Second, func(f *telemetry.Frame) bool { return f.Vehicle != nil })

	if f.Header == nil || f.Header.GameTimeUnixMs == 0 {
		t.Fatalf("header %+v", f.Header)
	}
	if g := f.Game; g == nil || g.State != telemetry.InGame || g.GameMode != "SC_Default" || g.Debug == nil || g.Debug.ShardName == nil {
		t.Fatalf("game %+v", f.Game)
	}
	vs := f.Vehicle.State
	if vs.Name != "Drake Cutlass Black" || vs.Type != telemetry.Spaceship || vs.Manufacturer != "Drake Interplanetary" {
		t.Fatalf("vehicle %q %v %q", vs.Name, vs.Type, vs.Manufacturer)
	}
	if !vs.Flight.State.Landed || gear(f) != telemetry.Deployed || *vs.Flight.State.VTOL != telemetry.Retracted {
		t.Fatalf("flight state %+v", vs.Flight.State)
	}
	if vs.Flight.Settings.WindCompensation.Tri() != 1 || vs.Flight.Settings.CommandBehavior.Tri() != -1 || vs.Flight.Settings.CruiseMode.Tri() != 0 {
		t.Fatal("IFCS tri-states")
	}
	if len(vs.Shields.Faces) != 4 || vs.Shields.Level != 1 || *vs.Health != 1 {
		t.Fatalf("shields %+v hull %v", vs.Shields, *vs.Health)
	}
	if vs.Annunciators.Pwr != telemetry.AnnNominal || vs.QuantumTravel.State != telemetry.QuantumIdle || vs.MasterMode.Mode != telemetry.ModeNav {
		t.Fatal("annunciators, quantum or master mode")
	}
	if f.Weapons == nil || len(f.Weapons.Weapons) != 6 || len(f.Weapons.Countermeasures) != 2 || f.Weapons.Countermeasures[0].Amount != 24 {
		t.Fatalf("weapons %+v", f.Weapons)
	}
	a := f.Actor
	if a.State.Locomotion != telemetry.Seated || a.State.CrewRole != telemetry.Pilot || *a.State.OperatorMode != telemetry.OperatorFlight {
		t.Fatalf("actor state %+v", a.State)
	}
	loc := a.State.Location
	if len(loc.Hierarchy) != 4 || loc.Hierarchy[0].DisplayName != "Stanton" || !loc.Armistice || loc.Jurisdiction.DisplayName != "ArcCorp" {
		t.Fatalf("location %+v", loc)
	}
	if a.Vitals.Health.Ratio() != 1 || a.Vitals.HeartRate < 50 || !a.Environment.BreathableAtmosphere {
		t.Fatalf("vitals %+v", a.Vitals)
	}

	// Sequence numbers rise by one per frame.
	rec.waitFrame(t, "more frames", 2*time.Second, func(*telemetry.Frame) bool { return true })
	rec.mu.Lock()
	fr := rec.frames
	for i := 1; i < len(fr); i++ {
		if fr[i].Header.Sequence <= fr[i-1].Header.Sequence {
			t.Errorf("sequence went from %d to %d", fr[i-1].Header.Sequence, fr[i].Header.Sequence)
		}
	}
	rec.mu.Unlock()
}

func TestE2EStatuses(t *testing.T) {
	t.Parallel()
	srv := startMock(t, mockgame.Options{Passphrase: "test", Actions: true})
	var pass atomic.Value
	pass.Store("wrong")
	_, rec := startClient(t, srv.Addr(), func() string { return pass.Load().(string) })

	rec.waitStatus(t, telemetry.Denied, 5*time.Second)
	pass.Store("test")
	rec.waitStatus(t, telemetry.Live, 5*time.Second)

	srv.Sim().Pause(true)
	rec.waitStatus(t, telemetry.Stale, 8*time.Second)
	srv.Sim().Pause(false)
	rec.waitStatus(t, telemetry.Live, 3*time.Second)

	// The player makes a new passphrase: the open stream ends UNAUTHENTICATED.
	srv.SetPassphrase("regenerated")
	rec.waitStatus(t, telemetry.Denied, 3*time.Second)
	pass.Store("regenerated")
	rec.waitStatus(t, telemetry.Live, 5*time.Second)

	_ = srv.Close()
	rec.waitStatus(t, telemetry.Off, 15*time.Second)
}

func TestE2ENoPassphraseYet(t *testing.T) {
	t.Parallel()
	srv := startMock(t, mockgame.Options{})
	_, rec := startClient(t, srv.Addr(), fixed("anything"))
	rec.waitStatus(t, telemetry.Unavailable, 5*time.Second)
}

func TestE2EOffWhenNothingListens(t *testing.T) {
	t.Parallel()
	srv := startMock(t, mockgame.Options{Passphrase: "x"})
	addr := srv.Addr()
	_ = srv.Close()
	_, rec := startClient(t, addr, fixed("x"))
	rec.waitStatus(t, telemetry.Off, 10*time.Second)
}

func TestE2EActions(t *testing.T) {
	t.Parallel()
	srv := startMock(t, mockgame.Options{Passphrase: "test", Actions: true})
	c, rec := startClient(t, srv.Addr(), fixed("test"))
	rec.waitStatus(t, telemetry.Live, 5*time.Second)
	ctx := context.Background()

	list, err := c.ListActions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]telemetry.Action{}
	for _, a := range list {
		byName[a.Name] = a
	}
	if len(list) < 190 || byName["v_toggle_landing_system"].Category != "spaceship_movement" ||
		!byName["v_invoke_ping"].Holdable || byName["v_lights"].Holdable {
		t.Fatalf("%d actions; gear %+v", len(list), byName["v_toggle_landing_system"])
	}

	// Hovering with the gear up, then the gear goes down.
	srv.Sim().Set(func(w *mockgame.World) {
		w.Ship.Landed, w.Ship.Gear = false, telemetry.Retracted
		w.Ship.Altitude, w.Ship.TargetAlt = 300, 300
	})
	rec.waitFrame(t, "gear up", 2*time.Second, func(f *telemetry.Frame) bool { return gear(f) == telemetry.Retracted })
	st, _, err := c.Trigger(ctx, "v_toggle_landing_system", 0)
	if err != nil || st != telemetry.TriggerOK {
		t.Fatalf("gear: %v %v", st, err)
	}
	rec.waitFrame(t, "gear deploying", 2*time.Second, func(f *telemetry.Frame) bool { return gear(f) == telemetry.Deploying })
	rec.waitFrame(t, "gear deployed", 4*time.Second, func(f *telemetry.Frame) bool { return gear(f) == telemetry.Deployed })

	// The same action twice within 200 ms.
	if st, _, _ := c.Trigger(ctx, "v_lights", 0); st != telemetry.TriggerOK {
		t.Fatalf("first press %v", st)
	}
	if st, _, _ := c.Trigger(ctx, "v_lights", 0); st != telemetry.TriggerRateLimited {
		t.Fatalf("second press %v", st)
	}
	time.Sleep(250 * time.Millisecond)
	if st, _, _ := c.Trigger(ctx, "v_lights", 0); st != telemetry.TriggerOK {
		t.Fatalf("third press %v", st)
	}

	cases := []struct {
		name string
		hold uint32
		set  func(w *mockgame.World)
		want telemetry.TriggerStatus
	}{
		{"not_an_action", 0, nil, telemetry.TriggerUnknownAction},
		{"v_lights_on", 500, nil, telemetry.TriggerHoldNotAllowed},
		{"v_invoke_ping", 400, nil, telemetry.TriggerOK},
		{"v_invoke_ping", 0, nil, telemetry.TriggerRateLimited}, // the hold is still going
		{"v_lights_off", 0, func(w *mockgame.World) { w.MenuOpen = true }, telemetry.TriggerFiltered},
		{"v_lights_off", 0, func(w *mockgame.World) { w.MenuOpen = false; w.Stand(false) }, telemetry.TriggerMapInactive},
		{"emote_wave", 0, nil, telemetry.TriggerOK},
	}
	for _, tc := range cases {
		if tc.set != nil {
			srv.Sim().Set(tc.set)
		}
		st, msg, err := c.Trigger(ctx, tc.name, tc.hold)
		if err != nil || st != tc.want {
			t.Errorf("%s hold %d: %v %q %v, want %v", tc.name, tc.hold, st, msg, err, tc.want)
		}
	}

	srv.SetActions(false)
	_, _, err = c.Trigger(ctx, "emote_cheer", 0)
	if telemetry.CodeOf(err) != telemetry.CodePermissionDenied {
		t.Fatalf("actions off: %v", err)
	}
}

func TestE2EThrottleAfterWrongPassphrases(t *testing.T) {
	t.Parallel()
	srv := startMock(t, mockgame.Options{Passphrase: "right"})
	wrong := telemetry.New(telemetry.Options{Addr: srv.Addr(), Passphrase: fixed("wrong")})
	right := telemetry.New(telemetry.Options{Addr: srv.Addr(), Passphrase: fixed("right")})
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if _, err := wrong.ListActions(ctx); telemetry.CodeOf(err) != telemetry.CodeUnauthenticated {
			t.Fatalf("wrong passphrase %d: %v", i, err)
		}
	}
	if _, err := right.ListActions(ctx); telemetry.CodeOf(err) != telemetry.CodeResourceExhausted {
		t.Fatalf("right passphrase during the throttle: %v", err)
	}
	time.Sleep(1100 * time.Millisecond)
	if _, err := right.ListActions(ctx); err != nil {
		t.Fatalf("after the throttle: %v", err)
	}
}

func TestE2EContractDetailsOncePerRevision(t *testing.T) {
	t.Parallel()
	srv := startMock(t, mockgame.Options{Passphrase: "p", Scenario: "flight"})
	_, rec := startClient(t, srv.Addr(), fixed("p"))
	// The flight scenario changes the contract three seconds in.
	rec.waitFrame(t, "contract revision 2", 6*time.Second, func(f *telemetry.Frame) bool {
		return f.Actor != nil && f.Actor.State.TrackedContract != nil && f.Actor.State.TrackedContract.Revision >= 2
	})
	rec.mu.Lock()
	defer rec.mu.Unlock()
	details := map[uint32]int{}
	for _, f := range rec.frames {
		if c := f.Actor.State.TrackedContract; c != nil && c.Details != nil {
			details[c.Revision]++
			if c.Revision == 2 && (c.Details.ObjectivesCompleted != 1 || c.Details.CurrentObjective == nil) {
				t.Errorf("revision 2 details %+v", c.Details)
			}
		}
	}
	if details[1] != 1 || details[2] != 1 {
		t.Fatalf("details per revision: %v", details)
	}
}
