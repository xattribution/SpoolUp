// Chrysalis views: quantum (the iris), power (the triad), shields (the membrane), doors,
// opmode (a bloom hub), emergency, perf.
import { cluster, cell, actCell, comb, stage, watch, hub, tx, levelTone, HR } from "./parts.js";

const hexPts = (r, rot = 0, cx = 100, cy = 100) => Array.from({ length: 6 }, (_, i) => {
  const a = (i * 60 + rot) * Math.PI / 180;
  return (cx + r * Math.cos(a)).toFixed(1) + "," + (cy + r * Math.sin(a)).toFixed(1);
}).join(" ");

/** Quantum: concentric hex rings contract and brighten as the drive spools and calibrates; in
 *  travel they stream outward. The core engages with a hold while it fills. */
export function quantum(model, api) {
  const { h, s, t, fmt, setText, setData, setStyle } = api;
  const p = cluster(api, model, "cy-hero");
  const N = 7;
  const rings = [];
  const g = s("g", { class: "q-rings" });
  for (let i = 0; i < N; i++) {
    const r = s("g", { class: "qr", style: { "--i": String(i) } }, s("polygon", { points: hexPts(73 + i * 4.3, i * 6) }));
    rings.push(r); g.append(r);
  }
  const svg = s("svg", { class: "q-svg", viewBox: "0 0 200 200", "aria-hidden": "true" }, s("circle", { cx: 100, cy: 100, r: 99, class: "q-halo" }), s("circle", { cx: 100, cy: 100, r: 61, class: "q-well" }), g);
  const phase = h("span", { class: "q-phase" }), dest = h("b", { class: "q-dest" }), hint = h("span", { class: "q-hint" }), pcts = h("span", { class: "q-pcts" });
  const core = cell(api, { tag: "button", cls: "q-core cx-hub", aria: model.actions.engage ? model.actions.engage.label : "" });
  const iris = h("div", { class: "q-iris" }, svg, h("div", { class: "q-top" }, phase, dest), core.el, h("div", { class: "q-bot" }, pcts, hint));
  const rDist = cell(api, { label: t("q.dist"), cls: "cx-read" }), rEta = cell(api, { label: t("q.eta"), cls: "cx-read" }), rFuel = cell(api, { label: t("qt"), cls: "cx-lvl" });
  const qmode = actCell(api, model, "mode", { label: t("op.qnav") });
  const map = actCell(api, model, "map");
  const nav = actCell(api, model, "nav", { label: "NAV", icon: false });
  const st = stage(api, 3.36, 4.05, "q-stage");
  const strip = [rDist, rEta, rFuel, qmode, map, nav].filter(Boolean);
  let shape = null;
  function place(wide) {
    if (shape === wide) return;
    shape = wide;
    if (wide) {
      st.resize(4.62, 3.04);
      st.add(iris, 1.52, 1.52, 3.0, 1);
      strip.forEach((c, i) => { const col = i % 2, row = Math.floor(i / 2); st.add(c.el, 3.47 + col * 0.66, 0.45 + row * 0.76 + col * 0.38, 0.86); });
    } else {
      // three staggered columns; a row step taller than a cell, so rows never overlap
      st.resize(3.1, 5.24);
      st.add(iris, 1.55, 1.52, 3.0, 1);
      strip.forEach((c, i) => { const col = i % 3, row = Math.floor(i / 3); st.add(c.el, 0.6 + col * 0.95, 3.44 + row * 1.04 * HR + (col % 2) * 1.04 * HR / 2, 1.0); });
    }
  }
  place(false);
  // whichever shape gives the iris more room
  watch(st.fit, (w, hh) => place(Math.min(w / 4.62, hh / 3.04) > Math.min(w / 3.1, hh / 5.24)));
  p.body.append(st.fit);

  let phaseNow = "none", tripEta = null, canHold = false;
  // hold until the core fills: a confirm-style gesture, so it commits (engage is a `hold`
  // action: the game gets the key held for the catalog's time, released even if the page goes)
  api.bind(core.el, {
    mode: "arm", ms: 850, sound: false, haptic: false,
    onArmStart: () => { api.haptic("arm"); api.sound("qspool"); setData(core.el, "arming", "1"); },
    onProgress: (x) => core.set({ st: "lvl", level: x, tone: null }),
    onFire: () => { api.haptic("armed"); api.sound(phaseNow === "ready" ? "qjump" : "armed"); model.commit("engage"); },
    onCancel: () => setData(core.el, "arming", null),
    onDone: () => setTimeout(() => { setData(core.el, "arming", null); paintCore(); }, 260),
  });
  if (model.actions.engage) api.onAck(model.actions.engage.id, (r) => { setData(core.el, "ack", r.ok ? "ok" : "err"); if (!r.ok) setText(hint, t("err." + (r.err || "unknown"))); setTimeout(() => setData(core.el, "ack", null), r.ok ? 500 : 2200); });
  let last = null;
  function paintCore() {
    const v = last;
    if (!v || core.el.dataset.arming) return;
    if (v.phase === "travel") core.set({ st: "on", tone: null, value: fmt.duration(v.eta).v, unit: "", label: t("q.eta"), text: "" });
    else core.set({ st: v.phase === "ready" ? "on" : v.phase === "spooling" ? "lvl" : canHold ? "off" : "unk", level: v.phase === "spooling" ? Math.min(v.spool ?? 0, v.cal ?? 0) : undefined, tone: v.phase === "cool" ? "caution" : null, value: "", unit: "", label: model.actions.engage ? model.actions.engage.short : "", text: "" });
  }
  model.on((v) => {
    last = v;
    phaseNow = v.phase;
    setData(p.el, "phase", v.phase);
    canHold = ["idle", "spooling", "ready"].includes(v.phase) && !(v.phase === "idle" && v.mm === "scm");
    api.setAttr(core.el, "aria-disabled", canHold ? null : "true");
    setText(phase, t("q." + v.phase));
    setText(dest, v.dest || (v.phase === "idle" || v.phase === "spooling" ? t("q.noDest") : ""));
    setData(dest, "none", v.dest ? null : "1");
    const sp = v.spool ?? 0, cal = v.cal ?? 0;
    rings.forEach((r, i) => {
      const k = (i + 1) / N;
      const lit = v.phase === "ready" || v.phase === "travel" || (v.phase === "spooling" && sp >= k - 0.001) || (v.phase === "cool" && sp >= k);
      setData(r, "lit", lit ? "1" : null);
      const squeeze = v.phase === "spooling" || v.phase === "ready" ? cal : 0;
      setStyle(r, "transform", `scale(${(1 - squeeze * 0.12 * (i / (N - 1))).toFixed(3)}) rotate(${(squeeze * (N - i) * 1.6).toFixed(1)}deg)`);
    });
    if (v.phase === "travel") {
      if (tripEta == null || v.eta > tripEta) tripEta = v.eta;
      setText(pcts, `${fmt.text(fmt.distance(v.dist))}`);
      setText(hint, tx(api, "travel"));
    } else {
      tripEta = null;
      setText(pcts, v.phase === "spooling" ? `${t("q.spool")} ${Math.round(sp * 100)}%  ·  ${t("q.cal")} ${Math.round(cal * 100)}%` : "");
      setText(hint, v.phase === "idle" ? (v.mm === "scm" ? t("q.needNav") : t("q.holdSpool")) : v.phase === "spooling" ? tx(api, "fill") :v.phase === "ready" ? t("q.holdJump") : v.phase === "none" ? t("q.none") : "");
    }
    paintCore();
    const fd = fmt.distance(v.dist);
    rDist.set({ st: v.dist == null ? "unk" : "read", value: fd.v, unit: fd.u });
    const fe = v.phase === "travel" ? fmt.speed(v.speed) : fmt.duration(v.eta);
    rEta.set({ st: (v.phase === "travel" ? v.speed : v.eta) == null ? "unk" : "read", value: fe.v, unit: fe.u, label: v.phase === "travel" ? t("speed") : t("q.eta") });
    const ff = fmt.percent(v.fuel);
    rFuel.set(v.fuel == null ? { st: "unk", value: "—", unit: "" } : { st: "lvl", level: v.fuel, tone: levelTone(v.fuel, 0.1, 0.25), value: ff.v, unit: ff.u });
    if (nav) { setData(nav.el, "hide", v.mm === "scm" && v.phase === "idle" ? null : "1"); nav.update(null, ""); }
    qmode && qmode.update(v.act.mode, v.inQnav ? t("on") : "");
    map && map.update(null, "");
  });
  return p.el;
}

