package winui

import (
	"syscall"
	"unsafe"
)

// The Win32, GDI, GDI+ and DWM calls the window needs, bound lazily so a
// missing export (an older Windows) fails at the call, not at start-up.
var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	gdiplus  = syscall.NewLazyDLL("gdiplus.dll")

	pRegisterClassExW               = user32.NewProc("RegisterClassExW")
	pCreateWindowExW                = user32.NewProc("CreateWindowExW")
	pDestroyWindow                  = user32.NewProc("DestroyWindow")
	pDefWindowProcW                 = user32.NewProc("DefWindowProcW")
	pCallWindowProcW                = user32.NewProc("CallWindowProcW")
	pSetWindowLongPtrW              = user32.NewProc("SetWindowLongPtrW")
	pGetMessageW                    = user32.NewProc("GetMessageW")
	pTranslateMessage               = user32.NewProc("TranslateMessage")
	pDispatchMessageW               = user32.NewProc("DispatchMessageW")
	pPostMessageW                   = user32.NewProc("PostMessageW")
	pSendMessageW                   = user32.NewProc("SendMessageW")
	pPostQuitMessage                = user32.NewProc("PostQuitMessage")
	pShowWindow                     = user32.NewProc("ShowWindow")
	pIsWindowVisible                = user32.NewProc("IsWindowVisible")
	pIsIconic                       = user32.NewProc("IsIconic")
	pIsZoomed                       = user32.NewProc("IsZoomed")
	pSetForegroundWindow            = user32.NewProc("SetForegroundWindow")
	pBringWindowToTop               = user32.NewProc("BringWindowToTop")
	pSetFocus                       = user32.NewProc("SetFocus")
	pGetFocus                       = user32.NewProc("GetFocus")
	pBeginPaint                     = user32.NewProc("BeginPaint")
	pEndPaint                       = user32.NewProc("EndPaint")
	pGetClientRect                  = user32.NewProc("GetClientRect")
	pGetWindowRect                  = user32.NewProc("GetWindowRect")
	pInvalidateRect                 = user32.NewProc("InvalidateRect")
	pSetWindowPos                   = user32.NewProc("SetWindowPos")
	pSetWindowRgn                   = user32.NewProc("SetWindowRgn")
	pSetTimer                       = user32.NewProc("SetTimer")
	pKillTimer                      = user32.NewProc("KillTimer")
	pLoadCursorW                    = user32.NewProc("LoadCursorW")
	pSetCursor                      = user32.NewProc("SetCursor")
	pSetCapture                     = user32.NewProc("SetCapture")
	pReleaseCapture                 = user32.NewProc("ReleaseCapture")
	pTrackMouseEvent                = user32.NewProc("TrackMouseEvent")
	pGetKeyState                    = user32.NewProc("GetKeyState")
	pGetDpiForWindow                = user32.NewProc("GetDpiForWindow")
	pGetSystemMetricsForDpi         = user32.NewProc("GetSystemMetricsForDpi")
	pAdjustWindowRectExForDpi       = user32.NewProc("AdjustWindowRectExForDpi")
	pMonitorFromWindow              = user32.NewProc("MonitorFromWindow")
	pMonitorFromRect                = user32.NewProc("MonitorFromRect")
	pGetMonitorInfoW                = user32.NewProc("GetMonitorInfoW")
	pSetThreadDpiAwarenessContext   = user32.NewProc("SetThreadDpiAwarenessContext")
	pCreateIconFromResourceEx       = user32.NewProc("CreateIconFromResourceEx")
	pDestroyIcon                    = user32.NewProc("DestroyIcon")
	pGetWindowTextW                 = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW           = user32.NewProc("GetWindowTextLengthW")
	pSetWindowTextW                 = user32.NewProc("SetWindowTextW")
	pOpenClipboard                  = user32.NewProc("OpenClipboard")
	pCloseClipboard                 = user32.NewProc("CloseClipboard")
	pEmptyClipboard                 = user32.NewProc("EmptyClipboard")
	pSetClipboardData               = user32.NewProc("SetClipboardData")
	pFillRect                       = user32.NewProc("FillRect")
	pDrawTextW                      = user32.NewProc("DrawTextW")
	pGetDC                          = user32.NewProc("GetDC")
	pReleaseDC                      = user32.NewProc("ReleaseDC")
	pAllowSetForegroundWindow       = user32.NewProc("AllowSetForegroundWindow")
	pGetForegroundWindow            = user32.NewProc("GetForegroundWindow")
	pGetWindowThreadProcessId       = user32.NewProc("GetWindowThreadProcessId")
	pAttachThreadInput              = user32.NewProc("AttachThreadInput")
	pFlashWindowEx                  = user32.NewProc("FlashWindowEx")
	pGetUserDefaultUILanguage       = kernel32.NewProc("GetUserDefaultUILanguage")
	pGetCurrentThreadId             = kernel32.NewProc("GetCurrentThreadId")
	pGetModuleHandleW               = kernel32.NewProc("GetModuleHandleW")
	pGlobalAlloc                    = kernel32.NewProc("GlobalAlloc")
	pGlobalLock                     = kernel32.NewProc("GlobalLock")
	pGlobalUnlock                   = kernel32.NewProc("GlobalUnlock")
	pGlobalFree                     = kernel32.NewProc("GlobalFree")
	pShellExecuteW                  = shell32.NewProc("ShellExecuteW")
	pSetAppUserModelID              = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	pDwmSetWindowAttribute          = dwmapi.NewProc("DwmSetWindowAttribute")
	pCreateCompatibleDC             = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection               = gdi32.NewProc("CreateDIBSection")
	pDeleteDC                       = gdi32.NewProc("DeleteDC")
	pDeleteObject                   = gdi32.NewProc("DeleteObject")
	pSelectObject                   = gdi32.NewProc("SelectObject")
	pBitBlt                         = gdi32.NewProc("BitBlt")
	pCreateFontW                    = gdi32.NewProc("CreateFontW")
	pSetTextColor                   = gdi32.NewProc("SetTextColor")
	pSetBkColor                     = gdi32.NewProc("SetBkColor")
	pSetBkMode                      = gdi32.NewProc("SetBkMode")
	pSetTextCharacterExtra          = gdi32.NewProc("SetTextCharacterExtra")
	pGetTextExtentPoint32W          = gdi32.NewProc("GetTextExtentPoint32W")
	pGetTextMetricsW                = gdi32.NewProc("GetTextMetricsW")
	pCreateSolidBrush               = gdi32.NewProc("CreateSolidBrush")
	pCreateRectRgn                  = gdi32.NewProc("CreateRectRgn")
	pSaveDC                         = gdi32.NewProc("SaveDC")
	pRestoreDC                      = gdi32.NewProc("RestoreDC")
	pIntersectClipRect              = gdi32.NewProc("IntersectClipRect")
	pAddFontMemResourceEx           = gdi32.NewProc("AddFontMemResourceEx")
	pGdiplusStartup                 = gdiplus.NewProc("GdiplusStartup")
	pGdipCreateFromHDC              = gdiplus.NewProc("GdipCreateFromHDC")
	pGdipDeleteGraphics             = gdiplus.NewProc("GdipDeleteGraphics")
	pGdipSetSmoothingMode           = gdiplus.NewProc("GdipSetSmoothingMode")
	pGdipSetPixelOffsetMode         = gdiplus.NewProc("GdipSetPixelOffsetMode")
	pGdipSetClipRectI               = gdiplus.NewProc("GdipSetClipRectI")
	pGdipResetClip                  = gdiplus.NewProc("GdipResetClip")
	pGdipFlush                      = gdiplus.NewProc("GdipFlush")
	pGdipCreateSolidFill            = gdiplus.NewProc("GdipCreateSolidFill")
	pGdipCreateLineBrush            = gdiplus.NewProc("GdipCreateLineBrush")
	pGdipDeleteBrush                = gdiplus.NewProc("GdipDeleteBrush")
	pGdipCreatePen1                 = gdiplus.NewProc("GdipCreatePen1")
	pGdipDeletePen                  = gdiplus.NewProc("GdipDeletePen")
	pGdipSetPenLineCap197819        = gdiplus.NewProc("GdipSetPenLineCap197819")
	pGdipSetPenLineJoin             = gdiplus.NewProc("GdipSetPenLineJoin")
	pGdipCreatePath                 = gdiplus.NewProc("GdipCreatePath")
	pGdipDeletePath                 = gdiplus.NewProc("GdipDeletePath")
	pGdipStartPathFigure            = gdiplus.NewProc("GdipStartPathFigure")
	pGdipClosePathFigure            = gdiplus.NewProc("GdipClosePathFigure")
	pGdipAddPathLine                = gdiplus.NewProc("GdipAddPathLine")
	pGdipAddPathBezier              = gdiplus.NewProc("GdipAddPathBezier")
	pGdipAddPathArc                 = gdiplus.NewProc("GdipAddPathArc")
	pGdipAddPathEllipse             = gdiplus.NewProc("GdipAddPathEllipse")
	pGdipFillPath                   = gdiplus.NewProc("GdipFillPath")
	pGdipDrawPath                   = gdiplus.NewProc("GdipDrawPath")
	pGdipFillEllipse                = gdiplus.NewProc("GdipFillEllipse")
	pGdipDrawEllipse                = gdiplus.NewProc("GdipDrawEllipse")
	pGdipFillRectangle              = gdiplus.NewProc("GdipFillRectangle")
	pGdipDrawLine                   = gdiplus.NewProc("GdipDrawLine")
	pGdipDrawArc                    = gdiplus.NewProc("GdipDrawArc")
	pGdipCreatePathGradientFromPath = gdiplus.NewProc("GdipCreatePathGradientFromPath")
	pGdipSetPathGradientCenterColor = gdiplus.NewProc("GdipSetPathGradientCenterColor")
	pGdipSetPathGradientSurround    = gdiplus.NewProc("GdipSetPathGradientSurroundColorsWithCount")
)

