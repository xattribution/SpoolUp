package app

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
	"strings"
	"sync"
	"testing"
	"time"
)

// wsClient is the smallest WebSocket client the tests need: text frames out
// (masked), frames in, and the close code the server sent.
type wsClient struct {
	t    testing.TB
	conn net.Conn
	br   *bufio.Reader
	wmu  sync.Mutex
	msgs chan map[string]any
	raw  chan string

	mu        sync.Mutex
	closeCode int
	closed    chan struct{}
}

func dialWS(t testing.TB, addr, path, origin string) (*wsClient, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	key := make([]byte, 16)
	rand.Read(key)
	req := "GET " + path + " HTTP/1.1\r\nHost: " + addr + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + base64.StdEncoding.EncodeToString(key) + "\r\nSec-WebSocket-Version: 13\r\n"
	if origin != "" {
		req += "Origin: " + origin + "\r\n"
	}
	if _, err := conn.Write([]byte(req + "\r\n")); err != nil {
		return nil, err
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		body, _ := io.ReadAll(resp.Body)
		conn.Close()
		return nil, fmt.Errorf("upgrade refused: %d %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	c := &wsClient{t: t, conn: conn, br: br, msgs: make(chan map[string]any, 4096), raw: make(chan string, 4096), closed: make(chan struct{})}
	go c.read()
	return c, nil
}

func (c *wsClient) read() {
	defer close(c.closed)
	defer close(c.msgs)
	for {
		var h [2]byte
		if _, err := io.ReadFull(c.br, h[:]); err != nil {
			return
		}
		op := h[0] & 0x0f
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
		payload := make([]byte, n)
		if _, err := io.ReadFull(c.br, payload); err != nil {
			return
		}
		switch op {
		case 0x1:
			var m map[string]any
			if err := json.Unmarshal(payload, &m); err != nil {
				c.t.Errorf("bad JSON from the core: %q", payload)
				continue
			}
			select {
			case c.raw <- string(payload):
			default:
			}
			c.msgs <- m
		case 0x8:
			c.mu.Lock()
			if len(payload) >= 2 {
				c.closeCode = int(binary.BigEndian.Uint16(payload))
			}
			c.mu.Unlock()
			c.conn.Close()
			return
		case 0x9:
			c.frame(0xa, payload)
		}
	}
}

func (c *wsClient) frame(op byte, payload []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	head := []byte{0x80 | op}
	switch n := len(payload); {
	case n < 126:
		head = append(head, 0x80|byte(n))
	case n <= 0xffff:
		head = append(head, 0x80|126, byte(n>>8), byte(n))
	default:
		return errors.New("too big")
	}
	var mask [4]byte
	rand.Read(mask[:])
	head = append(head, mask[:]...)
	body := make([]byte, len(payload))
	for i := range payload {
		body[i] = payload[i] ^ mask[i&3]
	}
	_, err := c.conn.Write(append(head, body...))
	return err
}

func (c *wsClient) send(v any) {
	c.t.Helper()
	b, _ := json.Marshal(v)
	if err := c.frame(0x1, b); err != nil {
		c.t.Fatalf("send: %v", err)
	}
}

// waitFor reads messages until pred accepts one, and returns it.
func (c *wsClient) waitFor(what string, d time.Duration, pred func(m map[string]any) bool) map[string]any {
	c.t.Helper()
	deadline := time.After(d)
	for {
		select {
		case m, ok := <-c.msgs:
			if !ok {
				c.t.Fatalf("connection closed while waiting for %s", what)
			}
			if pred(m) {
				return m
			}
		case <-deadline:
			c.t.Fatalf("no %s within %v", what, d)
			return nil
		}
	}
}

func (c *wsClient) code() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closeCode
}

func (c *wsClient) close() { c.conn.Close() }
