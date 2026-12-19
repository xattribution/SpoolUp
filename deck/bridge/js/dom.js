// Small DOM helpers: build elements, write only on change (so live updates never restart
// animations or move the caret), and the Bridge's line icons.

const SVG = "http://www.w3.org/2000/svg";

/** h("div", {class, text, on: {click}}, ...kids) */
export function h(tag, attrs = {}, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if (k === "text") el.textContent = v;
    else if (k === "on") for (const [ev, fn] of Object.entries(v)) el.addEventListener(ev, fn);
    else if (k === "dataset") Object.assign(el.dataset, v);
    else el.setAttribute(k, v === true ? "" : v);
  }
  for (const k of kids.flat()) if (k != null && k !== false) el.append(k);
  return el;
}

export function s(tag, attrs = {}, ...kids) {
  const el = document.createElementNS(SVG, tag);
  for (const [k, v] of Object.entries(attrs || {})) if (v != null) el.setAttribute(k, v);
  for (const k of kids.flat()) if (k) el.append(k);
  return el;
}

export function setText(el, v) { v = v == null ? "" : String(v); if (el.textContent !== v) el.textContent = v; }
export function setAttr(el, k, v) {
  if (v == null || v === false) { if (el.hasAttribute(k)) el.removeAttribute(k); return; }
  v = v === true ? "" : String(v);
  if (el.getAttribute(k) !== v) el.setAttribute(k, v);
}
export function setData(el, k, v) { if (v == null) { if (k in el.dataset) delete el.dataset[k]; } else if (el.dataset[k] !== String(v)) el.dataset[k] = v; }
export function show(el, on) { if (el.hidden === !!on) el.hidden = !on; }

/**
 * Keyed list update: keeps an element per key, creates missing ones with make(item), updates
 * all with update(el, item), removes the rest, and keeps the order. Returns the new keys.
 */
export function syncList(parent, items, key, make, update) {
  const old = new Map();
  for (const el of [...parent.children]) if (el.dataset.key != null) old.set(el.dataset.key, el);
  let prev = null;
  const added = [];
  for (const item of items) {
    const k = String(key(item));
    let el = old.get(k);
    if (el) old.delete(k);
    else { el = make(item); el.dataset.key = k; added.push(el); }
    update(el, item);
    const want = prev ? prev.nextElementSibling : parent.firstElementChild;
    if (want !== el) parent.insertBefore(el, want);
    prev = el;
  }
  for (const el of old.values()) el.remove();
  return added;
}

