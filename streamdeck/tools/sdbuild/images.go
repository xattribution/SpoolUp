package main

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"spoolup/internal/sdplugin/render"
	"spoolup/streamdeck/tools/internal/edge"
)

// picture is one PNG the manifest names: drawn as SVG at w×h, written to
// path (relative to the bundle, with .png).
type picture struct {
	path string
	w, h int
	svg  string
}

// The plugin's mark: the three rising bars of the deck's rail, in cyan.
func markSVG(size int, tile bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 64 64">`, size, size)
	color := "#ffffff"
	if tile {
		b.WriteString(`<defs><linearGradient id="t" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#13223a"/><stop offset="1" stop-color="#04070d"/></linearGradient>` +
			`<radialGradient id="g"><stop offset="0" stop-color="#38e1ff" stop-opacity=".35"/><stop offset="1" stop-color="#38e1ff" stop-opacity="0"/></radialGradient></defs>` +
			`<rect x="2" y="2" width="60" height="60" rx="14" fill="url(#t)"/><rect x="2.5" y="2.5" width="59" height="59" rx="13.5" fill="none" stroke="#24395a"/>` +
			`<circle cx="32" cy="34" r="24" fill="url(#g)"/>`)
		color = "#38e1ff"
	}
	// bars 45 %, 100 %, 70 % tall, like the deck's rail mark
	for i, h := range []float64{16, 34, 24} {
		x := 17.5 + float64(i)*11
		fmt.Fprintf(&b, `<rect x="%g" y="%g" width="7" height="%g" rx="3.5" fill="%s"/>`, x, 49-h, h, color)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// monoSVG is an icon in white on transparent, for the action list.
func monoSVG(icons render.Icons, name string, size int) string {
	inner := strings.ReplaceAll(icons[name], "currentColor", "#ffffff")
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 48 48" fill="none" stroke="#ffffff" stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round">%s</svg>`, size, size, inner)
}

// dialSVG is a dial's picture at 144: the app shows it in a circle under the
// touch strip, so it is the icon alone, centered well inside that circle (a
// key's label at the bottom would be cut off).
func dialSVG(icons render.Icons, name string) string {
	inner := strings.ReplaceAll(icons[name], "currentColor", "#ffffff")
	return `<svg xmlns="http://www.w3.org/2000/svg" width="144" height="144" viewBox="0 0 144 144">` +
		`<defs><radialGradient id="d" cx=".5" cy=".42" r=".6"><stop offset="0" stop-color="#13223a"/><stop offset="1" stop-color="#04070d"/></radialGradient></defs>` +
		`<rect width="144" height="144" fill="url(#d)"/>` +
		`<g transform="translate(42 42) scale(1.25)" fill="none" stroke="#ffffff" stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round">` +
		inner + `</g></svg>`
}

// sized rewrites an SVG's width and height (the viewBox keeps the drawing).
func sized(svg string, w, h int) string {
	i := strings.Index(svg, `width="`)
	j := strings.Index(svg, `viewBox=`)
	if i < 0 || j < i {
		return svg
	}
	return svg[:i] + fmt.Sprintf(`width="%d" height="%d" `, w, h) + svg[j:]
}

// actionPictures are the manifest's per-action images: a mono icon for the
// action list and the key or dial as it looks before the plugin draws it.
type actionArt struct {
	dir  string
	icon string
	key  string // SVG at 144
}

func pictures(icons render.Icons, art []actionArt) []picture {
	var out []picture
	for _, s := range []int{1, 2} {
		suffix := ""
		if s == 2 {
			suffix = "@2x"
		}
		out = append(out,
			picture{"imgs/plugin/icon" + suffix, 256 * s, 256 * s, markSVG(256*s, true)},
			picture{"imgs/plugin/category" + suffix, 28 * s, 28 * s, markSVG(28*s, false)},
		)
		for _, a := range art {
			out = append(out,
				picture{"imgs/actions/" + a.dir + "/icon" + suffix, 20 * s, 20 * s, monoSVG(icons, a.icon, 20*s)},
				picture{"imgs/actions/" + a.dir + "/key" + suffix, 72 * s, 72 * s, sized(a.key, 72*s, 72*s)},
			)
		}
	}
	return out
}

// renderPictures draws every picture on one transparent page with headless
// Edge, then cuts them out, so one browser start makes them all.
func renderPictures(browser, bundle, work string, pics []picture) error {
	const width = 1600
	x, y, rowH := 0, 0, 0
	type place struct{ x, y int }
	at := make([]place, len(pics))
	var b strings.Builder
	b.WriteString(`<!doctype html><meta charset="utf-8"><style>html,body{margin:0;background:transparent}img{position:absolute;display:block}</style>`)
	for i, p := range pics {
		if x+p.w > width {
			x, y, rowH = 0, y+rowH+2, 0
		}
		at[i] = place{x, y}
		fmt.Fprintf(&b, `<img src="%s" style="left:%dpx;top:%dpx;width:%dpx;height:%dpx">`, render.DataURL(p.svg), x, y, p.w, p.h)
		x += p.w + 2
		rowH = max(rowH, p.h)
	}
	height := y + rowH + 2
	htmlPath := filepath.Join(work, "pictures.html")
	if err := os.WriteFile(htmlPath, []byte(b.String()), 0o644); err != nil {
		return err
	}
	sheet := filepath.Join(work, "pictures.png")
	if err := edge.Shoot(browser, htmlPath, sheet, width, height, true); err != nil {
		return err
	}
	f, err := os.Open(sheet)
	if err != nil {
		return err
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		return err
	}
	for i, p := range pics {
		dst := image.NewNRGBA(image.Rect(0, 0, p.w, p.h))
		draw.Draw(dst, dst.Bounds(), img, image.Pt(at[i].x, at[i].y), draw.Src)
		out := filepath.Join(bundle, filepath.FromSlash(p.path)+".png")
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		w, err := os.Create(out)
		if err != nil {
			return err
		}
		err = png.Encode(w, dst)
		w.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
