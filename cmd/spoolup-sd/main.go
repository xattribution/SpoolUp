// Command spoolup-sd is SpoolUp's Stream Deck plugin. The Stream Deck app
// starts it (bin/spoolup-sd.exe in com.spoolup.deck.sdPlugin) with
//
//	-port <n> -pluginUUID <uuid> -registerEvent <event> -info <json>
//
// One process serves every deck. It reads the icons and the build's copy of
// the catalog from the bundle's data folder, and finds the SpoolUp core
// through %APPDATA%\SpoolUp\local.json, so there is nothing to set up.
//
// Build: scripts/build.ps1 (the release), go run ./streamdeck/tools/sdbuild (the
// bundle alone) or go build -ldflags "-s -w -H=windowsgui" ./cmd/spoolup-sd
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"spoolup/internal/sdplugin"
	"spoolup/internal/sdplugin/streamdeck"
)

func main() {
	args, err := streamdeck.ParseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "SpoolUp:", err)
		os.Exit(2)
	}
	exe, _ := os.Executable()
	err = sdplugin.Serve(context.Background(), sdplugin.RunOptions{
		Args: args,
		// bin/spoolup-sd.exe → the bundle's data folder beside bin
		DataDir: filepath.Join(filepath.Dir(filepath.Dir(exe)), "data"),
		// for tests and development against a core with its own data folder
		LocalFile: os.Getenv("SPOOLUP_LOCAL_JSON"),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "SpoolUp:", err)
		os.Exit(1)
	}
}
