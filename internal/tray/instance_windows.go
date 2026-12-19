package tray

import (
	"errors"
	"sync"
	"syscall"
	"unsafe"
)

const (
	// mutexName is per Windows session: another user signed in on the same
	// PC runs their own SpoolUp.
	mutexName       = `Local\SpoolUp3`
	showMessageName = "SpoolUp3.Show"
)

// AcquireSingleInstance takes the one-SpoolUp-per-session lock. already is
// true when another SpoolUp holds it: call SignalShow and exit. release lets
// go of the lock (the system also does at exit). If the lock can't be made at
// all, it reports already=false so SpoolUp still starts.
func AcquireSingleInstance() (release func(), already bool) {
	h, _, err := pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(utf16Ptr(mutexName))))
	if h == 0 {
		return func() {}, false
	}
	if err == syscall.Errno(errAlreadyExs) {
		syscall.CloseHandle(syscall.Handle(h))
		return func() {}, true
	}
	var once sync.Once
	return func() { once.Do(func() { syscall.CloseHandle(syscall.Handle(h)) }) }, false
}

// SignalShow asks the SpoolUp already running to show its Bridge window. It
// fails if that SpoolUp has no tray window yet (it is still starting).
func SignalShow() error {
	m := registerMessage(showMessageName)
	if m == 0 {
		return errors.New("tray: RegisterWindowMessage failed")
	}
	hwnd, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(utf16Ptr(className))), 0)
	if hwnd == 0 {
		return errors.New("tray: the running SpoolUp has no window yet")
	}
	// We are the process the player just started, so we may hand the
	// foreground on; without this the first SpoolUp's window can't come up.
	pAllowSetForegroundWindow.Call(asfwAny)
	if r, _, err := pPostMessageW.Call(hwnd, uintptr(m), 0, 0); r == 0 {
		return err
	}
	return nil
}
