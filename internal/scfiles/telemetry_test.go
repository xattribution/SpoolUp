package scfiles

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Made-up passphrases; nothing from a real profile.
const (
	fakePass  = "test-pass-alpha"
	fakePass2 = "test-pass-bravo"
)

func attributesXML(rows string) string {
	return "<Attributes Version=\"35\">\r\n <Attr name=\"Other\" value=\"1\"/>\r\n " + rows + "\r\n</Attributes>\r\n"
}

func profileFile(t *testing.T, dir, client, xml string, age time.Duration) {
	t.Helper()
	p := filepath.Join(dir, "USER", "Client", client, "Profiles", "default", "attributes.xml")
	write(t, p, xml)
	when := time.Now().Add(-age)
	if err := os.Chtimes(p, when, when); err != nil {
		t.Fatal(err)
	}
}

func TestReadPassphrase(t *testing.T) {
	dir := t.TempDir()
	in := Install{Channel: "LIVE", Dir: dir}
	if _, err := ReadPassphrase(in); !errors.Is(err, ErrNoProfile) {
		t.Fatalf("no profile: %v", err)
	}
	profileFile(t, dir, "0", attributesXML(""), time.Hour)
	if _, err := ReadPassphrase(in); !errors.Is(err, ErrNoPassphrase) {
		t.Fatalf("no passphrase: %v", err)
	}
	profileFile(t, dir, "0", attributesXML(`<Attr name="GameTelemetryPassphrase" value="  test-&amp;-pass  "/>`), time.Hour)
	if p, err := ReadPassphrase(in); err != nil || p != "test-&-pass" {
		t.Fatalf("passphrase = %q %v", p, err)
	}
	// The newest profile wins.
	profileFile(t, dir, "1", attributesXML(`<Attr name="GameTelemetryPassphrase" value="`+fakePass2+`"/>`), time.Minute)
	if p, err := ReadPassphrase(in); err != nil || p != fakePass2 {
		t.Fatalf("newest = %q %v", p, err)
	}
	// An invalid one is passed over for a valid one.
	profileFile(t, dir, "1", attributesXML(`<Attr name="GameTelemetryPassphrase" value="tÃ©st"/>`), time.Minute)
	if p, err := ReadPassphrase(in); err != nil || p != "test-&-pass" {
		t.Fatalf("after invalid = %q %v", p, err)
	}
	profileFile(t, dir, "0", attributesXML(`<Attr name="GameTelemetryPassphrase" value="`+strings.Repeat("x", 129)+`"/>`), time.Hour)
	if _, err := ReadPassphrase(in); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("only invalid: %v", err)
	}
	// user.cfg's passphrase variable when the profile has none.
	profileFile(t, dir, "0", attributesXML(""), time.Hour)
	profileFile(t, dir, "1", "<Attributes><Attr name=\"Game", time.Minute) // broken XML reads as missing
	write(t, filepath.Join(dir, "USER.cfg"), "server.game.telemetry.passphrase = "+fakePass+"\r\n")
	if p, err := ReadPassphrase(in); err != nil || p != fakePass {
		t.Fatalf("from user.cfg = %q %v", p, err)
	}
}

func TestReadTelemetryConfig(t *testing.T) {
	dir := t.TempDir()
	in := Install{Channel: "LIVE", Dir: dir}
	c := ReadTelemetryConfig(in)
	if c.Enabled || c.HasPassphrase || c.Port != DefaultTelemetryPort || c.Source != "none" {
		t.Fatalf("nothing: %+v", c)
	}
	write(t, filepath.Join(dir, "user.cfg"), strings.Join([]string{
		"; my settings",
		"-- server.game.telemetry.enabled = 1",
		"r_DisplayInfo = 0",
		"Server.Game.Telemetry.Enabled = 0",
		"server.game.telemetry.enabled = 1",
		"server.game.telemetry.trigger.actions.enabled 1",
		"server.game.telemetry.debug.displayinfo = 0",
		"grpc.client.server.external = 1",
		"grpc.client.server.port = 3000",
	}, "\n"))
	c = ReadTelemetryConfig(in)
	want := TelemetryConfig{Enabled: true, Actions: true, External: true, Port: 3000, Source: "user.cfg"}
	if c != want {
		t.Fatalf("config = %+v, want %+v", c, want)
	}
	profileFile(t, dir, "0", attributesXML(`<Attr name="GameTelemetryPassphrase" value="`+fakePass+`"/>`), 0)
	c = ReadTelemetryConfig(in)
	if !c.HasPassphrase || c.Source != "user.cfg+attributes.xml" {
		t.Fatalf("with profile: %+v", c)
	}
	write(t, filepath.Join(dir, "user.cfg"), "grpc.client.server.port = 80\n")
	if c := ReadTelemetryConfig(in); c.Port != DefaultTelemetryPort {
		t.Fatalf("a port below 1024 is refused by the game: %+v", c)
	}
}

func listDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var fixedNow = func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }

// Enable then disable gives back the very same bytes, whatever the file looks like.
func TestEnableDisableRoundTrip(t *testing.T) {
	cases := map[string]string{
		"crlf, bom, conflicting line, no final newline": "\xEF\xBB\xBF; graphics\r\nr_DisplayInfo = 1\r\nserver.game.telemetry.enabled = 0\r\ng_language = english",
		"lf with final newline":                         "g_language = english\n\n; done\n",
		"one line, no newline":                          "g_language = english",
		"crlf, final newline, trailing spaces":          "sys_spec = 3   \r\n\r\n",
		"lone cr endings":                               "a = 1\rb = 2\r",
		"empty file":                                    "",
	}
	for name, original := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			in := Install{Channel: "LIVE", Dir: dir}
			path := filepath.Join(dir, "USER.cfg")
			write(t, path, original)

			changed, backup, _, err := EnableTelemetry(in, EnableOptions{Now: fixedNow})
			if err != nil || !changed {
				t.Fatalf("Enable = %v %v", changed, err)
			}
			if want := filepath.Join(dir, "USER.cfg.spoolup-20260102-030405.bak"); backup != want {
				t.Errorf("backup = %q, want %q", backup, want)
			}
			if readFile(t, backup) != original {
				t.Error("the backup differs from the original")
			}
			got := readFile(t, path)
			if !strings.HasPrefix(got, original) {
				t.Fatalf("the player's lines changed:\n%q", got)
			}
			added := got[len(original):]
			for _, want := range []string{cvarEnabled + " = 1", cvarActions + " = 1"} {
				if !strings.Contains(added, want) {
					t.Errorf("missing %q in %q", want, added)
				}
			}
			if strings.Contains(added, cvarDebugInfo) {
				t.Error("debug info added without asking")
			}
			if strings.Contains(original, "\r\n") && strings.Count(added, "\n") != strings.Count(added, "\r\n") {
				t.Errorf("line endings not kept: %q", added)
			}
			c := ReadTelemetryConfig(in)
			if !c.Enabled || !c.Actions {
				t.Errorf("after Enable: %+v", c)
			}

			// Idempotent.
			changed, backup, _, err = EnableTelemetry(in, EnableOptions{Now: fixedNow})
			if err != nil || changed || backup != "" {
				t.Fatalf("second Enable = %v %q %v", changed, backup, err)
			}

			changed, err = DisableTelemetry(in)
			if err != nil || !changed {
				t.Fatalf("Disable = %v %v", changed, err)
			}
			if got := readFile(t, path); got != original {
				t.Fatalf("after Disable:\n got %q\nwant %q", got, original)
			}
			changed, err = DisableTelemetry(in)
			if err != nil || changed {
				t.Fatalf("second Disable = %v %v", changed, err)
			}
			// Only user.cfg and its backup: no temporary files left behind.
			if names := listDir(t, dir); len(names) != 2 {
				t.Errorf("folder holds %v", names)
			}
		})
	}
}

func TestEnableCreatesMissingFile(t *testing.T) {
	dir := t.TempDir()
	in := Install{Channel: "PTU", Dir: dir}
	changed, backup, _, err := EnableTelemetry(in, EnableOptions{DebugInfo: true})
	if err != nil || !changed || backup != "" {
		t.Fatalf("Enable = %v %q %v", changed, backup, err)
	}
	got := readFile(t, filepath.Join(dir, "user.cfg"))
	pass, _ := ReadPassphrase(in) // made up by EnableTelemetry
	want := blockBegin + "\r\n" + cvarEnabled + " = 1\r\n" + cvarActions + " = 1\r\n" + cvarDebugInfo + " = 1\r\n" + cvarPassphrase + " = " + pass + "\r\n" + blockEnd + "\r\n"
	if got != want {
		t.Fatalf("new user.cfg:\n%q\nwant\n%q", got, want)
	}
	if _, err := DisableTelemetry(in); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, "user.cfg")); got != "" {
		t.Fatalf("after Disable: %q", got)
	}
}

