package cargo

import (
	"encoding/json"
	"strings"
	"unicode"

	"spoolup/internal/store"
)

// Places: a contract names its stops by display name ("Baijini Point");
// telemetry names where the player is by hierarchy (["Stanton","ArcCorp",
// "Baijini Point"]) with a stable id for the deepest level. A place's id is
// the game's location id once telemetry has shown it; before that a name
// key "name:<normalized name>" stands in, and the two meet by name.

// PlaceRec is a row of data/cargo/places.json.
type PlaceRec struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Code    string   `json:"code"`
	Body    string   `json:"body"`
	System  string   `json:"system"`
	Kind    string   `json:"kind"`
	Parent  string   `json:"parent"`
	Aliases []string `json:"aliases"`
	Seen    string   `json:"seen"`
}

// LoadPlaces reads data/cargo/places.json.
func LoadPlaces(raw []byte) ([]PlaceRec, error) {
	var f struct {
		Places []PlaceRec `json:"places"`
	}
	err := json.Unmarshal(raw, &f)
	return f.Places, err
}

// Norm normalizes a name for matching: lower case, letters and digits only,
// single spaces. "Grim HEX" and "GrimHEX" differ; aliases cover that.
func Norm(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		default:
			space = true
		}
	}
	return b.String()
}

// NameKey is the id a place has before telemetry has shown it.
func NameKey(name string) string { return "name:" + Norm(name) }

// Code makes a short stop code from a name: initials, filled from the first
// word's consonants ("Baijini Point" → BJP, "Everus Harbor" → EVH, "Area18"
// → A18).
func Code(name string) string {
	words := strings.Fields(Norm(name))
	if len(words) == 0 {
		return "?"
	}
	if len(words) == 1 {
		w := []rune(strings.ToUpper(words[0]))
		out := []rune{w[0]}
		digits := strings.IndexFunc(words[0], unicode.IsDigit) >= 0
		for _, r := range w[1:] {
			if len(out) == 3 {
				break
			}
			// A name with a number keeps the number ("Area18" → A18).
			if unicode.IsDigit(r) || (!digits && !strings.ContainsRune("AEIOU", r)) {
				out = append(out, r)
			}
		}
		for i := 1; len(out) < 3 && i < len(w); i++ {
			out = append(out, w[i])
		}
		return string(out)
	}
	first := []rune(strings.ToUpper(words[0]))
	out := []rune{first[0]}
	if len(words) == 2 {
		for _, r := range first[1:] {
			if !strings.ContainsRune("AEIOU", r) && unicode.IsLetter(r) {
				out = append(out, r)
				break
			}
		}
	}
	for _, w := range words[1:] {
		if len(out) == 3 {
			break
		}
		out = append(out, []rune(strings.ToUpper(w))[0])
	}
	return string(out)
}

// gazetteer resolves names to place ids: the places the player has been
// (store), then the built-in list.
type gazetteer struct {
	byName  map[string]string // norm name or alias → id
	byID    map[string]*store.Place
	builtin []PlaceRec
}

func newGazetteer(st *store.Store, builtin []PlaceRec) *gazetteer {
	g := &gazetteer{byName: map[string]string{}, byID: map[string]*store.Place{}, builtin: builtin}
	for _, b := range builtin {
		id := b.ID
		if id == "" {
			id = NameKey(b.Name)
		}
		p := &store.Place{Name: b.Name, Code: b.Code, Body: b.Body, System: b.System, Kind: b.Kind, Parent: b.Parent, Aliases: b.Aliases}
		g.add(id, p)
	}
	if st != nil {
		st.Each(store.KPlace, func(e *store.Entity) bool {
			var p store.Place
			_ = e.Decode(&p)
			g.add(e.ID, &p)
			return true
		})
	}
	return g
}

func (g *gazetteer) add(id string, p *store.Place) {
	// A place the game has shown (a real id) wins its name over a name key.
	if old, ok := g.byName[Norm(p.Name)]; ok && !strings.HasPrefix(old, "name:") && strings.HasPrefix(id, "name:") {
		return
	}
	g.byID[id] = p
	if p.Name != "" {
		g.byName[Norm(p.Name)] = id
	}
	for _, a := range p.Aliases {
		g.byName[Norm(a)] = id
	}
}

// resolve gives the id for a name ("" stays "").
func (g *gazetteer) resolve(name string) string {
	if strings.TrimSpace(name) == "" {
		return ""
	}
	if id, ok := g.byName[Norm(name)]; ok {
		return id
	}
	return NameKey(name)
}

// name is a place's display name; for an unknown id its name key's text.
func (g *gazetteer) name(id string) string {
	if p, ok := g.byID[id]; ok && p.Name != "" {
		return p.Name
	}
	if n, ok := strings.CutPrefix(id, "name:"); ok {
		return n
	}
	return id
}

func (g *gazetteer) code(id string) string {
	if p, ok := g.byID[id]; ok && p.Code != "" {
		return p.Code
	}
	return Code(g.name(id))
}

func (g *gazetteer) body(id string) string {
	if p, ok := g.byID[id]; ok {
		return p.Body
	}
	return ""
}

func (g *gazetteer) system(id string) string {
	if p, ok := g.byID[id]; ok {
		return p.System
	}
	return ""
}

// in reports whether the location path (names, outermost first) or its
// deepest id is the place or inside it.
func (g *gazetteer) in(id string, path []string, locID string) bool {
	if id == "" {
		return false
	}
	if id == locID {
		return true
	}
	n := Norm(g.name(id))
	p := g.byID[id]
	for _, el := range path {
		ne := Norm(el)
		if ne == n {
			return true
		}
		if p != nil {
			for _, a := range p.Aliases {
				if Norm(a) == ne {
					return true
				}
			}
		}
	}
	return false
}
