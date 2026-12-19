package lights

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeGovee is a Govee light on loopback speaking the LAN API.
type fakeGovee struct {
	conn *net.UDPConn
	mu   sync.Mutex
	cmds []string // "cmd data" in arrival order
}

func newFakeGovee(t *testing.T) *fakeGovee {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeGovee{conn: c}
	go f.serve()
	return f
}

func (f *fakeGovee) serve() {
	buf := make([]byte, 2048)
	for {
		n, _, err := f.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		var m struct {
			Msg struct {
				Cmd  string          `json:"cmd"`
				Data json.RawMessage `json:"data"`
			} `json:"msg"`
		}
		if json.Unmarshal(buf[:n], &m) != nil {
			continue
		}
		f.mu.Lock()
		f.cmds = append(f.cmds, m.Msg.Cmd+" "+string(m.Msg.Data))
		f.mu.Unlock()
		reply := ""
		switch m.Msg.Cmd {
		case "devStatus":
			reply = `{"msg":{"cmd":"devStatus","data":{"onOff":1,"brightness":64,"color":{"r":10,"g":20,"b":30},"colorTemInKelvin":0}}}`
		case "scan":
			reply = `{"msg":{"cmd":"scan","data":{"ip":"127.0.0.1","device":"1F:80:C5:32:32:36:72:4E","sku":"H6199"}}}`
		}
		if reply != "" {
			to := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: goveeReplyPort}
			f.conn.WriteToUDP([]byte(reply), to)
		}
	}
}

func (f *fakeGovee) list() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.cmds...)
}

func freeUDPPort(t *testing.T) int {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).Port
}

func useLoopbackGovee(t *testing.T) {
	oldPort, oldIP, oldScan := goveeReplyPort, goveeListenIP, goveeScanAddr
	goveeReplyPort, goveeListenIP = freeUDPPort(t), net.IPv4(127, 0, 0, 1)
	t.Cleanup(func() { goveeReplyPort, goveeListenIP, goveeScanAddr = oldPort, oldIP, oldScan })
}

func TestGovee(t *testing.T) {
	useLoopbackGovee(t)
	f := newFakeGovee(t)
	defer f.conn.Close()
	port := f.conn.LocalAddr().(*net.UDPAddr).Port
	m, _ := newTestManager(t, false, nil, Config{Kind: "govee", Host: "127.0.0.1", Port: port, Enabled: true})
	waitFor(t, 3*time.Second, "probe", func() bool { return m.Status().Outputs[0].OK })

	m.Apply(Signal{Context: "flight", Shields: -1})
	waitFor(t, 3*time.Second, "a color", func() bool {
		return strings.Contains(strings.Join(f.list(), "\n"), "colorwc")
	})
	cmds := f.list()
	// probe, capture, then only what differs from the captured state (it was
	// already on).
	want := []string{
		`devStatus {}`,
		`devStatus {}`,
		`brightness {"value":55}`,
		`colorwc {"color":{"b":255,"g":56,"r":20},"colorTemInKelvin":0}`,
	}
	if strings.Join(cmds, "\n") != strings.Join(want, "\n") {
		t.Fatalf("commands\n%s\nwant\n%s", strings.Join(cmds, "\n"), strings.Join(want, "\n"))
	}
	m.Close()
	rest := f.list()[len(cmds):]
	wantRest := []string{
		`colorwc {"color":{"b":30,"g":20,"r":10},"colorTemInKelvin":0}`,
		`brightness {"value":64}`,
		`turn {"value":1}`,
	}
	if strings.Join(rest, "\n") != strings.Join(wantRest, "\n") {
		t.Fatalf("restore\n%s\nwant\n%s", strings.Join(rest, "\n"), strings.Join(wantRest, "\n"))
	}
	checkNoLeaks(t)
}

func TestGoveeRateUnderAnimation(t *testing.T) {
	useLoopbackGovee(t)
	f := newFakeGovee(t)
	defer f.conn.Close()
	port := f.conn.LocalAddr().(*net.UDPAddr).Port
	m, _ := newTestManager(t, false, nil, Config{Kind: "govee", Host: "127.0.0.1", Port: port, Enabled: true})
	m.Apply(Signal{Context: "combat", Severity: "critical", Shields: -1})
	waitFor(t, 3*time.Second, "takeover", func() bool { return len(f.list()) > 2 })
	before := len(f.list())
	time.Sleep(2 * time.Second)
	if n := len(f.list()) - before; n > 12 {
		t.Fatalf("%d packets in 2 s; Govee's pace is about 5 a second", n)
	}
	m.Close()
	checkNoLeaks(t)
}

