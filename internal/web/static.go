// Package web serves the deck's files and helps write the JSON API: the
// static handler, security headers, JSON helpers, a method-routing mux and
// the PC-only check.
package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CSP keeps the deck self-contained: everything from this PC, nothing from
// anywhere else. Inline styles are allowed because widgets set colors and
// sizes from state; inline scripts are not.
const CSP = "default-src 'self'; connect-src 'self' ws: wss:; img-src 'self' data: blob:; " +
	"style-src 'self' 'unsafe-inline'; font-src 'self'; media-src 'self' data: blob:; " +
	"object-src 'none'; base-uri 'self'; frame-ancestors 'self'; form-action 'self'"

// SecurityHeaders sets the headers every response carries.
func SecurityHeaders(h http.Header) {
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", CSP)
	h.Set("Referrer-Policy", "no-referrer")
}

// Our own table, because mime.TypeByExtension reads the Windows registry,
// where any installed program can have changed what .js means.
var mimeTypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".htm":         "text/html; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".json":        "application/json; charset=utf-8",
	".map":         "application/json; charset=utf-8",
	".webmanifest": "application/manifest+json; charset=utf-8",
	".txt":         "text/plain; charset=utf-8",
	".md":          "text/markdown; charset=utf-8",
	".xml":         "application/xml; charset=utf-8",
	".svg":         "image/svg+xml",
	".png":         "image/png",
	".jpg":         "image/jpeg",
	".jpeg":        "image/jpeg",
	".gif":         "image/gif",
	".webp":        "image/webp",
	".avif":        "image/avif",
	".ico":         "image/x-icon",
	".woff":        "font/woff",
	".woff2":       "font/woff2",
	".ttf":         "font/ttf",
	".otf":         "font/otf",
	".wav":         "audio/wav",
	".mp3":         "audio/mpeg",
	".ogg":         "audio/ogg",
	".m4a":         "audio/mp4",
	".webm":        "video/webm",
	".mp4":         "video/mp4",
	".wasm":        "application/wasm",
	".pdf":         "application/pdf",
}

// ContentType returns the MIME type for a file name.
func ContentType(name string) string {
	ext := strings.ToLower(path.Ext(name))
	if t, ok := mimeTypes[ext]; ok {
		return t
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return "application/octet-stream"
}

func compressible(ctype string) bool {
	ctype, _, _ = strings.Cut(ctype, ";")
	switch {
	case strings.HasPrefix(ctype, "text/"):
		return true
	case ctype == "application/json", ctype == "application/manifest+json", ctype == "application/xml",
		ctype == "image/svg+xml", ctype == "application/wasm", ctype == "image/x-icon", ctype == "font/ttf", ctype == "font/otf":
		return true
	}
	return false
}

// Files serves a file tree: an embed.FS in a release, os.DirFS in dev mode.
//
// Each file is read, hashed and (when worth it) gzipped once, then served
// from memory. The cache is checked against the file's modification time and
// size, so with os.DirFS an edited file is picked up on the next request;
// embed.FS files have no time and are never re-read.
type Files struct {
	fsys fs.FS
	mu   sync.Mutex
	// One entry per file path. Bounded by the tree itself, which is ours.
	cache map[string]*entry
}

type entry struct {
	mod   time.Time
	size  int64
	ctype string
	body  []byte
	gz    []byte // nil when compressing doesn't pay
	etag  string // of body; the gzip form gets its own
}

// NewFiles serves fsys. Index files are "index.html".
func NewFiles(fsys fs.FS) *Files {
	return &Files{fsys: fsys, cache: map[string]*entry{}}
}

func (f *Files) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	SecurityHeaders(w.Header())
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name, ok := cleanPath(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	e, err := f.load(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	h := w.Header()
	h.Set("Content-Type", e.ctype)
	h.Add("Vary", "Accept-Encoding")
	_, versioned := r.URL.Query()["v"]
	if versioned && !strings.HasPrefix(e.ctype, "text/html") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		// Revalidate every time; the ETag makes that a 304 when unchanged.
		h.Set("Cache-Control", "no-cache")
	}

	body, etag := e.body, e.etag
	if e.gz != nil && acceptsGzip(r.Header.Get("Accept-Encoding")) {
		body, etag = e.gz, gzETag(e.etag)
		h.Set("Content-Encoding", "gzip")
	}
	h.Set("ETag", etag)
	if inm := r.Header.Get("If-None-Match"); inm != "" && etagMatch(inm, etag) {
		h.Del("Content-Type")
		h.Del("Content-Encoding")
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		w.Write(body)
	}
}

// cleanPath maps a URL path to a name in the file tree, or false for anything
// that could step outside it or reach a hidden file.
func cleanPath(p string) (string, bool) {
	if strings.ContainsAny(p, "\\\x00:") {
		return "", false // Windows separators and drive or stream names
	}
	dir := strings.HasSuffix(p, "/")
	p = strings.TrimPrefix(path.Clean("/"+p), "/")
	if p == "" {
		return "index.html", true
	}
	for _, seg := range strings.Split(p, "/") {
		if strings.HasPrefix(seg, ".") {
			return "", false
		}
	}
	if dir {
		p += "/index.html"
	}
	return p, fs.ValidPath(p)
}

func (f *Files) load(name string) (*entry, error) {
	info, err := fs.Stat(f.fsys, name)
	if err == nil && info.IsDir() {
		name = path.Join(name, "index.html")
		info, err = fs.Stat(f.fsys, name)
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fs.ErrNotExist
	}
	f.mu.Lock()
	e := f.cache[name]
	f.mu.Unlock()
	if e != nil && e.mod.Equal(info.ModTime()) && e.size == info.Size() {
		return e, nil
	}
	body, err := fs.ReadFile(f.fsys, name)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	e = &entry{
		mod:   info.ModTime(),
		size:  info.Size(),
		ctype: ContentType(name),
		body:  body,
		etag:  `"` + base64.RawURLEncoding.EncodeToString(sum[:18]) + `"`,
	}
	if len(body) >= 256 && compressible(e.ctype) {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		zw.Write(body)
		zw.Close()
		if buf.Len() < len(body)*9/10 {
			e.gz = buf.Bytes()
		}
	}
	f.mu.Lock()
	f.cache[name] = e
	f.mu.Unlock()
	return e, nil
}

// A strong ETag names one representation, so the gzip form needs its own.
func gzETag(etag string) string { return strings.TrimSuffix(etag, `"`) + `-gz"` }

func etagMatch(header, etag string) bool {
	for _, t := range strings.Split(header, ",") {
		t = strings.TrimSpace(t)
		if t == "*" || strings.TrimPrefix(t, "W/") == etag {
			return true
		}
	}
	return false
}

// acceptsGzip reads Accept-Encoding, honoring "gzip;q=0" as a refusal.
func acceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		coding = strings.ToLower(strings.TrimSpace(coding))
		if coding != "gzip" && coding != "x-gzip" && coding != "*" {
			continue
		}
		q := strings.ReplaceAll(strings.ToLower(params), " ", "")
		if strings.HasPrefix(q, "q=0") && strings.Trim(strings.TrimPrefix(q, "q="), "0.") == "" {
			return false
		}
		return true
	}
	return false
}

