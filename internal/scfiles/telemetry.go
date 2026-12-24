package scfiles

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The game's telemetry console variables, as documented in the Star Citizen SDK
// (docs/telemetry-service.md). The options menu and user.cfg set the same variables.
const (
	cvarEnabled    = "server.game.telemetry.enabled"
	cvarActions    = "server.game.telemetry.trigger.actions.enabled"
	cvarDebugInfo  = "server.game.telemetry.debug.displayinfo"
	cvarPassphrase = "server.game.telemetry.passphrase"
	cvarExternal   = "grpc.client.server.external"
	cvarPort       = "grpc.client.server.port"

	// DefaultTelemetryPort is the game's telemetry port unless grpc.client.server.port says otherwise.
	DefaultTelemetryPort = 2942

	// passphraseAttr is where the game saves the passphrase it makes, in the profile's
	// attributes.xml (as CIG's StarDeck reads it).
	passphraseAttr = "GameTelemetryPassphrase"
	passphraseMax  = 128
)

var (
	// ErrNoProfile: the install has no attributes.xml yet (the game never ran from it).
	ErrNoProfile = errors.New("scfiles: no player profile (attributes.xml) in this install")
	// ErrNoPassphrase: the game makes one the first time telemetry is turned on.
	ErrNoPassphrase = errors.New("scfiles: the game has no telemetry passphrase yet")
	// ErrInvalidPassphrase: only passphrases the game would refuse were found.
	ErrInvalidPassphrase = errors.New("scfiles: the telemetry passphrase isn't printable ASCII of at most 128 characters")
	// ErrUserCfgEncoding: user.cfg is UTF-16 (with or without its byte-order
	// mark) or not text at all, which SpoolUp doesn't rewrite.
	ErrUserCfgEncoding = errors.New("scfiles: user.cfg is saved as UTF-16; SpoolUp only edits UTF-8 or ASCII")
	// ErrUserCfgLinked: user.cfg is a link (players link one user.cfg between
	// the LIVE and PTU folders) or has a second name. SpoolUp writes a new
	// file and renames it over the old one, which would cut that tie, so it
	// leaves the file alone and the player adds the lines.
	ErrUserCfgLinked = errors.New("scfiles: user.cfg is linked to another file, and SpoolUp would break that link by rewriting it, so it left the file alone. " +
		"To turn live data on, add these four lines to the end of it yourself: " +
		cvarEnabled + " = 1, " + cvarActions + " = 1, " + cvarDebugInfo + " = 1, " + cvarPassphrase + " = a password you make up (and remove them again to turn it off)")
	// ErrDamagedBlock: user.cfg has SpoolUp's opening line without its closing line, so
	// SpoolUp can't tell its lines from the player's.
	ErrDamagedBlock = errors.New("scfiles: user.cfg has SpoolUp's telemetry lines without their end line; remove them by hand")
)

// CheckPassphrase applies the game's rules to a passphrase the player typed:
// trimmed, printable ASCII, at most 128 bytes. An empty one is ("", nil).
func CheckPassphrase(s string) (string, error) { return checkPassphrase(s) }

// checkPassphrase applies the game's rules: trimmed, printable ASCII, at most 128 bytes.
// An empty one is ("", nil).
func checkPassphrase(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return "", ErrInvalidPassphrase
		}
	}
	if len(s) > passphraseMax {
		return "", ErrInvalidPassphrase
	}
	return s, nil
}

// attributesFiles are the attributes.xml of every Client\<n>\Profiles\default, newest
// first, as StarDeck orders them: the newest is the profile the game saved last.
func (in Install) attributesFiles() []string {
	type file struct {
		path string
		mod  time.Time
	}
	var files []file
	for _, d := range in.profileDirs() {
		p := child(d, "attributes.xml")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			files = append(files, file{p, st.ModTime()})
		}
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.path
	}
	return out
}

// passphraseIn reads the passphrase row of an attributes.xml. found is false when there is
// no row (or the XML breaks off before one).
func passphraseIn(raw []byte) (value string, found bool) {
	dec := xml.NewDecoder(bytes.NewReader(trimBOM(raw)))
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", false
		}
		if t, ok := tok.(xml.StartElement); ok && t.Name.Local == "Attr" && attr(t, "name") == passphraseAttr {
			return attr(t, "value"), true
		}
	}
}

