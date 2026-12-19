package app

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"sort"

	"spoolup/internal/keys"
	"spoolup/internal/profile"
	"spoolup/internal/scfiles"
	"spoolup/internal/web"
)

// The optional "SpoolUp Keyboard" keybind profile: a key for every catalog
// action the game has no default key for, merged with the player's own binds
// and written to the game's Controls\Mappings folder on the player's click.
// The game doesn't say when a profile is loaded, so the press path keeps
// treating a profile key as usable only once it shows up in actionmaps.xml.

// profileInput gathers what profile.Build needs for an install.
func (a *App) profileInput(in scfiles.Install) (profile.Input, error) {
	var pin profile.Input
	raw, err := os.ReadFile(in.ActionmapsPath())
	switch {
	case err == nil:
		pin.Current = raw
	case errors.Is(err, fs.ErrNotExist):
		// The player never changed a bind: the plain profile.
	default:
		return pin, err
	}
	for _, act := range a.cat.Actions() {
		if act.ProfileKey == "" || act.Keys != "" || act.Map == "" {
			continue
		}
		// A default keyboard key in the game's own data wins over the catalog's
		// note; a default on the mouse (mwheel, mouse1) can't be pressed, so the
		// profile still adds a key.
		if def, ok := a.defaults.Lookup(act.Map, act.ID); ok && def.Keys != "" {
			if _, err := keys.ParseCombo(def.Keys); err == nil {
				continue
			}
		}
		pin.Wants = append(pin.Wants, profile.Want{Action: act.ID, Map: act.Map, Keys: act.ProfileKey})
	}
	if raw, err := fs.ReadFile(a.dataFS, newestGameActions(a.dataFS)); err == nil {
		pin.Defaults, _ = profile.LoadDefaults(raw)
	}
	if raw, err := fs.ReadFile(a.dataFS, "sc-contexts.json"); err == nil {
		pin.Contexts, _ = profile.LoadContexts(raw)
	}
	return pin, nil
}

func newestGameActions(data fs.FS) string {
	names, _ := fs.Glob(data, "sc-actions-*.json")
	if len(names) == 0 {
		return ""
	}
	sort.Slice(names, func(i, j int) bool { return versionLess(names[i], names[j]) })
	return names[len(names)-1]
}

// bridgeProfileInstall writes the merged profile for one install. It is the
// only file SpoolUp writes into the game's folder besides user.cfg, and only
// on this click.
func (a *App) bridgeProfileInstall(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Channel string `json:"channel"`
	}
	if !readBody(w, r, &b) {
		return
	}
	in, ok := a.installFor(b.Channel)
	if !ok {
		web.Error(w, http.StatusNotFound, noInstall)
		return
	}
	pin, err := a.profileInput(in)
	if err != nil {
		web.Error(w, http.StatusInternalServerError, "SpoolUp couldn't read your keybinds: "+plainErr(err))
		return
	}
	res, err := profile.Build(pin)
	if err != nil {
		web.Error(w, http.StatusConflict, "Your keybind file looks unfinished (Star Citizen may be saving it). Try again in a moment.")
		return
	}
	path, err := profile.Write(in.Dir, res.XML)
	if err != nil {
		a.log.warnf("keybind profile: %v", err)
		web.Error(w, http.StatusInternalServerError, "SpoolUp couldn't write the profile: "+plainErr(err))
		return
	}
	moved := res.Moved
	if moved == nil {
		moved = []profile.Moved{}
	}
	a.log.infof("keybind profile for %s written (%d keys added, %d of yours kept, %d on other keys); load it in Star Citizen", in.Channel, res.Added, res.Kept, len(moved))
	a.bridgeChanged()
	web.JSON(w, http.StatusOK, map[string]any{"ok": true, "path": path, "added": res.Added, "kept": res.Kept, "moved": moved})
}

func (a *App) bridgeProfileRemove(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Channel string `json:"channel"`
	}
	if !readBody(w, r, &b) {
		return
	}
	in, ok := a.installFor(b.Channel)
	if !ok {
		web.Error(w, http.StatusNotFound, noInstall)
		return
	}
	if err := profile.Remove(in.Dir); err != nil {
		web.Error(w, http.StatusInternalServerError, "SpoolUp couldn't remove the profile: "+plainErr(err))
		return
	}
	a.log.infof("keybind profile for %s removed; binds already loaded in the game stay until you change them there", in.Channel)
	a.bridgeChanged()
	web.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}
