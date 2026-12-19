package lights

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Frame is one color for an output. Transition is how long the device may take
// to get there: slow outputs are sent a step of an animation and asked to glide
// over the gap to the next.
type Frame struct {
	C          Color
	Transition time.Duration
}

// driver speaks one device's protocol. Its methods are only ever called from
// the output's own goroutine, one at a time, so drivers keep state without
// locks. Every call honors ctx.
type driver interface {
	// Interval is the shortest time between Set calls the device is happy with.
	Interval() time.Duration
	// Probe checks the device answers, for Status.
	Probe(ctx context.Context) error
	// Capture remembers the device's state before SpoolUp first changes it.
	Capture(ctx context.Context) error
	Set(ctx context.Context, f Frame) error
	// Restore puts back what Capture saw, or releases control where the
	// protocol has no "put back".
	Restore(ctx context.Context) error
	Close()
}

// signalSink is a driver that wants the game's signal instead of colors (the
// Home Assistant webhook).
type signalSink interface {
	SendSignal(ctx context.Context, sig Signal) error
}

// refresher is a driver that must hear from us now and then even when the
// color holds (Chroma drops a quiet session).
type refresher interface {
	RefreshEvery() time.Duration
}

// entityLister is a driver whose output covers chosen parts of the device.
type entityLister interface {
	Entities(ctx context.Context) ([]Entity, error)
}

// Entity is something an output can drive: a Hue room or light, a Home
// Assistant light, a Razer device class. Its ID goes into Config.Entities.
type Entity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// Kinds are the outputs SpoolUp can drive.
var Kinds = []string{"wled", "hue", "govee", "chroma", "openrgb", "homeassistant"}

func newDriver(cfg Config, env *env) (driver, error) {
	switch cfg.Kind {
	case "wled":
		return newWLED(cfg), nil
	case "hue":
		return newHue(cfg, env.huePace), nil
	case "govee":
		return newGovee(cfg)
	case "chroma":
		return newChroma(cfg), nil
	case "openrgb":
		return newOpenRGB(cfg), nil
	case "homeassistant":
		if isWebhook(cfg.URL) {
			return newHAWebhook(cfg), nil
		}
		return newHA(cfg), nil
	}
	return nil, fmt.Errorf("unknown light kind %q", cfg.Kind)
}

// env is what drivers share across outputs.
type env struct {
	huePace *pacer // Hue's command budget is the bridge's, not one output's
}

// pacer spaces calls at least gap apart, across every goroutine that shares it.
type pacer struct {
	mu   sync.Mutex
	gap  time.Duration
	next time.Time
}

func (p *pacer) wait(ctx context.Context) error {
	p.mu.Lock()
	now := time.Now()
	at := p.next
	if at.Before(now) {
		at = now
	}
	p.next = at.Add(p.gap)
	p.mu.Unlock()
	if d := time.Until(at); d > 0 {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
			return errTimeout
		}
	}
	return nil
}

var (
	errTimeout = errors.New("didn't answer in time")
	errRefused = errors.New("refused the connection; is it on and running?")
)

// httpError is a reply outside 2xx. Its text is only the status: bodies can
// echo request headers, and those carry tokens.
type httpError struct {
	Status int
	Body   []byte
}

func (e *httpError) Error() string { return "answered HTTP " + strconv.Itoa(e.Status) }

func httpStatus(err error) int {
	var he *httpError
	if errors.As(err, &he) {
		return he.Status
	}
	return 0
}

// doJSON sends in (if any) as JSON and decodes the reply into out (if any).
func doJSON(ctx context.Context, c *http.Client, method, u string, hdr map[string]string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return errors.New("the address isn't valid")
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		return netErr(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return netErr(err)
	}
	if resp.StatusCode/100 != 2 {
		return &httpError{Status: resp.StatusCode, Body: data}
	}
	if out != nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return errors.New("sent a reply SpoolUp doesn't understand")
		}
	}
	return nil
}

// netErr turns a transport error into a short sentence. It drops *url.Error's
// URL on purpose: a webhook's URL is its secret.
func netErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	var ne net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled),
		errors.As(err, &ne) && ne.Timeout():
		return errTimeout
	case errors.Is(err, syscall.ECONNREFUSED), strings.Contains(err.Error(), "refused"):
		return errRefused
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return errors.New("address not found on the network")
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Err != nil {
		return fmt.Errorf("network error: %v", op.Err)
	}
	return fmt.Errorf("network error: %v", err)
}

// hostPort joins a host the player typed (maybe with its own port) and a port.
func hostPort(host string, port, def int) string {
	host = strings.TrimSpace(host)
	host = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(host, "http://"), "https://"), "/")
	if h, p, err := net.SplitHostPort(host); err == nil {
		if port == 0 {
			if n, err := strconv.Atoi(p); err == nil {
				port = n
			}
		}
		host = h
	}
	if port == 0 {
		port = def
	}
	return net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(port))
}

func newHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:               nil, // LAN devices; a system proxy would only get in the way
			DialContext:         (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
			MaxIdleConnsPerHost: 2,
			IdleConnTimeout:     30 * time.Second,
		},
	}
}

func closeIdle(c *http.Client) {
	if c != nil {
		c.CloseIdleConnections()
	}
}
