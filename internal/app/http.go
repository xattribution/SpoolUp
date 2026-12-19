package app

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"spoolup/internal/auth"
	"spoolup/internal/web"
)

// routes is every HTTP route of the core.
func (a *App) routes() http.Handler {
	m := web.NewMux()
	deck := web.NewFiles(a.deckFS)
	data := http.StripPrefix("/data", web.NewFiles(a.dataFS))

	m.Handle("", "/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The Bridge lives in deck/bridge but is the PC's own page.
		if strings.HasPrefix(r.URL.Path, "/bridge") && !web.IsLoopback(r) {
			web.Error(w, http.StatusForbidden, "the Bridge only opens on the PC itself")
			return
		}
		deck.ServeHTTP(w, r)
	}))
	m.Handle("", "/data/", data)
	m.Handle(http.MethodGet, "/ws", a.hub)

	m.Get("/api/pair", a.pairGet)
	m.Post("/api/pair", a.pairPost)

	b := func(method, p string, h http.HandlerFunc) { m.Handle(method, "/api/bridge/"+p, a.bridgeOnly(h)) }
	b(http.MethodGet, "status", a.bridgeStatus)
	b(http.MethodGet, "events", a.bridgeEvents)
	b(http.MethodGet, "qr.svg", a.bridgeQR)
	b(http.MethodPost, "pair/new", a.bridgePairNew)
	b(http.MethodPost, "pair/approve", a.bridgeApprove)
	b(http.MethodPost, "pair/deny", a.bridgeDeny)
	b(http.MethodPost, "devices/revoke", a.bridgeRevoke)
	b(http.MethodPost, "devices/rename", a.bridgeRename)
	b(http.MethodPost, "telemetry/enable", a.bridgeTelemetry(true))
	b(http.MethodPost, "telemetry/disable", a.bridgeTelemetry(false))
	b(http.MethodPost, "settings", a.bridgeSettings)
	b(http.MethodPost, "network/fix", a.bridgeNetworkFix)
	b(http.MethodPost, "lights/discover", a.bridgeLightsDiscover)
	b(http.MethodPost, "lights/save", a.bridgeLightsSave)
	b(http.MethodPost, "lights/test", a.bridgeLightsTest)
	b(http.MethodPost, "release", a.bridgeRelease)
	b(http.MethodPost, "show", a.bridgeShow)
	b(http.MethodPost, "quit", a.bridgeQuit)
	return m
}

// bridgeOnly lets only the PC itself in (TCP peer and Host both loopback),
// and for changes also asks for a JSON body and a same-site Origin, so a web
// page the player happens to visit can't post to these routes.
func (a *App) bridgeOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !web.IsLoopback(r) {
			web.Error(w, http.StatusForbidden, "this only answers the PC itself")
			return
		}
		if r.Method == http.MethodPost {
			if o := r.Header.Get("Origin"); o != "" {
				u, err := url.Parse(o)
				if err != nil || !strings.EqualFold(u.Host, r.Host) {
					web.Error(w, http.StatusForbidden, "origin not allowed")
					return
				}
			}
			if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
				web.Error(w, http.StatusUnsupportedMediaType, "expected application/json")
				return
			}
		}
		h(w, r)
	}
}

// readBody decodes an optional JSON body: an empty one leaves v as it is.
func readBody(r *http.Request, v any) error {
	if r.ContentLength == 0 {
		return nil
	}
	err := web.ReadJSON(r, v, 64<<10)
	var re *web.RequestError
	if errors.As(err, &re) && strings.Contains(re.Msg, io.EOF.Error()) {
		return nil
	}
	return err
}

type pcInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (a *App) pc() pcInfo {
	c := a.cfg.Get()
	return pcInfo{c.PCID, c.PCName}
}

// pairGet: the probe, the token check, and a waiting device's poll
// (PROTOCOL §1, §8). The probe and the poll need no token.
func (a *App) pairGet(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch {
	case q.Get("request") == "probe":
		web.JSON(w, http.StatusOK, map[string]any{"core": Version, "pc": a.pc()})
	case q.Get("check") != "":
		_, err := a.devices.CheckFrom(r.RemoteAddr, auth.Token(r))
		switch {
		case errors.Is(err, auth.ErrRateLimited):
			web.Error(w, http.StatusTooManyRequests, "too many attempts, try again in a minute")
		case err != nil:
			web.Error(w, http.StatusUnauthorized, "unknown token")
		default:
			web.JSON(w, http.StatusOK, map[string]bool{"ok": true})
		}
	case q.Get("request") != "":
		st, token := a.devices.Poll(q.Get("request"))
		if st == auth.StateOK {
			a.log.infof("a device was allowed and paired")
			web.JSON(w, http.StatusOK, map[string]any{"state": st, "token": token, "pc": a.pc()})
			return
		}
		web.JSON(w, http.StatusOK, map[string]string{"state": st})
	default:
		web.Error(w, http.StatusBadRequest, "expected ?request=probe, ?check=1 or ?request=<id>")
	}
}

// pairPost trades a pair code for a token, or asks the player to allow this
// device on the PC.
func (a *App) pairPost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	if err := web.ReadJSON(r, &req, 4<<10); err != nil {
		web.WriteError(w, err)
		return
	}
	if req.Code != "" {
		if !a.devices.Allow(r.RemoteAddr) {
			web.Error(w, http.StatusTooManyRequests, "too many attempts, try again in a minute")
			return
		}
		token, dev, err := a.devices.RedeemCode(req.Code, req.Name, req.Kind)
		if err != nil {
			if errors.Is(err, auth.ErrBadCode) {
				a.devices.Fail(r.RemoteAddr)
				web.Error(w, http.StatusForbidden, "code")
				return
			}
			web.Error(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.log.infof("%s paired with a code", dev.Name)
		// A code works once: the Bridge shows a fresh one for the next device.
		a.bridge.mu.Lock()
		if strings.EqualFold(strings.TrimSpace(req.Code), a.bridge.code) {
			a.bridge.code, a.bridge.codeAt = a.devices.MintCode(), time.Now()
		}
		a.bridge.mu.Unlock()
		a.bridgeChanged()
		web.JSON(w, http.StatusOK, map[string]any{"token": token, "pc": a.pc(), "device": pcInfo{dev.ID, dev.Name}})
		return
	}
	id, pin, err := a.devices.Request(req.Name, req.Kind, r.RemoteAddr)
	if errors.Is(err, auth.ErrTooMany) {
		web.Error(w, http.StatusTooManyRequests, "too many devices are waiting")
		return
	}
	if err != nil {
		web.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	web.JSON(w, http.StatusOK, map[string]string{"request": id, "pin": pin})
}
