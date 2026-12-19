// Package auth pairs devices with this PC and checks their tokens
// (PROTOCOL §1).
//
// A device holds a 128-bit random token; the PC keeps only its SHA-256, in
// devices.json next to the settings, so a copied settings folder lets nobody
// in. A device gets its token by trading a one-time pair code (the QR code),
// by asking and being approved on the PC, or, for processes on the PC itself,
// from local.json, whose token is an ordinary revocable device named "This PC".
//
// Wrong tokens and codes are rate limited per address, loopback included,
// because anything on the PC could otherwise guess at full speed.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"spoolup/internal/config"
)

const (
	FileName = "devices.json"

	CodeTTL     = 10 * time.Minute
	RequestTTL  = 2 * time.Minute
	MaxWaiting  = 3
	maxCodes    = 16 // live pair codes; the oldest goes first
	seenEvery   = 10 * time.Minute
	maxNameLen  = 40
	maxKindLen  = 16
	LocalName   = "This PC"
	localKind   = "local"
	defaultName = "Device"
)

// Poll states, as the protocol names them.
const (
	StateWaiting = "waiting"
	StateDenied  = "denied"
	StateExpired = "expired"
	StateOK      = "ok"
)

var (
	ErrBadCode     = errors.New("auth: unknown or expired pair code")
	ErrTooMany     = errors.New("auth: too many requests waiting")
	ErrNotFound    = errors.New("auth: no such device or request")
	ErrBadToken    = errors.New("auth: unknown token")
	ErrRateLimited = errors.New("auth: too many failures, try again in a minute")
)

// Device is one paired client. TokenHash is hex SHA-256 of its token.
type Device struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	Created   time.Time `json:"created"`
	LastSeen  time.Time `json:"lastSeen"`
	TokenHash string    `json:"tokenHash"`
	// Local marks the "This PC" device behind local.json.
	Local bool `json:"local,omitempty"`
}

// PendingRequest is a device waiting for the player to allow it on the PC.
type PendingRequest struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Kind    string    `json:"kind"`
	Remote  string    `json:"remote"`
	PIN     string    `json:"pin"`
	Created time.Time `json:"created"`
	Expires time.Time `json:"expires"`
}

type request struct {
	PendingRequest
	state   string // waiting, denied, approved
	decided time.Time
}

// Options configure a Store.
type Options struct {
	// Dir holds devices.json; "" is config.DefaultDir().
	Dir string
	// Now is the clock; nil is time.Now. Tests move it by hand.
	Now func() time.Time
	// OnPending is called, outside any lock, whenever the waiting requests
	// change: one arrives, is decided or expires.
	OnPending func()
	// OnChange is called, outside any lock, when a device is added, renamed
	// or revoked.
	OnChange func()
}

// Store holds devices, pair codes, requests and the failure counts. Safe for
// concurrent use.
type Store struct {
	opts    Options
	now     func() time.Time
	path    string
	limiter *Limiter

	mu       sync.Mutex
	devices  []*Device
	codes    map[string]time.Time // code -> expiry
	requests map[string]*request
}

