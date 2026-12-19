package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"spoolup/internal/auth"
	"spoolup/internal/cargo"
	"spoolup/internal/cargo/uex"
	"spoolup/internal/config"
	"spoolup/internal/gamelog"
	"spoolup/internal/mcp"
	"spoolup/internal/state"
	"spoolup/internal/store"
	"spoolup/internal/web"
)

// SpoolUp Cargo in the core. It reads the state tree (as observations, at
// most four a second, on its own goroutine) and Game.log entries, and never
// sits in the press path: nothing in dispatch waits on it, and nothing it
// does reaches dispatch.

// cargoFeedEvery is the most often cargo looks at the state tree.
const cargoFeedEvery = 250 * time.Millisecond

type cargoCore struct {
	st     *store.Store
	eng    *cargo.Engine
	mcp    *mcp.Server
	uex    *uex.Client
	gameAt atomic.Int64 // the last frame's game time (unix ms)
	wake   chan struct{}

	msgMu sync.Mutex
	msgs  map[string][]byte // the last cargo.* message of each kind
	on    bool              // the root was last published as on

	demoLog string // the haul demo's Game.log
	demoDir string
}

// AssistantFile holds the token SpoolUp.exe --mcp connects with (beside
// local.json, in the player's own folder).
const AssistantFile = "assistant.json"

// setupCargo opens the shared store and the engine. A failure leaves cargo
// off for this session; the rest of the core runs on.
func (a *App) setupCargo() {
	c := &cargoCore{wake: make(chan struct{}, 1), msgs: map[string][]byte{}}
	read := func(name string) []byte {
		b, err := fs.ReadFile(a.dataFS, "cargo/"+name)
		if err != nil {
			a.log.warnf("cargo: %s: %v", name, err)
		}
		return b
	}
	pat, err := cargo.LoadPatterns(read("patterns.en.json"))
	if err != nil {
		a.log.warnf("cargo is off: patterns: %v", err)
		return
	}
	places, err := cargo.LoadPlaces(read("places.json"))
	if err != nil {
		a.log.warnf("cargo: places.json: %v", err)
	}
	ships, err := cargo.LoadShips(read("ships.json"))
	if err != nil {
		a.log.warnf("cargo: ships.json: %v", err)
	}
	// The demo's simulated runs never go into the player's own store.
	dir := filepath.Join(a.cfg.Dir(), "data")
	if a.o.Demo != "" {
		dir = ""
	}
	c.st, err = store.Open(store.Options{Dir: dir, Logf: a.log.infof})
	if err != nil {
		a.log.warnf("cargo is off: the store in %s can't open: %v", dir, err)
		return
	}
	if c.st.ReadOnly() {
		a.log.warnf("cargo: the data in %s was written by a newer SpoolUp (format %d); it is read-only", dir, c.st.Stats().Version)
	}
	c.eng, err = cargo.New(cargo.Options{Store: c.st, Patterns: pat, Places: places, Ships: ships,
		Wallet: func() bool { return a.cfg.Get().Cargo.Wallet },
		Log:    func() bool { return a.cfg.Get().Cargo.Log },
		OnView: a.publishCargo, Logf: a.log.infof})
	if err != nil {
		a.log.warnf("cargo is off: %v", err)
		c.st.Close()
		return
	}
	c.uex = uex.New(uex.Options{Cache: c.st, Token: a.cfg.Get().Cargo.UEXToken,
		Enabled: func() bool { cfg := a.cfg.Get(); return cfg.Cargo.On && cfg.Cargo.Community }})
	c.mcp = mcp.New(mcp.Options{Version: Version, Tools: mcp.CargoTools(a), Resources: mcp.CargoResources(a), Prompts: mcp.CargoPrompts(),
		Switches: a.assistantSwitches, Enabled: func() bool { return a.cfg.Get().Assistant.On }, Instructions: mcp.Instructions})
	a.cargo = c
}

