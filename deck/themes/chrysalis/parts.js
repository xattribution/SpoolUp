// Chrysalis building blocks: the membrane every widget grows in, hex cells that fill with light,
// fluid stages (everything inside scales with its cluster), honeycomb combs, the radial bloom
// and the guard membrane for hold-to-confirm. Writes go through api.set* (only what changed)
// and motion is transform and opacity only.

// ---- the theme's own words: `strings` in theme.js, read through api.tt ----
export const tx = (api, k, args) => api.tt(k, args);

export const HR = 0.866; // hex height / width (flat-top, regular)
const HEXPTS = "25,2 75,2 98,50 75,98 25,98 2,50";
export const levelTone = (r, lo = 0.25, mid = 0.5) => (r == null ? null : r < lo ? "danger" : r < mid ? "caution" : null);

// ---- one ResizeObserver for every membrane and comb ----
const fits = new Map(); // element → [fn]
const ro = typeof ResizeObserver !== "undefined" ? new ResizeObserver((entries) => {
  for (const e of entries) {
    const fns = fits.get(e.target);
    if (!e.target.isConnected) { ro.unobserve(e.target); fits.delete(e.target); continue; }
    if (fns) for (const fn of fns) fn(e.contentRect.width, e.contentRect.height);
  }
}) : null;
export function watch(el, fn) { const l = fits.get(el); if (l) l.push(fn); else { fits.set(el, [fn]); ro && ro.observe(el); } }

/**
 * Labels that won't fit their cell at its size: a shorter form if the action has one
 * (data-lshort), else a smaller, hyphenated setting (data-lsmall). Runs when a stage resizes.
 */
function fitLabels(api, stg, cwOf) {
  const sc = parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--scale")) || 1;
  for (const c of stg.querySelectorAll(".cx")) {
    const l = c.querySelector(".cx-l");
    const txt = l ? l.textContent : "";
    if (!txt) { api.setData(c, "lshort", null); api.setData(c, "lsmall", null); continue; }
    const cw = cwOf ? cwOf(c) : c.offsetWidth;
    const fs = Math.min(24, Math.max(14, cw * 0.14)) * sc, room = cw * 0.72;
    const word = Math.max(0, ...txt.split(/\s+/).map((x) => x.length));
    const long = (txt.length * fs * 0.56) / room > 1.9 || word * fs * 0.56 > room;
    const sh = l.dataset.short;
    api.setData(c, "lshort", long && sh ? "1" : null);
    api.setData(c, "lsmall", long && !sh ? "1" : null);
  }
}

/** Rounded hexagon membrane path, flat top, points at mid-left and mid-right. */
export function membranePath(w, h, c, r = 9) {
  const i = 1.5;
  const P = [[c, i], [w - c, i], [w - i, h / 2], [w - c, h - i], [c, h - i], [i, h / 2]];
  let d = "";
  for (let k = 0; k < 6; k++) {
    const p = P[k], a = P[(k + 5) % 6], b = P[(k + 1) % 6];
    const la = Math.hypot(a[0] - p[0], a[1] - p[1]), lb = Math.hypot(b[0] - p[0], b[1] - p[1]);
    const rr = Math.min(r, la / 2, lb / 2);
    const s0 = [p[0] + (a[0] - p[0]) * rr / la, p[1] + (a[1] - p[1]) * rr / la];
    const s1 = [p[0] + (b[0] - p[0]) * rr / lb, p[1] + (b[1] - p[1]) * rr / lb];
    d += (k ? "L" : "M") + s0[0].toFixed(1) + " " + s0[1].toFixed(1) + "Q" + p[0].toFixed(1) + " " + p[1].toFixed(1) + " " + s1[0].toFixed(1) + " " + s1[1].toFixed(1);
  }
  return d + "Z";
}

