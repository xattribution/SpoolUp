// Deadfront instrument art, drawn once as SVG and moved by transforms afterwards:
//   primary   Steel: speed and altitude tapes either side of a G arc, on black glass.
//             Brass: a chronograph dial: guilloché face, Art Deco chapter ring for speed, a blued
//             hand, registers for G and V/S, apertures for the speed and the height.
//   telegraph the quantum drive's phase dial (both skins; Brass paints its sectors in enamel).
//   shieldPlan a plan of the ship with an arc per shield face.
let uid = 0;
const RAD = Math.PI / 180;
const f1 = (n) => Math.round(n * 10) / 10;
const pt = (cx, cy, r, a) => [f1(cx + r * Math.sin(a * RAD)), f1(cy - r * Math.cos(a * RAD))];
const known = (v) => typeof v === "number" && Number.isFinite(v);
const mix = (a, b, t) => a + (b - a) * t;

function gArc(api, g, cx, cy, r, a0, a1, lo, hi, o = {}) {
  const { s } = api;
  const ang = (v) => mix(a0, a1, Math.max(0, Math.min(1, (v - lo) / (hi - lo))));
  for (const [f, t, cls] of o.bands || []) g.append(s("path", { d: api.arcPath(cx, cy, r + (o.bandOut || 3), ang(f), ang(t)), class: "pr-band " + cls }));
  for (let v = lo; v <= hi + 1e-9; v += o.step || 1) {
    const maj = Math.abs(v / (o.lab || 2) - Math.round(v / (o.lab || 2))) < 1e-6;
    const [x0, y0] = pt(cx, cy, r, ang(v)), [x1, y1] = pt(cx, cy, r - (maj ? o.lm || 10 : o.ls || 6), ang(v));
    g.append(s("line", { x1: x0, y1: y0, x2: x1, y2: y1, class: maj ? "pr-mj" : "pr-mn" }));
    if (maj && o.labels !== false) { const [x, y] = pt(cx, cy, r - (o.lr || 22), ang(v)); g.append(s("text", { x, y: f1(y + (o.fs || 12) * 0.36), class: "pr-lb", text: String(o.fmt ? o.fmt(v) : v) })); }
  }
  return ang;
}
function needle(api, parent, cx, cy, len, cls, w = 3) {
  const g = api.s("g", { class: "pr-ndl " + cls }, api.s("path", { d: `M${cx} ${cy - len} L${cx + w} ${cy - len * 0.25} L${cx + w * 0.5} ${cy + len * 0.16} L${cx - w * 0.5} ${cy + len * 0.16} L${cx - w} ${cy - len * 0.25} Z` }));
  parent.append(g);
  const sm = api.smooth(0, (a) => api.setAttr(g, "transform", `rotate(${a.toFixed(2)} ${cx} ${cy})`), { tau: 0.16 });
  return sm;
}

