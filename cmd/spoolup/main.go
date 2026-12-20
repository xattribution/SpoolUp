// Command spoolup is SpoolUp.exe: the core that links a Star Citizen player's
// tablets, phones and Stream Deck to the game (docs/PROTOCOL.md).
//
//	SpoolUp.exe [--port N] [--listen ADDR] [--data-dir DIR] [--dev REPO] [--dry-run]
//	            [--telemetry HOST:PORT] [--demo [SCENARIO]] [--no-discovery]
//	            [--no-window] [--background] [--no-tray] [--console]
//	            [--instance NAME] [--ui-scale F]
//	            [--diagnose] [--undo-game-setup] [--version] [--mcp]
//
// Build a release with scripts/build.ps1: it writes the icon and version
// resource (rsrc_windows_amd64.syso, not committed since it carries the
// version) and links a GUI program, so no console window opens. `go run` or a
// plain `go build` gives a console build that logs to the terminal.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"spoolup/internal/app"
	"spoolup/internal/config"
	"spoolup/internal/hangar"
	"spoolup/internal/mcp"
	"spoolup/internal/mockgame"
	"spoolup/internal/scfiles"
	"spoolup/internal/tray"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("SpoolUp", flag.ContinueOnError)
	var o app.Options
	fs.IntVar(&o.Port, "port", 0, "port for decks (default: the settings', 8765)")
	fs.StringVar(&o.Listen, "listen", "", "the address to listen on (default all interfaces, which decks on the network need; 127.0.0.1 keeps it to this PC)")
	fs.StringVar(&o.DataDir, "data-dir", "", `folder for settings and paired devices (default %APPDATA%\SpoolUp)`)
	fs.StringVar(&o.DevDir, "dev", "", "serve deck/ and data/ from this repository folder (front-end work)")
	fs.StringVar(&o.HangarURL, "hangar-url", "", "with --dev: open the RSI hangar window at this test page on this PC (http://127.0.0.1:…/account/pledges)")
	fs.BoolVar(&o.DryRun, "dry-run", false, "press no keys: log what would be pressed")
	fs.StringVar(&o.Telemetry, "telemetry", "", "the game's telemetry address (default 127.0.0.1 and the port in user.cfg, 2942)")
	fs.StringVar(&o.Demo, "demo", "", "run with a simulated game: "+strings.Join(mockgame.Scenarios(), ", ")+" (default tour); implies --dry-run")
	fs.BoolVar(&o.NoDiscovery, "no-discovery", false, "don't announce this PC on the network (DNS-SD)")
	fs.BoolVar(&o.NoWindow, "no-window", false, "don't show SpoolUp's window at start")
	background := fs.Bool("background", false, "start quietly, as Windows does at sign-in: no window")
	noTray := fs.Bool("no-tray", false, "no tray icon and no single-instance lock (development, several cores side by side)")
	instance := fs.String("instance", "", "run as a separate SpoolUp of this name beside the usual one: its own single-instance lock and Start with Windows entry (use with --data-dir and --port)")
	uiScale := fs.Float64("ui-scale", 0, "draw the window at this scale (1.25, 1.5…) instead of the display's (checking layouts)")
	console := fs.Bool("console", false, "show the log in a console window (or the terminal SpoolUp was started from)")
	diagnose := fs.Bool("diagnose", false, "print a report for a bug report (no IP addresses, names or secrets) and quit")
	undo := fs.Bool("undo-game-setup", false, "remove SpoolUp's lines from every Star Citizen user.cfg and its keybind profile file, print what it did, and quit")
	version := fs.Bool("version", false, "print the version and quit")
	mcpMode := fs.Bool("mcp", false, "be the assistant's MCP server on stdin/stdout: a bridge to the running SpoolUp (Settings > Assistant must be on)")
	parsed := demoArg(args)
	for _, a := range parsed {
		if a == "-h" || a == "--help" || a == "-help" {
			useConsole(false)
		}
	}
	if err := fs.Parse(parsed); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		useConsole(false)
		fmt.Fprintln(os.Stderr, "SpoolUp:", err)
		return 2
	}
	if *version || *diagnose || *undo || *console {
		useConsole(*console)
	}
	if *version {
		fmt.Println("SpoolUp", app.Version)
		return 0
	}
	if *mcpMode {
		return runMCP(o.DataDir)
	}
	if *undo {
		return runUndo(o.DataDir)
	}
	if o.HangarURL != "" && (o.DevDir == "" || !hangar.IsLoopbackURL(o.HangarURL)) {
		useConsole(false)
		fmt.Fprintln(os.Stderr, "SpoolUp: --hangar-url needs --dev and an address on this PC (http://127.0.0.1:…)")
		return 2
	}
	if o.Demo != "" && !validScenario(o.Demo) {
		fmt.Fprintf(os.Stderr, "SpoolUp: no demo scenario %q (have %s)\n", o.Demo, strings.Join(mockgame.Scenarios(), ", "))
		return 2
	}
	if *diagnose {
		return runDiagnose(o)
	}
	if *background {
		o.NoWindow = true
	}

	if *instance != "" {
		tray.SetInstance(*instance)
	}
	// One SpoolUp per player: a second start brings the first one's window
	// forward. The window message works once the first has its tray icon; a
	// first SpoolUp still starting is asked over HTTP instead.
	useTray := !*noTray && runtime.GOOS == "windows"
	if useTray {
		release, already := tray.AcquireSingleInstance()
		if already {
			if tray.SignalShow() == nil {
				return 0
			}
			for i := 0; i < 40; i++ {
				if showRunning(o.DataDir) {
					return 0
				}
				time.Sleep(250 * time.Millisecond)
			}
			fmt.Fprintln(os.Stderr, "SpoolUp is already running.")
			return 0
		}
		defer release()
	} else if showRunning(o.DataDir) {
		fmt.Fprintln(os.Stderr, "SpoolUp is already running; showed its window.")
		return 0
	}

	dataDir := o.DataDir
	if dataDir == "" {
		d, err := config.DefaultDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, "SpoolUp:", err)
			return 1
		}
		dataDir = d
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, "SpoolUp:", err)
		return 1
	}
	// The log goes to a file always (a GUI build has nowhere else to put it)
	// and to the console when there is one.
	var out teeWriter
	if lf, err := openLogFile(dataDir); err == nil {
		defer lf.Close()
		out = append(out, lf)
	}
	if *console || stderrUsable() {
		out = append(out, os.Stderr)
	}
	o.Log = out

	var core atomic.Pointer[app.App]
	logf := func(format string, args ...any) {
		if a := core.Load(); a != nil {
			a.Logf(format, args...)
			return
		}
		fmt.Fprintf(out, "%s info  %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
	}
	o.Lights = newLights(dataDir, logf)

	var shell *trayShell
	if runtime.GOOS == "windows" {
		// The shell shows the window itself at start; the core asks it to
		// for every later "show".
		shell = &trayShell{background: o.NoWindow, noTray: !useTray, scale: *uiScale, instance: *instance, logf: logf}
		o.Shell = shell
		o.NoWindow = true
		if useTray {
			o.Autostart = setAutostart
		}
		if *instance == "" {
			go removeOldWindowProfile(logf)
		}
	}

	a, err := app.New(o)
	if err != nil {
		if o.Lights != nil {
			o.Lights.Close()
		}
		fmt.Fprintln(os.Stderr, "SpoolUp:", err)
		fmt.Fprintln(out, "SpoolUp can't start:", err)
		return 1
	}
	core.Store(a)
	if shell != nil {
		shell.app.Store(a)
		if useTray {
			syncAutostart(a, logf)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := a.Run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "SpoolUp:", err)
		return 1
	}
	return 0
}

