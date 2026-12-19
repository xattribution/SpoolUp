// Package cargo is SpoolUp Cargo: contracts, cargo lines, runs, stops,
// payouts, learned travel times, the fleet and preferences, kept in the
// shared store with the evidence of every field, and a plan for the run.
//
// It reads; it never presses. Its inputs are the state tree (telemetry, as
// observations the core hands it), Game.log entries, and the player's
// deliberate inputs (commands). It runs on its own goroutine and never sits
// in the press path: the core feeds it without waiting, and a slow plan
// delays nothing but the next view.
package cargo

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"spoolup/internal/gamelog"
	"spoolup/internal/store"
)

// Obs is what the state tree says right now, the part cargo reads. The core
// builds it from the tree (and the frame's game time); zero values are unknown.
type Obs struct {
	At        int64 // game time, unix ms
	HasActor  bool
	Dead      bool
	Loco      string // foot, eva, seat
	UEC       int64
	HasUEC    bool
	LocPath   []string // display names, outermost first
	LocID     string   // the deepest level's id
	Juris     string
	Armistice bool
	Ship      ObsShip
	Contract  *ObsContract // the tracked contract; nil when none is tracked
}

// ObsShip is the vehicle part.
type ObsShip struct {
	Present bool
	Name    string
	Class   string
	Maker   string
	Landed  bool
	QState  string // off, idle, align, travel, cool
	QDest   string // display name
	QETA    float64
	HasETA  bool
	QDist   float64 // m
	HasDist bool
}

// ObsContract is the tracked contract.
type ObsContract struct {
	ID          string // the contract's definition id (shared by repeat accepts)
	Rev         int
	Title       string
	Giver       string
	Obj         string
	Done, Total int
	Ends        int64 // unix ms, 0 none
}

// Options configure an Engine.
type Options struct {
	Store    *store.Store
	Patterns *Patterns
	Places   []PlaceRec
	Ships    *ShipTable
	// Wallet lets cargo read the balance to reconcile payouts. Off, payouts
	// come only from Game.log's "Awarded" lines.
	Wallet func() bool
	// Log turns reading Game.log notices on or off.
	Log func() bool
	// OnView is called (on the engine's goroutine) when the view changed.
	OnView func(*View)
	Now    func() time.Time // wall clock, for when no game time is known
	Logf   func(format string, args ...any)
}

// Engine is SpoolUp Cargo running.
type Engine struct {
	o  Options
	st *store.Store

	obsMu   sync.Mutex
	obs     Obs
	haveObs bool
	obsWake chan struct{}
	logs    chan gamelog.Line
	cmds    chan cmdReq
	view    atomic.Pointer[View]
	dropped atomic.Int64 // log entries dropped because the queue was full

	// Everything below is owned by the engine's goroutine.
	t       tracker
	gaz     *gazetteer
	dirty   dirt
	planRev int
	plan    *planState
	lastPub time.Time
	nowPub  time.Time
}

type dirt struct {
	plan, view, now bool
}

type cmdReq struct {
	c     Command
	reply chan cmdRes
}

type cmdRes struct {
	data any
	err  error
}

// ErrBusy: the engine's queue is full or it has stopped.
var ErrBusy = errors.New("cargo: not running")