// ---------- JSON API helpers ----------

// JSON writes v as the response body with status. API answers are never
// cached: they carry live state and sometimes tokens.
func JSON(w http.ResponseWriter, status int, v any) {
	h := w.Header()
	SecurityHeaders(h)
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := newEncoder(w)
	enc.Encode(v)
}

// Error writes {"error": msg} with status.
func Error(w http.ResponseWriter, status int, msg string) {
	JSON(w, status, map[string]string{"error": msg})
}

// RequestError is what ReadJSON returns: the status to answer with and why.
type RequestError struct {
	Status int
	Msg    string
}

func (e *RequestError) Error() string { return e.Msg }

// ReadJSON decodes the request body into v. The body must be declared
// application/json, which a web page on another site can only send after a
// CORS preflight this server never approves, so no page the player visits can
// post to the API behind their back. Errors are *RequestError.
func ReadJSON(r *http.Request, v any, maxBytes int64) error {
	ctype, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if ctype != "application/json" {
		return &RequestError{http.StatusUnsupportedMediaType, "expected application/json"}
	}
	if r.ContentLength > maxBytes {
		return &RequestError{http.StatusRequestEntityTooLarge, "body too large"}
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil {
		return &RequestError{http.StatusBadRequest, "can't read body"}
	}
	if int64(len(body)) > maxBytes {
		return &RequestError{http.StatusRequestEntityTooLarge, "body too large"}
	}
	dec := newDecoder(bytes.NewReader(body))
	if err := dec.Decode(v); err != nil {
		return &RequestError{http.StatusBadRequest, "bad JSON: " + err.Error()}
	}
	if dec.More() {
		return &RequestError{http.StatusBadRequest, "bad JSON: data after the value"}
	}
	return nil
}

// WriteError answers a ReadJSON error (or any other) as JSON.
func WriteError(w http.ResponseWriter, err error) {
	var re *RequestError
	if errors.As(err, &re) {
		Error(w, re.Status, re.Msg)
		return
	}
	Error(w, http.StatusInternalServerError, err.Error())
}

// TreeHash is a short id of the files in the trees (their paths and contents): it
// changes when any served file does. The deck compares the one in the core's hello with
// the one it was loaded with, to reload itself after an update.
func TreeHash(trees ...fs.FS) string {
	h := sha256.New()
	for i, t := range trees {
		fmt.Fprintf(h, "tree %d\n", i)
		_ = fs.WalkDir(t, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			body, err := fs.ReadFile(t, p)
			if err != nil {
				return nil
			}
			fmt.Fprintf(h, "%s %d\n", p, len(body))
			h.Write(body)
			return nil
		})
	}
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil)[:9])
}