// runMCP bridges an assistant's stdio to the running core's MCP endpoint,
// with the token assistant.json holds. Nothing else of SpoolUp starts: no
// window, no tray, no second core.
func runMCP(dataDir string) int {
	if dataDir == "" {
		d, err := config.DefaultDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, "SpoolUp:", err)
			return 1
		}
		dataDir = d
	}
	var af struct {
		URL   string `json:"url"`
		Token string `json:"token"`
	}
	if raw, err := os.ReadFile(filepath.Join(dataDir, app.AssistantFile)); err == nil {
		_ = json.Unmarshal(raw, &af)
	}
	if af.URL == "" {
		// Answered per request by the bridge: the assistant shows why.
		fmt.Fprintln(os.Stderr, "SpoolUp: the assistant is off or SpoolUp isn't running (Settings > Assistant)")
		af.URL = "http://127.0.0.1:1/mcp"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := mcp.Bridge(ctx, os.Stdin, os.Stdout, af.URL, af.Token, nil); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, "SpoolUp:", err)
		return 1
	}
	return 0
}

// runDiagnose prints the diagnostics report: the running SpoolUp's, or, when
// none runs, one from a short look at this PC (a few seconds to find the
// game and try its telemetry).
func runDiagnose(o app.Options) int {
	if txt, ok := diagnoseRunning(o.DataDir); ok {
		fmt.Print(txt)
		return 0
	}
	o.Port, o.Listen = -1, "127.0.0.1"
	o.NoWindow, o.NoDiscovery, o.NoUpdateCheck = true, true, true
	o.Log = io.Discard
	a, err := app.New(o)
	if err != nil {
		fmt.Fprintln(os.Stderr, "SpoolUp:", err)
		return 1
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	time.Sleep(4 * time.Second)
	txt := a.Diagnostics()
	cancel()
	<-done
	fmt.Println("(SpoolUp wasn't running: this report comes from a four-second look.)")
	fmt.Print(txt)
	return 0
}

// runUndo is --undo-game-setup: every install SpoolUp can find (and the one
// in the settings' game folder), with or without a SpoolUp running.
func runUndo(dataDir string) int {
	installs := scfiles.FindInstalls()
	if dir := settingsGameDir(dataDir); dir != "" {
		installs = append(installs, scfiles.FindInstallsIn(dir, "")...)
	}
	seen := map[string]bool{}
	var list []scfiles.Install
	for _, in := range installs {
		key := strings.ToLower(filepath.Clean(in.Dir))
		if !seen[key] {
			seen[key] = true
			list = append(list, in)
		}
	}
	if app.UndoGameSetup(list, os.Stdout) > 0 {
		return 1
	}
	return 0
}

// settingsGameDir reads the game folder from config.json without opening the
// settings store, which would write the file.
func settingsGameDir(dataDir string) string {
	if dataDir == "" {
		d, err := config.DefaultDir()
		if err != nil {
			return ""
		}
		dataDir = d
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, config.FileName))
	if err != nil {
		return ""
	}
	var c struct {
		GameDir string `json:"gameDir"`
	}
	_ = json.Unmarshal(raw, &c)
	return c.GameDir
}

