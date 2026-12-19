package hub

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// ---------- a minimal client, just enough to poke the server ----------

type wsClient struct {
	conn net.Conn
	br   *bufio.Reader
}

type rframe struct {
	fin     bool
	op      byte
	payload []byte
}

// dial opens a WebSocket to srv; a non-101 answer comes back as the response
// with a nil client.
func dial(t *testing.T, srv *httptest.Server, path string, hdr http.Header) (*wsClient, *http.Response) {
	t.Helper()
	addr := strings.TrimPrefix(srv.URL, "http://")
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	keyRaw := make([]byte, 16)
	rand.Read(keyRaw)
	key := base64.StdEncoding.EncodeToString(keyRaw)
	var b strings.Builder
	fmt.Fprintf(&b, "GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: keep-alive, Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n", path, addr, key)
	for k, vs := range hdr {
		for _, v := range vs {
			fmt.Fprintf(&b, "%s: %s\r\n", k, v)
		}
	}
	b.WriteString("\r\n")
	if _, err := conn.Write([]byte(b.String())); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 101 {
		conn.Close()
		return nil, resp
	}
	if resp.Header.Get("Sec-WebSocket-Accept") != acceptKey(key) {
		t.Fatalf("bad accept key")
	}
	c := &wsClient{conn: conn, br: br}
	t.Cleanup(func() { conn.Close() })
	return c, resp
}

func (c *wsClient) writeFrame(fin bool, op byte, payload []byte, masked bool) error {
	head := []byte{op, 0}
	if fin {
		head[0] |= 0x80
	}
	switch l := len(payload); {
	case l <= 125:
		head[1] = byte(l)
	case l <= 0xffff:
		head[1] = 126
		head = binary.BigEndian.AppendUint16(head, uint16(l))
	default:
		head[1] = 127
		head = binary.BigEndian.AppendUint64(head, uint64(l))
	}
	data := append([]byte(nil), payload...)
	if masked {
		head[1] |= 0x80
		var mask [4]byte
		rand.Read(mask[:])
		head = append(head, mask[:]...)
		for i := range data {
			data[i] ^= mask[i&3]
		}
	}
	_, err := c.conn.Write(append(head, data...))
	return err
}

func (c *wsClient) send(s string) error { return c.writeFrame(true, opText, []byte(s), true) }

func (c *wsClient) read(timeout time.Duration) (rframe, error) {
	c.conn.SetReadDeadline(time.Now().Add(timeout))
	var h [2]byte
	if _, err := io.ReadFull(c.br, h[:]); err != nil {
		return rframe{}, err
	}
	if h[1]&0x80 != 0 {
		return rframe{}, errors.New("server frame is masked")
	}
	n := uint64(h[1] & 0x7f)
	switch n {
	case 126:
		var b [2]byte
		io.ReadFull(c.br, b[:])
		n = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		io.ReadFull(c.br, b[:])
		n = binary.BigEndian.Uint64(b[:])
	}
	p := make([]byte, n)
	if _, err := io.ReadFull(c.br, p); err != nil {
		return rframe{}, err
	}
	return rframe{fin: h[0]&0x80 != 0, op: h[0] & 0x0f, payload: p}, nil
}

// readData skips pings and returns the next data or close frame.
func (c *wsClient) readData(t *testing.T) rframe {
	t.Helper()
	for {
		f, err := c.read(5 * time.Second)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if f.op != opPing && f.op != opPong {
			return f
		}
	}
}

// readClose reads up to the server's close frame and hangs up, as a browser
// does, and returns the close code.
func (c *wsClient) readClose(t *testing.T) int {
	t.Helper()
	f := c.readData(t)
	c.conn.Close()
	return closeCode(f)
}

func closeCode(f rframe) int {
	if f.op != opClose || len(f.payload) < 2 {
		return -1
	}
	return int(binary.BigEndian.Uint16(f.payload))
}

// ---------- test server ----------

type env struct {
	hub    *Hub
	srv    *httptest.Server
	opened chan *Client
	closed chan *Client
}

