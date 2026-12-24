package winui

import (
	"net/url"
	"sort"
	"strconv"
	"strings"

	"spoolup/internal/app"
)

// What the window shows, read from the core's status: the three nodes of the
// link row with their wires and the one state line, and the setup rows. Pure
// functions, so they're tested anywhere.

// Node and wire states.
const (
	stLive = "live" // working
	stWait = "wait" // on its way, or waiting for the player
	stBad  = "bad"  // blocked
	stIdle = "idle" // nothing to show yet
	stKeys = "keys" // working through keybinds
	stOK   = "ok"
	stAttn = "attn"
)

type nodeView struct {
	Value, Sub string
	State      string
	Badge      int
}

type wireView struct{ State, Tag string }

type linkView struct {
	Dev, Core, Game nodeView
	W1, W2          wireView
	Line            string
	Attn            bool
}

// act is a row's button: ID names what it does.
type act struct {
	ID      string
	Label   string
	Primary bool
}

// Row states: done, todo (needs the player), warn (something's wrong), wait,
// info (fine, worth a word) and off (not yet relevant).
type rowView struct {
	ID, Icon, State, Title, Value string
	Action, Undo                  *act
	Pass                          bool // shows the passphrase field
}

// paired is the devices the player paired; "This PC" (the Stream Deck plugin)
// counts only while it is connected, so a fresh install reads "None".
func paired(st *app.Status) []app.StatusDevice {
	var out []app.StatusDevice
	for _, d := range st.Devices {
		if !d.Local || d.Online {
			out = append(out, d)
		}
	}
	return out
}

func online(ds []app.StatusDevice) int {
	n := 0
	for _, d := range ds {
		if d.Online {
			n++
		}
	}
	return n
}

// netProblem: "none" (no address), "firewall" or "". A Public network is fine
// once the firewall lets SpoolUp through: most home networks are Public.
func netProblem(st *app.Status) string {
	switch {
	case len(st.URLs) == 0:
		return "none"
	case st.Network.Firewall == "blocked":
		return "firewall"
	}
	return ""
}

// telemetrySupported: true, false, or unknown (ok false).
func telemetrySupported(st *app.Status) (yes, ok bool) {
	if st.Telemetry.Supported != nil {
		return *st.Telemetry.Supported, true
	}
	switch st.Telemetry.State {
	case "connecting", "live", "stale", "denied":
		return true, true
	}
	v := st.Game.Version
	if i := strings.IndexByte(v, '.'); i > 0 {
		if n, err := strconv.Atoi(v[:i]); err == nil {
			return n >= 5, true
		}
	}
	return false, false
}

func currentInstall(st *app.Status) (app.StatusInstall, bool) {
	for _, in := range st.Game.Installs {
		if in.Channel == st.Game.Channel {
			return in, true
		}
	}
	if len(st.Game.Installs) > 0 {
		return st.Game.Installs[0], true
	}
	return app.StatusInstall{}, false
}