func TestGoveeScan(t *testing.T) {
	useLoopbackGovee(t)
	f := newFakeGovee(t)
	defer f.conn.Close()
	goveeScanAddr = f.conn.LocalAddr().String()
	found, err := goveeScan(context.Background(), 500*time.Millisecond)
	if err != nil || len(found) != 1 || found[0] != (Found{Kind: "govee", Name: "Govee H6199", Host: "127.0.0.1"}) {
		t.Fatalf("scan %+v %v", found, err)
	}
}

// fakeOpenRGB speaks the SDK protocol with two controllers.
type fakeOpenRGB struct {
	ln       net.Listener
	ver      uint32 // 0: ignores the version question like an old server
	mu       sync.Mutex
	pkts     []orgbPkt
	modes    [2][][]byte
	colors   [2][]byte
	wg       sync.WaitGroup
	dataReqs [][]byte
}

type orgbPkt struct {
	dev, id uint32
	data    []byte
}

type fakeMode struct {
	name      string
	colorMode uint32
	colors    []uint32
}

func orgbStr(b []byte, s string) []byte {
	b = binary.LittleEndian.AppendUint16(b, uint16(len(s)+1))
	b = append(b, s...)
	return append(b, 0)
}

func encodeMode(m fakeMode) []byte {
	b := orgbStr(nil, m.name)
	for i := 0; i < 8; i++ {
		b = binary.LittleEndian.AppendUint32(b, uint32(i+1))
	}
	b = binary.LittleEndian.AppendUint32(b, m.colorMode)
	b = binary.LittleEndian.AppendUint16(b, uint16(len(m.colors)))
	for _, c := range m.colors {
		b = binary.LittleEndian.AppendUint32(b, c)
	}
	return b
}

