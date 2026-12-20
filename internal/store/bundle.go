package store

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

// A bundle (.spoolup) is a zip with three files:
//
//	manifest.json   {"format":"spoolup-bundle","v":1,"made":…,"core":…,"scope":…,"include":[…],"private":{…}}
//	entities.jsonl  one entity per line, its current state (no trail)
//	checksums.txt   "<sha256>  <file>" per file
//
// Private fields (the player's name, wallet figures, notes) are left out
// unless the export asks for them.

const (
	BundleFormat  = "spoolup-bundle"
	BundleExt     = ".spoolup"
	maxBundleFile = 64 << 20 // per file inside the zip, after decompression
	maxManifest   = 64 << 10
)

var ErrNewerBundle = errors.New("store: this bundle was made by a newer SpoolUp")

// PrivateSwitches say which private classes an export includes.
type PrivateSwitches struct {
	Player bool `json:"player"`
	Wallet bool `json:"wallet"`
	Notes  bool `json:"notes"`
}

func (p PrivateSwitches) allows(c Privacy) bool {
	switch c {
	case Player:
		return p.Player
	case Wallet:
		return p.Wallet
	case Notes:
		return p.Notes
	}
	return true
}

// Manifest is manifest.json.
type Manifest struct {
	Format  string          `json:"format"`
	V       int             `json:"v"`
	Made    string          `json:"made"`
	Core    string          `json:"core"`
	Scope   string          `json:"scope"`
	Include []string        `json:"include"`
	Private PrivateSwitches `json:"private"`
	Count   int             `json:"count"`
}

// ExportOptions choose what a bundle holds.
type ExportOptions struct {
	// Scope is a label for the manifest: all, run, route, fleet, prefs.
	Scope string
	// Include lists the kinds; empty takes the scope's (all: every kind but
	// meta and proposal).
	Include []string
	// Select narrows the entities further (one run's); nil keeps all of Include.
	Select  func(e *Entity) bool
	Private PrivateSwitches
	Core    string
	Now     time.Time
}

// ScopeKinds is the default kind list of a scope.
func ScopeKinds(scope string) []string {
	switch scope {
	case "fleet":
		return []string{KShip}
	case "prefs":
		return []string{KPref}
	case "run":
		return []string{KRun, KContract, KLine, KStop, KPayout, KPlace, KLeg, KNote}
	case "route":
		return []string{KPlace, KLeg, KPref}
	}
	var out []string
	for _, k := range KindNames() {
		if k != KMeta && k != KProposal {
			out = append(out, k)
		}
	}
	return out
}

// publicCopy is e as a bundle holds it: private fields the export didn't ask
// for are gone, and so is the trail. ok is false for an entity left out whole.
func publicCopy(e *Entity, p PrivateSwitches) (Entity, bool) {
	spec := Spec(e.Kind)
	if spec != nil && !p.allows(spec.All) {
		return Entity{}, false
	}
	out := Entity{Kind: e.Kind, ID: e.ID, Created: e.Created, F: make(map[string]Field, len(e.F))}
	for k, f := range e.F {
		if spec != nil && !p.allows(spec.Private[k]) {
			continue
		}
		out.F[k] = f
	}
	return out, true
}

// Export writes a bundle to w.
func (s *Store) Export(w io.Writer, o ExportOptions) (Manifest, error) {
	if o.Now.IsZero() {
		o.Now = s.o.Now()
	}
	if o.Scope == "" {
		o.Scope = "all"
	}
	include := o.Include
	if len(include) == 0 {
		include = ScopeKinds(o.Scope)
	}
	sort.Strings(include)
	var body bytes.Buffer
	count := 0
	s.mu.RLock()
	for _, k := range include {
		for _, e := range sortedEntities(s.ents[k]) {
			if o.Select != nil && !o.Select(e) {
				continue
			}
			pc, ok := publicCopy(e, o.Private)
			if !ok {
				continue
			}
			line, err := json.Marshal(pc)
			if err != nil {
				s.mu.RUnlock()
				return Manifest{}, err
			}
			body.Write(line)
			body.WriteByte('\n')
			count++
		}
	}
	s.mu.RUnlock()
	m := Manifest{Format: BundleFormat, V: Version, Made: o.Now.UTC().Format(time.RFC3339), Core: o.Core,
		Scope: o.Scope, Include: include, Private: o.Private, Count: count}
	mb, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return m, err
	}
	sum := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	checks := fmt.Sprintf("%s  manifest.json\n%s  entities.jsonl\n", sum(mb), sum(body.Bytes()))
	zw := zip.NewWriter(w)
	for _, f := range []struct {
		name string
		data []byte
	}{{"manifest.json", mb}, {"entities.jsonl", body.Bytes()}, {"checksums.txt", []byte(checks)}} {
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Deflate, Modified: o.Now})
		if err != nil {
			return m, err
		}
		if _, err := fw.Write(f.data); err != nil {
			return m, err
		}
	}
	return m, zw.Close()
}

