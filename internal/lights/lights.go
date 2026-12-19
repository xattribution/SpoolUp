// Package lights makes the player's room lights and RGB peripherals follow the
// game: calm in an armistice zone, a violet shimmer in quantum, a red wash
// under attack, a soft flash when hit.
//
// It only shows things. It never presses a key, talks only to devices on the
// player's own network or PC that the player added, and does nothing until an
// output is added. When the game goes offline or SpoolUp quits, every output
// puts back what was there before (Hue, WLED, Home Assistant, Govee) or lets go
// (Chroma, OpenRGB), so a room is never left stuck red.
//
// One engine turns the app's Signal into a color over time (scene.go); each
// output has its own goroutine that renders that color at its device's pace
// and sends it (runner.go), so a slow or dead device never delays the others
// or Apply.
//
// Settings live in lights.json in the data folder:
//
//	{
//	  "calm": false,            // steady colors only: no flashes, pulses or breathing
//	  "palette": {"flight": {"color": "#1438ff", "level": 0.55}, ...},
//	  "outputs": [{"id": "wled-1a2b3c", "kind": "wled", "host": "192.168.1.20", ...}]
//	}
//
// Tokens (the Hue key, Home Assistant's token) are kept only in that file;
// Status and Outputs never return them and nothing logs them.
package lights

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// FileName is the settings file in Options.Dir.
const FileName = "lights.json"

// Signal is what the app knows about the game, sent on every change.
type Signal struct {
	Severity string  `json:"severity"` // "", info, caution, warning, critical
	Context  string  `json:"context"`  // offline, idle, armistice, flight, quantum, combat, onfoot, dead
	Hit      bool    `json:"hit"`      // true while a hit is being reported; a rising edge flashes
	Shields  float64 `json:"shields"`  // 0..1, -1 unknown
}

// Output is one output in Status.
type Output struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Error   string `json:"error"`
	Enabled bool   `json:"enabled"`
}

// Status is every output's health and the scene showing. Mode is the palette
// key on the lights ("flight", "critical", ...) or "off" when they are
// handed back.
type Status struct {
	Outputs []Output `json:"outputs"`
	Mode    string   `json:"mode"`
}

// Found is a device Discover saw.
type Found struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Host string `json:"host"`
	Port int    `json:"port"`
}

// Config is one output's settings.
type Config struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Name       string   `json:"name"`
	Host       string   `json:"host"`
	Port       int      `json:"port"`
	URL        string   `json:"url"`
	Token      string   `json:"token"`
	Entities   []string `json:"entities"`
	Enabled    bool     `json:"enabled"`
	Brightness float64  `json:"brightness"` // 0..1 scale on everything this output shows; 0 means 1
}

// Options configures New.
type Options struct {
	Dir  string // data folder; lights.json lives here
	Logf func(string, ...any)
}

// ErrHueLinkButton is Save's answer while the Hue bridge waits for its button.
var ErrHueLinkButton = errors.New("Press the round button on the Hue bridge, then try again")

var errClosed = errors.New("the lights are shut down")

type fileData struct {
	Version int             `json:"version"`
	Calm    bool            `json:"calm"`
	Palette map[string]Look `json:"palette,omitempty"`
	Outputs []Config        `json:"outputs"`
}

// Manager runs the outputs. All methods are safe for concurrent use.
type Manager struct {
	opts Options
	logf func(string, ...any)
	env  *env
	eng  *engine
	now  func() time.Time

	mu      sync.Mutex
	file    fileData
	runners map[string]*runner
	closed  bool

	// sources is what Discover runs; tests swap it.
	sources []func(context.Context) ([]Found, error)
}

