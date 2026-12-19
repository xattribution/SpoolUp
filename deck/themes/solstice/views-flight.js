// Solstice views: status, annunciators, instruments, gear, master mode, flight assists.
import { L, sheet, numeral, hbar, levelTone, slider, toggleRow, tile, stepper } from "./parts.js";

export function status(model, api) {
  const { h, t, fmt, setData, setText } = api;
  const p = sheet(api, model);
  // hull and shields: big serif percentages over hairlines; the reserves: a receipt
  const big = (k) => {
    const n = numeral(api, "st-n"), b = hbar(api);
    const row = h("div", { class: "st-big", data: { k } }, h("span", { class: "so-cap", text: t(k) }), n.el, b.el);
    return { k, row, n, b };
  };
  const line = (k) => {
    const n = numeral(api, "rc-n"), state = h("em", { class: "rc-st" });
    // compact sheets show the first word only ("Quantum" for "Quantum fuel")
    const label = model.spec.compact ? t(k).split(" ")[0] : t(k);
    const row = h("div", { class: "rc-row", data: { k } }, h("span", { class: "rc-l", text: label }), state, h("i", { class: "rc-dots" }), n.el);
    return { k, row, n, state };
  };
  const hull = big("hull"), shl = big("shields");
  const h2 = line("h2"), qt = line("qt"), boost = line("boost");
  p.body.append(h("div", { class: "st-pair" }, hull.row, shl.row),
    h("div", { class: "so-receipt" }, h("div", { class: "rc-head", text: L(api, "receipt") }), h2.row, qt.row, boost.row));
  model.on((v) => {
    setText(p.meta, v.has || !v.live ? "" : t("noShip"));
    hull.n.update(fmt.percent(v.hull), levelTone(v.hull, 0.3, 0.5)); hull.b.update(v.hull, levelTone(v.hull, 0.3, 0.5));
    const off = v.shieldsOn === false;
    setData(shl.row, "hide", v.hasShields === false ? "1" : null);
    shl.n.update(off ? { v: t("off"), u: "", unknown: true } : fmt.percent(v.shields), off ? null : levelTone(v.shields, 0.25, 0.4));
    shl.b.update(off ? 0 : v.shields, levelTone(v.shields, 0.25, 0.4));
    setData(shl.row, "off", off ? "1" : null);
    h2.n.update(fmt.percent(v.h2), levelTone(v.h2, 0.15, 0.3));
    setData(qt.row, "hide", v.hasQt === false ? "1" : null);
    qt.n.update(fmt.percent(v.qt), levelTone(v.qt, 0.1, 0.25));
    boost.n.update(fmt.percent(v.boost), v.boostCrit ? "caution" : null);
    setText(boost.state, v.boosting ? L(api, "inUse") : "");
  });
  return p.el;
}

export function annunciators(model, api) {
  const { h, setData, setText } = api;
  const p = sheet(api, model);
  const row = h("div", { class: "an-row" });
  const lamps = model.value.lamps.map((l) => { const el = h("span", { class: "an-d", data: { k: l.key } }, h("i"), h("span", { class: "an-l", text: l.label })); row.append(el); return el; });
  const say = h("p", { class: "an-say" });
  p.body.append(say, row);
  model.on((v) => {
    let n = 0;
    v.lamps.forEach((l, i) => {
      setData(lamps[i], "level", l.level || "u");
      setData(lamps[i], "flash", l.flash ? "1" : null);
      if (l.level === "minor" || l.level === "major") n++;
    });
    const worst = v.lamps.some((l) => l.level === "major") ? "major" : n ? "minor" : null;
    setText(say, !v.has || !v.live ? L(api, "unknownLamps") : n ? L(api, "attention", { n }) : L(api, "nominal"));
    setData(say, "level", v.live ? worst : null);
    setData(p.el, "level", v.live ? worst : null);
  });
  return p.el;
}

/** A fine horizontal ruler under a numeral: ticks slide beneath a fixed index.
 *  The scale widens with the value (quantum speeds) keeping about the same number of ticks. */
