// Deadfront building blocks, shared by Deadfront Steel and Deadfront Brass: bays let into the
// console, dead-front lamps (a legend you can barely see until its lamp lights it), illuminated
// pushbutton switches (press the legend itself), spring-return detent faders, rotary selectors,
// slot meters, readout windows, rolling drums and the guard over a pull handle. The two skins
// differ in material, type and instrument art (CSS and the skin's `art`), not in behavior.
// Every update writes only what changed (api.set*).

export const tx = (api, k, a) => api.tt(k, a);
export const isLive = (v) => v.live !== false;
/** An action state as it may be shown: a game-reported state goes unknown while stale; assumed (the deck's own guess) stays. */
export const shown = (v, s) => (v.live === false && s && !s.assumed && !s.stateless ? { ...s, on: null, known: false, trans: false } : s);
/** The tone of a 0..1 resource: danger under lo, caution under mid. */
export const levelTone = (r, lo = 0.25, mid = 0.5) => (r == null ? null : r < lo ? "danger" : r < mid ? "caution" : null);
const LONG = 10;
/** A long single word (German, French) gets tighter tracking so it stays on its line. */
export const fit = (el, n = LONG) => { if (Math.max(0, ...String(el.textContent).split(/[\s-]+/).map((w) => w.length)) > n) el.classList.add("is-long"); return el; };

/**
 * A legend too wide for its key, once it is on screen, gets tighter tracking, then one step
 * smaller (never under 14 px on a tablet), and only then breaks inside a word.
 */
const pending = new Set();
let fitRaf = 0;
export function fitLater(el) {
  if (!el) return;
  pending.add(el);
  if (fitRaf) return;
  fitRaf = requestAnimationFrame(() => {
    fitRaf = 0;
    const els = [...pending]; pending.clear();
    const over = (x) => x.isConnected && x.scrollWidth > x.clientWidth + 1;
    const run = () => {
      const a = els.filter((x) => x.classList.contains("is-long") || over(x)); for (const x of a) x.classList.add("is-long");
      const b = a.filter(over); for (const x of b) x.classList.add("is-xl");
      for (const x of b.filter(over)) { if (!x.classList.contains("is-hy")) x.textContent = softHyphens(x.textContent); x.classList.add("is-hy"); }
    };
    run();
    // measured again once the theme's fonts are in (they are wider than the fallback)
    if (document.fonts) document.fonts.ready.then(() => requestAnimationFrame(run));
    setTimeout(run, 900);
  });
}

/**
 * Soft hyphens where a long word may break (before a consonant between vowels, or between two
 * consonants between vowels; three letters at least either side), so a word that still does
 * not fit breaks there with a hyphen instead of anywhere. No hyphenation dictionary needed.
 */
const VOW = /[AEIOUYÀÂÄÆÉÈÊËÎÏÔÖŒÙÛÜaeiouyàâäæéèêëîïôöœùûü]/;
export function softHyphens(text) {
  return String(text).split(" ").map((w) => {
    if (w.length < 6) return w;
    let out = "";
    for (let i = 0; i < w.length; i++) {
      const v = (k) => VOW.test(w[k] || ""), c = (k) => /\p{L}/u.test(w[k] || "") && !v(k);
      if (i >= 3 && i <= w.length - 3 && c(i) && v(i + 1) && (v(i - 1) || (c(i - 1) && v(i - 2)))) out += "\u00ad";
      out += w[i];
    }
    return out;
  }).join(" ");
}

/** A bay: one section of the console, its title silk-screened on the glass (or cut in the enamel). */
export function bay(api, model, cls = "") {
  const { h, setText, setData } = api;
  const tag = h("span", { class: "df-tag" });
  const body = h("div", { class: "df-bb" });
  const el = h("section", { class: `df-bay df-k-${model.kind} ${cls}`, data: { kind: model.kind } },
    h("header", { class: "df-bh" }, h("h2", { text: model.title }), tag), body);
  if (model.spec.compact) el.classList.add("is-compact");
  return { el, body, tag(text, tone) { setText(tag, text || ""); setData(tag, "tone", text ? tone || "w" : null); } };
}

