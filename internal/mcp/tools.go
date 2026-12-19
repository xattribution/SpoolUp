package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"spoolup/internal/cargo"
)

// Backend is everything the tools may use: reading SpoolUp Cargo and the
// state tree, and leaving proposals and notes. Nothing here presses a key,
// triggers a game action or changes the run; a proposal waits for the
// player's KEEP on a device. tools_test.go checks the method names.
type Backend interface {
	CargoView() *cargo.View
	CheckOffer(cargo.Offer) (cargo.OfferResult, error)
	Recover(cargo.Assume) ([]cargo.RecoveryOption, error)
	Legs(from, to, class string) (cargo.LegEstimate, error)
	EvaluateOrder(tags []string) (map[string]any, []cargo.PinEvent, error)
	Propose(kind, summary string, data any) (string, error)
	Note(text, about string) (string, error)
	StateJSON() []byte
}

// ToolList is the whole tool list, fixed here. Nothing that acts in the
// game (act, press, accept, track, buy, sell, transfer, fly) is defined.
var ToolList = []string{
	"cargo.get_now", "cargo.get_run", "cargo.get_plan", "cargo.check_offer", "cargo.list_contracts",
	"cargo.get_fleet", "cargo.get_preferences", "cargo.get_legs", "cargo.recover", "cargo.list_places",
	"cargo.propose_plan", "cargo.propose_preference", "cargo.propose_fix", "cargo.add_note",
	"spoolup.get_state",
}

var errNoRun = errors.New("NO RUN: nothing is tracked yet")

func args[T any](raw json.RawMessage) (T, error) {
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("bad arguments: %v", err)
	}
	return v, nil
}

const empty = `{"type":"object","properties":{},"additionalProperties":false}`

const offerSchema = `{"type":"object","properties":{"offer":{"type":"object","properties":{
"giver":{"type":"string"},"title":{"type":"string"},"type":{"type":"string"},"cargo":{"type":"string"},
"scu":{"type":"integer","minimum":0},"from":{"type":"string","description":"pickup place name"},
"to":{"type":"string","description":"drop place name"},"pay":{"type":"integer","minimum":0},
"due_min":{"type":"number","description":"minutes from now"}},"required":["scu","from","to"]}},"required":["offer"]}`

