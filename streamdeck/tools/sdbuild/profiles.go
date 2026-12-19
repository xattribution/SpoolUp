package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// pageDefs is streamdeck/profiles.json.
type pageDefs struct {
	Models map[string]struct {
		Name   string   `json:"name"`
		Type   int      `json:"type"`
		Model  string   `json:"model"`
		Cols   int      `json:"cols"`
		Rows   int      `json:"rows"`
		Dials  int      `json:"dials"`
		Bottom []string `json:"bottom"`
	} `json:"models"`
	Dials map[string]map[string][]string `json:"dials"`
	Pages []struct {
		Station string   `json:"station"`
		Keys    []string `json:"keys"`
	} `json:"pages"`
}

// uuidFrom is a stable name-based UUID (version 5 style), so a rebuild
// writes the same profile, page and action ids.
func uuidFrom(name string) string {
	h := sha1.Sum([]byte("spoolup-streamdeck-3:" + name))
	h[6] = (h[6] & 0x0f) | 0x50
	h[8] = (h[8] & 0x3f) | 0x80
	x := hex.EncodeToString(h[:16])
	return x[:8] + "-" + x[8:12] + "-" + x[12:16] + "-" + x[16:20] + "-" + x[20:]
}

// pageDir is the folder name the app gives a page in a version 2.0 profile:
// the page UUID's 128 bits shifted left by 2, as 26 base-32 digits (digits,
// then letters without U), plus "Z". Checked against Elgato's samples.
func pageDir(uuid string) string {
	const alpha = "0123456789ABCDEFGHIJKLMNOPQRSTVW"
	n, _ := new(big.Int).SetString(strings.ReplaceAll(uuid, "-", ""), 16)
	n.Lsh(n, 2)
	out := make([]byte, 26)
	mask := big.NewInt(31)
	for i := 25; i >= 0; i-- {
		d := new(big.Int).And(n, mask)
		out[i] = alpha[d.Int64()]
		n.Rsh(n, 5)
	}
	return string(out) + "Z"
}

func keyState() []any {
	return []any{map[string]any{"FontFamily": "", "FontSize": 9, "FontStyle": "", "FontUnderline": false, "OutlineThickness": 2,
		"ShowTitle": false, "Title": "", "TitleAlignment": "bottom", "TitleColor": "#ffffff"}}
}

// keyAction turns a page definition's "kind:setting" into a profile action.
func keyAction(spec string, page int, id string, names map[string]string, version string) (map[string]any, error) {
	parts := strings.SplitN(spec, ":", 2)
	arg := ""
	if len(parts) == 2 {
		arg = parts[1]
	}
	set := map[string]any{"page": page}
	var kind string
	switch parts[0] {
	case "a":
		kind, set["action"] = "action", arg
	case "g":
		kind, set["field"] = "gauge", arg
	case "l":
		kind, set["lamp"] = "lamp", arg
	case "i":
		kind, set["field"] = "info", arg
	case "s":
		kind, set["station"] = "station", arg
	case "alerts", "shields", "status":
		kind = parts[0]
	case "q":
		kind = "quantum"
	case "d":
		sub := strings.SplitN(arg, ":", 2)
		kind = "dial." + sub[0]
		if len(sub) == 2 {
			n, err := strconv.Atoi(sub[1])
			if err != nil {
				return nil, fmt.Errorf("%s: bad dial choice", spec)
			}
			set["sel"] = n
		}
	default:
		return nil, fmt.Errorf("unknown key %q", spec)
	}
	uuid := "com.spoolup.deck." + kind
	name, ok := names[uuid]
	if !ok {
		return nil, fmt.Errorf("%s: the manifest has no action %s", spec, uuid)
	}
	return map[string]any{
		"ActionID": id, "LinkedTitle": true, "Name": name,
		"Plugin":   map[string]any{"Name": "SpoolUp", "UUID": "com.spoolup.deck", "Version": version},
		"Settings": set, "State": 0, "States": keyState(), "UUID": uuid,
	}, nil
}

type builtProfile struct {
	file     string // profiles/<name>.streamDeckProfile
	name     string
	typ      int
	pages    int
	keys     int
	overflow map[string]int // station → keys that didn't fit
}

