// Package store is the local data store every SpoolUp module shares: the
// fleet, places, learned travel times, contracts, runs, payouts, preferences
// and notes, each field tagged with where its value came from.
//
// On disk it is an append-only log of JSON lines (events.jsonl) and a few
// snapshots (snapshot-<seq>.json) in one folder. Loading takes the newest
// snapshot that reads cleanly and replays the events after it. Append-only
// JSON lines survive a crash with nothing but os/bufio/encoding/json: a line
// cut short by a power loss is the last one, and it is dropped. They need no
// database driver, any text tool can read them, and imports and undo work at
// the level of single events.
//
// One goroutine writes; Apply only queues the line. The log is synced at most
// SyncEvery after an event (250 ms), so a crash loses at most that much, and
// the press path never waits on a disk.
package store

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Version is the schema version this build writes. Older data is migrated
// when read (migrate.go); newer data opens read-only.
const Version = 1

const (
	EventsFile           = "events.jsonl"
	snapPrefix           = "snapshot-"
	snapSuffix           = ".json"
	snapFormat           = "spoolup-store"
	DefaultSnapshotEvery = 500
	DefaultSyncEvery     = 250 * time.Millisecond
	DefaultRetention     = 30 * 24 * time.Hour
	keepSnapshots        = 3       // the newest and the two before it
	maxLine              = 1 << 20 // a longer line is corrupt, not data
	maxPending           = 8 << 20 // past this Apply waits for the disk
	maxTrail             = 8
	compactAbove         = 256 << 10 // don't bother rewriting a small log
)

var (
	ErrReadOnly = errors.New("store: this data was written by a newer SpoolUp; it is open read-only")
	ErrClosed   = errors.New("store: closed")
)

// Ops of an event.
const (
	OpAdd    = "add"    // create or update an entity with Fields
	OpSet    = "set"    // one field: F = Val
	OpUnset  = "unset"  // remove one field
	OpAppend = "append" // add Val to the list field F (kept to its kind's limit)
	OpMerge  = "merge"  // Fields from an import; Prev holds what they replaced
	OpDel    = "del"    // remove the entity
)

// Event is one line of events.jsonl.
//
// The plan's sketch used "v" for both the schema version and the value; here
// "v" is the version (as in snapshots and bundles) and "val" the value.
type Event struct {
	Seq    uint64           `json:"seq"`
	At     int64            `json:"at"` // game time, unix ms
	V      int              `json:"v"`
	K      string           `json:"k"`
	Op     string           `json:"op"`
	ID     string           `json:"id"`
	F      string           `json:"f,omitempty"`
	Val    json.RawMessage  `json:"val,omitempty"`
	T      Tag              `json:"t,omitempty"`
	Src    string           `json:"src,omitempty"`
	Fields map[string]Field `json:"fields,omitempty"`
	Prev   map[string]Field `json:"prev,omitempty"` // merge: the fields it replaced ({"v":null} where there was none); an import's del: the entity's fields
}

// Change tells subscribers which kinds an Apply touched.
type Change struct {
	Seq   uint64
	Kinds map[string]bool
}

// Options configure a Store.
type Options struct {
	// Dir holds the files; "" keeps everything in memory (tests, demos that
	// must leave nothing behind).
	Dir           string
	SnapshotEvery int           // events between snapshots, DefaultSnapshotEvery when 0
	SyncEvery     time.Duration // longest an event waits for fsync, DefaultSyncEvery when 0
	Retention     time.Duration // events older than this and before every snapshot are pruned
	Now           func() time.Time
	Logf          func(format string, args ...any)
}

// Stats describe the store for diagnostics.
type Stats struct {
	Version     int            `json:"v"` // the version the data on disk was written with
	ReadOnly    bool           `json:"readOnly"`
	Seq         uint64         `json:"seq"`
	SnapshotSeq uint64         `json:"snapshotSeq"`
	Entities    map[string]int `json:"entities"`
	Torn        int            `json:"torn"`    // cut-short last lines dropped at load
	Corrupt     int            `json:"corrupt"` // unreadable lines skipped at load
	Migrated    bool           `json:"migrated"`
	WriteError  string         `json:"writeError,omitempty"`
}

