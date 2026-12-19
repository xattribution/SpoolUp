// Package tray is SpoolUp's place on the Windows desktop: the notification-area
// icon and its menu, "Start with Windows", and the single-instance lock that
// lets a second launch bring the first one's window forward. The window
// itself is internal/winui; the tray asks for it through Options.OnOpen.
//
// Everything is Win32 through syscall, with no resource compiler: the icon is
// embedded as an .ico and turned into icons at run time. On other systems the
// package compiles to stubs, so the core builds and tests everywhere.
package tray

import (
	"errors"
	"strings"
)

// ErrUnsupported is what Run and friends return off Windows.
var ErrUnsupported = errors.New("tray: only on Windows")

// Options configure Run. Every func may be nil.
type Options struct {
	// OnOpen shows SpoolUp's window: a click on the icon or its notification,
	// the menu's Open, or a second start of SpoolUp. It must not block.
	OnOpen func()
	// Tooltip gives the icon's hover text, read every couple of seconds
	// (Windows shows at most 127 characters).
	Tooltip func() string
	// OnQuit runs when the player chooses Quit, before Run returns.
	OnQuit func()
	// OnOpenDeck runs for "Open deck on this PC"; the core knows how to hand
	// this PC a paired deck, the tray doesn't.
	OnOpenDeck func()
	// Autostart is the initial "Start with Windows" state, used only if the
	// registry can't be read.
	Autostart bool
	// OnAutostart is told after the player toggles "Start with Windows" in the
	// menu, so the core's settings can follow.
	OnAutostart func(on bool)
	// Background starts quietly (Windows autostart): no window at start.
	Background bool
	// Language returns the menu's language ("en", "es", "fr", "de"); read each
	// time the menu opens. Nil or unknown means English.
	Language func() string
	// Logf receives one line per notable event or failure.
	Logf func(string, ...any)
}

// The names one SpoolUp goes by in the Windows session; SetInstance gives a
// second, isolated SpoolUp (development, tests) names of its own.
var (
	// mutexName is per Windows session: another user signed in on the same
	// PC runs their own SpoolUp.
	mutexName       = `Local\SpoolUp3`
	showMessageName = "SpoolUp3.Show"
	// className names the hidden window. A second SpoolUp finds the first by it.
	className = "SpoolUp3Tray"
	// runValue names SpoolUp's "Start with Windows" entry.
	runValue = "SpoolUp"
)

// SetInstance names an isolated SpoolUp: its own single-instance lock, its
// own hand-off message and its own "Start with Windows" entry, so it runs
// beside the player's SpoolUp without touching it. "" is the player's.
// Call it before anything else in this package.
func SetInstance(name string) {
	suffix := ""
	if name != "" {
		suffix = "." + name
	}
	mutexName = `Local\SpoolUp3` + suffix
	showMessageName = "SpoolUp3.Show" + suffix
	className = "SpoolUp3Tray" + suffix
	runValue = "SpoolUp" + suffix
}

// commandLine builds the Run-key value: the exe always quoted (paths have
// spaces), each argument escaped the way Windows parses it back.
func commandLine(exe string, args ...string) string {
	var b strings.Builder
	b.WriteString(`"` + strings.ReplaceAll(exe, `"`, "") + `"`)
	for _, a := range args {
		b.WriteByte(' ')
		b.WriteString(escapeArg(a))
	}
	return b.String()
}

// escapeArg quotes one argument by the rules CommandLineToArgvW reads back:
// backslashes are literal except before a quote. (syscall.EscapeArg does the
// same but exists only on Windows, and this is tested everywhere.)
func escapeArg(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	slashes := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '\\':
			slashes++
		case '"':
			b.WriteString(strings.Repeat(`\`, slashes*2+1))
			b.WriteByte('"')
			slashes = 0
		default:
			b.WriteString(strings.Repeat(`\`, slashes))
			b.WriteByte(c)
			slashes = 0
		}
	}
	b.WriteString(strings.Repeat(`\`, slashes*2))
	b.WriteByte('"')
	return b.String()
}

// truncateUTF16 cuts s so it fits n UTF-16 units including the terminating
// zero, without splitting a surrogate pair.
func truncateUTF16(s string, n int) string {
	units := 0
	for i, r := range s {
		w := 1
		if r >= 0x10000 {
			w = 2
		}
		if units+w > n-1 {
			return s[:i]
		}
		units += w
	}
	return s
}

// The menu's words. The window and the deck carry the rest of SpoolUp's text.
var menuText = map[string][4]string{
	//            en, es, fr, de
	"open":      {"Open SpoolUp", "Abrir SpoolUp", "Ouvrir SpoolUp", "SpoolUp öffnen"},
	"deck":      {"Open deck on this PC", "Abrir el panel en este PC", "Ouvrir le deck sur ce PC", "Deck auf diesem PC öffnen"},
	"autostart": {"Start with Windows", "Iniciar con Windows", "Démarrer avec Windows", "Mit Windows starten"},
	"quit":      {"Quit SpoolUp", "Salir de SpoolUp", "Quitter SpoolUp", "SpoolUp beenden"},
}

func menuLabel(lang, key string) string {
	i := map[string]int{"es": 1, "fr": 2, "de": 3}[lang]
	return menuText[key][i]
}
