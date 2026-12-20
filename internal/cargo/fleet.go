package cargo

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// The fleet: the player's ships with their cargo capacity. It comes from a
// file the player exports (Hangar XPLORer, FleetYards), the RSI hangar page
// read in SpoolUp's hangar window, a pasted list, ticks
// in a list of known ships, and the ship they are flying (telemetry). Only
// model, maker and nickname are kept: pledge names, prices, dates and
// insurance are dropped on read and never stored.

// ShipRec is a row of data/cargo/ships.json.
type ShipRec struct {
	Class   string   `json:"class"`
	Name    string   `json:"name"`
	Maker   string   `json:"maker"`
	Cap     int      `json:"cap"`
	Grid    string   `json:"grid"`
	Aliases []string `json:"aliases"`
}

// ShipTable finds ships by any way the game, an export or a player writes them.
type ShipTable struct {
	recs []ShipRec
	keys [][]string // per rec: normalized name, class and aliases
}

// LoadShips reads data/cargo/ships.json.
func LoadShips(raw []byte) (*ShipTable, error) {
	var f struct {
		Ships []ShipRec `json:"ships"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	t := &ShipTable{recs: f.Ships}
	for _, r := range f.Ships {
		k := []string{shipNorm(r.Name)}
		if r.Class != "" {
			k = append(k, shipNorm(r.Class))
		}
		for _, a := range r.Aliases {
			k = append(k, shipNorm(a))
		}
		t.keys = append(t.keys, k)
	}
	return t, nil
}

// Makers' names and the game's class prefixes, dropped before matching.
var makerWords = map[string]bool{
	"aegis": true, "dynamics": true, "anvil": true, "aerospace": true, "aopoa": true, "argo": true, "astronautics": true,
	"banu": true, "cnou": true, "consolidated": true, "outland": true, "crusader": true, "industries": true, "drake": true,
	"interplanetary": true, "esperia": true, "gatac": true, "manufacture": true, "greycat": true, "industrial": true,
	"kruger": true, "intergalactic": true, "misc": true, "musashi": true, "starflight": true, "concern": true, "mirai": true,
	"origin": true, "jumpworks": true, "rsi": true, "roberts": true, "space": true, "tumbril": true, "xian": true,
	"aegs": true, "anvl": true, "crus": true, "drak": true, "orig": true, "gama": true, "tmbl": true, "espr": true,
	"krig": true, "mrai": true, "grin": true, "the": true, "and": true,
}

// shipNorm: lower case words without makers ("Crusader C2 Hercules
// Starlifter" → "c2 hercules starlifter"; "DRAK_Cutlass_Black" → "cutlass black").
func shipNorm(s string) string {
	s = strings.ReplaceAll(s, "_", " ")
	var out []string
	for _, w := range strings.Fields(Norm(s)) {
		if !makerWords[w] {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

// dice is the token-set similarity of two normalized names, 0..1.
func dice(a, b string) float64 {
	ta, tb := strings.Fields(a), strings.Fields(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	set := map[string]bool{}
	for _, w := range ta {
		set[w] = true
	}
	common := 0
	seen := map[string]bool{}
	for _, w := range tb {
		if set[w] && !seen[w] {
			common++
			seen[w] = true
		}
	}
	return 2 * float64(common) / float64(len(ta)+len(tb))
}

// Match finds the ship a name means: exact on name, class or alias, else the
// best token match of at least 0.85. nil when nothing is close.
func (t *ShipTable) Match(name string) (*ShipRec, float64) {
	if t == nil {
		return nil, 0
	}
	n := shipNorm(name)
	if n == "" {
		return nil, 0
	}
	for i, ks := range t.keys {
		for _, k := range ks {
			if k == n {
				return &t.recs[i], 1
			}
		}
	}
	best, bs := -1, 0.0
	for i, ks := range t.keys {
		for _, k := range ks {
			if s := dice(k, n); s > bs {
				best, bs = i, s
			}
		}
	}
	if best >= 0 && bs >= 0.85 {
		return &t.recs[best], bs
	}
	return nil, bs
}

// Ships lists the table (for the tick list).
func (t *ShipTable) Ships() []ShipRec {
	if t == nil {
		return nil
	}
	return append([]ShipRec(nil), t.recs...)
}

// FleetRow is one ship read from an import.
type FleetRow struct {
	Name     string  `json:"name"`     // as the file wrote it
	Maker    string  `json:"maker"`    //
	Nickname string  `json:"nickname"` //
	Class    string  `json:"class"`    // from the table (or the file when it carries the game's class)
	Model    string  `json:"model"`    // the table's name, "" unmatched
	Cap      int     `json:"cap"`      // from the table, EST
	Score    float64 `json:"score"`    // match quality, 1 exact
}

// FleetImport is what a file held.
type FleetImport struct {
	Format  string     `json:"format"`
	Rows    []FleetRow `json:"rows"`
	Skipped int        `json:"skipped"` // non-ship items (paints, gear, wishlist)
	Dropped []string   `json:"dropped"` // fields read past and not kept
}

const maxFleetRows = 2000

// pledge and other fields dropped on read (named in the report so the
// player sees they were left out).
var droppedFields = map[string]bool{
	"lti": true, "warbond": true, "pledge_id": true, "pledge_name": true, "pledge_date": true, "pledge_cost": true,
	"ship_code": false, "boughtVia": true, "bought_via": true, "shipSerial": true, "ship_serial": true, "saleNotify": true,
	"sale_notify": true, "public": true, "flagship": true, "groups": true, "paintSlugs": true, "paint_slugs": true,
	"purchased": true, "upgrades": true, "modules": true, "nameVisible": true, "name_visible": true,
}

// ParseFleet reads an export. format: auto, xplorer-json, xplorer-csv,
// fleetyards, rsi (the hangar window's read), paste.
func ParseFleet(format string, data []byte, t *ShipTable) (*FleetImport, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	trim := bytes.TrimSpace(data)
	if format == "" || format == "auto" {
		format = detectFleet(trim)
	}
	out := &FleetImport{Format: format, Rows: []FleetRow{}, Dropped: []string{}}
	dropped := map[string]bool{}
	add := func(name, maker, nick, class string) {
		if len(out.Rows) >= maxFleetRows || strings.TrimSpace(name) == "" {
			return
		}
		r := FleetRow{Name: strings.TrimSpace(name), Maker: strings.TrimSpace(maker), Nickname: strings.TrimSpace(nick), Class: class}
		rec, score := t.Match(r.Maker + " " + r.Name)
		if rec == nil {
			rec, score = t.Match(r.Name)
		}
		if rec == nil && class != "" {
			rec, score = t.Match(class)
		}
		r.Score = score
		if rec != nil {
			r.Model, r.Cap = rec.Name, rec.Cap
			if r.Class == "" {
				r.Class = rec.Class
			}
			if r.Maker == "" {
				r.Maker = rec.Maker
			}
			// XPLORer's ship_name is the model's export name when the player
			// gave no nickname: a "nickname" that names the same ship isn't one.
			if same, _ := t.Match(r.Nickname); same == rec || Norm(r.Nickname) == Norm(r.Name) {
				r.Nickname = ""
			}
		}
		out.Rows = append(out.Rows, r)
	}
	switch format {
	case "xplorer-json", "fleetyards":
		var list []map[string]any
		if err := json.Unmarshal(trim, &list); err != nil {
			return nil, fmt.Errorf("not a JSON list of ships: %w", err)
		}
		str := func(m map[string]any, keys ...string) string {
			for _, k := range keys {
				if s, ok := m[k].(string); ok && s != "" {
					return s
				}
			}
			return ""
		}
		for _, m := range list {
			for k := range m {
				if droppedFields[k] {
					dropped[k] = true
				}
			}
			if et := str(m, "entity_type"); et != "" && et != "ship" {
				out.Skipped++
				continue
			}
			if w, ok := m["wanted"].(bool); ok && w {
				out.Skipped++ // a FleetYards wishlist entry, not a ship they have
				continue
			}
			if format == "xplorer-json" {
				// ship_name is the nickname when the player gave one, else the model
				add(str(m, "name"), str(m, "manufacturer_name"), str(m, "ship_name"), "")
			} else {
				add(str(m, "name"), str(m, "manufacturerName", "manufacturer_name"), str(m, "shipName", "ship_name", "customName"),
					str(m, "shipCode", "ship_code"))
			}
		}
	case "xplorer-csv":
		r := csv.NewReader(bytes.NewReader(trim))
		r.FieldsPerRecord = -1
		r.TrimLeadingSpace = true
		recs, err := r.ReadAll()
		if err != nil {
			return nil, fmt.Errorf("not a CSV list: %w", err)
		}
		if len(recs) == 0 {
			return out, nil
		}
		col := map[string]int{}
		for i, h := range recs[0] {
			col[strings.ToLower(strings.TrimSpace(h))] = i
			if h := strings.ToLower(strings.TrimSpace(h)); h != "manufacturer" && h != "ship" {
				dropped[h] = true
			}
		}
		mi, ok1 := col["manufacturer"]
		si, ok2 := col["ship"]
		if !ok1 || !ok2 {
			return nil, errors.New("the CSV has no Manufacturer and Ship columns")
		}
		for _, rec := range recs[1:] {
			if si >= len(rec) || mi >= len(rec) {
				continue
			}
			// The CSV's Ship is the nickname when there is one: an unmatched
			// name stays as written for the player to pick the model.
			add(rec[si], rec[mi], "", "")
		}
	case "rsi":
		// What the hangar window's page script read (internal/hangar/read.js):
		// model, maker and the player's own name for each ship, nothing else.
		var page struct {
			Ships []struct {
				Name   string `json:"name"`
				Maker  string `json:"maker"`
				Custom string `json:"custom"`
			} `json:"ships"`
		}
		if err := json.Unmarshal(trim, &page); err != nil {
			return nil, fmt.Errorf("not a hangar read: %w", err)
		}
		for _, s := range page.Ships {
			add(s.Name, s.Maker, s.Custom, "")
		}
	case "paste":
		for _, line := range strings.Split(string(trim), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			name, nick := line, ""
			if i := strings.IndexAny(line, `"“`); i >= 0 {
				name = strings.TrimSpace(line[:i])
				nick = strings.Trim(strings.TrimSpace(line[i:]), `"“”`)
			}
			add(name, "", nick, "")
		}
	default:
		return nil, fmt.Errorf("unknown fleet format %q", format)
	}
	for k := range dropped {
		out.Dropped = append(out.Dropped, k)
	}
	sort.Strings(out.Dropped)
	return out, nil
}

func detectFleet(b []byte) string {
	if len(b) > 0 && b[0] == '{' && bytes.Contains(b[:min(len(b), 4096)], []byte(`"ships"`)) {
		return "rsi"
	}
	if len(b) > 0 && b[0] == '[' {
		s := string(b[:min(len(b), 4096)])
		if strings.Contains(s, `"manufacturer_code"`) || strings.Contains(s, `"entity_type"`) || strings.Contains(s, `"pledge_id"`) {
			return "xplorer-json"
		}
		return "fleetyards"
	}
	first := string(b)
	if i := strings.IndexByte(first, '\n'); i >= 0 {
		first = first[:i]
	}
	if strings.Contains(strings.ToLower(first), "manufacturer") && strings.Contains(first, ",") {
		return "xplorer-csv"
	}
	return "paste"
}
