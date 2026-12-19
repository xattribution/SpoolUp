package cargo

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"spoolup/internal/gamelog"
	"spoolup/internal/store"
)

// Inference rules, each with the evidence it gives (docs/CARGO.md lists
// them with example lines):
//
//	Contract Accepted (log)        new contract: title, MissionId LOGGED; pickup EST = where it was accepted
//	tracked contract (telemetry)   linked by MissionId-less matching (definition id, title, time);
//	                               title, giver, due, progress SEEN; objective parsed SEEN
//	New Objective (log)            the line's cargo, SCU, drop LOGGED
//	Objective Complete (log)       the line delivered (or loaded, for a pickup) LOGGED
//	Contract Complete (log)        contract complete LOGGED; opens an 8 s payout window
//	Awarded N aUEC (log)           the reward LOGGED (matched to the completion in the window)
//	balance up within the window   payout SEEN; SHORT when > 2 % under the promised pay
//	arrive / depart                location stable 3 s (not in quantum) at a stop place; a stop is a
//	                               place of an open line, or anywhere the ship landed or the player walked
//	depart with a pickup open      lines loaded EST, and one question: "A LOADED?"
//	depart P → arrive Q            a leg sample (P, Q, ship class): seconds, quantum distance
//	quantum ends early far out     "INTERDICTED?" (speculative: an exit with ETA > 20 s and > 1 Gm left)
//	death with cargo aboard        lines at risk EST, run in recovery, "CARGO ABOARD?"
//	Contract Failed (log)          contract and its open lines failed LOGGED

const (
	settleMs     = 3000 // a location counts after this long
	payWindowMs  = 8000 // a balance change this close to a completion is its payout
	shortRatio   = 0.98 // paid less than this share of the promise: SHORT
	deltaKeepMs  = 10000
	qtExitETA    = 20.0
	qtExitDist   = 1e9
	maxJournal   = 200
	acceptLinkMs = 120000 // a log accept and a tracked contract this close in time are one
)

// Line and contract states.
const (
	stOpen      = "open"
	stComplete  = "complete"
	stPaid      = "paid"
	stFailed    = "failed"
	stAbandoned = "abandoned"

	lnWaiting   = "waiting"
	lnAboard    = "aboard"
	lnDelivered = "delivered"
	lnLost      = "lost"
	lnWithdrawn = "withdrawn"
	lnFailed    = "failed"
)

type pendingComplete struct {
	contract string
	at       int64
	done     bool
}

type pendingAmount struct {
	amount  int64
	balance int64
	at      int64
	used    bool
}

type tracker struct {
	e *Engine

	run       string
	contracts []string            // this run's contracts, oldest first
	lines     map[string][]string // contract → its lines
	byMID     map[string]string
	tracked   string // the contract telemetry tracks
	trackSig  string

	lastAt   int64
	lastWall time.Time

	actor, dead bool

	loc, cand     string
	locPath       []string
	candPath      []string
	candSince     int64
	stopAt        string // the place of the current stop, "" between stops
	stopID        string
	stopN         int
	leaving       int64 // when the location stopped holding the stop place
	departFrom    string
	departAt      int64
	departClass   string
	landed        bool
	onFoot        bool
	lastStopPlace string

	qState    string
	qDest     string
	qMaxDist  float64
	qLastETA  float64
	qLastDist float64

	shipClass, shipName string

	uec      int64
	haveUEC  bool
	complete []pendingComplete
	settled  []pendingComplete // recently settled: a late reward line still counts
	deltas   []pendingAmount
	awards   []pendingAmount

	asks  []Ask
	askN  int
	offer *OfferResult

	cursorAt  int64
	cursorN   int
	sameAt    int64
	sameN     int
	stowCount int
	pinned    []PinEvent
}

func (t *tracker) init(e *Engine) {
	t.e = e
	t.lines = map[string][]string{}
	t.byMID = map[string]string{}
	st := e.st
	if m, ok := st.Get(store.KMeta, "cargo"); ok {
		t.cursorAt, t.cursorN = int64(m.Num("logAt")), int(m.Num("logN"))
		t.stowCount = int(m.Num("stow"))
	}
	t.loadRun()
}

// loadRun reads the newest open run and its contracts, lines and stops from
// the store (at start, and after an import changed the store).
func (t *tracker) loadRun() {
	st := t.e.st
	t.run, t.contracts, t.lines, t.byMID, t.stopN = "", nil, map[string][]string{}, map[string]string{}, 0
	// Resume the newest open run.
	var runs []store.Entity
	st.Each(store.KRun, func(en *store.Entity) bool {
		if s := en.Str("state"); s == "open" || s == "recovery" {
			runs = append(runs, en.Clone())
		}
		return true
	})
	if len(runs) > 0 {
		t.run = runs[len(runs)-1].ID
	}
	if t.run == "" {
		return
	}
	st.Each(store.KContract, func(en *store.Entity) bool {
		if en.Str("run") == t.run {
			t.contracts = append(t.contracts, en.ID)
			if mid := en.Str("mid"); mid != "" {
				t.byMID[mid] = en.ID
			}
		}
		return true
	})
	in := map[string]bool{}
	for _, c := range t.contracts {
		in[c] = true
	}
	st.Each(store.KLine, func(en *store.Entity) bool {
		if c := en.Str("contract"); in[c] {
			t.lines[c] = append(t.lines[c], en.ID)
		}
		return true
	})
	st.Each(store.KStop, func(en *store.Entity) bool {
		if en.Str("run") == t.run {
			t.stopN = max(t.stopN, int(en.Num("n")))
		}
		return true
	})
}

// clock is the game time now.
func (t *tracker) clock() int64 {
	if t.lastAt == 0 {
		return t.e.o.Now().UnixMilli()
	}
	return t.lastAt + time.Since(t.lastWall).Milliseconds()
}

