package winui

import (
	"math"
	"strings"
	"testing"

	"spoolup/internal/app"
)

func baseStatus() *app.Status {
	st := &app.Status{Core: "3.0.0", URLs: []string{"http://192.168.1.20:8765"}}
	st.Pair.URL = "http://192.168.1.20:8765/?pair=1a2b3c4d"
	st.Game.Installs = []app.StatusInstall{{Channel: "LIVE", Version: "5.0.0"}}
	st.Game.Channel, st.Game.Version = "LIVE", "5.0.0"
	st.Telemetry.State = "off"
	st.Keys.OK, st.Keys.Binds, st.Keys.Custom = true, 241, 12
	st.Network.Firewall = "ok"
	return st
}

func row(rs []rowView, id string) rowView {
	for _, r := range rs {
		if r.ID == id {
			return r
		}
	}
	return rowView{}
}

func TestRowsAskOnlyForWhatNeedsDoing(t *testing.T) {
	en := newTr("en")
	st := baseStatus()
	rs := rows(st, en)
	if r := row(rs, "telemetry"); r.State != "todo" || r.Action == nil || r.Action.ID != "tel.on" {
		t.Errorf("live data off: %+v", r)
	}
	for _, id := range []string{"game", "keys", "network"} {
		if r := row(rs, id); r.State != "done" || r.Action != nil {
			t.Errorf("%s should be done without a button: %+v", id, r)
		}
	}
	if v := row(rs, "keys").Value; v != "241 binds · 12 yours" {
		t.Errorf("keys value %q", v)
	}

	st.Telemetry.State, st.Telemetry.Triggerable = "live", 191
	if r := row(rows(st, en), "telemetry"); r.State != "done" || r.Value != "Live · 191 actions" || r.Action != nil {
		t.Errorf("live: %+v", r)
	}

	// the game answers every trigger FAILED: its Game Telemetry Actions option is off
	st.Telemetry.Detail = "actions-off"
	if r := row(rows(st, en), "telemetry"); r.State != "warn" || r.Value != "Game actions off" || r.Action == nil || r.Action.ID != "tel.on" {
		t.Errorf("actions off: %+v", r)
	}
	st.Telemetry.ActionsInFile = true // turned on in user.cfg, the game hasn't read it yet
	if r := row(rows(st, en), "telemetry"); r.Value != "Game actions off · Restart the game" || r.Action != nil {
		t.Errorf("actions off, on in the file: %+v", r)
	}

	st = baseStatus()
	st.Game.Running, st.Telemetry.EnabledInFile, st.Telemetry.NeedPassphrase = true, true, true
	if r := row(rows(st, en), "telemetry"); r.Pass || r.State != "warn" || r.Action == nil || r.Action.ID != "tel.on" {
		t.Errorf("no passphrase: %+v", r)
	}
	if v := link(st, en); v.Game.Value != "Setup not finished" {
		t.Errorf("game node %+v", v.Game)
	}
	// Finish wrote one while the game runs: only a restart is left, even when
	// the game refuses it until then.
	st.Telemetry.NeedPassphrase, st.Telemetry.Restart, st.Telemetry.State = false, true, "denied"
	if r := row(rows(st, en), "telemetry"); r.Pass || r.Action != nil || r.Value != "On · restart Star Citizen" {
		t.Errorf("restart: %+v", r)
	}
	st.Telemetry.Restart = false
	if r := row(rows(st, en), "telemetry"); !r.Pass || r.State != "warn" {
		t.Errorf("refused: %+v", r)
	}

	st = baseStatus()
	st.Game.Installs = nil
	if r := row(rows(st, en), "game"); r.Action == nil || r.Action.ID != "game.locate" {
		t.Errorf("no game: %+v", r)
	}

	st = baseStatus()
	st.Network.Public, st.Network.Name = true, "Home Wi-Fi"
	if r := row(rows(st, en), "network"); r.State != "done" || r.Action != nil {
		t.Errorf("a Public network that lets SpoolUp through: %+v", r)
	}
	if v := link(st, en); v.W1.State == stBad || v.Attn {
		t.Errorf("a Public network blocks the link: %+v", v)
	}
	st.Network.Firewall = "blocked"
	if r := row(rows(st, en), "network"); r.State != "warn" || r.Action == nil || r.Action.ID != "net.fix" {
		t.Errorf("blocked: %+v", r)
	}
}