func newEnv(t *testing.T, opts Options) *env {
	t.Helper()
	e := &env{opened: make(chan *Client, 1000), closed: make(chan *Client, 1000)}
	if opts.Authenticate == nil {
		opts.Authenticate = func(r *http.Request) (string, any, error) {
			switch r.URL.Query().Get("k") {
			case "good":
				return "dev1", "meta1", nil
			case "slowdown":
				return "", nil, ErrRateLimited
			}
			return "", nil, ErrUnauthorized
		}
	}
	userOpen, userClose := opts.OnOpen, opts.OnClose
	opts.OnOpen = func(c *Client) {
		if userOpen != nil {
			userOpen(c)
		}
		e.opened <- c
	}
	opts.OnClose = func(c *Client) {
		if userClose != nil {
			userClose(c)
		}
		e.closed <- c
	}
	opts.Logf = t.Logf
	e.hub = New(opts)
	e.srv = httptest.NewServer(e.hub)
	t.Cleanup(func() {
		e.hub.Shutdown()
		e.srv.CloseClientConnections()
		e.srv.Close()
	})
	return e
}

func echo(c *Client, msg []byte) { c.SendRaw(msg) }

func waitClosed(t *testing.T, e *env, timeout time.Duration) *Client {
	t.Helper()
	select {
	case c := <-e.closed:
		return c
	case <-time.After(timeout):
		t.Fatalf("no client closed within %v", timeout)
		return nil
	}
}

// ---------- tests ----------

func TestEcho(t *testing.T) {
	e := newEnv(t, Options{OnMessage: echo})
	c, resp := dial(t, e.srv, "/ws?k=good", nil)
	if c == nil {
		t.Fatalf("upgrade refused: %d", resp.StatusCode)
	}
	sc := <-e.opened
	if sc.DeviceID != "dev1" || sc.Meta != "meta1" || sc.ID == "" || sc.Remote == "" {
		t.Errorf("client fields %+v", sc)
	}
	for _, msg := range []string{`{"t":"hello"}`, strings.Repeat("x", 200), strings.Repeat("y", 70000/2)} {
		c.send(msg)
		if f := c.readData(t); f.op != opText || !f.fin || string(f.payload) != msg {
			t.Fatalf("echo of %d bytes: op %d len %d", len(msg), f.op, len(f.payload))
		}
	}
	if e.hub.Len() != 1 {
		t.Errorf("Len %d", e.hub.Len())
	}
}

func TestFragmentationAndPing(t *testing.T) {
	e := newEnv(t, Options{OnMessage: echo})
	c, _ := dial(t, e.srv, "/ws?k=good", nil)
	c.writeFrame(false, opText, []byte("hel"), true)
	c.writeFrame(true, opPing, []byte("p1"), true) // control frames may come between fragments
	c.writeFrame(false, opContinuation, []byte("lo "), true)
	c.writeFrame(true, opContinuation, []byte("world"), true)
	f, _ := c.read(5 * time.Second)
	if f.op != opPong || string(f.payload) != "p1" {
		t.Fatalf("want pong p1, got op %d %q", f.op, f.payload)
	}
	if f := c.readData(t); string(f.payload) != "hello world" {
		t.Fatalf("reassembled %q", f.payload)
	}
}

func TestProtocolErrors(t *testing.T) {
	for _, tc := range []struct {
		name  string
		write func(c *wsClient)
		code  int
	}{
		{"unmasked", func(c *wsClient) { c.writeFrame(true, opText, []byte("x"), false) }, CloseProtocolError},
		{"binary", func(c *wsClient) { c.writeFrame(true, opBinary, []byte("x"), true) }, CloseUnsupportedData},
		{"stray continuation", func(c *wsClient) { c.writeFrame(true, opContinuation, []byte("x"), true) }, CloseProtocolError},
		{"text inside fragments", func(c *wsClient) {
			c.writeFrame(false, opText, []byte("x"), true)
			c.writeFrame(true, opText, []byte("y"), true)
		}, CloseProtocolError},
		{"fragmented ping", func(c *wsClient) { c.writeFrame(false, opPing, nil, true) }, CloseProtocolError},
		{"reserved bits", func(c *wsClient) { c.conn.Write([]byte{0xC1, 0x80, 0, 0, 0, 0}) }, CloseProtocolError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, Options{OnMessage: echo})
			c, _ := dial(t, e.srv, "/ws?k=good", nil)
			tc.write(c)
			if got := c.readClose(t); got != tc.code {
				t.Errorf("close code %d, want %d", got, tc.code)
			}
			waitClosed(t, e, 5*time.Second)
		})
	}
}

