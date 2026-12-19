package app

import (
	"strconv"

	"spoolup/internal/config"
)

// What the desktop shell (the tray) asks of the core.

// Logf adds a line to the core's log (the Bridge's log drawer and the log
// file), for the desktop side and the lighting outputs.
func (a *App) Logf(format string, args ...any) { a.log.infof(format, args...) }

// Language is the language setting ("" follows Windows).
func (a *App) Language() string { return a.cfg.Get().Language }

// Autostart is the "Start with Windows" setting.
func (a *App) Autostart() bool { return a.cfg.Get().Autostart }

// AutostartChanged records that "Start with Windows" changed outside the
// Bridge (the tray's menu, or the registry found different at start). The
// registry already says so; only the setting follows.
func (a *App) AutostartChanged(on bool) {
	if a.cfg.Get().Autostart == on {
		return
	}
	if _, err := a.cfg.Update(func(c *config.Config) { c.Autostart = on }); err != nil {
		a.log.warnf("settings: %v", err)
	}
	a.bridgeChanged()
}

// Tooltip is the tray icon's hover text: "SpoolUp — 2 devices · Star Citizen live".
func (a *App) Tooltip() string {
	t := tipText[a.cfg.Get().Language]
	if t == nil {
		t = tipText["en"]
	}
	if p := a.devices.Pending(); len(p) > 0 {
		return "SpoolUp — " + p[0].Name + t["asks"]
	}
	online := map[string]bool{}
	a.sessMu.Lock()
	for _, s := range a.sessions {
		if !s.dev.Local {
			online[s.dev.ID] = true
		}
	}
	a.sessMu.Unlock()
	devs := t["nodev"]
	switch n := len(online); n {
	case 0:
	case 1:
		devs = t["onedev"]
	default:
		devs = strconv.Itoa(n) + t["devs"]
	}
	a.game.mu.Lock()
	running, tel := a.game.running, a.game.link.Telemetry
	a.game.mu.Unlock()
	game := t["off"]
	switch {
	case tel == "live" || tel == "stale":
		game = t["live"]
	case running || a.mock != nil:
		game = t["keys"]
	}
	s := "SpoolUp — " + devs + " · " + game
	if a.o.DryRun {
		s += " · " + t["dry"]
	}
	return s
}

var tipText = map[string]map[string]string{
	"en": {"asks": " wants to connect", "nodev": "no devices", "onedev": "1 device", "devs": " devices",
		"off": "Star Citizen not running", "live": "Star Citizen live", "keys": "Star Citizen (keys)", "dry": "dry run"},
	"es": {"asks": " quiere conectarse", "nodev": "sin dispositivos", "onedev": "1 dispositivo", "devs": " dispositivos",
		"off": "Star Citizen no está abierto", "live": "Star Citizen en vivo", "keys": "Star Citizen (teclas)", "dry": "simulación"},
	"fr": {"asks": " veut se connecter", "nodev": "aucun appareil", "onedev": "1 appareil", "devs": " appareils",
		"off": "Star Citizen n'est pas lancé", "live": "Star Citizen en direct", "keys": "Star Citizen (touches)", "dry": "simulation"},
	"de": {"asks": " möchte sich verbinden", "nodev": "keine Geräte", "onedev": "1 Gerät", "devs": " Geräte",
		"off": "Star Citizen läuft nicht", "live": "Star Citizen live", "keys": "Star Citizen (Tasten)", "dry": "Testlauf"},
}