/** A small engraved group legend. */
export const cap = (api, text, cls = "") => api.h("span", { class: "df-cap " + cls, text });

/**
 * A dead-front lamp: a window whose legend is a faint engraving until its lamp lights it.
 * set(state, flash): off | green | white | blue | amber | red | assumed | unknown
 * (assumed: lit low behind a dashed frame; unknown: hatched, with a "?" etched in the corner).
 */
export function lamp(api, legend, cls = "") {
  const { h, setData, setText } = api;
  const lg = fit(h("b", { class: "lp-l", text: legend || "" }), 9);
  const el = h("span", { class: "df-lamp " + cls, data: { s: "off" } }, h("i", { class: "lp-g", "aria-hidden": "true" }), lg);
  fitLater(lg);
  return {
    el,
    set(s, flash) { setData(el, "s", s || "off"); setData(el, "flash", flash ? "1" : null); setAttr(api, el, s); },
    text(t) { setText(lg, t || ""); },
  };
}
const setAttr = (api, el, s) => api.setAttr(el, "aria-label", `${el.textContent} ${s === "unknown" ? api.t("unknown") : s === "off" ? api.t("off") : s === "assumed" ? api.t("assumed") : api.t("on")}`);

/** A jewel (brass) or a pin LED (steel): a small round indicator. set(state, flash) as lamp(). */
export function dot(api, cls = "") {
  const el = api.h("i", { class: "df-dot " + cls, "aria-hidden": "true", data: { s: "off" } });
  return { el, set(s, flash) { api.setData(el, "s", s || "off"); api.setData(el, "flash", flash ? "1" : null); } };
}

// ---- press feedback shared by every control ----
export function ackFx(api, el, id) {
  api.onAck(id, (r) => {
    api.setData(el, "ack", r.ok ? "ok" : "err");
    api.setAttr(el, "title", r.ok ? null : api.t("err." + (r.err || "unknown")));
    clearTimeout(el.__ack);
    el.__ack = setTimeout(() => api.setData(el, "ack", null), r.ok ? 360 : 2600);
  });
}

/**
 * An illuminated pushbutton switch: the legend is the button. A toggle's legend lights when the
 * game says it is on (its state word in the lower window); a momentary key is backlit low and
 * flashes on its ack. o: {label, cls, arm: ms, hold, onFire, color, wide, sound}
 * update(st, word, color): st = action state; word/color override the lower window.
 */
