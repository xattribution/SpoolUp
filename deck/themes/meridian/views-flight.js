// Meridian views: status, annunciators, instruments, gear, mastermode, ifcs.
import { panel, key, bar, num, levelTone } from "./parts.js";

export function status(model, api) {
  const { h, t, fmt, setData, setText } = api;
  const p = panel(api, model);
  const rows = [
    ["hull", "hull", (v) => levelTone(v.hull, 0.3, 0.5)],
    ["shields", "shields", (v) => (v.shieldsOn === false ? null : levelTone(v.shields, 0.25, 0.4))],
    ["h2", "h2", (v) => levelTone(v.h2, 0.15, 0.3)],
    ["qt", "qt", (v) => levelTone(v.qt, 0.1, 0.25)],
    ["boost", "boost", (v) => (v.boostCrit ? "caution" : null)],
  ].map(([k, label, tone]) => {
    const n = num(api), b = bar(api);
    const row = h("div", { class: "st-r", data: { k } }, h("span", { class: "st-l", text: t(label) }), n.el, b.el);
    p.body.append(row);
    return { k, row, n, b, tone };
  });
  model.on((v) => {
    setText(p.meta, v.has || !v.live ? "" : t("noShip"));
    for (const r of rows) {
      const val = v[r.k], tone = r.tone(v);
      const hide = (r.k === "qt" && v.hasQt === false) || (r.k === "shields" && v.hasShields === false);
      setData(r.row, "hide", hide ? "1" : null);
      const off = r.k === "shields" && v.shieldsOn === false && v.live;
      r.n.update(off ? { v: api.t("off").toUpperCase(), u: "", unknown: true } : fmt.percent(val), tone);
      r.b.update(off ? 0 : val, tone);
      setData(r.row, "active", r.k === "boost" && v.boosting && v.live ? "1" : null);
    }
  });
  return p.el;
}

export function annunciators(model, api) {
  const { h, setData } = api;
  const p = panel(api, model);
  const grid = h("div", { class: "an-grid" });
  const lamps = model.value.lamps.map((l) => { const el = h("span", { class: "an-l", text: l.label }, h("i")); grid.append(el); return el; });
  p.body.append(grid);
  model.on((v) => v.lamps.forEach((l, i) => {
    const lv = v.live ? l.level : null;
    setData(lamps[i], "level", lv);
    setData(lamps[i], "flash", v.live && l.flash ? "1" : null);
  }));
  return p.el;
}

/** A moving scale (vertical or horizontal) with ticks rebuilt only when the window moves on.
 *  The scale widens with the value (quantum speeds), keeping about the same number of ticks. */
const nice = (x) => { const p = 10 ** Math.floor(Math.log10(x)); const m = x / p; return (m < 1.5 ? 1 : m < 3.5 ? 2 : m < 7.5 ? 5 : 10) * p; };
const short = (x) => (Math.abs(x) >= 1e4 ? Math.round(x / 1000) + "k" : String(Math.round(x)));
function tape(api, { horizontal = false, span = 200, minor = 10, major = 50, wrap = 0, min = -Infinity, label = short }) {
  const { h, setStyle } = api;
  const ruler = h("div", { class: "tp-ruler" });
  const win = h("div", { class: "tp-win" }, ruler);
  const ratio = major / minor;
  let base = null, px = 1, size = 0, cur = 0, curSpan = span, step = minor;
  const ro = new ResizeObserver(() => { size = horizontal ? win.clientWidth : win.clientHeight; base = null; place(cur); });
  ro.observe(win);
  function build(center) {
    ruler.textContent = "";
    step = curSpan === span ? minor : nice(minor * curSpan / span);
    base = Math.round(center / step) * step;
    px = size / curSpan;
    const n = Math.ceil(curSpan / step);
    for (let i = -n; i <= n; i++) {
      let x = base + i * step;
      if (x < min) continue;
      const isMajor = Math.round(x / step) % ratio === 0;
      const tk = h("i", { class: isMajor ? "mj" : "" });
      setStyle(tk, horizontal ? "left" : "top", `calc(50% ${horizontal ? "+" : "-"} ${(i * step * px).toFixed(1)}px)`);
      if (isMajor) { if (wrap) x = ((x % wrap) + wrap) % wrap; tk.append(h("b", { text: label(x) })); }
      ruler.append(tk);
    }
  }
  function place(v) {
    cur = v;
    if (!size) return;
    if (base == null || Math.abs(v - base) > curSpan * 0.4) build(v);
    const off = (v - base) * px;
    setStyle(ruler, "transform", horizontal ? `translateX(${(-off).toFixed(1)}px)` : `translateY(${off.toFixed(1)}px)`);
  }
  const sm = api.smooth(0, place, { tau: 0.2, wrap });
  return {
    el: win,
    set(v, jump) {
      if (!api.isNum(v)) return;
      if (!wrap) {
        const want = Math.max(span, Math.abs(v) * 0.5);
        // widen fast, narrow slowly; a new scale snaps the value instead of sweeping across it
        if (want > curSpan * 1.6 || want < curSpan / 3) { curSpan = want > curSpan ? want : Math.max(span, want * 1.5); base = null; jump = true; }
      }
      sm.set(v, jump);
    },
    destroy() { ro.disconnect(); },
  };
}

