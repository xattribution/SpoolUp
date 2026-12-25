// Meridian building blocks: the key (a control tile), state text, bars, rings and panels.
// Every update writes only what changed (api.setText / setData / setStyle remember values).

/** A widget panel: <section> with a title row and a body. */
export function panel(api, model, cls = "") {
  const { h } = api;
  const meta = h("span", { class: "m-meta" });
  const body = h("div", { class: "m-body" });
  const el = h("section", { class: `m-panel m-${model.kind} ${cls}`, data: { kind: model.kind, size: model.size } },
    h("header", { class: "m-ph" }, h("h2", { text: model.title }), meta), body);
  if (model.spec.compact) el.classList.add("is-compact");
  // registered before the view's own listener, so parts updated in that pass already know
  model.on((v) => api.setData(el, "stale", v.live ? null : "1"));
  return { el, body, meta };
}

/** Readouts inside a panel that isn't live (telemetry off or the PC lost) draw as unknown. */
const stale = (el) => !!el.closest(".m-panel[data-stale]");

/**
 * A key: one control. opts: {label, icon, big, guard: {ms} (hold until full, then release), hold, onFire, cls}
 * update(st, text, tone) lights it from the action state; text/tone override the state words.
 */
export function key(api, model, k, opts = {}) {
  const { h, setText, setData, setStyle } = api;
  const a = model.actions[k];
  if (!a) return null;
  const stateEl = h("span", { class: "k-state" });
  const fill = h("i", { class: "k-fill" });
  const el = h("button", { class: "m-key " + (opts.cls || ""), type: "button", "aria-label": opts.label || a.label, title: a.keys ? `${a.label} · ${a.keys}` : a.label },
    opts.icon === false ? null : api.icon(opts.iconName || a.icon, "k-ico"),
    h("span", { class: "k-label", text: opts.label || a.short }), stateEl, h("i", { class: "k-led" }), fill);
  setData(el, "tone", a.tone !== "neutral" ? a.tone : null);
  const guard = opts.guard || a.guard;
  if (guard) {
    // hold-to-fill is a confirm-style gesture: commit (a catalog hold action is held for its
    // ms); the key plays its own "armed" feedback, so the core's tap stays quiet
    const fire = () => (opts.onFire ? opts.onFire() : model.commit(k));
    el.classList.add("is-guarded");
    api.bind(el, {
      mode: "arm", ms: guard.ms || 700, release: true, sound: false, haptic: false,
      onArmStart: () => { api.haptic("arm"); api.sound("arm"); },
      onProgress: (p) => setStyle(fill, "transform", `scaleX(${p})`),
      onReady: () => { api.haptic("armed"); api.sound("armed"); },
      onFire: fire,
      onDone: () => setTimeout(() => setStyle(fill, "transform", "scaleX(0)"), 250),
    });
  } else if (opts.hold || a.mode === "hold") {
    let rel = null;
    api.bind(el, { mode: "hold", onDown: () => { rel = model.hold(k); }, onUp: () => { if (rel) rel(); rel = null; } });
  } else api.bind(el, { mode: "tap", onFire: () => (opts.onFire ? opts.onFire() : model.press(k)) });
  api.onAck(a.id, (r) => {
    setData(el, "ack", r.ok ? "ok" : "err");
    setData(el, "err", r.ok ? null : api.t("err." + (r.err || "unknown")));
    clearTimeout(el.__t2);
    el.__t2 = setTimeout(() => { setData(el, "ack", null); setData(el, "err", null); }, r.ok ? 420 : 2400);
  });
  return {
    el,
    update(st, text, tone) {
      st = st || {};
      // a state read from the game is unknown while not live; the deck's own guesses
      // (assumed) and stateless keys stay as they are
      if (st.on != null && !st.assumed && stale(el)) { st = { known: false }; text = ""; tone = null; }
      const known = st.on != null;
      setData(el, "on", known ? String(st.on) : null);
      setData(el, "trans", st.trans ? "1" : null);
      setData(el, "assumed", st.assumed && known ? "1" : null);
      setData(el, "unknown", !known && st.known === false && !st.stateless ? "1" : null);
      setData(el, "stone", tone || null);
      // the game refuses this action here and now: the key says why, in one word
      setData(el, "why", st.why ? "1" : null);
      setText(stateEl, st.why ? st.why : text != null ? text : known ? api.t(st.on ? "on" : "off") : st.known === false ? "" : "");
    },
  };
}

/** A horizontal bar: update(ratio, tone). */
export function bar(api, cls = "") {
  const { h, setStyle, setData, isNum } = api;
  const fill = h("i");
  const el = h("span", { class: "m-bar " + cls }, fill);
  const sm = api.smooth(0, (v) => setStyle(fill, "transform", `scaleX(${v.toFixed(4)})`), { tau: 0.25 });
  return {
    el,
    update(r, tone) {
      if (stale(el)) { r = null; tone = null; }
      setData(el, "unknown", isNum(r) ? null : "1");
      setData(el, "tone", tone || null);
      sm.set(isNum(r) ? Math.max(0, Math.min(1, r)) : 0);
    },
  };
}

/** Big numeral with a unit: update({v, u, unknown}). */
export function num(api, cls = "") {
  const { h, setText, setData } = api;
  const v = h("span", { class: "n-v" }), u = h("span", { class: "n-u" });
  const el = h("span", { class: "m-num " + cls }, v, u);
  return {
    el,
    update(x, tone) {
      if (stale(el) && !x.unknown && x.v !== "") { x = { v: "—", u: x.u, unknown: true }; tone = null; }
      setText(v, x.v); setText(u, x.u || ""); setData(el, "unknown", x.unknown ? "1" : null); setData(el, "tone", tone || null);
    },
  };
}

/**
 * An SVG arc gauge on a circle (degrees: 0 = up, clockwise). Returns {track, fill, set(ratio)}.
 * The fill length is eased; pathLength keeps the math independent of the radius.
 */
export function arc(api, cx, cy, r, a0, a1, cls = "") {
  const { s, setAttr } = api;
  const d = api.arcPath(cx, cy, r, a0, a1);
  const track = s("path", { d, class: "g-track " + cls, pathLength: 1000 });
  const fill = s("path", { d, class: "g-fill " + cls, pathLength: 1000, "stroke-dasharray": "1000 1000", "stroke-dashoffset": 1000 });
  // a round cap draws a dot even at zero length, so an empty arc is hidden outright
  const sm = api.smooth(0, (v) => { setAttr(fill, "stroke-dashoffset", (1000 - v * 1000).toFixed(1)); setAttr(fill, "visibility", v < 0.002 ? "hidden" : null); }, { tau: 0.22 });
  return { track, fill, set(ratio, jump) { sm.set(api.isNum(ratio) ? Math.max(0, Math.min(1, ratio)) : 0, jump); } };
}

/** The tone for a 0..1 resource: danger under lo, caution under mid. */
export const levelTone = (r, lo = 0.25, mid = 0.5) => (r == null ? null : r < lo ? "danger" : r < mid ? "caution" : null);
