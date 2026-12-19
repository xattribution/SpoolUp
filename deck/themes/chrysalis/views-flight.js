// Chrysalis views: status, annunciators, instruments (orbits), gear, mastermode, ifcs.
import { cluster, cell, actCell, comb, stage, watch, hub, ackOn, tx, levelTone, HR } from "./parts.js";

const pct = (api, v) => api.fmt.percent(v);

const SHORT = { h2: "H₂", qt: "QT" };
/** Ship status: hull, shields, hydrogen, quantum fuel and boost as cells filled to their level. */
export function status(model, api) {
  const { t, setData } = api;
  const p = cluster(api, model);
  const rows = [
    ["hull", "hull", (v) => levelTone(v.hull, 0.3, 0.5)],
    ["shields", "shields", (v) => (v.shieldsOn === false ? null : levelTone(v.shields, 0.25, 0.4))],
    ["h2", "h2", (v) => levelTone(v.h2, 0.15, 0.3)],
    ["qt", "qt", (v) => levelTone(v.qt, 0.1, 0.25)],
    ["boost", "boost", (v) => (v.boostCrit ? "caution" : null)],
  ].map(([k, label, tone]) => ({ k, tone, c: cell(api, { label: t(label), short: SHORT[k], cls: "cx-lvl" }) }));
  const slots = rows.map((r) => ({ el: r.c.el, hidden: false }));
  const cb = comb(api, slots, { min: 72, max: 5 });
  p.body.append(cb.fit);
  let sig = "";
  model.on((v) => {
    api.setText(p.meta, v.has || !v.live ? "" : t("noShip"));
    const hide = (k) => (k === "qt" && v.hasQt === false) || (k === "shields" && v.hasShields === false);
    const s2 = rows.map((r) => (hide(r.k) ? 0 : 1)).join("");
    if (s2 !== sig) { sig = s2; rows.forEach((r, i) => { slots[i].hidden = hide(r.k); }); cb.relayout(); }
    for (const r of rows) {
      const val = v[r.k], tone = r.tone(v);
      const off = r.k === "shields" && v.shieldsOn === false;
      const f = pct(api, val);
      if (off) r.c.set({ st: "off", value: t("off"), unit: "", level: 0 });
      else if (val == null) r.c.set({ st: "unk", value: "—", unit: "", level: 0 });
      else r.c.set({ st: "lvl", level: val, tone, value: f.v, unit: f.u });
      setData(r.c.el, "active", r.k === "boost" && v.boosting ? "1" : null);
    }
  });
  return p.el;
}

/** The warning flower: ten lamps around a hub. Dark when nominal; they bloom when not. */
const FLOWER = [[-1.5, 0], [-1.5, HR], [-0.75, -HR / 2], [-0.75, HR / 2], [0, -HR], [0, HR], [0.75, -HR / 2], [0.75, HR / 2], [1.5, -HR], [1.5, 0]];
export function annunciators(model, api) {
  const { t, setData, setText } = api;
  const p = cluster(api, model);
  const st = stage(api, 4.04, 3 * HR + 0.04, "an-flower");
  const lamps = model.value.lamps.map((l, i) => {
    const c = cell(api, { label: l.label, cls: "cx-lamp" });
    const [x, y] = FLOWER[i] || [0, 0];
    st.add(c.el, 2.02 + x, 1.5 * HR + 0.02 + y, 0.95);
    return c;
  });
  const hubC = cell(api, { cls: "cx-hub an-hub", icon: "check" });
  st.add(hubC.el, 2.02, 1.5 * HR + 0.02, 0.95);
  p.body.append(st.fit);
  // a lamp flashes only while something still calls for attention: silenced, it burns steady
  let lastV = null;
  api.alerts.on("change", () => lastV && paint(lastV));
  model.on((v) => { lastV = v; paint(v); });
  function paint(v) {
    const loud = !!api.alerts.loud();
    let bad = 0, known = 0;
    v.lamps.forEach((l, i) => {
      const c = lamps[i];
      if (l.level == null) { c.set({ st: "unk" }); return; }
      known++;
      if (l.level === "minor" || l.level === "major") bad++;
      c.set({ st: l.level === "ok" ? "nom" : l.level === "off" ? "lampoff" : "on", tone: l.level === "major" ? "danger" : l.level === "minor" ? "caution" : null, level: l.level === "minor" || l.level === "major" ? 1 : 0 });
      setData(c.el, "flash", l.flash && loud ? "1" : null);
    });
    const major = v.lamps.some((l) => l.level === "major");
    if (!known) hubC.set({ st: "unk", value: "—", label: "" });
    else if (bad) hubC.set({ st: "on", tone: major ? "danger" : "caution", value: String(bad), label: "" });
    else hubC.set({ st: "nom", tone: null, value: "", label: "" });
    setText(p.meta, !known ? "" : bad ? `${bad} ${tx(api, bad === 1 ? "fault" : "faults")}` : tx(api, "nominal"));
    setData(p.meta, "tone", !known ? null : bad ? (major ? "danger" : "caution") : "ok");
    void t;
  }
  return p.el;
}

