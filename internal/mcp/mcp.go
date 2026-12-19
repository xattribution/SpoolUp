// Package mcp is SpoolUp's local Model Context Protocol server: an
// assistant the player chooses and turns on can read SpoolUp Cargo's run,
// plan and fleet, check an offer, and propose a plan, a preference or a fix
// (which waits for the player's KEEP) or write a note. It can't press,
// accept, buy, sell or fly: no tool reaches the press path, and the tool
// list is fixed in code (tools.go) and checked by a test.
//
// It speaks JSON-RPC 2.0 with the MCP basics (initialize, ping,
// tools/list, tools/call, resources/list, resources/read, prompts/list,
// prompts/get) over two transports: Streamable HTTP on the core's loopback
// address (/mcp) and stdio through SpoolUp.exe --mcp, a thin bridge to the
// running core. It is off until the player turns it on.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ProtocolVersion is the newest MCP revision this server speaks; older ones
// a client asks for are accepted as listed in versions.
const ProtocolVersion = "2025-06-18"

var versions = map[string]bool{"2025-06-18": true, "2025-03-26": true, "2024-11-05": true}

// Switches are the categories the player allows (Settings → Assistant).
// Off, a category's tools aren't listed and its fields are left out of
// every answer (not masked: absent).
type Switches struct {
	Run      bool `json:"run"`
	Location bool `json:"location"`
	Wallet   bool `json:"wallet"`
	Player   bool `json:"player"`
	Propose  bool `json:"propose"`
}

func (s Switches) allows(cat string) bool {
	switch cat {
	case "run":
		return s.Run
	case "location":
		return s.Location
	case "wallet":
		return s.Wallet
	case "player":
		return s.Player
	case "propose":
		return s.Propose
	case "state":
		return true // filtered field by field
	}
	return false
}

// Tool is one tool.
type Tool struct {
	Name        string
	Title       string
	Description string
	Category    string // the switch that must be on
	ReadOnly    bool
	Schema      string // the input JSON schema
	Call        func(ctx context.Context, args json.RawMessage, sw Switches) (any, error)
}

// Resource is one readable resource.
type Resource struct {
	URI, Name, Description string
	Category               string
	Read                   func(ctx context.Context, sw Switches) (any, error)
}

// Prompt is one prompt template.
type Prompt struct {
	Name, Title, Description string
	Args                     []PromptArg
	Text                     func(args map[string]string) string
}

// PromptArg is a prompt's argument.
type PromptArg struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

// Options configure a Server.
type Options struct {
	Version      string
	Tools        []Tool
	Resources    []Resource
	Prompts      []Prompt
	Switches     func() Switches
	Enabled      func() bool
	Instructions string
}

// Server answers JSON-RPC messages.
type Server struct {
	o     Options
	tools map[string]*Tool
}

// New makes a server.
func New(o Options) *Server {
	s := &Server{o: o, tools: map[string]*Tool{}}
	for i := range o.Tools {
		s.tools[o.Tools[i].Name] = &o.Tools[i]
	}
	if s.o.Switches == nil {
		s.o.Switches = func() Switches { return Switches{} }
	}
	if s.o.Enabled == nil {
		s.o.Enabled = func() bool { return false }
	}
	return s
}

// JSON-RPC error codes.
const (
	codeParse    = -32700
	codeInvalid  = -32600
	codeMethod   = -32601
	codeParams   = -32602
	codeInternal = -32603
	codeOff      = -32001 // the assistant is turned off in SpoolUp
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Handle answers one message. A notification (no id) and a response from
// the client get nil: nothing to send back.
func (s *Server) Handle(ctx context.Context, msg []byte) []byte {
	var req request
	if err := json.Unmarshal(msg, &req); err != nil {
		return encode(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{codeParse, "parse error"}})
	}
	if req.Method == "" {
		return nil // a response to something we never send, or junk without an id
	}
	if len(req.ID) == 0 || string(req.ID) == "null" {
		return nil // notifications (notifications/initialized and the like) need no answer
	}
	res, rerr := s.dispatch(ctx, &req)
	out := response{JSONRPC: "2.0", ID: req.ID}
	if rerr != nil {
		out.Error = rerr
	} else {
		out.Result = res
	}
	return encode(out)
}

func encode(r response) []byte {
	b, err := json.Marshal(r)
	if err != nil {
		b, _ = json.Marshal(response{JSONRPC: "2.0", ID: r.ID, Error: &rpcError{codeInternal, "internal error"}})
	}
	return b
}