const nice = (x) => { const q = 10 ** Math.floor(Math.log10(x)); const m = x / q; return (m < 1.5 ? 1 : m < 3.5 ? 2 : m < 7.5 ? 5 : 10) * q; };
const short = (x) => (Math.abs(x) >= 1e4 ? Math.round(x / 1000) + "k" : String(Math.round(x)));
function ruler(api, { span = 200, minor = 10, major = 50, wrap = 0, min = -Infinity, label = short, cls = "" }) {
  const { h, setStyle } = api;
  const strip = h("div", { class: "ru-strip" });
  const win = h("div", { class: "so-ruler " + cls }, strip, h("i", { class: "ru-idx" }));
  const ratio = Math.round(major / minor);
  let base = null, px = 1, size = 0, cur = 0, curSpan = span;
  const ro = new ResizeObserver(() => { size = win.clientWidth; base = null; place(cur); });
  ro.observe(win);
  function build(center) {
    strip.textContent = "";
    const step = curSpan === span ? minor : nice((minor * curSpan) / span);
    base = Math.round(center / step) * step;
    px = size / curSpan;
    const n = Math.ceil(curSpan / step);
    for (let i = -n; i <= n; i++) {
      let x = base + i * step;
      if (x < min) continue;
      const mj = Math.round(x / step) % ratio === 0;
      const tk = h("i", { class: mj ? "mj" : "" });
      setStyle(tk, "left", `calc(50% + ${(i * step * px).toFixed(1)}px)`);
      if (mj) { if (wrap) x = ((x % wrap) + wrap) % wrap; tk.append(h("b", { text: label(x) })); }
      strip.append(tk);
    }
  }
  function place(v) {
    cur = v;
    if (!size) return;
    if (base == null || Math.abs(v - base) > curSpan * 0.4) build(v);
    setStyle(strip, "transform", `translateX(${(-(v - base) * px).toFixed(1)}px)`);
  }
  const sm = api.smooth(0, place, { tau: 0.22, wrap });
  return {
    el: win,
    set(v, jump) {
      if (!api.isNum(v)) return;
      if (!wrap) {
        const want = Math.max(span, Math.abs(v) * 0.5);
        if (want > curSpan * 1.6 || want < curSpan / 3) { curSpan = want > curSpan ? want : Math.max(span, want * 1.5); base = null; jump = true; }
      }
      sm.set(v, jump);
    },
  };
}

export function instruments(model, api) {
  const { h, t, fmt, setText, setData, setStyle } = api;
  const p = sheet(api, model);
  const CARD = { 0: "N", 90: "E", 180: "S", 270: "W" };
  const hdg = ruler(api, { span: 90, minor: 5, major: 15, wrap: 360, label: (x) => CARD[x] || String(x).padStart(3, "0"), cls: "ru-hdg" });
  const spd = ruler(api, { span: 120, minor: 5, major: 25, min: 0 });
  const alt = ruler(api, { span: 600, minor: 25, major: 100 });
  const nH = numeral(api, "in-h"), nS = numeral(api, "in-big"), nA = numeral(api, "in-big"), nV = numeral(api, "in-mid"), nG = numeral(api, "in-mid"), nR = numeral(api, "in-mid");
  const gmax = h("span", { class: "in-gmax" });
  const vsFill = h("i", { class: "vs-fill" });
  const reset = stepper(api, model, "resetG", "reset");
  const block = (label, n, r, cls) => h("div", { class: "in-blk " + cls }, h("span", { class: "so-cap", text: label }), n.el, r.el);
  p.body.append(
    h("div", { class: "in-hdg" }, h("span", { class: "so-cap", text: t("hdg") }), nH.el, hdg.el),
    block(t("speed"), nS, spd, "b-spd"),
    block(t("alt"), nA, alt, "b-alt"),
    h("div", { class: "in-foot" },
      h("div", { class: "in-cell in-vs" }, h("span", { class: "so-cap", text: t("vs") }), nV.el, h("span", { class: "vs-rule" }, vsFill)),
      h("div", { class: "in-cell c-g" }, h("span", { class: "so-cap", text: "G" }), h("div", { class: "in-g" }, nG.el, reset), gmax),
      h("div", { class: "in-cell" }, h("span", { class: "so-cap", text: t("ralt") }), nR.el)));
  model.on((v) => {
    setData(p.el, "unknown", v.has ? null : "1");
    hdg.set(v.hdg ?? 0); nH.update(fmt.heading(v.hdg));
    spd.set(v.speed ?? 0); nS.update(fmt.speed(v.speed));
    alt.set(v.space ? 0 : v.alt ?? 0);
    nA.update(v.space ? { v: t("space"), u: "", unknown: true } : fmt.altitude(v.alt));
    setData(p.el, "space", v.space ? "1" : null);
    nV.update(fmt.vspeed(v.vs), v.vs != null && v.vs < -12 && v.ralt != null && v.ralt < 200 ? "caution" : null);
    const vr = api.clamp((v.vs ?? 0) / 25, -1, 1);
    setStyle(vsFill, "transform", `scaleX(${vr.toFixed(3)})`);
    nG.update(fmt.gforce(v.g), v.g > 6 ? "danger" : v.g > 4 ? "caution" : null);
    setText(gmax, v.gmax != null ? `max ${fmt.gforce(v.gmax).v}` : "");
    nR.update(v.space ? { v: "—", u: "", unknown: true } : fmt.altitude(v.ralt));
    setText(p.meta, !v.live ? t("unknown") : !v.has ? t("noShip") : v.landed ? t("landed") : t("airborne"));
    setData(p.meta, "tone", v.live && v.landed ? "ok" : null);
  });
  return p.el;
}

