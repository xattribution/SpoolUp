#!/usr/bin/env node
// Checks data/actions.json, data/icons.json, data/triggerable.json and data/i18n.json against
// docs/PROTOCOL.md (sections 4 and 5). Those files are edited by hand; this is their gate.
// Exits 1 on any error; warnings (actions nothing can press) are listed but do not fail.
// Run: node tools/catalog/check.js

const fs = require('fs');
const path = require('path');

const ROOT = path.join(__dirname, '..', '..');
const readJson = (...p) => JSON.parse(fs.readFileSync(path.join(ROOT, ...p), 'utf8'));

const errors = [];
const warnings = [];
const err = (m) => errors.push(m);

// ---------- the state tree (docs/PROTOCOL.md section 4) ----------
// Each path a catalog `state` may name, with the values it can hold: an array of allowed values,
// or a type name. Keep in step with the protocol when the tree changes.
const BOOL = 'bool', NUM = 'number', STR = 'string', ANY = 'any';
const DEPLOY = ['up', 'down', 'lowering', 'raising'];
const TRI = [-1, 0, 1];
const ANN = [0, 1, 2, 3, 4, 5];
const STATE = {
  'link.game': ['offline', 'frontend', 'loading', 'ingame'],
  'link.telemetry': ['off', 'disabled', 'denied', 'connecting', 'live', 'stale'],
  'link.actions': BOOL, 'link.keys': BOOL, 'link.focus': BOOL, 'link.channel': STR, 'link.version': STR,
  'game.mode': STR, 'game.menu': BOOL, 'game.fps': NUM, 'game.ping': NUM, 'game.loss': NUM, 'game.sfps': NUM, 'game.shard': STR,
  'me.name': STR, 'me.loco': ['foot', 'eva', 'seat'], 'me.role': ['pilot', 'gunner', 'crew', ''], 'me.seat': STR,
  'me.op': ['inactive', 'flight', 'combat', 'turret', 'missile', 'scan', 'mining', 'qnav', 'refuel', 'salvage', ''],
  'me.uec': NUM, 'me.crime': NUM, 'me.dead': BOOL, 'me.downed': BOOL,
  'me.hp': NUM, 'me.o2': NUM, 'me.food': NUM, 'me.water': NUM, 'me.temp': NUM, 'me.bpm': NUM, 'me.grav': NUM, 'me.pres': NUM,
  'me.tox': [0, 1, 2, 3],
  'me.env.temp': NUM, 'me.env.rad': NUM, 'me.env.air': BOOL,
  'me.loc.path': ANY, 'me.loc.id': STR, 'me.loc.juris': STR, 'me.loc.armistice': BOOL,
  'me.contract.title': STR, 'me.contract.giver': STR, 'me.contract.obj': STR, 'me.contract.done': NUM,
  'me.contract.total': NUM, 'me.contract.ends': NUM, 'me.contract.id': STR, 'me.contract.rev': NUM,
  'ship.name': STR, 'ship.cls': STR, 'ship.mfr': STR, 'ship.type': ['ship', 'ground', 'gravlev', 'boat'],
  'ship.lights': BOOL, 'ship.doors.open': BOOL, 'ship.doors.locked': BOOL, 'ship.landed': BOOL,
  'ship.gear': DEPLOY, 'ship.vtol': DEPLOY, 'ship.xform': DEPLOY,
  'ship.speed': NUM, 'ship.h2': NUM, 'ship.qt': NUM, 'ship.g': NUM, 'ship.gmax': NUM, 'ship.alt': NUM, 'ship.ralt': NUM,
  'ship.vs': NUM, 'ship.atm': NUM, 'ship.hdg': NUM,
  'ship.boost.on': BOOL, 'ship.boost.out': NUM, 'ship.boost.res': NUM, 'ship.boost.crit': BOOL,
  'ship.shields.level': NUM, 'ship.shields.faces': ANY, 'ship.hull': NUM,
  'ship.mm': ['nav', 'scm', 'stealth'], 'ship.mmReady': BOOL,
  'ship.q.state': ['off', 'idle', 'align', 'travel', 'cool'], 'ship.q.spool': NUM, 'ship.q.cal': NUM, 'ship.q.dest': STR,
  'ship.q.eta': NUM, 'ship.q.dist': NUM,
  'ship.ifcs.lamp': BOOL,
  'weapons.preset': NUM, 'weapons.presetName': STR, 'weapons.gimbalsLocked': BOOL, 'weapons.staggered': BOOL,
  'weapons.list': ANY, 'weapons.cm.decoy': NUM, 'weapons.cm.noise': NUM,
};
for (const p of ['plants', 'engines', 'weapons', 'coolers', 'life', 'grav', 'sensors', 'shgen', 'shemit']) STATE[`ship.power.${p}`] = BOOL;
for (const a of ['pwr', 'wpn', 'thr', 'shld', 'cool', 'qdrv', 'radr', 'prox', 'hit', 'misl']) STATE[`ship.ann.${a}`] = ANN;
for (const f of ['coupled', 'esp', 'gcomp', 'gsafe', 'cruise', 'limiter', 'prox', 'proxland', 'stability', 'core', 'wind', 'command']) {
  STATE[`ship.ifcs.${f}`] = TRI;
}
const fits = (kind, v) => (Array.isArray(kind) ? kind.includes(v)
  : kind === ANY ? true : kind === BOOL ? typeof v === 'boolean' : typeof v === kind);