// ---- orbits: a glowing mote travels an arc; the numeral sits in the middle ----
function orbit(api, { a0 = -135, a1 = 135, label = "", signed = false, ticks = 9, cls = "" }) {
  const { h, s, setAttr, setText, setData } = api;
  const C = 50, R = 41;
  const track = s("path", { d: api.arcPath(C, C, R, a0, a1), class: "ob-track" });
  const trail = signed ? null : s("path", { d: api.arcPath(C, C, R, a0, a1), class: "ob-trail", pathLength: 1000, "stroke-dasharray": "0 1000" });
  const tk = s("g", { class: "ob-ticks" });
  for (let i = 0; i < ticks; i++) {
    const a = a0 + (i * (a1 - a0)) / (ticks - 1);
    const [x0, y0] = api.polar(C, C, 46, a), [x1, y1] = api.polar(C, C, i % 2 ? 47.5 : 49.5, a);
    tk.append(s("line", { x1: x0.toFixed(2), y1: y0.toFixed(2), x2: x1.toFixed(2), y2: y1.toFixed(2) }));
  }
  const mote = s("g", { class: "ob-mote" }, s("circle", { cx: C, cy: C - R, r: 7, class: "m-halo" }), s("circle", { cx: C, cy: C - R, r: 3.4, class: "m-core" }));
  const svg = s("svg", { class: "ob-svg", viewBox: "0 0 100 100", "aria-hidden": "true" }, s("circle", { cx: C, cy: C, r: 33, class: "ob-in" }), track, trail, tk, mote);
  const v = h("b", { class: "ob-v" }), u = h("small", { class: "ob-u" }), sub = h("span", { class: "ob-sub" }), maxL = h("span", { class: "ob-max" });
  const el = h("div", { class: "ob " + cls }, svg, h("div", { class: "ob-c" }, h("span", { class: "ob-l", text: label }), h("span", { class: "ob-n" }, v, u), sub), maxL);
  const sm = api.smooth(0, (r) => {
    const a = signed ? r * a1 : a0 + r * (a1 - a0);
    setAttr(mote, "transform", `rotate(${a.toFixed(2)} 50 50)`);
    if (trail) setAttr(trail, "stroke-dasharray", `${(r * 1000).toFixed(1)} 1000`);
  }, { tau: 0.22 });
  return {
    el,
    set(ratio, f, tone, subText) {
      const known = api.isNum(ratio);
      setData(el, "unk", known ? null : "1");
      setData(el, "tone", tone || null);
      if (known) sm.set(signed ? Math.max(-1, Math.min(1, ratio)) : Math.max(0, Math.min(1, ratio)));
      setText(v, f ? f.v : "—"); setText(u, f && !f.unknown ? f.u || "" : "");
      if (subText !== undefined) setText(sub, subText);
    },
    max(text) { setText(maxL, text); },
  };
}
/** An auto-ranging scale that grows quickly and shrinks lazily, in nice steps. */
function range(base) {
  let max = base;
  const nice = (x) => { const p = 10 ** Math.floor(Math.log10(x)); const m = x / p; return (m <= 1 ? 1 : m <= 2 ? 2 : m <= 2.5 ? 2.5 : m <= 5 ? 5 : 10) * p; };
  return (v) => { const a = Math.abs(v || 0); if (a > max * 0.95) max = nice(a * 1.25); else if (a < max * 0.25 && max > base) max = Math.max(base, nice(a * 2)); return max; };
}
function compass(api) {
  const { h, s, setAttr, setText, setData } = api;
  const card = s("g", { class: "cp-card" });
  for (let i = 0; i < 72; i++) {
    const a = i * 5, major = i % 6 === 0;
    const [x0, y0] = api.polar(50, 50, 45, a), [x1, y1] = api.polar(50, 50, major ? 39 : i % 2 ? 43 : 41.5, a);
    card.append(s("line", { x1: x0.toFixed(2), y1: y0.toFixed(2), x2: x1.toFixed(2), y2: y1.toFixed(2), class: major ? "mj" : "" }));
    if (a % 90 === 0) {
      const [tx2, ty2] = api.polar(50, 50, 33.5, a);
      card.append(s("text", { x: tx2.toFixed(2), y: ty2.toFixed(2), transform: `rotate(${a} ${tx2.toFixed(2)} ${ty2.toFixed(2)})`, class: "card" }, { 0: "N", 90: "E", 180: "S", 270: "W" }[a]));
    }
  }
  const svg = s("svg", { class: "cp-svg", viewBox: "0 0 100 100", "aria-hidden": "true" }, s("circle", { cx: 50, cy: 50, r: 46.5, class: "cp-ring" }), card, s("path", { d: "M50 1.5L54 8.5H46Z", class: "cp-lub" }));
  const v = h("b", { class: "ob-v" }), lbl = h("span", { class: "ob-l", text: api.t("hdg") });
  const el = h("div", { class: "ob cp" }, svg, h("div", { class: "ob-c" }, lbl, h("span", { class: "ob-n" }, v, h("small", { class: "ob-u", text: "°" }))));
  const sm = api.smooth(0, (a) => setAttr(card, "transform", `rotate(${(-a).toFixed(2)} 50 50)`), { tau: 0.2, wrap: 360 });
  return { el, set(hdg) { const k = api.isNum(hdg); setData(el, "unk", k ? null : "1"); if (k) sm.set(hdg); setText(v, k ? api.fmt.heading(hdg).v : "—"); } };
}

