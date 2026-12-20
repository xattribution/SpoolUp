//go:build !windows

package hangar

// Off Windows there is no hangar window.

// Window is the open hangar window (never, here).
type Window struct{ done chan struct{} }

// Available is false off Windows.
func Available() bool { return false }

// Open returns ErrUnsupported.
func Open(Options) (*Window, error) { return nil, ErrUnsupported }

func (w *Window) Focus()                {}
func (w *Window) Close()                {}
func (w *Window) Done() <-chan struct{} { return w.done }
