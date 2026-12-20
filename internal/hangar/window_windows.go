//go:build windows

package hangar

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// Microsoft's WebView2 loader steps (find the runtime, create its
// environment) are done here in Go, so nothing ships with SpoolUp: the
// runtime's own DLL is loaded on the first Open, never before.

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	pRegisterClassEx    = user32.NewProc("RegisterClassExW")
	pCreateWindowEx     = user32.NewProc("CreateWindowExW")
	pDefWindowProc      = user32.NewProc("DefWindowProcW")
	pDestroyWindow      = user32.NewProc("DestroyWindow")
	pShowWindow         = user32.NewProc("ShowWindow")
	pSetForeground      = user32.NewProc("SetForegroundWindow")
	pGetClientRect      = user32.NewProc("GetClientRect")
	pSetWindowPos       = user32.NewProc("SetWindowPos")
	pPostMessage        = user32.NewProc("PostMessageW")
	pSendMessage        = user32.NewProc("SendMessageW")
	pGetMessage         = user32.NewProc("GetMessageW")
	pTranslate          = user32.NewProc("TranslateMessage")
	pDispatch           = user32.NewProc("DispatchMessageW")
	pPostQuit           = user32.NewProc("PostQuitMessage")
	pLoadCursor         = user32.NewProc("LoadCursorW")
	pSetTimer           = user32.NewProc("SetTimer")
	pKillTimer          = user32.NewProc("KillTimer")
	pGetDpiForWindow    = user32.NewProc("GetDpiForWindow")
	pSetThreadDpiCtx    = user32.NewProc("SetThreadDpiAwarenessContext")
	pDestroyIcon        = user32.NewProc("DestroyIcon")
	pGetModuleHandle    = kernel32.NewProc("GetModuleHandleW")
	pCoInitEx           = ole32.NewProc("CoInitializeEx")
	pCoUninit           = ole32.NewProc("CoUninitialize")
	pCoTaskMemAlloc     = ole32.NewProc("CoTaskMemAlloc")
	pCoTaskMemFree      = ole32.NewProc("CoTaskMemFree")
	pRegOpenKeyEx       = advapi32.NewProc("RegOpenKeyExW")
	pRegQueryValueEx    = advapi32.NewProc("RegQueryValueExW")
	pRegCloseKey        = advapi32.NewProc("RegCloseKey")
	pExtractIconEx      = shell32.NewProc("ExtractIconExW")
	pGetModuleFileNameW = kernel32.NewProc("GetModuleFileNameW")
)

const minVersion = "86.0.616.0"

// runtimeDLL finds the installed WebView2 runtime's client DLL: the stable
// channel's EdgeUpdate ClientState key, machine first, then the user's.
func runtimeDLL() (string, error) {
	key, _ := syscall.UTF16PtrFromString(`Software\Microsoft\EdgeUpdate\ClientState\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`)
	val, _ := syscall.UTF16PtrFromString("EBWebView")
	const hklm, hkcu = 0x80000002, 0x80000001
	const read = 0x20019 | 0x0200 // KEY_READ | KEY_WOW64_32KEY
	for _, root := range []uintptr{hklm, hkcu} {
		var h syscall.Handle
		if r, _, _ := pRegOpenKeyEx.Call(root, uintptr(unsafe.Pointer(key)), 0, read, uintptr(unsafe.Pointer(&h))); r != 0 {
			continue
		}
		buf := make([]uint16, 1024)
		n := uint32(len(buf) * 2)
		var typ uint32
		r, _, _ := pRegQueryValueEx.Call(uintptr(h), uintptr(unsafe.Pointer(val)), 0, uintptr(unsafe.Pointer(&typ)),
			uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
		pRegCloseKey.Call(uintptr(h))
		if r != 0 || (typ != 1 && typ != 2) { // REG_SZ, REG_EXPAND_SZ
			continue
		}
		dir := syscall.UTF16ToString(buf)
		if dir == "" || !filepath.IsAbs(dir) || compareVersions(filepath.Base(dir), minVersion) < 0 {
			continue
		}
		arch := "x64"
		if runtime.GOARCH == "arm64" {
			arch = "arm64"
		}
		dll := filepath.Join(dir, "EBWebView", arch, "EmbeddedBrowserWebView.dll")
		if _, err := os.Stat(dll); err == nil {
			return dll, nil
		}
	}
	return "", ErrNoRuntime
}

func compareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 4; i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// Available says whether the window can open here (the runtime is installed).
func Available() bool {
	_, err := runtimeDLL()
	return err == nil
}

// ---- COM ----

// Callers pass the addresses of out parameters as uintptr: keep what they
// point to on the heap and alive until the call returns.
//
//go:uintptrescapes
func comCall(obj unsafe.Pointer, slot int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

func comRelease(obj unsafe.Pointer) {
	if obj != nil {
		comCall(obj, 2)
	}
}

func utf16At(p *uint16) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), n*2)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

