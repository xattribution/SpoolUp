package cargo

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"spoolup/internal/gamelog"
)

// Patterns are the wordings SpoolUp Cargo reads, loaded from
// data/cargo/patterns.<lang>.json so a new game patch's wording is a data
// change, not a code change.
type Patterns struct {
	Lang         string
	notification *regexp.Regexp
	notifTag     string
	categories   []category
	awarded      *regexp.Regexp
	objectives   []objPattern
}

type category struct {
	ID     string `json:"id"`
	Prefix string `json:"prefix"`
	Seen   string `json:"seen"`
}

type objPattern struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Unit string `json:"unit"`
	Seen string `json:"seen"`
	RE   string `json:"re"`
	re   *regexp.Regexp
}

// LoadPatterns reads a patterns.<lang>.json.
func LoadPatterns(raw []byte) (*Patterns, error) {
	var f struct {
		Lang string `json:"lang"`
		Log  struct {
			Tag          string     `json:"notificationTag"`
			Notification string     `json:"notification"`
			Categories   []category `json:"categories"`
			Awarded      struct {
				RE string `json:"re"`
			} `json:"awarded"`
		} `json:"log"`
		Objectives []objPattern `json:"objectives"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	p := &Patterns{Lang: f.Lang, notifTag: f.Log.Tag, categories: f.Log.Categories}
	var err error
	if p.notification, err = regexp.Compile(f.Log.Notification); err != nil {
		return nil, fmt.Errorf("notification: %w", err)
	}
	if p.awarded, err = regexp.Compile(f.Log.Awarded.RE); err != nil {
		return nil, fmt.Errorf("awarded: %w", err)
	}
	for _, o := range f.Objectives {
		if o.re, err = regexp.Compile(o.RE); err != nil {
			return nil, fmt.Errorf("objective %s: %w", o.ID, err)
		}
		p.objectives = append(p.objectives, o)
	}
	return p, nil
}

// Objective is a HUD objective read into its parts. Kind "raw" is a wording
// no pattern knows: the text is kept and nothing is guessed from it.
type Objective struct {
	Kind    string `json:"kind"` // pickup, deliver, travel, raw
	Unit    string `json:"unit"` // scu, box, item, ""
	N       int    `json:"n"`    // the first number as written (done so far, or the amount)
	M       int    `json:"m"`    // the second (the total), 0 when not written
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Cargo   string `json:"cargo"`
	Place   string `json:"place"`
	Pattern string `json:"pattern"`
	Seen    string `json:"seen"` // where the wording was observed: 4.x, 5.0, planned
	Raw     string `json:"raw"`
}

// ParseObjective reads one objective text.
func (p *Patterns) ParseObjective(text string) Objective {
	text = strings.TrimSpace(text)
	o := Objective{Kind: "raw", Raw: text}
	if text == "" {
		return o
	}
	for _, pat := range p.objectives {
		m := pat.re.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		get := func(name string) string {
			if i := pat.re.SubexpIndex(name); i > 0 && i < len(m) {
				return strings.TrimSpace(m[i])
			}
			return ""
		}
		o.Kind, o.Unit, o.Pattern, o.Seen = pat.Kind, pat.Unit, pat.ID, pat.Seen
		o.N, _ = strconv.Atoi(get("n"))
		o.M, _ = strconv.Atoi(get("m"))
		o.Cargo, o.Place = get("cargo"), get("place")
		switch {
		case o.M > 0:
			o.Done, o.Total = o.N, o.M
		case pat.Kind == "pickup":
			o.Total = o.N // "Pick up 64 SCU": the amount, nothing loaded yet
		default:
			o.Done, o.Total = 0, o.N
		}
		return o
	}
	return o
}

// Notice is one Game.log notification read for cargo. Kind "" is a line
// cargo has no use for.
type Notice struct {
	Kind    string     `json:"kind"` // accepted, objective, objective-done, objective-withdrawn, complete, failed, shared, available, awarded
	Title   string     `json:"title,omitempty"`
	MID     string     `json:"mid,omitempty"` // MissionId, "" when absent or all zeros
	OID     string     `json:"oid,omitempty"` // ObjectiveId
	Obj     *Objective `json:"objective,omitempty"`
	Amount  int64      `json:"amount,omitempty"`
	At      int64      `json:"at"` // unix ms of the log line
	Backlog bool       `json:"backlog,omitempty"`
}

const zeroMID = "00000000-0000-0000-0000-000000000000"

// ParseNotice reads a Game.log entry (tag and joined text).
func (p *Patterns) ParseNotice(tag, text string) Notice {
	var n Notice
	if tag != p.notifTag {
		return n
	}
	m := p.notification.FindStringSubmatch(text)
	if m == nil {
		return n
	}
	get := func(name string) string {
		if i := p.notification.SubexpIndex(name); i > 0 && i < len(m) {
			return m[i]
		}
		return ""
	}
	msg := cleanMessage(get("msg"))
	mid := strings.ToLower(get("mid"))
	if mid == zeroMID {
		mid = ""
	}
	oid := get("oid")
	if am := p.awarded.FindStringSubmatch(msg); am != nil {
		v, _ := strconv.ParseInt(strings.ReplaceAll(am[1], ",", ""), 10, 64)
		return Notice{Kind: "awarded", Amount: v}
	}
	for _, c := range p.categories {
		rest, ok := strings.CutPrefix(msg, c.Prefix)
		if !ok {
			continue
		}
		rest, ok = strings.CutPrefix(rest, ":")
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		n = Notice{Kind: c.ID, MID: mid, OID: oid}
		switch c.ID {
		case "objective", "objective-done", "objective-withdrawn":
			o := p.ParseObjective(rest)
			n.Obj = &o
		default:
			n.Title = rest
		}
		return n
	}
	return Notice{}
}

// cleanMessage takes the notification's own text: the first line of it
// (later lines are the game's second line of the toast, and a lone ":"
// the logger adds), without trailing colons and spaces.
func cleanMessage(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimRight(strings.TrimSpace(s), ": ")
}

// NoticeOf reads a scfiles log entry.
func (p *Patterns) NoticeOf(l gamelog.Line) Notice {
	n := p.ParseNotice(l.Tag, l.Text)
	if n.Kind != "" {
		if !l.At.IsZero() {
			n.At = l.At.UnixMilli()
		}
		n.Backlog = l.Backlog
	}
	return n
}
