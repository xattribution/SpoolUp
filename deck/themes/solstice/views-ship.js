// Solstice views: the quantum journey card, power, shields, doors, operator mode, emergency, performance.
import { L, sheet, numeral, hbar, levelTone, slider, toggleRow, confirm, tile, stepper } from "./parts.js";

// ---- quantum: a journey card, set like a boarding pass ----
export function quantum(model, api) {
  const { h, s, t, fmt, setText, setData, setStyle, setAttr } = api;
  const p = sheet(api, model, "so-journey");
  const fromName = h("span", { class: "jr-from" });
  const dest = h("b", { class: "jr-dest" });
  // spool and calibration: two hairline rings filling
  const ring = (r, cls) => {
    const c = 2 * Math.PI * r;
    const fill = s("circle", { cx: 50, cy: 50, r, class: "jr-fill " + cls, "stroke-dasharray": `${c.toFixed(1)} ${c.toFixed(1)}`, "stroke-dashoffset": c.toFixed(1), transform: "rotate(-90 50 50)" });
    const sm = api.smooth(0, (v) => setAttr(fill, "stroke-dashoffset", (c * (1 - v)).toFixed(1)), { tau: 0.25 });
    return { els: [s("circle", { cx: 50, cy: 50, r, class: "jr-track" }), fill], set: (v) => sm.set(api.isNum(v) ? api.clamp(v) : 0) };
  };
  const rSpool = ring(46, "sp"), rCal = ring(39, "cl");
  const pct = numeral(api, "jr-pct");
  const rings = h("div", { class: "jr-rings", title: L(api, "spoolNote") }, s("svg", { viewBox: "0 0 100 100", "aria-hidden": "true" }, ...rSpool.els, ...rCal.els), pct.el);
  const dot = h("i", { class: "jr-dot" });
  const car = h("span", { class: "jr-car" }, dot);
  const route = h("div", { class: "jr-route", "aria-hidden": "true" }, h("i", { class: "jr-o" }), h("span", { class: "jr-line" }, car), h("i", { class: "jr-d" }));
  const phase = h("span", { class: "jr-phase" });
  const cell = (label, n) => h("div", { class: "bp-cell" }, h("span", { class: "so-cap", text: label }), n.el);
  const nDist = numeral(api, "bp-n"), nEta = numeral(api, "bp-n"), nFuel = numeral(api, "bp-n");
  const etaCell = cell(t("q.eta"), nEta);
  const fuelBar = hbar(api, "bp-bar");
  const fuelCell = cell(t("qt"), nFuel); fuelCell.append(fuelBar.el);
  const go = model.actions.engage ? confirm(api, { label: L(api, "slide.spool"), tone: "brass", cls: "cf-journey", icon: "right", onFire: () => model.commit("engage") }) : null;
  const qmode = tile(api, model, "mode", { label: t("op.qnav") }), map = tile(api, model, "map"), nav = tile(api, model, "nav", { label: "NAV", noIcon: true });
  p.body.append(
    h("div", { class: "jr-hero" },
      h("div", { class: "jr-top" },
        h("div", { class: "jr-names" }, h("span", { class: "so-cap" }, L(api, "from"), " ", fromName), dest, phase),
        rings),
      route),
    h("div", { class: "jr-pass" }, cell(t("q.dist"), nDist), etaCell, fuelCell),
    go && go.el,
    h("div", { class: "jr-tiles" }, qmode && qmode.el, map && map.el, nav && nav.el));

  let tripEta = null;
  const updFrom = () => { const path = api.store.get("me.loc.path"); setText(fromName, Array.isArray(path) && path.length ? path[path.length - 1] : "—"); };
  api.store.on("me.loc", updFrom); updFrom();
  const lineSm = api.smooth(0, (v) => setStyle(car, "transform", `translateX(${(v * 100).toFixed(2)}%)`), { tau: 0.6 });

  model.on((v) => {
    setData(p.el, "phase", v.phase);
    setText(phase, t("q." + v.phase));
    setText(dest, v.dest || (v.phase === "none" ? t("q.none") : t("q.noDest")));
    setData(dest, "none", v.dest ? null : "1");
    let prog = 0;
    if (v.phase === "travel") {
      if (tripEta == null || (v.eta != null && v.eta > tripEta)) tripEta = v.eta;
      prog = tripEta ? 1 - (v.eta ?? 0) / tripEta : 0;
    } else tripEta = null;
    lineSm.set(v.phase === "cool" ? 1 : api.clamp(prog));
    rSpool.set(v.phase === "travel" ? 1 : v.spool); rCal.set(v.phase === "travel" ? 1 : v.cal);
    const both = v.spool != null && v.cal != null ? Math.min(v.spool, v.cal) : null;
    pct.update(v.phase === "spooling" || v.phase === "ready" ? fmt.percent(both) : v.phase === "travel" ? fmt.duration(v.eta) : { v: "", u: "" });
    setData(rings, "eta", v.phase === "travel" ? "1" : null);
    nDist.update(fmt.distance(v.dist));
    setText(etaCell.firstChild, v.phase === "travel" ? t("speed") : t("q.eta"));
    nEta.update(v.phase === "travel" ? fmt.speed(v.speed) : fmt.duration(v.eta));
    nFuel.update(fmt.percent(v.fuel), levelTone(v.fuel, 0.1, 0.25)); fuelBar.update(v.fuel, levelTone(v.fuel, 0.1, 0.25));
    if (go) {
      const needNav = v.phase === "idle" && v.mm === "scm";
      const lbl = v.phase === "ready" ? L(api, "slide.depart") : v.phase === "spooling" ? L(api, "slide.cancel")
        : v.phase === "travel" ? `${L(api, "transit")} · ${fmt.duration(v.eta).v}` : v.phase === "cool" ? t("q.cool")
        : v.phase === "off" ? t("q.off") : v.phase === "none" ? (v.live ? t("q.none") : L(api, "slide.spool"))
        : needNav ? t("q.needNav") : L(api, "slide.spool");
      // without live readouts the drive's phase is unknown: the pill still sends by keys
      const off = v.live && (needNav || ["travel", "cool", "off", "none"].includes(v.phase));
      go.set(lbl, off, v.phase === "ready" ? "brass" : v.phase === "spooling" ? "quiet" : "ink");
    }
    if (nav) { setData(nav.el, "hide", v.mm === "scm" && v.phase === "idle" ? null : "1"); nav.update(null); }
    if (qmode) qmode.update({ ...v.act.mode, on: v.live ? v.inQnav : null });
    if (map) map.update(null);
  });
  return p.el;
}

