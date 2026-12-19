package scfiles

import (
	"bytes"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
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
}

// NewGameLog follows the log at path; nothing is read until Poll.
func NewGameLog(path string) *GameLog { return &GameLog{path: path} }

// Path is the file it follows.
func (g *GameLog) Path() string { return g.path }

// Poll reads what the game added since the last call and returns the facts
// and whether they changed. A new session's log (the game replaces Game.log
// when it starts) starts the facts over; a missing log has none.
func (g *GameLog) Poll() (GameLogFacts, bool) {
	before := g.facts
	st, err := os.Stat(g.path)
	if err != nil {
		g.info, g.off, g.part, g.facts = nil, 0, nil, GameLogFacts{}
		return g.facts, g.facts != before
	}
	if g.info == nil || !os.SameFile(g.info, st) || st.Size() < g.off {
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
			g.line(string(bytes.TrimRight(line, "\r")))
		}
		data = data[i+1:]
	}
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
