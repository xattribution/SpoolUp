package app

import "testing"

func TestJudgeNetwork(t *testing.T) {
	all := []string{"Domain", "Private", "Public"}
	cases := []struct {
		name     string
		cats, on []string
		rules    []fwRule
		public   bool
		firewall string
	}{
		{"no network", nil, all, nil, false, "unknown"},
		{"private, allowed", []string{"Private"}, all, []fwRule{{"Allow", "Private, Public"}}, false, "ok"},
		{"public, allowed on any", []string{"Public"}, all, []fwRule{{"Allow", "Any"}}, true, "ok"},
		{"public, allowed on private only", []string{"Public"}, all, []fwRule{{"Allow", "Private"}}, true, "blocked"},
		{"no rule", []string{"Private"}, all, nil, false, "blocked"},
		{"block wins", []string{"Private"}, all, []fwRule{{"Allow", "Any"}, {"Block", "Private"}}, false, "blocked"},
		{"firewall off for the profile", []string{"Public"}, []string{"Domain", "Private"}, nil, true, "ok"},
		{"domain network", []string{"DomainAuthenticated"}, all, []fwRule{{"Allow", "Domain"}}, false, "ok"},
		{"two networks, one blocked", []string{"Private", "Public"}, all, []fwRule{{"Allow", "Private"}}, true, "blocked"},
	}
	for _, c := range cases {
		pub, fw := judgeNetwork(c.cats, c.on, c.rules)
		if pub != c.public || fw != c.firewall {
			t.Errorf("%s: public %v firewall %s, want %v %s", c.name, pub, fw, c.public, c.firewall)
		}
	}
}

func TestVersionLess(t *testing.T) {
	if !versionLess("sc-actions-4.9.json", "sc-actions-4.10.json") || versionLess("sc-actions-4.10.json", "sc-actions-4.9.json") {
		t.Fatal("4.9 < 4.10")
	}
}
