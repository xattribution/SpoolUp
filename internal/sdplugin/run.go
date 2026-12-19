package sdplugin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"spoolup/internal/sdplugin/core"
	"spoolup/internal/sdplugin/streamdeck"
)

// RunOptions start the whole plugin as the Stream Deck app launches it.
type RunOptions struct {
	Args    streamdeck.Args
	DataDir string // the bundle's data folder
	// LocalFile is local.json ("" is %APPDATA%\SpoolUp\local.json).
	LocalFile string
	// Link replaces the core client (tests); the real one is used when nil.
	Link Link
	// OnPlugin is told the plugin once it exists (tests feed it core events).
	OnPlugin func(*Plugin)
}

// Serve connects to the Stream Deck app and the SpoolUp core and runs until
// ctx ends or the app closes the socket.
func Serve(ctx context.Context, o RunOptions) error {
	var info streamdeck.Info
	_ = json.Unmarshal([]byte(o.Args.Info), &info)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sd, err := streamdeck.Dial(ctx, o.Args)
	if err != nil {
		return fmt.Errorf("can't reach the Stream Deck app: %w", err)
	}
	defer sd.Close()
	logf := func(format string, a ...any) {
		_ = sd.Send(streamdeck.LogMessage("SpoolUp: "+format, a...))
	}
	data := LoadData(o.DataDir)
	if len(data.Icons) == 0 || len(data.Catalog.Actions) == 0 {
		logf("the plugin's data folder is incomplete (%s); keys have no icons until SpoolUp sends its catalog", o.DataDir)
	}

	var p *Plugin
	link := o.Link
	var client *core.Client
	if link == nil {
		client = core.New(core.Options{LocalFile: o.LocalFile, Name: "Stream Deck",
			OnEvent: func(e core.Event) { p.HandleCore(e) }, Logf: logf})
		link = client
	}
	p = New(Options{SD: sd, PluginUUID: o.Args.PluginUUID, Info: info, Data: data, Core: link, Logf: logf})
	if o.OnPlugin != nil {
		o.OnPlugin(p)
	}
	go func() {
		defer cancel()
		for {
			e, err := sd.Read()
			if err != nil {
				return // the app closed the socket: stop, letting go of every hold
			}
			p.HandleSD(e)
		}
	}()
	if client != nil {
		go client.Run(ctx)
	}
	var decks []string
	for _, d := range info.Devices {
		prof := ProfileFor(d.Type)
		if prof == "" {
			prof = "no SpoolUp profile"
		}
		decks = append(decks, fmt.Sprintf("type %d %dx%d (%s)", d.Type, d.Size.Columns, d.Size.Rows, prof))
	}
	logf("started (Stream Deck %s; decks: %s)", info.Application.Version, strings.Join(decks, ", "))
	p.Run(ctx)
	return nil
}