func TestEnableUpdatesItsOwnLines(t *testing.T) {
	dir := t.TempDir()
	in := Install{Channel: "LIVE", Dir: dir}
	original := "a = 1\n"
	path := filepath.Join(dir, "user.cfg")
	write(t, path, original)
	backups := t.TempDir()
	if _, _, _, err := EnableTelemetry(in, EnableOptions{BackupDir: backups, Now: fixedNow}); err != nil {
		t.Fatal(err)
	}
	changed, backup, _, err := EnableTelemetry(in, EnableOptions{DebugInfo: true, BackupDir: backups, Now: fixedNow})
	if err != nil || !changed {
		t.Fatalf("Enable with debug = %v %v", changed, err)
	}
	// Same second: a second backup name, not an overwrite.
	if filepath.Dir(backup) != backups || !strings.HasSuffix(backup, "-2.bak") {
		t.Errorf("backup = %q", backup)
	}
	got := readFile(t, path)
	if strings.Count(got, blockBegin) != 1 || !strings.Contains(got, cvarDebugInfo+" = 1\n") {
		t.Fatalf("user.cfg = %q", got)
	}
	if _, err := DisableTelemetry(in); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != original {
		t.Fatalf("after Disable: %q", got)
	}
}

func TestEnableWhenThePlayerAlreadyDidIt(t *testing.T) {
	dir := t.TempDir()
	in := Install{Channel: "LIVE", Dir: dir}
	original := "server.game.telemetry.enabled = 1\r\nSERVER.GAME.TELEMETRY.TRIGGER.ACTIONS.ENABLED = 1\r\nserver.game.telemetry.passphrase = mine\r\n"
	path := filepath.Join(dir, "user.cfg")
	write(t, path, original)
	changed, backup, _, err := EnableTelemetry(in, EnableOptions{})
	if err != nil || changed || backup != "" {
		t.Fatalf("Enable = %v %q %v", changed, backup, err)
	}
	if readFile(t, path) != original || len(listDir(t, dir)) != 1 {
		t.Fatal("the file was touched")
	}
	// Disable leaves the player's own lines alone.
	if changed, err := DisableTelemetry(in); err != nil || changed {
		t.Fatalf("Disable = %v %v", changed, err)
	}
	if readFile(t, path) != original {
		t.Fatal("the player's lines were removed")
	}
}

func TestEnableReadOnlyFile(t *testing.T) {
	dir := t.TempDir()
	in := Install{Channel: "LIVE", Dir: dir}
	path := filepath.Join(dir, "user.cfg")
	original := "g_language = english\r\n"
	write(t, path, original)
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, 0o644) })
	changed, backup, _, err := EnableTelemetry(in, EnableOptions{})
	if err == nil || changed || backup != "" {
		t.Fatalf("Enable on a read-only file = %v %q %v", changed, backup, err)
	}
	if readFile(t, path) != original {
		t.Fatal("the read-only file changed")
	}
	if names := listDir(t, dir); len(names) != 1 {
		t.Fatalf("files left behind: %v", names)
	}
}

func TestEnableRefusesUTF16AndDamagedBlocks(t *testing.T) {
	dir := t.TempDir()
	in := Install{Channel: "LIVE", Dir: dir}
	path := filepath.Join(dir, "user.cfg")
	write(t, path, "\xFF\xFEa\x00=\x001\x00")
	if _, _, _, err := EnableTelemetry(in, EnableOptions{}); !errors.Is(err, ErrUserCfgEncoding) {
		t.Fatalf("UTF-16: %v", err)
	}
	damaged := "a = 1\n" + blockBegin + "\n" + cvarEnabled + " = 1\n"
	write(t, path, damaged)
	if _, _, _, err := EnableTelemetry(in, EnableOptions{}); !errors.Is(err, ErrDamagedBlock) {
		t.Fatalf("damaged: %v", err)
	}
	if _, err := DisableTelemetry(in); !errors.Is(err, ErrDamagedBlock) {
		t.Fatalf("damaged: %v", err)
	}
	if readFile(t, path) != damaged {
		t.Fatal("a damaged file was changed")
	}
	if changed, err := DisableTelemetry(Install{Dir: t.TempDir()}); err != nil || changed {
		t.Fatalf("missing file: %v %v", changed, err)
	}
}

func TestWatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "actionmaps.xml")
	write(t, path, "<ActionMaps/>")
	var calls atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		watch(ctx, path, 20*time.Millisecond, func() { calls.Add(1) })
		close(done)
	}()
	time.Sleep(60 * time.Millisecond)
	if calls.Load() != 0 {
		t.Fatal("called without a change")
	}
	// Several writes in a row are one change once the file settles.
	for i := 0; i < 3; i++ {
		write(t, path, strings.Repeat("x", 10+i))
		time.Sleep(5 * time.Millisecond)
	}
	deadline := time.Now().Add(2 * time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	if n := calls.Load(); n != 1 {
		t.Fatalf("called %d times, want 1", n)
	}
	os.Remove(path)
	deadline = time.Now().Add(2 * time.Second)
	for calls.Load() == 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if calls.Load() != 2 {
		t.Fatal("a removed file is a change")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Watch did not stop")
	}
}
