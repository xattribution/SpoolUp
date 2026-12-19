//go:build darwin || freebsd

package discovery

import "syscall"

const soReusePort = syscall.SO_REUSEPORT