// ---------- enums and limits (section 5) ----------
const CATS = ['flight', 'landing', 'power', 'shields', 'weapons', 'targeting', 'countermeasures', 'quantum', 'modes', 'ifcs',
  'mining', 'salvage', 'scanning', 'doors', 'lights', 'comms', 'view', 'foot', 'emotes', 'interface', 'emergency'];
const MODES = ['tap', 'hold', 'timed'];
const TONES = ['neutral', 'go', 'caution', 'danger'];
const LANGS = ['es', 'fr', 'de'];
const FIELDS = ['id', 'label', 'short', 'i18n', 'icon', 'cat', 'mode', 'ms', 'tone', 'focus', 'keys', 'profileKey', 'map', 'trigger',
  'state', 'pair', 'voice', 'common'];
const LABEL_MAX = 18, SHORT_MAX = 8;
const KEYS = /^[a-z0-9_]+(\+[a-z0-9_]+)*$/;

const nonEmpty = (s) => typeof s === 'string' && s.trim() !== '';

// ---------- icons ----------
const icons = readJson('data', 'icons.json');
for (const [name, body] of Object.entries(icons)) {
  if (!/^[a-z0-9-]+$/.test(name)) err(`icons: bad name "${name}"`);
  if (!nonEmpty(body)) { err(`icons: "${name}" is empty`); continue; }
  if (/<script|<svg|on[a-z]+=|href=/i.test(body)) err(`icons: "${name}" has markup an icon must not carry`);
  for (const m of body.matchAll(/fill="([^"]*)"/g)) if (!['none', 'currentColor'].includes(m[1])) err(`icons: "${name}" fills with ${m[1]}`);
  for (const m of body.matchAll(/stroke="([^"]*)"/g)) if (!['none', 'currentColor'].includes(m[1])) err(`icons: "${name}" strokes with ${m[1]}`);
}

// ---------- triggerable ----------
const trig = readJson('data', 'triggerable.json');
if (!nonEmpty(trig.game) || !Array.isArray(trig.actions)) err('triggerable.json: needs "game" and "actions"');
const trigNames = new Set();
for (const t of trig.actions || []) {
  if (!nonEmpty(t.name) || !nonEmpty(t.category)) err(`triggerable.json: bad entry ${JSON.stringify(t)}`);
  if (trigNames.has(t.name)) err(`triggerable.json: ${t.name} listed twice`);
  trigNames.add(t.name);
}