// The gear: a vertical two-stop slider (Up / Down) beside a line drawing of a strut that
// folds through its transit as the game reports it.
export function gear(model, api) {
  const { h, s, t, fmt, setText, setData } = api;
  const p = sheet(api, model);
  const strut = s("g", { class: "gr-strut" },
    s("path", { d: "M60 26 L60 52", class: "gr-leg" }), s("path", { d: "M60 36 L70 46", class: "gr-brace" }),
    s("circle", { cx: 60, cy: 61, r: 9.5, class: "gr-wheel" }), s("circle", { cx: 60, cy: 61, r: 3, class: "gr-hub" }));
  const draw = s("svg", { class: "gr-draw", viewBox: "0 14 120 66", "aria-hidden": "true" },
    s("path", { d: "M6 26 H40 M80 26 H114", class: "gr-hull" }),
    s("path", { d: "M40 26 L46 34", class: "gr-door l" }), s("path", { d: "M80 26 L74 34", class: "gr-door r" }),
    s("circle", { cx: 60, cy: 26, r: 2.4, class: "gr-pin" }), strut,
    s("path", { d: "M30 76 H90", class: "gr-ground" }));
  const word = h("b", { class: "gr-word" }), sub = h("span", { class: "gr-sub" });
  const a = model.actions.gear;
  const sl = a ? slider(api, { axis: "y", labels: [api.icon("up", "sl-chev"), api.icon("down", "sl-chev")], cls: "sl-gear", aria: a.label, commit: () => model.press("gear") }) : null;
  const vtol = toggleRow(api, model, "vtol", { label: "VTOL", words: [t("dep.down"), t("dep.up")] });
  const atc = tile(api, model, "atc", { label: t("atc"), cls: "tl-text" }), dock = tile(api, model, "dock", { label: t("dock"), cls: "tl-text" });
  p.body.append(
    h("div", { class: "gr-main" }, sl && sl.el, h("div", { class: "gr-fig" }, draw, h("div", { class: "gr-read" }, word, sub), h("div", { class: "gr-tiles" }, atc && atc.el, dock && dock.el))),
    vtol && vtol.el);
  model.on((v) => {
    const g = v.gear;
    setData(p.el, "g", g || "u");
    setText(word, g ? t("dep." + g) : "—");
    setData(word, "long", word.textContent.length > 8 ? "1" : null);
    setText(sub, !v.live ? t("unknown") : !v.has ? t("noShip") : v.landed ? t("landed")
      : v.nearGround && v.ralt != null ? `${t("ralt")} ${fmt.text(fmt.altitude(v.ralt))}` : t("airborne"));
    if (sl) sl.set({ pos: g ? (g === "down" || g === "lowering" ? 1 : 0) : null, trans: g === "lowering" || g === "raising", known: g != null });
    if (vtol) { setData(vtol.el, "hide", v.hasVtol === false ? "1" : null); vtol.update(v.act.vtol, v.vtol ? t("dep." + v.vtol) : null); }
    atc && atc.update(v.act.atc); dock && dock.update(v.act.dock);
  });
  return p.el;
}

export function mastermode(model, api) {
  const { t, setText, setData } = api;
  const p = sheet(api, model);
  const sl = slider(api, { labels: ["NAV", "SCM"], cls: "sl-seg", aria: model.title, commit: (side) => model.press(side ? "scm" : "nav") });
  p.body.append(sl.el);
  model.on((v) => {
    const pos = v.mm === "nav" ? 0 : v.mm === "scm" ? 1 : null;
    sl.set({ pos, trans: v.ready === false, known: pos != null, disabled: !model.actions.nav && !model.actions.scm });
    setText(p.meta, v.mm && v.ready === false ? t("q.spooling") : v.mm && v.mm !== "nav" && v.mm !== "scm" ? v.mm.toUpperCase() : "");
    setData(p.meta, "tone", v.ready === false ? "caution" : null);
  });
  return p.el;
}

export function ifcs(model, api) {
  const { h, t, setData, setText } = api;
  const p = sheet(api, model);
  const list = h("div", { class: "if-list" }), foot = h("p", { class: "if-foot" });
  const rows = new Map();
  const lamp = toggleRow(api, model, "lamp", { label: model.actions.lamp ? model.actions.lamp.short : "" });
  p.body.append(list, foot);
  model.on((v) => {
    for (const it of v.items) {
      let x = rows.get(it.key);
      if (!x) {
        if (it.action) x = toggleRow(api, model, it.key, { label: it.label });
        else {
          // the game reports it but offers no toggle: a quiet line under the switches
          const w = h("em");
          x = { el: h("span", { class: "if-read" }, h("i"), h("span", { text: it.label }), w), w, read: true };
        }
        rows.set(it.key, x); (x.read ? foot : list).append(x.el);
      }
      const on = it.v == null ? null : it.v === 1;
      const word = on == null ? "—" : it.key === "coupled" ? (on ? t("on") : t("w.decoupled")) : on ? t("on") : t("off");
      if (x.read) { setData(x.el, "on", on == null ? null : String(on)); setText(x.w, word); }
      else x.update({ on, known: on != null, assumed: false }, word, it.key === "coupled" && on === false ? "caution" : null);
    }
    if (lamp) {
      if (!lamp.el.parentNode) list.append(lamp.el);
      lamp.update({ ...v.act.lamp, on: v.lamp, known: v.lamp != null });
    }
    setData(list, "n", String(v.items.length + (lamp ? 1 : 0)));
  });
  return p.el;
}