// coString reads a string WebView2 allocated and frees it.
func coString(p *uint16) string {
	s := utf16At(p)
	if p != nil {
		pCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	}
	return s
}

func coAlloc(s string) *uint16 {
	w, _ := syscall.UTF16FromString(s)
	r, _, _ := pCoTaskMemAlloc.Call(uintptr(len(w) * 2))
	if r == 0 {
		return nil
	}
	p := *(**uint16)(unsafe.Pointer(&r)) // memory COM owns, not Go's
	copy(unsafe.Slice(p, len(w)), w)
	return p
}

type guid struct {
	d1     uint32
	d2, d3 uint16
	d4     [8]byte
}

func mustGUID(s string) guid {
	h := strings.ReplaceAll(strings.Trim(s, "{}"), "-", "")
	b, err := hex.DecodeString(h)
	if err != nil || len(b) != 16 {
		panic("hangar: bad GUID " + s)
	}
	g := guid{d1: uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3]),
		d2: uint16(b[4])<<8 | uint16(b[5]), d3: uint16(b[6])<<8 | uint16(b[7])}
	copy(g.d4[:], b[8:])
	return g
}

// Interface ids, from WebView2.h (SDK 1.0.2903.40).
var (
	iidUnknown       = mustGUID("00000000-0000-0000-C000-000000000046")
	iidEnvCompleted  = mustGUID("4e8a3389-c9d8-4bd2-b6b5-124fee6cc14d")
	iidCtrlCompleted = mustGUID("6c4819f3-c9b7-4260-8127-c9f5bde7f68c")
	iidEnvOptions    = mustGUID("2fde08a8-1e9a-4766-8c05-95a9ceb9d1c5")
	iidNavStarting   = mustGUID("9adbe429-f36d-432b-9ddc-f8881fbd76e3")
	iidNavCompleted  = mustGUID("d33a35bf-1c49-4f98-93ab-006e0533fe1c")
	iidScriptDone    = mustGUID("49511172-cc67-4bca-9923-137112f4c4cc")
	iidNewWindow     = mustGUID("d4c185fe-c81c-4989-97af-2d3fa7ab5651")
	iidPermission    = mustGUID("15e1c6a3-c72a-4df3-91d7-d097fbec6bfd")
	iidDownload      = mustGUID("efedc989-c396-41ca-83f7-07f845a55724")
	iidWebView4      = mustGUID("20d02d59-6df2-42dc-bd06-f98a694b1302")
	iidSettings3     = mustGUID("fdb5ab74-af33-4854-84f0-0a631deb5eba")
	iidSettings4     = mustGUID("cb56846c-4168-4d53-b04f-03b6d6796ff2")
)

// Slots (WebView2.h order, after IUnknown's three).
const (
	envCreateController = 3

	ctrlPutIsVisible   = 4
	ctrlPutBounds      = 6
	ctrlMoveFocus      = 12
	ctrlNotifyMoved    = 23
	ctrlClose          = 24
	ctrlGetCoreWebView = 25

	wvGetSettings          = 3
	wvGetSource            = 4
	wvNavigate             = 5
	wvAddNavStarting       = 7
	wvAddNavCompleted      = 15
	wvAddPermission        = 23
	wvExecuteScript        = 29
	wvAddNewWindow         = 44
	wv4AddDownloadStarting = 75

	setPutWebMessage    = 6
	setPutStatusBar     = 10
	setPutDevTools      = 12
	setPutContextMenus  = 14
	setPutHostObjects   = 16
	set3PutAccelerators = 24
	set4PutPasswordSave = 26
	set4PutAutofill     = 28

	navGetURI      = 3
	navPutCancel   = 8
	ncGetIsSuccess = 3
	nwGetURI       = 3
	nwPutHandled   = 6
	permPutState   = 7
	dlPutCancel    = 5
)