export function key(api, model, k, o = {}) {
  const a = model.actions[k];
  if (!a) return null;
  const { h, setText, setData, setStyle } = api;
  const word = h("span", { class: "ky-w" });
  const fill = h("i", { class: "ky-fill" });
  const label = o.label || a.short || a.label;
  const el = h("button", { class: "df-key " + (o.cls || ""), type: "button", "aria-label": a.label, title: a.keys ? `${a.label} · ${a.keys}` : a.label },
    h("span", { class: "ky-cap" }, fit(h("b", { class: "ky-l", text: label }), 8), word), fill);
  setData(el, "tone", a.tone !== "neutral" ? a.tone : null);
  setData(el, "s", "mom");
  const arm = o.arm || (a.guard ? a.guard.ms : 0);
  // hold-to-fill is a confirm-style gesture: one commit (a `hold` action gets its duration)
  const fire = () => (o.onFire ? o.onFire() : arm ? model.commit(k) : model.press(k));
  if (arm) {
    el.classList.add("is-arm");
    api.bind(el, {
      mode: "arm", ms: arm, sound: false, haptic: false,
      onArmStart: () => { api.haptic("arm"); api.sound("arm"); },
      onProgress: (p) => setStyle(fill, "transform", `scaleX(${p.toFixed(3)})`),
      onFire: () => { api.haptic("armed"); api.sound("armed"); fire(); },
      onDone: () => setTimeout(() => setStyle(fill, "transform", "scaleX(0)"), 260),
      onCancel: () => setStyle(fill, "transform", "scaleX(0)"),
    });
  } else if (o.hold || a.mode === "hold") {
    let rel = null;
    el.classList.add("is-hold");
    api.bind(el, { mode: "hold", onDown: () => { rel = model.hold(k); }, onUp: () => { if (rel) rel(); rel = null; } });
  } else api.bind(el, { mode: "tap", sound: o.sound, onFire: fire });
  ackFx(api, el, a.id);
  fitLater(el.querySelector(".ky-l"));
  return {
    el,
    update(st, w, color) {
      st = st || {};
      const known = st.on != null;
      const s = st.trans ? "trans" : known ? (st.assumed ? (st.on ? "assumed" : "assumed-off") : st.on ? "on" : "off") : st.known === false && !st.stateless ? "unknown" : "mom";
      setData(el, "s", s);
      setData(el, "c", color || o.color || null);
      api.setAttr(el, "aria-pressed", known ? String(!!st.on) : null);
      // the game refuses this action here and now: the lower window says why, in one word
      setData(el, "why", st.why ? "1" : null);
      const ww = st.why ? st.why : w;
      setText(word, ww != null ? ww : known ? api.t(st.on ? "on" : "off") : s === "unknown" ? "?" : "");
      setData(word, "e", ww === "" || (ww == null && s === "mom") ? "1" : null);
    },
  };
}

/**
 * A spring-return detent fader: push the cap up one detent and it sends one `up` press, pull it
 * down one detent and it sends one `down` press, then it springs back to the center. One stroke,
 * one step. Optional MAX and MIN keys sit at the ends of its slot. o: {label, max, min}
 */
export function fader(api, model, upK, downK, o = {}) {
  if (!model.actions[upK] && !model.actions[downK]) return null;
  const { h, setStyle, setData } = api;
  const knob = h("span", { class: "fd-cap" }, h("i", { class: "fd-grip" }));
  const ticks = h("span", { class: "fd-ticks", "aria-hidden": "true" }, h("i", { class: "fd-t up" }), h("i", { class: "fd-t mid" }), h("i", { class: "fd-t dn" }));
  const plus = h("b", { class: "fd-sg fd-p", text: "+" }), minus = h("b", { class: "fd-sg fd-m", text: "−" });
  const slot = h("span", { class: "fd-slot", role: "slider", "aria-label": o.label || "" }, ticks, plus, minus, h("i", { class: "fd-rail" }), knob);
  const max = o.max && model.actions[o.max] ? key(api, model, o.max, { label: "MAX", cls: "ky-xs" }) : null;
  const min = o.min && model.actions[o.min] ? key(api, model, o.min, { label: "MIN", cls: "ky-xs" }) : null;
  const lbl = o.label ? fit(h("b", { class: "fd-lbl", text: o.label }), 8) : null;
  const el = h("div", { class: "df-fader " + (o.cls || "") }, max && max.el, slot, min && min.el, lbl);
  let det = 40;
  const g = {
    mode: "slide", dir: "both-y", dist: det, sound: false, haptic: false,
    onProgress: (p, dir) => { el.classList.add("is-drag"); setStyle(knob, "transform", `translateY(${((dir === "up" ? -1 : 1) * p * det).toFixed(1)}px)`); },
    onFire: (e, info) => {
      const dir = info && info.dir;
      const k = dir === "up" ? upK : dir === "down" ? downK : null;
      if (!k || !model.actions[k]) return;
      api.sound("detent"); api.haptic("detent");
      model.press(k);
      setData(el, "step", null); void el.offsetWidth; setData(el, "step", dir);
    },
    onDone: () => spring(), onCancel: () => spring(),
  };
  const spring = () => { el.classList.remove("is-drag"); setStyle(knob, "transform", "translateY(0px)"); };
  // one detent is the distance from the center to the tick beside the + or − (28% of the slot)
  slot.addEventListener("pointerdown", () => { det = Math.max(24, slot.clientHeight * 0.22); g.dist = det; }, true);
  api.bind(slot, g);
  for (const kk of [upK, downK]) if (model.actions[kk]) api.onAck(model.actions[kk].id, (r) => setData(el, "err", r.ok ? null : "1"));
  return { el, update() { max && max.update({ stateless: true }, ""); min && min.update({ stateless: true }, ""); } };
}

