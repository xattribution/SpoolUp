// Deadfront views: status (slot meters), annunciators (the dead-front lamp row), instruments
// (the primary instrument: Steel's tapes and G arc, Brass's chronograph dial), gear (the lever),
// mastermode (interlocked NAV / SCM pushbuttons), ifcs (a bank of illuminated switches).
import { bay, lamp, key, meter, readout, levelTone, tx, isLive, shown } from "./parts.js";
import { SK } from "./skin.js";

export function status(model, api) {
  const { h, t, fmt, setData } = api;
  const b = bay(api, model);
  const compact = !!model.spec.compact;
  const row = h("div", { class: "st-row" });
  const ms = [
    ["hull", t("hull"), "m.hull", (v) => levelTone(v.hull, 0.3, 0.5), 0.3],
    ["shields", t("shields"), "m.shld", (v) => (v.shieldsOn === false ? null : levelTone(v.shields, 0.25, 0.4)), 0.25],
    ["h2", tx(api, "h2"), "m.h2", (v) => levelTone(v.h2, 0.15, 0.3), 0.15],
    ["qt", tx(api, "qtFuel"), "m.qt", (v) => levelTone(v.qt, 0.1, 0.25), 0.1],
    ["boost", t("boost"), null, (v) => (v.boostCrit ? "caution" : null), null],
  ].map(([k, label, short, tone, mark]) => {
    // the four reserves stand as tall slot meters; boost (not a reserve) lies under them
    const hz = compact || k === "boost";
    const m = meter(api, hz ? label : tx(api, short), { h: hz, mark, lamp: k === "boost" });
    if (!hz) api.setAttr(m.el, "title", label);
    return { k, m, tone, hz };
  });
  for (const x of ms) if (!x.hz || compact) row.append(x.m.el);
  const name = h("b", { class: "st-name" });
  if (!compact) b.body.append(name);
  b.body.append(row);
  if (!compact) b.body.append(ms[4].m.el);
  model.on((v0) => {
    // stale: every meter reads unknown (the last values are not shown as live)
    const v = isLive(v0) ? v0 : { ...v0, hull: null, shields: null, h2: null, qt: null, boost: null, boosting: null, boostCrit: false, shieldsOn: null };
    api.setText(name, v.name || "");
    b.tag(v.has || !v.live ? "" : t("noShip"));
    for (const { k, m, tone } of ms) {
      setData(m.el, "hide", (k === "qt" && v.hasQt === false) || (k === "shields" && v.hasShields === false) ? "1" : null);
      const off = k === "shields" && v.shieldsOn === false;
      m.set(off ? 0 : v[k], fmt.percent(off ? null : v[k]), tone(v), off ? tx(api, "flagOff") : null);
      if (m.lamp) m.lamp.set(v.boosting ? "white" : v.boost == null ? "unknown" : "off");
    }
  });
  return b.el;
}

// The ten annunciators as dead-front windows. Dark = nominal; a system that is off shows white,
// minor amber, major red (flashing ones at ≤ 2 Hz unless Calm). The shell sets this row into
// the console's brow; the same row draws from the store when a station has none.
export const ANN = ["pwr", "wpn", "thr", "shld", "cool", "qdrv", "radr", "prox", "hit", "misl"];
const LEVEL = { ok: "off", off: "white", minor: "amber", major: "red" };
export function lampRow(api) {
  const { h, setData } = api;
  const el = h("div", { class: "df-lrow", role: "group", "aria-label": api.t("w.annunciators") });
  const lamps = ANN.map((k) => { const l = lamp(api, tx(api, "an." + k), "an-l"); setData(l.el, "k", k); el.append(l.el); return l; });
  return {
    el, lamps,
    set(list, known) {
      setData(el, "unknown", known ? null : "1");
      list.forEach((l, i) => lamps[i].set(known && l.level ? LEVEL[l.level] : "unknown", known && l.flash));
    },
  };
}
export function annunciators(model, api) {
  const row = lampRow(api);
  row.el.classList.add("df-ann-view");
  model.on((v) => row.set(v.lamps, v.has && isLive(v)));
  return row.el;
}

