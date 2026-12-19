package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"spoolup/internal/hub"
)

// fakeCore accepts one token at a time, answers hello and echoes heartbeats.
type fakeCore struct {
	srv    *httptest.Server
	token  atomic.Value
	hellos atomic.Int32
	mu     sync.Mutex
	last   *hub.Client
	acts   []string
}

func newFakeCore(t *testing.T, token string) *fakeCore {
	f := &fakeCore{}
	f.token.Store(token)
	h := hub.New(hub.Options{
		Authenticate: func(r *http.Request) (string, any, error) {
			if r.URL.Query().Get("k") != f.token.Load().(string) {
				return "", nil, hub.ErrUnauthorized
			}
			return "sd", nil, nil
		},
		OnOpen: func(c *hub.Client) { f.mu.Lock(); f.last = c; f.mu.Unlock() },
		OnMessage: func(c *hub.Client, data []byte) {
			var m map[string]any
			json.Unmarshal(data, &m)
			switch m["t"] {
			case "hello":
				if m["kind"] != "streamdeck" || m["catalog"] != true {
					t.Errorf("hello: %v", m)
				}
				f.hellos.Add(1)
				c.SendRaw([]byte(`{"t":"hello","v":3}`))
				c.SendRaw([]byte(`{"t":"snap","s":{"link":{"telemetry":"live"}},"alerts":[]}`))
			case "hb":
				c.SendRaw(data)
			case "act":
				f.mu.Lock()
				f.acts = append(f.acts, m["id"].(string)+" "+m["ph"].(string))
				f.mu.Unlock()
			}
		},
	})
	f.srv = httptest.NewServer(h)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeCore) port() int {
	p, _ := strconv.Atoi(f.srv.URL[strings.LastIndex(f.srv.URL, ":")+1:])
	return p
}

func writeLocal(t *testing.T, path string, port int, token string) {
	raw, _ := json.Marshal(map[string]any{"port": port, "token": token})
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

type events struct {
	mu sync.Mutex
	ev []Event
}

func (e *events) add(ev Event) { e.mu.Lock(); e.ev = append(e.ev, ev); e.mu.Unlock() }
func (e *events) count(k EventKind) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, x := range e.ev {
		if x.Kind == k {
			n++
		}
	}
	return n
}

func waitUntil(t *testing.T, what string, d time.Duration, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("never: %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestZeroSetupLink(t *testing.T) {
	fc := newFakeCore(t, "new-token")
	local := filepath.Join(t.TempDir(), "local.json")
	var ev events
	c := New(Options{LocalFile: local, OnEvent: ev.add})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Run(ctx)

	// SpoolUp isn't running yet: no file, no connection, no fuss
	time.Sleep(400 * time.Millisecond)
	if c.Online() {
		t.Fatal("online without a local.json")
	}
	if _, err := c.Act("x", "tap"); err == nil {
		t.Fatal("an act went out with no link")
	}
	// a stale file from the last run: the token is refused
	writeLocal(t, local, fc.port(), "old-token")
	time.Sleep(600 * time.Millisecond)
	if c.Online() {
		t.Fatal("online with a refused token")
	}
	// the core started and wrote its new token: picked up on the next try
	writeLocal(t, local, fc.port(), "new-token")
	waitUntil(t, "connected", 8*time.Second, c.Online)
	waitUntil(t, "a snapshot", 3*time.Second, func() bool { return ev.count(Message) >= 2 })
	if fc.hellos.Load() != 1 {
		t.Fatalf("%d hellos", fc.hellos.Load())
	}
	waitUntil(t, "a heartbeat round trip", 4*time.Second, func() bool { return ev.count(RTT) >= 1 })

	if _, err := c.Act("v_toggle_landing_system", "tap"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the act", 2*time.Second, func() bool { fc.mu.Lock(); defer fc.mu.Unlock(); return len(fc.acts) == 1 })

	// the core revokes the token and restarts with a new one
	fc.token.Store("third-token")
	writeLocal(t, local, fc.port(), "third-token")
	fc.mu.Lock()
	fc.last.Close(4401, "revoked")
	fc.mu.Unlock()
	waitUntil(t, "disconnected", 3*time.Second, func() bool { return ev.count(Disconnected) >= 1 })
	waitUntil(t, "reconnected", 8*time.Second, func() bool { return fc.hellos.Load() == 2 && c.Online() })
}
