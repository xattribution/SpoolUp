// Tests for gamelink.js, the life of the game link, with made-up parts handed in: a
// transport that answers as the test says, definitions that are plain JSON, the real
// gamestate.js, and a clock the test moves. No socket is opened and nothing is decoded,
// so this checks only what gamelink.js itself decides: when to connect and where, what
// its state is called, and what an action's answer means for the press.
//   node --test tools/test-linklife.js
"use strict";
const assert = require("assert");
const { test } = require("node:test");
const gamelink = require("../gamelink");
const gamestate = require("../gamestate");

const tick = () => new Promise((resolve) => setImmediate(resolve));
const settle = async () => { for (let i = 0; i < 6; i++) await tick(); };
const HEALTH = "/grpc.health.v1.Health/Check";
const S = "/sc.game.telemetry.v1.GameTelemetryService/";

// A made-up world: which ports answer, how, and what the definitions look like.
function world(over = {}) {
  const w = {
    t: 1000000,
    settings: { liveState: true, gameActions: "keys" },
    game: { exe: "C:\\Games\\StarCitizen\\LIVE\\Bin64\\StarCitizen.exe", dir: "C:\\Games\\StarCitizen\\LIVE", channel: "LIVE" },
    facts: null,
    userPort: 0,
    env: {},
    listening: new Set([2942]),   // ports where something accepts the connection
    grpc: true,                   // and whether it answers as gRPC
    actions: true,                // the definitions have the two action calls
    requestFields: false,         // the stream's request is empty, as SpoolUp expects
    schemaError: "",
    list: [{ action_name: "v_lights", category: "lights_controller", holdable: false }, { action_name: "v_invoke_ping", category: "spaceship_radar", holdable: true }, { action_name: "v_eject", category: "seat_general", holdable: false }],
    answer: () => ({ handled: "yes", grpc: 0, body: Buffer.from(JSON.stringify({ status: "ok", message: "" })), why: "ok" }),
    opened: [], loads: [], calls: [], lamps: [], values: [], status: [], logs: [], links: [],
    ...over,
  };
  const schema = () => ({
    id: `id-${w.actions}`,
    generation: w.actions ? "B" : "A",
    methods: {
      TelemetryStream: { path: `${S}TelemetryStream`, input: "TelemetryStreamRequest", output: "TelemetryStreamResponse", stream: true },
      ...(w.actions ? {
        ListTriggerableActions: { path: `${S}ListTriggerableActions`, input: "ListTriggerableActionsRequest", output: "ListTriggerableActionsResponse" },
        TriggerGameAction: { path: `${S}TriggerGameAction`, input: "TriggerGameActionRequest", output: "TriggerGameActionResponse" },
      } : {}),
    },
    has: () => true,
    empty: (name) => !(name === "TelemetryStreamRequest" && w.requestFields),
    decode: (name, buf) => JSON.parse(buf.toString()),
    encode: (name, obj) => Buffer.from(JSON.stringify(obj)),
  });
  const sclocal = {
    open({ port }) {
      w.opened.push(port);
      const up = w.listening.has(port);
      const closers = [];
      const link = {
        port, closed: false, spoke: false, stream: null, unaries: [],
        ready: up ? Promise.resolve() : Promise.reject({ code: "ECONNREFUSED" }),
        grpc: () => link.spoke,
        async unary(path, body) {
          w.calls.push({ port, path, body: body.toString() });
          if (link.closed) return { handled: "no", grpc: null, body: null, why: "closed" };
          if (path === HEALTH) { link.spoke = w.grpc; return w.grpc ? { handled: "no", grpc: 12, body: null, why: "unimplemented" } : { handled: "unknown", grpc: null, body: null, why: "not-grpc 404" }; }
          if (path.endsWith("ListTriggerableActions")) return { handled: "yes", grpc: 0, body: Buffer.from(JSON.stringify({ actions: w.list })), why: "ok" };
          return w.answer(JSON.parse(body.toString()));
        },
        stream(path, body, handlers) {
          w.calls.push({ port, path, body: body.toString() });
          link.stream = { path, ...handlers, canceled: false };
          return { cancel() { link.stream.canceled = true; } };
        },
        close() { if (link.closed) return; link.closed = true; setImmediate(() => { for (const fn of closers) fn({ why: "closed-here" }); }); },
        onClose(fn) { closers.push(fn); },
        // The peer goes away.
        die(why = "ECONNRESET") { link.closed = true; for (const fn of closers) fn({ why }); },
      };
      link.ready.catch(() => {});
      if (!up) setImmediate(() => { link.closed = true; for (const fn of closers) fn({ why: "ECONNREFUSED" }); });
      w.links.push(link);
      return link;
    },
  };
  const scschema = {
    async load({ exe }) {
      w.loads.push(exe);
      if (w.whileLoading) await w.whileLoading();
      return w.schemaError ? { error: w.schemaError } : { schema: schema(), build: { size: 1, mtimeMs: 1, version: "4.10.201.48085" }, fromCache: false };
    },
  };
  w.link = gamelink.create({
    parts: { grpcwire: {}, scschema, sclocal, gamestate },
    settings: () => w.settings,
    game: () => w.game,
    logFacts: () => w.facts,
    userPort: () => w.userPort,
    cacheDir: "",
    table: { actions: { v_lights: { map: "lights_controller", route: "api" }, v_invoke_ping: { map: "spaceship_radar", route: "api", hold: true }, v_eject: { map: "seat_general", route: "keys", why: "danger" } } },
    fake: null,
    onLamps: (c) => w.lamps.push(c),
    onValues: (c) => w.values.push(c),
    onStatus: (s) => w.status.push(s),
    log: (text) => w.logs.push(text),
    now: () => w.t,
    env: w.env,
  });
  w.state = () => w.link.status().state;
  w.last = () => w.links[w.links.length - 1];
  // Time passes: the clock moves and the link looks again, as its timer would.
  w.pass = async (ms, step = 500) => { for (let left = ms; left > 0; left -= step) { w.t += Math.min(step, left); w.mock.timers.tick(500); await settle(); } };
  w.frame = (f) => { w.t += 60; w.last().stream.onMessage(Buffer.from(JSON.stringify(f))); };
  return w;
}
const VEHICLE = { vehicle: { state: { flight: { state: { is_landed: true, gear: "deployed" } }, power: { powerplants: true } } }, actor: { state: { locomotion: "seated", crew_role: "pilot" } } };
// Each test runs the link's own timer by hand.
const run = (name, over, fn) => test(name, async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const w = world(typeof over === "function" ? {} : over);
  w.mock = t.mock;
  try { await (typeof over === "function" ? over : fn)(w); } finally { w.link.stop(); }
});
const live = async (w) => { w.link.start(); await settle(); for (let i = 0; i < 4; i++) w.frame(VEHICLE); await settle(); };

