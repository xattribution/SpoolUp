package qr

import (
	"html"
	"strconv"
	"strings"
)

// SVGOptions shape an SVG drawing of a code. The zero value is black on white
// with the standard four-module quiet zone, scaling to its container.
type SVGOptions struct {
	// Quiet is the light border in modules: 0 means the standard 4, a negative
	// value means none (for a page that draws its own margin).
	Quiet int
	// Dark and Light are CSS colors; empty means "#000" and "#fff". Light
	// "none" leaves the background transparent.
	Dark, Light string
	// Width sets the width and height attributes ("240", "12em"); empty leaves
	// them out so the drawing fills its box through the viewBox.
	Width string
}

// SVG draws the code as one path of horizontal runs on whole-module
// coordinates, so it stays crisp at any size and is small enough to inline.
func (c *Code) SVG(o SVGOptions) string {
	quiet := o.Quiet
	if quiet == 0 {
		quiet = 4
	} else if quiet < 0 {
		quiet = 0
	}
	dark, light := o.Dark, o.Light
	if dark == "" {
		dark = "#000"
	}
	if light == "" {
		light = "#fff"
	}
	n := strconv.Itoa(c.Size + 2*quiet)

	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ` + n + " " + n + `"`)
	if o.Width != "" {
		w := html.EscapeString(o.Width)
		b.WriteString(` width="` + w + `" height="` + w + `"`)
	}
	b.WriteString(` shape-rendering="crispEdges">`)
	if light != "none" {
		b.WriteString(`<rect width="` + n + `" height="` + n + `" fill="` + html.EscapeString(light) + `"/>`)
	}
	b.WriteString(`<path fill="` + html.EscapeString(dark) + `" d="`)
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; {
			if !c.At(x, y) {
				x++
				continue
			}
			start := x
			for x < c.Size && c.At(x, y) {
				x++
			}
			b.WriteString("M" + strconv.Itoa(start+quiet) + " " + strconv.Itoa(y+quiet) +
				"h" + strconv.Itoa(x-start) + "v1h-" + strconv.Itoa(x-start) + "z")
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}

// Terminal draws the code with half-block characters, two module rows per
// line, light modules as blocks so it reads dark-on-light in a dark console.
// quiet is the border in modules (qr.js used 2).
func (c *Code) Terminal(quiet int) string {
	size := c.Size + 2*quiet
	light := func(x, y int) bool { return !c.At(x-quiet, y-quiet) }
	var b strings.Builder
	for y := 0; y < size; y += 2 {
		if y > 0 {
			b.WriteByte('\n')
		}
		for x := 0; x < size; x++ {
			top := light(x, y)
			bottom := y+1 < size && light(x, y+1)
			switch {
			case top && bottom:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bottom:
				b.WriteString("▄")
			default:
				b.WriteByte(' ')
			}
		}
	}
	return b.String()
}