// ---------- import ----------

// ImportOptions steer an import. Choices settle ties per entity ("kind|id" →
// "theirs"; anything else keeps mine) and per preference ("pref|<id>" →
// "accept" or "reject"; a new preference is accepted unless rejected, a
// changed one kept as mine unless accepted).
type ImportOptions struct {
	DryRun  bool
	Choices map[string]string
	At      int64 // game time for the events, 0 now
}

// FieldChange is a field the import takes from the bundle, or a tie.
type FieldChange struct {
	Key    string `json:"key"` // kind|id
	Field  string `json:"field"`
	Mine   *Field `json:"mine,omitempty"`
	Theirs Field  `json:"theirs"`
	Why    string `json:"why"` // new, rank, tie-theirs, tie-mine, union
}

// PrefDiff is a preference that differs.
type PrefDiff struct {
	Key    string `json:"key"`
	Mine   string `json:"mine,omitempty"`
	Theirs string `json:"theirs"`
	Took   string `json:"took"` // accept, reject
}

// ImportReport is what an import did, or with DryRun would do.
type ImportReport struct {
	Manifest  Manifest      `json:"manifest"`
	SHA       string        `json:"sha"`
	Src       string        `json:"src"`
	Added     []string      `json:"added"`
	Skipped   int           `json:"skipped"`
	Unknown   int           `json:"unknown"` // entities of kinds this build doesn't know
	Taken     []FieldChange `json:"taken"`
	Ties      []FieldChange `json:"ties"`
	Prefs     []PrefDiff    `json:"prefs"`
	Refused   string        `json:"refused,omitempty"`
	Applied   bool          `json:"applied"`
	Events    int           `json:"events"`
	Matched   []string      `json:"matched"` // bundle ship → my ship, "theirs=mine"
	Truncated bool          `json:"truncated,omitempty"`
}

// ReadBundle opens a bundle, checks its sums and returns the manifest and the
// entities at this build's version.
func ReadBundle(r io.ReaderAt, size int64) (Manifest, []Entity, string, error) {
	var m Manifest
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return m, nil, "", fmt.Errorf("not a SpoolUp bundle: %w", err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		switch f.Name {
		case "manifest.json", "entities.jsonl", "checksums.txt":
		default:
			continue
		}
		limit := int64(maxBundleFile)
		if f.Name != "entities.jsonl" {
			limit = maxManifest
		}
		rc, err := f.Open()
		if err != nil {
			return m, nil, "", err
		}
		b, err := io.ReadAll(io.LimitReader(rc, limit+1))
		rc.Close()
		if err != nil {
			return m, nil, "", err
		}
		if int64(len(b)) > limit {
			return m, nil, "", fmt.Errorf("%s is too large", f.Name)
		}
		files[f.Name] = b
	}
	mb, ok := files["manifest.json"]
	if !ok {
		return m, nil, "", errors.New("not a SpoolUp bundle: no manifest.json")
	}
	if err := json.Unmarshal(mb, &m); err != nil || m.Format != BundleFormat {
		return m, nil, "", errors.New("not a SpoolUp bundle: unreadable manifest")
	}
	if m.V > Version {
		return m, nil, "", fmt.Errorf("%w (format %d; this one reads up to %d)", ErrNewerBundle, m.V, Version)
	}
	body := files["entities.jsonl"]
	if cs, ok := files["checksums.txt"]; ok {
		want := map[string]string{}
		for _, line := range strings.Split(string(cs), "\n") {
			parts := strings.Fields(line)
			if len(parts) == 2 {
				want[parts[1]] = parts[0]
			}
		}
		for name, data := range files {
			if name == "checksums.txt" {
				continue
			}
			h := sha256.Sum256(data)
			if w, ok := want[name]; ok && !strings.EqualFold(w, hex.EncodeToString(h[:])) {
				return m, nil, "", fmt.Errorf("%s doesn't match its checksum: the bundle is damaged", name)
			}
		}
	}
	h := sha256.Sum256(body)
	sha := hex.EncodeToString(h[:])
	var out []Entity
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 64<<10), maxLine)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		if m.V < Version {
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(line, &raw); err != nil {
				return m, nil, sha, err
			}
			raw, err := MigrateEntity(raw, m.V)
			if err != nil {
				return m, nil, sha, err
			}
			line, _ = json.Marshal(raw)
		}
		var e Entity
		if err := json.Unmarshal(line, &e); err != nil {
			return m, nil, sha, fmt.Errorf("entities.jsonl: %w", err)
		}
		if e.Kind == "" || e.ID == "" {
			continue
		}
		if e.F == nil {
			e.F = map[string]Field{}
		}
		out = append(out, e)
	}
	return m, out, sha, sc.Err()
}

