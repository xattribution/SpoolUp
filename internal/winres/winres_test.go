package winres

import (
	"encoding/binary"
	"os"
	"testing"
)

func TestBuildLayout(t *testing.T) {
	ico, err := os.ReadFile("../../assets/icon/spoolup.ico")
	if err != nil {
		t.Skip("no icon:", err)
	}
	b, err := Build(Options{ICO: ico, Version: &Version{Version: "3.0.0", Product: "SpoolUp"}, Manifest: DefaultManifest})
	if err != nil {
		t.Fatal(err)
	}
	if m := binary.LittleEndian.Uint16(b); m != 0x8664 {
		t.Fatalf("machine %#x", m)
	}
	if string(b[20:25]) != ".rsrc" {
		t.Fatal("no .rsrc section")
	}
	size := binary.LittleEndian.Uint32(b[20+16:])
	raw := binary.LittleEndian.Uint32(b[20+20:])
	nrel := binary.LittleEndian.Uint16(b[20+32:])
	sec := b[raw : raw+size]
	// 6 icons + the group + version + manifest, one relocation each.
	if nrel != 9 {
		t.Fatalf("%d relocations", nrel)
	}
	// The root lists 4 types by id, ascending.
	if n := binary.LittleEndian.Uint16(sec[14:]); n != 4 {
		t.Fatalf("%d types", n)
	}
	var last uint32
	for i := 0; i < 4; i++ {
		id := binary.LittleEndian.Uint32(sec[16+8*i:])
		if id <= last {
			t.Fatal("types out of order")
		}
		last = id
	}
	// Every relocated field points inside the section at data of the size it claims.
	relAt := binary.LittleEndian.Uint32(b[20+24:])
	for i := 0; i < int(nrel); i++ {
		at := binary.LittleEndian.Uint32(b[relAt+10*uint32(i):])
		off := binary.LittleEndian.Uint32(sec[at:])
		n := binary.LittleEndian.Uint32(sec[at+4:])
		if uint64(off)+uint64(n) > uint64(len(sec)) {
			t.Fatalf("entry %d outside the section", i)
		}
	}
}

func TestVersionBlock(t *testing.T) {
	v, err := versionResource(Version{Version: "3.1.2", Product: "SpoolUp"})
	if err != nil {
		t.Fatal(err)
	}
	if int(binary.LittleEndian.Uint16(v)) != len(v) {
		t.Fatal("length doesn't cover the block")
	}
	// The fixed info follows the key "VS_VERSION_INFO" (6 + 32 bytes, padded to 40).
	if sig := binary.LittleEndian.Uint32(v[40:]); sig != 0xFEEF04BD {
		t.Fatalf("signature %#x", sig)
	}
	if ms := binary.LittleEndian.Uint32(v[48:]); ms != 3<<16|1 {
		t.Fatalf("version %#x", ms)
	}
	for _, bad := range []string{"", "x", "1.2.3.4.5", "70000"} {
		if _, err := parseVersion(bad); err == nil {
			t.Errorf("parseVersion(%q) accepted", bad)
		}
	}
}