func TestMessageSizeLimit(t *testing.T) {
	e := newEnv(t, Options{OnMessage: echo})
	c, _ := dial(t, e.srv, "/ws?k=good", nil)
	exact := strings.Repeat("a", DefaultMaxMessage)
	c.send(exact)
	if f := c.readData(t); len(f.payload) != DefaultMaxMessage {
		t.Fatalf("64 KiB message not echoed: %d", len(f.payload))
	}
	// Too big across fragments: refused as the second fragment's header arrives.
	half := []byte(strings.Repeat("b", DefaultMaxMessage/2))
	c.writeFrame(false, opText, half, true)
	c.writeFrame(true, opContinuation, append(half, 'x'), true)
	if got := c.readClose(t); got != CloseTooBig {
		t.Errorf("close code %d, want 1009", got)
	}
	waitClosed(t, e, 5*time.Second)
}

func TestHugeDeclaredLength(t *testing.T) {
	e := newEnv(t, Options{OnMessage: echo})
	c, _ := dial(t, e.srv, "/ws?k=good", nil)
	// Claims 1 TiB; must be refused from the header without allocating.
	head := []byte{0x81, 0x80 | 127}
	head = binary.BigEndian.AppendUint64(head, 1<<40)
	c.conn.Write(append(head, 1, 2, 3, 4))
	if got := c.readClose(t); got != CloseTooBig {
		t.Errorf("close code %d", got)
	}
}

func TestClientClose(t *testing.T) {
	e := newEnv(t, Options{OnMessage: echo})
	c, _ := dial(t, e.srv, "/ws?k=good", nil)
	c.writeFrame(true, opClose, closePayload(4001, "bye"), true)
	if got := closeCode(c.readData(t)); got != 4001 {
		t.Errorf("echoed close %d", got)
	}
	waitClosed(t, e, 5*time.Second)
	if e.hub.Len() != 0 {
		t.Errorf("client still listed")
	}
}

func TestServerClose(t *testing.T) {
	e := newEnv(t, Options{OnMessage: echo})
	c, _ := dial(t, e.srv, "/ws?k=good", nil)
	sc := <-e.opened
	sc.Close(4000, "revoked")
	f := c.readData(t)
	if closeCode(f) != 4000 || string(f.payload[2:]) != "revoked" {
		t.Fatalf("close frame %v", f)
	}
	if err := sc.Send("late"); !errors.Is(err, ErrClosed) {
		t.Errorf("send after close: %v", err)
	}
	c.writeFrame(true, opClose, closePayload(4000, ""), true)
	waitClosed(t, e, time.Second) // answered at once, not after closeWait
	select {
	case <-sc.Done():
	default:
		t.Errorf("Done not closed")
	}
}

func TestOriginCheck(t *testing.T) {
	e := newEnv(t, Options{})
	host := strings.TrimPrefix(e.srv.URL, "http://")
	for _, tc := range []struct {
		origin string
		ok     bool
	}{
		{"", true},
		{"http://" + host, true},
		{"http://" + strings.ToUpper(host), true},
		{"http://evil.example", false},
		{"http://evil.example:" + strings.Split(host, ":")[1], false},
		{"null", false},
	} {
		hdr := http.Header{}
		if tc.origin != "" {
			hdr.Set("Origin", tc.origin)
		}
		c, resp := dial(t, e.srv, "/ws?k=good", hdr)
		if (c != nil) != tc.ok {
			t.Errorf("origin %q: ok=%v", tc.origin, c != nil)
		}
		if !tc.ok && resp.StatusCode != 403 {
			t.Errorf("origin %q: status %d", tc.origin, resp.StatusCode)
		}
	}
}