export function instruments(model, api) {
  const { h, t, fmt, setText, setData, setStyle } = api;
  const p = panel(api, model);
  const spd = tape(api, { span: 200, minor: 10, major: 50, min: 0 });
  const alt = tape(api, { span: 1000, minor: 50, major: 250 });
  const hdg = tape(api, { horizontal: true, span: 120, minor: 5, major: 30, wrap: 360, label: (x) => ({ 0: "N", 90: "E", 180: "S", 270: "W" }[x] || String(x).padStart(3, "0")) });
  const nS = num(api, "big"), nA = num(api, "big"), nH = num(api), nVs = num(api), nG = num(api, "big"), nR = num(api), nGm = h("span", { class: "in-gmax" });
  const vsBar = h("i", { class: "vs-fill" });
  const state = h("span", { class: "in-state" });
  const resetG = key(api, model, "resetG", { iconName: "reset", label: "", cls: "k-sq k-tiny" });
  const col = (cls, label, tp, n) => h("div", { class: "in-col " + cls }, h("span", { class: "in-cap", text: label }), h("div", { class: "in-tape" }, tp.el, h("div", { class: "in-box" }, n.el)));
  const altLabel = h("span", { class: "in-cap", text: t("alt") });
  p.body.append(
    h("div", { class: "in-hdg" }, hdg.el, h("div", { class: "in-hbox" }, nH.el)),
    h("div", { class: "in-main" },
      col("spd", t("speed"), spd, nS),
      h("div", { class: "in-mid" },
        h("div", { class: "in-cell" }, h("span", { class: "in-cap", text: "G" }), nG.el, h("div", { class: "in-gm" }, nGm, resetG && resetG.el)),
        h("div", { class: "in-cell in-vs" }, h("span", { class: "in-cap", text: t("vs") }), h("div", { class: "vs-row" }, h("span", { class: "vs-track" }, vsBar), nVs.el)),
        h("div", { class: "in-cell" }, h("span", { class: "in-cap", text: t("ralt") }), nR.el),
        state),
      h("div", { class: "in-col alt" }, altLabel, h("div", { class: "in-tape" }, alt.el, h("div", { class: "in-box" }, nA.el)))));
  model.on((v) => {
    spd.set(v.speed ?? 0); nS.update(fmt.speed(v.speed));
    setData(p.el, "space", v.space ? "1" : null);
    alt.set(v.space ? 0 : v.alt ?? 0); nA.update(v.space ? { v: t("space"), u: "", unknown: true } : fmt.altitude(v.alt));
    hdg.set(v.hdg ?? 0); nH.update(fmt.heading(v.hdg));
    nVs.update(fmt.vspeed(v.vs), v.vs != null && v.vs < -12 && v.ralt < 200 ? "caution" : null);
    const vr = api.clamp((v.vs ?? 0) / 25, -1, 1);
    setStyle(vsBar, "transform", `scaleY(${Math.abs(vr).toFixed(3)})`);
    setData(vsBar, "dir", vr < 0 ? "down" : "up");
    nG.update(fmt.gforce(v.g), v.g > 6 ? "danger" : v.g > 4 ? "caution" : null);
    setText(nGm, v.gmax != null ? `MAX ${fmt.gforce(v.gmax).v}` : "");
    nR.update(v.space ? { v: "—", u: "", unknown: true } : fmt.altitude(v.ralt));
    setData(p.el, "unknown", v.has && v.live ? null : "1");
    setText(state, !v.live ? t("unknown") : !v.has ? t("noShip") : v.landed ? t("landed") : t("airborne"));
    setData(state, "on", v.live && v.landed ? "1" : null);
    resetG && resetG.update(null, "");
  });
  return p.el;
}