/** A widget's membrane: <section> with a grown outline, a title and a body. */
export function cluster(api, model, cls = "") {
  const { h, s, setAttr, setData } = api;
  const meta = h("span", { class: "cy-meta" });
  const body = h("div", { class: "cy-body" });
  const glow = s("path", { class: "mb-glow" }), line = s("path", { class: "mb-line" }), fill = s("path", { class: "mb-fill" }), pulse = s("path", { class: "mb-pulse" });
  const nodes = [0, 1].map(() => s("g", { class: "mb-node" }, s("circle", { r: 9, class: "mb-halo" }), s("circle", { r: 2.6 })));
  const svg = s("svg", { class: "cy-mb", "aria-hidden": "true" }, fill, glow, line, pulse, ...nodes);
  const el = h("section", { class: `cy-cl cy-${model.kind} ${cls}`, data: { kind: model.kind, size: model.size } },
    svg, h("header", { class: "cy-h" }, h("h2", { text: model.title }), meta), body);
  if (model.spec.compact) el.classList.add("is-compact");
  // not live (no telemetry, or the deck lost the PC): every live readout draws as unknown (CSS)
  model.on((v) => setData(el, "stale", v.live === false ? "1" : null));
  watch(el, (w, hgt) => {
    if (w < 4 || hgt < 4) return;
    const d = membranePath(w, hgt, Math.max(14, Math.min(40, hgt * 0.12)));
    setAttr(svg, "viewBox", `0 0 ${w.toFixed(0)} ${hgt.toFixed(0)}`);
    for (const p of [fill, glow, line, pulse]) setAttr(p, "d", d);
    setAttr(nodes[0], "transform", `translate(1.5 ${(hgt / 2).toFixed(1)})`); setAttr(nodes[1], "transform", `translate(${(w - 1.5).toFixed(1)} ${(hgt / 2).toFixed(1)})`);
  });
  return { el, body, meta };
}

/**
 * A fluid stage: a box of uw × uh units that keeps its shape and scales to the space it gets
 * (it fits inside a .cy-fit, which is a size container). add(el, cx, cy, w, hr) centers a
 * child at (cx, cy) units, w units wide and w·hr tall.
 */
export function stage(api, uw, uh, cls = "") {
  const { h } = api;
  const el = h("div", { class: "cy-stg " + cls, style: { "--uw": String(uw), "--uh": String(uh) } });
  const fit = h("div", { class: "cy-fit" }, el);
  const add = (c, cx, cy, w, hr = HR) => {
    const st = c.style;
    st.left = ((cx - w / 2) / uw * 100).toFixed(3) + "%";
    st.top = ((cy - w * hr / 2) / uh * 100).toFixed(3) + "%";
    st.width = (w / uw * 100).toFixed(3) + "%";
    st.height = (w * hr / uh * 100).toFixed(3) + "%";
    st.setProperty("--cs", (w / uw).toFixed(4));
    if (c.parentNode !== el) el.append(c);
    return c;
  };
  const resize = (w2, h2) => { uw = w2; uh = h2; el.style.setProperty("--uw", String(w2)); el.style.setProperty("--uh", String(h2)); };
  watch(fit, () => fitLabels(api, el));
  return { el, fit, add, resize };
}

/**
 * A honeycomb of cells that picks its column count from the space it has: as many columns
 * as keep the cells largest (tablet) or at least `min` px wide (phone, where height is free).
 */