export function instruments(model, api) {
  const { h, t, fmt, setText, setData } = api;
  const p = cluster(api, model);
  const st = stage(api, 2.2, 3.3, "in-stage");
  const spd = orbit(api, { label: t("speed") }), alt = orbit(api, { label: t("alt") }), vs = orbit(api, { label: t("vs"), signed: true, a0: -120, a1: 120, ticks: 7, cls: "ob-sm" });
  const hdg = compass(api);
  // the G cell is also the G-meter's reset: a tap clears the max it shows (no tiny extra button)
  const ra = model.actions.resetG;
  const g = cell(api, { label: "", cls: "cx-read in-g" + (ra ? " cx-act" : ""), tag: ra ? "button" : "div", aria: ra ? ra.label : null });
  if (ra) {
    g.el.title = ra.keys ? `${ra.label} · ${ra.keys}` : ra.label;
    api.bind(g.el, { mode: "tap", onFire: () => model.press("resetG") });
    ackOn(api, g.el, ra.id, g.st);
  }
  const resetG = null;
  const state = h("span", { class: "in-state" });
  const line = h("span", { class: "in-line" });
  const spdR = range(250), altR = range(1000);
  let shape = null;
  function place(tall) {
    if (shape === tall) return;
    shape = tall;
    if (tall) {
      st.resize(2.2, 3.36);
      st.add(spd.el, 0.56, 0.6, 1.06, 1); st.add(alt.el, 1.64, 0.6, 1.06, 1);
      st.add(hdg.el, 1.1, 1.72, 1.14, 1);
      st.add(vs.el, 0.5, 2.78, 0.86, 1); st.add(g.el, 1.66, 2.72, 0.94);
      st.add(state, 1.1, 3.24, 1.2, 0.1);
    } else {
      // a strip: speed, heading, altitude and the G cell (the reset) in a row
      st.resize(4.4, 1.42);
      st.add(spd.el, 0.58, 0.58, 1.1, 1); st.add(hdg.el, 1.7, 0.58, 1.02, 1); st.add(alt.el, 2.82, 0.58, 1.1, 1);
      st.add(g.el, 3.86, 0.6, 0.98);
      st.add(line, 2.2, 1.3, 4.3, 0.05);
    }
    for (const el of [vs.el, state]) el.style.display = tall ? "" : "none";
    line.style.display = tall ? "none" : "";
  }
  place(true);
    // whichever shape draws the instruments larger (the phone in portrait always stacks them)
  watch(st.fit, (w, hh) => place(api.size.cls === "phone" && api.size.orient === "portrait" ? true : Math.min(w / 2.2, hh / 3.36) >= Math.min(w / 4.4, hh / 1.42)));
  p.body.append(st.fit);
  model.on((v) => {
    const sp = v.speed;
    spd.set(api.isNum(sp) ? Math.abs(sp) / spdR(sp) : null, fmt.speed(sp));
    spd.max(api.isNum(sp) ? String(spdR(sp)) : "");
    if (v.space) { alt.set(null, { v: t("space"), u: "", unknown: true }, null, ""); alt.max(""); }
    else {
      alt.set(api.isNum(v.alt) ? Math.max(0, v.alt) / altR(v.alt) : null, fmt.altitude(v.alt), null, v.ralt != null ? `${t("ralt")} ${fmt.text(fmt.altitude(v.ralt))}` : "");
      alt.max(api.isNum(v.alt) ? fmt.text(fmt.altitude(altR(v.alt))) : "");
    }
    const vr = api.isNum(v.vs) ? Math.sign(v.vs) * Math.min(1, Math.sqrt(Math.abs(v.vs) / 40)) : null;
    vs.set(vr, fmt.vspeed(v.vs), v.vs != null && v.vs < -12 && v.ralt != null && v.ralt < 200 ? "caution" : null);
    hdg.set(v.hdg);
    const gf = fmt.gforce(v.g);
    g.set({ st: api.isNum(v.g) ? "read" : "unk", value: gf.v, unit: "G", tone: v.g > 6 ? "danger" : v.g > 4 ? "caution" : null, text: v.gmax != null ? `↺ MAX\u00a0${fmt.gforce(v.gmax).v}` : ra ? "↺ MAX" : "" });
    setData(p.el, "unknown", v.has ? null : "1");
    setText(state, !v.has ? (v.live ? t("noShip") : t("unknown")) : v.landed ? t("landed") : t("airborne"));
    setData(state, "on", v.landed ? "1" : null);
    setText(line, [`${t("vs")} ${fmt.text(fmt.vspeed(v.vs))}`, state.textContent].join("   ·   "));
  });
  return p.el;
}

