package render

import (
	"encoding/json"
	"strings"
)

// Icons are data/icons.json: a name and its SVG inner markup on a 48×48 grid,
// drawn with currentColor strokes.
type Icons map[string]string

// ParseIcons reads data/icons.json.
func ParseIcons(raw []byte) (Icons, error) {
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return Icons(m), nil
}

// iconStroke is the line weight on the 48 grid; the deck draws 3 on a
// tablet, a key a little lighter because the icon is shown smaller.
const iconStroke = 2.6

// icon draws a named icon with its 48 grid scaled into a size×size box at
// x, y. currentColor is replaced by the color itself: not every SVG renderer
// a Stream Deck app has used resolves currentColor.
func (w *b) icon(icons Icons, name string, x, y, size float64, color string, opacity float64) {
	inner, ok := icons[name]
	if !ok {
		inner = icons["default"]
	}
	if inner == "" {
		return
	}
	s := size / 48
	w.WriteString(`<g transform="translate(`)
	w.WriteString(num(x))
	w.WriteString(" ")
	w.WriteString(num(y))
	w.WriteString(") scale(")
	w.WriteString(num(s))
	w.WriteString(`)" fill="none"`)
	w.attrs("stroke", color, "stroke-width", num(iconStroke), "stroke-linecap", "round", "stroke-linejoin", "round")
	if opacity > 0 && opacity < 1 {
		w.attrs("opacity", num(opacity))
	}
	w.WriteString(">")
	w.WriteString(strings.ReplaceAll(inner, "currentColor", color))
	w.WriteString("</g>")
}