// Open loads the devices in opts.Dir. A missing file means none paired yet; a
// corrupt one is set aside (every device pairs again) rather than stopping
// SpoolUp.
func Open(opts Options) (*Store, error) {
	if opts.Dir == "" {
		d, err := config.DefaultDir()
		if err != nil {
			return nil, err
		}
		opts.Dir = d
	}
	if err := os.MkdirAll(opts.Dir, 0o700); err != nil {
		return nil, err
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	s := &Store{
		opts:     opts,
		now:      now,
		path:     filepath.Join(opts.Dir, FileName),
		limiter:  NewLimiter(now),
		codes:    map[string]time.Time{},
		requests: map[string]*request{},
	}
	data, err := os.ReadFile(s.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		var file struct {
			Devices []*Device `json:"devices"`
		}
		if jerr := json.Unmarshal(data, &file); jerr != nil {
			bad := filepath.Join(opts.Dir, "devices.bad-"+now().Format("20060102-150405")+".json")
			if rerr := os.Rename(s.path, bad); rerr != nil {
				return nil, rerr
			}
		} else {
			for _, d := range file.Devices {
				if d != nil && d.ID != "" && len(d.TokenHash) == 64 {
					s.devices = append(s.devices, d)
				}
			}
		}
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	file := struct {
		Devices []*Device `json:"devices"`
	}{Devices: s.devices}
	if file.Devices == nil {
		file.Devices = []*Device{}
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(s.path, append(data, '\n'), 0o600)
}

func (s *Store) changed() {
	if s.opts.OnChange != nil {
		s.opts.OnChange()
	}
}

func (s *Store) pendingChanged() {
	if s.opts.OnPending != nil {
		s.opts.OnPending()
	}
}

// ---------- tokens and devices ----------

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func randomBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported systems
	}
	return b
}

// newToken is 128 random bits, base32 lower case: URL-safe and 26 characters.
func newToken() string { return strings.ToLower(b32.EncodeToString(randomBytes(16))) }

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newID() string { return hex.EncodeToString(randomBytes(8)) }

// addDeviceLocked creates a device and returns its token, the only time the
// token exists in the clear.
func (s *Store) addDeviceLocked(name, kind string) (string, Device, error) {
	token := newToken()
	now := s.now()
	d := &Device{ID: newID(), Name: name, Kind: kind, Created: now, LastSeen: now, TokenHash: hashToken(token)}
	s.devices = append(s.devices, d)
	if err := s.saveLocked(); err != nil {
		s.devices = s.devices[:len(s.devices)-1]
		return "", Device{}, err
	}
	return token, *d, nil
}

// Check returns the device a token belongs to. Every stored hash is compared
// in constant time, so how long it takes says nothing about which came close.
func (s *Store) Check(token string) (*Device, bool) {
	if token == "" || len(token) > 128 {
		return nil, false
	}
	want, _ := hex.DecodeString(hashToken(token))
	s.mu.Lock()
	defer s.mu.Unlock()
	var found *Device
	for _, d := range s.devices {
		have, _ := hex.DecodeString(d.TokenHash)
		if subtle.ConstantTimeCompare(want, have) == 1 && found == nil {
			found = d
		}
	}
	if found == nil {
		return nil, false
	}
	now := s.now()
	// Last seen is for the device list; writing the file on every check would
	// only wear the disk.
	if now.Sub(found.LastSeen) >= seenEvery {
		found.LastSeen = now
		_ = s.saveLocked()
	} else if now.After(found.LastSeen) {
		found.LastSeen = now
	}
	cp := *found
	return &cp, true
}

// CheckFrom is Check with the per-address rate limit applied: a locked-out
// address gets ErrRateLimited without its token even being looked at, and a
// wrong token counts as a failure.
func (s *Store) CheckFrom(addr, token string) (*Device, error) {
	if !s.limiter.Allow(addr) {
		return nil, ErrRateLimited
	}
	d, ok := s.Check(token)
	if !ok {
		s.limiter.Fail(addr)
		return nil, ErrBadToken
	}
	return d, nil
}

// List returns the devices, oldest first.
func (s *Store) List() []Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Device, len(s.devices))
	for i, d := range s.devices {
		out[i] = *d
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Created.Before(out[j].Created) })
	return out
}

// Revoke forgets a device; its token stops working at once. Connections it
// already has are the caller's to close.
func (s *Store) Revoke(id string) error {
	s.mu.Lock()
	kept := make([]*Device, 0, len(s.devices))
	for _, d := range s.devices {
		if d.ID != id {
			kept = append(kept, d)
		}
	}
	if len(kept) == len(s.devices) {
		s.mu.Unlock()
		return ErrNotFound
	}
	all := s.devices
	s.devices = kept
	err := s.saveLocked()
	if err != nil {
		s.devices = all // still on disk, so still paired
	}
	s.mu.Unlock()
	if err == nil {
		s.changed()
	}
	return err
}

