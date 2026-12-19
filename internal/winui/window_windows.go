package winui

import (
	"errors"
	"math"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"spoolup/internal/app"
	"spoolup/internal/config"
)

// The window runs on its own OS thread with its own message loop, beside the
// tray's. It draws only when something it shows changed: the status watcher
// wakes on the core's change signal (and does nothing while the window is
// hidden), each rebuild compares every widget with its last look and
// invalidates just the ones that differ, and the only timers are one-shots
// (a toast, a tooltip) and a spinner that runs only while a busy button is
// on screen.

const (
	defW, defH = 980, 680 // client size in DIPs
	minW, minH = 760, 540

	timerToast = 1
	timerTip   = 2
	timerSpin  = 3
	timerQuit  = 4 // Quit's "confirm" label goes back
)

// Window is SpoolUp's window. Its methods are safe from any goroutine.
type Window struct {
	o     Options
	core  app.Control
	hwnd  uintptr
	ready chan struct{}
	done  chan struct{}
	quit  chan struct{}
	wake  chan struct{}

	mu      sync.Mutex
	nextSt  *app.Status
	results []result
	notes   []string
	visible atomic.Bool

	// The rest belongs to the window's thread.
	cv          *canvas
	dpi         uint32
	scale       float64
	cw, ch      int32
	buf         struct{ dc, bmp, old uintptr }
	st          *app.Status
	lang        string
	t           tr
	list        []*widget
	byKey       map[string]*widget
	hover       string
	press       string
	focus       string
	focusShown  bool
	sheet       string
	popup       *popup
	scroll      map[string]int32
	areas       map[string]*area
	busy        map[string]bool
	edits       map[string]*edit
	v           viewState
	toast       *toastState
	tipKey      string
	tipShown    bool
	drag        *dragState
	spinning    bool
	spinStart   time.Time
	tracking    bool
	placement   config.Window
	shownOnce   bool
	brushField  uintptr
	cursorArrow uintptr
	cursorHand  uintptr
	icons       [2]uintptr
}

// Options configure the window.
type Options struct {
	Core app.Control
	// Background starts hidden (Windows autostart); Show brings it up.
	Background bool
	// Scale forces the UI scale (1.25, 1.5 …) instead of the monitor's, to
	// check the layout at other display settings on one screen.
	Scale float64
	// Instance names an isolated SpoolUp (tray.SetInstance): the window's
	// class and taskbar identity get it too.
	Instance string
	Logf     func(string, ...any)
}

type result struct {
	key  string
	ok   string
	err  error
	then func(error)
}

type toastState struct {
	text string
	kind int
}

const (
	toastOK   = iota
	toastBad  // a failure, to read
	toastNote // a device asks to connect
)

type dragState struct {
	area   string
	startY int32
	startS int32
}

var (
	theWindow  *Window // the one window; the window procedure finds it here
	wndProcCB  = syscall.NewCallback(wndProc)
	editProcCB uintptr // set in Start: editProc reaches back here
	editOrig   = map[uintptr]uintptr{}
	aumidOnce  sync.Once
)

// Start makes the window on its own thread and returns once it exists
// (hidden when o.Background).
func Start(o Options) (*Window, error) {
	if editProcCB == 0 {
		editProcCB = syscall.NewCallback(editProc)
	}
	w := &Window{o: o, core: o.Core, ready: make(chan struct{}), done: make(chan struct{}), quit: make(chan struct{}),
		wake: make(chan struct{}, 1), byKey: map[string]*widget{}, scroll: map[string]int32{}, areas: map[string]*area{},
		busy: map[string]bool{}, edits: map[string]*edit{}}
	var err error
	go func() {
		defer close(w.done)
		err = w.loop()
	}()
	select {
	case <-w.ready:
	case <-w.done:
	}
	if err != nil {
		return nil, err
	}
	go w.watch()
	return w, nil
}

// Show brings the window up and to the front.
func (w *Window) Show() { pPostMessageW.Call(w.hwnd, wmAppShow, 0, 0) }

// Hide puts the window away (as its close box does).
func (w *Window) Hide() { pPostMessageW.Call(w.hwnd, wmAppHide, 0, 0) }

// Notify shows the window with a toast: a device asking to connect needs
// the player's answer there.
func (w *Window) Notify(text string) {
	w.mu.Lock()
	w.notes = append(w.notes, text)
	w.mu.Unlock()
	pPostMessageW.Call(w.hwnd, wmAppToast, 0, 0)
}

// Close destroys the window and waits for its thread to end.
func (w *Window) Close() {
	select {
	case <-w.done:
		return
	default:
	}
	pPostMessageW.Call(w.hwnd, wmAppClose, 0, 0)
	<-w.done
}

// Done is closed once the window is gone.
func (w *Window) Done() <-chan struct{} { return w.done }

func (w *Window) logf(format string, args ...any) {
	if w.o.Logf != nil {
		w.o.Logf(format, args...)
	}
}

// watch fetches the status when the core says it changed, but only while
// the window is on screen: a hidden window costs nothing.
func (w *Window) watch() {
	for {
		ch := w.core.StatusChanged()
		if w.visible.Load() {
			st := w.core.Status()
			w.mu.Lock()
			w.nextSt = st
			w.mu.Unlock()
			pPostMessageW.Call(w.hwnd, wmAppStatus, 0, 0)
		}
		select {
		case <-ch:
		case <-w.wake:
		case <-w.quit:
			return
		}
	}
}

