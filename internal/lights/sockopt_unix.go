//go:build linux || darwin || freebsd || netbsd || openbsd

package lights

import (
	"net"
	"syscall"
)

func setMulticastIF(fd uintptr, ip net.IP) error {
	var a [4]byte
	copy(a[:], ip.To4())
	return syscall.SetsockoptInet4Addr(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF, a)
}