export function comb(api, cells, { min = 104, max = 6, gap = 0.94, cls = "" } = {}) {
  const st = stage(api, 1, 1, "cy-comb " + cls);
  let cols = 0;
  const N = () => cells.filter((c) => !c.hidden).length;
  function layout(n) {
    const list = cells.filter((c) => !c.hidden);
    const rows = Math.ceil(list.length / n);
    const lastOdd = list.some((_, i) => Math.floor(i / n) === rows - 1 && (i % n) % 2 === 1);
    const uw = 0.75 * n + 0.25 + 0.04, uh = HR * (rows + (n > 1 && (lastOdd || rows > 1) ? 0.5 : 0)) + 0.04;
    st.resize(uw, uh);
    list.forEach((c, i) => {
      const col = i % n, row = Math.floor(i / n);
      st.add(c.el, 0.52 + 0.75 * col, 0.02 + HR * (0.5 + row + (col % 2) * 0.5), gap);
    });
    for (const c of cells) c.el.style.display = c.hidden ? "none" : "";
  }
  function best(w, h) {
    const n0 = N();
    if (!n0) return 1;
    const phone = api.size.cls === "phone";
    let pick = 1, score = 0;
    for (let n = 1; n <= Math.min(n0, max); n++) {
      const rows = Math.ceil(n0 / n);
      const uw = 0.75 * n + 0.29, uh = HR * (rows + (n > 1 ? 0.5 : 0)) + 0.04;
      const cw = phone ? w / uw : Math.min(w / uw, h / uh);
      // the phone takes as many columns as keep cells `min` wide, but not a lopsided last row
      // (5 cells as 4 + 1 leave a hole; 3 + 2 interlock)
      const full = n0 / (rows * n) >= 0.8 || rows === 1;
      if (phone ? (cw >= min && full) || n === 1 : cw > score + 0.5) { pick = n; score = cw; }
    }
    return pick;
  }
  let lastW = 0, lastH = 0;
  const refit = (w, h) => {
    if (w) { lastW = w; lastH = h; }
    const n = best(lastW, lastH);
    if (n !== cols) { cols = n; layout(n); }
    const list = cells.filter((c) => !c.hidden).length || 1, rows = Math.ceil(list / n);
    const cw = api.size.cls === "phone" ? lastW / (0.75 * n + 0.29) : Math.min(lastW / (0.75 * n + 0.29), lastH / (HR * (rows + (n > 1 ? 0.5 : 0)) + 0.04));
    api.setData(st.el, "tight", cw < 96 ? "1" : null);
    // on the phone a comb of two or three never swells into giant cells: they stop at 150 px
    const cap = api.size.cls === "phone" ? 150 * (0.75 * n + 0.29) : null;
    api.setStyle(st.el, "max-width", cap && lastW > cap ? cap.toFixed(0) + "px" : "");
    // labels too long for the cells at this size (after the column count settled)
    fitLabels(api, st.el);
  };
  watch(st.fit, refit);
  layout(Math.min(N() || 1, 3)); cols = 0;
  return { ...st, cells, relayout() { cols = 0; refit(); } };
}

/**
 * A hex cell. opts: {label, icon, tag ("button"|"div"), cls, big}. set({st, level, tone, text, value})
 *   st: "on" | "off" | "unk" | "trans" | "lvl" | null   level: 0..1 (liquid height)
 */
export function cell(api, opts = {}) {
  const { h, s, setText, setData, setStyle } = api;
  const lv = h("i", { class: "cx-lv" });
  // a trailing sign stays with its word ("Beam Spacing +" never leaves the + alone on a line)
  const glue = (x) => String(x ?? "").replace(/ ([+−–-])$/, "\u00a0$1");
  const v = h("b", { class: "cx-v" }), u = h("small", { class: "cx-u" }), l = h("span", { class: "cx-l", text: glue(opts.label), data: opts.short ? { short: opts.short } : null }), st = h("span", { class: "cx-s" });
  const el = h(opts.tag || "div", { class: "cx " + (opts.cls || ""), ...(opts.tag === "button" ? { type: "button" } : {}), ...(opts.aria ? { "aria-label": opts.aria } : {}) },
    h("i", { class: "cx-liq" }, lv),
    s("svg", { class: "cx-ln", viewBox: "0 0 100 100", preserveAspectRatio: "none", "aria-hidden": "true" },
      s("polygon", { points: HEXPTS, class: "ln-a", "vector-effect": "non-scaling-stroke" }), s("polygon", { points: HEXPTS, class: "ln-b", "vector-effect": "non-scaling-stroke" })),
    h("span", { class: "cx-tx" }, opts.icon ? api.icon(opts.icon, "cx-ico") : null, h("span", { class: "cx-n" }, v, u), l, st), h("i", { class: "cx-asm", text: "≈" }));
  return {
    el, v, u, l, st,
    set(o) {
      setData(el, "st", o.st || null);
      setData(el, "tone", o.tone || null);
      setData(el, "asm", o.assumed ? "1" : null);
      const lvl = o.level != null ? Math.max(0, Math.min(1, o.level)) : o.st === "on" ? 1 : o.st === "trans" ? 0.5 : 0;
      setStyle(lv, "transform", `translateY(${((1 - lvl) * 100).toFixed(1)}%)`);
      if (o.value !== undefined) { setText(v, o.value); const n = String(o.value ?? "").length; setData(el, "long", n > 7 ? "2" : n > 5 ? "1" : null); }
      if (o.unit !== undefined) setText(u, o.unit);
      if (o.text !== undefined) { setText(st, o.text); setData(el, "slong", String(o.text ?? "").length > 8 ? "1" : null); }
      if (o.label !== undefined) setText(l, glue(o.label));
    },
  };
}