// ---------- the primary instrument ----------
const RANGES = [300, 600, 1500];
export function instruments(model, api) {
  const { h, t, fmt, setData } = api;
  const b = bay(api, model, "df-primary");
  const compact = !!model.spec.compact;
  const art = SK.art.primary(api, { compact });
  const hdg = readout(api, "in-hdg", t("hdg")), vs = readout(api, "in-vs", "V/S"), ralt = readout(api, "in-ralt", t("ralt"));
  const resetG = key(api, model, "resetG", { label: tx(api, "maxG"), cls: "ky-s" });
  const wow = lamp(api, t("landed"), "in-wow"), air = lamp(api, t("airborne"), "in-air");
  b.body.append(art.el, h("div", { class: "in-foot" }, SK.id === "brass" || compact ? hdg.el : null, vs.el, compact ? null : ralt.el, compact ? null : wow.el, compact ? null : air.el, resetG && resetG.el));
  let range = 300;
  model.on((v) => {
    const live = v.has && isLive(v);
    const sp = (live && v.speed) || 0;
    let want = range;
    if (sp > range * 0.96) want = RANGES.find((r) => r > sp * 1.05) || RANGES[RANGES.length - 1];
    else if (range > RANGES[0] && sp < RANGES[RANGES.indexOf(range) - 1] * 0.7) want = RANGES[RANGES.indexOf(range) - 1];
    if (want !== range) { range = want; art.range(range); }
    art.update({ live, speed: live ? v.speed : null, alt: live && !v.space ? v.alt : null, space: live && v.space, g: live ? v.g : null, gmax: live ? v.gmax : null, vs: live ? v.vs : null, hdg: live ? v.hdg : null });
    hdg.set(fmt.heading(live ? v.hdg : null));
    vs.set(fmt.vspeed(live ? v.vs : null), live && v.vs != null && v.vs < -12 && v.ralt != null && v.ralt < 200 ? "caution" : null);
    ralt.set(fmt.altitude(live && !v.space ? v.ralt : null));
    const landed = live ? v.landed : null;
    wow.set(landed == null ? "unknown" : landed ? "green" : "off");
    air.set(landed == null ? "unknown" : landed ? "off" : "white");
    resetG && resetG.update({ stateless: true }, live && v.gmax != null ? fmt.gforce(v.gmax).v + " G" : "");
    setData(b.el, "unknown", live ? null : "1");
    b.tag(live ? "" : v.live ? t("noShip") : tx(api, "noData"));
  });
  return b.el;
}

/**
 * The landing gear lever: a handle in a gated slot, thrown between UP and DOWN with a flick (or a
 * tap: it throws the other way). Three "down and locked" lamps and an amber TRANSIT lamp.
 * After a throw the handle waits at the commanded end until the game agrees (or ~2.4 s).
 */
export function gear(model, api) {
  const { h, t, fmt, setData, setStyle } = api;
  const b = bay(api, model);
  const a = model.actions.gear;
  const handle = h("span", { class: "lv-h" }, h("i", { class: "lv-stem" }), h("i", { class: "lv-knob" }));
  const lever = h("div", { class: "df-lever", role: "switch", "aria-label": a ? a.label : t("gear") },
    h("span", { class: "lv-lg lv-u", text: t("dep.up") }), h("span", { class: "lv-gate" }, h("i", { class: "lv-slot" }), handle), h("span", { class: "lv-lg lv-d", text: t("dep.down") }));
  const nose = lamp(api, tx(api, "nose"), "gl"), left = lamp(api, tx(api, "left"), "gl"), right = lamp(api, tx(api, "right"), "gl");
  const trans = lamp(api, tx(api, "transit"), "gl-tr");
  const rad = readout(api, "gr-ralt", t("ralt"));
  const vtol = key(api, model, "vtol", { label: "VTOL" });
  const atc = key(api, model, "atc", { label: t("atc") }), dock = key(api, model, "dock", { label: t("dock") });
  b.body.append(h("div", { class: "gr-main" }, lever,
    h("div", { class: "gr-side" }, h("div", { class: "gr-tri" }, nose.el, h("div", { class: "gr-pair" }, left.el, right.el), trans.el), rad.el)),
  h("div", { class: "gr-keys" }, vtol && vtol.el, atc && atc.el, dock && dock.el));

  let cur = null, pending = null, timer = 0;
  const P = () => (pending != null ? pending : cur === "down" || cur === "lowering" ? 1 : cur === "up" || cur === "raising" ? 0 : 0.5);
  let gest = { dir: 1 };
  const place = () => { setStyle(lever, "--p", String(P())); setData(lever, "pos", P() === 1 ? "down" : P() === 0 ? "up" : "mid"); gest.dir = P() === 1 ? -1 : 1; };
  const spring = () => { lever.classList.remove("is-spring"); void lever.offsetWidth; lever.classList.add("is-spring"); };
  if (a) {
    gest = {
      mode: "flick", axis: "y", dist: 46, dir: 1, tap: true, sound: false, haptic: false,
      onProgress: (x) => { lever.classList.add("is-drag"); setStyle(lever, "--p", api.clamp(P() + gest.dir * Math.min(1, x) * 0.7).toFixed(3)); },
      onFire: () => {
        lever.classList.remove("is-drag");
        pending = gest.dir > 0 ? 1 : 0; clearTimeout(timer);
        timer = setTimeout(() => { if (pending != null) { pending = null; spring(); place(); } }, 2400);
        place(); api.sound("lever"); api.haptic("lever");
        model.press("gear");
      },
      onCancel: () => { lever.classList.remove("is-drag"); place(); },
    };
    lever.addEventListener("pointerdown", () => { const r = lever.querySelector(".lv-gate").getBoundingClientRect(); gest.dist = Math.max(32, r.height * 0.36); }, true);
    api.bind(lever, gest);
    api.onAck(a.id, (r) => { if (!r.ok) { pending = null; clearTimeout(timer); spring(); place(); setData(lever, "err", "1"); setTimeout(() => setData(lever, "err", null), 2600); } });
  } else lever.setAttribute("aria-disabled", "true");

  model.on((v) => {
    const g = isLive(v) ? v.gear : null;
    cur = g;
    if (pending != null && ((pending === 1 && (g === "down" || g === "lowering")) || (pending === 0 && (g === "up" || g === "raising")))) { pending = null; clearTimeout(timer); }
    place();
    const moving = g === "lowering" || g === "raising";
    for (const x of [nose, left, right]) x.set(g == null ? "unknown" : g === "down" ? "green" : "off");
    trans.set(g == null ? "unknown" : moving ? "amber" : "off", moving);
    setData(lever, "transit", moving ? "1" : null);
    setData(lever, "unknown", g == null ? "1" : null);
    api.setAttr(lever, "aria-checked", g == null ? "mixed" : String(g === "down" || g === "lowering"));
    rad.set(v.has && isLive(v) && v.nearGround ? fmt.altitude(v.ralt) : null);
    b.tag(!v.has ? (v.live ? t("noShip") : tx(api, "noData")) : v.landed ? t("landed") : "", v.landed ? "ok" : null);
    if (vtol) { setData(vtol.el, "hide", v.hasVtol === false ? "1" : null); vtol.update(shown(v, v.act.vtol)); }
    atc && atc.update({ stateless: true }, ""); dock && dock.update({ stateless: true }, "");
  });
  return b.el;
}