// comObj is a COM object made in Go: its function table first, then what the
// functions need. It stays in keep while anything holds a reference.
type comObj struct {
	vtbl   *[11]uintptr
	refs   int32
	iid    guid
	invoke func(a uintptr, b unsafe.Pointer) uintptr
}

var (
	keepMu    sync.Mutex
	keep      = map[*comObj]bool{}
	vtHandler [11]uintptr
	vtOptions [11]uintptr
	vtOnce    sync.Once
	wndProcCB uintptr
)

func comQI(this *comObj, iid *guid, out *unsafe.Pointer) uintptr {
	if *iid == iidUnknown || *iid == this.iid {
		atomic.AddInt32(&this.refs, 1)
		*out = unsafe.Pointer(this)
		return 0
	}
	*out = nil
	return 0x80004002 // E_NOINTERFACE
}

func comAddRef(this *comObj) uintptr { return uintptr(atomic.AddInt32(&this.refs, 1)) }

func comRel(this *comObj) uintptr {
	n := atomic.AddInt32(&this.refs, -1)
	if n <= 0 {
		keepMu.Lock()
		delete(keep, this)
		keepMu.Unlock()
		return 0
	}
	return uintptr(n)
}

func comInvoke(this *comObj, a uintptr, b unsafe.Pointer) uintptr {
	if this.invoke != nil {
		return this.invoke(a, b)
	}
	return 0
}

func optArgs(_ *comObj, v **uint16) uintptr    { *v = coAlloc(""); return 0 }
func optLang(_ *comObj, v **uint16) uintptr    { *v = coAlloc(""); return 0 }
func optVersion(_ *comObj, v **uint16) uintptr { *v = coAlloc(minVersion); return 0 }
func optSSO(_ *comObj, v *int32) uintptr       { *v = 0; return 0 } // never sign in with the Windows account
func optPut(_ *comObj, _ uintptr) uintptr      { return 0 }

func initCallbacks() {
	vtOnce.Do(func() {
		qi, ar, rl := syscall.NewCallback(comQI), syscall.NewCallback(comAddRef), syscall.NewCallback(comRel)
		vtHandler = [11]uintptr{qi, ar, rl, syscall.NewCallback(comInvoke)}
		put := syscall.NewCallback(optPut)
		vtOptions = [11]uintptr{qi, ar, rl, syscall.NewCallback(optArgs), put, syscall.NewCallback(optLang), put,
			syscall.NewCallback(optVersion), put, syscall.NewCallback(optSSO), put}
		wndProcCB = syscall.NewCallback(wndProc)
	})
}

func newObj(vt *[11]uintptr, iid guid, invoke func(a uintptr, b unsafe.Pointer) uintptr) *comObj {
	o := &comObj{vtbl: vt, refs: 1, iid: iid, invoke: invoke}
	keepMu.Lock()
	keep[o] = true
	keepMu.Unlock()
	return o
}

func (o *comObj) ptr() uintptr { return uintptr(unsafe.Pointer(o)) }

// ---- the window ----

// Window is the open hangar window.
type Window struct {
	o    Options
	hwnd uintptr
	ctrl unsafe.Pointer
	wv   unsafe.Pointer
	env  unsafe.Pointer
	key  string // the page global the read's answer waits in

	qmu   sync.Mutex
	queue []func()

	// The window thread's: the read.
	reading  bool      // a read runs in the page; the timer polls it
	readAt   time.Time // when it started (or the last try that found no list)
	done     bool      // a read went to OnRead and was taken
	failed   bool      // the last read failed: the next one waits for a page load
	polling  bool      // a poll is out
	icons    [2]uintptr
	ready    chan error
	finished chan struct{}
	once     sync.Once
}

const (
	wmRun       = 0x8000 + 7 // WM_APP + 7
	timerRead   = 1
	readEvery   = 500 * time.Millisecond
	readTimeout = 3 * time.Minute
	retryNoList = 3 * time.Second
)

var (
	winMu sync.Mutex
	wins  = map[uintptr]*Window{}
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type rect struct{ left, top, right, bottom int32 }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      [2]int32
	private uint32
}

var classOnce sync.Once