// runCargo starts cargo's goroutines (Run calls it).
func (a *App) runCargo() {
	c := a.cargo
	if c == nil {
		return
	}
	a.goSafe(func() { c.eng.Run(a.ctx) })
	c.eng.Refresh() // the first view, now that the root has somewhere to go
	// A change of me or ship wakes the feeder. The hook runs under the state
	// store's lock and costs no encoding, so it only nudges.
	a.store.Watch(state.RootMe|state.RootShip, func() {
		select {
		case c.wake <- struct{}{}:
		default:
		}
	})
	a.goSafe(a.feedCargo)
	a.goSafe(a.communityLoop)
	if err := a.writeAssistantFile(false); err != nil {
		a.log.warnf("assistant: %v", err)
	}
}

func (a *App) stopCargo() {
	c := a.cargo
	if c == nil {
		return
	}
	if err := c.st.Close(); err != nil {
		a.log.warnf("cargo: the store: %v", err)
	}
	if c.demoDir != "" {
		os.RemoveAll(c.demoDir)
	}
}

// feedCargo hands cargo an observation after each change of the tree, at
// most every cargoFeedEvery.
func (a *App) feedCargo() {
	c := a.cargo
	var last time.Time
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-c.wake:
		}
		if wait := cargoFeedEvery - time.Since(last); wait > 0 {
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(wait):
			}
		}
		last = time.Now()
		if !a.cfg.Get().Cargo.On {
			continue
		}
		at := c.gameAt.Load()
		if at == 0 {
			at = time.Now().UnixMilli()
		}
		var o cargo.Obs
		a.store.Read(func(t *state.Table) { o = cargo.ObsFrom(t, at) })
		c.eng.Observe(o)
	}
}

// onGameLogLine hands a Game.log entry to cargo (the game watcher's goroutine).
func (a *App) onGameLogLine(l gamelog.Line) {
	if c := a.cargo; c != nil && a.cfg.Get().Cargo.On {
		c.eng.Log(l)
	}
}

