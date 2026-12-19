package store

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Migrations are pure functions from one schema version to the next, applied
// when data is read. Each works on the raw JSON so it never depends on this
// build's Go types, which follow the newest version.
//
// Version 0 is the format of the development builds that tried the cargo
// concept before the store had a schema of its own. Its events were
//
//	{"seq":3,"at":…,"kind":"haul","op":"set","id":"X","field":"scu","value":64,"tag":"telemetry","source":"…"}
//	{"seq":4,"at":…,"kind":"haul","op":"add","id":"X","values":{"title":{"value":"…","tag":"log","source":"…","at":…}}}
//
// and its snapshots {"version":0,"seq":10,"items":[{"kind":…,"id":…,"values":{…}}]}. Version 1 renamed
// the keys, the kinds "haul" → contract and "trip" → run, and the tags
// telemetry → seen, log → logged, player → told, guess → est.

var eventMigrations = []func(map[string]json.RawMessage) (map[string]json.RawMessage, error){
	0: eventV0toV1,
}

var entityMigrations = []func(map[string]json.RawMessage) (map[string]json.RawMessage, error){
	0: entityV0toV1,
}

// migrateEvent brings one event line from version v to Version.
func migrateEvent(b []byte, v int) ([]byte, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	for ; v < Version; v++ {
		if v < 0 || v >= len(eventMigrations) || eventMigrations[v] == nil {
			return nil, fmt.Errorf("no migration from version %d", v)
		}
		var err error
		if m, err = eventMigrations[v](m); err != nil {
			return nil, err
		}
	}
	return json.Marshal(m)
}

// migrateSnapshot brings a snapshot file from version v to Version.
func migrateSnapshot(b []byte, v int) ([]byte, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	var seq json.RawMessage = m["seq"]
	var list []map[string]json.RawMessage
	switch {
	case v == 0:
		if err := json.Unmarshal(m["items"], &list); err != nil {
			return nil, fmt.Errorf("version 0 snapshot: %w", err)
		}
	default:
		if err := json.Unmarshal(m["entities"], &list); err != nil {
			return nil, err
		}
	}
	for i := range list {
		var err error
		if list[i], err = MigrateEntity(list[i], v); err != nil {
			return nil, err
		}
	}
	out := map[string]any{"format": snapFormat, "v": Version, "seq": seq, "made": m["made"], "entities": list}
	return json.Marshal(out)
}

// MigrateEntity brings one entity (snapshot or bundle shape) from version v to Version.
func MigrateEntity(m map[string]json.RawMessage, v int) (map[string]json.RawMessage, error) {
	for ; v < Version; v++ {
		if v < 0 || v >= len(entityMigrations) || entityMigrations[v] == nil {
			return nil, fmt.Errorf("no migration from version %d", v)
		}
		var err error
		if m, err = entityMigrations[v](m); err != nil {
			return nil, err
		}
	}
	return m, nil
}

var v0Kinds = map[string]string{"haul": KContract, "trip": KRun}
var v0Tags = map[string]Tag{"telemetry": Seen, "log": Logged, "player": Told, "guess": Est, "": ""}

func v0Kind(raw json.RawMessage) (json.RawMessage, error) {
	var k string
	if err := json.Unmarshal(raw, &k); err != nil {
		return nil, errors.New("version 0: kind is not a string")
	}
	if n, ok := v0Kinds[k]; ok {
		k = n
	}
	return json.Marshal(k)
}

func v0Tag(raw json.RawMessage) (Tag, error) {
	if len(raw) == 0 {
		return "", nil
	}
	var t string
	if err := json.Unmarshal(raw, &t); err != nil {
		return "", errors.New("version 0: tag is not a string")
	}
	if n, ok := v0Tags[t]; ok {
		return n, nil
	}
	return Unknown, nil
}

// v0Field turns {"value":…,"tag":…,"source":…,"at":…} into a Field.
func v0Field(raw json.RawMessage) (Field, error) {
	var f struct {
		Value  json.RawMessage `json:"value"`
		Tag    json.RawMessage `json:"tag"`
		Source string          `json:"source"`
		At     int64           `json:"at"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return Field{}, err
	}
	t, err := v0Tag(f.Tag)
	if err != nil {
		return Field{}, err
	}
	if len(f.Value) == 0 {
		f.Value = json.RawMessage("null")
	}
	return Field{V: f.Value, T: t, Src: f.Source, At: f.At}, nil
}

func v0Values(raw json.RawMessage) (map[string]Field, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var vals map[string]json.RawMessage
	if err := json.Unmarshal(raw, &vals); err != nil {
		return nil, err
	}
	out := make(map[string]Field, len(vals))
	for k, v := range vals {
		f, err := v0Field(v)
		if err != nil {
			return nil, err
		}
		out[k] = f
	}
	return out, nil
}

func eventV0toV1(m map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{"seq": m["seq"], "at": m["at"], "op": m["op"], "id": m["id"], "v": json.RawMessage("1")}
	if out["at"] == nil {
		out["at"] = json.RawMessage("0")
	}
	k, err := v0Kind(m["kind"])
	if err != nil {
		return nil, err
	}
	out["k"] = k
	if f, ok := m["field"]; ok {
		out["f"] = f
	}
	if v, ok := m["value"]; ok {
		out["val"] = v
	}
	if t, ok := m["tag"]; ok {
		nt, err := v0Tag(t)
		if err != nil {
			return nil, err
		}
		out["t"], _ = json.Marshal(nt)
	}
	if s, ok := m["source"]; ok {
		out["src"] = s
	}
	if vals, ok := m["values"]; ok {
		ff, err := v0Values(vals)
		if err != nil {
			return nil, err
		}
		out["fields"], _ = json.Marshal(ff)
	}
	return out, nil
}

func entityV0toV1(m map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	k, err := v0Kind(m["kind"])
	if err != nil {
		return nil, err
	}
	ff, err := v0Values(m["values"])
	if err != nil {
		return nil, err
	}
	if ff == nil {
		ff = map[string]Field{}
	}
	fb, _ := json.Marshal(ff)
	out := map[string]json.RawMessage{"k": k, "id": m["id"], "f": fb, "c": json.RawMessage("0")}
	if c, ok := m["created"]; ok {
		out["c"] = c
	}
	return out, nil
}
