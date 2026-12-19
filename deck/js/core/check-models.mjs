// node deck/js/core/check-models.mjs — the catalog, the stations and the widget models agree.
// Loads data/actions.json, data/stations.json and every widget model, and fails on:
//   - an action id a model or a station names that the catalog doesn't have
//   - an assumed group a model or the demo reads that no catalog action keeps
//   - a state path (model `paths`, catalog `state.path`) that isn't in PROTOCOL §4's tree
//   - a widget kind in stations.json without a model
//   - an action marked `common` that neither the quick bar nor a station offers (one tap away)
// Prints a short summary; exits 1 on any problem.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.join(here, "..", "..", "..");
const json = (p) => JSON.parse(fs.readFileSync(path.join(repo, p), "utf8"));

// The models run in the browser; give them the little they touch at import.
globalThis.document ??= { documentElement: { dataset: {}, lang: "en" }, hidden: false, addEventListener() {} };
globalThis.window ??= { addEventListener() {} };
globalThis.navigator ??= { language: "en" };

const { widgetKinds, widgetDef, createModel } = await import("../widgets/index.js");

const problems = [];
const bad = (m) => problems.push(m);

// ---- PROTOCOL §4: the state tree, read from the doc itself ----
function protocolTree() {
  const doc = fs.readFileSync(path.join(repo, "docs", "PROTOCOL.md"), "utf8");
  const sec = doc.slice(doc.indexOf("## 4. State"));
  const block = sec.slice(sec.indexOf("```") + 3, sec.indexOf("```", sec.indexOf("```") + 3));
  const paths = new Set();
  let root = null, lastKey = null;
  for (const raw of block.split("\n")) {
    if (!raw.trim()) continue;
    if (!/^\s/.test(raw)) { root = raw.trim().split(/\s+/)[0]; paths.add(root); lastKey = null; continue; }
    let line = raw.trim().replace(/\([^)]*\)/g, "").replace(/"[^"]*"/g, "");
    // "each -1 not fitted…" / "plus lamp" continue the key above
    const plus = line.match(/\bplus\s+([a-zA-Z]\w*)/);
    if (plus && lastKey) { paths.add(`${root}.${lastKey}.${plus[1]}`); continue; }
    if (/^each\b/.test(line)) continue;
    // key {a, b, c} → key.a …   key [{a, b}] → key (a list travels whole)   key → key
    const re = /([a-zA-Z]\w*)\s*(\[?\{([^}]*)\}\]?)?/g;
    let m;
    while ((m = re.exec(line))) {
      const k = m[1];
      if (["null", "true", "false", "bool", "object", "toggle", "group", "names", "outermost", "first", "unix", "ms", "if", "none", "not", "when", "in", "a", "vehicle", "until", "character", "exists", "without", "weapon", "controls", "each", "plus"].includes(k)) continue;
      paths.add(`${root}.${k}`); lastKey = k;
      if (m[3] && !m[2].startsWith("[")) for (const sub of m[3].match(/[a-zA-Z]\w*/g) || []) paths.add(`${root}.${k}.${sub}`);
    }
  }
  return paths;
}
const tree = protocolTree();
const DECK_PATHS = ["deck.link", "deck.latency", "deck.pc", "deck.core"]; // the deck's own branch of its store
function inTree(p) {
  if (DECK_PATHS.includes(p) || p === "deck") return true;
  if (p.startsWith("assumed")) return true; // checked against the catalog below
  // a list travels whole: anything below a list path is in it
  const parts = p.split(".");
  for (let i = parts.length; i > 0; i--) if (tree.has(parts.slice(0, i).join("."))) return i === parts.length || LISTS.has(parts.slice(0, i).join("."));
  return false;
}
const LISTS = new Set(["me.loc.path", "ship.shields.faces", "weapons.list"]);

// ---- the catalog ----
const catalogJson = json("data/actions.json");
const catalog = new Map((catalogJson.actions || catalogJson).map((a) => [a.id, a]));
const groups = new Set();
for (const a of catalog.values()) {
  const st = a.state;
  if (!st) continue;
  if (st.assumed) groups.add(st.assumed);
  if (st.path && !inTree(st.path)) bad(`catalog ${a.id}: state.path ${st.path} is not in PROTOCOL §4`);
  if ("set" in (st || {}) && !st.assumed) bad(`catalog ${a.id}: state.set without an assumed group`);
}
for (const a of catalog.values()) for (const [k, id] of Object.entries(a.pair || {})) if (!catalog.has(id)) bad(`catalog ${a.id}: pair.${k} ${id} is not in the catalog`);

