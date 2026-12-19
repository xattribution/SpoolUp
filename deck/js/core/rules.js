// The alert ruleset evaluator. data/alerts.json is read by this file (the deck's demo) and by
// the Go core, so the semantics below are the contract; keep both implementations to it.
//
// FILE      {"version": 1, "rules": [rule, ...]}
//
// RULE      {key, sev, text, i18n?, args?, when?, clear?, edge?, for?, ttl?, cooldown?, id?}
//   key       stable alert kind (PROTOCOL Â§6). id defaults to key; one alert per id.
//   sev       "info" | "caution" | "warning" | "critical"
//   text      English text; {name} is replaced by args[name]. i18n: {es, fr, de} texts.
//   args      {name: "state.path"}: values read from the state when the alert turns on.
//
//   A LEVEL rule has `when` (and no `edge`):
//     - it turns ON once `when` has been true continuously for `for` ms (default 0);
//     - it turns OFF when `clear` is true, or, without `clear`, when `when` is false.
//       `clear` gives hysteresis: on below 0.25, off only above 0.40;
//     - with `ttl` > 0 the alert shows for ttl ms and then turns off by itself, but the rule
//       stays latched (it will not fire again) until it would have turned off as above.
//   An EDGE rule has `edge: {path, from?, to?}` and fires once, momentarily, when the value at
//     path changes from a value matching `from` to one matching `to` (each optional; a list
//     means any of them). `when`, if given, must also be true at that moment. The first value
//     seen (on connect) is never an edge. Edge alerts always have a ttl (default 5000 ms).
//   cooldown  ms after an alert turns off during which the same rule cannot turn on again.
//
// COND      {path, op, value} | {all: [cond...]} | {any: [cond...]} | {not: cond}
//   op        eq | ne | lt | le | gt | ge | in | truthy | falsy | soon
//   soon      the value is a time (unix ms) at most `value` ms in the future (0 <= v - now <= value)
//   A value that is absent or null is NOT KNOWN, and every op on it is false â€” including ne,
//   in and falsy. ("Unknown" never raises an alert.) Use falsy (false, 0 or "") rather than
//   {not: {.. truthy}} when unknown must not count. `in` takes a list in `value`.
//   `all` of an empty list is true, `any` of an empty list is false.
//   Numbers compare numerically; everything else with strict equality (eq/ne/in only).
//
// TIME      Evaluate on every state change and at least every 250 ms (for `for` and `ttl`).

export function getPath(state, path) {
  let v = state;
  for (const k of path.split(".")) {
    if (v == null || typeof v !== "object") return undefined;
    v = v[k];
  }
  return v;
}

/** True when cond holds for state. */
export function test(cond, state, now = Date.now()) {
  if (!cond) return true;
  if (cond.all) return cond.all.every((c) => test(c, state, now));
  if (cond.any) return cond.any.some((c) => test(c, state, now));
  if (cond.not) return !test(cond.not, state, now);
  const v = getPath(state, cond.path);
  if (v == null) return false;
  const w = cond.value;
  switch (cond.op) {
    case "eq": return v === w;
    case "ne": return v !== w;
    case "lt": return typeof v === "number" && v < w;
    case "le": return typeof v === "number" && v <= w;
    case "gt": return typeof v === "number" && v > w;
    case "ge": return typeof v === "number" && v >= w;
    case "in": return Array.isArray(w) && w.includes(v);
    case "truthy": return !!v;
    case "falsy": return v === false || v === 0 || v === "";
    case "soon": return typeof v === "number" && v - now >= 0 && v - now <= w;
    default: return false;
  }
}

const matchOne = (spec, v) => spec === undefined || (Array.isArray(spec) ? spec.includes(v) : spec === v);

/**
 * An evaluator over a ruleset. step(state, now) returns the alerts that changed:
 * [{id, key, sev, on, text, args, at, ttl}]. active() lists those on.
 */
export function createEvaluator(rules) {
  const st = new Map(); // id â†’ {since, on, latched, offAt, coolUntil, prev, alert}
  const out = (r, s, on, now, args) => {
    const alert = {
      id: r.id || r.key, key: r.key, sev: r.sev, on, text: fill(r.text, args), i18n: r.i18n || null,
      args, at: now, ttl: r.edge ? (r.ttl || 5000) : (r.ttl || 0),
    };
    if (on) s.alert = alert;
    return on ? alert : { ...(s.alert || alert), on: false, at: now };
  };

  function step(state, now = Date.now()) {
    const changes = [];
    for (const r of rules) {
      const id = r.id || r.key;
      let s = st.get(id);
      if (!s) st.set(id, (s = { since: 0, on: false, latched: false, offAt: 0, coolUntil: 0, prev: undefined, seen: false }));

      // A momentary alert's time is up: it turns off, but a level rule stays latched.
      if (s.on && s.offAt && now >= s.offAt) {
        s.on = false; s.offAt = 0; s.coolUntil = now + (r.cooldown || 0);
        changes.push(out(r, s, false, now));
      }

      if (r.edge) {
        const v = getPath(state, r.edge.path);
        const had = s.seen;
        const prev = s.prev;
        s.prev = v; s.seen = true;
        if (!had || v === prev || v == null || prev == null) continue;
        if (!matchOne(r.edge.from, prev) || !matchOne(r.edge.to, v)) continue;
        if (r.when && !test(r.when, state, now)) continue;
        if (now < s.coolUntil) continue;
        const args = readArgs(r, state);
        if (s.on) changes.push(out(r, s, false, now));
        s.on = true; s.offAt = now + (r.ttl || 5000);
        changes.push(out(r, s, true, now, args));
        continue;
      }

      const w = test(r.when, state, now);
      const engaged = s.on || s.latched;
      if (!engaged) {
        if (!w) { s.since = 0; continue; }
        if (!s.since) s.since = now;
        if (now - s.since < (r.for || 0) || now < s.coolUntil) continue;
        s.latched = true; s.on = true; s.offAt = r.ttl ? now + r.ttl : 0;
        changes.push(out(r, s, true, now, readArgs(r, state)));
      } else {
        const release = r.clear ? test(r.clear, state, now) : !w;
        if (!release) continue;
        s.latched = false; s.since = 0;
        if (s.on) {
          s.on = false; s.offAt = 0; s.coolUntil = now + (r.cooldown || 0);
          changes.push(out(r, s, false, now));
        }
      }
    }
    return changes;
  }

  return {
    step,
    active: () => [...st.values()].filter((s) => s.on).map((s) => s.alert),
    reset() { st.clear(); },
  };
}

function readArgs(r, state) {
  const args = {};
  for (const k in r.args || {}) args[k] = getPath(state, r.args[k]) ?? null;
  return args;
}
export function fill(text, args) {
  return String(text || "").replace(/\{(\w+)\}/g, (_, k) => (args && args[k] != null ? args[k] : ""));
}
