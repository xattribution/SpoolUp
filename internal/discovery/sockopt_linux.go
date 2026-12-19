//go:build linux

package discovery

// SO_REUSEPORT, which the syscall package leaves out on Linux.
const soReusePort = 0xf
