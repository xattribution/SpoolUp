package app

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spoolup/internal/mockgame"
	"spoolup/internal/scfiles"
)

// The player never copies a passphrase: one click writes one the game takes, and
// when the profile and user.cfg disagree SpoolUp finds the one that works.
func TestPassphraseWithoutThePlayer(t *testing.T) {
	start := func(t *testing.T, gamePass string) (*core, *mockgame.Server, string) {
		game, err := mockgame.Start("127.0.0.1:0", mockgame.Options{Passphrase: gamePass, Actions: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = game.Close() })
		root, live := fakeInstall(t, "")
		c := startCoreWith(t, "", func(o *Options) { o.Telemetry = game.Addr() })
		if gamePass != "" {
			prof := filepath.Join(live, "USER", "Client", "0", "Profiles", "default", "attributes.xml")
			if err := os.WriteFile(prof, []byte(`<Attributes><Attr name="GameTelemetryPassphrase" value="stale"/></Attributes>`), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(live, "user.cfg"), []byte("server.game.telemetry.passphrase = "+gamePass+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if code, m := c.do(http.MethodPost, "/api/bridge/settings", map[string]string{"gameDir": root}, nil); code != 200 {
			t.Fatalf("gameDir: %d %v", code, m)
		}
		c.waitStatus("only the fake install", func(m map[string]any) bool {
			in, _ := dig(m, "game.installs").([]any)
			return len(in) == 1 && dig(in[0], "channel") == "LIVE"
		})
		return c, game, live
	}
	live := func(m map[string]any) bool { return dig(m, "telemetry.state") == "live" }

	t.Run("none yet: one click", func(t *testing.T) {
		c, game, dir := start(t, "")
		if code, m := c.do(http.MethodPost, "/api/bridge/telemetry/enable", map[string]string{"channel": "LIVE"}, nil); code != 200 || m["changed"] != true {
			t.Fatalf("enable: %d %v", code, m)
		}
		p, err := scfiles.ReadPassphrase(scfiles.Install{Channel: "LIVE", Dir: dir})
		if err != nil {
			t.Fatal(err)
		}
		game.SetPassphrase(p) // the game reads user.cfg when it starts
		c.waitStatus("live data", live)
		if strings.Contains(c.a.Diagnostics(), p) {
			t.Error("the passphrase is in the diagnostics")
		}
	})
	t.Run("the profile's is refused", func(t *testing.T) {
		c, _, _ := start(t, "from-user-cfg")
		c.waitStatus("live data", live)
	})
}
