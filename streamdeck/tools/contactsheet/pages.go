package main

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"

	"spoolup/internal/sdplugin"
	"spoolup/internal/sdplugin/render"
	"spoolup/streamdeck/tools/internal/edge"
	"spoolup/streamdeck/tools/internal/pagedefs"
)

// keyPx is how large each model's keys are drawn: their real size in pixels
// (+ XL 112, XL 96, the 15-key 72), so a page picture is judged as the deck
// shows it.
var keyPx = map[string]int{"plusxl": 112, "xl": 96, "sd": 72}

// pagePictures draws every page of the + XL, XL and 15-key profiles as the
// deck shows them, with the + XL's touch strip and dials, into out:
// page-<model>-<page>.png, plus all of a model's pages on one sheet.
func pagePictures(browser, data, out string) ([]string, error) {
	defs, err := pagedefs.Load(filepath.Join("streamdeck", "profiles.json"))
	if err != nil {
		return nil, err
	}
	// a pilot in flight with the gear down, a mining laser fitted, a jump ready
	s := sdplugin.NewSampler(data, map[string]any{
		"ship.q": map[string]any{"state": "align", "spool": 1.0, "cal": 1.0, "dest": "Baijini Point"},
	})
	var shots []string
	for _, mid := range []string{"plusxl", "xl", "sd"} {
		m := defs.Models[mid]
		px := keyPx[mid]
		var all strings.Builder
		for pi, pg := range defs.Pages {
			body, w, h, err := device(s, defs, mid, pi, px)
			if err != nil {
				return nil, err
			}
			title := fmt.Sprintf("%s · %s", m.Name, strings.ToUpper(pg.Station))
			page := pageHTML(title, body, w)
			all.WriteString(`<div class="dev"><h2>` + html.EscapeString(title) + `</h2>` + body + `</div>`)
			name := fmt.Sprintf("page-%s-%s", mid, pg.Station)
			hp := filepath.Join(out, name+".html")
			if err := os.WriteFile(hp, []byte(page), 0o644); err != nil {
				return nil, err
			}
			png := filepath.Join(out, name+".png")
			if err := edge.Shoot(browser, hp, png, w+64, h+84, false); err != nil {
				return nil, err
			}
			shots = append(shots, png)
		}
		_, w, h, _ := device(s, defs, mid, 0, px)
		hp := filepath.Join(out, "pages-"+mid+".html")
		if err := os.WriteFile(hp, []byte(pageHTML(m.Name, all.String(), w)), 0o644); err != nil {
			return nil, err
		}
		png := filepath.Join(out, "pages-"+mid+".png")
		if err := edge.Shoot(browser, hp, png, w+64, (h+60)*len(defs.Pages)+40, false); err != nil {
			return nil, err
		}
		shots = append(shots, png)
	}
	return shots, nil
}

func pageHTML(title, body string, w int) string {
	return `<!doctype html><meta charset="utf-8"><title>` + html.EscapeString(title) + `</title><style>
body{margin:0;background:#101215;font:600 13px "Segoe UI",sans-serif;color:#8d97a6}
.wrap{padding:16px 32px}
h2{margin:6px 0 10px;font-size:13px;letter-spacing:.14em;text-transform:uppercase;color:#9aa6b8}
.dev{margin-bottom:20px}
.body{background:linear-gradient(170deg,#202429,#0b0c0e 70%);border-radius:22px;padding:18px;width:max-content;
 box-shadow:inset 0 1px 0 #3a4048,inset 0 0 0 1px #2a2f36,0 8px 24px rgba(0,0,0,.6)}
.grid{display:grid;gap:var(--g)}
.k{width:var(--px);height:var(--px);border-radius:calc(var(--px)*.14);overflow:hidden;background:#000;
 box-shadow:0 0 0 1px #000,inset 0 0 0 1px #15181c}
.k img{display:block;width:100%;height:100%}
.strip{margin-top:var(--g);display:flex;background:#000;border-radius:8px;overflow:hidden;box-shadow:0 0 0 1px #000}
.strip img{display:block}
.knobs{display:flex;justify-content:space-around;margin-top:14px}
.knob{width:calc(var(--px)*.62);height:calc(var(--px)*.62);border-radius:50%;
 background:radial-gradient(circle at 40% 35%,#3a3f46,#15171a 70%);box-shadow:0 0 0 2px #050607,0 4px 8px rgba(0,0,0,.7)}
</style><div class="wrap" style="width:` + fmt.Sprint(w) + `px"><h2>` + html.EscapeString(title) + `</h2>` + body + `</div>`
}

// device is one page on its deck: the keys (black where a key is empty),
// and for a deck with dials its touch strip and knobs. It returns the HTML
// and the picture's size.
func device(s *sdplugin.Sampler, defs *pagedefs.Defs, mid string, pi, px int) (string, int, int, error) {
	m := defs.Models[mid]
	g := px * 22 / 100
	cells, _, err := defs.Keys(mid, pi)
	if err != nil {
		return "", 0, 0, err
	}
	var b strings.Builder
	gridW := m.Cols*px + (m.Cols-1)*g
	fmt.Fprintf(&b, `<div class="body" style="--px:%dpx;--g:%dpx"><div class="grid" style="grid-template-columns:repeat(%d,%dpx)">`, px, g, m.Cols, px)
	for r := 0; r < m.Rows; r++ {
		for c := 0; c < m.Cols; c++ {
			spec, ok := cells[pagedefs.Cell{Col: c, Row: r}]
			if !ok {
				b.WriteString(`<div class="k"></div>`)
				continue
			}
			svg, err := s.Face(spec, pi)
			if err != nil {
				return "", 0, 0, err
			}
			fmt.Fprintf(&b, `<div class="k" title="%s"><img src="%s"></div>`, html.EscapeString(spec), svg)
		}
	}
	b.WriteString(`</div>`)
	h := m.Rows*px + (m.Rows-1)*g + 36
	dials, err := defs.DialsOf(mid, pi)
	if err != nil {
		return "", 0, 0, err
	}
	if len(dials) > 0 {
		segW := gridW / len(dials)
		segH := segW / 2
		b.WriteString(`<div class="strip">`)
		for _, d := range dials {
			svg, err := s.Strip(d)
			if err != nil {
				return "", 0, 0, err
			}
			fmt.Fprintf(&b, `<img src="%s" width="%d" height="%d" title="%s">`, render.DataURL(svg), segW, segH, html.EscapeString(d))
		}
		b.WriteString(`</div><div class="knobs">`)
		for range dials {
			b.WriteString(`<div class="knob"></div>`)
		}
		b.WriteString(`</div>`)
		h += g + segH + 14 + px*62/100 + 4
	}
	b.WriteString(`</div>`)
	return b.String(), gridW + 36, h, nil
}
