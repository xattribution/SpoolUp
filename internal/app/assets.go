package app

import (
	"io/fs"
	"path"
	"strings"
)

// devOnlyFS hides the deck folder's development files (the mock servers, their
// fixtures, the tests) so the core never serves them, from the executable or
// from --dev. deck/fixtures stays: the deck falls back on it.
type devOnlyFS struct{ fs.FS }

func devOnly(name string) bool {
	base := path.Base(name)
	return base == "dev-server.mjs" || strings.HasSuffix(base, ".test.mjs") || strings.HasSuffix(base, ".test.js")
}

func (f devOnlyFS) Open(name string) (fs.File, error) {
	if devOnly(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return f.FS.Open(name)
}