func (w *Window) nudge() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *Window) loop() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(w.quit)
	if pSetThreadDpiAwarenessContext.Find() == nil {
		pSetThreadDpiAwarenessContext.Call(dpiPerMonitorV2)
	}
	// Its own taskbar identity, so the window groups as SpoolUp.
	aumidOnce.Do(func() {
		id := "SpoolUp.SpoolUp"
		if w.o.Instance != "" {
			id += "." + w.o.Instance
		}
		if pSetAppUserModelID.Find() == nil {
			pSetAppUserModelID.Call(up(utf16p(id)))
		}
	})
	inst, _, _ := pGetModuleHandleW.Call(0)
	w.cursorArrow, _, _ = pLoadCursorW.Call(0, idcArrow)
	w.cursorHand, _, _ = pLoadCursorW.Call(0, idcHand)
	w.brushField, _, _ = pCreateSolidBrush.Call(colorref(colField))
	class := "SpoolUpWindow"
	if w.o.Instance != "" {
		class += "." + w.o.Instance
	}
	big, small := loadIcons(96)
	wc := wndClassEx{Style: csDblClks, WndProc: wndProcCB, Instance: inst, Icon: big, IconSm: small, Cursor: w.cursorArrow,
		ClassName: utf16p(class)}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 && err != syscall.Errno(errClassExists) {
		close(w.ready)
		return errors.New("winui: RegisterClassEx: " + err.Error())
	}
	theWindow = w
	const cwUseDefault = 0x80000000
	hwnd, _, err := pCreateWindowExW.Call(0, up(utf16p(class)), up(utf16p("SpoolUp")), wsOverlappedWin|wsClipChildren,
		cwUseDefault, cwUseDefault, 400, 300, 0, 0, inst, 0)
	if hwnd == 0 {
		close(w.ready)
		return errors.New("winui: CreateWindowEx: " + err.Error())
	}
	w.hwnd = hwnd
	w.darkFrame()
	w.cv = newCanvas()
	w.setDPI(dpiOf(hwnd))
	w.place()
	w.setIcons()
	close(w.ready)
	if !w.o.Background {
		w.show()
	}

	var m winMsg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	theWindow = nil
	return nil
}

func dpiOf(hwnd uintptr) uint32 {
	if pGetDpiForWindow.Find() == nil {
		if d, _, _ := pGetDpiForWindow.Call(hwnd); d != 0 {
			return uint32(d)
		}
	}
	return 96
}

// darkFrame gives the window a dark title bar and border in the window's own
// colors (Windows 10 20H1 and newer; Windows 11 for the colors).
func (w *Window) darkFrame() {
	if pDwmSetWindowAttribute.Find() != nil {
		return
	}
	on := int32(1)
	pDwmSetWindowAttribute.Call(w.hwnd, dwmUseDarkMode, uintptr(unsafe.Pointer(&on)), 4)
	caption := uint32(colorref(0xFF070C16))
	pDwmSetWindowAttribute.Call(w.hwnd, dwmCaptionColor, uintptr(unsafe.Pointer(&caption)), 4)
	text := uint32(colorref(colText2))
	pDwmSetWindowAttribute.Call(w.hwnd, dwmTextColor, uintptr(unsafe.Pointer(&text)), 4)
	border := uint32(colorref(0xFF1A2740))
	pDwmSetWindowAttribute.Call(w.hwnd, dwmBorderColor, uintptr(unsafe.Pointer(&border)), 4)
}

func (w *Window) setDPI(dpi uint32) {
	w.dpi = dpi
	w.scale = float64(dpi) / 96
	if w.o.Scale > 0 {
		w.scale = w.o.Scale
	}
	w.cv.setScale(w.scale)
	for _, e := range w.edits {
		e.font = 0 // made again at the new size
	}
}

func (w *Window) px(v float64) int32 { return int32(math.Round(v * w.scale)) }

func (w *Window) setIcons() {
	big, small := loadIcons(w.dpi)
	if big != 0 {
		pSendMessageW.Call(w.hwnd, wmSetIcon, iconBig, big)
	}
	if small != 0 {
		pSendMessageW.Call(w.hwnd, wmSetIcon, iconSmall, small)
	}
	for _, h := range w.icons {
		if h != 0 {
			pDestroyIcon.Call(h)
		}
	}
	w.icons = [2]uintptr{big, small}
}

// frameSize is the outer size for a client of cw x ch pixels.
func (w *Window) frameSize(cw, ch int32) (int32, int32) {
	r := rect{0, 0, cw, ch}
	if pAdjustWindowRectExForDpi.Find() == nil {
		pAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(&r)), wsOverlappedWin, 0, 0, uintptr(w.dpi))
	}
	return r.w(), r.h()
}

