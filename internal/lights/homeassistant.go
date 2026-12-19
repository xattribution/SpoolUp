package lights

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// homeAssistant drives lights through Home Assistant's REST API.
//
// Confident (Home Assistant's REST API and light/scene docs): GET /api/ to
// check the token; POST /api/services/light/turn_on with entity_id,
// rgb_color, brightness (0-255) and transition (seconds), light/turn_off;
// a long-lived access token as "Authorization: Bearer"; scene.create with
// snapshot_entities to remember the lights and scene.turn_on to put them back,
// which restores whatever each light supports (color temperature included).
// Best-effort: nothing in particular, though the snapshot scene stays in Home
// Assistant (named spoolup_restore_<output>) until it restarts.
// Rate: 2 commands a second.
type homeAssistant struct {
	base     string
	token    string
	c        *http.Client
	ents     []string
	scene    string
	captured bool
}

var (
	errHAToken   = errors.New("Home Assistant refused the token; create a new long-lived access token")
	errHANoEnts  = errors.New("choose which Home Assistant lights to use")
	errHANotHA   = errors.New("this doesn't look like Home Assistant")
	sceneIDClean = regexp.MustCompile(`[^a-z0-9_]+`)
)

func newHA(cfg Config) *homeAssistant {
	id := sceneIDClean.ReplaceAllString(strings.ToLower(cfg.ID), "_")
	return &homeAssistant{
		base:  strings.TrimRight(cfg.URL, "/"),
		token: cfg.Token,
		c:     newHTTPClient(setTimeout),
		ents:  cfg.Entities,
		scene: "spoolup_restore_" + id,
	}
}

func (h *homeAssistant) Interval() time.Duration { return 500 * time.Millisecond }

func (h *homeAssistant) hdr() map[string]string {
	return map[string]string{"Authorization": "Bearer " + h.token}
}

func haErr(err error) error {
	switch httpStatus(err) {
	case 0:
		return errors.New("Home Assistant " + err.Error())
	case 401, 403:
		return errHAToken
	case 404:
		return errHANotHA
	}
	return errors.New("Home Assistant " + err.Error())
}

func (h *homeAssistant) Probe(ctx context.Context) error {
	var out struct {
		Message string `json:"message"`
	}
	if err := doJSON(ctx, h.c, "GET", h.base+"/api/", h.hdr(), nil, &out); err != nil {
		return haErr(err)
	}
	if out.Message == "" {
		return errHANotHA
	}
	if len(h.ents) == 0 {
		return errHANoEnts
	}
	return nil
}

func (h *homeAssistant) call(ctx context.Context, domain, service string, body any) error {
	if err := doJSON(ctx, h.c, "POST", h.base+"/api/services/"+domain+"/"+service, h.hdr(), body, nil); err != nil {
		return haErr(err)
	}
	return nil
}

func (h *homeAssistant) Capture(ctx context.Context) error {
	if len(h.ents) == 0 {
		return errHANoEnts
	}
	if err := h.call(ctx, "scene", "create", map[string]any{"scene_id": h.scene, "snapshot_entities": h.ents}); err != nil {
		return err
	}
	h.captured = true
	return nil
}

func (h *homeAssistant) Set(ctx context.Context, f Frame) error {
	if len(h.ents) == 0 {
		return errHANoEnts
	}
	r, g, b, level := f.C.Split()
	tr := math.Round(f.Transition.Seconds()*10) / 10
	if level < 0.004 {
		return h.call(ctx, "light", "turn_off", map[string]any{"entity_id": h.ents, "transition": tr})
	}
	return h.call(ctx, "light", "turn_on", map[string]any{
		"entity_id":  h.ents,
		"rgb_color":  [3]uint8{r, g, b},
		"brightness": max(1, int(math.Round(level*255))),
		"transition": tr,
	})
}

func (h *homeAssistant) Restore(ctx context.Context) error {
	if !h.captured {
		return nil
	}
	h.captured = false
	return h.call(ctx, "scene", "turn_on", map[string]any{"entity_id": "scene." + h.scene, "transition": 0.5})
}

func (h *homeAssistant) Close() { closeIdle(h.c) }

// Entities lists Home Assistant's lights.
func (h *homeAssistant) Entities(ctx context.Context) ([]Entity, error) {
	var states []struct {
		EntityID   string `json:"entity_id"`
		Attributes struct {
			FriendlyName string `json:"friendly_name"`
		} `json:"attributes"`
	}
	if err := doJSON(ctx, h.c, "GET", h.base+"/api/states", h.hdr(), nil, &states); err != nil {
		return nil, haErr(err)
	}
	var out []Entity
	for _, s := range states {
		if strings.HasPrefix(s.EntityID, "light.") {
			name := s.Attributes.FriendlyName
			if name == "" {
				name = s.EntityID
			}
			out = append(out, Entity{ID: s.EntityID, Name: name, Kind: "light"})
		}
	}
	return out, nil
}

// haWebhook posts the game's signal to a Home Assistant webhook, so the
// player's own automations decide what happens. The webhook id in the URL is
// its only secret, so the URL is never logged or shown back.
//
// Confident: Home Assistant webhook triggers take a POSTed JSON body as
// trigger.json. Best-effort: Probe can only check the server answers, since
// any POST would run the player's automation.
type haWebhook struct {
	url string
	c   *http.Client
}

func isWebhook(u string) bool { return strings.Contains(u, "/api/webhook/") }

// webhookSecret is the webhook id, to keep out of logs.
func webhookSecret(u string) string {
	_, id, ok := strings.Cut(u, "/api/webhook/")
	if !ok {
		return ""
	}
	id, _, _ = strings.Cut(id, "?")
	return strings.Trim(id, "/")
}

func newHAWebhook(cfg Config) *haWebhook {
	return &haWebhook{url: cfg.URL, c: newHTTPClient(setTimeout)}
}

func (w *haWebhook) Interval() time.Duration { return 500 * time.Millisecond }

func (w *haWebhook) Probe(ctx context.Context) error {
	u, err := url.Parse(w.url)
	if err != nil || u.Host == "" {
		return errors.New("the webhook address isn't valid")
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", u.Scheme+"://"+u.Host+"/", nil)
	resp, err := w.c.Do(req)
	if err != nil {
		return errors.New("Home Assistant " + netErr(err).Error())
	}
	resp.Body.Close()
	return nil
}

func (w *haWebhook) SendSignal(ctx context.Context, sig Signal) error {
	if err := doJSON(ctx, w.c, "POST", w.url, nil, sig, nil); err != nil {
		if httpStatus(err) == 404 || httpStatus(err) == 405 {
			return errors.New("Home Assistant has no such webhook; check the automation's webhook id")
		}
		return errors.New("Home Assistant " + err.Error())
	}
	return nil
}

func (w *haWebhook) Capture(context.Context) error    { return nil }
func (w *haWebhook) Set(context.Context, Frame) error { return nil }
func (w *haWebhook) Restore(context.Context) error    { return nil }
func (w *haWebhook) Close()                           { closeIdle(w.c) }
