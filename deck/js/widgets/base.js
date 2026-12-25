// The widget model: theme-independent logic behind each widget kind.
//
// A kind is defined with defineWidget({kind, title, paths, actions, derive, describe, tick, absent, why}):
//   paths      state paths it reads (the model updates when any of them change)
//   actions    (spec) → {key: actionId}   the actions it offers, by role
//   derive     (get, spec, model) → plain object of derived values (the model's `value`)
//   describe   (value, model) → generic description used by the base view (see base-views)
//   tick       ms: also recompute on a timer (countdowns)
//   absent     (get, spec) → true when the ship has no such thing (no quantum drive, no
//              shields): the deck leaves the widget out. Unknown is never absent.
//   why        (get, key, spec) → a reason word key ("seat", "scan") when the game refuses
//              that action right now; the view shows the word (value.act[key].why)
//
// createModel(kind, spec, ctx) gives the object every view receives:
//   model.kind, .spec, .title, .size, .prio
//   model.value          the derived values (plus value.live: telemetry is live, value.act)
//   model.value.act[key] {on, trans, assumed, known} live state of each offered action
//   model.actions[key]   {id, label, short, icon, tone, mode, ms, keys, missing, guard}
//   model.on(fn)         fn(value, prev) now and on every change; returns unsubscribe
//   model.absent         the ship has no such thing (see `absent`)
//   model.refresh()      recompute now (a view's own choice changed what derive returns)
//   model.press(key, ph) one press of that action (key or raw action id)
//   model.hold(key)      `down` now; returns release()
//   model.commit(key)    one press for a confirm-style gesture (actions.commit: a hold action
//                        is held for its ms)
//   model.destroy()
import { tr, t } from "../core/i18n.js";

const kinds = new Map();
export const defineWidget = (def) => { kinds.set(def.kind, def); return def; };
export const widgetKinds = () => [...kinds.keys()];
export const widgetDef = (kind) => kinds.get(kind);

export function createModel(kind, spec, ctx) {
  const def = kinds.get(kind) || kinds.get("actions");
  const { store, actions } = ctx;
  const listeners = new Set();
  const unsubs = [];
  const ids = def.actions ? def.actions(spec, ctx) : {};
  const handles = {};
  for (const key in ids) {
    const id = ids[key];
    if (!id) continue;
    const a = actions.get(id);
    handles[key] = {
      key, id, label: tr(a, "label"), short: tr(a, "short") || tr(a, "label"), icon: a.icon || "dot",
      tone: a.tone || "neutral", mode: a.mode || "tap", ms: a.ms || 0, keys: a.keys || "", missing: !!a.missing,
      guard: a.tone === "danger" ? { mode: "arm", ms: 700, release: true } : null,
    };
  }
  const model = {
    kind: def.kind, spec, size: spec.size || "m", prio: spec.prio || 2,
    title: spec.title ? tr({ label: spec.title, i18n: spec.i18n }, "label") : t(def.title || "w." + def.kind),
    actions: handles,
    value: {},
    absent: false,
    on(fn) { listeners.add(fn); try { fn(model.value, null); } catch (e) { console.error(e); } return () => listeners.delete(fn); },
    refresh() { lastJson = ""; recompute(); },
    press(key, ph = "tap") { const id = handles[key]?.id || key; return actions.press(id, ph); },
    hold(key) { return actions.hold(handles[key]?.id || key); },
    commit(key) { return actions.commit(handles[key]?.id || key); },
    describe() { return def.describe ? def.describe(model.value, model) : { buttons: Object.keys(handles) }; },
    destroy() { for (const u of unsubs) u(); listeners.clear(); },
  };
  const get = (p) => store.get(p);
  let lastJson = "";
  function recompute() {
    const v = def.derive ? def.derive(get, spec, model) : {};
    // live: the game's telemetry flows AND this deck hears the core (a dropped link is stale)
    v.live = get("link.telemetry") === "live" && (get("deck.link") ?? "open") === "open";
    v.act = {};
    for (const key in handles) {
      const st = actions.state(handles[key].id);
      const why = def.why ? def.why(get, key, spec) : null;
      v.act[key] = why ? { ...st, why: t("why." + why) } : st;
    }
    // a thing the ship doesn't have; while not live nothing is known, so nothing is absent
    model.absent = !!(def.absent && v.live && def.absent(get, spec));
    const json = JSON.stringify(v) + model.absent;
    if (json === lastJson) return;
    lastJson = json;
    const prev = model.value;
    model.value = v;
    for (const fn of listeners) { try { fn(v, prev); } catch (e) { console.error(e); } }
  }
  // Re-derive when anything it reads changes; action states may read other paths, so the
  // model also listens to `assumed` and the roots its actions' states live under.
  const paths = new Set([...(def.paths || []), "link.telemetry", "deck.link", "assumed"]);
  for (const key in handles) {
    const st = actions.get(handles[key].id).state;
    if (st && st.path) paths.add(st.path);
  }
  for (const p of paths) unsubs.push(store.on(p, recompute));
  unsubs.push(actions.on("catalog", recompute));
  if (def.tick) { const timer = setInterval(recompute, def.tick); unsubs.push(() => clearInterval(timer)); }
  recompute();
  return model;
}

// Helpers shared by the kinds.
export const num = (v) => (typeof v === "number" && Number.isFinite(v) ? v : null);
export const bool = (v) => (v == null ? null : !!v);