// ---------------- Steel ----------------
function steelPrimary(api, o) {
  const { s, h, setAttr, setText, fmt } = api;
  const W = 420, H = o.compact ? 230 : 440;
  const svg = s("svg", { class: "pr-svg", viewBox: `0 0 ${W} ${H}`, "aria-hidden": "true" });
  const gid = "dfg" + ++uid;
  svg.append(s("defs", {}, s("linearGradient", { id: gid, x1: 0, y1: 0, x2: 0, y2: 1 },
    s("stop", { offset: 0, "stop-color": "#020407", "stop-opacity": 1 }), s("stop", { offset: 0.26, "stop-color": "#020407", "stop-opacity": 0 }),
    s("stop", { offset: 0.74, "stop-color": "#020407", "stop-opacity": 0 }), s("stop", { offset: 1, "stop-color": "#020407", "stop-opacity": 1 }))));
  const y0 = o.compact ? 30 : 84, th = H - y0 - 10, my = y0 + th / 2, tw = 92;
  // the heading ribbon across the top (full size only)
  let hdg = null;
  if (!o.compact) {
    const id = "dfh" + ++uid, hx = 70, hw = W - 140, hy = 14, hh = 40, per = 2.4, cxh = hx + hw / 2;
    const strip = s("g", { class: "hd-mv" });
    let d1 = "", d2 = "";
    const CARD = { 0: "N", 90: "E", 180: "S", 270: "W" };
    for (let d = -180; d <= 540; d += 5) {
      const x = f1(cxh + d * per), w = ((d % 360) + 360) % 360;
      if (d % 10) d1 += `M${x} ${hy + hh}v-7`; else d2 += `M${x} ${hy + hh}v-12`;
      if (d % 30 === 0) strip.append(s("text", { x, y: hy + 19, class: "hd-lb" + (CARD[w] ? " c" : ""), text: CARD[w] || String(w / 10).padStart(2, "0") }));
    }
    strip.append(s("path", { d: d1, class: "tp-mn" }), s("path", { d: d2, class: "tp-mj" }));
    svg.append(s("clipPath", { id }, s("rect", { x: hx, y: hy, width: hw, height: hh })), s("rect", { x: hx, y: hy, width: hw, height: hh, class: "tp-bg", rx: 3 }),
      s("g", { "clip-path": `url(#${id})` }, strip), s("rect", { x: hx, y: hy, width: hw, height: hh, class: "tp-fr", rx: 3 }),
      s("path", { class: "hd-lub", d: `M${cxh} ${hy + hh + 2} l-7 10 h14 z` }), s("text", { x: hx - 8, y: hy + 26, class: "tp-u", "text-anchor": "end", text: "HDG" }));
    const n = s("text", { x: hx + hw + 10, y: hy + 30, class: "hd-n" });
    svg.append(n);
    const sm = api.smooth(0, (v) => setAttr(strip, "transform", `translate(${f1(-v * per)} 0)`), { tau: 0.2, wrap: 360 });
    hdg = { set(v) { if (known(v)) { sm.set(v); setText(n, String(Math.round(v) % 360).padStart(3, "0") + "°"); } else setText(n, "– – –"); } };
  }
  const tape = (x, side, name, unit) => {
    const id = "dfc" + ++uid;
    const mv = s("g", { class: "tp-mv" });
    const edge = side < 0 ? x + tw : x, dir = side < 0 ? -1 : 1;
    const num = s("text", { x: x + tw / 2 + dir * 6, y: my + 9, class: "tp-n" });
    const un = s("text", { x: side < 0 ? x : x + tw, y: y0 - 9, class: "tp-u", "text-anchor": side < 0 ? "start" : "end", text: name + " · " + unit });
    const box = s("path", { class: "tp-box", d: side < 0 ? `M${x + 4} ${my - 18} H${x + tw - 14} L${x + tw - 2} ${my} L${x + tw - 14} ${my + 18} H${x + 4} Z` : `M${x + tw - 4} ${my - 18} H${x + 14} L${x + 2} ${my} L${x + 14} ${my + 18} H${x + tw - 4} Z` });
    svg.append(s("clipPath", { id }, s("rect", { x, y: y0, width: tw, height: th })),
      s("rect", { x, y: y0, width: tw, height: th, class: "tp-bg", rx: 3 }),
      s("g", { "clip-path": `url(#${id})` }, mv, s("rect", { x, y: y0, width: tw, height: th, fill: `url(#${gid})` })),
      s("rect", { x, y: y0, width: tw, height: th, class: "tp-fr", rx: 3 }), box, num, un);
    let base = null, per = 1, step = 10, lab = 50;
    const build = (b) => {
      base = b; mv.textContent = "";
      const span = th / 2 / per + step * 2;
      let d1 = "", d2 = "";
      for (let v = Math.ceil((b - span) / step) * step; v <= b + span; v += step) {
        if (v < 0 && side < 0) continue;
        const y = f1(my - (v - b) * per), big = Math.abs(v / lab - Math.round(v / lab)) < 1e-6;
        if (big) { d2 += `M${edge} ${y}h${dir * 16}`; mv.append(s("text", { x: edge + dir * 22, y: f1(y + 5), class: "tp-lb", "text-anchor": side < 0 ? "end" : "start", text: Math.abs(v) >= 1000 ? f1(v / 1000) + "k" : String(Math.round(v)) })); }
        else d1 += `M${edge} ${y}h${dir * 8}`;
      }
      mv.append(s("path", { d: d1, class: "tp-mn" }), s("path", { d: d2, class: "tp-mj" }));
    };
    return {
      scale(p, st, lb) { per = p; step = st; lab = lb; base = null; },
      set(v, text) {
        if (!known(v)) { setText(num, "– – –"); return; }
        if (base == null || Math.abs(v - base) > (th / 2 / per) * 0.5) build(Math.round(v / lab) * lab);
        setAttr(mv, "transform", `translate(0 ${f1((v - base) * per)})`);
        setText(num, text);
      },
    };
  };
  const sp = tape(8, -1, api.t("speed").toUpperCase(), "m/s"), al = tape(W - 8 - tw, 1, api.t("alt").toUpperCase(), "m");
  // the G arc between the tapes, with the most it has read as a hollow tell-tale
  const cx = W / 2, cy = y0 + th * 0.5 + 6, r = o.compact ? 66 : 92;
  const g = s("g", { class: "pr-g" });
  svg.append(g);
  const ang = gArc(api, g, cx, cy, r, -125, 125, -2, 10, { bands: [[6, 8, "a"], [8, 10, "r"]], lab: 2, fs: 13, lr: 24 });
  const tell = s("path", { class: "pr-tell", d: `M${cx} ${cy - r - 4} l-6 -10 h12 z` });
  g.append(tell);
  const nd = needle(api, g, cx, cy, r - 6, "g", 3.2);
  g.append(s("circle", { cx, cy, r: 7, class: "pr-hub" }));
  const gn = s("text", { x: cx, y: cy + r * 0.62, class: "pr-gn" }), gl = s("text", { x: cx, y: cy + r * 0.62 + 16, class: "pr-gl", text: "G" });
  g.append(gn, gl);
  const flag = s("text", { x: cx, y: cy - r * 0.35, class: "pr-flag" });
  g.append(flag);
  const el = h("div", { class: "df-pr pr-steel" + (o.compact ? " is-compact" : "") }, svg);
  const altScale = (v) => (v < 2000 ? [0.3, 20, 100] : v < 20000 ? [0.03, 200, 1000] : [0.003, 2000, 10000]);
  let aScale = null;
  return {
    el,
    range(rg) { sp.scale(th / (rg * 0.55), rg / 30, rg / 6); },
    update(v) {
      api.setData(el, "unknown", v.live ? null : "1");
      const sv = fmt.speed(v.speed);
      sp.set(v.speed, sv.v);
      const as = known(v.alt) ? altScale(Math.abs(v.alt)) : null;
      if (as && (!aScale || as[0] !== aScale[0])) { aScale = as; al.scale(...as); }
      al.set(v.alt, known(v.alt) ? fmt.altitude(v.alt).v : "");
      if (!known(v.alt)) setText(svg.querySelectorAll(".tp-n")[1], v.space ? api.t("space").toUpperCase() : "– – –");
      if (hdg) hdg.set(v.hdg);
      if (known(v.g)) nd.set(ang(v.g));
      if (known(v.gmax)) setAttr(tell, "transform", `rotate(${ang(v.gmax).toFixed(1)} ${cx} ${cy})`);
      setText(gn, known(v.g) ? Math.abs(v.g).toFixed(1) : "– –");
      api.setData(el, "gt", !known(v.g) ? null : v.g > 8 ? "r" : v.g > 6 ? "a" : null);
      setText(flag, v.live ? "" : api.tt("flagOff"));
    },
  };
}
steelPrimary.init = (a) => a.range(300);