/** Power: the triad. Three big cells around the master core fill with light when on; the
 *  assignment steps are small satellites (the game doesn't report the levels, so none are shown). */
export function power(model, api) {
  const { h, t, setData, setText } = api;
  const p = cluster(api, model, "cy-hero");
  const st = stage(api, 3.7, 3.2, "pw-stage");
  const W = 1.0;
  let C = [1.85, 1.55];
  const core = actCell(api, model, "all", { label: t("pw.all"), cls: "pw-core cx-hub" });
  // weapons up, thrusters lower left, shields lower right; − and + sit on the outer side
  const DIR = { weapons: [0, -HR], engines: [-0.75, HR / 2], shields: [0.75, HR / 2] };
  const SAT = { weapons: [[-0.66, -0.5], [0.66, -0.5]], engines: [[-0.8, -0.24], [-0.46, 0.66]], shields: [[0.46, 0.66], [0.8, -0.24]] };
  const PRE = { weapons: "w", engines: "e", shields: "s" };
  const sys = model.value.systems.map((x) => {
    const c = actCell(api, model, x.key, { label: x.label, cls: "pw-sys" });
    // the satellites step the assignment: a big sign under the system's own icon, so the pairs
    // can't be mixed up and no language has to fit a satellite
    const sysIcon = model.actions[x.key] && model.actions[x.key].icon;
    const sat = [["Down", "−"], ["Up", "+"]].map(([suf, sign]) => {
      const k = actCell(api, model, PRE[x.key] + suf, { label: sign, iconName: sysIcon, cls: "cx-sat pw-sat" });
      if (k) k.update(null, "");
      return k;
    });
    // the system cell is a hub: a tap toggles its power; hold and slide for max, +, − and min
    const steps = ["Max", "Up", "Down", "Min"].map((suf) => PRE[x.key] + suf).filter((k) => model.actions[k]);
    if (c && steps.length) {
      hub(api, c.el, {
        title: x.label,
        primary: () => { model.press(x.key); },
        // the toggle blooms too, so a keyboard (which opens the bloom) reaches everything
        petals: () => [x.key, ...steps].map((k) => ({ key: k, label: model.actions[k].short, icon: model.actions[k].icon, run: () => model.press(k) })),
      });
    }
    return { key: x.key, c, sat };
  });
  const ready = actCell(api, model, "ready", { label: t("pw.ready"), cls: "cx-sat" });
  const reset = actCell(api, model, "reset", { label: t("pw.reset"), iconName: "reset", cls: "cx-sat" });
  const others = h("div", { class: "pw-others" });
  const oth = model.value.others.map((o) => { const el = h("span", { class: "pw-o" }, h("i"), h("span", { text: o.label })); others.append(el); return el; });
  let shape = null;
  function place(tall) {
    if (shape === tall) return;
    shape = tall;
    // the weapons satellites sit above the weapons cell: the triad starts low enough that they
    // stay inside the stage (not under the cluster's title), and the others row clears the
    // lower satellites
    C = [1.85, tall ? 1.82 : 1.87];
    st.resize(3.7, tall ? 4.82 : 3.76);
    core && st.add(core.el, C[0], C[1], W);
    for (const x of sys) {
      const [dx, dy] = DIR[x.key];
      const cx = C[0] + dx * W, cy = C[1] + dy * W;
      x.c && st.add(x.c.el, cx, cy, W * 0.98);
      x.sat.forEach((k, i) => k && st.add(k.el, cx + SAT[x.key][i][0] * 1.12, cy + SAT[x.key][i][1] * 1.12, 0.67));
    }
    if (tall) { ready && st.add(ready.el, 1.3, 3.72, 0.9); reset && st.add(reset.el, 2.4, 3.72, 0.9); st.add(others, C[0], 4.5, 3.5, 0.16); }
    else { ready && st.add(ready.el, 0.42, 0.42, 0.72); reset && st.add(reset.el, 3.28, 0.42, 0.72); st.add(others, C[0], 3.58, 3.5, 0.08); }
  }
  place(false);
  watch(st.fit, (w, hh) => place(api.size.cls === "phone" ? api.size.orient === "portrait" : w / Math.max(1, hh) < 0.95));
  p.body.append(st.fit);
  model.on((v) => {
    for (const x of sys) {
      const s2 = v.systems.find((y) => y.key === x.key);
      x.c && x.c.update({ ...v.act[x.key], on: s2.on, known: s2.on != null, stateless: false }, s2.on == null ? "—" : s2.on ? t("on") : t("off"));
    }
    core && core.update({ on: v.plants, known: v.plants != null }, v.plants == null ? "—" : v.plants ? t("on") : t("off"));
    ready && ready.update(null, "");
    reset && reset.update(null, "");
    v.others.forEach((o, i) => setData(oth[i], "on", o.on == null ? null : String(o.on)));
    setText(p.meta, v.has || !v.live ? "" : t("noShip"));
  });
  return p.el;
}