run("off: with live state off and buttons on keys, nothing is opened", { settings: { liveState: false, gameActions: "keys" } }, async (w) => {
  w.link.start(); await w.pass(20000);
  assert.equal(w.state(), "off"); assert.deepEqual(w.opened, []); assert.deepEqual(w.loads, []);
  w.settings.liveState = true; w.link.again(); await settle();
  assert.equal(w.opened.length, 1);
});

run("no-game: nothing is tried while Star Citizen isn't running, and a growing log counts when no one can say", async (w) => {
  w.game = { exe: "", dir: "", channel: "" };
  w.link.start(); await w.pass(20000);
  assert.equal(w.state(), "no-game"); assert.deepEqual(w.opened, []);
  w.game = { exe: null, dir: "C:\\SC\\LIVE", channel: "LIVE" };
  w.facts = { service: "unknown", port: 0, enabledBy: "", grewAt: w.t - 120000 };
  await w.pass(5000);
  assert.equal(w.state(), "no-game", "a log that stopped growing two minutes ago");
  w.facts.grewAt = w.t; await w.pass(1000);
  assert.equal(w.opened.length, 1);
  assert.equal(w.loads[0], require("path").join("C:\\SC\\LIVE", "Bin64", "StarCitizen.exe"));
});

run("ports: the log's, the file's, the environment's, then 2942; three refusals each; only numbers pass", async (w) => {
  w.listening = new Set();
  w.facts = { service: "running", port: 3111, enabledBy: "cfg", grewAt: w.t };
  w.userPort = 3222; w.env.GRPC_CLIENT_SERVER_PORT = "3333";
  w.link.start(); await w.pass(60000);
  assert.deepEqual(w.opened.slice(0, 15), [3111, 3111, 3111, 3222, 3222, 3222, 3333, 3333, 3333, 2942, 2942, 2942, 3111, 3111, 3111]);
  assert.equal(w.state(), "connecting", "the log says the service runs: keep trying");
  assert.deepEqual(w.loads, [], "the exe isn't read before the port has answered");
  const v = world({ listening: new Set(), userPort: 80, env: { GRPC_CLIENT_SERVER_PORT: "evil.example:2942" }, facts: { service: "unknown", port: 99999, enabledBy: "" } });
  v.mock = w.mock; v.link.start(); await v.pass(30000); v.link.stop();
  assert.deepEqual([...new Set(v.opened)], [2942]);
});

