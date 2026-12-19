// Ironclad building blocks: panels, seven-segment windows, lamps, and the physical controls
// (bat-handle toggles, rockers, illuminated pushbuttons, guard covers, rotary selectors, dials,
// edgewise meters, LED ladders, drum counters). Every update writes only what changed.

// Legends Ironclad adds to the deck's own strings, in the deck's four languages.
const LEX = {
  en: { mc: "Master caution", mw: "Master warning", more: "More", lift: "Lift", engage: "Engage", spool: "Spool", cancel: "Cancel", slide: "Slide", transit: "Transit", nose: "Nose", left: "Left", right: "Right", drag: "Drag", noData: "No data", raise: "Raise", fire: "Fire", cycle: "Cycle", hit: "Hit", fault: "Fault", missile: "Missile", flagOff: "Off", maxG: "Max", gen: "Shield gen", master: "Master", levels: "Levels not reported", navFirst: "NAV first", ready: "Ready", travel: "In QT", cool: "Cool", stations: "Stations", lampTest: "Lamp test", refused: "Refused", dist: "Dist", eta: "ETA", qt: "QT fuel", safe: "Safe", cold: "Cold", air: "Air", noAir: "No air", rad: "Rad", aUEC: "aUEC", ack: "Press to silence", downed: "Downed" },
  es: { mc: "Precaución general", mw: "Alarma general", more: "Más", lift: "Alzar", engage: "Activar", spool: "Cargar", cancel: "Cancelar", slide: "Deslizar", transit: "Tránsito", nose: "Morro", left: "Izq.", right: "Der.", drag: "Arrastrar", noData: "Sin datos", raise: "Subir", fire: "Disparo", cycle: "Ciclar", hit: "Impacto", fault: "Fallo", missile: "Misil", flagOff: "Off", maxG: "Máx", gen: "Gen. escudo", master: "General", levels: "Niveles no informados", navFirst: "NAV antes", ready: "Listo", travel: "En QT", cool: "Enfriar", stations: "Estaciones", lampTest: "Prueba", refused: "Rechazado", dist: "Dist", eta: "Llegada", qt: "Comb. QT", safe: "Seguro", cold: "Frío", air: "Aire", noAir: "Sin aire", rad: "Rad", aUEC: "aUEC", ack: "Pulsa para silenciar", downed: "Abatido" },
  fr: { mc: "Alerte générale", mw: "Alarme générale", more: "Plus", lift: "Lever", engage: "Engager", spool: "Charger", cancel: "Annuler", slide: "Glisser", transit: "Transit", nose: "Nez", left: "Gauche", right: "Droite", drag: "Tirer", noData: "Sans données", raise: "Renforcer", fire: "Tir", cycle: "Cycler", hit: "Impact", fault: "Panne", missile: "Missile", flagOff: "Off", maxG: "Max", gen: "Gén. bouclier", master: "Général", levels: "Niveaux non transmis", navFirst: "NAV d'abord", ready: "Prêt", travel: "En QT", cool: "Refroid.", stations: "Postes", lampTest: "Test", refused: "Refusé", dist: "Dist", eta: "Arrivée", qt: "Carb. QT", safe: "Sûreté", cold: "Froid", air: "Air", noAir: "Sans air", rad: "Rad", aUEC: "aUEC", ack: "Appuyer pour couper", downed: "À terre" },
  de: { mc: "Hauptvorsicht", mw: "Hauptwarnung", more: "Mehr", lift: "Heben", engage: "Starten", spool: "Laden", cancel: "Abbruch", slide: "Schieben", transit: "Fährt", nose: "Bug", left: "Links", right: "Rechts", drag: "Ziehen", noData: "Keine Daten", raise: "Stärken", fire: "Feuer", cycle: "Weiter", hit: "Treffer", fault: "Defekt", missile: "Rakete", flagOff: "Aus", maxG: "Max", gen: "Schildgen.", master: "Haupt", levels: "Stufen nicht gemeldet", navFirst: "Erst NAV", ready: "Bereit", travel: "Im QT", cool: "Kühlt", stations: "Stationen", lampTest: "Test", refused: "Abgelehnt", dist: "Dist", eta: "Ankunft", qt: "QT-Treibst.", safe: "Gesichert", cold: "Kalt", air: "Luft", noAir: "Keine Luft", rad: "Strahl.", aUEC: "aUEC", ack: "Drücken zum Quittieren", downed: "Kampfunfähig" },
};
export const tx = (api, k) => (LEX[api.lang()] || LEX.en)[k] ?? LEX.en[k] ?? k;

