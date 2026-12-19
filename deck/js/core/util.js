// Small DOM and math helpers shared by the core, the base views and every theme.
// Writes go through set* helpers that remember the last value, so a 10 Hz update that changes
// nothing touches nothing.

const SVGNS = "http://www.w3.org/2000/svg";

function apply(el, attrs) {
  if (!attrs) return el;
  for (const k in attrs) {
    const v = attrs[k];
    if (v == null || v === false) continue;
    if (k === "class") el.setAttribute("class", v);
    else if (k === "text") el.textContent = v;
    else if (k === "html") el.innerHTML = v;
    else if (k === "style" && typeof v === "object") { for (const p in v) { if (p.startsWith("--")) el.style.setProperty(p, v[p]); else el.style[p] = v[p]; } }
    else if (k === "data") for (const d in v) el.dataset[d] = v[d];
    else if (k.startsWith("on") && typeof v === "function") el.addEventListener(k.slice(2), v);
    else el.setAttribute(k, v === true ? "" : v);
  }
  return el;
}
function add(el, kids) {
  for (const k of kids.flat(Infinity)) {
    if (k == null || k === false) continue;
    el.append(k instanceof Node ? k : document.createTextNode(String(k)));
  }
  return el;
}
/** HTML element: h("div", {class: "x"}, child, "text") */
export const h = (tag, attrs, ...kids) => add(apply(document.createElement(tag), attrs), kids);
/** SVG element: s("circle", {r: 4}) */
export const s = (tag, attrs, ...kids) => add(apply(document.createElementNS(SVGNS, tag), attrs), kids);

export function setText(el, text) {
  text = text == null ? "" : String(text);
  if (el.__t !== text) { el.__t = text; el.textContent = text; }
}
export function setAttr(el, name, value) {
  const key = "__a_" + name;
  if (el[key] === value) return;
  el[key] = value;
  if (value == null || value === false) el.removeAttribute(name);
  else el.setAttribute(name, value === true ? "" : value);
}
export function setData(el, name, value) { setAttr(el, "data-" + name, value == null ? null : String(value)); }
export function setStyle(el, prop, value) {
  const key = "__s_" + prop;
  if (el[key] === value) return;
  el[key] = value;
  if (prop.startsWith("--")) el.style.setProperty(prop, value);
  else el.style[prop] = value;
}
export function toggle(el, cls, on) { if (el.classList.contains(cls) !== !!on) el.classList.toggle(cls, !!on); }

export const clamp = (v, lo = 0, hi = 1) => (v < lo ? lo : v > hi ? hi : v);
export const lerp = (a, b, t) => a + (b - a) * t;
export const isNum = (v) => typeof v === "number" && Number.isFinite(v);

// The system's setting or the deck's own (Settings → Reduce motion, html.reduce-motion).
export const reducedMotion = () => document.documentElement.classList.contains("reduce-motion") || matchMedia("(prefers-reduced-motion: reduce)").matches;
/** Calm alerts (Settings): nothing may flash, pulse or strobe; steady colors only. */
export const calm = () => document.documentElement.classList.contains("calm-alerts");

// One animation loop for every eased value on the page.
const movers = new Set();
let looping = false, last = 0;
function frame(t) {
  const dt = Math.min(0.1, (t - (last || t)) / 1000);
  last = t;
  for (const m of movers) m.step(dt);
  if (movers.size) requestAnimationFrame(frame);
  else { looping = false; last = 0; }
}
/**
 * A value that eases toward its target and calls apply(v) each frame until it settles.
 * tau is the time constant in seconds (smaller is snappier). wrap makes it take the short way
 * round a circle of that size (headings). Reduced motion jumps straight to the target.
 */
export function smooth(initial, applyFn, { tau = 0.18, eps = 0.0005, wrap = 0 } = {}) {
  let v = initial, target = initial;
  const m = {
    step(dt) {
      let d = target - v;
      if (wrap) d = ((d % wrap) + wrap * 1.5) % wrap - wrap / 2;
      if (Math.abs(d) < eps) { v = target; movers.delete(m); }
      else v += d * (1 - Math.exp(-dt / tau));
      if (wrap) v = ((v % wrap) + wrap) % wrap;
      applyFn(v);
    },
  };
  applyFn(v);
  return {
    set(to, jump = false) {
      if (!isNum(to)) return;
      target = to;
      if (jump || reducedMotion() || document.hidden) { v = to; movers.delete(m); applyFn(v); return; }
      movers.add(m);
      if (!looping) { looping = true; requestAnimationFrame(frame); }
    },
    get value() { return v; },
    stop() { movers.delete(m); },
  };
}

/** Polar point on a circle; angle in degrees, 0 = up, clockwise. */
export function polar(cx, cy, r, deg) {
  const a = (deg - 90) * Math.PI / 180;
  return [cx + r * Math.cos(a), cy + r * Math.sin(a)];
}
/** SVG path for an arc from a0 to a1 degrees (0 = up, clockwise). */
export function arcPath(cx, cy, r, a0, a1) {
  if (a1 - a0 >= 359.99) a1 = a0 + 359.99;
  const [x0, y0] = polar(cx, cy, r, a0), [x1, y1] = polar(cx, cy, r, a1);
  return `M${x0.toFixed(2)} ${y0.toFixed(2)}A${r} ${r} 0 ${a1 - a0 > 180 ? 1 : 0} 1 ${x1.toFixed(2)} ${y1.toFixed(2)}`;
}

/** A tiny event emitter. */
export function emitter() {
  const map = new Map();
  return {
    on(ev, fn) { if (!map.has(ev)) map.set(ev, new Set()); map.get(ev).add(fn); return () => map.get(ev)?.delete(fn); },
    emit(ev, ...a) { for (const fn of map.get(ev) || []) { try { fn(...a); } catch (e) { console.error(e); } } },
  };
}

/** Per-device storage (localStorage, prefixed, JSON). */
export const kv = {
  /** A preview (a theme card's live mini deck) reads but never writes. */
  readonly: false,
  get(k, d = null) { try { const v = localStorage.getItem("spoolup." + k); return v == null ? d : JSON.parse(v); } catch { return d; } },
  set(k, v) { if (kv.readonly) return; try { localStorage.setItem("spoolup." + k, JSON.stringify(v)); } catch { /* private mode: this visit only */ } },
  del(k) { if (kv.readonly) return; try { localStorage.removeItem("spoolup." + k); } catch { /* nothing kept */ } },
};

/** Where data/*.json is served from: "data/" next to the deck, or <html data-data="...">. */
export const DATA = document.documentElement.dataset.data || "data/";
export async function fetchJSON(url) {
  try { const r = await fetch(url, { cache: "no-cache" }); return r.ok ? await r.json() : null; } catch { return null; }
}