/**
 * A rotary selector: a knob with legends round it. Tap a legend, or take the knob and turn it:
 * the pointer follows the finger and the position under it is chosen when the finger lifts
 * (one choice per gesture). pos: [{key, label}], angles in degrees (0 = up, clockwise).
 * onPick(key) is called once per tap or turn. set(cur, pend)
 */
export function rotary(api, pos, angles, onPick, o = {}) {
  const { h, setData, setStyle } = api;
  const ptr = h("i", { class: "ro-ptr" });
  const knob = h("span", { class: "ro-knob", role: "slider", "aria-label": o.label || "" }, h("i", { class: "ro-knurl" }), h("i", { class: "ro-face" }), ptr);
  const el = h("div", { class: "df-rot " + (o.cls || "") }, h("i", { class: "ro-skirt" }), knob);
  const items = pos.map((p, i) => {
    el.insertBefore(h("i", { class: "ro-tk", style: { "--a": angles[i] + "deg" } }), knob);
    const sa = Math.sin((angles[i] * Math.PI) / 180);
    const b = h("button", { class: "ro-pos", type: "button", style: { "--a": angles[i] + "deg" }, "aria-label": p.label, data: { side: o.center ? "c" : sa > 0.3 ? "r" : sa < -0.3 ? "l" : "c" } },
      h("i", { class: "ro-jw" }), fit(h("b", { text: p.label }), 8));
    api.bind(b, { mode: "tap", sound: false, haptic: false, onFire: () => onPick(p.key, i) });
    el.append(b);
    return { key: p.key, b };
  });
  let shownAt = null;
  const nearest = (ang) => {
    let best = 0, bd = 1e9;
    angles.forEach((a, i) => { const d = Math.abs((((ang - a) % 360) + 540) % 360 - 180); if (d < bd) { bd = d; best = i; } });
    return best;
  };
  const at = (x, y) => { const r = knob.getBoundingClientRect(); const dx = x - (r.left + r.width / 2), dy = y - (r.top + r.height / 2); return { ang: (Math.atan2(dx, -dy) * 180 / Math.PI + 360) % 360, d: Math.hypot(dx, dy), r: r.width / 2 }; };
  let preview = null;
  api.bind(knob, {
    mode: "radial", minDist: 0, sound: false, haptic: false,
    onOpen: () => { preview = null; el.classList.add("is-turn"); },
    onMove: ({ x, y }) => {
      const q = at(x, y);
      if (q.d < q.r * 0.22) return;
      const i = nearest(q.ang);
      if (i !== preview) { preview = i; setStyle(knob, "transform", `rotate(${angles[i]}deg)`); api.sound("tick"); api.haptic("tick"); }
    },
    onChoose: (end) => {
      el.classList.remove("is-turn");
      let i = preview;
      if (i == null) { const q = at(end.x, end.y); if (q.d >= q.r * 0.22) i = nearest(q.ang); }
      if (i == null) { restore(); return; }
      onPick(pos[i].key, i);
    },
    onCancel: () => { el.classList.remove("is-turn"); restore(); },
  });
  const restore = () => { if (shownAt != null) setStyle(knob, "transform", `rotate(${angles[shownAt]}deg)`); };
  return {
    el, knob,
    // the knob points where the game says it is; a position asked for and not confirmed yet
    // only lights its jewel (a mode the game ignores must not look selected)
    set(cur, pend) {
      const i = pos.findIndex((p) => p.key === cur);
      setData(el, "unknown", i < 0 ? "1" : null);
      if (i >= 0) { shownAt = i; setStyle(knob, "transform", `rotate(${angles[i]}deg)`); }
      for (const it of items) { setData(it.b, "cur", it.key === cur ? "1" : null); setData(it.b, "pend", pend && it.key === pend && pend !== cur ? "1" : null); }
    },
  };
}