func TestLinkAndHeadline(t *testing.T) {
	en := newTr("en")
	st := baseStatus()
	v := link(st, en)
	if v.Dev.Value != "None" || v.Line != "Scan the code to add a device" || v.Attn {
		t.Errorf("fresh: %+v", v)
	}
	st.Devices = []app.StatusDevice{{ID: "a", Name: "iPad", Online: true}, {ID: "b", Name: "Pixel 8", Online: true},
		{ID: "c", Name: "This PC", Local: true}}
	st.Game.Running, st.Telemetry.State = true, "live"
	v = link(st, en)
	if v.Dev.Value != "2 connected" || v.Dev.Badge != 2 || v.W1.State != stLive || v.W2.Tag != "Live" {
		t.Errorf("live: %+v", v)
	}
	if v.Line != "2 devices connected · Star Citizen live" {
		t.Errorf("line %q", v.Line)
	}
	st.Pending = []app.StatusPending{{ID: "p", Name: "Galaxy Tab", PIN: "4821"}}
	v = link(st, en)
	if v.Line != "Galaxy Tab wants to connect" || !v.Attn || v.Core.State != stAttn {
		t.Errorf("pending: %+v", v)
	}
	if de := link(st, newTr("de")); de.Line != "Galaxy Tab möchte sich verbinden" {
		t.Errorf("German line %q", de.Line)
	}
}

func TestWords(t *testing.T) {
	for k, row := range words {
		for i, s := range row {
			if s == "" {
				t.Errorf("%s[%d] is empty", k, i)
			}
		}
		// Plural forms come in pairs.
		if strings.HasSuffix(k, "#one") {
			if _, ok := words[strings.TrimSuffix(k, "#one")+"#other"]; !ok {
				t.Errorf("%s has no #other", k)
			}
		}
	}
	en, fr := newTr("en"), newTr("fr")
	if en.T("actions", "n", 1) != "1 action" || en.T("actions", "n", 3) != "3 actions" || fr.T("actions", "n", 0) != "0 action" {
		t.Error("plurals")
	}
	if newTr("xx").T("log") != "Log" || en.T("no.such.key") != "no.such.key" {
		t.Error("fallbacks")
	}
	if g := PendingText("es", "Pixel", "4821"); g != "Pixel quiere conectarse · 4821" {
		t.Error(g)
	}
}

func TestPathParsing(t *testing.T) {
	segs, err := parsePath("M2 3h4v-2l1.5.5c1 1 2 2 3 3s1 1 2 2Q5 5 6 6t1 1z")
	if err != nil {
		t.Fatal(err)
	}
	ops := ""
	for _, s := range segs {
		ops += string(s.Op)
	}
	if ops != "MLLLCCCCZ" {
		t.Fatalf("ops %s", ops)
	}
	if p := segs[2].P[0]; p != (pt{6, 1}) {
		t.Errorf("relative v: %v", p)
	}
	if p := segs[3].P[0]; p != (pt{7.5, 1.5}) {
		t.Errorf("packed numbers: %v", p)
	}
	// A half circle as an arc ends where it says, through two quarter cubics.
	segs, err = parsePath("M0 10A10 10 0 0 1 20 10")
	if err != nil || len(segs) != 3 {
		t.Fatalf("arc: %v %v", segs, err)
	}
	if e := segs[2].P[2]; math.Abs(e.X-20) > 1e-9 || math.Abs(e.Y-10) > 1e-9 {
		t.Errorf("arc end %v", e)
	}
	if mid := segs[1].P[2]; math.Abs(mid.X-10) > 1e-6 || math.Abs(mid.Y-0) > 1e-6 {
		t.Errorf("arc middle %v (sweep 1 goes over the top)", mid)
	}
	if _, err := parsePath("10 10"); err == nil {
		t.Error("numbers before a command parsed")
	}
}

