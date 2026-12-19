package scfiles

import (
	"bytes"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"spoolup/internal/gamelog"
)

// What the running game's Game.log says about its telemetry service. The
// game writes these lines in its first seconds (seen in logs of real
// sessions):
//
//	<GameTelemetry> Local services server is running on 127.0.0.1:2942
//	<GameTelemetry> Local services server listens on 0.0.0.0:2942   (open to the network)
//	<GRPC Server> No services configured                            (a build without the service)
//
// Only a port number is ever taken from the log, never an address: SpoolUp
// connects to 127.0.0.1 and nothing else.
var (
	logLocalRe   = regexp.MustCompile(`Local services server (is running on|listens on) (\S+?):(\d{1,5})\b`)
	logServiceRe = regexp.MustCompile(`GameTelemetryService\]: (\S+?):(\d{1,5})\b`)
	logNoneRe    = regexp.MustCompile(`<GRPC Server> No services configured|No Star Engine services started`)
)

// Service states in GameLogFacts.
const (
	ServiceUnknown = ""
	ServiceRunning = "running"
	ServiceNone    = "none"
	ServiceStopped = "stopped"
)

// GameLogFacts is what this session's Game.log said about the service.
type GameLogFacts struct {
	Service  string // ServiceUnknown, ServiceRunning, ServiceNone, ServiceStopped
	Port     int    // the port it runs on, 0 when the log didn't say
	External bool   // it listens on every network interface, not only this PC
}

// GameLogPath is the Game.log of the session running from this install.
func (in Install) GameLogPath() string { return child(in.Dir, "Game.log") }

// Reading limits: the service lines come in the first seconds, so a log
// SpoolUp first sees when it is already long is read as its first megabyte
// and its last part, and every later look reads only what was added, at most
// a megabyte at a time.
const (
	logHead     = 1 << 20
	logTail     = 256 << 10
	logChunk    = 1 << 20
	logMaxLine  = 64 << 10
	minLogPort  = 1024
	maxLogPort  = 65535
	logReadSize = 64 << 10
)

// GameLog follows one Game.log as the game writes it. It is not safe for
// concurrent use.
type GameLog struct {
	path  string
	info  os.FileInfo
	off   int64
	part  []byte
	facts GameLogFacts
	// skipPartial drops the first line after a jump into the middle of the log.
	skipPartial bool

	// The entry subscriber (OnLine): the entry being put together, whether it
	// waited through a whole Poll, and whether this Poll is a first look.
	onLine  func(LogLine)
	held    *LogLine
	heldOld bool
	backlog bool
}

// LogLine is one entry of Game.log (see gamelog.Line).
type LogLine = gamelog.Line

// maxEntry caps a joined entry, so a runaway multi-line dump can't grow one.
const maxEntry = 16 << 10

// OnLine calls fn with every entry read from now on, in order, on the
// goroutine that calls Poll. Entries come out once the next one begins, or at
// the end of the Poll after the one in which they were read.
func (g *GameLog) OnLine(fn func(LogLine)) { g.onLine = fn }

// NewGameLog follows the log at path; nothing is read until Poll.
func NewGameLog(path string) *GameLog { return &GameLog{path: path} }

// Path is the file it follows.
func (g *GameLog) Path() string { return g.path }

// Poll reads what the game added since the last call and returns the facts
// and whether they changed. A new session's log (the game replaces Game.log
// when it starts) starts the facts over; a missing log has none.
func (g *GameLog) Poll() (GameLogFacts, bool) {
	before := g.facts
	defer g.flushHeld()
	g.backlog = false
	st, err := os.Stat(g.path)
	if err != nil {
		g.info, g.off, g.part, g.facts = nil, 0, nil, GameLogFacts{}
		return g.facts, g.facts != before
	}
	if g.info == nil || !os.SameFile(g.info, st) || st.Size() < g.off {
		// A log written before this first look is backlog; a log the game
		// replaced while SpoolUp watched (a new session) is read as it comes.
		g.backlog = g.info == nil
		g.emitHeld()
		g.off, g.part, g.facts, g.skipPartial = 0, nil, GameLogFacts{}, false
		g.info = st
		if st.Size() > logHead+logTail {
			// A long log: its head now, then only its end.
			g.read(0, logHead)
			g.part = nil
			g.off = st.Size() - logTail
			g.skipPartial = true
		}
	}
	g.info = st
	if n := st.Size() - g.off; n > 0 {
		g.read(g.off, min(n, logChunk))
	}
	return g.facts, g.facts != before
}

// read reads n bytes at off and feeds the whole lines to line.
func (g *GameLog) read(off, n int64) {
	f, err := os.Open(g.path)
	if err != nil {
		return
	}
	defer f.Close()
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return
	}
	buf := make([]byte, logReadSize)
	left := n
	for left > 0 {
		k, err := f.Read(buf[:min(int64(len(buf)), left)])
		if k > 0 {
			left -= int64(k)
			g.off = off + (n - left)
			g.feed(buf[:k])
		}
		if err != nil {
			return // io.EOF: the game hasn't written more yet
		}
	}
}

