package scfiles

import (
	"os"
	"testing"

	"spoolup/internal/keys"
)

// TestRealInstall is a manual, read-only check against the game installed on this PC:
// SPOOLUP_REAL_INSTALL=1 go test -run RealInstall -v ./internal/scfiles. It logs counts
// only, never binds, paths or the passphrase, and writes nothing.
func TestRealInstall(t *testing.T) {
	if os.Getenv("SPOOLUP_REAL_INSTALL") == "" {
		t.Skip("set SPOOLUP_REAL_INSTALL=1 to read the installed game")
	}
	installs := FindInstalls()
	t.Logf("%d install(s)", len(installs))
	raw, err := os.ReadFile("../../data/sc-actions-4.10.json")
	if err != nil {
		t.Fatal(err)
	}
	defaults, err := LoadDefaults(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range installs {
		t.Logf("%s %s (build known: %v) running: %v", in.Channel, in.Version, in.Build != "", in.Running)
		b, err := ReadBinds(in.ActionmapsPath())
		if err != nil {
			t.Logf("  binds: %v", err)
		} else {
			custom, cleared, unpressable := 0, 0, 0
			b.Each(func(m, a string, bind Bind) {
				if bind.Cleared {
					cleared++
					return
				}
				custom++
				if _, err := keys.ParseCombo(bind.Keys); err != nil {
					unpressable++
				}
			})
			t.Logf("  keyboard binds: %d custom, %d cleared, %d not pressable", custom, cleared, unpressable)
		}
		sources := map[string]int{}
		for m, actions := range defaults.maps {
			for a := range actions {
				_, src := Resolve(defaults, b, m, a, "")
				sources[src]++
			}
		}
		t.Logf("  resolved game actions by source: %v", sources)
		c := ReadTelemetryConfig(in)
		t.Logf("  telemetry: enabled=%v actions=%v debug=%v external=%v port=%d passphrase=%v source=%s",
			c.Enabled, c.Actions, c.DebugInfo, c.External, c.Port, c.HasPassphrase, c.Source)
		_, perr := ReadPassphrase(in)
		t.Logf("  passphrase lookup: %v", perr)
	}
}
