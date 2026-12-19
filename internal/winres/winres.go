// Package winres writes a Windows resource object (.syso) holding an exe's
// icon, version information and manifest, so `go build` gives SpoolUp.exe
// its icon and details without a resource compiler: the Go linker picks up
// any .syso file in the main package's folder.
//
// The object is COFF with one .rsrc section: the resource directory tree
// (type → id → language), the data entries, and the data. Each data entry
// holds an address the linker fills in, through one relocation apiece.
package winres

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Resource types (winuser.h).
const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	rtManifest  = 24
)

const langEnUS = 0x0409

// Version is what Explorer shows under an exe's Properties → Details.
type Version struct {
	// Version is "major.minor.patch[.build]".
	Version     string
	Product     string // ProductName
	Description string // FileDescription; also the name Task Manager shows
	Company     string
	Copyright   string
	Original    string // OriginalFilename, e.g. "SpoolUp.exe"
}

// Options say what goes in the object. Any part may be left empty.
type Options struct {
	Arch     string // "amd64" (default), "386" or "arm64"
	ICO      []byte // an .ico file; its images become the exe's icon
	Version  *Version
	Manifest string // an application manifest (XML)
}

// DefaultManifest runs as the invoking user (no elevation prompt), is
// per-monitor DPI aware so the tray icon and any dialog are sharp, and asks
// for the modern common controls.
const DefaultManifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security>
  </trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application><supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/></application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
    </windowsSettings>
  </application>
  <dependency><dependentAssembly>
    <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
  </dependentAssembly></dependency>