// docs/GAMELINK.md, "From a frame to a lamp", step 3. 50051 is where gRPC programs listen
// by default, and where early guides moved the game's service: SpoolUp goes there when
// the player's own setting says so, and not otherwise.
run("the service was never turned on: only the game's own port is tried, and the exe stays unread whatever speaks gRPC elsewhere", async (w) => {
  w.listening = new Set([50051, 50052, 8080]);
  w.facts = { service: "unknown", port: 0, enabledBy: "", grewAt: w.t };
  w.link.start(); await w.pass(300000, 1000);
  assert.deepEqual([...new Set(w.opened)], [2942]);
  assert.deepEqual(w.loads, []);
  assert.ok(!w.calls.length, "nothing was asked of anyone");
  assert.equal(w.state(), "not-enabled");
  // The player moves the service there themselves: now it is the game's port.
  w.userPort = 50051; w.link.again(); await w.pass(15000);
  assert.ok(w.opened.includes(50051));
  assert.deepEqual(w.loads, [w.game.exe]);
});

run("how often: every 3 s for a minute, then every 10 s, and every 60 s while the build offers no service", async (w) => {
  w.listening = new Set();
  w.link.start(); await w.pass(60000);
  const first = w.opened.length;
  assert.ok(first >= 19 && first <= 21, `${first} tries in the first minute`);
  await w.pass(60000);
  assert.ok(w.opened.length - first >= 5 && w.opened.length - first <= 7, `${w.opened.length - first} tries in the second`);
  w.facts = { service: "none", port: 0, enabledBy: "", grewAt: w.t };
  await w.pass(10000);
  assert.equal(w.state(), "no-service");
  const before = w.opened.length;
  await w.pass(180000, 5000);
  assert.ok(w.opened.length - before <= 4, `${w.opened.length - before} tries in three minutes`);
});

run("not-enabled after three refusals with no sign in the log; connecting while the log shows it was switched on", async (w) => {
  w.listening = new Set();
  w.facts = { service: "unknown", port: 0, enabledBy: "", grewAt: w.t };
  w.link.start(); await w.pass(4000);
  assert.equal(w.state(), "connecting");
  await w.pass(6000);
  assert.equal(w.state(), "not-enabled");
  w.facts.enabledBy = "env"; await w.pass(4000);
  assert.equal(w.state(), "connecting");
});

run("something else on the port: not counted as the game, the exe stays unread, the next port gets its turn", { grpc: false }, async (w) => {
  w.userPort = 3222; w.listening = new Set([3222, 2942]);
  w.link.start(); await w.pass(12000);
  assert.deepEqual(w.loads, []);
  assert.ok(w.opened.includes(3222) && w.opened.includes(2942), `tried: ${w.opened.join(" ")}`);
  assert.ok(["connecting", "not-enabled"].includes(w.state()));
  assert.equal(w.link.status().port, 0);
  assert.ok(!w.calls.some((c) => c.path.includes("TelemetryStream")));
});