/** Landing gear: three cells that unfold apart when the gear is down. The cluster is the lever. */
export function gear(model, api) {
  const { h, t, fmt, setText, setData } = api;
  const p = cluster(api, model);
  const st = stage(api, 3.5, 2.0, "gr-stage");
  const a = model.actions.gear;
  const cells = ["n", "l", "r"].map((k) => { const c = cell(api, { cls: "gr-c gr-" + k }); return c; });
  const word = h("b", { class: "gr-word" }), sub = h("span", { class: "gr-sub" });
  const lever = h("button", { class: "gr-lever", type: "button", "aria-label": a ? a.label : t("gear"), title: a && a.keys ? `${a.label} · ${a.keys}` : "" }, ...cells.map((c) => c.el), h("span", { class: "gr-tap", text: t("gear") }));
  if (a) { api.bind(lever, { mode: "tap", onFire: () => model.press("gear") }); }
  const read = h("div", { class: "gr-read" }, word, sub);
  const sats = [["vtol", "VTOL"], ["atc", t("atc")], ["dock", t("dock")]].map(([k, label]) => [k, actCell(api, model, k, { label, cls: "cx-sat" })]);
  let shape = null;
  function place(tall) {
    if (shape === tall) return;
    shape = tall;
    // the satellites interlock as a honeycomb row, clear of the lever and the readout, and big
    // enough to hit (0.9 of a unit: ≥ 48 px tall at 1024 × 768)
    if (tall) {
      st.resize(2.5, 3.68);
      st.add(lever, 1.25, 0.92, 1.76, 1); st.add(read, 1.25, 2.12, 2.3, 0.25);
      sats.forEach(([, c], i) => c && st.add(c.el, 0.575 + i * 0.675, 2.86 + (i % 2) * 0.39, 0.9));
    } else {
      st.resize(4.1, 2.0);
      st.add(lever, 0.9, 1.0, 1.76, 1); st.add(read, 2.95, 0.4, 2.1, 0.32);
      sats.forEach(([, c], i) => c && st.add(c.el, 2.27 + i * 0.675, 1.55 - (i % 2) * 0.39, 0.9));
    }
    api.setData(read, "tall", tall ? "1" : null);
  }
  place(false);
  watch(st.fit, (w, hh) => place(Math.min(w / 2.5, hh / 3.68) > Math.min(w / 4.1, hh / 2)));
  p.body.append(st.fit);
  model.on((v) => {
    const g = v.gear;
    setData(lever, "g", g || "unk");
    for (const c of cells) c.set({ st: g === "down" ? "on" : g === "lowering" || g === "raising" ? "trans" : g === "up" ? "off" : "unk", tone: g === "lowering" || g === "raising" ? "caution" : null });
    setText(word, g ? t("dep." + g) : "—");
    setData(word, "s", g);
    setText(sub, !v.has ? (v.live ? t("noShip") : t("unknown")) : v.landed ? t("landed") : v.nearGround && v.ralt != null ? `${t("ralt")} ${fmt.text(fmt.altitude(v.ralt))}` : t("airborne"));
    for (const [k, c] of sats) {
      if (!c) continue;
      // VTOL's state is its fill (and gold while moving); a word ("Eingefahren") won't fit a satellite
      if (k === "vtol") { setData(c.el, "hide", v.hasVtol === false ? "1" : null); c.update(v.act.vtol, ""); c.el.setAttribute("aria-description", v.vtol ? t("dep." + v.vtol) : ""); }
      else c.update(null, "");
    }
  });
  return p.el;
}