/** Shields: a four-lobed membrane. Each lobe's thickness and light are its face's level; a hit
 *  ripples across the lobe. The lobes themselves raise their face. */
const LOBES = [["front", 0], ["right", 90], ["back", 180], ["left", 270]];
const FACE_I = { front: 0, back: 1, left: 2, right: 3 };
function lobePath(api, a, r0, r1, span = 70) {
  const [x0, y0] = api.polar(150, 150, r1, a - span / 2), [x1, y1] = api.polar(150, 150, r1, a + span / 2);
  const [x2, y2] = api.polar(150, 150, r0, a + span / 2 - 4), [x3, y3] = api.polar(150, 150, r0, a - span / 2 + 4);
  const [cx, cy] = api.polar(150, 150, r1 + (r1 - r0) * 0.5 + 6, a), [ci, cj] = api.polar(150, 150, r0 - 4, a);
  const f = (n) => n.toFixed(1);
  return `M${f(x0)} ${f(y0)}Q${f(cx)} ${f(cy)} ${f(x1)} ${f(y1)}L${f(x2)} ${f(y2)}Q${f(ci)} ${f(cj)} ${f(x3)} ${f(y3)}Z`;
}
export function shields(model, api) {
  const { h, s, t, fmt, setText, setData, setAttr, setStyle } = api;
  const p = cluster(api, model, "cy-hero");
  const R0 = 92, RMAX = 136;
  const lobes = LOBES.map(([k, a]) => {
    const shell = s("path", { d: lobePath(api, a, R0, RMAX), class: "lb-shell" });
    const fill = s("path", { d: lobePath(api, a, R0, R0 + 4), class: "lb-fill" });
    const rip = s("path", { d: lobePath(api, a, R0, RMAX), class: "lb-rip" });
    const g = s("g", { class: "lb", data: { k } }, shell, fill, rip);
    return { k, a, g, fill, rip, lv: -1 };
  });
  const bubble = s("circle", { cx: 150, cy: 150, r: 118, class: "lb-bubble" });
  const coreHex = s("polygon", { points: hexPts(64, 0, 150, 150), class: "sh-core" });
  const coreHex2 = s("polygon", { points: hexPts(52, 30, 150, 150), class: "sh-core2" });
  const svg = s("svg", { class: "sh-svg", viewBox: "0 0 300 300", "aria-hidden": "true" }, bubble, coreHex, coreHex2, ...lobes.map((l) => l.g));
  const total = h("b", { class: "sh-total" }), totalU = h("small", { text: "%" }), state = h("span", { class: "sh-state" });
  const st = stage(api, 3.1, 3.12, "sh-stage");
  st.add(svg, 1.55, 1.42, 2.84, 1);
  st.add(h("div", { class: "sh-mid" }, h("span", { class: "sh-cap", text: t("shields") }), h("span", { class: "sh-n" }, total, totalU), state), 1.55, 1.42, 1.0, 0.7);
  // the face controls are the lobes: a transparent hit area over each
  const POS = { front: [1.55, 0.3, 1.3, 0.48], back: [1.55, 2.54, 1.3, 0.48], left: [0.32, 1.42, 0.62, 1.9], right: [2.78, 1.42, 0.62, 1.9] };
  const faceBtns = lobes.map((l) => {
    const a = model.actions[l.k];
    const val = h("b"), lbl = h("span", { text: t("face." + l.k) });
    const b = h("button", { class: "sh-face sh-" + l.k, type: "button", "aria-label": a ? a.label : t("face." + l.k) }, lbl, val);
    if (a) { api.bind(b, { mode: "tap", onFire: () => { l.g.classList.remove("is-raise"); void l.g.getBoundingClientRect(); l.g.classList.add("is-raise"); model.press(l.k); } }); api.onAck(a.id, (r) => { setData(b, "ack", r.ok ? "ok" : "err"); setTimeout(() => setData(b, "ack", null), r.ok ? 450 : 1800); }); }
    const [x, y, w, hr] = POS[l.k];
    st.add(b, x, y, w, hr);
    return { ...l, b, val };
  });
  const pow = actCell(api, model, "power", { label: t("sys.shields"), cls: "cx-sat" });
  const reset = actCell(api, model, "reset", { label: t("pw.reset"), iconName: "reset", cls: "cx-sat" });
  pow && st.add(pow.el, 0.42, 2.7, 0.7);
  reset && st.add(reset.el, 2.68, 2.7, 0.7);
  p.body.append(st.fit);
  let hits = model.value.hits;
  model.on((v) => {
    const n = v.count;
    setData(p.el, "faces", String(n));
    const tf = fmt.percent(v.level);
    setText(total, v.level == null ? "—" : tf.v); setText(totalU, v.level == null ? "" : "%");
    setData(total, "tone", levelTone(v.level, 0.25, 0.45));
    setText(state, v.fault ? "FAULT" : v.on === false ? t("off") : "");
    setData(state, "tone", v.fault ? "danger" : null);
    setData(bubble, "on", n === 1 ? "1" : null);
    setStyle(bubble, "opacity", n === 1 && v.faces[0] != null ? (0.25 + 0.75 * v.faces[0]).toFixed(2) : "");
    faceBtns.forEach((f) => {
      const i = FACE_I[f.k];
      const val = n === 4 || (n === 2 && i < 2) ? v.faces[i] : null;
      const show = val != null;
      const lv = show ? Math.round(val * 100) / 100 : -1;
      if (lv !== f.lv) { f.lv = lv; setAttr(f.fill, "d", lobePath(api, f.a, R0, R0 + 4 + Math.max(0, lv) * (RMAX - R0 - 4))); }
      setData(f.g, "tone", show ? levelTone(val, 0.2, 0.45) : null);
      setData(f.g, "unk", show ? null : n === 0 || n === 4 || (n === 2 && i < 2) ? "1" : "na");
      setStyle(f.fill, "opacity", show ? (0.35 + 0.65 * val).toFixed(2) : "0");
      setText(f.val, show ? fmt.percent(val).v + "%" : "—");
      setData(f.b, "na", (n === 2 && i >= 2) || n === 1 ? "1" : null);
      if (v.drop[i]) { f.g.classList.remove("is-hit"); void f.g.getBoundingClientRect(); f.g.classList.add("is-hit"); }
    });
    if (v.hits !== hits) { hits = v.hits; p.el.classList.remove("is-hit"); void p.el.offsetWidth; p.el.classList.add("is-hit"); }
    pow && pow.update({ on: v.on, known: v.on != null }, v.on == null ? "—" : v.on ? t("on") : t("off"));
    reset && reset.update(null, "");
    setText(p.meta, v.fault ? "FAULT" : "");
    setData(p.meta, "tone", v.fault ? "danger" : null);
  });
  return p.el;
}

