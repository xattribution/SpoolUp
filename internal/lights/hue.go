package lights

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// hue drives Philips Hue lights through the bridge's local CLIP v2 API.
//
// Confident (Hue developer docs): pairing with POST /api {"devicetype"} and
// error type 101 until the link button is pressed; the key in the
// hue-application-key header; GET/PUT /clip/v2/resource/{light,
// grouped_light}, rooms and zones with grouped_light services; on.on,
// dimming.brightness (percent), color.xy, color_temperature.mirek,
// dynamics.duration; the per-light gamut; the guidance of about 10 light
// commands a second and 1 group command a second per bridge, which we keep
// well under (5 a second in all, each room at most once a second).
// Best-effort: restoring a room walks rooms/zones â†’ devices â†’ lights to find
// which lights to put back, and decides xy against color temperature by
// mirek_valid; scenes or effects running at takeover aren't resumed, only
// on/brightness/color. Not tried against a real bridge.
type hue struct {
	base  string
	key   string
	c     *http.Client
	pace  *pacer
	ents  []hueEnt
	gamut map[string]triangle
	saved []hueLightState

	groupAt map[string]time.Time // last command to each room, kept a second apart
}

type hueEnt struct{ typ, id string }

type xy struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type triangle struct{ r, g, b xy }

// Gamut C, which most current color bulbs have; used when a light doesn't say.
var gamutC = triangle{xy{0.6915, 0.3083}, xy{0.17, 0.7}, xy{0.1532, 0.0475}}

type hueLightState struct {
	id    string
	on    bool
	bri   float64
	xy    *xy
	mirek int
}

var (
	errHueKey      = errors.New("Hue bridge refused the key; pair again")
	errHueGone     = errors.New("a chosen Hue light or room is gone; choose again")
	errHueNoEnts   = errors.New("choose which Hue lights or rooms to use")
	errHueNotHue   = errors.New("this doesn't look like a Hue bridge")
	errHueUnpaired = errors.New("not paired with the Hue bridge yet")
)

func newHue(cfg Config, pace *pacer) *hue {
	h := &hue{
		base:    "https://" + hostPort(cfg.Host, cfg.Port, 443),
		key:     cfg.Token,
		c:       hueClient(hostPort(cfg.Host, cfg.Port, 443), setTimeout),
		pace:    pace,
		gamut:   map[string]triangle{},
		groupAt: map[string]time.Time{},
	}
	for _, e := range cfg.Entities {
		typ, id, ok := strings.Cut(e, "/")
		if !ok {
			typ, id = "light", e
		}
		if typ == "light" || typ == "grouped_light" {
			h.ents = append(h.ents, hueEnt{typ, id})
		}
	}
	return h
}

