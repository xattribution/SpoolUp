package cargo

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"spoolup/internal/cargo/uex"
	"spoolup/internal/gamelog"
	"spoolup/internal/store"
)

type rig struct {
	t   *testing.T
	e   *Engine
	st  *store.Store
	at  int64
	obs Obs
}

const t0 = int64(1_798_000_000_000)

func newRig(t *testing.T, st *store.Store) *rig {
	t.Helper()
	places, err := LoadPlaces(dataFile(t, "places.json"))
	if err != nil {
		t.Fatal(err)
	}
	e, err := New(Options{Store: st, Patterns: testPatterns(t), Places: places, Ships: testShips(t),
		Now: func() time.Time { return time.UnixMilli(t0) }, Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, e: e, st: st, at: t0}
	r.obs = Obs{HasActor: true, Loco: "seat", HasUEC: true, UEC: 100_000,
		Ship: ObsShip{Present: true, Name: "Drake Cutlass Black", Class: "DRAK_Cutlass_Black", Landed: true, QState: "idle"}}
	return r
}

var (
	riker   = []string{"Stanton", "ArcCorp", "Area18", "Riker Memorial Spaceport"}
	baijini = []string{"Stanton", "ArcCorp", "Baijini Point"}
	grim    = []string{"Stanton", "Crusader", "Yela", "GrimHEX"}
	space   = []string{"Stanton", "ArcCorp"}
)

const (
	rikerID = "Stanton3_Area18_Spaceport"
	bjpID   = "Stanton3_L1_Station"
	grimID  = "Stanton2c_Asteroid_Station"
	mid1    = "0d1f6a2e-3b4c-4d5e-8f60-718293a4b5c6"
	mid2    = "9a8b7c6d-5e4f-4a3b-9c2d-1e0f2a3b4c5d"
)

// step moves time on by sec, in quarter seconds as the core would feed it.
func (r *rig) step(sec float64, mut func(o *Obs)) {
	if mut != nil {
		mut(&r.obs)
	}
	end := r.at + int64(sec*1000)
	for r.at < end {
		r.at += 250
		r.obs.At = r.at
		r.e.t.observe(r.obs)
	}
	r.e.publish(false)
}

func (r *rig) at_(path []string, id string) func(o *Obs) {
	return func(o *Obs) { o.LocPath, o.LocID = path, id }
}

func notif(msg, mid, oid string) string {
	return fmt.Sprintf(`Added notification "%s" [7] to queue. New queue size: 1, MissionId: [%s], ObjectiveId: [%s] [Team_CoreGameplayFeatures][Missions][Comms]`, msg, mid, oid)
}

func (r *rig) log(text string, backlog bool) {
	r.e.t.logEntry(gamelog.Line{At: time.UnixMilli(r.at), Level: "Notice", Tag: "SHUDEvent_OnNotification", Text: text, Backlog: backlog})
	r.e.publish(false)
}

func (r *rig) do(c Command) any {
	r.t.Helper()
	v, err := r.e.do(c)
	if err != nil {
		r.t.Fatalf("%s: %v", c.Op, err)
	}
	r.e.publish(false)
	return v
}

func (r *rig) line(tag string) LineView {
	r.t.Helper()
	for _, l := range r.e.View().Run.Lines {
		if l.Tag == tag {
			return l
		}
	}
	r.t.Fatalf("no line %s", tag)
	return LineView{}
}

func (r *rig) contract(tag string) ContractView {
	r.t.Helper()
	for _, c := range r.e.View().Run.Contracts {
		if c.Tag == tag {
			return c
		}
	}
	r.t.Fatalf("no contract %s", tag)
	return ContractView{}
}

func journal(v *View) string {
	var b []string
	for _, j := range v.Run.Journal {
		b = append(b, j.Text)
	}
	return strings.Join(b, " | ")
}

func TestEngineHaulingRun(t *testing.T) {
	st, _ := store.Open(store.Options{})
	r := newRig(t, st)
	r.step(4, r.at_(riker, rikerID))
	v := r.e.View()
	if v.Run != nil || v.Fleet.Live == "" || len(v.Fleet.Ships) != 1 || v.Fleet.Ships[0].Cap != 46 || v.Fleet.Ships[0].CapTag != "est" {
		t.Fatalf("before any contract: run %v fleet %+v", v.Run, v.Fleet)
	}

	// Two contracts accepted at the spaceport (Game.log), one tracked.
	r.log(notif("Contract Accepted: Kestrel Freight - Medical Haul", mid1, ""), false)
	r.log(notif("New Objective: Deliver 0/32 SCU of Medical Supplies to Baijini Point", mid1, "dropoff_"+mid1+"_0_0"), false)
	r.step(1, nil)
	r.log(notif("Contract Accepted: Ardent Supply - Scrap Run", mid2, ""), false)
	r.log(notif("New Objective: Deliver 0/12 SCU of Scrap to GrimHEX", mid2, "dropoff_"+mid2+"_0_0"), false)
	r.step(1, func(o *Obs) {
		o.Contract = &ObsContract{ID: "KestrelFreight_Haul_Local", Rev: 1, Title: "Kestrel Freight - Medical Haul", Giver: "Kestrel Freight",
			Obj: "Deliver 0/32 SCU of Medical Supplies to Baijini Point", Total: 1, Ends: r.at + 45*60000}
	})
	v = r.e.View()
	if v.Run == nil || len(v.Run.Contracts) != 2 {
		t.Fatalf("run %+v", v.Run)
	}
	a, b := r.contract("A"), r.contract("B")
	if a.Link != "time" || a.Conf < 80 || a.T["title"] != "seen" || a.T["due"] != "seen" || a.Giver != "Kestrel Freight" {
		t.Errorf("A linked to telemetry: %+v", a)
	}
	if b.T["title"] != "logged" || b.T["due"] != "unknown" {
		t.Errorf("B from the log only: %+v", b.T)
	}
	la := r.line("A")
	if la.SCU != 32 || la.T["scu"] != "seen" || la.T["to"] != "seen" || la.ToCode != "BJP" || la.From != rikerID || la.T["from"] != "est" || la.State != lnWaiting {
		t.Errorf("line A %+v", la)
	}
	p := v.Plan
	if p == nil || !p.OK || len(p.Stops) != 3 || p.Stops[0].Place != rikerID || len(p.Stops[0].Loads) != 2 {
		t.Fatalf("plan %+v", p)
	}
	// LIFO: whichever is dropped second goes in first.
	if p.Stops[0].Loads[0] != p.Stops[2].Drops[0] {
		t.Errorf("stow order %v, drops %v then %v", p.Stops[0].Loads, p.Stops[1].Drops, p.Stops[2].Drops)
	}
	if v.Leaves["plan"] == nil || v.Leaves["lines"] == nil || v.Messages["cargo.run"] == nil {
		t.Fatal("leaves and messages")
	}
	if v.Now.Phase != "load" {
		t.Errorf("phase %q at the pickup", v.Now.Phase)
	}

	// Offer checks against the plan.
	big, _ := r.e.CheckOffer(Offer{Cargo: "Steel", SCU: 60, From: "Area18", To: "GrimHEX", Pay: 90000})
	if big.Verdict != "PASS" || !strings.Contains(big.Held, "TOO BIG") {
		t.Errorf("too big: %+v", big)
	}
	small, _ := r.e.CheckOffer(Offer{Cargo: "Wire", SCU: 2, From: "Riker Memorial Spaceport", To: "Baijini Point", Pay: 30000})
	if small.Verdict != "TAKE" || small.DPerHour <= 0 {
		t.Errorf("small: %+v", small)
	}
	r.do(Command{Op: "pref", Kind: "giver", Key: "Ardent Supply", Level: Never})
	if p := r.e.View().Plan; len(p.Held) == 0 {
		// the giver isn't known for B (log titles carry no giver): NEVER on a place instead
		r.do(Command{Op: "pref", Kind: "giver", Key: "Ardent Supply", Level: ""})
		r.do(Command{Op: "pref", Kind: "place", Key: "GrimHEX", Level: Never})
		p = r.e.View().Plan
		if len(p.Held) != 1 || p.Held[0].Tag != "B" || !strings.HasPrefix(p.Held[0].Why, "NEVER") {
			t.Fatalf("held %+v", p.Held)
		}
		r.do(Command{Op: "pref", Kind: "place", Key: "GrimHEX", Level: ""})
	}

	// Lift off: the spaceport is left, the pickups count as loaded (EST) and
	// the player is asked.
	r.step(5, func(o *Obs) { o.Ship.Landed = false; o.LocPath, o.LocID = space, "Stanton3" })
	if la := r.line("A"); la.State != lnAboard || la.T["state"] != "est" {
		t.Fatalf("after leaving: %+v", la)
	}
	v = r.e.View()
	if len(v.Asks) != 1 || v.Asks[0].Kind != "loaded" || v.Asks[0].Text != "A,B LOADED?" {
		t.Fatalf("asks %+v", v.Asks)
	}
	r.do(Command{Op: "answer", Ask: v.Asks[0].ID, Option: "yes"})
	if la := r.line("A"); la.T["state"] != "told" {
		t.Errorf("answered: %+v", la.T)
	}

	// Quantum to Baijini Point.
	r.step(2, func(o *Obs) { o.Ship.QState, o.Ship.QDest = "align", "Baijini Point" })
	r.step(1, func(o *Obs) {
		o.Ship.QState, o.Ship.QETA, o.Ship.HasETA, o.Ship.QDist, o.Ship.HasDist = "travel", 18, true, 2.95e8, true
	})
	if r.e.View().Now.Phase != "route" {
		t.Errorf("phase in quantum %q", r.e.View().Now.Phase)
	}
	for i := 0; i < 17; i++ {
		r.step(1, func(o *Obs) { o.Ship.QETA -= 1; o.Ship.QDist *= 0.8 })
	}
	r.step(1, func(o *Obs) {
		o.Ship.QState, o.Ship.HasETA, o.Ship.HasDist = "cool", false, false
		o.LocPath, o.LocID = baijini, bjpID
	})
	r.step(30, func(o *Obs) { o.Ship.Landed = true })
	v = r.e.View()
	if len(v.Run.Stops) < 2 || v.Run.Stops[len(v.Run.Stops)-1].Code != "BJP" {
		t.Fatalf("stops %+v", v.Run.Stops)
	}
	leg, ok := st.Get(store.KLeg, legKey(rikerID, bjpID, "DRAK_Cutlass_Black"))
	if !ok {
		t.Fatalf("no leg learned; journal: %s", journal(v))
	}
	var lg store.Leg
	leg.Decode(&lg)
	if len(lg.Samples) != 1 || lg.Samples[0].S < 20 || lg.Samples[0].S > 40 || lg.QTDist != 2.95e8 {
		t.Errorf("leg %+v", lg)
	}
	if v.Plan.Stops[0].Code != "BJP" || v.Now.Phase != "drop" {
		t.Errorf("next stop %+v phase %s", v.Plan.Stops[0], v.Now.Phase)
	}

	// Delivered, completed, paid in full.
	r.log(notif("Objective Complete: Deliver 32/32 SCU of Medical Supplies to Baijini Point\n: ", mid1, "dropoff_"+mid1+"_0_0"), false)
	r.log(notif("Contract Complete: Kestrel Freight - Medical Haul", mid1, ""), false)
	r.step(0.25, nil)
	r.log(notif("Awarded 41,500 aUEC", "00000000-0000-0000-0000-000000000000", ""), false)
	r.step(1, func(o *Obs) { o.UEC += 41_500 })
	r.step(10, nil)
	a = r.contract("A")
	if a.State != stPaid || a.Paid != 41500 || a.Short || a.T["pay"] != "logged" {
		t.Fatalf("A paid: %+v journal %s", a, journal(r.e.View()))
	}
	if la := r.line("A"); la.State != lnDelivered || la.T["state"] != "logged" || la.Moved != 32 {
		t.Errorf("A delivered: %+v", la)
	}

	// On to GrimHEX; a death on the way with B aboard.
	r.step(5, func(o *Obs) { o.Ship.Landed = false; o.LocPath, o.LocID = space, "Stanton3" })
	r.step(1, func(o *Obs) { o.Dead = true; o.Ship = ObsShip{} })
	v = r.e.View()
	if v.Run.State != "recovery" || len(v.Asks) == 0 || v.Asks[0].Kind != "aboard" || r.line("B").Risk != "lost" {
		t.Fatalf("after death: state %s asks %+v", v.Run.State, v.Asks)
	}
	rec, err := r.e.Recover(Assume{})
	if err != nil || len(rec) < 2 || rec[1].ID != "lost" || len(rec[1].Dropped) != 1 {
		t.Fatalf("recovery %+v %v", rec, err)
	}
	r.do(Command{Op: "answer", Ask: v.Asks[0].ID, Option: "yes"})
	if r.e.View().Run.State != "open" || r.line("B").Risk != "" {
		t.Error("answered yes: still aboard")
	}
	r.step(5, func(o *Obs) {
		o.Dead = false
		o.Ship = ObsShip{Present: true, Name: "Drake Cutlass Black", Class: "DRAK_Cutlass_Black", Landed: true, QState: "idle"}
		o.LocPath, o.LocID = grim, grimID
	})
	r.log(notif("Contract Complete: Ardent Supply - Scrap Run", mid2, ""), false)
	r.log(notif("Awarded 30,000 aUEC", "00000000-0000-0000-0000-000000000000", ""), false)
	r.step(1, func(o *Obs) { o.UEC += 25_000 })
	r.step(10, nil)
	b = r.contract("B")
	if b.State != stPaid || !b.Short || b.Paid != 25000 {
		t.Fatalf("B short: %+v", b)
	}
	if j := journal(r.e.View()); !strings.Contains(j, "SHORT B 25000/30000") || !strings.Contains(j, "PAID A 41500") {
		t.Errorf("journal: %s", j)
	}
	if r.e.View().Run.Earned != 66500 {
		t.Errorf("earned %d", r.e.View().Run.Earned)
	}

	// A restart: the run comes back, and the same log read again adds nothing.
	r2 := newRig(t, st)
	r2.at = r.at
	if v := r2.e.View(); v.Run == nil || len(v.Run.Contracts) != 2 {
		t.Fatalf("resumed: %+v", v.Run)
	}
	r2.at = t0 + 2000
	r2.log(notif("Contract Accepted: Kestrel Freight - Medical Haul", mid1, ""), true)
	if n := len(r2.e.View().Run.Contracts); n != 2 {
		t.Fatalf("the log read again made %d contracts", n)
	}
	r2.do(Command{Op: "run", Do: "end"})
	if r2.e.View().Run != nil {
		t.Error("run still open")
	}
}

func TestEngineCommands(t *testing.T) {
	st, _ := store.Open(store.Options{})
	r := newRig(t, st)
	r.step(4, r.at_(riker, rikerID))
	res := r.do(Command{Op: "line", Do: "add", Offer: &Offer{Giver: "Hollis", Cargo: "Agricium", SCU: 20, From: "Area18", To: "Baijini Point", Pay: 12000, DueMin: 30}})
	if res == nil || r.e.View().Run == nil {
		t.Fatal("manual contract")
	}
	la := r.line("A")
	if la.T["scu"] != "told" || la.T["from"] != "told" || la.ToCode != "BJP" {
		t.Errorf("told line %+v", la)
	}
	r.do(Command{Op: "tell", Line: "A", Field: "scu", Value: json.RawMessage("18")})
	if r.line("A").SCU != 18 {
		t.Error("tell scu")
	}
	// A SEEN value that disagrees with a TOLD one asks; it doesn't overwrite.
	r.e.t.set(store.KLine, la.ID, "scu", 20, store.Seen, "telemetry", r.at)
	r.e.publish(false)
	v := r.e.View()
	if r.line("A").SCU != 18 || len(v.Asks) != 1 || v.Asks[0].Kind != "conflict" {
		t.Fatalf("conflict: %+v %+v", r.line("A"), v.Asks)
	}
	r.do(Command{Op: "answer", Ask: v.Asks[0].ID, Option: "take"})
	if r.line("A").SCU != 20 {
		t.Error("took the game's value")
	}
	out := r.do(Command{Op: "offer", Offer: &Offer{Cargo: "Wire", SCU: 4, From: "Area18", To: "Baijini Point", Pay: 20000}})
	prop := out.(map[string]any)["proposal"].(string)
	if r.e.View().Offer == nil || r.e.View().Leaves["offer"] == nil {
		t.Fatal("offer result not in the view")
	}
	r.do(Command{Op: "keep", Proposal: prop})
	if n := len(r.e.View().Run.Contracts); n != 2 {
		t.Fatalf("kept offer: %d contracts", n)
	}
	r.do(Command{Op: "fleet", Do: "import", Format: "paste", Text: "C2 Hercules \"Big Sky\"\nHull A"})
	r.do(Command{Op: "fleet", Do: "import", Format: "paste", Text: "C2 Hercules \"Big Sky\"\nHull A"})
	if n := len(r.e.View().Fleet.Ships); n != 3 {
		t.Errorf("fleet after importing twice: %d ships", n)
	}
	r.do(Command{Op: "tick", Stop: "A18"})
	if r.line("A").State != lnAboard || r.line("A").T["state"] != "told" {
		t.Errorf("tick: %+v", r.line("A"))
	}
	if _, err := r.e.do(Command{Op: "press"}); err == nil {
		t.Error("an unknown op was accepted")
	}
	// The assistant's proposals wait for KEEP.
	order := []string{}
	for _, s := range r.e.View().Plan.Stops {
		order = append(order, s.Drops...)
	}
	score, pin, err := r.e.EvaluateOrder(order)
	if err != nil || score == nil || len(pin) == 0 {
		t.Fatalf("evaluate order %v %v", score, err)
	}
	id, err := r.e.Propose("plan", "drop order "+strings.Join(order, ","), pin)
	if err != nil {
		t.Fatal(err)
	}
	r.e.do(Command{Op: "refresh"})
	r.e.publish(false)
	if len(r.e.View().Proposals) != 1 {
		t.Fatal("proposal not listed")
	}
	r.do(Command{Op: "keep", Proposal: id})
	if s := r.e.View().Plan.Solver; s != "pinned" {
		t.Errorf("kept plan solver %q", s)
	}
}

type fakeUEX struct{}

func (fakeUEX) Vehicles(context.Context) ([]uex.Vehicle, error) {
	return []uex.Vehicle{{Name: "Hull A", NameFull: "MISC Hull A", SCU: 64}, {Name: "Unheard-of Hauler", NameFull: "Grey's Unheard-of Hauler", SCU: 90}}, nil
}
func (fakeUEX) Terminals(context.Context) ([]uex.Terminal, error) {
	return []uex.Terminal{{Name: "Admin - Kestrel Point", Station: "Kestrel Point", Code: "KPT", System: "Stanton", Planet: "Hurston"},
		{Name: "Admin - Baijini", Station: "Baijini Point", Code: "XXX"}}, nil
}
func (fakeUEX) Prices(context.Context) ([]uex.Price, error) { return nil, nil }

func TestCommunityFillsGapsOnly(t *testing.T) {
	st, _ := store.Open(store.Options{})
	r := newRig(t, st)
	r.do(Command{Op: "fleet", Do: "import", Format: "paste", Text: "Unheard-of Hauler\nHull A"})
	cap := 40
	var hullA string
	for _, s := range r.e.View().Fleet.Ships {
		if s.Name == "Hull A" {
			hullA = s.ID
		}
	}
	r.do(Command{Op: "fleet", Do: "cap", Ship: hullA, Cap: &cap}) // TOLD: stays
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go r.e.Run(ctx)
	if err := r.e.RefreshCommunity(ctx, fakeUEX{}); err != nil {
		t.Fatal(err)
	}
	for _, s := range r.e.View().Fleet.Ships {
		switch s.Name {
		case "Hull A":
			if s.Cap != 40 || s.CapTag != "told" {
				t.Errorf("a told capacity was replaced: %+v", s)
			}
		case "Unheard-of Hauler":
			if s.Cap != 90 || s.CapTag != "logged" {
				t.Errorf("unknown capacity not filled: %+v", s)
			}
		}
	}
	if p, ok := st.Get(store.KPlace, NameKey("Kestrel Point")); !ok || p.Str("code") != "KPT" || p.TagOf("name") != store.Logged {
		t.Errorf("place from UEX: %+v", p)
	}
	if _, ok := st.Get(store.KPlace, NameKey("Baijini Point")); ok {
		t.Error("a place already known (built-in) was added again")
	}
}

// The engine on its goroutine: inputs never block, the view updates.
func TestEngineRunLoop(t *testing.T) {
	st, _ := store.Open(store.Options{})
	r := newRig(t, st)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { r.e.Run(ctx); close(done) }()
	for i := 0; i < 5000; i++ {
		r.e.Log(gamelog.Line{Tag: "Other", Text: "noise"}) // never blocks, drops when full
	}
	r.e.Observe(Obs{At: t0, HasActor: true, LocPath: riker, LocID: rikerID})
	if _, err := r.e.Do(ctx, Command{Op: "run", Do: "start"}); err != nil {
		t.Fatal(err)
	}
	if r.e.View().Run == nil {
		t.Fatal("run not in the view")
	}
	cancel()
	<-done
}
