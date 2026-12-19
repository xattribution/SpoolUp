package mcp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// maxMessage caps one JSON-RPC message.
const maxMessage = 1 << 20

// HTTP serves the Streamable HTTP transport: a POST carries one JSON-RPC
// message and gets the answer as JSON (no event stream: this server never
// speaks first). authorize checks the caller (loopback and the assistant's
// token); the Origin header, when there is one, must be this PC, so a web
// page can't reach it through the browser.
func (s *Server) HTTP(authorize func(r *http.Request) (int, string)) http.Handler {
	var mu sync.Mutex
	sessions := map[string]time.Time{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			h := ""
			if err == nil {
				h = u.Hostname()
			}
			if h != "localhost" && h != "127.0.0.1" && h != "::1" {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}
		}
		if code, msg := authorize(r); code != 0 {
			http.Error(w, msg, code)
			return
		}
		switch r.Method {
		case http.MethodPost:
		case http.MethodDelete:
			mu.Lock()
			delete(sessions, r.Header.Get("Mcp-Session-Id"))
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
			return
		default:
			w.Header().Set("Allow", "POST, DELETE")
			http.Error(w, "this server sends no stream: POST only", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxMessage+1))
		if err != nil || len(body) > maxMessage {
			http.Error(w, "message too large", http.StatusRequestEntityTooLarge)
			return
		}
		var probe struct {
			Method string          `json:"method"`
			ID     json.RawMessage `json:"id"`
		}
		_ = json.Unmarshal(body, &probe)
		sid := r.Header.Get("Mcp-Session-Id")
		if probe.Method == "initialize" {
			b := make([]byte, 16)
			_, _ = rand.Read(b)
			sid = hex.EncodeToString(b)
			mu.Lock()
			for k, at := range sessions {
				if time.Since(at) > 24*time.Hour {
					delete(sessions, k)
				}
			}
			sessions[sid] = time.Now()
			mu.Unlock()
			w.Header().Set("Mcp-Session-Id", sid)
		} else if sid != "" {
			mu.Lock()
			_, ok := sessions[sid]
			if ok {
				sessions[sid] = time.Now()
			}
			mu.Unlock()
			if !ok {
				http.Error(w, "unknown session", http.StatusNotFound)
				return
			}
		}
		out := s.Handle(r.Context(), body)
		if out == nil {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(out)
	})
}

// Bridge is SpoolUp.exe --mcp: it reads JSON-RPC messages, one per line,
// from in, passes each to the running core's /mcp endpoint with token, and
// writes the answers to out, one per line. When the core can't be reached,
// a request gets an error answer (so the assistant says so) and the bridge
// keeps reading.
func Bridge(ctx context.Context, in io.Reader, out io.Writer, endpoint, token string, client *http.Client) error {
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), maxMessage)
	w := bufio.NewWriter(out)
	sid := ""
	write := func(b []byte) error {
		if _, err := w.Write(bytes.TrimSpace(b)); err != nil {
			return err
		}
		if err := w.WriteByte('\n'); err != nil {
			return err
		}
		return w.Flush()
	}
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var probe struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(line, &probe)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(line))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+token)
		if sid != "" {
			req.Header.Set("Mcp-Session-Id", sid)
		}
		resp, err := client.Do(req)
		var body []byte
		status := 0
		if err == nil {
			body, _ = io.ReadAll(io.LimitReader(resp.Body, maxMessage))
			resp.Body.Close()
			status = resp.StatusCode
			if s := resp.Header.Get("Mcp-Session-Id"); s != "" {
				sid = s
			}
			if status == http.StatusNotFound && sid != "" {
				sid = "" // the core restarted: the next initialize starts over
			}
		}
		hasID := len(probe.ID) > 0 && string(probe.ID) != "null" && probe.Method != ""
		switch {
		case err == nil && status == http.StatusOK:
			if err := write(body); err != nil {
				return err
			}
		case err == nil && status == http.StatusAccepted:
		case hasID:
			msg := "SpoolUp isn't running"
			if err == nil {
				msg = fmt.Sprintf("SpoolUp answered %d: %s", status, strings.TrimSpace(string(body)))
			}
			b, _ := json.Marshal(response{JSONRPC: "2.0", ID: probe.ID, Error: &rpcError{codeOff, msg}})
			if err := write(b); err != nil {
				return err
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if err := sc.Err(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}