// ---- power: three pill sliders and a master, steppers for the assignment ----
export function power(model, api) {
  const { h, t, setData, setText } = api;
  const p = sheet(api, model);
  const all = toggleRow(api, model, "all", { label: L(api, "master"), cls: "tg-master" });
  const ready = tile(api, model, "ready", { label: t("pw.ready"), cls: "tl-text" });
  const pre = { weapons: "w", engines: "e", shields: "s" };
  const sys = model.value.systems.map((x) => {
    const row = toggleRow(api, model, x.key, { label: x.label, cls: "tg-sys" });
    const k = pre[x.key];
    const min = tile(api, model, k + "Min", { label: L(api, "min"), noIcon: true, cls: "tl-text pw-mm" });
    const max = tile(api, model, k + "Max", { label: L(api, "max"), noIcon: true, cls: "tl-text pw-mm" });
    const steps = h("div", { class: "pw-steps", role: "group", "aria-label": `${L(api, "assign")} · ${x.label}` },
      min && min.el, stepper(api, model, k + "Down", "minus", `${L(api, "less")} · ${x.label}`), stepper(api, model, k + "Up", "plus", `${L(api, "more")} · ${x.label}`), max && max.el);
    if (min) min.update(null);
    if (max) max.update(null);
    return { key: x.key, row, el: h("div", { class: "pw-sys" }, row && row.el, steps) };
  });
  const reset = tile(api, model, "reset", { label: t("pw.reset"), icon: "reset", cls: "tl-text" });
  const others = h("div", { class: "pw-others" });
  const oth = model.value.others.map((o) => { const el = h("span", { class: "pw-o" }, h("i"), h("span", { text: o.label })); others.append(el); return el; });
  p.body.append(
    all && all.el,
    h("div", { class: "pw-list" }, h("div", { class: "pw-cap" }, h("span", { class: "so-cap", text: L(api, "systems") }), h("span", { class: "so-cap", text: L(api, "assign") })), ...sys.map((x) => x.el)),
    h("div", { class: "pw-foot" }, others, h("div", { class: "pw-acts" }, ready && ready.el, reset && reset.el)));
  model.on((v) => {
    for (const x of sys) {
      const st = v.systems.find((y) => y.key === x.key);
      x.row && x.row.update({ ...v.act[x.key], on: st.on, known: st.on != null });
    }
    all && all.update({ ...v.act.all, on: v.plants, known: v.plants != null });
    ready && ready.update(v.act.ready);
    v.others.forEach((o, i) => setData(oth[i], "on", o.on == null ? null : String(o.on)));
    setText(p.meta, v.has || !v.live ? "" : t("noShip"));
  });
  return p.el;
}