// rows is the setup list, in order: the game, live data, keys, network.
func rows(st *app.Status, t tr) []rowView {
	var out []rowView
	cur, found := currentInstall(st)

	game := rowView{ID: "game", Icon: "game", Title: t.T("row.game")}
	if found {
		parts := []string{strings.TrimSpace(cur.Channel + " " + cur.Version)}
		if st.Game.Running || cur.Running {
			parts = append(parts, t.T("game.running"))
		}
		var others []string
		for _, in := range st.Game.Installs {
			if in != cur {
				others = append(others, strings.TrimSpace(in.Channel+" "+in.Version))
			}
		}
		if len(others) > 0 {
			parts = append(parts, t.T("game.also", "list", strings.Join(others, ", ")))
		}
		game.State, game.Value = "done", strings.Join(parts, " · ")
	} else {
		game.State, game.Value = "todo", t.T("game.notfound")
		game.Action = &act{"game.locate", t.T("game.choose"), true}
	}
	out = append(out, game)

	tel := st.Telemetry
	r := rowView{ID: "telemetry", Icon: "pulse", Title: t.T("row.tel")}
	sup, known := telemetrySupported(st)
	version := st.Game.Version
	if version == "" {
		version = cur.Version
	}
	switch {
	case !found:
		r.State, r.Value = "off", t.T("tel.nogame")
	case tel.State == "live" && tel.Detail == "actions-off":
		// the game lists its actions but answers every one FAILED: its Game
		// Telemetry Actions option is off (Turn on writes it; the game reads it
		// when it starts)
		r.State, r.Value = "warn", t.T("tel.actionsoff")
		if tel.ActionsInFile {
			r.Value += " · " + t.T("tel.restart")
		} else {
			r.Action = &act{"tel.on", t.T("tel.enable"), true}
		}
	case tel.State == "live":
		r.State, r.Value = "done", t.T("tel.live")+" · "+t.T("actions", "n", tel.Triggerable)
	case tel.State == "connecting":
		r.State, r.Value = "wait", t.T("tel.connecting")
	case tel.State == "stale":
		r.State, r.Value = "wait", t.T("tel.stale")
	case tel.Restart:
		r.State, r.Value = "todo", t.T("tel.on.run")
		r.Undo = &act{"tel.off", t.T("tel.undo"), false}
	case tel.NeedPassphrase:
		// SpoolUp makes one and writes it with the other lines
		r.State, r.Value = "warn", t.T("tel.pass")
		r.Action = &act{"tel.on", t.T("tel.finish"), true}
	case tel.State == "denied":
		r.State, r.Value, r.Pass = "warn", t.T("tel.denied"), true
	case known && !sup:
		r.State, r.Value = "info", t.T("tel.unsup", "version", version)
	case tel.Detail == "no-service":
		r.State, r.Value = "info", t.T("tel.noservice")
	case tel.EnabledInFile:
		r.State, r.Value = "done", t.T("tel.on.idle")
		if st.Game.Running {
			r.State, r.Value = "info", t.T("tel.on.run")
		}
		r.Undo = &act{"tel.off", t.T("tel.undo"), false}
	default:
		r.State, r.Value = "todo", t.T("tel.off")
		r.Action = &act{"tel.on", t.T("tel.enable"), true}
	}
	switch tel.Detail {
	case "unsupported", "external", "actions-paused", "no-actions-yet":
		if found {
			r.Value += " · " + t.T("tel.x."+tel.Detail)
			if tel.Detail == "external" && r.State == "done" {
				r.State = "warn"
			}
		}
	}
	out = append(out, r)

	k := st.Keys
	kr := rowView{ID: "keys", Icon: "keyboard", Title: t.T("row.keys")}
	switch {
	case k.DryRun && !found:
		kr.State, kr.Value = "info", t.T("keys.dry")
	case k.AdminMismatch && !k.DryRun:
		kr.State, kr.Value = "warn", t.T("keys.admin")
	case !k.OK || !found:
		kr.State, kr.Value = "off", t.T("keys.none")
		if found {
			kr.State = "warn"
		}
	case k.NeedProfile > 0 && k.ProfileInstalled:
		kr.State, kr.Value = "info", t.T("keys.load")
		kr.Undo = &act{"profile.remove", t.T("keys.remove"), false}
	case k.NeedProfile > 0:
		kr.State, kr.Value = "info", t.T("keys.need", "n", k.NeedProfile)
		kr.Action = &act{"profile.install", t.T("keys.install"), false}
	default:
		kr.State, kr.Value = "done", t.T("keys.binds", "binds", k.Binds, "custom", k.Custom)
		if k.DryRun {
			kr.Value += " · " + t.T("testmode")
		}
	}
	out = append(out, kr)

	nr := rowView{ID: "network", Icon: "wifi", Title: t.T("row.net")}
	switch netProblem(st) {
	case "none":
		nr.State, nr.Value = "warn", t.T("net.none")
	case "firewall":
		nr.State, nr.Value = "warn", t.T("net.fw")
		nr.Action = &act{"net.fix", t.T("net.fix"), true}
	default:
		nr.State, nr.Value = "done", hostOf(st.URLs[0])
		if st.Network.Firewall == "unknown" {
			nr.Value += " · " + t.T("net.unknown")
		}
	}
	out = append(out, nr)
	if st.Fleet.On {
		out = append(out, shipsRow(st, t))
	}
	return out
}

