package lights

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// govee drives a Govee light through its LAN API (UDP, no account, no cloud).
//
// Confident (Govee's "LAN API" guide): the scan request to multicast
// 239.255.255.250:4001 with replies to port 4002; control on device:4003 with
// {"msg":{"cmd":...,"data":...}} for turn (value 0/1), brightness (1-100),
// colorwc (color r/g/b plus colorTemInKelvin, 0 for a color), and devStatus,
// answered to port 4002. LAN Control must be switched on per device in the
// Govee app.
// Best-effort: UDP gives no acknowledgment, so a lost packet goes unnoticed
// until the next frame; Probe and Capture rely on devStatus being answered.
// Port 4002 is fixed by the protocol, so another app holding it (the Govee
// desktop app, Home Assistant on this PC) blocks status and discovery.
// Rate: one frame per 400 ms, sending only the parts that changed, so a
// frame is at most two packets and the device sees about 5 a second.
type govee struct {
	addr  *net.UDPAddr
	host  string
	conn  *net.UDPConn
	saved *goveeStatus

	lastOn  int // -1 unknown
	lastBri int
	lastRGB [3]uint8
	sentRGB bool
}

// Ports and addresses of the protocol; tests point them at loopback.
var (
	goveeReplyPort = 4002
	goveeScanAddr  = "239.255.255.250:4001"
	goveeListenIP  net.IP     // nil: every interface
	goveeListenMu  sync.Mutex // one listener on the reply port at a time
)

type goveeStatus struct {
	OnOff      int `json:"onOff"`
	Brightness int `json:"brightness"`
	Color      struct {
		R int `json:"r"`
		G int `json:"g"`
		B int `json:"b"`
	} `json:"color"`
	ColorTemInKelvin int `json:"colorTemInKelvin"`
}

func newGovee(cfg Config) (*govee, error) {
	return &govee{host: hostPort(cfg.Host, cfg.Port, 4003), lastOn: -1}, nil
}

func (v *govee) Interval() time.Duration { return 400 * time.Millisecond }

func (v *govee) dial() error {
	if v.conn != nil {
		return nil
	}
	a, err := net.ResolveUDPAddr("udp4", v.host)
	if err != nil {
		return errors.New("Govee light: address not found on the network")
	}
	c, err := net.DialUDP("udp4", nil, a)
	if err != nil {
		return errors.New("Govee light: " + netErr(err).Error())
	}
	v.addr, v.conn = a, c
	return nil
}

func (v *govee) send(cmd string, data any) error {
	if err := v.dial(); err != nil {
		return err
	}
	b, _ := json.Marshal(map[string]any{"msg": map[string]any{"cmd": cmd, "data": data}})
	_ = v.conn.SetWriteDeadline(time.Now().Add(time.Second))
	if _, err := v.conn.Write(b); err != nil {
		v.conn.Close()
		v.conn = nil
		return errors.New("Govee light: " + netErr(err).Error())
	}
	return nil
}

// status asks devStatus and waits for the answer on the reply port.
func (v *govee) status(ctx context.Context) (*goveeStatus, error) {
	if err := v.dial(); err != nil {
		return nil, err
	}
	goveeListenMu.Lock()
	defer goveeListenMu.Unlock()
	l, err := net.ListenUDP("udp4", &net.UDPAddr{IP: goveeListenIP, Port: goveeReplyPort})
	if err != nil {
		return nil, errors.New("UDP port " + strconv.Itoa(goveeReplyPort) + " is in use by another app (the Govee app?), so Govee lights can't answer SpoolUp")
	}
	defer l.Close()
	if err := v.send("devStatus", map[string]any{}); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = l.SetReadDeadline(deadline)
	buf := make([]byte, 2048)
	for {
		n, from, err := l.ReadFromUDP(buf)
		if err != nil {
			return nil, errors.New("the Govee light didn't answer; turn on LAN Control for it in the Govee app")
		}
		if !from.IP.Equal(v.addr.IP) && !v.addr.IP.IsLoopback() {
			continue
		}
		var msg struct {
			Msg struct {
				Cmd  string      `json:"cmd"`
				Data goveeStatus `json:"data"`
			} `json:"msg"`
		}
		if json.Unmarshal(buf[:n], &msg) == nil && msg.Msg.Cmd == "devStatus" {
			return &msg.Msg.Data, nil
		}
	}
}

func (v *govee) Probe(ctx context.Context) error {
	_, err := v.status(ctx)
	return err
}