// communityLoop refreshes community data once a day while the switch is on.
func (a *App) communityLoop() {
	c := a.cargo
	var last time.Time
	for {
		if cfg := a.cfg.Get(); cfg.Cargo.On && cfg.Cargo.Community && time.Since(last) > 24*time.Hour {
			ctx, cancel := context.WithTimeout(a.ctx, 2*time.Minute)
			err := c.eng.RefreshCommunity(ctx, c.uex)
			cancel()
			last = time.Now()
			if err != nil {
				a.log.infof("community data: %v", err)
			}
		}
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}

// publishCargo puts a view into the state tree and sends the messages that
// changed to the clients that asked for cargo. It runs only on cargo's
// goroutine (OnView), so views go out in order and c.on needs no lock.
func (a *App) publishCargo(v *cargo.View) {
	c := a.cargo
	if c == nil {
		return // still in setup: Run publishes again
	}
	on := a.cfg.Get().Cargo.On
	if !on {
		if c.on {
			a.store.SetCargo(nil)
			c.on = false
		}
		return
	}
	leaves := make(map[string][]byte, len(v.Leaves))
	for k, b := range v.Leaves {
		leaves[k] = b
	}
	a.store.SetCargo(leaves)
	c.on = true
	c.msgMu.Lock()
	var send [][]byte
	for _, name := range cargo.Messages {
		b := v.Messages[name]
		if !bytes.Equal(b, c.msgs[name]) {
			c.msgs[name] = b
			send = append(send, b)
		}
	}
	c.msgMu.Unlock()
	for _, b := range send {
		a.sendCargo(b)
	}
}

// sendCargo sends a message to every client that asked for cargo.
func (a *App) sendCargo(b []byte) {
	a.sessMu.Lock()
	defer a.sessMu.Unlock()
	for _, s := range a.sessions {
		s.mu.Lock()
		ok := s.hello && s.wantCargo
		s.mu.Unlock()
		if ok {
			_ = s.c.SendRaw(b)
		}
	}
}

// cargoHello sends a client that asked for cargo the current messages.
func (a *App) cargoHello(s *session) {
	c := a.cargo
	if c == nil || !a.cfg.Get().Cargo.On {
		return
	}
	c.msgMu.Lock()
	var out [][]byte
	for _, name := range cargo.Messages {
		if b := c.msgs[name]; b != nil {
			out = append(out, b)
		}
	}
	c.msgMu.Unlock()
	for _, b := range out {
		_ = s.c.SendRaw(b)
	}
}

// cargoMessage runs a client's cargo command and answers `cack`. Commands
// are the player's own inputs; none of them presses anything.
func (a *App) cargoMessage(s *session, data []byte, n json.RawMessage) {
	reply := func(ok bool, err string, out any) {
		b, _ := json.Marshal(struct {
			T    string          `json:"t"`
			N    json.RawMessage `json:"n"`
			OK   bool            `json:"ok"`
			Err  string          `json:"err,omitempty"`
			Data any             `json:"data,omitempty"`
		}{"cack", json.RawMessage(rawOrNull(n)), ok, err, out})
		_ = s.c.SendRaw(b)
	}
	c := a.cargo
	if c == nil || !a.cfg.Get().Cargo.On {
		reply(false, "off", nil)
		return
	}
	var cmd cargo.Command
	if err := json.Unmarshal(data, &cmd); err != nil {
		reply(false, "bad", nil)
		return
	}
	cmd.Src = "player"
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	out, err := c.eng.Do(ctx, cmd)
	if err != nil {
		reply(false, err.Error(), nil)
		return
	}
	reply(true, "", out)
}

// ---------- MCP backend (mcp.Backend): read, propose, note; nothing else ----------

func (a *App) CargoView() *cargo.View {
	if a.cargo == nil {
		return nil
	}
	return a.cargo.eng.View()
}

func (a *App) CheckOffer(o cargo.Offer) (cargo.OfferResult, error) { return a.cargo.eng.CheckOffer(o) }

func (a *App) Recover(as cargo.Assume) ([]cargo.RecoveryOption, error) {
	return a.cargo.eng.Recover(as)
}

func (a *App) Legs(from, to, class string) (cargo.LegEstimate, error) {
	return a.cargo.eng.Legs(from, to, class)
}

func (a *App) EvaluateOrder(tags []string) (map[string]any, []cargo.PinEvent, error) {
	return a.cargo.eng.EvaluateOrder(tags)
}

func (a *App) Propose(kind, summary string, data any) (string, error) {
	return a.cargo.eng.Propose(kind, summary, data)
}

func (a *App) Note(text, about string) (string, error) { return a.cargo.eng.Note(text, about) }

func (a *App) StateJSON() []byte { return a.store.Snapshot() }

func (a *App) assistantSwitches() mcp.Switches {
	s := a.cfg.Get().Assistant
	return mcp.Switches{Run: s.Run, Location: s.Location, Wallet: s.Wallet, Player: s.Player, Propose: s.Propose}
}

// ---------- the assistant's token ----------

func hashAssistantToken(t string) string {
	h := sha256.Sum256([]byte("spoolup-assistant:" + t))
	return hex.EncodeToString(h[:])
}

type assistantFile struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
	URL   string `json:"url"`
}

// writeAssistantFile keeps assistant.json in step with the setting: with
// the assistant on, the port and token SpoolUp.exe --mcp (or an MCP client
// on this PC) connects with; off, no file and no token. fresh mints a new
// token (turning it on).
func (a *App) writeAssistantFile(fresh bool) error {
	path := filepath.Join(a.cfg.Dir(), AssistantFile)
	cfg := a.cfg.Get()
	if !cfg.Assistant.On {
		if cfg.Assistant.TokenHash != "" {
			_, _ = a.cfg.Update(func(c *config.Config) { c.Assistant.TokenHash = "" })
		}
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var cur assistantFile
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &cur)
	}
	if fresh || cur.Token == "" || hashAssistantToken(cur.Token) != cfg.Assistant.TokenHash {
		cur.Token = hex16() + hex16()
		if _, err := a.cfg.Update(func(c *config.Config) { c.Assistant.TokenHash = hashAssistantToken(cur.Token) }); err != nil {
			return err
		}
	}
	cur.Port = a.port
	cur.URL = "http://127.0.0.1:" + strconv.Itoa(a.port) + "/mcp"
	b, _ := json.MarshalIndent(cur, "", "  ")
	return config.WriteFileAtomic(path, append(b, '\n'), 0o600)
}

