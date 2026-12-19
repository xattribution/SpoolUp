package cargo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spoolup/internal/store"
)

func dataFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "data", "cargo", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func testPatterns(t *testing.T) *Patterns {
	t.Helper()
	p, err := LoadPatterns(dataFile(t, "patterns.en.json"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// The vectors in data/cargo/patterns.tests.json: raw entry → what is read.
func TestPatternVectors(t *testing.T) {
	p := testPatterns(t)
	var f struct {
		Log []struct {
			Tag    string          `json:"tag"`
			Text   string          `json:"text"`
			Expect json.RawMessage `json:"expect"`
		} `json:"log"`
		Objectives []struct {
			Text   string          `json:"text"`
			Expect json.RawMessage `json:"expect"`
		} `json:"objectives"`
	}
	if err := json.Unmarshal(dataFile(t, "patterns.tests.json"), &f); err != nil {
		t.Fatal(err)
	}
	check := func(what string, got any, want json.RawMessage) {
		gb, _ := json.Marshal(got)
		var g, w map[string]any
		json.Unmarshal(gb, &g)
		json.Unmarshal(want, &w)
		var cmp func(path string, w, g map[string]any)
		cmp = func(path string, w, g map[string]any) {
			for k, wv := range w {
				gv := g[k]
				if wm, ok := wv.(map[string]any); ok {
					gm, _ := gv.(map[string]any)
					cmp(path+k+".", wm, gm)
					continue
				}
				if gv == nil {
					switch wv {
					case "", float64(0), false:
						continue
					}
				}
				if gv != wv {
					t.Errorf("%s: %s%s = %v, want %v", what, path, k, gv, wv)
				}
			}
		}
		cmp("", w, g)
	}
	for _, v := range f.Log {
		check(v.Text[:min(50, len(v.Text))], p.ParseNotice(v.Tag, v.Text), v.Expect)
	}
	for _, v := range f.Objectives {
		check(v.Text, p.ParseObjective(v.Text), v.Expect)
	}
	if len(f.Log) < 8 || len(f.Objectives) < 12 {
		t.Fatalf("only %d log and %d objective vectors", len(f.Log), len(f.Objectives))
	}
}

func TestCodes(t *testing.T) {
	for name, want := range map[string]string{"Baijini Point": "BJP", "Everus Harbor": "EVH", "Area18": "A18",
		"Port Tressler": "PRT", "Riker Memorial Spaceport": "RMS", "Lorville": "LRV"} {
		if got := Code(name); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
}

func TestDecide(t *testing.T) {
	f := func(v any, tag store.Tag) store.Field { return ev(v, tag, "", 1) }
	cases := []struct {
		cur  store.Field
		has  bool
		nv   store.Field
		want Decision
	}{
		{store.Field{}, false, f(64, store.Est), Decision{Take: true}},
		{f(64, store.Logged), true, f(60, store.Seen), Decision{Take: true}},
		{f(64, store.Seen), true, f(60, store.Logged), Decision{}},
		{f(64, store.Seen), true, f(60, store.Seen), Decision{Take: true}},
		{f(60, store.Told), true, f(64, store.Seen), Decision{Ask: true}},
		{f(60, store.Told), true, f(64, store.Logged), Decision{}},
		{f(64, store.Logged), true, f(64, store.Seen), Decision{Take: true}},
		{f(64, store.Seen), true, f(64, store.Logged), Decision{}},
		{f(64, store.Est), true, f(32, store.Est), Decision{Take: true}},
		{f(nil, store.Unknown), true, f(1, store.Est), Decision{Take: true}},
	}
	for i, c := range cases {
		if got := Decide(c.cur, c.has, c.nv); got != c.want {
			t.Errorf("case %d: %+v, want %+v", i, got, c.want)
		}
	}
}

func testShips(t *testing.T) *ShipTable {
	t.Helper()
	s, err := LoadShips(dataFile(t, "ships.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Synthetic exports in each format's real shape (field names from the
// tools' own code), invented hangars.
func TestFleetImports(t *testing.T) {
	ships := testShips(t)
	xjson := `[
 {"ship_code":"CRUS_C2_Hercules_Starlifter","manufacturer_name":"Crusader Industries","manufacturer_code":"CRUS","lti":true,"name":"C2 Hercules Starlifter","warbond":false,"entity_type":"ship","ship_name":"Big Sky","pledge_id":"12345678","pledge_name":"Package - C2 Hercules","pledge_date":"May 01, 2026","pledge_cost":"$400.00 USD"},
 {"ship_code":"DRAK_Cutlass_Black","manufacturer_name":"Drake Interplanetary","manufacturer_code":"DRAK","lti":false,"name":"Cutlass Black","warbond":true,"entity_type":"ship","ship_name":"Cutlass Black","pledge_id":"22","pledge_name":"Standalone Ship","pledge_date":"","pledge_cost":"$110.00 USD"},
 {"manufacturer_name":"Drake Interplanetary","name":"Some Paint","entity_type":"skin"}
]`
	fi, err := ParseFleet("auto", []byte(xjson), ships)
	if err != nil || fi.Format != "xplorer-json" {
		t.Fatalf("%v %+v", err, fi)
	}
	if len(fi.Rows) != 2 || fi.Skipped != 1 {
		t.Fatalf("rows %+v skipped %d", fi.Rows, fi.Skipped)
	}
	if r := fi.Rows[0]; r.Model != "C2 Hercules Starlifter" || r.Cap != 696 || r.Nickname != "Big Sky" || r.Class != "CRUS_Starlifter_C2" {
		t.Errorf("C2 %+v", r)
	}
	if r := fi.Rows[1]; r.Nickname != "" || r.Cap != 46 {
		t.Errorf("a ship_name that is the model is no nickname: %+v", r)
	}
	if !strings.Contains(strings.Join(fi.Dropped, ","), "pledge_cost") {
		t.Errorf("dropped %v", fi.Dropped)
	}
	b, _ := json.Marshal(fi)
	if strings.Contains(string(b), "$400") || strings.Contains(string(b), "12345678") {
		t.Error("pledge data survived the read")
	}

	csv := "Manufacturer, Ship, Lti, Warbond, ID, Pledge, Cost, Date\n\"Crusader Industries\",\"C2 Hercules Starlifter\",true,false,1,\"Package\",\"$400\",\"May 01\"\n\"MISC\",\"Hull A\",false,false,2,\"Ship\",\"$90\",\"Jan 02\"\n"
	fi, err = ParseFleet("auto", []byte(csv), ships)
	if err != nil || fi.Format != "xplorer-csv" || len(fi.Rows) != 2 || fi.Rows[1].Cap != 64 {
		t.Fatalf("csv %v %+v", err, fi)
	}

	fy := `[{"name":"Freelancer MAX","slug":"freelancer-max","shipCode":"MISC_Freelancer_MAX","manufacturerName":"MISC","manufacturerCode":"MISC","shipName":"Mule","wanted":false,"flagship":true,"public":true},
            {"name":"Polaris","slug":"polaris","manufacturerName":"RSI","shipName":null,"wanted":true}]`
	fi, err = ParseFleet("auto", []byte(fy), ships)
	if err != nil || fi.Format != "fleetyards" || len(fi.Rows) != 1 || fi.Skipped != 1 || fi.Rows[0].Nickname != "Mule" || fi.Rows[0].Cap != 120 {
		t.Fatalf("fleetyards %v %+v", err, fi)
	}

	paste := "# my ships\nZeus CL \"Postbox\"\nTaurus\nC1 Spirit\nUnheard-of Hauler\n"
	fi, err = ParseFleet("auto", []byte(paste), ships)
	if err != nil || fi.Format != "paste" || len(fi.Rows) != 4 {
		t.Fatalf("paste %v %+v", err, fi)
	}
	if fi.Rows[0].Nickname != "Postbox" || fi.Rows[0].Cap != 128 || fi.Rows[1].Model != "Constellation Taurus" || fi.Rows[3].Model != "" {
		t.Errorf("paste rows %+v", fi.Rows)
	}
}

func TestShipMatching(t *testing.T) {
	s := testShips(t)
	for in, want := range map[string]string{"DRAK_Cutlass_Black": "Cutlass Black", "Drake Cutlass Black": "Cutlass Black",
		"crusader c2 hercules starlifter": "C2 Hercules Starlifter", "Grey's Unknown": "", "MISC Prospector": "Prospector"} {
		r, _ := s.Match(in)
		got := ""
		if r != nil {
			got = r.Name
		}
		if got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}