func TestAuthRejection(t *testing.T) {
	e := newEnv(t, Options{})
	for k, want := range map[string]int{"bad": 401, "": 401, "slowdown": 429} {
		c, resp := dial(t, e.srv, "/ws?k="+k, nil)
		if c != nil || resp.StatusCode != want {
			t.Errorf("k=%q: status %d, want %d", k, resp.StatusCode, want)
		}
	}
	if len(e.opened) != 0 {
		t.Errorf("OnOpen ran for a refused client")
	}
	// Not an upgrade at all.
	resp, err := http.Get(e.srv.URL + "/ws?k=good")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUpgradeRequired {
		t.Errorf("plain GET: %d", resp.StatusCode)
	}
}

func TestPingTimeout(t *testing.T) {
	e := newEnv(t, Options{PingInterval: 50 * time.Millisecond})
	// A live client that answers pings stays.
	live, _ := dial(t, e.srv, "/ws?k=good", nil)
	liveSC := <-e.opened
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			f, err := live.read(time.Second)
			if err != nil {
				return
			}
			if f.op == opPing {
				live.writeFrame(true, opPong, f.payload, true)
			}
		}
	}()
	defer close(stop)
	// A dead one never answers.
	dial(t, e.srv, "/ws?k=good", nil)
	deadSC := <-e.opened
	start := time.Now()
	got := waitClosed(t, e, 2*time.Second)
	if got != deadSC {
		t.Fatalf("the wrong client was dropped")
	}
	if d := time.Since(start); d < 80*time.Millisecond {
		t.Errorf("dropped after only %v", d)
	}
	time.Sleep(200 * time.Millisecond)
	select {
	case <-liveSC.Done():
		t.Errorf("live client dropped")
	default:
	}
}