// shipsRow is SpoolUp Cargo's fleet: the ship count, the last RSI hangar
// read, the button that opens the hangar window and the read's undo.
func shipsRow(st *app.Status, t tr) rowView {
	f := st.Fleet
	r := rowView{ID: "ships", Icon: "ship", Title: t.T("row.ships"), State: "info", Value: t.T("ships.n", "n", f.Ships)}
	if f.Ships == 0 {
		r.State, r.Value = "off", t.T("ships.none")
	}
	switch l := f.Last; {
	case f.HangarOpen:
		r.State = "wait"
		r.Value += " · " + t.T("ships.open")
	case l == nil:
	case l.Err == "noships":
		r.Value += " · " + t.T("ships.noships")
	case l.Err != "":
		r.Value += " · " + t.T("ships.failed")
	default:
		r.Value += " · " + t.T("ships.read", "n", l.Read)
	}
	r.Action = &act{"hangar.open", t.T("ships.rsi"), f.Ships == 0}
	if f.Last != nil && f.Last.Src != "" && !f.HangarOpen {
		r.Undo = &act{"hangar.undo", t.T("tel.undo"), false}
	}
	return r
}

func hostOf(u string) string {
	if p, err := url.Parse(u); err == nil && p.Host != "" {
		return p.Host
	}
	return u
}

// link is the row of nodes, their wires and the state line.
func link(st *app.Status, t tr) linkView {
	var v linkView
	devs := paired(st)
	on := online(devs)
	np := netProblem(st)
	_, found := currentInstall(st)
	tel := st.Telemetry

	switch {
	case np != "":
		v.W1 = wireView{stBad, t.T("wire.blocked")}
		v.Dev = nodeView{Value: t.T("dev.blocked"), State: stBad}
	case len(st.Pending) > 0:
		v.W1 = wireView{stWait, t.T("wire.pairing")}
		v.Dev = nodeView{Value: st.Pending[0].Name, Sub: t.T("dev.waiting"), State: stWait}
	case on > 0:
		v.W1 = wireView{stLive, t.T("wire.linked")}
		v.Dev = nodeView{Value: t.T("dev.connected", "n", on), State: stLive}
	case len(devs) > 0:
		v.W1 = wireView{State: stIdle}
		v.Dev = nodeView{Value: t.T("dev.offline"), State: stIdle}
	default:
		v.W1 = wireView{State: stIdle}
		v.Dev = nodeView{Value: t.T("dev.none"), State: stIdle}
	}
	v.Dev.Badge = on

	switch {
	case !found:
		v.Game = nodeView{Value: t.T("game.notfound"), State: stIdle}
	case !st.Game.Running:
		v.Game = nodeView{Value: t.T("game.notrunning"), State: stIdle}
	case tel.Restart:
		v.Game, v.W2 = nodeView{Value: t.T("tel.restart"), State: stWait}, wireView{stKeys, t.T("wire.keys")}
	case tel.NeedPassphrase:
		v.Game, v.W2 = nodeView{Value: t.T("game.pass"), State: stKeys}, wireView{stKeys, t.T("wire.keys")}
	case tel.State == "denied":
		v.Game, v.W2 = nodeView{Value: t.T("game.refused"), State: stBad}, wireView{stBad, t.T("wire.refused")}
	case st.Keys.AdminMismatch:
		v.Game, v.W2 = nodeView{Value: t.T("game.admin"), State: stBad}, wireView{stBad, t.T("wire.blocked")}
	case tel.State == "live":
		v.Game, v.W2 = nodeView{Value: t.T("game.live"), State: stLive}, wireView{stLive, t.T("wire.live")}
	case tel.State == "connecting" || tel.State == "stale":
		v.Game, v.W2 = nodeView{Value: t.T("game.connecting"), State: stWait}, wireView{stWait, t.T("wire.connecting")}
	case !tel.EnabledInFile:
		v.Game, v.W2 = nodeView{Value: t.T("game.off"), State: stKeys}, wireView{stKeys, t.T("wire.keys")}
	default:
		v.Game, v.W2 = nodeView{Value: t.T("game.keys"), State: stKeys}, wireView{stKeys, t.T("wire.keys")}
	}
	if found {
		parts := []string{strings.TrimSpace(st.Game.Channel + " " + st.Game.Version)}
		if tel.State == "live" {
			parts = append(parts, t.T("actions", "n", tel.Triggerable))
		}
		v.Game.Sub = strings.Join(parts, " · ")
	}

	warn := 0
	for _, r := range rows(st, t) {
		if r.State == "warn" {
			warn++
		}
	}
	v.Core = nodeView{Value: t.T("core.ok"), Sub: "v" + st.Core, State: stOK}
	if warn > 0 || len(st.Pending) > 0 {
		v.Core.Value, v.Core.State = t.T("core.attn"), stAttn
	}

	v.Line, v.Attn = headline(st, t, devs, on, np, found)
	return v
}