/** Master mode: two interlocked illuminated pushbuttons, NAV and SCM, and a SPOOL lamp. */
export function mastermode(model, api) {
  const { h, setData } = api;
  const b = bay(api, model);
  let cur = null, pend = null, timer = 0, last = model.value;
  const pick = (k) => {
    // a set action: pressing the one already lit still presses (the deck may be behind the game)
    if (k !== cur) { pend = k; clearTimeout(timer); timer = setTimeout(() => { pend = null; draw(); }, 3000); }
    api.sound("detent"); model.press(k); draw();
  };
  const keys = ["nav", "scm"].map((k) => [k, key(api, model, k, { label: k.toUpperCase(), cls: "ky-mm", onFire: () => pick(k), sound: false })]).filter(([, x]) => x);
  const spl = lamp(api, tx(api, "spool"), "mm-sp");
  b.body.append(h("div", { class: "mm-row" }, ...keys.map(([, x]) => x.el), spl.el));
  for (const [k] of keys) api.onAck(model.actions[k].id, (r) => { if (!r.ok && pend === k) { pend = null; draw(); } });
  const draw = () => {
    for (const [k, x] of keys) {
      const on = cur == null ? null : cur === k;
      x.update(pend === k ? { on: true, trans: true } : { on, known: cur != null }, pend === k ? "…" : on ? api.t("on") : "", k === "nav" ? "blue" : "green");
    }
    spl.set(cur == null ? "unknown" : last.ready === false || pend ? "amber" : "off", cur != null && last.ready === false);
    setData(b.el, "unknown", cur == null ? "1" : null);
  };
  model.on((v) => { last = v; cur = isLive(v) ? v.mm : null; if (pend && cur === pend) { pend = null; clearTimeout(timer); } draw(); });
  return b.el;
}

/** Flight assists: a bank of illuminated pushbutton switches; read-only states are plain lamps. */
export function ifcs(model, api) {
  const { h, t, setData } = api;
  const b = bay(api, model);
  const grid = h("div", { class: "df-kgrid if-grid" });
  const reads = h("div", { class: "if-reads" });
  b.body.append(grid, reads);
  const items = new Map();
  const amp = key(api, model, "lamp", {});
  model.on((v) => {
    for (const it of v.items) {
      let x = items.get(it.key);
      if (!x) {
        if (it.action) x = key(api, model, it.key, { label: it.label });
        else x = { ...lamp(api, it.label, "if-r"), read: true };
        items.set(it.key, x); (x.read ? reads : grid).append(x.el);
      }
      const on = it.v == null || !isLive(v) ? null : it.v === 1;
      if (x.read) x.set(on == null ? "unknown" : on ? "green" : "off");
      else x.update({ on, known: on != null, trans: false }, it.key === "coupled" && on === false ? t("w.decoupled") : undefined, it.key === "coupled" && on === false ? "amber" : null);
    }
    if (amp) { if (!amp.el.isConnected) grid.append(amp.el); amp.update(shown(v, { on: v.lamp, known: v.lamp != null, trans: false })); }
    setData(grid, "n", String(v.items.filter((i) => i.action).length + (amp ? 1 : 0)));
    setData(reads, "hide", v.items.some((i) => !i.action) ? null : "1");
    b.tag(v.has || !v.live ? "" : t("noShip"));
  });
  return b.el;
}
