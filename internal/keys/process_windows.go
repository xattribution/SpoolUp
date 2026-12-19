//go:build windows

package keys

import (
	"errors"
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"
)

// Only what Task Manager does: which window is in front, which program owns it, and
// whether that program runs as administrator. Process handles are opened with
// PROCESS_QUERY_LIMITED_INFORMATION, the least access Windows has; nothing inside the
// game's process is ever read.

var (
	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procGetForegroundWindow        = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId   = user32.NewProc("GetWindowThreadProcessId")
)

const (
	processQueryLimitedInformation = 0x1000
	th32csSnapProcess              = 0x00000002
	tokenElevationClass            = 20 // TokenElevation in TOKEN_INFORMATION_CLASS
)

// foregroundPID is the process that owns the window in front; 0 when there is none (the
// desktop locked, a UAC prompt up).
func foregroundPID() uint32 {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return 0
	}
	var pid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

// imagePath is the full path of a process's program.
func imagePath(pid uint32) (string, error) {
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, pid)
	if err != nil {
		return "", err
	}
	defer syscall.CloseHandle(h)
	buf := make([]uint16, 1024)
	for {
		size := uint32(len(buf))
		r, _, callErr := procQueryFullProcessImageNameW.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
		if r != 0 {
			return syscall.UTF16ToString(buf[:size]), nil
		}
		if callErr != syscall.ERROR_INSUFFICIENT_BUFFER || len(buf) >= 32768 {
			return "", callErr
		}
		buf = make([]uint16, len(buf)*4)
	}
}

// tokenElevated reads TokenElevation from a token.
func tokenElevated(t syscall.Token) (bool, error) {
	var elevation, size uint32
	if err := syscall.GetTokenInformation(t, tokenElevationClass, (*byte)(unsafe.Pointer(&elevation)), 4, &size); err != nil {
		return false, err
	}
	return elevation != 0, nil
}

// processElevated reports whether a process runs as administrator. Access denied means
// it runs above this one, which for SendInput is what matters.
func processElevated(pid uint32) bool {
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, pid)
	if err != nil {
		return errors.Is(err, syscall.ERROR_ACCESS_DENIED)
	}
	defer syscall.CloseHandle(h)
	var t syscall.Token
	if err := syscall.OpenProcessToken(h, syscall.TOKEN_QUERY, &t); err != nil {
		return errors.Is(err, syscall.ERROR_ACCESS_DENIED)
	}
	defer t.Close()
	elevated, err := tokenElevated(t)
	return err == nil && elevated
}

// Foreground describes the process that owns the window in front.
func Foreground() (ForegroundInfo, error) {
	pid := foregroundPID()
	if pid == 0 {
		return ForegroundInfo{}, errors.New("keys: no window in front")
	}
	path, err := imagePath(pid)
	if err != nil {
		return ForegroundInfo{PID: pid, Elevated: processElevated(pid)}, fmt.Errorf("keys: the program in front: %w", err)
	}
	return ForegroundInfo{PID: pid, Exe: filepath.Base(path), Elevated: processElevated(pid)}, nil
}

// GameFocused reports whether Star Citizen owns the window in front. It is the focus check
// of every press, so it asks only for the program's name.
func GameFocused() bool {
	pid := foregroundPID()
	if pid == 0 {
		return false
	}
	path, err := imagePath(pid)
	return err == nil && isGame(path)
}

// FindGame finds a running Star Citizen client and its program's full path (empty when
// Windows won't say). ok is false when the game isn't running.
func FindGame() (pid uint32, exePath string, ok bool) {
	snap, err := syscall.CreateToolhelp32Snapshot(th32csSnapProcess, 0)
	if err != nil {
		return 0, "", false
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		if !isGame(syscall.UTF16ToString(e.ExeFile[:])) {
			continue
		}
		path, _ := imagePath(e.ProcessID)
		if path != "" {
			return e.ProcessID, path, true
		}
		if !ok {
			pid, ok = e.ProcessID, true
		}
	}
	return pid, "", ok
}

// ProcessElevated reports whether a process runs as administrator, or above
// SpoolUp (Windows won't say): either way Windows drops the keys SpoolUp sends it.
func ProcessElevated(pid uint32) bool { return processElevated(pid) }

// SelfElevated reports whether SpoolUp runs as administrator. Windows drops input sent to
// a program that runs above the sender, so when Star Citizen is elevated and SpoolUp is
// not, the app warns that key presses can't reach the game.
func SelfElevated() bool {
	t, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return false
	}
	defer t.Close()
	elevated, err := tokenElevated(t)
	return err == nil && elevated
}
