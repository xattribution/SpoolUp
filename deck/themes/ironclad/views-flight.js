// Ironclad views: status (edgewise meters), annunciators (lamp matrix), instruments (round
// dials and a heading drum), gear (the lever), mastermode (a rotary selector), ifcs (toggles).
import { panel, box, seg, lamp, edge, dial, toggle, push, rotary, levelTone, tx, isLive, shown, fit } from "./parts.js";

export function status(model, api) {
  const { h, t, fmt, setData } = api;
  const p = panel(api, model);
  const B = (lo, mid) => [[0, lo, "r"], [lo, mid, "a"], [mid, 1, "g"]];
  const row = h("div", { class: "sm-row" });
  const meters = [
    ["hull", t("hull"), B(0.3, 0.5), (v) => levelTone(v.hull, 0.3, 0.5)],
    ["shields", t("shields"), B(0.25, 0.4), (v) => (v.shieldsOn === false ? null : levelTone(v.shields, 0.25, 0.4))],
    ["h2", tx(api, "h2"), B(0.15, 0.3), (v) => levelTone(v.h2, 0.15, 0.3)],
    ["qt", tx(api, "qtFuel"), B(0.1, 0.25), (v) => levelTone(v.qt, 0.1, 0.25)],
    ["boost", tx(api, "boost"), [[0, 0.2, "a"], [0.2, 1, "g"]], (v) => (v.boostCrit ? "caution" : null)],
  ].map(([k, label, bands, tone]) => { const m = edge(api, label, bands, k === "boost"); row.append(m.el); return { k, m, tone }; });
  p.body.append(row);
  model.on((v0) => {
    // stale: every meter reads unknown (the last values are not shown as live)
    const v = isLive(v0) ? v0 : { ...v0, hull: null, shields: null, h2: null, qt: null, boost: null, boosting: null, boostCrit: false, shieldsOn: null };
    p.tag(v.has || !v.live ? "" : t("noShip"));
    for (const { k, m, tone } of meters) {
      setData(m.el, "hide", (k === "qt" && v.hasQt === false) || (k === "shields" && v.hasShields === false) ? "1" : null);
      const off = k === "shields" && v.shieldsOn === false;
      m.set(off ? 0 : v[k], fmt.percent(off ? null : v[k]), tone(v), off ? tx(api, "flagOff") : null);
      if (k === "boost") m.lamp.set(v.boosting ? "white" : v.boost == null ? "unknown" : "off");
    }
  });
  return p.el;
}

// Dark cockpit: a nominal lamp is dark, a system that is off glows white, minor amber, major red.
export function annunciators(model, api) {
  const { h, setData } = api;
  const p = panel(api, model);
  const grid = h("div", { class: "an-grid" });
  const tiles = model.value.lamps.map((l) => { const el = h("span", { class: "an-t" }, h("b", { text: l.label })); grid.append(el); return el; });
  p.body.append(grid);
  model.on((v) => {
    const known = v.has && isLive(v);
    setData(grid, "unknown", known ? null : "1");
    p.tag(known ? "" : tx(api, "noData"));
    v.lamps.forEach((l, i) => { setData(tiles[i], "level", known ? l.level || "unk" : "unk"); setData(tiles[i], "flash", known && l.flash ? "1" : null); });
  });
  return p.el;
}

/** The heading drum: a compass card on a cylinder behind a lubber line. */
function hdgDrum(api) {
  const { h, setStyle } = api;
  const strip = h("span", { class: "hd-strip" });
  const CARD = { 0: "N", 90: "E", 180: "S", 270: "W" };
  for (let d = -180; d <= 540; d += 5) {
    const w = ((d % 360) + 360) % 360;
    const tk = h("i", { class: d % 10 ? "" : d % 30 ? "md" : "mj", style: { left: `calc(${d} * var(--dpx))` } });
    if (d % 10 === 0) tk.append(h("b", { text: CARD[w] || String(w / 10).padStart(2, "0") }));
    strip.append(tk);
  }
  const el = h("span", { class: "ic-hdg" }, strip, h("i", { class: "hd-shade" }), h("i", { class: "hd-lub" }));
  const sm = api.smooth(0, (v) => setStyle(strip, "transform", `translateX(calc(${(-v).toFixed(2)} * var(--dpx)))`), { tau: 0.2, wrap: 360 });
  return { el, set(v) { api.setData(el, "unknown", api.isNum(v) ? null : "1"); if (api.isNum(v)) sm.set(v); } };
}

