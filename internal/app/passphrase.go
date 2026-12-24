package app

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"spoolup/internal/config"
	"spoolup/internal/scfiles"
	"spoolup/internal/telemetry"
)

// The telemetry passphrase the player pasted into SpoolUp's window, for a
// game whose profile (attributes.xml) and user.cfg hold none SpoolUp can
// read. It lives in the data folder encrypted for this Windows account
// (DPAPI), never in config.json, and is used only when the game's own files
// give no passphrase.

const passphraseFile = "telemetry-passphrase.bin"

// passEntropy ties the encrypted file to this one purpose: another program of
// the same account that decrypts DPAPI blobs blindly can't read it by accident.
var passEntropy = []byte("SpoolUp telemetry passphrase")

func (a *App) passphrasePath() string { return filepath.Join(a.cfg.Dir(), passphraseFile) }

// savedPassphrase is the pasted passphrase, "" without one. The file is read
// once; SavePassphrase keeps the copy in memory current.
func (a *App) savedPassphrase() string {
	a.saved.once.Do(func() {
		a.saved.v.Store("")
		raw, err := os.ReadFile(a.passphrasePath())
		if err != nil {
			return
		}
		plain, err := unprotect(raw, passEntropy)
		if err != nil {
			a.log.warnf("the saved telemetry passphrase can't be read on this Windows account; paste it again")
			return
		}
		if p, err := scfiles.CheckPassphrase(string(plain)); err == nil {
			a.saved.v.Store(p)
		}
	})
	return a.saved.v.Load().(string)
}

// refused reports whether the game refused the passphrase in use.
func (g *gameWatch) refused() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.status == telemetry.Denied
}

// SavePassphrase keeps the passphrase the player pasted; "" forgets it.
func (a *App) SavePassphrase(p string) error {
	p, err := scfiles.CheckPassphrase(p)
	if err != nil {
		return fail(http.StatusBadRequest, "Not a telemetry passphrase (up to 128 letters, digits and symbols).")
	}
	a.savedPassphrase() // load first, so the copy below isn't overwritten later
	path := a.passphrasePath()
	if p == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fail(http.StatusInternalServerError, "SpoolUp couldn't remove the passphrase: "+plainErr(err))
		}
		a.saved.v.Store("")
		a.log.infof("saved telemetry passphrase removed")
	} else {
		enc, err := protect([]byte(p), passEntropy)
		if err != nil {
			return fail(http.StatusInternalServerError, "Windows couldn't protect the passphrase: "+plainErr(err))
		}
		if err := config.WriteFileAtomic(path, enc, 0o600); err != nil {
			return fail(http.StatusInternalServerError, "SpoolUp couldn't save the passphrase: "+plainErr(err))
		}
		a.saved.v.Store(p)
		a.log.infof("telemetry passphrase saved")
	}
	a.readPassphrase()
	if p != "" && a.mock == nil && a.game.refused() {
		a.pass.Store(p) // the game refused the others: try this one now
	}
	a.nudge(a.wake)
	a.bridgeChanged()
	return nil
}
