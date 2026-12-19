// Package config keeps SpoolUp's settings: a JSON file in the player's
// config folder (%APPDATA%\SpoolUp\config.json on Windows), read once at start
// and rewritten atomically on every change.
//
// The file is the player's, so loading never fails on its content: a corrupt
// file is set aside as config.bad-<time>.json and SpoolUp starts with
// defaults, and keys this version doesn't know are kept on save so a downgrade
// or a newer build's settings survive a round trip.
package config

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	FileName      = "config.json"
	LocalFileName = "local.json"
	DefaultPort   = 8765
)

// Config is every setting. Add a field with its default in Defaults; the JSON
// name is the file's key and must never change once released.
type Config struct {
	Port         int    `json:"port"`
	PCName       string `json:"pcName"`       // shown on decks and in discovery
	PCID         string `json:"pcId"`         // stable identity decks remember the PC by
	Discoverable bool   `json:"discoverable"` // answer DNS-SD on the LAN
	Language     string `json:"language"`     // "" follows Windows
	Theme        string `json:"theme"`        // the deck's default theme
	GameDir      string `json:"gameDir"`      // Star Citizen folder override, "" finds it
	UpdateCheck  bool   `json:"updateCheck"`  // the one outgoing call, to GitHub
	Autostart    bool   `json:"autostart"`    // start with Windows (the Run key mirrors it)
	// FirewallRule is the executable an inbound firewall rule was last seen for: that one
	// listens on the network from the start without asking Windows again.
	FirewallRule string `json:"firewallRule,omitempty"`
	// Window is where SpoolUp's window was last, nil before it was ever moved.
	Window *Window `json:"window,omitempty"`
	// Lights is owned by the lighting outputs; kept raw so this package needn't
	// know their shape.
	Lights json.RawMessage `json:"lights,omitempty"`
	// Cargo is SpoolUp Cargo; Assistant the local MCP server that lets an
	// assistant the player chose read it.
	Cargo     Cargo     `json:"cargo"`
	Assistant Assistant `json:"assistant"`

	// extra holds keys this version doesn't know, written back unchanged.
	extra map[string]json.RawMessage
}

// Cargo is SpoolUp Cargo's settings.
type Cargo struct {
	On        bool   `json:"on"`        // track contracts and plan runs
	Log       bool   `json:"log"`       // read Game.log's contract notices
	Wallet    bool   `json:"wallet"`    // read the balance to reconcile payouts
	Community bool   `json:"community"` // fetch community trade data (UEX): off until turned on
	UEXToken  string `json:"uexToken,omitempty"`
}

// Assistant is the MCP server's switches. Off until the player turns it on;
// each category is what an enabled assistant may read (or, for Propose, do:
// propose and write notes).
type Assistant struct {
	On       bool `json:"on"`
	Run      bool `json:"run"`      // run, manifest, plan, legs, fleet, preferences
	Location bool `json:"location"` // where the player is, quantum state
	Wallet   bool `json:"wallet"`   // balance, pay, payouts, aUEC/h
	Player   bool `json:"player"`   // the player's handle
	Propose  bool `json:"propose"`  // proposals and notes
	// TokenHash is the hash of the token an assistant connects with
	// (assistant.json holds the token itself for SpoolUp.exe --mcp).
	TokenHash string `json:"tokenHash,omitempty"`
}

// Window is the window's restored (not maximized) rectangle in screen pixels,
// with the DPI it was measured at, so a change of display scale doesn't
// leave it tiny or huge.
type Window struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	W         int  `json:"w"`
	H         int  `json:"h"`
	DPI       int  `json:"dpi"`
	Maximized bool `json:"maximized,omitempty"`
}

// Defaults returns the settings of a fresh install. PCID is left empty: Open
// generates it once and saves it.
func Defaults() Config {
	return Config{
		Port:         DefaultPort,
		PCName:       defaultPCName(),
		Discoverable: true,
		Theme:        "hud",
		UpdateCheck:  true,
		Cargo:        Cargo{On: true, Log: true, Wallet: true},
		Assistant:    Assistant{Run: true, Location: true, Propose: true},
	}
}

