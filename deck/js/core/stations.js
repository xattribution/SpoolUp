// Stations (data/stations.json) and following the game.
// Each station may have a `context` condition (rules.js syntax) and a prio; the matching
// station with the highest prio is what the game suggests. A context with `hold` (ms) keeps
// counting as matched that long after it stopped holding (FIGHT between two hits). With
// "follow the game" on, the deck shows the suggestion whenever it CHANGES; a station the
// player picks by hand sticks until then, and for MANUAL_MS whatever changes, so a hit never
// takes the deck away from a station just tapped. A station's `was` lists the ids it replaced, so a
// saved or linked old id lands on it. Following only changes what is shown: it never presses
// anything.
import { emitter, kv } from "./util.js";
import { test } from "./rules.js";
import { tr } from "./i18n.js";

const SETTLE_MS = 700; // a context must hold this long before the deck follows it
const MANUAL_MS = 10000; // a station picked by hand stays at least this long

export function createStations({ store, settings, send }) {
  const ev = emitter();
  let list = [];
  let json = {};
  let current = kv.get("station", null);
  let suggested = null, pending = null, timer = 0, holdTimer = 0, pickedAt = -Infinity;
  const lastTrue = new Map(); // station id → when its context last held (for `hold`)

  /** The station an id names: its own, or the one that replaced it. */
  function resolve(id) {
    if (!id) return null;
    return list.find((s) => s.id === id) || list.find((s) => (s.was || []).includes(id)) || null;
  }

  function evaluate() {
    const now = Date.now();
    let best = null, nextExpiry = 0;
    for (const st of list) {
      if (!st.context) continue;
      let on = test(st.context, store.state);
      if (on) lastTrue.set(st.id, now);
      else if (st.hold && lastTrue.has(st.id)) {
        const left = lastTrue.get(st.id) + st.hold - now;
        if (left > 0) { on = true; nextExpiry = nextExpiry ? Math.min(nextExpiry, left) : left; }
        else lastTrue.delete(st.id);
      }
      if (on && (!best || (st.prio || 0) > (best.prio || 0))) best = st;
    }
    clearTimeout(holdTimer);
    if (nextExpiry) holdTimer = setTimeout(evaluate, nextExpiry + 20);
    const id = best ? best.id : null;
    if (id === pending) return;
    pending = id;
    clearTimeout(timer);
    timer = setTimeout(() => {
      if (pending === suggested) return;
      suggested = pending;
      ev.emit("suggested", suggested);
      if (Date.now() - pickedAt < MANUAL_MS) return;
      if (suggested && settings.get("follow") && suggested !== current) select(suggested, false);
    }, SETTLE_MS);
  }

  function select(id, manual = true, { save = true } = {}) {
    const st = resolve(id);
    if (st && manual) pickedAt = Date.now();
    if (!st || st.id === current) { if (manual && st) ev.emit("manual", st.id); return; }
    current = st.id;
    if (save) kv.set("station", st.id);
    send({ t: "view", station: st.id });
    ev.emit("change", { id: st.id, manual });
  }

  for (const p of ["me.loco", "me.role", "me.op", "ship.q.state", "ship.ann.hit", "ship.ann.misl", "me"]) store.on(p, evaluate);
  settings.on("follow", (on) => { if (on && suggested && suggested !== current) select(suggested, false); });

  return {
    on: ev.on,
    load(j) {
      json = j || {};
      list = json.stations || [];
      for (const s of list) { s.name = tr(s, "label"); s.shortName = tr(s, "short") || s.name; }
      const st = resolve(current);
      current = st ? st.id : list[0] ? list[0].id : null;
      evaluate();
    },
    get list() { return list; },
    get current() { return list.find((s) => s.id === current) || null; },
    get suggested() { return suggested; },
    /** The quick bar's actions ({seat, foot}) and the lamp shortcuts, from stations.json. */
    get quickbar() { return json.quickbar || { seat: [], foot: [] }; },
    get shortcuts() { return json.shortcuts || {}; },
    /** True when the shown station is the one the game suggests (for a "following" indicator). */
    get following() { return !!settings.get("follow") && suggested != null && suggested === current; },
    resolve,
    select,
    step(d) { const i = list.findIndex((s) => s.id === current); const n = list[(i + d + list.length) % list.length]; if (n) select(n.id, true); },
    relabel() { for (const s of list) { s.name = tr(s, "label"); s.shortName = tr(s, "short") || s.name; } },
  };
}
