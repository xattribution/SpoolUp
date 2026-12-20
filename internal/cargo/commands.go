package cargo

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"spoolup/internal/store"
)

// Command is one deliberate input: a correction, an offer to check, a tick,
// a preference, a run started or ended, a fleet change, a note, an answer.
// None of them presses anything in the game.
//
//	tell     {line, field, value}            a field TOLD ("A", "scu", 60)
//	offer    {offer}                         check an offer: TAKE / PASS (kept as a proposal)
//	tick     {stop}  / untick {stop}         a stop done (its drops delivered, loads aboard), or not
//	pref     {kind, key, level}              PREFER / AVOID / NEVER ("" clears)
//	run      {do: start|end}
//	line     {do: add|remove|restore, line, offer}
//	answer   {ask, option}
//	keep     {proposal} / drop {proposal}
//	fleet    {do: select|remove|add|import|cap, ship, name, nickname, cap, format, text}
//	note     {text, about}
type Command struct {
	Op       string          `json:"op"`
	Do       string          `json:"do,omitempty"`
	Line     string          `json:"line,omitempty"` // a tag letter, a contract id or a line id
	Field    string          `json:"field,omitempty"`
	Value    json.RawMessage `json:"value,omitempty"`
	Offer    *Offer          `json:"offer,omitempty"`
	Stop     string          `json:"stop,omitempty"` // place id, name or code
	Kind     string          `json:"kind,omitempty"`
	Key      string          `json:"key,omitempty"`
	Level    string          `json:"level,omitempty"`
	Ask      string          `json:"ask,omitempty"`
	Option   string          `json:"option,omitempty"`
	Proposal string          `json:"proposal,omitempty"`
	Ship     string          `json:"ship,omitempty"`
	Name     string          `json:"name,omitempty"`
	Nickname string          `json:"nickname,omitempty"`
	Cap      *int            `json:"cap,omitempty"`
	Format   string          `json:"format,omitempty"`
	Text     string          `json:"text,omitempty"`
	About    string          `json:"about,omitempty"`
	// Src says who asked: "player" (a device), "assistant" (only through
	// the propose tools, which never reach here except as proposals).
	Src string `json:"-"`

	community *communityData // set only inside the core (RefreshCommunity)
}

// Failure is a command that couldn't be done, with a label-style reason.
type Failure struct{ Msg string }

func (f *Failure) Error() string { return f.Msg }

func fail(format string, args ...any) error { return &Failure{fmt.Sprintf(format, args...)} }

func (e *Engine) do(c Command) (any, error) {
	t := &e.t
	at := e.clock()
	src := c.Src
	if src == "" {
		src = "player"
	}
	switch c.Op {
	case "tell":
		return nil, e.tell(c, at, src)
	case "offer":
		if c.Offer == nil {
			return nil, fail("NO OFFER")
		}
		r := checkOffer(e.buildPlanIn(), *c.Offer)
		t.offer = &r
		id := store.NewID(time.UnixMilli(at))
		data, _ := json.Marshal(c.Offer)
		_ = e.st.Add(store.KProposal, id, map[string]any{"from": "offer", "kind": "offer", "state": "open", "at": at,
			"summary": fmt.Sprintf("%s %d SCU %s>%s %d", r.Verdict, c.Offer.SCU, Code(c.Offer.From), Code(c.Offer.To), c.Offer.Pay),
			"data":    json.RawMessage(data)}, store.Told, src, at)
		e.dirty.view = true
		return map[string]any{"result": r, "proposal": id}, nil
	case "tick", "untick":
		return nil, e.tick(c.Stop, c.Op == "tick", at, src)
	case "pref":
		return nil, e.setPref(c.Kind, c.Key, c.Level, src, at)
	case "run":
		switch c.Do {
		case "start", "new":
			if t.run != "" {
				t.endRun(at, src)
			}
			return map[string]any{"run": t.startRun(at, src)}, nil
		case "end":
			if t.run == "" {
				return nil, fail("NO RUN")
			}
			t.endRun(at, src)
			return nil, nil
		}
		return nil, fail("RUN start|end")
	case "line":
		return e.lineOp(c, at, src)
	case "answer":
		return nil, e.answer(c.Ask, c.Option, at)
	case "keep", "drop":
		return e.proposal(c.Proposal, c.Op == "keep", at, src)
	case "fleet":
		return e.fleetOp(c, at, src)
	case "note":
		return e.addNote(c.Text, c.About, "player", at)
	case "refresh":
		e.dirty.view = true
		return nil, nil
	case "community":
		return e.applyCommunity(c.community, at)
	case "reload":
		e.gaz = newGazetteer(e.st, e.o.Places)
		e.t.loadRun()
		e.dirty = dirt{plan: true, view: true, now: true}
		return nil, nil
	}
	return nil, fail("UNKNOWN %q", c.Op)
}

