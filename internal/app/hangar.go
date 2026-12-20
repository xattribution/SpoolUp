package app

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"spoolup/internal/cargo"
	"spoolup/internal/hangar"
	"spoolup/internal/store"
)

// The RSI hangar window (internal/hangar): opened only by the player's
// click, on RSI's own pledges page. When the page lists the player's
// pledges it reads the ships (model, maker, the player's name for each) and
// the fleet takes them as the "rsi" source; nothing else from the page is
// kept. WebView2 is loaded only while the window is open.

// ErrNoWebView2: the WebView2 runtime the hangar window needs isn't installed.
var ErrNoWebView2 = errors.New("the Microsoft Edge WebView2 runtime isn't installed")

// ErrNoCargo: the fleet's store couldn't open this session.
var ErrNoCargo = errors.New("SpoolUp Cargo is off")

// HangarResult is what the last hangar read did.
type HangarResult struct {
	At        int64  `json:"at"`
	Err       string `json:"err,omitempty"` // "noships", "read"
	Read      int    `json:"read"`
	Added     int    `json:"added"`
	Removed   int    `json:"removed"`
	Unmatched int    `json:"unmatched"`
	Unsure    int    `json:"unsure"`
	Src       string `json:"src,omitempty"` // undoes it; "" once undone or when nothing changed
}

type hangarState struct {
	mu   sync.Mutex
	win  *hangar.Window
	last *HangarResult
}

// OpenHangar opens the hangar window, or brings it forward if it's open.
func (a *App) OpenHangar() error {
	if a.cargo == nil {
		return ErrNoCargo
	}
	h := &a.hangar
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.win != nil {
		h.win.Focus()
		return nil
	}
	o := hangar.Options{
		Title:   "SpoolUp",
		DataDir: filepath.Join(a.cfg.Dir(), "browser"),
		Start:   hangar.PledgesURL,
		OnRead:  a.onHangarRead,
		Logf:    a.log.infof,
	}
	if a.o.DevDir != "" && a.o.HangarURL != "" {
		o.Start, o.Dev = a.o.HangarURL, true
	}
	var w *hangar.Window
	o.OnClosed = func() {
		h.mu.Lock()
		if h.win == w {
			h.win = nil
		}
		h.mu.Unlock()
		a.log.infof("hangar: the window closed")
		a.bridgeChanged()
	}
	w, err := hangar.Open(o)
	switch {
	case errors.Is(err, hangar.ErrNoRuntime), errors.Is(err, hangar.ErrUnsupported):
		return ErrNoWebView2
	case err != nil:
		a.log.warnf("hangar: %v", err)
		return err
	}
	h.win = w
	a.log.infof("hangar: the RSI hangar window opened")
	go func() {
		select {
		case <-a.ctx.Done():
			w.Close()
		case <-w.Done():
		}
	}()
	a.bridgeChanged()
	return nil
}

// onHangarRead takes a finished read into the fleet; true closes the window.
func (a *App) onHangarRead(r hangar.Read, raw []byte) bool {
	res := &HangarResult{At: time.Now().UnixMilli(), Read: len(r.Ships), Unsure: r.Unsure}
	// A read that changes nothing leaves the last one that did to undo.
	a.hangar.mu.Lock()
	if l := a.hangar.last; l != nil {
		res.Src = l.Src
	}
	a.hangar.mu.Unlock()
	defer func() {
		a.hangar.mu.Lock()
		a.hangar.last = res
		a.hangar.mu.Unlock()
		a.bridgeChanged()
	}()
	if r.State != "ok" {
		res.Err = "read"
		return true
	}
	if len(r.Ships) == 0 {
		res.Err = "noships"
		a.log.infof("hangar: the pledge list has no ships; the fleet stays as it was")
		return true
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	out, err := a.cargo.eng.Do(ctx, cargo.Command{Op: "fleet", Do: "import", Format: "rsi", Text: string(raw), Src: "player"})
	if err != nil {
		res.Err = "read"
		a.log.warnf("hangar: the fleet didn't take the read: %v", err)
		return true
	}
	if ri, ok := out.(*cargo.RSIImport); ok {
		res.Added, res.Removed, res.Unmatched = ri.Added, ri.Removed, ri.Unmatched
		if ri.Src != "" {
			res.Src = ri.Src
		}
	}
	a.log.infof("hangar: %d ships read (%d added, %d removed, %d not in the ship list, %d unsure)",
		res.Read, res.Added, res.Removed, res.Unmatched, res.Unsure)
	return true
}

// UndoHangar takes the last hangar read back out of the fleet.
func (a *App) UndoHangar() error {
	if a.cargo == nil {
		return ErrNoCargo
	}
	h := &a.hangar
	h.mu.Lock()
	src := ""
	if h.last != nil {
		src = h.last.Src
	}
	h.mu.Unlock()
	if src == "" {
		return fail(http.StatusConflict, "Nothing to undo.")
	}
	if _, err := a.cargo.st.UndoImport(src, time.Now().UnixMilli()); err != nil {
		return err
	}
	a.cargoReload()
	h.mu.Lock()
	if h.last != nil && h.last.Src == src {
		h.last.Src = ""
	}
	h.mu.Unlock()
	a.bridgeChanged()
	return nil
}

// fleetStatus is the Bridge's fleet: the ship count, the hangar window and
// the last read.
func (a *App) fleetStatus(s *Status) {
	s.Fleet.On = a.cargo != nil
	if a.cargo != nil {
		a.cargo.st.Each(store.KShip, func(*store.Entity) bool { s.Fleet.Ships++; return true })
	}
	h := &a.hangar
	h.mu.Lock()
	s.Fleet.HangarOpen = h.win != nil
	if h.last != nil {
		l := *h.last
		s.Fleet.Last = &l
	}
	h.mu.Unlock()
}

func (a *App) bridgeHangarOpen(w http.ResponseWriter, r *http.Request) {
	err := a.OpenHangar()
	if errors.Is(err, ErrNoWebView2) || errors.Is(err, ErrNoCargo) {
		err = fail(http.StatusServiceUnavailable, err.Error())
	}
	answer(w, err, okBody)
}

func (a *App) bridgeHangarUndo(w http.ResponseWriter, r *http.Request) {
	answer(w, a.UndoHangar(), okBody)
}
