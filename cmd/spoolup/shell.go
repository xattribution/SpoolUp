package main

import (
	"context"
	"os"
	"sync/atomic"

	"spoolup/internal/app"
	"spoolup/internal/tray"
)

// trayShell is app.Shell on the Windows desktop: the notification-area icon,
// its menu and the Bridge window, from internal/tray.
type trayShell struct {
	app        atomic.Pointer[app.App] // set once app.New returns, before Run
	background bool                    // don't open the Bridge at start
	logf       func(string, ...any)
}

func (s *trayShell) Run(ctx context.Context) {
	a := s.app.Load()
	err := tray.Run(ctx, tray.Options{
		Port:        a.Port(),
		Tooltip:     a.Tooltip,
		Language:    a.Language,
		Autostart:   a.Autostart(),
		Background:  s.background,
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

// Notify shows a desktop notification and brings the Bridge forward: a
// device asking to connect needs the player's answer there.
func (s *trayShell) Notify(title, text string) {
	tray.Notify(title, text)
	tray.OpenBridge()
}

func (s *trayShell) OpenBridge(string) { tray.OpenBridge() }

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

// setAutostart is app.Options.Autostart: the Bridge's switch.
func setAutostart(on bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return tray.SetAutostart(on, exe, "--background")
}