// ---------------- Brass ----------------
function guilloche(api, cx, cy, r, n) {
  let d = "";
  for (let i = 0; i < n; i++) {
    const a = (i * Math.PI) / n, c = Math.cos(a), sn = Math.sin(a), ry = r * 0.42;
    d += `M${f1(cx + r * c)} ${f1(cy + r * sn)}A${f1(r)} ${f1(ry)} ${f1(a / RAD)} 1 0 ${f1(cx - r * c)} ${f1(cy - r * sn)}A${f1(r)} ${f1(ry)} ${f1(a / RAD)} 1 0 ${f1(cx + r * c)} ${f1(cy + r * sn)}`;
  }
  return api.s("path", { d, class: "pr-guil" });
}
function brassPrimary(api, o) {
  const { s, h, setAttr, setText, fmt } = api;
  const S = 300, cx = 150, cy = 150, R = 146;
  const svg = s("svg", { class: "pr-svg", viewBox: `0 0 ${S} ${S}`, "aria-hidden": "true" });
  svg.append(s("circle", { cx, cy, r: R, class: "pr-face" }), guilloche(api, cx, cy, R - 40, 36), guilloche(api, cx, cy, 34, 18),
    s("circle", { cx, cy, r: R - 6, class: "pr-rim" }), s("circle", { cx, cy, r: R - 30, class: "pr-rim2" }));
  // the chapter ring: speed; its figures step up when the ship outruns them
  const a0 = -135, a1 = 135, labs = [];
  for (let i = 0; i <= 60; i++) {
    const a = mix(a0, a1, i / 60), big = i % 10 === 0, mid = i % 5 === 0;
    const [x0, y0] = pt(cx, cy, R - 8, a), [x1, y1] = pt(cx, cy, R - (big ? 24 : mid ? 18 : 13), a);
    svg.append(s("line", { x1: x0, y1: y0, x2: x1, y2: y1, class: big ? "pr-mj" : "pr-mn" }));
    if (big) { const [x, y] = pt(cx, cy, R - 40, a); const tx_ = s("text", { x, y: f1(y + 7), class: "pr-ch" }); labs.push([i, tx_]); svg.append(tx_); }
  }
  // registers: V/S at nine, G at three
  const reg = (sx, name, lo, hi, list, bands, fmtv) => {
    const rr = 29, sy = cy + 14;
    svg.append(s("circle", { cx: sx, cy: sy, r: rr + 4, class: "pr-reg" }));
    const g = s("g", {});
    svg.append(g);
    const ang = gArc(api, g, sx, sy, rr, -130, 130, lo, hi, { bands, step: list.step, lab: list.lab, lm: 6, ls: 3, lr: 13, fs: 10, fmt: fmtv, bandOut: -3 });
    svg.append(s("text", { x: sx, y: sy + rr - 4, class: "pr-rn", text: name }));
    const nd = needle(api, svg, sx, sy, rr - 4, "reg", 2.4);
    svg.append(s("circle", { cx: sx, cy: sy, r: 3.6, class: "pr-boss" }));
    return { ang, nd, sx, sy, rr };
  };
  const vsMap = (v) => Math.sign(v) * Math.min(1, Math.pow(Math.abs(v) / 50, 0.6)) * 50;
  const vsr = reg(cx - 60, "V/S", -50, 50, { step: 10, lab: 25 }, [], (v) => String(Math.abs(v)));
  const gr = reg(cx + 60, "G", -2, 10, { step: 1, lab: 4 }, [[6, 8, "a"], [8, 10, "r"]]);
  const gtell = s("path", { class: "pr-tell", d: `M${gr.sx} ${gr.sy - gr.rr - 1} l-3.6 -6 h7.2 z` });
  svg.append(gtell);
  // apertures
  const ap = (y, w, cls) => { svg.append(s("rect", { x: cx - w / 2, y: y - 15, width: w, height: 30, rx: 15, class: "pr-ap" })); const t = s("text", { x: cx, y: y + 8, class: "pr-apn " + cls }); svg.append(t); return t; };
  const spN = ap(cy - 64, 84, "sp"), alN = ap(cy + 76, 96, "al");
  const spU = s("text", { x: cx, y: cy - 38, class: "pr-u", text: "m/s" }), alU = s("text", { x: cx, y: cy + 104, class: "pr-u", text: "m" });
  svg.append(spU, alU);
  const hand = needle(api, svg, cx, cy, R - 26, "main", 5.5);
  svg.append(s("circle", { cx, cy, r: 8, class: "pr-boss" }), s("circle", { cx: cx - 2, cy: cy - 2.4, r: 3, class: "pr-boss-hi" }));
  const flag = s("text", { x: cx, y: cy + 46, class: "pr-flag" });
  svg.append(flag);
  const bezel = h("span", { class: "pr-bezel" }, h("i", { class: "pr-knurl" }), svg, h("i", { class: "pr-glass" }));
  const el = h("div", { class: "df-pr pr-brass" + (o.compact ? " is-compact" : "") }, bezel);
  // the dial stays round: as large as the bay lets it be
  let seen = false;
  const ro = new ResizeObserver(() => {
    if (!el.isConnected) { if (seen) ro.disconnect(); return; }
    seen = true;
    api.setStyle(bezel, "--d", Math.floor(Math.min(el.clientWidth, el.clientHeight)) + "px");
  });
  ro.observe(el);
  let rg = 300;
  return {
    el,
    range(r) { rg = r; for (const [i, t] of labs) setText(t, String((i / 60) * r)); },
    update(v) {
      api.setData(el, "unknown", v.live ? null : "1");
      if (known(v.speed)) hand.set(mix(a0, a1, Math.min(1.02, v.speed / rg)));
      const sv = fmt.speed(v.speed);
      setText(spN, sv.unknown ? "– – –" : sv.v); setText(spU, sv.unknown ? "m/s" : sv.u || "");
      const av = fmt.altitude(v.alt);
      setText(alN, v.space ? api.t("space") : av.unknown ? "– – – –" : av.v); setText(alU, av.unknown ? "" : av.u || "");
      if (known(v.vs)) vsr.nd.set(vsr.ang(vsMap(v.vs)));
      if (known(v.g)) gr.nd.set(gr.ang(v.g));
      if (known(v.gmax)) setAttr(gtell, "transform", `rotate(${gr.ang(v.gmax).toFixed(1)} ${gr.sx} ${gr.sy})`);
      api.setData(el, "gt", !known(v.g) ? null : v.g > 8 ? "r" : v.g > 6 ? "a" : null);
      setText(flag, v.live ? "" : api.tt("flagOff"));
    },
  };
}
brassPrimary.init = (a) => a.range(300);