/** A panel plate: engraved title, an optional LCD tag at the right, a body. */
export function panel(api, model, cls = "") {
  const { h, setText, setData } = api;
  const tag = h("span", { class: "ic-tag" });
  const body = h("div", { class: "ic-body" });
  const el = h("section", { class: `ic-panel ic-${model.kind} ${cls}`, data: { kind: model.kind, size: model.size } },
    h("header", { class: "ic-ph" }, h("h2", { text: model.title }), tag), body);
  if (model.spec.compact) el.classList.add("is-compact");
  return { el, body, tag(text, tone) { setText(tag, text || ""); setData(tag, "tone", text ? tone || "w" : null); } };
}

/** An engraved sub-group outline with a legend breaking its top line. */
export function box(api, legend, cls = "", ...kids) {
  return api.h("div", { class: "ic-box " + cls }, legend ? api.h("span", { class: "ic-boxl", text: legend }) : null, ...kids);
}

// ---- seven-segment windows ----
// DSEG7 draws digits, "-", "." and ":"; locale separators become a thin gap or a decimal point.
export function segText(v) {
  return String(v ?? "").replace(/—/g, "--").replace(/−/g, "-").replace(/\+/g, "")
    .replace(/[,.\u202f\u00a0 '](?=\d{3}(?:\D|$))/g, "\u2009").replace(/,/g, ".");
}
const ghostOf = (s, n) => { const cells = (s.match(/[0-9-]/g) || []).length; return "8".repeat(Math.max(0, n - cells)) + s.replace(/[0-9-]/g, "8"); };

/** A seven-segment readout behind glass, with the unlit segments faintly visible. */
export function seg(api, n = 3, cls = "") {
  const { h, setText, setData } = api;
  const ghost = h("i", { class: "sg-g", "aria-hidden": "true" }), val = h("b", { class: "sg-v" }), u = h("span", { class: "sg-u" });
  const el = h("span", { class: "ic-seg " + cls }, h("span", { class: "sg-w" }, ghost, val), u);
  return {
    el,
    update(x, tone) {
      const s = segText(x.v);
      setText(val, s); setText(ghost, ghostOf(s, n)); setText(u, x.u || "");
      setData(el, "unknown", x.unknown ? "1" : null); setData(el, "tone", tone || null);
    },
  };
}

/** A jewel lamp. set(state, flash): on | off | caution | danger | white | assumed | assumed-off | unknown. */
export function lamp(api, cls = "") {
  const el = api.h("i", { class: "ic-lamp " + cls, "aria-hidden": "true" });
  return { el, set(s, flash) { api.setData(el, "s", s || "off"); api.setData(el, "flash", flash ? "1" : null); } };
}

/** An LCD text strip (dot-matrix look). */
export function lcd(api, cls = "") {
  const { h, setText, setData } = api;
  const t = h("span", { class: "lc-t" });
  const el = h("span", { class: "ic-lcd " + cls }, t);
  return { el, set(text, tone) { setText(t, text || ""); setData(el, "tone", tone || null); } };
}

// ---- press feedback shared by every control ----
function ackFx(api, el, id) {
  api.onAck(id, (r) => {
    api.setData(el, "ack", r.ok ? "ok" : "err");
    api.setData(el, "err", r.ok ? null : api.t("err." + (r.err || "unknown")));
    clearTimeout(el.__ack);
    el.__ack = setTimeout(() => { api.setData(el, "ack", null); api.setData(el, "err", null); }, r.ok ? 380 : 2600);
  });
}

// The flick gesture has no tap of its own; a short, still touch that ends with a real pointerup
// (not a cancel) is read as a tap. The window sees pointerup/cancel before the control does.
const lastEnd = { type: "", id: -1 };
addEventListener("pointerup", (e) => { lastEnd.type = "up"; lastEnd.id = e.pointerId; }, true);
addEventListener("pointercancel", (e) => { lastEnd.type = "cancel"; lastEnd.id = e.pointerId; }, true);
function flickOrTap(api, el, opts) {
  let id = null, x0 = 0, y0 = 0, t0 = 0, moved = 0;
  el.addEventListener("pointerdown", (e) => { id = e.pointerId; x0 = e.clientX; y0 = e.clientY; t0 = performance.now(); moved = 0; opts.onStart && opts.onStart(); });
  el.addEventListener("pointermove", (e) => { if (e.pointerId === id) moved = Math.max(moved, Math.hypot(e.clientX - x0, e.clientY - y0)); });
  const o = {
    mode: "flick", axis: opts.axis || "y", dist: opts.dist || 26, dir: -1,
    onProgress: (p) => opts.onDrag(p),
    onFire: () => { opts.onDrag(null); opts.onFire(); },
    onCancel: () => {
      opts.onDrag(null);
      if (opts.tap !== false && lastEnd.type === "up" && lastEnd.id === id && performance.now() - t0 < 550 && moved < 14) opts.onFire();
    },
  };
  api.bind(el, o);
  return o; // o.dir / o.dist may be changed later: the gesture reads them on every move
}

/**
 * The state of a two-position switch with a commanded position: after a throw the handle
 * shows where it was thrown until the game agrees, the press is refused or ~2 s pass; then it
 * shows the game's real position again (the spring-back).
 */
function switchState(api, model, k, el, draw) {
  let real = { on: null }, pending = null, timer = 0, over = null;
  const pos = () => (pending != null ? (pending ? "up" : "down") : real.on == null ? "mid" : real.on ? "up" : "down");
  const lampOf = () => (pending != null || real.trans ? "caution" : real.on == null ? "unknown" : real.assumed ? (real.on ? "assumed" : "assumed-off") : over || (real.on ? "on" : "off"));
  const redraw = () => draw(pos(), lampOf(), real);
  const spring = () => { el.classList.remove("is-spring"); void el.offsetWidth; el.classList.add("is-spring"); };
  api.onAck(model.actions[k].id, (r) => { if (!r.ok && pending != null) { pending = null; clearTimeout(timer); spring(); redraw(); } });
  ackFx(api, el, model.actions[k].id);
  return {
    pos,
    throwTo(target) {
      pending = target; clearTimeout(timer);
      timer = setTimeout(() => { if (pending != null) { pending = null; spring(); redraw(); } }, 2200);
      redraw();
    },
    update(st, lampOver) {
      real = st || { on: null }; over = lampOver || null;
      if (pending != null && real.on === pending && !real.trans) { pending = null; clearTimeout(timer); }
      redraw();
    },
  };
}

/**
 * A bat-handle toggle switch. Flick it up or down (or tap: it throws to the other side). The
 * handle shows the game's position; the lamp: green on, amber moving, hollow ring assumed,
 * hatched unknown. o: {label, on, off, cls, sound}
 */
export function toggle(api, model, k, o = {}) {
  const a = model.actions[k];
  if (!a) return null;
  const { h, setData, setStyle } = api;
  const well = h("span", { class: "tg-well" }, h("i", { class: "tg-ring" }), h("i", { class: "tg-sh" }), h("i", { class: "tg-bat" }), h("i", { class: "tg-nut" }), h("i", { class: "tg-tip" }));
  const lp = lamp(api, "tg-lamp");
  const el = h("div", { class: "ic-tgl " + (o.cls || ""), role: "switch", "aria-label": o.label || a.label, title: a.keys ? `${a.label} · ${a.keys}` : a.label },
    h("b", { class: "tg-lbl", text: o.label || a.short }),
    h("span", { class: "tg-pos tg-u", text: o.on || api.t("on") }), well, lp.el,
    h("span", { class: "tg-pos tg-d", text: o.off || api.t("off") }));
  const S = { up: 1, down: -1, mid: 0.08 };
  let gest = null;
  const sw = switchState(api, model, k, el, (pos, ls) => {
    setData(el, "pos", pos); setStyle(well, "--s", String(S[pos]));
    setAttr(api, el, pos);
    lp.set(ls, ls === "caution");
    if (gest) gest.dir = pos === "up" ? 1 : -1;
  });
  gest = flickOrTap(api, el, {
    onDrag(p) {
      if (p == null) { el.classList.remove("is-drag"); setStyle(well, "--s", String(S[sw.pos()])); return; }
      el.classList.add("is-drag");
      const s0 = S[sw.pos()], s1 = sw.pos() === "up" ? -1 : 1;
      setStyle(well, "--s", (s0 + (s1 - s0) * Math.min(1, p) * 0.55).toFixed(3));
    },
    onFire() {
      const target = sw.pos() !== "up";
      sw.throwTo(target);
      api.sound(o.sound || "throw"); api.haptic("toggle");
      model.press(k);
    },
  });
  return { el, update: (st, lampOver) => sw.update(st, lampOver) };
}
const setAttr = (api, el, pos) => api.setAttr(el, "aria-checked", pos === "mid" ? "mixed" : String(pos === "up"));

/** A rocker switch (power): tap rocks it over. Same honesty rules as the toggle. o: {label, cls, big} */
export function rocker(api, model, k, o = {}) {
  const a = model.actions[k];
  if (!a) return null;
  const { h, setData } = api;
  const lp = lamp(api, "rk-lamp");
  const el = h("button", { class: "ic-rk " + (o.cls || ""), type: "button", role: "switch", "aria-label": o.label || a.label },
    h("span", { class: "rk-bez" }, h("span", { class: "rk-sw" }, h("i", { class: "rk-a", text: "I" }), h("i", { class: "rk-b", text: "O" }))),
    h("span", { class: "rk-foot" }, lp.el, h("b", { class: "rk-lbl", text: o.label || a.short })));
  const sw = switchState(api, model, k, el, (pos, ls) => { setData(el, "pos", pos); setAttr(api, el, pos); lp.set(ls, ls === "caution"); });
  api.bind(el, { mode: "tap", onFire() { sw.throwTo(sw.pos() !== "up"); api.sound("rocker"); api.haptic("toggle"); model.press(k); } });
  return { el, update: (st) => sw.update(st) };
}

/**
 * An illuminated square pushbutton: legend above, indicator window below.
 * o: {label, ind, cls, arm: ms, hold, onFire, icon}
 * update(st, word, tone): st lights the indicator from the action's state; word/tone override.
 */
export function push(api, model, k, o = {}) {
  const a = model.actions[k];
  if (!a) return null;
  const { h, setText, setData, setStyle } = api;
  const ind = h("span", { class: "pb-ind" });
  const fill = h("i", { class: "pb-fill" });
  const el = h("button", { class: "ic-pb " + (o.cls || ""), type: "button", "aria-label": o.label || a.label, title: a.keys ? `${a.label} · ${a.keys}` : a.label },
    h("span", { class: "pb-cap" }, o.icon ? api.icon(o.icon === true ? a.icon : o.icon, "pb-ico") : null, h("b", { class: "pb-lgd", text: o.label || a.short }), ind), fill);
  setData(el, "tone", a.tone !== "neutral" ? a.tone : null);
  const fire = () => (o.onFire ? o.onFire() : model.press(k));
  const arm = o.arm || (a.guard ? a.guard.ms : 0);
  if (arm) {
    el.classList.add("is-arm");
    api.bind(el, {
      mode: "arm", ms: arm,
      onArmStart: () => { api.haptic("arm"); api.sound("arm"); },
      onProgress: (p) => setStyle(fill, "transform", `scaleY(${p.toFixed(3)})`),
      onFire: () => { api.haptic("armed"); api.sound("armed"); fire(); },
      onDone: () => setTimeout(() => setStyle(fill, "transform", "scaleY(0)"), 260),
    });
  } else if (o.hold || a.mode === "hold") {
    let rel = null;
    el.classList.add("is-hold");
    api.bind(el, { mode: "hold", onDown: () => { rel = model.hold(k); }, onUp: () => { if (rel) rel(); rel = null; } });
  } else api.bind(el, { mode: "tap", onFire: fire });
  ackFx(api, el, a.id);
  return {
    el,
    update(st, word, tone) {
      st = st || {};
      const known = st.on != null;
      setData(el, "on", known ? String(st.on) : null);
      setData(el, "trans", st.trans ? "1" : null);
      setData(el, "assumed", st.assumed && known ? "1" : null);
      setData(el, "unknown", !known && st.known === false && !st.stateless ? "1" : null);
      setData(el, "itone", tone || null);
      setText(ind, word != null ? word : known ? api.t(st.on ? "on" : "off") : "");
    },
  };
}

/**
 * A red hinged guard cover over a control. Tap the cover to lift it (that presses nothing);
 * it drops again after `ms` unless the control under it is being held. o: {stripes, ms}
 */
export function guard(api, inner, o = {}) {
  const { h, setData } = api;
  const cover = h("span", { class: "gd-cover", role: "button", "aria-label": tx(api, "lift") }, h("i", { class: "gd-hinge" }), h("b", { text: tx(api, "lift") }));
  const el = h("div", { class: "ic-guard" + (o.stripes ? " is-stripes" : "") + (o.cls ? " " + o.cls : "") }, h("div", { class: "gd-in" }, inner), cover);
  let timer = 0;
  const close = () => {
    if (inner.classList.contains("is-down")) { timer = setTimeout(close, 800); return; }
    setData(el, "open", null); api.sound("cover"); api.haptic("cover");
  };
  api.bind(cover, {
    mode: "tap",
    onFire() {
      clearTimeout(timer);
      if (el.dataset.open) { close(); return; }
      setData(el, "open", "1"); api.sound("cover"); api.haptic("cover");
      timer = setTimeout(close, o.ms || 5000);
    },
  });
  return o.label ? h("div", { class: "ic-guarded" }, h("b", { class: "gd-lbl", text: o.label }), el) : el;
}

/**
 * A rotary selector: a knurled knob with a pointer and engraved positions around it; tapping a
 * position presses that position's action (once). set(cur, pendingKey, lampState)
 * pos: [{key, label}], angles: degrees for each (0 = up).
 */
export function rotary(api, pos, angles, onPick, cls = "") {
  const { h, setData, setStyle } = api;
  const knob = h("span", { class: "ro-knob" }, h("i", { class: "ro-ptr" }));
  const el = h("div", { class: "ic-rot " + cls }, h("span", { class: "ro-skirt" }), knob);
  const items = pos.map((p, i) => {
    el.insertBefore(h("i", { class: "ro-tk", style: { "--a": angles[i] + "deg" } }), knob);
    const b = h("button", { class: "ro-pos", type: "button", style: { "--a": angles[i] + "deg", "--sx": Math.abs(Math.sin((angles[i] * Math.PI) / 180)).toFixed(3) }, "aria-label": p.label }, h("b", { text: p.label }));
    api.bind(b, { mode: "tap", onFire: () => onPick(p.key, i) });
    el.append(b);
    return { key: p.key, b };
  });
  return {
    el,
    set(cur, pend) {
      const i = pos.findIndex((p) => p.key === (pend || cur));
      setData(el, "unknown", i < 0 ? "1" : null);
      if (i >= 0) setStyle(knob, "transform", `rotate(${angles[i]}deg)`);
      for (const it of items) { setData(it.b, "cur", it.key === cur ? "1" : null); setData(it.b, "pend", pend && it.key === pend && pend !== cur ? "1" : null); }
    },
  };
}

// ---- instruments ----
/**
 * A round analog dial with a needle (and an optional tell-tale needle). o:
 * {a0, a1, ticks: [values], major: (v) => bool, label: (v) => text|null, map: (v) => 0..1,
 *  bands: [[from, to, cls]], cap, unit, digits, n}
 * set(v), tell(v), flag(text | null)
 */
export function dial(api, o) {
  const { h, s, setText, setData, setAttr } = api;
  const a0 = o.a0 ?? -135, a1 = o.a1 ?? 135, C = 100;
  const ang = (r) => a0 + (a1 - a0) * r;
  const scale = s("g", { class: "dl-scale" });
  const draw = () => {
    scale.textContent = "";
    for (const [f, t, cls] of (typeof o.bands === "function" ? o.bands() : o.bands || [])) scale.append(s("path", { d: api.arcPath(C, C, 86, ang(o.map(f)), ang(o.map(t))), class: "dl-band " + cls }));
    for (const v of o.ticks()) {
      const r = o.map(v), maj = o.major(v), a = ang(r);
      const [x0, y0] = api.polar(C, C, 92, a), [x1, y1] = api.polar(C, C, maj ? 79 : 84, a);
      scale.append(s("line", { x1: x0.toFixed(1), y1: y0.toFixed(1), x2: x1.toFixed(1), y2: y1.toFixed(1), class: maj ? "dl-mj" : "dl-mn" }));
      const lb = maj && o.label(v);
      if (lb != null) { const [x, y] = api.polar(C, C, 64, a); scale.append(s("text", { x: x.toFixed(1), y: (y + 1).toFixed(1), class: "dl-lb", text: lb })); }
    }
  };
  draw();
  const needle = s("g", { class: "dl-ndl" }, s("path", { d: "M100 22 L103.2 98 L100 112 L96.8 98 Z" }), s("path", { class: "dl-ndl-t", d: "M100 22 L101.4 52 L98.6 52 Z" }));
  const tell = o.tell ? s("g", { class: "dl-tell" }, s("path", { d: "M100 16 L102 34 L98 34 Z" }), s("path", { d: "M100 34 L100 96", class: "dl-tell-l" })) : null;
  const svg = s("svg", { class: "dl-svg", viewBox: "0 0 200 200", "aria-hidden": "true" },
    s("circle", { cx: C, cy: C, r: 97, class: "dl-face" }), scale,
    s("text", { x: C, y: 70, class: "dl-cap", text: o.cap || "" }), s("text", { x: C, y: 84, class: "dl-unit", text: o.unit || "" }),
    tell, needle, s("circle", { cx: C, cy: C, r: 9, class: "dl-hub" }), s("circle", { cx: C, cy: C, r: 3, class: "dl-hub2" }));
  const flag = h("span", { class: "dl-flag" });
  const digits = o.digits === false ? null : seg(api, o.n || 4, "dl-seg");
  const el = h("div", { class: "ic-dial " + (o.cls || "") }, h("span", { class: "dl-bez" }), svg, digits && digits.el, flag, h("i", { class: "dl-glass" }));
  const rot = (g) => (v) => setAttr(g, "transform", `rotate(${ang(v).toFixed(2)} 100 100)`);
  const sm = api.smooth(0, rot(needle), { tau: o.tau || 0.16 });
  const sm2 = tell ? api.smooth(0, rot(tell), { tau: 0.3 }) : null;
  return {
    el, digits,
    set(v, jump) { if (api.isNum(v)) sm.set(o.free ? o.map(v) : api.clamp(o.map(v), -0.02, 1.02), jump); },
    tell(v, jump) { if (sm2 && api.isNum(v)) sm2.set(o.free ? o.map(v) : api.clamp(o.map(v), 0, 1.02), jump); },
    flag(text, kind) { setText(flag, text || ""); setData(el, "flag", text ? kind || "off" : null); },
    rescale() { draw(); },
  };
}

/** A vertical edgewise meter: colored bands, a moving pointer, a legend and a % window. */
export function edge(api, label, bands, withLamp) {
  const { h, setStyle, setData } = api;
  const ptr = h("i", { class: "em-ptr" });
  const scale = h("span", { class: "em-sc" });
  for (const [f, t, c] of bands) scale.append(h("i", { class: "em-band", data: { c }, style: { bottom: f * 100 + "%", height: (t - f) * 100 + "%" } }));
  for (let i = 0; i <= 10; i++) scale.append(h("i", { class: "em-tk" + (i % 5 ? "" : " mj"), style: { bottom: i * 10 + "%" } }));
  const win = h("span", { class: "em-win" }, scale, ptr, h("b", { class: "em-flag" }));
  const n = seg(api, 3, "em-seg");
  const lp = lamp(api, "em-lamp");
  const el = h("div", { class: "ic-edge" }, win, n.el, h("span", { class: "em-lbl" }, withLamp ? lp.el : null, h("b", { text: label })));
  const sm = api.smooth(0, (v) => setStyle(ptr, "transform", `translateY(${(-v * 100).toFixed(2)}%)`), { tau: 0.25 });
  return {
    el, n, lamp: lp,
    set(r, x, tone, flag) {
      setData(el, "unknown", api.isNum(r) || flag ? null : "1");
      setData(el, "flag", flag || null); api.setText(win.lastChild, flag || "");
      sm.set(api.isNum(r) ? api.clamp(r) : 0);
      n.update(x, tone); setData(el, "tone", tone || null);
    },
  };
}

/** An LED bar ladder of n segments. set(ratio | null, tone) */
export function ladder(api, n = 10, cls = "") {
  const { h, setData } = api;
  const cells = [];
  const el = h("span", { class: "ic-lad " + cls });
  for (let i = 0; i < n; i++) { const c = h("i"); cells.push(c); el.append(c); }
  return {
    el,
    set(r, tone) {
      setData(el, "unknown", api.isNum(r) ? null : "1");
      setData(el, "tone", tone || null);
      const lit = api.isNum(r) ? Math.round(api.clamp(r) * n) : 0;
      cells.forEach((c, i) => setData(c, "on", i < lit ? "1" : null));
    },
    flash() { el.classList.remove("is-drop"); void el.offsetWidth; el.classList.add("is-drop"); },
  };
}

/** A mechanical drum counter: each digit rolls on its own drum. set(text) */
export function drum(api, cls = "") {
  const { h, setStyle } = api;
  const el = h("span", { class: "ic-drum " + cls });
  let sig = "", cols = [];
  return {
    el,
    set(text) {
      text = segText(text).replace(/\u2009/g, "");
      const shape = text.replace(/\d/g, "0");
      if (shape !== sig) {
        sig = shape; el.textContent = ""; cols = [];
        for (const ch of text) {
          if (/\d/.test(ch)) {
            const strip = h("span", { class: "dr-strip" }, ..."0123456789".split("").map((d) => h("i", { text: d })));
            el.append(h("span", { class: "dr-cell" }, strip)); cols.push(strip);
          } else { el.append(h("span", { class: "dr-sep", text: ch === "-" ? "–" : ch })); cols.push(null); }
        }
      }
      [...text].forEach((ch, i) => { if (cols[i]) setStyle(cols[i], "transform", `translateY(${-Number(ch) * 10}%)`); });
    },
  };
}

/** The tone of a 0..1 resource: danger under lo, caution under mid. */
export const levelTone = (r, lo = 0.25, mid = 0.5) => (r == null ? null : r < lo ? "danger" : r < mid ? "caution" : null);