// hueClient talks to one bridge only. The bridge's certificate is signed by
// Signify's private CA (self-signed on older firmware) for the bridge id, not
// for the IP address the player has, so ordinary verification can't pass.
// Skipping verification is confined to this client, whose dialer refuses any
// address but this bridge's and which never follows a redirect elsewhere.
func hueClient(addr string, timeout time.Duration) *http.Client {
	d := &net.Dialer{Timeout: 2 * time.Second}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: func(ctx context.Context, network, a string) (net.Conn, error) {
				if a != addr {
					return nil, fmt.Errorf("refusing to connect to %s", a)
				}
				return d.DialContext(ctx, network, a)
			},
			TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
			MaxIdleConnsPerHost: 2,
			IdleConnTimeout:     30 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (h *hue) hdr() map[string]string { return map[string]string{"hue-application-key": h.key} }

func hueErr(err error) error {
	switch httpStatus(err) {
	case 0:
		return errors.New("Hue bridge " + err.Error())
	case 401, 403:
		return errHueKey
	case 404:
		return errHueGone
	case 429, 503:
		return errors.New("Hue bridge is busy; slowing down")
	}
	return errors.New("Hue bridge " + err.Error())
}

type hueOwner struct {
	RID   string `json:"rid"`
	RType string `json:"rtype"`
}

type hueLight struct {
	ID       string `json:"id"`
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Owner hueOwner `json:"owner"`
	On    struct {
		On bool `json:"on"`
	} `json:"on"`
	Dimming *struct {
		Brightness float64 `json:"brightness"`
	} `json:"dimming"`
	Color *struct {
		XY    xy `json:"xy"`
		Gamut *struct {
			Red   xy `json:"red"`
			Green xy `json:"green"`
			Blue  xy `json:"blue"`
		} `json:"gamut"`
	} `json:"color"`
	ColorTemperature *struct {
		Mirek      *int `json:"mirek"`
		MirekValid bool `json:"mirek_valid"`
	} `json:"color_temperature"`
}

type hueGroupOwner struct {
	ID       string `json:"id"`
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Children []hueOwner `json:"children"`
	Services []hueOwner `json:"services"`
}

type hueGrouped struct {
	ID    string   `json:"id"`
	Owner hueOwner `json:"owner"`
}

func hueGet[T any](ctx context.Context, h *hue, resource string) ([]T, error) {
	var out struct {
		Errors []struct {
			Description string `json:"description"`
		} `json:"errors"`
		Data []T `json:"data"`
	}
	if err := h.pace.wait(ctx); err != nil {
		return nil, err
	}
	if err := doJSON(ctx, h.c, "GET", h.base+"/clip/v2/resource/"+resource, h.hdr(), nil, &out); err != nil {
		if httpStatus(err) == 404 && strings.Contains(resource, "/") {
			return nil, errHueGone
		}
		if httpStatus(err) == 404 {
			return nil, errHueNotHue // no CLIP v2: not a bridge, or firmware too old
		}
		return nil, hueErr(err)
	}
	return out.Data, nil
}

func (h *hue) Interval() time.Duration {
	lights, groups := 0, 0
	for _, e := range h.ents {
		if e.typ == "grouped_light" {
			groups++
		} else {
			lights++
		}
	}
	iv := time.Duration(max(lights+groups, 1)) * h.pace.gap
	if groups > 0 {
		iv = max(iv, time.Second) // the bridge's own limit for room commands
	}
	return iv
}

func (h *hue) Probe(ctx context.Context) error {
	if h.key == "" {
		return errHueUnpaired
	}
	lights, err := hueGet[hueLight](ctx, h, "light")
	if err != nil {
		return err
	}
	h.learnGamuts(lights)
	if len(h.ents) == 0 {
		return errHueNoEnts
	}
	have := map[string]bool{}
	for _, l := range lights {
		have["light/"+l.ID] = true
	}
	needGroups := false
	for _, e := range h.ents {
		if e.typ == "grouped_light" {
			needGroups = true
		}
	}
	if needGroups {
		groups, err := hueGet[hueGrouped](ctx, h, "grouped_light")
		if err != nil {
			return err
		}
		for _, g := range groups {
			have["grouped_light/"+g.ID] = true
		}
	}
	for _, e := range h.ents {
		if !have[e.typ+"/"+e.id] {
			return errHueGone
		}
	}
	return nil
}

func (h *hue) learnGamuts(lights []hueLight) {
	for _, l := range lights {
		if l.Color != nil && l.Color.Gamut != nil {
			h.gamut[l.ID] = triangle{l.Color.Gamut.Red, l.Color.Gamut.Green, l.Color.Gamut.Blue}
		}
	}
}

// Capture saves the state of every light the output touches, rooms included.
func (h *hue) Capture(ctx context.Context) error {
	if h.key == "" {
		return errHueUnpaired
	}
	if len(h.ents) == 0 {
		return errHueNoEnts
	}
	lights, err := hueGet[hueLight](ctx, h, "light")
	if err != nil {
		return err
	}
	h.learnGamuts(lights)
	touched := map[string]bool{}
	var groupIDs []string
	for _, e := range h.ents {
		if e.typ == "light" {
			touched[e.id] = true
		} else {
			groupIDs = append(groupIDs, e.id)
		}
	}
	if len(groupIDs) > 0 {
		members, err := h.groupMembers(ctx, lights, groupIDs)
		if err != nil {
			return err
		}
		for _, id := range members {
			touched[id] = true
		}
	}
	h.saved = h.saved[:0]
	for _, l := range lights {
		if !touched[l.ID] {
			continue
		}
		s := hueLightState{id: l.ID, on: l.On.On}
		if l.Dimming != nil {
			s.bri = l.Dimming.Brightness
		}
		if l.ColorTemperature != nil && l.ColorTemperature.MirekValid && l.ColorTemperature.Mirek != nil {
			s.mirek = *l.ColorTemperature.Mirek
		} else if l.Color != nil {
			c := l.Color.XY
			s.xy = &c
		}
		h.saved = append(h.saved, s)
	}
	return nil
}

// groupMembers finds the lights behind grouped_light ids: a grouped_light is
// owned by a room or zone; a zone lists its lights, a room its devices, and a
// light names its device as owner.
func (h *hue) groupMembers(ctx context.Context, lights []hueLight, groupIDs []string) ([]string, error) {
	grouped, err := hueGet[hueGrouped](ctx, h, "grouped_light")
	if err != nil {
		return nil, err
	}
	owners := map[string]bool{}
	all := false
	for _, g := range grouped {
		for _, id := range groupIDs {
			if g.ID == id {
				if g.Owner.RType == "bridge_home" {
					all = true
				}
				owners[g.Owner.RID] = true
			}
		}
	}
	if all {
		ids := make([]string, 0, len(lights))
		for _, l := range lights {
			ids = append(ids, l.ID)
		}
		return ids, nil
	}
	devices, lightIDs := map[string]bool{}, map[string]bool{}
	for _, res := range []string{"room", "zone"} {
		groups, err := hueGet[hueGroupOwner](ctx, h, res)
		if err != nil {
			return nil, err
		}
		for _, g := range groups {
			if !owners[g.ID] {
				continue
			}
			for _, c := range g.Children {
				switch c.RType {
				case "device":
					devices[c.RID] = true
				case "light":
					lightIDs[c.RID] = true
				}
			}
		}
	}
	var out []string
	for _, l := range lights {
		if lightIDs[l.ID] || (l.Owner.RType == "device" && devices[l.Owner.RID]) {
			out = append(out, l.ID)
		}
	}
	return out, nil
}

func (h *hue) Set(ctx context.Context, f Frame) error {
	if h.key == "" {
		return errHueUnpaired
	}
	if len(h.ents) == 0 {
		return errHueNoEnts
	}
	r, g, b, level := f.C.Split()
	dur := int(f.Transition / time.Millisecond)
	for _, e := range h.ents {
		var body map[string]any
		if level < 0.004 {
			body = map[string]any{"on": map[string]bool{"on": false}, "dynamics": map[string]int{"duration": dur}}
		} else {
			gamut := gamutC
			if t, ok := h.gamut[e.id]; ok && e.typ == "light" {
				gamut = t
			}
			p := clampToGamut(rgbToXY(r, g, b), gamut)
			body = map[string]any{
				"on":       map[string]bool{"on": true},
				"dimming":  map[string]float64{"brightness": math.Max(1, math.Round(level*1000)/10)},
				"color":    map[string]xy{"xy": {round4(p.X), round4(p.Y)}},
				"dynamics": map[string]int{"duration": dur},
			}
		}
		if err := h.put(ctx, e.typ, e.id, body); err != nil {
			return err
		}
	}
	return nil
}

func (h *hue) put(ctx context.Context, typ, id string, body any) error {
	if typ == "grouped_light" {
		if d := time.Until(h.groupAt[id].Add(time.Second)); d > 0 {
			t := time.NewTimer(d)
			select {
			case <-t.C:
			case <-ctx.Done():
				t.Stop()
				return errTimeout
			}
		}
		defer func() { h.groupAt[id] = time.Now() }()
	}
	if err := h.pace.wait(ctx); err != nil {
		return err
	}
	if err := doJSON(ctx, h.c, "PUT", h.base+"/clip/v2/resource/"+typ+"/"+id, h.hdr(), body, nil); err != nil {
		return hueErr(err)
	}
	return nil
}

func (h *hue) Restore(ctx context.Context) error {
	var firstErr error
	for _, s := range h.saved {
		body := map[string]any{"on": map[string]bool{"on": s.on}, "dynamics": map[string]int{"duration": 400}}
		if s.on {
			if s.bri > 0 {
				body["dimming"] = map[string]float64{"brightness": s.bri}
			}
			if s.mirek > 0 {
				body["color_temperature"] = map[string]int{"mirek": s.mirek}
			} else if s.xy != nil {
				body["color"] = map[string]xy{"xy": *s.xy}
			}
		}
		if err := h.put(ctx, "light", s.id, body); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	h.saved = nil
	return firstErr
}

func (h *hue) Close() { closeIdle(h.c) }

// Entities lists rooms, zones and lights.
func (h *hue) Entities(ctx context.Context) ([]Entity, error) {
	if h.key == "" {
		return nil, errHueUnpaired
	}
	var out []Entity
	for _, res := range []string{"room", "zone"} {
		groups, err := hueGet[hueGroupOwner](ctx, h, res)
		if err != nil {
			return nil, err
		}
		for _, g := range groups {
			for _, s := range g.Services {
				if s.RType == "grouped_light" {
					out = append(out, Entity{ID: "grouped_light/" + s.RID, Name: g.Metadata.Name, Kind: res})
				}
			}
		}
	}
	lights, err := hueGet[hueLight](ctx, h, "light")
	if err != nil {
		return nil, err
	}
	for _, l := range lights {
		out = append(out, Entity{ID: "light/" + l.ID, Name: l.Metadata.Name, Kind: "light"})
	}
	return out, nil
}

// huePair asks the bridge for an application key. It only succeeds within 30
// seconds of the bridge's link button being pressed.
func huePair(ctx context.Context, cfg Config) (string, error) {
	addr := hostPort(cfg.Host, cfg.Port, 443)
	c := hueClient(addr, 8*time.Second)
	defer closeIdle(c)
	pc, _ := os.Hostname()
	pc = strings.Map(func(r rune) rune {
		if r < 0x20 || r == '#' {
			return -1
		}
		return r
	}, pc)
	if len(pc) > 19 {
		pc = pc[:19]
	}
	if pc == "" {
		pc = "PC"
	}
	var out []struct {
		Success *struct {
			Username string `json:"username"`
		} `json:"success"`
		Error *struct {
			Type        int    `json:"type"`
			Description string `json:"description"`
		} `json:"error"`
	}
	body := map[string]any{"devicetype": "SpoolUp#" + pc}
	if err := doJSON(ctx, c, "POST", "https://"+addr+"/api", nil, body, &out); err != nil {
		if httpStatus(err) != 0 {
			return "", errHueNotHue
		}
		return "", errors.New("Hue bridge " + err.Error())
	}
	for _, r := range out {
		if r.Success != nil && r.Success.Username != "" {
			return r.Success.Username, nil
		}
		if r.Error != nil {
			if r.Error.Type == 101 {
				return "", ErrHueLinkButton
			}
			return "", fmt.Errorf("Hue bridge said: %s", r.Error.Description)
		}
	}
	return "", errHueNotHue
}

// rgbToXY converts sRGB to CIE 1931 xy (sRGB primaries, D65).
func rgbToXY(r8, g8, b8 uint8) xy {
	lin := func(v uint8) float64 {
		c := float64(v) / 255
		if c > 0.04045 {
			return math.Pow((c+0.055)/1.055, 2.4)
		}
		return c / 12.92
	}
	r, g, b := lin(r8), lin(g8), lin(b8)
	X := r*0.4124 + g*0.3576 + b*0.1805
	Y := r*0.2126 + g*0.7152 + b*0.0722
	Z := r*0.0193 + g*0.1192 + b*0.9505
	sum := X + Y + Z
	if sum <= 0 {
		return xy{0.3127, 0.3290}
	}
	return xy{X / sum, Y / sum}
}

// clampToGamut moves p to the nearest point of the light's color triangle
// when it falls outside it, as Hue's color guide describes.
func clampToGamut(p xy, t triangle) xy {
	if inTriangle(p, t) {
		return p
	}
	best, bestD := p, math.Inf(1)
	for _, e := range [][2]xy{{t.r, t.g}, {t.g, t.b}, {t.b, t.r}} {
		q := closestOnSegment(p, e[0], e[1])
		if d := math.Hypot(p.X-q.X, p.Y-q.Y); d < bestD {
			best, bestD = q, d
		}
	}
	return best
}

func inTriangle(p xy, t triangle) bool {
	cross := func(a, b, c xy) float64 { return (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X) }
	d1, d2, d3 := cross(t.r, t.g, p), cross(t.g, t.b, p), cross(t.b, t.r, p)
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !(neg && pos)
}

func closestOnSegment(p, a, b xy) xy {
	dx, dy := b.X-a.X, b.Y-a.Y
	l := dx*dx + dy*dy
	if l == 0 {
		return a
	}
	t := clamp01(((p.X-a.X)*dx + (p.Y-a.Y)*dy) / l)
	return xy{a.X + t*dx, a.Y + t*dy}
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