// place puts the window where it was last, scaled if the display's scale
// changed since; else centered on the main screen at the default size.
func (w *Window) place() {
	p := w.core.WindowPlacement()
	if p.W > 0 && p.H > 0 {
		r := rect{int32(p.X), int32(p.Y), int32(p.X + p.W), int32(p.Y + p.H)}
		if mon, _, _ := pMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), monitorNull); mon != 0 {
			pSetWindowPos.Call(w.hwnd, 0, uintptr(r.L), uintptr(r.T), uintptr(r.w()), uintptr(r.h()), swpNoZOrder|swpNoActivate)
			if d := dpiOf(w.hwnd); d != w.dpi {
				w.setDPI(d)
			}
			if p.DPI > 0 && uint32(p.DPI) != w.dpi {
				k := float64(w.dpi) / float64(p.DPI)
				pSetWindowPos.Call(w.hwnd, 0, 0, 0, uintptr(float64(p.W)*k), uintptr(float64(p.H)*k), swpNoZOrder|swpNoActivate|swpNoMove)
			}
			w.placement = p
			return
		}
	}
	fw, fh := w.frameSize(w.px(defW), w.px(defH))
	mon, _, _ := pMonitorFromWindow.Call(w.hwnd, monitorNearest)
	mi := monitorInfo{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	x, y := int32(80), int32(80)
	if ok, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
		fw, fh = min(fw, mi.Work.w()), min(fh, mi.Work.h())
		x = mi.Work.L + (mi.Work.w()-fw)/2
		y = mi.Work.T + (mi.Work.h()-fh)/2
	}
	pSetWindowPos.Call(w.hwnd, 0, uintptr(x), uintptr(y), uintptr(fw), uintptr(fh), swpNoZOrder|swpNoActivate)
}

// remember saves the window's place in the settings (off this thread: it
// writes a file).
func (w *Window) remember() {
	if v, _, _ := pIsIconic.Call(w.hwnd); v != 0 || w.o.Scale > 0 {
		return // a forced scale (--ui-scale) is for a look, not a place to keep
	}
	zoomed, _, _ := pIsZoomed.Call(w.hwnd)
	p := w.placement
	if zoomed == 0 {
		var r rect
		pGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
		p = config.Window{X: int(r.L), Y: int(r.T), W: int(r.w()), H: int(r.h()), DPI: int(w.dpi)}
	}
	p.Maximized = zoomed != 0
	if p.W == 0 || p == w.placement {
		return
	}
	w.placement = p
	go w.core.SaveWindowPlacement(p)
}

func (w *Window) show() {
	cmd := uintptr(swShow)
	if v, _, _ := pIsIconic.Call(w.hwnd); v != 0 {
		cmd = swRestore
	} else if !w.shownOnce && w.placement.Maximized {
		cmd = swShowMaximized
	}
	w.shownOnce = true
	pShowWindow.Call(w.hwnd, cmd)
	pBringWindowToTop.Call(w.hwnd)
	if r, _, _ := pSetForegroundWindow.Call(w.hwnd); r == 0 {
		// Windows didn't hand over the foreground (the player is busy in
		// another program): flash the taskbar button instead.
		fi := flashInfo{Hwnd: w.hwnd, Flags: flashwTray | flashwTimerNoFG, Count: 3}
		fi.Size = uint32(unsafe.Sizeof(fi))
		pFlashWindowEx.Call(uintptr(unsafe.Pointer(&fi)))
	}
	w.setVisible()
}

func (w *Window) hide() {
	w.remember()
	pShowWindow.Call(w.hwnd, swHide)
	w.setVisible()
	// What drawing used goes back to Windows while SpoolUp sits in the tray.
	go debug.FreeOSMemory()
}

func (w *Window) setVisible() {
	vis, _, _ := pIsWindowVisible.Call(w.hwnd)
	ic, _, _ := pIsIconic.Call(w.hwnd)
	now := vis != 0 && ic == 0
	if w.visible.Swap(now) != now && now {
		w.nudge() // fetch what changed while hidden
	}
	if !now {
		w.stopSpinner()
		w.dropBuffer()
	} else {
		w.ensureBuffer()
	}
}

// ---------- back buffer and painting ----------

// ensureBuffer makes the back buffer if the window has none (it gives it up
// while hidden).
func (w *Window) ensureBuffer() {
	if w.buf.dc != 0 {
		return
	}
	var cr rect
	pGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&cr)))
	w.resize(cr.w(), cr.h())
}

// dropBuffer frees the back buffer: a hidden window needn't hold a
// screen-sized bitmap.
func (w *Window) dropBuffer() {
	if w.buf.dc != 0 {
		pSelectObject.Call(w.buf.dc, w.buf.old)
		pDeleteObject.Call(w.buf.bmp)
		pDeleteDC.Call(w.buf.dc)
		w.buf.dc = 0
		w.cv.dc = 0
	}
}

