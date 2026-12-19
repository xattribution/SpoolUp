// Package scfiles reads what SpoolUp needs to know about a Star Citizen install: where it
// is, which version it is, the player's keybinds and the telemetry settings. Everything
// here only reads game files, except EnableTelemetry and DisableTelemetry, which change
// the telemetry lines of user.cfg when the player asks for it.
package scfiles

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Channels are the game's release channels, each its own folder under StarCitizen\ with
// its own binds, in the order installs are listed after the running one.
var Channels = []string{"LIVE", "PTU", "EPTU", "HOTFIX", "TECH-PREVIEW"}

// Install is one channel folder of the game, such as ...\StarCitizen\LIVE.
type Install struct {
	Channel string // LIVE, PTU, EPTU, HOTFIX, TECH-PREVIEW
	Dir     string
	Version string // "4.10.0", from build_manifest.id (or the launcher's log, which is more precise)
	Build   string // the build's change number, e.g. "13220821"
	Running bool   // the game running now was started from this folder
}

// FindInstalls finds the game's channel folders: the running game's first, then those the
// RSI Launcher's log names, then "Roberts Space Industries\StarCitizen" and the other usual
// folders on every fixed drive. Deduplicated; running first, then LIVE, then the order of
// Channels.
func FindInstalls() []Install {
	return findInstalls(systemSources())
}

// FindInstallsIn finds the installs in a folder the player chose: a channel
// folder (...\StarCitizen\LIVE) or the folder holding them (...\StarCitizen).
// runningExe, when not empty, marks the install the running game came from.
func FindInstallsIn(dir, runningExe string) []Install {
	src := sources{runningExe: runningExe, roots: []string{dir}}
	if isChannel(filepath.Base(dir)) {
		src.roots = append(src.roots, filepath.Dir(dir))
	}
	return findInstalls(src)
}

// sources are the places FindInstalls looks, gathered per system.
type sources struct {
	runningExe   string   // full path of the running StarCitizen.exe, "" if none
	launcherLogs []string // the RSI Launcher's log files
	roots        []string // folders that may hold channel folders (...\StarCitizen)
}

// launcherInstall is what a launcher log line says about a channel folder.
type launcherInstall struct {
	channel, dir, version, build string
}

// The RSI Launcher's settings file is encrypted, but its log names the folders it
// patches: `[PatcherPhase] Delta update completed (SC LIVE 4.10.3-live.13220821) in
// C:\\...\\StarCitizen\\LIVE` and `Compiling shaders for SC LIVE: C:\\...\\Bin64\\StarCitizen.exe`.
// Paths are JSON-escaped in the log.
var (
	logUpdateRe = regexp.MustCompile(`\(SC ([A-Z][A-Z-]*) ([0-9][^ )"]*)\) in ([A-Za-z]:(?:\\\\|\\|/)[^"(]*?)\s*(?:\(|"|$)`)
	logExeRe    = regexp.MustCompile(`for SC ([A-Z][A-Z-]*): ([A-Za-z]:(?:\\\\|\\|/)[^"]*?\.exe)`)
	versionRe   = regexp.MustCompile(`[0-9]+\.[0-9]+(?:\.[0-9]+)*`)
)

