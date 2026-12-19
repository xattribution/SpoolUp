// Package streamdeck speaks the Stream Deck app's plugin WebSocket protocol
// (SDK 2/3): the launch arguments, registration, the events the app sends
// and the commands a plugin sends back.
package streamdeck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"spoolup/internal/wsclient"
)

// Args are the four the Stream Deck app launches a plugin with. They come
// in no fixed order, and the app may add others, so they are picked out by
// name rather than read in pairs.
type Args struct {
	Port          string
	PluginUUID    string
	RegisterEvent string
	Info          string
}

// ParseArgs reads -port, -pluginUUID, -registerEvent and -info.
func ParseArgs(argv []string) (Args, error) {
	var a Args
	for i := 0; i < len(argv)-1; i++ {
		v := argv[i+1]
		switch argv[i] {
		case "-port":
			a.Port = v
		case "-pluginUUID":
			a.PluginUUID = v
		case "-registerEvent":
			a.RegisterEvent = v
		case "-info":
			a.Info = v
		default:
			continue
		}
		i++
	}
	if a.Port == "" || a.PluginUUID == "" || a.RegisterEvent == "" {
		return a, errors.New("started without the Stream Deck app's -port, -pluginUUID and -registerEvent")
	}
	return a, nil
}

// Info is the -info argument: the app, the language and the decks.
type Info struct {
	Application struct {
		Language string `json:"language"`
		Platform string `json:"platform"`
		Version  string `json:"version"`
	} `json:"application"`
	Plugin struct {
		UUID    string `json:"uuid"`
		Version string `json:"version"`
	} `json:"plugin"`
	Devices []Device `json:"devices"`
}

// Device is one deck.
type Device struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type int    `json:"type"`
	Size struct {
		Columns int `json:"columns"`
		Rows    int `json:"rows"`
	} `json:"size"`
}

// Event is any message from the app. Fields an event doesn't carry stay zero.
type Event struct {
	Event      string          `json:"event"`
	Action     string          `json:"action"`
	Context    string          `json:"context"`
	Device     string          `json:"device"`
	DeviceInfo *Device         `json:"deviceInfo"`
	Payload    json.RawMessage `json:"payload"`
}

// Payload is the common part of key, dial and appearance payloads.
type Payload struct {
	Settings    json.RawMessage `json:"settings"`
	Coordinates *struct {
		Column int `json:"column"`
		Row    int `json:"row"`
	} `json:"coordinates"`
	Controller      string `json:"controller"` // Keypad, Encoder
	State           int    `json:"state"`
	IsInMultiAction bool   `json:"isInMultiAction"`
	Ticks           int    `json:"ticks"` // dialRotate
	Pressed         bool   `json:"pressed"`
	Hold            bool   `json:"hold"` // touchTap
}

// Conn is the plugin's connection to the app.
type Conn struct {
	ws   *wsclient.Conn
	uuid string
	mu   sync.Mutex
}

// Dial connects to the app on 127.0.0.1 and registers the plugin.
func Dial(ctx context.Context, a Args) (*Conn, error) {
	ws, err := wsclient.Dial(ctx, "ws://127.0.0.1:"+a.Port, wsclient.Options{})
	if err != nil {
		return nil, err
	}
	c := &Conn{ws: ws, uuid: a.PluginUUID}
	if err := c.Send(map[string]string{"event": a.RegisterEvent, "uuid": a.PluginUUID}); err != nil {
		ws.Close(wsclient.CloseGoingAway, "")
		return nil, err
	}
	return c, nil
}

// Read returns the next event. It fails when the app closes the socket,
// which is the plugin's signal to stop.
func (c *Conn) Read() (Event, error) {
	for {
		_, msg, err := c.ws.ReadMessage()
		if err != nil {
			return Event{}, err
		}
		var e Event
		if json.Unmarshal(msg, &e) != nil || e.Event == "" {
			continue
		}
		return e, nil
	}
}

// Send sends one command.
func (c *Conn) Send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.ws.WriteText(b)
}

// Close ends the connection.
func (c *Conn) Close() { c.ws.Close(wsclient.CloseNormal, "") }

// UUID is the plugin's registration UUID (the context of plugin-wide commands).
func (c *Conn) UUID() string { return c.uuid }

// ---------- commands ----------

// Commands are the messages a plugin sends; each is a JSON object ready for Send.

func SetImage(ctx, image string) any {
	return map[string]any{"event": "setImage", "context": ctx, "payload": map[string]any{"image": image, "target": 0}}
}

func SetFeedback(ctx string, payload map[string]any) any {
	return map[string]any{"event": "setFeedback", "context": ctx, "payload": payload}
}

func SetFeedbackLayout(ctx, layout string) any {
	return map[string]any{"event": "setFeedbackLayout", "context": ctx, "payload": map[string]any{"layout": layout}}
}

func SetSettings(ctx string, settings any) any {
	return map[string]any{"event": "setSettings", "context": ctx, "payload": settings}
}

func SetGlobalSettings(pluginUUID string, settings any) any {
	return map[string]any{"event": "setGlobalSettings", "context": pluginUUID, "payload": settings}
}

func GetGlobalSettings(pluginUUID string) any {
	return map[string]any{"event": "getGlobalSettings", "context": pluginUUID}
}

// SwitchToProfile shows a page (0-based, Stream Deck 6.5+) of a profile the
// plugin bundles, on one device.
func SwitchToProfile(pluginUUID, device, profile string, page int) any {
	return map[string]any{"event": "switchToProfile", "context": pluginUUID, "device": device,
		"payload": map[string]any{"profile": profile, "page": page}}
}

func SendToPropertyInspector(ctx, action string, payload any) any {
	return map[string]any{"event": "sendToPropertyInspector", "context": ctx, "action": action, "payload": payload}
}

func LogMessage(format string, args ...any) any {
	return map[string]any{"event": "logMessage", "payload": map[string]any{"message": fmt.Sprintf(format, args...)}}
}

func ShowAlert(ctx string) any { return map[string]any{"event": "showAlert", "context": ctx} }