// Rename changes the name shown for a device.
func (s *Store) Rename(id, name string) error {
	s.mu.Lock()
	var dev *Device
	for _, d := range s.devices {
		if d.ID == id {
			dev = d
		}
	}
	if dev == nil {
		s.mu.Unlock()
		return ErrNotFound
	}
	old := dev.Name
	dev.Name = cleanName(name, dev.Name)
	err := s.saveLocked()
	if err != nil {
		dev.Name = old
	}
	s.mu.Unlock()
	if err == nil {
		s.changed()
	}
	return err
}

// LocalToken gives the "This PC" device a fresh token and returns it, for
// local.json. Called at every start: the old token stops working, so a
// local.json copied elsewhere goes stale, and a player who revoked "This PC"
// gets it back with the next start rather than breaking the Stream Deck for
// good.
func (s *Store) LocalToken() (string, error) {
	token := newToken()
	s.mu.Lock()
	var dev *Device
	for _, d := range s.devices {
		if d.Local {
			dev = d
		}
	}
	now := s.now()
	added := dev == nil
	if added {
		dev = &Device{ID: newID(), Name: LocalName, Kind: localKind, Created: now, Local: true}
		s.devices = append(s.devices, dev)
	}
	old := dev.TokenHash
	dev.TokenHash = hashToken(token)
	dev.LastSeen = now
	err := s.saveLocked()
	if err != nil {
		if added {
			s.devices = s.devices[:len(s.devices)-1]
		} else {
			dev.TokenHash = old
		}
	}
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	if added {
		s.changed()
	}
	return token, nil
}

// ---------- pair codes ----------

// Code alphabet: lower-case letters and digits without look-alikes (0/o, 1/l/i),
// in case someone types one from the link.
const codeAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

// codeLen gives 10 * log2(31) ≈ 49.5 bits; with a 10-minute life, single use
// and five guesses a minute per address, guessing one is hopeless.
const codeLen = 10

func newCode() string {
	b := randomBytes(codeLen)
	out := make([]byte, codeLen)
	for i, v := range b {
		// 256 % 31 = 8: a slight bias toward the first 8 letters, irrelevant
		// at this length but avoided anyway by rejection.
		for v >= 248 {
			v = randomBytes(1)[0]
		}
		out[i] = codeAlphabet[int(v)%len(codeAlphabet)]
	}
	return string(out)
}

// MintCode returns a new one-time pair code, good for CodeTTL. Earlier codes
// stay good until they expire (a QR code already on screen keeps working).
func (s *Store) MintCode() string {
	code := newCode()
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.pruneCodesLocked(now)
	for len(s.codes) >= maxCodes {
		var oldest string
		var at time.Time
		for c, exp := range s.codes {
			if oldest == "" || exp.Before(at) {
				oldest, at = c, exp
			}
		}
		delete(s.codes, oldest)
	}
	s.codes[code] = now.Add(CodeTTL)
	return code
}

func (s *Store) pruneCodesLocked(now time.Time) {
	for c, exp := range s.codes {
		if !now.Before(exp) {
			delete(s.codes, c)
		}
	}
}

// RedeemCode trades a pair code for a new device and its token. The code is
// spent whether or not saving the device works.
func (s *Store) RedeemCode(code, name, kind string) (string, Device, error) {
	code = strings.ToLower(strings.TrimSpace(code))
	s.mu.Lock()
	now := s.now()
	s.pruneCodesLocked(now)
	var match string
	for c := range s.codes {
		if subtle.ConstantTimeCompare([]byte(c), []byte(code)) == 1 {
			match = c
		}
	}
	if match == "" {
		s.mu.Unlock()
		return "", Device{}, ErrBadCode
	}
	delete(s.codes, match)
	token, dev, err := s.addDeviceLocked(cleanName(name, defaultName), cleanKind(kind))
	s.mu.Unlock()
	if err == nil {
		s.changed()
	}
	return token, dev, err
}

