package tray

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// className names the hidden window. A second SpoolUp finds the first by it.
const className = "SpoolUp3Tray"

const (
	wmTrayIcon = wmApp + 1 // the icon's callback
	wmNotify   = wmApp + 2 // a queued Notify
	wmStop     = wmApp + 3 // the context is done
	wmOpen     = wmApp + 4 // OpenBridge from another goroutine

	timerTip   = 1
	timerRetry = 2

	cmdOpen      = 1
	cmdDeck      = 2
	cmdAutostart = 3
	cmdQuit      = 4
)

type note struct{ title, text string }

type tray struct {
	o            Options
	hwnd         uintptr
	small, large uintptr // HICONs
	added        bool
	tip          string
	quit         bool
}

var (
	mu     sync.Mutex
	active *tray // the running tray, nil outside Run
	port   int
	notes  []note

	// One callback for the life of the process: Windows keeps the pointer and
	// Go can only make a limited number of them.
	wndProcCB = syscall.NewCallback(wndProc)

	msgTaskbarCreated uint32 // Explorer restarted: add the icon again
	msgShow           uint32 // a second SpoolUp asks for the window
)

// Run puts SpoolUp's icon in the notification area and runs its message loop
// on the calling goroutine (locked to its OS thread). It returns nil when ctx
// is done or after the player chose Quit (OnQuit has run by then).
func Run(ctx context.Context, o Options) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	mu.Lock()
	if active != nil {
		mu.Unlock()
		return errors.New("tray: already running")
	}
	t := &tray{o: o}
	active, port = t, o.Port
	mu.Unlock()
	defer func() {
		mu.Lock()
		active = nil
		mu.Unlock()
	}()

	// Per-monitor DPI on this thread only, so the icon is drawn at the real
	// size instead of being stretched by the shell on a 150% screen.
	if pSetThreadDpiAwarenessCtx.Find() == nil {
		pSetThreadDpiAwarenessCtx.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	}
	msgTaskbarCreated = registerMessage("TaskbarCreated")
	msgShow = registerMessage(showMessageName)

	hinst, _, _ := pGetModuleHandleW.Call(0)
	wc := wndClassEx{WndProc: wndProcCB, Instance: hinst, ClassName: utf16Ptr(className)}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 && err != syscall.Errno(errClassExs) {
		return fmt.Errorf("tray: RegisterClassEx: %v", err)
	}
	// A real (never shown) top-level window, not a message-only one: only
	// top-level windows hear Explorer's TaskbarCreated broadcast.
	hwnd, _, err := pCreateWindowExW.Call(wsExToolWin, uintptr(unsafe.Pointer(utf16Ptr(className))),
		uintptr(unsafe.Pointer(utf16Ptr("SpoolUp tray"))), wsPopup, 0, 0, 0, 0, 0, 0, hinst, 0)
	if hwnd == 0 {
		return fmt.Errorf("tray: CreateWindowEx: %v", err)
	}
	t.hwnd = hwnd
	// Let these through even if SpoolUp ever runs elevated and Explorer doesn't.
	for _, m := range []uint32{msgTaskbarCreated, msgShow} {
		if m != 0 && pChangeWindowMessageFilterEx.Find() == nil {
			pChangeWindowMessageFilterEx.Call(hwnd, uintptr(m), msgfltAllow, 0)
		}
	}
	t.loadIcons()
	defer t.freeIcons()
	if !t.addIcon() {
		// At logon Explorer may not be ready yet; keep trying.
		pSetTimer.Call(hwnd, timerRetry, 2000, 0)
	}
	pSetTimer.Call(hwnd, timerTip, 2000, 0)

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			pPostMessageW.Call(hwnd, wmStop, 0, 0)
		case <-stop:
		}
	}()
	if !o.Background {
		pPostMessageW.Call(hwnd, wmOpen, 0, 0)
	}

	var m msg
	for {
		r, _, err := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) == -1 {
			t.logf("tray: GetMessage: %v", err)
			pDestroyWindow.Call(hwnd)
			break
		}
		if r == 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	if t.quit && o.OnQuit != nil {
		o.OnQuit()
	}
	return nil
}

// Notify shows a Windows notification from the tray icon (a toast on Windows
// 10 and 11). Clicking it opens the Bridge. Safe from any goroutine; dropped
// if the tray isn't running.
func Notify(title, text string) {
	mu.Lock()
	t := active
	if t != nil {
		notes = append(notes, note{title, text})
	}
	mu.Unlock()
	if t != nil && t.hwnd != 0 {
		pPostMessageW.Call(t.hwnd, wmNotify, 0, 0)
	}
}