// authorizeMCP: this PC only, the assistant on, and its token.
func (a *App) authorizeMCP(r *http.Request) (int, string) {
	if !web.IsLoopback(r) {
		return http.StatusForbidden, "This only answers on the PC SpoolUp runs on."
	}
	cfg := a.cfg.Get()
	if !cfg.Assistant.On || cfg.Assistant.TokenHash == "" {
		return http.StatusForbidden, "The assistant is off in SpoolUp (Settings > Assistant)."
	}
	if !a.devices.Allow(r.RemoteAddr) {
		return http.StatusTooManyRequests, "Too many tries."
	}
	tok := auth.Token(r)
	want, _ := hex.DecodeString(cfg.Assistant.TokenHash)
	got, _ := hex.DecodeString(hashAssistantToken(tok))
	if tok == "" || subtle.ConstantTimeCompare(want, got) != 1 {
		a.devices.Fail(r.RemoteAddr)
		return http.StatusUnauthorized, "Wrong or missing assistant token."
	}
	return 0, ""
}

func (a *App) mcpHandler() http.Handler {
	if a.cargo == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			web.Error(w, http.StatusServiceUnavailable, "SpoolUp Cargo is off.")
		})
	}
	return a.cargo.mcp.HTTP(a.authorizeMCP)
}

// ---------- HTTP routes ----------

// Bodies these routes take are bigger than a settings change.
var bodyLimits = map[string]int64{
	"/api/cargo/fleet":         1 << 20,
	"/api/bridge/cargo/import": 64 << 20,
	"/mcp":                     1 << 20,
}

