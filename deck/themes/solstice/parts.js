// Solstice building blocks: the sheet, numerals, hairline bars, the two-stop slider (toggles,
// master mode, the gear), the slide-to-confirm pill, tiles and steppers.
// Every write goes through api.set*, so a 10 Hz update that changes nothing touches nothing.

// The theme's own words live in theme.js (`strings`); the deck's shared ones come from api.t.
export const L = (api, key, args) => api.tt(key, args);

/**
 * A widget sheet: <section> with a small-caps title and a body. While the readouts aren't live
 * (telemetry off, or the deck lost the PC) the sheet is marked stale and draws them in the
 * unknown style: last values grayed, rules dotted, nothing that looks measured.
 */
export function sheet(api, model, cls = "") {
  const { h } = api;
  const meta = h("span", { class: "sh-meta" });
  const body = h("div", { class: "sh-body" });
  const el = h("section", { class: `so-sheet k-${model.kind} ${cls}`, data: { kind: model.kind, size: model.size } },
    h("header", { class: "sh-head" }, h("h2", { text: model.title }), meta), body);
  if (model.spec.compact) el.classList.add("is-compact");
  model.on((v) => api.setData(el, "stale", v.live ? null : "1"));
  return { el, body, meta };
}

/** A serif numeral with a small-caps unit: update({v, u, unknown}, tone). */
export function numeral(api, cls = "") {
  const { h, setText, setData } = api;
  const v = h("span", { class: "nm-v" }), u = h("span", { class: "nm-u" });
  const el = h("span", { class: "so-num " + cls }, v, u);
  return {
    el,
    // an unknown reads as a quiet dash, without a unit that would make it look measured
    update(x, tone) { setText(v, x.v); setText(u, x.unknown && x.v === "—" ? "" : x.u || ""); setData(el, "unknown", x.unknown ? "1" : null); setData(el, "tone", tone || null); },
  };
}

/** A hairline bar with an eased fill: update(ratio, tone). Unknown draws a dotted rule. */
export function hbar(api, cls = "") {
  const { h, setStyle, setData, isNum, clamp } = api;
  const fill = h("i", { class: "hb-fill" });
  const el = h("span", { class: "so-hbar " + cls }, fill);
  const sm = api.smooth(0, (v) => setStyle(fill, "transform", `scaleX(${v.toFixed(4)})`), { tau: 0.3 });
  return {
    el,
    update(r, tone) { setData(el, "unknown", isNum(r) ? null : "1"); setData(el, "tone", tone || null); sm.set(isNum(r) ? clamp(r) : 0); },
  };
}

/** The tone for a 0..1 reserve: danger under lo, caution under mid. */
export const levelTone = (r, lo = 0.25, mid = 0.5) => (r == null ? null : r < lo ? "danger" : r < mid ? "caution" : null);

/** Shows an action's acknowledgment on el (data-ack) and its refusal reason in note. */
export function ackNote(api, el, id, note) {
  api.onAck(id, (r) => {
    api.setData(el, "ack", r.ok ? "ok" : "err");
    if (note) api.setText(note, r.ok ? "" : api.t("err." + (r.err || "unknown")));
    clearTimeout(el.__ak);
    el.__ak = setTimeout(() => { api.setData(el, "ack", null); if (note) api.setText(note, ""); }, r.ok ? 700 : 2600);
  });
}

/**
 * A two-stop slider: toggles, master mode, the gear. Side 0 is left (or top), side 1 right
 * (or bottom). The thumb rests where the game says (set({pos})); null rests it in the middle.
 * Sliding it about half its travel commits once (api.bind's slide; nothing else listens); a
 * tap on the far stop commits too (unless opts.slideOnly). commit(side) returns the press promise: if the press is refused, or the
 * game doesn't follow within a moment, the thumb glides back.
 */
