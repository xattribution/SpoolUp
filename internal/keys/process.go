package keys

import (
	"errors"
	"strings"
)

// GameExe is the program name of Star Citizen's game client.
const GameExe = "StarCitizen.exe"

// ErrUnsupported is returned by the Windows-only functions on other systems.
var ErrUnsupported = errors.New("keys: only supported on Windows")

// ForegroundInfo describes the process that owns the window in front.
type ForegroundInfo struct {
	PID uint32
	Exe string // base name, e.g. "StarCitizen.exe"
	// Elevated: the process runs as administrator. Also true when Windows wouldn't let a
	// non-elevated SpoolUp look, which for a game client means the same: Windows will
	// drop the keys SpoolUp sends it.
	Elevated bool
}

// isGame reports whether exe (a base name or a full path) is Star Citizen's client.
func isGame(exe string) bool {
	if i := strings.LastIndexAny(exe, `\/`); i >= 0 {
		exe = exe[i+1:]
	}
	return strings.EqualFold(exe, GameExe)
}
