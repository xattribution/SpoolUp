//go:build windows

package keys

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	user32        = syscall.NewLazyDLL("user32.dll")
	procSendInput = user32.NewProc("SendInput")
)

const (
	inputKeyboard        = 1
	keyeventfExtendedKey = 0x0001
	keyeventfKeyUp       = 0x0002
	keyeventfScancode    = 0x0008
)

// keybdInput is KEYBDINPUT.
type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// input is INPUT with the keyboard member of its union. MOUSEINPUT, the union's largest
// member, is 8 bytes longer than KEYBDINPUT on both 32- and 64-bit Windows, hence the
// padding: SendInput refuses a cbSize that isn't sizeof(INPUT).
type input struct {
	typ uint32
	ki  keybdInput
	_   [8]byte
}

// NewSendInput returns the Sender that presses real keys with SendInput, as scancodes
// (KEYEVENTF_SCANCODE, with KEYEVENTF_EXTENDEDKEY for E0 keys): games that read raw input
// or DirectInput, Star Citizen among them, ignore virtual-key-only events.
//
// This is the only constructor of a sender that reaches the keyboard. Nothing in this
// package calls it; the app does, once, unless it runs dry.
func NewSendInput() (Sender, error) {
	if err := procSendInput.Find(); err != nil {
		return nil, fmt.Errorf("keys: SendInput not available: %w", err)
	}
	return newCounter(sendInput), nil
}

// sendInput sends the events in one SendInput call, so nothing typed or pressed meanwhile
// lands between a combo's modifiers and its key.
func sendInput(events []KeyEvent) (int, error) {
	if len(events) == 0 {
		return 0, nil
	}
	in := make([]input, len(events))
	for i, e := range events {
		flags := uint32(keyeventfScancode)
		if e.Key.Extended {
			flags |= keyeventfExtendedKey
		}
		if !e.Down {
			flags |= keyeventfKeyUp
		}
		in[i] = input{typ: inputKeyboard, ki: keybdInput{wScan: e.Key.Scan, dwFlags: flags}}
	}
	r, _, callErr := procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	sent := int(r)
	if sent < len(in) {
		return sent, fmt.Errorf("keys: SendInput sent %d of %d key events: %v", sent, len(in), callErr)
	}
	return sent, nil
}