func TestSlowClientDropped(t *testing.T) {
	e := newEnv(t, Options{QueueLen: 8})
	fast, _ := dial(t, e.srv, "/ws?k=good", nil)
	fastSC := <-e.opened
	slow, _ := dial(t, e.srv, "/ws?k=good", nil)
	slowSC := <-e.opened
	_ = slow // never reads

	got := make(chan int, 1)
	go func() {
		for {
			f, err := fast.read(10 * time.Second)
			if err != nil {
				close(got)
				return
			}
			if f.op == opText {
				var m struct{ N int }
				json.Unmarshal(f.payload, &m)
				got <- m.N
			}
		}
	}()
	pad := strings.Repeat("z", 32<<10)
	dropped := false
	for n := 0; n < 4000; n++ {
		e.hub.Broadcast(map[string]any{"N": n, "pad": pad})
		select {
		case v := <-got:
			if v != n {
				t.Fatalf("fast client got %d, want %d", v, n)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("fast client stalled at %d", n)
		}
		slowSC.mu.Lock()
		dropped = slowSC.closing
		slowSC.mu.Unlock()
		if dropped && n > 50 {
			break
		}
	}
	if dropped {
		// The writer may be stuck on the full socket; it gives up within a second.
		select {
		case <-slowSC.Done():
		case <-time.After(5 * time.Second):
			t.Fatalf("slow client marked but not disconnected")
		}
	}
	if !dropped {
		t.Fatalf("slow client never dropped")
	}
	select {
	case <-fastSC.Done():
		t.Errorf("fast client dropped too")
	default:
	}
	c := waitClosed(t, e, 5*time.Second)
	if c != slowSC {
		t.Errorf("wrong client closed")
	}
}

func TestCoalescing(t *testing.T) {
	// The queue alone, without a writer draining it.
	h := New(Options{Authenticate: func(*http.Request) (string, any, error) { return "", nil, nil }})
	server, peer := net.Pipe()
	defer peer.Close()
	c := &Client{hub: h, conn: server, keyed: map[string]*outMsg{}, wake: make(chan struct{}, 1), done: make(chan struct{})}
	c.SendLatest("ship", 1)
	c.Send("a")
	c.SendLatest("ship", 2)
	c.SendLatest("me", 1)
	c.SendLatest("ship", 3)
	var got []string
	for _, m := range c.queue {
		got = append(got, string(m.data))
	}
	if strings.Join(got, " ") != `3 "a" 1` {
		t.Fatalf("queue %v", got)
	}
	if c.queuedBytes != 5 {
		t.Errorf("queued bytes %d", c.queuedBytes)
	}

	// End to end: the writer sends what's queued in order, and a key can be
	// queued again once its message has gone.
	go c.writeLoop()
	ws := &wsClient{conn: peer, br: bufio.NewReader(peer)}
	for _, want := range []string{"3", `"a"`, "1"} {
		f, err := ws.read(time.Second)
		if err != nil || string(f.payload) != want {
			t.Fatalf("got %q %v, want %s", f.payload, err, want)
		}
	}
	c.SendLatest("ship", 4)
	if f, _ := ws.read(time.Second); string(f.payload) != "4" {
		t.Errorf("after send: %q", f.payload)
	}
	c.teardown()
}

func TestBroadcastFunc(t *testing.T) {
	e := newEnv(t, Options{OnOpen: func(c *Client) { c.Data.Store("deck", c.ID == "c1") }})
	a, _ := dial(t, e.srv, "/ws?k=good", nil)
	<-e.opened
	b, _ := dial(t, e.srv, "/ws?k=good", nil)
	<-e.opened
	e.hub.BroadcastFunc(func(c *Client) bool { v, _ := c.Data.Load("deck"); return v == true }, "only-a")
	e.hub.Broadcast("all")
	if f := a.readData(t); string(f.payload) != `"only-a"` {
		t.Errorf("a got %q", f.payload)
	}
	if f := a.readData(t); string(f.payload) != `"all"` {
		t.Errorf("a got %q", f.payload)
	}
	if f := b.readData(t); string(f.payload) != `"all"` {
		t.Errorf("b got %q first", f.payload)
	}
	if err := e.hub.Broadcast(func() {}); err == nil {
		t.Errorf("unmarshalable value accepted")
	}
}

func TestManyClientsBroadcast(t *testing.T) {
	const clients, messages = 200, 50
	e := newEnv(t, Options{OnMessage: echo})
	conns := make([]*wsClient, clients)
	for i := range conns {
		conns[i], _ = dial(t, e.srv, "/ws?k=good", nil)
		if conns[i] == nil {
			t.Fatalf("client %d refused", i)
		}
	}
	for i := 0; i < clients; i++ {
		<-e.opened
	}
	var wg sync.WaitGroup
	var bad atomic.Int32
	for _, c := range conns {
		wg.Add(1)
		go func(c *wsClient) {
			defer wg.Done()
			for want := 0; want < messages; want++ {
				f, err := c.read(10 * time.Second)
				if err != nil {
					bad.Add(1)
					return
				}
				if f.op != opText || string(f.payload) != fmt.Sprint(want) {
					bad.Add(1)
					return
				}
			}
			// Each client also talks while others receive.
			c.send("bye")
		}(c)
	}
	var bw sync.WaitGroup
	for i := 0; i < 4; i++ { // concurrent readers of the client list
		bw.Add(1)
		go func() {
			defer bw.Done()
			for j := 0; j < 50; j++ {
				e.hub.Clients()
			}
		}()
	}
	for n := 0; n < messages; n++ {
		e.hub.Broadcast(n)
	}
	bw.Wait()
	wg.Wait()
	if bad.Load() != 0 {
		t.Fatalf("%d clients missed or misordered messages", bad.Load())
	}
	e.hub.Shutdown()
	for i := 0; i < clients; i++ {
		waitClosed(t, e, 10*time.Second)
	}
	if e.hub.Len() != 0 {
		t.Errorf("%d clients left after shutdown", e.hub.Len())
	}
	if _, resp := dial(t, e.srv, "/ws?k=good", nil); resp == nil || resp.StatusCode != 503 {
		t.Errorf("new client after shutdown")
	}
}