// ---- shields: four soft petals around a small ship, raise tabs at the edges ----
const FACES = [["front", 0], ["right", 90], ["back", 180], ["left", 270]];
const IDX = { front: 0, back: 1, left: 2, right: 3 }; // order of value.faces
export function shields(model, api) {
  const { h, s, t, fmt, setText, setData, setAttr, setStyle } = api;
  const p = sheet(api, model);
  // each face is a soft petal: a rounded arc that fills outward from its middle. The fill is the
  // whole arc drawn as one dash (pathLength 1) centered by its offset: easing it repaints, it
  // never re-lays out the SVG the way rewriting the path would.
  const C = 100, R = 70, W = 36;
  const petals = FACES.map(([k, mid]) => {
    const d = api.arcPath(C, C, R, mid - W, mid + W);
    const track = s("path", { d, class: "pt-track" });
    const fill = s("path", { d, class: "pt-fill", pathLength: 1 });
    const sm = api.smooth(0, (v) => {
      setStyle(fill, "visibility", v < 0.01 ? "hidden" : null);
      setStyle(fill, "stroke-dasharray", `${v.toFixed(4)} 2`);
      setStyle(fill, "stroke-dashoffset", (-(1 - v) / 2).toFixed(4));
    }, { tau: 0.3 });
    return { k, mid, track, fill, sm };
  });
  const bubble = s("circle", { cx: C, cy: C, r: R, class: "pt-bubble" });
  const ship = s("path", { class: "pt-ship", d: "M100 76 C102.5 76 105 82 105.8 91 L107.5 102 L124 111 L124.5 118 L107.5 116 L106.2 124 L112.5 130 L112 134 L102.5 132 L100 135.5 L97.5 132 L88 134 L87.5 130 L93.8 124 L92.5 116 L75.5 118 L76 111 L92.5 102 L94.2 91 C95 82 97.5 76 100 76 Z" });
  const svg = s("svg", { class: "pt-svg", viewBox: "0 0 200 200", "aria-hidden": "true" }, s("circle", { cx: C, cy: C, r: 46, class: "pt-halo" }), ...petals.flatMap((x) => [x.track, x.fill]), bubble, ship);
  const tabs = FACES.map(([k]) => {
    const a = model.actions[k];
    const n = numeral(api, "pt-n");
    const el = h("button", { class: "pt-tab t-" + k, type: "button", "aria-label": L(api, "raise", { face: t("face." + k) }), title: a && a.keys ? `${a.label} · ${a.keys}` : "" },
      h("span", { class: "so-cap", text: t("face." + k) }), n.el);
    if (a) api.bind(el, { mode: "tap", onFire: () => model.press(k) });
    else el.disabled = true;
    return { k, el, n };
  });
  const pow = toggleRow(api, model, "power", { label: t("sys.shields") });
  const reset = stepper(api, model, "reset", "reset");
  if (reset) reset.classList.add("pt-reset");
  p.body.append(h("div", { class: "pt-stage" }, svg, ...tabs.map((x) => x.el), reset), pow && pow.el);
  let hits = model.value.hits;
  model.on((v) => {
    const n = v.count;
    setData(p.el, "faces", String(n));
    setData(bubble, "on", n === 1 ? "1" : null);
    setAttr(bubble, "stroke-dasharray", null);
    petals.forEach((x) => {
      const i = IDX[x.k];
      const val = n === 4 || (n === 2 && i < 2) ? v.faces[i] : null;
      x.sm.set(val != null ? val : 0);
      setData(x.fill, "tone", val != null ? levelTone(val, 0.2, 0.45) : null);
      setData(x.track, "unknown", val == null ? "1" : null);
      if (v.drop[i]) { x.track.classList.remove("hit"); void x.track.getBoundingClientRect(); x.track.classList.add("hit"); }
    });
    for (const tb of tabs) {
      const i = IDX[tb.k];
      const val = n === 4 || (n === 2 && i < 2) ? v.faces[i] : n === 1 ? v.faces[0] : null;
      tb.n.update(fmt.percent(val), levelTone(val, 0.2, 0.45));
      setData(tb.el, "hide", n === 2 && i >= 2 ? "1" : null);
    }
    if (v.hits !== hits) { hits = v.hits; p.el.classList.remove("is-hit"); void p.el.offsetWidth; p.el.classList.add("is-hit"); }
    pow && pow.update({ ...v.act.power, on: v.on, known: v.on != null });
    setText(p.meta, v.fault ? "FAULT" : v.level != null ? `${fmt.percent(v.level).v} %` : "");
    setData(p.meta, "tone", v.fault ? "danger" : levelTone(v.level, 0.25, 0.45));
  });
  return p.el;
}

