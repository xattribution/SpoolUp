package discovery

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// golden.json comes from the 2.x discovery.js (testdata/gen.js): the same
// records must produce the same bytes.
type golden struct {
	Announce, Goodbye, Legacy, Query string
	Parsed                           struct {
		ID        int `json:"id"`
		Questions []struct {
			Name    []string `json:"name"`
			Type    int      `json:"type"`
			Unicast bool     `json:"unicast"`
			Cls     int      `json:"cls"`
		} `json:"questions"`
		Known []struct {
			Name   []string `json:"name"`
			TTL    int      `json:"ttl"`
			Target []string `json:"target"`
		} `json:"known"`
	}
}

func loadGolden(t *testing.T) golden {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	var g golden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

func testResponder() *Responder {
	return New(Options{Port: 8765, ID: "0123456789abcdef01234567", Name: "Gaming PC", Host: "Gaming PC"})
}

var lan = Adapter{Name: "Ethernet", IP: net.IPv4(192, 168, 1, 20).To4(), Mask: net.CIDRMask(24, 32)}

func TestGoldenPackets(t *testing.T) {
	g := loadGolden(t)
	r := testResponder()
	rec := r.records(lan, 1)
	if got := hex.EncodeToString(packet([]record{rec.ptr, rec.srv, rec.txt, rec.a}, nil, nil)); got != g.Announce {
		t.Errorf("announcement differs from discovery.js\n got %s\nwant %s", got, g.Announce)
	}
	bye := r.records(lan, 0)
	if got := hex.EncodeToString(packet([]record{bye.ptr, bye.srv, bye.txt, bye.a}, nil, nil)); got != g.Goodbye {
		t.Errorf("goodbye differs from discovery.js")
	}
	qb, _ := hex.DecodeString(g.Query)
	q := parseQuery(qb)
	if q == nil {
		t.Fatal("golden query not parsed")
	}
	if got := hex.EncodeToString(packet([]record{rec.ptr}, []record{rec.srv, rec.txt, rec.a}, q)); got != g.Legacy {
		t.Errorf("legacy answer differs from discovery.js\n got %s\nwant %s", got, g.Legacy)
	}
}

func TestParseQueryMatchesJS(t *testing.T) {
	g := loadGolden(t)
	qb, _ := hex.DecodeString(g.Query)
	q := parseQuery(qb)
	p := g.Parsed
	if q == nil || int(q.id) != p.ID || len(q.questions) != len(p.Questions) || len(q.known) != len(p.Known) {
		t.Fatalf("parsed %+v, js %+v", q, p)
	}
	for i, jq := range p.Questions {
		gq := q.questions[i]
		if strings.Join(gq.name, ".") != strings.Join(jq.Name, ".") || int(gq.typ) != jq.Type || gq.unicast != jq.Unicast || int(gq.class) != jq.Cls {
			t.Errorf("question %d: %+v vs %+v", i, gq, jq)
		}
	}
	for i, jk := range p.Known {
		gk := q.known[i]
		if strings.Join(gk.name, ".") != strings.Join(jk.Name, ".") || strings.Join(gk.target, ".") != strings.Join(jk.Target, ".") || int(gk.ttl) != jk.TTL {
			t.Errorf("known %d: %+v vs %+v", i, gk, jk)
		}
	}
}

func TestParseQueryRejects(t *testing.T) {
	g := loadGolden(t)
	good, _ := hex.DecodeString(g.Query)
	resp := append([]byte(nil), good...)
	resp[2] |= 0x80
	loop := []byte{0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0xc0, 12, 0, 12, 0, 1} // pointer to itself
	longLabel := append([]byte{0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 64}, make([]byte, 70)...)
	for name, b := range map[string][]byte{
		"short": good[:11], "truncated": good[:20], "response": resp, "loop": loop, "long label": longLabel,
		"no questions": make([]byte, 12), "huge": make([]byte, maxPacket+1),
	} {
		if parseQuery(b) != nil {
			t.Errorf("%s: parsed", name)
		}
	}
	// Garbage never panics.
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 20000; i++ {
		b := make([]byte, rng.Intn(80))
		rng.Read(b)
		if len(b) > 6 {
			b[2] &^= 0x80
			b[4], b[5] = 0, byte(1+rng.Intn(3))
		}
		parseQuery(b)
	}
	for i := 0; i < 2000; i++ {
		b := append([]byte(nil), good...)
		b[12+rng.Intn(len(b)-12)] = byte(rng.Intn(256))
		parseQuery(b[:12+rng.Intn(len(b)-12)])
	}
}

func makeQuery(id uint16, qs ...question) []byte {
	b := make([]byte, 12)
	binary.BigEndian.PutUint16(b, id)
	binary.BigEndian.PutUint16(b[4:], uint16(len(qs)))
	for _, q := range qs {
		b = appendName(b, q.name)
		class := q.class
		if q.unicast {
			class |= unicastQU
		}
		b = binary.BigEndian.AppendUint16(b, q.typ)
		b = binary.BigEndian.AppendUint16(b, class)
	}
	return b
}

func TestAnswer(t *testing.T) {
	r := testResponder()
	ask := func(qs ...question) ([]record, []record) {
		a, e, _ := r.answer(parseQuery(makeQuery(1, qs...)), lan)
		return a, e
	}
	types := func(rs []record) (out []uint16) {
		for _, x := range rs {
			out = append(out, x.typ)
		}
		return
	}
	eq := func(a []uint16, b ...uint16) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}
	if a, e := ask(question{name: []string{"_SPOOLUP", "_tcp", "local"}, typ: typePTR, class: classIN}); !eq(types(a), typePTR) || !eq(types(e), typeSRV, typeTXT, typeA) {
		t.Errorf("PTR: %v %v", types(a), types(e))
	}
	if a, _ := ask(question{name: meta, typ: typePTR, class: classIN}); !eq(types(a), typePTR) || !sameName(a[0].name, meta) {
		t.Errorf("meta query")
	}
	if a, e := ask(question{name: r.instance, typ: typeANY, class: classIN}); !eq(types(a), typeSRV, typeTXT) || !eq(types(e), typeA) {
		t.Errorf("ANY: %v %v", types(a), types(e))
	}
	// Asked for both, the A record is an answer and not repeated as extra.
	if a, e := ask(question{name: r.instance, typ: typeSRV, class: classIN}, question{name: r.host, typ: typeA, class: classIN}); !eq(types(a), typeSRV, typeA) || len(e) != 0 {
		t.Errorf("SRV+A: %v %v", types(a), types(e))
	}
	if a, _ := ask(question{name: []string{"_http", "_tcp", "local"}, typ: typePTR, class: classIN}); len(a) != 0 {
		t.Errorf("answered someone else's service")
	}
	if a, _ := ask(question{name: service, typ: typePTR, class: 3}); len(a) != 0 {
		t.Errorf("answered another class")
	}
	a, _ := ask(question{name: r.host, typ: typeA, class: classIN})
	if len(a) != 1 || net.IP(a[0].data).String() != "192.168.1.20" {
		t.Errorf("A record %v", a)
	}
	txt := string(r.records(lan, 1).txt.data)
	if !strings.Contains(txt, "v=3") || !strings.Contains(txt, "id=0123456789abcdef01234567") || !strings.Contains(txt, "name=Gaming PC") {
		t.Errorf("TXT %q", txt)
	}
}