/** Doors & lights: toggles that fill with light, and the all-doors steps as small lozenges. */
export function doors(model, api) {
  const { h, t } = api;
  const p = cluster(api, model);
  const ks = {
    doors: actCell(api, model, "doors", { iconName: "door" }),
    locks: actCell(api, model, "locks", { iconName: "lock" }),
    lights: actCell(api, model, "lights"),
    ports: actCell(api, model, "ports", { iconName: "lock" }),
    lamp: actCell(api, model, "lamp"),
  };
  const cb = comb(api, Object.values(ks).filter(Boolean).map((c) => ({ el: c.el })), { min: 104, max: 5 });
  const row = h("div", { class: "cy-lozrow" });
  for (const k of ["open", "close", "lock", "unlock"]) { const x = loz(api, model, k); if (x) row.append(x); }
  p.body.append(cb.fit, row);
  model.on((v) => {
    const word = (on, a, b) => (on == null ? "—" : on ? a : b);
    ks.doors && ks.doors.update({ on: v.open, known: v.open != null }, word(v.open, t("w.open"), t("w.closed")));
    ks.locks && ks.locks.update({ on: v.locked, known: v.locked != null }, word(v.locked, t("w.locked"), t("w.unlocked")));
    ks.lights && ks.lights.update({ on: v.lights, known: v.lights != null }, word(v.lights, t("on"), t("off")));
    ks.ports && ks.ports.update({ on: v.ports, known: v.ports != null, assumed: true }, v.ports == null ? "—" : "≈ " + word(v.ports, t("w.locked"), t("w.unlocked")));
    ks.lamp && ks.lamp.update({ on: v.lamp, known: v.lamp != null }, word(v.lamp, t("on"), t("off")));
  });
  return p.el;
}
/** A wide hex lozenge for a stateless step. */
export function loz(api, model, k, label) {
  const a = model.actions[k];
  if (!a) return null;
  const { h, s } = api;
  const el = h("button", { class: "cy-loz", type: "button", title: a.keys ? `${a.label} · ${a.keys}` : a.label },
    s("svg", { viewBox: "0 0 200 100", preserveAspectRatio: "none", "aria-hidden": "true" }, s("path", { d: "M22 3H178L197 50L178 97H22L3 50Z", "vector-effect": "non-scaling-stroke" })),
    h("span", { text: label || a.short }));
  api.bind(el, { mode: "tap", onFire: () => model.press(k) });
  api.onAck(a.id, (r) => { api.setData(el, "ack", r.ok ? "ok" : "err"); setTimeout(() => api.setData(el, "ack", null), r.ok ? 450 : 1800); });
  return el;
}