// headline is the one line under the nodes.
func headline(st *app.Status, t tr, devs []app.StatusDevice, on int, np string, found bool) (string, bool) {
	switch {
	case len(st.Pending) > 0:
		return t.T("hl.pending", "name", st.Pending[0].Name), true
	case np == "none":
		return t.T("hl.nonet"), true
	case np != "":
		return t.T("hl.blocked"), true
	case !found:
		return t.T("hl.nogame"), true
	case len(devs) == 0:
		return t.T("hl.ready"), false
	case on == 0:
		return t.T("hl.wait"), false
	}
	conn := t.T("hl.devices", "n", on)
	switch {
	case !st.Game.Running:
		return conn + " · " + t.T("hl.idle"), false
	case st.Keys.AdminMismatch && st.Telemetry.State != "live":
		return t.T("hl.admin"), true
	case st.Telemetry.State == "live":
		return conn + " · " + t.T("hl.live"), false
	}
	return conn + " · " + t.T("hl.keys"), false
}

// sortedDevices puts online devices first, then the most recently seen.
func sortedDevices(st *app.Status) []app.StatusDevice {
	out := append([]app.StatusDevice(nil), st.Devices...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Online != out[j].Online {
			return out[i].Online
		}
		return out[i].LastSeen > out[j].LastSeen
	})
	return out
}

// deviceIcon picks a device's icon from its kind and name.
func deviceIcon(kind, name string) string {
	switch kind {
	case "streamdeck":
		return "streamdeck"
	case "plugin":
		return "plugin"
	case "local":
		return "monitor"
	}
	n := strings.ToLower(name)
	phone := false
	for _, w := range []string{"phone", "pixel", "galaxy s", "iphone", "android"} {
		phone = phone || strings.Contains(n, w)
	}
	if phone && !strings.Contains(n, "tab") && !strings.Contains(n, "pad") {
		return "phone"
	}
	return "tablet"
}

// splitURL breaks the pair link before its query, where a long address
// wraps without cutting the code.
func splitURL(u string) (string, string) {
	if i := strings.IndexByte(u, '?'); i > 0 {
		return u[:i], u[i:]
	}
	return u, ""
}

// switchRow is one switch of a settings section: its label key, whether it
// is on, and the change that flips it.
type switchRow struct {
	Key string // i18n key, also the control's key
	On  bool
	Set func(on bool) app.SettingsChange
}

// assistantRows are the Assistant section's switches (the assistant an MCP
// client connects as): on/off, then what it may read and do. The category
// switches show only while it is on.
func assistantRows(st *app.Status) []switchRow {
	a := st.Settings.Assistant
	ch := func(set func(c *app.AssistantChange, v *bool)) func(bool) app.SettingsChange {
		return func(on bool) app.SettingsChange {
			c := &app.AssistantChange{}
			set(c, &on)
			return app.SettingsChange{Assistant: c}
		}
	}
	rows := []switchRow{{"set.asst.on", a.On, ch(func(c *app.AssistantChange, v *bool) { c.On = v })}}
	if !a.On {
		return rows
	}
	return append(rows,
		switchRow{"set.asst.run", a.Run, ch(func(c *app.AssistantChange, v *bool) { c.Run = v })},
		switchRow{"set.asst.loc", a.Location, ch(func(c *app.AssistantChange, v *bool) { c.Location = v })},
		switchRow{"set.asst.wallet", a.Wallet, ch(func(c *app.AssistantChange, v *bool) { c.Wallet = v })},
		switchRow{"set.asst.player", a.Player, ch(func(c *app.AssistantChange, v *bool) { c.Player = v })},
		switchRow{"set.asst.propose", a.Propose, ch(func(c *app.AssistantChange, v *bool) { c.Propose = v })},
	)
}
