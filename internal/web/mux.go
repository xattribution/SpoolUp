package web

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
)

func newEncoder(w io.Writer) *json.Encoder {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc
}

func newDecoder(r io.Reader) *json.Decoder { return json.NewDecoder(r) }

// Mux routes by method and path on top of http.ServeMux, which answers a
// known path with the wrong method with 405 and an Allow header, and lets a
// GET route answer HEAD too.
type Mux struct {
	mux *http.ServeMux
}

// NewMux returns an empty Mux.
func NewMux() *Mux { return &Mux{mux: http.NewServeMux()} }

// Handle registers h for method ("" for any) and an http.ServeMux pattern
// ("/api/devices/{id}", "/static/").
func (m *Mux) Handle(method, pattern string, h http.Handler) {
	if method != "" {
		pattern = strings.ToUpper(method) + " " + pattern
	}
	m.mux.Handle(pattern, h)
}

// HandleFunc is Handle for a function.
func (m *Mux) HandleFunc(method, pattern string, h func(http.ResponseWriter, *http.Request)) {
	m.Handle(method, pattern, http.HandlerFunc(h))
}

func (m *Mux) Get(pattern string, h http.HandlerFunc)    { m.Handle(http.MethodGet, pattern, h) }
func (m *Mux) Post(pattern string, h http.HandlerFunc)   { m.Handle(http.MethodPost, pattern, h) }
func (m *Mux) Put(pattern string, h http.HandlerFunc)    { m.Handle(http.MethodPut, pattern, h) }
func (m *Mux) Delete(pattern string, h http.HandlerFunc) { m.Handle(http.MethodDelete, pattern, h) }

func (m *Mux) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	SecurityHeaders(w.Header())
	m.mux.ServeHTTP(w, r)
}

// IsLoopback reports whether a request comes from this PC: the TCP peer is a
// loopback address AND the Host header names localhost. The second half
// stops DNS rebinding, where a web page in the player's browser reaches
// 127.0.0.1 through a name of its own and would otherwise pass as local.
func IsLoopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return false
	}
	return IsLoopbackHost(r.Host)
}

// IsLoopbackHost reports whether a Host header (with or without port) is
// localhost, 127.0.0.1 or [::1].
func IsLoopbackHost(hostport string) bool {
	h := hostport
	if hh, _, err := net.SplitHostPort(hostport); err == nil {
		h = hh
	}
	h = strings.ToLower(strings.TrimSuffix(strings.Trim(h, "[]"), "."))
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}