// ---------- approve on the PC ----------

// Request asks the player to allow a device. The pin is shown on both screens
// so the player can tell their device from a neighbor's.
func (s *Store) Request(name, kind, remoteAddr string) (id, pin string, err error) {
	s.mu.Lock()
	now := s.now()
	expired := s.pruneRequestsLocked(now)
	waiting := 0
	for _, r := range s.requests {
		if r.state == StateWaiting {
			waiting++
		}
	}
	if waiting >= MaxWaiting {
		s.mu.Unlock()
		if expired {
			s.pendingChanged()
		}
		return "", "", ErrTooMany
	}
	id = hex.EncodeToString(randomBytes(16))
	pin = newPIN()
	s.requests[id] = &request{
		PendingRequest: PendingRequest{
			ID: id, Name: cleanName(name, defaultName), Kind: cleanKind(kind),
			Remote: hostOf(remoteAddr), PIN: pin, Created: now, Expires: now.Add(RequestTTL),
		},
		state: StateWaiting,
	}
	s.mu.Unlock()
	// Wake the UI when it expires, so the prompt goes away by itself.
	time.AfterFunc(RequestTTL+time.Second, s.expireRequests)
	s.pendingChanged()
	return id, pin, nil
}

func newPIN() string {
	b := randomBytes(2)
	n := (int(b[0])<<8 | int(b[1])) % 10000
	const digits = "0123456789"
	return string([]byte{digits[n/1000], digits[n/100%10], digits[n/10%10], digits[n%10]})
}

// pruneRequestsLocked drops requests past their time and reports whether a
// waiting one went. Decided ones linger for RequestTTL so the device's next
// poll still learns the answer.
func (s *Store) pruneRequestsLocked(now time.Time) bool {
	changed := false
	for id, r := range s.requests {
		switch {
		case r.state == StateWaiting && !now.Before(r.Expires):
			delete(s.requests, id)
			changed = true
		case r.state != StateWaiting && !now.Before(r.decided.Add(RequestTTL)):
			delete(s.requests, id)
		}
	}
	return changed
}

func (s *Store) expireRequests() {
	s.mu.Lock()
	changed := s.pruneRequestsLocked(s.now())
	s.mu.Unlock()
	if changed {
		s.pendingChanged()
	}
}

// Pending returns the requests waiting for the player, oldest first.
func (s *Store) Pending() []PendingRequest {
	s.mu.Lock()
	changed := s.pruneRequestsLocked(s.now())
	var out []PendingRequest
	for _, r := range s.requests {
		if r.state == StateWaiting {
			out = append(out, r.PendingRequest)
		}
	}
	s.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Created.Before(out[j].Created) })
	if changed {
		s.pendingChanged()
	}
	return out
}

func (s *Store) decide(id, state string) error {
	s.mu.Lock()
	s.pruneRequestsLocked(s.now())
	r, ok := s.requests[id]
	if !ok || r.state != StateWaiting {
		s.mu.Unlock()
		return ErrNotFound
	}
	r.state = state
	r.decided = s.now()
	s.mu.Unlock()
	s.pendingChanged()
	return nil
}

// Approve allows a waiting request. The device and its token are made when
// the device next polls, so one that gave up leaves nothing behind.
func (s *Store) Approve(id string) error { return s.decide(id, "approved") }

// Deny refuses a waiting request.
func (s *Store) Deny(id string) error { return s.decide(id, StateDenied) }

