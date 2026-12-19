// Icons: SVG inner markup on a 48×48 grid, drawn with stroke="currentColor". data/icons.json
// (the shared set) wins where it has a name; these built-in ones cover the rest.
import { s, DATA, fetchJSON } from "./util.js";

const I = {
  dot: '<circle cx="24" cy="24" r="5"/>',
  // stations
  pilot: '<circle cx="24" cy="24" r="17"/><path d="M7 24h10l4 6h6l4-6h10M24 30v11"/>',
  combat: '<circle cx="24" cy="24" r="12"/><path d="M24 4v12M24 32v12M4 24h12M32 24h12"/>',
  power: '<path d="M24 6v16"/><path d="M14 12a15 15 0 1 0 20 0"/>',
  nav: '<path d="M24 5l7 19-7 19-7-19z"/><circle cx="24" cy="24" r="2.5"/>',
  mining: '<path d="M10 38l16-16M22 10c8 0 14 4 16 12-6-4-12-6-20-5z"/><path d="M30 30l8 8"/>',
  salvage: '<path d="M8 30h32l-4 10H12zM14 30l6-16h8l6 16M24 6v8"/>',
  scan: '<path d="M24 24L38 10"/><circle cx="24" cy="24" r="17"/><circle cx="24" cy="24" r="9"/>',
  ship: '<path d="M24 5l6 16 12 8v6l-12-3-2 9h-8l-2-9-12 3v-6l12-8z"/>',
  foot: '<circle cx="24" cy="9" r="4"/><path d="M24 15v13l-7 14M24 28l7 14M15 22l9-4 9 4"/>',
  social: '<path d="M8 12h24v16H18l-8 6v-6H8zM34 18h6v14h-2v5l-6-5h-9"/>',
  // actions
  gear: '<circle cx="24" cy="34" r="7"/><path d="M24 6v21M16 14h16"/>',
  vtol: '<path d="M10 20h28M24 20v14M14 34h20M10 14l4 6M38 14l-4 6"/>',
  light: '<path d="M18 36h12M20 41h8M24 7a11 11 0 0 0-6 20v5h12v-5a11 11 0 0 0-6-20z"/>',
  door: '<path d="M12 42V8h20v34M32 12l6 3v24l-6 3M26 26v2"/>',
  lock: '<rect x="11" y="21" width="26" height="20" rx="3"/><path d="M16 21v-6a8 8 0 0 1 16 0v6M24 29v5"/>',
  shield: '<path d="M24 5l15 6v11c0 10-7 17-15 21-8-4-15-11-15-21V11z"/>',
  weapon: '<path d="M6 30h22l6-8h8v8h-6l-4 6H6z"/><path d="M14 30v-6h8"/>',
  thruster: '<path d="M14 8h20l-4 18H18zM18 32l-2 9M24 32v10M30 32l2 9"/>',
  quantum: '<circle cx="24" cy="24" r="6"/><ellipse cx="24" cy="24" rx="19" ry="8"/><ellipse cx="24" cy="24" rx="19" ry="8" transform="rotate(60 24 24)"/>',
  ifcs: '<path d="M6 24h8l4-10 6 20 6-16 4 6h8"/>',
  mode: '<rect x="7" y="14" width="34" height="20" rx="10"/><circle cx="31" cy="24" r="6"/>',
  decoy: '<path d="M24 40V18M24 18l-9-10M24 18l9-10M24 26l-6 4M24 26l6 4"/><circle cx="24" cy="42" r="2"/>',
  noise: '<path d="M8 24h4l3-8 4 16 4-20 4 24 4-16 3 8h6"/>',
  missile: '<path d="M10 38l20-20 8-2-2 8-20 20zM16 32l-6-2-2 4M22 38l2 6 4-2M30 18l4 4"/>',
  target: '<circle cx="24" cy="24" r="14"/><path d="M24 4v10M24 34v10M4 24h10M34 24h10"/><circle cx="24" cy="24" r="2"/>',
  eject: '<path d="M24 8l14 16H10zM10 34h28v6H10z"/>',
  destruct: '<circle cx="24" cy="27" r="13"/><path d="M30 15l5-5M33 8l4 4M20 22l8 10M28 22l-8 10"/>',
  exit: '<path d="M28 8H10v32h18M20 24h22M34 16l8 8-8 8"/>',
  emote: '<circle cx="24" cy="24" r="17"/><path d="M16 28c4 5 12 5 16 0"/><path d="M18 19h.01M30 19h.01" stroke-width="5"/>',
  comms: '<rect x="18" y="5" width="12" height="22" rx="6"/><path d="M11 22a13 13 0 0 0 26 0M24 35v8M17 43h14"/>',
  atc: '<path d="M18 42l6-30 6 30M14 26h20M10 12a20 20 0 0 1 28 0M15 17a13 13 0 0 1 18 0"/>',
  map: '<path d="M6 12l12-5 12 5 12-5v29l-12 5-12-5-12 5zM18 7v29M30 12v29"/>',
  turret: '<path d="M10 34a14 14 0 0 1 28 0zM24 20V8M20 8h8M8 38h32"/>',
  helmet: '<path d="M8 30a16 16 0 0 1 32 0v8H8zM14 28h20v-4a10 10 0 0 0-20 0z"/>',
  inventory: '<rect x="8" y="14" width="32" height="26" rx="2"/><path d="M18 14v-5h12v5M8 24h32M22 24v5h4v-5"/>',
  // interface
  settings: '<circle cx="24" cy="24" r="6"/><path d="M24 4v6M24 38v6M4 24h6M38 24h6M10 10l4 4M34 34l4 4M10 38l4-4M34 14l4-4"/>',
  link: '<path d="M6 18a26 26 0 0 1 36 0M12 25a17 17 0 0 1 24 0M18 32a8 8 0 0 1 12 0"/><circle cx="24" cy="39" r="1.5"/>',
  check: '<path d="M10 25l9 9 19-19"/>',
  close: '<path d="M12 12l24 24M36 12L12 36"/>',
  plus: '<path d="M24 10v28M10 24h28"/>',
  minus: '<path d="M10 24h28"/>',
  up: '<path d="M12 30l12-12 12 12"/>',
  down: '<path d="M12 18l12 12 12-12"/>',
  left: '<path d="M30 12L18 24l12 12"/>',
  right: '<path d="M18 12l12 12-12 12"/>',
  reset: '<path d="M10 24a14 14 0 1 0 4-10M10 8v8h8"/>',
  follow: '<circle cx="24" cy="24" r="4"/><path d="M24 6v8M24 34v8M6 24h8M34 24h8"/>',
  play: '<path d="M16 10l22 14-22 14z"/>',
  pause: '<path d="M17 10v28M31 10v28"/>',
  hold: '<circle cx="24" cy="24" r="16" stroke-dasharray="6 5"/><circle cx="24" cy="24" r="5"/>',
  max: '<path d="M10 38h28M14 28l10-10 10 10M14 18l10-10 10 10"/>',
  min: '<path d="M10 10h28M14 20l10 10 10-10M14 30l10 10 10-10"/>',
  fire: '<path d="M24 6c3 8 12 11 12 22a12 12 0 0 1-24 0c0-6 3-9 6-12 0 5 2 7 4 8-1-7 0-13 2-18z"/>',
  ping: '<circle cx="24" cy="24" r="4"/><circle cx="24" cy="24" r="11"/><circle cx="24" cy="24" r="18" stroke-dasharray="4 5"/>',
};

let shared = {};
export async function loadIcons() {
  shared = (await fetchJSON(DATA + "icons.json")) || {};
  if (shared.icons) shared = shared.icons;
}
export const hasIcon = (name) => !!(shared[name] || I[name]);
/** An <svg> for the icon. */
export function icon(name, cls = "icon") {
  const inner = (I[name] && !shared[name] ? I[name] : shared[name]) || I[name] || I.dot;
  return s("svg", { class: cls, viewBox: "0 0 48 48", fill: "none", stroke: "currentColor", "stroke-width": 3, "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true", html: inner });
}