// findContract resolves a tag letter, a contract id or a line id.
func (e *Engine) findContract(ref string) (string, string) {
	t := &e.t
	ref = strings.TrimSpace(ref)
	for _, cid := range t.contracts {
		if cid == ref {
			return cid, ""
		}
		if c, _, ok := t.contract(cid); ok && strings.EqualFold(c.Tag, ref) {
			return cid, ""
		}
		for _, lid := range t.lines[cid] {
			if lid == ref {
				return cid, lid
			}
		}
	}
	return "", ""
}

var contractTell = map[string]bool{"title": true, "giver": true, "pay": true, "due": true, "type": true, "state": true}
var lineTell = map[string]bool{"cargo": true, "scu": true, "boxes": true, "from": true, "to": true, "moved": true, "state": true}

func (e *Engine) tell(c Command, at int64, src string) error {
	t := &e.t
	cid, lid := e.findContract(c.Line)
	if cid == "" {
		return fail("NO LINE %s", c.Line)
	}
	var v any
	if err := json.Unmarshal(c.Value, &v); err != nil {
		return fail("VALUE")
	}
	if contractTell[c.Field] && (lid == "" || !lineTell[c.Field]) {
		if c.Field == "due" {
			if s, ok := v.(string); ok { // "21:07" or minutes from now "45"
				n, err := strconv.ParseFloat(s, 64)
				if err != nil {
					return fail("DUE")
				}
				v = at + int64(n*60000)
			}
		}
		t.force(store.KContract, cid, c.Field, v, store.Told, src, at)
		return nil
	}
	if !lineTell[c.Field] {
		return fail("FIELD %s", c.Field)
	}
	if lid == "" {
		ls := t.lines[cid]
		if len(ls) == 0 {
			lid = cid + "|t1"
			_ = e.st.Add(store.KLine, lid, map[string]any{"contract": cid, "state": lnWaiting}, store.Told, src, at)
			t.lines[cid] = append(t.lines[cid], lid)
		} else {
			lid = ls[0]
		}
	}
	switch c.Field {
	case "from", "to":
		name, _ := v.(string)
		t.force(store.KLine, lid, c.Field+"Name", name, store.Told, src, at)
		t.force(store.KLine, lid, c.Field, e.gaz.resolve(name), store.Told, src, at)
	case "state":
		t.force(store.KLine, lid, "state", v, store.Told, src, at)
		if v == lnAboard {
			t.stowCount++
			t.force(store.KLine, lid, "stow", t.stowCount, store.Told, src, at)
		}
	default:
		t.force(store.KLine, lid, c.Field, v, store.Told, src, at)
	}
	return nil
}