run("waiting, then live: one stream with an empty request; lamps and readouts come through; quiet is waiting again", async (w) => {
  w.link.start(); await settle();
  assert.equal(w.state(), "waiting");
  assert.deepEqual(w.calls.map((c) => [c.path, c.body]), [[HEALTH, ""], [`${S}TelemetryStream`, ""]]);
  assert.deepEqual(w.loads, [w.game.exe]);
  assert.deepEqual(w.link.lamps(), {});
  for (let i = 0; i < 4; i++) w.frame(VEHICLE);
  assert.equal(w.state(), "live");
  assert.deepEqual(w.link.lamps(), { gear: true, vtol: null, power: true, "weapons-power": false, "thruster-power": false, "shield-power": false });
  assert.equal(w.lamps[0].gear, true);
  assert.equal(w.link.values().seat, "pilot");
  assert.ok(w.values.some((c) => c.set.seat === "pilot"));
  const s = w.link.status();
  assert.deepEqual([s.channel, s.build, s.generation, s.port, s.actions, s.external], ["LIVE", "4.10.201.48085", "B", 2942, "off", false]);
  for (let i = 0; i < 80; i++) w.frame(VEHICLE);
  await w.pass(5000);
  assert.ok(w.link.status().hz > 0);
  assert.equal(w.state(), "waiting", "no frame for 3 s");
  assert.equal(w.link.lamps().gear, null, "and what it read is unknown, not off");
  w.frame(VEHICLE);
  assert.equal(w.state(), "live");
  assert.equal(w.opened.length, 1, "all on one connection");
  w.last().stream.onMessage(Buffer.from("not json")); // a broken frame is dropped
  assert.equal(w.state(), "live");
});

run("the connection goes: the lamps leave, the state says so, and a new one is tried after 3 s", async (w) => {
  await live(w);
  w.lamps.length = 0;
  w.last().die();
  await settle();
  assert.deepEqual(w.link.lamps(), {});
  assert.deepEqual(w.lamps[0], { gear: undefined, vtol: undefined, power: undefined, "weapons-power": undefined, "thruster-power": undefined, "shield-power": undefined });
  assert.equal(w.state(), "connecting");
  assert.equal(w.opened.length, 1);
  await w.pass(2500); assert.equal(w.opened.length, 1);
  await w.pass(1000); assert.equal(w.opened.length, 2);
  assert.equal(w.state(), "waiting");
});

run("refused (status 7 or 16), unsupported (a request with fields) and no-schema give up for a minute, and the exe isn't read again", async (w) => {
  w.link.start(); await settle();
  w.last().stream.onEnd({ grpc: 16, why: "status 16" }); await settle();
  assert.equal(w.state(), "refused");
  await w.pass(30000); assert.equal(w.opened.length, 1);
  w.requestFields = true;
  await w.pass(31000);
  assert.equal(w.state(), "unsupported");
  assert.ok(!w.calls.slice(2).some((c) => c.path.includes("TelemetryStream")), "nothing is guessed");
  w.requestFields = false; w.schemaError = "not-found";
  await w.pass(61000);
  assert.equal(w.state(), "no-schema");
  const reads = w.loads.length;
  await w.pass(180000, 5000);
  assert.equal(w.loads.length, reads, "the same exe isn't scanned again within ten minutes");
  assert.equal(w.state(), "no-schema");
});

run("live state off with actions on: the connection stays, the lamps go back to the presses, frames aren't shown", { settings: { liveState: true, gameActions: "auto" } }, async (w) => {
  await live(w);
  assert.equal(w.link.lamps().gear, true);
  w.settings.liveState = false; w.link.again(); await settle();
  assert.deepEqual(w.link.lamps(), {}); assert.deepEqual(w.link.values(), {});
  assert.equal(w.lamps[w.lamps.length - 1].gear, undefined);
  const n = w.lamps.length;
  for (let i = 0; i < 5; i++) w.frame(VEHICLE);
  assert.equal(w.lamps.length, n);
  assert.equal(w.state(), "live"); assert.equal(w.opened.length, 1);
  assert.ok(w.link.action("v_lights"), "actions still work");
});

run("actions: listed after the first frame, only when asked for, and only what SpoolUp's table sends", { settings: { liveState: true, gameActions: "keys" } }, async (w) => {
  await live(w);
  assert.ok(!w.calls.some((c) => c.path.includes("Actions")), "with keys the list isn't asked for");
  assert.equal(w.link.action("v_lights"), null);
  assert.deepEqual(await w.link.trigger("v_lights"), { result: "nothing", status: "not-listed" });
  assert.ok(!w.calls.some((c) => c.path.includes("TriggerGameAction")));
  w.settings.gameActions = "auto"; w.link.again(); w.frame(VEHICLE); await settle();
  const s = w.link.status();
  assert.deepEqual([s.actions, s.listed, s.usable], ["ready", 3, 2]);
  assert.deepEqual(w.link.action("v_lights"), { holdable: false });
  assert.deepEqual(w.link.action("v_invoke_ping"), { holdable: true });
  assert.equal(w.link.action("v_eject"), null, "listed by the game, kept on keys by the table");
  assert.equal(w.link.action("v_made_up"), null);
  assert.equal(w.link.action("constructor"), null);
  assert.equal(w.calls.filter((c) => c.path.includes("ListTriggerableActions")).length, 1);
  w.settings.gameActions = "keys"; w.link.again();
  assert.equal(w.link.action("v_lights"), null);
  assert.equal(w.link.status().actions, "off");
});