// CargoTools builds the tools on a backend.
func CargoTools(b Backend) []Tool {
	view := func() (*cargo.View, error) {
		v := b.CargoView()
		if v == nil {
			return nil, errNoRun
		}
		return v, nil
	}
	return []Tool{
		{Name: "cargo.get_now", Title: "Now", Category: "run", ReadOnly: true, Schema: empty,
			Description: "Where the run stands: phase, next stop, ETA, slack per line, hold. Place fields need the Location switch.",
			Call: func(ctx context.Context, _ json.RawMessage, sw Switches) (any, error) {
				v, err := view()
				if err != nil {
					return nil, err
				}
				var extra []string
				if !sw.Location {
					extra = []string{"place", "placeCode", "qt"}
				}
				return filter(v.Now, sw, extra...), nil
			}},
		{Name: "cargo.get_run", Title: "Run", Category: "run", ReadOnly: true, Schema: empty,
			Description: "The open run: contracts and cargo lines with each field's evidence tag (seen, logged, told, est, unknown) and trail, stops, payouts, journal.",
			Call: func(ctx context.Context, _ json.RawMessage, sw Switches) (any, error) {
				v, err := view()
				if err != nil {
					return nil, err
				}
				if v.Run == nil {
					return nil, errNoRun
				}
				r := *v.Run
				if !sw.Wallet {
					var j []cargo.JournalEntry
					for _, e := range r.Journal {
						if !strings.HasPrefix(e.Text, "PAID") && !strings.HasPrefix(e.Text, "SHORT") && !strings.HasPrefix(e.Text, "+") {
							j = append(j, e)
						}
					}
					r.Journal = j
				}
				return filter(r, sw), nil
			}},
		{Name: "cargo.get_plan", Title: "Plan", Category: "run", ReadOnly: true, Schema: empty,
			Description: "The plan: stop order, what is dropped and loaded at each stop (stow order, deepest first), ETAs (est when the leg isn't learned yet), hold fill, slack, one-line reasons, held lines, preference breaks, and the constraints that bind.",
			Call: func(ctx context.Context, _ json.RawMessage, sw Switches) (any, error) {
				v, err := view()
				if err != nil {
					return nil, err
				}
				if v.Plan == nil {
					return nil, errNoRun
				}
				return filter(map[string]any{"plan": v.Plan, "binding": binding(v)}, sw), nil
			}},
		{Name: "cargo.check_offer", Title: "Offer check", Category: "run", ReadOnly: true, Schema: offerSchema,
			Description: "Plan with and without a contract on offer: TAKE or PASS, how much longer the run gets, peak SCU, lines that would be late, digs. Changes nothing.",
			Call: func(ctx context.Context, raw json.RawMessage, sw Switches) (any, error) {
				a, err := args[struct {
					Offer cargo.Offer `json:"offer"`
				}](raw)
				if err != nil {
					return nil, err
				}
				r, err := b.CheckOffer(a.Offer)
				if err != nil {
					return nil, err
				}
				return filter(r, sw), nil
			}},
		{Name: "cargo.list_contracts", Title: "Contracts", Category: "run", ReadOnly: true,
			Schema:      `{"type":"object","properties":{"state":{"type":"string","description":"open, complete, paid, failed, abandoned"}}}`,
			Description: "The run's contracts: tag, title, giver, state, due, how the tracked one was matched and how sure.",
			Call: func(ctx context.Context, raw json.RawMessage, sw Switches) (any, error) {
				a, _ := args[struct {
					State string `json:"state"`
				}](raw)
				v, err := view()
				if err != nil || v.Run == nil {
					return []any{}, nil
				}
				out := []map[string]any{}
				for _, c := range v.Run.Contracts {
					if a.State != "" && lower(a.State) != c.State {
						continue
					}
					out = append(out, map[string]any{"id": c.ID, "tag": c.Tag, "title": c.Title, "giver": c.Giver, "state": c.State,
						"due": c.Due, "pay": c.Pay, "lines": len(c.Lines), "link": c.Link, "conf": c.Conf, "short": c.Short, "t": c.T})
				}
				return filter(out, sw), nil
			}},
		{Name: "cargo.get_fleet", Title: "Fleet", Category: "run", ReadOnly: true, Schema: empty,
			Description: "The player's ships: model, nickname, cargo SCU (with its evidence tag), which is flown now and which is planned for.",
			Call: func(ctx context.Context, _ json.RawMessage, sw Switches) (any, error) {
				v, err := view()
				if err != nil {
					return nil, err
				}
				return filter(v.Fleet, sw), nil
			}},
		{Name: "cargo.get_preferences", Title: "Preferences", Category: "run", ReadOnly: true, Schema: empty,
			Description: "PREFER / AVOID / NEVER rows on places, legs, givers, contract types, ships, commodities, jurisdictions.",
			Call: func(ctx context.Context, _ json.RawMessage, sw Switches) (any, error) {
				v, err := view()
				if err != nil {
					return nil, err
				}
				return filter(v.Prefs, sw), nil
			}},
		{Name: "cargo.get_legs", Title: "Leg times", Category: "run", ReadOnly: true,
			Schema:      `{"type":"object","properties":{"from":{"type":"string"},"to":{"type":"string"},"ship":{"type":"string","description":"ship class; the planned ship when empty"}},"required":["from","to"]}`,
			Description: "Learned travel time between two places: estimate, P75, median, prior, sample count; tag est when it isn't learned for this ship.",
			Call: func(ctx context.Context, raw json.RawMessage, sw Switches) (any, error) {
				a, err := args[struct{ From, To, Ship string }](raw)
				if err != nil {
					return nil, err
				}
				return b.Legs(a.From, a.To, a.Ship)
			}},
		{Name: "cargo.recover", Title: "Recovery", Category: "run", ReadOnly: true,
			Schema:      `{"type":"object","properties":{"assume":{"type":"object","properties":{"lost":{"type":"array","items":{"type":"string"}},"ship_lost":{"type":"boolean"},"from":{"type":"string"}}}}}`,
			Description: "Up to three ways on after a death, an interdiction or a lost ship: keep the cargo, write it off, or cut the lines that would be late. Changes nothing.",
			Call: func(ctx context.Context, raw json.RawMessage, sw Switches) (any, error) {
				a, _ := args[struct {
					Assume cargo.Assume `json:"assume"`
				}](raw)
				r, err := b.Recover(a.Assume)
				if err != nil {
					return nil, err
				}
				return filter(r, sw), nil
			}},
		{Name: "cargo.list_places", Title: "Places", Category: "run", ReadOnly: true, Schema: empty,
			Description: "Places SpoolUp knows: id, name, stop code, body, system, and whether telemetry showed them (seen) or a list did (est, logged).",
			Call: func(ctx context.Context, _ json.RawMessage, sw Switches) (any, error) {
				v, err := view()
				if err != nil {
					return nil, err
				}
				return filter(v.Places, sw), nil
			}},
		{Name: "cargo.propose_plan", Title: "Propose a plan", Category: "propose",
			Schema:      `{"type":"object","properties":{"order":{"type":"array","items":{"type":"string"},"description":"line tags in drop order"},"summary":{"type":"string","maxLength":200}},"required":["order"]}`,
			Description: "Propose a drop order. It is scored against the plan and waits for the player's KEEP or DROP on a device; nothing changes until then.",
			Call: func(ctx context.Context, raw json.RawMessage, sw Switches) (any, error) {
				a, err := args[struct {
					Order   []string `json:"order"`
					Summary string   `json:"summary"`
				}](raw)
				if err != nil {
					return nil, err
				}
				score, pin, err := b.EvaluateOrder(a.Order)
				if err != nil {
					return nil, err
				}
				summary := "PLAN " + strings.ToUpper(strings.Join(a.Order, ","))
				if a.Summary != "" {
					summary += " · " + a.Summary
				}
				id, err := b.Propose("plan", summary, pin)
				if err != nil {
					return nil, err
				}
				return filter(map[string]any{"proposal": id, "score": score}, sw), nil
			}},
		{Name: "cargo.propose_preference", Title: "Propose a preference", Category: "propose",
			Schema:      `{"type":"object","properties":{"kind":{"type":"string","enum":["place","leg","giver","type","ship","commodity","juris"]},"key":{"type":"string"},"level":{"type":"string","enum":["prefer","avoid","never",""]}},"required":["kind","key","level"]}`,
			Description: "Propose a PREFER / AVOID / NEVER. It waits for the player's KEEP or DROP.",
			Call: func(ctx context.Context, raw json.RawMessage, sw Switches) (any, error) {
				a, err := args[cargo.PrefRow](raw)
				if err != nil {
					return nil, err
				}
				id, err := b.Propose("pref", fmt.Sprintf("PREF %s %s %s", strings.ToUpper(a.Level), a.Kind, a.Key), a)
				if err != nil {
					return nil, err
				}
				return map[string]any{"proposal": id}, nil
			}},
		{Name: "cargo.propose_fix", Title: "Propose a correction", Category: "propose",
			Schema:      `{"type":"object","properties":{"line":{"type":"string","description":"line tag"},"field":{"type":"string","enum":["cargo","scu","boxes","from","to","moved","state","title","giver","pay","due"]},"value":{}},"required":["line","field","value"]}`,
			Description: "Propose a correction to a field. It waits for the player's KEEP or DROP; kept, the value is TOLD.",
			Call: func(ctx context.Context, raw json.RawMessage, sw Switches) (any, error) {
				a, err := args[struct {
					Line  string          `json:"line"`
					Field string          `json:"field"`
					Value json.RawMessage `json:"value"`
				}](raw)
				if err != nil {
					return nil, err
				}
				if !sw.Wallet && a.Field == "pay" {
					return nil, errors.New("pay needs the Wallet switch")
				}
				id, err := b.Propose("fix", fmt.Sprintf("FIX %s %s %s", strings.ToUpper(a.Line), a.Field, string(a.Value)), a)
				if err != nil {
					return nil, err
				}
				return map[string]any{"proposal": id}, nil
			}},
		{Name: "cargo.add_note", Title: "Note", Category: "propose",
			Schema:      `{"type":"object","properties":{"text":{"type":"string","maxLength":2000},"about":{"type":"string","description":"what it is about: a line tag or a place"}},"required":["text"]}`,
			Description: "Write a note into SpoolUp (shown as the assistant's).",
			Call: func(ctx context.Context, raw json.RawMessage, sw Switches) (any, error) {
				a, err := args[struct{ Text, About string }](raw)
				if err != nil {
					return nil, err
				}
				id, err := b.Note(a.Text, a.About)
				if err != nil {
					return nil, err
				}
				return map[string]any{"note": id}, nil
			}},
		{Name: "spoolup.get_state", Title: "State", Category: "state", ReadOnly: true, Schema: empty,
			Description: "SpoolUp's state tree (game, player, ship, cargo) with what the switches leave out removed.",
			Call: func(ctx context.Context, _ json.RawMessage, sw Switches) (any, error) {
				return FilterState(b.StateJSON(), sw), nil
			}},
	}
}

