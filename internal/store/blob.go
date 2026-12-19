package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Blobs are whole files the store keeps beside the log for caches (community
// data that is fetched, not learned): putting a 300 KB price list through the
// event log on every refresh would bloat it for nothing, and a cache needs
// no history. They live in <dir>/blobs, one atomic file each.

type memBlob struct {
	data []byte
	at   time.Time
}

type blobs struct {
	mu  sync.Mutex
	mem map[string]memBlob // an in-memory store's blobs
}

func cleanBlobName(name string) (string, error) {
	if name == "" || len(name) > 80 || strings.ContainsAny(name, `/\:*?"<>|`) || strings.HasPrefix(name, ".") {
		return "", errors.New("store: bad blob name")
	}
	return name, nil
}

// PutBlob stores data under name.
func (s *Store) PutBlob(name string, data []byte) error {
	name, err := cleanBlobName(name)
	if err != nil {
		return err
	}
	if s.ReadOnly() {
		return ErrReadOnly
	}
	if s.o.Dir == "" {
		s.blobs.mu.Lock()
		if s.blobs.mem == nil {
			s.blobs.mem = map[string]memBlob{}
		}
		s.blobs.mem[name] = memBlob{append([]byte(nil), data...), s.o.Now()}
		s.blobs.mu.Unlock()
		return nil
	}
	dir := filepath.Join(s.o.Dir, "blobs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, name), data)
}

// GetBlob returns a blob and when it was stored; ok is false when there is none.
func (s *Store) GetBlob(name string) (data []byte, at time.Time, ok bool) {
	name, err := cleanBlobName(name)
	if err != nil {
		return nil, time.Time{}, false
	}
	if s.o.Dir == "" {
		s.blobs.mu.Lock()
		defer s.blobs.mu.Unlock()
		b, ok := s.blobs.mem[name]
		if !ok {
			return nil, time.Time{}, false
		}
		return append([]byte(nil), b.data...), b.at, true
	}
	p := filepath.Join(s.o.Dir, "blobs", name)
	st, err := os.Stat(p)
	if err != nil {
		return nil, time.Time{}, false
	}
	data, err = os.ReadFile(p)
	if err != nil {
		return nil, time.Time{}, false
	}
	return data, st.ModTime(), true
}
