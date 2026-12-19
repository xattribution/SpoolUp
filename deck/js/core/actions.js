// The action catalog (PROTOCOL §5) and the one way the deck presses anything.
//
//   actions.get(id)          the catalog entry (a stand-in with a readable label if unknown)
//   actions.state(id)        live state of a toggle: {on: true|false|null, trans, assumed, known}
//   actions.press(id, ph)    sends ONE `act` and resolves with the ack: {ok, via, err}
//   actions.hold(id)         `down` now; returns release() which sends `up` exactly once
//   actions.commit(id)       one deliberate press for a confirm-style gesture (slide to
//                            confirm, hold to fill): see below
//
// One call is one message: nothing here repeats, chains or times a press. Holds are let go
// when the pointer is canceled, the page is hidden or loses focus, or the socket drops.
//
// How a gesture maps to phases. The core (PROTOCOL §5) sends a `hold` action to the game path
// as ONE trigger at `up`, held for as long as `down`..`up` lasted; on the keys path `down` and
// `up` are the key going down and up. A plain `tap` of a hold action is a press with no
// duration, which for some actions (quantum engage: Star Citizen wants the key HELD) does
// little. So:
//   - a control the player holds (mode "hold")   → hold(): `down` at the touch, `up` at release
//   - a confirm-style gesture (slide, hold-to-fill) on a `hold` action → commit(): `down` when
//     the gesture commits and `up` after the catalog's `ms` (800 ms if it has none). That timer
//     only ends the one press the player just made; it never starts one. Losing the page,
//     focus or the connection sends the `up` at once.
//   - a confirm-style gesture on a `timed` or `tap` action → commit() is a plain `tap` (the
//     core gives a `timed` action its duration itself).
import { emitter } from "./util.js";
import { getPath } from "./rules.js";
import { tr } from "./i18n.js";

const TRANSITIONS = new Set(["lowering", "raising", "deploying", "retracting"]);
export const COMMIT_MS = 800;

function humanize(id) {
  return id.replace(/^(v_|pc_|ui_)/, "").replace(/_/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
}

// (timers: a fake clock for tests; the default wraps the globals, which browsers won't let
// run as another object's methods)
export function createActions({ send, store, feedback, timers = { set: (fn, ms) => setTimeout(fn, ms), clear: (id) => clearTimeout(id) } }) {
  const ev = emitter();
  const catalog = new Map();
  const pending = new Map(); // n → {id, ph, resolve, timer}
  const holds = new Map();   // id → count of holders
  const commits = new Map(); // id → {timer, release}
  const gens = new Map();    // id → which holding of it is current
  let n = 0, gen = 0;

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
      // A toggle the game doesn't report (helmet, flashlight, port locks): SpoolUp's guess after
      // a flip drifts from the game (the player uses the key too, the game resets it), so it is
      // a plain key, with no on/off. Only an explicit action ("lock all ports", set: true) shows
      // its guess: after SpoolUp's own press of it the group is where it put it.
      if (!("set" in spec)) return { on: null, trans: false, assumed: false, known: false, stateless: true };
      const v = getPath(store.state, "assumed." + spec.assumed);
      const on = v == null ? null : !!v === !!spec.set;
      return { on, trans: false, assumed: true, known: v != null };
    }
    const v = getPath(store.state, spec.path);
    if (v == null) return { on: null, trans: false, assumed: false, known: false };
    if (Array.isArray(spec.na) && spec.na.includes(v)) return { on: null, trans: false, assumed: false, known: true, na: true, value: v };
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
      const timer = timers.set(() => { pending.delete(k); const r = { id, ph, ok: false, err: "timeout" }; ev.emit("ack", r); resolve(r); }, 4000);
      pending.set(k, { id, ph, resolve, timer });
    });
  }

  function onAck(msg) {
    const p = pending.get(msg.n);
    if (!p) return;
    pending.delete(msg.n);
    timers.clear(p.timer);
    const r = { id: p.id, ph: p.ph, ok: !!msg.ok, via: msg.via || null, err: msg.err || null };
    if (!r.ok && p.ph !== "up") feedback?.("refused", p.id, r);
    ev.emit("ack", r);
    p.resolve(r);
  }

  /** `down` now (unless this action is already held); release() sends `up` exactly once. */
  function hold(id, opts = {}) {
    holds.set(id, (holds.get(id) || 0) + 1);
    const first = holds.get(id) === 1;
    if (first) gens.set(id, ++gen);
    const mine = gens.get(id);
    const result = first ? press(id, "down", opts) : Promise.resolve({ id, ph: "down", ok: true, dup: true });
    let done = false;
    const release = () => {
      if (done) return;
      done = true;
      // already let go (releaseAll, or the core released it), maybe held again since
      if (!holds.has(id) || gens.get(id) !== mine) return;
      const c = (holds.get(id) || 1) - 1;
      if (c <= 0) { holds.delete(id); press(id, "up", { quiet: true }); }
      else holds.set(id, c);
    };
    release.result = result;
    return release;
  }

  /**
   * One press for a confirm-style gesture. A `hold` action gets `down` now and `up` after its
   * `ms` (COMMIT_MS without one); anything else is one `tap`. A second commit of the same
   * action while the first is still down is ignored (no duplicate). Resolves with the ack of
   * the press (the `down`, or the `tap`).
   */
  function commit(id) {
    const a = get(id);
    if (a.mode !== "hold") return press(id, "tap");
    if (commits.has(id) || holds.has(id)) return Promise.resolve({ id, ph: "down", ok: false, err: "busy", dup: true });
    const release = hold(id);
    // This timer only lets go of the press made just above: one press with a duration.
    const timer = timers.set(() => finish(id), a.ms > 0 ? a.ms : COMMIT_MS);
    commits.set(id, { timer, release });
    return release.result;
  }
  function finish(id) {
    const c = commits.get(id);
    if (!c) return;
    commits.delete(id);
    timers.clear(c.timer);
    c.release();
  }

  function releaseAll() {
    for (const id of [...commits.keys()]) finish(id);
    for (const id of holds.keys()) press(id, "up", { quiet: true });
    holds.clear(); gens.clear();
    ev.emit("released-all");
  }
  // Releases always go through: losing the page, focus or the connection lets go of holds.
  if (typeof document !== "undefined") document.addEventListener("visibilitychange", () => { if (document.hidden) releaseAll(); });
  if (typeof window !== "undefined") { window.addEventListener("blur", releaseAll); window.addEventListener("pagehide", releaseAll); }

  return {
    load, get, state, press, hold, commit, releaseAll, onAck,
    has: (id) => catalog.has(id),
    label: (id) => tr(get(id), "label"),
    short: (id) => { const a = get(id); return tr(a, "short") || tr(a, "label"); },
    on: ev.on,
    /** Is this action held down right now (a hold or a commit)? */
    isDown: (id) => holds.has(id),
    /** The core let go of a hold (focus lost, timeout): forget it so the next touch starts fresh. */
    released(id) {
      const c = commits.get(id);
      if (c) { commits.delete(id); timers.clear(c.timer); }
      holds.delete(id); gens.delete(id); ev.emit("released", id);
    },
    get size() { return catalog.size; },
  };
}
