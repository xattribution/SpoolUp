package wsclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"spoolup/internal/hub"
)

// echoServer is internal/hub serving an echo: every text message comes back.
// A token of "bad" is refused; "close" closes the connection with 4401 once
// it is open.
func echoServer(t *testing.T, opts hub.Options) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var closed atomic.Int32
	opts.Authenticate = func(r *http.Request) (string, any, error) {
		if r.URL.Query().Get("k") == "bad" {
			return "", nil, hub.ErrUnauthorized
		}
		return "dev", nil, nil
	}
	opts.OnMessage = func(c *hub.Client, data []byte) {
		if string(data) == "close please" {
			c.Close(4401, "revoked")
			return
		}
		_ = c.SendRaw(data)
	}
	opts.OnClose = func(*hub.Client) { closed.Add(1) }
	if opts.MaxMessage == 0 {
		opts.MaxMessage = 1 << 20
	}
	h := hub.New(opts)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, &closed
}

func wsURL(srv *httptest.Server, path string) string {
	return "ws://" + strings.TrimPrefix(srv.URL, "http://") + path
}

func dial(t *testing.T, url string) *Conn {
	t.Helper()
	c, err := Dial(context.Background(), url, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close(CloseNormal, "") })
	return c
}

func read(t *testing.T, c *Conn) string {
	t.Helper()
	type res struct {
		op  int
		msg []byte
		err error
	}
	ch := make(chan res, 1)
	go func() {
		op, msg, err := c.ReadMessage()
		ch <- res{op, msg, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			t.Fatalf("read: %v", r.err)
		}
		if r.op != Text {
			t.Fatalf("read op %d, want text", r.op)
		}
		return string(r.msg)
	case <-time.After(5 * time.Second):
		t.Fatal("no message within 5 s")
		return ""
	}
}

func TestEchoAgainstHub(t *testing.T) {
	srv, _ := echoServer(t, hub.Options{})
	c := dial(t, wsURL(srv, "/ws?k=good"))
	for _, n := range []int{0, 1, 125, 126, 65535, 65536, 300 << 10} {
		msg := strings.Repeat("é", n/2) + strings.Repeat("x", n%2)
		if err := c.WriteText([]byte(msg)); err != nil {
			t.Fatal(err)
		}
		if got := read(t, c); got != msg {
			t.Fatalf("%d bytes: echoed %d bytes", len(msg), len(got))
		}
	}
}

func TestRefusedToken(t *testing.T) {
	srv, _ := echoServer(t, hub.Options{})
	_, err := Dial(context.Background(), wsURL(srv, "/ws?k=bad"), Options{})
	var he *HandshakeError
	if !errors.As(err, &he) || he.Status != 401 {
		t.Fatalf("got %v, want a 401 HandshakeError", err)
	}
}

func TestServerCloseCode(t *testing.T) {
	srv, _ := echoServer(t, hub.Options{})
	c := dial(t, wsURL(srv, "/ws"))
	c.WriteText([]byte("close please"))
	_, _, err := c.ReadMessage()
	var ce *CloseError
	if !errors.As(err, &ce) || ce.Code != 4401 || ce.Text != "revoked" {
		t.Fatalf("got %v, want close 4401 revoked", err)
	}
	if err := c.WriteText([]byte("x")); !errors.Is(err, ErrClosed) {
		t.Fatalf("write after close: %v", err)
	}
}

// The hub pings every interval and drops a peer silent for two; a client
// that keeps reading answers the pings and stays.
func TestPongKeepsTheConnection(t *testing.T) {
	srv, closed := echoServer(t, hub.Options{PingInterval: 40 * time.Millisecond})
	c := dial(t, wsURL(srv, "/ws"))
	go func() {
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	}()
	time.Sleep(400 * time.Millisecond)
	if closed.Load() != 0 {
		t.Fatal("the hub dropped a client that answers pings")
	}
	if err := c.WriteText([]byte("still here")); err != nil {
		t.Fatal(err)
	}
}

func TestClientClose(t *testing.T) {
	srv, closed := echoServer(t, hub.Options{})
	c, err := Dial(context.Background(), wsURL(srv, "/ws"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	c.Close(CloseGoingAway, "bye")
	deadline := time.Now().Add(3 * time.Second)
	for closed.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if closed.Load() != 1 {
		t.Fatal("the hub never saw the client go")
	}
	if _, _, err := c.ReadMessage(); err == nil {
		t.Fatal("read after Close returned a message")
	}
}

// rawServer accepts one WebSocket and hands the raw connection to fn, so a
// test can send exactly the frames it wants.
func rawServer(t *testing.T, fn func(conn net.Conn, br *bufio.Reader)) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		br := bufio.NewReader(conn)
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: "+
			acceptKey(req.Header.Get("Sec-WebSocket-Key"))+"\r\n\r\n")
		fn(conn, br)
	}()
	return "ws://" + ln.Addr().String() + "/"
}

