// Package mockgame is a fake Star Citizen telemetry service: the game's
// GameTelemetryService over cleartext HTTP/2, fed by a small simulation of a
// ship and a player. It is for tests, demos and working on SpoolUp without the
// game running.
package mockgame

import (
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"spoolup/internal/telemetry"
)

const servicePath = "/sc.game.telemetry.v1.GameTelemetryService/"

// Options configure a Server.
type Options struct {
	// Passphrase is what clients must send. Empty means the game has no
	// passphrase yet, so every call fails with UNAVAILABLE.
	Passphrase string
	// Scenario names the script the world plays (see Scenarios); "" is idle.
	Scenario string
	// Actions lets clients use TriggerGameAction, like the game's
	// server.game.telemetry.trigger.actions.enabled.
	Actions bool
	// Hz is frames per second, 20 when 0.
	Hz float64
	// NoDebug leaves GameFrame.debug out, as with
	// server.game.telemetry.debug.displayinfo = 0.
	NoDebug bool
	// Unspawned starts on the loading screen with no character, as the game
	// does after it connects: the action list is empty until Spawn.
	Unspawned bool
	// Speed runs the simulated clock this many times faster than real time
	// (tests); 1 when 0.
	Speed float64
	// GameLog is where the haul scenario writes its Game.log ("" none).
	GameLog string
	// Logf receives one line per TriggerGameAction and per stream; nil
	// discards them.
	Logf func(format string, args ...any)
}

// Server is a running mock game.
type Server struct {
	opt      Options
	sim      *Sim
	ln       net.Listener
	srv      *http.Server
	interval time.Duration
	speed    float64
	stop     chan struct{}
	ran      chan struct{}
	stopOnce sync.Once

	mu        sync.Mutex
	pass      string
	actions   bool
	listEmpty bool
	listCalls int
	fails     []time.Time
	throttled time.Time
	tick      chan struct{} // closed and replaced on every tick
	cur       published
}

// published is the current frame, encoded once for every stream: with and
// without the contract details, since each stream gets the details once per
// revision.
type published struct {
	seq         uint64
	withDetails []byte
	plain       []byte
	rev         uint32
	contract    bool
}

// Start listens on addr ("127.0.0.1:0" picks a free port) and starts the
// simulation.
func Start(addr string, opt Options) (*Server, error) {
	sim, err := NewSim(opt.Scenario)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	hz := opt.Hz
	if hz <= 0 {
		hz = 20
	}
	s := &Server{
		opt:      opt,
		sim:      sim,
		ln:       ln,
		interval: time.Duration(float64(time.Second) / hz),
		speed:    max(opt.Speed, 1),
		stop:     make(chan struct{}),
		ran:      make(chan struct{}),
		pass:     opt.Passphrase,
		actions:  opt.Actions,
		tick:     make(chan struct{}),
	}
	if opt.GameLog != "" {
		if err := sim.SetGameLog(opt.GameLog); err != nil {
			ln.Close()
			return nil, err
		}
	}
	if opt.Unspawned {
		sim.Set(func(w *World) {
			w.GameState, w.HasActor = telemetry.Loading, false
			w.events = nil
		})
	}
	var protos http.Protocols
	protos.SetUnencryptedHTTP2(true)
	s.srv = &http.Server{Handler: s, Protocols: &protos, ReadHeaderTimeout: 10 * time.Second}
	s.publish()
	go func() { _ = s.srv.Serve(ln) }()
	go s.run()
	return s, nil
}

// Addr is the address the server listens on.
func (s *Server) Addr() string { return s.ln.Addr().String() }

// Sim is the simulation behind the server, for steering it.
func (s *Server) Sim() *Sim { return s.sim }

// SetPassphrase changes the passphrase, as the player's Regenerate does: open
// streams end with UNAUTHENTICATED before their next frame.
func (s *Server) SetPassphrase(p string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pass = p
}

// Spawn puts the character into the world: the game state becomes IN_GAME,
// the actor appears and the frame carries ACTOR_SPAWN.
func (s *Server) Spawn() {
	s.sim.Set(func(w *World) {
		w.GameState, w.HasActor = telemetry.InGame, true
		w.Event(telemetry.EventSpawn)
	})
}

// SetListEmpty makes ListTriggerableActions answer an empty list even in
// the world, as the game does for a while after spawning.
func (s *Server) SetListEmpty(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listEmpty = on
}

// ListCalls is how many times ListTriggerableActions was asked.
func (s *Server) ListCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listCalls
}

