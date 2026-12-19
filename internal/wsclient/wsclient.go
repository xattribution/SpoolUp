// Package wsclient is a small RFC 6455 WebSocket client written on net, for
// the processes that talk to a WebSocket server rather than serve one: the
// Stream Deck plugin speaks to the Stream Deck app and to the SpoolUp core
// with it. internal/hub is the server side.
//
// It does what those two peers need and no more: ws:// URLs, text and binary
// messages, fragmented messages from the peer, ping/pong (pings are answered
// on the reading goroutine), and the close handshake. No extensions, no
// subprotocols, no TLS. Messages it sends are never fragmented.
//
// One goroutine reads (ReadMessage); any number may write.
package wsclient

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Message types (the frame opcodes of a whole message).
const (
	Text   = 1
	Binary = 2
)

// Close codes this package sends or reports itself.
const (
	CloseNormal        = 1000
	CloseGoingAway     = 1001
	CloseProtocolError = 1002
	CloseNoStatus      = 1005 // the peer's close frame carried no code
	CloseAbnormal      = 1006 // the connection ended without a close frame
	CloseInvalidData   = 1007
	CloseTooBig        = 1009
)

const (
	opCont   = 0x0
	opText   = 0x1
	opBinary = 0x2
	opClose  = 0x8
	opPing   = 0x9
	opPong   = 0xa

	wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

	defaultMaxMessage = 16 << 20
	defaultHandshake  = 10 * time.Second
	writeWait         = 10 * time.Second
)

// Options tune Dial. The zero value is fine.
type Options struct {
	// Header adds request headers (an Origin, say). Host, Upgrade, Connection
	// and the Sec-WebSocket-* headers are set by Dial.
	Header map[string]string
	// MaxMessage limits one message after reassembly; default 16 MiB.
	MaxMessage int
	// HandshakeTimeout bounds connecting and the upgrade; default 10 s.
	HandshakeTimeout time.Duration
}

// HandshakeError is a server that answered the upgrade with something other
// than 101: Status 401 means the token was refused.
type HandshakeError struct {
	Status int
	Body   string
}

func (e *HandshakeError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("websocket: upgrade refused: %d %s", e.Status, e.Body)
	}
	return fmt.Sprintf("websocket: upgrade refused: %d", e.Status)
}

// CloseError is the end of a connection: the code the peer closed with, or
// CloseAbnormal when it just went away.
type CloseError struct {
	Code int
	Text string
}

func (e *CloseError) Error() string {
	if e.Text != "" {
		return fmt.Sprintf("websocket: closed %d (%s)", e.Code, e.Text)
	}
	return fmt.Sprintf("websocket: closed %d", e.Code)
}

// ErrClosed is returned by writes after Close.
var ErrClosed = errors.New("websocket: connection closed")

// Conn is one client connection.
type Conn struct {
	conn net.Conn
	br   *bufio.Reader
	max  int

	wmu        sync.Mutex
	closeSent  bool
	closedOnce sync.Once
}

// Dial connects to a ws:// URL and performs the opening handshake.
func Dial(ctx context.Context, rawURL string, o Options) (*Conn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "ws" {
		return nil, fmt.Errorf("websocket: unsupported scheme %q", u.Scheme)
	}
	host := u.Host
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), "80")
	}
	timeout := o.HandshakeTimeout
	if timeout <= 0 {
		timeout = defaultHandshake
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", host)
	if err != nil {
		return nil, err
	}
	// The deadline covers the whole handshake; ctx ending early also stops it.
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	c, err := handshake(conn, u, o)
	if err != nil {
		conn.Close()
		if ctx.Err() != nil && !isHandshakeError(err) {
			return nil, ctx.Err()
		}
		return nil, err
	}
	conn.SetDeadline(time.Time{})
	return c, nil
}

func isHandshakeError(err error) bool {
	var h *HandshakeError
	return errors.As(err, &h)
}