// New loads lights.json (a missing or broken file starts empty) and starts the
// outputs. Lights stay untouched until Apply says the game is running.
func New(opts Options) *Manager {
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	m := &Manager{
		opts:    opts,
		logf:    logf,
		env:     &env{huePace: &pacer{gap: 200 * time.Millisecond}},
		now:     time.Now,
		runners: map[string]*runner{},
	}
	m.sources = defaultSources()
	m.file = m.load()
	pal, errs := compilePalette(m.file.Palette)
	for _, err := range errs {
		logf("lights: %v (using the default)", err)
	}
	m.eng = newEngine(pal, m.file.Calm)
	for _, c := range m.file.Outputs {
		m.start(c)
	}
	return m
}

func (m *Manager) load() fileData {
	f := fileData{Version: 1}
	if m.opts.Dir == "" {
		return f
	}
	p := filepath.Join(m.opts.Dir, FileName)
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return f
	}
	if err == nil {
		err = json.Unmarshal(b, &f)
	}
	if err != nil {
		bad := filepath.Join(m.opts.Dir, fmt.Sprintf("lights.bad-%d.json", time.Now().Unix()))
		_ = os.Rename(p, bad)
		m.logf("lights: %s couldn't be read (%v); set it aside and started empty", FileName, err)
		return fileData{Version: 1}
	}
	kept := f.Outputs[:0]
	for _, c := range f.Outputs {
		if c, err := normalize(c); err == nil && c.ID != "" {
			kept = append(kept, c)
		} else {
			m.logf("lights: skipping a saved output: %v", err)
		}
	}
	f.Outputs = kept
	return f
}

// persist writes lights.json atomically. Called with m.mu held.
func (m *Manager) persist() error {
	if m.opts.Dir == "" {
		return nil
	}
	if m.file.Palette == nil {
		// Write the whole palette out so the player can find and tune it.
		m.file.Palette = DefaultPalette()
	}
	b, err := json.MarshalIndent(m.file, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(m.opts.Dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(m.opts.Dir, "lights-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.Write(append(b, '\n'))
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(name, filepath.Join(m.opts.Dir, FileName))
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}

var defaultNames = map[string]string{
	"wled": "WLED", "hue": "Hue bridge", "govee": "Govee light", "chroma": "Razer Chroma",
	"openrgb": "OpenRGB", "homeassistant": "Home Assistant",
}

// normalize checks a config and fills its defaults.
func normalize(c Config) (Config, error) {
	c.Kind = strings.ToLower(strings.TrimSpace(c.Kind))
	c.Name = strings.TrimSpace(c.Name)
	c.Host = strings.TrimSpace(c.Host)
	c.URL = strings.TrimSpace(c.URL)
	if _, ok := defaultNames[c.Kind]; !ok {
		return c, fmt.Errorf("unknown light kind %q", c.Kind)
	}
	if c.Name == "" {
		c.Name = defaultNames[c.Kind]
	}
	if c.Port < 0 || c.Port > 65535 {
		return c, errors.New("the port must be between 1 and 65535")
	}
	if c.Brightness <= 0 || c.Brightness > 1 {
		c.Brightness = 1
	}
	ents := c.Entities[:0:0]
	for _, e := range c.Entities {
		if e = strings.TrimSpace(e); e != "" {
			ents = append(ents, e)
		}
	}
	c.Entities = ents
	switch c.Kind {
	case "wled", "hue", "govee":
		if c.Host == "" {
			return c, fmt.Errorf("enter the %s's address", defaultNames[c.Kind])
		}
	case "chroma", "openrgb":
		if c.Host == "" {
			c.Host = "localhost"
		}
	case "homeassistant":
		if !strings.HasPrefix(c.URL, "http://") && !strings.HasPrefix(c.URL, "https://") {
			return c, errors.New("enter Home Assistant's address, like http://homeassistant.local:8123")
		}
		if !isWebhook(c.URL) && c.Token == "" {
			return c, errors.New("paste a Home Assistant long-lived access token")
		}
	}
	return c, nil
}

func newID(kind string) string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return kind + "-" + hex.EncodeToString(b)
}

// start runs an output. Called with m.mu held, or before m is shared.
func (m *Manager) start(c Config) {
	drv, err := newDriver(c, m.env)
	if err != nil {
		m.logf("lights: %s: %v", c.Name, err)
		return
	}
	r := newRunner(c, drv, m.eng, m.logf)
	m.runners[c.ID] = r
	go r.run()
}

// Status is each output's health, in the order they were added.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := Status{Outputs: []Output{}, Mode: m.eng.mode()}
	for _, c := range m.file.Outputs {
		o := Output{ID: c.ID, Kind: c.Kind, Name: c.Name, Enabled: c.Enabled}
		if r := m.runners[c.ID]; r != nil {
			o.OK, o.Error = r.status()
		} else {
			o.Error = "This output couldn't start"
		}
		st.Outputs = append(st.Outputs, o)
	}
	return st
}

// Outputs returns the saved configs with tokens blanked, for an edit form.
// Saving one back with an empty Token keeps the stored token.
func (m *Manager) Outputs() []Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Config, 0, len(m.file.Outputs))
	for _, c := range m.file.Outputs {
		c.Token = ""
		c.Entities = append([]string(nil), c.Entities...)
		if isWebhook(c.URL) {
			c.URL = "" // the webhook id is its secret; an empty URL on Save keeps it
		}
		out = append(out, c)
	}
	return out
}

