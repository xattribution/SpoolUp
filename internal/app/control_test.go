package app

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestControlTurnsLiveDataOn: the window's Turn on (Control.SetTelemetry)
// writes the lines into a game folder chosen in Settings, and Undo takes them
// out again, as the Bridge routes do.
func TestControlTurnsLiveDataOn(t *testing.T) {
	c := startCore(t, "idle")
	game := filepath.Join(t.TempDir(), "StarCitizen")
	live := filepath.Join(game, "LIVE")
	if err := os.MkdirAll(live, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(live, "build_manifest.id"), []byte(`{"Data":{"Branch":"sc-alpha-5.0.0"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(live, "user.cfg"), []byte("g_language = english\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.a.ChangeSettings(SettingsChange{GameDir: &game}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, ok := c.a.installFor(""); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the game folder chosen wasn't picked up")
		}
		time.Sleep(20 * time.Millisecond)
	}
	res, err := c.a.SetTelemetry("", true)
	if err != nil || !res.Changed {
		t.Fatalf("turn on: %+v %v", res, err)
	}
	b, _ := os.ReadFile(filepath.Join(live, "user.cfg"))
	if !strings.Contains(string(b), "server.game.telemetry.enabled") || !strings.Contains(string(b), "g_language = english") {
		t.Errorf("user.cfg after turning on:\n%s", b)
	}
	if !c.a.Status().Telemetry.EnabledInFile {
		// the status follows the file once the watcher reread it
		time.Sleep(500 * time.Millisecond)
	}
	if _, err := c.a.SetTelemetry("", false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(live, "user.cfg")); strings.Contains(string(b), "server.game.telemetry") {
		t.Errorf("user.cfg after Undo:\n%s", b)
	}
}

// TestSavePassphrase runs on the demo, so nothing reaches a real game; the
// demo's own passphrase stays in use there, so this checks the stored copy.
func TestSavePassphrase(t *testing.T) {
	c := startCore(t, "idle")
	if err := c.a.SavePassphrase("bad\x01one"); err == nil {
		t.Error("a passphrase with a control character was saved")
	} else if f, ok := err.(*Failure); !ok || f.Status != http.StatusBadRequest {
		t.Errorf("want a 400 failure, got %v", err)
	}
	if runtime.GOOS != "windows" {
		return
	}
	if err := c.a.SavePassphrase("  s3cret-Pass  "); err != nil {
		t.Fatal(err)
	}
	if c.a.savedPassphrase() != "s3cret-Pass" {
		t.Error("the pasted passphrase isn't kept")
	}
	raw, err := os.ReadFile(c.a.passphrasePath())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "s3cret") {
		t.Error("the passphrase is stored in the clear")
	}
	st := c.a.Status()
	if !st.Telemetry.SavedPassphrase || !st.Telemetry.HasPassphrase {
		t.Errorf("status: %+v", st.Telemetry)
	}
	if strings.Contains(c.log.String(), "s3cret") {
		t.Error("the passphrase reached the log")
	}
	// The file reads back on this account.
	plain, err := unprotect(raw, passEntropy)
	if err != nil || string(plain) != "s3cret-Pass" {
		t.Errorf("unprotect: %q %v", plain, err)
	}
	if err := c.a.SavePassphrase(""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.a.passphrasePath()); !os.IsNotExist(err) {
		t.Error("forgetting kept the file")
	}
}