func handshake(conn net.Conn, u *url.URL, o Options) (*Conn, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, err
	}
	key := base64.StdEncoding.EncodeToString(raw[:])
	path := u.RequestURI()
	var b strings.Builder
	b.WriteString("GET " + path + " HTTP/1.1\r\nHost: " + u.Host +
		"\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: " + key +
		"\r\nSec-WebSocket-Version: 13\r\n")
	for k, v := range o.Header {
		if strings.ContainsAny(k+v, "\r\n") {
			return nil, errors.New("websocket: header with a line break")
		}
		b.WriteString(k + ": " + v + "\r\n")
	}
	b.WriteString("\r\n")
	if _, err := io.WriteString(conn, b.String()); err != nil {
		return nil, err
	}

	br := bufio.NewReaderSize(conn, 16<<10)
	tp := textproto.NewReader(br)
	line, err := tp.ReadLine()
	if err != nil {
		return nil, err
	}
	// "HTTP/1.1 101 Switching Protocols"
	parts := strings.SplitN(line, " ", 3)
	if len(parts) < 2 || !strings.HasPrefix(parts[0], "HTTP/1.") {
		return nil, fmt.Errorf("websocket: bad status line %q", line)
	}
	status, err := strconv.Atoi(parts[1])
	if err != nil {
		return nil, fmt.Errorf("websocket: bad status line %q", line)
	}
	hdr, err := tp.ReadMIMEHeader()
	if err != nil {
		return nil, err
	}
	if status != 101 {
		body := ""
		if n, err := strconv.Atoi(hdr.Get("Content-Length")); err == nil && n > 0 && n <= 4096 {
			buf := make([]byte, n)
			if _, err := io.ReadFull(br, buf); err == nil {
				body = strings.TrimSpace(string(buf))
			}
		}
		return nil, &HandshakeError{Status: status, Body: body}
	}
	if !headerHas(hdr.Get("Upgrade"), "websocket") || !headerHas(hdr.Get("Connection"), "upgrade") {
		return nil, errors.New("websocket: the server didn't upgrade")
	}
	if hdr.Get("Sec-WebSocket-Accept") != acceptKey(key) {
		return nil, errors.New("websocket: wrong Sec-WebSocket-Accept")
	}
	if hdr.Get("Sec-WebSocket-Extensions") != "" {
		return nil, errors.New("websocket: the server chose an extension nobody asked for")
	}
	max := o.MaxMessage
	if max <= 0 {
		max = defaultMaxMessage
	}
	return &Conn{conn: conn, br: br, max: max}, nil
}

func headerHas(v, token string) bool {
	for _, p := range strings.Split(v, ",") {
		if strings.EqualFold(strings.TrimSpace(p), token) {
			return true
		}
	}
	return false
}

func acceptKey(key string) string {
	h := sha1.Sum([]byte(key + wsGUID))
	return base64.StdEncoding.EncodeToString(h[:])
}

// ReadMessage returns the next whole message and its type (Text or Binary).
// It answers pings and the peer's close on the way. When the connection ends
// the error is a *CloseError; after a protocol error the connection is
// closed with the matching code.
func (c *Conn) ReadMessage() (int, []byte, error) {
	var (
		msg    []byte
		msgOp  byte
		inFrag bool
	)
	for {
		fin, op, payload, err := c.readFrame()
		if err != nil {
			return 0, nil, c.fail(err)
		}
		switch op {
		case opPing:
			if err := c.writeFrame(opPong, payload); err != nil && !errors.Is(err, ErrClosed) {
				return 0, nil, c.fail(err)
			}
			continue
		case opPong:
			continue
		case opClose:
			return 0, nil, c.peerClose(payload)
		case opText, opBinary:
			if inFrag {
				return 0, nil, c.fail(&CloseError{CloseProtocolError, "new message inside a fragmented one"})
			}
			msgOp, msg = op, append(msg[:0], payload...)
			inFrag = !fin
		case opCont:
			if !inFrag {
				return 0, nil, c.fail(&CloseError{CloseProtocolError, "continuation without a message"})
			}
			if len(msg)+len(payload) > c.max {
				return 0, nil, c.fail(&CloseError{CloseTooBig, "message too big"})
			}
			msg = append(msg, payload...)
			inFrag = !fin
		default:
			return 0, nil, c.fail(&CloseError{CloseProtocolError, "unknown opcode"})
		}
		if inFrag {
			continue
		}
		if msgOp == opText && !utf8.Valid(msg) {
			return 0, nil, c.fail(&CloseError{CloseInvalidData, "text that isn't UTF-8"})
		}
		if msg == nil {
			msg = []byte{}
		}
		return int(msgOp), msg, nil
	}
}