// Save adds an output (empty ID) or changes one, and returns its ID. A Hue
// output without a key pairs with the bridge first; until its button is
// pressed Save returns ErrHueLinkButton and saves nothing.
func (m *Manager) Save(o Config) (string, error) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return "", errClosed
	}
	idx := -1
	if o.ID != "" {
		for i, c := range m.file.Outputs {
			if c.ID == o.ID {
				idx = i
				break
			}
		}
		if idx < 0 {
			m.mu.Unlock()
			return "", errors.New("there's no such output")
		}
		old := m.file.Outputs[idx]
		if o.Token == "" && o.Kind == old.Kind {
			o.Token = old.Token
		}
		if o.URL == "" && o.Kind == old.Kind {
			o.URL = old.URL
		}
	}
	m.mu.Unlock()

	c, err := normalize(o)
	if err != nil {
		return "", err
	}
	if c.Kind == "hue" && c.Token == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		key, err := huePair(ctx, c)
		cancel()
		if err != nil {
			return "", err
		}
		c.Token = key
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return "", errClosed
	}
	if c.ID == "" {
		c.ID = newID(c.Kind)
		m.file.Outputs = append(m.file.Outputs, c)
	} else {
		idx = -1
		for i, x := range m.file.Outputs {
			if x.ID == c.ID {
				idx = i
			}
		}
		if idx < 0 {
			m.mu.Unlock()
			return "", errors.New("there's no such output")
		}
		m.file.Outputs[idx] = c
	}
	old := m.runners[c.ID]
	delete(m.runners, c.ID)
	err = m.persist()
	m.mu.Unlock()
	if err != nil {
		m.logf("lights: saving %s failed: %v", FileName, err)
	}

	// The old runner hands the device back before the new one takes it.
	if old != nil {
		old.stop()
	}
	m.mu.Lock()
	if !m.closed && m.runners[c.ID] == nil {
		m.start(c)
	}
	m.mu.Unlock()
	if err != nil {
		return c.ID, fmt.Errorf("the output works but couldn't be saved: %v", err)
	}
	return c.ID, nil
}

// Remove hands the output's device back and forgets it.
func (m *Manager) Remove(id string) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return errClosed
	}
	idx := -1
	for i, c := range m.file.Outputs {
		if c.ID == id {
			idx = i
		}
	}
	if idx < 0 {
		m.mu.Unlock()
		return errors.New("there's no such output")
	}
	m.file.Outputs = append(m.file.Outputs[:idx:idx], m.file.Outputs[idx+1:]...)
	r := m.runners[id]
	delete(m.runners, id)
	err := m.persist()
	m.mu.Unlock()
	if r != nil {
		r.stop()
	}
	return err
}

// testScenes are what Test can show.
var testScenes = map[string]string{
	"identify": "identify", "calm": "armistice", "caution": "caution", "warning": "warning", "critical": "critical",
}