const className = "SpoolUpHangar"

// Open makes the window, shows it and opens o.Start in it. It returns once
// the page is on its way (or WebView2 failed to start).
func Open(o Options) (*Window, error) {
	if o.DataDir == "" || !filepath.IsAbs(o.DataDir) {
		return nil, errors.New("hangar: the window's profile folder needs a full path")
	}
	if o.Start == "" {
		o.Start = PledgesURL
	}
	if !o.AllowedTop(o.Start) {
		return nil, fmt.Errorf("hangar: %s isn't RSI's site", o.Start)
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	dll, err := runtimeDLL()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(o.DataDir, 0o700); err != nil {
		return nil, err
	}
	var kb [12]byte
	_, _ = rand.Read(kb[:])
	initCallbacks()
	w := &Window{o: o, key: "__spoolup_" + hex.EncodeToString(kb[:]), ready: make(chan error, 1), finished: make(chan struct{})}
	go w.thread(dll)
	select {
	case err := <-w.ready:
		if err != nil {
			return nil, err
		}
		return w, nil
	case <-time.After(30 * time.Second):
		w.Close()
		return nil, errors.New("hangar: WebView2 didn't start")
	}
}

func (w *Window) thread(dll string) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer w.finish()
	pCoInitEx.Call(0, 2) // COINIT_APARTMENTTHREADED
	defer pCoUninit.Call()
	if pSetThreadDpiCtx.Find() == nil {
		pSetThreadDpiCtx.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	}
	hinst, _, _ := pGetModuleHandle.Call(0)
	w.icons = exeIcons()
	classOnce.Do(func() {
		cursor, _, _ := pLoadCursor.Call(0, 32512) // IDC_ARROW
		cls, _ := syscall.UTF16PtrFromString(className)
		wc := wndClassEx{style: 0x0003, lpfnWndProc: wndProcCB, hInstance: hinst, hCursor: cursor, hbrBackground: 6, lpszClassName: cls}
		wc.cbSize = uint32(unsafe.Sizeof(wc))
		pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	})
	cls, _ := syscall.UTF16PtrFromString(className)
	title, _ := syscall.UTF16PtrFromString(w.o.Title)
	const style = 0x00CF0000 // WS_OVERLAPPEDWINDOW
	const def = 0x80000000   // CW_USEDEFAULT
	hwnd, _, _ := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)), style, def, def, def, def, 0, 0, hinst, 0)
	if hwnd == 0 {
		w.ready <- errors.New("hangar: the window couldn't be made")
		return
	}
	w.hwnd = hwnd
	winMu.Lock()
	wins[hwnd] = w
	winMu.Unlock()
	if w.icons[0] != 0 {
		pSendMessage.Call(hwnd, 0x0080, 1, w.icons[0]) // WM_SETICON ICON_BIG
		pSendMessage.Call(hwnd, 0x0080, 0, w.icons[1]) // ICON_SMALL
	}
	dpi := uintptr(96)
	if pGetDpiForWindow.Find() == nil {
		if d, _, _ := pGetDpiForWindow.Call(hwnd); d > 0 {
			dpi = d
		}
	}
	const noMoveZ = 0x0002 | 0x0004 // SWP_NOMOVE | SWP_NOZORDER
	pSetWindowPos.Call(hwnd, 0, 0, 0, 1040*dpi/96, 860*dpi/96, noMoveZ)

	lib, err := syscall.LoadDLL(dll)
	if err != nil {
		w.fail(err)
		return
	}
	proc, err := lib.FindProc("CreateWebViewEnvironmentWithOptionsInternal")
	if err != nil {
		w.fail(err)
		return
	}
	dataDir, _ := syscall.UTF16PtrFromString(w.o.DataDir)
	opts := newObj(&vtOptions, iidEnvOptions, nil)
	envDone := newObj(&vtHandler, iidEnvCompleted, func(code uintptr, envp unsafe.Pointer) uintptr {
		if uint32(code) != 0 || envp == nil {
			w.fail(fmt.Errorf("hangar: WebView2 didn't start (0x%x)", uint32(code)))
			return 0
		}
		comCall(envp, 1) // kept for the window's life
		w.env = envp
		ctrlDone := newObj(&vtHandler, iidCtrlCompleted, func(code uintptr, ctrl unsafe.Pointer) uintptr {
			if uint32(code) != 0 || ctrl == nil {
				w.fail(fmt.Errorf("hangar: WebView2's view didn't start (0x%x)", uint32(code)))
				return 0
			}
			comCall(ctrl, 1)
			w.setup(ctrl)
			return 0
		})
		if hr := comCall(envp, envCreateController, w.hwnd, ctrlDone.ptr()); hr != 0 {
			w.fail(fmt.Errorf("hangar: WebView2's view couldn't be made (0x%x)", uint32(hr)))
		}
		comRel(ctrlDone)
		return 0
	})
	const runtimeInstalled = 0
	if hr, _, _ := proc.Call(1, runtimeInstalled, uintptr(unsafe.Pointer(dataDir)), opts.ptr(), envDone.ptr()); hr != 0 {
		comRel(opts)
		comRel(envDone)
		w.fail(fmt.Errorf("hangar: WebView2 didn't start (0x%x)", uint32(hr)))
		return
	}
	runtime.KeepAlive(dataDir)
	comRel(opts)
	comRel(envDone)
	pShowWindow.Call(hwnd, 1) // SW_SHOWNORMAL
	pSetForeground.Call(hwnd)
	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if r == 0 || int32(r) == -1 {
			break
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
	if w.wv != nil {
		comRelease(w.wv)
		w.wv = nil
	}
	if w.env != nil {
		comRelease(w.env)
		w.env = nil
	}
}