export function doors(model, api) {
  const { h, t } = api;
  const p = sheet(api, model);
  const rows = {
    doors: toggleRow(api, model, "doors", { words: [t("w.open"), t("w.closed")] }),
    locks: toggleRow(api, model, "locks", { words: [t("w.locked"), t("w.unlocked")] }),
    ports: toggleRow(api, model, "ports", { words: [t("w.locked"), t("w.unlocked")] }),
    lights: toggleRow(api, model, "lights"),
    lamp: toggleRow(api, model, "lamp"),
  };
  const list = h("div", { class: "if-list" });
  for (const k in rows) if (rows[k]) list.append(rows[k].el);
  const all = h("div", { class: "dr-all" });
  for (const k of ["open", "close", "lock", "unlock"]) { const x = tile(api, model, k, { noIcon: true, cls: "tl-text" }); if (x) { x.update(null); all.append(x.el); } }
  p.body.append(list, all);
  model.on((v) => {
    const known = (x) => ({ on: x, known: x != null });
    rows.doors && rows.doors.update(known(v.open));
    rows.locks && rows.locks.update(known(v.locked));
    rows.lights && rows.lights.update(known(v.lights));
    rows.ports && rows.ports.update({ ...known(v.ports), assumed: true });
    rows.lamp && rows.lamp.update(known(v.lamp));
  });
  return p.el;
}

