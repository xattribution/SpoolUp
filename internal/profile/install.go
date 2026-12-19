package profile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// child finds name in dir, ignoring case, so an existing folder is reused whichever way
// the game spelled it (it writes both "USER" and "user"). It returns dir\name when there
// is no such entry.
func child(dir, name string) string {
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if strings.EqualFold(e.Name(), name) {
				return filepath.Join(dir, e.Name())
			}
		}
	}
	return filepath.Join(dir, name)
}

func mappingsDir(installDir string) string {
	dir := installDir
	for _, name := range []string{"USER", "Client", "0", "Controls", "Mappings"} {
		dir = child(dir, name)
	}
	return dir
}

// Path is where the profile goes in an install: USER\Client\0\Controls\Mappings, the folder
// the game imports profiles from.
func Path(installDir string) string {
	return child(mappingsDir(installDir), FileName)
}

// Write saves the profile to Path, never anywhere else, and returns the path. It goes
// through a temporary file in the same folder so the game never imports half a profile.
func Write(installDir string, xml []byte) (string, error) {
	dir := mappingsDir(installDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := child(dir, FileName)
	tmp, err := os.CreateTemp(dir, ".SpoolUp-Keyboard-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	if _, err := tmp.Write(xml); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	// The game, a virus scanner or the search indexer may have the old file open for a
	// moment; Windows refuses the rename until they let go.
	for try := 0; ; try++ {
		err = os.Rename(tmp.Name(), path)
		if err == nil || try == 9 {
			break
		}
		time.Sleep(time.Duration(try+1) * 50 * time.Millisecond)
	}
	if err != nil {
		return "", err
	}
	return path, nil
}

// Remove deletes the profile from an install. A profile that isn't there is not an error.
func Remove(installDir string) error {
	err := os.Remove(Path(installDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Installed says whether the profile is in an install's Mappings folder.
func Installed(installDir string) bool {
	st, err := os.Stat(Path(installDir))
	return err == nil && st.Mode().IsRegular()
}