// ---------- actions ----------
const doc = readJson('data', 'actions.json');
if (!Number.isInteger(doc.rev) || doc.rev < 1) err('actions.json: "rev" must be a positive integer');
const actions = Array.isArray(doc.actions) ? doc.actions : (err('actions.json: "actions" must be an array'), []);
const byId = new Map();
const phrases = new Map();
for (const a of actions) {
  const at = `actions: ${a.id || JSON.stringify(a).slice(0, 60)}`;
  for (const k of Object.keys(a)) if (!FIELDS.includes(k)) err(`${at}: unknown field "${k}"`);
  if (!nonEmpty(a.id) || !/^[A-Za-z0-9_]+$/.test(a.id)) err(`${at}: bad id`);
  if (byId.has(a.id)) err(`${at}: duplicate id`);
  byId.set(a.id, a);

  if (!nonEmpty(a.label)) err(`${at}: no label`);
  else if (a.label.length > LABEL_MAX) err(`${at}: label "${a.label}" is over ${LABEL_MAX} characters`);
  if (!nonEmpty(a.short)) err(`${at}: no short`);
  else if (a.short.length > SHORT_MAX) err(`${at}: short "${a.short}" is over ${SHORT_MAX} characters`);
  if (!a.i18n || typeof a.i18n !== 'object') err(`${at}: no i18n`);
  else for (const l of LANGS) if (!nonEmpty(a.i18n[l])) err(`${at}: no ${l} label`);

  if (!nonEmpty(a.icon)) err(`${at}: no icon`);
  else if (!icons[a.icon]) err(`${at}: icon "${a.icon}" is not in icons.json`);
  if (!CATS.includes(a.cat)) err(`${at}: cat "${a.cat}" is not one of ${CATS.join(', ')}`);
  if (!MODES.includes(a.mode)) err(`${at}: mode "${a.mode}"`);
  if (a.mode === 'timed' && !(Number.isInteger(a.ms) && a.ms > 0)) err(`${at}: a timed action needs ms`);
  if (a.mode !== 'timed' && a.ms !== undefined) err(`${at}: ms on a ${a.mode} action`);
  if (!TONES.includes(a.tone)) err(`${at}: tone "${a.tone}"`);
  // focus: the press needs Star Citizen in front even when the game takes it
  // (PROTOCOL §5). Every danger action has it implicitly; the flag names the others.
  if (a.focus !== undefined && a.focus !== true) err(`${at}: focus is true or absent`);

  if (typeof a.keys !== 'string') err(`${at}: keys must be a string ("" for none)`);
  else if (a.keys && !KEYS.test(a.keys)) err(`${at}: keys "${a.keys}" is not in SpoolUp's key format`);
  if (a.profileKey !== undefined) {
    if (!nonEmpty(a.profileKey) || !KEYS.test(a.profileKey)) err(`${at}: bad profileKey "${a.profileKey}"`);
    if (a.keys) err(`${at}: profileKey set although the game has a default key`);
  }
  if (!nonEmpty(a.map)) err(`${at}: no map`);

  if (a.trigger !== undefined && a.trigger !== true) err(`${at}: trigger is true or absent`);
  if (a.trigger && !trigNames.has(a.id)) err(`${at}: trigger set but the game does not list it as triggerable`);
  if (!a.trigger && !a.keys && !a.profileKey) warnings.push(`${a.id}: no trigger, no default key, no profile key (only the player's own bind reaches it)`);

  if (a.state !== undefined) {
    const s = a.state;
    if ('assumed' in s) {
      if (!nonEmpty(s.assumed)) err(`${at}: state.assumed must name a group`);
      for (const k of Object.keys(s)) if (!['assumed', 'set'].includes(k)) err(`${at}: state.${k} with assumed`);
      if ('set' in s && typeof s.set !== 'boolean') err(`${at}: state.set must be true or false`);
    } else {
      const kind = STATE[s.path];
      if (!kind) err(`${at}: state path "${s.path}" is not in the PROTOCOL section 4 tree`);
      if (!Array.isArray(s.on) || !s.on.length) err(`${at}: state.on must be a non-empty array`);
      for (const k of Object.keys(s)) if (!['path', 'on', 'na'].includes(k)) err(`${at}: state.${k}`);
      if (kind) for (const v of [...(s.on || []), ...(s.na || [])]) if (!fits(kind, v)) err(`${at}: ${s.path} never holds ${JSON.stringify(v)}`);
    }
  }
  if (a.common !== undefined && a.common !== true) err(`${at}: common is true or absent`);
  if (a.voice !== undefined) {
    if (!Array.isArray(a.voice) || !a.voice.length) err(`${at}: voice must be a non-empty array`);
    else for (const v of a.voice) {
      if (!nonEmpty(v) || v !== v.toLowerCase().trim()) err(`${at}: voice phrase "${v}" must be lowercase text`);
      if (phrases.has(v)) err(`${at}: voice phrase "${v}" also presses ${phrases.get(v)}`);
      phrases.set(v, a.id);
    }
  }
}
// Pairs, after every id is known.
for (const a of actions) {
  if (a.pair === undefined) continue;
  const at = `actions: ${a.id}`;
  for (const side of ['on', 'off']) {
    const id = a.pair[side];
    if (!byId.has(id)) err(`${at}: pair.${side} "${id}" is not in the catalog`);
    if (id === a.id) err(`${at}: pairs with itself`);
  }
  if (a.pair.on === a.pair.off) err(`${at}: pair.on and pair.off are the same`);
  for (const k of Object.keys(a.pair)) if (!['on', 'off'].includes(k)) err(`${at}: pair.${k}`);
}
for (const name of trigNames) {
  const a = byId.get(name);
  if (!a) err(`actions: triggerable ${name} is missing`);
  else if (a.trigger !== true) err(`actions: ${name} is triggerable but lacks trigger: true`);
}
// Deterministic order: by category, then id.
for (let i = 1; i < actions.length; i++) {
  const p = actions[i - 1], c = actions[i];
  const d = CATS.indexOf(p.cat) - CATS.indexOf(c.cat);
  if (d > 0 || (d === 0 && p.id > c.id)) { err(`actions: not sorted by cat then id at ${c.id}`); break; }
}