run("an action's answer: one request, and keys may follow only when the game says it did nothing", { settings: { liveState: true, gameActions: "auto" } }, async (w) => {
  await live(w);
  const sent = () => w.calls.filter((c) => c.path.includes("TriggerGameAction"));
  const say = (status) => () => ({ handled: "yes", grpc: 0, body: Buffer.from(JSON.stringify({ status, message: "x".repeat(200) })), why: "ok" });
  for (const [status, result] of [["ok", "ok"], ["failed", "nothing"], ["filtered", "nothing"], ["map_inactive", "inactive"], ["rate_limited", "limited"]]) {
    w.answer = say(status);
    const before = sent().length;
    assert.deepEqual(await w.link.trigger("v_lights"), { result, status }, status);
    assert.equal(sent().length, before + 1, `${status}: exactly one request`);
  }
  assert.deepEqual(JSON.parse(sent()[0].body), { action_name: "v_lights" }, "no hold_ms unless asked");
  assert.ok(!w.logs.some((l) => l.includes("x".repeat(41))), "the game's own text is cut to 40 characters");
  // Text from the game is cut to letters, digits, space, _ and -, as everywhere else.
  w.logs.length = 0;
  w.answer = () => ({ handled: "yes", grpc: 0, body: Buffer.from(JSON.stringify({ status: "failed", message: `@ui {"t":"ready"} <b>'quoted'</b>\r\n${"A".repeat(100)}` })), why: "ok" });
  await w.link.trigger("v_lights");
  const said = w.logs.filter((l) => l.startsWith("Game connection: v_lights:"));
  assert.equal(said.length, 1);
  assert.match(said[0], /^Game connection: v_lights: [A-Za-z0-9 _-]{1,40}$/);
  // A hold: sent with how long, and an action the game won't hold isn't holdable again.
  w.answer = say("hold_not_allowed");
  assert.deepEqual(await w.link.trigger("v_invoke_ping", { holdMs: 812.4 }), { result: "nothing", status: "hold_not_allowed" });
  assert.deepEqual(JSON.parse(sent()[sent().length - 1].body), { action_name: "v_invoke_ping", hold_ms: 812 });
  assert.deepEqual(w.link.action("v_invoke_ping"), { holdable: false });
  // An unknown action leaves this connection's list.
  w.answer = say("unknown_action");
  assert.deepEqual(await w.link.trigger("v_invoke_ping"), { result: "nothing", status: "unknown_action" });
  assert.equal(w.link.action("v_invoke_ping"), null);
  assert.equal(w.link.status().usable, 1);
  // The transport proves it wasn't handled: nothing.
  w.answer = () => ({ handled: "no", grpc: null, body: null, why: "refused-stream" });
  assert.deepEqual(await w.link.trigger("v_lights"), { result: "nothing", status: "refused-stream" });
  assert.equal(w.link.status().actions, "ready");
  assert.equal(w.opened.length, 1);
});

