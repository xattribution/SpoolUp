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

func TestGameLogEntriesJoinContinuationLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Game.log")
	// Already there at the first look: backlog.
	appendFile(t, path, "<2026-12-19T11:00:00.000Z> [Notice] <SHUDEvent_OnNotification> Added notification \"Contract Accepted: Kestrel Freight - Haul\" [31] to queue. New queue size: 1, MissionId: [0d1f6a2e-3b4c-4d5e-8f60-718293a4b5c6], ObjectiveId: [] [Team_CoreGameplayFeatures][Missions][Comms]\r\n")
	g := NewGameLog(path)
	var got []LogLine
	g.OnLine(func(l LogLine) { got = append(got, l) })
	g.Poll() // the entry ends with its tags: whole, out at once
	if len(got) != 1 || !got[0].Backlog || got[0].Tag != "SHUDEvent_OnNotification" || got[0].Level != "Notice" ||
		got[0].At.UTC().Format("15:04:05") != "11:00:00" {
		t.Fatalf("first entry %+v", got)
	}
	// Written while watched: a message broken over two lines, then the next entry.
	appendFile(t, path, "<2026-12-19T11:07:15.449Z> [Notice] <SHUDEvent_OnNotification> Added notification \"Objective Complete: Deliver 64/64 SCU of Scrap to Varga Station\r\n"+
		"<2026-12-19T11:07:15.449Z> : \" [85] to queue. New queue size: 1, MissionId: [0d1f6a2e-3b4c-4d5e-8f60-718293a4b5c6], ObjectiveId: [dropoff_x_0_0] [Team_CoreGameplayFeatures][Missions][Comms]\r\n"+
		"<2026-12-19T11:07:15.500Z> [Notice] <CSCLoadingPlatformManager::LoadEntitiesReference::<lambda_1>::operator ()> Platform manager found [Team_X][Cargo]\r\n")
	g.Poll()
	if len(got) != 3 {
		t.Fatalf("entries %d", len(got))
	}
	e := got[1]
	if e.Backlog || !strings.HasPrefix(e.Text, `Added notification "Objective Complete: Deliver 64/64 SCU of Scrap to Varga Station`+"\n"+`: " [85] to queue.`) {
		t.Fatalf("joined entry %+v", e)
	}
	if len(got) != 3 || got[2].Tag != "" || !strings.Contains(got[2].Text, "Platform manager found") {
		t.Fatalf("an entry whose tag holds angle brackets: %+v", got)
	}
	// A line still missing its end waits one Poll for the rest.
	appendFile(t, path, "<2026-12-19T11:08:00.000Z> [Notice] <SHUDEvent_OnNotification> Added notification \"You've Earned: 2 Rewards\r\n")
	g.Poll()
	if len(got) != 3 {
		t.Fatal("an unfinished entry came out at once")
	}
	g.Poll()
	if len(got) != 4 {
		t.Fatal("an unfinished entry never came out")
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
