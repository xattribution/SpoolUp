package tray

import (
	"syscall"
	"unsafe"
)

// runKey is where Windows looks for programs to start at sign-in, per user,
// so turning it on needs no administrator.
const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// runValue names SpoolUp's entry; tests swap in their own name.
var runValue = "SpoolUp"

const (
	keySetValue = 0x0002
	regSZ       = 1
	regExpandSZ = 2
)

// Autostart reports whether SpoolUp starts with Windows.
func Autostart() (bool, error) {
	v, err := regString(syscall.HKEY_CURRENT_USER, runKey, runValue)
	if err == syscall.ERROR_FILE_NOT_FOUND {
		return false, nil
	}
	return err == nil && v != "", err
}

// SetAutostart adds SpoolUp to (or removes it from) the programs Windows
// starts at sign-in, as `"exePath" args…` (pass "--background" so sign-in
// doesn't pop the window). Setting it again refreshes a moved exe's path.
func SetAutostart(on bool, exePath string, args ...string) error {
	var k syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, utf16Ptr(runKey), 0, keySetValue, &k); err != nil {
		return err
	}
	defer syscall.RegCloseKey(k)
	name := utf16Ptr(runValue)
	if !on {
		r, _, _ := pRegDeleteValueW.Call(uintptr(k), uintptr(unsafe.Pointer(name)))
		if r != 0 && syscall.Errno(r) != syscall.ERROR_FILE_NOT_FOUND {
			return syscall.Errno(r)
		}
		return nil
	}
	data, err := syscall.UTF16FromString(commandLine(exePath, args...))
	if err != nil {
		return err
	}
	r, _, _ := pRegSetValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(name)), 0, regSZ,
		uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

// regString reads a string value ("" is the key's default value).
func regString(root syscall.Handle, path, name string) (string, error) {
	var k syscall.Handle
	if err := syscall.RegOpenKeyEx(root, utf16Ptr(path), 0, syscall.KEY_QUERY_VALUE, &k); err != nil {
		return "", err
	}
	defer syscall.RegCloseKey(k)
	var typ, n uint32
	if err := syscall.RegQueryValueEx(k, utf16Ptr(name), nil, &typ, nil, &n); err != nil {
		return "", err
	}
	if typ != regSZ && typ != regExpandSZ {
		return "", syscall.Errno(13) // ERROR_INVALID_DATA
	}
	if n < 2 {
		return "", nil
	}
	buf := make([]uint16, n/2+1)
	if err := syscall.RegQueryValueEx(k, utf16Ptr(name), nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n); err != nil {
		return "", err
	}
	s := syscall.UTF16ToString(buf)
	if typ == regExpandSZ {
		s = expandEnv(s)
	}
	return s, nil
}

// expandEnv expands %NAME% references the way REG_EXPAND_SZ means them.
func expandEnv(s string) string {
	var out []rune
	for {
		i := indexRune(s, '%')
		if i < 0 {
			break
		}
		j := indexRune(s[i+1:], '%')
		if j < 0 {
			break
		}
		name := s[i+1 : i+1+j]
		v, ok := syscall.Getenv(name)
		if !ok {
			v = "%" + name + "%"
		}
		out = append(out, []rune(s[:i]+v)...)
		s = s[i+2+j:]
	}
	return string(out) + s
}

func indexRune(s string, r rune) int {
	for i, c := range s {
		if c == r {
			return i
		}
	}
	return -1
}