func encodeController(ver uint32, name string, modes [][]byte, active int, colors []byte) []byte {
	b := make([]byte, 4)
	b = binary.LittleEndian.AppendUint32(b, 5) // type
	b = orgbStr(b, name)
	if ver >= 1 {
		b = orgbStr(b, "Vendor")
	}
	for _, s := range []string{"desc", "1.0", "serial", "loc"} {
		b = orgbStr(b, s)
	}
	b = binary.LittleEndian.AppendUint16(b, uint16(len(modes)))
	b = binary.LittleEndian.AppendUint32(b, uint32(active))
	for _, m := range modes {
		b = append(b, m...)
	}
	n := len(colors) / 4
	b = binary.LittleEndian.AppendUint16(b, 2) // zones: one plain, one with a matrix
	b = orgbStr(b, "Zone A")
	b = binary.LittleEndian.AppendUint32(b, 1)
	for _, v := range []uint32{0, 99, 1} {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	b = binary.LittleEndian.AppendUint16(b, 0)
	b = orgbStr(b, "Zone M")
	b = binary.LittleEndian.AppendUint32(b, 2)
	for _, v := range []uint32{0, 99, uint32(n - 1)} {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	b = binary.LittleEndian.AppendUint16(b, 8+4*2)
	for _, v := range []uint32{1, 2, 0, 1} { // height, width, map
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	b = binary.LittleEndian.AppendUint16(b, uint16(n))
	for i := 0; i < n; i++ {
		b = orgbStr(b, "LED")
		b = binary.LittleEndian.AppendUint32(b, uint32(i))
	}
	b = binary.LittleEndian.AppendUint16(b, uint16(n))
	b = append(b, colors...)
	binary.LittleEndian.PutUint32(b, uint32(len(b)))
	return b
}

func newFakeOpenRGB(t *testing.T, ver uint32) *fakeOpenRGB {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeOpenRGB{ln: ln, ver: ver}
	f.modes[0] = [][]byte{encodeMode(fakeMode{"Direct", 1, nil}), encodeMode(fakeMode{"Static", 2, []uint32{0x00ff00}})}
	f.modes[1] = [][]byte{encodeMode(fakeMode{"Rainbow", 0, nil})}
	f.colors[0] = []byte{1, 2, 3, 0, 4, 5, 6, 0, 7, 8, 9, 0}
	f.colors[1] = bytes.Repeat([]byte{9, 9, 9, 0}, 5)
	f.wg.Add(1)
	go f.fakeAccept()
	return f
}

func (f *fakeOpenRGB) fakeAccept() {
	defer f.wg.Done()
	for {
		c, err := f.ln.Accept()
		if err != nil {
			return
		}
		f.wg.Add(1)
		go f.fakeServe(c)
	}
}

func (f *fakeOpenRGB) fakeServe(c net.Conn) {
	defer f.wg.Done()
	defer c.Close()
	br := bufio.NewReader(c)
	for {
		dev, id, data, err := orgbRead(br)
		if err != nil {
			return
		}
		f.mu.Lock()
		f.pkts = append(f.pkts, orgbPkt{dev, id, data})
		f.mu.Unlock()
		switch id {
		case orgbProto:
			if f.ver > 0 {
				orgbWrite(c, 0, orgbProto, u32(f.ver))
			}
		case orgbCount:
			orgbWrite(c, 100, 100, nil) // a stray DEVICE_LIST_UPDATED to skip over
			orgbWrite(c, 0, orgbCount, u32(2))
		case orgbData:
			f.mu.Lock()
			f.dataReqs = append(f.dataReqs, data)
			f.mu.Unlock()
			v := min(f.ver, orgbClientVer)
			name := []string{"Keyboard", "RAM"}[dev]
			active := []int{0, 0}[dev]
			orgbWrite(c, dev, orgbData, encodeController(v, name, f.modes[dev], active, f.colors[dev]))
		}
	}
}

func (f *fakeOpenRGB) packets(from int) []orgbPkt {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]orgbPkt(nil), f.pkts[from:]...)
}

func (f *fakeOpenRGB) close() {
	f.ln.Close()
	f.wg.Wait()
}

func ledPayload(n int, rgba []byte) []byte {
	return orgbLEDs(bytes.Repeat(rgba, n))
}

func TestOpenRGB(t *testing.T) {
	for _, ver := range []uint32{3, 0} {
		t.Run(map[uint32]string{3: "negotiated", 0: "old server"}[ver], func(t *testing.T) {
			f := newFakeOpenRGB(t, ver)
			port := f.ln.Addr().(*net.TCPAddr).Port
			m, _ := newTestManager(t, false, map[string]Look{"flight": {Color: "#102030", Level: 1}},
				Config{Kind: "openrgb", Host: "127.0.0.1", Port: port, Enabled: true})
			waitFor(t, 3*time.Second, "probe", func() bool { return m.Status().Outputs[0].OK })
			mark := len(f.packets(0))
			m.Apply(Signal{Context: "flight", Shields: -1})
			waitFor(t, 4*time.Second, "LEDs", func() bool {
				n := 0
				for _, p := range f.packets(mark) {
					if p.id == orgbUpdateLEDs {
						n++
					}
				}
				return n >= 2
			})
			var got []orgbPkt
			for _, p := range f.packets(mark) {
				if p.id >= 1000 {
					got = append(got, p)
				}
			}
			want := []orgbPkt{
				{0, orgbCustomMode, nil},
				{0, orgbUpdateLEDs, ledPayload(3, []byte{0x10, 0x20, 0x30, 0})},
				{1, orgbCustomMode, nil},
				{1, orgbUpdateLEDs, ledPayload(5, []byte{0x10, 0x20, 0x30, 0})},
			}
			if len(got) < 4 {
				t.Fatalf("got %d control packets", len(got))
			}
			for i, w := range want {
				if got[i].dev != w.dev || got[i].id != w.id || !bytes.Equal(got[i].data, w.data) {
					t.Fatalf("packet %d: got %d/%d % x want %d/%d % x", i, got[i].dev, got[i].id, got[i].data, w.dev, w.id, w.data)
				}
			}
			// Our name came first; the data request carried the agreed version.
			all := f.packets(mark)
			if all[0].id != orgbName || string(all[0].data) != "SpoolUp\x00" {
				t.Fatalf("first packet %d %q", all[0].id, all[0].data)
			}
			f.mu.Lock()
			req := f.dataReqs[len(f.dataReqs)-1]
			f.mu.Unlock()
			if ver == 0 && len(req) != 0 || ver > 0 && !bytes.Equal(req, u32(1)) {
				t.Fatalf("controller data request % x for server version %d", req, ver)
			}

			mark = len(f.packets(0))
			m.Close()
			rest := f.packets(mark)
			mode0 := append(binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, uint32(8+len(f.modes[0][0]))), 0), f.modes[0][0]...)
			mode1 := append(binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, uint32(8+len(f.modes[1][0]))), 0), f.modes[1][0]...)
			wantRest := []orgbPkt{
				{0, orgbUpdateMode, mode0},
				{0, orgbUpdateLEDs, orgbLEDs(f.colors[0])}, // Direct is per-LED: its colors come back
				{1, orgbUpdateMode, mode1},                 // Rainbow has no colors to restore
			}
			if len(rest) != len(wantRest) {
				t.Fatalf("restore sent %d packets, want %d", len(rest), len(wantRest))
			}
			for i, w := range wantRest {
				if rest[i].dev != w.dev || rest[i].id != w.id || !bytes.Equal(rest[i].data, w.data) {
					t.Fatalf("restore %d: got %d/%d % x want %d/%d % x", i, rest[i].dev, rest[i].id, rest[i].data, w.dev, w.id, w.data)
				}
			}
			f.close()
			checkNoLeaks(t)
		})
	}
}