for (const [name, answer] of [
  ["status 0", () => ({ handled: "yes", grpc: 0, body: Buffer.from(JSON.stringify({ status: "unspecified" })), why: "ok" })],
  ["a status SpoolUp doesn't know", () => ({ handled: "yes", grpc: 0, body: Buffer.from(JSON.stringify({ status: 99 })), why: "ok" })],
  // Names every object answers to must not pass for a row of the table.
  ["a status named constructor", () => ({ handled: "yes", grpc: 0, body: Buffer.from(JSON.stringify({ status: "CONSTRUCTOR" })), why: "ok" })],
  ["a status named __proto__", () => ({ handled: "yes", grpc: 0, body: Buffer.from('{"status":"__proto__"}'), why: "ok" })],
  ["an answer that doesn't decode", () => ({ handled: "yes", grpc: 0, body: Buffer.from("garbage"), why: "ok" })],
  ["a timeout", () => ({ handled: "unknown", grpc: null, body: null, why: "timeout" })],
  ["the socket closing", () => ({ handled: "unknown", grpc: null, body: null, why: "socket-closed" })],
]) {
  run(`${name}: unknown, no second request, and actions pause for 30 seconds whatever the game lists`, { settings: { liveState: true, gameActions: "auto" } }, async (w) => {
    await live(w);
    w.answer = answer;
    const sent = () => w.calls.filter((c) => c.path.includes("TriggerGameAction")).length;
    const verdict = await w.link.trigger("v_lights");
    assert.equal(verdict.result, "unknown");
    assert.equal(sent(), 1);
    assert.equal(w.link.status().actions, "paused");
    assert.equal(w.link.action("v_lights"), null);
    assert.deepEqual(await w.link.trigger("v_lights"), { result: "nothing", status: "not-listed" }, "the next press is told to use keys, with no request");
    assert.equal(sent(), 1);
    // A new connection at once, for the lamps. Its list doesn't end the pause.
    await w.pass(600);
    assert.equal(w.opened.length, 2);
    w.frame(VEHICLE); await settle();
    assert.equal(w.state(), "live");
    assert.deepEqual([w.link.status().actions, w.link.status().listed], ["paused", 3], "listed again, and still paused");
    assert.equal(w.link.action("v_lights"), null);
    assert.deepEqual(await w.link.trigger("v_lights"), { result: "nothing", status: "not-listed" });
    await w.pass(28000);
    assert.equal(w.link.status().actions, "paused");
    assert.equal(sent(), 1, "one request in half a minute, however often the button is pressed");
    await w.pass(2000);
    assert.equal(w.link.status().actions, "ready");
    assert.ok(w.link.action("v_lights"));
    assert.equal(w.opened.length, 2, "the pause ending opens nothing");
  });
}

run("actions pause twice as long when the next answer can't be read either, and setting buttons back to keys ends a pause", { settings: { liveState: true, gameActions: "auto" } }, async (w) => {
  await live(w);
  const hang = () => ({ handled: "unknown", grpc: null, body: null, why: "timeout" });
  const again = async () => { await w.pass(600); w.frame(VEHICLE); await settle(); };
  w.answer = hang;
  await w.link.trigger("v_lights"); await again();
  await w.pass(30000);
  assert.equal(w.link.status().actions, "ready");
  await w.link.trigger("v_lights"); await again();
  await w.pass(31000);
  assert.equal(w.link.status().actions, "paused", "the second pause is longer than 30 seconds");
  await w.pass(29000);
  assert.equal(w.link.status().actions, "ready");
  // The clock set back an hour: a pause can't be left standing for that hour.
  await w.link.trigger("v_lights"); await again();
  assert.equal(w.link.status().actions, "paused");
  w.t -= 3600000; w.frame(VEHICLE); await w.pass(1000);
  assert.equal(w.link.status().actions, "ready");
  // An answer the game gives ends the doubling; keys and back ends the pause itself.
  w.answer = () => ({ handled: "yes", grpc: 0, body: Buffer.from(JSON.stringify({ status: "ok" })), why: "ok" });
  assert.equal((await w.link.trigger("v_lights")).result, "ok");
  w.answer = hang;
  await w.link.trigger("v_lights"); await again();
  assert.equal(w.link.status().actions, "paused");
  assert.ok(w.logs.filter((l) => l.includes("actions pause for 30 seconds")).length === 2, w.logs.filter((l) => l.includes("actions pause")).join(" | "));
  w.settings.gameActions = "keys"; w.link.again(); await settle();
  assert.equal(w.link.status().actions, "off");
  w.settings.gameActions = "auto"; w.link.again(); await settle();
  w.frame(VEHICLE); await settle();
  assert.equal(w.link.status().actions, "ready");
});