func (t *tracker) at(v int64) int64 {
	if v > 0 {
		return v
	}
	return t.clock()
}

// ---------- store helpers ----------

// set writes a field when the evidence rules let it. TOLD against SEEN
// raises a question instead.
func (t *tracker) set(kind, id, field string, v any, tag store.Tag, src string, at int64) bool {
	nv := ev(v, tag, src, at)
	cur, ok := t.e.st.Get(kind, id)
	var f store.Field
	has := false
	if ok {
		f, has = cur.F[field]
	}
	d := Decide(f, has, nv)
	if d.Ask {
		t.askConflict(kind, id, field, f, nv)
		return false
	}
	if !d.Take {
		return false
	}
	if has && f.Same(nv) && f.T == nv.T {
		return false
	}
	if err := t.e.st.Apply(store.Event{K: kind, ID: id, Op: store.OpSet, F: field, Val: nv.V, T: tag, Src: src, At: at}); err != nil {
		t.e.o.Logf("cargo: %v", err)
		return false
	}
	t.e.dirty.view = true
	if kind == store.KLine || kind == store.KContract || kind == store.KShip || kind == store.KPref {
		t.e.dirty.plan = true
	}
	return true
}

// force writes a field whatever was there (the player's own command, a
// state change the game made final).
func (t *tracker) force(kind, id, field string, v any, tag store.Tag, src string, at int64) {
	b, _ := json.Marshal(v)
	if err := t.e.st.Apply(store.Event{K: kind, ID: id, Op: store.OpSet, F: field, Val: b, T: tag, Src: src, At: at}); err != nil {
		t.e.o.Logf("cargo: %v", err)
		return
	}
	t.e.dirty.view, t.e.dirty.plan = true, true
}

func (t *tracker) entity(kind, id string) (store.Entity, bool) { return t.e.st.Get(kind, id) }

func (t *tracker) contract(id string) (store.Contract, store.Entity, bool) {
	en, ok := t.e.st.Get(store.KContract, id)
	var c store.Contract
	if ok {
		_ = en.Decode(&c)
	}
	return c, en, ok
}

func (t *tracker) line(id string) (store.Line, store.Entity, bool) {
	en, ok := t.e.st.Get(store.KLine, id)
	var l store.Line
	if ok {
		_ = en.Decode(&l)
	}
	return l, en, ok
}

func (t *tracker) journal(at int64, text string) {
	if t.run == "" {
		return
	}
	b, _ := json.Marshal(map[string]any{"at": at, "text": text})
	_ = t.e.st.Apply(store.Event{K: store.KRun, ID: t.run, Op: store.OpAppend, F: "journal", Val: b, T: store.Est, Src: "cargo", At: at})
	t.e.dirty.view = true
}

func (t *tracker) saveCursor() {
	_ = t.e.st.Add(store.KMeta, "cargo", map[string]any{"logAt": t.cursorAt, "logN": t.cursorN, "stow": t.stowCount}, store.Est, "cargo", t.clock())
}

// ---------- runs ----------

func (t *tracker) startRun(at int64, src string) string {
	if t.run != "" {
		return t.run
	}
	id := store.NewID(time.UnixMilli(at))
	f := map[string]any{"state": "open", "started": at}
	ship := t.e.selectedShip()
	if ship.id != "" {
		f["ship"], f["class"], f["cap"] = ship.id, ship.class, ship.cap
	}
	if t.e.o.Wallet() && t.haveUEC {
		f["uecStart"] = t.uec
	}
	_ = t.e.st.Add(store.KRun, id, f, store.Est, src, at)
	t.run, t.contracts, t.lines, t.byMID, t.stopN = id, nil, map[string][]string{}, map[string]string{}, 0
	t.pinned = nil
	t.e.dirty = dirt{plan: true, view: true, now: true}
	t.journal(at, "RUN START")
	// Started at a stop (the usual case: a contract accepted at a terminal):
	// that stop is the run's first.
	if t.stopAt != "" {
		t.stopN++
		t.stopID = store.NewID(time.UnixMilli(at))
		_ = t.e.st.Add(store.KStop, t.stopID, map[string]any{"run": id, "place": t.stopAt, "n": t.stopN, "arrive": at}, store.Seen, "telemetry", at)
	}
	return id
}

func (t *tracker) endRun(at int64, src string) {
	if t.run == "" {
		return
	}
	var earned int64
	t.e.st.Each(store.KPayout, func(en *store.Entity) bool {
		if c := en.Str("contract"); c != "" && t.inRun(c) {
			earned += int64(en.Num("amount"))
		}
		return true
	})
	f := map[string]any{"state": "ended", "ended": at, "earned": earned}
	if t.e.o.Wallet() && t.haveUEC {
		f["uecEnd"] = t.uec
	}
	t.journal(at, "RUN END")
	_ = t.e.st.Add(store.KRun, t.run, f, store.Est, src, at)
	t.run, t.contracts, t.lines, t.byMID = "", nil, map[string][]string{}, map[string]string{}
	t.tracked, t.trackSig, t.asks, t.pinned = "", "", nil, nil
	t.e.dirty = dirt{plan: true, view: true, now: true}
}

func (t *tracker) inRun(contract string) bool {
	for _, c := range t.contracts {
		if c == contract {
			return true
		}
	}
	return false
}

// tagFor is the next free line letter in the run: A…Z, then AA, AB…
func (t *tracker) tagFor() string {
	used := map[string]bool{}
	for _, c := range t.contracts {
		if en, ok := t.entity(store.KContract, c); ok {
			used[en.Str("tag")] = true
		}
	}
	for n := 0; ; n++ {
		s := ""
		for k := n; ; k = k/26 - 1 {
			s = string(rune('A'+k%26)) + s
			if k < 26 {
				break
			}
		}
		if !used[s] {
			return s
		}
	}
}

