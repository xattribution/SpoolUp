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
	inputMouse           = 0
	inputKeyboard        = 1
	keyeventfExtendedKey = 0x0001
	keyeventfKeyUp       = 0x0002
	keyeventfScancode    = 0x0008

	mouseeventfLeftDown   = 0x0002
	mouseeventfLeftUp     = 0x0004
	mouseeventfRightDown  = 0x0008
	mouseeventfRightUp    = 0x0010
	mouseeventfMiddleDown = 0x0020
	mouseeventfMiddleUp   = 0x0040
	mouseeventfXDown      = 0x0080
	mouseeventfXUp        = 0x0100
	mouseeventfWheel      = 0x0800
	xbutton1              = 1
	xbutton2              = 2
	wheelDelta            = 120
)

// keybdInput is KEYBDINPUT.
type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// mouseInput is MOUSEINPUT, the union's largest member.
type mouseInput struct {
	dx          int32
	dy          int32
	mouseData   uint32
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// input is INPUT with the keyboard member of its union. MOUSEINPUT, the union's largest
// member, is 8 bytes longer than KEYBDINPUT on both 32- and 64-bit Windows, hence the
// padding: SendInput refuses a cbSize that isn't sizeof(INPUT). A mouse event is written
// over ki and the padding (see mouse()).
type input struct {
	typ uint32
	ki  keybdInput
	_   [8]byte
}

// mouse returns the MOUSEINPUT view of the union.
func (in *input) mouse() *mouseInput { return (*mouseInput)(unsafe.Pointer(&in.ki)) }

func init() {
	// The union view above is only sound if MOUSEINPUT fits in ki plus the padding.
	if unsafe.Sizeof(mouseInput{}) > unsafe.Sizeof(keybdInput{})+8 {
		panic("keys: MOUSEINPUT does not fit the INPUT union")
	}
}

// NewSendInput returns the Sender that presses real keys with SendInput, as scancodes
// (KEYEVENTF_SCANCODE, with KEYEVENTF_EXTENDEDKEY for E0 keys): games that read raw input
// or DirectInput, Star Citizen among them, ignore virtual-key-only events. A mouse button
// the player bound goes down and up where the cursor is (no movement); a wheel notch is
// sent when it goes down.
//
// This is the only constructor of a sender that reaches the keyboard or mouse. Nothing in
// this package calls it; the app does, once, unless it runs dry.
func NewSendInput() (Sender, error) {
	if err := procSendInput.Find(); err != nil {
		return nil, fmt.Errorf("keys: SendInput not available: %w", err)
	}
	return newCounter(sendInput), nil
}

// mouseFlags is the MOUSEINPUT for a button going down or up. ok is false for an event
// that sends nothing (a wheel notch's "up").
func mouseFlags(b MouseButton, down bool) (flags, data uint32, ok bool) {
	pick := func(d, u uint32) uint32 {
		if down {
			return d
		}
		return u
	}
	switch b {
	case MouseLeft:
		return pick(mouseeventfLeftDown, mouseeventfLeftUp), 0, true
	case MouseRight:
		return pick(mouseeventfRightDown, mouseeventfRightUp), 0, true
	case MouseMiddle:
		return pick(mouseeventfMiddleDown, mouseeventfMiddleUp), 0, true
	case MouseX1:
		return pick(mouseeventfXDown, mouseeventfXUp), xbutton1, true
	case MouseX2:
		return pick(mouseeventfXDown, mouseeventfXUp), xbutton2, true
	case MouseWheelUp, MouseWheelDown:
		if !down {
			return 0, 0, false
		}
		delta := int32(wheelDelta)
		if b == MouseWheelDown {
			delta = -delta
		}
		return mouseeventfWheel, uint32(delta), true
	}
	return 0, 0, false
}

// sendInput sends the events in one SendInput call, so nothing typed or pressed meanwhile
// lands between a combo's modifiers and its key.
func sendInput(events []KeyEvent) (int, error) {
	if len(events) == 0 {
		return 0, nil
	}
	in := make([]input, 0, len(events))
	// at[i]: how many inputs the events before event i made (a wheel's "up" makes none)
	at := make([]int, len(events)+1)
	for i, e := range events {
		at[i] = len(in)
		if e.Key.Mouse != 0 {
			flags, data, ok := mouseFlags(e.Key.Mouse, e.Down)
			if !ok {
				continue
			}
			var x input
			x.typ = inputMouse
			*x.mouse() = mouseInput{mouseData: data, dwFlags: flags}
			in = append(in, x)
			continue
		}
		flags := uint32(keyeventfScancode)
		if e.Key.Extended {
			flags |= keyeventfExtendedKey
		}
		if !e.Down {
			flags |= keyeventfKeyUp
		}
		in = append(in, input{typ: inputKeyboard, ki: keybdInput{wScan: e.Key.Scan, dwFlags: flags}})
	}
	at[len(events)] = len(in)
	if len(in) == 0 {
		return len(events), nil
	}
	r, _, callErr := procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	got := int(r)
	if got >= len(in) {
		return len(events), nil
	}
	// the events whose inputs all went through
	sent := 0
	for sent < len(events) && at[sent+1] <= got {
		sent++
	}
	return sent, fmt.Errorf("keys: SendInput sent %d of %d input events: %v", got, len(in), callErr)
}
