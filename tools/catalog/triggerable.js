#!/usr/bin/env node
// Refreshes data/triggerable.json, SpoolUp's snapshot of the actions Star Citizen lets a
// client trigger (the game's ListTriggerableActions answer), from the action list that comes
// with CIG's StarDeck (actions.toml):
//
//   node tools/catalog/triggerable.js <path to actions.toml> [--game 5.0]
//
// The core asks the running game for the real list at every connect; this snapshot only
// decides which catalog actions carry "trigger": true (and so count as reachable without a
// key). After a refresh, give every newly listed action an entry in data/actions.json and
// run node tools/catalog/check.js, which fails until each one has.

const fs = require('fs');
const path = require('path');

const args = process.argv.slice(2);
const gameAt = args.indexOf('--game');
const game = gameAt >= 0 ? args.splice(gameAt, 2)[1] : null;
const src = args[0];
if (!src) {
  console.error('Usage: node tools/catalog/triggerable.js <actions.toml> [--game <version>]');
  process.exit(1);
}

const out = path.join(__dirname, '..', '..', 'data', 'triggerable.json');
const old = JSON.parse(fs.readFileSync(out, 'utf8'));
const toml = fs.readFileSync(src, 'utf8');
const actions = [];
const re = /\[\[action\]\]\s*\nname\s*=\s*"([^"]+)"\s*\ncategory\s*=\s*"([^"]+)"/g;
for (let m; (m = re.exec(toml));) actions.push({ name: m[1], category: m[2] });
if (!actions.length) {
  console.error(`No [[action]] entries with a name and category in ${src}.`);
  process.exit(1);
}

const before = new Set(old.actions.map((a) => a.name));
const after = new Set(actions.map((a) => a.name));
fs.writeFileSync(out, `{\n  "game": ${JSON.stringify(game || old.game)},\n  "actions": [\n${
  actions.map((a) => `    ${JSON.stringify(a)}`).join(',\n')}\n  ]\n}\n`);
console.log(`data/triggerable.json: ${actions.length} actions`);
for (const n of after) if (!before.has(n)) console.log(`  new: ${n}`);
for (const n of before) if (!after.has(n)) console.log(`  gone: ${n}`);