// FilterState applies the switches to the state tree.
func FilterState(raw []byte, sw Switches) any {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return map[string]any{}
	}
	delete(m, "assumed")
	delete(m, "link")
	if me, ok := m["me"].(map[string]any); ok {
		if !sw.Player {
			delete(me, "name")
		}
		if !sw.Location {
			delete(me, "loc")
		}
		if !sw.Wallet {
			delete(me, "uec")
		}
	}
	if ship, ok := m["ship"].(map[string]any); ok && !sw.Location {
		if q, ok := ship["q"].(map[string]any); ok {
			delete(q, "dest")
			delete(q, "eta")
			delete(q, "dist")
		}
	}
	if !sw.Run {
		delete(m, "cargo")
	} else if c, ok := m["cargo"].(map[string]any); ok && !sw.Location {
		if now, ok := c["now"].(map[string]any); ok {
			delete(now, "place")
			delete(now, "placeCode")
			delete(now, "qt")
		}
	}
	return filter(m, sw)
}

// binding lists the constraints that shape the plan, as labels.
func binding(v *cargo.View) []string {
	p := v.Plan
	out := []string{}
	tight, slack := "", 1e18
	for tag, s := range p.Slack {
		if s < slack {
			tight, slack = tag, s
		}
	}
	if tight != "" {
		out = append(out, fmt.Sprintf("DUE %s slack %dm", tight, int(slack/60)))
	}
	if p.Cap > 0 && p.Peak >= p.Cap {
		out = append(out, fmt.Sprintf("CAP %d/%d", p.Peak, p.Cap))
	}
	if p.CapEst {
		out = append(out, "CAP EST")
	}
	for _, t := range p.Late {
		out = append(out, "LATE "+t)
	}
	for _, t := range p.Digs {
		out = append(out, "DIG "+t)
	}
	for _, h := range p.Held {
		out = append(out, "HELD "+h.Tag+" "+h.Why)
	}
	for _, b := range p.Breaks {
		out = append(out, b.Label)
	}
	for _, s := range p.Stops {
		if s.Est {
			out = append(out, "EST LEG "+s.Code)
		}
	}
	return out
}

