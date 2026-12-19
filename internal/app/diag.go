package app

import (
	"fmt"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"spoolup/internal/keys"
	"spoolup/internal/profile"
	"spoolup/internal/scfiles"
)

// Diagnostics is a report for a bug report or a forum post: what SpoolUp
// sees, without anything that identifies the player or their network. No IP
// addresses, no PC, network or account names, home folders shortened to ~,
// and never a token, pair code or the telemetry passphrase (only whether one
// was found).
func (a *App) Diagnostics() string {
	st := a.status()
	g := &a.game
	g.mu.Lock()
	var lastErr string
	if g.client != nil {
		lastErr = g.client.LastError()
	}
	if lastErr == "" {
		lastErr = g.lastTelErr
	}
	running, elevated, focus := g.running, g.elevated, g.focus
	var active *scfiles.Install
	if g.active != nil {
		in := *g.active
		active = &in
	}
	tcfg := g.tcfg
	g.mu.Unlock()

	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	yes := func(v bool) string { return map[bool]string{true: "yes", false: "no"}[v] }

	line("SpoolUp diagnostics, %s", time.Now().UTC().Format("2006-01-02 15:04 UTC"))
	line("")
	line("Core: %s (%s/%s), protocol %d, up %s", Version, runtime.GOOS, runtime.GOARCH, ProtocolVersion, time.Since(a.started).Round(time.Second))
	mode := "normal"
	switch {
	case a.mock != nil:
		mode = "demo (" + a.o.Demo + "), keys recorded, not pressed"
	case a.o.DryRun:
		mode = "dry run, keys recorded, not pressed"
	}
	line("Mode: %s", mode)
	line("")
	line("Star Citizen installs found: %d", len(st.Game.Installs))
	for _, in := range st.Game.Installs {
		r := ""
		if in.Running {
			r = " (running)"
		}
		line("  %s %s%s", in.Channel, orUnknown(in.Version), r)
	}
	if cfg := a.cfg.Get(); cfg.GameDir != "" {
		line("  folder chosen by the player: yes")
	}
	line("Game running: %s; in front: %s", yes(running), yes(focus))
	line("Game runs as administrator and SpoolUp doesn't: %s; SpoolUp runs as administrator: %s", yes(running && elevated), yes(keys.SelfElevated()))
	line("")
	sup := "unknown"
	if st.Telemetry.Supported != nil {
		sup = yes(*st.Telemetry.Supported)
	}
	line("Telemetry: %s; the game has it: %s", st.Telemetry.State, sup)
	line("  user.cfg: telemetry on %s, actions on %s, port %s (%s)", yes(tcfg.Enabled), yes(tcfg.Actions), portText(tcfg.Port), orUnknown(tcfg.Source))
	line("  passphrase found: %s", yes(st.Telemetry.HasPassphrase))
	line("  last error from the game's telemetry: %s", orNone(lastErr))
	line("  game actions listed: %d (catalog: %d)", st.Telemetry.Triggerable, a.cat.Len())
	line("  Game.log: service %s; connecting to port %s; detail %s", orUnknown(st.Telemetry.Service), portText(st.Telemetry.Port), orNone(st.Telemetry.Detail))
	paused, until := a.disp.Paused()
	pause := "no"
	if paused {
		pause = "until " + until.Format("15:04:05")
	}
	line("  actions going by keys this session: %d; paused after an unclear answer: %s", a.disp.ByKeys(), pause)
	line("")
	line("Keys: sender works %s; binds loaded %s", yes(st.Keys.OK), yes(a.disp.BindStats().Loaded))
	line("  pressable by keys: %d; the player's own binds: %d; cleared by the player: %d", st.Keys.Binds, st.Keys.Custom, st.Keys.Cleared)
	if active != nil {
		_, err := os.Stat(active.ActionmapsPath())
		line("  actionmaps.xml: %s", map[bool]string{true: "found", false: "none (the game's defaults)"}[err == nil])
		line("  SpoolUp keybind profile in Controls\\Mappings: %s", yes(profile.Installed(active.Dir)))
	}
	line("  buttons needing the keybind profile: %d", st.Keys.NeedProfile)
	if a.defaults != nil {
		line("  default binds from game data %s", a.defaults.Game)
	}
	line("")
	online := 0
	for _, d := range st.Devices {
		if d.Online {
			online++
		}
	}
	line("Devices: %d paired, %d online, %d waiting for approval", len(st.Devices), online, len(st.Pending))
	addrs := 0
	for _, u := range st.URLs {
		if !strings.Contains(u, "localhost") {
			addrs++
		}
	}
	line("Network: %d LAN address(es); public network %s; firewall %s; discovery %s", addrs, yes(st.Network.Public), st.Network.Firewall, yes(st.Settings.Discoverable && !a.o.NoDiscovery))
	line("Lights: %d output(s), mode %s", len(st.Lights.Outputs), orUnknown(st.Lights.Mode))
	for _, o := range st.Lights.Outputs {
		line("  %s: %s%s", o.Kind, map[bool]string{true: "ok", false: "not answering"}[o.OK], map[bool]string{true: "", false: " (off)"}[o.Enabled])
	}
	if c := a.cargo; c == nil {
		line("Cargo: not running")
	} else {
		ss, es := c.st.Stats(), c.eng.Stats()
		line("Cargo: %s; log %s; wallet %s; community %s; store format %d%s, %d events, %d contracts, %d legs; run %s, plan %s rev %d; log entries dropped %d; assistant %s",
			onOff(st.Settings.Cargo.On), onOff(st.Settings.Cargo.Log), onOff(st.Settings.Cargo.Wallet), onOff(st.Settings.Cargo.Community),
			ss.Version, map[bool]string{true: " (read-only)", false: ""}[ss.ReadOnly], ss.Seq, ss.Entities["contract"], ss.Entities["leg"],
			yes(es.Run != ""), orUnknown(es.Solver), es.PlanRev, es.LogDropped, onOff(st.Settings.Assistant.On))
		if ss.WriteError != "" || ss.Torn > 0 || ss.Corrupt > 0 {
			line("  store: %d torn, %d unreadable lines at load; write error: %s", ss.Torn, ss.Corrupt, orUnknown(ss.WriteError))
		}
	}
	upd := "off"
	if st.Settings.UpdateCheck {
		upd = "on"
		if st.Update.Version != "" {
			upd += ", newest release " + st.Update.Version
		}
	}
	line("Update check: %s", upd)
	line("Language: %s; start with Windows: %s", orText(st.Settings.Language, "automatic"), yes(st.Settings.Autostart))
	line("")
	line("Last log lines:")
	lines := st.Log
	if len(lines) > 50 {
		lines = lines[len(lines)-50:]
	}
	for _, l := range lines {
		line("  %s %-5s %s", time.UnixMilli(l.At).Format("15:04:05"), l.Level, l.Text)
	}
	return a.redact(b.String())
}