// ReadPassphrase returns the telemetry passphrase the game saved in the player's profile
// (attributes.xml, the newest Client\<n> first, as CIG's StarDeck reads it), else the
// one user.cfg sets. Never log or show it.
func ReadPassphrase(in Install) (string, error) {
	all, err := ReadPassphrases(in)
	if err != nil {
		return "", err
	}
	return all[0], nil
}

// ReadPassphrases returns every telemetry passphrase the game's files hold, the likeliest
// first. The profile and user.cfg can hold different ones, and only the running game knows
// which it took. Never empty when err is nil.
func ReadPassphrases(in Install) ([]string, error) {
	var all []string
	add := func(p string) {
		for _, have := range all {
			if have == p {
				return
			}
		}
		all = append(all, p)
	}
	files := in.attributesFiles()
	invalid := false
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if v, ok := passphraseIn(raw); ok {
			p, err := checkPassphrase(v)
			if err != nil {
				invalid = true
			} else if p != "" {
				add(p)
			}
		}
	}
	if raw, err := os.ReadFile(in.userCfgPath()); err == nil {
		if p, err := checkPassphrase(parseCfg(raw)[cvarPassphrase]); err != nil {
			invalid = true
		} else if p != "" {
			add(p)
		}
	}
	switch {
	case len(all) > 0:
		return all, nil
	case invalid:
		return nil, ErrInvalidPassphrase
	case len(files) == 0:
		return nil, ErrNoProfile
	}
	return nil, ErrNoPassphrase
}

// TelemetryConfig is what the files say about the game's telemetry service. The options
// menu stores its choices where SpoolUp can't read them (only the passphrase is known to
// be saved in attributes.xml), so Enabled, Actions and DebugInfo reflect user.cfg only:
// false here can still mean on in the game. Connecting tells for sure.
type TelemetryConfig struct {
	Enabled, Actions, DebugInfo, External bool
	Port                                  int
	HasPassphrase                         bool
	// Source lists the files that said anything: "user.cfg", "attributes.xml",
	// "user.cfg+attributes.xml", or "none".
	Source string
}

// ReadTelemetryConfig reads user.cfg in the channel folder and the profile's passphrase.
func ReadTelemetryConfig(in Install) TelemetryConfig {
	c := TelemetryConfig{Port: DefaultTelemetryPort}
	var sources []string
	if raw, err := os.ReadFile(in.userCfgPath()); err == nil {
		vars := parseCfg(raw)
		said := false
		get := func(name string) (string, bool) {
			v, ok := vars[name]
			said = said || ok
			return v, ok
		}
		if v, ok := get(cvarEnabled); ok {
			c.Enabled = cfgBool(v)
		}
		if v, ok := get(cvarActions); ok {
			c.Actions = cfgBool(v)
		}
		if v, ok := get(cvarDebugInfo); ok {
			c.DebugInfo = cfgBool(v)
		}
		if v, ok := get(cvarExternal); ok {
			c.External = cfgBool(v)
		}
		if v, ok := get(cvarPort); ok {
			if n, err := strconv.Atoi(v); err == nil && n >= 1024 && n <= 65535 {
				c.Port = n
			}
		}
		if v, ok := get(cvarPassphrase); ok {
			if p, err := checkPassphrase(v); err == nil && p != "" {
				c.HasPassphrase = true
			}
		}
		if said {
			sources = append(sources, "user.cfg")
		}
	}
	for _, f := range in.attributesFiles() {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if v, ok := passphraseIn(raw); ok {
			if p, err := checkPassphrase(v); err == nil && p != "" {
				c.HasPassphrase = true
				sources = append(sources, "attributes.xml")
				break
			}
		}
	}
	c.Source = strings.Join(sources, "+")
	if c.Source == "" {
		c.Source = "none"
	}
	return c
}

func cfgBool(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	if n, err := strconv.ParseFloat(v, 64); err == nil {
		return n != 0
	}
	return v == "true" || v == "yes" || v == "on"
}

// userCfgPath is user.cfg in the channel folder, whatever its case on disk.
func (in Install) userCfgPath() string { return child(in.Dir, "user.cfg") }