func TestKnownAnswerSuppression(t *testing.T) {
	r := testResponder()
	g := loadGolden(t)
	qb, _ := hex.DecodeString(g.Query) // knows our PTR with full TTL, also asks SRV
	a, _, _ := r.answer(parseQuery(qb), lan)
	for _, x := range a {
		if x.typ == typePTR {
			t.Errorf("PTR sent though the asker knows it")
		}
	}
}

func TestLabels(t *testing.T) {
	for in, want := range map[string]string{
		"Gaming PC": "spoolup-gaming-pc", "DESKTOP-AB12": "spoolup-desktop-ab12", "": "spoolup",
		"--x--": "spoolup-x", "a-!b": "spoolup-a--b", "Ünïcode": "spoolup-n-code",
	} {
		if got := hostLabel(in); got != want {
			t.Errorf("hostLabel(%q) = %q, want %q", in, got, want)
		}
	}
	long := strings.Repeat("é", 40)
	if l := label(long, "x"); len(l) > 63 || !strings.HasPrefix(long, l) {
		t.Errorf("label not cut on a character: %q", l)
	}
	if label(" \x00\x1f ", "fallback") != "fallback" {
		t.Errorf("empty label kept")
	}
}

func TestIsVirtualAndSort(t *testing.T) {
	for name, want := range map[string]bool{
		"vEthernet (WSL)": true, "Tailscale": true, "NordLynx": true, "Ethernet": false, "Wi-Fi": false,
		"Ethernet 2": false, "OpenVPN TAP-Windows6": true,
	} {
		if IsVirtual(name) != want {
			t.Errorf("IsVirtual(%q) = %v", name, !want)
		}
	}
	ip := func(s string) net.IP { return net.ParseIP(s).To4() }
	list := []Adapter{
		{Name: "Tailscale", IP: ip("100.64.0.2"), Virtual: true},
		{Name: "Other", IP: ip("172.20.0.5")},
		{Name: "Lab", IP: ip("10.0.0.5")},
		{Name: "Wi-Fi", IP: ip("192.168.1.20")},
		{Name: "Cable", IP: ip("10.1.1.9"), Default: true},
	}
	sortAdapters(list)
	var got []string
	for _, a := range list {
		got = append(got, a.Name)
	}
	if strings.Join(got, ",") != "Cable,Wi-Fi,Lab,Other,Tailscale" {
		t.Errorf("order %v", got)
	}
}

func TestLANAddrs(t *testing.T) {
	for _, ip := range LANAddrs() {
		if ip.To4() == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
			t.Errorf("unexpected address %v", ip)
		}
	}
}

