#!/usr/bin/env node
// Builds SpoolUp 3's catalog files from SpoolUp 2's data and the game's own lists:
//
//   data/icons.json        public/icons.js (converted) + tools/catalog/icons-new.js
//   data/triggerable.json  the game's triggerable-action list (a snapshot of
//                          ListTriggerableActions; pass --triggerable <actions.toml> to refresh it)
//   data/actions.json      tools/catalog/actions-src.js (labels, icons, state, pairs) +
//                          data/sc-actions-4.10.json (default keys, action maps) +
//                          layouts/hud.json (SpoolUp 2's profile keys, modes, voice phrases) +
//                          public/i18n.js (translations)
//   data/i18n.json         the deck UI strings carried over from public/i18n.js
//
// Rerun after changing any of those: node tools/catalog/build.js, then node tools/catalog/check.js.

const fs = require('fs');
const path = require('path');
const vm = require('vm');

const ROOT = path.join(__dirname, '..', '..');
const at = (...p) => path.join(ROOT, ...p);
const readJson = (p) => JSON.parse(fs.readFileSync(p, 'utf8'));
const fail = (msg) => { console.error(`build: ${msg}`); process.exitCode = 1; };

// ---------- icons ----------
function loadOldIcons() {
  const ctx = { window: {} };
  vm.runInNewContext(fs.readFileSync(at('public', 'icons.js'), 'utf8'), ctx);
  return ctx.window.DECK_ICONS;
}
const tidy = (markup) => markup.replace(/\s*\n\s*/g, '').replace(/\s+/g, ' ').replace(/> </g, '><').trim();

function buildIcons() {
  const old = loadOldIcons();
  const fresh = require('./icons-new.js')(old);
  const icons = {};
  for (const [name, body] of Object.entries(old)) icons[name] = tidy(body);
  for (const [name, body] of Object.entries(fresh)) {
    if (icons[name]) fail(`icons-new.js redraws "${name}", which public/icons.js already has`);
    icons[name] = tidy(body);
  }
  const lines = Object.keys(icons).map((n) => `  ${JSON.stringify(n)}: ${JSON.stringify(icons[n])}`);
  fs.writeFileSync(at('data', 'icons.json'), `{\n${lines.join(',\n')}\n}\n`);
  // The contact sheet marks the new ones (scratch, not committed).
  fs.mkdirSync(at('.audit', 'catalog'), { recursive: true });
  fs.writeFileSync(at('.audit', 'catalog', 'new-icons.json'), JSON.stringify(Object.keys(fresh)));
  return { icons, fresh: Object.keys(fresh) };
}