// Store is the shared store. Safe for concurrent use.
type Store struct {
	o Options

	mu       sync.RWMutex
	ents     map[string]map[string]*Entity
	seq      uint64
	snapSeq  uint64
	readOnly bool
	closed   bool
	stats    Stats

	wmu       sync.Mutex // guards pending and wantSnap; taken inside mu, never the other way
	pending   []byte
	wantSnap  bool
	lastSnap  uint64
	wake      chan struct{}
	flushReq  chan chan error
	stop      chan struct{}
	done      chan struct{}
	f         *os.File
	werrMu    sync.Mutex
	werr      error
	snapFiles []uint64 // seqs of the snapshots on disk, oldest first

	subMu   sync.Mutex
	subs    map[int]func(Change)
	nextSub int

	blobs blobs
}

// Open loads the store in o.Dir (creating it), or an empty in-memory store
// when o.Dir is "".
func Open(o Options) (*Store, error) {
	if o.SnapshotEvery <= 0 {
		o.SnapshotEvery = DefaultSnapshotEvery
	}
	if o.SyncEvery <= 0 {
		o.SyncEvery = DefaultSyncEvery
	}
	if o.Retention <= 0 {
		o.Retention = DefaultRetention
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	s := &Store{o: o, ents: map[string]map[string]*Entity{}, subs: map[int]func(Change){},
		wake: make(chan struct{}, 1), flushReq: make(chan chan error), stop: make(chan struct{}), done: make(chan struct{})}
	s.stats.Version = Version
	if o.Dir == "" {
		close(s.done)
		return s, nil
	}
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return nil, err
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	if !s.readOnly {
		f, err := os.OpenFile(filepath.Join(o.Dir, EventsFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return nil, err
		}
		s.f = f
		if s.stats.Migrated {
			// Migrated data is written back once as a snapshot at this
			// version, so the next start reads it without migrating.
			if err := s.writeSnapshot(); err != nil {
				o.Logf("store: snapshot after migration: %v", err)
			}
		}
		go s.writer()
	} else {
		close(s.done)
	}
	s.lastSnap = s.snapSeq
	return s, nil
}

// ---------- loading ----------

func (s *Store) load() error {
	snaps := s.listSnapshots()
	// Newest first: the first one that reads cleanly wins.
	for i := len(snaps) - 1; i >= 0; i-- {
		ents, seq, v, err := readSnapshot(s.snapPath(snaps[i]))
		if err != nil {
			s.o.Logf("store: %s: %v; trying an older one", filepath.Base(s.snapPath(snaps[i])), err)
			continue
		}
		if v > Version {
			s.readOnly = true
			s.stats.Version = v
		}
		if v < Version {
			s.stats.Migrated = true
		}
		s.ents = ents
		s.seq, s.snapSeq = seq, seq
		break
	}
	s.snapFiles = snaps
	return s.replay()
}

// replay applies the events after the snapshot. A cut-short last line is
// dropped and cut from the file; an unreadable line elsewhere is skipped and
// counted.
func (s *Store) replay() error {
	path := filepath.Join(s.o.Dir, EventsFile)
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 64<<10)
	var off, good int64 // good: the end of the last line that read cleanly
	needNL := false
	for {
		line, err := r.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			// A line longer than the buffer: gather it (up to maxLine).
			big := append([]byte(nil), line...)
			for errors.Is(err, bufio.ErrBufferFull) && len(big) <= maxLine {
				line, err = r.ReadSlice('\n')
				big = append(big, line...)
			}
			line = big
		}
		n := int64(len(line))
		if n == 0 && err != nil {
			break
		}
		last := err != nil // no newline after it: the final, possibly torn line
		body := bytes.TrimRight(line, "\r\n")
		if len(bytes.TrimSpace(body)) == 0 {
			off += n
			if !last {
				good = off
			}
			if err != nil {
				break
			}
			continue
		}
		ev, v, perr := decodeEvent(body)
		switch {
		case perr != nil && last:
			s.stats.Torn++
		case perr != nil:
			s.stats.Corrupt++
			s.o.Logf("store: skipped an unreadable line at byte %d: %v", off, perr)
			good = off + n
		default:
			if v > Version {
				s.readOnly = true
				s.stats.Version = max(s.stats.Version, v)
			} else if ev.Seq > s.seq {
				// Lines the snapshot already holds may still be old-format;
				// only one that applies makes the store "migrated".
				if v < Version {
					s.stats.Migrated = true
				}
				s.applyLocked(&ev)
				s.seq = ev.Seq
			}
			good = off + n
			needNL = last
		}
		off += n
		if err != nil {
			break
		}
	}
	if s.readOnly {
		return nil
	}
	if s.stats.Torn > 0 {
		s.o.Logf("store: dropped a cut-short last line (the previous run stopped mid-write)")
		if err := os.Truncate(path, good); err != nil {
			return fmt.Errorf("store: can't cut the torn line from %s: %w", EventsFile, err)
		}
	} else if needNL {
		// The last line was whole but its newline never made it to disk.
		af, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return err
		}
		_, err = af.Write([]byte{'\n'})
		af.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// decodeEvent reads one line at whatever version it was written with and
// returns it at Version (when it is not newer).
func decodeEvent(b []byte) (Event, int, error) {
	var probe struct {
		V   *int    `json:"v"`
		Seq *uint64 `json:"seq"`
	}
	if err := json.Unmarshal(b, &probe); err != nil {
		return Event{}, 0, err
	}
	if probe.Seq == nil {
		return Event{}, 0, errors.New("no seq")
	}
	v := 0
	if probe.V != nil {
		v = *probe.V
	}
	if v > Version {
		return Event{}, v, nil
	}
	if v < Version {
		mb, err := migrateEvent(b, v)
		if err != nil {
			return Event{}, v, err
		}
		b = mb
	}
	var ev Event
	if err := json.Unmarshal(b, &ev); err != nil {
		return Event{}, v, err
	}
	if ev.K == "" || ev.ID == "" || ev.Op == "" {
		return Event{}, v, errors.New("an event without kind, id or op")
	}
	return ev, v, nil
}

type snapshotFile struct {
	Format   string    `json:"format"`
	V        int       `json:"v"`
	Seq      uint64    `json:"seq"`
	Made     int64     `json:"made"`
	Entities []*Entity `json:"entities"`
}

func readSnapshot(path string) (map[string]map[string]*Entity, uint64, int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, 0, err
	}
	var probe struct {
		Format string `json:"format"`
		V      *int   `json:"v"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, 0, 0, err
	}
	v := 0
	if probe.V != nil {
		v = *probe.V
	}
	if v > Version {
		// Kept for a newer SpoolUp; read what this one understands, read-only.
		var sf snapshotFile
		if err := json.Unmarshal(raw, &sf); err != nil {
			return nil, 0, v, err
		}
		return index(sf.Entities), sf.Seq, v, nil
	}
	if v < Version {
		raw, err = migrateSnapshot(raw, v)
		if err != nil {
			return nil, 0, v, err
		}
	}
	var sf snapshotFile
	if err := json.Unmarshal(raw, &sf); err != nil {
		return nil, 0, v, err
	}
	if sf.Format != snapFormat {
		return nil, 0, v, fmt.Errorf("not a SpoolUp snapshot (%q)", sf.Format)
	}
	return index(sf.Entities), sf.Seq, v, nil
}

func index(list []*Entity) map[string]map[string]*Entity {
	out := map[string]map[string]*Entity{}
	for _, e := range list {
		if e == nil || e.Kind == "" || e.ID == "" {
			continue
		}
		if e.F == nil {
			e.F = map[string]Field{}
		}
		m := out[e.Kind]
		if m == nil {
			m = map[string]*Entity{}
			out[e.Kind] = m
		}
		m[e.ID] = e
	}
	return out
}

func (s *Store) snapPath(seq uint64) string {
	return filepath.Join(s.o.Dir, fmt.Sprintf("%s%020d%s", snapPrefix, seq, snapSuffix))
}

// listSnapshots returns the seqs of the snapshots on disk, oldest first.
func (s *Store) listSnapshots() []uint64 {
	des, err := os.ReadDir(s.o.Dir)
	if err != nil {
		return nil
	}
	var out []uint64
	for _, d := range des {
		n := d.Name()
		if !strings.HasPrefix(n, snapPrefix) || !strings.HasSuffix(n, snapSuffix) {
			continue
		}
		seq, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimPrefix(n, snapPrefix), snapSuffix), 10, 64)
		if err == nil {
			out = append(out, seq)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// ---------- writing ----------

// Apply validates the events, gives them their seq numbers, applies them in
// memory and queues them for the disk. Either all of them apply or, when one
// is invalid, none does.
func (s *Store) Apply(evs ...Event) error {
	if len(evs) == 0 {
		return nil
	}
	for i := range evs {
		if err := normalize(&evs[i]); err != nil {
			return err
		}
	}
	kinds := map[string]bool{}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrClosed
	}
	if s.readOnly {
		s.mu.Unlock()
		return ErrReadOnly
	}
	var buf []byte
	for i := range evs {
		ev := &evs[i]
		s.seq++
		ev.Seq, ev.V = s.seq, Version
		s.applyLocked(ev)
		kinds[ev.K] = true
		if s.o.Dir != "" {
			line, err := json.Marshal(ev)
			if err != nil {
				// normalize checked every part, so this can't happen; the
				// event still applies in memory rather than half the batch.
				s.o.Logf("store: event %d can't be written: %v", ev.Seq, err)
				continue
			}
			buf = append(append(buf, line...), '\n')
		}
	}
	seq := s.seq
	big := false
	if s.o.Dir != "" {
		s.wmu.Lock()
		s.pending = append(s.pending, buf...)
		if seq-s.lastSnap >= uint64(s.o.SnapshotEvery) {
			s.wantSnap = true
		}
		big = len(s.pending) > maxPending
		s.wmu.Unlock()
	}
	s.mu.Unlock()
	if s.o.Dir != "" {
		select {
		case s.wake <- struct{}{}:
		default:
		}
		if big {
			_ = s.Flush()
		}
	}
	s.notify(Change{Seq: seq, Kinds: kinds})
	return nil
}

// normalize checks an event before it applies and cuts text to its kind's limit.
func normalize(ev *Event) error {
	spec := Spec(ev.K)
	if spec == nil {
		return fmt.Errorf("store: unknown kind %q", ev.K)
	}
	if ev.ID == "" || len(ev.ID) > 200 {
		return fmt.Errorf("store: %s needs an id of 1 to 200 bytes", ev.K)
	}
	if ev.T != "" && !ValidTag(ev.T) {
		return fmt.Errorf("store: unknown tag %q", ev.T)
	}
	switch ev.Op {
	case OpSet, OpAppend:
		if ev.F == "" {
			return fmt.Errorf("store: %s needs a field", ev.Op)
		}
		if len(ev.Val) == 0 {
			ev.Val = json.RawMessage("null")
		}
		if !json.Valid(ev.Val) {
			return fmt.Errorf("store: %s.%s is not JSON", ev.K, ev.F)
		}
		ev.Val = cutText(ev.Val, spec.MaxText)
	case OpUnset:
		if ev.F == "" {
			return errors.New("store: unset needs a field")
		}
	case OpAdd, OpMerge:
		for name, f := range ev.Fields {
			if name == "" {
				return errors.New("store: a field without a name")
			}
			if f.T != "" && !ValidTag(f.T) {
				return fmt.Errorf("store: unknown tag %q", f.T)
			}
			if len(f.V) == 0 {
				f.V = json.RawMessage("null")
			}
			if !json.Valid(f.V) {
				return fmt.Errorf("store: %s.%s is not JSON", ev.K, name)
			}
			f.V = cutText(f.V, spec.MaxText)
			ev.Fields[name] = f
		}
	case OpDel:
	default:
		return fmt.Errorf("store: unknown op %q", ev.Op)
	}
	return nil
}

// cutText shortens a JSON string longer than max bytes (on a rune boundary).
func cutText(v json.RawMessage, max int) json.RawMessage {
	if len(v) <= max+2 || v[0] != '"' {
		return v
	}
	var s string
	if json.Unmarshal(v, &s) != nil || len(s) <= max {
		return v
	}
	cut := max
	for cut > 0 && (s[cut]&0xC0) == 0x80 {
		cut--
	}
	b, _ := json.Marshal(s[:cut])
	return b
}

// applyLocked changes memory for one event. It must be deterministic: replay
// runs it again on the same events and has to arrive at the same entities.
func (s *Store) applyLocked(ev *Event) {
	spec := Spec(ev.K)
	m := s.ents[ev.K]
	if m == nil {
		m = map[string]*Entity{}
		s.ents[ev.K] = m
	}
	if ev.Op == OpDel {
		delete(m, ev.ID)
		return
	}
	e := m[ev.ID]
	if e == nil {
		e = &Entity{Kind: ev.K, ID: ev.ID, F: map[string]Field{}, Created: ev.Seq}
		m[ev.ID] = e
		if spec != nil && spec.Cap > 0 && len(m) > spec.Cap {
			evictOldest(m, ev.ID)
		}
	}
	switch ev.Op {
	case OpSet:
		setField(e, ev.F, Field{V: ev.Val, T: ev.T, Src: ev.Src, At: ev.At})
	case OpUnset:
		delete(e.F, ev.F)
	case OpAppend:
		limit := 64
		if spec != nil && spec.Lists[ev.F] > 0 {
			limit = spec.Lists[ev.F]
		}
		var list []json.RawMessage
		if old, ok := e.F[ev.F]; ok {
			_ = json.Unmarshal(old.V, &list)
		}
		list = append(list, ev.Val)
		if len(list) > limit {
			list = list[len(list)-limit:]
		}
		b, _ := json.Marshal(list)
		e.F[ev.F] = Field{V: b, T: ev.T, Src: ev.Src, At: ev.At}
	case OpAdd, OpMerge:
		names := make([]string, 0, len(ev.Fields))
		for k := range ev.Fields {
			names = append(names, k)
		}
		sort.Strings(names) // trail order must not depend on map order
		for _, k := range names {
			f := ev.Fields[k]
			if string(f.V) == "null" && ev.Op == OpMerge && f.T == "" {
				delete(e.F, k) // an undo putting back "there was nothing"
				continue
			}
			setField(e, k, f)
		}
	}
}

func setField(e *Entity, name string, f Field) {
	if old, ok := e.F[name]; ok && !old.Same(f) {
		e.Trail = append(e.Trail, Was{F: name, Field: old})
		if len(e.Trail) > maxTrail {
			e.Trail = append(e.Trail[:0], e.Trail[len(e.Trail)-maxTrail:]...)
		}
	}
	e.F[name] = f
}

// evictOldest removes the entity created first (other than keep).
func evictOldest(m map[string]*Entity, keep string) {
	var oldest *Entity
	for id, e := range m {
		if id == keep {
			continue
		}
		if oldest == nil || e.Created < oldest.Created || (e.Created == oldest.Created && e.ID < oldest.ID) {
			oldest = e
		}
	}
	if oldest != nil {
		delete(m, oldest.ID)
	}
}

// Set is Apply of one set event.
func (s *Store) Set(kind, id, field string, v any, t Tag, src string, at int64) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.Apply(Event{K: kind, ID: id, Op: OpSet, F: field, Val: b, T: t, Src: src, At: at})
}

// Add creates or updates an entity with fields of one tag and source.
func (s *Store) Add(kind, id string, fields map[string]any, t Tag, src string, at int64) error {
	ff := make(map[string]Field, len(fields))
	for k, v := range fields {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		ff[k] = Field{V: b, T: t, Src: src, At: at}
	}
	return s.Apply(Event{K: kind, ID: id, Op: OpAdd, Fields: ff, At: at})
}

// Delete removes an entity.
func (s *Store) Delete(kind, id string, at int64) error {
	return s.Apply(Event{K: kind, ID: id, Op: OpDel, At: at})
}

// ---------- the writer ----------

func (s *Store) writer() {
	defer close(s.done)
	var timer <-chan time.Time
	for {
		select {
		case <-s.wake:
			if timer == nil {
				timer = time.After(s.o.SyncEvery)
			}
			continue
		case <-timer:
			timer = nil
			s.writeOut()
		case ch := <-s.flushReq:
			timer = nil
			ch <- s.writeOut()
		case <-s.stop:
			s.writeOut()
			return
		}
	}
}

// writeOut writes and syncs what is pending, then snapshots when it is time.
func (s *Store) writeOut() error {
	s.wmu.Lock()
	buf := s.pending
	s.pending = nil
	snap := s.wantSnap
	s.wantSnap = false
	s.wmu.Unlock()
	var err error
	if len(buf) > 0 {
		if _, err = s.f.Write(buf); err == nil {
			err = s.f.Sync()
		}
		if err != nil {
			// Keep the lines for the next try, ahead of anything newer.
			s.wmu.Lock()
			s.pending = append(buf, s.pending...)
			s.wmu.Unlock()
			s.setWriteErr(err)
			return err
		}
		s.setWriteErr(nil)
	}
	if snap {
		if err := s.writeSnapshot(); err != nil {
			s.o.Logf("store: snapshot: %v", err)
			return err
		}
		if err := s.compact(); err != nil {
			s.o.Logf("store: compaction: %v", err)
		}
	}
	return nil
}

func (s *Store) setWriteErr(err error) {
	s.werrMu.Lock()
	changed := (err == nil) != (s.werr == nil)
	s.werr = err
	s.werrMu.Unlock()
	if changed && err != nil {
		s.o.Logf("store: can't write %s: %v (kept in memory; trying again)", EventsFile, err)
	}
}

// Flush writes and syncs everything applied so far.
func (s *Store) Flush() error {
	if s.o.Dir == "" {
		return nil
	}
	ch := make(chan error, 1)
	select {
	case s.flushReq <- ch:
		return <-ch
	case <-s.done:
		return ErrClosed
	}
}

// Snapshot writes a snapshot now (and compacts the log).
func (s *Store) Snapshot() error {
	if s.o.Dir == "" {
		return nil
	}
	s.wmu.Lock()
	s.wantSnap = true
	s.wmu.Unlock()
	return s.Flush()
}

// writeSnapshot writes every entity at the current seq. Only the writer
// goroutine (and Open, before it starts) calls it.
func (s *Store) writeSnapshot() error {
	s.mu.RLock()
	seq := s.seq
	if seq == s.snapSeq && fileExists(s.snapPath(seq)) {
		s.mu.RUnlock()
		return nil
	}
	sf := snapshotFile{Format: snapFormat, V: Version, Seq: seq, Made: s.o.Now().UnixMilli()}
	for _, k := range sortedKinds(s.ents) {
		for _, e := range sortedEntities(s.ents[k]) {
			sf.Entities = append(sf.Entities, e)
		}
	}
	data, err := json.Marshal(sf)
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	if err := writeFileAtomic(s.snapPath(seq), data); err != nil {
		return err
	}
	s.mu.Lock()
	s.snapSeq = seq
	s.mu.Unlock()
	s.wmu.Lock()
	s.lastSnap = seq
	s.wmu.Unlock()
	s.snapFiles = append(s.snapFiles, seq)
	sort.Slice(s.snapFiles, func(i, j int) bool { return s.snapFiles[i] < s.snapFiles[j] })
	for len(s.snapFiles) > keepSnapshots {
		_ = os.Remove(s.snapPath(s.snapFiles[0]))
		s.snapFiles = s.snapFiles[1:]
	}
	return nil
}

// compact rewrites the log without the events every kept snapshot already
// holds that are also older than the retention. Events after the oldest kept
// snapshot always stay, so falling back to that snapshot loses nothing.
func (s *Store) compact() error {
	if len(s.snapFiles) == 0 {
		return nil
	}
	path := filepath.Join(s.o.Dir, EventsFile)
	st, err := os.Stat(path)
	if err != nil || st.Size() < compactAbove {
		return err
	}
	floor := s.snapFiles[0]
	cutoff := s.o.Now().Add(-s.o.Retention).UnixMilli()
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	dropped := 0
	r := bufio.NewReaderSize(in, 64<<10)
	for {
		line, rerr := r.ReadBytes('\n')
		if len(line) > 0 {
			var probe struct {
				Seq uint64 `json:"seq"`
				At  int64  `json:"at"`
			}
			if json.Unmarshal(bytes.TrimSpace(line), &probe) == nil && probe.Seq <= floor && probe.At < cutoff {
				dropped++
			} else if len(bytes.TrimSpace(line)) > 0 {
				out.Write(line)
				if line[len(line)-1] != '\n' {
					out.WriteByte('\n')
				}
			}
		}
		if rerr != nil {
			break
		}
	}
	in.Close()
	if dropped == 0 {
		return nil
	}
	// Windows can't rename over an open file: close ours, swap, reopen.
	if err := s.f.Close(); err != nil {
		return err
	}
	werr := writeFileAtomic(path, out.Bytes())
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	s.f = f
	return werr
}

// Close writes everything out, snapshots, and stops the writer.
func (s *Store) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()
	if s.o.Dir == "" || s.readOnly {
		return nil
	}
	s.wmu.Lock()
	s.wantSnap = true // a snapshot at quit makes the next start quick
	s.wmu.Unlock()
	close(s.stop)
	<-s.done
	err := s.f.Close()
	s.werrMu.Lock()
	if s.werr != nil {
		err = s.werr
	}
	s.werrMu.Unlock()
	return err
}

// ---------- reading ----------

// Get returns a copy of one entity.
func (s *Store) Get(kind, id string) (Entity, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e := s.ents[kind][id]
	if e == nil {
		return Entity{}, false
	}
	return e.Clone(), true
}

// List returns copies of a kind's entities, oldest first.
func (s *Store) List(kind string) []Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := sortedEntities(s.ents[kind])
	out := make([]Entity, len(list))
	for i, e := range list {
		out[i] = e.Clone()
	}
	return out
}

// Each calls fn for a kind's entities, oldest first, with the store locked
// for reading: fn must not keep e, change it, or call back into the store.
// It stops when fn returns false.
func (s *Store) Each(kind string, fn func(e *Entity) bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range sortedEntities(s.ents[kind]) {
		if !fn(e) {
			return
		}
	}
}

// Count is how many entities of a kind there are.
func (s *Store) Count(kind string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.ents[kind])
}

// Seq is the last event's number.
func (s *Store) Seq() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.seq
}

// ReadOnly reports whether the data is newer than this build.
func (s *Store) ReadOnly() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.readOnly
}

// Stats describes the store.
func (s *Store) Stats() Stats {
	s.mu.RLock()
	st := s.stats
	st.ReadOnly, st.Seq, st.SnapshotSeq = s.readOnly, s.seq, s.snapSeq
	st.Entities = map[string]int{}
	for k, m := range s.ents {
		if len(m) > 0 {
			st.Entities[k] = len(m)
		}
	}
	s.mu.RUnlock()
	s.werrMu.Lock()
	if s.werr != nil {
		st.WriteError = s.werr.Error()
	}
	s.werrMu.Unlock()
	return st
}

// Dump is every entity, sorted by kind then age: for tests and exports.
func (s *Store) Dump() []Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Entity
	for _, k := range sortedKinds(s.ents) {
		for _, e := range sortedEntities(s.ents[k]) {
			out = append(out, e.Clone())
		}
	}
	return out
}

// Subscribe calls fn after every Apply (on the applying goroutine, outside
// the store's lock). The returned func unsubscribes.
func (s *Store) Subscribe(fn func(Change)) (cancel func()) {
	s.subMu.Lock()
	id := s.nextSub
	s.nextSub++
	s.subs[id] = fn
	s.subMu.Unlock()
	return func() {
		s.subMu.Lock()
		delete(s.subs, id)
		s.subMu.Unlock()
	}
}

func (s *Store) notify(c Change) {
	s.subMu.Lock()
	fns := make([]func(Change), 0, len(s.subs))
	for id := 0; id < s.nextSub; id++ {
		if fn, ok := s.subs[id]; ok {
			fns = append(fns, fn)
		}
	}
	s.subMu.Unlock()
	for _, fn := range fns {
		fn(c)
	}
}

func sortedKinds(m map[string]map[string]*Entity) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		if len(v) > 0 {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func sortedEntities(m map[string]*Entity) []*Entity {
	out := make([]*Entity, 0, len(m))
	for _, e := range m {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Created != out[j].Created {
			return out[i].Created < out[j].Created
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// writeFileAtomic writes to a temporary file beside path, syncs it and
// renames it over path, so a crash leaves the old file or the new one.
func writeFileAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(tmp)
		}
	}()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		err = os.Rename(tmp, path)
		if err == nil || attempt == 4 {
			break
		}
		time.Sleep(time.Duration(20<<attempt) * time.Millisecond)
	}
	if err != nil {
		return err
	}
	ok = true
	return nil
}

// ReadEvents reads the log's events (for undoing an import, and tests). A
// torn or unreadable line is skipped.
func (s *Store) ReadEvents(fn func(ev Event) bool) error {
	if s.o.Dir == "" {
		return nil
	}
	if err := s.Flush(); err != nil && !errors.Is(err, ErrClosed) {
		return err
	}
	f, err := os.Open(filepath.Join(s.o.Dir, EventsFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), maxLine)
	for sc.Scan() {
		ev, v, err := decodeEvent(sc.Bytes())
		if err != nil || v > Version {
			continue
		}
		if !fn(ev) {
			return nil
		}
	}
	if err := sc.Err(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}