// Import reads a bundle and merges it into the store field by field: the
// side with the stronger evidence wins (TOLD > SEEN > LOGGED > EST), ties
// keep mine unless Choices say otherwise, leg samples are united, ships match
// by class and nickname. Every change is one merge event with src
// "import:<sha>", so UndoImport can take it back as a group.
func (s *Store) Import(r io.ReaderAt, size int64, o ImportOptions) (*ImportReport, error) {
	m, theirs, sha, err := ReadBundle(r, size)
	rep := &ImportReport{Manifest: m, SHA: sha, Added: []string{}, Taken: []FieldChange{}, Ties: []FieldChange{},
		Prefs: []PrefDiff{}, Matched: []string{}}
	if err != nil {
		rep.Refused = err.Error()
		return rep, err
	}
	if len(sha) >= 12 {
		rep.Src = "import:" + sha[:12]
	}
	at := o.At
	if at == 0 {
		at = s.o.Now().UnixMilli()
	}
	var evs []Event
	s.mu.RLock()
	for i := range theirs {
		te := &theirs[i]
		spec := Spec(te.Kind)
		if spec == nil {
			rep.Unknown++
			continue
		}
		id := te.ID
		mine := s.ents[te.Kind][id]
		if mine == nil && te.Kind == KShip {
			if mm := s.matchShipLocked(te); mm != nil {
				mine = mm
				rep.Matched = append(rep.Matched, id+"="+mm.ID)
				id = mm.ID
			}
		}
		key := Key(te.Kind, id)
		if mine == nil {
			if te.Kind == KPref && o.Choices[key] == "reject" {
				rep.Prefs = append(rep.Prefs, PrefDiff{Key: key, Theirs: te.Str("level"), Took: "reject"})
				continue
			}
			if te.Kind == KPref {
				rep.Prefs = append(rep.Prefs, PrefDiff{Key: key, Theirs: te.Str("level"), Took: "accept"})
			}
			ff := make(map[string]Field, len(te.F))
			for k, f := range te.F {
				ff[k] = fillTag(f)
			}
			rep.Added = append(rep.Added, key)
			evs = append(evs, Event{K: te.Kind, ID: id, Op: OpMerge, F: "created", Fields: ff, Src: rep.Src, At: at})
			continue
		}
		if sameContent(mine, te) {
			rep.Skipped++
			continue
		}
		changes := map[string]Field{}
		prev := map[string]Field{}
		take := func(name string, f Field, why string) {
			f = fillTag(f)
			old, had := mine.F[name]
			fc := FieldChange{Key: key, Field: name, Theirs: f, Why: why}
			if had {
				o := old
				fc.Mine = &o
				prev[name] = old
			} else {
				prev[name] = Field{V: json.RawMessage("null")}
			}
			changes[name] = f
			rep.Taken = append(rep.Taken, fc)
		}
		if te.Kind == KPref {
			ml, tl := mine.Str("level"), te.Str("level")
			d := PrefDiff{Key: key, Mine: ml, Theirs: tl, Took: "reject"}
			if o.Choices[key] == "accept" {
				d.Took = "accept"
				for name, f := range te.F {
					if old, ok := mine.F[name]; !ok || !old.Same(f) {
						take(name, f, "accepted")
					}
				}
			}
			if ml != tl {
				rep.Prefs = append(rep.Prefs, d)
			}
		} else {
			names := make([]string, 0, len(te.F))
			for k := range te.F {
				names = append(names, k)
			}
			sort.Strings(names)
			for _, name := range names {
				tf := te.F[name]
				mf, had := mine.F[name]
				switch {
				case !had:
					take(name, tf, "new")
				case mf.Same(tf):
				case te.Kind == KLeg && name == "samples":
					if u, changed := unionSamples(mf.V, tf.V, spec.Lists["samples"]); changed {
						f := mf
						f.V = u
						take(name, f, "union")
					}
				case Rank(tf.T) > Rank(mf.T):
					take(name, tf, "rank")
				case Rank(tf.T) < Rank(mf.T):
				default:
					tie := FieldChange{Key: key, Field: name, Mine: &mf, Theirs: fillTag(tf), Why: "tie-mine"}
					if o.Choices[key] == "theirs" {
						tie.Why = "tie-theirs"
						take(name, tf, "tie-theirs")
					}
					rep.Ties = append(rep.Ties, tie)
				}
			}
		}
		if len(changes) > 0 {
			evs = append(evs, Event{K: te.Kind, ID: id, Op: OpMerge, Fields: changes, Prev: prev, Src: rep.Src, At: at})
		}
	}
	s.mu.RUnlock()
	rep.Events = len(evs)
	if o.DryRun || len(evs) == 0 {
		return rep, nil
	}
	if err := s.Apply(evs...); err != nil {
		return rep, err
	}
	rep.Applied = true
	return rep, nil
}

