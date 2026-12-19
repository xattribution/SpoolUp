package cargo

import "spoolup/internal/rules"

// ObsFrom reads an observation from the state tree (any rules.Source:
// the core passes its table under the store's read lock). at is the game
// time of the frame it came from.
func ObsFrom(src rules.Source, at int64) Obs {
	str := func(p string) string { return src.Lookup(p).S }
	num := func(p string) (float64, bool) {
		v := src.Lookup(p)
		return v.N, v.Kind == rules.Number
	}
	boolean := func(p string) bool { v := src.Lookup(p); return v.Kind == rules.Bool && v.B }
	o := Obs{At: at, HasActor: src.Lookup("me").Kind == rules.Object}
	if !o.HasActor {
		return o
	}
	o.Dead = boolean("me.dead")
	o.Loco = str("me.loco")
	if v, ok := num("me.uec"); ok {
		o.UEC, o.HasUEC = int64(v), true
	}
	if raw, ok := src.Raw("me.loc.path").([]string); ok {
		o.LocPath = raw
	}
	o.LocID, o.Juris, o.Armistice = str("me.loc.id"), str("me.loc.juris"), boolean("me.loc.armistice")
	if src.Lookup("ship").Kind == rules.Object {
		s := &o.Ship
		s.Present = true
		s.Name, s.Class, s.Maker = str("ship.name"), str("ship.cls"), str("ship.mfr")
		s.Landed = boolean("ship.landed")
		s.QState, s.QDest = str("ship.q.state"), str("ship.q.dest")
		s.QETA, s.HasETA = num("ship.q.eta")
		s.QDist, s.HasDist = num("ship.q.dist")
	}
	if src.Lookup("me.contract").Kind == rules.Object {
		c := &ObsContract{ID: str("me.contract.id"), Title: str("me.contract.title"), Giver: str("me.contract.giver"), Obj: str("me.contract.obj")}
		if v, ok := num("me.contract.rev"); ok {
			c.Rev = int(v)
		}
		if v, ok := num("me.contract.done"); ok {
			c.Done = int(v)
		}
		if v, ok := num("me.contract.total"); ok {
			c.Total = int(v)
		}
		if v, ok := num("me.contract.ends"); ok {
			c.Ends = int64(v)
		}
		o.Contract = c
	}
	return o
}