// ---------------- the quantum telegraph (shared geometry) ----------------
export const PHASES = ["off", "idle", "spool", "ready", "travel", "cool"];
export function telegraph(api, skin) {
  const { s, h, setAttr, setData } = api;
  const W = 380, cx = 190, cy = 196, R0 = 104, R1 = 172;
  const svg = s("svg", { class: "tg-svg", viewBox: `0 0 ${W} 212`, "aria-hidden": "true" });
  svg.append(s("path", { class: "tg-plate", d: `M${cx - R1 - 6} ${cy} A${R1 + 6} ${R1 + 6} 0 0 1 ${cx + R1 + 6} ${cy} Z` }));
  const secs = PHASES.map((k, i) => {
    const a0 = -90 + i * 30, a1 = a0 + 30, am = a0 + 15;
    const [p0x, p0y] = pt(cx, cy, R1, a0), [p1x, p1y] = pt(cx, cy, R1, a1), [q1x, q1y] = pt(cx, cy, R0, a1), [q0x, q0y] = pt(cx, cy, R0, a0);
    const path = s("path", { class: "tg-sec", d: `M${p0x} ${p0y} A${R1} ${R1} 0 0 1 ${p1x} ${p1y} L${q1x} ${q1y} A${R0} ${R0} 0 0 0 ${q0x} ${q0y} Z`, "data-k": k, "data-i": i % 2 });
    const [lx, ly] = pt(cx, cy, (R0 + R1) / 2, am);
    const label = s("text", { class: "tg-lb", x: lx, y: ly, transform: `rotate(${am} ${lx} ${ly})`, dy: "0.35em", text: api.tt("tg." + k).toUpperCase() });
    svg.append(path, label);
    return { k, path, label };
  });
  // spool on the inner ring, calibration as its tell-tale
  const ri = 88;
  svg.append(s("path", { class: "tg-track", d: api.arcPath(cx, cy, ri, -90, 90) }));
  const prog = s("path", { class: "tg-prog", d: api.arcPath(cx, cy, ri, -90, 90), pathLength: 100, "stroke-dasharray": "0 100" });
  const cal = s("path", { class: "tg-cal", d: `M${cx} ${cy - ri + 9} l-6 10 h12 z` });
  svg.append(prog, cal);
  for (let i = 0; i <= 10; i++) { const a = -90 + i * 18, [x0, y0] = pt(cx, cy, ri - 6, a), [x1, y1] = pt(cx, cy, ri - (i % 5 ? 11 : 16), a); svg.append(s("line", { class: "tg-tk", x1: x0, y1: y0, x2: x1, y2: y1 })); }
  const nd = needle(api, svg, cx, cy, R1 - 6, "tg", skin === "brass" ? 6 : 4);
  svg.append(s("circle", { cx, cy, r: 16, class: "tg-hub" }), s("circle", { cx, cy, r: 5, class: "tg-hub2" }));
  const el = h("div", { class: "df-tg" }, svg);
  const sm = api.smooth(0, (p) => setAttr(prog, "stroke-dasharray", `${(p * 100).toFixed(1)} 100`), { tau: 0.2 });
  const smc = api.smooth(0, (p) => setAttr(cal, "transform", `rotate(${(-90 + p * 180).toFixed(1)} ${cx} ${cy})`), { tau: 0.2 });
  return {
    el,
    set(phase, spool, calv, live) {
      const i = PHASES.indexOf(phase);
      setData(el, "unknown", live ? null : "1");
      for (const x of secs) setData(x.path, "on", x.k === phase ? "1" : null);
      for (const x of secs) setData(x.label, "on", x.k === phase ? "1" : null);
      if (i >= 0) nd.set(-75 + i * 30);
      sm.set(known(spool) ? api.clamp(spool) : 0); smc.set(known(calv) ? api.clamp(calv) : 0);
      setData(cal, "hide", known(calv) ? null : "1");
    },
  };
}