func (e *Engine) tick(stop string, done bool, at int64, src string) error {
	t := &e.t
	place := e.gaz.resolve(stop)
	if p := e.placeByCode(stop); p != "" {
		place = p
	}
	changed := false
	for _, cid := range t.contracts {
		for _, lid := range t.lines[cid] {
			l, _, ok := t.line(lid)
			if !ok {
				continue
			}
			from, to := t.fromOf(cid, &l), l.To
			if to == "" {
				to = e.gaz.resolve(l.ToName)
			}
			switch {
			case done && to == place && l.State == lnAboard:
				t.force(store.KLine, lid, "state", lnDelivered, store.Told, src, at)
				changed = true
			case done && from == place && l.State == lnWaiting:
				t.stowCount++
				t.force(store.KLine, lid, "state", lnAboard, store.Told, src, at)
				t.force(store.KLine, lid, "stow", t.stowCount, store.Told, src, at)
				changed = true
			case !done && to == place && l.State == lnDelivered:
				t.force(store.KLine, lid, "state", lnAboard, store.Told, src, at)
				changed = true
			case !done && from == place && l.State == lnAboard:
				t.force(store.KLine, lid, "state", lnWaiting, store.Told, src, at)
				changed = true
			}
		}
	}
	var stopIDs []string
	e.st.Each(store.KStop, func(s *store.Entity) bool {
		if s.Str("run") == t.run && s.Str("place") == place {
			stopIDs = append(stopIDs, s.ID)
		}
		return true
	})
	if len(stopIDs) > 0 {
		_ = e.st.Set(store.KStop, stopIDs[len(stopIDs)-1], "ticked", done, store.Told, src, at)
	}
	if !changed && len(stopIDs) == 0 {
		return fail("NO STOP %s", stop)
	}
	e.dirty.plan, e.dirty.view = true, true
	return nil
}

func (e *Engine) placeByCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" || len(code) > 4 {
		return ""
	}
	if ps := e.plan; ps != nil {
		for _, p := range ps.places {
			if e.gaz.code(p) == code {
				return p
			}
		}
	}
	return ""
}

func validLevel(l string) bool { return l == Prefer || l == Avoid || l == Never || l == "" }

func (e *Engine) setPref(kind, key, level, src string, at int64) error {
	kind, level = strings.ToLower(kind), strings.ToLower(level)
	ok := false
	for _, k := range PrefKinds {
		if k == kind {
			ok = true
		}
	}
	if !ok || strings.TrimSpace(key) == "" || !validLevel(level) {
		return fail("PREF kind|key|level")
	}
	if kind == "place" {
		if p := e.placeByCode(key); p != "" {
			key = p
		} else if !strings.Contains(key, "_") && !strings.HasPrefix(key, "name:") {
			key = e.gaz.resolve(key)
		}
	}
	if kind == "leg" {
		a, b, found := strings.Cut(key, "|")
		if !found {
			return fail("LEG a|b")
		}
		key = LegPrefKey(e.gaz.resolve(a) + "|" + e.gaz.resolve(b))
	}
	id := PrefID(kind, key)
	if level == "" {
		if _, ok := e.st.Get(store.KPref, id); ok {
			_ = e.st.Delete(store.KPref, id, at)
		}
	} else {
		if err := e.st.Add(store.KPref, id, map[string]any{"kind": kind, "key": key, "level": level, "src": src}, store.Told, src, at); err != nil {
			return err
		}
	}
	e.dirty.plan, e.dirty.view = true, true
	return nil
}

func (e *Engine) lineOp(c Command, at int64, src string) (any, error) {
	t := &e.t
	switch c.Do {
	case "add":
		o := c.Offer
		if o == nil {
			return nil, fail("NO OFFER")
		}
		return map[string]any{"contract": e.addOffer(*o, at, src)}, nil
	case "remove", "restore":
		cid, _ := e.findContract(c.Line)
		if cid == "" {
			return nil, fail("NO LINE %s", c.Line)
		}
		state := stAbandoned
		if c.Do == "restore" {
			state = stOpen
		}
		t.force(store.KContract, cid, "state", state, store.Told, src, at)
		return nil, nil
	}
	return nil, fail("LINE add|remove|restore")
}

// addOffer opens a contract the player described (all TOLD).
func (e *Engine) addOffer(o Offer, at int64, src string) string {
	t := &e.t
	f := map[string]any{"title": o.Title, "giver": o.Giver, "type": o.Type}
	if o.Pay > 0 {
		f["pay"] = o.Pay
	}
	switch {
	case o.Due > 0:
		f["due"] = o.Due
	case o.DueMin > 0:
		f["due"] = at + int64(o.DueMin*60000)
	}
	if f["title"] == "" {
		f["title"] = fmt.Sprintf("%s %d SCU", o.Cargo, o.SCU)
	}
	cid := t.newContract(at, f, store.Told, src)
	lid := cid + "|t1"
	_ = e.st.Add(store.KLine, lid, map[string]any{"contract": cid, "state": lnWaiting, "cargo": o.Cargo, "scu": o.SCU,
		"fromName": o.From, "from": e.gaz.resolve(o.From), "toName": o.To, "to": e.gaz.resolve(o.To)}, store.Told, src, at)
	t.lines[cid] = append(t.lines[cid], lid)
	e.dirty.plan = true
	return cid
}

