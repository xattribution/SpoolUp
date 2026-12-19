package scfiles

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func mkdir(t *testing.T, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func manifestJSON(branch, change string) string {
	return "{\n    \"Data\": {\n        \"Branch\": \"" + branch + "\",\n        \"RequestedP4ChangeNum\": \"" + change + "\",\n        \"Version\": \"9.9.9.1\"\n    }\n}\n"
}

// jsonPath writes a path as the launcher's JSON log does, with doubled backslashes.
func jsonPath(p string) string { return strings.ReplaceAll(p, `\`, `\\`) }

func TestParseLauncherLog(t *testing.T) {
	log := `{ "t":"2026-01-01 10:00:00.000", "[main][info] ": "[PatcherPhase] Starting delta update (SC PTU 4.11.0-ptu.100200) in D:\\Games\\RSI\\StarCitizen (statistics enabled: false)"  },
{ "t":"2026-01-01 10:05:00.000", "[main][info] ": "[PatcherPhase] Delta update completed (SC PTU 4.11.0-ptu.100200) in D:\\Games\\RSI\\StarCitizen\\PTU"  },
{ "t":"2026-01-01 10:06:00.000", "[main][info] ": "[ShaderCompilationPhase] Compiling shaders for SC LIVE: E:\\SC\\StarCitizen\\LIVE\\Bin64\\StarCitizen.exe -PSOCacheGen"  },
{ "t":"2026-01-01 10:07:00.000", "[main][info] ": "[API] request: https://example.invalid/api/library"  },
`
	got := parseLauncherLog(log)
	if len(got) != 3 {
		t.Fatalf("parsed %d entries: %+v", len(got), got)
	}
	if runtime.GOOS == "windows" {
		if got[0].dir != `D:\Games\RSI\StarCitizen` || got[0].channel != "PTU" || got[0].version != "4.11.0" || got[0].build != "100200" {
			t.Errorf("start line: %+v", got[0])
		}
		if got[1].dir != `D:\Games\RSI\StarCitizen\PTU` {
			t.Errorf("completed line: %+v", got[1])
		}
		if got[2].dir != `E:\SC\StarCitizen\LIVE` || got[2].channel != "LIVE" {
			t.Errorf("shader line: %+v", got[2])
		}
	}
}

func TestFindInstalls(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "Roberts Space Industries", "StarCitizen")
	write(t, filepath.Join(root, "LIVE", "build_manifest.id"), manifestJSON("sc-alpha-4.10.0", "500"))
	write(t, filepath.Join(root, "PTU", "Bin64", "StarCitizen.exe"), "")
	write(t, filepath.Join(root, "PTU", "build_manifest.id"), "\xEF\xBB\xBF"+manifestJSON("sc-alpha-4.11.0", "600"))
	mkdir(t, root, "EPTU") // an emptied folder isn't an install
	mkdir(t, root, "NOTES")
	// A second library only the launcher knows about.
	other := filepath.Join(tmp, "Library", "StarCitizen")
	write(t, filepath.Join(other, "HOTFIX", "build_manifest.id"), manifestJSON("sc-alpha-4.10.0", "700"))
	logFile := filepath.Join(tmp, "log.log")
	write(t, logFile, `{ "t":"x", "[main][info] ": "[PatcherPhase] Delta update completed (SC HOTFIX 4.10.2-live.700) in `+jsonPath(filepath.Join(other, "HOTFIX"))+`"  },
{ "t":"x", "[main][info] ": "[PatcherPhase] Delta update completed (SC LIVE 4.10.9-live.499) in `+jsonPath(filepath.Join(root, "LIVE"))+`"  },
{ "t":"x", "[main][info] ": "[PatcherPhase] Delta update completed (SC TECH-PREVIEW 4.12.0-tp.1) in `+jsonPath(filepath.Join(tmp, "Gone", "TECH-PREVIEW"))+`"  },
`)
	roots := []string{root, filepath.Join(tmp, "Nothing", "StarCitizen")}
	if runtime.GOOS == "windows" {
		roots = append(roots, strings.ToUpper(root)) // the same folder, written differently
	}
	got := findInstalls(sources{
		runningExe:   filepath.Join(root, "PTU", "Bin64", "StarCitizen.exe"),
		launcherLogs: []string{logFile, filepath.Join(tmp, "missing.log")},
		roots:        roots,
	})
	var summary []string
	for _, in := range got {
		s := in.Channel + " " + in.Version + " " + in.Build
		if in.Running {
			s += " running"
		}
		summary = append(summary, s)
	}
	want := []string{"PTU 4.11.0 600 running", "LIVE 4.10.0 500", "HOTFIX 4.10.2 700"}
	if strings.Join(summary, "|") != strings.Join(want, "|") {
		t.Fatalf("installs = %q, want %q", summary, want)
	}
	if got[0].Dir != filepath.Join(root, "PTU") || got[2].Dir != filepath.Join(other, "HOTFIX") {
		t.Errorf("dirs: %q %q", got[0].Dir, got[2].Dir)
	}
	// Not running: LIVE first.
	got = findInstalls(sources{roots: []string{root}})
	if len(got) != 2 || got[0].Channel != "LIVE" || got[0].Running || got[1].Channel != "PTU" {
		t.Fatalf("installs = %+v", got)
	}
}

func TestActionmapsPath(t *testing.T) {
	tmp := t.TempDir()
	in := Install{Channel: "LIVE", Dir: tmp}
	want := filepath.Join(tmp, "USER", "Client", "0", "Profiles", "default", "actionmaps.xml")
	if got := in.ActionmapsPath(); got != want {
		t.Errorf("no profile yet: %q, want %q", got, want)
	}
	// The game writes the folder as "user" on some installs, and only Client\1 may exist.
	p := filepath.Join(tmp, "user", "Client", "1", "Profiles", "default", "actionmaps.xml")
	write(t, p, "<ActionMaps/>")
	mkdir(t, tmp, "user", "Client", "0", "Profiles", "default")
	if got := in.ActionmapsPath(); got != p {
		t.Errorf("ActionmapsPath = %q, want %q", got, p)
	}
	p0 := filepath.Join(tmp, "user", "Client", "0", "Profiles", "default", "actionmaps.xml")
	write(t, p0, "<ActionMaps/>")
	if got := in.ActionmapsPath(); got != p0 {
		t.Errorf("Client 0 wins: %q", got)
	}
}

// FindInstalls on this machine only reads; it must not fail without a game.
func TestFindInstallsHere(t *testing.T) {
	for _, in := range FindInstalls() {
		if in.Channel == "" || in.Dir == "" {
			t.Errorf("incomplete install: %+v", in)
		}
	}
}