/** Master mode: a hub that shows the real mode. Tap switches to the other; hold blooms both. */
export function mastermode(model, api) {
  const { h, t, setData, setText } = api;
  const p = cluster(api, model);
  const st = stage(api, 2.6, 1.42, "mm-stage");
  const hc = cell(api, { tag: "button", cls: "cx-hub mm-hub", aria: model.title });
  st.add(hc.el, 1.3, 0.6, 1.25);
  const dots = h("div", { class: "mm-dots" }, h("span", { data: { k: "nav" }, text: "NAV" }), h("span", { data: { k: "scm" }, text: "SCM" }));
  st.add(dots, 1.3, 1.3, 2.4, 0.07);
  p.body.append(st.fit);
  let mm = null;
  const other = () => (mm === "nav" ? "scm" : mm === "scm" ? "nav" : null);
  hub(api, hc.el, {
    title: model.title,
    // with the mode unknown a tap has no "other": it opens the bloom instead
    primary: () => { const o = other(); if (!o || !model.actions[o]) return false; model.press(o); return true; },
    petals: () => ["nav", "scm"].filter((k) => model.actions[k]).map((k) => ({ key: k, label: k.toUpperCase(), sel: mm === k, run: () => model.press(k) })),
  });
  for (const k of ["nav", "scm"]) if (model.actions[k]) api.onAck(model.actions[k].id, (r) => { setData(hc.el, "ack", r.ok ? "ok" : "err"); setTimeout(() => setData(hc.el, "ack", null), r.ok ? 500 : 1800); });
  model.on((v) => {
    mm = v.mm;
    const spooling = v.mm && v.ready === false;
    hc.set({ st: v.mm ? (spooling ? "trans" : "on") : "unk", tone: spooling ? "caution" : null, value: v.mm ? v.mm.toUpperCase() : "—", label: "", text: v.mm ? tx(api, "tapTo", { x: (other() || "").toUpperCase() }) : tx(api, "menu") });
    for (const d of dots.children) setData(d, "on", d.dataset.k === v.mm ? "1" : null);
    setText(p.meta, spooling ? t("q.spooling") : "");
    setData(p.meta, "tone", spooling ? "caution" : null);
  });
  return p.el;
}

/** Flight assists: a comb of toggles that fill with light when on. */
export function ifcs(model, api) {
  const { t } = api;
  const p = cluster(api, model);
  const made = new Map();
  const list = [];
  for (const it of model.value.items) {
    const c = it.action ? actCell(api, model, it.key, { label: it.label, icon: false }) : cell(api, { label: it.label, cls: "cx-read" });
    made.set(it.key, c); list.push({ el: c.el });
  }
  const lamp = actCell(api, model, "lamp", { icon: false });
  if (lamp) list.push({ el: lamp.el });
  const cb = comb(api, list, { min: 96, max: 5 });
  p.body.append(cb.fit);
  model.on((v) => {
    for (const it of v.items) {
      const c = made.get(it.key);
      if (!c) continue;
      const on = it.v == null ? null : it.v === 1;
      const word = it.v == null ? "—" : it.key === "coupled" ? (on ? t("on") : t("w.decoupled")) : on ? t("on") : t("off");
      const st = on == null ? (v.live || !it.action ? "unk" : null) : on ? "on" : "off";
      const tone = it.key === "coupled" && on === false ? "caution" : null;
      if (c.update) c.set({ st, text: on == null && !v.live ? "" : word, tone });
      else c.set({ st: st === "unk" ? "unk" : st, text: word, tone });
    }
    if (lamp) lamp.update({ on: v.lamp, known: v.lamp != null }, v.lamp == null ? "" : v.lamp ? t("on") : t("off"));
  });
  return p.el;
}