// New opens the engine on a store and loads the open run, if any.
func New(o Options) (*Engine, error) {
	if o.Store == nil {
		return nil, errors.New("cargo: no store")
	}
	if o.Patterns == nil {
		return nil, errors.New("cargo: no patterns")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	if o.Wallet == nil {
		o.Wallet = func() bool { return true }
	}
	if o.Log == nil {
		o.Log = func() bool { return true }
	}
	e := &Engine{o: o, st: o.Store, obsWake: make(chan struct{}, 1), logs: make(chan gamelog.Line, 1024),
		cmds: make(chan cmdReq, 16)}
	e.gaz = newGazetteer(e.st, o.Places)
	e.t.init(e)
	e.dirty = dirt{plan: true, view: true, now: true}
	e.publish(true)
	return e, nil
}

// Observe hands the engine the latest observation. It never blocks: only the
// newest observation is kept.
func (e *Engine) Observe(o Obs) {
	e.obsMu.Lock()
	e.obs, e.haveObs = o, true
	e.obsMu.Unlock()
	select {
	case e.obsWake <- struct{}{}:
	default:
	}
}

// Log hands the engine a Game.log entry. It never blocks: when the queue is
// full (the engine stalled) the entry is dropped and counted.
func (e *Engine) Log(l gamelog.Line) {
	select {
	case e.logs <- l:
	default:
		e.dropped.Add(1)
	}
}

// View is the latest view (never nil after New).
func (e *Engine) View() *View { return e.view.Load() }

// Do runs a player's command and returns its answer.
func (e *Engine) Do(ctx context.Context, c Command) (any, error) {
	r := cmdReq{c: c, reply: make(chan cmdRes, 1)}
	select {
	case e.cmds <- r:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case res := <-r.reply:
		return res.data, res.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Run processes inputs until ctx ends, then writes the store out.
func (e *Engine) Run(ctx context.Context) {
	var tick *time.Ticker
	var tickC <-chan time.Time
	defer func() {
		if tick != nil {
			tick.Stop()
		}
	}()
	for {
		// A clock only while a run is open: the countdowns move once a
		// second. With nothing to track the engine sleeps on its channels.
		if want := e.t.run != ""; want && tick == nil {
			tick = time.NewTicker(time.Second)
			tickC = tick.C
		} else if !want && tick != nil {
			tick.Stop()
			tick, tickC = nil, nil
		}
		select {
		case <-ctx.Done():
			return
		case <-e.obsWake:
			e.obsMu.Lock()
			o, ok := e.obs, e.haveObs
			e.obsMu.Unlock()
			if ok {
				e.t.observe(o)
			}
		case l := <-e.logs:
			if e.o.Log() {
				e.t.logEntry(l)
			}
			// Take whatever else is queued before the view is rebuilt.
			for more := true; more; {
				select {
				case l := <-e.logs:
					if e.o.Log() {
						e.t.logEntry(l)
					}
				default:
					more = false
				}
			}
		case r := <-e.cmds:
			data, err := e.do(r.c)
			e.publish(false)
			r.reply <- cmdRes{data, err}
			continue
		case <-tickC:
			e.t.tick()
			e.dirty.now = true
		}
		e.publish(false)
	}
}

// clock is the current game time: the last one seen, moved on by the wall
// clock since.
func (e *Engine) clock() int64 { return e.t.clock() }

// publish rebuilds what changed and hands the view out. The plan is solved
// here, after a batch of inputs, not on each one.
func (e *Engine) publish(force bool) {
	d := e.dirty
	if !force && !d.plan && !d.view && !d.now {
		return
	}
	if d.plan {
		e.replan()
	}
	v := e.buildView()
	e.dirty = dirt{}
	e.view.Store(v)
	if e.o.OnView != nil {
		e.o.OnView(v)
	}
}

// Dropped is how many log entries were dropped because the engine was behind.
func (e *Engine) Dropped() int64 { return e.dropped.Load() }

// Stats for diagnostics.
type Stats struct {
	Run        string `json:"run"`
	Contracts  int    `json:"contracts"`
	Lines      int    `json:"lines"`
	PlanRev    int    `json:"planRev"`
	Solver     string `json:"solver"`
	LogDropped int64  `json:"logDropped"`
}

func (e *Engine) Stats() Stats {
	v := e.View()
	s := Stats{LogDropped: e.Dropped()}
	if v != nil && v.Run != nil {
		s.Run, s.Contracts, s.Lines = v.Run.ID, len(v.Run.Contracts), len(v.Run.Lines)
	}
	if v != nil && v.Plan != nil {
		s.PlanRev, s.Solver = v.Plan.Rev, v.Plan.Solver
	}
	return s
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage("null")
	}
	return b
}
