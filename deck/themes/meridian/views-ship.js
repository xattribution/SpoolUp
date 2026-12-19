// Meridian views: quantum (the centerpiece), power, shields, doors, opmode, emergency, perf.
import { panel, key, bar, num, arc, levelTone } from "./parts.js";

export function quantum(model, api) {
  const { h, s, t, fmt, setText, setData, setAttr } = api;
  const p = panel(api, model);
  const C = 160;
  const spool = arc(api, C, C, 146, 0, 360, "q-spool");
  const cal = arc(api, C, C, 128, 0, 360, "q-cal");
  const hold = arc(api, C, C, 112, 0, 360, "q-hold");
  const ticks = s("g", { class: "q-ticks" });
  for (let i = 0; i < 72; i++) { const [x0, y0] = api.polar(C, C, 157, i * 5), [x1, y1] = api.polar(C, C, i % 6 ? 153 : 150, i * 5); ticks.append(s("line", { x1: x0.toFixed(1), y1: y0.toFixed(1), x2: x1.toFixed(1), y2: y1.toFixed(1) })); }
  const stream = s("circle", { cx: C, cy: C, r: 137, class: "q-stream" });
  const svg = s("svg", { class: "q-svg", viewBox: "0 0 320 320", "aria-hidden": "true" }, ticks, spool.track, spool.fill, cal.track, cal.fill, stream, hold.fill);
  const phase = h("span", { class: "q-phase" }), dest = h("b", { class: "q-dest" });
  const big = num(api, "q-big"), hint = h("span", { class: "q-hint" });
  const core = h("button", { class: "q-core", type: "button" }, phase, dest, big.el, hint);
  const ring = h("div", { class: "q-ring" }, svg, core);
  const nDist = num(api), nEta = num(api), nFuel = num(api), fuelBar = bar(api);
  const cell = (label, n, extra) => h("div", { class: "q-cell" }, h("span", { class: "q-cap", text: label }), n.el, extra || null);
  const etaCell = cell(t("q.eta"), nEta);
  const nav = key(api, model, "nav", { label: "NAV", icon: false, cls: "k-mini" });
  const qmode = key(api, model, "mode", { label: t("op.qnav") });
  const map = key(api, model, "map");
  p.body.append(ring,
    h("div", { class: "q-read" }, cell(t("q.dist"), nDist), etaCell, cell(t("qt"), nFuel, fuelBar.el)),
    h("div", { class: "q-acts" }, qmode && qmode.el, map && map.el, nav && nav.el));

  let phaseNow = "none", tripEta = null;
  // hold to fill, then commit: engage is a catalog hold action (the game wants the key held),
  // so the commit sends down and, after the catalog's ms, up. The ring plays its own sounds.
  api.bind(core, {
    mode: "arm", ms: 850, sound: false, haptic: false,
    onArmStart: () => { api.haptic("arm"); api.sound("qspool"); },
    onProgress: (x) => hold.set(x, true),
    onFire: () => { api.haptic("armed"); api.sound(phaseNow === "ready" ? "qjump" : "armed"); model.commit("engage"); },
    onDone: () => setTimeout(() => hold.set(0), 200),
  });

  model.on((v) => {
    if (!v.live) {
      // not live: the drive's state is unknown, but the hold still sends the key
      phaseNow = null; tripEta = null;
      setData(p.el, "phase", "unknown");
      setAttr(core, "aria-disabled", null);
      setText(phase, t("unknown")); setText(dest, ""); setText(hint, t("q.holdJump"));
      big.update({ v: "", u: "" }); spool.set(0); cal.set(0);
      nDist.update(fmt.distance(null)); setText(etaCell.firstChild, t("q.eta")); nEta.update(fmt.duration(null));
      nFuel.update(fmt.percent(null)); fuelBar.update(null);
      if (nav) { setData(nav.el, "hide", null); nav.update(null, ""); }
      qmode && qmode.update(v.act.mode, ""); map && map.update(null, "");
      return;
    }
    phaseNow = v.phase;
    setData(p.el, "phase", v.phase);
    const canHold = ["idle", "spooling", "ready"].includes(v.phase) && !(v.phase === "idle" && v.mm === "scm");
    setAttr(core, "aria-disabled", canHold ? null : "true");
    setText(phase, t("q." + v.phase));
    setText(dest, v.dest || (v.phase === "travel" ? "" : v.phase === "idle" || v.phase === "none" || v.phase === "off" ? "" : ""));
    if (v.phase === "travel") {
      if (tripEta == null || v.eta > tripEta) tripEta = v.eta;
      big.update(fmt.duration(v.eta));
      spool.set(1); cal.set(tripEta ? 1 - (v.eta ?? 0) / tripEta : 0);
      setText(hint, "");
    } else {
      tripEta = null;
      const pct = v.phase === "spooling" ? Math.round(Math.min(v.spool ?? 0, v.cal ?? 0) * 100) : null;
      big.update(pct != null ? { v: String(pct), u: "%" } : { v: "", u: "" });
      spool.set(v.phase === "cool" ? v.spool : v.spool ?? 0); cal.set(v.cal ?? 0);
      setText(hint, v.phase === "idle" ? (v.mm === "scm" ? t("q.needNav") : t("q.holdSpool")) : v.phase === "spooling" ? t("q.tapCancel").replace(/^\S+/, t("hold")) : v.phase === "ready" ? t("q.holdJump") : "");
    }
    // the center already counts the ETA down during the trip; the cell shows the speed then
    nDist.update(fmt.distance(v.dist));
    setText(etaCell.firstChild, v.phase === "travel" ? t("speed") : t("q.eta"));
    nEta.update(v.phase === "travel" ? fmt.speed(v.speed) : fmt.duration(v.eta));
    nFuel.update(fmt.percent(v.fuel), levelTone(v.fuel, 0.1, 0.25)); fuelBar.update(v.fuel, levelTone(v.fuel, 0.1, 0.25));
    if (nav) { setData(nav.el, "hide", v.mm === "scm" && v.phase === "idle" ? null : "1"); nav.update(null, ""); }
    qmode && qmode.update(v.act.mode, v.inQnav ? t("on") : "");
    map && map.update(null, "");
  });
  return p.el;
}