func defaultPCName() string {
	if h, err := os.Hostname(); err == nil && strings.TrimSpace(h) != "" {
		return strings.TrimSpace(h)
	}
	return "SpoolUp PC"
}

// NewPCID returns a random 96-bit id in hex.
func NewPCID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported systems
	}
	return hex.EncodeToString(b)
}

// clone returns a copy that shares no memory with c.
func (c Config) clone() Config {
	out := c
	if c.Window != nil {
		w := *c.Window
		out.Window = &w
	}
	if c.Lights != nil {
		out.Lights = append(json.RawMessage(nil), c.Lights...)
	}
	if c.extra != nil {
		out.extra = make(map[string]json.RawMessage, len(c.extra))
		for k, v := range c.extra {
			out.extra[k] = append(json.RawMessage(nil), v...)
		}
	}
	return out
}

// normalize repairs values a hand edit could break, so the rest of SpoolUp can
// trust them.
func (c *Config) normalize() {
	if c.Port < 1 || c.Port > 65535 {
		c.Port = DefaultPort
	}
	c.PCName = strings.TrimSpace(c.PCName)
	if c.PCName == "" {
		c.PCName = defaultPCName()
	}
	if len(c.Lights) > 0 && !json.Valid(c.Lights) {
		c.Lights = nil
	}
	if len(c.Lights) > 0 && string(bytes.TrimSpace(c.Lights)) == "null" {
		c.Lights = nil
	}
}

// plainConfig has Config's fields without its JSON methods.
type plainConfig Config

// MarshalJSON writes the known fields and the unknown keys kept from the file.
func (c Config) MarshalJSON() ([]byte, error) {
	known, err := json.Marshal(plainConfig(c))
	if err != nil || len(c.extra) == 0 {
		return known, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(known, &m); err != nil {
		return nil, err
	}
	for k, v := range c.extra {
		if _, ok := m[k]; !ok {
			m[k] = v
		}
	}
	return json.Marshal(m)
}

// UnmarshalJSON reads over the values already in c (so absent keys keep their
// defaults) and keeps keys it doesn't know.
func (c *Config) UnmarshalJSON(data []byte) error {
	if err := json.Unmarshal(data, (*plainConfig)(c)); err != nil {
		return err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	known := knownKeys()
	c.extra = nil
	for k, v := range m {
		if !known[k] {
			if c.extra == nil {
				c.extra = map[string]json.RawMessage{}
			}
			c.extra[k] = v
		}
	}
	return nil
}

var knownKeys = sync.OnceValue(func() map[string]bool {
	b, _ := json.Marshal(struct {
		plainConfig
		Lights int `json:"lights"` // present even though omitempty
	}{})
	var m map[string]json.RawMessage
	_ = json.Unmarshal(b, &m)
	keys := map[string]bool{}
	for k := range m {
		keys[k] = true
	}
	return keys
})

// Store holds the settings in memory and on disk. Safe for concurrent use.
type Store struct {
	dir  string
	now  func() time.Time
	mu   sync.Mutex // guards cfg and the file
	cfg  Config
	subs struct {
		sync.Mutex
		next int
		m    map[int]func(old, new Config)
	}
}

// DefaultDir is %APPDATA%\SpoolUp on Windows (os.UserConfigDir elsewhere).
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "SpoolUp"), nil
}

