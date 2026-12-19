//go:build !windows

package app

import "errors"

// Off Windows there is no Data Protection API, so a pasted passphrase isn't
// kept; the game, and so telemetry, is Windows-only anyway.

var errNoDPAPI = errors.New("saving a passphrase works only on Windows")

func protect(plain, entropy []byte) ([]byte, error) { return nil, errNoDPAPI }

func unprotect(enc, entropy []byte) ([]byte, error) { return nil, errNoDPAPI }