export function slider(api, { axis = "x", labels = ["", ""], cls = "", commit, aria = "", slideOnly = false }) {
  const { h, setData, setStyle, setAttr } = api;
  const thumb = h("span", { class: "sl-th" }, h("b", { class: "sl-ap", text: "≈" }));
  const car = h("span", { class: "sl-car" }, thumb);
  const rail = h("span", { class: "sl-rail" }, car);
  const track = h("span", { class: "sl-track", "aria-hidden": "true" },
    h("span", { class: "sl-lab a" }, labels[0]), h("span", { class: "sl-lab b" }, labels[1]), rail);
  const grip = h("button", { class: "sl-grip", type: "button", "aria-label": aria });
  const ends = [0, 1].map((side) => h("button", { class: "sl-end " + (side ? "b" : "a"), type: "button", tabindex: "-1", "aria-hidden": "true" }));
  const el = h("div", { class: `so-sl ${cls}`, data: { axis, pos: "u" } }, track, grip, ends[0], ends[1]);
  if (slideOnly) setData(el, "slideonly", "1");

  let st = { pos: null }, pending = null, giveUp = 0, from = 0.5, dragging = false;
  // A known position only slides toward the other stop; an unknown one goes whichever way the
  // finger first moves (the core locks it and reports the direction).
  const known = () => (pending != null ? pending : st.pos);
  const sideOf = (dir) => (dir === "right" || dir === "down" ? 1 : 0);
  const reach = () => (known() != null ? 0.55 : 0.45);
  const place = (p, drag) => {
    setData(el, "drag", drag ? "1" : null);
    setStyle(car, "transform", axis === "x" ? `translateX(${(p * 100).toFixed(2)}%)` : `translateY(${(p * 100).toFixed(2)}%)`);
  };
  const rest = () => (pending != null ? pending : st.pos != null ? st.pos : 0.5);
  const render = () => {
    setData(el, "pos", st.pos == null ? "u" : String(st.pos));
    setData(el, "pending", pending != null ? String(pending) : null);
    setData(el, "assumed", st.assumed ? "1" : null);
    setData(el, "trans", st.trans ? "1" : null);
    const off = st.disabled ? "true" : null;
    setAttr(grip, "aria-disabled", off); setAttr(ends[0], "aria-disabled", off); setAttr(ends[1], "aria-disabled", off);
    const k = known();
    opts.dir = k == null ? (axis === "x" ? "both-x" : "both-y") : axis === "x" ? (k ? "left" : "right") : k ? "up" : "down";
    place(rest(), false);
  };

  async function fire(side) {
    pending = side; clearTimeout(giveUp);
    render();
    const r = await commit(side);
    if (pending !== side) return;
    if (!r || !r.ok) { pending = null; render(); return; }
    if (st.pos === side) { pending = null; render(); return; }
    // known or assumed states follow the game; a press with nothing to show settles back
    giveUp = setTimeout(() => { pending = null; render(); }, st.pos == null && !st.known ? 650 : 2400);
  }

  const opts = {
    mode: "slide", dir: axis === "x" ? "both-x" : "both-y", haptic: "tick",
    // the distance is read on every move: a share of the rail, whatever size it is now
    get dist() { const r = rail.getBoundingClientRect(); return Math.max(24, (axis === "x" ? r.width : r.height) * reach()); },
    onProgress: (p, dir) => {
      if (!dir) return;
      if (!dragging) { dragging = true; from = rest(); }
      place(from + (sideOf(dir) ? 1 : -1) * p * reach(), p > 0);
    },
    onFire: (e, { dir }) => fire(sideOf(dir)),
    onCancel: () => render(),
    onEnd: () => { dragging = false; render(); },
  };
  api.bind(grip, opts);
  ends.forEach((end, side) => api.bind(end, { mode: "tap", haptic: "tick", onFire: () => fire(side) }));
  render();

  return {
    el,
    /** {pos: 0|1|null, assumed, trans, disabled, known} */
    set(next) {
      st = next || { pos: null };
      if (pending != null && st.pos === pending) { pending = null; clearTimeout(giveUp); }
      if (!dragging) render();
    },
  };
}

/** A toggle row: the label, a state word and a pill slider. update(actionState, word?, tone?). */
export function toggleRow(api, model, k, { label, words, cls = "" } = {}) {
  const { h, setText, setData } = api;
  const a = model.actions[k];
  if (!a) return null;
  const word = h("span", { class: "tg-word" }), note = h("span", { class: "tg-note" });
  const sl = slider(api, { cls: "sl-toggle", aria: a.label, slideOnly: a.tone === "caution" || a.tone === "danger", commit: () => model.press(k) });
  const el = h("div", { class: "so-tg " + cls, title: a.keys ? `${a.label} · ${a.keys}` : a.label },
    h("span", { class: "tg-lab" }, h("b", { text: label || (cls.includes("tg-cell") ? a.short : a.label) }), note), word, sl.el);
  ackNote(api, el, a.id, note);
  const [wOn, wOff] = words || [api.t("on"), api.t("off")];
  return {
    el, sl,
    update(s, w, tone) {
      s = s || {};
      const known = s.on != null;
      sl.set({ pos: known ? (s.on ? 1 : 0) : null, assumed: !!(s.assumed && known), trans: !!s.trans, known: !!s.known });
      setText(word, w != null ? w : known ? (s.assumed ? "≈ " : "") + (s.on ? wOn : wOff) : "—");
      setData(el, "on", known ? String(s.on) : null);
      setData(el, "assumed", s.assumed && known ? "1" : null);
      setData(el, "tone", tone || null);
    },
  };
}

/**
 * A slide-to-confirm pill for deliberate actions. set(label, disabled, tone). onFire must make
 * the press with model.commit / api.commit (a hold action like quantum engage is held for its
 * catalog time). The pill plays its own sound, so the press's default tick is off.
 */
