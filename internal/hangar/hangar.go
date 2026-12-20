// Package hangar is SpoolUp's RSI hangar window: a Microsoft Edge WebView2
// window of SpoolUp's own that opens RSI's pledges page, where the player
// signs in on RSI's own site. Once the page lists the player's pledges, a
// script in the page (read.js) reads every page of the list and returns the
// ships only (model, maker, the player's name for the ship), and the window
// hands that to the core and closes.
//
// The window has a profile folder of its own (so the RSI sign-in lasts
// between refreshes), Windows-account sign-in, saved passwords and autofill
// off, permission requests denied, downloads canceled, no DevTools and no
// context menu. Its page may go only to robertsspaceindustries.com and its
// subdomains (frames anywhere, so sign-in checks work); a pop-up on that site
// opens in the same window and any other is dropped. Nothing of WebView2 is
// loaded until Open.
//
// Windows only; elsewhere Open returns ErrUnsupported.
package hangar

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// PledgesURL is where the window opens.
const PledgesURL = "https://robertsspaceindustries.com/en/account/pledges"

// Site is the one site the window's page may go to (and its subdomains).
const Site = "robertsspaceindustries.com"

var (
	// ErrUnsupported: not Windows.
	ErrUnsupported = errors.New("hangar: the hangar window needs Windows")
	// ErrNoRuntime: the WebView2 runtime isn't installed.
	ErrNoRuntime = errors.New("hangar: the WebView2 runtime isn't installed")
)

//go:embed read.js
var readJS string

// Options configure the window.
type Options struct {
	Title   string // the window's title
	DataDir string // the window's own WebView2 profile folder (a full path)
	// Start is the page to open: PledgesURL, or a loopback test page (Dev).
	Start string
	// Dev also allows Start's own origin (http on 127.0.0.1 or localhost):
	// the core's --dev --hangar-url, for trying the window on a fixture.
	Dev bool
	// OnRead gets each finished read (any goroutine): its state, and for
	// "ok", the ships. Returning true closes the window.
	OnRead func(r Read, raw []byte) bool
	// OnClosed is called once when the window has closed.
	OnClosed func()
	Logf     func(format string, args ...any)
}

// Ship is one ship the page lists.
type Ship struct {
	Name   string `json:"name"`
	Maker  string `json:"maker"`
	Custom string `json:"custom"`
}

// Read is what read.js returned: state "ok" (with the ships), "nolist" (not
// signed in yet, or not the pledge list) or "error".
type Read struct {
	State  string `json:"state"`
	Pages  int    `json:"pages"`
	Ships  []Ship `json:"ships"`
	Unsure int    `json:"unsure"` // items with a maker but no kind in ship pledges
	Why    string `json:"why"`
}

// ParseRead reads read.js's answer, keeping only the fields above (so the
// core never stores more than the page script meant to return), and gives
// it back as JSON for the fleet import.
func ParseRead(s string) (Read, []byte, error) {
	var r Read
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		return r, nil, fmt.Errorf("hangar: the page's answer: %w", err)
	}
	if len(r.Ships) > 2000 {
		r.Ships = r.Ships[:2000]
	}
	b, _ := json.Marshal(struct {
		V     int    `json:"v"`
		State string `json:"state"`
		Ships []Ship `json:"ships"`
	}{1, r.State, r.Ships})
	return r, b, nil
}

// AllowedTop says whether the window's page may go to u: https on
// robertsspaceindustries.com or a subdomain, about:blank, and in Dev the
// start page's own origin.
func (o *Options) AllowedTop(u string) bool {
	if u == "about:blank" {
		return true
	}
	p, err := url.Parse(u)
	if err != nil {
		return false
	}
	h := strings.ToLower(p.Hostname())
	if p.Scheme == "https" && p.User == nil && (h == Site || strings.HasSuffix(h, "."+Site)) {
		return true
	}
	if o.Dev {
		if s, err := url.Parse(o.Start); err == nil && IsLoopbackURL(o.Start) && p.Scheme == s.Scheme && strings.EqualFold(p.Host, s.Host) {
			return true
		}
	}
	return false
}

// IsPledges says whether u is the pledge list (any language prefix), where
// the window reads.
func (o *Options) IsPledges(u string) bool {
	if !o.AllowedTop(u) || u == "about:blank" {
		return false
	}
	p, _ := url.Parse(u)
	return strings.HasSuffix(strings.TrimSuffix(p.Path, "/"), "/account/pledges")
}

// IsLoopbackURL: an http(s) address on this PC (the dev fixture).
func IsLoopbackURL(u string) bool {
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") {
		return false
	}
	h := p.Hostname()
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// startScript starts a read in the page unless one is running; pollScript
// returns its answer once it has one (and forgets it), else
// {"state":"busy"}. key is the window's own name for the answer.
func startScript(key string) string {
	k, _ := json.Marshal(key)
	return "(function(){var k=" + string(k) + ";if(window[k]&&window[k].state===\"busy\")return \"busy\";" +
		"window[k]={state:\"busy\"};(" + readJS + "\n)(window).then(function(r){window[k]=r},function(e){window[k]={v:1,state:\"error\",why:String(e&&e.name||e)}});return \"started\"})()"
}

func pollScript(key string) string {
	k, _ := json.Marshal(key)
	return "(function(){var k=" + string(k) + ";var r=window[k];if(!r)return JSON.stringify({state:\"none\"});" +
		"if(r.state!==\"busy\")delete window[k];return JSON.stringify(r)})()"
}
