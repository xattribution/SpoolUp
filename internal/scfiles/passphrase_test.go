package scfiles

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Turning live data on gives the game a passphrase when it has none, once, and
// takes it away again; a passphrase the game already has is left to it.
func TestEnableMakesAPassphrase(t *testing.T) {
	const profileRow = `<Attributes><Attr name="GameTelemetryPassphrase" value="from-the-game"/></Attributes>`
	profile := func(t *testing.T, dir, body string) {
		d := filepath.Join(dir, "user", "client", "0", "Profiles", "default")
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(d, "attributes.xml"), body)
	}
	cfg := func(dir string) string { return filepath.Join(dir, "user.cfg") }

	t.Run("none anywhere", func(t *testing.T) {
		dir := t.TempDir()
		in := Install{Channel: "LIVE", Dir: dir}
		original := "sys_spec = 3\r\n"
		write(t, cfg(dir), original)
		if _, _, _, err := EnableTelemetry(in, EnableOptions{Now: fixedNow}); err != nil {
			t.Fatal(err)
		}
		p, err := ReadPassphrase(in)
		if err != nil || len(p) != 32 {
			t.Fatalf("passphrase %d chars, %v", len(p), err)
		}
		// the game saves its own later: ours stays, and both are known
		profile(t, dir, profileRow)
		if changed, _, _, err := EnableTelemetry(in, EnableOptions{Now: fixedNow}); err != nil || changed {
			t.Fatalf("again: %v %v", changed, err)
		}
		if all, _ := ReadPassphrases(in); !slices.Equal(all, []string{"from-the-game", p}) {
			t.Errorf("%d passphrases known, want the game's then ours", len(all))
		}
		if _, err := DisableTelemetry(in); err != nil || readFile(t, cfg(dir)) != original {
			t.Errorf("not undone: %v", err)
		}
	})
	t.Run("lines from an older SpoolUp", func(t *testing.T) {
		dir := t.TempDir()
		in := Install{Channel: "LIVE", Dir: dir}
		write(t, cfg(dir), blockBegin+"\n"+cvarEnabled+" = 1\n"+cvarActions+" = 1\n"+blockEnd+"\n")
		if changed, _, _, err := EnableTelemetry(in, EnableOptions{Now: fixedNow}); err != nil || !changed {
			t.Fatalf("Enable = %v %v", changed, err)
		}
		if c := ReadTelemetryConfig(in); !c.HasPassphrase || !c.Enabled || !c.Actions {
			t.Errorf("%+v", c)
		}
	})
	t.Run("the game has one", func(t *testing.T) {
		dir := t.TempDir()
		in := Install{Channel: "LIVE", Dir: dir}
		profile(t, dir, profileRow)
		if _, _, _, err := EnableTelemetry(in, EnableOptions{Now: fixedNow}); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(readFile(t, cfg(dir)), cvarPassphrase) {
			t.Error("wrote a second passphrase")
		}
	})
	t.Run("the player set one", func(t *testing.T) {
		dir := t.TempDir()
		in := Install{Channel: "LIVE", Dir: dir}
		write(t, cfg(dir), cvarPassphrase+" = mine\n")
		if _, _, _, err := EnableTelemetry(in, EnableOptions{Now: fixedNow}); err != nil {
			t.Fatal(err)
		}
		if p, _ := ReadPassphrase(in); p != "mine" || strings.Count(readFile(t, cfg(dir)), cvarPassphrase) != 1 {
			t.Error("the player's passphrase was not kept")
		}
	})
}