// SetActions turns TriggerGameAction on or off.
func (s *Server) SetActions(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.actions = on
}

// Close stops the server and drops every connection, as quitting the game does.
func (s *Server) Close() error {
	var err error
	s.stopOnce.Do(func() {
		close(s.stop)
		err = s.srv.Close()
		<-s.ran
	})
	return err
}

func (s *Server) logf(format string, args ...any) {
	if s.opt.Logf != nil {
		s.opt.Logf(format, args...)
	}
}

func (s *Server) run() {
	defer close(s.ran)
	t := time.NewTicker(s.interval)
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
		}
		s.sim.Step(time.Duration(float64(s.interval) * s.speed))
		s.publish()
	}
}

func (s *Server) publish() {
	sim := s.sim
	sim.mu.Lock()
	seq := sim.seq
	s.mu.Lock()
	fresh := s.cur.plain == nil || s.cur.seq != seq
	s.mu.Unlock()
	var p published
	if fresh {
		withDetails, plain := sim.frame(true), sim.frame(false)
		if s.opt.NoDebug {
			withDetails.Game.Debug, plain.Game.Debug = nil, nil
		}
		p = published{seq: seq, withDetails: withDetails.Marshal(), plain: plain.Marshal(),
			rev: sim.rev, contract: sim.w.Contract != nil}
	}
	sim.mu.Unlock()

	s.mu.Lock()
	if fresh {
		s.cur = p
	}
	close(s.tick)
	s.tick = make(chan struct{})
	s.mu.Unlock()
}

// authorize checks a call the way the game does: no passphrase yet is
// UNAVAILABLE, a wrong one UNAUTHENTICATED, and after a burst of wrong ones
// every call is RESOURCE_EXHAUSTED for a second.
func (s *Server) authorize(r *http.Request) (telemetry.Code, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if s.pass == "" {
		return telemetry.CodeUnavailable, "game telemetry has no passphrase yet"
	}
	if now.Before(s.throttled) {
		return telemetry.CodeResourceExhausted, "too many wrong passphrases, try again shortly"
	}
	if s.admits(r.Header.Get("Authorization")) {
		return telemetry.CodeOK, ""
	}
	keep := s.fails[:0]
	for _, t := range s.fails {
		if now.Sub(t) < time.Second {
			keep = append(keep, t)
		}
	}
	s.fails = append(keep, now)
	if len(s.fails) >= 5 {
		s.throttled = now.Add(time.Second)
		s.fails = s.fails[:0]
	}
	return telemetry.CodeUnauthenticated, "Missing or wrong telemetry passphrase. Send 'authorization: Bearer <passphrase>'"
}

// admits needs s.mu held.
func (s *Server) admits(header string) bool {
	want := "Bearer " + s.pass
	return s.pass != "" && subtle.ConstantTimeCompare([]byte(header), []byte(want)) == 1
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc") {
		http.Error(w, "this port speaks gRPC", http.StatusUnsupportedMediaType)
		return
	}
	// gRPC requires it, and a real gRPC server may refuse calls without it.
	if r.Header.Get("Te") != "trailers" {
		trailersOnly(w, telemetry.CodeInternal, "te: trailers is required")
		return
	}
	body, err := readMessage(r.Body)
	if err != nil {
		trailersOnly(w, telemetry.CodeInternal, err.Error())
		return
	}
	switch strings.TrimPrefix(r.URL.Path, servicePath) {
	case "TelemetryStream":
		s.serveStream(w, r)
	case "ListTriggerableActions":
		s.serveList(w, r)
	case "TriggerGameAction":
		s.serveTrigger(w, r, body)
	default:
		trailersOnly(w, telemetry.CodeUnimplemented, "unknown method "+r.URL.Path)
	}
}

func readMessage(body io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(body, 1<<16))
	if err != nil {
		return nil, err
	}
	if len(b) < 5 {
		return nil, errors.New("no request message")
	}
	if b[0] != 0 {
		return nil, errors.New("compressed request, but no compression was negotiated")
	}
	n := binary.BigEndian.Uint32(b[1:5])
	if uint64(n) != uint64(len(b)-5) {
		return nil, errors.New("request length does not match its body")
	}
	return b[5:], nil
}

func trailersOnly(w http.ResponseWriter, code telemetry.Code, msg string) {
	h := w.Header()
	h.Set("Content-Type", "application/grpc")
	h.Set("Grpc-Status", strconv.Itoa(int(code)))
	if msg != "" {
		h.Set("Grpc-Message", telemetry.EncodeGRPCMessage(msg))
	}
	w.WriteHeader(http.StatusOK)
}