</assembly>
`

type resource struct {
	typ, id uint32
	data    []byte
}

// Build returns the .syso bytes.
func Build(o Options) ([]byte, error) {
	var res []resource
	if len(o.ICO) > 0 {
		icons, group, err := iconResources(o.ICO)
		if err != nil {
			return nil, err
		}
		res = append(res, icons...)
		res = append(res, resource{rtGroupIcon, 1, group})
	}
	if o.Version != nil {
		v, err := versionResource(*o.Version)
		if err != nil {
			return nil, err
		}
		res = append(res, resource{rtVersion, 1, v})
	}
	if o.Manifest != "" {
		res = append(res, resource{rtManifest, 1, []byte(o.Manifest)})
	}
	if len(res) == 0 {
		return nil, errors.New("winres: nothing to write")
	}
	machine, relType, ok := archInfo(o.Arch)
	if !ok {
		return nil, fmt.Errorf("winres: unknown arch %q", o.Arch)
	}
	section, relocs := section(res)
	return coff(machine, relType, section, relocs), nil
}

func archInfo(arch string) (machine, relType uint16, ok bool) {
	switch arch {
	case "", "amd64":
		return 0x8664, 3, true // IMAGE_REL_AMD64_ADDR32NB
	case "386":
		return 0x14c, 7, true // IMAGE_REL_I386_DIR32NB
	case "arm64":
		return 0xaa64, 2, true // IMAGE_REL_ARM64_ADDR32NB
	}
	return 0, 0, false
}

// iconResources splits an .ico into one RT_ICON per image and the
// RT_GROUP_ICON that lists them (the .ico header with ids for offsets).
func iconResources(ico []byte) ([]resource, []byte, error) {
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[2:]) != 1 {
		return nil, nil, errors.New("winres: not an icon file")
	}
	n := int(binary.LittleEndian.Uint16(ico[4:]))
	if n == 0 || len(ico) < 6+16*n {
		return nil, nil, errors.New("winres: icon directory is truncated")
	}
	var icons []resource
	group := new(bytes.Buffer)
	binary.Write(group, binary.LittleEndian, [3]uint16{0, 1, uint16(n)})
	for i := 0; i < n; i++ {
		e := ico[6+16*i : 6+16*i+16]
		size := binary.LittleEndian.Uint32(e[8:])
		off := binary.LittleEndian.Uint32(e[12:])
		if uint64(off)+uint64(size) > uint64(len(ico)) {
			return nil, nil, errors.New("winres: icon entry outside the file")
		}
		id := uint32(i + 1)
		icons = append(icons, resource{rtIcon, id, ico[off : off+size]})
		group.Write(e[:12]) // width, height, colors, reserved, planes, bit count, size
		binary.Write(group, binary.LittleEndian, uint16(id))
	}
	return icons, group.Bytes(), nil
}

// section lays out the .rsrc section and returns it with the offsets of the
// data entries' address fields, which need relocations.
func section(res []resource) ([]byte, []uint32) {
	sort.Slice(res, func(i, j int) bool {
		if res[i].typ != res[j].typ {
			return res[i].typ < res[j].typ
		}
		return res[i].id < res[j].id
	})
	var types []uint32
	byType := map[uint32][]int{}
	for i, r := range res {
		if len(byType[r.typ]) == 0 {
			types = append(types, r.typ)
		}
		byType[r.typ] = append(byType[r.typ], i)
	}
	dir := func(entries int) uint32 { return 16 + 8*uint32(entries) }
	// Sizes: the root, a directory per type, a directory per resource
	// (language level), then the data entries, then the data.
	rootSize := dir(len(types))
	typeDirs := uint32(0)
	for _, t := range types {
		typeDirs += dir(len(byType[t]))
	}
	langDirs := uint32(len(res)) * dir(1)
	entriesAt := rootSize + typeDirs + langDirs
	dataAt := entriesAt + 16*uint32(len(res))

	buf := make([]byte, dataAt)
	putDir := func(at uint32, n int) {
		binary.LittleEndian.PutUint16(buf[at+14:], uint16(n)) // NumberOfIdEntries
	}
	putEntry := func(at, id, off uint32, subdir bool) {
		binary.LittleEndian.PutUint32(buf[at:], id)
		if subdir {
			off |= 0x80000000
		}
		binary.LittleEndian.PutUint32(buf[at+4:], off)
	}
	putDir(0, len(types))
	typeAt := rootSize
	langAt := rootSize + typeDirs
	var dataOffs []uint32
	data := new(bytes.Buffer)
	for ti, t := range types {
		putEntry(16+8*uint32(ti), t, typeAt, true)
		idx := byType[t]
		putDir(typeAt, len(idx))
		for k, ri := range idx {
			putEntry(typeAt+16+8*uint32(k), res[ri].id, langAt, true)
			putDir(langAt, 1)
			entry := entriesAt + 16*uint32(ri)
			putEntry(langAt+16, langEnUS, entry, false)
			langAt += dir(1)
		}
		typeAt += dir(len(idx))
	}
	for i, r := range res {
		for data.Len()%8 != 0 {
			data.WriteByte(0)
		}
		at := dataAt + uint32(data.Len())
		data.Write(r.data)
		e := entriesAt + 16*uint32(i)
		binary.LittleEndian.PutUint32(buf[e:], at) // an RVA once the linker relocates it
		binary.LittleEndian.PutUint32(buf[e+4:], uint32(len(r.data)))
		dataOffs = append(dataOffs, e)
	}
	return append(buf, data.Bytes()...), dataOffs
}

// coff wraps the section in an object file: header, section header, raw
// data, relocations, one symbol for the section, and an empty string table.
func coff(machine, relType uint16, sec []byte, relocs []uint32) []byte {
	const headerSize, sectionHeaderSize = 20, 40
	rawAt := uint32(headerSize + sectionHeaderSize)
	relAt := rawAt + uint32(len(sec))
	symAt := relAt + 10*uint32(len(relocs))
	b := new(bytes.Buffer)
	le := func(v any) { binary.Write(b, binary.LittleEndian, v) }
	le(machine)
	le(uint16(1)) // sections
	le(uint32(0)) // time stamp: none, so builds are reproducible
	le(symAt)     // symbol table
	le(uint32(1)) // symbols
	le(uint16(0)) // optional header
	le(uint16(0)) // characteristics
	b.WriteString(".rsrc\x00\x00\x00")
	le(uint32(0)) // virtual size
	le(uint32(0)) // virtual address
	le(uint32(len(sec)))
	le(rawAt)
	le(relAt)
	le(uint32(0)) // line numbers
	le(uint16(len(relocs)))
	le(uint16(0))
	le(uint32(0x40000040)) // initialized data, readable
	b.Write(sec)
	for _, r := range relocs {
		le(r)
		le(uint32(0)) // symbol 0: the section
		le(relType)
	}
	b.WriteString(".rsrc\x00\x00\x00")
	le(uint32(0)) // value
	le(int16(1))  // section number
	le(uint16(0)) // type
	le(uint8(3))  // IMAGE_SYM_CLASS_STATIC
	le(uint8(0))  // aux symbols
	le(uint32(4)) // string table: just its own size
	return b.Bytes()
}

// versionResource encodes VS_VERSIONINFO: the fixed numbers and the strings.
func versionResource(v Version) ([]byte, error) {
	nums, err := parseVersion(v.Version)
	if err != nil {
		return nil, err
	}
	fixed := new(bytes.Buffer)
	binary.Write(fixed, binary.LittleEndian, []uint32{
		0xFEEF04BD, 0x00010000, // signature, structure version
		nums[0]<<16 | nums[1], nums[2]<<16 | nums[3], // file version
		nums[0]<<16 | nums[1], nums[2]<<16 | nums[3], // product version
		0x3F, 0, // flags mask, flags
		0x00040004, 1, 0, // VOS_NT_WINDOWS32, VFT_APP, no subtype
		0, 0, // date
	})
	strs := [][2]string{
		{"CompanyName", v.Company}, {"FileDescription", v.Description}, {"FileVersion", v.Version},
		{"LegalCopyright", v.Copyright}, {"OriginalFilename", v.Original}, {"ProductName", v.Product},
		{"ProductVersion", v.Version},
	}
	var rows [][]byte
	for _, s := range strs {
		if s[1] == "" {
			continue
		}
		val := utf16z(s[1])
		rows = append(rows, block(s[0], 1, val, uint16(len(val)/2), nil))
	}
	table := block("040904b0", 1, nil, 0, rows)
	sfi := block("StringFileInfo", 1, nil, 0, [][]byte{table})
	tr := []byte{0x09, 0x04, 0xb0, 0x04} // en-US, Unicode
	vfi := block("VarFileInfo", 1, nil, 0, [][]byte{block("Translation", 0, tr, 4, nil)})
	return block("VS_VERSION_INFO", 0, fixed.Bytes(), uint16(fixed.Len()), [][]byte{sfi, vfi}), nil
}

// block is one node of the version tree: length, value length, type, key,
// padding to 32 bits, value, then the children, each 32-bit aligned.
func block(key string, typ uint16, value []byte, valueLen uint16, children [][]byte) []byte {
	b := make([]byte, 6, 64)
	b = append(b, utf16z(key)...)
	pad := func() {
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
	}
	pad()
	b = append(b, value...)
	for _, c := range children {
		pad()
		b = append(b, c...)
	}
	binary.LittleEndian.PutUint16(b[0:], uint16(len(b)))
	binary.LittleEndian.PutUint16(b[2:], valueLen)
	binary.LittleEndian.PutUint16(b[4:], typ)
	return b
}

func utf16z(s string) []byte {
	u := utf16.Encode([]rune(s + "\x00"))
	b := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[2*i:], c)
	}
	return b
}

func parseVersion(s string) ([4]uint32, error) {
	var n [4]uint32
	parts := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if s == "" || len(parts) > 4 {
		return n, fmt.Errorf("winres: bad version %q", s)
	}
	for i, p := range parts {
		// "3.0.0-beta.1" keeps its numbers before the dash.
		p, _, _ = strings.Cut(p, "-")
		v, err := strconv.ParseUint(p, 10, 16)
		if err != nil {
			return n, fmt.Errorf("winres: bad version %q", s)
		}
		n[i] = uint32(v)
	}
	return n, nil
}