// CargoResources are the resources.
func CargoResources(b Backend) []Resource {
	view := func() (*cargo.View, error) {
		v := b.CargoView()
		if v == nil {
			return nil, errNoRun
		}
		return v, nil
	}
	return []Resource{
		{URI: "cargo://run/current", Name: "Current run", Category: "run", Description: "The open run with its lines and evidence.",
			Read: func(ctx context.Context, sw Switches) (any, error) {
				v, err := view()
				if err != nil {
					return nil, err
				}
				return filter(v.Run, sw), nil
			}},
		{URI: "cargo://plan", Name: "Plan", Category: "run", Description: "The current plan.",
			Read: func(ctx context.Context, sw Switches) (any, error) {
				v, err := view()
				if err != nil {
					return nil, err
				}
				return filter(v.Plan, sw), nil
			}},
		{URI: "cargo://places", Name: "Places", Category: "run", Description: "Known places and stop codes.",
			Read: func(ctx context.Context, sw Switches) (any, error) {
				v, err := view()
				if err != nil {
					return nil, err
				}
				return filter(v.Places, sw), nil
			}},
		{URI: "cargo://fleet", Name: "Fleet", Category: "run", Description: "The player's ships.",
			Read: func(ctx context.Context, sw Switches) (any, error) {
				v, err := view()
				if err != nil {
					return nil, err
				}
				return filter(v.Fleet, sw), nil
			}},
		{URI: "cargo://glossary", Name: "Glossary", Category: "state", Description: "What the tags and labels mean.",
			Read: func(ctx context.Context, sw Switches) (any, error) { return glossary, nil }},
	}
}