/** Operator mode: a hub that shows the game's real mode; the modes bloom around it. */
export function opmode(model, api) {
  const { h, s, t, setData, setText } = api;
  const p = cluster(api, model);
  const st = stage(api, 2.4, 1.9, "op-stage");
  const hc = cell(api, { tag: "button", cls: "cx-hub op-hub", aria: model.title });
  st.add(hc.el, 1.2, 0.8, 1.2);
  // buds: where the petals will bloom, the live one lit (an indicator, not a control)
  const modes = model.value.modes;
  const buds = s("svg", { class: "op-buds", viewBox: "0 0 100 100", "aria-hidden": "true" });
  const budEls = modes.map((m, i) => { const [x, y] = api.polar(50, 50, 44, (i / modes.length) * 360); const c = s("circle", { cx: x.toFixed(1), cy: y.toFixed(1), r: 3.2 }); buds.append(c); return [m.key, c]; });
  st.add(buds, 1.2, 0.8, 1.56, 1);
  // the hint gets two lines of room under the buds (it wraps in half-width phone clusters)
  st.add(h("span", { class: "op-seat" }), 1.2, 1.72, 2.36, 0.14);
  const seat = st.el.lastChild;
  p.body.append(st.fit);
  let op = null;
  hub(api, hc.el, {
    title: model.title,
    petals: () => [...model.value.modes.map((m) => ({ key: m.key, label: m.label, sel: op === m.key, run: () => model.press(m.key) })),
      ...(model.actions.next ? [{ key: "next", label: model.actions.next.short, icon: "cycle", run: () => model.press("next") }] : [])],
  });
  model.on((v) => {
    op = v.op;
    hc.set({ st: v.op ? "on" : "unk", value: "", label: v.op ? t("op." + v.op) : "—", text: "" });
    for (const [k, c] of budEls) setData(c, "on", k === v.op ? "1" : null);
    setText(seat, tx(api, "choose"));
    setText(p.meta, v.seat || "");
  });
  return p.el;
}

