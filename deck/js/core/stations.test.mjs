// Following the game: node --no-warnings deck/js/core/stations.test.mjs
import assert from "node:assert/strict";
import { mock } from "node:test";

mock.timers.enable({ apis: ["Date", "setTimeout"], now: 1_000_000 });
globalThis.document = { documentElement: { dataset: {} }, hidden: false };
globalThis.localStorage = { getItem: () => null, setItem() {}, removeItem() {} };
const { createStations } = await import("./stations.js");

const json = { stations: [
  { id: "fly", label: "Fly", prio: 1, context: { path: "me.role", op: "eq", value: "pilot" } },
  { id: "fight", label: "Fight", prio: 5, context: { path: "ship.ann.hit", op: "eq", value: true } },
  { id: "systems", label: "Systems" },
] };
let changed = () => {};
const store = { state: { me: { role: "pilot" }, ship: { ann: { hit: false } } }, on(p, fn) { changed = fn; } };
const s = createStations({ store, settings: { get: (k) => k === "follow", on() {} }, send() {} });
const hit = (on) => { store.state.ship.ann.hit = on; changed(); mock.timers.tick(800); };
s.load(json);
mock.timers.tick(800);

hit(true);
assert.equal(s.current.id, "fight", "a hit opens FIGHT");
hit(false);
assert.equal(s.current.id, "fly", "and the deck goes back after");
s.select("systems");
hit(true);
assert.equal(s.current.id, "systems", "a hit right after a tap leaves the picked station");
hit(false);
mock.timers.tick(10_000);
hit(true);
assert.equal(s.current.id, "fight", "later the deck follows again");
console.log("ok   stations: a picked station holds, then the deck follows the game again");