// Three gear lamps (nose, left, right) like a gear panel: green down, amber moving, dark up.
export function gear(model, api) {
  const { h, s, t, fmt, setText, setData, setStyle } = api;
  const p = panel(api, model);
  const lamp = (x, y) => s("g", { class: "gl", transform: `translate(${x} ${y})` }, s("circle", { r: 15 }), s("circle", { r: 6, class: "gl-c" }));
  const lamps = [lamp(60, 22), lamp(28, 70), lamp(92, 70)];
  const diagram = s("svg", { class: "gr-svg", viewBox: "0 0 120 92", "aria-hidden": "true" },
    s("path", { d: "M60 6 L60 30 M60 40 L28 60 M60 40 L92 60", class: "gr-frame" }), ...lamps);
  const word = h("b", { class: "gr-word" }), sub = h("span", { class: "gr-sub" });
  const lever = key(api, model, "gear", { cls: "k-hero", label: t("gear") });
  const vtol = key(api, model, "vtol", { label: "VTOL", cls: "k-tile" });
  const atc = key(api, model, "atc", { label: t("atc"), cls: "k-tile" });
  const dock = key(api, model, "dock", { label: t("dock"), cls: "k-tile" });
  p.body.append(h("div", { class: "gr-top" }, diagram, h("div", { class: "gr-read" }, word, sub)), lever.el,
    h("div", { class: "gr-row" }, vtol && vtol.el, atc && atc.el, dock && dock.el));
  model.on((v) => {
    const g = v.live ? v.gear : null;
    for (const l of lamps) setData(l, "s", g === "down" ? "down" : g === "lowering" || g === "raising" ? "moving" : g === "up" ? "up" : "unknown");
    const wtxt = g ? t("dep." + g) : "—";
    setText(word, wtxt);
    setStyle(word, "--len", String(Math.max(4, wtxt.length)));  // long words (Ausgefahren) set smaller
    setData(word, "s", g);
    setText(sub, !v.live ? t("unknown") : !v.has ? t("noShip") : v.landed ? t("landed") : v.nearGround && v.ralt != null ? `${t("ralt")} ${fmt.text(fmt.altitude(v.ralt))}` : t("airborne"));
    lever.update(v.act.gear, g ? t("dep." + g) : "", g === "down" ? "ok" : g === "lowering" || g === "raising" ? "caution" : null);
    if (vtol) { setData(vtol.el, "hide", v.hasVtol === false ? "1" : null); vtol.update(v.act.vtol, v.vtol ? t("dep." + v.vtol) : ""); }
    atc && atc.update(null, ""); dock && dock.update(null, "");
  });
  return p.el;
}

export function mastermode(model, api) {
  const { h, t, setData, setText } = api;
  const p = panel(api, model);
  const seg = h("div", { class: "mm-seg" });
  const keys = ["nav", "scm"].map((k) => { const x = key(api, model, k, { icon: false, label: k.toUpperCase(), cls: "mm-k" }); seg.append(x.el); return [k, x]; });
  p.body.append(seg);
  model.on((v) => {
    const mm = v.live ? v.mm : null;
    for (const [k, x] of keys) { x.update(null, ""); setData(x.el, "sel", mm === k ? "1" : null); setData(x.el, "spool", mm === k && v.ready === false ? "1" : null); }
    setData(seg, "unknown", mm ? null : "1");
    setText(p.meta, mm && v.ready === false ? t("q.spooling") : "");
    setData(p.meta, "tone", v.ready === false ? "caution" : null);
  });
  return p.el;
}

export function ifcs(model, api) {
  const { h, t, setData, setText } = api;
  const p = panel(api, model);
  const grid = h("div", { class: "if-grid" });
  const items = new Map();
  // light amplification rides on the assists panel as one more toggle row (its state is live)
  const lamp = key(api, model, "lamp", { icon: false, cls: "k-row" });
  p.body.append(grid);
  model.on((v) => {
    for (const it of v.items) {
      let x = items.get(it.key);
      if (!x) {
        if (it.action) x = key(api, model, it.key, { icon: false, label: it.label, cls: "k-row" });
        else { const st = h("span", { class: "k-state" }); x = { el: h("div", { class: "m-key k-row is-read" }, h("span", { class: "k-label", text: it.label }), st, h("i", { class: "k-led" })), st, read: true }; }
        items.set(it.key, x); grid.append(x.el);
      }
      const on = it.v == null || !v.live ? null : it.v === 1;
      const word = it.v == null ? "" : it.key === "coupled" ? (on ? t("on") : t("w.decoupled")) : on ? t("on") : t("off");
      if (x.read) { setData(x.el, "on", on == null ? null : String(on)); setData(x.el, "unknown", on == null && !v.live ? "1" : null); setText(x.st, word); }
      else x.update({ on, known: v.live, assumed: false }, word, it.key === "coupled" && on === false ? "caution" : null);
    }
    if (lamp) {
      if (lamp.el.parentNode !== grid || grid.lastChild !== lamp.el) grid.append(lamp.el);
      lamp.update({ on: v.lamp, known: v.live, assumed: v.act.lamp && v.act.lamp.assumed }, v.lamp == null ? "" : v.lamp ? t("on") : t("off"));
    }
  });
  return p.el;
}
