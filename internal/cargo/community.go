package cargo

import (
	"context"
	"errors"
	"strings"

	"spoolup/internal/cargo/uex"
	"spoolup/internal/store"
)

// Community data (UEX, off unless the player turns it on) fills gaps only:
// a ship's capacity that is still EST or UNKNOWN, and places the player
// hasn't been to yet. Its values are LOGGED with source "uex", so anything
// the game showed (SEEN) or the player said (TOLD) stays.

type communityData struct {
	vehicles  []uex.Vehicle
	terminals []uex.Terminal
}

// RefreshCommunity fetches from src and applies what came back. Errors from
// one list don't stop the other.
func (e *Engine) RefreshCommunity(ctx context.Context, src uex.Source) error {
	vs, verr := src.Vehicles(ctx)
	ts, terr := src.Terminals(ctx)
	if len(vs) > 0 || len(ts) > 0 {
		if _, err := e.Do(ctx, Command{Op: "community", community: &communityData{vs, ts}}); err != nil {
			return err
		}
	}
	return errors.Join(verr, terr)
}

const maxCommunityPlaces = 2000

func (e *Engine) applyCommunity(d *communityData, at int64) (any, error) {
	if d == nil {
		return nil, fail("NO DATA")
	}
	caps := 0
	var ships []store.Entity
	e.st.Each(store.KShip, func(en *store.Entity) bool {
		if t := en.TagOf("cap"); t == store.Est || t == store.Unknown {
			ships = append(ships, en.Clone())
		}
		return true
	})
	for _, s := range ships {
		want := shipNorm(s.Str("name"))
		for _, v := range d.vehicles {
			if v.SCU <= 0 {
				continue
			}
			if shipNorm(v.NameFull) == want || shipNorm(v.Name) == want || dice(shipNorm(v.NameFull), want) >= 0.85 {
				_ = e.st.Set(store.KShip, s.ID, "cap", v.SCU, store.Logged, "uex", at)
				caps++
				break
			}
		}
	}
	places := 0
	for _, t := range d.terminals {
		if places >= maxCommunityPlaces {
			break
		}
		name := firstNonEmpty(t.Station, t.Outpost, t.City)
		if name == "" {
			continue
		}
		id := e.gaz.resolve(name)
		if _, known := e.gaz.byID[id]; known {
			continue
		}
		f := map[string]any{"name": name, "system": t.System, "body": firstNonEmpty(t.Moon, t.Planet)}
		if c := strings.ToUpper(strings.TrimSpace(t.Code)); len(c) >= 2 && len(c) <= 4 {
			f["code"] = c
		}
		if err := e.st.Add(store.KPlace, id, f, store.Logged, "uex", at); err == nil {
			en, _ := e.st.Get(store.KPlace, id)
			var p store.Place
			_ = en.Decode(&p)
			e.gaz.add(id, &p)
			places++
		}
	}
	e.dirty.plan, e.dirty.view = true, true
	return map[string]any{"caps": caps, "places": places}, nil
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if strings.TrimSpace(x) != "" {
			return strings.TrimSpace(x)
		}
	}
	return ""
}
