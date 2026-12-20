package hangar

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllowedTop(t *testing.T) {
	o := Options{Start: PledgesURL}
	for u, want := range map[string]bool{
		"https://robertsspaceindustries.com/en/account/pledges": true,
		"https://robertsspaceindustries.com/connect?jumpto=/x":  true,
		"https://cdn.robertsspaceindustries.com/a.js":           true,
		"about:blank": true,
		"http://robertsspaceindustries.com/en/account/pledges":   false,
		"https://robertsspaceindustries.com.example.net/":        false,
		"https://evilrobertsspaceindustries.com/":                false,
		"https://user@robertsspaceindustries.com/":               false,
		"https://example.com/?r=robertsspaceindustries.com":      false,
		"http://127.0.0.1:9000/en/account/pledges":               false,
		"file:///C:/Windows/win.ini":                             false,
		"javascript:alert(1)":                                    false,
		"https://www.google.com/recaptcha/api2/anchor?k=example": false,
	} {
		if got := o.AllowedTop(u); got != want {
			t.Errorf("AllowedTop(%q) = %v, want %v", u, got, want)
		}
	}
	dev := Options{Start: "http://127.0.0.1:9000/en/account/pledges", Dev: true}
	if !dev.AllowedTop("http://127.0.0.1:9000/en/account/pledges?page=2") || dev.AllowedTop("http://127.0.0.1:9001/") ||
		!dev.AllowedTop(PledgesURL) {
		t.Error("dev: the fixture's origin and RSI only")
	}
	if (&Options{Start: "http://192.168.1.20:8765/", Dev: true}).AllowedTop("http://192.168.1.20:8765/") {
		t.Error("dev: a start page off this PC was allowed")
	}
	for u, want := range map[string]bool{
		PledgesURL: true, "https://robertsspaceindustries.com/account/pledges/": true,
		"https://robertsspaceindustries.com/de/account/pledges?page=2": true,
		"https://robertsspaceindustries.com/en/account/settings":       false,
		"https://example.com/account/pledges":                          false,
	} {
		if got := o.IsPledges(u); got != want {
			t.Errorf("IsPledges(%q) = %v", u, got)
		}
	}
}

func TestParseReadKeepsShipsOnly(t *testing.T) {
	r, raw, err := ParseRead(`{"v":1,"state":"ok","pages":1,"unsure":2,"ships":[{"name":"Aurora MR","maker":"RSI","custom":"","pledge":"900001","value":"$45"}],"handle":"TestPilot"}`)
	if err != nil || r.State != "ok" || len(r.Ships) != 1 || r.Unsure != 2 {
		t.Fatalf("%v %+v", err, r)
	}
	for _, s := range []string{"900001", "$45", "TestPilot", "pledge", "handle"} {
		if strings.Contains(string(raw), s) {
			t.Errorf("%q kept: %s", s, raw)
		}
	}
	if _, _, err := ParseRead("not json"); err == nil {
		t.Error("a broken answer was read")
	}
}

// The scripts the window runs are valid JavaScript around read.js.
func TestScriptsParse(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	dir := t.TempDir()
	for name, src := range map[string]string{"start.js": startScript("__spoolup_k"), "poll.js": pollScript(`__spoolup_"k`)} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(node, "--check", p).CombinedOutput(); err != nil {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
	}
	k, _ := json.Marshal("x")
	if !strings.Contains(startScript("x"), "var k="+string(k)) {
		t.Error("the key isn't quoted")
	}
}