func TestOpenRGBRateUnderAnimation(t *testing.T) {
	f := newFakeOpenRGB(t, 1)
	defer f.close()
	port := f.ln.Addr().(*net.TCPAddr).Port
	m, _ := newTestManager(t, false, nil, Config{Kind: "openrgb", Host: "127.0.0.1", Port: port, Enabled: true})
	m.Apply(Signal{Context: "combat", Severity: "critical", Shields: -1})
	time.Sleep(1500 * time.Millisecond)
	n := 0
	for _, p := range f.packets(0) {
		if p.id == orgbUpdateLEDs && p.dev == 0 {
			n++
		}
	}
	m.Close()
	// 20 frames a second at most, so no more than ~30 in 1.5 s.
	if n < 10 || n > 32 {
		t.Fatalf("%d frames to one controller in 1.5 s", n)
	}
}

func TestParseOrgbControllerTruncated(t *testing.T) {
	full := encodeController(1, "Keyboard", [][]byte{encodeMode(fakeMode{"Direct", 1, nil})}, 0, []byte{1, 2, 3, 0})
	if c, err := parseOrgbController(full, 1); err != nil || c.leds != 1 || c.name != "Keyboard" {
		t.Fatalf("parse %+v %v", c, err)
	}
	for _, n := range []int{0, 10, len(full) / 2, len(full) - 1} {
		if _, err := parseOrgbController(full[:n], 1); err == nil {
			t.Fatalf("a block cut at %d parsed", n)
		}
	}
}

func TestDiscover(t *testing.T) {
	m, _ := newTestManager(t, false, nil)
	defer m.Close()
	m.sources = []func(context.Context) ([]Found, error){
		func(context.Context) ([]Found, error) {
			return []Found{{Kind: "wled", Name: "Desk", Host: "192.168.1.20", Port: 80}, {Kind: "wled", Name: "Desk", Host: "192.168.1.20", Port: 80}}, nil
		},
		func(context.Context) ([]Found, error) {
			return []Found{{Kind: "hue", Name: "Hue", Host: "192.168.1.21", Port: 443}, {Kind: "wled", Name: "Desk again", Host: "192.168.1.20", Port: 80}}, nil
		},
		func(ctx context.Context) ([]Found, error) { <-ctx.Done(); return nil, ctx.Err() }, // a slow source
	}
	start := time.Now()
	found, err := m.Discover(context.Background())
	if d := time.Since(start); d > discoverBudget+500*time.Millisecond {
		t.Fatalf("discovery took %v", d)
	}
	if err != nil || len(found) != 2 || found[0].Kind != "hue" || found[1].Name != "Desk" {
		t.Fatalf("found %+v %v", found, err)
	}
}

