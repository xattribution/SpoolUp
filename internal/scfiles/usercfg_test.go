package scfiles

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUserCfgUTF16WithoutAMark(t *testing.T) {
	dir := t.TempDir()
	in := Install{Channel: "LIVE", Dir: dir}
	path := filepath.Join(dir, "user.cfg")
	original := "a\x00 \x00=\x00 \x001\x00\r\x00\n\x00"
	write(t, path, original)
	if _, _, _, err := EnableTelemetry(in, EnableOptions{}); !errors.Is(err, ErrUserCfgEncoding) {
		t.Fatalf("Enable: %v", err)
	}
	if _, err := DisableTelemetry(in); !errors.Is(err, ErrUserCfgEncoding) {
		t.Fatalf("Disable: %v", err)
	}
	if readFile(t, path) != original || len(listDir(t, dir)) != 1 {
		t.Fatal("the file was touched")
	}
}

func TestUserCfgHardLinkIsLeftAlone(t *testing.T) {
	dir := t.TempDir()
	in := Install{Channel: "LIVE", Dir: dir}
	shared := filepath.Join(t.TempDir(), "user.cfg")
	original := "g_language = english\r\n"
	write(t, shared, original)
	path := filepath.Join(dir, "user.cfg")
	if err := os.Link(shared, path); err != nil {
		t.Skipf("no hard links here: %v", err)
	}
	_, _, _, err := EnableTelemetry(in, EnableOptions{})
	if !errors.Is(err, ErrUserCfgLinked) {
		t.Fatalf("Enable on a hard link: %v", err)
	}
	// the error tells the player what to add by hand
	for _, want := range []string{cvarEnabled + " = 1", cvarActions + " = 1", cvarDebugInfo + " = 1"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error doesn't name %q: %v", want, err)
		}
	}
	if _, err := DisableTelemetry(in); !errors.Is(err, ErrUserCfgLinked) {
		t.Fatalf("Disable on a hard link: %v", err)
	}
	if readFile(t, shared) != original || readFile(t, path) != original || len(listDir(t, dir)) != 1 {
		t.Fatal("a linked file was touched")
	}
}

func TestUserCfgSymlinkIsLeftAlone(t *testing.T) {
	dir := t.TempDir()
	in := Install{Channel: "PTU", Dir: dir}
	target := filepath.Join(t.TempDir(), "user.cfg")
	write(t, target, "a = 1\n")
	if err := os.Symlink(target, filepath.Join(dir, "user.cfg")); err != nil {
		t.Skipf("can't make a symbolic link here (Windows needs developer mode): %v", err)
	}
	if _, _, _, err := EnableTelemetry(in, EnableOptions{}); !errors.Is(err, ErrUserCfgLinked) {
		t.Fatalf("Enable on a symbolic link: %v", err)
	}
	if readFile(t, target) != "a = 1\n" {
		t.Fatal("the link's target changed")
	}
}

func TestDisableRemovesEveryBlock(t *testing.T) {
	dir := t.TempDir()
	in := Install{Channel: "LIVE", Dir: dir}
	path := filepath.Join(dir, "user.cfg")
	block := blockBegin + "\r\n" + cvarEnabled + " = 1\r\n" + cvarActions + " = 1\r\n" + blockEnd + "\r\n"
	write(t, path, "a = 1\r\n"+block+"b = 2\r\n"+block)
	changed, err := DisableTelemetry(in)
	if err != nil || !changed {
		t.Fatalf("Disable = %v %v", changed, err)
	}
	if got := readFile(t, path); got != "a = 1\r\nb = 2\r\n" {
		t.Fatalf("after Disable: %q", got)
	}
}

func TestEnableWarnsWhenTheServiceIsOpenToTheNetwork(t *testing.T) {
	dir := t.TempDir()
	in := Install{Channel: "LIVE", Dir: dir}
	path := filepath.Join(dir, "user.cfg")
	write(t, path, "grpc.client.server.external = 1\r\n")
	changed, _, warning, err := EnableTelemetry(in, EnableOptions{Now: fixedNow})
	if err != nil || !changed || warning != ExternalWarning {
		t.Fatalf("Enable = %v %q %v", changed, warning, err)
	}
	if !strings.Contains(readFile(t, path), "grpc.client.server.external = 1") {
		t.Fatal("the player's own line was changed")
	}
	write(t, filepath.Join(dir, "user.cfg"), "grpc.client.server.external = 0\r\n")
	if _, _, warning, _ := EnableTelemetry(in, EnableOptions{Now: fixedNow}); warning != "" {
		t.Fatalf("warning with external = 0: %q", warning)
	}
}
