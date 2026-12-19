// Stations (data/stations.json) and following the game.
// Each station may have a `context` condition (rules.js syntax) and a prio; the matching
// station with the highest prio is what the game suggests. With "follow the game" on, the deck
// shows it whenever the suggestion CHANGES; a station the player picks by hand sticks until
// then. Following only changes what is shown: it never presses anything.
import { emitter, kv } from "./util.js";
import { test } from "./rules.js";
import { tr } from "./i18n.js";

const SETTLE_MS = 700; // a context must hold this long before the deck follows it

export function createStations({ store, settings, send }) {
  const ev = emitter();
  let list = [];
  let current = kv.get("station", null);
  let suggested = null, pending = null, timer = 0;

  function evaluate() {
    let best = null;
    for (const st of list) if (st.context && test(st.context, store.state) && (!best || (st.prio || 0) > (best.prio || 0))) best = st;
    const id = best ? best.id : null;
    if (id === pending) return;
    pending = id;
    clearTimeout(timer);
    timer = setTimeout(() => {
      if (pending === suggested) return;
      suggested = pending;
      ev.emit("suggested", suggested);
      if (suggested && settings.get("follow") && suggested !== current) select(suggested, false);
    }, SETTLE_MS);
  }

  function select(id, manual = true, { save = true } = {}) {
    if (!list.find((s) => s.id === id) || id === current) { if (manual) ev.emit("manual", id); return; }
    current = id;
    if (save) kv.set("station", id);
    send({ t: "view", station: id });
    ev.emit("change", { id, manual });
  }

  for (const p of ["me.loco", "me.role", "me.op", "ship.q.state", "me"]) store.on(p, evaluate);
  settings.on("follow", (on) => { if (on && suggested && suggested !== current) select(suggested, false); });

  return {
    on: ev.on,
    load(json) {
      list = (json && json.stations) || [];
      for (const s of list) { s.name = tr(s, "label"); s.shortName = tr(s, "short") || s.name; }
      if (!list.find((s) => s.id === current)) current = list[0] ? list[0].id : null;
      evaluate();
    },
    get list() { return list; },
    get current() { return list.find((s) => s.id === current) || null; },
    get suggested() { return suggested; },
    /** True when the shown station is the one the game suggests (for a "following" indicator). */
    get following() { return !!settings.get("follow") && suggested != null && suggested === current; },
    select,
    step(d) { const i = list.findIndex((s) => s.id === current); const n = list[(i + d + list.length) % list.length]; if (n) select(n.id, true); },
    relabel() { for (const s of list) { s.name = tr(s, "label"); s.shortName = tr(s, "short") || s.name; } },
  };
}