func (w *Window) resize(cw, ch int32) {
	if cw == w.cw && ch == w.ch && w.buf.dc != 0 {
		return
	}
	w.cw, w.ch = cw, ch
	w.dropBuffer()
	if cw <= 0 || ch <= 0 {
		return
	}
	sdc, _, _ := pGetDC.Call(w.hwnd)
	dc, _, _ := pCreateCompatibleDC.Call(sdc)
	pReleaseDC.Call(w.hwnd, sdc)
	bi := bitmapInfoHeader{Width: cw, Height: -ch, Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits uintptr
	bmp, _, _ := pCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	old, _, _ := pSelectObject.Call(dc, bmp)
	w.buf.dc, w.buf.bmp, w.buf.old = dc, bmp, old
	w.cv.dc = dc
}

func (w *Window) paint() {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer pEndPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
	w.ensureBuffer()
	if w.buf.dc == 0 {
		return
	}
	clip := ps.Paint.intersect(rect{0, 0, w.cw, w.ch})
	if clip.empty() {
		return
	}
	c := w.cv
	c.begin(clip)
	c.vgradient(rect{0, 0, w.cw, w.ch}, colBgTop, colBg)
	for _, wd := range w.list {
		vis := wd.r.intersect(wd.clip).intersect(clip)
		if vis.empty() || wd.draw == nil {
			continue
		}
		c.setClip(wd.clip)
		wd.draw(c)
	}
	c.end()
	pBitBlt.Call(hdc, uintptr(clip.L), uintptr(clip.T), uintptr(clip.w()), uintptr(clip.h()), w.buf.dc, uintptr(clip.L), uintptr(clip.T), srcCopy)
}

func (w *Window) invalidate(r rect) {
	if r.empty() {
		return
	}
	pInvalidateRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)), 0)
}

func (w *Window) invalidateAll() { pInvalidateRect.Call(w.hwnd, 0, 0) }

// rebuild lays the window out again and repaints only what looks different.
func (w *Window) rebuild() {
	if w.cw <= 0 || w.ch <= 0 || w.buf.dc == 0 {
		return
	}
	b := newBuilder(w)
	w.build(b)
	by := make(map[string]*widget, len(b.list))
	for _, nw := range b.list {
		by[nw.key] = nw
		ow := w.byKey[nw.key]
		if ow == nil || ow.sig != nw.sig || ow.r != nw.r || ow.clip != nw.clip {
			w.invalidate(nw.r.intersect(nw.clip))
			if ow != nil {
				w.invalidate(ow.r.intersect(ow.clip))
			}
		}
	}
	for k, ow := range w.byKey {
		if by[k] == nil {
			w.invalidate(ow.r.intersect(ow.clip))
		}
	}
	w.list, w.byKey = b.list, by
	w.syncEdits(b.edits)
	if w.hover != "" && by[w.hover] == nil {
		w.hover = ""
	}
	w.updateSpinner()
}

// ---------- the spinner ----------

func (w *Window) updateSpinner() {
	want := false
	if w.visible.Load() {
		for k := range w.busy {
			if wd := w.byKey[k]; wd != nil && !wd.r.intersect(wd.clip).empty() {
				want = true
				break
			}
		}
	}
	switch {
	case want && !w.spinning:
		w.spinning = true
		w.spinStart = time.Now()
		pSetTimer.Call(w.hwnd, timerSpin, 66, 0)
	case !want && w.spinning:
		w.stopSpinner()
	}
}

func (w *Window) stopSpinner() {
	if w.spinning {
		w.spinning = false
		pKillTimer.Call(w.hwnd, timerSpin)
	}
}

func (w *Window) spinPhase() float64 {
	return math.Mod(time.Since(w.spinStart).Seconds()*1.2, 1)
}

// ---------- actions ----------

// do runs an action off the window's thread, with key's button busy until
// it's done; ok is the toast on success, then runs on this thread after.
func (w *Window) do(key string, fn func() (string, error), then func(error)) {
	if w.busy[key] {
		return
	}
	w.busy[key] = true
	w.rebuild()
	go func() {
		ok, err := fn()
		w.mu.Lock()
		w.results = append(w.results, result{key, ok, err, then})
		w.mu.Unlock()
		pPostMessageW.Call(w.hwnd, wmAppResult, 0, 0)
	}()
}

func (w *Window) takeResults() {
	w.mu.Lock()
	rs := w.results
	w.results = nil
	w.mu.Unlock()
	for _, r := range rs {
		delete(w.busy, r.key)
		switch {
		case r.err != nil && !errors.Is(r.err, app.ErrCanceled):
			w.showToast(r.err.Error(), toastBad)
		case r.err == nil && r.ok != "":
			w.showToast(r.ok, toastOK)
		}
		if r.then != nil {
			r.then(r.err)
		}
	}
	w.rebuild()
}

func (w *Window) showToast(text string, kind int) {
	w.toast = &toastState{text, kind}
	ms := 2600
	if kind != toastOK {
		ms = 6000 // a sentence to read, or a request to answer
	}
	pSetTimer.Call(w.hwnd, timerToast, uintptr(ms), 0)
	w.rebuild()
}

func (w *Window) takeStatus() {
	w.mu.Lock()
	st := w.nextSt
	w.nextSt = nil
	w.mu.Unlock()
	if st == nil {
		return
	}
	first := w.st == nil
	w.st = st
	lang := st.Settings.Language
	if lang == "" {
		lang = systemLang()
	}
	if lang != w.lang {
		w.lang, w.t = lang, newTr(lang)
	}
	if first {
		w.invalidateAll()
	}
	w.rebuild()
}

func init() { systemLang = windowsLanguage }

// windowsLanguage follows Windows' display language.
func windowsLanguage() string {
	id, _, _ := pGetUserDefaultUILanguage.Call()
	switch id & 0x3FF {
	case 0x0A:
		return "es"
	case 0x0C:
		return "fr"
	case 0x07:
		return "de"
	}
	return "en"
}