var glossary = map[string]string{
	"seen":    "from the game's telemetry",
	"logged":  "from a Game.log line (or community data)",
	"told":    "the player said so",
	"est":     "SpoolUp's estimate",
	"unknown": "no data",
	"TAKE":    "the offer fits, keeps every line on time and the hour's rate at 98 % or better",
	"PASS":    "it doesn't: the reasons follow",
	"LATE":    "a line dropped after its due time",
	"HELD":    "a line the plan leaves out (NEVER, too big, nowhere to drop)",
	"SHORT":   "paid more than 2 % under the promised pay",
	"DIG":     "a drop from under a line loaded later",
	"BREAK":   "an AVOID the plan still uses",
	"rules":   "Evidence precedence: told > seen > logged > est. Tools read and propose; the player keeps or drops every proposal on a device.",
}

// CargoPrompts are the prompt templates.
func CargoPrompts() []Prompt {
	return []Prompt{
		{Name: "preflight", Title: "Preflight", Description: "Check the plan before leaving a terminal.",
			Text: func(map[string]string) string {
				return "Read cargo.get_plan and cargo.get_run. List, as short labels: lines with UNKNOWN or EST fields that matter (SCU, drop, due), " +
					"lines whose slack is under 10 minutes, digs, held lines and breaks. Suggest corrections with cargo.propose_fix only where the evidence is weak. Don't restate the plan."
			}},
		{Name: "debrief", Title: "Debrief", Description: "Sum up a finished run.",
			Text: func(map[string]string) string {
				return "Read cargo.get_run. Give: contracts done, failed, short; time per leg against the leg book (cargo.get_legs); what slowed the run. " +
					"Write one note with cargo.add_note. Labels and numbers, no prose."
			}},
		{Name: "plan-session", Title: "Plan a session", Description: "Think through which contracts to look for.",
			Args: []PromptArg{{Name: "hours", Description: "how long the player wants to fly"}, {Name: "ship", Description: "ship to use"}},
			Text: func(a map[string]string) string {
				return fmt.Sprintf("The player has %s hours in %s. Read cargo.get_fleet, cargo.get_preferences and cargo.list_places. "+
					"Suggest pickup and drop pairs to look for at contract boards, respecting NEVER and AVOID. Check any concrete offer with cargo.check_offer.",
					valueOr(a["hours"], "some"), valueOr(a["ship"], "the planned ship"))
			}},
	}
}

func valueOr(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}

// Instructions tell an assistant what this server is for, in one paragraph.
const Instructions = "SpoolUp Cargo: the player's Star Citizen hauling run as SpoolUp tracks it. Every field has an evidence tag " +
	"(seen, logged, told, est, unknown). You can read the run, the plan, the fleet and preferences, check offers, and propose plans, " +
	"preferences and corrections, which wait for the player's KEEP. You can't press keys or act in the game."