// Open loads the settings in dir ("" for DefaultDir), creating the folder and
// the file as needed. Only a folder that can't be created or written is an
// error; a missing or corrupt file gives defaults.
func Open(dir string) (*Store, error) {
	if dir == "" {
		d, err := DefaultDir()
		if err != nil {
			return nil, err
		}
		dir = d
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, now: time.Now}
	s.subs.m = map[int]func(old, new Config){}
	cfg, dirty, err := load(filepath.Join(dir, FileName), s.now)
	if err != nil {
		return nil, err
	}
	if cfg.PCID == "" {
		cfg.PCID = NewPCID()
		dirty = true
	}
	s.cfg = cfg
	if dirty {
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// load reads path over the defaults. dirty is true when the file should be
// (re)written: it was missing, corrupt, or needed repair.
func load(path string, now func() time.Time) (cfg Config, dirty bool, err error) {
	cfg = Defaults()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, true, nil
	}
	if err != nil {
		return cfg, false, err
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) // Notepad's BOM
	parsed := cfg
	if err := json.Unmarshal(data, &parsed); err != nil {
		// Keep the player's file for them to look at, and start clean.
		bad := filepath.Join(filepath.Dir(path), "config.bad-"+now().Format("20060102-150405")+".json")
		if rerr := os.Rename(path, bad); rerr != nil {
			return cfg, false, fmt.Errorf("config: %s is unreadable (%v) and can't be moved aside: %w", path, err, rerr)
		}
		return cfg, true, nil
	}
	before, _ := json.Marshal(parsed)
	parsed.normalize()
	after, _ := json.Marshal(parsed)
	return parsed, !bytes.Equal(before, after), nil
}

// Dir is the folder the settings live in; other stores (devices) use it too.
func (s *Store) Dir() string { return s.dir }

// Path is the settings file.
func (s *Store) Path() string { return filepath.Join(s.dir, FileName) }

// Get returns a copy of the current settings.
func (s *Store) Get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.clone()
}

// Update changes the settings with fn, saves them and tells subscribers. The
// change takes effect even when saving fails (the error says so), so a full
// disk doesn't stop the player changing a setting for this session.
func (s *Store) Update(fn func(*Config)) (Config, error) {
	s.mu.Lock()
	old := s.cfg.clone()
	next := s.cfg.clone()
	fn(&next)
	next.normalize()
	if next.PCID == "" {
		next.PCID = old.PCID // the identity decks know this PC by isn't editable away
	}
	s.cfg = next
	err := s.saveLocked()
	cur := s.cfg.clone()
	s.mu.Unlock()

	s.subs.Lock()
	subs := make([]func(old, new Config), 0, len(s.subs.m))
	for id := 0; id < s.subs.next; id++ {
		if f, ok := s.subs.m[id]; ok {
			subs = append(subs, f)
		}
	}
	s.subs.Unlock()
	for _, f := range subs {
		f(old.clone(), cur.clone())
	}
	return cur, err
}

// Subscribe calls fn after every Update, in subscription order, with copies of
// the settings before and after. The returned func unsubscribes.
func (s *Store) Subscribe(fn func(old, new Config)) (cancel func()) {
	s.subs.Lock()
	id := s.subs.next
	s.subs.next++
	s.subs.m[id] = fn
	s.subs.Unlock()
	return func() {
		s.subs.Lock()
		delete(s.subs.m, id)
		s.subs.Unlock()
	}
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(s.Path(), append(data, '\n'), 0o600)
}

// Local is what local.json holds for clients on this PC (PROTOCOL §1.3).
type Local struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

// WriteLocal writes local.json next to the settings. The folder is in the
// player's profile, which only their Windows account can read; the file
// itself is written 0600 for other systems.
func (s *Store) WriteLocal(port int, token string) error {
	data, err := json.Marshal(Local{Port: port, Token: token})
	if err != nil {
		return err
	}
	return WriteFileAtomic(filepath.Join(s.dir, LocalFileName), append(data, '\n'), 0o600)
}

// RemoveLocal deletes local.json, so local clients don't keep trying a core
// that has quit.
func (s *Store) RemoveLocal() error {
	err := os.Remove(filepath.Join(s.dir, LocalFileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// WriteFileAtomic writes data to a temporary file in path's folder and renames
// it over path, so a crash or power cut leaves the old file or the new one,
// never half of each.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(tmp)
		}
	}()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, perm); err != nil {
		return err
	}
	// Windows refuses to replace a file another process (an editor, a virus
	// scanner) briefly holds open; that passes within moments.
	for attempt := 0; ; attempt++ {
		err = os.Rename(tmp, path)
		if err == nil || attempt == 4 {
			break
		}
		time.Sleep(time.Duration(20<<attempt) * time.Millisecond)
	}
	if err != nil {
		return err
	}
	ok = true
	return nil
}