/** How long a control waits, after the game took the press, for its state to come round. */
export const SETTLE_MS = 1500;
/**
 * A commanded position (the gear lever, a selector): it waits for the ack AND for the state;
 * it gives up (onSettle(true): spring back) only when the press is refused, or when the press
 * went through and the state hasn't come round SETTLE_MS later. set(target), state(value).
 */
export function pendingSwitch(api, id, onSettle) {
  let pending = null, timer = 0, acked = false;
  const clear = () => { pending = null; acked = false; clearTimeout(timer); };
  api.onAck(id, (r) => {
    if (pending == null) return;
    if (!r.ok) { clear(); onSettle(true); return; }
    acked = true; clearTimeout(timer);
    timer = setTimeout(() => { if (pending != null) { clear(); onSettle(true); } }, SETTLE_MS);
  });
  return {
    get pending() { return pending; },
    set(target) { pending = target; acked = false; clearTimeout(timer); timer = setTimeout(() => { if (pending != null && !acked) { clear(); onSettle(true); } }, 5000); },
    state(v) { if (pending != null && v === pending) { clear(); onSettle(false); return true; } return false; },
  };
}

/** A readout window: a number and its unit; unknown is a dashed, hatched window. set(fmt, tone) */
export function readout(api, cls = "", label) {
  const { h, setText, setData } = api;
  const v = h("b", { class: "ro-v" }), u = h("span", { class: "ro-u" });
  const el = h("span", { class: "df-num " + cls }, label ? h("span", { class: "ro-lb", text: label }) : null, h("span", { class: "ro-w" }, v, u));
  return {
    el,
    set(x, tone) {
      x = x || { v: "—", unknown: true };
      setText(v, x.unknown ? "– –" : x.v); setText(u, x.unknown ? "" : x.u || "");
      setData(el, "unknown", x.unknown ? "1" : null); setData(el, "tone", x.unknown ? null : tone || null);
    },
  };
}

/** A slot meter: a lit column behind glass in a machined slot (or a tube in the enamel). */
export function meter(api, label, o = {}) {
  const { h, setStyle, setData, setText } = api;
  const bar = h("i", { class: "mt-bar" });
  const sc = h("span", { class: "mt-sc", "aria-hidden": "true" });
  for (let i = 1; i < 10; i++) sc.append(h("i", { class: i === 5 ? "mj" : "", style: { [o.h ? "left" : "bottom"]: i * 10 + "%" } }));
  if (o.mark != null) sc.append(h("i", { class: "mt-mark", style: { [o.h ? "left" : "bottom"]: o.mark * 100 + "%" } }));
  const flag = h("b", { class: "mt-flag" });
  const slot = h("span", { class: "mt-slot" }, bar, sc, flag);
  const n = readout(api, "mt-n");
  const lamp_ = o.lamp ? dot(api, "mt-dot") : null;
  const el = h("div", { class: "df-meter" + (o.h ? " is-h" : "") + (o.cls ? " " + o.cls : "") }, n.el, slot, h("span", { class: "mt-l" }, lamp_ && lamp_.el, fit(h("b", { text: label }), 8)));
  const sm = api.smooth(0, (v) => setStyle(bar, "transform", o.h ? `scaleX(${v.toFixed(4)})` : `scaleY(${v.toFixed(4)})`), { tau: 0.25 });
  return {
    el, lamp: lamp_,
    set(r, x, tone, fl) {
      setData(el, "unknown", api.isNum(r) || fl ? null : "1");
      setData(el, "tone", tone || null);
      setData(el, "flag", fl ? "1" : null); setText(flag, fl || "");
      sm.set(api.isNum(r) ? api.clamp(r) : 0);
      n.set(x, tone);
    },
  };
}

