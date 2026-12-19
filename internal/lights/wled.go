package lights

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// wled drives a WLED controller through its JSON API.
//
// Confident (WLED's JSON API docs): POST /json/state with on, bri (0-255),
// tt (a one-off transition in 100 ms steps) and seg[] entries with id, col
// [[r,g,b]] and fx 0 (Solid); GET /json/state and /json/info (name, ver);
// discovery as _wled._tcp over mDNS.
// Best-effort: restore posts back the whole state read at takeover. WLED takes
// its own state output and ignores the read-only keys as far as we know, so
// on/bri/segment colors/effects come back, but a running playlist or preset
// cycle isn't restarted. Rate: 10 frames/s with a 100 ms glide, kinder to an
// ESP8266 than the API's ceiling.
type wled struct {
	base  string
	c     *http.Client
	saved map[string]json.RawMessage
	segs  []int
}

func newWLED(cfg Config) *wled {
	return &wled{base: "http://" + hostPort(cfg.Host, cfg.Port, 80), c: newHTTPClient(setTimeout)}
}

func (w *wled) Interval() time.Duration { return 100 * time.Millisecond }

func (w *wled) Probe(ctx context.Context) error {
	var info struct {
		Name string `json:"name"`
		Ver  string `json:"ver"`
	}
	if err := doJSON(ctx, w.c, "GET", w.base+"/json/info", nil, nil, &info); err != nil {
		return wledErr(err)
	}
	if info.Ver == "" {
		return errors.New("this doesn't look like a WLED device")
	}
	return nil
}

func wledErr(err error) error {
	if s := httpStatus(err); s == 404 {
		return errors.New("this doesn't look like a WLED device (no JSON API)")
	} else if s != 0 {
		return errors.New("WLED " + err.Error())
	}
	return errors.New("WLED " + err.Error())
}

func (w *wled) Capture(ctx context.Context) error {
	var st map[string]json.RawMessage
	if err := doJSON(ctx, w.c, "GET", w.base+"/json/state", nil, nil, &st); err != nil {
		return wledErr(err)
	}
	var segs []struct {
		ID int `json:"id"`
	}
	_ = json.Unmarshal(st["seg"], &segs)
	w.segs = w.segs[:0]
	for _, s := range segs {
		w.segs = append(w.segs, s.ID)
	}
	if len(w.segs) == 0 {
		w.segs = []int{0}
	}
	w.saved = st
	return nil
}

func (w *wled) Set(ctx context.Context, f Frame) error {
	r, g, b, level := f.C.Split()
	bri := int(level*255 + 0.5)
	type seg struct {
		ID  int        `json:"id"`
		Col [][3]uint8 `json:"col"`
		FX  int        `json:"fx"`
	}
	body := struct {
		On  bool  `json:"on"`
		Bri int   `json:"bri"`
		TT  int   `json:"tt"`
		Seg []seg `json:"seg"`
	}{On: bri > 0, Bri: max(bri, 1), TT: int(f.Transition / (100 * time.Millisecond))}
	segs := w.segs
	if len(segs) == 0 {
		segs = []int{0}
	}
	for _, id := range segs {
		body.Seg = append(body.Seg, seg{ID: id, Col: [][3]uint8{{r, g, b}}})
	}
	if err := doJSON(ctx, w.c, "POST", w.base+"/json/state", nil, body, nil); err != nil {
		return wledErr(err)
	}
	return nil
}

func (w *wled) Restore(ctx context.Context) error {
	if w.saved == nil {
		return nil
	}
	st := w.saved
	st["tt"] = json.RawMessage("7")
	delete(st, "transition") // keep the player's own default transition untouched
	err := doJSON(ctx, w.c, "POST", w.base+"/json/state", nil, st, nil)
	w.saved = nil
	if err != nil {
		return wledErr(err)
	}
	return nil
}

func (w *wled) Close() { closeIdle(w.c) }

// wledName asks a WLED device for its name, for discovery.
func wledName(ctx context.Context, c *http.Client, hostport string) (string, bool) {
	var info struct {
		Name string `json:"name"`
		Ver  string `json:"ver"`
	}
	if err := doJSON(ctx, c, "GET", "http://"+hostport+"/json/info", nil, nil, &info); err != nil || info.Ver == "" {
		return "", false
	}
	return info.Name, true
}