export function power(model, api) {
  const { h, s, t, setData, setText } = api;
  const p = panel(api, model);
  const sysRow = h("div", { class: "pw-sys" });
  const sys = model.value.systems.map((x) => { const k = key(api, model, x.key, { label: x.label, cls: "k-sys" }); sysRow.append(k.el); return [x.key, k]; });
  const all = key(api, model, "all", { label: t("pw.all") }), ready = key(api, model, "ready", { label: t("pw.ready") });
  const cluster = (pre, label, cls) => {
    const box = h("div", { class: "pw-node " + cls }, h("span", { class: "pw-cap", text: label }));
    // a 2×2 pad: one step down / up, then all the way down / up
    const row = h("div", { class: "pw-btns" });
    for (const [suf, ic, word] of [["Down", "minus"], ["Up", "plus"], ["Min", null, "MIN"], ["Max", null, "MAX"]]) {
      const k = key(api, model, pre + suf, ic ? { label: "", iconName: ic, cls: "k-sq" } : { label: word, icon: false, cls: "k-sq k-ext" });
      if (k) { k.update(null, ""); row.append(k.el); }
    }
    box.append(row);
    return box;
  };
  const tri = s("svg", { class: "pw-tri", viewBox: "0 0 120 104", "aria-hidden": "true" },
    s("path", { d: "M60 6 L114 98 L6 98 Z", class: "tri-o" }), s("path", { d: "M60 40 L84 82 L36 82 Z", class: "tri-i" }), s("circle", { cx: 60, cy: 68, r: 4, class: "tri-c" }));
  const reset = key(api, model, "reset", { label: t("pw.reset"), iconName: "reset", cls: "k-mini" });
  reset && reset.update(null, "");
  const assign = h("div", { class: "pw-assign" },
    h("span", { class: "pw-title", text: t("pw.assign") }),
    cluster("w", t("sys.weapons"), "n-w"), cluster("e", t("sys.engines"), "n-e"), h("div", { class: "pw-mid" }, tri, reset && reset.el), cluster("s", t("sys.shields"), "n-s"));
  const others = h("div", { class: "pw-others" });
  const oth = model.value.others.map((o) => { const el = h("span", { class: "pw-o", text: o.label }, h("i")); others.append(el); return el; });
  p.body.append(sysRow, h("div", { class: "pw-row" }, all && all.el, ready && ready.el), assign, others);
  model.on((v) => {
    for (const [k, x] of sys) { const st = v.systems.find((y) => y.key === k); x.update({ ...v.act[k], on: st.on, known: st.on != null }, st.on == null ? "" : st.on ? t("on") : t("off")); }
    all && all.update({ on: v.plants, known: v.plants != null }, v.plants == null ? "" : v.plants ? t("on") : t("off"));
    ready && ready.update({ stateless: true }, "");
    v.others.forEach((o, i) => setData(oth[i], "on", o.on == null || !v.live ? null : String(o.on)));
    setText(p.meta, v.has || !v.live ? "" : t("noShip"));
  });
  return p.el;
}

