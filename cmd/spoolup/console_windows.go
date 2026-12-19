package main

import (
	"os"
	"syscall"
)

// A release SpoolUp.exe is a GUI program (linked with -H=windowsgui), so no
// console window flashes up when it starts. Started from a terminal with a
// flag that prints (--version, --diagnose, --console) it borrows that
// terminal's console; output already redirected to a file or pipe is kept.

var (
	kernel32          = syscall.NewLazyDLL("kernel32.dll")
	procAttachConsole = kernel32.NewProc("AttachConsole")
	procAllocConsole  = kernel32.NewProc("AllocConsole")
)

const attachParentProcess = ^uintptr(0) // (DWORD)-1

// useConsole points stdout and stderr at a console when they go nowhere.
// alloc opens a console of its own if there is no terminal to borrow.
func useConsole(alloc bool) {
	if handleOK(syscall.Stdout) && handleOK(syscall.Stderr) {
		return // a console build, or output redirected
	}
	if r, _, _ := procAttachConsole.Call(attachParentProcess); r == 0 {
		if !alloc {
			return
		}
		if r, _, _ := procAllocConsole.Call(); r == 0 {
			return
		}
	}
	if !handleOK(syscall.Stdout) {
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stdout = f
		}
	}
	if !handleOK(syscall.Stderr) {
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stderr = f
		}
	}
}

func handleOK(h syscall.Handle) bool {
	if h == 0 || h == syscall.InvalidHandle {
		return false
	}
	_, err := syscall.GetFileType(h)
	return err == nil
}

// stderrUsable: a console or a redirect to write the log to.
func stderrUsable() bool { return handleOK(syscall.Handle(os.Stderr.Fd())) }
