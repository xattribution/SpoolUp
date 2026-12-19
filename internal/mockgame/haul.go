package mockgame

import (
	"fmt"
	"os"
	"strings"
	"time"

	"spoolup/internal/telemetry"
)

// The haul scenario is a cargo run for SpoolUp Cargo: three contracts
// accepted at Area18 (Game.log lines plus the tracked contract in
// telemetry), a quantum jump to Baijini Point and a delivery paid in full,
// a contract that fails, a jump to GrimHEX, a death there with cargo
// aboard, and a delivery paid short. Every name, id and amount is invented;
// the log lines have the shape of real Game.log notification lines.
//
// The game writes Game.log; the mock writes it to Options.GameLog when set.

// Sim's log file: lines go out as the scenario writes them.
type gameLog struct {
	path string
	n    int // notification counter, as the game numbers them
}

// SetGameLog makes the sim write Game.log lines to path ("" stops). The
// file is started fresh, as the game does at launch.
func (s *Sim) SetGameLog(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if path == "" {
		s.glog = nil
		return nil
	}
	head := fmt.Sprintf("<%s> Log started on %s\r\n", s.gameTime().UTC().Format("2006-01-02T15:04:05.000Z"), s.gameTime().UTC().Format(time.ANSIC))
	if err := os.WriteFile(path, []byte(head), 0o644); err != nil {
		return err
	}
	s.glog = &gameLog{path: path}
	return nil
}

// logLine appends one entry; a text with line breaks is written the way
// the game does it: each further line gets the timestamp and nothing else.
func (s *Sim) logLine(level, tag, text string) {
	if s.glog == nil {
		return
	}
	ts := "<" + s.gameTime().UTC().Format("2006-01-02T15:04:05.000Z") + ">"
	lines := strings.Split(text, "\n")
	var b strings.Builder
	fmt.Fprintf(&b, "%s [%s] <%s> %s\r\n", ts, level, tag, lines[0])
	for _, l := range lines[1:] {
		fmt.Fprintf(&b, "%s %s\r\n", ts, l)
	}
	f, err := os.OpenFile(s.glog.path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return
	}
	f.WriteString(b.String())
	f.Close()
}

const zeroMission = "00000000-0000-0000-0000-000000000000"

// notify writes a notification as SHUDEvent_OnNotification does.
func (s *Sim) notify(msg, mission, objective string) {
	if s.glog == nil {
		return
	}
	s.glog.n++
	text := fmt.Sprintf("Added notification \"%s\" [%d] to queue. New queue size: 1, MissionId: [%s], ObjectiveId: [%s] [Team_CoreGameplayFeatures][Missions][Comms]",
		msg, s.glog.n, mission, objective)
	s.logLine("Notice", "SHUDEvent_OnNotification", text)
}

// missionID is a stable, invented MissionId per contract and loop of the
// scenario (a new loop is a new accept).
func (s *Sim) missionID(n int) string {
	return fmt.Sprintf("%08x-5a1e-4c0d-8e%02x-%012x", 0x0c0ffee0+n, s.loops%256, 0xa11ce0+n*7919)
}

