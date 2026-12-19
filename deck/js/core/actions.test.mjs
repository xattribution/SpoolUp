// node deck/js/core/actions.test.mjs — the press paths of actions.js against a fake
// connection and a fake clock: tap = one act; hold = down + up; a confirm-style commit of a
// hold action = down, then up after its ms; any interruption sends the up; nothing doubles.
import assert from "node:assert/strict";

// actions.js runs in the browser: give it the little it touches.
const handlers = {};
globalThis.document = { documentElement: { dataset: {}, lang: "en" }, hidden: false, addEventListener: (e, f) => { (handlers["doc:" + e] ||= []).push(f); } };
globalThis.window = { addEventListener: (e, f) => { (handlers["win:" + e] ||= []).push(f); } };
const fire = (k) => (handlers[k] || []).forEach((f) => f());

const { createActions, COMMIT_MS } = await import("./actions.js");

function rig({ online = true } = {}) {
  const sent = [];
  let now = 0, seq = 0;
  const due = new Map();
  const timers = {
    set: (fn, ms) => { const id = ++seq; due.set(id, { at: now + ms, fn }); return id; },
    clear: (id) => due.delete(id),
  };
  const advance = (ms) => {
    const end = now + ms;
    for (;;) {
      const next = [...due.entries()].filter(([, t]) => t.at <= end).sort((a, b) => a[1].at - b[1].at)[0];
      if (!next) break;
      due.delete(next[0]); now = next[1].at; next[1].fn();
    }
    now = end;
  };
  const store = { state: { assumed: { "port-locks": true } } };
  const a = createActions({ send: (m) => { if (!online) return false; sent.push({ ...m, at: now }); return true; }, store, timers });
  a.load([
    { id: "tapper", mode: "tap" },
    { id: "v_toggle_qdrive_engagement", mode: "hold" },
    { id: "long", mode: "hold", ms: 1500 },
    { id: "v_eject", mode: "timed", ms: 600 },
    { id: "v_toggle_all_portlocks", state: { assumed: "port-locks" } },
    { id: "v_lock_all_ports", state: { assumed: "port-locks", set: true } },
    { id: "v_unlock_all_ports", state: { assumed: "port-locks", set: false } },
    { id: "cmd", state: { path: "ship.ifcs.command", on: [1], na: [-1] } },
  ]);
  const phases = (id) => sent.filter((m) => !id || m.id === id).map((m) => m.ph);
  return { a, sent, advance, phases, store };
}

let passed = 0;
const test = (name, fn) => { fn(); passed++; console.log("ok  ", name); };

test("tap is one act", () => {
  const { a, phases } = rig();
  a.press("tapper");
  assert.deepEqual(phases(), ["tap"]);
});

test("hold is down at the touch, up at the release, once", () => {
  const { a, phases } = rig();
  const rel = a.hold("v_toggle_qdrive_engagement");
  assert.deepEqual(phases(), ["down"]);
  rel(); rel();
  assert.deepEqual(phases(), ["down", "up"]);
});

test("two fingers on one hold action: one down, one up when the last lets go", () => {
  const { a, phases } = rig();
  const r1 = a.hold("v_toggle_qdrive_engagement"), r2 = a.hold("v_toggle_qdrive_engagement");
  r1();
  assert.deepEqual(phases(), ["down"]);
  r2();
  assert.deepEqual(phases(), ["down", "up"]);
});

test("commit of a hold action: down now, up after the default ms", () => {
  const { a, sent, advance, phases } = rig();
  a.commit("v_toggle_qdrive_engagement");
  assert.deepEqual(phases(), ["down"]);
  advance(COMMIT_MS - 1);
  assert.deepEqual(phases(), ["down"]);
  advance(1);
  assert.deepEqual(phases(), ["down", "up"]);
  assert.equal(sent[1].at - sent[0].at, COMMIT_MS);
  advance(5000);
  assert.deepEqual(phases(), ["down", "up"]);
});

