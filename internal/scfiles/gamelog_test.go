package scfiles

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func appendFile(t *testing.T, path, s string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}

func TestGameLogServiceLines(t *testing.T) {
	dir := t.TempDir()
	in := Install{Channel: "LIVE", Dir: dir}
	path := in.GameLogPath()
	g := NewGameLog(path)
	if f, changed := g.Poll(); changed || f != (GameLogFacts{}) {
		t.Fatalf("no log: %+v %v", f, changed)
	}
	appendFile(t, path, "<2026-12-18T19:00:00.000Z> Log started on Fri Dec 18\r\n<2026-12-18T19:00:01.000Z> [Notice] <GameTelem")
	if f, _ := g.Poll(); f.Service != ServiceUnknown {
		t.Fatalf("a line still being written was read: %+v", f)
	}
	// the rest of the line, written later
	appendFile(t, path, "etry> Local services server is running on 127.0.0.1:29420 [Team_GameServices]\r\n")
	f, changed := g.Poll()
	if !changed || f != (GameLogFacts{Service: ServiceRunning, Port: 29420}) {
		t.Fatalf("running: %+v %v", f, changed)
	}
	if _, changed := g.Poll(); changed {
		t.Fatal("nothing new, yet changed")
	}
	appendFile(t, path, "<x> [Notice] <GameTelemetry> Local services server listens on 0.0.0.0:2942\r\n")
	if f, _ := g.Poll(); !f.External || f.Port != 2942 {
		t.Fatalf("listens on all interfaces: %+v", f)
	}
	// a new session: the game replaces Game.log
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	appendFile(t, path, "<y> [Notice] <GRPC Server> No services configured\n")
	if f, changed := g.Poll(); !changed || f != (GameLogFacts{Service: ServiceNone}) {
		t.Fatalf("a build without the service: %+v %v", f, changed)
	}
	// ports outside 1024..65535 and stray addresses are not taken
	appendFile(t, path, "<z> Local services server is running on 127.0.0.1:80\n")
	if f, _ := g.Poll(); f.Port != 0 || f.Service != ServiceRunning {
		t.Fatalf("port 80: %+v", f)
	}
	appendFile(t, path, "<z> Local services server is running on 192.168.1.20:50051\n")
	if f, _ := g.Poll(); f.Port != 50051 || !f.External {
		t.Fatalf("a LAN address: %+v", f)
	}
	appendFile(t, path, "<z> Local services server stopped\n")
	if f, _ := g.Poll(); f.Service != ServiceStopped {
		t.Fatalf("stopped: %+v", f)
	}
}

func TestGameLogLongLogIsNotReadWhole(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Game.log")
	filler := strings.Repeat("<t> [Notice] <Something> nothing about the service, just noise\r\n", 60000) // ~3.8 MB
	appendFile(t, path, "<a> Local services server is running on 127.0.0.1:3000\r\n"+filler)
	g := NewGameLog(path)
	f, _ := g.Poll()
	if f.Port != 3000 {
		t.Fatalf("the head wasn't read: %+v", f)
	}
	st, _ := os.Stat(path)
	if g.off != st.Size() {
		t.Fatalf("read up to %d of %d", g.off, st.Size())
	}
	// later lines are read from where it left off
	appendFile(t, path, "<b> Local services server is running on 127.0.0.1:3001\r\n")
	if f, _ := g.Poll(); f.Port != 3001 {
		t.Fatalf("the new line: %+v", f)
	}
}