// Test shows a scene on one output for a few seconds, then goes back to
// following the game. It returns once the first color was sent (or failed).
func (m *Manager) Test(ctx context.Context, id, scene string) error {
	key, ok := testScenes[scene]
	if !ok {
		return fmt.Errorf("unknown scene %q", scene)
	}
	m.mu.Lock()
	r := m.runners[id]
	closed := m.closed
	m.mu.Unlock()
	if closed {
		return errClosed
	}
	if r == nil {
		return errors.New("there's no such output")
	}
	return r.runTest(ctx, key)
}

// Apply hands the engine a new signal. It never blocks on a device.
func (m *Manager) Apply(sig Signal) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.eng.setSignal(sig, m.now())
	for _, r := range m.runners {
		r.wake()
	}
}

// Calm reports whether steady colors replace every flash, pulse and breath.
func (m *Manager) Calm() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.file.Calm
}

// SetCalm turns calm mode on or off and saves it.
func (m *Manager) SetCalm(on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return errClosed
	}
	m.file.Calm = on
	pal, _ := compilePalette(m.file.Palette)
	m.eng.setPalette(pal, on, m.now())
	for _, r := range m.runners {
		r.wake()
	}
	return m.persist()
}

// Entities lists what an output can drive (Hue rooms and lights, Home
// Assistant lights, Razer device classes), for choosing Config.Entities.
func (m *Manager) Entities(ctx context.Context, id string) ([]Entity, error) {
	m.mu.Lock()
	var cfg *Config
	for _, c := range m.file.Outputs {
		if c.ID == id {
			c := c
			cfg = &c
		}
	}
	m.mu.Unlock()
	if cfg == nil {
		return nil, errors.New("there's no such output")
	}
	// A driver of its own, so this never races the output's goroutine.
	drv, err := newDriver(*cfg, m.env)
	if err != nil {
		return nil, err
	}
	defer drv.Close()
	l, ok := drv.(entityLister)
	if !ok {
		return nil, nil
	}
	return l.Entities(ctx)
}

// Close hands every device back (restoring or releasing it) and stops. It
// waits a few seconds at most.
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	rs := make([]*runner, 0, len(m.runners))
	for _, r := range m.runners {
		rs = append(rs, r)
	}
	m.runners = map[string]*runner{}
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, r := range rs {
		wg.Add(1)
		go func(r *runner) {
			defer wg.Done()
			r.stop()
		}(r)
	}
	wg.Wait()
}

// Discover looks for devices on the network and this PC for about 2.5 s.
func (m *Manager) Discover(ctx context.Context) ([]Found, error) {
	ctx, cancel := context.WithTimeout(ctx, discoverBudget)
	defer cancel()
	type result struct {
		i     int
		found []Found
		err   error
	}
	ch := make(chan result, len(m.sources))
	for i, src := range m.sources {
		go func(i int, src func(context.Context) ([]Found, error)) {
			f, err := src(ctx)
			ch <- result{i, f, err}
		}(i, src)
	}
	// Results in source order, so the same network always lists the same way;
	// a source that overstays the budget is left out rather than waited for.
	results := make([]*result, len(m.sources))
	grace := time.NewTimer(discoverBudget + 300*time.Millisecond)
	defer grace.Stop()
collect:
	for range m.sources {
		select {
		case r := <-ch:
			results[r.i] = &r
		case <-grace.C:
			break collect
		}
	}
	seen := map[string]bool{}
	var out []Found
	var firstErr error
	fails := 0
	for _, r := range results {
		if r == nil || r.err != nil {
			fails++
			if r != nil && firstErr == nil {
				firstErr = r.err
			}
			continue
		}
		for _, f := range r.found {
			k := f.Kind + "|" + strings.ToLower(f.Host) + "|" + fmt.Sprint(f.Port)
			if !seen[k] {
				seen[k] = true
				out = append(out, f)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Name < out[j].Name
	})
	if len(out) == 0 && fails == len(m.sources) && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}
