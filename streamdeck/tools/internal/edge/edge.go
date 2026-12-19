// Package edge screenshots an HTML page with headless Edge (or Chrome), for
// the Stream Deck build's PNG images and the design contact sheet.
package edge

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Find looks for Edge, then Chrome, in their usual places; $SPOOLUP_BROWSER wins.
func Find() string {
	for _, p := range []string{
		os.Getenv("SPOOLUP_BROWSER"),
		os.Getenv("ProgramFiles(x86)") + `\Microsoft\Edge\Application\msedge.exe`,
		os.Getenv("ProgramFiles") + `\Microsoft\Edge\Application\msedge.exe`,
		os.Getenv("ProgramFiles") + `\Google\Chrome\Application\chrome.exe`,
		os.Getenv("LOCALAPPDATA") + `\Google\Chrome\Application\chrome.exe`,
	} {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// Shoot renders htmlPath at w×h CSS px (device scale 1) into png. With
// transparent set, the page background stays see-through.
func Shoot(browser, htmlPath, png string, w, h int, transparent bool) error {
	if browser == "" {
		browser = Find()
	}
	if browser == "" {
		return errors.New("no Edge or Chrome found (set SPOOLUP_BROWSER)")
	}
	abs, err := filepath.Abs(htmlPath)
	if err != nil {
		return err
	}
	out, err := filepath.Abs(png)
	if err != nil {
		return err
	}
	os.Remove(out)
	prof, err := os.MkdirTemp("", "spoolup-edge-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(prof)
	args := []string{"--headless=new", "--disable-gpu", "--hide-scrollbars", "--force-device-scale-factor=1",
		"--user-data-dir=" + prof, "--no-first-run", "--disable-extensions",
		fmt.Sprintf("--window-size=%d,%d", w, h), "--screenshot=" + out}
	if transparent {
		args = append(args, "--default-background-color=00000000")
	}
	args = append(args, "file:///"+filepath.ToSlash(abs))
	msg, err := exec.Command(browser, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, msg)
	}
	if _, err := os.Stat(out); err != nil {
		return fmt.Errorf("no screenshot: %s", msg)
	}
	return nil
}