func wndProc(hwnd, m, wp, lp uintptr) uintptr {
	t := active // written only on this thread, by Run
	if t == nil || hwnd != t.hwnd {
		r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
		return r
	}
	switch uint32(m) {
	case wmTrayIcon:
		// NOTIFYICON_VERSION_4: the event is in the low word of lParam.
		switch lp & 0xFFFF {
		case ninSelect, ninKeySelect, ninBalloonUserClick:
			openBridge(t.o.Port, t.logf)
		case wmContextMenu:
			t.showMenu()
		}
		return 0
	case wmTimer:
		switch wp {
		case timerTip:
			t.updateTip()
		case timerRetry:
			if t.addIcon() {
				pKillTimer.Call(hwnd, timerRetry)
			}
		}
		return 0
	case wmNotify:
		mu.Lock()
		q := notes
		notes = nil
		mu.Unlock()
		for _, n := range q {
			t.balloon(n.title, n.text)
		}
		return 0
	case wmOpen:
		openBridge(t.o.Port, t.logf)
		return 0
	case wmStop:
		// The core is shutting down (the Bridge's own Quit ends up here too):
		// don't leave a window talking to nothing.
		closeBridgeWindows()
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		pKillTimer.Call(hwnd, timerTip)
		pKillTimer.Call(hwnd, timerRetry)
		t.deleteIcon()
		pPostQuitMessage.Call(0)
		return 0
	}
	if msgTaskbarCreated != 0 && uint32(m) == msgTaskbarCreated {
		t.logf("tray: Explorer restarted; adding the icon again")
		t.added = false
		if !t.addIcon() {
			pSetTimer.Call(hwnd, timerRetry, 2000, 0)
		}
		return 0
	}
	if msgShow != 0 && uint32(m) == msgShow {
		t.logf("tray: another SpoolUp asked to show the window")
		openBridge(t.o.Port, t.logf)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}

func (t *tray) logf(format string, args ...any) {
	if t.o.Logf != nil {
		t.o.Logf(format, args...)
	}
}

func (t *tray) tooltip() string {
	s := "SpoolUp"
	if t.o.Tooltip != nil {
		if v := t.o.Tooltip(); v != "" {
			s = v
		}
	}
	return s
}

func (t *tray) data() notifyIconData {
	var d notifyIconData
	d.Size = uint32(unsafe.Sizeof(d))
	d.Wnd = t.hwnd
	d.ID = 1
	return d
}

func (t *tray) addIcon() bool {
	if t.added {
		return true
	}
	d := t.data()
	d.Flags = nifMessage | nifIcon | nifTip | nifShowTip
	d.CallbackMessage = wmTrayIcon
	d.Icon = t.small
	t.tip = t.tooltip()
	copyUTF16(d.Tip[:], t.tip)
	r, _, err := pShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&d)))
	if r == 0 {
		// Left over from a crash or an earlier add: take it over.
		r, _, _ = pShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&d)))
		if r == 0 {
			t.logf("tray: Shell_NotifyIcon NIM_ADD failed: %v", err)
			return false
		}
	}
	d.Version = notifyIconVersion4
	if r, _, err := pShellNotifyIconW.Call(nimSetVersion, uintptr(unsafe.Pointer(&d))); r == 0 {
		t.logf("tray: NIM_SETVERSION failed: %v", err)
	}
	t.added = true
	t.logf("tray: icon added (Shell_NotifyIcon NIM_ADD ok)")
	return true
}

func (t *tray) deleteIcon() {
	if !t.added {
		return
	}
	d := t.data()
	pShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&d)))
	t.added = false
}

func (t *tray) updateTip() {
	s := t.tooltip()
	if !t.added || s == t.tip {
		return
	}
	d := t.data()
	d.Flags = nifTip | nifShowTip
	copyUTF16(d.Tip[:], s)
	if r, _, _ := pShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&d))); r != 0 {
		t.tip = s
	}
}

