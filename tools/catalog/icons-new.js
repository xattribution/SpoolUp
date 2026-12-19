// SpoolUp 3's new line icons, on the same 48x48 grid as public/icons.js: stroked with
// currentColor (the deck sets the width, 2.2 by default), round caps and joins, solid accents
// as fill="currentColor" stroke="none", secondary strokes at reduced opacity.
// build.js merges these over the converted SpoolUp 2 set into data/icons.json.

const r1 = (n) => Math.round(n * 10) / 10;
const pt = (cx, cy, r, deg) => {
  const a = (deg * Math.PI) / 180;
  return `${r1(cx + r * Math.cos(a))} ${r1(cy + r * Math.sin(a))}`;
};
const dot = (cx, cy, r) => `<circle cx="${cx}" cy="${cy}" r="${r}" fill="currentColor" stroke="none"/>`;
// Mirror an icon left to right (previous-target icons from the next-target ones).
// A previous-target icon: the next-target icon's mark moved right, its chevron pointing left.
const prev = (next) => `<g transform="translate(11 0)">${next.replace('<path d="m36 14 8 8-8 8"/>', '')}</g><path d="m12 14-8 8 8 8"/>`;

// An arc of radius r around (cx, cy) from one angle to another (degrees, clockwise from +x).
function arc(cx, cy, r, from, to) {
  const large = Math.abs(to - from) > 180 ? 1 : 0;
  return `M${pt(cx, cy, r, from)}A${r} ${r} 0 ${large} 1 ${pt(cx, cy, r, to)}`;
}

// A cog: n teeth around an outer ring, a hub in the middle.
function cog(n, rOut, rIn) {
  const step = 360 / n;
  let d = '';
  for (let i = 0; i < n; i++) {
    const c = i * step - 90;
    const t = step * 0.2;
    const b = step * 0.3;
    d += `${i ? 'L' : 'M'}${pt(24, 24, rIn, c - b)}L${pt(24, 24, rOut, c - t)}L${pt(24, 24, rOut, c + t)}L${pt(24, 24, rIn, c + b)}`;
    d += `A${rIn} ${rIn} 0 0 1 ${pt(24, 24, rIn, c + step - b)}`;
  }
  return `<path d="${d}Z"/><circle cx="24" cy="24" r="6"/>`;
}

// The trefoil: three blades between two radii, a dot in the middle.
function trefoil() {
  let d = '';
  for (const c of [-90, 30, 150]) {
    const a = c - 30, b = c + 30;
    d += `M${pt(24, 25, 7, a)}L${pt(24, 25, 18, a)}A18 18 0 0 1 ${pt(24, 25, 18, b)}L${pt(24, 25, 7, b)}A7 7 0 0 0 ${pt(24, 25, 7, a)}Z`;
  }
  return `<path d="${d}"/>${dot(24, 25, 3)}`;
}

// A burst: a star of n points.
function burst(n, rOut, rIn) {
  let d = '';
  for (let i = 0; i < n * 2; i++) {
    const r = i % 2 ? rIn : rOut;
    d += `${i ? 'L' : 'M'}${pt(24, 24, r, -90 + (i * 180) / n)}`;
  }
  return `<path d="${d}Z"/>`;
}

// Shield faces seen from above: the ship in the middle, the raised face drawn solid.
function shieldFace(center) {
  const faces = [-90, 0, 90, 180];
  const ring = faces.filter((f) => f !== center).map((f) => arc(24, 24, 18, f - 33, f + 33)).join('');
  return `<path d="${ring}" opacity=".35"/><path d="${arc(24, 24, 18, center - 38, center + 38)}"/>` +
    `<path d="M24 16.5 29.5 30 24 27 18.5 30Z" fill="currentColor" stroke="none"/>`;
}

