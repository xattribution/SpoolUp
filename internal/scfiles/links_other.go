//go:build !windows

package scfiles

import (
	"os"
	"syscall"
)

// linkCount is how many names the file has (more than one: a hard link).
func linkCount(_ string, fi os.FileInfo) (uint32, error) {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return uint32(st.Nlink), nil
	}
	return 1, nil
}
