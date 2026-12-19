package telemetry

import (
	"context"
	"encoding/binary"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// rawServer serves TelemetryStream with whatever handler a test gives it,
// over the same h2c transport the game uses.
func rawServer(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var protos http.Protocols
	protos.SetUnencryptedHTTP2(true)
	srv := &http.Server{Handler: h, Protocols: &protos}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return ln.Addr().String()
}

func writeMsg(w http.ResponseWriter, msg []byte) {
	var hdr [5]byte
	binary.BigEndian.PutUint32(hdr[1:], uint32(len(msg)))
	_, _ = w.Write(hdr[:])
	_, _ = w.Write(msg)
	_ = http.NewResponseController(w).Flush()
}

func frameWithSeq(seq uint64) []byte {
	return (&Frame{Header: &FrameHeader{Sequence: seq}, Game: &GameFrame{State: InGame}}).Marshal()
}

func TestStreamDropsBadFramesAndRepeats(t *testing.T) {
	headers := make(chan http.Header, 1)
	addr := rawServer(t, func(w http.ResponseWriter, r *http.Request) {
		headers <- r.Header.Clone()
		w.Header().Set("Content-Type", "application/grpc")
		w.WriteHeader(200)
		writeMsg(w, frameWithSeq(1))
		writeMsg(w, []byte{0x0a, 0x05, 0x08}) // truncated header: undecodable
		writeMsg(w, frameWithSeq(1))          // the same frame sent again
		writeMsg(w, frameWithSeq(2))
		w.Header().Set(http.TrailerPrefix+"Grpc-Status", "0")
	})
	var seqs []uint64
	c := New(Options{Addr: addr, Passphrase: func() string { return "  secret " }, OnFrame: func(f *Frame) {
		seqs = append(seqs, f.Header.Sequence)
	}})
	got, err := c.stream(context.Background(), c.passphrase())
	if err != nil || !got {
		t.Fatalf("stream: %v %v", got, err)
	}
	if len(seqs) != 2 || seqs[0] != 1 || seqs[1] != 2 {
		t.Fatalf("frames delivered: %v", seqs)
	}
	if c.badFrames != 1 {
		t.Fatalf("bad frames %d", c.badFrames)
	}
	gotHeaders := <-headers
	if gotHeaders.Get("Authorization") != "Bearer secret" || gotHeaders.Get("Te") != "trailers" ||
		gotHeaders.Get("Content-Type") != "application/grpc" || gotHeaders.Get("Accept-Encoding") != "" {
		t.Fatalf("request headers %v", gotHeaders)
	}
}

func TestStreamStatusFromHeadersAndTrailers(t *testing.T) {
	cases := []struct {
		name string
		h    http.HandlerFunc
		want Code
		msg  string
	}{
		{"trailers-only", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/grpc")
			w.Header().Set("Grpc-Status", "14")
			w.Header().Set("Grpc-Message", "no passphrase%20yet")
			w.WriteHeader(200)
		}, CodeUnavailable, "no passphrase yet"},
		{"after headers", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/grpc")
			w.WriteHeader(200)
			_ = http.NewResponseController(w).Flush()
			w.Header().Set(http.TrailerPrefix+"Grpc-Status", "16")
			w.Header().Set(http.TrailerPrefix+"Grpc-Message", "wrong%")
		}, CodeUnauthenticated, "wrong%"},
		{"not grpc", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "nope", http.StatusNotFound)
		}, CodeUnimplemented, ""},
		{"missing status", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/grpc")
			w.WriteHeader(200)
		}, CodeUnknown, ""},
		{"compressed", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/grpc")
			w.WriteHeader(200)
			_, _ = w.Write([]byte{1, 0, 0, 0, 0})
		}, CodeInternal, ""},
		{"too big", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/grpc")
			w.WriteHeader(200)
			_, _ = w.Write([]byte{0, 0xff, 0, 0, 0})
		}, CodeResourceExhausted, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := New(Options{Addr: rawServer(t, tc.h)})
			_, err := c.stream(context.Background(), "")
			if CodeOf(err) != tc.want {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if tc.msg != "" && err.(*RPCError).Message != tc.msg {
				t.Fatalf("message %q", err.(*RPCError).Message)
			}
		})
	}
}

func TestUnaryErrors(t *testing.T) {
	addr := rawServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/grpc")
		if strings.HasSuffix(r.URL.Path, "/ListTriggerableActions") {
			// OK, but with no message.
			w.Header().Set("Grpc-Status", "0")
			w.WriteHeader(200)
			return
		}
		w.WriteHeader(200)
		writeMsg(w, []byte{0x08}) // truncated TriggerResponse
		w.Header().Set(http.TrailerPrefix+"Grpc-Status", "0")
	})
	c := New(Options{Addr: addr})
	if _, err := c.ListActions(context.Background()); CodeOf(err) != CodeInternal {
		t.Fatalf("list: %v", err)
	}
	if _, _, err := c.Trigger(context.Background(), "v_lights", 0); CodeOf(err) != CodeInternal {
		t.Fatalf("trigger: %v", err)
	}
}

func TestStaleThenSilentDrop(t *testing.T) {
	// One frame, then the same frame again and again: Stale. Then nothing at
	// all: the client gives up on the connection. (The limits are 5 s and
	// 20 s for real; shortened here.)
	repeats := 1600 * time.Millisecond
	addr := rawServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/grpc")
		w.WriteHeader(200)
		for end := time.Now().Add(repeats); time.Now().Before(end); {
			writeMsg(w, frameWithSeq(9))
			time.Sleep(50 * time.Millisecond)
		}
		<-r.Context().Done()
	})
	var mu sync.Mutex
	var statuses []Status
	c := New(Options{Addr: addr, OnStatus: func(s Status) { mu.Lock(); statuses = append(statuses, s); mu.Unlock() }})
	c.staleAfter, c.silentLimit = 800*time.Millisecond, 1500*time.Millisecond
	silentLimit := c.silentLimit
	start := time.Now()
	_, err := c.stream(context.Background(), "")
	took := time.Since(start)
	mu.Lock()
	defer mu.Unlock()
	if len(statuses) != 2 || statuses[0] != Live || statuses[1] != Stale {
		t.Fatalf("statuses %v", statuses)
	}
	if err == nil || took < repeats+silentLimit || took > repeats+silentLimit+time.Second {
		t.Fatalf("stream ended after %s with %v", took, err)
	}
}

func TestGRPCMessageEncoding(t *testing.T) {
	for _, s := range []string{"", "plain", "100% wrong", "naïve\nline", "\x00\xff"} {
		if got := decodeGRPCMessage(EncodeGRPCMessage(s)); got != s {
			t.Errorf("%q came back as %q", s, got)
		}
	}
	if decodeGRPCMessage("bad %zz and %4") != "bad %zz and %4" {
		t.Error("malformed escapes must stay as they are")
	}
}

func TestStatusStrings(t *testing.T) {
	want := []string{"off", "unavailable", "denied", "connecting", "live", "stale"}
	for i, w := range want {
		if Status(i).String() != w {
			t.Errorf("%d: %s", i, Status(i))
		}
	}
	if CodeUnauthenticated.String() != "UNAUTHENTICATED" || Code(99).String() != "Code(99)" {
		t.Error("code names")
	}
	if New(Options{}).Status() != Connecting {
		t.Error("a new client starts Connecting")
	}
}
