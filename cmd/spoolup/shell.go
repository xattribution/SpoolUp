package main

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"

	"spoolup/internal/app"
	"spoolup/internal/tray"
	"spoolup/internal/winui"
)

// trayShell is app.Shell on the Windows desktop: SpoolUp's window
// (internal/winui) and the notification-area icon with its menu
// (internal/tray).
type trayShell struct {
	app        atomic.Pointer[app.App] // set once app.New returns, before Run
	win        atomic.Pointer[winui.Window]
	background bool    // don't show the window at start
	noTray     bool    // the window alone (development)
	scale      float64 // --ui-scale
	instance   string  // --instance
	logf       func(string, ...any)
}

func (s *trayShell) Run(ctx context.Context) {
	a := s.app.Load()
	w, err := winui.Start(winui.Options{Core: a, Background: s.background, Scale: s.scale, Instance: s.instance, Logf: s.logf})
	if err != nil {
		s.logf("SpoolUp's window is unavailable: %v", err)
	} else {
		s.win.Store(w)
		defer w.Close()
	}
	if s.noTray {
		<-ctx.Done()
		return
	}
	err = tray.Run(ctx, tray.Options{
		OnOpen:      s.show,
		Tooltip:     a.Tooltip,
		Language:    a.Language,
		Autostart:   a.Autostart(),
		Background:  true, // the window shows itself at start
		OnAutostart: a.AutostartChanged,
		OnOpenDeck: func() {
			if err := a.OpenDeck(); err != nil {
				s.logf("can't open the deck: %v", err)
			}
		},
		// Quit lets go of every key first (App.Run's shutdown does that
		// before anything else), then stops the core.
		OnQuit: a.Quit,
		Logf:   s.logf,
	})
	if err != nil {
		s.logf("the tray icon is unavailable: %v", err)
		<-ctx.Done()
	}
}

func (s *trayShell) show() {
	if w := s.win.Load(); w != nil {
		w.Show()
	}
}

// Notify shows a desktop notification and brings the window forward with
// the same words: a device asking to connect needs the player's answer there.
func (s *trayShell) Notify(title, text string) {
	if !s.noTray {
		tray.Notify(title, text)
	}
	if w := s.win.Load(); w != nil {
		w.Notify(text)
	}
}

// NotifyPending is app.PendingNotifier: the same, in the player's language.
func (s *trayShell) NotifyPending(name, pin string) {
	lang := ""
	if a := s.app.Load(); a != nil {
		lang = a.Language()
	}
	s.Notify("SpoolUp", winui.PendingText(lang, name, pin))
}

// OpenBridge is app.BridgeOpener: the core's "show the window".
func (s *trayShell) OpenBridge(string) { s.show() }

// syncAutostart makes the registry and the setting agree at start. The Run
// key is what Windows acts on, so it wins; when it is on, it is written again
// so a moved SpoolUp.exe still starts.
func syncAutostart(a *app.App, logf func(string, ...any)) {
	on, err := tray.Autostart()
	if err != nil {
		return
	}
	if on {
		if exe, err := os.Executable(); err == nil {
			if err := tray.SetAutostart(true, exe, "--background"); err != nil {
				logf("start with Windows: %v", err)
			}
		}
	}
	a.AutostartChanged(on)
}

// setAutostart is app.Options.Autostart: the window's switch.
func setAutostart(on bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return tray.SetAutostart(on, exe, "--background")
}

// removeOldWindowProfile deletes the browser profile SpoolUp 3's earlier
// builds made for their Edge app window (%LOCALAPPDATA%\SpoolUp\window), now
// that the window is SpoolUp's own. Only SpoolUp used that folder; a file a
// browser still holds is left for the next start.
func removeOldWindowProfile(logf func(string, ...any)) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return
	}
	dir := filepath.Join(base, "SpoolUp", "window")
	if _, err := os.Stat(dir); err != nil {
		return
	}
	if err := os.RemoveAll(dir); err != nil {
		logf("the old window's browser profile is still in use; SpoolUp removes it next time")
		return
	}
	_ = os.Remove(filepath.Dir(dir)) // only if nothing else is in it
	logf("removed the old window's browser profile")
}