const FACE = [["front", -38, 38], ["back", 142, 218], ["left", 232, 308], ["right", 52, 128]];
export function shields(model, api) {
  const { h, s, t, fmt, setText, setData, setStyle } = api;
  const p = panel(api, model);
  const C = 120, R = 100;
  const arcs = FACE.map(([k, a0, a1]) => {
    const g = arc(api, C, C, R, a0, a1, "sh-a");
    const flash = s("path", { d: api.arcPath(C, C, R, a0, a1), class: "sh-flash" });
    return { k, g, flash, a0, a1 };
  });
  const bubble = arc(api, C, C, R, 0, 360, "sh-a sh-bubble");
  // the ship sits small in the upper half of the bubble, the total under it (never on top of it)
  const ship = s("path", { class: "sh-ship", transform: "translate(120 90) scale(.52) translate(-120 -115)", d: "M120 62 C124 62 127 70 128 82 L130 100 L160 118 L162 132 L131 128 L130 146 L142 158 L141 166 L124 162 L120 168 L116 162 L99 166 L98 158 L110 146 L109 128 L78 132 L80 118 L110 100 L112 82 C113 70 116 62 120 62 Z" });
  const svg = s("svg", { class: "sh-svg", viewBox: "-66 -66 372 372", "aria-hidden": "true" },
    s("circle", { cx: C, cy: C, r: R - 18, class: "sh-inner" }), ship, bubble.track, bubble.fill,
    ...arcs.flatMap((a) => [a.g.track, a.g.fill, a.flash]));
  const total = num(api, "sh-total");
  const faceKeys = arcs.map((a) => {
    const k = key(api, model, a.k, { icon: false, label: t("face." + a.k), cls: "sh-k sh-" + a.k });
    return { ...a, key: k };
  });
  const stage = h("div", { class: "sh-stage" }, svg, h("div", { class: "sh-center" }, total.el), ...faceKeys.map((f) => f.key && f.key.el));
  const reset = key(api, model, "reset", { iconName: "reset", cls: "k-mini" });
  const pow = key(api, model, "power", { label: t("sys.shields") });
  p.body.append(stage, h("div", { class: "sh-row" }, pow && pow.el, reset && reset.el));
  let hits = model.value.hits;
  // hit and face-drop flashes are motion and flashing: none with reduce motion or calm alerts
  const quiet = () => api.reducedMotion() || api.calm();
  model.on((v) => {
    const n = v.count;
    setData(p.el, "faces", String(n));
    total.update(fmt.percent(v.level), levelTone(v.level, 0.25, 0.45));
    bubble.set(n === 1 && v.live ? v.faces[0] : 0);
    faceKeys.forEach((f, i) => {
      // two faces: front/back only; one: the bubble
      const face = n === 4 || (n === 2 && i < 2);
      const val = face && v.live ? v.faces[i] : null;
      const show = val != null;
      f.g.set(show ? val : 0);
      setData(f.g.fill, "tone", show ? levelTone(val, 0.2, 0.45) : null);
      setStyle(f.g.fill, "opacity", show ? (0.35 + 0.65 * val).toFixed(2) : "0");
      if (f.key) {
        setData(f.key.el, "hide", face || n === 0 || !v.live ? null : "1");
        f.key.update(null, show ? fmt.percent(val).v + "%" : "—", show ? levelTone(val, 0.2, 0.45) : null);
      }
      if (v.drop[i] && v.live && !quiet()) { f.flash.classList.remove("on"); void f.flash.getBoundingClientRect(); f.flash.classList.add("on"); }
    });
    if (v.hits !== hits && !quiet()) { hits = v.hits; p.el.classList.remove("is-hit"); void p.el.offsetWidth; p.el.classList.add("is-hit"); }
    pow && pow.update({ on: v.on, known: v.on != null }, v.on == null ? "" : v.on ? t("on") : t("off"));
    reset && reset.update(null, "");
    setText(p.meta, v.fault ? "FAULT" : "");
    setData(p.meta, "tone", v.fault ? "danger" : null);
  });
  return p.el;
}