// feed splits data into lines, keeping a line the game is still writing for
// the next read.
func (g *GameLog) feed(data []byte) {
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			if len(g.part)+len(data) <= logMaxLine {
				g.part = append(g.part, data...)
			}
			return
		}
		line := data[:i]
		if len(g.part) > 0 {
			line = append(g.part, line...)
			g.part = g.part[:0]
		}
		if g.skipPartial {
			// the first line after a jump into the log is only a piece of one
			g.skipPartial = false
		} else {
			s := string(bytes.TrimRight(line, "\r"))
			g.line(s)
			if g.onLine != nil {
				g.entry(s)
			}
		}
		data = data[i+1:]
	}
}

// entryRe: "<time> [Level] <Tag> text". The tag may hold spaces and
// punctuation ("<Local Route Guard - Server Rerouted>", "<CEntity::OnOwnerRemoved>").
var entryRe = regexp.MustCompile(`^<([^>]{10,40})> \[(\w+)\] <([^<>]{1,120})> ?(.*)$`)

var levelRe = regexp.MustCompile(`^<([^>]{10,40})> \[(\w+)\] (.*)$`)

// contRe: a continuation line, "<time> text" with no level.
var contRe = regexp.MustCompile(`^<(\d{4}-\d\d-\d\dT[^>]{6,30})> ?(.*)$`)

// entry puts the physical line s into an entry: a new one when it has a
// level, else the rest of the one being put together.
func (g *GameLog) entry(s string) {
	if m := entryRe.FindStringSubmatch(s); m != nil {
		g.emitHeld()
		at, _ := time.Parse(time.RFC3339Nano, m[1])
		g.held = &LogLine{At: at, Level: m[2], Tag: m[3], Text: m[4], Backlog: g.backlog}
		g.heldOld = false
		return
	}
	if m := levelRe.FindStringSubmatch(s); m != nil {
		// A level but a tag this reader can't take apart ("<…<lambda_1>…>"):
		// still a new entry, so it isn't glued to the one before.
		g.emitHeld()
		at, _ := time.Parse(time.RFC3339Nano, m[1])
		g.held = &LogLine{At: at, Level: m[2], Text: m[3], Backlog: g.backlog}
		g.heldOld = false
		return
	}
	if g.held == nil {
		return // a stray piece before the first entry we saw
	}
	rest := s
	if m := contRe.FindStringSubmatch(s); m != nil {
		rest = m[2]
	}
	if len(g.held.Text)+1+len(rest) <= maxEntry {
		g.held.Text += "\n" + rest
	}
}

func (g *GameLog) emitHeld() {
	if g.held != nil && g.onLine != nil {
		h := *g.held
		g.held = nil
		g.onLine(h)
	}
	g.held = nil
}

// flushHeld lets the last entry out once it has waited a whole Poll: the
// game writes a message's continuation lines together with its first, so an
// entry still alone a Poll later has none.
func (g *GameLog) flushHeld() {
	if g.held == nil {
		return
	}
	// A line that ends with its tags ("…[Team_X][Missions][Comms]") is whole:
	// the game writes those last. Out it goes now rather than a Poll later.
	if g.heldOld || strings.HasSuffix(strings.TrimSpace(g.held.Text), "]") {
		g.emitHeld()
		return
	}
	g.heldOld = true
}

func (g *GameLog) line(s string) {
	switch {
	case strings.Contains(s, "Local services server"):
		if m := logLocalRe.FindStringSubmatch(s); m != nil {
			g.facts.Service = ServiceRunning
			if p, err := strconv.Atoi(m[3]); err == nil && p >= minLogPort && p <= maxLogPort {
				g.facts.Port = p
			}
			if m[1] == "listens on" || m[2] != "127.0.0.1" {
				g.facts.External = true
			}
		} else if strings.Contains(s, "Local services server stopped") {
			g.facts.Service = ServiceStopped
		}
	case strings.Contains(s, "[sc.game.telemetry.v1.GameTelemetryService]:"):
		// Star Citizen 5.0 lists each service with its address under
		// "<GRPC Server> Services configured":
		//	   [sc.game.telemetry.v1.GameTelemetryService]: 127.0.0.1:2942 [Insecure]
		if m := logServiceRe.FindStringSubmatch(s); m != nil {
			g.facts.Service = ServiceRunning
			if p, err := strconv.Atoi(m[2]); err == nil && p >= minLogPort && p <= maxLogPort {
				g.facts.Port = p
			}
			if m[1] != "127.0.0.1" {
				g.facts.External = true
			}
		}
	case logNoneRe.MatchString(s):
		g.facts.Service = ServiceNone
	}
}