func (w *Window) copyText(s string) bool {
	if r, _, _ := pOpenClipboard.Call(w.hwnd); r == 0 {
		return false
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()
	u, _ := syscall.UTF16FromString(s)
	h, _, _ := pGlobalAlloc.Call(gmemMoveable, uintptr(len(u)*2))
	if h == 0 {
		return false
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		pGlobalFree.Call(h)
		return false
	}
	copy(unsafe.Slice(*(**uint16)(unsafe.Pointer(&p)), len(u)), u) // memory Windows owns
	pGlobalUnlock.Call(h)
	if r, _, _ := pSetClipboardData.Call(cfUnicodeText, h); r == 0 {
		pGlobalFree.Call(h)
		return false
	}
	return true
}

func (w *Window) openURL(u string) {
	pShellExecuteW.Call(w.hwnd, up(utf16p("open")), up(utf16p(u)), 0, 0, swShowNormal)
}

// ---------- input ----------

// hit is the top widget under a point that takes input.
func (w *Window) hit(x, y int32) *widget {
	for i := len(w.list) - 1; i >= 0; i-- {
		wd := w.list[i]
		if !wd.r.intersect(wd.clip).has(x, y) {
			continue
		}
		if wd.click != nil || wd.focusable || wd.tip != "" || wd.block || wd.drag || wd.area != "" {
			return wd
		}
	}
	return nil
}

func (w *Window) mouseMove(x, y int32, buttons uintptr) {
	if !w.tracking {
		tme := trackMouseEvent{Flags: tmeLeave, Hwnd: w.hwnd}
		tme.Size = uint32(unsafe.Sizeof(tme))
		pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		w.tracking = true
	}
	if w.drag != nil {
		a := w.areas[w.drag.area]
		if a != nil && a.content > a.view.h() {
			track := a.view.h()
			thumb := a.thumbLen()
			dy := y - w.drag.startY
			k := float64(a.content-a.view.h()) / float64(max(1, track-thumb))
			w.setScroll(w.drag.area, w.drag.startS+int32(float64(dy)*k))
		}
		return
	}
	key := ""
	if wd := w.hit(x, y); wd != nil && (wd.click != nil || wd.tip != "" || wd.drag) {
		key = wd.key
	}
	if key != w.hover {
		w.hover = key
		pKillTimer.Call(w.hwnd, timerTip)
		if w.tipShown {
			w.tipShown = false
		}
		if wd := w.byKey[key]; wd != nil && wd.tip != "" {
			w.tipKey = key
			pSetTimer.Call(w.hwnd, timerTip, 550, 0)
		}
		w.rebuild()
	}
}

func (w *Window) mouseDown(x, y int32) {
	// A click anywhere but a field takes the focus off the field.
	if f, _, _ := pGetFocus.Call(); f != w.hwnd {
		pSetFocus.Call(w.hwnd)
	}
	w.focusShown = false
	wd := w.hit(x, y)
	if wd == nil {
		if w.focus != "" {
			w.focus = ""
			w.rebuild()
		}
		return
	}
	if w.tipShown {
		w.tipShown = false
		pKillTimer.Call(w.hwnd, timerTip)
	}
	if wd.drag {
		a := w.areas[wd.area]
		if a != nil {
			w.drag = &dragState{wd.area, y, w.scroll[wd.area]}
			pSetCapture.Call(w.hwnd)
		}
		return
	}
	if wd.focusable {
		w.focus = wd.key
	}
	if wd.click != nil {
		w.press = wd.key
		pSetCapture.Call(w.hwnd)
	}
	w.rebuild()
}

func (w *Window) mouseUp(x, y int32) {
	if w.drag != nil {
		w.drag = nil
		pReleaseCapture.Call()
		return
	}
	key := w.press
	if key == "" {
		return
	}
	w.press = ""
	pReleaseCapture.Call()
	if wd := w.hit(x, y); wd != nil && wd.key == key && wd.click != nil && !w.busy[key] {
		wd.click()
	}
	w.rebuild()
}

func (w *Window) wheel(x, y int32, delta int32) {
	// lParam holds screen coordinates for the wheel.
	pt := point{x, y}
	screenToClient(w.hwnd, &pt)
	if w.popup != nil {
		return
	}
	for i := len(w.list) - 1; i >= 0; i-- {
		wd := w.list[i]
		if !wd.r.intersect(wd.clip).has(pt.X, pt.Y) {
			continue
		}
		if wd.area != "" {
			w.setScroll(wd.area, w.scroll[wd.area]-int32(float64(delta)/120*float64(w.px(56))))
			return
		}
		if wd.block {
			return
		}
	}
}

func (w *Window) setScroll(key string, y int32) {
	a := w.areas[key]
	if a == nil {
		return
	}
	y = max(0, min(y, a.content-a.view.h()))
	if y == w.scroll[key] {
		return
	}
	w.scroll[key] = y
	w.hideTip()
	w.rebuild()
}

func (w *Window) hideTip() {
	if w.tipShown {
		w.tipShown = false
	}
	pKillTimer.Call(w.hwnd, timerTip)
}

// focusables are the widgets Tab visits, in order, in the top layer.
func (w *Window) focusables() []*widget {
	top := 0
	for _, wd := range w.list {
		if wd.focusable && wd.layer > top {
			top = wd.layer
		}
	}
	var out []*widget
	for _, wd := range w.list {
		if wd.focusable && wd.layer == top && !wd.r.intersect(wd.clip).empty() || wd.focusable && wd.layer == top && wd.area != "" {
			out = append(out, wd)
		}
	}
	return out
}

func (w *Window) moveFocus(back bool) {
	list := w.focusables()
	if len(list) == 0 {
		return
	}
	i := -1
	for j, wd := range list {
		if wd.key == w.focus {
			i = j
		}
	}
	switch {
	case i < 0 && back:
		i = len(list) - 1
	case i < 0:
		i = 0
	case back:
		i = (i - 1 + len(list)) % len(list)
	default:
		i = (i + 1) % len(list)
	}
	w.setFocus(list[i].key, true)
}

// setFocus gives the keyboard focus to a widget (or its edit field) and
// scrolls it into view.
func (w *Window) setFocus(key string, keyboard bool) {
	w.focus = key
	w.focusShown = keyboard
	if e := w.edits[key]; e != nil && e.hwnd != 0 {
		pSetFocus.Call(e.hwnd)
		pSendMessageW.Call(e.hwnd, emSetSel, 0, ^uintptr(0))
	} else if f, _, _ := pGetFocus.Call(); f != w.hwnd {
		pSetFocus.Call(w.hwnd)
	}
	if wd := w.byKey[key]; wd != nil && wd.area != "" {
		if a := w.areas[wd.area]; a != nil {
			s := w.scroll[wd.area]
			pad := w.px(12)
			switch {
			case wd.r.T < a.view.T+pad:
				s -= a.view.T + pad - wd.r.T
			case wd.r.B > a.view.B-pad:
				s += wd.r.B - (a.view.B - pad)
			}
			w.scroll[wd.area] = max(0, min(s, a.content-a.view.h()))
		}
	}
	w.rebuild()
}

// key handles a key for the window (or passed on by an edit field); it
// reports whether it used it.
func (w *Window) key(vk uintptr, fromEdit bool) bool {
	shift, _, _ := pGetKeyState.Call(vkShift)
	switch vk {
	case vkTab:
		w.moveFocus(int16(shift) < 0)
		return true
	case vkEscape:
		w.escape()
		return true
	case vkReturn, vkSpace:
		if fromEdit {
			if vk == vkReturn {
				if e := w.edits[w.focus]; e != nil && e.onEnter != nil {
					e.onEnter()
				}
				return true
			}
			return false
		}
		if w.popup != nil && vk == vkReturn {
			w.popup.pick(w.popup.hi)
			return true
		}
		if wd := w.byKey[w.focus]; wd != nil && wd.click != nil && !w.busy[wd.key] {
			w.focusShown = true
			wd.click()
			w.rebuild()
			return true
		}
	case vkUp, vkDown:
		if w.popup != nil {
			n := len(w.popup.items)
			if vk == vkUp {
				w.popup.hi = (w.popup.hi - 1 + n) % n
			} else {
				w.popup.hi = (w.popup.hi + 1) % n
			}
			w.rebuild()
			return true
		}
		if !fromEdit {
			step := w.px(48)
			if vk == vkUp {
				step = -step
			}
			w.setScroll(w.scrollTarget(), w.scroll[w.scrollTarget()]+step)
			return true
		}
	case vkPrior, vkNext:
		if a := w.areas[w.scrollTarget()]; a != nil && !fromEdit {
			step := a.view.h() * 9 / 10
			if vk == vkPrior {
				step = -step
			}
			w.setScroll(w.scrollTarget(), w.scroll[w.scrollTarget()]+step)
			return true
		}
	}
	return false
}

// scrollTarget is the scroll area the keys move: the sheet's, else the main one.
func (w *Window) scrollTarget() string {
	if w.sheet != "" {
		return "sheet"
	}
	return "main"
}

func (w *Window) escape() {
	switch {
	case w.popup != nil:
		w.popup = nil
	case w.v.escape(w):
	case w.sheet != "":
		w.closeSheet()
	default:
		w.hide()
		return
	}
	w.rebuild()
}

func (w *Window) openSheet(id string) {
	if w.sheet == id {
		w.closeSheet()
		return
	}
	w.sheet = id
	w.scroll["sheet"] = 0
	w.popup = nil
	w.v.sheetOpened(id)
	w.focus = "sheet.close"
	w.rebuild()
}

func (w *Window) closeSheet() {
	w.sheet = ""
	w.popup = nil
	w.focus = ""
	w.rebuild()
}

// ---------- the window procedure ----------

func wndProc(hwnd, m, wp, lp uintptr) uintptr {
	w := theWindow
	if w == nil || hwnd != w.hwnd {
		r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
		return r
	}
	switch uint32(m) {
	case wmPaint:
		w.paint()
		return 0
	case wmEraseBkgnd:
		return 1 // painted whole in WM_PAINT
	case wmSize:
		if wp == sizeMinimized {
			w.setVisible()
			return 0
		}
		w.resize(loword(lp), hiword(lp))
		w.setVisible()
		w.invalidateAll()
		w.rebuild()
		return 0
	case wmShowWindow:
		r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
		w.setVisible()
		return r
	case wmGetMinMaxInfo:
		mi := *(**minMaxInfo)(unsafe.Pointer(&lp)) // lParam points at Windows' memory
		fw, fh := w.frameSize(w.px(minW), w.px(minH))
		mi.MinTrackSize = point{fw, fh}
		return 0
	case wmDpiChanged:
		w.setDPI(uint32(wp & 0xFFFF))
		r := *(**rect)(unsafe.Pointer(&lp)) // the suggested window rectangle
		pSetWindowPos.Call(hwnd, 0, uintptr(r.L), uintptr(r.T), uintptr(r.w()), uintptr(r.h()), swpNoZOrder|swpNoActivate)
		w.setIcons()
		w.invalidateAll()
		w.rebuild()
		return 0
	case wmExitSizeMove:
		w.remember()
		return 0
	case wmClose:
		w.hide() // SpoolUp keeps running in the tray
		return 0
	case wmSetCursor:
		if lp&0xFFFF == 1 { // HTCLIENT
			if wd := w.byKey[w.hover]; wd != nil && (wd.click != nil || wd.drag) {
				pSetCursor.Call(w.cursorHand)
			} else {
				pSetCursor.Call(w.cursorArrow)
			}
			return 1
		}
	case wmMouseMove:
		w.mouseMove(loword(lp), hiword(lp), wp)
		return 0
	case wmMouseLeave:
		w.tracking = false
		if w.hover != "" && w.drag == nil {
			w.hover = ""
			w.hideTip()
			w.rebuild()
		}
		return 0
	case wmLButtonDown, wmLButtonDblClk:
		w.mouseDown(loword(lp), hiword(lp))
		return 0
	case wmLButtonUp:
		w.mouseUp(loword(lp), hiword(lp))
		return 0
	case wmCaptureChanged:
		if w.press != "" || w.drag != nil {
			w.press, w.drag = "", nil
			w.rebuild()
		}
		return 0
	case wmMouseWheel:
		w.wheel(loword(lp), hiword(lp), int32(int16(wp>>16)))
		return 0
	case wmKeyDown, wmSysKeyDown:
		if uint32(m) == wmKeyDown && w.key(wp, false) {
			return 0
		}
	case wmChar:
		return 0
	case wmGetDlgCode:
		return dlgcWantAllKeys | dlgcWantChars
	case wmTimer:
		switch wp {
		case timerToast:
			pKillTimer.Call(hwnd, timerToast)
			w.toast = nil
			w.rebuild()
		case timerTip:
			pKillTimer.Call(hwnd, timerTip)
			if w.hover == w.tipKey && w.hover != "" {
				w.tipShown = true
				w.rebuild()
			}
		case timerQuit:
			pKillTimer.Call(hwnd, timerQuit)
			w.rebuild()
		case timerSpin:
			for k := range w.busy {
				if wd := w.byKey[k]; wd != nil {
					w.invalidate(wd.r.intersect(wd.clip))
				}
			}
		}
		return 0
	case wmCtlColorEdit, wmCtlColorStatic:
		pSetTextColor.Call(wp, colorref(colText))
		pSetBkColor.Call(wp, colorref(colField))
		return w.brushField
	case wmCommand:
		return 0
	case wmAppStatus:
		w.takeStatus()
		return 0
	case wmAppShow:
		w.show()
		return 0
	case wmAppHide:
		w.hide()
		return 0
	case wmAppResult:
		w.takeResults()
		return 0
	case wmAppToast:
		w.mu.Lock()
		notes := w.notes
		w.notes = nil
		w.mu.Unlock()
		if len(notes) > 0 {
			w.show()
			w.showToast(notes[len(notes)-1], toastNote)
		}
		return 0
	case wmAppEditKey:
		w.key(wp, true)
		return 0
	case wmAppClose:
		w.remember()
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		w.visible.Store(false)
		for _, e := range w.edits {
			e.destroy()
		}
		for _, h := range w.icons {
			if h != 0 {
				pDestroyIcon.Call(h)
			}
		}
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}

var pScreenToClient = user32.NewProc("ScreenToClient")

func screenToClient(hwnd uintptr, p *point) {
	pScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(p)))
}

