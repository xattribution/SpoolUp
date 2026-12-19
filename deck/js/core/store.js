// The live state tree (PROTOCOL §4) with path subscriptions.
//
//   store.get("ship.gear")              read a value (undefined/null = not known)
//   store.on("ship.gear", fn)           fn(value, path) when that value may have changed
//   store.on("ship.*", fn) / on("ship") the same for a whole subtree
//   store.on("*", fn)                   anything changed
//
// A listener on "ship.gear" also fires when "ship" itself is replaced or removed, since that
// changes ship.gear too. Changes are collected and delivered once per animation frame, so ten
// patches inside one frame cost one update; widgets then write only what changed.

const split = (p) => (p === "" || p === "*" ? [] : p.split("."));

export function createStore() {
  let state = {};
  const listeners = new Map(); // path → Set(fn)
  let dirty = new Set();
  let all = false; // a snap: every listener fires
  let queued = false;

  function get(path, root = state) {
    let v = root;
    for (const k of split(path)) {
      if (v == null || typeof v !== "object") return undefined;
      v = v[k];
    }
    return v;
  }

  function setPath(path, value) {
    const keys = split(path);
    if (!keys.length) { state = value && typeof value === "object" ? value : {}; return; }
    let o = state;
    for (let i = 0; i < keys.length - 1; i++) {
      const k = keys[i];
      if (o[k] == null || typeof o[k] !== "object") {
        if (value === null) return; // removing below something already absent
        o[k] = /^\d+$/.test(keys[i + 1]) ? [] : {};
      }
      o = o[k];
    }
    const last = keys[keys.length - 1];
    if (value === null) { if (Array.isArray(o)) o[last] = null; else delete o[last]; }
    else o[last] = value;
  }

  function schedule() {
    if (queued) return;
    queued = true;
    // Hidden pages get no animation frames; a timer keeps the model current for the return.
    if (document.hidden) setTimeout(flush, 100);
    else requestAnimationFrame(flush);
  }

  function matches(lp, changed) {
    if (lp === "") return true;
    for (const c of changed) {
      if (c === lp || c.startsWith(lp + ".") || lp.startsWith(c + ".") || c === "") return true;
    }
    return false;
  }

  function flush() {
    queued = false;
    const changed = dirty, wasAll = all;
    dirty = new Set(); all = false;
    if (!changed.size && !wasAll) return;
    for (const [lp, fns] of listeners) {
      if (!wasAll && !matches(lp, changed)) continue;
      const v = lp === "" ? state : get(lp);
      for (const fn of [...fns]) { try { fn(v, lp); } catch (e) { console.error(e); } }
    }
  }

  return {
    get,
    get state() { return state; },
    /** Replace the whole tree (a `snap`). */
    snap(s) { state = s && typeof s === "object" ? structuredClone(s) : {}; all = true; schedule(); },
    /** Apply a `p` patch: {"ship.gear": "down", "ship.q": null, ...}. */
    patch(d) {
      for (const path in d) {
        const v = d[path];
        setPath(path, v && typeof v === "object" ? structuredClone(v) : v);
        dirty.add(path);
      }
      schedule();
    },
    on(path, fn) {
      const lp = path === "*" ? "" : path.replace(/\.\*$/, "");
      if (!listeners.has(lp)) listeners.set(lp, new Set());
      listeners.get(lp).add(fn);
      return () => { const set = listeners.get(lp); set?.delete(fn); if (set && !set.size) listeners.delete(lp); };
    },
    /** Deliver pending changes now (tests, screenshots). */
    flush,
  };
}