// buildProfiles writes one .streamDeckProfile per model into dir/profiles.
// stations is data/stations.json's order, which is the page order the
// plugin's switchToProfile uses.
func buildProfiles(defsPath, dir string, stations []string, catalog map[string]bool, names map[string]string, version string) ([]builtProfile, error) {
	raw, err := os.ReadFile(defsPath)
	if err != nil {
		return nil, err
	}
	var defs pageDefs
	if err := json.Unmarshal(raw, &defs); err != nil {
		return nil, fmt.Errorf("%s: %w", defsPath, err)
	}
	if len(defs.Pages) != len(stations) {
		return nil, fmt.Errorf("profiles.json has %d pages, stations.json %d stations", len(defs.Pages), len(stations))
	}
	for i, p := range defs.Pages {
		if p.Station != stations[i] {
			return nil, fmt.Errorf("profiles.json page %d is %q; stations.json has %q there (the pages must follow the stations)", i, p.Station, stations[i])
		}
		for _, k := range p.Keys {
			if strings.HasPrefix(k, "a:") && !catalog[k[2:]] {
				return nil, fmt.Errorf("page %s: %s is not in the catalog", p.Station, k)
			}
		}
	}
	if len(stations) > 10 {
		return nil, fmt.Errorf("%d stations: a profile has at most 10 pages", len(stations))
	}
	if err := os.MkdirAll(filepath.Join(dir, "profiles"), 0o755); err != nil {
		return nil, err
	}
	var out []builtProfile
	ids := sortedModelIDs(defs)
	for _, mid := range ids {
		m := defs.Models[mid]
		if len(m.Bottom) > m.Cols {
			return nil, fmt.Errorf("%s: the bottom row has %d keys for %d columns", mid, len(m.Bottom), m.Cols)
		}
		bp := builtProfile{file: "profiles/" + m.Name + ".streamDeckProfile", name: m.Name, typ: m.Type, overflow: map[string]int{}}
		profUUID := uuidFrom("profile:" + mid)
		root := strings.ToUpper(profUUID) + ".sdProfile/"
		type pageOut struct {
			uuid string
			json []byte
		}
		var pages []pageOut
		var pageIDs []string
		for pi, pd := range defs.Pages {
			keypad := map[string]any{}
			n := 0
			put := func(col, row int, spec string) error {
				a, err := keyAction(spec, pi, uuidFrom(fmt.Sprintf("action:%s:%d:%d,%d", mid, pi, col, row)), names, version)
				if err != nil {
					return fmt.Errorf("%s page %s: %w", mid, pd.Station, err)
				}
				keypad[strconv.Itoa(col)+","+strconv.Itoa(row)] = a
				n++
				return nil
			}
			for c, spec := range m.Bottom {
				if err := put(c, m.Rows-1, spec); err != nil {
					return nil, err
				}
			}
			// most important nearest the bottom row, left to right, upward
			i := 0
			for r := m.Rows - 2; r >= 0; r-- {
				for c := 0; c < m.Cols && i < len(pd.Keys); c++ {
					if err := put(c, r, pd.Keys[i]); err != nil {
						return nil, err
					}
					i++
				}
			}
			bp.overflow[pd.Station] = len(pd.Keys) - i
			controllers := []any{map[string]any{"Actions": keypad, "Type": "Keypad"}}
			if m.Dials > 0 {
				enc := map[string]any{}
				dials := defs.Dials["default"][mid]
				if d, ok := defs.Dials[pd.Station][mid]; ok {
					dials = d
				}
				if len(dials) != m.Dials {
					return nil, fmt.Errorf("%s page %s: %d dials for %d", mid, pd.Station, len(dials), m.Dials)
				}
				for c, spec := range dials {
					a, err := keyAction(spec, pi, uuidFrom(fmt.Sprintf("dial:%s:%d:%d", mid, pi, c)), names, version)
					if err != nil {
						return nil, fmt.Errorf("%s page %s: %w", mid, pd.Station, err)
					}
					enc[strconv.Itoa(c)+",0"] = a
					n++
				}
				controllers = append(controllers, map[string]any{"Actions": enc, "Type": "Encoder"})
			}
			if m.Type == 9 {
				controllers = append(controllers, map[string]any{"Actions": map[string]any{}, "Type": "Neo"})
			}
			bp.keys += n
			uuid := uuidFrom(fmt.Sprintf("page:%s:%s", mid, pd.Station))
			label := pd.Station
			j, err := json.Marshal(map[string]any{"Controllers": controllers, "Icon": "", "Name": pageName(label)})
			if err != nil {
				return nil, err
			}
			pages = append(pages, pageOut{uuid, j})
			pageIDs = append(pageIDs, uuid)
		}
		// the empty Default page every profile has
		defUUID := uuidFrom("page:" + mid + ":default")
		empty := []any{map[string]any{"Actions": map[string]any{}, "Type": "Keypad"}}
		if m.Dials > 0 {
			empty = append(empty, map[string]any{"Actions": map[string]any{}, "Type": "Encoder"})
		}
		if m.Type == 9 {
			empty = append(empty, map[string]any{"Actions": map[string]any{}, "Type": "Neo"})
		}
		dj, _ := json.Marshal(map[string]any{"Controllers": empty, "Icon": "", "Name": ""})
		pages = append(pages, pageOut{defUUID, dj})

		manifest, _ := json.Marshal(map[string]any{
			"Device":  map[string]any{"Model": m.Model, "UUID": ""},
			"Name":    m.Name,
			"Pages":   map[string]any{"Current": pageIDs[0], "Default": defUUID, "Pages": pageIDs},
			"Version": "2.0",
		})
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		mod := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) // fixed, so the build is reproducible
		add := func(name string, data []byte) error {
			h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: mod}
			if data == nil {
				h.Method = zip.Store
			}
			w, err := zw.CreateHeader(h)
			if err != nil {
				return err
			}
			_, err = w.Write(data)
			return err
		}
		_ = add(root, nil)
		_ = add(root+"manifest.json", manifest)
		_ = add(root+"Images/", nil)
		_ = add(root+"Profiles/", nil)
		sort.Slice(pages, func(a, b int) bool { return pageDir(pages[a].uuid) < pageDir(pages[b].uuid) })
		for _, p := range pages {
			base := root + "Profiles/" + pageDir(p.uuid) + "/"
			_ = add(base, nil)
			_ = add(base+"Images/", nil)
			if err := add(base+"manifest.json", p.json); err != nil {
				return nil, err
			}
		}
		if err := zw.Close(); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(bp.file)), buf.Bytes(), 0o644); err != nil {
			return nil, err
		}
		bp.pages = len(pageIDs)
		out = append(out, bp)
	}
	return out, nil
}

func sortedModelIDs(d pageDefs) []string {
	var ids []string
	for k := range d.Models {
		ids = append(ids, k)
	}
	sort.Strings(ids)
	return ids
}

func pageName(station string) string {
	switch station {
	case "nav":
		return "Nav"
	case "foot":
		return "On Foot"
	case "scanning":
		return "Scan"
	}
	return strings.ToUpper(station[:1]) + station[1:]
}