// ---- operator mode: a camera-style dial; the centered mode is the game's, a tap requests one ----
export function opmode(model, api) {
  const { h, t, setData, setText, setStyle } = api;
  const p = sheet(api, model);
  const strip = h("div", { class: "op-strip" });
  const items = model.value.modes.map((m) => {
    const a = model.actions[m.key];
    const el = h("button", { class: "op-it", type: "button", "aria-label": a ? a.label : m.label, title: a && a.keys ? `${a.label} · ${a.keys}` : "" }, h("span", { text: m.label }));
    if (a) api.bind(el, { mode: "tap", onFire: () => model.press(m.key) });
    strip.append(el);
    return { key: m.key, el };
  });
  const prev = h("button", { class: "op-arr l", type: "button", "aria-label": L(api, "earlier") }, api.icon("left", "op-ai"));
  const next = h("button", { class: "op-arr r", type: "button", "aria-label": L(api, "later") }, api.icon("right", "op-ai"));
  const win = h("div", { class: "op-win" }, strip, h("i", { class: "op-caret" }));
  const hint = h("p", { class: "op-hint", text: L(api, "decide") });
  const now = h("b", { class: "op-now" });
  const cycle = tile(api, model, "next", { label: L(api, "cycle"), icon: "cycle", cls: "tl-text op-next" });
  if (cycle) cycle.update(null);
  p.body.append(now, win, h("div", { class: "op-foot" }, prev, hint, next), cycle && cycle.el);
  let cur = -1, browse = null, timer = 0;
  // browsing only moves the view; it never presses, and it drifts back to the game's mode
  const look = (d) => {
    const base = browse != null ? browse : cur >= 0 ? cur : 0;
    browse = api.clamp(base + d, 0, items.length - 1);
    clearTimeout(timer); timer = setTimeout(() => { browse = null; center(); }, 4000);
    center();
  };
  prev.addEventListener("click", () => look(-1));
  next.addEventListener("click", () => look(1));
  function center() {
    // a mode the dial doesn't list (a turret, say) leaves every item quiet: nothing is centered as if chosen
    const lost = browse == null && cur < 0;
    const i = browse != null ? browse : cur >= 0 ? cur : Math.floor(items.length / 2);
    const it = items[i];
    if (!it || !win.clientWidth) return;
    const x = win.clientWidth / 2 - (it.el.offsetLeft + it.el.offsetWidth / 2);
    setStyle(strip, "transform", `translateX(${x.toFixed(1)}px)`);
    items.forEach((y, j) => setData(y.el, "d", lost ? "2" : String(Math.min(3, Math.abs(j - i)))));
  }
  const ro = new ResizeObserver(() => center());
  ro.observe(win);
  model.on((v) => {
    cur = items.findIndex((x) => x.key === v.op);
    for (const x of items) setData(x.el, "sel", x.key === v.op ? "1" : null);
    setData(p.el, "known", cur >= 0 ? "1" : null);
    setText(now, v.op ? t("op." + v.op) : "—");
    setData(now, "unknown", v.op ? null : "1");
    setText(p.meta, v.seat || "");
    requestAnimationFrame(center);
  });
  return p.el;
}

export function emergency(model, api) {
  const { h } = api;
  const p = sheet(api, model, "so-danger");
  const list = h("div", { class: "em-list" });
  for (const [k, key, tone] of [["exit", "slide.exit", "ink"], ["eject", "slide.eject", "danger"], ["destruct", "slide.destruct", "danger"]]) {
    if (!model.actions[k]) continue;
    const c = confirm(api, { label: L(api, key), tone, onFire: () => model.commit(k) });
    list.append(c.el);
  }
  p.body.append(list);
  return p.el;
}

export function perf(model, api) {
  const { h, t, fmt, setText } = api;
  const p = sheet(api, model);
  const grid = h("div", { class: "pf-grid" });
  const cells = [["fps", "FPS", fmt.count], ["sfps", t("perf.sfps"), fmt.count], ["ping", t("perf.ping"), fmt.ms], ["latency", t("perf.deck"), fmt.ms]]
    .map(([k, label, f]) => { const n = numeral(api, "pf-n"); grid.append(h("div", { class: "pf-c" }, h("span", { class: "so-cap", text: label }), n.el)); return [k, n, f]; });
  const shard = h("span", { class: "pf-shard" });
  p.body.append(grid, shard);
  model.on((v) => {
    for (const [k, n, f] of cells) n.update(f(v[k]), k === "ping" && v.ping > 250 ? "caution" : k === "fps" && v.fps != null && v.fps < 25 ? "caution" : null);
    setText(shard, [v.shard, v.channel, v.version].filter(Boolean).join(" · "));
  });
  return p.el;
}