// Poll tells a requesting device where it stands. The token comes with the
// first "ok" and never again: later polls say "expired".
func (s *Store) Poll(id string) (state, token string) {
	s.mu.Lock()
	changed := s.pruneRequestsLocked(s.now())
	r, ok := s.requests[id]
	var dev bool
	switch {
	case !ok:
		state = StateExpired
	case r.state == "approved":
		t, _, err := s.addDeviceLocked(r.Name, r.Kind)
		if err != nil {
			state = StateWaiting // try again on the next poll
			break
		}
		delete(s.requests, id)
		state, token, dev = StateOK, t, true
	default:
		state = r.state
	}
	s.mu.Unlock()
	if changed {
		s.pendingChanged()
	}
	if dev {
		s.changed()
	}
	return state, token
}

// ---------- rate limiting ----------

// Allow reports whether addr may try a token or code now.
func (s *Store) Allow(addr string) bool { return s.limiter.Allow(addr) }

// Fail counts a wrong token or code from addr.
func (s *Store) Fail(addr string) { s.limiter.Fail(addr) }

const (
	failLimit  = 5
	failWindow = time.Minute
	lockFor    = time.Minute
	maxTracked = 4096
)

// Limiter locks an address out for a minute after 5 failures within a minute.
// Addresses are compared without their port, so reconnecting doesn't reset it.
type Limiter struct {
	now   func() time.Time
	mu    sync.Mutex
	hosts map[string]*failures
}

type failures struct {
	times  []time.Time
	locked time.Time // locked until
}

// NewLimiter makes a limiter on the given clock (nil is time.Now).
func NewLimiter(now func() time.Time) *Limiter {
	if now == nil {
		now = time.Now
	}
	return &Limiter{now: now, hosts: map[string]*failures{}}
}

// Allow reports whether addr is not locked out.
func (l *Limiter) Allow(addr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.hosts[hostOf(addr)]
	return f == nil || !l.now().Before(f.locked)
}

// Fail records a failure from addr.
func (l *Limiter) Fail(addr string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	host := hostOf(addr)
	f := l.hosts[host]
	if f == nil {
		if len(l.hosts) >= maxTracked {
			l.pruneLocked(now)
		}
		f = &failures{}
		l.hosts[host] = f
	}
	keep := f.times[:0]
	for _, t := range f.times {
		if now.Sub(t) < failWindow {
			keep = append(keep, t)
		}
	}
	f.times = append(keep, now)
	if len(f.times) >= failLimit {
		f.locked = now.Add(lockFor)
		f.times = f.times[:0]
	}
}

func (l *Limiter) pruneLocked(now time.Time) {
	for h, f := range l.hosts {
		recent := len(f.times) > 0 && now.Sub(f.times[len(f.times)-1]) < failWindow
		if !recent && !now.Before(f.locked) {
			delete(l.hosts, h)
		}
	}
	// Under a flood from many addresses, forget the lot rather than grow.
	if len(l.hosts) >= maxTracked {
		l.hosts = map[string]*failures{}
	}
}

// hostOf strips the port from "ip:port" and normalizes the address, so
// "[::ffff:127.0.0.1]:5000" and "127.0.0.1:6000" count as one.
func hostOf(addr string) string {
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	}
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			return v4.String()
		}
		return ip.String()
	}
	return host
}

// ---------- names and request helpers ----------

func cleanName(name, fallback string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, name)
	name = strings.Join(strings.Fields(name), " ")
	if utf8.RuneCountInString(name) > maxNameLen {
		name = string([]rune(name)[:maxNameLen])
	}
	if name == "" {
		return fallback
	}
	return name
}

func cleanKind(kind string) string {
	kind = strings.ToLower(strings.TrimSpace(kind))
	var b strings.Builder
	for _, r := range kind {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
		if b.Len() >= maxKindLen {
			break
		}
	}
	if b.Len() == 0 {
		return "deck"
	}
	return b.String()
}

// Token returns the token a request carries: "Authorization: Bearer <token>"
// or, for the WebSocket (browsers can't set its headers), "?k=<token>".
func Token(r *http.Request) string {
	if h := r.Header.Get("Authorization"); len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return r.URL.Query().Get("k")
}
