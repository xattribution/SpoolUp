package telemetry

import (
	"context"
	"encoding/binary"
	"errors"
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

func TestFrameOver64KiBDropsTheStream(t *testing.T) {
	for _, n := range []uint32{64<<10 + 1, 0xff000000} {
		addr := rawServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/grpc")
			w.WriteHeader(200)
			writeMsg(w, frameWithSeq(1))
			var hdr [5]byte
			binary.BigEndian.PutUint32(hdr[1:], n)
			_, _ = w.Write(hdr[:])
			_ = http.NewResponseController(w).Flush()
			<-r.Context().Done()
		})
		frames := 0
		c := New(Options{Addr: addr, OnFrame: func(*Frame) { frames++ }})
		_, err := c.stream(context.Background(), "")
		if !errors.Is(err, ErrFrameTooBig) || frames != 1 {
			t.Fatalf("%d bytes: %v after %d frames", n, err, frames)
		}
	}
	// a frame of exactly 64 KiB is still read (it won't decode, and is dropped alone)
	addr := rawServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/grpc")
		w.WriteHeader(200)
		writeMsg(w, make([]byte, 64<<10))
		writeMsg(w, frameWithSeq(2))
		w.Header().Set(http.TrailerPrefix+"Grpc-Status", "0")
	})
	c := New(Options{Addr: addr, OnFrame: func(*Frame) {}})
	if _, err := c.stream(context.Background(), ""); err != nil {
		t.Fatalf("64 KiB: %v", err)
	}
}

func TestRunBacksOffAMinuteAfterAHugeFrame(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	addr := rawServer(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/grpc")
		w.WriteHeader(200)
		_, _ = w.Write([]byte{0, 0, 2, 0, 0}) // 128 KiB
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	})
	got := make(chan Status, 8)
	c := New(Options{Addr: addr, OnStatus: func(s Status) { got <- s }})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	select {
	case s := <-got:
		if s != Unsupported {
			t.Fatalf("status %v", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no status")
	}
	time.Sleep(1500 * time.Millisecond)
	cancel()
	<-done
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Fatalf("tried %d times within the minute", calls)
	}
}

func TestFrameRateCap(t *testing.T) {
	const n = 300
	addr := rawServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/grpc")
		w.WriteHeader(200)
		for i := uint64(1); i <= n; i++ {
			f := &Frame{Header: &FrameHeader{Sequence: i}, Game: &GameFrame{State: InGame}}
			if i == 150 {
				f.Events = &EventsFrame{Events: []GameEvent{{Type: EventDead}}}
			}
			writeMsg(w, f.Marshal())
		}
		time.Sleep(200 * time.Millisecond) // the held newest frame goes out meanwhile
		w.Header().Set(http.TrailerPrefix+"Grpc-Status", "0")
	})
	var mu sync.Mutex
	var seqs []uint64
	dead := 0
	c := New(Options{Addr: addr, OnFrame: func(f *Frame) {
		mu.Lock()
		defer mu.Unlock()
		seqs = append(seqs, f.Header.Sequence)
		if f.Events != nil {
			for _, e := range f.Events.Events {
				if e.Type == EventDead {
					dead++
				}
			}
		}
	}})
	start := time.Now()
	if _, err := c.stream(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	el := time.Since(start)
	mu.Lock()
	defer mu.Unlock()
	max := int(el/minFrameGap) + 2
	if len(seqs) > max || len(seqs) >= n {
		t.Fatalf("%d frames delivered in %v (at most %d)", len(seqs), el, max)
	}
	if seqs[len(seqs)-1] != n {
		t.Fatalf("the newest frame wasn't delivered: last %d", seqs[len(seqs)-1])
	}
	if dead != 1 {
		t.Fatalf("the death event arrived %d times", dead)
	}
	if c.Skipped() == 0 || int(c.Skipped())+len(seqs) != n {
		t.Fatalf("skipped %d + delivered %d != %d", c.Skipped(), len(seqs), n)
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
	want := []string{"off", "unavailable", "denied", "connecting", "live", "stale", "unsupported"}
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