// exeIcons are SpoolUp's own icons, from its executable.
func exeIcons() (out [2]uintptr) {
	buf := make([]uint16, 1024)
	n, _, _ := pGetModuleFileNameW.Call(0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || pExtractIconEx.Find() != nil {
		return
	}
	pExtractIconEx.Call(uintptr(unsafe.Pointer(&buf[0])), 0, uintptr(unsafe.Pointer(&out[0])), uintptr(unsafe.Pointer(&out[1])), 1)
	return
}

func (w *Window) fail(err error) {
	select {
	case w.ready <- err:
	default:
	}
	w.o.Logf("hangar: %v", err)
	pDestroyWindow.Call(w.hwnd)
}

// setup configures the view, its checks, and opens the start page.
func (w *Window) setup(ctrl unsafe.Pointer) {
	w.ctrl = ctrl
	var wv unsafe.Pointer
	comCall(ctrl, ctrlGetCoreWebView, uintptr(unsafe.Pointer(&wv)))
	if wv == nil {
		w.fail(errors.New("hangar: WebView2 gave no view"))
		return
	}
	w.wv = wv
	settle(wv)
	var token int64
	add := func(on unsafe.Pointer, slot int, iid guid, fn func(a uintptr, b unsafe.Pointer) uintptr) {
		h := newObj(&vtHandler, iid, fn)
		comCall(on, slot, h.ptr(), uintptr(unsafe.Pointer(&token)))
		comRel(h)
	}
	// The page goes only to RSI's site. Frames aren't checked: sign-in
	// checks and captchas live on other sites.
	add(wv, wvAddNavStarting, iidNavStarting, func(_ uintptr, ap unsafe.Pointer) uintptr {
		var p *uint16
		comCall(ap, navGetURI, uintptr(unsafe.Pointer(&p)))
		if u := coString(p); !w.o.AllowedTop(u) {
			w.o.Logf("hangar: refused a page off RSI's site (%s)", hostOf(u))
			comCall(ap, navPutCancel, 1)
		}
		return 0
	})
	add(wv, wvAddNavCompleted, iidNavCompleted, func(_ uintptr, ap unsafe.Pointer) uintptr {
		var ok int32
		comCall(ap, ncGetIsSuccess, uintptr(unsafe.Pointer(&ok)))
		if ok != 0 {
			w.check(true)
		}
		return 0
	})
	// A pop-up on RSI's site opens here; any other is dropped.
	add(wv, wvAddNewWindow, iidNewWindow, func(_ uintptr, ap unsafe.Pointer) uintptr {
		var p *uint16
		comCall(ap, nwGetURI, uintptr(unsafe.Pointer(&p)))
		u := coString(p)
		comCall(ap, nwPutHandled, 1)
		if w.o.AllowedTop(u) {
			w.navigate(u)
		}
		return 0
	})
	add(wv, wvAddPermission, iidPermission, func(_ uintptr, ap unsafe.Pointer) uintptr {
		comCall(ap, permPutState, 2) // DENY: camera, location, notifications, clipboard…
		return 0
	})
	var wv4 unsafe.Pointer
	if comCall(wv, 0, uintptr(unsafe.Pointer(&iidWebView4)), uintptr(unsafe.Pointer(&wv4))) == 0 && wv4 != nil {
		add(wv4, wv4AddDownloadStarting, iidDownload, func(_ uintptr, ap unsafe.Pointer) uintptr {
			comCall(ap, dlPutCancel, 1) // the hangar window downloads nothing
			return 0
		})
		comRelease(wv4)
	}
	w.resize()
	comCall(ctrl, ctrlPutIsVisible, 1)
	comCall(ctrl, ctrlMoveFocus, 0)
	pSetTimer.Call(w.hwnd, timerRead, uintptr(readEvery/time.Millisecond), 0)
	w.navigate(w.o.Start)
	select {
	case w.ready <- nil:
	default:
	}
}

// settle: no DevTools, context menu, browser shortcuts, host objects or web
// messages; no saved passwords or autofill; the status bar on (it shows
// where a link goes, with no address bar).
func settle(wv unsafe.Pointer) {
	var st unsafe.Pointer
	comCall(wv, wvGetSettings, uintptr(unsafe.Pointer(&st)))
	if st == nil {
		return
	}
	comCall(st, setPutDevTools, 0)
	comCall(st, setPutContextMenus, 0)
	comCall(st, setPutStatusBar, 1)
	comCall(st, setPutHostObjects, 0)
	comCall(st, setPutWebMessage, 0)
	var s3, s4 unsafe.Pointer
	if comCall(st, 0, uintptr(unsafe.Pointer(&iidSettings3)), uintptr(unsafe.Pointer(&s3))) == 0 && s3 != nil {
		comCall(s3, set3PutAccelerators, 0)
		comRelease(s3)
	}
	if comCall(st, 0, uintptr(unsafe.Pointer(&iidSettings4)), uintptr(unsafe.Pointer(&s4))) == 0 && s4 != nil {
		comCall(s4, set4PutPasswordSave, 0)
		comCall(s4, set4PutAutofill, 0)
		comRelease(s4)
	}
	comRelease(st)
}

func hostOf(u string) string {
	if i := strings.Index(u, "://"); i >= 0 {
		u = u[i+3:]
	}
	if i := strings.IndexAny(u, "/?#"); i >= 0 {
		u = u[:i]
	}
	return u
}

func (w *Window) source() string {
	if w.wv == nil {
		return ""
	}
	var p *uint16
	comCall(w.wv, wvGetSource, uintptr(unsafe.Pointer(&p)))
	return coString(p)
}

// check starts a read when the page is the pledge list: at once after a
// page loads, else (fresh false, from the timer) when the last try found
// no list a while ago, for a sign-in that ends without loading a page.
// On the window's thread.
func (w *Window) check(fresh bool) {
	if w.done || w.reading || w.wv == nil {
		return
	}
	if !fresh && (w.failed || time.Since(w.readAt) < retryNoList) {
		return
	}
	w.failed = false
	if !w.o.IsPledges(w.source()) {
		return
	}
	w.reading, w.readAt = true, time.Now()
	w.exec(startScript(w.key), nil)
}

// poll asks the page for the read's answer. On the window's thread.
func (w *Window) poll() {
	if !w.reading || w.polling || w.done {
		w.check(false)
		return
	}
	if time.Since(w.readAt) > readTimeout {
		w.o.Logf("hangar: the read took too long")
		w.reading = false
		return
	}
	w.polling = true
	w.exec(pollScript(w.key), func(out string) {
		w.polling = false
		var s string
		if json.Unmarshal([]byte(out), &s) != nil {
			return
		}
		r, raw, err := ParseRead(s)
		if err != nil {
			w.o.Logf("%v", err)
			w.reading = false
			return
		}
		switch r.State {
		case "busy":
			return
		case "none": // the page changed under the read: start again on the next look
			w.reading = false
			return
		}
		w.reading = false
		w.readAt = time.Now()
		if r.State == "nolist" {
			return
		}
		if r.State != "ok" {
			w.o.Logf("hangar: the read failed (%s)", r.Why)
			w.failed = true
		} else {
			w.done = true // one read per opening
		}
		go func() {
			if w.o.OnRead != nil && w.o.OnRead(r, raw) {
				w.Close()
			}
		}()
	})
}

// exec runs a script in the page; then gets its result as JSON. On the
// window's thread.
func (w *Window) exec(script string, then func(string)) {
	sp, _ := syscall.UTF16PtrFromString(script)
	h := newObj(&vtHandler, iidScriptDone, func(code uintptr, res unsafe.Pointer) uintptr {
		out := ""
		if uint32(code) == 0 {
			out = utf16At((*uint16)(res))
		}
		if then != nil {
			then(out)
		}
		return 0
	})
	if hr := comCall(w.wv, wvExecuteScript, uintptr(unsafe.Pointer(sp)), h.ptr()); hr != 0 {
		w.reading, w.polling = false, false
	}
	comRel(h)
	runtime.KeepAlive(sp)
}

func (w *Window) navigate(u string) {
	p, _ := syscall.UTF16PtrFromString(u)
	comCall(w.wv, wvNavigate, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}

func (w *Window) resize() {
	if w.ctrl == nil {
		return
	}
	var r rect
	pGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
	comCall(w.ctrl, ctrlPutBounds, uintptr(unsafe.Pointer(&r)))
}

// post runs fn on the window's thread. It's false once the window closed.
func (w *Window) post(fn func()) bool {
	select {
	case <-w.finished:
		return false
	default:
	}
	w.qmu.Lock()
	w.queue = append(w.queue, fn)
	w.qmu.Unlock()
	r, _, _ := pPostMessage.Call(w.hwnd, wmRun, 0, 0)
	return r != 0
}

func (w *Window) runQueue() {
	w.qmu.Lock()
	q := w.queue
	w.queue = nil
	w.qmu.Unlock()
	for _, fn := range q {
		func() {
			defer func() { _ = recover() }()
			fn()
		}()
	}
}

func wndProc(hwnd, m, wParam, lParam uintptr) uintptr {
	winMu.Lock()
	w := wins[hwnd]
	winMu.Unlock()
	if w == nil {
		r, _, _ := pDefWindowProc.Call(hwnd, m, wParam, lParam)
		return r
	}
	switch uint32(m) {
	case wmRun:
		w.runQueue()
		return 0
	case 0x0113: // WM_TIMER
		if wParam == timerRead {
			w.poll()
		}
		return 0
	case 0x0005: // WM_SIZE
		w.resize()
		return 0
	case 0x0003: // WM_MOVE
		if w.ctrl != nil {
			comCall(w.ctrl, ctrlNotifyMoved)
		}
	case 0x0007: // WM_SETFOCUS
		if w.ctrl != nil {
			comCall(w.ctrl, ctrlMoveFocus, 0)
		}
		return 0
	case 0x0010: // WM_CLOSE
		pKillTimer.Call(hwnd, timerRead)
		if w.ctrl != nil {
			comCall(w.ctrl, ctrlClose)
			comRelease(w.ctrl)
			w.ctrl = nil
		}
		pDestroyWindow.Call(hwnd)
		return 0
	case 0x0002: // WM_DESTROY
		winMu.Lock()
		delete(wins, hwnd)
		winMu.Unlock()
		for _, ic := range w.icons {
			if ic != 0 {
				pDestroyIcon.Call(ic)
			}
		}
		pPostQuit.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, m, wParam, lParam)
	return r
}

func (w *Window) finish() {
	w.once.Do(func() {
		select {
		case w.ready <- errors.New("hangar: the window closed"):
		default:
		}
		close(w.finished)
		if w.o.OnClosed != nil {
			go w.o.OnClosed()
		}
	})
}

// Focus brings the window to the front.
func (w *Window) Focus() {
	w.post(func() {
		pShowWindow.Call(w.hwnd, 9) // SW_RESTORE
		pSetForeground.Call(w.hwnd)
	})
}

// Close closes the window and waits until it has.
func (w *Window) Close() {
	if w.post(func() { pPostMessage.Call(w.hwnd, 0x0010, 0, 0) }) {
		<-w.finished
	}
}

// Done is closed once the window has closed.
func (w *Window) Done() <-chan struct{} { return w.finished }
