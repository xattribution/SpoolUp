//go:build windows

package scfiles

import (
	"os"
	"syscall"
)

// linkCount is how many names the file has (more than one: a hard link).
func linkCount(path string, _ os.FileInfo) (uint32, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var d syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &d); err != nil {
		return 0, err
	}
	return d.NumberOfLinks, nil
}