// cfgLine is one line of user.cfg with its line ending, kept byte for byte.
type cfgLine struct {
	text string // without the line ending
	eol  string // "\r\n", "\n", "\r" or "" (the last line)
}

func splitLines(s string) []cfgLine {
	var out []cfgLine
	for len(s) > 0 {
		i := strings.IndexAny(s, "\r\n")
		if i < 0 {
			out = append(out, cfgLine{text: s})
			break
		}
		eol := s[i : i+1]
		if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
			eol = "\r\n"
		}
		out = append(out, cfgLine{text: s[:i], eol: eol})
		s = s[i+len(eol):]
	}
	return out
}

// cfgVar reads "name = value" (or the console's "name value") from a line; ok is false for
// blank lines and comments.
func cfgVar(line string) (name, value string, ok bool) {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, ";") || strings.HasPrefix(t, "--") || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") {
		return "", "", false
	}
	if n, v, found := strings.Cut(t, "="); found {
		name, value = n, v
	} else if i := strings.IndexAny(t, " \t"); i >= 0 {
		name, value = t[:i], t[i+1:]
	} else {
		return "", "", false
	}
	name = strings.ToLower(strings.TrimSpace(name))
	return name, strings.TrimSpace(value), name != ""
}

// parseCfg returns each variable's value as the game ends up with it: console variables
// are case-insensitive, and a later line wins.
func parseCfg(raw []byte) map[string]string {
	vars := map[string]string{}
	for _, l := range splitLines(string(trimBOM(raw))) {
		if n, v, ok := cfgVar(l.text); ok {
			vars[n] = v
		}
	}
	return vars
}

// SpoolUp's lines in user.cfg sit between these two comment lines, so DisableTelemetry
// removes exactly what EnableTelemetry added and nothing the player wrote.
const (
	blockBegin = "; SpoolUp telemetry: begin (SpoolUp removes these lines when you turn telemetry off in it)"
	blockEnd   = "; SpoolUp telemetry: end"
	beginTag   = "; SpoolUp telemetry: begin"
	endTag     = "; SpoolUp telemetry: end"
)

// findBlock returns the indexes of SpoolUp's begin and end lines, or -1, -1.
func findBlock(lines []cfgLine) (begin, end int, err error) {
	begin, end = -1, -1
	for i, l := range lines {
		t := strings.TrimSpace(l.text)
		switch {
		case begin < 0 && strings.HasPrefix(t, beginTag):
			begin = i
		case begin >= 0 && strings.HasPrefix(t, endTag):
			return begin, i, nil
		}
	}
	if begin >= 0 {
		return -1, -1, ErrDamagedBlock
	}
	return -1, -1, nil
}

// EnableOptions are the choices of EnableTelemetry.
type EnableOptions struct {
	// DebugInfo also turns on server.game.telemetry.debug.displayinfo (frame rate and
	// connection statistics in each frame).
	DebugInfo bool
	// BackupDir is where the backup goes; the folder of user.cfg when empty.
	BackupDir string
	// Now stamps the backup's name; time.Now when nil.
	Now func() time.Time
}

// checkNotLinked refuses a user.cfg that is a symbolic link, a junction or
// another reparse point, or a file with more than one name (a hard link).
func checkNotLinked(path string) error {
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return ErrUserCfgLinked
	}
	if n, err := linkCount(path, fi); err == nil && n > 1 {
		return ErrUserCfgLinked
	}
	return nil
}

// readUserCfg returns user.cfg's bytes (nil when it doesn't exist), its BOM, and its lines.
func readUserCfg(path string) (raw []byte, exists bool, bom string, lines []cfgLine, err error) {
	if err := checkNotLinked(path); err != nil {
		return nil, true, "", nil, err
	}
	raw, err = os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, "", nil, nil
	}
	if err != nil {
		return nil, false, "", nil, err
	}
	if len(raw) >= 2 && ((raw[0] == 0xFF && raw[1] == 0xFE) || (raw[0] == 0xFE && raw[1] == 0xFF)) {
		return nil, true, "", nil, ErrUserCfgEncoding
	}
	// UTF-16 without its mark has a zero byte beside every ASCII letter;
	// text in UTF-8 never has one.
	if bytes.IndexByte(raw, 0) >= 0 {
		return nil, true, "", nil, ErrUserCfgEncoding
	}
	body := trimBOM(raw)
	bom = string(raw[:len(raw)-len(body)])
	return raw, true, bom, splitLines(string(body)), nil
}