/** A rolling drum counter: every digit turns on its own drum. set(text) */
export function drum(api, cls = "") {
  const { h, setStyle } = api;
  const el = h("span", { class: "df-drum " + cls });
  let sig = "", cols = [];
  return {
    el,
    set(text) {
      text = String(text ?? "").replace(/[\u202f\u00a0\u2009 ]/g, "");
      const shape = text.replace(/\d/g, "0");
      if (shape !== sig) {
        sig = shape; el.textContent = ""; cols = [];
        for (const ch of text) {
          if (/\d/.test(ch)) {
            const strip = h("span", { class: "dr-s" }, ..."0123456789".split("").map((d) => h("i", { text: d })));
            el.append(h("span", { class: "dr-c" }, strip)); cols.push(strip);
          } else { el.append(h("span", { class: "dr-x", text: ch })); cols.push(null); }
        }
      }
      [...text].forEach((ch, i) => { if (cols[i]) setStyle(cols[i], "transform", `translateY(${-Number(ch) * 10}%)`); });
    },
  };
}

/**
 * A guard over a control: tap the guard to lift it (that presses nothing); it drops again after
 * a few seconds unless the control under it is in use. o: {label, ms, cls}
 */
export function guard(api, inner, o = {}) {
  const { h, setData } = api;
  const cover = h("span", { class: "gd-cover", role: "button", "aria-label": tx(api, "lift") }, h("i", { class: "gd-hinge" }), h("b", { text: tx(api, "lift") }));
  const el = h("div", { class: "df-guard " + (o.cls || "") }, h("div", { class: "gd-in" }, inner), cover);
  let timer = 0;
  const close = () => {
    if (inner.querySelector(".is-down") || inner.classList.contains("is-down")) { timer = setTimeout(close, 800); return; }
    setData(el, "open", null); api.sound("cover"); api.haptic("cover");
  };
  api.bind(cover, {
    mode: "tap", sound: false, haptic: false,
    onFire() {
      clearTimeout(timer);
      if (el.dataset.open) { close(); return; }
      setData(el, "open", "1"); api.sound("cover"); api.haptic("cover");
      timer = setTimeout(close, o.ms || 6000);
    },
  });
  return { el, close() { clearTimeout(timer); setData(el, "open", null); } };
}

/**
 * A pull handle (emergency): with its guard lifted, drag the handle down its slot to commit.
 * One commit per pull; letting go early springs it back.
 */
export function pullHandle(api, model, k, o = {}) {
  const a = model.actions[k];
  if (!a) return null;
  const { h, setStyle, setData } = api;
  const grip = h("span", { class: "ph-grip" }, h("b", { text: o.label || a.short || a.label }));
  const el = h("div", { class: "df-pull", role: "button", "aria-label": a.label, title: a.keys ? `${a.label} · ${a.keys}` : a.label },
    h("i", { class: "ph-slot" }), h("span", { class: "ph-hint", text: "▼ " + tx(api, "pull") }), grip);
  const g = {
    mode: "slide", dir: "down", dist: 64, sound: false, haptic: false,
    onProgress: (p) => { el.classList.add("is-drag"); setStyle(grip, "transform", `translateY(${(p * g.dist).toFixed(1)}px)`); },
    onFire: () => { api.sound("armed"); api.haptic("armed"); model.commit(k); setData(el, "pulled", "1"); },
    onDone: () => back(), onCancel: () => back(),
  };
  const back = () => { el.classList.remove("is-drag"); setTimeout(() => { setStyle(grip, "transform", "translateY(0px)"); setData(el, "pulled", null); }, 380); };
  el.addEventListener("pointerdown", () => { g.dist = Math.max(40, Math.min(130, el.clientHeight - grip.offsetHeight - 6)); }, true);
  api.bind(el, g);
  ackFx(api, el, a.id);
  return { el };
}
