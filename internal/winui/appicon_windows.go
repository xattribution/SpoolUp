package winui

import (
	"encoding/binary"
	"io/fs"
	"unsafe"

	spoolup "spoolup"
)

// loadIcons makes the window's big and small icons from the embedded .ico
// at the sizes Windows wants for dpi (the taskbar and Alt-Tab use the big
// one, the title bar the small one).
func loadIcons(dpi uint32) (big, small uintptr) {
	raw, err := fs.ReadFile(spoolup.Desktop(), "assets/icon/spoolup.ico")
	if err != nil || len(raw) < 6 {
		return 0, 0
	}
	metric := func(index, def int) int {
		if pGetSystemMetricsForDpi.Find() == nil {
			if v, _, _ := pGetSystemMetricsForDpi.Call(uintptr(index), uintptr(dpi)); v > 0 {
				return int(v)
			}
		}
		return def * int(dpi) / 96
	}
	return iconFromICO(raw, metric(smCxIcon, 32)), iconFromICO(raw, metric(smCxSmIcon, 16))
}

// iconFromICO picks the .ico entry closest to size (the smallest one at
// least that big) and makes an HICON of it at that size.
func iconFromICO(ico []byte, size int) uintptr {
	n := int(binary.LittleEndian.Uint16(ico[4:]))
	best, bestSize := -1, 0
	for i := 0; i < n && 6+16*i+16 <= len(ico); i++ {
		e := ico[6+16*i:]
		s := int(e[0])
		if s == 0 {
			s = 256
		}
		better := best < 0 ||
			(s >= size && (bestSize < size || s < bestSize)) ||
			(s < size && bestSize < size && s > bestSize)
		if better {
			best, bestSize = i, s
		}
	}
	if best < 0 {
		return 0
	}
	e := ico[6+16*best:]
	ln := binary.LittleEndian.Uint32(e[8:])
	off := binary.LittleEndian.Uint32(e[12:])
	if uint64(off)+uint64(ln) > uint64(len(ico)) || ln == 0 {
		return 0
	}
	data := ico[off : off+ln]
	h, _, _ := pCreateIconFromResourceEx.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x00030000,
		uintptr(size), uintptr(size), 0)
	return h
}
