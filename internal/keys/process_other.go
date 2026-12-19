//go:build !windows

package keys

// Foreground is Windows only.
func Foreground() (ForegroundInfo, error) { return ForegroundInfo{}, ErrUnsupported }

// GameFocused is Windows only; elsewhere the game never has focus.
func GameFocused() bool { return false }

// FindGame is Windows only; elsewhere the game is never found.
func FindGame() (pid uint32, exePath string, ok bool) { return 0, "", false }

// SelfElevated is Windows only.
func SelfElevated() bool { return false }
