package lights

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

// openrgb drives every device OpenRGB knows through its SDK server (TCP 6742,
// "SDK Server" started in OpenRGB).
//
// Confident (OpenRGB's SDK protocol docs): the 16-byte header "ORGB", device
// index, packet id and size, little-endian; SET_CLIENT_NAME (50),
// REQUEST_PROTOCOL_VERSION (40), REQUEST_CONTROLLER_COUNT (0),
// REQUEST_CONTROLLER_DATA (1), RGBCONTROLLER_UPDATELEDS (1050),
// SETCUSTOMMODE (1100), UPDATEMODE (1101); the controller data layout of
// protocol versions 0 and 1, which is all we ask for: we offer version 1 and
// treat a server that doesn't answer the version request within a second as
// version 0, so newer layouts (brightness, segments) never reach the parser.
// Best-effort: restore sends back each controller's original mode (the bytes
// the server described it with) and, for per-LED modes, its original colors;
// OpenRGB has no "release". A profile the player loaded isn't reloaded.
// Tested against our own reading of the format, not a real OpenRGB.
type openrgb struct {
	addr   string
	conn   net.Conn
	br     *bufio.Reader
	ver    uint32
	ctrls  []orgbCtrl
	custom bool
}

type orgbCtrl struct {
	idx       uint32
	name      string
	leds      int
	colors    []byte // RGBA per LED, as read at takeover
	active    int32
	modes     [][]byte
	colorMode []uint32
}

const (
	orgbCount       = 0
	orgbData        = 1
	orgbProto       = 40
	orgbName        = 50
	orgbUpdateLEDs  = 1050
	orgbCustomMode  = 1100
	orgbUpdateMode  = 1101
	orgbClientVer   = 1
	orgbPerLEDColor = 1 // MODE_COLORS_PER_LED
)

var errOpenRGBDown = errors.New("OpenRGB isn't answering; start its SDK Server (SDK Server tab, Start Server)")

func newOpenRGB(cfg Config) *openrgb {
	return &openrgb{addr: hostPort(cfg.Host, cfg.Port, 6742)}
}

func (o *openrgb) Interval() time.Duration { return 50 * time.Millisecond }

func orgbWrite(w io.Writer, dev, id uint32, data []byte) error {
	b := make([]byte, 16, 16+len(data))
	copy(b, "ORGB")
	binary.LittleEndian.PutUint32(b[4:], dev)
	binary.LittleEndian.PutUint32(b[8:], id)
	binary.LittleEndian.PutUint32(b[12:], uint32(len(data)))
	_, err := w.Write(append(b, data...))
	return err
}

func orgbRead(r *bufio.Reader) (dev, id uint32, data []byte, err error) {
	var h [16]byte
	if _, err = io.ReadFull(r, h[:]); err != nil {
		return
	}
	if string(h[:4]) != "ORGB" {
		return 0, 0, nil, errors.New("OpenRGB sent something that isn't its protocol")
	}
	dev, id = binary.LittleEndian.Uint32(h[4:]), binary.LittleEndian.Uint32(h[8:])
	n := binary.LittleEndian.Uint32(h[12:])
	if n > 16<<20 {
		return 0, 0, nil, errors.New("OpenRGB sent an oversized packet")
	}
	data = make([]byte, n)
	_, err = io.ReadFull(r, data)
	return
}

// expect reads until packet id (for device dev) arrives, skipping others such
// as DEVICE_LIST_UPDATED notices.
func orgbExpect(r *bufio.Reader, id, dev uint32) ([]byte, error) {
	for i := 0; i < 32; i++ {
		d, got, data, err := orgbRead(r)
		if err != nil {
			return nil, err
		}
		if got == id && d == dev {
			return data, nil
		}
	}
	return nil, errors.New("OpenRGB didn't answer the question asked")
}

func u32(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }

