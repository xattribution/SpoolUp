//go:build windows

package discovery

import (
	"net"
	"syscall"
)

// Windows' own mDNS responder holds UDP 5353 too; SO_REUSEADDR lets both
// listen, and multicast reaches both.
func reuseAddr(network, address string, c syscall.RawConn) error {
	var serr error
	err := c.Control(func(fd uintptr) {
		serr = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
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
	return syscall.SetsockoptIPMreq(syscall.Handle(fd), syscall.IPPROTO_IP, opt, mreq)
}

func setMulticastIF(fd uintptr, iface net.IP) error {
	var a [4]byte
	copy(a[:], iface.To4())
	return syscall.SetsockoptInet4Addr(syscall.Handle(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF, a)
}

func setMulticastTTLLoop(fd uintptr, ttl int, loop bool) error {
	l := 0
	if loop {
		l = 1
	}
	if err := syscall.SetsockoptInt(syscall.Handle(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_TTL, ttl); err != nil {
		return err
	}
	return syscall.SetsockoptInt(syscall.Handle(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_LOOP, l)
}