func joinLines(bom string, lines []cfgLine) []byte {
	var b strings.Builder
	b.WriteString(bom)
	for _, l := range lines {
		b.WriteString(l.text)
		b.WriteString(l.eol)
	}
	return []byte(b.String())
}

// lineEnding is the file's own line ending, CRLF for a new or one-line file (Windows).
func lineEnding(lines []cfgLine) string {
	for _, l := range lines {
		if l.eol != "" {
			return l.eol
		}
	}
	return "\r\n"
}

// EnableTelemetry turns on the game's telemetry service and its game actions in user.cfg
// (server.game.telemetry.enabled = 1, server.game.telemetry.trigger.actions.enabled = 1,
// and server.game.telemetry.debug.displayinfo = 1 with DebugInfo). It is only ever called
// when the player clicks the button that asks for it.
//
// When neither the profile nor user.cfg has a passphrase yet, it adds one it makes up
// (server.game.telemetry.passphrase), so the player never has to copy the game's.
//
// It appends those lines between two SpoolUp comment lines at the end of user.cfg, where
// they win over any earlier line for the same variable, and changes nothing else: every
// other line, comment, line ending and the encoding stay byte for byte. Run again, it
// updates its own lines; when user.cfg already turns everything on, it changes nothing
// (changed is false). Before writing it saves a timestamped copy of user.cfg (backupPath;
// "" when there was no user.cfg) and then replaces the file in one step. It touches no
// other game file. A read-only user.cfg is left alone, with an error, and so
// is one that is a link or has a second name (ErrUserCfgLinked).
//
// warning is a sentence for the player when the file already opens the
// service to the network (grpc.client.server.external = 1): SpoolUp goes
// ahead, since that setting is the player's, but they should know.
func EnableTelemetry(in Install, opts EnableOptions) (changed bool, backupPath, warning string, err error) {
	path := in.userCfgPath()
	raw, exists, bom, lines, err := readUserCfg(path)
	if err != nil {
		return false, "", "", err
	}
	if cfgBool(parseCfg(raw)[cvarExternal]) {
		warning = ExternalWarning
	}
	_, perr := ReadPassphrase(in)
	changed, backupPath, err = enableLines(path, raw, exists, bom, lines, opts, perr != nil)
	return changed, backupPath, warning, err
}

// ExternalWarning is EnableTelemetry's warning.
const ExternalWarning = "Your user.cfg sets " + cvarExternal + " = 1, so the game's telemetry service accepts connections from your whole network, not only this PC. " +
	"Anyone there with the passphrase can read your game data and, with game actions on, press them. Remove that line unless you need it."

func enableLines(path string, raw []byte, exists bool, bom string, lines []cfgLine, opts EnableOptions, needPass bool) (changed bool, backupPath string, err error) {
	begin, end, err := findBlock(lines)
	if err != nil {
		return false, "", err
	}
	want := []string{cvarEnabled + " = 1", cvarActions + " = 1"}
	if opts.DebugInfo {
		want = append(want, cvarDebugInfo+" = 1")
	}
	if begin >= 0 && !needPass {
		// Keep the passphrase line this block already has.
		for _, l := range lines[begin+1 : end] {
			if n, v, ok := cfgVar(l.text); ok && n == cvarPassphrase {
				if p, err := checkPassphrase(v); err == nil && p != "" {
					want = append(want, cvarPassphrase+" = "+p)
					break
				}
			}
		}
	}
	if needPass {
		p, err := newPassphrase()
		if err != nil {
			return false, "", err
		}
		want = append(want, cvarPassphrase+" = "+p)
	}
	eol := lineEnding(lines)

	var next []cfgLine
	if begin >= 0 {
		same := end-begin-1 == len(want)
		for i := 0; same && i < len(want); i++ {
			same = strings.TrimSpace(lines[begin+1+i].text) == want[i]
		}
		if same {
			return false, "", nil
		}
		inner := make([]cfgLine, len(want))
		for i, w := range want {
			inner[i] = cfgLine{text: w, eol: eol}
		}
		next = append(append(append(next, lines[:begin+1]...), inner...), lines[end:]...)
	} else {
		vars := parseCfg(raw)
		on := !needPass
		for _, w := range want {
			name, _, _ := cfgVar(w)
			on = on && cfgBool(vars[name])
		}
		if on {
			return false, "", nil
		}
		next = append(next, lines...)
		// A file that doesn't end in a line ending keeps not ending in one, so that
		// DisableTelemetry can give back the very same bytes.
		lastEOL := eol
		if n := len(next); n > 0 && next[n-1].eol == "" {
			next[n-1].eol = eol
			lastEOL = ""
		}
		next = append(next, cfgLine{text: blockBegin, eol: eol})
		for _, w := range want {
			next = append(next, cfgLine{text: w, eol: eol})
		}
		next = append(next, cfgLine{text: blockEnd, eol: lastEOL})
	}

	if exists {
		if err := checkWritable(path); err != nil {
			return false, "", err
		}
		now := time.Now
		if opts.Now != nil {
			now = opts.Now
		}
		backupPath, err = writeBackup(path, raw, opts.BackupDir, now())
		if err != nil {
			return false, "", err
		}
	}
	if err := replaceFile(path, joinLines(bom, next)); err != nil {
		return false, backupPath, err
	}
	return true, backupPath, nil
}

