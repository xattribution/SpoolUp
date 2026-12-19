package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestFreshInstall(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := s.Get()
	if c.Port != 8765 || !c.Discoverable || !c.UpdateCheck || c.PCName == "" {
		t.Errorf("defaults wrong: %+v", c)
	}
	if len(c.PCID) != 24 {
		t.Errorf("PCID %q is not 96-bit hex", c.PCID)
	}
	// The id is generated once and kept.
	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s2.Get().PCID != c.PCID {
		t.Errorf("PCID changed between starts")
	}
	if _, err := os.Stat(filepath.Join(dir, FileName)); err != nil {
		t.Errorf("file not written: %v", err)
	}
}

func TestCorruptFileIsKeptAside(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	os.WriteFile(path, []byte(`{"port": 9000,`), 0o600)
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Get().Port != DefaultPort {
		t.Errorf("corrupt file not replaced by defaults")
	}
	bad, _ := filepath.Glob(filepath.Join(dir, "config.bad-*.json"))
	if len(bad) != 1 {
		t.Fatalf("bad copies: %v", bad)
	}
	if b, _ := os.ReadFile(bad[0]); string(b) != `{"port": 9000,` {
		t.Errorf("bad copy changed: %q", b)
	}
}

func TestPartialFileKeepsDefaultsAndUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	os.WriteFile(path, []byte("\xef\xbb\xbf"+`{"port": 9001, "pcId": "abc", "future": {"x": [1,2]}, "lights": {"hue": true}}`), 0o600)
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := s.Get()
	if c.Port != 9001 || c.PCID != "abc" || !c.Discoverable || string(c.Lights) != `{"hue": true}` {
		t.Errorf("load wrong: %+v", c)
	}
	if _, err := s.Update(func(c *Config) { c.Language = "de" }); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	b, _ := os.ReadFile(path)
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["language"] != "de" || m["future"] == nil || m["lights"] == nil {
		t.Errorf("saved file lost something: %s", b)
	}
}

func TestNormalize(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, FileName), []byte(`{"port": 70000, "pcName": "  "}`), 0o600)
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c := s.Get(); c.Port != DefaultPort || c.PCName == "" {
		t.Errorf("not repaired: %+v", c)
	}
	c, _ := s.Update(func(c *Config) { c.Port = -1; c.PCID = "" })
	if c.Port != DefaultPort || c.PCID == "" {
		t.Errorf("update not repaired: %+v", c)
	}
}

func TestUpdateSubscribersAndCopies(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	cancel := s.Subscribe(func(old, new Config) { calls = append(calls, old.Theme+">"+new.Theme) })
	s.Subscribe(func(old, new Config) { calls = append(calls, "second") })
	s.Update(func(c *Config) { c.Theme = "mfd" })
	cancel()
	s.Update(func(c *Config) { c.Theme = "x" })
	if strings.Join(calls, ",") != "hud>mfd,second,second" {
		t.Errorf("calls %v", calls)
	}
	// Get hands out copies.
	s.Update(func(c *Config) { c.Lights = json.RawMessage(`{"a":1}`) })
	g := s.Get()
	g.Lights[2] = 'Z'
	if string(s.Get().Lights) != `{"a":1}` {
		t.Errorf("Get shares memory")
	}
}

func TestConcurrentUpdates(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.Update(func(c *Config) { c.Port++ })
			_ = s.Get()
		}()
	}
	wg.Wait()
	if got := s.Get().Port; got != DefaultPort+20 {
		t.Errorf("port %d after 20 increments", got)
	}
	s2, _ := Open(s.Dir())
	if s2.Get().Port != DefaultPort+20 {
		t.Errorf("file holds %d", s2.Get().Port)
	}
}

func TestLocalFile(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.WriteLocal(8765, "tok"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(s.Dir(), LocalFileName))
	if err != nil || strings.TrimSpace(string(b)) != `{"port":8765,"token":"tok"}` {
		t.Errorf("local.json %q %v", b, err)
	}
	if err := s.RemoveLocal(); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveLocal(); err != nil {
		t.Errorf("second remove: %v", err)
	}
	// No temp files left behind by the atomic writes.
	left, _ := filepath.Glob(filepath.Join(s.Dir(), "*.tmp"))
	if len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
}
