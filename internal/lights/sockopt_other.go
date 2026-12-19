//go:build !windows && !linux && !darwin && !freebsd && !netbsd && !openbsd

package lights

import "net"

// Elsewhere multicast leaves by the default route only.
func setMulticastIF(uintptr, net.IP) error { return nil }
