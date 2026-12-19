// Package spoolup holds the files SpoolUp.exe serves: the deck (with the
// Bridge page under deck/bridge) and the shared data (action catalog,
// stations, alert rules). They are embedded so the core is one file; --dev
// serves the same folders from disk instead.
package spoolup

import (
	"embed"
	"io/fs"
)

//go:embed deck data
var assets embed.FS

// The window on the PC draws with these: the Saira fonts as TrueType (GDI
// can't read the deck's WOFF2) and the app icon.
//
//go:embed assets/fonts/*.ttf assets/icon/spoolup.ico
var desktop embed.FS

// Desktop holds assets/fonts/*.ttf and assets/icon/spoolup.ico.
func Desktop() fs.FS { return desktop }

// Deck is the deck/ folder: the deck at its root, the Bridge at bridge/.
func Deck() fs.FS { return sub("deck") }

// Data is the data/ folder: actions.json, stations.json, alerts.json and the rest.
func Data() fs.FS { return sub("data") }

func sub(dir string) fs.FS {
	f, err := fs.Sub(assets, dir)
	if err != nil {
		panic(err) // the directive above guarantees both folders
	}
	return f
}
