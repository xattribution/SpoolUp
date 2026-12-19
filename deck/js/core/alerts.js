// Active alerts (PROTOCOL §6). The core (or the demo, which runs the same rules.js over
// data/alerts.json) sends `alert` messages; this keeps the list, ordered by severity then
// time, expires momentary alerts after their ttl, and remembers which the player dismissed.
//   alerts.list()        visible alerts, most severe first (dismissed and hidden ones left out)
//   alerts.top()         the highest severity among visible alerts, or null
//   alerts.on("change", fn(list))      alerts.on("raise", fn(alert))   (a new one turned on)
//   alerts.ack(id)       dismiss here and tell the core (`ack-alert`)
// Per-severity preferences (Settings → Alerts) decide what shows; sound and vibration follow
// the theme's presenter, which also reads them.
import { emitter } from "./util.js";
import { tr } from "./i18n.js";
import { fill } from "./rules.js";

export const SEV = { info: 0, caution: 1, warning: 2, critical: 3 };

export function createAlerts({ settings, send }) {
  const ev = emitter();
  const active = new Map(); // id → alert
  const acked = new Set();
  const timers = new Map();

  const pref = (sev) => (settings.get("alerts") || {})[sev] || { show: true, sound: true, vibrate: true };
  const visible = () => [...active.values()]
    .filter((a) => !acked.has(a.id) && pref(a.sev).show)
    .sort((a, b) => SEV[b.sev] - SEV[a.sev] || b.at - a.at);
  const changed = () => ev.emit("change", visible());

  function set(a, quiet = false) {
    clearTimeout(timers.get(a.id));
    if (!a.on) { active.delete(a.id); acked.delete(a.id); changed(); return; }
    const isNew = !active.has(a.id);
    const alert = { ...a, label: tr({ text: fill(a.text, a.args), i18n: localized(a) }, "text") };
    active.set(a.id, alert);
    acked.delete(a.id);
    if (a.ttl > 0) timers.set(a.id, setTimeout(() => { active.delete(a.id); changed(); }, a.ttl));
    if (isNew && !quiet && pref(a.sev).show) ev.emit("raise", alert);
    changed();
  }
  // An alert's i18n texts may hold {args} too.
  function localized(a) {
    if (!a.i18n) return null;
    const out = {};
    for (const l in a.i18n) out[l] = fill(a.i18n[l], a.args);
    return out;
  }

  settings.on("alerts", changed);
  return {
    on: ev.on,
    list: visible,
    all: () => [...active.values()],
    top() { const l = visible(); return l.length ? l[0].sev : null; },
    pref,
    /** The whole active list (from a `snap`). */
    reset(list) {
      for (const t of timers.values()) clearTimeout(t);
      timers.clear(); active.clear();
      for (const a of list || []) if (a.on !== false) set({ ...a, on: true }, true);
      changed();
    },
    set,
    ack(id) { acked.add(id); send({ t: "ack-alert", id }); changed(); },
  };
}
