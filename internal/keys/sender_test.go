package keys

import (
	"errors"
	"reflect"
	"testing"
)

func checkLog(t *testing.T, r *Recorder, want ...string) {
	t.Helper()
	got := r.Log()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("key events\n got %v\nwant %v", got, want)
	}
}

func TestRecorderSharedModifier(t *testing.T) {
	r := NewRecorder()
	if err := r.Down(MustParseCombo("lalt+n")); err != nil {
		t.Fatal(err)
	}
	if err := r.Down(MustParseCombo("lalt+m")); err != nil {
		t.Fatal(err)
	}
	// The second press finds LAlt down already and only presses M.
	checkLog(t, r, "+lalt", "+n", "+m")
	ev := r.Events()
	if ev[0].Batch != ev[1].Batch || ev[1].Batch == ev[2].Batch {
		t.Errorf("a combo should go down in one batch: %+v", ev)
	}
	if ev[0].Scan != 0x38 || ev[0].Ext {
		t.Errorf("lalt event = %+v", ev[0])
	}
	if got := r.Held(); !reflect.DeepEqual(got, []string{"lalt", "n", "m"}) {
		t.Errorf("Held = %v", got)
	}
	// Letting go of the first keeps LAlt down for the second.
	if err := r.Up(MustParseCombo("lalt+n")); err != nil {
		t.Fatal(err)
	}
	checkLog(t, r, "+lalt", "+n", "+m", "-n")
	if err := r.Up(MustParseCombo("lalt+m")); err != nil {
		t.Fatal(err)
	}
	checkLog(t, r, "+lalt", "+n", "+m", "-n", "-m", "-lalt")
	if len(r.Held()) != 0 {
		t.Errorf("Held = %v", r.Held())
	}
	// Releasing what isn't held does nothing.
	if err := r.Up(MustParseCombo("lalt+m")); err != nil {
		t.Fatal(err)
	}
	checkLog(t, r, "+lalt", "+n", "+m", "-n", "-m", "-lalt")
}

func TestRecorderSameComboTwice(t *testing.T) {
	r := NewRecorder()
	c := MustParseCombo("n")
	_ = r.Down(c)
	_ = r.Down(c)
	_ = r.Up(c)
	checkLog(t, r, "+n")
	_ = r.Up(c)
	checkLog(t, r, "+n", "-n")
}

func TestRecorderReleaseAllOrder(t *testing.T) {
	r := NewRecorder()
	_ = r.Down(MustParseCombo("lctrl+a"))
	_ = r.Down(MustParseCombo("ralt+np_8"))
	_ = r.Down(MustParseCombo("lctrl+b"))
	r.Reset()
	r.ReleaseAll()
	// Every non-modifier before any modifier, newest first.
	checkLog(t, r, "-b", "-np_8", "-a", "-ralt", "-lctrl")
	if len(r.Held()) != 0 {
		t.Errorf("Held after ReleaseAll = %v", r.Held())
	}
	r.ReleaseAll() // twice is fine
	checkLog(t, r, "-b", "-np_8", "-a", "-ralt", "-lctrl")
	// Counts were reset: a press after ReleaseAll goes down again.
	_ = r.Down(MustParseCombo("lctrl+a"))
	checkLog(t, r, "-b", "-np_8", "-a", "-ralt", "-lctrl", "+lctrl", "+a")
}

var errRefused = errors.New("refused")

func TestRecorderPartialDown(t *testing.T) {
	r := NewRecorder()
	// Windows takes the modifier but not the key: the modifier comes straight back up and
	// nothing counts as held.
	r.Fail = func(events []KeyEvent) (int, error) {
		if len(events) == 2 {
			return 1, errRefused
		}
		return len(events), nil
	}
	if err := r.Down(MustParseCombo("lalt+n")); !errors.Is(err, errRefused) {
		t.Fatalf("Down = %v", err)
	}
	checkLog(t, r, "+lalt", "-lalt")
	if len(r.Held()) != 0 {
		t.Fatalf("Held = %v", r.Held())
	}
	// A key another press holds keeps its count when a later press fails.
	r.Fail = nil
	_ = r.Down(MustParseCombo("lalt+m"))
	r.Fail = func([]KeyEvent) (int, error) { return 0, errRefused }
	if err := r.Down(MustParseCombo("lalt+n")); err == nil {
		t.Fatal("Down should fail")
	}
	r.Fail = nil
	_ = r.Up(MustParseCombo("lalt+m"))
	checkLog(t, r, "+lalt", "-lalt", "+lalt", "+m", "-m", "-lalt")
}

func TestRecorderShortSendWithoutError(t *testing.T) {
	r := NewRecorder()
	r.Fail = func([]KeyEvent) (int, error) { return 0, nil }
	if err := r.Down(MustParseCombo("n")); err == nil {
		t.Fatal("a send that got nothing through must be an error")
	}
	if len(r.Held()) != 0 {
		t.Fatalf("Held = %v", r.Held())
	}
}

func TestRecorderStuckKeyRetried(t *testing.T) {
	r := NewRecorder()
	_ = r.Down(MustParseCombo("lalt+n"))
	r.Fail = func([]KeyEvent) (int, error) { return 0, errRefused }
	if err := r.Up(MustParseCombo("lalt+n")); err == nil {
		t.Fatal("Up should report the failure")
	}
	// Still listed, so the key isn't forgotten while it may be down.
	if got := HeldSorted(r); !reflect.DeepEqual(got, []string{"lalt", "n"}) {
		t.Fatalf("Held = %v", got)
	}
	r.Fail = nil
	r.ReleaseAll()
	checkLog(t, r, "+lalt", "+n", "-n", "-lalt")
	if len(r.Held()) != 0 {
		t.Fatalf("Held = %v", r.Held())
	}
}

func TestRecorderOnEvents(t *testing.T) {
	r := NewRecorder()
	var got [][]Event
	r.OnEvents = func(b []Event) { got = append(got, b) }
	_ = r.Down(MustParseCombo("lalt+n"))
	_ = r.Up(MustParseCombo("lalt+n"))
	if len(got) != 2 || len(got[0]) != 2 || got[1][0].String() != "-n" {
		t.Fatalf("OnEvents batches = %v", got)
	}
}