func (s *Server) dispatch(ctx context.Context, req *request) (any, *rpcError) {
	if req.JSONRPC != "2.0" {
		return nil, &rpcError{codeInvalid, "jsonrpc must be 2.0"}
	}
	if !s.o.Enabled() {
		return nil, &rpcError{codeOff, "the assistant is off in SpoolUp (Settings > Assistant)"}
	}
	sw := s.o.Switches()
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		v := ProtocolVersion
		if versions[p.ProtocolVersion] {
			v = p.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": v,
			"capabilities": map[string]any{
				"tools":     map[string]any{"listChanged": false},
				"resources": map[string]any{"listChanged": false, "subscribe": false},
				"prompts":   map[string]any{"listChanged": false},
			},
			"serverInfo":   map[string]any{"name": "SpoolUp", "title": "SpoolUp Cargo", "version": s.o.Version},
			"instructions": s.o.Instructions,
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		list := []map[string]any{}
		for _, t := range s.o.Tools {
			if !sw.allows(t.Category) {
				continue
			}
			list = append(list, map[string]any{
				"name": t.Name, "title": t.Title, "description": t.Description, "inputSchema": json.RawMessage(t.Schema),
				"annotations": map[string]any{"title": t.Title, "readOnlyHint": t.ReadOnly, "destructiveHint": false,
					"idempotentHint": t.ReadOnly, "openWorldHint": false},
			})
		}
		return map[string]any{"tools": list}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{codeParams, "bad params"}
		}
		t, ok := s.tools[p.Name]
		if !ok || !sw.allows(t.Category) {
			return nil, &rpcError{codeParams, "unknown tool: " + p.Name}
		}
		if len(p.Arguments) == 0 || string(p.Arguments) == "null" {
			p.Arguments = json.RawMessage("{}")
		}
		out, err := safeCall(ctx, t, p.Arguments, sw)
		if err != nil {
			// A tool's failure is a result the assistant reads, not a protocol error.
			return map[string]any{"content": []map[string]any{{"type": "text", "text": err.Error()}}, "isError": true}, nil
		}
		b, _ := json.Marshal(out)
		res := map[string]any{"content": []map[string]any{{"type": "text", "text": string(b)}}, "isError": false}
		if len(b) > 0 && b[0] == '{' {
			res["structuredContent"] = json.RawMessage(b)
		}
		return res, nil
	case "resources/list":
		list := []map[string]any{}
		for _, r := range s.o.Resources {
			if sw.allows(r.Category) {
				list = append(list, map[string]any{"uri": r.URI, "name": r.Name, "description": r.Description, "mimeType": "application/json"})
			}
		}
		return map[string]any{"resources": list}, nil
	case "resources/templates/list":
		return map[string]any{"resourceTemplates": []any{}}, nil
	case "resources/read":
		var p struct {
			URI string `json:"uri"`
		}
		_ = json.Unmarshal(req.Params, &p)
		for _, r := range s.o.Resources {
			if r.URI != p.URI || !sw.allows(r.Category) {
				continue
			}
			v, err := r.Read(ctx, sw)
			if err != nil {
				return nil, &rpcError{codeInternal, err.Error()}
			}
			text := ""
			if s, ok := v.(string); ok {
				text = s
			} else {
				b, _ := json.Marshal(v)
				text = string(b)
			}
			return map[string]any{"contents": []map[string]any{{"uri": r.URI, "mimeType": "application/json", "text": text}}}, nil
		}
		return nil, &rpcError{-32002, "resource not found: " + p.URI}
	case "prompts/list":
		list := []map[string]any{}
		for _, p := range s.o.Prompts {
			list = append(list, map[string]any{"name": p.Name, "title": p.Title, "description": p.Description, "arguments": p.Args})
		}
		return map[string]any{"prompts": list}, nil
	case "prompts/get":
		var p struct {
			Name      string            `json:"name"`
			Arguments map[string]string `json:"arguments"`
		}
		_ = json.Unmarshal(req.Params, &p)
		for _, pr := range s.o.Prompts {
			if pr.Name == p.Name {
				return map[string]any{"description": pr.Description, "messages": []map[string]any{
					{"role": "user", "content": map[string]any{"type": "text", "text": pr.Text(p.Arguments)}},
				}}, nil
			}
		}
		return nil, &rpcError{codeParams, "unknown prompt: " + p.Name}
	case "logging/setLevel", "completion/complete":
		return map[string]any{}, nil
	}
	return nil, &rpcError{codeMethod, "method not found: " + req.Method}
}

// safeCall runs a tool, turning a panic into an error so one bad call never
// takes the core down.
func safeCall(ctx context.Context, t *Tool, args json.RawMessage, sw Switches) (out any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%s failed", t.Name)
		}
	}()
	return t.Call(ctx, args, sw)
}

// ToolNames lists the tools, sorted.
func (s *Server) ToolNames() []string {
	var out []string
	for n := range s.tools {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// strip removes the keys a switch hides, at any depth.
func strip(v any, keys map[string]bool) any {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if keys[k] {
				delete(x, k)
				continue
			}
			x[k] = strip(val, keys)
		}
		return x
	case []any:
		for i := range x {
			x[i] = strip(x[i], keys)
		}
		return x
	}
	return v
}

// generic turns any value into maps and slices for stripping.
func generic(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}

// walletKeys are money figures (balance, pay, payouts, rates): left out
// unless Wallet is on.
var walletKeys = map[string]bool{"pay": true, "paid": true, "awarded": true, "perHour": true, "per_hour": true, "per_hour_with": true,
	"d_per_hour": true, "earned": true, "amount": true, "expected": true, "uec": true, "balance": true, "uecStart": true, "uecEnd": true,
	"Pay": true, "PerHour": true}

// filter applies the switches to a tool's answer.
func filter(v any, sw Switches, extra ...string) any {
	g := generic(v)
	keys := map[string]bool{}
	if !sw.Wallet {
		for k := range walletKeys {
			keys[k] = true
		}
	}
	for _, k := range extra {
		keys[k] = true
	}
	if len(keys) == 0 {
		return g
	}
	return strip(g, keys)
}

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
