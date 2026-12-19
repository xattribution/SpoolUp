// Command contactsheet draws every SpoolUp Stream Deck key type in every
// state, at the sizes real decks show them (72 px on a Stream Deck MK.2, 144
// px as the app's own preview), on a dark bezel grid, and screenshots the
// page with headless Edge so the design can be judged as a picture.
//
//	go run ./streamdeck/tools/contactsheet [-out dist/streamdeck/contact] [-edge PATH]
//
// The faces come from the plugin's own state-to-face mapping (sdplugin.Sample),
// so the sheet shows what the plugin really paints.
package main

import (
	"flag"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"

	"spoolup/internal/sdplugin"
	"spoolup/internal/sdplugin/render"
	"spoolup/streamdeck/tools/internal/edge"
)

func main() {
	out := flag.String("out", filepath.Join("dist", "streamdeck", "contact"), "output folder")
	browser := flag.String("edge", "", "Edge or Chrome (default: find Edge)")
	data := flag.String("data", "data", "the repository's data folder")
	flag.Parse()

	icons, err := sdplugin.LoadIcons(*data)
	check(err)
	check(os.MkdirAll(*out, 0o755))
	groups := sdplugin.Samples(*data)

	for _, px := range []int{72, 144} {
		page := sheet(icons, groups, px)
		htmlPath := filepath.Join(*out, fmt.Sprintf("sheet-%d.html", px))
		check(os.WriteFile(htmlPath, []byte(page), 0o644))
		png := filepath.Join(*out, fmt.Sprintf("sheet-%d.png", px))
		w, h := size(groups, px)
		if err := edge.Shoot(*browser, htmlPath, png, w, h, false); err != nil {
			fmt.Fprintln(os.Stderr, "screenshot:", err)
			os.Exit(1)
		}
		abs, _ := filepath.Abs(png)
		fmt.Println(abs)
	}
	shots, err := pagePictures(*browser, *data, *out)
	check(err)
	for _, p := range shots {
		abs, _ := filepath.Abs(p)
		fmt.Println(abs)
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

const perRow = 8

func gap(px int) int { return px * 22 / 100 }

func rowsOf(g sdplugin.SampleGroup) int {
	return (len(g.Keys) + perRow - 1) / perRow
}

func size(groups []sdplugin.SampleGroup, px int) (int, int) {
	g := gap(px)
	w := 48 + perRow*px + (perRow-1)*g + 48
	if sw := 4*px*200/144 + 3*g + 96; sw > w {
		w = sw
	}
	h := 24
	for _, gr := range groups {
		h += 34 + rowsOf(gr)*(px+g) + 18
		if len(gr.Strips) > 0 {
			sh := px * 100 / 144
			h += (len(gr.Strips)+3)/4*(sh+g) + 10
		}
	}
	return w, h + 64 + 3*gap(px)
}

func sheet(icons render.Icons, groups []sdplugin.SampleGroup, px int) string {
	g := gap(px)
	r := px * 12 / 100
	var s strings.Builder
	s.WriteString(`<!doctype html><meta charset="utf-8"><style>
body{margin:0;background:#141619;font:600 13px "Segoe UI",sans-serif;color:#8d97a6}
.wrap{padding:24px 48px}
h2{margin:14px 0 10px;font-size:13px;letter-spacing:.14em;text-transform:uppercase;color:#9aa6b8}
.grid{display:grid;grid-template-columns:repeat(` + fmt.Sprint(perRow) + `,` + fmt.Sprint(px) + `px);gap:` + fmt.Sprint(g) + `px;
 padding:` + fmt.Sprint(g) + `px;background:linear-gradient(170deg,#1c2026,#0b0d10 60%);border-radius:` + fmt.Sprint(px/3) + `px;width:max-content;
 box-shadow:inset 0 1px 0 #3a4048,inset 0 0 0 1px #272c33}
.k{position:relative;width:` + fmt.Sprint(px) + `px;height:` + fmt.Sprint(px) + `px}
.k img{display:block;width:100%;height:100%;border-radius:` + fmt.Sprint(r) + `px;box-shadow:0 0 0 1px #000,0 3px 6px rgba(0,0,0,.7)}
.t{position:absolute;left:0;right:0;top:100%;margin-top:2px;font-size:9px;text-align:center;color:#5d6673;white-space:nowrap;overflow:hidden}
.strips{display:grid;grid-template-columns:repeat(4,` + fmt.Sprint(px*200/144) + `px);gap:0;margin-top:` + fmt.Sprint(g) + `px;
 padding:` + fmt.Sprint(g/2) + `px;background:#050607;border-radius:` + fmt.Sprint(r) + `px;width:max-content;box-shadow:0 0 0 2px #000}
.strips img{display:block;width:` + fmt.Sprint(px*200/144) + `px;height:` + fmt.Sprint(px*100/144) + `px}
</style><div class="wrap">`)
	for _, gr := range groups {
		s.WriteString("<h2>" + html.EscapeString(gr.Title) + "</h2>")
		if len(gr.Keys) > 0 {
			s.WriteString(`<div class="grid">`)
			for _, k := range gr.Keys {
				svg := render.Render(icons, k.Face)
				s.WriteString(`<div class="k"><img src="` + render.DataURL(svg) + `">`)
				if px >= 144 {
					s.WriteString(`<div class="t">` + html.EscapeString(k.Name) + `</div>`)
				}
				s.WriteString(`</div>`)
			}
			s.WriteString(`</div>`)
		}
		if len(gr.Strips) > 0 {
			s.WriteString(`<div class="strips">`)
			for _, st := range gr.Strips {
				s.WriteString(`<img src="` + render.DataURL(render.RenderStrip(icons, st.Strip)) + `" title="` + html.EscapeString(st.Name) + `">`)
			}
			s.WriteString(`</div>`)
		}
	}
	s.WriteString(`</div>`)
	return s.String()
}