/** Light a cell from an action state {on, trans, assumed, known, stateless}. */
export function stateOf(a, live = true) {
  if (!a || a.stateless) return { st: null };
  if (a.on == null) return { st: a.known === false && (live || a.assumed) ? "unk" : null };
  return { st: a.trans ? "trans" : a.on ? "on" : "off", assumed: !!a.assumed };
}

/**
 * The guard membrane: hold to confirm. A hex membrane closes around the cell while a tone
 * rises; it fires once when it seals. Early release or sliding off cancels.
 */
export function guard(api, el, { ms = 1400, onFire, onStart }) {
  const { h, s, setStyle, setData } = api;
  const mem = h("i", { class: "cx-guard", "aria-hidden": "true" }, s("svg", { viewBox: "0 0 100 100", preserveAspectRatio: "none" }, s("polygon", { points: HEXPTS, "vector-effect": "non-scaling-stroke" })));
  el.append(mem);
  el.classList.add("is-guarded");
  api.bind(el, {
    mode: "arm", ms,
    // the guard plays its own seal (arm → armed), so the press adds no tick of its own
    sound: false, haptic: false,
    onArmStart: () => { api.haptic("arm"); api.sound("arm"); setData(el, "arming", "1"); onStart && onStart(); },
    onProgress: (p) => { setStyle(mem, "transform", `scale(${(1.7 - 0.7 * p).toFixed(3)})`); setStyle(mem, "opacity", p > 0 ? (0.25 + 0.75 * p).toFixed(2) : "0"); },
    onFire: () => { setData(el, "arming", null); setData(el, "sealed", "1"); api.haptic("armed"); api.sound("armed"); onFire(); },
    onCancel: () => setData(el, "arming", null),
    onDone: () => setTimeout(() => { setData(el, "sealed", null); setStyle(mem, "opacity", "0"); }, 380),
  });
}

/** Show an ack on a cell: a quick flare when it went through, the reason when it didn't. */
export function ackOn(api, el, id, stEl) {
  api.onAck(id, (r) => {
    api.setData(el, "ack", r.ok ? "ok" : "err");
    if (!r.ok && stEl) { el.__keep = stEl.textContent; api.setText(stEl, api.t("err." + (r.err || "unknown"))); }
    clearTimeout(el.__ackT);
    el.__ackT = setTimeout(() => { api.setData(el, "ack", null); if (el.__keep != null && stEl) { api.setText(stEl, el.__keep); el.__keep = null; } }, r.ok ? 500 : 2200);
  });
}

/**
 * A cell bound to one of the model's actions: tap, hold (down/up) or the guard for danger.
 * Returns the cell; update(actState, text, tone) lights it.
 */
export function actCell(api, model, k, opts = {}) {
  const a = model.actions[k];
  if (!a) return null;
  const label = opts.label ?? a.short;
  const c = cell(api, { tag: "button", label, short: label && a.short && a.short.length < label.length ? a.short : undefined, icon:opts.icon === false ? null : opts.iconName || a.icon, cls: "cx-act " + (opts.cls || ""), aria: a.label });
  c.el.title = a.keys ? `${a.label} · ${a.keys}` : a.label;
  api.setData(c.el, "atone", a.tone !== "neutral" ? a.tone : null);
  const g = opts.guard || a.guard;
  // a sealed guard is a confirm-style gesture: commit (a `hold` action gets its full press)
  const fire = () => (opts.onFire ? opts.onFire() : g ? model.commit(k) : model.press(k));
  if (g) guard(api, c.el, { ms: g.ms || 1400, onFire: fire });
  else if (a.mode === "hold" && !opts.tap) {
    let rel = null;
    api.bind(c.el, { mode: "hold", onDown: () => { rel = model.hold(k); }, onUp: () => { if (rel) rel(); rel = null; } });
  } else api.bind(c.el, { mode: "tap", onFire: fire });
  ackOn(api, c.el, a.id, c.st);
  c.update = (state, text, tone, extra) => c.set({ ...stateOf(state, model.value.live), ...(text != null ? { text } : {}), ...(tone !== undefined ? { tone } : {}), ...(extra || {}) });
  c.key = k;
  return c;
}

// ---- the radial bloom ----
let layer = null; // the shell's overlay host
export function setLayer(el) { layer = el; }

