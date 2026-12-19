package lights

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// recorder is a fake HTTP device's log of requests.
type recorder struct {
	mu   sync.Mutex
	reqs []recReq
}

type recReq struct {
	at     time.Time
	method string
	path   string
	body   []byte
	hdr    http.Header
}

func (r *recorder) add(req *http.Request) recReq {
	b, _ := io.ReadAll(req.Body)
	rr := recReq{at: time.Now(), method: req.Method, path: req.URL.Path, body: b, hdr: req.Header.Clone()}
	r.mu.Lock()
	r.reqs = append(r.reqs, rr)
	r.mu.Unlock()
	return rr
}

func (r *recorder) all() []recReq {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recReq(nil), r.reqs...)
}

func (r *recorder) match(method, path string) []recReq {
	var out []recReq
	for _, q := range r.all() {
		if q.method == method && (path == "" || q.path == path) {
			out = append(out, q)
		}
	}
	return out
}

func (r *recorder) reset() {
	r.mu.Lock()
	r.reqs = nil
	r.mu.Unlock()
}

// logBuf collects a Manager's log lines.
type logBuf struct {
	mu    sync.Mutex
	lines []string
}

func (l *logBuf) logf(f string, a ...any) {
	l.mu.Lock()
	l.lines = append(l.lines, fmt.Sprintf(f, a...))
	l.mu.Unlock()
}

func (l *logBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

// newTestManager writes lights.json with the outputs (and palette) and opens
// a Manager on it.
func newTestManager(t *testing.T, calm bool, pal map[string]Look, outs ...Config) (*Manager, *logBuf) {
	t.Helper()
	dir := t.TempDir()
	for i := range outs {
		if outs[i].ID == "" {
			outs[i].ID = fmt.Sprintf("%s-%d", outs[i].Kind, i)
		}
	}
	b, _ := json.Marshal(fileData{Version: 1, Calm: calm, Palette: pal, Outputs: outs})
	if err := os.WriteFile(filepath.Join(dir, FileName), b, 0o600); err != nil {
		t.Fatal(err)
	}
	logs := &logBuf{}
	m := New(Options{Dir: dir, Logf: logs.logf})
	return m, logs
}

func waitFor(t *testing.T, d time.Duration, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// maxInWindow is the most events in any half-open window of length w.
func maxInWindow(ts []time.Time, w time.Duration) int {
	best := 0
	for i := range ts {
		n := 0
		for _, s := range ts[i:] {
			if s.Sub(ts[i]) < w {
				n++
			}
		}
		best = max(best, n)
	}
	return best
}

func times(rs []recReq) []time.Time {
	out := make([]time.Time, len(rs))
	for i, r := range rs {
		out[i] = r.at
	}
	return out
}

// checkNoLeaks fails if any goroutine of this package outlives Close.
func checkNoLeaks(t *testing.T) {
	t.Helper()
	var leaked string
	for i := 0; i < 200; i++ {
		buf := make([]byte, 1<<20)
		buf = buf[:runtime.Stack(buf, true)]
		leaked = ""
		for _, g := range strings.Split(string(buf), "\n\n") {
			if strings.Contains(g, "spoolup/internal/lights.") && !strings.Contains(g, "lights.Test") &&
				!strings.Contains(g, "lights.checkNoLeaks") && !strings.Contains(g, "lights.(*fake") {
				leaked = g
				break
			}
		}
		if leaked == "" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("goroutine left running after Close:\n%s", leaked)
}

func jsonOf(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("not JSON: %s", b)
	}
	return m
}

func compact(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
