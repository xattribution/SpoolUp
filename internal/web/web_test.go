package web

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

var bigJS = strings.Repeat("console.log('spool up');\n", 200)

func testFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html><title>deck</title>" + strings.Repeat(" ", 300))},
		"app.js":               {Data: []byte(bigJS)},
		"tiny.css":             {Data: []byte("a{}")},
		"font.woff2":           {Data: bytes.Repeat([]byte{1}, 1000)},
		"manifest.webmanifest": {Data: []byte(`{}`)},
		"icon.svg":             {Data: []byte("<svg/>")},
		"mod.mjs":              {Data: []byte("export{}")},
		"data.json":            {Data: []byte("[]")},
		"sub/index.html":       {Data: []byte("sub")},
		".secret":              {Data: []byte("no")},
	}
}

func get(t *testing.T, h http.Handler, method, target string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, target, nil)
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestMIMETypes(t *testing.T) {
	h := NewFiles(testFS())
	for path, want := range map[string]string{
		"/":                     "text/html; charset=utf-8",
		"/app.js":               "text/javascript; charset=utf-8",
		"/mod.mjs":              "text/javascript; charset=utf-8",
		"/font.woff2":           "font/woff2",
		"/manifest.webmanifest": "application/manifest+json; charset=utf-8",
		"/icon.svg":             "image/svg+xml",
		"/data.json":            "application/json; charset=utf-8",
	} {
		w := get(t, h, "GET", path, nil)
		if w.Code != 200 || w.Header().Get("Content-Type") != want {
			t.Errorf("%s: %d %q", path, w.Code, w.Header().Get("Content-Type"))
		}
	}
}

func TestHeadersAndCaching(t *testing.T) {
	h := NewFiles(testFS())
	w := get(t, h, "GET", "/", nil)
	if w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("html headers %v", w.Header())
	}
	csp := w.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "connect-src 'self' ws: wss:") || strings.Contains(csp, "http") {
		t.Errorf("csp %q", csp)
	}
	if got := get(t, h, "GET", "/app.js?v=3.0.0", nil).Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Errorf("versioned js: %q", got)
	}
	if got := get(t, h, "GET", "/app.js", nil).Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("unversioned js: %q", got)
	}
	if got := get(t, h, "GET", "/index.html?v=1", nil).Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("versioned html must still revalidate: %q", got)
	}
}

func TestETag(t *testing.T) {
	h := NewFiles(testFS())
	w := get(t, h, "GET", "/app.js", nil)
	etag := w.Header().Get("ETag")
	if !strings.HasPrefix(etag, `"`) || strings.HasPrefix(etag, "W/") {
		t.Fatalf("etag %q", etag)
	}
	if w2 := get(t, h, "GET", "/app.js", map[string]string{"If-None-Match": etag}); w2.Code != 304 || w2.Body.Len() != 0 {
		t.Errorf("revalidation: %d", w2.Code)
	}
	if w2 := get(t, h, "GET", "/app.js", map[string]string{"If-None-Match": `"other", ` + etag}); w2.Code != 304 {
		t.Errorf("list revalidation: %d", w2.Code)
	}
	gz := get(t, h, "GET", "/app.js", map[string]string{"Accept-Encoding": "gzip"})
	if gz.Header().Get("ETag") == etag {
		t.Errorf("gzip form shares the identity ETag")
	}
	if w2 := get(t, h, "GET", "/app.js", map[string]string{"If-None-Match": etag, "Accept-Encoding": "gzip"}); w2.Code != 200 {
		t.Errorf("identity etag matched the gzip form: %d", w2.Code)
	}
}

func TestGzip(t *testing.T) {
	h := NewFiles(testFS())
	w := get(t, h, "GET", "/app.js", map[string]string{"Accept-Encoding": "br, gzip"})
	if w.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(w.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("not gzipped: %v", w.Header())
	}
	zr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(zr)
	if string(body) != bigJS {
		t.Errorf("gzip body differs")
	}
	if w.Header().Get("Content-Length") == "" {
		t.Errorf("no content length")
	}
	for _, tc := range []struct{ path, ae string }{
		{"/app.js", "gzip;q=0"}, {"/app.js", ""}, {"/font.woff2", "gzip"}, {"/tiny.css", "gzip"},
	} {
		if w := get(t, h, "GET", tc.path, map[string]string{"Accept-Encoding": tc.ae}); w.Header().Get("Content-Encoding") != "" {
			t.Errorf("%s with %q was compressed", tc.path, tc.ae)
		}
	}
}

func TestHEAD(t *testing.T) {
	h := NewFiles(testFS())
	w := get(t, h, "HEAD", "/app.js", nil)
	if w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("Content-Length") != "5000" {
		t.Errorf("HEAD: %d len %d cl %q", w.Code, w.Body.Len(), w.Header().Get("Content-Length"))
	}
	if w := get(t, h, "POST", "/app.js", nil); w.Code != 405 {
		t.Errorf("POST: %d", w.Code)
	}
}

func TestPaths(t *testing.T) {
	h := NewFiles(testFS())
	if w := get(t, h, "GET", "/sub/", nil); w.Body.String() != "sub" {
		t.Errorf("dir index: %q", w.Body.String())
	}
	if w := get(t, h, "GET", "/sub", nil); w.Body.String() != "sub" {
		t.Errorf("dir without slash: %q", w.Body.String())
	}
	for _, p := range []string{"/.secret", "/missing.js", "/sub/../.secret", `/..\..\windows\win.ini`, "/C:/x", "/app.js%00"} {
		r := httptest.NewRequest("GET", "/", nil)
		r.URL.Path = p
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 404 {
			t.Errorf("%q: %d", p, w.Code)
		}
	}
}

