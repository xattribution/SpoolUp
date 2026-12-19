package auth

import (
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newStore(t *testing.T) (*Store, *clock, *atomic.Int32) {
	t.Helper()
	clk := &clock{t: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}
	var pending atomic.Int32
	s, err := Open(Options{Dir: t.TempDir(), Now: clk.Now, OnPending: func() { pending.Add(1) }})
	if err != nil {
		t.Fatal(err)
	}
	return s, clk, &pending
}

func TestPairCodeOnceAndPersisted(t *testing.T) {
	s, _, _ := newStore(t)
	code := s.MintCode()
	if len(code) != codeLen || strings.Trim(code, codeAlphabet) != "" {
		t.Fatalf("code %q", code)
	}
	token, dev, err := s.RedeemCode(" "+strings.ToUpper(code)+" ", "  iPad\x00 Pro ", "Deck")
	if err != nil {
		t.Fatal(err)
	}
	if dev.Name != "iPad Pro" || dev.Kind != "deck" || len(token) != 26 {
		t.Errorf("device %+v token %q", dev, token)
	}
	if _, _, err := s.RedeemCode(code, "again", "deck"); !errors.Is(err, ErrBadCode) {
		t.Errorf("second use: %v", err)
	}
	if d, ok := s.Check(token); !ok || d.ID != dev.ID {
		t.Errorf("token not accepted")
	}
	if _, ok := s.Check(token + "x"); ok {
		t.Errorf("wrong token accepted")
	}
	// Only the hash is on disk.
	raw, _ := os.ReadFile(filepath.Join(s.opts.Dir, FileName))
	if strings.Contains(string(raw), token) || !strings.Contains(string(raw), hashToken(token)) {
		t.Errorf("devices.json holds the token or lacks its hash")
	}
	// And it survives a restart.
	s2, err := Open(Options{Dir: s.opts.Dir})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s2.Check(token); !ok {
		t.Errorf("token lost on reload")
	}
}

func TestPairCodeExpires(t *testing.T) {
	s, clk, _ := newStore(t)
	code := s.MintCode()
	clk.Add(CodeTTL - time.Second)
	other := s.MintCode()
	clk.Add(2 * time.Second)
	if _, _, err := s.RedeemCode(code, "x", "deck"); !errors.Is(err, ErrBadCode) {
		t.Errorf("expired code accepted: %v", err)
	}
	if _, _, err := s.RedeemCode(other, "x", "deck"); err != nil {
		t.Errorf("fresh code refused: %v", err)
	}
	for i := 0; i < maxCodes+5; i++ {
		s.MintCode()
	}
	if len(s.codes) != maxCodes {
		t.Errorf("%d live codes", len(s.codes))
	}
}

func TestRevokeAndRename(t *testing.T) {
	var changes atomic.Int32
	s, err := Open(Options{Dir: t.TempDir(), OnChange: func() { changes.Add(1) }})
	if err != nil {
		t.Fatal(err)
	}
	tok, dev, _ := s.RedeemCode(s.MintCode(), "Phone", "deck")
	if err := s.Rename(dev.ID, "Pixel"); err != nil || s.List()[0].Name != "Pixel" {
		t.Errorf("rename: %v %+v", err, s.List())
	}
	if err := s.Revoke(dev.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Check(tok); ok {
		t.Errorf("revoked token still works")
	}
	if err := s.Revoke(dev.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second revoke: %v", err)
	}
	if len(s.List()) != 0 || changes.Load() != 3 {
		t.Errorf("list %v changes %d", s.List(), changes.Load())
	}
}

func TestLocalToken(t *testing.T) {
	s, _, _ := newStore(t)
	t1, err := s.LocalToken()
	if err != nil {
		t.Fatal(err)
	}
	d, ok := s.Check(t1)
	if !ok || !d.Local || d.Name != LocalName {
		t.Fatalf("local device %+v", d)
	}
	t2, _ := s.LocalToken()
	if _, ok := s.Check(t1); ok {
		t.Errorf("old local token still works after rotation")
	}
	d2, ok := s.Check(t2)
	if !ok || d2.ID != d.ID || len(s.List()) != 1 {
		t.Errorf("rotation made a second device: %+v", s.List())
	}
	// Revocable like any other, and back at the next start.
	s.Revoke(d.ID)
	if _, ok := s.Check(t2); ok {
		t.Errorf("revoked local token works")
	}
	t3, _ := s.LocalToken()
	if _, ok := s.Check(t3); !ok {
		t.Errorf("local token not recreated")
	}
}

func TestApproveFlow(t *testing.T) {
	s, _, pending := newStore(t)
	id, pin, err := s.Request("Pixel 8", "deck", "192.168.1.30:50000")
	if err != nil {
		t.Fatal(err)
	}
	if len(pin) != 4 || strings.Trim(pin, "0123456789") != "" {
		t.Errorf("pin %q", pin)
	}
	p := s.Pending()
	if len(p) != 1 || p[0].Name != "Pixel 8" || p[0].Remote != "192.168.1.30" || p[0].PIN != pin {
		t.Fatalf("pending %+v", p)
	}
	if st, tok := s.Poll(id); st != StateWaiting || tok != "" {
		t.Errorf("poll before approval: %s %q", st, tok)
	}
	if err := s.Approve(id); err != nil {
		t.Fatal(err)
	}
	if len(s.Pending()) != 0 {
		t.Errorf("approved request still pending")
	}
	st, tok := s.Poll(id)
	if st != StateOK || tok == "" {
		t.Fatalf("poll after approval: %s %q", st, tok)
	}
	if d, ok := s.Check(tok); !ok || d.Name != "Pixel 8" {
		t.Errorf("approved token: %+v %v", d, ok)
	}
	if st, tok := s.Poll(id); st != StateExpired || tok != "" {
		t.Errorf("token handed out twice: %s %q", st, tok)
	}
	if pending.Load() != 2 {
		t.Errorf("OnPending called %d times, want 2 (request, approve)", pending.Load())
	}
}

func TestDenyAndExpiry(t *testing.T) {
	s, clk, pending := newStore(t)
	a, _, _ := s.Request("A", "deck", "10.0.0.2:1")
	b, _, _ := s.Request("B", "deck", "10.0.0.3:1")
	if err := s.Deny(a); err != nil {
		t.Fatal(err)
	}
	if err := s.Approve(a); !errors.Is(err, ErrNotFound) {
		t.Errorf("approve after deny: %v", err)
	}
	if st, _ := s.Poll(a); st != StateDenied {
		t.Errorf("denied poll: %s", st)
	}
	before := pending.Load()
	clk.Add(RequestTTL)
	if st, _ := s.Poll(b); st != StateExpired {
		t.Errorf("expired poll: %s", st)
	}
	if pending.Load() == before {
		t.Errorf("expiry did not call OnPending")
	}
	if st, _ := s.Poll(a); st != StateExpired {
		t.Errorf("denied request kept forever: %s", st)
	}
	if st, _ := s.Poll("nonsense"); st != StateExpired {
		t.Errorf("unknown id: %s", st)
	}
}

func TestMaxWaiting(t *testing.T) {
	s, clk, _ := newStore(t)
	var ids []string
	for i := 0; i < MaxWaiting; i++ {
		id, _, err := s.Request("d", "deck", "10.0.0.2:1")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if _, _, err := s.Request("d", "deck", "10.0.0.2:1"); !errors.Is(err, ErrTooMany) {
		t.Errorf("4th request: %v", err)
	}
	s.Deny(ids[0]) // a decided request no longer counts as waiting
	if _, _, err := s.Request("d", "deck", "10.0.0.2:1"); err != nil {
		t.Errorf("after deny: %v", err)
	}
	clk.Add(RequestTTL)
	if _, _, err := s.Request("d", "deck", "10.0.0.2:1"); err != nil {
		t.Errorf("after expiry: %v", err)
	}
}

func TestRateLimit(t *testing.T) {
	s, clk, _ := newStore(t)
	tok, _, _ := s.RedeemCode(s.MintCode(), "x", "deck")
	for i := 0; i < 4; i++ {
		if _, err := s.CheckFrom("127.0.0.1:5000", "bad"); !errors.Is(err, ErrBadToken) {
			t.Fatalf("failure %d: %v", i, err)
		}
	}
	// Loopback counts too, and the port doesn't matter.
	s.CheckFrom("[::ffff:127.0.0.1]:6000", "bad")
	if _, err := s.CheckFrom("127.0.0.1:7000", tok); !errors.Is(err, ErrRateLimited) {
		t.Errorf("locked address got in: %v", err)
	}
	if !s.Allow("192.168.1.5:1") {
		t.Errorf("other address locked too")
	}
	clk.Add(lockFor)
	if _, err := s.CheckFrom("127.0.0.1:7000", tok); err != nil {
		t.Errorf("still locked after a minute: %v", err)
	}
	// Failures spread over more than a minute don't lock.
	for i := 0; i < 8; i++ {
		s.Fail("10.0.0.9")
		clk.Add(15 * time.Second)
	}
	if !s.Allow("10.0.0.9:1") {
		t.Errorf("slow failures locked the address")
	}
}

func TestLimiterBounded(t *testing.T) {
	clk := &clock{t: time.Unix(0, 0)}
	l := NewLimiter(clk.Now)
	for i := 0; i < maxTracked*2; i++ {
		l.Fail("10.0." + string(rune('0'+i%10)) + "." + strings.Repeat("1", 1+i%3) + ":" + string(rune(i)))
		l.Fail(strings.Repeat("a", i%50) + string(rune(i)))
	}
	if len(l.hosts) > maxTracked {
		t.Errorf("limiter grew to %d", len(l.hosts))
	}
}

func TestCorruptDevicesFile(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, FileName), []byte("{nope"), 0o600)
	s, err := Open(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.List()) != 0 {
		t.Errorf("devices from a corrupt file")
	}
	if bad, _ := filepath.Glob(filepath.Join(dir, "devices.bad-*.json")); len(bad) != 1 {
		t.Errorf("corrupt file not kept: %v", bad)
	}
}

func TestLastSeenWritesRarely(t *testing.T) {
	s, clk, _ := newStore(t)
	tok, _, _ := s.RedeemCode(s.MintCode(), "x", "deck")
	path := filepath.Join(s.opts.Dir, FileName)
	before, _ := os.ReadFile(path)
	clk.Add(time.Minute)
	d, _ := s.Check(tok)
	if !d.LastSeen.Equal(clk.Now()) {
		t.Errorf("last seen not updated in memory")
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("file rewritten for a check a minute later")
	}
	clk.Add(seenEvery)
	s.Check(tok)
	if after, _ := os.ReadFile(path); string(after) == string(before) {
		t.Errorf("last seen never saved")
	}
}

func TestTokenFromRequest(t *testing.T) {
	r := httptest.NewRequest("GET", "/ws?k=abc", nil)
	if Token(r) != "abc" {
		t.Errorf("query token")
	}
	r.Header.Set("Authorization", "Bearer  xyz ")
	if Token(r) != "xyz" {
		t.Errorf("bearer token")
	}
}

func TestConcurrentUse(t *testing.T) {
	s, _, _ := newStore(t)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tok, _, err := s.RedeemCode(s.MintCode(), "d", "deck")
			if err != nil {
				t.Error(err)
				return
			}
			for j := 0; j < 20; j++ {
				if _, ok := s.Check(tok); !ok {
					t.Error("check failed")
				}
			}
			s.List()
			s.Pending()
		}()
	}
	wg.Wait()
	if len(s.List()) != 16 {
		t.Errorf("%d devices", len(s.List()))
	}
}