// ---------- edit fields ----------

// edit is a real EDIT control, for the caret, selection, clipboard and IME
// players expect from a text field; the window draws its box around it.
type edit struct {
	hwnd    uintptr
	key     string
	font    uintptr
	fontKey font
	r       rect
	clip    rect
	onEnter func()
	shown   bool
}

type editSpec struct {
	key      string
	r, clip  rect
	layer    int
	cue      string // the gray hint while empty
	text     string
	password bool
	limit    int
	f        font
	onEnter  func()
	hidden   bool
}

func (e *edit) destroy() {
	if e.hwnd != 0 {
		delete(editOrig, e.hwnd)
		pDestroyWindow.Call(e.hwnd)
		e.hwnd = 0
	}
	if e.font != 0 {
		pDeleteObject.Call(e.font)
		e.font = 0
	}
}

func (w *Window) syncEdits(specs []editSpec) {
	seen := map[string]bool{}
	for _, s := range specs {
		seen[s.key] = true
		e := w.edits[s.key]
		if e == nil {
			style := uintptr(wsChild | wsTabStop | esAutoHScroll)
			if s.password {
				style |= esPassword
			}
			inst, _, _ := pGetModuleHandleW.Call(0)
			h, _, _ := pCreateWindowExW.Call(0, up(utf16p("EDIT")), up(utf16p(s.text)), style, 0, 0, 10, 10, w.hwnd, 0, inst, 0)
			if h == 0 {
				continue
			}
			e = &edit{hwnd: h, key: s.key}
			old, _, _ := pSetWindowLongPtrW.Call(h, ^uintptr(3), editProcCB)
			editOrig[h] = old
			if s.limit > 0 {
				pSendMessageW.Call(h, emSetLimitText, uintptr(s.limit), 0)
			}
			if s.cue != "" {
				pSendMessageW.Call(h, emSetCueBanner, 1, up(utf16p(s.cue)))
			}
			w.edits[s.key] = e
		}
		e.onEnter = s.onEnter
		if e.font == 0 || e.fontKey != s.f {
			if e.font != 0 {
				pDeleteObject.Call(e.font)
			}
			e.fontKey = s.f
			name := faceNames[s.f.face][0]
			if !w.cv.saira && s.f.face != fMono {
				name = faceNames[s.f.face][1]
			}
			e.font, _, _ = pCreateFontW.Call(uintptr(-w.px(s.f.size)), 0, 0, 0, 400, 0, 0, 0, 1, 4, 0, cleartypeQuality, 0, up(utf16p(name)))
			pSendMessageW.Call(e.hwnd, wmSetFont, e.font, 1)
			pSendMessageW.Call(e.hwnd, emSetMargins, ecLeftMargin|ecRightMargin, 0)
		}
		// The control is as tall as its text, centered in the box drawn for it.
		_, th := w.cv.measure("Ag", s.f)
		r := rect{s.r.L + w.px(10), s.r.T + (s.r.h()-th)/2, s.r.R - w.px(10), s.r.T + (s.r.h()-th)/2 + th}
		vis := r.intersect(s.clip)
		if w.popup != nil && !vis.intersect(w.popup.box).empty() {
			vis = rect{}
		}
		// A sheet over the main view hides the main view's fields: child
		// windows would show through it.
		if w.sheet != "" && s.layer == 0 {
			vis = rect{}
		}
		if s.hidden || vis.empty() {
			if e.shown {
				pShowWindow.Call(e.hwnd, swHide)
				e.shown = false
			}
			continue
		}
		if r != e.r || s.clip != e.clip || !e.shown {
			pSetWindowPos.Call(e.hwnd, 0, uintptr(r.L), uintptr(r.T), uintptr(r.w()), uintptr(r.h()), swpNoZOrder|swpNoActivate|swpShowWindow)
			// Clip the field to its scroll area.
			if vis != r {
				rg, _, _ := pCreateRectRgn.Call(uintptr(vis.L-r.L), uintptr(vis.T-r.T), uintptr(vis.R-r.L), uintptr(vis.B-r.T))
				pSetWindowRgn.Call(e.hwnd, rg, 1)
			} else {
				pSetWindowRgn.Call(e.hwnd, 0, 1)
			}
			e.r, e.clip, e.shown = r, s.clip, true
		}
	}
	for k, e := range w.edits {
		if !seen[k] {
			if f, _, _ := pGetFocus.Call(); f == e.hwnd {
				pSetFocus.Call(w.hwnd)
			}
			e.destroy()
			delete(w.edits, k)
		}
	}
}