func startResponse(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/grpc")
	w.WriteHeader(http.StatusOK)
}

func finish(w http.ResponseWriter, code telemetry.Code, msg string) {
	h := w.Header()
	h.Set(http.TrailerPrefix+"Grpc-Status", strconv.Itoa(int(code)))
	if msg != "" {
		h.Set(http.TrailerPrefix+"Grpc-Message", telemetry.EncodeGRPCMessage(msg))
	}
}

func appendFrame(buf, msg []byte) []byte {
	var hdr [5]byte
	binary.BigEndian.PutUint32(hdr[1:], uint32(len(msg)))
	return append(append(buf[:0], hdr[:]...), msg...)
}

func (s *Server) serveUnary(w http.ResponseWriter, msg any) {
	startResponse(w)
	_, _ = w.Write(appendFrame(nil, telemetry.Marshal(msg)))
	finish(w, telemetry.CodeOK, "")
}

func (s *Server) serveStream(w http.ResponseWriter, r *http.Request) {
	code, msg := s.authorize(r)
	if code != telemetry.CodeOK && code != telemetry.CodeUnauthenticated {
		trailersOnly(w, code, msg)
		return
	}
	auth := r.Header.Get("Authorization")
	rc := http.NewResponseController(w)
	startResponse(w)
	_ = rc.Flush()
	if code == telemetry.CodeUnauthenticated {
		// Like the game: the stream opens, then ends before its first frame.
		finish(w, code, msg)
		return
	}
	s.logf("mockgame: stream opened from %s", r.RemoteAddr)
	defer s.logf("mockgame: stream from %s closed", r.RemoteAddr)

	var (
		buf     []byte
		lastRev uint32
		sentRev bool
	)
	for {
		s.mu.Lock()
		next := s.tick
		cur := s.cur
		ok := s.admits(auth)
		s.mu.Unlock()
		if !ok {
			finish(w, telemetry.CodeUnauthenticated, "the telemetry passphrase changed")
			return
		}
		out := cur.plain
		if cur.contract && (!sentRev || cur.rev != lastRev) {
			out, lastRev, sentRev = cur.withDetails, cur.rev, true
		}
		buf = appendFrame(buf, out)
		if _, err := w.Write(buf); err != nil {
			return
		}
		if err := rc.Flush(); err != nil {
			return
		}
		select {
		case <-next:
		case <-r.Context().Done():
			return
		case <-s.stop:
			return
		}
	}
}

func (s *Server) serveList(w http.ResponseWriter, r *http.Request) {
	if code, msg := s.authorize(r); code != telemetry.CodeOK {
		trailersOnly(w, code, msg)
		return
	}
	s.mu.Lock()
	s.listCalls++
	empty := s.listEmpty
	s.mu.Unlock()
	// Like the game: nothing is triggerable until the character is in the world.
	w0 := s.sim.Snapshot()
	if empty || w0.GameState != telemetry.InGame || !w0.HasActor {
		s.serveUnary(w, &telemetry.ListActionsResponse{})
		return
	}
	s.serveUnary(w, &telemetry.ListActionsResponse{Actions: actionList})
}

func (s *Server) serveTrigger(w http.ResponseWriter, r *http.Request, body []byte) {
	if code, msg := s.authorize(r); code != telemetry.CodeOK {
		trailersOnly(w, code, msg)
		return
	}
	var req telemetry.TriggerRequest
	if err := telemetry.Unmarshal(body, &req); err != nil {
		trailersOnly(w, telemetry.CodeInvalidArgument, err.Error())
		return
	}
	var hold uint32
	if req.HoldMs != nil {
		hold = *req.HoldMs
	}
	s.mu.Lock()
	enabled := s.actions
	s.mu.Unlock()
	if !enabled {
		s.logf("mockgame: TriggerGameAction %s refused: actions are turned off", req.ActionName)
		trailersOnly(w, telemetry.CodePermissionDenied, "game telemetry actions are turned off (server.game.telemetry.trigger.actions.enabled = 0)")
		return
	}
	st, msg := s.sim.Trigger(req.ActionName, hold)
	if hold > 0 {
		s.logf("mockgame: TriggerGameAction %s hold %d ms -> %s", req.ActionName, hold, st)
	} else {
		s.logf("mockgame: TriggerGameAction %s -> %s", req.ActionName, st)
	}
	s.serveUnary(w, &telemetry.TriggerResponse{Status: st, Message: msg})
}
