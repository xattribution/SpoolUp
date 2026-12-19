package lights

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// chroma drives Razer devices through the Chroma SDK's REST server, which
// Razer Synapse runs on this PC.
//
// Confident (Razer's Chroma REST docs): POST /razer/chromasdk with the app's
// title, author, supported devices and category returns a sessionid and a
// session uri; PUT {uri}/{keyboard,mouse,mousepad,headset,chromalink} with
// {"effect":"CHROMA_STATIC","param":{"color":BGR}}; PUT {uri}/heartbeat at
// least every 15 s; DELETE {uri} ends the session and Synapse takes the
// devices back, which is our restore.
// Best-effort: Synapse is known to ignore effects for a second or so after a
// session starts; the color is resent every 2 s (which also keeps the
// heartbeat going), so it shows by then. Static color only, no per-key
// effects. Not tried against Synapse 4.
type chroma struct {
	base     string
	c        *http.Client
	uri      string
	devices  []string
	lastBeat time.Time
}

var chromaDevices = []string{"keyboard", "mouse", "mousepad", "headset", "chromalink"}

var errChromaDown = errors.New("Razer Synapse's Chroma SDK isn't answering; is Synapse running with Chroma Connect on?")

func newChroma(cfg Config) *chroma {
	ch := &chroma{
		base: "http://" + hostPort(cfg.Host, cfg.Port, 54235) + "/razer/chromasdk",
		c:    newHTTPClient(setTimeout),
	}
	for _, e := range cfg.Entities {
		for _, d := range chromaDevices {
			if strings.EqualFold(e, d) {
				ch.devices = append(ch.devices, d)
			}
		}
	}
	if len(ch.devices) == 0 {
		ch.devices = chromaDevices
	}
	return ch
}

func (ch *chroma) Interval() time.Duration     { return 50 * time.Millisecond }
func (ch *chroma) RefreshEvery() time.Duration { return 2 * time.Second }

func (ch *chroma) Probe(ctx context.Context) error {
	var v struct {
		Version string `json:"version"`
		Core    string `json:"core"`
	}
	if err := doJSON(ctx, ch.c, "GET", ch.base, nil, nil, &v); err != nil {
		return errChromaDown
	}
	if v.Version == "" && v.Core == "" {
		return errors.New("something other than Razer's Chroma SDK is on its port")
	}
	return nil
}

func (ch *chroma) Capture(ctx context.Context) error { return ch.open(ctx) }

func (ch *chroma) open(ctx context.Context) error {
	app := map[string]any{
		"title":            "SpoolUp",
		"description":      "Star Citizen control deck: lights follow the game",
		"author":           map[string]string{"name": "SpoolUp", "contact": "https://github.com/xattribution/SpoolUp"},
		"device_supported": ch.devices,
		"category":         "application",
	}
	var out struct {
		SessionID int    `json:"sessionid"`
		URI       string `json:"uri"`
		Result    *int   `json:"result"`
	}
	if err := doJSON(ctx, ch.c, "POST", ch.base, nil, app, &out); err != nil {
		return errChromaDown
	}
	if out.URI == "" {
		return errors.New("Razer Chroma wouldn't start a session for SpoolUp")
	}
	// The session lives on another local port; never follow it off this PC.
	u, err := url.Parse(out.URI)
	if err != nil || !isLoopbackHost(u.Hostname()) {
		return errors.New("Razer Chroma gave a session address that isn't on this PC")
	}
	ch.uri = strings.TrimRight(out.URI, "/")
	ch.lastBeat = time.Now()
	return nil
}

func isLoopbackHost(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func (ch *chroma) Set(ctx context.Context, f Frame) error {
	if ch.uri == "" {
		if err := ch.open(ctx); err != nil {
			return err
		}
	}
	r, g, b := f.C.RGB8()
	bgr := int(b)<<16 | int(g)<<8 | int(r) // Chroma's color order
	for _, d := range ch.devices {
		var res struct {
			Result int `json:"result"`
		}
		body := map[string]any{"effect": "CHROMA_STATIC", "param": map[string]int{"color": bgr}}
		if err := doJSON(ctx, ch.c, "PUT", ch.uri+"/"+d, nil, body, &res); err != nil {
			ch.uri = "" // the session may have expired; start a new one next time
			return errors.New("Razer Chroma " + err.Error())
		}
		// 1167 and 4319: no such device plugged in, which is fine.
		if res.Result != 0 && res.Result != 1167 && res.Result != 4319 {
			return errors.New("Razer Chroma refused the color for the " + d)
		}
	}
	if time.Since(ch.lastBeat) >= 10*time.Second {
		if err := doJSON(ctx, ch.c, "PUT", ch.uri+"/heartbeat", nil, nil, nil); err != nil {
			ch.uri = ""
			return errors.New("Razer Chroma " + err.Error())
		}
		ch.lastBeat = time.Now()
	}
	return nil
}

func (ch *chroma) Restore(ctx context.Context) error {
	if ch.uri == "" {
		return nil
	}
	err := doJSON(ctx, ch.c, "DELETE", ch.uri, nil, nil, nil)
	ch.uri = ""
	if err != nil {
		return errors.New("Razer Chroma " + err.Error())
	}
	return nil
}

func (ch *chroma) Close() { closeIdle(ch.c) }

func (ch *chroma) Entities(context.Context) ([]Entity, error) {
	names := map[string]string{"keyboard": "Keyboard", "mouse": "Mouse", "mousepad": "Mouse pad", "headset": "Headset", "chromalink": "Chroma Link"}
	out := make([]Entity, 0, len(chromaDevices))
	for _, d := range chromaDevices {
		out = append(out, Entity{ID: d, Name: names[d], Kind: "device"})
	}
	return out, nil
}