// haulScript: what the run does, second by second (scenario time).
func haulScript() *script {
	type contract struct {
		n                 int
		title, giver, cid string
		cargo, place      string
		scu               int
		pay, paid         int64
		dueMin            float64
	}
	a := contract{n: 1, title: "Kestrel Freight - Medical Haul", giver: "Kestrel Freight", cid: "KestrelFreight_Haul_Local",
		cargo: "Medical Supplies", place: "Baijini Point", scu: 32, pay: 41_500, paid: 41_500, dueMin: 40}
	b := contract{n: 2, title: "Ardent Supply - Scrap Run", giver: "Ardent Supply", cid: "ArdentSupply_Scrap",
		cargo: "Scrap", place: "GrimHEX", scu: 10, pay: 30_000, paid: 25_000, dueMin: 60}
	c := contract{n: 3, title: "Hollis Courier - Waste Run", giver: "Hollis Courier", cid: "HollisCourier_Waste",
		cargo: "Waste", place: "New Babbage", scu: 4, pay: 9_000, dueMin: 30}
	obj := func(k contract, done int) string {
		return fmt.Sprintf("Deliver %d/%d SCU of %s to %s", done, k.scu, k.cargo, k.place)
	}
	oid := func(s *Sim, k contract) string { return "dropoff_" + s.missionID(k.n) + "_0_0" }
	accept := func(k contract) func(s *Sim) {
		return func(s *Sim) {
			s.notify("Contract Accepted: "+k.title, s.missionID(k.n), "")
			s.notify("New Objective: "+obj(k, 0), s.missionID(k.n), oid(s, k))
		}
	}
	track := func(k contract, done int) func(s *Sim) {
		return func(s *Sim) {
			c := &Contract{ID: k.cid, Title: k.title, Giver: k.giver, Objective: obj(k, 0), Total: 1, Done: uint32(done),
				EndsAtUnixMs: s.haulStart.Add(time.Duration(k.dueMin * float64(time.Minute))).UnixMilli()}
			if done > 0 {
				c.Objective = ""
			}
			s.w.Contract = c
		}
	}
	deliver := func(k contract) func(s *Sim) {
		return func(s *Sim) {
			s.notify("Objective Complete: "+obj(k, k.scu)+"\n: ", s.missionID(k.n), oid(s, k))
			s.notify("Contract Complete: "+k.title, s.missionID(k.n), "")
		}
	}
	award := func(k contract) func(s *Sim) {
		return func(s *Sim) {
			s.notify(fmt.Sprintf("Awarded %s aUEC", commas(k.pay)), zeroMission, "")
			s.w.UEC += k.paid
		}
	}
	takeOff := func(s *Sim) {
		sh := &s.w.Ship
		sh.Landed = false
		sh.TargetAlt, sh.TargetSpeed = sh.Ground+40, 30
		s.setGear(false)
	}
	leaveTo := func(path []Place, juris Place) func(s *Sim) {
		return func(s *Sim) {
			s.w.Location = append([]Place(nil), path...)
			j := juris
			s.w.Jurisdiction = &j
			s.w.Armistice = false
			s.w.Ship.NearPlanet = false
			s.w.Ship.TargetSpeed = 900
		}
	}
	jump := func(to Place, dist, secs float64) func(s *Sim) {
		return func(s *Sim) {
			t := to
			sh := &s.w.Ship
			sh.Q.Target, sh.Q.TargetDistance, sh.Q.TravelTime = &t, dist, secs
			s.w.Operator = telemetry.OperatorQuantum
			s.startAlign()
		}
	}
	land := func(s *Sim) {
		sh := &s.w.Ship
		s.setGear(true)
		sh.Landed, sh.TargetSpeed, sh.Speed = true, 0, 0
		s.w.Operator = telemetry.OperatorFlight
	}
	return &script{name: "haul", length: 150, cues: []cue{
		{0, func(s *Sim) {
			s.reset(false)
			s.loops++
			s.haulStart = s.gameTime()
			s.logLine("Notice", "GameTelemetry", "Local services server is running on 127.0.0.1:2942 [Team_GameServices]")
		}},
		{2, accept(a)},
		{3, track(a, 0)},
		{4, accept(b)},
		{6, accept(c)},
		{10, takeOff},
		{13, leaveTo([]Place{stanton, arccorp}, jArcCorp)},
		{18, jump(baijini, 2.95e8, 18)},
		{26, func(s *Sim) { s.engage() }},
		// arrive() puts the ship at Baijini Point when the 18 s jump ends (44).
		{48, land},
		{54, deliver(a)},
		{54.2, award(a)},
		{56, track(a, 1)},
		{58, func(s *Sim) { s.w.Contract = nil }},
		{62, func(s *Sim) {
			s.notify("Contract Failed: "+c.title, s.missionID(c.n), "")
		}},
		{66, takeOff},
		{69, leaveTo([]Place{stanton, arccorp}, jArcCorp)},
		{72, jump(grimhex, 4.1e8, 20)},
		{80, func(s *Sim) { s.engage() }},
		// The 20 s jump ends at GrimHEX (100).
		{104, land},
		{106, func(s *Sim) {
			w := &s.w
			w.Health, w.Dead = 0, true
			w.Event(telemetry.EventDead)
			w.Stand(false)
		}},
		{112, func(s *Sim) {
			w := &s.w
			w.Dead, w.Health = false, 1
			w.Location = []Place{stanton, crusader, yela, grimhex}
			j := jCrusader
			w.Jurisdiction = &j
			w.Armistice = true
			w.Event(telemetry.EventRespawn)
		}},
		{116, func(s *Sim) { s.w.Sit() }},
		{122, deliver(b)},
		{122.2, award(b)},
		{140, func(s *Sim) {}},
	}}
}

func commas(n int64) string {
	s := fmt.Sprint(n)
	var out []byte
	for i := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	return string(out)
}