// newPassphrase makes a passphrase the game takes: 32 random hex digits.
func newPassphrase() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// DisableTelemetry removes the lines EnableTelemetry added to user.cfg, and only those:
// every SpoolUp block in the file (two copies of a file pasted together have two). It is
// only ever called when the player clicks the button that asks for it, or by
// --undo-game-setup.
func DisableTelemetry(in Install) (changed bool, err error) {
	path := in.userCfgPath()
	_, exists, bom, lines, err := readUserCfg(path)
	if err != nil || !exists {
		return false, err
	}
	for {
		begin, end, err := findBlock(lines)
		if err != nil {
			// Nothing is written: SpoolUp can't tell its lines from the player's.
			return false, err
		}
		if begin < 0 {
			break
		}
		next := append(append([]cfgLine(nil), lines[:begin]...), lines[end+1:]...)
		// EnableTelemetry ended the player's last line to append after it; undo that.
		if end == len(lines)-1 && lines[end].eol == "" && begin > 0 {
			next[begin-1].eol = ""
		}
		lines, changed = next, true
	}
	if !changed {
		return false, nil
	}
	if err := checkWritable(path); err != nil {
		return false, err
	}
	if err := replaceFile(path, joinLines(bom, lines)); err != nil {
		return false, err
	}
	return true, nil
}

// checkWritable opens the file for writing without changing it, so a read-only user.cfg is
// refused before a backup is made.
func checkWritable(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("scfiles: can't change %s: %w", filepath.Base(path), err)
	}
	return f.Close()
}

func writeBackup(path string, raw []byte, dir string, at time.Time) (string, error) {
	if dir == "" {
		dir = filepath.Dir(path)
	}
	base := filepath.Base(path) + ".spoolup-" + at.Format("20060102-150405")
	for i := 1; ; i++ {
		name := base + ".bak"
		if i > 1 {
			name = fmt.Sprintf("%s-%d.bak", base, i)
		}
		p := filepath.Join(dir, name)
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) && i < 100 {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("scfiles: backup of %s: %w", filepath.Base(path), err)
		}
		_, werr := f.Write(raw)
		serr := f.Sync()
		cerr := f.Close()
		if err := errors.Join(werr, serr, cerr); err != nil {
			os.Remove(p)
			return "", fmt.Errorf("scfiles: backup of %s: %w", filepath.Base(path), err)
		}
		return p, nil
	}
}

// replaceFile writes data to a temporary file beside path and renames it over path, so the
// game never finds a half-written user.cfg.
func replaceFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".spoolup-*.tmp")
	if err != nil {
		return fmt.Errorf("scfiles: writing %s: %w", filepath.Base(path), err)
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	serr := tmp.Sync()
	cerr := tmp.Close()
	if err := errors.Join(werr, serr, cerr); err != nil {
		os.Remove(name)
		return fmt.Errorf("scfiles: writing %s: %w", filepath.Base(path), err)
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return fmt.Errorf("scfiles: writing %s: %w", filepath.Base(path), err)
	}
	return nil
}