// The responder end to end on loopback, with the "multicast group" replaced
// by a plain socket so the test sees what would be multicast.
func TestResponderLoopback(t *testing.T) {
	group, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer group.Close()
	r := testResponder()
	r.listenAddr = "127.0.0.1:0"
	r.noJoin = true
	r.groupAddr = group.LocalAddr().(*net.UDPAddr)
	lo := Adapter{Name: "lo", IP: net.IPv4(127, 0, 0, 1).To4(), Mask: net.CIDRMask(8, 32)}
	r.adapters = func() []Adapter { return []Adapter{lo} }
	if err := r.Start(); err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	if !r.Running() {
		t.Fatal("not running")
	}

	readPacket := func(c *net.UDPConn) []byte {
		t.Helper()
		buf := make([]byte, maxPacket)
		c.SetReadDeadline(time.Now().Add(3 * time.Second))
		n, _, err := c.ReadFromUDP(buf)
		if err != nil {
			t.Fatalf("no packet: %v", err)
		}
		return buf[:n]
	}
	// Two announcements, a second apart.
	start := time.Now()
	first := readPacket(group)
	second := readPacket(group)
	if string(first) != string(second) || time.Since(start) < 800*time.Millisecond {
		t.Errorf("announcements differ or came too fast (%v)", time.Since(start))
	}
	rec := r.records(lo, 1)
	if string(first) != string(packet([]record{rec.ptr, rec.srv, rec.txt, rec.a}, nil, nil)) {
		t.Errorf("announcement content")
	}

	// A one-shot query gets a direct answer echoing its id.
	asker, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer asker.Close()
	to := r.conn.LocalAddr().(*net.UDPAddr)
	asker.WriteToUDP(makeQuery(0xbeef, question{name: service, typ: typePTR, class: classIN}), to)
	reply := readPacket(asker)
	if binary.BigEndian.Uint16(reply) != 0xbeef || binary.BigEndian.Uint16(reply[2:]) != 0x8400 ||
		binary.BigEndian.Uint16(reply[4:]) != 1 || binary.BigEndian.Uint16(reply[6:]) != 1 || binary.BigEndian.Uint16(reply[10:]) != 3 {
		t.Errorf("legacy reply header % x", reply[:12])
	}
	if !strings.Contains(string(reply), "id=0123456789abcdef01234567") || !strings.Contains(string(reply), "spoolup-gaming-pc") {
		t.Errorf("legacy reply lacks the records")
	}
	// Garbage and someone else's questions get nothing.
	asker.WriteToUDP([]byte("hello"), to)
	asker.WriteToUDP(makeQuery(1, question{name: []string{"_http", "_tcp", "local"}, typ: typePTR, class: classIN}), to)
	asker.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, _, err := asker.ReadFromUDP(make([]byte, 100)); err == nil {
		t.Errorf("answered a question that isn't ours")
	}

	// Stop says goodbye with TTL 0.
	r.Stop()
	bye := readPacket(group)
	b := r.records(lo, 0)
	if string(bye) != string(packet([]record{b.ptr, b.srv, b.txt, b.a}, nil, nil)) {
		t.Errorf("no goodbye")
	}
	if r.Running() {
		t.Errorf("still running")
	}
	r.Stop() // twice is fine
}

func TestResponderBudget(t *testing.T) {
	r := testResponder()
	now := time.Unix(1000, 0)
	n := 0
	for i := 0; i < 100; i++ {
		if r.spend(now) {
			n++
		}
	}
	if n != perSecond || !r.spend(now.Add(time.Second)) {
		t.Errorf("budget allowed %d in a second", n)
	}
}

// The real thing on UDP 5353 beside Windows' own responder. It announces a
// test PC on the local network for a moment, so it only runs when asked:
// SPOOLUP_MDNS_TEST=1 go test ./internal/discovery -run Real
func TestRealMulticast(t *testing.T) {
	if os.Getenv("SPOOLUP_MDNS_TEST") == "" {
		t.Skip("set SPOOLUP_MDNS_TEST=1 to test on the real network")
	}
	r := New(Options{Port: 8765, ID: "0123456789abcdef01234567", Name: "SpoolUp test", Logf: t.Logf})
	if err := r.Start(); err != nil {
		t.Fatalf("can't listen on 5353 beside Windows' responder: %v", err)
	}
	defer r.Stop()
	if len(r.current) == 0 {
		t.Skip("no real adapter")
	}
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: r.current[0].IP})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.WriteToUDP(makeQuery(7, question{name: service, typ: typePTR, class: classIN}), &net.UDPAddr{IP: mdnsGroup, Port: mdnsPort})
	buf := make([]byte, maxPacket)
	for deadline := time.Now().Add(3 * time.Second); ; {
		c.SetReadDeadline(deadline)
		n, _, err := c.ReadFromUDP(buf)
		if err != nil {
			t.Fatalf("no answer through multicast: %v", err)
		}
		if n > 12 && binary.BigEndian.Uint16(buf) == 7 && strings.Contains(string(buf[:n]), "SpoolUp test") {
			t.Logf("answered, %d bytes", n)
			return
		}
	}
}
