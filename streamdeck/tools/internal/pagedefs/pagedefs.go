// Package pagedefs reads streamdeck/profiles.json and lays out each model's
// pages: which key goes where, and which dials. The profile builder and the
// contact sheet both use it, so the pictures show the profiles as built.
package pagedefs

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

// Model is one Stream Deck model's profile.
type Model struct {
	Name   string   `json:"name"`
	Type   int      `json:"type"`
	Model  string   `json:"model"`
	Cols   int      `json:"cols"`
	Rows   int      `json:"rows"`
	Dials  int      `json:"dials"`
	Layout string   `json:"layout"` // drawn key for key from Layouts and each page's grid
	Bottom []string `json:"bottom"` // otherwise: this bottom row, and the page's keys filled above it
}

// Page is one page's keys.
type Page struct {
	Station string                `json:"station"`
	Grids   map[string][][]string `json:"grids"`
	Keys    []string              `json:"keys"`
}

// Defs is profiles.json.
type Defs struct {
	Models  map[string]Model `json:"models"`
	Layouts map[string]struct {
		Frame [][]string `json:"frame"`
	} `json:"layouts"`
	Dials map[string]map[string][]string `json:"dials"`
	Pages []Page                         `json:"pages"`
}

// Load reads profiles.json.
func Load(path string) (*Defs, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var d Defs
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &d, nil
}

// ModelIDs are the models in a stable order.
func (d *Defs) ModelIDs() []string {
	var ids []string
	for k := range d.Models {
		ids = append(ids, k)
	}
	sort.Strings(ids)
	return ids
}

// Cell is one key's place.
type Cell struct{ Col, Row int }

// Keys lays out page pi of model mid: each place and its key. Overflow is
// how many of a filled page's keys didn't fit.
func (d *Defs) Keys(mid string, pi int) (keys map[Cell]string, overflow int, err error) {
	m, ok := d.Models[mid]
	if !ok {
		return nil, 0, fmt.Errorf("no model %s", mid)
	}
	pg := d.Pages[pi]
	keys = map[Cell]string{}
	if m.Layout != "" {
		l, ok := d.Layouts[m.Layout]
		if !ok {
			return nil, 0, fmt.Errorf("%s: no layout %s", mid, m.Layout)
		}
		grid, ok := pg.Grids[m.Layout]
		if !ok {
			return nil, 0, fmt.Errorf("%s page %s: no %s grid", mid, pg.Station, m.Layout)
		}
		if len(l.Frame) != m.Rows || len(grid) != m.Rows {
			return nil, 0, fmt.Errorf("%s page %s: the frame and the grid need %d rows", mid, pg.Station, m.Rows)
		}
		for r := 0; r < m.Rows; r++ {
			if len(l.Frame[r]) != m.Cols || len(grid[r]) != m.Cols {
				return nil, 0, fmt.Errorf("%s page %s row %d: the frame and the grid need %d keys", mid, pg.Station, r, m.Cols)
			}
			for c := 0; c < m.Cols; c++ {
				f, g := l.Frame[r][c], grid[r][c]
				switch {
				case f != "" && g != "":
					return nil, 0, fmt.Errorf("%s page %s: %s at %d,%d is the frame's place (%s)", mid, pg.Station, g, c, r, f)
				case f != "":
					keys[Cell{c, r}] = f
				case g != "":
					keys[Cell{c, r}] = g
				}
			}
		}
		return keys, 0, nil
	}
	if len(m.Bottom) > m.Cols {
		return nil, 0, fmt.Errorf("%s: the bottom row has %d keys for %d columns", mid, len(m.Bottom), m.Cols)
	}
	for c, spec := range m.Bottom {
		keys[Cell{c, m.Rows - 1}] = spec
	}
	// most important nearest the bottom row, left to right, upward
	i := 0
	for r := m.Rows - 2; r >= 0; r-- {
		for c := 0; c < m.Cols && i < len(pg.Keys); c++ {
			keys[Cell{c, r}] = pg.Keys[i]
			i++
		}
	}
	return keys, len(pg.Keys) - i, nil
}

// DialsOf are page pi's dials on model mid, left to right (none without dials).
func (d *Defs) DialsOf(mid string, pi int) ([]string, error) {
	m := d.Models[mid]
	if m.Dials == 0 {
		return nil, nil
	}
	dials := d.Dials["default"][mid]
	if x, ok := d.Dials[d.Pages[pi].Station][mid]; ok {
		dials = x
	}
	if len(dials) != m.Dials {
		return nil, fmt.Errorf("%s page %s: %d dials for %d", mid, d.Pages[pi].Station, len(dials), m.Dials)
	}
	return dials, nil
}
