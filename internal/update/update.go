// Package update asks GitHub, once at start and then once a day, whether a
// newer SpoolUp has been released. It is the core's only call to the internet
// and the player can turn it off (settings.updateCheck). It sends nothing but
// the request itself: no identifiers, no version, no usage data. Nothing is
// downloaded or installed; the Bridge shows a quiet row with a link to the
// release page and the player decides.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// LatestURL is GitHub's "latest release" API for SpoolUp.
const LatestURL = "https://api.github.com/repos/xattribution/SpoolUp/releases/latest"

// Info is the status's `update` object (PROTOCOL §8).
type Info struct {
	Available bool   `json:"available"`
	Version   string `json:"version"` // the newest release, "" before a check succeeded
	URL       string `json:"url"`     // its release page
	Notes     string `json:"notes"`   // the release's notes (Markdown), capped
}

// Options configure a Checker. The zero value checks GitHub.
type Options struct {
	// Current is the running version ("3.0.0", "3.0.0-dev").
	Current string
	// URL replaces LatestURL (tests).
	URL string
	// Enabled is asked before every check; nil means always.
	Enabled func() bool
	// OnChange is told when Info changes.
	OnChange func(Info)
	// Every is the pause between checks (default a day).
	Every  time.Duration
	Client *http.Client
	Logf   func(format string, args ...any)
}

// Checker runs the checks. Safe for concurrent use.
type Checker struct {
	o    Options
	mu   sync.Mutex
	info Info
	wake chan struct{}
}

// New returns a Checker; Run starts it.
func New(o Options) *Checker {
	if o.URL == "" {
		o.URL = LatestURL
	}
	if o.Every <= 0 {
		o.Every = 24 * time.Hour
	}
	if o.Client == nil {
		o.Client = &http.Client{Timeout: 5 * time.Second}
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	return &Checker{o: o, wake: make(chan struct{}, 1)}
}

// Info is what the last successful check found.
func (c *Checker) Info() Info {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.info
}

// Nudge checks again soon (the player just turned the check on).
func (c *Checker) Nudge() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Run checks at once, then every Options.Every, until ctx ends. A failed check
// is silent: the player is offline, or GitHub is slow, and tomorrow is fine.
func (c *Checker) Run(ctx context.Context) {
	for {
		if c.o.Enabled == nil || c.o.Enabled() {
			c.Check(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(c.o.Every):
		case <-c.wake:
		}
	}
}

// Check asks once and reports whether it got an answer.
func (c *Checker) Check(ctx context.Context) bool {
	rel, err := fetch(ctx, c.o.Client, c.o.URL)
	if err != nil {
		c.o.Logf("update check: %v", err)
		return false
	}
	next := Info{Version: strings.TrimPrefix(strings.TrimPrefix(rel.Tag, "v"), "V"), URL: rel.URL, Notes: capNotes(rel.Body)}
	next.Available = Newer(next.Version, c.o.Current)
	c.mu.Lock()
	changed := next != c.info
	c.info = next
	c.mu.Unlock()
	if changed && c.o.OnChange != nil {
		c.o.OnChange(next)
	}
	return true
}

type release struct {
	Tag        string `json:"tag_name"`
	URL        string `json:"html_url"`
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

func fetch(ctx context.Context, hc *http.Client, url string) (*release, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	// GitHub's API asks for a User-Agent; the product name is all it gets.
	req.Header.Set("User-Agent", "SpoolUp")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("GitHub answered " + strconv.Itoa(resp.StatusCode))
	}
	var r release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return nil, err
	}
	if r.Draft || r.Prerelease || r.Tag == "" {
		return nil, errors.New("no released version")
	}
	// Only ever link to SpoolUp's own release pages.
	if !strings.HasPrefix(r.URL, "https://github.com/xattribution/SpoolUp/") {
		r.URL = "https://github.com/xattribution/SpoolUp/releases/latest"
	}
	return &r, nil
}

// capNotes keeps the Bridge's row light: notes are a teaser, the page has the rest.
func capNotes(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	const max = 2000
	if len(s) <= max {
		return s
	}
	cut := strings.LastIndexByte(s[:max], '\n')
	if cut < max/2 {
		cut = max
	}
	return strings.TrimSpace(s[:cut]) + "\n…"
}

// Newer reports whether version a is newer than b, comparing the numbers of
// major.minor.patch. A build of b with a suffix ("3.0.0-dev", "3.0.0-rc1") is
// older than the plain release of the same numbers.
func Newer(a, b string) bool {
	na, sa := split(a)
	nb, sb := split(b)
	if na == nil {
		return false
	}
	for i := 0; i < 3; i++ {
		if na[i] != nb[i] {
			return na[i] > nb[i]
		}
	}
	return sa == "" && sb != ""
}

func split(v string) (nums []int, suffix string) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	core, suffix, _ := strings.Cut(v, "-")
	if i := strings.IndexByte(core, '+'); i >= 0 {
		core = core[:i]
	}
	parts := strings.Split(core, ".")
	out := make([]int, 3)
	for i, p := range parts {
		if i >= 3 {
			break
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, ""
		}
		out[i] = n
	}
	return out, suffix
}
