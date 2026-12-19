// The action catalog (PROTOCOL §5) and the one way the deck presses anything.
//
//   actions.get(id)          the catalog entry (a stand-in with a readable label if unknown)
//   actions.state(id)        live state of a toggle: {on: true|false|null, trans, assumed}
//   actions.press(id, ph)    sends ONE `act` and resolves with the ack: {ok, via, err}
//   actions.hold(id)         `down` now; returns release() which sends `up` exactly once
//
// One call is one message: nothing here repeats, chains or times a press. Holds are let go
// when the pointer is canceled, the page is hidden or loses focus, or the socket drops.
import { emitter } from "./util.js";
import { getPath } from "./rules.js";
import { tr } from "./i18n.js";

const TRANSITIONS = new Set(["lowering", "raising", "deploying", "retracting"]);

function humanize(id) {
  return id.replace(/^(v_|pc_|ui_)/, "").replace(/_/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
}

export function createActions({ send, store, feedback }) {
  const ev = emitter();
  const catalog = new Map();
  const pending = new Map(); // n → {id, ph, resolve, timer}
  const holds = new Map();   // id → count of holders
  let n = 0;

  function load(list) {
    const arr = Array.isArray(list) ? list : list?.actions || [];
    catalog.clear();
    for (const a of arr) if (a && a.id) catalog.set(a.id, a);
    ev.emit("catalog");
  }

  function get(id) {
    return catalog.get(id) || { id, label: humanize(id), short: humanize(id), mode: "tap", tone: "neutral", missing: true };
  }

  function state(id) {
    const a = catalog.get(id);
    const spec = a && a.state;
    if (!spec) return { on: null, trans: false, assumed: false, known: false, stateless: true };
    if (spec.assumed) {
      const v = getPath(store.state, "assumed." + spec.assumed);
      return { on: v == null ? null : !!v, trans: false, assumed: true, known: v != null };
    }
    const v = getPath(store.state, spec.path);
    if (v == null) return { on: null, trans: false, assumed: false, known: false };
    const on = Array.isArray(spec.on) ? spec.on.includes(v) : spec.on !== undefined ? v === spec.on : v === true || v === 1;
    return { on, trans: TRANSITIONS.has(v), assumed: false, known: true, value: v };
  }

  function press(id, ph = "tap", opts = {}) {
    const k = ++n;
    const ok = send({ t: "act", id, ph, n: k });
    if (ph !== "up" && !opts.quiet) feedback?.("press", id);
    ev.emit("press", { id, ph, n: k });
    if (!ok) {
      const r = { id, ph, ok: false, err: "offline" };
      if (ph !== "up") { feedback?.("refused", id, r); ev.emit("ack", r); }
      return Promise.resolve(r);
    }
    return new Promise((resolve) => {
      const timer = setTimeout(() => { pending.delete(k); const r = { id, ph, ok: false, err: "timeout" }; ev.emit("ack", r); resolve(r); }, 4000);
      pending.set(k, { id, ph, resolve, timer });
    });
  }

  function onAck(msg) {
    const p = pending.get(msg.n);
    if (!p) return;
    pending.delete(msg.n);
    clearTimeout(p.timer);
    const r = { id: p.id, ph: p.ph, ok: !!msg.ok, via: msg.via || null, err: msg.err || null };
    if (!r.ok && p.ph !== "up") feedback?.("refused", p.id, r);
    ev.emit("ack", r);
    p.resolve(r);
  }

  function hold(id) {
    holds.set(id, (holds.get(id) || 0) + 1);
    if (holds.get(id) === 1) press(id, "down");
    let done = false;
    return () => {
      if (done) return;
      done = true;
      const c = (holds.get(id) || 1) - 1;
      if (c <= 0) { holds.delete(id); press(id, "up", { quiet: true }); }
      else holds.set(id, c);
    };
  }
  function releaseAll() {
    for (const id of holds.keys()) press(id, "up", { quiet: true });
    holds.clear();
    ev.emit("released-all");
  }
  // Releases always go through: losing the page, focus or the connection lets go of holds.
  document.addEventListener("visibilitychange", () => { if (document.hidden) releaseAll(); });
  window.addEventListener("blur", releaseAll);
  window.addEventListener("pagehide", releaseAll);

  return {
    load, get, state, press, hold, releaseAll, onAck,
    has: (id) => catalog.has(id),
    label: (id) => tr(get(id), "label"),
    short: (id) => { const a = get(id); return tr(a, "short") || tr(a, "label"); },
    on: ev.on,
    /** The core let go of a hold (focus lost, timeout): forget it so the next touch starts fresh. */
    released(id) { holds.delete(id); ev.emit("released", id); },
    get size() { return catalog.size; },
  };
}