const RANGES = [300, 600, 1500];
export function instruments(model, api) {
  const { h, t, fmt, setData } = api;
  const p = panel(api, model);
  const compact = !!model.spec.compact;
  let range = 300;
  const steps = (a, b, st) => { const o = []; for (let x = a; x <= b + 1e-9; x += st) o.push(Math.round(x * 100) / 100); return o; };
  const spd = dial(api, {
    cap: t("speed").toUpperCase(), unit: "m/s", n: 4, map: (v) => v / range,
    ticks: () => steps(0, range, range / 30), major: (v) => Math.round(v / (range / 6) * 1000) % 1000 === 0,
    label: (v) => (v >= 1000 ? v / 1000 + "k" : String(v)), bands: () => [[range * 0.85, range, "a"]],
  });
  const alt = dial(api, {
    cap: t("alt").toUpperCase(), unit: "×100 m", n: 5, a0: 0, a1: 360, free: true, map: (v) => v / 1000, tell: true,
    ticks: () => steps(0, 980, 20), major: (v) => v % 100 === 0, label: (v) => (v === 0 ? "0" : String(v / 100)),
  });
  const vsMap = (v) => 0.5 + 0.5 * Math.sign(v) * Math.min(1, Math.pow(Math.abs(v) / 50, 0.6));
  const vsi = dial(api, {
    cap: "V/S", unit: "m/s", n: 4, a0: -260, a1: 80, map: vsMap,
    ticks: () => [-50, -40, -30, -20, -15, -10, -5, -4, -3, -2, -1, 0, 1, 2, 3, 4, 5, 10, 15, 20, 30, 40, 50],
    major: (v) => [0, 5, 10, 20, 50].includes(Math.abs(v)), label: (v) => (v === -50 ? null : String(Math.abs(v))),
  });
  const gm = dial(api, {
    cap: "G", unit: "", n: 3, map: (v) => (v + 2) / 12, tell: true,
    ticks: () => steps(-2, 10, 0.5), major: (v) => Number.isInteger(v) && v % 2 === 0, label: (v) => String(v),
    bands: [[4, 6, "a"], [6, 10, "r"]],
  });
  const hdg = hdgDrum(api);
  const nH = seg(api, 3, "hd-seg");
  const resetG = push(api, model, "resetG", { label: tx(api, "maxG") + " G", cls: "pb-mini" });
  const wow = lamp(api), air = lamp(api);
  const states = h("div", { class: "in-states" },
    h("span", { class: "in-st" }, wow.el, h("b", { text: t("landed") })), h("span", { class: "in-st" }, air.el, h("b", { text: t("airborne") })));
  const dials = h("div", { class: "in-dials" }, spd.el, alt.el, compact ? null : vsi.el, compact ? null : h("div", { class: "in-g" }, gm.el));
  p.body.append(h("div", { class: "in-hdg" }, hdg.el, nH.el), dials, h("div", { class: "in-foot" }, states, resetG && resetG.el));
  model.on((v) => {
    const live = v.has && isLive(v);
    // the speed dial changes range with a margin so it doesn't hunt
    const sp = (live && v.speed) || 0;
    let want = range;
    if (sp > range * 0.96) want = RANGES.find((r) => r > sp * 1.05) || RANGES[RANGES.length - 1];
    else if (range > RANGES[0] && sp < RANGES[RANGES.indexOf(range) - 1] * 0.7) want = RANGES[RANGES.indexOf(range) - 1];
    if (want !== range) { range = want; spd.rescale(); }
    const off = live ? null : tx(api, "flagOff");
    spd.set(sp); spd.digits.update(fmt.speed(live ? v.speed : null)); spd.flag(off);
    alt.set(v.space ? 0 : v.alt ?? 0); alt.tell(v.space ? 0 : (v.alt ?? 0) / 10);
    alt.digits.update(v.space || !live ? { v: "—", u: "", unknown: true } : fmt.altitude(v.alt));
    alt.flag(off || (v.space ? t("space") : null), v.space && live ? "na" : "off");
    vsi.set(v.vs ?? 0); vsi.digits.update(fmt.vspeed(live ? v.vs : null), live && v.vs != null && v.vs < -12 && v.ralt < 200 ? "caution" : null); vsi.flag(off);
    gm.set(v.g ?? 0); gm.tell(v.gmax ?? 0); gm.digits.update(fmt.gforce(live ? v.g : null), !live ? null : v.g > 6 ? "danger" : v.g > 4 ? "caution" : null); gm.flag(off);
    hdg.set(live ? v.hdg : null); nH.update(fmt.heading(live ? v.hdg : null));
    setData(p.el, "unknown", live ? null : "1");
    const landed = live ? v.landed : null;
    wow.set(landed == null ? "unknown" : landed ? "on" : "off");
    air.set(landed == null ? "unknown" : landed ? "off" : "white");
    resetG && resetG.update({ stateless: true }, live && v.gmax != null ? fmt.gforce(v.gmax).v : "");
    p.tag(live ? "" : v.live ? t("noShip") : tx(api, "noData"));
  });
  return p.el;
}

