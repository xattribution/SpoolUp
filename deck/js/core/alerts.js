// Active alerts (PROTOCOL §6). The core (or the demo, which runs the same rules.js over
// data/alerts.json) sends `alert` messages; this keeps the list, ordered by severity then
// time, expires momentary alerts after their ttl, and remembers what the player did to them.
//   alerts.list()        visible alerts, most severe first (dismissed and hidden ones left out);
//                        each has `silenced` (the player quieted it) and `latched` (ttl 0:
//                        it shows until its condition clears)
//   alerts.top()         the highest severity among visible alerts, or null
//   alerts.loud()        the highest severity among visible alerts not silenced, or null
//   alerts.on("change", fn(list))      alerts.on("raise", fn(alert))   (a new one turned on)
//   alerts.silence(id)   stop its sound, vibration and flashing; it stays listed while its
//                        condition holds (a master caution press)
//   alerts.ack(id)       dismiss: a momentary alert goes away here and the core is told
//                        (`ack-alert`); a latched alert whose condition still holds can't go
//                        away, so it is silenced instead and stays, quietly
// Per-severity preferences (Settings → Alerts) decide what shows; sound and vibration follow
// the theme's presenter, which also reads them. An alert that comes back, or comes back worse,
// is loud again.
import { emitter } from "./util.js";
import { tr } from "./i18n.js";
import { fill } from "./rules.js";

export const SEV = { info: 0, caution: 1, warning: 2, critical: 3 };

export function createAlerts({ settings, send }) {
  const ev = emitter();
  const active = new Map(); // id → alert
  const acked = new Set();
  const silenced = new Set();
  const timers = new Map();

  const pref = (sev) => (settings.get("alerts") || {})[sev] || { show: true, sound: true, vibrate: true };
  const visible = () => [...active.values()]
    .filter((a) => !acked.has(a.id) && pref(a.sev).show)
    .map((a) => ({ ...a, silenced: silenced.has(a.id) }))
    .sort((a, b) => SEV[b.sev] - SEV[a.sev] || b.at - a.at);
  const changed = () => ev.emit("change", visible());

  function set(a, quiet = false) {
    clearTimeout(timers.get(a.id));
    if (!a.on) { active.delete(a.id); acked.delete(a.id); silenced.delete(a.id); changed(); return; }
    const old = active.get(a.id);
    const isNew = !old;
    const alert = { ...a, latched: !(a.ttl > 0), label: tr({ text: fill(a.text, a.args), i18n: localized(a) }, "text") };
    active.set(a.id, alert);
    acked.delete(a.id);
    if (isNew || SEV[a.sev] > SEV[old.sev]) silenced.delete(a.id);
    if (a.ttl > 0) timers.set(a.id, setTimeout(() => { active.delete(a.id); silenced.delete(a.id); changed(); }, a.ttl));
    if (isNew && !quiet && pref(a.sev).show) ev.emit("raise", { ...alert, silenced: false });
    changed();
  }
  // An alert's i18n texts may hold {args} too.
  function localized(a) {
    if (!a.i18n) return null;
    const out = {};
    for (const l in a.i18n) out[l] = fill(a.i18n[l], a.args);
    return out;
  }
  function silence(id) {
    if (!active.has(id) || silenced.has(id)) return;
    silenced.add(id);
    ev.emit("silence", id);
    changed();
  }

  settings.on("alerts", changed);
  return {
    on: ev.on,
    list: visible,
    all: () => [...active.values()],
    top() { const l = visible(); return l.length ? l[0].sev : null; },
    loud() { const l = visible().filter((a) => !a.silenced); return l.length ? l[0].sev : null; },
    pref,
    /** The whole active list (from a `snap`). */
    reset(list) {
      for (const t of timers.values()) clearTimeout(t);
      timers.clear();
      const keep = new Set((list || []).map((a) => a.id));
      for (const id of [...silenced]) if (!keep.has(id)) silenced.delete(id);
      active.clear();
      for (const a of list || []) if (a.on !== false) set({ ...a, on: true }, true);
      changed();
    },
    set,
    silence,
    ack(id) {
      const a = active.get(id);
      if (!a) return;
      if (a.latched) { silence(id); return; }
      acked.add(id); silenced.delete(id);
      send({ t: "ack-alert", id });
      changed();
    },
  };
}