func (e *Engine) answer(id, option string, at int64) error {
	t := &e.t
	for i, a := range t.asks {
		if a.ID != id {
			continue
		}
		t.asks = append(t.asks[:i:i], t.asks[i+1:]...)
		e.dirty.view = true
		switch a.Kind {
		case "loaded":
			if option == "no" {
				for _, lid := range a.Lines {
					t.force(store.KLine, lid, "state", lnWaiting, store.Told, "answer", at)
				}
			} else {
				for _, lid := range a.Lines {
					t.force(store.KLine, lid, "state", lnAboard, store.Told, "answer", at)
				}
			}
		case "aboard":
			for _, lid := range a.Lines {
				if option == "no" {
					t.force(store.KLine, lid, "state", lnLost, store.Told, "answer", at)
				}
				t.force(store.KLine, lid, "risk", "", store.Told, "answer", at)
			}
			if t.run != "" {
				t.force(store.KRun, t.run, "state", "open", store.Told, "answer", at)
			}
			t.journal(at, "ABOARD "+strings.ToUpper(option))
		case "interdicted":
			t.journal(at, "INTERDICTED "+strings.ToUpper(option))
		case "conflict":
			if option == "take" {
				var v any
				_ = json.Unmarshal(a.Value, &v)
				t.force(a.Kind2, a.Entity, a.Field, v, store.Told, "answer", at)
			}
		}
		return nil
	}
	return fail("NO QUESTION %s", id)
}

// proposal keeps or drops a proposal. Keeping an offer opens it as a
// contract; keeping an assistant's preference sets it; keeping a plan order
// pins it until the lines change.
func (e *Engine) proposal(id string, keep bool, at int64, src string) (any, error) {
	en, ok := e.st.Get(store.KProposal, id)
	if !ok || en.Str("state") != "open" {
		return nil, fail("NO PROPOSAL %s", id)
	}
	state := "dropped"
	var out any
	if keep {
		state = "kept"
		data := en.F["data"].V
		switch en.Str("kind") {
		case "offer":
			var o Offer
			if json.Unmarshal(data, &o) != nil {
				return nil, fail("BAD PROPOSAL")
			}
			out = map[string]any{"contract": e.addOffer(o, at, src)}
		case "pref":
			var p PrefRow
			if json.Unmarshal(data, &p) != nil {
				return nil, fail("BAD PROPOSAL")
			}
			if err := e.setPref(p.Kind, p.Key, p.Level, "assistant", at); err != nil {
				return nil, err
			}
		case "plan":
			var pin []PinEvent
			if json.Unmarshal(data, &pin) != nil {
				return nil, fail("BAD PROPOSAL")
			}
			e.t.pinned = pin
			e.dirty.plan = true
		case "fix":
			var f struct {
				Line  string          `json:"line"`
				Field string          `json:"field"`
				Value json.RawMessage `json:"value"`
			}
			if json.Unmarshal(data, &f) != nil {
				return nil, fail("BAD PROPOSAL")
			}
			if err := e.tell(Command{Line: f.Line, Field: f.Field, Value: f.Value}, at, "assistant"); err != nil {
				return nil, err
			}
		}
	}
	_ = e.st.Set(store.KProposal, id, "state", state, store.Told, src, at)
	e.dirty.view = true
	return out, nil
}