func parseLauncherLog(text string) []launcherInstall {
	var out []launcherInstall
	unescape := func(p string) string { return filepath.Clean(strings.ReplaceAll(strings.TrimSpace(p), `\\`, `\`)) }
	for _, line := range strings.Split(text, "\n") {
		if m := logUpdateRe.FindStringSubmatch(line); m != nil {
			li := launcherInstall{channel: m[1], dir: unescape(m[3])}
			// "4.10.3-live.13220821": the version, then the build's change number.
			if v := versionRe.FindString(m[2]); v != "" && strings.HasPrefix(m[2], v) {
				li.version = v
			}
			if i := strings.LastIndexByte(m[2], '.'); i >= 0 && isDigits(m[2][i+1:]) {
				li.build = m[2][i+1:]
			}
			out = append(out, li)
		}
		if m := logExeRe.FindStringSubmatch(line); m != nil {
			if dir := channelDirFromExe(unescape(m[2])); dir != "" {
				out = append(out, launcherInstall{channel: m[1], dir: dir})
			}
		}
	}
	return out
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// channelDirFromExe: ...\StarCitizen\PTU\Bin64\StarCitizen.exe -> ...\StarCitizen\PTU.
func channelDirFromExe(exe string) string {
	if exe == "" {
		return ""
	}
	bin := filepath.Dir(exe)
	if !strings.EqualFold(filepath.Base(bin), "Bin64") {
		return ""
	}
	return filepath.Dir(bin)
}

func isChannel(name string) bool {
	for _, c := range Channels {
		if strings.EqualFold(c, name) {
			return true
		}
	}
	return false
}

func channelRank(c string) int {
	for i, ch := range Channels {
		if ch == c {
			return i
		}
	}
	return len(Channels)
}

// looksInstalled: a folder the launcher once patched may since have been deleted or
// emptied, so a channel folder counts only with the game's files in it.
func looksInstalled(dir string) bool {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return false
	}
	for _, name := range []string{"build_manifest.id", "Bin64", "Data.p4k"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// manifest is the part of build_manifest.id SpoolUp reads.
type manifest struct {
	Data struct {
		Branch               string
		RequestedP4ChangeNum string
		Version              string
	}
}

// readManifest returns the version ("sc-alpha-4.10.0" -> "4.10.0") and build change number.
func readManifest(dir string) (version, build string) {
	raw, err := os.ReadFile(filepath.Join(dir, "build_manifest.id"))
	if err != nil {
		return "", ""
	}
	var m manifest
	if json.Unmarshal(trimBOM(raw), &m) != nil {
		return "", ""
	}
	return versionRe.FindString(m.Data.Branch), strings.TrimSpace(m.Data.RequestedP4ChangeNum)
}

func trimBOM(b []byte) []byte {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		return b[3:]
	}
	return b
}

func findInstalls(src sources) []Install {
	type found struct {
		Install
		order int
	}
	seen := map[string]*found{}
	var list []*found
	add := func(dir, channel string, running bool) {
		if dir == "" {
			return
		}
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
		key := strings.ToLower(filepath.Clean(dir))
		if f, ok := seen[key]; ok {
			f.Running = f.Running || running
			return
		}
		if !looksInstalled(dir) {
			return
		}
		if channel == "" {
			channel = filepath.Base(dir)
		}
		f := &found{Install: Install{Channel: strings.ToUpper(channel), Dir: dir, Running: running}, order: len(list)}
		f.Version, f.Build = readManifest(dir)
		seen[key] = f
		list = append(list, f)
	}
	addRoot := func(root string) {
		for _, ch := range Channels {
			add(filepath.Join(root, ch), ch, false)
		}
	}

	if dir := channelDirFromExe(src.runningExe); dir != "" {
		add(dir, "", true)
		addRoot(filepath.Dir(dir))
	}
	var fromLog []launcherInstall
	for _, file := range src.launcherLogs {
		if raw, err := readCapped(file, 64<<20); err == nil {
			fromLog = append(fromLog, parseLauncherLog(string(raw))...)
		}
	}
	for _, li := range fromLog {
		if isChannel(filepath.Base(li.dir)) {
			add(li.dir, li.channel, false)
			addRoot(filepath.Dir(li.dir))
		} else {
			addRoot(li.dir)
		}
	}
	for _, root := range src.roots {
		addRoot(root)
	}

	// The manifest's branch names the release (4.10.0) but not its patch; the launcher's
	// log names both for the same build, so it wins when the build matches.
	for _, li := range fromLog {
		if li.version == "" || li.build == "" {
			continue
		}
		if f, ok := seen[strings.ToLower(filepath.Clean(li.dir))]; ok && f.Build == li.build {
			f.Version = li.version
		}
	}

	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Running != b.Running {
			return a.Running
		}
		if ra, rb := channelRank(a.Channel), channelRank(b.Channel); ra != rb {
			return ra < rb
		}
		return a.order < b.order
	})
	out := make([]Install, len(list))
	for i, f := range list {
		out[i] = f.Install
	}
	return out
}

// readCapped reads a file, or only its last max bytes when it is bigger: the launcher's
// newest lines are at the end.
func readCapped(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if st.Size() > max {
		if _, err := f.Seek(-max, 2); err != nil {
			return nil, err
		}
	}
	buf := make([]byte, min(st.Size(), max))
	n, err := io.ReadFull(f, buf)
	if err == io.ErrUnexpectedEOF {
		err = nil // the file shrank meanwhile
	}
	return buf[:n], err
}

// child finds name in dir, ignoring case, so the paths are right on case-sensitive file
// systems too (the game writes both "USER" and "user"). It returns dir\name when there
// is no such entry.
func child(dir, name string) string {
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if strings.EqualFold(e.Name(), name) {
				return filepath.Join(dir, e.Name())
			}
		}
	}
	return filepath.Join(dir, name)
}

// profileDirs are the default profile folders of every Client\<n> under the install,
// Client\0 first, then the others in name order.
func (in Install) profileDirs() []string {
	clients := child(child(in.Dir, "USER"), "Client")
	entries, _ := os.ReadDir(clients)
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.SliceStable(names, func(i, j int) bool {
		if (names[i] == "0") != (names[j] == "0") {
			return names[i] == "0"
		}
		return names[i] < names[j]
	})
	if len(names) == 0 {
		names = []string{"0"}
	}
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = child(child(filepath.Join(clients, n), "Profiles"), "default")
	}
	return out
}

// ActionmapsPath is the player's keybinds file, USER\Client\0\Profiles\default\actionmaps.xml.
// When Client\0 has none but another Client\<n> does, that one.
func (in Install) ActionmapsPath() string {
	dirs := in.profileDirs()
	for _, d := range dirs {
		p := child(d, "actionmaps.xml")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return child(dirs[0], "actionmaps.xml")
}
