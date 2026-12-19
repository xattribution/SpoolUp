// Command spoolup is SpoolUp.exe: the core that links a Star Citizen player's
// tablets, phones and Stream Deck to the game (docs/PROTOCOL.md).
//
//	SpoolUp.exe [--port N] [--data-dir DIR] [--dev REPO] [--dry-run]
//	            [--telemetry HOST:PORT] [--demo [SCENARIO]] [--no-discovery]
//	            [--no-window] [--version]
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"spoolup/internal/app"
	"spoolup/internal/config"
	"spoolup/internal/mockgame"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("SpoolUp", flag.ContinueOnError)
	var o app.Options
	fs.IntVar(&o.Port, "port", 0, "port for decks and the Bridge (default: the settings', 8765)")
	fs.StringVar(&o.DataDir, "data-dir", "", `folder for settings and paired devices (default %APPDATA%\SpoolUp)`)
	fs.StringVar(&o.DevDir, "dev", "", "serve deck/ and data/ from this repository folder (front-end work)")
	fs.BoolVar(&o.DryRun, "dry-run", false, "press no keys: log what would be pressed")
	fs.StringVar(&o.Telemetry, "telemetry", "", "the game's telemetry address (default 127.0.0.1 and the port in user.cfg, 2942)")
	fs.StringVar(&o.Demo, "demo", "", "run with a simulated game: "+strings.Join(mockgame.Scenarios(), ", ")+" (default tour); implies --dry-run")
	fs.BoolVar(&o.NoDiscovery, "no-discovery", false, "don't announce this PC on the network (DNS-SD)")
	fs.BoolVar(&o.NoWindow, "no-window", false, "don't open the Bridge at start")
	version := fs.Bool("version", false, "print the version and quit")
	if err := fs.Parse(demoArg(args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *version {
		fmt.Println("SpoolUp", app.Version)
		return 0
	}
	if o.Demo != "" && !validScenario(o.Demo) {
		fmt.Fprintf(os.Stderr, "SpoolUp: no demo scenario %q (have %s)\n", o.Demo, strings.Join(mockgame.Scenarios(), ", "))
		return 2
	}

	// One SpoolUp per player: a second start opens the first one's Bridge.
	if showRunning(o.DataDir) {
		fmt.Fprintln(os.Stderr, "SpoolUp is already running; opened its Bridge.")
		return 0
	}

	// SEAM: the tray. internal/tray will provide the Shell (tray icon, Bridge
	// window, notifications); plug it in here, e.g.
	//	o.Shell = tray.New(tray.Options{...})
	// Until then app.Options.Shell is nil and the core opens the Bridge in the
	// default browser.

	a, err := app.New(o)
	if err != nil {
		fmt.Fprintln(os.Stderr, "SpoolUp:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := a.Run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "SpoolUp:", err)
		return 1
	}
	return 0
}

// demoArg lets --demo stand alone ("--demo" is the tour) or take its scenario
// as the next word ("--demo combat"), which the flag package can't do itself.
func demoArg(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--demo" || a == "-demo" {
			if i+1 < len(args) && validScenario(args[i+1]) {
				out = append(out, "--demo="+args[i+1])
				i++
			} else {
				out = append(out, "--demo=tour")
			}
			continue
		}
		out = append(out, a)
	}
	return out
}

func validScenario(s string) bool {
	for _, n := range mockgame.Scenarios() {
		if n == s {
			return true
		}
	}
	return false
}

// showRunning asks a SpoolUp already running for this data folder (its
// local.json names the port) to show its Bridge. It reports whether one did.
func showRunning(dataDir string) bool {
	if dataDir == "" {
		d, err := config.DefaultDir()
		if err != nil {
			return false
		}
		dataDir = d
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, config.LocalFileName))
	if err != nil {
		return false
	}
	var l config.Local
	if json.Unmarshal(raw, &l) != nil || l.Port <= 0 {
		return false
	}
	c := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := c.Post("http://127.0.0.1:"+strconv.Itoa(l.Port)+"/api/bridge/show", "application/json", nil)
	if err != nil {
		return false // stale local.json: the last run didn't get to remove it
	}
	defer resp.Body.Close()
	var body struct {
		Core string `json:"core"`
	}
	return resp.StatusCode == http.StatusOK && json.NewDecoder(resp.Body).Decode(&body) == nil && body.Core != ""
}