run("a port that answers as gRPC and never sends a frame gives way to the next port, and is logged once", async (w) => {
  // The game's own port (2942) isn't up yet. On the port left in the player's user.cfg
  // something answers the health check and ends the stream each time, as a proxy with
  // nothing behind it does.
  w.userPort = 3222;
  w.listening = new Set([3222]);
  w.link.start();
  const endStreams = async (seconds) => {
    for (let i = 0; i < seconds * 2; i++) {
      await w.pass(500);
      const l = w.last();
      if (l.port === 3222 && l.stream && !l.closed) l.stream.onEnd({ grpc: 5, why: "status 5" });
    }
  };
  await endStreams(40);
  assert.ok(w.opened.filter((p) => p === 3222).length >= 3, `tried: ${w.opened.join(" ")}`);
  const from = w.opened.length;
  w.listening.add(2942); // the game starts its service
  await endStreams(30);
  assert.ok(w.opened.slice(from).includes(2942), `the game's port gets its turn again: ${w.opened.slice(from).join(" ")}`);
  assert.equal(w.last().port, 2942);
  w.frame(VEHICLE); await settle();
  assert.equal(w.state(), "live");
  assert.equal(w.logs.filter((l) => l.includes("connected to Star Citizen on port 3222")).length, 1, w.logs.join(" | "));
  assert.equal(w.logs.filter((l) => l.includes("the connection to Star Citizen ended (status 5)")).length, 1);
});

run("definitions that can't be read are noted though the connection ended during the read: the exe isn't read at every try", async (w) => {
  w.schemaError = "not-found";
  // The peer answers the health check and hangs up while the exe is being read.
  w.whileLoading = async () => { w.last().die("ECONNRESET"); await tick(); };
  w.link.start();
  await w.pass(30000);
  assert.ok(w.opened.length >= 2, `tried ${w.opened.length} times`);
  assert.equal(w.loads.length, 1, "read once, not at each of the tries");
  await w.pass(600000);
  assert.equal(w.loads.length, 2, "and again after ten minutes");
});

run("the PC's clock set back an hour: the next try comes at once, not when the clock has caught up", async (w) => {
  w.listening = new Set();
  w.link.start();
  await w.pass(8000);
  const tries = w.opened.length;
  assert.ok(tries >= 2);
  w.t -= 3600000;
  await w.pass(8000);
  assert.ok(w.opened.length > tries, "tried again within seconds");
});

run("more frames than a second needs are counted, not read, and a flood ends the connection for a minute", async (w) => {
  await live(w);
  const GEAR_UP = { vehicle: { state: { flight: { state: { is_landed: false, gear: "retracted" } }, power: { powerplants: true } } }, actor: VEHICLE.actor };
  // All in one instant: the clock doesn't move.
  const push = (f, n) => { const buf = Buffer.from(JSON.stringify(f)); for (let i = 0; i < n; i++) w.last().stream.onMessage(buf); };
  push(VEHICLE, 200);
  push(GEAR_UP, 50);
  assert.equal(w.link.lamps().gear, true, "frames past the second's share aren't read");
  assert.equal(w.state(), "live");
  w.t += 1000;
  push(GEAR_UP, 3);
  assert.equal(w.link.lamps().gear, false, "the next second is read again");
  await w.pass(5000);
  assert.ok(w.link.status().hz >= 40, "the rate shown counts every frame");
  w.frame(VEHICLE);
  assert.equal(w.state(), "live");
  push(VEHICLE, 20001);
  assert.equal(w.state(), "unsupported");
  assert.ok(w.last().closed);
  assert.deepEqual(w.link.lamps(), {});
  assert.ok(w.logs.some((l) => l.includes("more frames than Star Citizen can")));
  await w.pass(58000);
  assert.equal(w.opened.length, 1, "not tried again for a minute");
  await w.pass(4000);
  assert.equal(w.opened.length, 2);
});

run("a frame far longer than the game's ends the connection for a minute, unread", async (w) => {
  await live(w);
  assert.ok(w.last().stream.max <= 8 << 10, `the stream takes messages up to ${w.last().stream.max} bytes`);
  // The transport ends the call at a message over that length and hands none of it on.
  w.last().stream.onEnd({ grpc: null, why: "too-long" });
  await settle();
  assert.equal(w.state(), "unsupported");
  assert.ok(w.last().closed);
  assert.deepEqual(w.link.lamps(), {});
  assert.ok(w.logs.some((l) => l.includes("longer frames than Star Citizen")));
  await w.pass(58000);
  assert.equal(w.opened.length, 1, "not tried again for a minute");
  await w.pass(4000);
  assert.equal(w.opened.length, 2);
});

test("the module opens nothing itself: no socket, no server, no address", () => {
  const src = require("fs").readFileSync(require.resolve("../gamelink"), "utf8");
  assert.ok(!/listen\(|createServer\(|require\("(net|http|http2|dgram|child_process)"\)/.test(src));
  assert.ok(!/localhost|0\.0\.0\.0/.test(src));
});
