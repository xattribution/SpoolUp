package tray

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// bridgeTitle starts the Bridge page's <title>; the app window takes the
// page's title, which is how a running Bridge is found again.
var bridgeTitle = "SpoolUp"

var (
	openMu     sync.Mutex
	lastLaunch time.Time
	found      []uintptr // EnumWindows results, guarded by openMu
	enumCB     = syscall.NewCallback(enumBridge)
)

// OpenBridge shows the Bridge window: brings an open one to the front, or
// opens it as a chromeless Edge app window (Chrome, then the default browser,
// if Edge is missing). Safe from any goroutine once Run has started.
func OpenBridge() {
	mu.Lock()
	p, t := port, active
	mu.Unlock()
	if p == 0 {
		return
	}
	logf := func(string, ...any) {}
	if t != nil {
		logf = t.logf
	}
	openBridge(p, logf)
}

func openBridge(p int, logf func(string, ...any)) {
	openMu.Lock()
	defer openMu.Unlock()
	if w := findBridgeWindows(); len(w) > 0 {
		bringToFront(w[0])
		logf("tray: Bridge window brought to front")
		return
	}
	// A window just launched has no title for a moment: don't open a second.
	if time.Since(lastLaunch) < 8*time.Second {
		logf("tray: Bridge window is still opening")
		return
	}
	url := BridgeURL(p)
	// Let the browser we start take the foreground; our click gave us the right.
	pAllowSetForegroundWindow.Call(asfwAny)
	for _, name := range []string{"msedge.exe", "chrome.exe"} {
		exe, err := findBrowser(name)
		if err != nil {
			continue
		}
		if err := launchApp(exe, url); err != nil {
			logf("tray: couldn't start %s: %v", exe, err)
			continue
		}
		lastLaunch = time.Now()
		logf("tray: Bridge opened in %s", exe)
		return
	}
	if err := shellOpen(url); err != nil {
		logf("tray: couldn't open %s: %v", url, err)
		return
	}
	lastLaunch = time.Now()
	logf("tray: Bridge opened in the default browser")
}

// windowProfile is the app window's own browser profile: it keeps the window
// apart from the player's browsing and remembers its size and place.
func windowProfile() string {
	dir := os.Getenv("LOCALAPPDATA")
	if dir == "" {
		dir, _ = os.UserCacheDir()
	}
	return filepath.Join(dir, "SpoolUp", "window")
}

func launchApp(exe, url string) error {
	profile := windowProfile()
	args := []string{"--app=" + url, "--user-data-dir=" + profile, "--no-first-run", "--no-default-browser-check"}
	// The size only the first time; after that the profile remembers what the
	// player chose. It's the outer size: the title bar takes ~32 px, and the
	// page is laid out for a viewport of about 1100x760.
	if _, err := os.Stat(profile); err != nil {
		args = append(args, "--window-size=1116,800")
	}
	cmd := exec.Command(exe, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func shellOpen(target string) error {
	r, _, err := pShellExecuteW.Call(0, uintptr(unsafe.Pointer(utf16Ptr("open"))), uintptr(unsafe.Pointer(utf16Ptr(target))), 0, 0, 1)
	if r <= 32 { // ShellExecute's errors are the small values
		return err
	}
	return nil
}

// Where browsers install, per name: per-machine, then per-user.
var browserDirs = map[string][]string{
	"msedge.exe": {`Microsoft\Edge\Application`},
	"chrome.exe": {`Google\Chrome\Application`},
}

// findBrowser locates a browser's exe: the App Paths registration Windows
// itself uses, then the usual install folders.
func findBrowser(name string) (string, error) {
	key := `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\` + name
	for _, root := range []syscall.Handle{syscall.HKEY_CURRENT_USER, syscall.HKEY_LOCAL_MACHINE} {
		if v, err := regString(root, key, ""); err == nil {
			v = strings.Trim(strings.TrimSpace(v), `"`)
			if isFile(v) {
				return v, nil
			}
		}
	}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		base := os.Getenv(env)
		if base == "" {
			continue
		}
		for _, d := range browserDirs[name] {
			if p := filepath.Join(base, d, name); isFile(p) {
				return p, nil
			}
		}
	}
	return "", errors.New("tray: " + name + " not found")
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// findBridgeWindows lists visible top-level browser windows showing the
// Bridge. An app window's title is the page title alone; a normal browser
// window (the deck in a tab, say) adds " - Microsoft Edge" and is skipped.
func findBridgeWindows() []uintptr {
	found = found[:0]
	pEnumWindows.Call(enumCB, 0)
	return append([]uintptr(nil), found...)
}

func enumBridge(hwnd, _ uintptr) uintptr {
	if v, _, _ := pIsWindowVisible.Call(hwnd); v == 0 {
		return 1
	}
	var buf [256]uint16
	n, _, _ := pGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	title := syscall.UTF16ToString(buf[:n])
	if !isBridgeTitle(title) {
		return 1
	}
	var pid uint32
	pGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	switch strings.ToLower(filepath.Base(processImage(pid))) {
	case "msedge.exe", "chrome.exe":
		found = append(found, hwnd)
	}
	return 1
}

func isBridgeTitle(title string) bool {
	if !strings.HasPrefix(title, bridgeTitle) {
		return false
	}
	for _, b := range []string{"Edge", "Chrome", "Chromium"} {
		if strings.Contains(title, b) {
			return false
		}
	}
	return true
}

func processImage(pid uint32) string {
	h, _, _ := pOpenProcess.Call(processQueryLimited, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	var buf [1024]uint16
	n := uint32(len(buf))
	if r, _, _ := pQueryFullProcessImageNameW.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func bringToFront(hwnd uintptr) {
	if v, _, _ := pIsIconic.Call(hwnd); v != 0 {
		pShowWindow.Call(hwnd, swRestore)
	}
	if r, _, _ := pSetForegroundWindow.Call(hwnd); r == 0 {
		// Windows refused the focus change (we weren't given the right);
		// this one asks the shell instead and at worst flashes the taskbar.
		pSwitchToThisWindow.Call(hwnd, 1)
	}
}

// closeBridgeWindows closes the Bridge when SpoolUp quits, so no window is
// left talking to a core that is gone.
func closeBridgeWindows() {
	openMu.Lock()
	defer openMu.Unlock()
	for _, w := range findBridgeWindows() {
		pPostMessageW.Call(w, wmClose, 0, 0)
	}
}