export function doors(model, api) {
  const { h, t } = api;
  const p = panel(api, model);
  const grid = h("div", { class: "dr-grid" });
  const ks = {
    doors: key(api, model, "doors", { label: api.label("v_toggle_all_doors") || "Doors", cls: "k-big" }),
    locks: key(api, model, "locks", { cls: "k-big", iconName: "lock" }),
    lights: key(api, model, "lights", { cls: "k-big" }),
    ports: key(api, model, "ports", { cls: "k-big", iconName: "lock" }),
    lamp: key(api, model, "lamp", { cls: "k-big" }),
  };
  for (const k in ks) if (ks[k]) grid.append(ks[k].el);
  const all = h("div", { class: "dr-all" });
  for (const k of ["open", "close", "lock", "unlock"]) { const x = key(api, model, k, { icon: false, cls: "k-mini" }); if (x) { x.update({ stateless: true }, ""); all.append(x.el); } }
  p.body.append(grid, all);
  model.on((v) => {
    const word = (on, a, b) => (on == null ? "" : on ? a : b);
    ks.doors && ks.doors.update({ on: v.open, known: v.open != null }, word(v.open, t("w.open"), t("w.closed")));
    ks.locks && ks.locks.update({ on: v.locked, known: v.locked != null }, word(v.locked, t("w.locked"), t("w.unlocked")));
    ks.lights && ks.lights.update({ on: v.lights, known: v.lights != null }, word(v.lights, t("on"), t("off")));
    ks.ports && ks.ports.update({ on: v.ports, known: v.ports != null, assumed: true }, word(v.ports, t("w.locked"), t("w.unlocked")));
    ks.lamp && ks.lamp.update({ on: v.lamp, known: v.lamp != null }, word(v.lamp, t("on"), t("off")));
  });
  return p.el;
}

export function opmode(model, api) {
  const { h, t, setData, setText } = api;
  const p = panel(api, model);
  const grid = h("div", { class: "op-grid" });
  const ks = model.value.modes.map((m) => { const k = key(api, model, m.key, { label: m.label, icon: false, cls: "op-k" }); grid.append(k.el); return [m.key, k]; });
  // cycling is its own key (the game's next-mode bind), drawn as a step, not as a mode
  const next = model.actions.next && key(api, model, "next", { iconName: "cycle", label: api.lang() === "en" ? model.actions.next.short : model.actions.next.label, cls: "op-k op-next" });
  if (next) { next.update(null, ""); grid.append(next.el); }
  p.body.append(grid);
  model.on((v) => {
    for (const [k, x] of ks) { x.update(null, ""); setData(x.el, "sel", v.live && v.op === k ? "1" : null); }
    setData(grid, "unknown", v.live && v.op ? null : "1");
    setText(p.meta, v.seat || "");
  });
  return p.el;
}

export function emergency(model, api) {
  const { h, t } = api;
  const p = panel(api, model, "m-danger");
  const row = h("div", { class: "em-row" });
  for (const k of ["exit", "eject", "destruct"]) {
    const x = key(api, model, k, { guard: { mode: "arm", ms: k === "destruct" ? 2000 : 1400 }, cls: "k-em" });
    if (x) { x.update(null, t("hold")); row.append(x.el); }
  }
  p.body.append(row);
  return p.el;
}

export function perf(model, api) {
  const { h, t, fmt, setText } = api;
  const p = panel(api, model);
  const cells = [["fps", "FPS", fmt.count], ["sfps", t("perf.sfps"), fmt.count], ["ping", t("perf.ping"), fmt.ms], ["latency", t("perf.deck"), fmt.ms]]
    .map(([k, label, f]) => { const n = num(api); p.body.append(h("div", { class: "pf-c" }, h("span", { class: "pf-l", text: label }), n.el)); return [k, n, f]; });
  const shard = h("span", { class: "pf-shard" });
  p.body.append(shard);
  model.on((v) => {
    for (const [k, n, f] of cells) n.update(f(v[k]), k === "ping" && v.ping > 250 ? "caution" : k === "fps" && v.fps < 25 ? "caution" : null);
    setText(shard, [v.shard, v.channel, v.version].filter(Boolean).join(" · "));
  });
  return p.el;
}
