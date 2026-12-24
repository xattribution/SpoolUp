package app

import "testing"

func TestPickPassphrase(t *testing.T) {
	all := []string{"profile", "cfg", "pasted"}
	for _, c := range []struct {
		name     string
		all      []string
		current  string
		refusals int
		want     string
	}{
		{"first", all, "", 0, "profile"},
		{"keeps the one that works", all, "cfg", 0, "cfg"},
		{"refused: the next", all, "profile", 1, "cfg"},
		{"refused again: the last", all, "cfg", 2, "pasted"},
		{"a full round: wait", all, "pasted", 3, "pasted"},
		{"then round again", all, "pasted", 4, "profile"},
		{"only one", all[:1], "profile", 1, "profile"},
		{"found after a refusal", all, "", 3, "profile"},
		{"replaced in the game", all, "old", 0, "profile"},
		{"none", nil, "old", 1, ""},
	} {
		if got := pickPassphrase(c.all, c.current, c.refusals); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
