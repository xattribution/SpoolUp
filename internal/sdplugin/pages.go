package sdplugin

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"spoolup/internal/sdplugin/render"
)

// PageIDs are the SpoolUp profile's pages in order: the stations' ids, then
// the extra pages (Camera).
func PageIDs(c *Catalog) []string {
	var out []string
	for _, s := range c.Stations {
		out = append(out, s.ID)
	}
	for _, e := range extraPages {
		out = append(out, e.ID)
	}
	return out
}

// Spec turns one key of streamdeck/profiles.json ("a:v_lights", "g:hull",
// "s:camera", "v:1", "d:camera:zoom", "q", …) into the action kind (the
// last part of its UUID) and the settings the profile stores with it.
func Spec(spec string) (kind string, set map[string]any, err error) {
	parts := strings.SplitN(spec, ":", 2)
	arg := ""
	if len(parts) == 2 {
		arg = parts[1]
	}
	set = map[string]any{}
	switch parts[0] {
	case "a":
		kind, set["action"] = KindAction, arg
	case "g":
		kind, set["field"] = KindGauge, arg
	case "l":
		kind, set["lamp"] = KindLamp, arg
	case "i":
		kind, set["field"] = KindInfo, arg
	case "s":
		kind, set["station"] = KindStation, arg
	case "v":
		if len(arg) != 1 || arg[0] < '1' || arg[0] > '9' {
			return "", nil, fmt.Errorf("%s: a view is 1 to 9", spec)
		}
		kind, set["slot"] = KindView, arg
	case "alerts", "shields", "status":
		kind = parts[0]
	case "q":
		kind = KindQuantum
	case "d":
		sub := strings.SplitN(arg, ":", 2)
		kind = "dial." + sub[0]
		if len(sub) == 2 {
			if kind == DialCamera {
				if cameraFnIndex(sub[1]) < 0 {
					return "", nil, fmt.Errorf("%s: the Camera dial has no %q", spec, sub[1])
				}
				set["fn"] = sub[1]
				break
			}
			n, err := strconv.Atoi(sub[1])
			if err != nil {
				return "", nil, fmt.Errorf("%s: bad dial choice", spec)
			}
			set["sel"] = n
		}
	default:
		return "", nil, fmt.Errorf("unknown key %q", spec)
	}
	return kind, set, nil
}

// Sampler draws keys as the plugin would with SpoolUp running and a pilot
// in a Cutlass in flight, for the contact sheet's page pictures.
type Sampler struct {
	p *Plugin
	n int
}

type nopSender struct{}

func (nopSender) Send(any) error { return nil }

// NewSampler loads the data folder and the sample state.
func NewSampler(dataDir string, patch map[string]any) *Sampler {
	now := time.UnixMilli(1_766_000_000_000)
	p := New(Options{SD: nopSender{}, Data: LoadData(dataDir), Now: func() time.Time { return now }})
	var s map[string]any
	_ = json.Unmarshal([]byte(sampleState), &s)
	p.tree.Reset(s)
	p.tree.Set("me.contract.ends", float64(now.Add(38*time.Minute).UnixMilli()))
	p.tree.Patch(patch)
	p.online, p.rtt = true, 12*time.Millisecond
	p.devices["sample"] = &device{id: "sample", typ: 13, page: 0, follow: true}
	return &Sampler{p: p}
}

// Face is the SVG data URL a key of spec shows on page; a dial's is its
// touch-strip segment.
func (s *Sampler) Face(spec string, page int) (string, error) {
	kind, set, err := Spec(spec)
	if err != nil {
		return "", err
	}
	set["page"] = page
	raw, _ := json.Marshal(set)
	s.n++
	k := &key{ctx: strconv.Itoa(s.n), kind: kind, device: "sample", encoder: strings.HasPrefix(kind, "dial.")}
	s.p.applySettings(k, raw)
	if k.s.Sel != nil {
		k.sel = *k.s.Sel
	}
	if i := cameraFnIndex(k.s.Fn); i >= 0 {
		k.sel = i
	}
	s.p.devices["sample"].page = page
	svg, _ := s.p.faceOf(s.p.world(), k)
	return svg, nil
}

// Strip is a dial's strip as an SVG (not a data URL), for a page picture.
func (s *Sampler) Strip(spec string) (string, error) {
	kind, set, err := Spec(spec)
	if err != nil {
		return "", err
	}
	sel := 0
	if n, ok := set["sel"].(int); ok {
		sel = n
	}
	if fn, ok := set["fn"].(string); ok {
		sel = cameraFnIndex(fn)
	}
	st, _ := dialFace(s.p.world(), strings.TrimPrefix(kind, "dial."), sel, nil)
	return render.RenderStrip(s.p.o.Data.Icons, st), nil
}