func diagnoseRunning(dataDir string) (string, bool) {
	port, ok := runningPort(dataDir)
	if !ok {
		return "", false
	}
	c := &http.Client{Timeout: 5 * time.Second}
	resp, err := c.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/api/bridge/diagnostics")
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		return "", false
	}
	return string(b), true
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

// runningPort reads the port of a SpoolUp running for this data folder from
// its local.json.
func runningPort(dataDir string) (int, bool) {
	if dataDir == "" {
		d, err := config.DefaultDir()
		if err != nil {
			return 0, false
		}
		dataDir = d
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, config.LocalFileName))
	if err != nil {
		return 0, false
	}
	var l config.Local
	if json.Unmarshal(raw, &l) != nil || l.Port <= 0 {
		return 0, false
	}
	return l.Port, true
}

// showRunning asks a SpoolUp already running for this data folder to show
// its window. It reports whether one did.
func showRunning(dataDir string) bool {
	port, ok := runningPort(dataDir)
	if !ok {
		return false
	}
	c := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := c.Post("http://127.0.0.1:"+strconv.Itoa(port)+"/api/bridge/show", "application/json", nil)
	if err != nil {
		return false // stale local.json: the last run didn't get to remove it
	}
	defer resp.Body.Close()
	var body struct {
		Core string `json:"core"`
	}
	return resp.StatusCode == http.StatusOK && json.NewDecoder(resp.Body).Decode(&body) == nil && body.Core != ""
}