// cargoFleet imports a fleet file a paired device uploads (its token, as
// for every data route).
func (a *App) cargoFleet(w http.ResponseWriter, r *http.Request) {
	if _, err := a.devices.CheckFrom(r.RemoteAddr, auth.Token(r)); err != nil {
		if errors.Is(err, auth.ErrRateLimited) {
			web.Error(w, http.StatusTooManyRequests, "Too many tries. Wait a minute and try again.")
			return
		}
		web.Error(w, http.StatusUnauthorized, "This device isn't paired with this PC.")
		return
	}
	if a.cargo == nil {
		web.Error(w, http.StatusServiceUnavailable, "SpoolUp Cargo is off.")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		web.Error(w, http.StatusRequestEntityTooLarge, "That file is too large.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	out, err := a.cargo.eng.Do(ctx, cargo.Command{Op: "fleet", Do: "import", Format: r.URL.Query().Get("format"), Text: string(body), Src: "player"})
	if err != nil {
		web.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	web.JSON(w, http.StatusOK, out)
}

// exportSelect narrows an export to one run, or to a route's places, legs
// and preferences.
func (a *App) exportSelect(scope, run string) func(e *store.Entity) bool {
	if scope != "run" || run == "" {
		return nil
	}
	st := a.cargo.st
	contracts := map[string]bool{}
	st.Each(store.KContract, func(e *store.Entity) bool {
		if e.Str("run") == run {
			contracts[e.ID] = true
		}
		return true
	})
	return func(e *store.Entity) bool {
		switch e.Kind {
		case store.KRun:
			return e.ID == run
		case store.KContract:
			return contracts[e.ID]
		case store.KLine, store.KPayout:
			return contracts[e.Str("contract")]
		case store.KStop:
			return e.Str("run") == run
		}
		return true
	}
}

// bridgeCargoExport downloads a bundle (this PC only).
func (a *App) bridgeCargoExport(w http.ResponseWriter, r *http.Request) {
	if a.cargo == nil {
		web.Error(w, http.StatusServiceUnavailable, "SpoolUp Cargo is off.")
		return
	}
	q := r.URL.Query()
	on := func(k string) bool { return q.Get(k) == "1" || q.Get(k) == "true" }
	scope := q.Get("scope")
	if scope == "" {
		scope = "all"
	}
	run := q.Get("run")
	if scope == "run" && run == "" {
		if v := a.cargo.eng.View(); v != nil && v.Run != nil {
			run = v.Run.ID
		}
	}
	var buf bytes.Buffer
	m, err := a.cargo.st.Export(&buf, store.ExportOptions{Scope: scope, Select: a.exportSelect(scope, run), Core: Version,
		Private: store.PrivateSwitches{Player: on("player"), Wallet: on("wallet"), Notes: on("notes")}})
	if err != nil {
		web.Error(w, http.StatusInternalServerError, "The export failed: "+plainErr(err))
		return
	}
	name := fmt.Sprintf("spoolup-%s-%s%s", scope, time.Now().Format("20060102-1504"), store.BundleExt)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("X-SpoolUp-Entities", strconv.Itoa(m.Count))
	_, _ = w.Write(buf.Bytes())
}

// bridgeCargoImport reads a bundle (this PC only): ?dry=1 reports what it
// would do; choices (JSON in the query) settle ties.
func (a *App) bridgeCargoImport(w http.ResponseWriter, r *http.Request) {
	if !web.IsLoopback(r) {
		web.Error(w, http.StatusForbidden, "This only answers on the PC SpoolUp runs on.")
		return
	}
	if o := r.Header.Get("Origin"); o != "" {
		if u, err := url.Parse(o); err != nil || !strings.EqualFold(u.Host, r.Host) {
			web.Error(w, http.StatusForbidden, "Refused: the request came from another site.")
			return
		}
	}
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/zip" && ct != "application/octet-stream" {
		web.Error(w, http.StatusUnsupportedMediaType, "Send the .spoolup file as application/zip.")
		return
	}
	if a.cargo == nil {
		web.Error(w, http.StatusServiceUnavailable, "SpoolUp Cargo is off.")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		web.Error(w, http.StatusRequestEntityTooLarge, "That file is too large.")
		return
	}
	var choices map[string]string
	if c := r.URL.Query().Get("choices"); c != "" {
		_ = json.Unmarshal([]byte(c), &choices)
	}
	dry := r.URL.Query().Get("dry") == "1"
	rep, err := a.cargo.st.Import(bytes.NewReader(body), int64(len(body)), store.ImportOptions{DryRun: dry, Choices: choices})
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, store.ErrNewerBundle) {
			status = http.StatusConflict
		}
		web.JSON(w, status, map[string]any{"error": err.Error(), "report": rep})
		return
	}
	if rep.Applied {
		a.log.infof("cargo: imported a bundle: %d added, %d fields taken", len(rep.Added), len(rep.Taken))
		a.cargoReload()
	}
	web.JSON(w, http.StatusOK, rep)
}

// bridgeCargoUndo takes an import back.
func (a *App) bridgeCargoUndo(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Src string `json:"src"`
	}
	if !readBody(w, r, &b) {
		return
	}
	if a.cargo == nil {
		web.Error(w, http.StatusServiceUnavailable, "SpoolUp Cargo is off.")
		return
	}
	n, err := a.cargo.st.UndoImport(b.Src, time.Now().UnixMilli())
	if err != nil {
		web.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	a.cargoReload()
	web.JSON(w, http.StatusOK, map[string]int{"events": n})
}

// cargoReload lets the engine see what an import changed.
func (a *App) cargoReload() {
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	_, _ = a.cargo.eng.Do(ctx, cargo.Command{Op: "reload"})
}