/**
 * Make `el` a bloom hub. Press and hold (or start sliding) and petals bloom around it; slide to
 * one and release to choose: exactly one choice per release, nothing on a release in the
 * center or away from the petals. A quick tap runs `primary` (if any) or opens the bloom
 * latched, so petals also work by tapping. petals() → [{key, label, icon, sel, tone, hint, run()}].
 * The gesture is the core's radial mode: only its onChoose (or a latched petal's tap) ever
 * calls run(), and anything that interrupts the touch (blur, a hidden page, pointercancel)
 * ends in onCancel, which closes a sliding bloom without a choice.
 */
export function hub(api, el, { petals, primary = null, title = "", small = false }) {
  const { h, s, setData, setText, setStyle } = api;
  const HOLD_MS = 190, SLOP = 14;
  let g = null; // current gesture
  let open = null; // {mode, items, centers, cx, cy, pr}
  const root = h("div", { class: "bl", "aria-hidden": "true" });
  const scrim = h("div", { class: "bl-scrim" });
  const tether = s("line", { class: "bl-teth" }), sug = s("line", { class: "bl-sug" });
  const svg = s("svg", { class: "bl-svg" }, tether, sug);
  const core = h("div", { class: "bl-core" }, h("b", { class: "bl-title" }), h("span", { class: "bl-cancel", text: tx(api, "cancel") }));
  const ring = h("div", { class: "bl-ring" });
  const hint = h("div", { class: "bl-hint" });
  root.append(scrim, svg, ring, core, hint);
  // outside the petals (the scrim or the center) a touch only closes the bloom
  for (const x of [scrim, core]) x.addEventListener("pointerdown", (e) => { e.preventDefault(); close(); });
  // a hub whose tap does something of its own shows that more blooms from it on a hold
  if (primary && el.classList.contains("cx")) el.append(h("i", { class: "cx-more", "aria-hidden": "true" }));
  const cells = new Map(); // key → {c, item}
  const keyNav = (e) => { if (e.key === "Escape") close(); };

  function build(items) {
    for (const it of items) {
      if (cells.has(it.key)) continue;
      const c = cell(api, { tag: "button", label: it.label, icon: it.icon, cls: "bl-p" });
      // latched mode: a tap on a petal chooses it (one press, at the touch)
      api.bind(c.el, { mode: "tap", onFire: () => { if (open && open.mode === "latched") choose(it.key); } });
      cells.set(it.key, { c, it });
    }
  }
  function show(mode) {
    if (!layer) return;
    const items = petals().filter(Boolean);
    build(items);
    const r = el.getBoundingClientRect();
    const W = innerWidth, H = innerHeight;
    const phone = api.size.cls === "phone";
    const pw = Math.round((phone ? 78 : 96) * (parseFloat(getComputedStyle(layer).getPropertyValue("--z")) || 1) * (small ? 0.9 : 1));
    const n = items.length;
    const R = Math.max(pw * 1.25, (n * pw * 1.14) / (2 * Math.PI));
    const m = R + pw * 0.62;
    let cx = r.left + r.width / 2, cy = r.top + r.height / 2;
    const hx = cx, hy = cy;
    cx = Math.min(Math.max(cx, m + 6), W - m - 6); cy = Math.min(Math.max(cy, m + 6), H - m - 6);
    ring.textContent = "";
    const centers = [];
    items.forEach((it, i) => {
      const { c } = cells.get(it.key);
      const ang = (i / n) * 360 + (n === 2 ? 270 : 0); // from the top, clockwise; a pair sits left and right
      const [x, y] = api.polar(cx, cy, R, ang);
      centers.push({ key: it.key, x, y });
      setStyle(c.el, "left", (x - pw / 2).toFixed(0) + "px"); setStyle(c.el, "top", (y - pw * HR / 2).toFixed(0) + "px");
      setStyle(c.el, "width", pw + "px"); setStyle(c.el, "height", (pw * HR).toFixed(0) + "px");
      setStyle(c.el, "--d", (i * 14) + "ms");
      setStyle(c.el, "--ox", (cx - x).toFixed(0) + "px"); setStyle(c.el, "--oy", (cy - y).toFixed(0) + "px");
      c.set({ st: it.sel ? "on" : it.st || null, tone: it.tone || null, text: it.hint || "", label: it.label });
      setData(c.el, "hot", null);
      setData(c.el, "sug", it.sug ? "1" : null);
      ring.append(c.el);
      if (it.sug) { const [sx, sy] = [x, y]; for (const [a, b] of [["x1", cx], ["y1", cy], ["x2", sx], ["y2", sy]]) sug.setAttribute(a, b.toFixed(0)); }
    });
    setData(root, "sug", items.some((it) => it.sug) ? (items.find((it) => it.sug).sel ? "on" : "1") : null);
    for (const [a, b] of [["x1", hx], ["y1", hy], ["x2", cx], ["y2", cy]]) tether.setAttribute(a, b.toFixed(0));
    const cs = pw * 1.05;
    setStyle(core, "left", (cx - cs / 2).toFixed(0) + "px"); setStyle(core, "top", (cy - cs / 2).toFixed(0) + "px");
    setStyle(core, "width", cs.toFixed(0) + "px"); setStyle(core, "height", cs.toFixed(0) + "px");
    setText(core.firstChild, title);
    setStyle(hint, "left", cx.toFixed(0) + "px"); setStyle(hint, "top", Math.min(H - 30, cy + R + pw * 0.55 + 10).toFixed(0) + "px");
    setText(hint, mode === "slide" ? tx(api, "slide") : "");
    setData(root, "mode", mode);
    setData(root, "ix", Math.abs(hx - cx) + Math.abs(hy - cy) > 8 ? "1" : null);
    layer.append(root);
    void root.offsetWidth;
    root.classList.add("on");
    open = { mode, items, centers, cx, cy, pw, hot: null };
    setData(el, "bloom", "1");
    api.sound("bloom"); api.haptic("tap");
    if (mode === "latched") { document.addEventListener("keydown", keyNav); const f = cells.get(items[0]?.key); f && f.c.el.focus({ preventScroll: true }); }
  }
  function close() {
    if (!open) return;
    open = null;
    setData(el, "bloom", null);
    document.removeEventListener("keydown", keyNav);
    root.classList.remove("on");
    setTimeout(() => { if (!open) root.remove(); }, 200);
  }
  function hot(x, y) {
    if (!open) return;
    let best = null, bd = Infinity;
    const dc = Math.hypot(x - open.cx, y - open.cy);
    if (dc > open.pw * 0.55) for (const c of open.centers) { const d = Math.hypot(x - c.x, y - c.y); if (d < bd) { bd = d; best = c.key; } }
    if (bd > open.pw * 0.8) best = null;
    if (best !== open.hot) {
      if (open.hot) setData(cells.get(open.hot).c.el, "hot", null);
      open.hot = best;
      if (best) { setData(cells.get(best).c.el, "hot", "1"); api.haptic("tick"); api.sound("tick"); }
      setData(root, "hot", best ? "1" : null);
    }
  }
  function choose(key) {
    const item = open && open.items.find((x) => x.key === key);
    close();
    if (item) item.run();
  }

  const bound = api.bind(el, {
    mode: "radial",
    onOpen() {
      // a touch on the hub while its bloom stands open only closes it
      if (open) { close(); g = { closing: true }; return; }
      g = { timer: setTimeout(() => { if (g && !g.closing && !open) show("slide"); }, HOLD_MS) };
    },
    onMove({ x, y, dist }) {
      if (!g || g.closing) return;
      if (!open && dist > SLOP) { clearTimeout(g.timer); show("slide"); }
      if (open && open.mode === "slide") hot(x, y);
    },
    onChoose(end) {
      const cur = g;
      g = null;
      if (!cur || cur.closing) return;
      clearTimeout(cur.timer);
      // a quick tap: the hub's primary action, or (without one, or when it declines) the bloom, latched
      if (!open) { if (!primary || primary() === false) show("latched"); return; }
      if (open.mode === "slide") { hot(end.x, end.y); const k = open.hot; if (k) choose(k); else close(); }
    },
    onCancel() {
      const cur = g;
      g = null;
      if (cur && cur.timer) clearTimeout(cur.timer);
      if (open && open.mode === "slide") close();
    },
  });
  // keyboards open the bloom latched (the radial mode leaves Enter/Space to the theme)
  el.addEventListener("keydown", (e) => {
    if ((e.key !== "Enter" && e.key !== " ") || e.repeat) return;
    e.preventDefault();
    if (open) close(); else show("latched");
  });
  return { close, cancel: () => bound.cancel(), get isOpen() { return !!open; } };
}
