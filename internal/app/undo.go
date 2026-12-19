package app

import (
	"fmt"
	"io"

	"spoolup/internal/profile"
	"spoolup/internal/scfiles"
)

// UndoGameSetup takes back what SpoolUp wrote into the game's folders, for
// `SpoolUp.exe --undo-game-setup`: its lines in each install's user.cfg (the
// player's own lines stay) and the SpoolUp Keyboard profile file. It needs
// no running SpoolUp and changes nothing else. It prints a line for each
// thing it did or couldn't do and returns how many it couldn't.
func UndoGameSetup(installs []scfiles.Install, out io.Writer) (failed int) {
	if len(installs) == 0 {
		fmt.Fprintln(out, "No copy of Star Citizen found; nothing to undo.")
		return 0
	}
	for _, in := range installs {
		name := in.Channel
		if in.Version != "" {
			name += " " + in.Version
		}
		fmt.Fprintf(out, "%s (%s):\n", name, in.Dir)
		switch changed, err := scfiles.DisableTelemetry(in); {
		case err != nil:
			failed++
			fmt.Fprintf(out, "  user.cfg: not changed: %s\n", plainErr(err))
		case changed:
			fmt.Fprintln(out, "  user.cfg: removed SpoolUp's lines")
		default:
			fmt.Fprintln(out, "  user.cfg: no SpoolUp lines")
		}
		if !profile.Installed(in.Dir) {
			fmt.Fprintln(out, "  keybind profile: none from SpoolUp")
			continue
		}
		if err := profile.Remove(in.Dir); err != nil {
			failed++
			fmt.Fprintf(out, "  keybind profile: not removed: %s\n", plainErr(err))
			continue
		}
		fmt.Fprintf(out, "  keybind profile: removed %s (binds the game already loaded from it stay until you change them in the game)\n", profile.FileName)
	}
	return failed
}