func serverFrame(fin bool, op byte, payload []byte) []byte {
	b := byte(op)
	if fin {
		b |= 0x80
	}
	out := []byte{b}
	switch n := len(payload); {
	case n < 126:
		out = append(out, byte(n))
	case n <= 0xffff:
		out = append(out, 126, byte(n>>8), byte(n))
	default:
		out = append(out, 127)
		out = binary.BigEndian.AppendUint64(out, uint64(n))
	}
	return append(out, payload...)
}

// readClientFrame reads one masked frame from the client and unmasks it.
func readClientFrame(br *bufio.Reader) (op byte, payload []byte, masked bool, err error) {
	var h [2]byte
	if _, err = io.ReadFull(br, h[:]); err != nil {
		return
	}
	op, masked = h[0]&0x0f, h[1]&0x80 != 0
	n := int(h[1] & 0x7f)
	switch n {
	case 126:
		var b [2]byte
		io.ReadFull(br, b[:])
		n = int(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		io.ReadFull(br, b[:])
		n = int(binary.BigEndian.Uint64(b[:]))
	}
	var mask [4]byte
	if masked {
		io.ReadFull(br, mask[:])
	}
	payload = make([]byte, n)
	if _, err = io.ReadFull(br, payload); err != nil {
		return
	}
	for i := range payload {
		payload[i] ^= mask[i&3]
	}
	return
}

func TestFragmentsAndPingInBetween(t *testing.T) {
	pong := make(chan []byte, 1)
	url := rawServer(t, func(conn net.Conn, br *bufio.Reader) {
		var out bytes.Buffer
		out.Write(serverFrame(false, opText, []byte("hel")))
		out.Write(serverFrame(true, opPing, []byte("p1")))
		out.Write(serverFrame(false, opCont, []byte("lo ")))
		out.Write(serverFrame(true, opCont, []byte("world")))
		out.Write(serverFrame(true, opText, []byte("second")))
		conn.Write(out.Bytes())
		op, payload, masked, err := readClientFrame(br)
		if err == nil && op == opPong && masked {
			pong <- payload
		}
		conn.Write(serverFrame(true, opClose, binary.BigEndian.AppendUint16(nil, 1000)))
		readClientFrame(br) // the echoed close
	})
	c := dial(t, url)
	if got := read(t, c); got != "hello world" {
		t.Fatalf("reassembled %q", got)
	}
	if got := read(t, c); got != "second" {
		t.Fatalf("then %q", got)
	}
	select {
	case p := <-pong:
		if string(p) != "p1" {
			t.Fatalf("pong carried %q", p)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no masked pong for the ping")
	}
	_, _, err := c.ReadMessage()
	var ce *CloseError
	if !errors.As(err, &ce) || ce.Code != 1000 {
		t.Fatalf("got %v, want close 1000", err)
	}
}

func TestProtocolErrors(t *testing.T) {
	cases := map[string][]byte{
		"continuation first": serverFrame(true, opCont, []byte("x")),
		"masked from server": {0x81, 0x81, 1, 2, 3, 4, 'x'},
		"fragmented ping":    serverFrame(false, opPing, nil),
		"bad utf-8":          serverFrame(true, opText, []byte{0xff, 0xfe}),
		"reserved bits":      {0xc1, 0x01, 'x'},
	}
	for name, frame := range cases {
		t.Run(name, func(t *testing.T) {
			got := make(chan int, 1)
			url := rawServer(t, func(conn net.Conn, br *bufio.Reader) {
				conn.Write(frame)
				op, payload, _, err := readClientFrame(br)
				if err == nil && op == opClose && len(payload) >= 2 {
					got <- int(binary.BigEndian.Uint16(payload))
				}
			})
			c := dial(t, url)
			if _, _, err := c.ReadMessage(); err == nil {
				t.Fatal("no error")
			}
			select {
			case code := <-got:
				if code != CloseProtocolError && code != CloseInvalidData {
					t.Fatalf("closed with %d", code)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("the client didn't send a close frame")
			}
		})
	}
}

func TestTooBig(t *testing.T) {
	url := rawServer(t, func(conn net.Conn, br *bufio.Reader) {
		conn.Write(serverFrame(true, opText, bytes.Repeat([]byte("x"), 2000)))
		readClientFrame(br)
	})
	c, err := Dial(context.Background(), url, Options{MaxMessage: 1000})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = c.ReadMessage()
	var ce *CloseError
	if !errors.As(err, &ce) || ce.Code != CloseTooBig {
		t.Fatalf("got %v, want 1009", err)
	}
}

func TestDialTimeout(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err == nil {
			time.Sleep(2 * time.Second) // never answers the upgrade
			c.Close()
		}
	}()
	start := time.Now()
	_, err := Dial(context.Background(), "ws://"+ln.Addr().String()+"/", Options{HandshakeTimeout: 200 * time.Millisecond})
	if err == nil || time.Since(start) > time.Second {
		t.Fatalf("err %v after %v", err, time.Since(start))
	}
}
