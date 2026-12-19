//go:build !windows

package winui

import (
	"errors"

	"spoolup/internal/app"
)

// Off Windows there is no window: Start reports that, so the core still
// builds and runs headless.

// Window is SpoolUp's window (Windows only).
type Window struct{}

// Options configure the window.
type Options struct {
	Core       app.Control
	Background bool
	Scale      float64
	Instance   string
	Logf       func(string, ...any)
}

// ErrUnsupported is what Start returns off Windows.
var ErrUnsupported = errors.New("winui: only on Windows")

func Start(o Options) (*Window, error) { return nil, ErrUnsupported }

func (w *Window) Show()                 {}
func (w *Window) Hide()                 {}
func (w *Window) Notify(text string)    {}
func (w *Window) Close()                {}
func (w *Window) Done() <-chan struct{} { return nil }