func (t *tray) balloon(title, text string) {
	if !t.added {
		t.logf("tray: notification dropped, no icon: %s", title)
		return
	}
	d := t.data()
	d.Flags = nifInfo
	copyUTF16(d.InfoTitle[:], title)
	copyUTF16(d.Info[:], text)
	d.InfoFlags = niifInfo
	if t.large != 0 {
		d.InfoFlags = niifUser | niifLargeIc
		d.BalloonIcon = t.large
	}
	if r, _, err := pShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&d))); r == 0 {
		t.logf("tray: notification failed: %v", err)
	}
}

func (t *tray) showMenu() {
	lang := ""
	if t.o.Language != nil {
		lang = t.o.Language()
	}
	on, err := Autostart()
	if err != nil {
		on = t.o.Autostart
	}
	menu, _, _ := pCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer pDestroyMenu.Call(menu)
	add := func(flags, id uintptr, key string) {
		var text uintptr
		if key != "" {
			text = uintptr(unsafe.Pointer(utf16Ptr(menuLabel(lang, key))))
		}
		pAppendMenuW.Call(menu, flags, id, text)
	}
	add(mfString, cmdOpen, "open")
	add(mfString, cmdDeck, "deck")
	check := uintptr(0)
	if on {
		check = mfChecked
	}
	add(mfString|check, cmdAutostart, "autostart")
	add(mfSeparator, 0, "")
	add(mfString, cmdQuit, "quit")
	pSetMenuDefaultItem.Call(menu, cmdOpen, 0)

	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// Without this the menu doesn't close when the player clicks elsewhere.
	pSetForegroundWindow.Call(t.hwnd)
	cmd, _, _ := pTrackPopupMenuEx.Call(menu, tpmReturnCmd|tpmRightButton|tpmBottomAlign,
		uintptr(pt.X), uintptr(pt.Y), t.hwnd, 0)
	pPostMessageW.Call(t.hwnd, wmNull, 0, 0)

	switch cmd {
	case cmdOpen:
		openBridge(t.o.Port, t.logf)
	case cmdDeck:
		if t.o.OnOpenDeck != nil {
			go t.o.OnOpenDeck()
		}
	case cmdAutostart:
		exe, err := os.Executable()
		if err == nil {
			err = SetAutostart(!on, exe, "--background")
		}
		if err != nil {
			t.logf("tray: Start with Windows: %v", err)
			return
		}
		t.logf("tray: Start with Windows turned %s", map[bool]string{true: "on", false: "off"}[!on])
		if t.o.OnAutostart != nil {
			go t.o.OnAutostart(!on)
		}
	case cmdQuit:
		t.quit = true
		closeBridgeWindows()
		pDestroyWindow.Call(t.hwnd)
	}
}

func (t *tray) loadIcons() {
	imgs, err := parseICO(iconICO)
	if err != nil {
		t.logf("%v", err)
		return
	}
	t.small = createIcon(pickIcon(imgs, systemMetric(smCxSmIcon, 16)))
	t.large = createIcon(pickIcon(imgs, systemMetric(smCxIcon, 32)))
	if t.small == 0 {
		t.logf("tray: couldn't make the icon")
	}
}

func (t *tray) freeIcons() {
	for _, h := range []uintptr{t.small, t.large} {
		if h != 0 {
			pDestroyIcon.Call(h)
		}
	}
	t.small, t.large = 0, 0
}

// createIcon turns one .ico entry into an HICON at its own size. PNG entries
// are fine here since Windows Vista.
func createIcon(im iconImage) uintptr {
	if len(im.Data) == 0 {
		return 0
	}
	h, _, _ := pCreateIconFromResourceEx.Call(uintptr(unsafe.Pointer(&im.Data[0])), uintptr(len(im.Data)),
		1, 0x00030000, uintptr(im.Size), uintptr(im.Size), lrDefaultClr)
	return h
}

// systemMetric reads a size for the system DPI, falling back to the plain
// call (and then to def) on Windows versions without the DPI-aware one.
func systemMetric(index int, def int) int {
	if pGetSystemMetricsForDpi.Find() == nil && pGetDpiForSystem.Find() == nil {
		dpi, _, _ := pGetDpiForSystem.Call()
		if v, _, _ := pGetSystemMetricsForDpi.Call(uintptr(index), dpi); v > 0 {
			return int(v)
		}
	}
	if v, _, _ := pGetSystemMetrics.Call(uintptr(index)); v > 0 {
		return int(v)
	}
	return def
}

func registerMessage(name string) uint32 {
	r, _, _ := pRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(utf16Ptr(name))))
	return uint32(r)
}