// Line icons on a 24 grid, stroked with currentColor.
const P = {
  tablet: '<rect x="4" y="2.5" width="16" height="19" rx="2.5"/><path d="M10.5 18.5h3"/>',
  phone: '<rect x="6.5" y="2.5" width="11" height="19" rx="2.5"/><path d="M11 18.5h2"/>',
  streamdeck: '<rect x="2.5" y="5" width="19" height="14" rx="2.5"/><rect x="6" y="8.5" width="3" height="3" rx=".6"/><rect x="10.5" y="8.5" width="3" height="3" rx=".6"/><rect x="15" y="8.5" width="3" height="3" rx=".6"/><rect x="6" y="13" width="3" height="3" rx=".6"/><rect x="10.5" y="13" width="3" height="3" rx=".6"/><rect x="15" y="13" width="3" height="3" rx=".6"/>',
  plugin: '<path d="M9 3.5h6v3a2 2 0 1 0 4 0h.5a1.5 1.5 0 0 1 1.5 1.5v4h-3a2 2 0 1 0 0 4h3v3.5a1.5 1.5 0 0 1-1.5 1.5H15v-3a2 2 0 1 0-4 0v3H4.5A1.5 1.5 0 0 1 3 19.5V8a1.5 1.5 0 0 1 1.5-1.5H9z"/>',
  monitor: '<rect x="2.5" y="4" width="19" height="13" rx="2"/><path d="M9 21h6M12 17v4"/>',
  devices: '<rect x="2.5" y="4.5" width="12" height="15" rx="2"/><rect x="15.5" y="8.5" width="6" height="11" rx="1.5"/><path d="M7.5 16.5h2"/>',
  game: '<circle cx="12" cy="12" r="6.5"/><path d="M3.2 15.8c-1.4-2.4 2.6-6 8.9-8.2 6.3-2.2 11.4-1.9 11.9.8"/><path d="M20.8 8.4c1.3 2.4-2.7 5.9-8.9 8.1-4.9 1.7-9.1 1.9-10.9.8" opacity=".55"/>',
  check: '<path d="M5 12.5l4.5 4.5L19 7.5"/>',
  alert: '<path d="M12 3.5 22 20.5H2z"/><path d="M12 10v4.5M12 17.3v.2"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.6v.2"/>',
  x: '<path d="M6 6l12 12M18 6 6 18"/>',
  pencil: '<path d="M4 20l1-4.5L15.5 5a2 2 0 0 1 2.8 0l.7.7a2 2 0 0 1 0 2.8L8.5 19z"/><path d="M13.5 7l3.5 3.5"/>',
  trash: '<path d="M4 6.5h16M9.5 6.5V4h5v2.5M6.5 6.5l1 13.5h9l1-13.5"/>',
  refresh: '<path d="M20 11a8 8 0 1 0-2.3 5.7"/><path d="M20 4.5V11h-6.5"/>',
  copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5.5A1.5 1.5 0 0 0 14.5 4h-9A1.5 1.5 0 0 0 4 5.5v9A1.5 1.5 0 0 0 5.5 16H8"/>',
  bulb: '<path d="M9 18h6M10 21h4"/><path d="M12 3a6 6 0 0 0-3.5 10.9c.6.5 1 1.2 1 2V16h5v-.1c0-.8.4-1.5 1-2A6 6 0 0 0 12 3z"/>',
  gear: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.6 1.6 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.6 1.6 0 0 0-1.8-.3 1.6 1.6 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.6 1.6 0 0 0-1-1.5 1.6 1.6 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.6 1.6 0 0 0 .3-1.8 1.6 1.6 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.6 1.6 0 0 0 1.5-1 1.6 1.6 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.6 1.6 0 0 0 1.8.3H9a1.6 1.6 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.6 1.6 0 0 0 1 1.5 1.6 1.6 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.6 1.6 0 0 0-.3 1.8V9a1.6 1.6 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.6 1.6 0 0 0-1.5 1z"/>',
  shield: '<path d="M12 3l7.5 3v5.5c0 4.6-3.2 8.3-7.5 9.5-4.3-1.2-7.5-4.9-7.5-9.5V6z"/><path d="M8.5 12l2.5 2.5 4.5-5"/>',
  chevronUp: '<path d="M6 15l6-6 6 6"/>',
  chevronDown: '<path d="M6 9l6 6 6-6"/>',
  folder: '<path d="M3 7.5A1.5 1.5 0 0 1 4.5 6H9l2 2.5h8.5A1.5 1.5 0 0 1 21 10v8.5a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18.5z"/>',
  wifi: '<path d="M2.5 9a14 14 0 0 1 19 0M5.5 12.5a9.5 9.5 0 0 1 13 0M8.6 16a5 5 0 0 1 6.8 0"/><path d="M12 19.5v.2"/>',
  keyboard: '<rect x="2.5" y="6" width="19" height="12" rx="2"/><path d="M6 10h.1M9.3 10h.1M12.6 10h.1M15.9 10h.1M18 10h.1M6.5 14h11"/>',
  pulse: '<path d="M2.5 12h4l2.5-6 4 12 2.5-6h6"/>',
  external: '<path d="M14 4h6v6M20 4l-9 9"/><path d="M18 14v4.5a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 4 18.5v-11A1.5 1.5 0 0 1 5.5 6H10"/>',
  power: '<path d="M12 3v8"/><path d="M6.4 6.6a8 8 0 1 0 11.2 0"/>',
  search: '<circle cx="11" cy="11" r="6.5"/><path d="M16 16l4.5 4.5"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  radar: '<circle cx="12" cy="12" r="8.5"/><circle cx="12" cy="12" r="4.5"/><path d="M12 12l6-6"/>',
  spark: '<path d="M12 3v4M12 17v4M3 12h4M17 12h4M5.6 5.6l2.8 2.8M15.6 15.6l2.8 2.8M5.6 18.4l2.8-2.8M15.6 8.4l2.8-2.8"/>',
  heart: '<path d="M12 20s-7.5-4.6-7.5-10.2A4.3 4.3 0 0 1 12 7.2a4.3 4.3 0 0 1 7.5 2.6C19.5 15.4 12 20 12 20z"/>',
  lock: '<rect x="5" y="10.5" width="14" height="10" rx="2"/><path d="M8.5 10.5V7.5a3.5 3.5 0 0 1 7 0v3"/>',
  github: '<path d="M9 19c-4.3 1.4-4.3-2.5-6-3m12 5v-3.5c0-1 .1-1.4-.5-2 2.8-.3 5.5-1.4 5.5-6a4.6 4.6 0 0 0-1.3-3.2 4.2 4.2 0 0 0-.1-3.2s-1.1-.3-3.5 1.3a12.3 12.3 0 0 0-6.2 0C6.5 2.8 5.4 3.1 5.4 3.1a4.2 4.2 0 0 0-.1 3.2A4.6 4.6 0 0 0 4 9.5c0 4.6 2.7 5.7 5.5 6-.6.6-.6 1.2-.5 2V21"/>',
};

export function icon(name, cls = "ic") {
  const el = document.createElementNS(SVG, "svg");
  el.setAttribute("viewBox", "0 0 24 24");
  el.setAttribute("class", cls);
  el.setAttribute("aria-hidden", "true");
  el.innerHTML = P[name] || P.info;
  return el;
}

/** The SpoolUp mark (assets/icon/spoolup.svg, without its tile). */
export function mark(cls = "mark") {
  const el = document.createElementNS(SVG, "svg");
  el.setAttribute("viewBox", "40 40 176 176");
  el.setAttribute("class", cls);
  el.setAttribute("aria-hidden", "true");
  el.innerHTML = '<path class="mk-ring" d="M205.70 121.20 A78 78 0 1 1 134.80 50.30" fill="none" stroke-width="30" stroke-linecap="round"/>' +
    '<circle class="mk-spark" cx="183.15" cy="72.85" r="14"/><circle class="mk-hub" cx="128" cy="128" r="27" fill="none" stroke-width="16"/>';
  return el;
}

export function deviceIcon(kind, name = "") {
  if (kind === "streamdeck") return "streamdeck";
  if (kind === "plugin") return "plugin";
  if (/phone|pixel|galaxy s|iphone|android/i.test(name) && !/tab|pad/i.test(name)) return "phone";
  return "tablet";
}