/**
 * The landing gear lever: a wheel-shaped knob dragged between UP and DOWN detents. Three green
 * "down and locked" lamps; amber TRANSIT while moving; the knob glows red in transit.
 */
export function gear(model, api) {
  const { h, t, fmt, setData, setStyle, setText } = api;
  const p = panel(api, model);
  const a = model.actions.gear;
  const knob = h("span", { class: "lv-knob" }, h("i", { class: "lv-tire" }), h("i", { class: "lv-hub" }));
  const lever = h("div", { class: "ic-lever", role: "slider", "aria-label": a ? a.label : t("gear") },
    h("span", { class: "lv-lg lv-u", text: t("dep.up") }), h("span", { class: "lv-slot" }, h("i", { class: "lv-det" }), h("i", { class: "lv-det" })),
    h("span", { class: "lv-arm" }, h("i", { class: "lv-shaft" }), knob), h("span", { class: "lv-lg lv-d", text: t("dep.down") }), h("span", { class: "lv-hint", text: "⇅ " + tx(api, "drag") }));
  const glamp = (label) => { const l = lamp(api, "gl-l"); return { l, el: h("span", { class: "gl-c" }, l.el, h("b", { text: label })) }; };
  const nose = glamp(tx(api, "nose")), left = glamp(tx(api, "left")), right = glamp(tx(api, "right"));
  const trans = lamp(api, "gl-tr");
  const rad = seg(api, 4, "gr-ralt");
  const lamps = h("div", { class: "gr-lamps" }, h("div", { class: "gl-tri" }, nose.el, h("div", { class: "gl-pair" }, left.el, right.el)),
    h("span", { class: "gl-trans" }, trans.el, h("b", { text: tx(api, "transit") })));
  const vtol = toggle(api, model, "vtol", { label: "VTOL" });
  const atc = push(api, model, "atc", { label: t("atc") }), dock = push(api, model, "dock", { label: t("dock") });
  const radBox = box(api, t("ralt"), "gr-radbox", rad.el);
  p.body.append(h("div", { class: "gr-main" }, lever, h("div", { class: "gr-side" }, lamps, radBox), h("div", { class: "gr-row" }, vtol && vtol.el, atc && atc.el, dock && dock.el)));

  let cur = null, pending = null, timer = 0;
  const P = () => (pending != null ? pending : cur === "down" || cur === "lowering" ? 1 : cur === "up" || cur === "raising" ? 0 : 0.5);
  const place = () => { setStyle(lever, "--p", String(P())); setData(lever, "pos", P() === 1 ? "down" : P() === 0 ? "up" : "mid"); gest.dir = P() === 1 ? -1 : 1; };
  let gest = { dir: 1 };
  if (a) {
    gest = { mode: "flick", axis: "y", dist: 50, dir: 1, sound: false, haptic: false,
      onProgress: (x) => { lever.classList.add("is-drag"); setStyle(lever, "--p", (P() + gest.dir * Math.min(1, x) * 0.8 * (P() === 0.5 ? 0.5 : 1)).toFixed(3)); },
      onFire: () => {
        lever.classList.remove("is-drag");
        pending = gest.dir > 0 ? 1 : 0; clearTimeout(timer);
        timer = setTimeout(() => { if (pending != null) { pending = null; spring(); place(); } }, 2400);
        place(); api.sound("lever"); api.haptic("lever");
        model.press("gear");
      },
      onCancel: () => { lever.classList.remove("is-drag"); place(); },
    };
    lever.addEventListener("pointerdown", () => { const r = lever.querySelector(".lv-slot").getBoundingClientRect(); gest.dist = Math.max(36, r.height * 0.42); });
    api.bind(lever, gest);
    api.onAck(a.id, (r) => { if (!r.ok) { pending = null; clearTimeout(timer); spring(); place(); setData(lever, "err", api.t("err." + (r.err || "unknown"))); setTimeout(() => setData(lever, "err", null), 2600); } });
  } else lever.setAttribute("aria-disabled", "true");
  const spring = () => { lever.classList.remove("is-spring"); void lever.offsetWidth; lever.classList.add("is-spring"); };

  model.on((v) => {
    const g = isLive(v) ? v.gear : null;
    cur = g;
    if (pending != null && ((pending === 1 && (g === "down" || g === "lowering")) || (pending === 0 && (g === "up" || g === "raising")))) { pending = null; clearTimeout(timer); }
    place();
    const moving = g === "lowering" || g === "raising";
    for (const x of [nose, left, right]) x.l.set(g == null ? "unknown" : g === "down" ? "on" : "off");
    trans.set(g == null ? "unknown" : moving ? "caution" : "off", moving);
    setData(lever, "transit", moving ? "1" : null);
    setData(lever, "unknown", g == null ? "1" : null);
    rad.update(v.has && isLive(v) ? fmt.altitude(v.nearGround ? v.ralt : null) : { v: "—", u: "m", unknown: true });
    p.tag(!v.has ? (v.live ? t("noShip") : tx(api, "noData")) : v.landed ? t("landed") : "", v.landed ? "ok" : null);
    if (vtol) { setData(vtol.el, "hide", v.hasVtol === false ? "1" : null); vtol.update(shown(v, v.act.vtol)); }
    atc && atc.update({ stateless: true }, ""); dock && dock.update({ stateless: true }, "");
    setText(lever.querySelector(".lv-hint"), "⇅ " + tx(api, "drag"));
  });
  return p.el;
}