export function confirm(api, { label = "", tone = "", cls = "", onFire, icon = "right" }) {
  const { h, setText, setData, setStyle, setAttr } = api;
  const car = h("span", { class: "cf-car" }, h("span", { class: "cf-knob" }, api.icon(icon, "cf-ico"), api.icon("check", "cf-ok")));
  const rail = h("span", { class: "cf-rail" }, car);
  const text = h("span", { class: "cf-text", text: label });
  const wash = h("i", { class: "cf-wash" });
  const el = h("button", { class: `so-cf ${cls}`, type: "button", "aria-label": label, data: { tone } }, wash, text, rail);
  let base = label, timer = 0;
  const reset = () => { setData(el, "done", null); setData(el, "drag", null); setStyle(car, "transform", "translateX(0%)"); setStyle(wash, "transform", "scaleX(0)"); setStyle(text, "opacity", ""); setText(text, base); };
  const opts = {
    mode: "slide", dir: "right", sound: false, haptic: false,
    get dist() { return Math.max(48, rail.getBoundingClientRect().width * 0.92); },
    onProgress: (p) => {
      setData(el, "drag", p > 0 ? "1" : null);
      setStyle(car, "transform", `translateX(${(p * 100).toFixed(2)}%)`);
      setStyle(wash, "transform", `scaleX(${p.toFixed(3)})`);
      setStyle(text, "opacity", String(Math.max(0, 1 - p * 1.6).toFixed(2)));
    },
    onFire: async () => {
      setData(el, "done", "1");
      setStyle(car, "transform", "translateX(100%)"); setStyle(wash, "transform", "scaleX(1)");
      api.haptic("armed"); api.sound(tone === "brass" ? "depart" : "armed");
      clearTimeout(timer);
      const r = await onFire();
      setStyle(text, "opacity", "1");
      setText(text, r && r.ok ? L(api, "sent") : api.t("err." + ((r && r.err) || "unknown")));
      setData(el, "done", r && r.ok ? "ok" : "err");
      timer = setTimeout(reset, r && r.ok ? 1100 : 2600);
    },
    onCancel: () => reset(),
  };
  api.bind(el, opts);
  return {
    el,
    set(lbl, disabled, t2) {
      base = lbl;
      if (!el.dataset.done) setText(text, lbl);
      setAttr(el, "aria-label", lbl);
      setAttr(el, "aria-disabled", disabled ? "true" : null);
      if (t2 !== undefined) setData(el, "tone", t2 || null);
    },
  };
}

/** A refined tile for one action: fine line icon, label, a state dot. Danger actions become a confirm pill. */
export function tile(api, model, k, { label, icon, cls = "", noIcon = false } = {}) {
  const { h, setData } = api;
  const a = model.actions[k];
  if (!a) return null;
  if (a.guard) {
    const c = confirm(api, { label: label || a.label, tone: "danger", cls: "cf-tile", onFire: () => model.commit(k) });
    return { el: c.el, update() {} };
  }
  const note = h("span", { class: "tl-note" });
  const el = h("button", { class: "so-tile " + cls, type: "button", "aria-label": a.label, title: a.keys ? `${a.label} · ${a.keys}` : a.label },
    noIcon ? null : api.icon(icon || a.icon, "tl-ico"), h("span", { class: "tl-lab", text: label || a.short }), h("i", { class: "tl-dot" }), note);
  setData(el, "tone", a.tone !== "neutral" ? a.tone : null);
  if (a.mode === "hold") {
    let rel = null;
    setData(el, "hold", "1");
    el.append(h("span", { class: "tl-hold", text: api.t("hold") }));
    api.bind(el, { mode: "hold", onDown: () => { rel = model.hold(k); }, onUp: () => { if (rel) rel(); rel = null; } });
  } else api.bind(el, { mode: "tap", onFire: () => model.press(k) });
  ackNote(api, el, a.id, note);
  return {
    el,
    update(s) {
      s = s || {};
      const known = s.on != null;
      setData(el, "on", known ? String(s.on) : null);
      setData(el, "assumed", s.assumed && known ? "1" : null);
      setData(el, "unknown", !known && s.known === false && !s.stateless ? "1" : null);
      setData(el, "trans", s.trans ? "1" : null);
    },
  };
}

/** A round stepper (+ or −) for one action. */
export function stepper(api, model, k, iconName, label) {
  const a = model.actions[k];
  if (!a) return null;
  const el = api.h("button", { class: "so-step", type: "button", "aria-label": label || a.label, title: a.keys ? `${a.label} · ${a.keys}` : a.label }, api.icon(iconName, "stp-ico"));
  api.bind(el, { mode: "tap", onFire: () => model.press(k) });
  ackNote(api, el, a.id, null);
  return el;
}

/** "MISSILE INBOUND" → "Missile inbound." (languages that capitalize nouns keep their case). */
export function sentence(api, s) {
  if (!s) return "";
  let x = String(s).trim();
  if (x === x.toUpperCase() && api.lang() !== "de") {
    x = x.toLowerCase();
    x = x.charAt(0).toUpperCase() + x.slice(1);
    x = x.replace(/crimestat/i, "CrimeStat");
  }
  return /[.!?…]$/.test(x) ? x : x + ".";
}
