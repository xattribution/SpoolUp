//go:build linux || darwin || freebsd

package discovery

import (
	"net"
	"syscall"
)

// Windows is the target; this lets the package build and its tests run on
// the systems contributors develop on. Avahi or mDNSResponder may hold 5353,
// so reuse the address (and the port, where that is a separate option).
func reuseAddr(network, address string, c syscall.RawConn) error {
	var serr error
	err := c.Control(func(fd uintptr) {
		serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
		if serr == nil {
			_ = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, soReusePort, 1)
		}
	})
	if err != nil {
		return err
	}
	return serr
}

func membership(fd uintptr, join bool, group, iface net.IP) error {
	mreq := &syscall.IPMreq{}
	copy(mreq.Multiaddr[:], group.To4())
	copy(mreq.Interface[:], iface.To4())
	opt := syscall.IP_ADD_MEMBERSHIP
	if !join {
		opt = syscall.IP_DROP_MEMBERSHIP
	}
	return syscall.SetsockoptIPMreq(int(fd), syscall.IPPROTO_IP, opt, mreq)
}

func setMulticastIF(fd uintptr, iface net.IP) error {
	var a [4]byte
	copy(a[:], iface.To4())
	return syscall.SetsockoptInet4Addr(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF, a)
}

func setMulticastTTLLoop(fd uintptr, ttl int, loop bool) error {
	l := 0
	if loop {
		l = 1
	}
	if err := syscall.SetsockoptByte(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_TTL, byte(ttl)); err != nil {
		return err
	}
	return syscall.SetsockoptByte(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_LOOP, byte(l))
}
