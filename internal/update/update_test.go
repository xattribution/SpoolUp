package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"3.0.1", "3.0.0", true},
		{"3.0.0", "3.0.0", false},
		{"3.0.0", "3.0.0-dev", true},
		{"3.0.0-rc1", "3.0.0", false},
		{"3.10.0", "3.9.9", true},
		{"v4.0", "3.99.99", true},
		{"2.2.1", "3.0.0-dev", false},
		{"garbage", "3.0.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestCheck(t *testing.T) {
	var hits atomic.Int32
	var body atomic.Value
	body.Store(`{"tag_name":"v3.0.1","html_url":"https://github.com/xattribution/SpoolUp/releases/tag/v3.0.1","body":"Fixes."}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		// Nothing but the request: no query, no cookies, the product name as agent.
		if r.Header.Get("User-Agent") != "SpoolUp" || r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" || r.ContentLength > 0 {
			t.Errorf("request carried more than it should: %v %q", r.Header, r.URL.RawQuery)
		}
		w.Write([]byte(body.Load().(string)))
	}))
	defer srv.Close()

	var seen []Info
	c := New(Options{Current: "3.0.0", URL: srv.URL, OnChange: func(i Info) { seen = append(seen, i) }})
	if !c.Check(context.Background()) {
		t.Fatal("check failed")
	}
	got := c.Info()
	if !got.Available || got.Version != "3.0.1" || !strings.HasSuffix(got.URL, "/v3.0.1") || got.Notes != "Fixes." {
		t.Fatalf("info: %+v", got)
	}
	// the same answer again: no change to tell
	c.Check(context.Background())
	if len(seen) != 1 {
		t.Fatalf("OnChange %d times", len(seen))
	}
	// a link anywhere else is replaced by SpoolUp's own releases page
	body.Store(`{"tag_name":"3.0.2","html_url":"https://evil.example/x","body":""}`)
	c.Check(context.Background())
	if u := c.Info().URL; u != "https://github.com/xattribution/SpoolUp/releases/latest" {
		t.Fatalf("url: %s", u)
	}
	// same version as running: nothing available
	body.Store(`{"tag_name":"v3.0.0","html_url":"https://github.com/xattribution/SpoolUp/releases/tag/v3.0.0"}`)
	c.Check(context.Background())
	if c.Info().Available {
		t.Fatal("the running version is not an update")
	}
}

func TestFailuresAreQuiet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/500":
			w.WriteHeader(500)
		case "/bad":
			w.Write([]byte("{not json"))
		case "/slow":
			select {
			case <-r.Context().Done():
			case <-time.After(10 * time.Second):
			}
		case "/pre":
			w.Write([]byte(`{"tag_name":"v9.0.0","prerelease":true}`))
		}
	}))
	defer srv.Close()
	for _, p := range []string{"/500", "/bad", "/pre"} {
		c := New(Options{Current: "3.0.0", URL: srv.URL + p})
		if c.Check(context.Background()) || c.Info().Available {
			t.Errorf("%s: %+v", p, c.Info())
		}
	}
	c := New(Options{Current: "3.0.0", URL: srv.URL + "/slow", Client: &http.Client{Timeout: 200 * time.Millisecond}})
	start := time.Now()
	if c.Check(context.Background()) || time.Since(start) > 3*time.Second {
		t.Fatal("a slow server held the check")
	}
}

func TestRunRespectsSetting(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write([]byte(`{"tag_name":"v3.0.1","html_url":"https://github.com/xattribution/SpoolUp/releases/tag/v3.0.1"}`))
	}))
	defer srv.Close()
	var on atomic.Bool
	c := New(Options{Current: "3.0.0", URL: srv.URL, Every: time.Hour, Enabled: on.Load})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	time.Sleep(100 * time.Millisecond)
	if hits.Load() != 0 {
		t.Fatal("checked while turned off")
	}
	on.Store(true)
	c.Nudge()
	deadline := time.Now().Add(2 * time.Second)
	for hits.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if hits.Load() != 1 || !c.Info().Available {
		t.Fatalf("hits %d info %+v", hits.Load(), c.Info())
	}
	cancel()
	<-done
}