// newContract opens a contract in the run (starting one if needed).
func (t *tracker) newContract(at int64, fields map[string]any, tag store.Tag, src string) string {
	t.startRun(at, src)
	id := store.NewID(time.UnixMilli(at))
	fields["tag"], fields["state"], fields["run"], fields["accept"] = t.tagFor(), stOpen, t.run, at
	_ = t.e.st.Add(store.KContract, id, fields, tag, src, at)
	// The pickup is where it was accepted until something says otherwise (EST).
	if place := t.here(); place != "" {
		t.set(store.KContract, id, "acceptPlace", place, store.Est, "accept", at)
	}
	t.contracts = append(t.contracts, id)
	if mid, ok := fields["mid"].(string); ok && mid != "" {
		t.byMID[mid] = id
	}
	t.e.dirty.plan, t.e.dirty.view = true, true
	t.journal(at, "ACCEPT "+fields["tag"].(string))
	return id
}

// here is the place the player is at: the current stop, else the location.
func (t *tracker) here() string {
	if t.stopAt != "" {
		return t.stopAt
	}
	if t.loc != "" {
		return t.loc
	}
	return t.cand // not settled yet, but the best there is
}

// ---------- telemetry ----------

func (t *tracker) observe(o Obs) {
	if o.At > 0 {
		t.lastAt, t.lastWall = o.At, time.Now()
	}
	at := t.at(o.At)
	if !o.HasActor {
		if t.actor && t.run != "" {
			t.journal(at, "TELEMETRY LOST")
		}
		t.actor = false
		return
	}
	if !t.actor && t.run != "" && t.lastAt != 0 {
		t.journal(at, "TELEMETRY BACK")
	}
	t.actor = true

	if o.Dead && !t.dead {
		t.onDeath(at)
	}
	t.dead = o.Dead
	t.onFoot = o.Loco == "foot" || o.Loco == "eva"
	if o.Ship.Present {
		t.landed = o.Ship.Landed
		if o.Ship.Class != t.shipClass || o.Ship.Name != t.shipName {
			t.shipClass, t.shipName = o.Ship.Class, o.Ship.Name
			t.e.onLiveShip(o.Ship, at)
		}
	}
	if t.e.o.Wallet() && o.HasUEC {
		if t.haveUEC && o.UEC != t.uec {
			if d := o.UEC - t.uec; d > 0 {
				t.deltas = append(t.deltas, pendingAmount{amount: d, balance: o.UEC, at: at})
			}
		}
		t.uec, t.haveUEC = o.UEC, true
	}
	t.quantum(o, at)
	t.location(o, at)
	if o.Contract != nil {
		c := o.Contract
		sig := fmt.Sprint(c.ID, c.Rev, c.Title, c.Giver, c.Obj, c.Done, c.Total, c.Ends)
		if sig != t.trackSig {
			t.trackSig = sig
			t.onTracked(c, at)
		}
	} else if t.trackSig != "" {
		t.trackSig, t.tracked = "", ""
	}
	t.reconcile(at)
}

func (t *tracker) quantum(o Obs, at int64) {
	q := o.Ship.QState
	if !o.Ship.Present {
		q = ""
	}
	was := t.qState
	t.qState, t.qDest = q, o.Ship.QDest
	if q == "travel" {
		if o.Ship.HasDist {
			t.qLastDist = o.Ship.QDist
			t.qMaxDist = math.Max(t.qMaxDist, o.Ship.QDist)
		}
		if o.Ship.HasETA {
			t.qLastETA = o.Ship.QETA
		}
		if was != "travel" {
			t.e.dirty.now = true
			// Spooling away is leaving the stop, whatever the location says yet.
			if t.stopAt != "" {
				t.depart(at)
			}
		}
		return
	}
	if was == "travel" {
		t.e.dirty.now = true
		if t.qLastETA > qtExitETA && t.qLastDist > qtExitDist {
			t.journal(at, fmt.Sprintf("QT EXIT %.0fs %.1fGm", t.qLastETA, t.qLastDist/1e9))
			t.ask(Ask{Kind: "interdicted", Text: "INTERDICTED?", I18n: "cargo.ask.interdicted",
				Options: []AskOption{{"yes", "YES"}, {"no", "NO"}}}, at)
		}
		t.qLastETA, t.qLastDist = 0, 0
	}
}

// location confirms a new location once it held for settleMs, outside
// quantum travel, and turns it into arrivals and departures.
func (t *tracker) location(o Obs, at int64) {
	id := o.LocID
	if id == "" && len(o.LocPath) > 0 {
		id = NameKey(o.LocPath[len(o.LocPath)-1])
	}
	if id != t.cand {
		t.cand, t.candPath, t.candSince = id, append([]string(nil), o.LocPath...), at
	}
	// Leaving: the location no longer holds the stop's place.
	if t.stopAt != "" {
		if id != "" && !t.e.gaz.in(t.stopAt, o.LocPath, id) {
			if t.leaving == 0 {
				t.leaving = at
			}
			if at-t.leaving >= settleMs {
				t.depart(t.leaving)
			}
		} else {
			t.leaving = 0
		}
	}
	if id == "" || t.qState == "travel" || at-t.candSince < settleMs || id == t.loc {
		return
	}
	t.loc, t.locPath = id, t.candPath
	t.learnPlace(id, t.candPath, o.Juris, at)
	place, isStop := t.stopPlace(id, t.candPath)
	if !isStop && (t.landed || t.onFoot) {
		place, isStop = id, true
	}
	if isStop && place != t.stopAt {
		if t.stopAt != "" {
			t.depart(at)
		}
		t.arrive(place, t.candSince)
	}
	t.e.dirty.now = true
}