const (
	wmCreate           = 0x0001
	wmDestroy          = 0x0002
	wmSize             = 0x0005
	wmSetFocus         = 0x0007
	wmKillFocus        = 0x0008
	wmPaint            = 0x000F
	wmClose            = 0x0010
	wmEraseBkgnd       = 0x0014
	wmShowWindow       = 0x0018
	wmSetCursor        = 0x0020
	wmGetMinMaxInfo    = 0x0024
	wmSetFont          = 0x0030
	wmSetIcon          = 0x0080
	wmKeyDown          = 0x0100
	wmChar             = 0x0102
	wmSysKeyDown       = 0x0104
	wmCommand          = 0x0111
	wmTimer            = 0x0113
	wmCtlColorEdit     = 0x0133
	wmCtlColorStatic   = 0x0138
	wmMouseMove        = 0x0200
	wmLButtonDown      = 0x0201
	wmLButtonUp        = 0x0202
	wmLButtonDblClk    = 0x0203
	wmRButtonDown      = 0x0204
	wmMouseWheel       = 0x020A
	wmMouseLeave       = 0x02A3
	wmCaptureChanged   = 0x0215
	wmExitSizeMove     = 0x0232
	wmDpiChanged       = 0x02E0
	wmGetDlgCode       = 0x0087
	wmApp              = 0x8000
	wmAppStatus        = wmApp + 1 // a new status from the watcher
	wmAppShow          = wmApp + 2 // Show from another goroutine
	wmAppResult        = wmApp + 3 // an action finished
	wmAppToast         = wmApp + 4 // Notify from another goroutine
	wmAppClose         = wmApp + 5 // the core is stopping
	wmAppEditKey       = wmApp + 6 // a key an edit field passes on
	wmAppHide          = wmApp + 7 // Hide from another goroutine (tests)
	emSetSel           = 0x00B1
	emSetMargins       = 0x00D3
	emSetLimitText     = 0x00C5
	emSetCueBanner     = 0x1501
	ecLeftMargin       = 1
	ecRightMargin      = 2
	enChange           = 0x0300
	wsOverlappedWin    = 0x00CF0000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsClipChildren     = 0x02000000
	wsTabStop          = 0x00010000
	esAutoHScroll      = 0x0080
	esPassword         = 0x0020
	csDblClks          = 0x0008
	swHide             = 0
	swShowNormal       = 1
	swShowMinimized    = 2
	swShowMaximized    = 3
	swShow             = 5
	swRestore          = 9
	swpNoSize          = 0x0001
	swpNoMove          = 0x0002
	swpNoZOrder        = 0x0004
	swpNoActivate      = 0x0010
	swpShowWindow      = 0x0040
	swpHideWindow      = 0x0080
	sizeMinimized      = 1
	sizeMaximized      = 2
	vkBack             = 0x08
	vkTab              = 0x09
	vkReturn           = 0x0D
	vkShift            = 0x10
	vkControl          = 0x11
	vkEscape           = 0x1B
	vkSpace            = 0x20
	vkPrior            = 0x21
	vkNext             = 0x22
	vkEnd              = 0x23
	vkHome             = 0x24
	vkLeft             = 0x25
	vkUp               = 0x26
	vkRight            = 0x27
	vkDown             = 0x28
	dtLeft             = 0x0000
	dtCenter           = 0x0001
	dtRight            = 0x0002
	dtVCenter          = 0x0004
	dtWordBreak        = 0x0010
	dtSingleLine       = 0x0020
	dtCalcRect         = 0x0400
	dtNoPrefix         = 0x0800
	dtEndEllipsis      = 0x8000
	idcArrow           = 32512
	idcHand            = 32649
	idcIBeam           = 32513
	tmeLeave           = 0x00000002
	cfUnicodeText      = 13
	gmemMoveable       = 0x0002
	dwmUseDarkMode     = 20
	dwmBorderColor     = 34
	dwmCaptionColor    = 35
	dwmTextColor       = 36
	monitorNearest     = 2
	monitorNull        = 0
	dlgcWantAllKeys    = 0x0004
	dlgcWantChars      = 0x0080
	cleartypeQuality   = 5
	transparentBk      = 1
	smCxIcon           = 11
	smCxSmIcon         = 49
	iconSmall          = 0
	iconBig            = 1
	asfwAny            = 0xFFFFFFFF
	flashwTray         = 0x2
	flashwTimerNoFG    = 0xC
	errClassExists     = 1410
	mkLButton          = 0x0001
	dpiPerMonitorV2    = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	srcCopy            = 0x00CC0020
	lineCapRound       = 2
	lineJoinRound      = 2
	smoothingAntiAlias = 4
	pixelOffsetHalf    = 4
	fillModeAlternate  = 0
	unitPixel          = 2
	combineReplace     = 0
	combineIntersect   = 1
)