func (v *govee) Capture(ctx context.Context) error {
	st, err := v.status(ctx)
	if err != nil {
		return err
	}
	v.saved = st
	v.lastOn, v.lastBri, v.sentRGB = st.OnOff, st.Brightness, false
	return nil
}

func (v *govee) Set(ctx context.Context, f Frame) error {
	r, g, b, level := f.C.Split()
	if level < 0.004 {
		if v.lastOn != 0 {
			if err := v.send("turn", map[string]int{"value": 0}); err != nil {
				return err
			}
			v.lastOn = 0
		}
		return nil
	}
	if v.lastOn != 1 {
		if err := v.send("turn", map[string]int{"value": 1}); err != nil {
			return err
		}
		v.lastOn = 1
	}
	bri := max(1, min(100, int(level*100+0.5)))
	if bri != v.lastBri {
		if err := v.send("brightness", map[string]int{"value": bri}); err != nil {
			return err
		}
		v.lastBri = bri
	}
	rgb := [3]uint8{r, g, b}
	if !v.sentRGB || rgb != v.lastRGB {
		if err := v.send("colorwc", map[string]any{
			"color": map[string]uint8{"r": r, "g": g, "b": b}, "colorTemInKelvin": 0,
		}); err != nil {
			return err
		}
		v.lastRGB, v.sentRGB = rgb, true
	}
	return nil
}

func (v *govee) Restore(ctx context.Context) error {
	st := v.saved
	v.saved, v.sentRGB, v.lastOn = nil, false, -1
	if st == nil {
		return nil
	}
	if st.OnOff == 0 {
		return v.send("turn", map[string]int{"value": 0})
	}
	if err := v.send("colorwc", map[string]any{
		"color":            map[string]int{"r": st.Color.R, "g": st.Color.G, "b": st.Color.B},
		"colorTemInKelvin": st.ColorTemInKelvin,
	}); err != nil {
		return err
	}
	if st.Brightness > 0 {
		if err := v.send("brightness", map[string]int{"value": st.Brightness}); err != nil {
			return err
		}
	}
	return v.send("turn", map[string]int{"value": 1})
}

func (v *govee) Close() {
	if v.conn != nil {
		v.conn.Close()
		v.conn = nil
	}
}

// goveeScan multicasts the LAN API's scan and collects the answers.
func goveeScan(ctx context.Context, wait time.Duration) ([]Found, error) {
	goveeListenMu.Lock()
	defer goveeListenMu.Unlock()
	l, err := net.ListenUDP("udp4", &net.UDPAddr{IP: goveeListenIP, Port: goveeReplyPort})
	if err != nil {
		return nil, errors.New("UDP port " + strconv.Itoa(goveeReplyPort) + " is in use by another app, so Govee lights can't be found")
	}
	defer l.Close()
	dst, err := net.ResolveUDPAddr("udp4", goveeScanAddr)
	if err != nil {
		return nil, err
	}
	msg := []byte(`{"msg":{"cmd":"scan","data":{"account_topic":"reserve"}}}`)
	// Out of every interface, so a PC with Wi-Fi and Ethernet asks both.
	sent := false
	for _, ip := range multicastIPs() {
		_ = setMulticastInterface(l, ip)
		if _, err := l.WriteToUDP(msg, dst); err == nil {
			sent = true
		}
	}
	if !sent {
		if _, err := l.WriteToUDP(msg, dst); err != nil {
			return nil, netErr(err)
		}
	}
	deadline := time.Now().Add(wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = l.SetReadDeadline(deadline)
	var out []Found
	seen := map[string]bool{} // asked on every interface, a light may answer each
	buf := make([]byte, 2048)
	for {
		n, from, err := l.ReadFromUDP(buf)
		if err != nil {
			return out, nil
		}
		var m struct {
			Msg struct {
				Cmd  string `json:"cmd"`
				Data struct {
					IP     string `json:"ip"`
					Device string `json:"device"`
					SKU    string `json:"sku"`
				} `json:"data"`
			} `json:"msg"`
		}
		if json.Unmarshal(buf[:n], &m) != nil || m.Msg.Cmd != "scan" {
			continue
		}
		ip := m.Msg.Data.IP
		if net.ParseIP(ip) == nil {
			ip = from.IP.String()
		}
		if seen[ip] {
			continue
		}
		seen[ip] = true
		name := strings.TrimSpace("Govee " + m.Msg.Data.SKU)
		out = append(out, Found{Kind: "govee", Name: name, Host: ip})
	}
}
