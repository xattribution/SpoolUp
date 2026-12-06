// Checks data/sc-api-actions.json, SpoolUp's table of the game actions it may send through
// the game link (gamelink.js) and the ones that stay on keys:
//
// - every action is in data/sc-actions-4.10.json under the map the table names;
// - every action has a route, "api" or "keys", and one on keys says why;
// - an action marked "hold" goes by action (a hold on keys is an ordinary key hold);
// - eject, self-destruct, engage quantum and emergency exit are on keys, whatever else
//   changes: they are never sent as actions.
//
// Then it says how many of layouts/hud.json's buttons would go by action.
//
//   node tools/check-api-actions.js
"use strict";
const fs = require("fs");
const path = require("path");

const ROOT = path.join(__dirname, "..");
const read = (rel) => JSON.parse(fs.readFileSync(path.join(ROOT, rel), "utf8"));
const table = read("data/sc-api-actions.json");
const game = new Set(read("data/sc-actions-4.10.json").actions.map((a) => `${a.map}/${a.name}`));

const NEVER = ["v_eject", "v_self_destruct", "v_toggle_qdrive_engagement", "v_emergency_exit"];
const WHY = ["danger", "failed", "map"];
const problems = [];
const fail = (msg) => problems.push(msg);

const actions = table.actions && typeof table.actions === "object" && !Array.isArray(table.actions) ? table.actions : null;
if (!actions) fail("data/sc-api-actions.json has no \"actions\" object.");
for (const [name, row] of Object.entries(actions || {})) {
  if (!/^[A-Za-z0-9_]{1,80}$/.test(name)) { fail(`${name}: not an action name.`); continue; }
  if (!row || typeof row !== "object") { fail(`${name}: not an entry.`); continue; }
  if (typeof row.map !== "string" || !game.has(`${row.map}/${name}`)) fail(`${name}: not in data/sc-actions-4.10.json under "${row.map}".`);
  if (row.route !== "api" && row.route !== "keys") fail(`${name}: "route" must be "api" or "keys".`);
  if (row.route === "keys" && !WHY.includes(row.why)) fail(`${name}: an action on keys says why (${WHY.join(", ")}).`);
  if (row.route === "api" && row.why !== undefined) fail(`${name}: "why" is for actions on keys.`);
  if (row.hold !== undefined && row.hold !== true) fail(`${name}: "hold" is true or left out.`);
  if (row.hold && row.route !== "api") fail(`${name}: an action with "hold" goes by action.`);
}
for (const name of NEVER) {
  const row = actions && actions[name];
  if (!row || row.route !== "keys" || row.why !== "danger") fail(`${name} must stay on keys ("why": "danger").`);
}

// The buttons of the main layout, to say what the table means for a player.
const buttons = [];
(function collect(node) {
  if (Array.isArray(node)) { node.forEach(collect); return; }
  if (!node || typeof node !== "object") return;
  if (typeof node.id === "string" && typeof node.keys === "string") buttons.push(node);
  for (const v of Object.values(node)) if (v && typeof v === "object") collect(v);
})(read("layouts/hud.json"));
const listed = buttons.filter((b) => actions && Object.prototype.hasOwnProperty.call(actions, b.scAction));
const byApi = listed.filter((b) => actions[b.scAction].route === "api");
// The server sends a tap only for a plain tap button and a hold only for a "hold" action
// (route() in server.js); anything else would press keys although the table says api.
for (const b of byApi) {
  const hold = actions[b.scAction].hold === true;
  if (b.mode === "hold" ? !hold : b.mode !== "tap" || b.ms || b.voiceMs) fail(`layouts/hud.json: ${b.id} (${b.scAction}) is a ${b.ms ? "timed" : b.mode} button, which presses keys.`);
}

if (problems.length) {
  for (const p of problems) console.error(`✗ ${p}`);
  console.error(`${problems.length} problem${problems.length === 1 ? "" : "s"} in data/sc-api-actions.json.`);
  process.exit(1);
}
const all = Object.values(actions);
const api = all.filter((a) => a.route === "api").length;
console.log(`Game link actions: ${all.length} in the table, ${api} by action and ${all.length - api} on keys. `
  + `layouts/hud.json: ${listed.length} of ${buttons.length} buttons name one; ${byApi.length} would go by action `
  + `(${byApi.filter((b) => b.mode === "hold").length} of them a hold) and ${listed.length - byApi.length} stay on keys.`);
