package scfiles

import (
	"context"
	"os"
	"time"
)

// Watch calls onChange after the file at path changes (appears, disappears, or changes
// size or modification time), once it has stayed the same for one more look, so a file
// the game is still writing is read once, whole. It looks every 2 seconds, by polling
// rather than file notifications, which keeps to the standard library and works on any
// drive. It blocks until ctx is done; run it with go.
func Watch(ctx context.Context, path string, onChange func()) {
	watch(ctx, path, 2*time.Second, onChange)
}

type fileState struct {
	exists bool
	size   int64
	mod    time.Time
}

func (a fileState) same(b fileState) bool {
	return a.exists == b.exists && a.size == b.size && a.mod.Equal(b.mod)
}

func statFile(path string) fileState {
	st, err := os.Stat(path)
	if err != nil {
		return fileState{}
	}
	return fileState{exists: true, size: st.Size(), mod: st.ModTime()}
}

func watch(ctx context.Context, path string, every time.Duration, onChange func()) {
	last := statFile(path)
	pending := false
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		now := statFile(path)
		if !now.same(last) {
			last = now
			pending = true
			continue
		}
		if pending {
			pending = false
			onChange()
		}
	}
}
