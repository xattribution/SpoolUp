package tray

import (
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

func TestExpandEnv(t *testing.T) {
	t.Setenv("SPOOLUP_X", `C:\x`)
	if g := expandEnv(`%SPOOLUP_X%\a.exe`); g != `C:\x\a.exe` {
		t.Error(g)
	}
	if g := expandEnv(`%NOPE_NOT_SET%\a`); g != `%NOPE_NOT_SET%\a` {
		t.Error(g)
	}
}
