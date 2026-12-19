//go:build windows

package scfiles

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"spoolup/internal/keys"
)

var (
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procGetLogicalDrives = kernel32.NewProc("GetLogicalDrives")
	procGetDriveTypeW    = kernel32.NewProc("GetDriveTypeW")
)

const driveFixed = 3

// usualRoots are where players install the game, under the root of a drive.
var usualRoots = []string{
	`Program Files\Roberts Space Industries\StarCitizen`,
	`Roberts Space Industries\StarCitizen`,
	`RSI\StarCitizen`,
	`Games\Roberts Space Industries\StarCitizen`,
	`Games\StarCitizen`,
	`StarCitizen`,
}

// fixedDrives lists "C:\", "D:\"... for local disks only: a mapped network drive that's
// offline can stall each look.
func fixedDrives() []string {
	mask, _, _ := procGetLogicalDrives.Call()
	var out []string
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		p, err := syscall.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		if t, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(p))); t == driveFixed {
			out = append(out, root)
		}
	}
	return out
}

func systemSources() sources {
	var src sources
	if _, exe, ok := keys.FindGame(); ok {
		src.runningExe = exe
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		logs, _ := filepath.Glob(filepath.Join(appData, "rsilauncher", "logs", "*.log"))
		src.launcherLogs = logs
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		src.roots = append(src.roots, filepath.Join(pf, "Roberts Space Industries", "StarCitizen"))
	}
	for _, drive := range fixedDrives() {
		for _, sub := range usualRoots {
			src.roots = append(src.roots, filepath.Join(drive, sub))
		}
	}
	return src
}
