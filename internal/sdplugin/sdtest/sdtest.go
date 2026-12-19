// Package sdtest is a fake Stream Deck app for tests: a WebSocket server
// that plays the app's side of the plugin protocol. It waits for the
// plugin to register, sends it events (willAppear, keyDown, dialRotate…)
// and records everything the plugin sends back (setImage, setFeedback,
// switchToProfile…).
package sdtest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"spoolup/internal/hub"
	"spoolup/internal/sdplugin/streamdeck"
)

// PluginUUID is the registration UUID the fake app hands the plugin.
const PluginUUID = "FAKE-PLUGIN-UUID"

// App is the fake Stream Deck app.
type App struct {
	t   testing.TB
	srv *httptest.Server

	mu     sync.Mutex
	client *hub.Client
	got    []map[string]any
	wake   chan struct{}
}

// Start listens on a free loopback port.
func Start(t testing.TB) *App {
	a := &App{t: t, wake: make(chan struct{}, 1)}
	h := hub.New(hub.Options{
		Authenticate: func(*http.Request) (string, any, error) { return "plugin", nil, nil },
		OnOpen: func(c *hub.Client) {
			a.mu.Lock()
			a.client = c
			a.mu.Unlock()
		},
		OnMessage: func(c *hub.Client, data []byte) {
			var m map[string]any
			if json.Unmarshal(data, &m) != nil {
				t.Errorf("the plugin sent bad JSON: %q", data)
				return
			}
			a.mu.Lock()
			a.got = append(a.got, m)
			a.mu.Unlock()
			select {
			case a.wake <- struct{}{}:
			default:
			}
		},
		MaxMessage: 4 << 20,
	})
	a.srv = httptest.NewServer(h)
	t.Cleanup(a.srv.Close)
	return a
}

// Args are the launch arguments for a plugin talking to this app.
func (a *App) Args(devices ...streamdeck.Device) streamdeck.Args {
	info := map[string]any{"application": map[string]any{"language": "en", "platform": "windows", "version": "8.0.0"},
		"plugin": map[string]any{"uuid": "com.spoolup.deck", "version": "3.0.0.0"}, "devices": devices}
	raw, _ := json.Marshal(info)
	port := a.srv.URL[strings.LastIndex(a.srv.URL, ":")+1:]
	return streamdeck.Args{Port: port, PluginUUID: PluginUUID, RegisterEvent: "registerPlugin", Info: string(raw)}
}

// Send sends an event to the plugin.
func (a *App) Send(e map[string]any) {
	a.t.Helper()
	a.mu.Lock()
	c := a.client
	a.mu.Unlock()
	if c == nil {
		a.t.Fatal("no plugin connected")
	}
	if err := c.Send(e); err != nil {
		a.t.Fatal(err)
	}
}

// Messages is everything the plugin sent so far.
func (a *App) Messages() []map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]map[string]any(nil), a.got...)
}

// WaitFor waits until a message (counting from index from) matches, and
// returns it and the index after it.
func (a *App) WaitFor(what string, from int, d time.Duration, pred func(m map[string]any) bool) (map[string]any, int) {
	a.t.Helper()
	deadline := time.Now().Add(d)
	for {
		msgs := a.Messages()
		for i := from; i < len(msgs); i++ {
			if pred(msgs[i]) {
				return msgs[i], i + 1
			}
		}
		left := time.Until(deadline)
		if left <= 0 {
			a.t.Fatalf("no %s within %v", what, d)
			return nil, from
		}
		select {
		case <-a.wake:
		case <-time.After(min(left, 50*time.Millisecond)):
		}
	}
}

// Registered waits for the plugin's registration.
func (a *App) Registered(d time.Duration) {
	a.t.Helper()
	a.WaitFor("registration", 0, d, func(m map[string]any) bool {
		return m["event"] == "registerPlugin" && m["uuid"] == PluginUUID
	})
}

// Is matches a message by event and context.
func Is(event, ctx string) func(map[string]any) bool {
	return func(m map[string]any) bool { return m["event"] == event && (ctx == "" || m["context"] == ctx) }
}

// Key is a key event for a context.
func Key(event, action, ctx, device string, settings map[string]any, col, row int) map[string]any {
	if settings == nil {
		settings = map[string]any{}
	}
	return map[string]any{"event": event, "action": action, "context": ctx, "device": device,
		"payload": map[string]any{"settings": settings, "coordinates": map[string]any{"column": col, "row": row}, "controller": "Keypad"}}
}

// Dial is an encoder event; ticks is for dialRotate.
func Dial(event, action, ctx, device string, settings map[string]any, col, ticks int) map[string]any {
	if settings == nil {
		settings = map[string]any{}
	}
	return map[string]any{"event": event, "action": action, "context": ctx, "device": device,
		"payload": map[string]any{"settings": settings, "coordinates": map[string]any{"column": col, "row": 0}, "controller": "Encoder", "ticks": ticks}}
}