type point struct{ X, Y int32 }

type rect struct{ L, T, R, B int32 }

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

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type paintStruct struct {
	Hdc       uintptr
	Erase     int32
	Paint     rect
	Restore   int32
	IncUpdate int32
	Reserved  [32]byte
}

type minMaxInfo struct {
	Reserved, MaxSize, MaxPosition, MinTrackSize, MaxTrackSize point
}

type monitorInfo struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
}

type trackMouseEvent struct {
	Size      uint32
	Flags     uint32
	Hwnd      uintptr
	HoverTime uint32
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type textMetric struct {
	Height, Ascent, Descent, InternalLeading, ExternalLeading, AveCharWidth, MaxCharWidth, Weight, Overhang,
	DigitizedAspectX, DigitizedAspectY int32
	FirstChar, LastChar, DefaultChar, BreakChar            uint16
	Italic, Underlined, StruckOut, PitchAndFamily, CharSet byte
}

type flashInfo struct {
	Size    uint32
	Hwnd    uintptr
	Flags   uint32
	Count   uint32
	Timeout uint32
}

type gdiplusStartupInput struct {
	Version                  uint32
	DebugEventCallback       uintptr
	SuppressBackgroundThread int32
	SuppressExternalCodecs   int32
}

func utf16p(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

func up(p *uint16) uintptr { return uintptr(unsafe.Pointer(p)) }

func loword(v uintptr) int32 { return int32(int16(v & 0xFFFF)) }
func hiword(v uintptr) int32 { return int32(int16((v >> 16) & 0xFFFF)) }

func (r rect) w() int32 { return r.R - r.L }
func (r rect) h() int32 { return r.B - r.T }

func (r rect) has(x, y int32) bool { return x >= r.L && x < r.R && y >= r.T && y < r.B }

func (r rect) intersect(o rect) rect {
	out := rect{max(r.L, o.L), max(r.T, o.T), min(r.R, o.R), min(r.B, o.B)}
	if out.L >= out.R || out.T >= out.B {
		return rect{}
	}
	return out
}

func (r rect) empty() bool { return r.L >= r.R || r.T >= r.B }

func (r rect) union(o rect) rect {
	if r.empty() {
		return o
	}
	if o.empty() {
		return r
	}
	return rect{min(r.L, o.L), min(r.T, o.T), max(r.R, o.R), max(r.B, o.B)}
}

func (r rect) inset(dx, dy int32) rect { return rect{r.L + dx, r.T + dy, r.R - dx, r.B - dy} }

func (r rect) moved(dx, dy int32) rect { return rect{r.L + dx, r.T + dy, r.R + dx, r.B + dy} }