// dial opens a session, names it and agrees on a protocol version.
func (o *openrgb) dial(ctx context.Context) (net.Conn, *bufio.Reader, uint32, error) {
	d := net.Dialer{Timeout: 2 * time.Second}
	c, err := d.DialContext(ctx, "tcp", o.addr)
	if err != nil {
		return nil, nil, 0, errOpenRGBDown
	}
	deadline := time.Now().Add(setTimeout)
	if dl, ok := ctx.Deadline(); ok {
		deadline = dl
	}
	_ = c.SetDeadline(deadline)
	br := bufio.NewReader(c)
	if err := orgbWrite(c, 0, orgbName, append([]byte("SpoolUp"), 0)); err != nil {
		c.Close()
		return nil, nil, 0, errOpenRGBDown
	}
	if err := orgbWrite(c, 0, orgbProto, u32(orgbClientVer)); err != nil {
		c.Close()
		return nil, nil, 0, errOpenRGBDown
	}
	// Version 0 servers ignore the question, so silence means 0.
	ver := uint32(0)
	_ = c.SetReadDeadline(time.Now().Add(time.Second))
	if data, err := orgbExpect(br, orgbProto, 0); err == nil && len(data) >= 4 {
		ver = min(binary.LittleEndian.Uint32(data), orgbClientVer)
	} else if err != nil && !isTimeout(err) {
		c.Close()
		return nil, nil, 0, errOpenRGBDown
	}
	_ = c.SetDeadline(deadline)
	return c, br, ver, nil
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func (o *openrgb) count(c net.Conn, br *bufio.Reader) (uint32, error) {
	if err := orgbWrite(c, 0, orgbCount, nil); err != nil {
		return 0, errOpenRGBDown
	}
	data, err := orgbExpect(br, orgbCount, 0)
	if err != nil || len(data) < 4 {
		return 0, errOpenRGBDown
	}
	return binary.LittleEndian.Uint32(data), nil
}

func (o *openrgb) Probe(ctx context.Context) error {
	c, br, _, err := o.dial(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	n, err := o.count(c, br)
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("OpenRGB is running but found no devices")
	}
	return nil
}

// Capture connects, reads every controller (its LED count, mode and colors).
func (o *openrgb) Capture(ctx context.Context) error {
	o.Close()
	c, br, ver, err := o.dial(ctx)
	if err != nil {
		return err
	}
	n, err := o.count(c, br)
	if err != nil {
		c.Close()
		return err
	}
	var ctrls []orgbCtrl
	for i := uint32(0); i < min(n, 256); i++ {
		var req []byte
		if ver > 0 {
			req = u32(ver)
		}
		if err := orgbWrite(c, i, orgbData, req); err != nil {
			c.Close()
			return errOpenRGBDown
		}
		data, err := orgbExpect(br, orgbData, i)
		if err != nil {
			c.Close()
			return errOpenRGBDown
		}
		ctrl, err := parseOrgbController(data, ver)
		if err != nil {
			c.Close()
			return fmt.Errorf("OpenRGB described device %d in a way SpoolUp can't read: %v", i, err)
		}
		ctrl.idx = i
		ctrls = append(ctrls, ctrl)
	}
	o.conn, o.br, o.ver, o.ctrls, o.custom = c, br, ver, ctrls, false
	_ = c.SetDeadline(time.Time{})
	return nil
}

type orgbReader struct {
	b   []byte
	off int
	bad bool
}

func (r *orgbReader) take(n int) []byte {
	if r.bad || n < 0 || r.off+n > len(r.b) {
		r.bad = true
		return nil
	}
	s := r.b[r.off : r.off+n]
	r.off += n
	return s
}

func (r *orgbReader) u16() int {
	b := r.take(2)
	if b == nil {
		return 0
	}
	return int(binary.LittleEndian.Uint16(b))
}

func (r *orgbReader) u32() uint32 {
	b := r.take(4)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}

func (r *orgbReader) str() string {
	n := r.u16()
	b := r.take(n)
	if len(b) > 0 && b[len(b)-1] == 0 {
		b = b[:len(b)-1]
	}
	return string(b)
}

// parseOrgbController reads a controller data block of protocol 0 or 1.
func parseOrgbController(b []byte, ver uint32) (orgbCtrl, error) {
	r := &orgbReader{b: b}
	var c orgbCtrl
	r.u32() // data size
	r.u32() // device type
	c.name = r.str()
	if ver >= 1 {
		r.str() // vendor
	}
	for i := 0; i < 4; i++ {
		r.str() // description, version, serial, location
	}
	nModes := r.u16()
	c.active = int32(r.u32())
	for i := 0; i < nModes && !r.bad; i++ {
		start := r.off
		r.str()
		r.take(4 * 8) // value, flags, speed min/max, colors min/max, speed, direction
		cm := r.u32() // color mode
		r.take(4 * r.u16())
		if r.bad {
			break
		}
		c.modes = append(c.modes, append([]byte(nil), b[start:r.off]...))
		c.colorMode = append(c.colorMode, cm)
	}
	nZones := r.u16()
	for i := 0; i < nZones && !r.bad; i++ {
		r.str()
		r.take(4 * 4) // type, leds min/max/count
		r.take(r.u16())
	}
	nLEDs := r.u16()
	for i := 0; i < nLEDs && !r.bad; i++ {
		r.str()
		r.u32()
	}
	nColors := r.u16()
	c.colors = append([]byte(nil), r.take(4*nColors)...)
	if r.bad {
		return c, errors.New("the description ended early")
	}
	c.leds = nColors
	if c.active < 0 || int(c.active) >= len(c.modes) {
		c.active = -1
	}
	return c, nil
}

func orgbLEDs(colors []byte) []byte {
	n := len(colors) / 4
	b := binary.LittleEndian.AppendUint32(nil, uint32(4+2+len(colors)))
	b = binary.LittleEndian.AppendUint16(b, uint16(n))
	return append(b, colors...)
}

func (o *openrgb) Set(ctx context.Context, f Frame) error {
	if o.conn == nil {
		if err := o.Capture(ctx); err != nil {
			return err
		}
	}
	deadline := time.Now().Add(setTimeout)
	if dl, ok := ctx.Deadline(); ok {
		deadline = dl
	}
	_ = o.conn.SetWriteDeadline(deadline)
	r, g, b := f.C.RGB8()
	for _, c := range o.ctrls {
		if c.leds == 0 {
			continue
		}
		if !o.custom {
			// Direct mode, or the LEDs would ignore us.
			if err := orgbWrite(o.conn, c.idx, orgbCustomMode, nil); err != nil {
				return o.lost()
			}
		}
		colors := make([]byte, 4*c.leds)
		for i := 0; i < c.leds; i++ {
			colors[4*i], colors[4*i+1], colors[4*i+2] = r, g, b
		}
		if err := orgbWrite(o.conn, c.idx, orgbUpdateLEDs, orgbLEDs(colors)); err != nil {
			return o.lost()
		}
	}
	o.custom = true
	return nil
}

func (o *openrgb) lost() error {
	o.Close()
	return errors.New("OpenRGB closed the connection")
}

func (o *openrgb) Restore(ctx context.Context) error {
	if o.conn == nil {
		return nil
	}
	defer o.Close()
	if !o.custom {
		return nil // nothing was changed
	}
	deadline := time.Now().Add(restoreTimeout)
	if dl, ok := ctx.Deadline(); ok {
		deadline = dl
	}
	_ = o.conn.SetWriteDeadline(deadline)
	for _, c := range o.ctrls {
		if c.active >= 0 {
			m := c.modes[c.active]
			data := binary.LittleEndian.AppendUint32(nil, uint32(4+4+len(m)))
			data = binary.LittleEndian.AppendUint32(data, uint32(c.active))
			data = append(data, m...)
			if err := orgbWrite(o.conn, c.idx, orgbUpdateMode, data); err != nil {
				return errors.New("OpenRGB closed the connection")
			}
			if c.colorMode[c.active] != orgbPerLEDColor {
				continue
			}
		}
		if len(c.colors) > 0 {
			if err := orgbWrite(o.conn, c.idx, orgbUpdateLEDs, orgbLEDs(c.colors)); err != nil {
				return errors.New("OpenRGB closed the connection")
			}
		}
	}
	return nil
}

func (o *openrgb) Close() {
	if o.conn != nil {
		o.conn.Close()
		o.conn, o.br = nil, nil
	}
}
