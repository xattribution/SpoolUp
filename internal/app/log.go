package app

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"
)

// LogLine is one line of the Bridge's log.
type LogLine struct {
	At    int64  `json:"at"` // unix ms
	Level string `json:"level"`
	Text  string `json:"text"`
}

// logRing keeps the last lines for the Bridge and copies each to stderr.
// What goes in here is what the player sees in the Bridge: never tokens, pair
// codes or the telemetry passphrase.
type logRing struct {
	mu       sync.Mutex
	lines    []LogLine
	next     int
	full     bool
	out      io.Writer
	onChange func()
}

const logLines = 200

func newLogRing(out io.Writer) *logRing {
	return &logRing{lines: make([]LogLine, logLines), out: out}
}

func (l *logRing) add(level, format string, args ...any) {
	text := scrubSecrets(strings.TrimSpace(fmt.Sprintf(format, args...)))
	now := time.Now()
	l.mu.Lock()
	l.lines[l.next] = LogLine{At: now.UnixMilli(), Level: level, Text: text}
	l.next = (l.next + 1) % logLines
	if l.next == 0 {
		l.full = true
	}
	cb := l.onChange
	if l.out != nil {
		fmt.Fprintf(l.out, "%s %-5s %s\n", now.Format("15:04:05.000"), level, text)
	}
	l.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (l *logRing) infof(format string, args ...any)  { l.add("info", format, args...) }
func (l *logRing) warnf(format string, args ...any)  { l.add("warn", format, args...) }
func (l *logRing) errorf(format string, args ...any) { l.add("error", format, args...) }

// snapshot returns the lines, oldest first.
func (l *logRing) snapshot() []LogLine {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.full {
		return append([]LogLine{}, l.lines[:l.next]...)
	}
	out := make([]LogLine, 0, logLines)
	out = append(out, l.lines[l.next:]...)
	return append(out, l.lines[:l.next]...)
}

// secretRe finds a pair code or token in a URL or header, in case one ever
// reaches a log line through an error message: the log is shown in the Bridge
// and goes into diagnostics.
var secretRe = regexp.MustCompile(`(?i)([?&](?:pair|k)=|Bearer\s+)[^\s&"']+`)

func scrubSecrets(s string) string {
	if !strings.ContainsAny(s, "=B") {
		return s
	}
	return secretRe.ReplaceAllString(s, "${1}…")
}