func (e *Engine) fleetOp(c Command, at int64, src string) (any, error) {
	switch c.Do {
	case "select":
		if _, ok := e.st.Get(store.KShip, c.Ship); !ok {
			return nil, fail("NO SHIP")
		}
		e.selectShip(c.Ship, store.Told, src, at)
		return nil, nil
	case "remove":
		if _, ok := e.st.Get(store.KShip, c.Ship); !ok {
			return nil, fail("NO SHIP")
		}
		_ = e.st.Delete(store.KShip, c.Ship, at)
		e.dirty.plan, e.dirty.view = true, true
		return nil, nil
	case "add", "pick":
		name := c.Name
		if name == "" {
			name = c.Ship
		}
		rec, _ := e.o.Ships.Match(name)
		f := map[string]any{"name": name, "nickname": c.Nickname, "source": "tick"}
		cap, capTag := 0, store.Unknown
		if rec != nil {
			f["name"], f["maker"], f["class"] = rec.Name, rec.Maker, rec.Class
			cap, capTag = rec.Cap, store.Est
		}
		if c.Cap != nil {
			cap, capTag = *c.Cap, store.Told
		}
		id := store.NewID(time.UnixMilli(at))
		if err := e.st.Add(store.KShip, id, f, store.Told, src, at); err != nil {
			return nil, err
		}
		_ = e.st.Set(store.KShip, id, "cap", cap, capTag, src, at)
		e.dirty.plan, e.dirty.view = true, true
		return map[string]any{"ship": id}, nil
	case "cap":
		if c.Cap == nil || *c.Cap < 0 {
			return nil, fail("CAP")
		}
		if _, ok := e.st.Get(store.KShip, c.Ship); !ok {
			return nil, fail("NO SHIP")
		}
		_ = e.st.Set(store.KShip, c.Ship, "cap", *c.Cap, store.Told, src, at)
		e.dirty.plan, e.dirty.view = true, true
		return nil, nil
	case "import":
		if c.Format == "rsi" {
			r, err := e.importRSI([]byte(c.Text), at)
			if errors.Is(err, ErrNoShips) {
				return nil, fail("NO SHIPS")
			}
			if err != nil {
				return nil, fail("IMPORT %v", err)
			}
			return r, nil
		}
		fi, added, err := e.importFleet(c.Format, []byte(c.Text), at)
		if err != nil {
			return nil, fail("IMPORT %v", err)
		}
		return map[string]any{"import": fi, "added": added}, nil
	}
	return nil, fail("FLEET select|remove|add|cap|import")
}

func (e *Engine) addNote(text, about, author string, at int64) (any, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, fail("NO TEXT")
	}
	id := store.NewID(time.UnixMilli(at))
	if err := e.st.Add(store.KNote, id, map[string]any{"text": text, "about": about, "author": author}, store.Told, author, at); err != nil {
		return nil, err
	}
	return map[string]any{"note": id}, nil
}

// ---------- the read API (any goroutine) ----------

// ErrNoRun: there's no plan to check against yet.
var ErrNoRun = errors.New("cargo: nothing planned yet")

// CheckOffer plans with and without an offer on the latest snapshot. It
// changes nothing.
func (e *Engine) CheckOffer(o Offer) (OfferResult, error) {
	v := e.View()
	if v == nil || v.in == nil {
		return OfferResult{}, ErrNoRun
	}
	in := *v.in
	return checkOffer(&in, o), nil
}

// Recover lists up to three ways on after a failure. It changes nothing.
func (e *Engine) Recover(a Assume) ([]RecoveryOption, error) {
	v := e.View()
	if v == nil || v.in == nil {
		return nil, ErrNoRun
	}
	return recoverPlan(v.in, a), nil
}

// Legs is the leg book's estimate between two places (names or ids).
func (e *Engine) Legs(from, to, class string) (LegEstimate, error) {
	v := e.View()
	if v == nil || v.in == nil {
		return LegEstimate{}, ErrNoRun
	}
	g := v.in.gaz
	if class == "" {
		class = v.in.class
	}
	return v.in.legs.estimate(g.resolve(from), g.resolve(to), class), nil
}