// stopPlace: the open line's place the location is in, if any.
func (t *tracker) stopPlace(id string, path []string) (string, bool) {
	for _, c := range t.contracts {
		for _, lid := range t.lines[c] {
			l, _, ok := t.line(lid)
			if !ok || l.State == lnDelivered || l.State == lnFailed || l.State == lnWithdrawn {
				continue
			}
			for _, p := range []string{t.e.gaz.resolve(l.FromName), l.From, t.e.gaz.resolve(l.ToName), l.To} {
				if p != "" && t.e.gaz.in(p, path, id) {
					return p, true
				}
			}
		}
		if c, _, ok := t.contract(c); ok {
			_ = c
		}
	}
	return "", false
}

// learnPlace records a place telemetry showed (SEEN).
func (t *tracker) learnPlace(id string, path []string, juris string, at int64) {
	if strings.HasPrefix(id, "name:") || len(path) == 0 {
		return
	}
	name := path[len(path)-1]
	f := map[string]any{"name": name}
	if len(path) >= 3 {
		f["body"] = path[len(path)-2]
	}
	if len(path) >= 2 {
		f["system"] = strings.TrimSuffix(path[0], " System")
		f["parent"] = path[len(path)-2]
	}
	if juris != "" {
		f["juris"] = juris
	}
	cur, ok := t.entity(store.KPlace, id)
	changed := !ok
	for k, v := range f {
		if ok && cur.Str(k) == v.(string) {
			continue
		}
		changed = true
	}
	if !changed {
		return
	}
	if !ok {
		f["code"] = Code(name)
		// A name the built-in list knew gets its code.
		if bid := t.e.gaz.resolve(name); bid != "" {
			if p, ok := t.e.gaz.byID[bid]; ok && p.Code != "" {
				f["code"] = p.Code
			}
		}
	}
	_ = t.e.st.Add(store.KPlace, id, f, store.Seen, "telemetry", at)
	en, _ := t.entity(store.KPlace, id)
	var p store.Place
	_ = en.Decode(&p)
	t.e.gaz.add(id, &p)
	t.e.dirty.plan = true
}

func (t *tracker) arrive(place string, at int64) {
	if t.run != "" {
		if t.departFrom != "" && t.departFrom != place && t.departAt > 0 && at > t.departAt {
			t.learnLeg(t.departFrom, place, t.departClass, at)
		}
		t.stopN++
		t.stopID = store.NewID(time.UnixMilli(at))
		_ = t.e.st.Add(store.KStop, t.stopID, map[string]any{"run": t.run, "place": place, "n": t.stopN, "arrive": at}, store.Seen, "telemetry", at)
		t.journal(at, "ARRIVE "+t.e.gaz.code(place))
	}
	t.stopAt, t.leaving, t.departFrom = place, 0, ""
	t.lastStopPlace = place
	// Contracts accepted before SpoolUp knew where the player was get this
	// place as their (EST) pickup.
	for _, cid := range t.contracts {
		if en, ok := t.entity(store.KContract, cid); ok && en.Str("acceptPlace") == "" && en.Str("state") == stOpen {
			t.set(store.KContract, cid, "acceptPlace", place, store.Est, "accept", at)
		}
	}
	t.e.dirty.plan, t.e.dirty.view, t.e.dirty.now = true, true, true
}

func (t *tracker) depart(at int64) {
	if t.stopAt == "" {
		return
	}
	place := t.stopAt
	if t.run != "" && t.stopID != "" {
		_ = t.e.st.Set(store.KStop, t.stopID, "depart", at, store.Seen, "telemetry", at)
		t.journal(at, "DEPART "+t.e.gaz.code(place))
	}
	t.departFrom, t.departAt, t.departClass = place, at, t.shipClass
	t.qMaxDist = 0
	t.stopAt, t.stopID, t.leaving = "", "", 0
	t.pickupsLeft(place, at)
	t.e.dirty.plan, t.e.dirty.view, t.e.dirty.now = true, true, true
}

// pickupsLeft: lines that were to be loaded at the place just left are
// taken as loaded (EST), in the plan's stow order, and the player is asked.
func (t *tracker) pickupsLeft(place string, at int64) {
	var tags, ids []string
	for _, c := range t.contracts {
		cc, _, _ := t.contract(c)
		if cc.State != stOpen {
			continue
		}
		for _, lid := range t.lines[c] {
			l, _, ok := t.line(lid)
			if !ok || l.State != lnWaiting || t.fromOf(c, &l) != place {
				continue
			}
			ids = append(ids, lid)
			tags = append(tags, cc.Tag)
		}
	}
	if len(ids) == 0 {
		return
	}
	order := t.e.stowOrder(place, ids)
	for _, lid := range order {
		t.stowCount++
		t.set(store.KLine, lid, "state", lnAboard, store.Est, "depart", at)
		t.set(store.KLine, lid, "stow", t.stowCount, store.Est, "depart", at)
	}
	t.saveCursor()
	sort.Strings(tags)
	t.ask(Ask{Kind: "loaded", Text: strings.Join(dedupe(tags), ",") + " LOADED?", I18n: "cargo.ask.loaded", Tag: strings.Join(dedupe(tags), ","),
		Options: []AskOption{{"yes", "YES"}, {"no", "NO"}}, Lines: ids}, at)
}

func dedupe(s []string) []string {
	var out []string
	for i, x := range s {
		if i == 0 || x != s[i-1] {
			out = append(out, x)
		}
	}
	return out
}

// fromOf is a line's pickup: its own, else where the contract was accepted (EST).
func (t *tracker) fromOf(contract string, l *store.Line) string {
	if l.From != "" {
		return l.From
	}
	if l.FromName != "" {
		return t.e.gaz.resolve(l.FromName)
	}
	if en, ok := t.entity(store.KContract, contract); ok {
		return en.Str("acceptPlace")
	}
	return ""
}