func orUnknown(s string) string { return orText(s, "unknown") }

func onOff(v bool) string    { return map[bool]string{true: "on", false: "off"}[v] }
func orNone(s string) string { return orText(s, "none") }
func orText(s, alt string) string {
	if strings.TrimSpace(s) == "" {
		return alt
	}
	return s
}

func portText(p int) string {
	if p == 0 {
		return "default"
	}
	return fmt.Sprint(p)
}

var (
	ipv4Re = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	// IPv6 candidates: hex groups and colons; redact checks each one is an
	// address (a "::" or five colons or more), so clock times stay.
	ipv6Re = regexp.MustCompile(`(?i)[0-9a-f]{0,4}(?::[0-9a-f]{0,4}){2,7}(?:%\w+)?`)
)

// redact takes out what identifies the player: their home folder (as ~),
// account, PC and network names, every IP address, and the passphrase.
func (a *App) redact(s string) string {
	if p, _ := a.pass.Load().(string); len(p) >= 4 {
		s = strings.ReplaceAll(s, p, "[passphrase]")
	}
	var homes []string
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		homes = append(homes, h, filepath.ToSlash(h))
	}
	sort.Slice(homes, func(i, j int) bool { return len(homes[i]) > len(homes[j]) })
	for _, h := range homes {
		s = replaceFold(s, h, "~")
	}
	s = ipv4Re.ReplaceAllStringFunc(s, func(ip string) string {
		if strings.HasPrefix(ip, "127.") {
			return ip // loopback says nothing about the player
		}
		return "[address]"
	})
	s = ipv6Re.ReplaceAllStringFunc(s, func(m string) string {
		if strings.Contains(m, "::") || strings.Count(m, ":") >= 5 {
			return "[address]"
		}
		return m
	})
	var names []string
	if u, err := user.Current(); err == nil {
		n := u.Username
		if i := strings.LastIndexAny(n, `\/`); i >= 0 {
			n = n[i+1:]
		}
		names = append(names, n)
	}
	names = append(names, a.cfg.Get().PCName, a.bridgeNetName())
	if h, err := os.Hostname(); err == nil {
		names = append(names, h)
	}
	for _, n := range names {
		if len(strings.TrimSpace(n)) >= 3 {
			s = replaceFold(s, n, "[name]")
		}
	}
	return s
}

func (a *App) bridgeNetName() string {
	a.bridge.mu.Lock()
	defer a.bridge.mu.Unlock()
	return a.bridge.net.Name
}

// replaceFold replaces old in s ignoring ASCII case (Windows paths and names).
func replaceFold(s, old, new string) string {
	if old == "" {
		return s
	}
	lower, lo := strings.ToLower(s), strings.ToLower(old)
	if len(lower) != len(s) {
		return strings.ReplaceAll(s, old, new) // case folding changed lengths: be exact
	}
	var b strings.Builder
	for {
		i := strings.Index(lower, lo)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		b.WriteString(new)
		s, lower = s[i+len(old):], lower[i+len(old):]
	}
}

func (a *App) bridgeDiagnostics(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(a.Diagnostics()))
}