func TestDiscoverLocalServices(t *testing.T) {
	chromaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"core":"3.1","device":"3.1","version":"3.1.0"}`))
	}))
	defer chromaSrv.Close()
	f := newFakeOpenRGB(t, 1)
	defer f.close()
	oldC, oldO := chromaLocal, openrgbLocal
	defer func() { chromaLocal, openrgbLocal = oldC, oldO }()
	host, port := splitHostPort(t, chromaSrv.URL)
	chromaLocal = Config{Host: host, Port: port}
	openrgbLocal = Config{Host: "127.0.0.1", Port: f.ln.Addr().(*net.TCPAddr).Port}

	m, _ := newTestManager(t, false, nil)
	defer m.Close()
	m.sources = []func(context.Context) ([]Found, error){discoverChroma, discoverOpenRGB}
	found, err := m.Discover(context.Background())
	if err != nil || len(found) != 2 ||
		found[0] != (Found{Kind: "chroma", Name: "Razer Chroma", Host: host, Port: port}) ||
		found[1].Kind != "openrgb" || found[1].Name != "OpenRGB (2 devices)" {
		t.Fatalf("found %+v %v", found, err)
	}
}

func TestMDNSParse(t *testing.T) {
	q := mdnsQuery("_wled._tcp.local")
	if !bytes.Equal(q[12:], append(dnsAppendName(nil, []string{"_wled", "_tcp", "local"}), 0, 12, 0x80, 1)) {
		t.Fatalf("query % x", q)
	}

	// A response: PTR → instance, SRV (its name compressed against the PTR's
	// target) → port and host, A → address.
	b := make([]byte, 12)
	binary.BigEndian.PutUint16(b[2:], 0x8400)
	binary.BigEndian.PutUint16(b[6:], 1)
	binary.BigEndian.PutUint16(b[10:], 2)
	rr := func(b []byte, typ uint16, data []byte) []byte {
		b = binary.BigEndian.AppendUint16(b, typ)
		b = binary.BigEndian.AppendUint16(b, 0x8001)
		b = binary.BigEndian.AppendUint32(b, 120)
		b = binary.BigEndian.AppendUint16(b, uint16(len(data)))
		return append(b, data...)
	}
	b = dnsAppendName(b, []string{"_wled", "_tcp", "local"})
	targetOff := len(b) + 10
	b = rr(b, dnsPTR, dnsAppendName(nil, []string{"Desk Strip", "_wled", "_tcp", "local"}))
	b = append(b, 0xc0|byte(targetOff>>8), byte(targetOff)) // the instance name, by pointer
	b = rr(b, dnsSRV, dnsAppendName([]byte{0, 0, 0, 0, 0, 80}, []string{"wled-desk", "local"}))
	b = dnsAppendName(b, []string{"wled-desk", "local"})
	b = rr(b, dnsA, []byte{192, 168, 1, 20})

	rec := &mdnsRecords{srv: map[string]struct {
		port   int
		target string
	}{}, a: map[string]net.IP{}}
	parseMDNS(b, "_wled._tcp.local", rec)
	if len(rec.ptr) != 1 || rec.ptr[0] != "desk strip._wled._tcp.local" {
		t.Fatalf("ptr %v", rec.ptr)
	}
	srv := rec.srv["desk strip._wled._tcp.local"]
	if srv.port != 80 || srv.target != "wled-desk.local" || !rec.a["wled-desk.local"].Equal(net.IPv4(192, 168, 1, 20)) {
		t.Fatalf("srv %+v a %v", srv, rec.a)
	}

	// Garbage and pointer loops are ignored, not fatal.
	loop := append(append([]byte(nil), b[:12]...), 0xc0, 12, 0, 12, 0, 1, 0, 0, 0, 0, 0, 0)
	parseMDNS(loop, "_wled._tcp.local", rec)
	parseMDNS([]byte{1, 2, 3}, "_wled._tcp.local", rec)
}

func TestSaveValidation(t *testing.T) {
	m, _ := newTestManager(t, false, nil)
	defer m.Close()
	for _, c := range []Config{
		{Kind: "lava-lamp"},
		{Kind: "wled"},
		{Kind: "homeassistant", URL: "homeassistant.local"},
		{Kind: "homeassistant", URL: "http://homeassistant.local:8123"},
	} {
		if _, err := m.Save(c); err == nil {
			t.Errorf("%+v saved", c)
		}
	}
	id, err := m.Save(Config{Kind: "openrgb", Brightness: 7})
	if err != nil {
		t.Fatal(err)
	}
	outs := m.Outputs()
	if len(outs) != 1 || outs[0].ID != id || outs[0].Host != "localhost" || outs[0].Brightness != 1 || outs[0].Name != "OpenRGB" {
		t.Fatalf("outputs %+v", outs)
	}
	if err := m.SetCalm(true); err != nil || !m.Calm() {
		t.Fatal("calm")
	}
	// Reopening keeps everything.
	m2 := New(Options{Dir: m.opts.Dir})
	if !m2.Calm() || len(m2.Outputs()) != 1 {
		t.Fatal("lights.json didn't round-trip")
	}
	m2.Close()
	if err := m.Remove(id); err != nil || len(m.Status().Outputs) != 0 {
		t.Fatal("remove")
	}
}