func TestEveryIconTheWindowUsesParses(t *testing.T) {
	for _, n := range []string{"devices", "game", "plugin", "monitor", "info", "pencil", "trash", "refresh", "copy", "bulb", "gear",
		"shield", "wifi", "keyboard", "pulse", "external", "plus", "radar", "github", "doc",
		"phone", "tablet", "streamdeck", "check", "close", "folder", "power", "warning", "chevron-down"} {
		ic := icon(n)
		if ic == nil || len(ic.Shapes) == 0 {
			t.Errorf("icon %q missing", n)
		}
	}
	ic, err := parseIcon(`<circle cx="24" cy="18" r="1.6" fill="currentColor" stroke="none"/><ellipse cx="24" cy="24" rx="19" ry="7" transform="rotate(-25 24 24)" opacity=".5"/>`, 48)
	if err != nil || len(ic.Shapes) != 2 || !ic.Shapes[0].Fill || ic.Shapes[0].Stroke || ic.Shapes[1].Alpha != .5 {
		t.Errorf("shapes: %+v %v", ic, err)
	}
}

func TestAssistantSwitches(t *testing.T) {
	st := baseStatus()
	rows := assistantRows(st)
	if len(rows) != 1 || rows[0].Key != "set.asst.on" || rows[0].On {
		t.Fatalf("off: %+v", rows)
	}
	ch := rows[0].Set(true)
	if ch.Assistant == nil || ch.Assistant.On == nil || !*ch.Assistant.On || ch.Assistant.Run != nil {
		t.Fatalf("turning it on changes only On: %+v", ch.Assistant)
	}
	st.Settings.Assistant.On, st.Settings.Assistant.Run, st.Settings.Assistant.Propose = true, true, true
	rows = assistantRows(st)
	keys := []string{}
	for _, r := range rows {
		keys = append(keys, r.Key)
		if newTr("de").T(r.Key) == r.Key || newTr("es").T(r.Key) == r.Key || newTr("fr").T(r.Key) == r.Key {
			t.Errorf("%s has no translation", r.Key)
		}
	}
	if strings.Join(keys, ",") != "set.asst.on,set.asst.run,set.asst.loc,set.asst.wallet,set.asst.player,set.asst.propose" {
		t.Fatalf("rows %v", keys)
	}
	if !rows[1].On || rows[3].On {
		t.Error("switch states")
	}
	if w := rows[3].Set(true); w.Assistant.Wallet == nil || !*w.Assistant.Wallet || w.Assistant.On != nil {
		t.Errorf("wallet switch: %+v", w.Assistant)
	}
}

func TestSplitURL(t *testing.T) {
	h, q := splitURL("http://192.168.1.20:8765/?pair=1a2b3c4d")
	if h != "http://192.168.1.20:8765/" || q != "?pair=1a2b3c4d" {
		t.Error(h, q)
	}
	if deviceIcon("deck", "Pixel 8") != "phone" || deviceIcon("deck", "iPad Pro") != "tablet" || deviceIcon("local", "This PC") != "monitor" {
		t.Error("device icons")
	}
}

func TestShipsRow(t *testing.T) {
	en := newTr("en")
	st := baseStatus()
	if r := row(rows(st, en), "ships"); r.ID != "" {
		t.Errorf("a ships row without SpoolUp Cargo: %+v", r)
	}
	st.Fleet.On = true
	r := row(rows(st, en), "ships")
	if r.State != "off" || r.Value != "None" || r.Action == nil || r.Action.ID != "hangar.open" || !r.Action.Primary || r.Undo != nil {
		t.Errorf("no ships: %+v", r)
	}
	st.Fleet.HangarOpen = true
	if r := row(rows(st, en), "ships"); r.State != "wait" || r.Value != "None · Hangar open" {
		t.Errorf("hangar open: %+v", r)
	}
	st.Fleet.HangarOpen, st.Fleet.Ships = false, 12
	st.Fleet.Last = &app.HangarResult{Read: 9, Added: 9, Src: "import:rsi-0a1b2c3d4e5f"}
	r = row(rows(st, en), "ships")
	if r.State != "info" || r.Value != "12 ships · 9 from RSI" || r.Action.Primary || r.Undo == nil || r.Undo.ID != "hangar.undo" {
		t.Errorf("after a read: %+v", r)
	}
	st.Fleet.Last = &app.HangarResult{Err: "noships"}
	if r := row(rows(st, en), "ships"); r.Value != "12 ships · No ships found" || r.Undo != nil {
		t.Errorf("no ships found: %+v", r)
	}
	left := 0
	for _, r := range rows(st, en) {
		if r.State == "todo" || r.State == "warn" {
			left++
		}
	}
	if left != 1 { // telemetry off; the ships row never asks
		t.Errorf("%d rows to do", left)
	}
}
