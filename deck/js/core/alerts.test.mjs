// node deck/js/core/alerts.test.mjs — silence vs dismiss (alerts.js).
import assert from "node:assert/strict";
globalThis.document ??= { documentElement: { dataset: {}, lang: "en" }, hidden: false, addEventListener() {} };
globalThis.navigator ??= { language: "en" };
const { createAlerts } = await import("./alerts.js");

const settings = { get: () => undefined, on: () => () => {} };
const sent = [];
const a = createAlerts({ settings, send: (m) => sent.push(m) });
const raised = [];
a.on("raise", (x) => raised.push(x.id));
const find = (id) => a.list().find((x) => x.id === id);

a.set({ id: "misl", key: "missile", sev: "warning", on: true, text: "MISSILE", at: 1, ttl: 0 });
a.set({ id: "hit", key: "hit", sev: "caution", on: true, text: "HIT", at: 2, ttl: 60000 });
assert.deepEqual(raised, ["misl", "hit"]);
assert.equal(find("misl").latched, true);
assert.equal(find("hit").latched, false);
assert.equal(a.loud(), "warning");

// silence: stays listed, quiet
a.silence("misl");
assert.equal(find("misl").silenced, true);
assert.equal(a.top(), "warning");
assert.equal(a.loud(), "caution");
assert.equal(sent.length, 0, "silence is local");

// dismissing a latched alert while it holds silences it instead
a.set({ id: "misl", key: "missile", sev: "warning", on: false });
a.set({ id: "misl", key: "missile", sev: "warning", on: true, text: "MISSILE", at: 3, ttl: 0 });
assert.equal(find("misl").silenced, false, "it came back: loud again");
a.ack("misl");
assert.ok(find("misl"), "a latched alert stays");
assert.equal(find("misl").silenced, true);
assert.equal(sent.length, 0);

// dismissing a momentary alert removes it and tells the core
a.ack("hit");
assert.equal(find("hit"), undefined);
assert.deepEqual(sent, [{ t: "ack-alert", id: "hit" }]);

// getting worse makes it loud again
a.set({ id: "misl", key: "missile", sev: "critical", on: true, text: "MISSILE", at: 4, ttl: 0 });
assert.equal(find("misl").silenced, false);
assert.equal(a.loud(), "critical");
console.log("ok   alerts: silence keeps an alert listed and quiet; dismiss removes momentary ones, silences latched ones; back or worse is loud again");
