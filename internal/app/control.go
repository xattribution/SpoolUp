package app

import (
	"context"
	"errors"
	"net/http"

	"spoolup/internal/config"
	"spoolup/internal/profile"
	"spoolup/internal/web"
)

// Control is everything SpoolUp's window on the PC shows and does. The
// native window (internal/winui) calls it in-process; the /api/bridge/
// routes (PROTOCOL §8) are thin HTTP wrappers around the same methods, so the
// two can't drift apart. *App implements it.
type Control interface {
	// Status is the whole picture; StatusChanged is closed at the next change
	// (at most every 200 ms), so a reader waits on it, then reads Status again.
	Status() *Status
	StatusChanged() <-chan struct{}

	NewPairCode()
	ApproveDevice(id string) error
	DenyDevice(id string) error
	RemoveDevice(id string) error
	RenameDevice(id, name string) error

	// SetTelemetry turns the game's telemetry lines in user.cfg on or off.
	SetTelemetry(channel string, on bool) (TelemetryResult, error)
	// SavePassphrase keeps a telemetry passphrase the player pasted, for a
	// game whose profile doesn't hold one; "" forgets it.
	SavePassphrase(p string) error
	InstallProfile(channel string) (ProfileResult, error)
	RemoveProfile(channel string) error
	// LocateGame shows Windows' folder picker; ErrCanceled when the player
	// closed it.
	LocateGame() (string, error)
	ChangeSettings(c SettingsChange) error
	FixNetwork() error
	// OpenHangar opens the RSI hangar window (ErrNoWebView2 without the
	// runtime); UndoHangar takes its last read back out of the fleet.
	OpenHangar() error
	UndoHangar() error

	DiscoverLights(ctx context.Context) ([]LightFound, error)
	SaveLight(c LightConfig) (string, error)
	RemoveLight(id string) error
	TestLight(ctx context.Context, id, scene string) error

	OpenDeck() error
	Diagnostics() string
	// WindowPlacement is where the window was last; SaveWindowPlacement
	// remembers it in the settings.
	WindowPlacement() config.Window
	SaveWindowPlacement(w config.Window)
	Logf(format string, args ...any)
	Quit()
}

var _ Control = (*App)(nil)

// Failure is an action that didn't happen: the sentence for the player, and
// the status the Bridge routes answer with.
type Failure struct {
	Status int
	Msg    string
}

func (f *Failure) Error() string { return f.Msg }

func fail(status int, msg string) error { return &Failure{status, msg} }

// ErrCanceled: the player closed a dialog without choosing.
var ErrCanceled = errCanceled

// TelemetryResult is what SetTelemetry did.
type TelemetryResult struct {
	Changed bool   `json:"changed"`
	Backup  bool   `json:"backup"`
	Warning string `json:"warning"`
}

// ProfileResult is what InstallProfile wrote.
type ProfileResult struct {
	Path  string          `json:"path"`
	Added int             `json:"added"`
	Kept  int             `json:"kept"`
	Moved []profile.Moved `json:"moved"`
}

// SettingsChange names the settings to change; nil fields stay as they are.
type SettingsChange struct {
	Language     *string `json:"language"`
	Discoverable *bool   `json:"discoverable"`
	Autostart    *bool   `json:"autostart"`
	UpdateCheck  *bool   `json:"updateCheck"`
	GameDir      *string `json:"gameDir"`
	PCName       *string `json:"pcName"`
	// SpoolUp Cargo and the assistant (MCP): nil fields stay.
	Cargo     *CargoChange     `json:"cargo"`
	Assistant *AssistantChange `json:"assistant"`
}

// CargoChange names SpoolUp Cargo's settings to change.
type CargoChange struct {
	On        *bool `json:"on"`
	Log       *bool `json:"log"`
	Wallet    *bool `json:"wallet"`
	Community *bool `json:"community"`
}

// AssistantChange names the assistant's switches to change. Turning it on
// makes a new token (assistant.json); turning it off removes it.
type AssistantChange struct {
	On       *bool `json:"on"`
	Run      *bool `json:"run"`
	Location *bool `json:"location"`
	Wallet   *bool `json:"wallet"`
	Player   *bool `json:"player"`
	Propose  *bool `json:"propose"`
}

// Status is the Bridge's whole picture (PROTOCOL §8).
func (a *App) Status() *Status { return a.status() }

// StatusChanged is closed at the next change of the status.
func (a *App) StatusChanged() <-chan struct{} {
	a.bridge.mu.Lock()
	defer a.bridge.mu.Unlock()
	if a.bridge.changed == nil {
		a.bridge.changed = make(chan struct{})
	}
	return a.bridge.changed
}

// WindowPlacement is the window's last place, from the settings.
func (a *App) WindowPlacement() config.Window {
	if w := a.cfg.Get().Window; w != nil {
		return *w
	}
	return config.Window{}
}

// SaveWindowPlacement remembers the window's place. It isn't a change the
// status shows, so nothing is told.
func (a *App) SaveWindowPlacement(w config.Window) {
	if old := a.cfg.Get().Window; old != nil && *old == w {
		return
	}
	if _, err := a.cfg.Update(func(c *config.Config) { c.Window = &w }); err != nil {
		a.log.warnf("settings: %v", err)
	}
}

// answer writes an action's outcome: ok as JSON, or the failure's sentence
// with its status (500 and a plain sentence for anything unexpected).
func answer(w http.ResponseWriter, err error, ok any) {
	if err != nil {
		var f *Failure
		if errors.As(err, &f) {
			web.Error(w, f.Status, f.Msg)
			return
		}
		web.Error(w, http.StatusInternalServerError, sentence(err))
		return
	}
	web.JSON(w, http.StatusOK, ok)
}

var okBody = map[string]bool{"ok": true}