test("commit uses the catalog's ms", () => {
  const { a, sent, advance } = rig();
  a.commit("long");
  advance(10000);
  assert.deepEqual(sent.map((m) => m.ph), ["down", "up"]);
  assert.equal(sent[1].at - sent[0].at, 1500);
});

test("commit of a timed or tap action is one tap (the core times it)", () => {
  const { a, advance, phases } = rig();
  a.commit("v_eject"); a.commit("tapper");
  advance(5000);
  assert.deepEqual(phases(), ["tap", "tap"]);
});

test("a second commit while the first is down is ignored", () => {
  const { a, advance, phases } = rig();
  a.commit("v_toggle_qdrive_engagement");
  advance(100);
  a.commit("v_toggle_qdrive_engagement");
  a.hold("v_toggle_qdrive_engagement")(); // a hold meanwhile adds no second down
  advance(5000);
  assert.deepEqual(phases(), ["down", "up"]);
  a.commit("v_toggle_qdrive_engagement"); // after it ended, a new gesture is a new press
  advance(5000);
  assert.deepEqual(phases(), ["down", "up", "down", "up"]);
});

for (const [why, go] of [["the page is hidden", () => { globalThis.document.hidden = true; fire("doc:visibilitychange"); globalThis.document.hidden = false; }],
  ["the window loses focus", () => fire("win:blur")], ["the page goes away", () => fire("win:pagehide")]]) {
  test(`interrupted when ${why}: the up goes at once, and only once`, () => {
    const { a, advance, phases } = rig();
    a.commit("v_toggle_qdrive_engagement");
    const rel = a.hold("long");
    advance(200);
    go();
    assert.deepEqual(phases("v_toggle_qdrive_engagement"), ["down", "up"]);
    assert.deepEqual(phases("long"), ["down", "up"]);
    advance(5000); rel();
    assert.deepEqual(phases("v_toggle_qdrive_engagement"), ["down", "up"]);
    assert.deepEqual(phases("long"), ["down", "up"]);
  });
}

test("the connection drops (releaseAll): up at once, the old release does nothing later", () => {
  const { a, advance, phases } = rig();
  const rel = a.hold("v_toggle_qdrive_engagement");
  a.releaseAll();
  assert.deepEqual(phases(), ["down", "up"]);
  const rel2 = a.hold("v_toggle_qdrive_engagement"); // a new touch
  rel(); // the old one lets go late: must not end the new hold
  assert.deepEqual(phases(), ["down", "up", "down"]);
  rel2();
  advance(1000);
  assert.deepEqual(phases(), ["down", "up", "down", "up"]);
});

test("the core released a commit: no up is sent later", () => {
  const { a, advance, phases } = rig();
  a.commit("v_toggle_qdrive_engagement");
  a.released("v_toggle_qdrive_engagement");
  advance(5000);
  assert.deepEqual(phases(), ["down"]);
});

test("offline: a press is refused, nothing is queued", () => {
  const { a, advance, sent } = rig({ online: false });
  a.press("tapper"); a.commit("v_toggle_qdrive_engagement");
  advance(5000);
  assert.equal(sent.length, 0);
});

test("assumed groups and explicit set actions", () => {
  const { a, store } = rig();
  // a plain toggle of an assumed group is momentary (the game never says); only the explicit
  // lock and unlock actions show the state they set
  assert.deepEqual([a.state("v_toggle_all_portlocks").on, a.state("v_lock_all_ports").on, a.state("v_unlock_all_ports").on], [null, true, false]);
  assert.equal(a.state("v_toggle_all_portlocks").stateless, true);
  assert.equal(a.state("v_lock_all_ports").assumed, true);
  store.state.assumed = {};
  assert.equal(a.state("v_lock_all_ports").on, null);
  assert.equal(a.state("v_lock_all_ports").known, false);
  store.state.ship = { ifcs: { command: -1 } };
  assert.equal(a.state("cmd").na, true);
  assert.equal(a.state("cmd").on, null);
});

console.log(`${passed} passed`);
