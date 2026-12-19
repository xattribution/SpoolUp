package tray

import (
	"syscall"
)

// The Win32 calls the tray needs, bound lazily so a missing export (an old
// Windows) is an error at the call, not a crash at start-up.
var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	pRegisterClassExW            = user32.NewProc("RegisterClassExW")
	pCreateWindowExW             = user32.NewProc("CreateWindowExW")
	pDestroyWindow               = user32.NewProc("DestroyWindow")
	pDefWindowProcW              = user32.NewProc("DefWindowProcW")
	pGetMessageW                 = user32.NewProc("GetMessageW")
	pTranslateMessage            = user32.NewProc("TranslateMessage")
	pDispatchMessageW            = user32.NewProc("DispatchMessageW")
	pPostMessageW                = user32.NewProc("PostMessageW")
	pPostQuitMessage             = user32.NewProc("PostQuitMessage")
	pRegisterWindowMessageW      = user32.NewProc("RegisterWindowMessageW")
	pChangeWindowMessageFilterEx = user32.NewProc("ChangeWindowMessageFilterEx")
	pSetTimer                    = user32.NewProc("SetTimer")
	pKillTimer                   = user32.NewProc("KillTimer")
	pCreatePopupMenu             = user32.NewProc("CreatePopupMenu")
	pAppendMenuW                 = user32.NewProc("AppendMenuW")
	pSetMenuDefaultItem          = user32.NewProc("SetMenuDefaultItem")
	pTrackPopupMenuEx            = user32.NewProc("TrackPopupMenuEx")
	pDestroyMenu                 = user32.NewProc("DestroyMenu")
	pGetCursorPos                = user32.NewProc("GetCursorPos")
	pSetForegroundWindow         = user32.NewProc("SetForegroundWindow")
	pAllowSetForegroundWindow    = user32.NewProc("AllowSetForegroundWindow")
	pSwitchToThisWindow          = user32.NewProc("SwitchToThisWindow")
	pShowWindow                  = user32.NewProc("ShowWindow")
	pIsIconic                    = user32.NewProc("IsIconic")
	pIsWindowVisible             = user32.NewProc("IsWindowVisible")
	pGetWindowTextW              = user32.NewProc("GetWindowTextW")
	pGetWindowThreadProcessId    = user32.NewProc("GetWindowThreadProcessId")
	pEnumWindows                 = user32.NewProc("EnumWindows")
	pFindWindowW                 = user32.NewProc("FindWindowW")
	pGetSystemMetrics            = user32.NewProc("GetSystemMetrics")
	pGetSystemMetricsForDpi      = user32.NewProc("GetSystemMetricsForDpi")
	pGetDpiForSystem             = user32.NewProc("GetDpiForSystem")
	pSetThreadDpiAwarenessCtx    = user32.NewProc("SetThreadDpiAwarenessContext")
	pCreateIconFromResourceEx    = user32.NewProc("CreateIconFromResourceEx")
	pDestroyIcon                 = user32.NewProc("DestroyIcon")

	pShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
	pShellExecuteW    = shell32.NewProc("ShellExecuteW")

	pGetModuleHandleW           = kernel32.NewProc("GetModuleHandleW")
	pCreateMutexW               = kernel32.NewProc("CreateMutexW")
	pOpenProcess                = kernel32.NewProc("OpenProcess")
	pQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")

	pRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
	pRegDeleteValueW = advapi32.NewProc("RegDeleteValueW")
)

const (
	wmNull        = 0x0000
	wmDestroy     = 0x0002
	wmClose       = 0x0010
	wmCommand     = 0x0111
	wmTimer       = 0x0113
	wmContextMenu = 0x007B
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205
	wmUser        = 0x0400
	wmApp         = 0x8000

	ninSelect           = wmUser + 0
	ninKeySelect        = wmUser + 1
	ninBalloonUserClick = wmUser + 5

	nimAdd        = 0
	nimModify     = 1
	nimDelete     = 2
	nimSetVersion = 4

	nifMessage  = 0x01
	nifIcon     = 0x02
	nifTip      = 0x04
	nifInfo     = 0x10
	nifShowTip  = 0x80
	niifInfo    = 0x01
	niifUser    = 0x04
	niifLargeIc = 0x20

	notifyIconVersion4 = 4

	mfString    = 0x0000
	mfSeparator = 0x0800
	mfChecked   = 0x0008

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100
	tpmBottomAlign = 0x0020

	wsPopup       = 0x80000000
	wsExToolWin   = 0x00000080
	swRestore     = 9
	smCxIcon      = 11
	smCxSmIcon    = 49
	lrDefaultClr  = 0
	msgfltAllow   = 1
	asfwAny       = 0xFFFFFFFF
	errAlreadyExs = 183
	errClassExs   = 1410

	processQueryLimited = 0x1000
)

type point struct{ X, Y int32 }

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

// notifyIconData is NOTIFYICONDATAW; Go's natural alignment matches the C
// layout on both 386 and amd64.
type notifyIconData struct {
	Size            uint32
	Wnd             uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32 // also uTimeout
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GUIDItem        [16]byte
	BalloonIcon     uintptr
}

// copyUTF16 writes s into a fixed WCHAR buffer, cut to fit with its zero.
func copyUTF16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(truncateUTF16(s, len(dst)))
	n := copy(dst, u)
	if n == len(dst) {
		dst[n-1] = 0
	}
}

func utf16Ptr(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil { // s held a NUL; callers pass constants and URLs
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}