func (c *Conn) readFrame() (fin bool, op byte, payload []byte, err error) {
	var h [2]byte
	if _, err = io.ReadFull(c.br, h[:]); err != nil {
		return
	}
	fin = h[0]&0x80 != 0
	if h[0]&0x70 != 0 {
		err = &CloseError{CloseProtocolError, "reserved bits set"}
		return
	}
	op = h[0] & 0x0f
	if h[1]&0x80 != 0 {
		err = &CloseError{CloseProtocolError, "a masked frame from the server"}
		return
	}
	n := uint64(h[1] & 0x7f)
	switch n {
	case 126:
		var b [2]byte
		if _, err = io.ReadFull(c.br, b[:]); err != nil {
			return
		}
		n = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if _, err = io.ReadFull(c.br, b[:]); err != nil {
			return
		}
		n = binary.BigEndian.Uint64(b[:])
	}
	if op >= opClose && (n > 125 || !fin) {
		err = &CloseError{CloseProtocolError, "bad control frame"}
		return
	}
	if n > uint64(c.max) {
		err = &CloseError{CloseTooBig, "message too big"}
		return
	}
	payload = make([]byte, n)
	_, err = io.ReadFull(c.br, payload)
	return
}

// fail turns a read error into the CloseError the caller sees, telling the
// peer why when it was our call to end it.
func (c *Conn) fail(err error) error {
	var ce *CloseError
	if errors.As(err, &ce) {
		c.Close(ce.Code, ce.Text)
		return ce
	}
	c.shut()
	return &CloseError{Code: CloseAbnormal, Text: err.Error()}
}

func (c *Conn) peerClose(payload []byte) error {
	code, text := CloseNoStatus, ""
	if len(payload) >= 2 {
		code = int(binary.BigEndian.Uint16(payload))
		text = string(payload[2:])
	}
	// Echo the code back (RFC 6455 §5.5.1), then hang up.
	echo := code
	if code == CloseNoStatus {
		echo = 0
	}
	c.Close(echo, "")
	return &CloseError{Code: code, Text: text}
}

// WriteText sends one text message.
func (c *Conn) WriteText(p []byte) error { return c.writeFrame(opText, p) }

// WriteBinary sends one binary message.
func (c *Conn) WriteBinary(p []byte) error { return c.writeFrame(opBinary, p) }

// Ping sends a ping; the pong is absorbed by ReadMessage.
func (c *Conn) Ping(p []byte) error {
	if len(p) > 125 {
		return errors.New("websocket: ping payload over 125 bytes")
	}
	return c.writeFrame(opPing, p)
}

func (c *Conn) writeFrame(op byte, payload []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if c.closeSent {
		return ErrClosed
	}
	if op == opClose {
		c.closeSent = true
	}
	n := len(payload)
	head := make([]byte, 0, 14+n)
	head = append(head, 0x80|op)
	switch {
	case n < 126:
		head = append(head, 0x80|byte(n))
	case n <= 0xffff:
		head = append(head, 0x80|126, byte(n>>8), byte(n))
	default:
		head = append(head, 0x80|127)
		head = binary.BigEndian.AppendUint64(head, uint64(n))
	}
	var mask [4]byte
	if _, err := rand.Read(mask[:]); err != nil {
		return err
	}
	head = append(head, mask[:]...)
	start := len(head)
	head = append(head, payload...)
	for i := range payload {
		head[start+i] ^= mask[i&3]
	}
	c.conn.SetWriteDeadline(time.Now().Add(writeWait))
	_, err := c.conn.Write(head)
	return err
}

// Close sends a close frame with code (0: none) and hangs up. It is safe to
// call more than once and from any goroutine; ReadMessage then returns.
func (c *Conn) Close(code int, reason string) error {
	var payload []byte
	if code > 0 {
		if len(reason) > 123 {
			reason = reason[:123]
		}
		payload = binary.BigEndian.AppendUint16(nil, uint16(code))
		payload = append(payload, reason...)
	}
	err := c.writeFrame(opClose, payload)
	if errors.Is(err, ErrClosed) {
		err = nil
	}
	c.shut()
	return err
}

func (c *Conn) shut() {
	c.closedOnce.Do(func() {
		c.wmu.Lock()
		c.closeSent = true
		c.wmu.Unlock()
		c.conn.Close()
	})
}

// LocalAddr and RemoteAddr are the TCP endpoints.
func (c *Conn) LocalAddr() net.Addr  { return c.conn.LocalAddr() }
func (c *Conn) RemoteAddr() net.Addr { return c.conn.RemoteAddr() }