// ---- models ----
const stationsJson = json("data/stations.json");
const kinds = new Set(widgetKinds());
const fakeStore = { get: () => undefined, on: () => () => {}, state: {} };
const fakeActions = { get: (id) => catalog.get(id) || { id, missing: true }, state: () => ({}), on: () => () => {}, press() {}, hold: () => () => {}, commit() {} };
const used = new Map(); // action id → where

function checkPaths(kind, def) {
  for (const p of def.paths || []) {
    if (p.startsWith("assumed.")) { const g = p.slice(8); if (!groups.has(g)) bad(`model ${kind}: reads assumed.${g}, but no catalog action keeps that group (have: ${[...groups].join(", ")})`); }
    else if (!inTree(p)) bad(`model ${kind}: path ${p} is not in PROTOCOL §4`);
  }
  // derive() reads paths too: run it against a recording getter
  const seen = new Set();
  const get = (p) => { seen.add(p); return undefined; };
  try { def.derive && def.derive(get, {}, { actions: {}, value: {} }); } catch { /* with nothing known some derive() bail early */ }
  for (const p of seen) {
    if (p.startsWith("assumed.")) { const g = p.slice(8); if (!groups.has(g)) bad(`model ${kind}: derive reads assumed.${g}, but no catalog action keeps that group`); }
    else if (!inTree(p)) bad(`model ${kind}: derive reads ${p}, not in PROTOCOL §4`);
  }
}
for (const kind of kinds) checkPaths(kind, widgetDef(kind));

let widgets = 0;
for (const st of stationsJson.stations) {
  for (const spec of st.widgets || []) {
    widgets++;
    if (!kinds.has(spec.kind)) { bad(`station ${st.id}: widget kind "${spec.kind}" has no model`); continue; }
    for (const id of spec.actions || []) if (!catalog.has(id)) bad(`station ${st.id} ${spec.kind}: action ${id} is not in the catalog`);
    const model = createModel(spec.kind, spec, { store: fakeStore, actions: fakeActions });
    for (const [key, a] of Object.entries(model.actions)) {
      if (!catalog.has(a.id)) bad(`station ${st.id} ${spec.kind}: model action ${key} → ${a.id} is not in the catalog`);
      used.set(a.id, `${st.id}/${spec.kind}`);
    }
    model.destroy();
  }
  if (st.context) for (const p of JSON.stringify(st.context).match(/"path":"([^"]+)"/g) || []) { const x = p.slice(8, -1); if (!inTree(x)) bad(`station ${st.id}: context path ${x} is not in PROTOCOL §4`); }
}

// ---- reach: every action marked common is one tap away ----
// On the quick bar (seated or on foot, master mode included), or on a station's widgets
// (picking the station is the one tap; WORK's tools count, the tab follows the operator mode).
const reach = new Set();
const qb = stationsJson.quickbar || {};
for (const id of [...(qb.seat || []), ...(qb.foot || [])]) { if (!catalog.has(id)) bad(`quickbar: ${id} is not in the catalog`); reach.add(id); }
{
  const m = createModel("quickbar", { kind: "quickbar", ...qb }, { store: fakeStore, actions: fakeActions });
  // the operator modes sit behind the selector (two taps): they don't count here
  for (const [k, a] of Object.entries(m.actions)) if (!k.startsWith("op.")) reach.add(a.id);
  m.destroy();
}
for (const id of used.keys()) reach.add(id);
for (const tab of ["mining", "salvage", "scanning"]) {
  const m = createModel(tab, { kind: tab }, { store: fakeStore, actions: fakeActions });
  for (const a of Object.values(m.actions)) reach.add(a.id);
  m.destroy();
}
const common = [...catalog.values()].filter((a) => a.common).map((a) => a.id);
for (const id of common) if (!reach.has(id)) bad(`reach: ${id} is marked common but no station or the quick bar offers it`);

// ---- the demo's assumed groups ----
const demo = fs.readFileSync(path.join(here, "demo.js"), "utf8");
for (const m of demo.matchAll(/assumed(?:\["([^"]+)"\]|\.([a-zA-Z][\w]*))/g)) {
  const g = m[1] || m[2];
  if (!groups.has(g)) bad(`demo: sets assumed ${g}, but no catalog action keeps that group`);
}

if (problems.length) {
  console.log(problems.map((p) => "FAIL " + p).join("\n"));
  console.log(`${problems.length} problem(s)`);
  process.exit(1);
}
console.log(`ok: ${catalog.size} actions, ${groups.size} assumed groups, ${kinds.size} widget kinds, ${stationsJson.stations.length} stations / ${widgets} widgets, ${used.size} actions offered, ${tree.size} protocol paths, ${common.length} common actions within a tap`);