// fillTag gives an untagged field the Unknown tag, so an import never writes
// a field an undo would read as "nothing was here".
func fillTag(f Field) Field {
	if f.T == "" {
		f.T = Unknown
	}
	return f
}

// matchShipLocked finds my ship of the same class (or name) and nickname.
func (s *Store) matchShipLocked(te *Entity) *Entity {
	cls, name, nick := te.Str("class"), te.Str("name"), te.Str("nickname")
	for _, e := range sortedEntities(s.ents[KShip]) {
		if !strings.EqualFold(e.Str("nickname"), nick) {
			continue
		}
		if cls != "" && strings.EqualFold(e.Str("class"), cls) {
			return e
		}
		if cls == "" && name != "" && strings.EqualFold(e.Str("name"), name) {
			return e
		}
	}
	return nil
}

func sameContent(a, b *Entity) bool {
	if len(a.F) != len(b.F) {
		return false
	}
	for k, f := range a.F {
		g, ok := b.F[k]
		if !ok || !f.Same(g) || f.T != g.T {
			return false
		}
	}
	return true
}

// unionSamples merges two leg sample lists, without repeats by (at, s),
// sorted by time and cut to the newest limit.
func unionSamples(mine, theirs json.RawMessage, limit int) (json.RawMessage, bool) {
	var a, b []Sample
	_ = json.Unmarshal(mine, &a)
	_ = json.Unmarshal(theirs, &b)
	type key struct {
		at int64
		s  float64
	}
	seen := map[key]bool{}
	for _, x := range a {
		seen[key{x.At, x.S}] = true
	}
	n := len(a)
	for _, x := range b {
		if !seen[key{x.At, x.S}] {
			seen[key{x.At, x.S}] = true
			a = append(a, x)
		}
	}
	if len(a) == n {
		return mine, false
	}
	sort.SliceStable(a, func(i, j int) bool { return a[i].At < a[j].At })
	if limit > 0 && len(a) > limit {
		a = a[len(a)-limit:]
	}
	out, _ := json.Marshal(a)
	return out, true
}

// UndoImport takes back every change an import (src "import:<sha>") made,
// newest first. Entities it created are removed; fields it replaced get
// their old values back; entities it removed (a del with their fields in
// Prev, as a fleet refresh writes) come back. It reports how many events it
// wrote.
func (s *Store) UndoImport(src string, at int64) (int, error) {
	if !strings.HasPrefix(src, "import:") {
		return 0, errors.New("store: not an import")
	}
	var found []Event
	if err := s.ReadEvents(func(ev Event) bool {
		if (ev.Op == OpMerge || ev.Op == OpDel && len(ev.Prev) > 0) && ev.Src == src {
			found = append(found, ev)
		}
		return true
	}); err != nil {
		return 0, err
	}
	if len(found) == 0 {
		return 0, errors.New("store: nothing from that import is left in the log")
	}
	var inv []Event
	for i := len(found) - 1; i >= 0; i-- {
		ev := found[i]
		if ev.Op == OpDel {
			inv = append(inv, Event{K: ev.K, ID: ev.ID, Op: OpMerge, Fields: ev.Prev, Src: "undo:" + src, At: at})
			continue
		}
		if ev.F == "created" {
			inv = append(inv, Event{K: ev.K, ID: ev.ID, Op: OpDel, Src: "undo:" + src, At: at})
			continue
		}
		ff := map[string]Field{}
		for k, p := range ev.Prev {
			if string(p.V) == "null" && p.T == "" {
				ff[k] = Field{V: json.RawMessage("null")} // there was nothing: remove it
			} else {
				ff[k] = p
			}
		}
		inv = append(inv, Event{K: ev.K, ID: ev.ID, Op: OpMerge, Fields: ff, Src: "undo:" + src, At: at})
	}
	return len(inv), s.Apply(inv...)
}
