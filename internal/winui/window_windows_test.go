package winui

import (
	"context"
	"sync"
	"testing"
	"time"

	"spoolup/internal/app"
	"spoolup/internal/config"
)

// fakeCore is an app.Control that records what the window asked for.
type fakeCore struct {
	mu      sync.Mutex
	st      *app.Status
	changed chan struct{}
	calls   []string
}

func (f *fakeCore) record(s string) {
	f.mu.Lock()
	f.calls = append(f.calls, s)
	f.mu.Unlock()
}

func (f *fakeCore) called(s string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c == s {
			return true
		}
	}
	return false
}

func (f *fakeCore) Status() *app.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *f.st
	return &cp
}
func (f *fakeCore) StatusChanged() <-chan struct{} { return f.changed }
func (f *fakeCore) NewPairCode()                   { f.record("newcode") }
func (f *fakeCore) ApproveDevice(id string) error  { f.record("approve " + id); return nil }
func (f *fakeCore) DenyDevice(id string) error     { f.record("deny " + id); return nil }
func (f *fakeCore) RemoveDevice(id string) error   { f.record("remove " + id); return nil }
func (f *fakeCore) RenameDevice(id, name string) error {
	f.record("rename " + id + " " + name)
	return nil
}
func (f *fakeCore) SetTelemetry(ch string, on bool) (app.TelemetryResult, error) {
	if on {
		f.record("telemetry on " + ch)
	} else {
		f.record("telemetry off " + ch)
	}
	return app.TelemetryResult{Changed: true}, nil
}
func (f *fakeCore) SavePassphrase(p string) error { f.record("passphrase " + p); return nil }
func (f *fakeCore) InstallProfile(string) (app.ProfileResult, error) {
	f.record("profile")
	return app.ProfileResult{}, nil
}
func (f *fakeCore) RemoveProfile(string) error                               { return nil }
func (f *fakeCore) LocateGame() (string, error)                              { return "", app.ErrCanceled }
func (f *fakeCore) ChangeSettings(app.SettingsChange) error                  { f.record("settings"); return nil }
func (f *fakeCore) FixNetwork() error                                        { return nil }
func (f *fakeCore) OpenHangar() error                                        { f.record("hangar"); return nil }
func (f *fakeCore) UndoHangar() error                                        { f.record("hangar undo"); return nil }
func (f *fakeCore) DiscoverLights(context.Context) ([]app.LightFound, error) { return nil, nil }
func (f *fakeCore) SaveLight(app.LightConfig) (string, error)                { return "", nil }
func (f *fakeCore) RemoveLight(string) error                                 { return nil }
func (f *fakeCore) TestLight(context.Context, string, string) error          { return nil }
func (f *fakeCore) OpenDeck() error                                          { return nil }
func (f *fakeCore) Diagnostics() string                                      { return "diag" }
func (f *fakeCore) WindowPlacement() config.Window                           { return config.Window{} }
func (f *fakeCore) SaveWindowPlacement(config.Window)                        {}
func (f *fakeCore) Logf(string, ...any)                                      {}
func (f *fakeCore) Quit()                                                    { f.record("quit") }

// clickWidget waits for a widget, then clicks its middle with real mouse
// messages through the window procedure.
func clickWidget(t *testing.T, w *Window, key string) {
	t.Helper()
	var r rect
	deadline := time.Now().Add(5 * time.Second)
	for {
		pSendMessageW.Call(w.hwnd, 0, 0, 0) // WM_NULL: the window's thread caught up
		if wd := w.byKey[key]; wd != nil {
			r = wd.r.intersect(wd.clip)
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no widget %q", key)
		}
		time.Sleep(50 * time.Millisecond)
	}
	x, y := (r.L+r.R)/2, (r.T+r.B)/2
	lp := uintptr(uint32(y)<<16 | uint32(x)&0xFFFF)
	pSendMessageW.Call(w.hwnd, wmMouseMove, 0, lp)
	pSendMessageW.Call(w.hwnd, wmLButtonDown, mkLButton, lp)
	pSendMessageW.Call(w.hwnd, wmLButtonUp, 0, lp)
}

func waitCall(t *testing.T, f *fakeCore, s string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !f.called(s) {
		if time.Now().After(deadline) {
			t.Fatalf("the window never asked for %q (got %v)", s, f.calls)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestWindowButtonsReachTheCore(t *testing.T) {
	st := baseStatus()
	st.Settings.Language = "en"
	st.Pending = []app.StatusPending{{ID: "p1", Name: "Galaxy Tab", PIN: "4821"}}
	st.Fleet.On = true
	f := &fakeCore{st: st, changed: make(chan struct{})}
	w, err := Start(Options{Core: f, Instance: "unittest"})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	clickWidget(t, w, "act.tel.on")
	waitCall(t, f, "telemetry on LIVE")
	clickWidget(t, w, "pend.allow.p1")
	waitCall(t, f, "approve p1")
	clickWidget(t, w, "conn.new")
	waitCall(t, f, "newcode")
	clickWidget(t, w, "act.hangar.open")
	waitCall(t, f, "hangar")

	// Esc puts the window away; Show brings it back.
	pSendMessageW.Call(w.hwnd, wmKeyDown, vkEscape, 0)
	if w.visible.Load() {
		t.Error("Esc didn't hide the window")
	}
	w.Show() // posted: give the window's thread a moment
	for i := 0; i < 100 && !w.visible.Load(); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if !w.visible.Load() {
		t.Error("Show didn't show the window")
	}
}
