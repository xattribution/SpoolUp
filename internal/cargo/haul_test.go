package cargo

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spoolup/internal/gamelog"
	"spoolup/internal/mockgame"
	"spoolup/internal/scfiles"
	"spoolup/internal/state"
	"spoolup/internal/store"
)

// The whole pipeline on the simulated hauling run, stepped by hand so it is
// deterministic: the mock game's frames go through the state tree into
// observations, its Game.log through the log follower into notices, as in
// the core (which does the same on its goroutines).
func TestSimulatedHaul(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "Game.log")
	sim, err := mockgame.NewSim("haul")
	if err != nil {
		t.Fatal(err)
	}
	if err := sim.SetGameLog(logPath); err != nil {
		t.Fatal(err)
	}
	var gameNow time.Time
	tree := state.NewStore(func() time.Time { return gameNow })
	st, err := store.Open(store.Options{Dir: filepath.Join(dir, "data")})
	if err != nil {
		t.Fatal(err)
	}
	r := newRig(t, st)
	e := r.e
	gl := scfiles.NewGameLog(logPath)
	gl.OnLine(func(l gamelog.Line) { e.t.logEntry(l) })

	step := 50 * time.Millisecond
	var lastObs, lastLog time.Duration
	var sawPlan *PlanView
	var sawDeathAsk bool
	for elapsed := time.Duration(0); elapsed < 140*time.Second; elapsed += step {
		sim.Step(step)
		f := sim.Frame(true)
		gameNow = time.UnixMilli(f.Header.GameTimeUnixMs)
		tree.ApplyFrame(f)
		if elapsed-lastObs >= 250*time.Millisecond {
			lastObs = elapsed
			var o Obs
			tree.Read(func(tb *state.Table) { o = ObsFrom(tb, f.Header.GameTimeUnixMs) })
			e.t.observe(o)
			e.publish(false)
		}
		if elapsed-lastLog >= 2*time.Second {
			lastLog = elapsed
			gl.Poll()
			e.publish(false)
		}
		v := e.View()
		if sawPlan == nil && v.Plan != nil && len(v.Plan.Stops) >= 3 && v.Run != nil && len(v.Run.Contracts) == 3 && len(v.Run.Lines) == 3 {
			sawPlan = v.Plan
		}
		for _, a := range v.Asks {
			if a.Kind == "aboard" {
				sawDeathAsk = true
			}
		}
	}
	gl.Poll()
	gl.Poll()
	e.t.reconcile(e.clock() + 20000)
	e.publish(true)
	v := e.View()
	if v.Run == nil {
		t.Fatal("no run")
	}
	t.Logf("journal: %s", journal(v))

	if sawPlan == nil || !sawPlan.OK {
		t.Fatal("never planned all three contracts")
	}
	if sawPlan.Stops[0].Code != "RMS" || len(sawPlan.Stops[0].Loads) != 3 {
		t.Errorf("first planned stop %+v", sawPlan.Stops[0])
	}
	byTag := map[string]ContractView{}
	for _, c := range v.Run.Contracts {
		byTag[c.Tag] = c
	}
	a, b, c := byTag["A"], byTag["B"], byTag["C"]
	if a.Title != "Kestrel Freight - Medical Haul" || a.T["title"] != "seen" || a.Giver != "Kestrel Freight" || a.Link == "" {
		t.Errorf("A (tracked): %+v", a)
	}
	if a.State != stPaid || a.Paid != 41500 || a.Short {
		t.Errorf("A paid: state %s paid %d short %v", a.State, a.Paid, a.Short)
	}
	if b.T["title"] != "logged" || b.State != stPaid || b.Paid != 25000 || !b.Short {
		t.Errorf("B short: %+v", b)
	}
	if c.State != stFailed || c.T["state"] != "logged" {
		t.Errorf("C failed: state %s tags %v", c.State, c.T)
	}
	for _, l := range v.Run.Lines {
		if l.Tag == "B" && (l.SCU != 10 || l.T["scu"] != "logged" || l.ToCode != "GHX" || l.State != lnDelivered) {
			t.Errorf("line B %+v", l)
		}
	}
	codes := []string{}
	for _, s := range v.Run.Stops {
		codes = append(codes, s.Code)
	}
	if got := strings.Join(codes, ","); !strings.HasPrefix(got, "RMS,BJP") || !strings.Contains(got, "GHX") {
		t.Errorf("stops %s", got)
	}
	if !sawDeathAsk || !strings.Contains(journal(v), "DEATH") {
		t.Error("the death with cargo aboard wasn't caught")
	}
	legs := st.List(store.KLeg)
	if len(legs) < 2 {
		t.Fatalf("leg book: %d legs", len(legs))
	}
	for _, l := range legs {
		var lg store.Leg
		l.Decode(&lg)
		if len(lg.Samples) == 0 || lg.Samples[0].S <= 0 || lg.Class != "DRAK_Cutlass_Black" {
			t.Errorf("leg %s: %+v", l.ID, lg)
		}
	}
	est, err := e.Legs("Riker Memorial Spaceport", "Baijini Point", "")
	if err != nil || est.Samples != 1 || est.Tag != "seen" {
		t.Errorf("leg estimate %+v %v", est, err)
	}

	// Export → import into a fresh data folder reproduces the run.
	var buf bytes.Buffer
	if _, err := st.Export(&buf, store.ExportOptions{Private: store.PrivateSwitches{Wallet: true, Player: true, Notes: true}}); err != nil {
		t.Fatal(err)
	}
	fresh, err := store.Open(store.Options{Dir: filepath.Join(t.TempDir(), "data")})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := fresh.Import(bytes.NewReader(buf.Bytes()), int64(buf.Len()), store.ImportOptions{})
	if err != nil || !rep.Applied {
		t.Fatalf("import %v %+v", err, rep)
	}
	for _, k := range []string{store.KRun, store.KContract, store.KLine, store.KStop, store.KPayout, store.KLeg, store.KPlace, store.KShip} {
		if a, b := st.Count(k), fresh.Count(k); a != b || a == 0 && k != store.KShip {
			t.Errorf("%s: %d here, %d imported", k, a, b)
		}
	}
	r2 := newRig(t, fresh)
	v2 := r2.e.View()
	if v2.Run == nil && len(fresh.List(store.KRun)) == 0 {
		t.Fatal("no run imported")
	}
	// The imported run reads the same (the run is still open in both).
	if v2.Run != nil {
		got := map[string]string{}
		for _, c := range v2.Run.Contracts {
			got[c.Tag] = c.State
		}
		if got["A"] != stPaid || got["B"] != stPaid || got["C"] != stFailed {
			t.Errorf("imported contracts %v", got)
		}
	}
	st.Close()
	fresh.Close()
}
