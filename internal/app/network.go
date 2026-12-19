package app

import "strings"

// fwRule is one enabled inbound firewall rule for SpoolUp's executable.
type fwRule struct {
	Action  string // Allow, Block
	Profile string // "Any", "Private", "Private, Public", ...
}

func (r fwRule) covers(category string) bool {
	p := strings.ToLower(r.Profile)
	return p == "any" || p == "" || strings.Contains(p, strings.ToLower(category))
}

// networkName picks the name to show: a Public network's first, since that is
// the one the Bridge asks the player about, else the first connected one.
func networkName(categories, names []string) string {
	for i, c := range categories {
		if strings.EqualFold(c, "Public") && i < len(names) {
			return names[i]
		}
	}
	if len(names) > 0 {
		return names[0]
	}
	return ""
}

// judgeNetwork decides the Bridge's network status. categories are the
// connected networks' (Public, Private, DomainAuthenticated); enabled the
// firewall profiles that are on (Domain, Private, Public). On each connected
// network SpoolUp is reachable when that profile's firewall is off, or an
// allow rule covers it and no block rule does (a block rule wins in Windows'
// firewall). With no rule at all, Windows drops unsolicited connections.
func judgeNetwork(categories, enabled []string, rules []fwRule) (public bool, firewall string) {
	if len(categories) == 0 {
		return false, "unknown"
	}
	firewall = "ok"
	for _, c := range categories {
		if strings.EqualFold(c, "Public") {
			public = true
		}
		profile := c
		if strings.EqualFold(c, "DomainAuthenticated") {
			profile = "Domain"
		}
		on := false
		for _, e := range enabled {
			if strings.EqualFold(e, profile) {
				on = true
			}
		}
		if !on {
			continue
		}
		allowed, blocked := false, false
		for _, r := range rules {
			if !r.covers(profile) {
				continue
			}
			switch strings.ToLower(r.Action) {
			case "allow":
				allowed = true
			case "block":
				blocked = true
			}
		}
		if blocked || !allowed {
			firewall = "blocked"
		}
	}
	return public, firewall
}