func (t *tracker) learnLeg(from, to, class string, at int64) {
	secs := float64(at-t.departAt) / 1000
	if secs <= 0 || secs > 6*3600 {
		return
	}
	id := legKey(from, to, class)
	s := store.Sample{At: at, S: math.Round(secs*10) / 10, D: math.Round(t.qMaxDist)}
	if _, ok := t.entity(store.KLeg, id); !ok {
		_ = t.e.st.Add(store.KLeg, id, map[string]any{"from": from, "to": to, "class": class}, store.Seen, "telemetry", at)
	}
	b, _ := json.Marshal(s)
	_ = t.e.st.Apply(store.Event{K: store.KLeg, ID: id, Op: store.OpAppend, F: "samples", Val: b, T: store.Seen, Src: "telemetry", At: at})
	if t.qMaxDist > 0 {
		_ = t.e.st.Set(store.KLeg, id, "qtDist", math.Round(t.qMaxDist), store.Seen, "telemetry", at)
	}
	t.journal(at, fmt.Sprintf("LEG %s>%s %.0fs", t.e.gaz.code(from), t.e.gaz.code(to), secs))
	t.e.dirty.plan = true
}

func (t *tracker) onDeath(at int64) {
	if t.run == "" {
		return
	}
	t.journal(at, "DEATH")
	var ids, tags []string
	for _, c := range t.contracts {
		cc, _, _ := t.contract(c)
		for _, lid := range t.lines[c] {
			if l, _, ok := t.line(lid); ok && l.State == lnAboard {
				t.set(store.KLine, lid, "risk", "lost", store.Est, "death", at)
				ids = append(ids, lid)
				tags = append(tags, cc.Tag)
			}
		}
	}
	t.force(store.KRun, t.run, "state", "recovery", store.Seen, "death", at)
	if len(ids) > 0 {
		sort.Strings(tags)
		t.ask(Ask{Kind: "aboard", Text: "CARGO ABOARD?", I18n: "cargo.ask.aboard", Tag: strings.Join(dedupe(tags), ","),
			Options: []AskOption{{"yes", "YES"}, {"no", "NO"}}, Lines: ids}, at)
	}
}

// onTracked merges the tracked contract into the run.
func (t *tracker) onTracked(c *ObsContract, at int64) {
	id, how, conf := t.link(c, at)
	if id == "" {
		f := map[string]any{"title": c.Title, "giver": c.Giver, "cid": c.ID, "link": "new", "conf": 100}
		id = t.newContract(at, f, store.Seen, "telemetry")
	} else if how != "" {
		t.force(store.KContract, id, "link", how, store.Est, "link", at)
		t.force(store.KContract, id, "conf", conf, store.Est, "link", at)
	}
	t.tracked = id
	if c.ID != "" {
		t.set(store.KContract, id, "cid", c.ID, store.Seen, "telemetry", at)
	}
	if c.Title != "" {
		t.set(store.KContract, id, "title", c.Title, store.Seen, "telemetry", at)
	}
	if c.Giver != "" {
		t.set(store.KContract, id, "giver", c.Giver, store.Seen, "telemetry", at)
	}
	if c.Ends > 0 {
		t.set(store.KContract, id, "due", c.Ends, store.Seen, "telemetry", at)
	}
	t.set(store.KContract, id, "done", c.Done, store.Seen, "telemetry", at)
	t.set(store.KContract, id, "total", c.Total, store.Seen, "telemetry", at)
	if c.Obj != "" {
		t.set(store.KContract, id, "obj", c.Obj, store.Seen, "telemetry", at)
		o := t.e.o.Patterns.ParseObjective(c.Obj)
		t.applyObjective(id, o, "", false, store.Seen, "telemetry", at)
	}
	if c.Total > 0 && c.Done >= c.Total {
		t.completeContract(id, store.Seen, "telemetry", at)
	}
}