/** Master mode: a two-position rotary selector. A position you tap turns the knob there. */
export function mastermode(model, api) {
  const { h, setData } = api;
  const p = panel(api, model);
  const keys = ["nav", "scm"].filter((k) => model.actions[k]);
  let cur = null, pend = null, timer = 0;
  const rot = rotary(api, keys.map((k) => ({ key: k, label: k.toUpperCase() })), keys.map((k) => (k === "nav" ? -72 : 72)), (k) => {
    // a set action: tapping the position it already shows still presses (the deck may be behind the game)
    if (k !== cur) { pend = k; clearTimeout(timer); timer = setTimeout(() => { pend = null; draw(); }, 3000); }
    api.sound("detent"); api.haptic("toggle");
    model.press(k); draw();
  }, "ro-2");
  const spl = lamp(api);
  const side = h("div", { class: "mm-side" }, h("span", { class: "mm-l" }, spl.el, h("b", { text: tx(api, "spool") })));
  p.body.append(h("div", { class: "mm-wrap" }, rot.el, side));
  for (const k of keys) api.onAck(model.actions[k].id, (r) => { if (!r.ok && pend === k) { pend = null; draw(); } });
  let last = model.value;
  const draw = () => {
    const v = last;
    rot.set(cur, pend);
    spl.set(cur == null ? "unknown" : v.ready === false || pend ? "caution" : "off", cur != null && v.ready === false);
    setData(p.el, "unknown", cur == null ? "1" : null);
  };
  model.on((v) => {
    last = v; cur = isLive(v) ? v.mm : null;
    if (pend && cur === pend) { pend = null; clearTimeout(timer); }
    draw();
  });
  return p.el;
}

export function ifcs(model, api) {
  const { h, t, setData } = api;
  const p = panel(api, model);
  const grid = h("div", { class: "if-grid" });
  const items = new Map();
  // read-only states (no switch to throw) are indicator lamps in the plate's header strip
  const reads = h("span", { class: "if-reads" });
  p.el.firstChild.insertBefore(reads, p.el.firstChild.lastChild);
  p.body.append(grid);
  // the ifcs model also offers light amplification (key "lamp"): a switch at the end of the row
  const amp = toggle(api, model, "lamp", {});
  model.on((v) => {
    for (const it of v.items) {
      let x = items.get(it.key);
      if (!x) {
        if (it.action) x = toggle(api, model, it.key, { label: it.label });
        else { const l = lamp(api); x = { el: h("span", { class: "if-read" }, l.el, h("b", { text: it.label })), l, read: true }; }
        items.set(it.key, x); (x.read ? reads : grid).append(x.el);
      }
      const on = it.v == null || !isLive(v) ? null : it.v === 1;
      if (x.read) x.l.set(on == null ? "unknown" : on ? "on" : "off");
      else x.update({ on, known: on != null, trans: false, assumed: false }, it.key === "coupled" && on === false ? "caution" : null);
    }
    if (amp) { if (!amp.el.isConnected) grid.append(amp.el); amp.update(shown(v, { on: v.lamp, known: v.lamp != null, trans: false })); }
    setData(grid, "n", String(v.items.length + (amp ? 1 : 0)));
    p.tag(v.has || !v.live ? "" : t("noShip"));
  });
  return p.el;
}