// editText is a field's text, trimmed.
func (w *Window) editText(key string) string {
	e := w.edits[key]
	if e == nil || e.hwnd == 0 {
		return ""
	}
	n, _, _ := pGetWindowTextLengthW.Call(e.hwnd)
	buf := make([]uint16, n+1)
	pGetWindowTextW.Call(e.hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return strings.TrimSpace(syscall.UTF16ToString(buf))
}

func (w *Window) setEditText(key, s string) {
	if e := w.edits[key]; e != nil && e.hwnd != 0 {
		pSetWindowTextW.Call(e.hwnd, up(utf16p(s)))
	}
}

// editProc passes Tab, Enter and Escape on to the window (the EDIT control
// would beep at them) and tells it which field has the focus.
func editProc(hwnd, m, wp, lp uintptr) uintptr {
	w := theWindow
	orig := editOrig[hwnd]
	if w != nil {
		switch uint32(m) {
		case wmKeyDown:
			switch wp {
			case vkTab, vkReturn, vkEscape, vkUp, vkDown:
				if wp == vkUp || wp == vkDown {
					if w.popup == nil {
						break
					}
				}
				pPostMessageW.Call(w.hwnd, wmAppEditKey, wp, 0)
				return 0
			}
		case wmChar:
			switch wp {
			case '\t', '\r', 0x1B:
				return 0
			}
		case wmSetFocus:
			for k, e := range w.edits {
				if e.hwnd == hwnd && w.focus != k {
					w.focus = k
					w.rebuild()
				}
			}
		case wmGetDlgCode:
			return dlgcWantAllKeys | dlgcWantChars
		}
	}
	r, _, _ := pCallWindowProcW.Call(orig, hwnd, m, wp, lp)
	return r
}
