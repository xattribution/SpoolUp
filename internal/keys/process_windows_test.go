//go:build windows

package keys

import (
	"os"
	"testing"
	"unsafe"
)

// SendInput refuses a cbSize other than sizeof(INPUT). Checked without calling it: tests
// never send real input.
func TestInputStructSize(t *testing.T) {
	want := uintptr(40)
	if unsafe.Sizeof(uintptr(0)) == 4 {
		want = 28
	}
	if got := unsafe.Sizeof(input{}); got != want {
		t.Fatalf("sizeof(INPUT) = %d, want %d", got, want)
	}
	if off := unsafe.Offsetof(input{}.ki); off != unsafe.Alignof(uintptr(0)) {
		t.Fatalf("KEYBDINPUT at offset %d", off)
	}
}

// The process queries only read; they must not fail on a machine without the game.
func TestProcessQueries(t *testing.T) {
	if pid, path, ok := FindGame(); ok {
		t.Logf("game running: pid %d, path known: %v", pid, path != "")
	}
	_ = GameFocused()
	_ = SelfElevated()
	if fi, err := Foreground(); err == nil && fi.PID == 0 {
		t.Error("Foreground returned no error and no process")
	}
	path, err := imagePath(uint32(os.Getpid()))
	if err != nil || !(len(path) > 4) {
		t.Fatalf("own image path: %q %v", path, err)
	}
}