// ---------- triggerable ----------
function buildTriggerable() {
  const flag = process.argv.indexOf('--triggerable');
  const out = at('data', 'triggerable.json');
  if (flag < 0) return readJson(out);
  const toml = fs.readFileSync(process.argv[flag + 1], 'utf8');
  const actions = [];
  const re = /\[\[action\]\]\s*\nname\s*=\s*"([^"]+)"\s*\ncategory\s*=\s*"([^"]+)"/g;
  for (let m; (m = re.exec(toml));) actions.push({ name: m[1], category: m[2] });
  if (!actions.length) throw new Error('no actions found in the triggerable list');
  const doc = { game: '5.0', actions };
  fs.writeFileSync(out, `{\n  "game": ${JSON.stringify(doc.game)},\n  "actions": [\n${
    actions.map((a) => `    ${JSON.stringify(a)}`).join(',\n')}\n  ]\n}\n`);
  return doc;
}

// ---------- SpoolUp 2 sources ----------
function loadTranslations() {
  const src = fs.readFileSync(at('public', 'i18n.js'), 'utf8');
  const start = src.indexOf('const T = {');
  const end = src.indexOf('\n  };', start);
  return vm.runInNewContext(`(${src.slice(start + 'const T = '.length, end + 4)})`);
}

// Every button in the grid layout, by the game action it presses; voice phrases are merged.
function loadOldButtons() {
  const by = {};
  const walk = (o) => {
    if (Array.isArray(o)) return o.forEach(walk);
    if (!o || typeof o !== 'object') return;
    if (o.scAction) {
      const b = (by[o.scAction] = by[o.scAction] || { keys: o.keys, mode: o.mode, ms: o.ms, voice: [] });
      if (Array.isArray(o.voice)) for (const v of o.voice) if (!b.voice.includes(v)) b.voice.push(v);
      if (o.voice === false) b.silent = true;
    } else if (o.keys && o.type === 'button') {
      by[`(no action: ${o.label})`] = { keys: o.keys };
    }
    for (const k of Object.keys(o)) walk(o[k]);
  };
  walk(readJson(at('layouts', 'hud.json')));
  return by;
}

// ---------- keys ----------
const MODIFIERS = ['lshift', 'rshift', 'lctrl', 'rctrl', 'lalt', 'ralt'];
const NOT_KEYBOARD = /^(mouse|mwheel|maxis|js\d|gp_|xi_|hmd_)/;
// The game writes "f5+lalt"; SpoolUp writes modifiers first ("lalt+f5").
function normalizeKeys(kb) {
  if (!kb) return '';
  const parts = kb.toLowerCase().split('+');
  if (parts.some((p) => NOT_KEYBOARD.test(p))) return '';
  return [...parts.filter((p) => MODIFIERS.includes(p)), ...parts.filter((p) => !MODIFIERS.includes(p))].join('+');
}
// Actions in maps that data/sc-actions-4.10.json leaves out (see ACTIONMAPS in tools/make-profile.js);
// SpoolUp 2's keys for them are the game's defaults.
const DEFAULT_MAP = { pl_exit: 'default', toggle_chat: 'default', toggle_contact: 'default' };

// ---------- actions ----------
const CATS = ['flight', 'landing', 'power', 'shields', 'weapons', 'targeting', 'countermeasures', 'quantum', 'modes', 'ifcs',
  'mining', 'salvage', 'scanning', 'doors', 'lights', 'comms', 'view', 'foot', 'emotes', 'interface', 'emergency'];

function buildActions(triggerable, T) {
  delete require.cache[require.resolve('./actions-src.js')];
  const src = require('./actions-src.js');
  const old = loadOldButtons();
  const game = {};
  for (const a of readJson(at('data', 'sc-actions-4.10.json')).actions) (game[a.name] = game[a.name] || []).push(a);
  const trig = new Map(triggerable.actions.map((a) => [a.name, a.category]));

  const out = [];
  for (const s of src) {
    const o = old[s.id] || {};
    const entries = game[s.id] || [];
    // The map to read the player's bind from: the one the game files the triggerable action
    // under when it has the action there, else the first map that has it.
    const g = entries.find((e) => e.map === trig.get(s.id)) || entries.find((e) => e.kb) || entries[0];
    const map = g ? g.map : DEFAULT_MAP[s.id];
    if (!map) fail(`${s.id}: no action map known`);
    let keys = g ? normalizeKeys(g.kb) : (DEFAULT_MAP[s.id] ? o.keys || '' : '');
    let profileKey;
    if (!keys && o.keys) profileKey = o.keys;

    const mode = s.mode || o.mode || 'tap';
    const i18n = s.t || T[s.label];
    if (!i18n) fail(`${s.id}: no translation for "${s.label}"`);
    const e = { id: s.id, label: s.label, short: s.short };
    if (i18n) e.i18n = { es: i18n[0], fr: i18n[1], de: i18n[2] };
    e.icon = s.icon;
    e.cat = s.cat;
    e.mode = mode;
    if (mode === 'timed') e.ms = s.ms || o.ms;
    e.tone = s.tone || 'neutral';
    e.keys = keys;
    if (profileKey) e.profileKey = profileKey;
    e.map = map;
    if (trig.has(s.id)) e.trigger = true;
    if (s.state) e.state = s.state;
    if (s.pair) e.pair = s.pair;
    const voice = s.voice || (o.silent ? null : o.voice);
    if (voice && voice.length) e.voice = voice;
    out.push(e);
  }

  // Coverage: every SpoolUp 2 button and every triggerable action has an entry.
  const ids = new Set(out.map((e) => e.id));
  const dropped = Object.keys(old).filter((k) => !ids.has(k));
  for (const name of trig.keys()) if (!ids.has(name)) fail(`triggerable action ${name} has no entry in actions-src.js`);

  out.sort((x, y) => CATS.indexOf(x.cat) - CATS.indexOf(y.cat) || (x.id < y.id ? -1 : x.id > y.id ? 1 : 0));
  const body = out.map((e) => `    ${JSON.stringify(e)}`).join(',\n');
  fs.writeFileSync(at('data', 'actions.json'), `{\n  "rev": 1,\n  "actions": [\n${body}\n  ]\n}\n`);
  return { actions: out, dropped };
}

// ---------- deck UI strings ----------
const UI = [
  // settings and connection
  'Settings', 'Close', 'Language', 'Display', 'Theme', 'Night mode', 'Dims the deck for a dark room.', 'Large text',
  'Bigger, bolder labels, easier to read at a glance.', 'High contrast', 'Black and white with strong colors, over any theme.',
  'Button sounds', 'Sounds', 'Volume', 'This device', 'Fullscreen', 'Switch PC', 'Keep screen on',
  'Stops the screen dimming or locking while the deck is open.', 'Button labels', 'Icons and labels', 'Icons only',
  'Voice commands', 'Hold to talk', 'Heard: {0}', "Didn't catch that", 'Search, e.g. shields', 'Nothing matches that.',
  'Connecting…', 'Connected', 'Reconnecting…', 'Not paired', 'Not connected to the PC', 'Waiting for the PC', 'Demo', 'Error',
  'Loading…', 'Pair this device', 'Pairing code', 'Connect', 'Too many wrong codes. Wait a minute, then try again.',
  'Star Citizen not focused', 'Not bound in Star Citizen', 'Keys released: Star Citizen lost focus', 'Star Citizen control deck',
  'Turn your phone sideways', 'Tap to continue', 'Got it', 'OK', 'Done', 'Cancel', 'Create', 'Rename', 'Remove', 'All',
  'Favorites', 'Added to favorites', 'Removed from favorites', 'Hold', 'Long press', 'Default', 'Compact',
  // alerts and status words
  'Under fire', 'Ship disabled', 'Ship destroyed', 'You died', 'No ship',
  'ON', 'OFF', 'ONLINE', 'ENABLED', 'DEPLOYED', 'RETRACTED', 'DEPLOYING…', 'RETRACTING…', 'IN TRANSIT', 'HOLD TO ENGAGE',
  'SPOOLING…', 'ENGAGED', 'OPEN', 'CLOSED', 'OPENING…', 'CLOSING…', 'LOCKED', 'ACQUIRING…', 'HOLD TO ARM', 'ARMING…', 'ARMED',
  'DISABLED', 'DESTROYED', 'DEAD',
  // stations, widgets and category names
  'Pilot', 'Combat', 'Landing', 'Power', 'Power management', 'Shields', 'Weapons', 'Thrusters', 'Targeting', 'Targets',
  'Countermeasures', 'Quantum', 'Modes', 'Operator mode', 'Flight', 'Flight assists', 'Mining', 'Salvage', 'Scanning',
  'Industry', 'Doors', 'Lights', 'Lights and doors', 'Turrets', 'Crew', 'Comms', 'On Foot', 'Emotes', 'Emergency', 'Ship',
  'Max', 'Min', 'Fewer', 'More', 'Panic', 'Pips', 'Open', 'Lock', 'Unlock', 'Fracture', 'Extract', 'Attacker', 'Friendly',
  'Any', 'In view', 'Subtarget',
];
// New in SpoolUp 3 (category names the old deck did not have).
const UI_NEW = {
  View: ['Vista', 'Vue', 'Ansicht'],
  Interface: ['Interfaz', 'Interface', 'Oberfläche'],
};

function buildI18n(T) {
  const doc = { es: {}, fr: {}, de: {} };
  for (const k of UI) {
    if (!T[k]) { fail(`i18n: public/i18n.js has no "${k}"`); continue; }
    doc.es[k] = T[k][0]; doc.fr[k] = T[k][1]; doc.de[k] = T[k][2];
  }
  for (const [k, v] of Object.entries(UI_NEW)) { doc.es[k] = v[0]; doc.fr[k] = v[1]; doc.de[k] = v[2]; }
  fs.writeFileSync(at('data', 'i18n.json'), `${JSON.stringify(doc, null, 2)}\n`);
  return doc;
}

// ---------- main ----------
const { icons, fresh } = buildIcons();
const triggerable = buildTriggerable();
const T = loadTranslations();
const { actions, dropped } = buildActions(triggerable, T);
const ui = buildI18n(T);
console.log(`icons: ${Object.keys(icons).length} (${fresh.length} new)`);
console.log(`triggerable: ${triggerable.actions.length}`);
console.log(`actions: ${actions.length}`);
console.log(`i18n: ${Object.keys(ui.es).length} strings`);
if (dropped.length) console.log(`SpoolUp 2 buttons left out: ${dropped.join(', ')}`);
