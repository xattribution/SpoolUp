package main

import (
	"io"
	"os"
	"path/filepath"
	"sync"
)

// logFile is the core's log on disk: <data dir>\logs\spoolup.log, moved to
// spoolup.1.log when it reaches maxLog, so two files at most. A GUI build has
// no console, so this is where a crash or a slow start can be read later. It
// holds what the Bridge's log holds: no tokens, codes or passphrases.
type logFile struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int64
}

const maxLog = 2 << 20

func openLogFile(dir string) (*logFile, error) {
	dir = filepath.Join(dir, "logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	l := &logFile{path: filepath.Join(dir, "spoolup.log")}
	if err := l.open(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *logFile) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	l.f, l.size = f, st.Size()
	return nil
}

func (l *logFile) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return len(p), nil // rotation failed earlier: keep running without a file
	}
	if l.size+int64(len(p)) > maxLog {
		l.f.Close()
		l.f = nil
		old := l.path[:len(l.path)-len(".log")] + ".1.log"
		_ = os.Remove(old)
		_ = os.Rename(l.path, old)
		if err := l.open(); err != nil {
			return len(p), nil
		}
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	return n, err
}

func (l *logFile) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	err := l.f.Close()
	l.f = nil
	return err
}

// teeWriter writes to every writer that works; one failing (no console in a
// GUI build) doesn't stop the others.
type teeWriter []io.Writer

func (t teeWriter) Write(p []byte) (int, error) {
	for _, w := range t {
		_, _ = w.Write(p)
	}
	return len(p), nil
}