const SHIP = 'M24 5 30 21 42 28v4l-13-2-2 11h-6l-2-11-13 2v-4l12-7Z';
const DROP = 'M24 5c6 8.5 13 15.5 13 23.5a13 13 0 0 1-26 0C11 20.5 18 13.5 24 5Z';
const PERSON = `<circle cx="24" cy="9" r="4"/><path d="M24 14v14M15 22l9-5 9 5M24 28l-6 14M24 28l6 14"/>`;
const HOSTILE = '<path d="M5 12h25L17.5 34Z"/><path d="M17.5 17v7" /><circle cx="17.5" cy="28.5" r="1" fill="currentColor" stroke="none"/>';
const NEXT = '<path d="m36 14 8 8-8 8"/>';

module.exports = (old) => ({
  // ---------- UI and status ----------
  'link-off': `<rect x="4" y="28" width="20" height="11" rx="5.5" transform="rotate(-45 14 33.5)"/>
    <rect x="24" y="9" width="20" height="11" rx="5.5" transform="rotate(-45 34 14.5)"/>
    <path d="M20 16l-2-5M16 20l-5-2M28 32l2 5M32 28l5 2" opacity=".6"/>`,
  warning: `<path d="M24 6 43 39H5Z"/><path d="M24 18v10"/>${dot(24, 33.5, 1.9)}`,
  hit: `${burst(8, 19, 9)}${dot(24, 24, 3)}`,
  shield: `<path d="M24 5 39 10v11c0 11-6.5 18-15 22-8.5-4-15-11-15-22V10Z"/>`,
  hull: `<path d="${SHIP}"/><path d="M19.5 24h9M21 31h6" opacity=".6"/>`,
  fuel: `<rect x="8" y="8" width="20" height="34" rx="2.5"/><path d="M12.5 14h11v8h-11Z" opacity=".6"/>
    <path d="M28 16h4a4 4 0 0 1 4 4v14a3 3 0 0 0 6 0V18l-5-5"/><path d="M5 42h26"/>`,
  qfuel: `<path d="${DROP}"/><ellipse cx="24" cy="29" rx="8.5" ry="3.5" transform="rotate(-25 24 29)" opacity=".7"/>${dot(24, 29, 2.8)}`,
  water: `<path d="${DROP}"/><path d="M17.5 30a7 7 0 0 0 6 6.5" opacity=".6"/>`,
  oxygen: `<circle cx="18" cy="29" r="11"/><circle cx="34" cy="14" r="6"/><circle cx="37" cy="33" r="3.5" opacity=".7"/>`,
  heart: `<path d="M24 41S6 30 6 17.5A9.5 9.5 0 0 1 24 13a9.5 9.5 0 0 1 18 4.5C42 30 24 41 24 41Z"/>
    <path d="M12 23h7l3-5 4 9 3-4h7" opacity=".6"/>`,
  food: `<path d="M13 6v10a4.5 4.5 0 0 0 9 0V6M17.5 6v36"/><path d="M34 42V6c-4.5 3-6 9-6 16h6"/>`,
  radiation: trefoil(),
  temperature: `<path d="M20 28V10a4 4 0 0 1 8 0v18a8 8 0 1 1-8 0Z"/><path d="M24 31V16"/>${dot(24, 35, 4)}
    <path d="M32 13h4M32 19h4M32 25h3" opacity=".55"/>`,
  location: `<path d="M24 43S11 30.5 11 20.5a13 13 0 0 1 26 0C37 30.5 24 43 24 43Z"/><circle cx="24" cy="20.5" r="4.5"/>`,
  armistice: `<circle cx="24" cy="24" r="16"/><circle cx="24" cy="24" r="5" opacity=".6"/>
    <path d="M24 3v8M24 37v8M3 24h8M37 24h8" opacity=".6"/><path d="M12.5 12.5l23 23"/>`,
  crime: `${burst(5, 19, 8.5)}<circle cx="24" cy="25.5" r="3" opacity=".6"/>`,
  contract: `<rect x="10" y="8" width="28" height="34" rx="3"/><path d="M19 5h10v6H19Z"/><path d="M16 20h16M16 27h16M16 34h9" opacity=".6"/>`,
  wallet: `<path d="M8 15a4 4 0 0 1 4-4h22v4"/><rect x="7" y="15" width="34" height="25" rx="3"/>
    <path d="M41 23h-8a4 4 0 0 0 0 8h8"/>${dot(33.5, 27, 1.8)}`,
  altitude: `<path d="M6 41h36"/><path d="M20 35V8m-7 7 7-7 7 7"/><path d="M33 14h7M33 22h5M33 30h7" opacity=".55"/>`,
  heading: `<circle cx="24" cy="24" r="18"/><path d="M24 10l5.5 14L24 38l-5.5-14Z"/><path d="M24 10l5.5 14h-11Z" fill="currentColor" stroke="none"/>
    <path d="M24 3v3" opacity=".6"/>`,
  'g-force': `<path d="M35.5 15.5a14 14 0 1 0 2 12.5H25"/>`,
  boost: `<path d="M24 4c6 7 13 13 13 23a13 13 0 0 1-26 0c0-6 3-10 6-13 .5 4.5 2.5 7 5 7.5C21 15 22 9 24 4Z"/>
    <path d="M24 36a5 5 0 0 1-5-5c0-3 2.5-5.5 5-8.5 2.5 3 5 5.5 5 8.5a5 5 0 0 1-5 5Z" opacity=".6"/>`,
  server: `<rect x="8" y="7" width="32" height="14" rx="3"/><rect x="8" y="27" width="32" height="14" rx="3"/>
    ${dot(14.5, 14, 1.8)}${dot(14.5, 34, 1.8)}<path d="M22 14h12M22 34h12" opacity=".55"/>`,
  settings: cog(8, 19, 14.5),
  pin: `<path d="M16 6h16M19.5 6v12l-6 6h21l-6-6V6"/><path d="M24 24v18"/>`,
  close: `<path d="M12 12l24 24M36 12 12 36"/>`,
  check: `<path d="M9 25l10 10L39 14"/>`,
  'chevron-up': old['chev-up'],
  'chevron-down': old['chev-down'],
  'chevron-left': old['chev-left'],
  'chevron-right': old['chev-right'],
  menu: `<path d="M8 13h32M8 24h32M8 35h32"/>`,
  stations: `<path d="M24 6 42 15 24 24 6 15Z"/><path d="M6 24l18 9 18-9"/><path d="M6 33l18 9 18-9" opacity=".6"/>`,
  pilot: `<path d="M18 9a6 6 0 0 1 12 0v9a3 3 0 0 1-3 3h-6a3 3 0 0 1-3-3Z"/>${dot(27, 10, 1.8)}<path d="M24 21v13"/>
    <path d="M12 42l3-8h18l3 8Z"/>`,
  gunner: `<circle cx="24" cy="24" r="16" opacity=".55"/><path d="M24 4v12M24 32v12M4 24h12M32 24h12"/><circle cx="24" cy="24" r="5"/>`,
  'on-foot': PERSON,
  eva: `<g transform="rotate(-24 24 25)"><circle cx="24" cy="10" r="6"/><rect x="18" y="17.5" width="12" height="13" rx="3"/>
    <path d="M18 21l-7 5M30 21l7-5M21 30.5 19 42M27 30.5 30 42"/><path d="M15 19v9" opacity=".6"/></g>
    ${dot(9, 40, 1.4)}${dot(6, 34, 1.1)}${dot(13, 45, 1.1)}`,
  phone: `<rect x="14" y="5" width="20" height="38" rx="3.5"/><path d="M21.5 37.5h5"/>`,
  tablet: `<rect x="5" y="9" width="38" height="30" rx="3.5"/><path d="M38.5 21.5v5" opacity=".6"/>`,
  streamdeck: `<rect x="5" y="11" width="38" height="26" rx="4"/>
    <path d="M10.5 16h7v6.5h-7ZM20.5 16h7v6.5h-7ZM30.5 16h7v6.5h-7ZM10.5 25.5h7V32h-7ZM20.5 25.5h7V32h-7Z"/>
    <path d="M30.5 25.5h7V32h-7Z" fill="currentColor" stroke="none" opacity=".55"/>`,
  lightbulb: `<path d="M18 31c-3.5-3-6-6.5-6-11a12 12 0 0 1 24 0c0 4.5-2.5 8-6 11v3H18Z"/><path d="M19 39h10M21 43h6"/>
    <path d="M20 20a4 4 0 0 1 4-4" opacity=".55"/>`,
  theme: `<circle cx="24" cy="24" r="17"/><path d="M24 7a17 17 0 0 1 0 34Z" fill="currentColor" stroke="none"/>`,

  // ---------- actions ----------
  hud: `<path d="M6 14V7h8M34 7h8v7M42 34v7h-8M14 41H6v-7"/><path d="M13 24h7m8 0h7"/>${dot(24, 24, 2)}
    <path d="M18 15h12M18 33h12" opacity=".55"/>`,
  gravity: `<path d="M5 41a32 32 0 0 1 38 0"/><path d="M24 5v24m-7-7 7 7 7-7"/><path d="M11 33a24 24 0 0 1 26 0" opacity=".45"/>`,
  proximity: `${dot(24, 24, 3.5)}<path d="M16 15a12 12 0 0 0 0 18M32 15a12 12 0 0 1 0 18"/>
    <path d="M10 9a20 20 0 0 0 0 30M38 9a20 20 0 0 1 0 30" opacity=".55"/>`,
  stability: `<circle cx="24" cy="24" r="18"/><path d="M6 24h36" opacity=".55"/><path d="M12 28h8l4-4 4 4h8"/>${dot(24, 24, 2)}
    <path d="M24 6v4" opacity=".55"/>`,
  ifcs: `<rect x="13" y="13" width="22" height="22" rx="3"/><path d="M19 24h4l2-4 2 8 2-4h1" opacity=".7"/>
    <path d="M19 7v6M29 7v6M19 35v6M29 35v6M7 19h6M7 29h6M35 19h6M35 29h6"/>`,
  wind: `<path d="M5 18h23a5 5 0 1 0-5-5M5 26h31a5 5 0 1 1-5 5M5 34h15"/>`,
  command: `<path d="M13 7l22 15-10 2.5 6.5 12-4.5 2.5-6.5-12L13 34Z"/>`,
  esp: `<circle cx="24" cy="24" r="17" stroke-dasharray="3.5 4"/><circle cx="24" cy="24" r="7"/>${dot(24, 24, 2)}
    <path d="M24 3v8M24 37v8M3 24h8M37 24h8"/>`,
  decoupled: `<path d="M9 31 18 8l9 23-9-5.5Z"/><path d="M18 39h22m-6-6 6 6-6 6"/>`,
  cruise: `<path d="M8 33a16 16 0 1 1 32 0"/><path d="M24 33V19"/>${dot(24, 33, 3)}<path d="M13 41h22"/>
    <path d="M12.5 24l-3-1.5M35.5 24l3-1.5" opacity=".55"/>`,
  transform: `<rect x="17" y="17" width="14" height="14" rx="2"/><path d="M6 14V6h8M42 14V6h-8M6 34v8h8M42 34v8h-8"/>
    <path d="M7 7l7 7M41 7l-7 7M7 41l7-7M41 41l-7-7" opacity=".6"/>`,
  gimbal: `<circle cx="24" cy="24" r="18"/><ellipse cx="24" cy="24" rx="18" ry="7" opacity=".6"/><ellipse cx="24" cy="24" rx="7" ry="18" opacity=".6"/>${dot(24, 24, 3)}`,
  stagger: `<path d="M5 16h11M5 32h11"/><path d="M21 16h6M33 16h6M27 32h6M39 32h4" />
    <path d="M5 11v10M5 27v10" opacity=".55"/>`,
  pip: `<circle cx="16" cy="30" r="8"/>${dot(16, 30, 1.8)}<path d="M33 7l6.5 6.5L33 20l-6.5-6.5Z"/><path d="M21.5 24.5l6-6" stroke-dasharray="2.5 3" opacity=".6"/>`,
  magnify: `<circle cx="21" cy="21" r="13"/><path d="M30.5 30.5 42 42"/><path d="M15 21h12M21 15v12" opacity=".7"/>`,
  flashlight: `<rect x="5" y="19" width="16" height="10" rx="2"/><path d="M21 17l8-4v22l-8-4Z"/><path d="M33 15l9-4M34 24h9M33 33l9 4" opacity=".6"/>`,
  helmet: `<path d="M9 28a15 15 0 0 1 30 0v8a5 5 0 0 1-5 5H14a5 5 0 0 1-5-5Z"/>
    <path d="M14 26a10 7 0 0 1 20 0v4a3 3 0 0 1-3 3H17a3 3 0 0 1-3-3Z"/><path d="M24 7v6" opacity=".55"/>`,
  'visor-wipe': `<path d="M7 22a17 13 0 0 1 34 0v9a6 6 0 0 1-6 6H13a6 6 0 0 1-6-6Z"/><path d="M13 31a12 12 0 0 1 21-9" opacity=".7"/>
    ${dot(34, 30, 1.5)}${dot(29, 33, 1.2)}`,
  vr: `<path d="M5 18a4 4 0 0 1 4-4h30a4 4 0 0 1 4 4v11a4 4 0 0 1-4 4h-8.5l-3.5-5h-6l-3.5 5H9a4 4 0 0 1-4-4Z"/>
    <path d="M5 21H2M43 21h3" opacity=".6"/>`,
  recenter: `<circle cx="24" cy="24" r="5"/><path d="M24 4v10m-4-4 4 4 4-4M24 44V34m-4 4 4-4 4 4M4 24h10m-4-4 4 4-4 4M44 24H34m4-4-4 4 4 4"/>`,
  'look-back': `<path d="M38.5 30a16 16 0 1 1-1-14"/><path d="M38.5 7v9h-9"/>
    <path d="M15 24s4-5.5 9-5.5 9 5.5 9 5.5-4 5.5-9 5.5-9-5.5-9-5.5Z"/>${dot(24, 24, 2.2)}`,
  cycle: `<path d="M38 19a15 15 0 0 0-27-4M10 29a15 15 0 0 0 27 4"/><path d="M10 7v8h8M38 41v-8h-8"/>`,
  thought: `<circle cx="24" cy="24" r="18"/><circle cx="24" cy="24" r="6"/><path d="M24 6v12M24 30v12M6 24h12M30 24h12" opacity=".6"/>
    ${dot(24, 12, 2.2)}`,
  'tractor-push': `<path d="M5 16h7v16H5Z"/><path d="M12 19l11-6M12 29l11 6" opacity=".5"/><rect x="26" y="14" width="14" height="20" rx="2"/>
    <path d="M16 42h24m-5-5 5 5-5 5"/>`,
  'tractor-pull': `<path d="M5 16h7v16H5Z"/><path d="M12 19l11-6M12 29l11 6" opacity=".5"/><rect x="26" y="14" width="14" height="20" rx="2"/>
    <path d="M40 42H16m5-5-5 5 5 5"/>`,
  'missile-fewer': `<path d="M30 10c4 0 7 3 7 7L20 34l-6-6Z"/><path d="m14 28-5 1.5 1.5-6 6-1.5M20 34l-1.5 5 6-1.5 1.5-6" opacity=".7"/>
    <path d="M37 33h9"/>`,
  'shield-front': shieldFace(-90),
  'shield-back': shieldFace(90),
  'shield-left': shieldFace(180),
  'shield-right': shieldFace(0),
  'shield-top': `<path d="M6 32a18 18 0 0 1 36 0"/><path d="M8 32a16 6 0 0 0 32 0" opacity=".35"/><path d="M15 30h18l-3 4H18Z"/>`,
  'shield-bottom': `<path d="M6 22a18 18 0 0 0 36 0"/><path d="M8 22a16 6 0 0 1 32 0" opacity=".35"/><path d="M15 18h18l-3 4H18Z"/>`,
  'next-hostile': HOSTILE + NEXT,
  'prev-hostile': prev(HOSTILE + NEXT),
  'prev-attacker': prev(old['next-attacker']),
  'prev-friendly': prev(old['next-friendly']),
  'prev-any': prev(old['next-any']),
  'prev-view': prev(old['next-view']),
  'prev-sub': prev(old['next-sub']),
});
