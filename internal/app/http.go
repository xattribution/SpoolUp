package app

import (
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"spoolup/internal/auth"
	"spoolup/internal/web"
)

// maxBody caps every JSON body the core reads: the biggest real one (a
// lights entry) is well under a kilobyte.
const maxBody = 16 << 10

// routes is every HTTP route of the core.
func (a *App) routes() http.Handler {
	m := web.NewMux()
	deck := web.NewFiles(a.deckFS)
	data := http.StripPrefix("/data", web.NewFiles(a.dataFS))

	m.Handle("", "/", deck)
	m.Handle("", "/data/", data)
	m.Handle(http.MethodGet, "/ws", a.hub)

	m.Get("/api/pair", a.pairGet)
	m.Post("/api/pair", a.pairPost)
	// SpoolUp Cargo: a fleet file from a paired device; the assistant's MCP
	// endpoint (this PC, its own token).
	m.Post("/api/cargo/fleet", a.cargoFleet)
	m.Handle("", "/mcp", a.mcpHandler())
	// Anything else under /api answers JSON too, never the deck's 404 page.
	m.Handle("", "/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.Error(w, http.StatusNotFound, "Unknown request. The page and SpoolUp may be different versions.")
	}))

	b := func(method, p string, h http.HandlerFunc) { m.Handle(method, "/api/bridge/"+p, a.bridgeOnly(h)) }
	b(http.MethodGet, "status", a.bridgeStatus)
	b(http.MethodGet, "events", a.bridgeEvents)
	b(http.MethodGet, "qr.svg", a.bridgeQR)
	b(http.MethodGet, "diagnostics", a.bridgeDiagnostics)
	b(http.MethodPost, "pair/new", a.bridgePairNew)
	b(http.MethodPost, "pair/approve", a.bridgeApprove)
	b(http.MethodPost, "pair/deny", a.bridgeDeny)
	b(http.MethodPost, "devices/revoke", a.bridgeRevoke)
	b(http.MethodPost, "devices/rename", a.bridgeRename)
	b(http.MethodPost, "telemetry/enable", a.bridgeTelemetry(true))
	b(http.MethodPost, "telemetry/disable", a.bridgeTelemetry(false))
	b(http.MethodPost, "telemetry/passphrase", a.bridgePassphrase)
	b(http.MethodPost, "profile/install", a.bridgeProfileInstall)
	b(http.MethodPost, "profile/remove", a.bridgeProfileRemove)
	b(http.MethodPost, "game/locate", a.bridgeGameLocate)
	b(http.MethodPost, "deck/open", a.bridgeDeckOpen)
	b(http.MethodPost, "settings", a.bridgeSettings)
	b(http.MethodPost, "network/fix", a.bridgeNetworkFix)
	b(http.MethodPost, "lights/discover", a.bridgeLightsDiscover)
	b(http.MethodPost, "lights/save", a.bridgeLightsSave)
	b(http.MethodPost, "lights/remove", a.bridgeLightsRemove)
	b(http.MethodPost, "lights/test", a.bridgeLightsTest)
	b(http.MethodPost, "release", a.bridgeRelease)
	b(http.MethodPost, "show", a.bridgeShow)
	b(http.MethodPost, "quit", a.bridgeQuit)
	b(http.MethodGet, "cargo/export", a.bridgeCargoExport)
	b(http.MethodPost, "cargo/undo", a.bridgeCargoUndo)
	b(http.MethodPost, "hangar/open", a.bridgeHangarOpen)
	b(http.MethodPost, "hangar/undo", a.bridgeHangarUndo)
	// A bundle is a zip, not JSON: its own checks (loopback, same site, zip).
	m.Handle(http.MethodPost, "/api/bridge/cargo/import", http.HandlerFunc(a.bridgeCargoImport))
	return a.guard(m)
}

// guard is around every request: a panic in one handler lets go of every key
// and answers 500 instead of taking the core down, and no request body is
// read past maxBody (the WebSocket upgrade has no body; the hub limits its
// frames itself).
func (a *App) guard(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				a.releaseAll("crash")
				a.log.errorf("a request to %s failed: %v", r.URL.Path, v)
				web.Error(w, http.StatusInternalServerError, "Internal error. All keys released.")
			}
		}()
		if r.Body != nil {
			limit := int64(maxBody)
			if l, ok := bodyLimits[r.URL.Path]; ok {
				limit = l
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		h.ServeHTTP(w, r)
	})
}

// bridgeOnly lets only the PC itself in (TCP peer and Host both loopback),
// and for changes also asks for a JSON body and a same-site Origin, so a web
// page the player happens to visit can't post to these routes.
func (a *App) bridgeOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !web.IsLoopback(r) {
			web.Error(w, http.StatusForbidden, "This only answers on the PC SpoolUp runs on.")
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || !strings.EqualFold(u.Host, r.Host) {
				web.Error(w, http.StatusForbidden, "Refused: the request came from another site.")
				return
			}
		}
		if r.Method == http.MethodPost {
			if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
				web.Error(w, http.StatusUnsupportedMediaType, "SpoolUp only takes JSON here.")
				return
			}
		}
		h(w, r)
	}
}

// readBody decodes an optional JSON body (an empty one leaves v as it is). On
// a bad body it answers the request itself and returns false.
func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.ContentLength == 0 {
		return true
	}
	err := web.ReadJSON(r, v, maxBody)
	var re *web.RequestError
	if err == nil || errors.As(err, &re) && strings.Contains(re.Msg, "EOF") && r.ContentLength < 0 {
		return true
	}
	status, msg := http.StatusBadRequest, "SpoolUp couldn't read that request."
	if errors.As(err, &re) {
		switch re.Status {
		case http.StatusRequestEntityTooLarge:
			status, msg = re.Status, "That request is too large."
		case http.StatusUnsupportedMediaType:
			status, msg = re.Status, "SpoolUp only takes JSON here."
		}
	}
	web.Error(w, status, msg)
	return false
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
			web.Error(w, http.StatusTooManyRequests, "Too many tries. Wait a minute and try again.")
		case err != nil:
			web.Error(w, http.StatusUnauthorized, "This device isn't paired with this PC.")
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
		web.Error(w, http.StatusBadRequest, "Ask with ?request=probe, ?check=1 or ?request=<id>.")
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
			web.Error(w, http.StatusTooManyRequests, "Too many tries. Wait a minute and try again.")
			return
		}
		token, dev, err := a.devices.RedeemCode(req.Code, req.Name, req.Kind)
		if err != nil {
			if errors.Is(err, auth.ErrBadCode) {
				a.devices.Fail(r.RemoteAddr)
				// PROTOCOL §1: decks read this word, not a sentence.
				web.Error(w, http.StatusForbidden, "code")
				return
			}
			a.log.warnf("pairing: %v", err)
			web.Error(w, http.StatusInternalServerError, "SpoolUp couldn't save the new device.")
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
		web.Error(w, http.StatusTooManyRequests, "Too many devices are waiting. Allow or deny them on the PC first.")
		return
	}
	if err != nil {
		web.Error(w, http.StatusInternalServerError, "SpoolUp couldn't take the request.")
		return
	}
	web.JSON(w, http.StatusOK, map[string]string{"request": id, "pin": pin})
}