// ---------- UI strings ----------
const ui = readJson('data', 'i18n.json');
const keys = Object.keys(ui.es || {});
for (const l of LANGS) {
  if (!ui[l]) { err(`i18n.json: no "${l}"`); continue; }
  for (const k of keys) if (!nonEmpty(ui[l][k])) err(`i18n.json: ${l} lacks "${k}"`);
  for (const k of Object.keys(ui[l])) if (!keys.includes(k)) err(`i18n.json: ${l} has "${k}", es does not`);
}

// ---------- report ----------
const count = (f) => actions.filter(f).length;
console.log(`actions ${actions.length}: triggerable ${count((a) => a.trigger)}, ` +
  `real state ${count((a) => a.state && a.state.path)}, assumed state ${count((a) => a.state && a.state.assumed)}, ` +
  `keys only ${count((a) => !a.trigger && (a.keys || a.profileKey))}, ` +
  `default key ${count((a) => a.keys)}, profile key ${count((a) => a.profileKey)}, unreachable ${warnings.length}`);
console.log(`icons ${Object.keys(icons).length}, triggerable list ${trigNames.size}, UI strings ${keys.length}`);
for (const w of warnings) console.log(`warning: ${w}`);
for (const e of errors) console.error(`error: ${e}`);
if (errors.length) { console.error(`${errors.length} error(s)`); process.exit(1); }
console.log('ok');