// Propose stores a proposal from the assistant: it waits for the player's
// KEEP or DROP on a device and changes nothing until then. kind: plan
// (data: an order of {line, pick}), pref (data: a PrefRow), fix (data:
// {line, field, value}).
func (e *Engine) Propose(kind, summary string, data any) (string, error) {
	switch kind {
	case "plan", "pref", "fix":
	default:
		return "", fail("PROPOSAL plan|pref|fix")
	}
	if len(summary) > 200 {
		summary = summary[:200]
	}
	b, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	at := e.outsideClock()
	id := store.NewID(time.UnixMilli(at))
	err = e.st.Add(store.KProposal, id, map[string]any{"from": "assistant", "kind": kind, "state": "open", "at": at,
		"summary": summary, "data": json.RawMessage(b)}, store.Est, "assistant", at)
	if err == nil {
		e.nudgeView()
	}
	return id, err
}

// Note stores a note from the assistant directly (notes are its own words,
// not changes to the run).
func (e *Engine) Note(text, about string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fail("NO TEXT")
	}
	if len(text) > 2000 {
		text = text[:2000]
	}
	at := e.outsideClock()
	id := store.NewID(time.UnixMilli(at))
	return id, e.st.Add(store.KNote, id, map[string]any{"text": text, "about": about, "author": "assistant"}, store.Est, "assistant", at)
}

// outsideClock is the game time for callers on other goroutines (the
// assistant): the latest view's, never the tracker's own fields.
func (e *Engine) outsideClock() int64 {
	if v := e.View(); v != nil && v.At > 0 {
		return v.At
	}
	return e.o.Now().UnixMilli()
}

// Refresh asks the engine to publish its view again (a setting changed).
func (e *Engine) Refresh() { e.nudgeView() }

// nudgeView asks the engine's goroutine to rebuild the view (a proposal
// arrived from outside it).
func (e *Engine) nudgeView() {
	select {
	case e.cmds <- cmdReq{c: Command{Op: "refresh"}, reply: make(chan cmdRes, 1)}:
	default:
	}
}

// Notes lists the notes, newest last.
func (e *Engine) Notes() []store.Note {
	var out []store.Note
	e.st.Each(store.KNote, func(en *store.Entity) bool {
		var n store.Note
		_ = en.Decode(&n)
		out = append(out, n)
		return true
	})
	return out
}

// PlanSeq is the current plan as an order of {line, pick}: the shape a
// proposed plan takes.
func (v *View) PlanSeq() []PinEvent {
	if v == nil || v.ps == nil || v.ps.out == nil {
		return nil
	}
	var out []PinEvent
	for _, ev := range v.ps.out.Seq {
		out = append(out, PinEvent{Line: v.ps.jobs[ev.Job].ID, Pick: ev.Pick})
	}
	return out
}

// EvaluateOrder scores an order of line tags (drop order) against the
// current plan: the assistant's plan proposal, checked before it is shown.
func (e *Engine) EvaluateOrder(tags []string) (map[string]any, []PinEvent, error) {
	v := e.View()
	if v == nil || v.ps == nil || v.ps.out == nil {
		return nil, nil, ErrNoRun
	}
	ps := v.ps
	byTag := map[string][]int{}
	for j, l := range ps.jobs {
		byTag[strings.ToUpper(l.Tag)] = append(byTag[strings.ToUpper(l.Tag)], j)
	}
	var pin []PinEvent
	used := map[int]bool{}
	for _, tg := range tags {
		for _, j := range byTag[strings.ToUpper(tg)] {
			if used[j] {
				continue
			}
			used[j] = true
			if !ps.jobs[j].Aboard {
				pin = append(pin, PinEvent{Line: ps.jobs[j].ID, Pick: true})
			}
			pin = append(pin, PinEvent{Line: ps.jobs[j].ID, Pick: false})
		}
	}
	if len(used) != len(ps.jobs) {
		return nil, nil, fail("ORDER must name every planned line once: %d of %d", len(used), len(ps.jobs))
	}
	in := *ps.in
	in.pinned = pin
	alt := solveIn(&in, nil)
	if alt.out == nil || alt.out.Solver != "pinned" {
		return nil, nil, fail("ORDER can't be flown (hold or legs)")
	}
	return map[string]any{
		"time": alt.out.Time, "planTime": ps.out.Time, "perHour": alt.out.PerHour, "planPerHour": ps.out.PerHour,
		"late": tagsOf(alt, alt.out.Late), "digs": tagsOf(alt, alt.out.Dug),
	}, pin, nil
}