// link finds the contract a tracked one is: by definition id (the one
// tracked before, else the newest open one), by title (a log accept, giver
// and time make it surer), else none. how/conf say how sure.
func (t *tracker) link(c *ObsContract, at int64) (id, how string, conf int) {
	if t.tracked != "" {
		if cc, _, ok := t.contract(t.tracked); ok && cc.State == stOpen && (cc.CID == c.ID || Norm(cc.Title) == Norm(c.Title)) {
			return t.tracked, "", 0
		}
	}
	var byID, byTitle []string
	for i := len(t.contracts) - 1; i >= 0; i-- {
		cid := t.contracts[i]
		cc, _, ok := t.contract(cid)
		if !ok || (cc.State != stOpen && cc.State != stComplete) {
			continue
		}
		if c.ID != "" && cc.CID == c.ID {
			byID = append(byID, cid)
		}
		if c.Title != "" && Norm(cc.Title) == Norm(c.Title) && cc.CID == "" {
			byTitle = append(byTitle, cid)
		}
	}
	switch {
	case len(byID) == 1:
		return byID[0], "id", 95
	case len(byID) > 1:
		// Repeat accepts share the definition id: the newest open one, and
		// say it is only likely.
		return byID[0], "id", 60
	case len(byTitle) > 0:
		cc, _, _ := t.contract(byTitle[0])
		conf = 70
		if cc.Giver == "" || Norm(cc.Giver) == Norm(c.Giver) {
			conf += 10
		}
		if cc.Accept > 0 && abs64(at-cc.Accept) < acceptLinkMs {
			conf += 10
			how = "time"
		} else {
			how = "title"
		}
		return byTitle[0], how, conf
	}
	return "", "", 0
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// applyObjective turns a parsed objective into a line of the contract.
func (t *tracker) applyObjective(contract string, o Objective, oid string, complete bool, tag store.Tag, src string, at int64) {
	switch o.Kind {
	case "deliver", "pickup":
	default:
		return // travel and unknown wordings: the text stays on the contract
	}
	lid := t.findLine(contract, o, oid)
	if lid == "" {
		if oid != "" {
			lid = contract + "|" + oid
		} else {
			lid = fmt.Sprintf("%s|t%d", contract, len(t.lines[contract])+1)
		}
		_ = t.e.st.Add(store.KLine, lid, map[string]any{"contract": contract, "state": lnWaiting}, store.Est, src, at)
		t.lines[contract] = append(t.lines[contract], lid)
		t.e.dirty.plan = true
	}
	if o.Cargo != "" {
		t.set(store.KLine, lid, "cargo", o.Cargo, tag, src, at)
	}
	if o.Total > 0 {
		switch o.Unit {
		case "scu":
			t.set(store.KLine, lid, "scu", o.Total, tag, src, at)
		default:
			t.set(store.KLine, lid, "boxes", o.Total, tag, src, at)
			t.set(store.KLine, lid, "unit", o.Unit, tag, src, at)
		}
	}
	t.set(store.KLine, lid, "raw", o.Raw, tag, src, at)
	l, _, _ := t.line(lid)
	if o.Kind == "pickup" {
		t.set(store.KLine, lid, "fromName", o.Place, tag, src, at)
		t.set(store.KLine, lid, "from", t.e.gaz.resolve(o.Place), tag, src, at)
		if (o.Total > 0 && o.Done >= o.Total) || complete {
			t.loaded(lid, tag, src, at)
		}
		return
	}
	t.set(store.KLine, lid, "toName", o.Place, tag, src, at)
	t.set(store.KLine, lid, "to", t.e.gaz.resolve(o.Place), tag, src, at)
	if o.Unit == "scu" {
		// Delivered SCU only grow: a higher count from any source is news.
		if o.Done > l.Moved {
			t.force(store.KLine, lid, "moved", o.Done, tag, src, at)
		} else {
			t.set(store.KLine, lid, "moved", o.Done, tag, src, at)
		}
	}
	switch {
	case complete || (o.Total > 0 && o.Done >= o.Total):
		t.advance(lid, lnDelivered, tag, src, at)
		t.set(store.KLine, lid, "risk", "", tag, src, at)
	case o.Done > 0 && l.State == lnWaiting:
		t.loaded(lid, tag, src, at) // part of it is delivered: the rest is aboard
	case l.FromName != "" && l.State == lnWaiting:
		// A pickup objective came first and now the drop is the objective:
		// the pickup is done.
		t.loaded(lid, tag, src, at)
	}
}

// lineStage orders line states: a state only moves forward on the game's
// word. "Delivered" from Game.log after the player said "aboard" is not a
// disagreement but the next step, so it applies whatever the tags' ranks;
// going back (delivered → aboard) needs evidence as strong as what is there.
func lineStage(s string) int {
	switch s {
	case lnAboard:
		return 1
	case lnDelivered, lnLost, lnWithdrawn, lnFailed:
		return 2
	}
	return 0
}

// advance moves a line's state forward.
func (t *tracker) advance(lid, state string, tag store.Tag, src string, at int64) {
	l, _, _ := t.line(lid)
	if lineStage(state) > lineStage(l.State) {
		t.force(store.KLine, lid, "state", state, tag, src, at)
		return
	}
	t.set(store.KLine, lid, "state", state, tag, src, at)
}

func (t *tracker) loaded(lid string, tag store.Tag, src string, at int64) {
	l, _, _ := t.line(lid)
	if l.State == lnAboard || l.State == lnDelivered {
		return
	}
	t.stowCount++
	t.advance(lid, lnAboard, tag, src, at)
	t.set(store.KLine, lid, "stow", t.stowCount, store.Est, src, at)
	t.saveCursor()
}

// findLine matches an objective to a line: by ObjectiveId, then by cargo
// and drop, then a lone line without a drop yet (a pickup becoming a drop).
func (t *tracker) findLine(contract string, o Objective, oid string) string {
	ids := t.lines[contract]
	if oid != "" {
		want := contract + "|" + oid
		for _, id := range ids {
			if id == want {
				return id
			}
		}
	}
	var noDrop []string
	for _, id := range ids {
		l, _, ok := t.line(id)
		if !ok {
			continue
		}
		place := l.ToName
		if o.Kind == "pickup" {
			place = l.FromName
		}
		sameCargo := o.Cargo == "" || l.Cargo == "" || Norm(l.Cargo) == Norm(o.Cargo)
		if sameCargo && place != "" && Norm(place) == Norm(o.Place) {
			return id
		}
		if sameCargo && o.Kind == "deliver" && l.ToName == "" {
			noDrop = append(noDrop, id)
		}
	}
	if len(noDrop) == 1 {
		return noDrop[0]
	}
	return ""
}

// ---------- Game.log ----------

func (t *tracker) logEntry(l gamelog.Line) {
	n := t.e.o.Patterns.NoticeOf(l)
	if n.Kind == "" || n.Kind == "shared" || n.Kind == "available" {
		return
	}
	// Skip what an earlier run of SpoolUp already read (the cursor is the
	// time and count of the last notice taken).
	if n.At != t.sameAt {
		t.sameAt, t.sameN = n.At, 0
	}
	t.sameN++
	if n.At < t.cursorAt || (n.At == t.cursorAt && t.sameN <= t.cursorN) {
		return
	}
	t.cursorAt, t.cursorN = n.At, t.sameN
	at := t.at(n.At)
	if n.At > t.lastAt && !n.Backlog {
		t.lastAt, t.lastWall = n.At, time.Now()
	}
	t.onNotice(n, at)
	t.saveCursor()
	t.reconcile(t.clock())
}

func (t *tracker) onNotice(n Notice, at int64) {
	switch n.Kind {
	case "accepted":
		if id, ok := t.byMID[n.MID]; ok && n.MID != "" {
			t.set(store.KContract, id, "title", n.Title, store.Logged, "gamelog", at)
			return
		}
		// A contract telemetry showed first, with the same title and no
		// MissionId yet, accepted within two minutes: the same one.
		for _, cid := range t.contracts {
			cc, _, _ := t.contract(cid)
			if cc.MID == "" && Norm(cc.Title) == Norm(n.Title) && abs64(cc.Accept-at) < acceptLinkMs {
				t.set(store.KContract, cid, "mid", n.MID, store.Logged, "gamelog", at)
				t.byMID[n.MID] = cid
				return
			}
		}
		t.newContract(at, map[string]any{"title": n.Title, "mid": n.MID}, store.Logged, "gamelog")
	case "objective", "objective-done":
		cid := t.contractByMID(n.MID, at)
		if cid == "" || n.Obj == nil {
			return
		}
		t.applyObjective(cid, *n.Obj, n.OID, n.Kind == "objective-done", store.Logged, "gamelog", at)
	case "objective-withdrawn":
		cid := t.contractByMID(n.MID, at)
		if cid == "" || n.Obj == nil {
			return
		}
		if lid := t.findLine(cid, *n.Obj, n.OID); lid != "" {
			t.advance(lid, lnWithdrawn, store.Logged, "gamelog", at)
		}
	case "complete":
		cid := t.contractByMID(n.MID, at)
		if cid == "" {
			return
		}
		t.completeContract(cid, store.Logged, "gamelog", at)
	case "failed":
		cid := t.contractByMID(n.MID, at)
		if cid == "" {
			return
		}
		t.force(store.KContract, cid, "state", stFailed, store.Logged, "gamelog", at)
		for _, lid := range t.lines[cid] {
			if l, _, _ := t.line(lid); l.State != lnDelivered {
				t.force(store.KLine, lid, "state", lnFailed, store.Logged, "gamelog", at)
			}
		}
		cc, _, _ := t.contract(cid)
		t.journal(at, "FAILED "+cc.Tag)
	case "awarded":
		t.awards = append(t.awards, pendingAmount{amount: n.Amount, at: at})
	}
}

// contractByMID finds (or, for an objective whose accept line was missed,
// opens) the contract of a MissionId.
func (t *tracker) contractByMID(mid string, at int64) string {
	if mid == "" {
		return t.tracked
	}
	if id, ok := t.byMID[mid]; ok {
		return id
	}
	return t.newContract(at, map[string]any{"mid": mid}, store.Logged, "gamelog")
}

func (t *tracker) completeContract(cid string, tag store.Tag, src string, at int64) {
	cc, _, ok := t.contract(cid)
	if !ok || cc.State == stComplete || cc.State == stPaid {
		return
	}
	t.force(store.KContract, cid, "state", stComplete, tag, src, at)
	for _, lid := range t.lines[cid] {
		if l, _, _ := t.line(lid); l.State != lnDelivered && l.State != lnWithdrawn {
			t.advance(lid, lnDelivered, tag, src, at)
		}
	}
	t.complete = append(t.complete, pendingComplete{contract: cid, at: at})
	t.journal(at, "COMPLETE "+cc.Tag)
}

// reconcile settles payouts once their window has closed: the reward line
// and the balance change nearest each completion are its payout; a balance
// rise with no completion is listed unassigned.
func (t *tracker) reconcile(now int64) {
	keep := t.complete[:0]
	for _, pc := range t.complete {
		if now-pc.at < payWindowMs {
			keep = append(keep, pc)
			continue
		}
		t.settle(pc)
	}
	t.complete = keep
	// A reward line that came after its completion was settled (the log is
	// read every few seconds) still sets the promised pay, and SHORT.
	for i := range t.awards {
		a := &t.awards[i]
		if a.used {
			continue
		}
		for _, pc := range t.settled {
			if abs64(a.at-pc.at) > payWindowMs {
				continue
			}
			if en, ok := t.entity(store.KContract, pc.contract); ok && en.Num("awarded") == 0 {
				a.used = true
				t.lateAward(pc.contract, a.amount, a.at)
				break
			}
		}
	}
	sk := t.settled[:0]
	for _, pc := range t.settled {
		if now-pc.at < 60000 {
			sk = append(sk, pc)
		}
	}
	t.settled = sk
	dk := t.deltas[:0]
	for _, d := range t.deltas {
		switch {
		case d.used:
		case now-d.at < deltaKeepMs:
			dk = append(dk, d)
		case t.run != "":
			id := store.NewID(time.UnixMilli(d.at))
			_ = t.e.st.Add(store.KPayout, id, map[string]any{"amount": d.amount, "at": d.at, "balance": d.balance, "contract": ""}, store.Seen, "telemetry", d.at)
			t.journal(d.at, fmt.Sprintf("+%d ASSIGN", d.amount))
		}
	}
	t.deltas = dk
	ak := t.awards[:0]
	for _, a := range t.awards {
		if !a.used && now-a.at < deltaKeepMs*6 {
			ak = append(ak, a)
		}
	}
	t.awards = ak
}

func nearest(list []pendingAmount, at int64) int {
	best, bd := -1, int64(payWindowMs+1)
	for i := range list {
		if list[i].used {
			continue
		}
		if d := abs64(list[i].at - at); d <= payWindowMs && d < bd {
			best, bd = i, d
		}
	}
	return best
}

func (t *tracker) settle(pc pendingComplete) {
	cc, en, ok := t.contract(pc.contract)
	if !ok {
		return
	}
	t.settled = append(t.settled, pc)
	if i := nearest(t.awards, pc.at); i >= 0 {
		t.awards[i].used = true
		t.set(store.KContract, pc.contract, "awarded", t.awards[i].amount, store.Logged, "gamelog", t.awards[i].at)
		t.set(store.KContract, pc.contract, "pay", t.awards[i].amount, store.Logged, "gamelog", t.awards[i].at)
		cc, en, _ = t.contract(pc.contract)
	}
	expected := cc.Pay
	if en.TagOf("pay") == store.Unknown {
		expected = 0
	}
	if !t.e.o.Wallet() {
		if aw := int64(en.Num("awarded")); aw > 0 {
			t.payout(pc.contract, aw, expected, store.Logged, "gamelog", pc.at, 0)
		}
		return
	}
	if i := nearest(t.deltas, pc.at); i >= 0 {
		t.deltas[i].used = true
		d := t.deltas[i]
		t.payout(pc.contract, d.amount, expected, store.Seen, "telemetry", d.at, d.balance)
	}
}

// lateAward applies a reward line to a contract already settled.
func (t *tracker) lateAward(contract string, amount, at int64) {
	t.set(store.KContract, contract, "awarded", amount, store.Logged, "gamelog", at)
	t.set(store.KContract, contract, "pay", amount, store.Logged, "gamelog", at)
	cc, en, _ := t.contract(contract)
	expected := cc.Pay
	if en.TagOf("pay") == store.Unknown {
		return
	}
	var pid string
	var paid int64
	t.e.st.Each(store.KPayout, func(p *store.Entity) bool {
		if p.Str("contract") == contract {
			pid, paid = p.ID, int64(p.Num("amount"))
		}
		return true
	})
	if pid == "" {
		if !t.e.o.Wallet() {
			t.payout(contract, amount, expected, store.Logged, "gamelog", at, 0)
		}
		return
	}
	_ = t.e.st.Set(store.KPayout, pid, "expected", expected, store.Logged, "gamelog", at)
	if float64(paid) < shortRatio*float64(expected) {
		_ = t.e.st.Set(store.KPayout, pid, "short", true, store.Logged, "gamelog", at)
		t.force(store.KContract, contract, "short", true, store.Logged, "gamelog", at)
		t.journal(at, fmt.Sprintf("SHORT %s %d/%d", cc.Tag, paid, expected))
	}
}

func (t *tracker) payout(contract string, amount, expected int64, tag store.Tag, src string, at, balance int64) {
	short := expected > 0 && float64(amount) < shortRatio*float64(expected)
	id := store.NewID(time.UnixMilli(at))
	f := map[string]any{"amount": amount, "at": at, "contract": contract, "expected": expected, "short": short}
	if balance > 0 {
		f["balance"] = balance
	}
	_ = t.e.st.Add(store.KPayout, id, f, tag, src, at)
	t.force(store.KContract, contract, "state", stPaid, tag, src, at)
	t.force(store.KContract, contract, "paid", amount, tag, src, at)
	if short {
		t.force(store.KContract, contract, "short", true, tag, src, at)
	}
	cc, _, _ := t.contract(contract)
	label := fmt.Sprintf("PAID %s %d", cc.Tag, amount)
	if short {
		label = fmt.Sprintf("SHORT %s %d/%d", cc.Tag, amount, expected)
	}
	t.journal(at, label)
}

// tick runs once a second while a run is open: payout windows close on time
// even when nothing else happens.
func (t *tracker) tick() {
	if len(t.complete) > 0 || len(t.deltas) > 0 {
		t.reconcile(t.clock())
	}
}

// ---------- questions ----------

// Ask is one question for the player (labels, not sentences).
type Ask struct {
	ID      string      `json:"id"`
	Kind    string      `json:"kind"` // loaded, aboard, interdicted, conflict
	Text    string      `json:"text"`
	I18n    string      `json:"i18n"`
	Tag     string      `json:"tag,omitempty"`
	Options []AskOption `json:"options"`
	Lines   []string    `json:"lines,omitempty"`
	At      int64       `json:"at"`
	// conflict: the field and the value the game reported
	Kind2  string          `json:"entity,omitempty"`
	Entity string          `json:"entityId,omitempty"`
	Field  string          `json:"field,omitempty"`
	Value  json.RawMessage `json:"value,omitempty"`
}

// AskOption is one answer.
type AskOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

const maxAsks = 8

func (t *tracker) ask(a Ask, at int64) {
	for _, x := range t.asks {
		if x.Kind == a.Kind && x.Tag == a.Tag && x.Entity == a.Entity && x.Field == a.Field {
			return // already asked
		}
	}
	t.askN++
	a.ID = fmt.Sprintf("q%d", t.askN)
	a.At = at
	t.asks = append(t.asks, a)
	if len(t.asks) > maxAsks {
		t.asks = t.asks[1:]
	}
	t.e.dirty.view = true
}

// settleAsks drops questions the game has answered since: every line a
// LOADED? or ABOARD? question was about is delivered, failed or gone.
func (t *tracker) settleAsks() {
	keep := t.asks[:0]
	for _, a := range t.asks {
		open := len(a.Lines) == 0
		for _, lid := range a.Lines {
			if l, _, ok := t.line(lid); ok && lineStage(l.State) < 2 {
				open = true
			}
		}
		if open {
			keep = append(keep, a)
		}
	}
	t.asks = keep
}

func (t *tracker) askConflict(kind, id, field string, cur, nv store.Field) {
	tag := ""
	if kind == store.KContract {
		if en, ok := t.entity(kind, id); ok {
			tag = en.Str("tag")
		}
	} else if kind == store.KLine {
		if en, ok := t.entity(kind, id); ok {
			if c, ok := t.entity(store.KContract, en.Str("contract")); ok {
				tag = c.Str("tag")
			}
		}
	}
	t.ask(Ask{Kind: "conflict", Text: strings.TrimSpace(strings.ToUpper(tag+" "+field)) + " " + string(cur.V) + "/" + string(nv.V) + "?",
		I18n: "cargo.ask.conflict", Tag: tag, Kind2: kind, Entity: id, Field: field, Value: nv.V,
		Options: []AskOption{{"keep", "KEEP"}, {"take", "TAKE"}}}, nv.At)
}
