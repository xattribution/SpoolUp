package tray

import (
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestAutostartRoundTrip(t *testing.T) {
	old := runValue
	runValue = "SpoolUpTest"
	t.Cleanup(func() {
		SetAutostart(false, "")
		runValue = old
	})
	if err := SetAutostart(false, ""); err != nil { // removing what isn't there is fine
		t.Fatal(err)
	}
	if on, err := Autostart(); on || err != nil {
		t.Fatalf("before: %v %v", on, err)
	}
	exe := `C:\Program Files\SpoolUp\SpoolUp.exe`
	if err := SetAutostart(true, exe, "--background"); err != nil {
		t.Fatal(err)
	}
	if on, err := Autostart(); !on || err != nil {
		t.Fatalf("after set: %v %v", on, err)
	}
	v, err := regString(syscall.HKEY_CURRENT_USER, runKey, runValue)
	if err != nil || v != `"`+exe+`" --background` {
		t.Fatalf("value %q %v", v, err)
	}
	if err := SetAutostart(false, ""); err != nil {
		t.Fatal(err)
	}
	if on, _ := Autostart(); on {
		t.Fatal("still on after removing")
	}
}

func TestFindBrowser(t *testing.T) {
	p, err := findBrowser("msedge.exe")
	if err != nil {
		t.Skip("Edge isn't installed here:", err)
	}
	if !strings.EqualFold(p[len(p)-len("msedge.exe"):], "msedge.exe") {
		t.Fatalf("odd path %q", p)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	t.Log("Edge:", p)
	if _, err := findBrowser("no-such-browser.exe"); err == nil {
		t.Error("found a browser that doesn't exist")
	}
}

func TestBridgeTitle(t *testing.T) {
	for title, want := range map[string]bool{
		"SpoolUp":             true,
		"SpoolUp · 2 devices": true,
		"SpoolUp - Personal - Microsoft\u200b Edge": false,
		"SpoolUp and 2 more pages - Google Chrome":  false,
		"Spool":   false,
		"Notepad": false,
	} {
		if isBridgeTitle(title) != want {
			t.Errorf("isBridgeTitle(%q) != %v", title, want)
		}
	}
}

func TestExpandEnv(t *testing.T) {
	t.Setenv("SPOOLUP_X", `C:\x`)
	if g := expandEnv(`%SPOOLUP_X%\a.exe`); g != `C:\x\a.exe` {
		t.Error(g)
	}
	if g := expandEnv(`%NOPE_NOT_SET%\a`); g != `%NOPE_NOT_SET%\a` {
		t.Error(g)
	}
}