func TestTraversalOnDisk(t *testing.T) {
	root := t.TempDir()
	pub := filepath.Join(root, "public")
	os.Mkdir(pub, 0o755)
	os.WriteFile(filepath.Join(root, "secret.txt"), []byte("secret"), 0o644)
	os.WriteFile(filepath.Join(pub, "a.txt"), []byte("a"), 0o644)
	h := NewFiles(os.DirFS(pub))
	for _, p := range []string{"/../secret.txt", "/..%2fsecret.txt", "/%2e%2e/secret.txt", `/..\secret.txt`, "/a.txt/../../secret.txt"} {
		r := httptest.NewRequest("GET", "/", nil)
		r.URL.Path = p
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if strings.Contains(w.Body.String(), "secret") {
			t.Errorf("%q leaked the file outside", p)
		}
	}
}

func TestDirFSPicksUpEdits(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.js")
	os.WriteFile(file, []byte(bigJS), 0o644)
	h := NewFiles(os.DirFS(dir))
	first := get(t, h, "GET", "/app.js", nil)
	os.WriteFile(file, []byte(bigJS+"// edited\n"), 0o644)
	os.Chtimes(file, time.Now().Add(time.Second), time.Now().Add(time.Second))
	second := get(t, h, "GET", "/app.js", nil)
	if !strings.HasSuffix(second.Body.String(), "// edited\n") || second.Header().Get("ETag") == first.Header().Get("ETag") {
		t.Errorf("edit not served")
	}
}

func TestJSONHelpers(t *testing.T) {
	w := httptest.NewRecorder()
	JSON(w, 201, map[string]string{"a": "<b>"})
	if w.Code != 201 || w.Header().Get("Content-Type") != "application/json; charset=utf-8" ||
		w.Header().Get("Cache-Control") != "no-store" || strings.TrimSpace(w.Body.String()) != `{"a":"<b>"}` {
		t.Errorf("JSON: %d %v %q", w.Code, w.Header(), w.Body.String())
	}

	read := func(ctype, body string) (map[string]any, error) {
		r := httptest.NewRequest("POST", "/api/x", strings.NewReader(body))
		if ctype != "" {
			r.Header.Set("Content-Type", ctype)
		}
		var v map[string]any
		return v, ReadJSON(r, &v, 32)
	}
	if v, err := read("application/json; charset=utf-8", `{"code":"abc"}`); err != nil || v["code"] != "abc" {
		t.Errorf("good body: %v %v", v, err)
	}
	for _, tc := range []struct {
		ctype, body string
		status      int
	}{
		{"text/plain", `{}`, 415},
		{"", `{}`, 415},
		{"application/json", `{"x":"` + strings.Repeat("a", 40) + `"}`, 413},
		{"application/json", `{"x":`, 400},
		{"application/json", `{} {}`, 400},
	} {
		_, err := read(tc.ctype, tc.body)
		re, ok := err.(*RequestError)
		if !ok || re.Status != tc.status {
			t.Errorf("%q %q: %v, want %d", tc.ctype, tc.body, err, tc.status)
		}
		w := httptest.NewRecorder()
		WriteError(w, err)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), `"error"`) {
			t.Errorf("WriteError: %d %s", w.Code, w.Body.String())
		}
	}
}

func TestMux(t *testing.T) {
	m := NewMux()
	m.Get("/api/devices", func(w http.ResponseWriter, r *http.Request) { JSON(w, 200, []int{}) })
	m.Post("/api/devices/{id}/revoke", func(w http.ResponseWriter, r *http.Request) { JSON(w, 200, r.PathValue("id")) })
	if w := get(t, m, "GET", "/api/devices", nil); w.Code != 200 {
		t.Errorf("GET: %d", w.Code)
	}
	if w := get(t, m, "HEAD", "/api/devices", nil); w.Code != 200 {
		t.Errorf("HEAD: %d", w.Code)
	}
	w := get(t, m, "DELETE", "/api/devices", nil)
	if w.Code != 405 || !strings.Contains(w.Header().Get("Allow"), "GET") {
		t.Errorf("DELETE: %d %q", w.Code, w.Header().Get("Allow"))
	}
	if w := get(t, m, "POST", "/api/devices/ab12/revoke", nil); strings.TrimSpace(w.Body.String()) != `"ab12"` {
		t.Errorf("path value: %q", w.Body.String())
	}
	if w := get(t, m, "GET", "/nope", nil); w.Code != 404 || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("404: %d", w.Code)
	}
}

func TestIsLoopback(t *testing.T) {
	for _, tc := range []struct {
		remote, host string
		want         bool
	}{
		{"127.0.0.1:5000", "localhost:8765", true},
		{"127.0.0.1:5000", "127.0.0.1:8765", true},
		{"[::1]:5000", "[::1]:8765", true},
		{"[::1]:5000", "LOCALHOST", true},
		{"127.0.0.1:5000", "evil.example:8765", false}, // DNS rebinding
		{"127.0.0.1:5000", "192.168.1.20:8765", false},
		{"192.168.1.30:5000", "localhost:8765", false},
		{"garbage", "localhost", false},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr, r.Host = tc.remote, tc.host
		if got := IsLoopback(r); got != tc.want {
			t.Errorf("%s via %s: %v", tc.remote, tc.host, got)
		}
	}
}

func TestAcceptsGzip(t *testing.T) {
	for h, want := range map[string]bool{
		"gzip": true, "deflate, gzip;q=1.0": true, "gzip;q=0": false, "gzip; q=0.000": false,
		"gzip;q=0.5": true, "*": true, "identity": false, "": false, "GZIP": true,
	} {
		if acceptsGzip(h) != want {
			t.Errorf("%q: %v", h, !want)
		}
	}
}