/** Emergency: guarded cells; a membrane closes around the cell while you hold. */
export function emergency(model, api) {
  const { t } = api;
  const p = cluster(api, model, "cy-danger");
  const cs = ["exit", "eject", "destruct"].map((k) => actCell(api, model, k, { guard: { mode: "arm", ms: k === "destruct" ? 2000 : 1400 }, cls: "cx-em" })).filter(Boolean);
  const cb = comb(api, cs.map((c) => ({ el: c.el })), { min: 100, max: 3 });
  p.body.append(cb.fit);
  model.on(() => { for (const c of cs) c.update(null, t("hold")); });
  return p.el;
}

export function perf(model, api) {
  const { h, t, fmt, setText } = api;
  const p = cluster(api, model);
  const cells = [["fps", "FPS", fmt.count], ["sfps", t("perf.sfps"), fmt.count], ["ping", t("perf.ping"), fmt.ms], ["latency", t("perf.deck"), fmt.ms]]
    .map(([k, label, f]) => ({ k, f, c: cell(api, { label, cls: "cx-read" }) }));
  const cb = comb(api, cells.map((x) => ({ el: x.c.el })), { min: 88, max: 4 });
  const shard = h("span", { class: "pf-shard" });
  p.body.append(cb.fit, shard);
  model.on((v) => {
    for (const x of cells) { const f = x.f(v[x.k]); x.c.set({ st: v[x.k] == null ? "unk" : "read", value: f.v, unit: f.u, tone: x.k === "ping" && v.ping > 250 ? "caution" : x.k === "fps" && v.fps < 25 ? "caution" : null }); }
    setText(shard, [v.shard, v.channel, v.version].filter(Boolean).join(" · "));
  });
  return p.el;
}