// ---------------- the shield plan ----------------
const ARCS = { 4: [[-42, 42], [138, 222], [228, 312], [48, 132]], 2: [[-86, 86], [94, 266]], 1: [[0, 359.9]] };
export function shieldPlan(api) {
  const { s, h, setAttr, setData } = api;
  const C = 110, r = 96;
  const svg = s("svg", { class: "sp-svg", viewBox: "0 0 220 220", "aria-hidden": "true" });
  svg.append(s("circle", { cx: C, cy: C, r: r + 10, class: "sp-ring" }), s("circle", { cx: C, cy: C, r: r - 16, class: "sp-ring2" }));
  svg.append(s("path", { class: "sp-hull", d: "M110 34 C116 34 120 50 121 66 L123 88 L160 112 L163 132 L124 126 L122 144 L138 160 L136 170 L116 165 L110 178 L104 165 L84 170 L82 160 L98 144 L96 126 L57 132 L60 112 L97 88 L99 66 C100 50 104 34 110 34 Z" }),
    s("path", { class: "sp-det", d: "M110 56 L110 160 M97 88 L123 88 M86 122 L134 122" }));
  const tracks = [], arcs = [];
  for (let i = 0; i < 4; i++) { const t = s("path", { class: "sp-tr" }), a = s("path", { class: "sp-arc", pathLength: 100 }); svg.append(t, a); tracks.push(t); arcs.push(a); }
  const el = h("div", { class: "df-sp" }, svg);
  let n = -1;
  return {
    el,
    set(faces, count, on, drop) {
      if (count !== n) {
        n = count;
        const L = ARCS[count] || [];
        arcs.forEach((a, i) => { const d = L[i] ? api.arcPath(C, C, r, L[i][0], L[i][1]) : ""; setAttr(a, "d", d); setAttr(tracks[i], "d", d); });
      }
      arcs.forEach((a, i) => {
        const f = faces ? faces[i] : null;
        setAttr(a, "stroke-dasharray", known(f) && on !== false ? `${(api.clamp(f) * 100).toFixed(1)} 100` : "0 100");
        setData(a, "tone", !known(f) ? null : f < 0.2 ? "r" : f < 0.45 ? "a" : null);
        setData(tracks[i], "unknown", known(f) ? null : "1");
        if (drop && drop[i]) { a.classList.remove("is-drop"); a.getBoundingClientRect(); a.classList.add("is-drop"); }
      });
      setData(el, "off", on === false ? "1" : null);
    },
  };
}

export const ART = { steel: { primary: (api, o) => { const a = steelPrimary(api, o); steelPrimary.init(a); return a; } }, brass: { primary: (api, o) => { const a = brassPrimary(api, o); brassPrimary.init(a); return a; } } };
