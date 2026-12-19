//go:build !windows

package tray

import "context"

// Off Windows there is no tray: Run reports ErrUnsupported at once and the
// rest do nothing, so the core still builds and runs headless.

func Run(ctx context.Context, o Options) error                   { return ErrUnsupported }
func Notify(title, text string)                                  {}
func OpenBridge()                                                {}
func AcquireSingleInstance() (release func(), already bool)      { return func() {}, false }
func SignalShow() error                                          { return ErrUnsupported }
func Autostart() (bool, error)                                   { return false, nil }
func SetAutostart(on bool, exePath string, args ...string) error { return ErrUnsupported }
