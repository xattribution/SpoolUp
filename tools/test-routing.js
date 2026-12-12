// Tests for the game link's routing: which presses go to Star Citizen as game actions,
// which press keys, and that no press ever does both.
//
//   node --test tools/test-routing.js
//
// Node alone, any system; it takes about a minute. It copies what the server needs into a
// temporary folder (so your config.json is left alone), starts a made-up game on 127.0.0.1
// and a dry-run server pointed at it (--game-link-port, --game-exe), connects as a tablet
// over /ws and reads the dry run's "key d" and "key u" lines for what was "pressed".
//
// The made-up game here speaks only what routing needs: one empty frame a second, the
// list of actions, and TriggerGameAction answered from a script. Its definitions are its
// own: SpoolUp's names with shuffled field and status numbers, hidden in a fake exe, so
// the repository holds none of the game's. A dry run always counts as focused, so "no
// action while the game isn't in front" can't be shown here.
"use strict";
const test = require("node:test");
const { describe, before, after } = test;
const assert = require("node:assert/strict");
const fs = require("fs");
const os = require("os");
const path = require("path");
const http2 = require("http2");
const net = require("net");
const { spawn } = require("child_process");
const fake = require("./fake-schema");

const ROOT = path.join(__dirname, "..");
const { str, num, len, varint } = fake.wire;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
async function until(what, check, ms = 8000) {
  const end = Date.now() + ms;
  for (;;) {
    const got = check();
    if (got) return got;
    if (Date.now() > end) throw new Error(`timed out waiting for ${what}`);
    await sleep(20);
  }
}

// ---------- made-up definitions ----------

const PACK = "sc.game.telemetry.v1";
const FOLDER = "sc/game/telemetry/v1/";
const SCALAR = { bool: 8, string: 9, uint32: 13 };
// Numbers the real game doesn't use, in an order of their own.
const STATUS = { UNSPECIFIED: 0, FILTERED: 3, OK: 9, RATE_LIMITED: 4, FAILED: 2, UNKNOWN_ACTION: 12, HOLD_NOT_ALLOWED: 1, MAP_INACTIVE: 6 };
const FIELDS = {
  Tick: [["n", "uint32", 7]],
  TelemetryStreamRequest: [],
  TelemetryStreamResponse: [["tick", "Tick", 19]],
  ListTriggerableActionsRequest: [],
  TriggerableAction: [["action_name", "string", 5], ["category", "string", 2], ["holdable", "bool", 11]],
  ListTriggerableActionsResponse: [["actions", "TriggerableAction", 4, "repeated"]],
  TriggerGameActionRequest: [["action_name", "string", 3], ["hold_ms", "uint32", 17, "optional"]],
  TriggerGameActionResponse: [["status", "TriggerGameActionStatus", 6], ["message", "string", 14]],
};
const no = (message, field) => FIELDS[message].find((f) => f[0] === field)[2];

function definitionFiles() {
  const message = (name) => {
    const optional = FIELDS[name].filter((f) => f[3] === "optional");
    return Buffer.concat([
      str(1, name),
      ...FIELDS[name].map(([field, type, n, label]) => len(2, Buffer.concat([
        str(1, field), num(3, n), num(4, label === "repeated" ? 3 : 1),
        num(5, SCALAR[type] || (type === "TriggerGameActionStatus" ? 14 : 11)),
        ...(SCALAR[type] ? [] : [str(6, `.${PACK}.${type}`)]),
        ...(label === "optional" ? [num(9, optional.findIndex((f) => f[0] === field)), num(17, 1)] : []),
      ]))),
      ...optional.map((f) => len(8, str(1, `_${f[0]}`))),
    ]);
  };
  const method = (name, stream) => len(2, Buffer.concat([str(1, name), str(2, `.${PACK}.${name}Request`), str(3, `.${PACK}.${name}Response`), ...(stream ? [num(6, 1)] : [])]));
  const status = Buffer.concat([str(1, "TriggerGameActionStatus"),
    ...Object.entries(STATUS).map(([name, n]) => len(2, Buffer.concat([str(1, `TRIGGER_GAME_ACTION_STATUS_${name}`), num(2, n)])))]);
  const types = Buffer.concat([str(1, `${FOLDER}types.proto`), str(2, PACK), len(4, message("Tick")), str(12, "proto3")]);
  const api = Buffer.concat([
    str(1, `${FOLDER}api.proto`), str(2, PACK), str(3, `${FOLDER}types.proto`),
    ...Object.keys(FIELDS).filter((m) => m !== "Tick").map((m) => len(4, message(m))),
    len(5, status),
    len(6, Buffer.concat([str(1, "GameTelemetryService"), method("TelemetryStream", true), method("TriggerGameAction", false), method("ListTriggerableActions", false)])),
    str(12, "proto3"),
  ]);
  return [types, api];
}

// One message's fields as { number: value }, enough to read a request: strings and numbers.
function readFields(buf) {
  const out = {};
  let p = 0;
  const vint = () => { let v = 0, shift = 0; for (;;) { const b = buf[p++]; v += (b & 0x7f) * 2 ** shift; shift += 7; if (b < 0x80) return v; } };
  while (p < buf.length) {
    const key = vint();
    if ((key & 7) === 0) out[key >>> 3] = vint();
    else if ((key & 7) === 2) { const n = vint(); out[key >>> 3] = buf.toString("utf8", p, p + n); p += n; }
    else throw new Error("the fake game can't read that request");
  }
  return out;
}
const framed = (body) => { const head = Buffer.alloc(5); head.writeUInt32BE(body.length, 1); return Buffer.concat([head, body]); };

// ---------- the made-up game ----------

// listed: [[name, holdable], ...]. script(name, holdMs) says how TriggerGameAction answers:
//   { status: "OK" }             a status by name
//   { number: 99 }               a status number the definitions don't name
//   { raw: Buffer }              the answer's bytes as given (empty, or garbage)
//   { lateMs: 2500, ... }        any of the above, late
//   { hang: true }               no answer
//   { refuse: true }             the stream is refused (REFUSED_STREAM)
//   { answerThenRefuse: true }   an OK is sent, then the stream is refused all the same
//   { grpc: 12 }                 a gRPC status and no message
//   { hangUp: true }             the connection closes once the request is in
function fakeGame(listed) {
  // listDelayMs: how long the list takes.
  const game = { calls: [], script: () => ({ status: "OK" }), port: 0, lists: 0, listed, listDelayMs: 0 };
  const path = (call) => `/${PACK}.GameTelemetryService/${call}`;
  const GRPC = { ":status": 200, "content-type": "application/grpc" };
  let server = null;
  const sessions = new Set();
  const timers = new Set();
  const answerWith = (stream, body) => {
    if (stream.destroyed) return;
    stream.respond(GRPC, { waitForTrailers: true });
    stream.on("wantTrailers", () => stream.sendTrailers({ "grpc-status": "0" }));
    stream.end(framed(body));
  };
  const onStream = (stream, headers) => {
    stream.on("error", () => {});
    const chunks = [];
    stream.on("data", (c) => chunks.push(c));
    if (headers[":path"] === path("TelemetryStream")) {
      stream.respond(GRPC);
      const tick = () => { if (!stream.destroyed) stream.write(framed(len(no("TelemetryStreamResponse", "tick"), num(no("Tick", "n"), 1)))); };
      tick();
      const timer = setInterval(tick, 1000);
      timers.add(timer);
      stream.on("close", () => { clearInterval(timer); timers.delete(timer); });
      return;
    }
    stream.on("end", () => {
      const ask = readFields(Buffer.concat(chunks).subarray(5));
      if (headers[":path"] === path("ListTriggerableActions")) {
        const list = Buffer.concat(game.listed.map(([name, holdable]) => len(no("ListTriggerableActionsResponse", "actions"), Buffer.concat([
          str(no("TriggerableAction", "action_name"), name), str(no("TriggerableAction", "category"), "made_up"),
          ...(holdable ? [num(no("TriggerableAction", "holdable"), 1)] : [])]))));
        const t = setTimeout(() => { timers.delete(t); game.lists++; answerWith(stream, list); }, game.listDelayMs);
        timers.add(t);
        return;
      }
      if (headers[":path"] !== path("TriggerGameAction")) { stream.respond({ ...GRPC, "grpc-status": "12" }, { endStream: true }); return; }
      const name = ask[no("TriggerGameActionRequest", "action_name")];
      const holdMs = ask[no("TriggerGameActionRequest", "hold_ms")];
      game.calls.push({ name, holdMs, at: Date.now() });
      const how = game.script(name, holdMs) || {};
      if (how.hang) return;
      if (how.refuse) { stream.close(http2.constants.NGHTTP2_REFUSED_STREAM); return; }
      if (how.answerThenRefuse) {
        stream.respond(GRPC);
        stream.write(framed(num(no("TriggerGameActionResponse", "status"), STATUS.OK)), () => stream.close(http2.constants.NGHTTP2_REFUSED_STREAM));
        return;
      }
      if (how.hangUp) { stream.session.destroy(); return; }
      if (how.grpc !== undefined) { stream.respond({ ...GRPC, "grpc-status": String(how.grpc) }, { endStream: true }); return; }
      const body = how.raw || num(no("TriggerGameActionResponse", "status"), how.number !== undefined ? how.number : STATUS[how.status]);
      if (how.lateMs) { const t = setTimeout(() => { timers.delete(t); answerWith(stream, body); }, how.lateMs); timers.add(t); } else answerWith(stream, body);
    });
  };
  game.start = () => new Promise((resolve, reject) => {
    server = http2.createServer();
    server.on("session", (s) => { sessions.add(s); s.on("close", () => sessions.delete(s)); s.on("error", () => {}); });
    server.on("stream", onStream);
    server.on("error", reject);
    server.listen(game.port, "127.0.0.1", () => { game.port = server.address().port; resolve(); });
  });
  game.stop = () => new Promise((resolve) => {
    for (const t of timers) { clearInterval(t); clearTimeout(t); }
    timers.clear();
    for (const s of sessions) s.destroy();
    if (!server) { resolve(); return; }
    const closing = server;
    server = null;
    closing.close(() => resolve());
  });
  return game;
}

// ---------- the dry-run server and a tablet ----------

const TOKEN = "1a2b3c4d";
const freePort = () => new Promise((resolve) => {
  const s = net.createServer();
  s.listen(0, "127.0.0.1", () => { const { port } = s.address(); s.close(() => resolve(port)); });
});

// Buttons added to the copy of the layout, to press what hud.json has no plain tap for.
// Each has keys of its own, so only the pairs meant to wait for each other do.
const EXTRA = [
  { id: "t-selfd", label: "T Self-D", keys: "f13", scAction: "v_self_destruct", mode: "tap" },
  { id: "t-eject", label: "T Eject", keys: "f14", scAction: "v_eject", mode: "tap" },
  { id: "t-quantum", label: "T Quantum", keys: "f15", scAction: "v_toggle_qdrive_engagement", mode: "tap" },
  { id: "t-exit", label: "T Exit", keys: "f16", scAction: "v_emergency_exit", mode: "tap" },
  { id: "t-doors", label: "T Doors", keys: "f17", scAction: "v_toggle_all_doors", mode: "tap" },
  { id: "t-mobi", label: "T mobiGlas", keys: "f18", scAction: "mobiglas", mode: "tap" },
  // The game lists it, SpoolUp's table doesn't have it.
  { id: "t-unlisted", label: "T Made up", keys: "f19", scAction: "v_made_up_action", mode: "tap" },
  // In SpoolUp's table by action, but this game doesn't list it.
  { id: "t-absent", label: "T Absent", keys: "f20", scAction: "v_atc_request", mode: "tap" },
  // A long press of an action the game lists: timed buttons press keys.
  { id: "t-timed", label: "T Timed", keys: "f21", scAction: "v_lights_on", mode: "timed", ms: 300 },
  // No action at all, and the keys of T Twin: a key tap for an action tap to wait behind.
  { id: "t-slow", label: "T Slow", keys: "f22", mode: "timed", ms: 500 },
  { id: "t-twin", label: "T Twin", keys: "f22", scAction: "v_lights_off", mode: "tap" },
  // Two more by action, for the answer that takes an action off the game's list.
  { id: "t-gone-1", label: "T Gone 1", keys: "f23", scAction: "v_vtol_on", mode: "tap" },
  { id: "t-gone-2", label: "T Gone 2", keys: "f24", scAction: "v_vtol_off", mode: "tap" },
];

function copyTree(to) {
  for (const f of ["server.js", "qr.js", "gamelog.js", "discovery.js", "grpcwire.js", "scschema.js", "sclocal.js", "gamestate.js", "gamelink.js", "package.json"]) {
    fs.copyFileSync(path.join(ROOT, f), path.join(to, f));
  }
  for (const d of ["public", "layouts", "keybinds", "data"]) fs.cpSync(path.join(ROOT, d), path.join(to, d), { recursive: true });
  const layout = JSON.parse(fs.readFileSync(path.join(to, "layouts", "hud.json"), "utf8"));
  layout.testButtons = EXTRA;
  fs.writeFileSync(path.join(to, "layouts", "hud.json"), JSON.stringify(layout));
}

async function startServer(dir, game, mode, flags = true, more = {}) {
  const port = await freePort();
  fs.writeFileSync(path.join(dir, "config.json"), JSON.stringify({
    port, token: TOKEN, layout: "layouts/hud.json", phoneLayout: "layouts/hud-phone.json", actionmaps: [], gameFolders: [], tapMs: 60,
    onlyWhenGameFocused: false, voice: false, voiceLanguage: "en-US", voiceConfidence: 0.6, links: [], gameLog: false, discovery: false,
    liveState: true, gameActions: mode, ...more,
  }));
  const args = ["server.js", "--dry-run", "--ui", "--port", String(port)];
  if (flags) args.push("--game-link-port", String(game.port), "--game-exe", path.join(dir, "FakeCitizen.exe"));
  const proc = spawn(process.execPath, args, { cwd: dir, stdio: ["pipe", "pipe", "pipe"] });
  const srv = { proc, port, lines: [], keys: [], link: {}, err: "" };
  let pending = "";
  proc.stdout.on("data", (d) => {
    const lines = (pending + d).split(/\r?\n/);
    pending = lines.pop();
    for (const line of lines) {
      srv.lines.push(`${new Date().toISOString().slice(14, 23)} ${line}`);
      const key = /^ {2}key ([du]) (\w+ \d)$/.exec(line);
      if (key) srv.keys.push({ dir: key[1], key: key[2], at: Date.now() });
      if (line.startsWith("@ui ")) { try { const ev = JSON.parse(line.slice(4)); if (ev.t === "gamelink") srv.link = ev; if (ev.t === "ready") srv.ready = true; } catch { /* not ours */ } }
    }
  });
  proc.stderr.on("data", (d) => { srv.err += d; });
  srv.set = (name, value) => proc.stdin.write(`set ${name} ${value}\n`);
  srv.stop = () => new Promise((resolve) => { proc.once("exit", resolve); proc.stdin.write("quit\n"); setTimeout(() => proc.kill(), 2000).unref(); });
  srv.downs = () => srv.keys.filter((k) => k.dir === "d").length;
  // Actions are ready: the game is connected and has listed them on this connection.
  srv.actionsReady = () => until("the game to list its actions", () => srv.link.actions === "ready" && srv.link.listed > 0, 15000);
  await until(`the server to start (${srv.err})`, () => srv.ready || proc.exitCode !== null, 15000);
  assert.equal(proc.exitCode, null, `the server stopped: ${srv.err}`);
  return srv;
}

function tablet(srv, query = "") {
  return new Promise((resolve, reject) => {
    const ws = new WebSocket(`ws://127.0.0.1:${srv.port}/ws?t=${TOKEN}${query}`);
    const t = { ws, heard: [], hello: null };
    ws.addEventListener("message", (e) => {
      const msg = JSON.parse(e.data);
      if (msg.t === "hello") { t.hello = msg; resolve(t); } else if (msg.t !== "hb") t.heard.push(msg);
    });
    ws.addEventListener("error", () => reject(new Error("the tablet couldn't connect")));
    t.send = (msg) => ws.send(JSON.stringify(msg));
    t.tap = (id) => t.send({ t: "tap", id });
    t.of = (type, id) => t.heard.filter((m) => m.t === type && (id === undefined || m.id === id));
    const beat = setInterval(() => { if (ws.readyState === 1 && !t.silent) t.send({ t: "hb", n: 1 }); }, 1000);
    ws.addEventListener("close", () => clearInterval(beat));
    t.close = () => { clearInterval(beat); ws.close(); };
  });
}

// ---------- the tests ----------

const TABLE = JSON.parse(fs.readFileSync(path.join(ROOT, "data", "sc-api-actions.json"), "utf8")).actions;
// Everything in SpoolUp's table except one, plus a name it doesn't have. Radar Ping holds.
const LISTED = [...Object.keys(TABLE).filter((n) => n !== "v_atc_request").map((n) => [n, n === "v_invoke_ping"]), ["v_made_up_action", false]];

let dir, game, srv, deck;
// What one press did: requests the game saw, key-downs in the dry run, what the tablet heard.
const mark = () => ({ calls: game.calls.length, keys: srv.keys.length, heard: deck.heard.length });
const since = (m) => ({
  calls: game.calls.slice(m.calls),
  downs: srv.keys.slice(m.keys).filter((k) => k.dir === "d").length,
  ups: srv.keys.slice(m.keys).filter((k) => k.dir === "u").length,
  heard: deck.heard.slice(m.heard).filter((x) => ["state", "blocked", "refused", "noanswer", "unbound", "released"].includes(x.t)),
});
const quiet = (ms = 350) => sleep(ms); // long enough for a tap's keys to go down and up again
async function setMode(mode) {
  srv.set("gameActions", mode);
  await until(`gameActions ${mode}`, () => srv.link.mode === mode);
  if (mode !== "keys") await srv.actionsReady();
}
// After an answer nobody could read, the game is asked for its list anew at once, and
// actions stay paused for half a minute all the same.
async function listedAgain(lists) {
  await until("a new list", () => game.lists > lists && srv.link.listed > 0 && srv.link.state === "live", 15000);
}
// Setting the buttons back to keys ends a pause, so the next test needn't wait it out.
async function unpause() {
  const mode = srv.link.mode;
  await setMode("keys");
  await until("actions off", () => srv.link.actions === "off");
  await setMode(mode);
}

test.before(async () => {
  dir = fs.mkdtempSync(path.join(os.tmpdir(), "spoolup-routing-"));
  copyTree(dir);
  const files = definitionFiles();
  fs.writeFileSync(path.join(dir, "FakeCitizen.exe"), fake.exe({ size: 96 << 10, put: [[9000, files[0]], [40000, files[1]]], seed: 5, version: "9.9.1.1" }));
  game = fakeGame(LISTED);
  await game.start();
  srv = await startServer(dir, game, "auto");
  deck = await tablet(srv);
  await srv.actionsReady();
});
test.after(async () => {
  if (deck) deck.close();
  if (srv) await srv.stop();
  // SPOOLUP_TEST_LOG=<file> keeps what the server printed, with times, to look into a failure.
  if (srv && process.env.SPOOLUP_TEST_LOG) fs.writeFileSync(process.env.SPOOLUP_TEST_LOG, srv.lines.join("\n") + "\n");
  if (game) await game.stop();
  if (dir) fs.rmSync(dir, { recursive: true, force: true });
});
test.beforeEach(() => { game.script = () => ({ status: "OK" }); game.listDelayMs = 0; });

test("the game lists its actions and SpoolUp's table narrows them", () => {
  assert.equal(srv.link.state, "live");
  assert.equal(srv.link.listed, LISTED.length);
  // 61 by action in the table, less the one this game doesn't list.
  assert.equal(srv.link.usable, Object.values(TABLE).filter((a) => a.route === "api").length - 1);
});

for (const mode of ["auto", "api"]) {
  test(`${mode}: OK is one request, no key, and the lamp`, async () => {
    await setMode(mode);
    const m = mark();
    deck.tap("fa-lights");
    await until("the request", () => game.calls.length > m.calls);
    await quiet();
    const got = since(m);
    assert.deepEqual(got.calls.map((c) => [c.name, c.holdMs]), [["v_lights", undefined]]);
    assert.equal(got.downs, 0);
    assert.deepEqual(got.heard.map((x) => x.t), ["state"]);
  });

  for (const status of ["FAILED", "UNKNOWN_ACTION", "FILTERED"]) {
    test(`${mode}: ${status} is ${mode === "auto" ? "one key press" : "refused, with no key"}`, async () => {
      await setMode(mode);
      // UNKNOWN_ACTION takes the name off this connection's list, so each case uses its own.
      const [id, name] = status === "UNKNOWN_ACTION" ? (mode === "auto" ? ["t-gone-1", "v_vtol_on"] : ["t-gone-2", "v_vtol_off"]) : ["fa-lights", "v_lights"];
      game.script = () => ({ status });
      const m = mark();
      deck.tap(id);
      await until("the request", () => game.calls.length > m.calls);
      await quiet();
      const got = since(m);
      assert.deepEqual(got.calls.map((c) => c.name), [name]);
      if (mode === "auto") {
        assert.equal(got.downs, 1);
        assert.equal(got.ups, 1);
        assert.deepEqual(got.heard.map((x) => x.t), id === "fa-lights" ? ["state"] : []);
      } else {
        assert.equal(got.downs, 0);
        assert.deepEqual(got.heard, [{ t: "refused", id, why: "nothing" }]);
      }
      if (status === "UNKNOWN_ACTION") {
        // The game doesn't know it: the next press of it is keys from the start.
        const again = mark();
        deck.tap(id);
        await quiet();
        assert.equal(since(again).calls.length, 0);
        assert.equal(since(again).downs, 1);
      }
    });
  }

  for (const [status, why] of [["MAP_INACTIVE", "inactive"], ["RATE_LIMITED", "limited"]]) {
    test(`${mode}: ${status} is refused, with no key and no second request`, async () => {
      await setMode(mode);
      game.script = () => ({ status });
      const m = mark();
      deck.tap("fa-lights");
      await until("the refusal", () => deck.heard.length > m.heard);
      await quiet();
      const got = since(m);
      assert.equal(got.calls.length, 1);
      assert.equal(got.downs, 0);
      assert.deepEqual(got.heard, [{ t: "refused", id: "fa-lights", why }]);
    });
  }

  const unreadable = [
    ["status 0", { status: "UNSPECIFIED" }], ["a status number nobody named", { number: 99 }], ["an empty answer", { raw: Buffer.alloc(0) }],
    ["an answer that isn't a message", { raw: Buffer.from([0xff, 0xff, 0xff, 0xff]) }], ["a gRPC error", { grpc: 13 }],
    ["the connection closing after the request", { hangUp: true }],
    // A peer that contradicts itself: its answer said OK, so "refused" proves nothing.
    ["a stream refused after its answer had begun", { answerThenRefuse: true }],
  ];
  // The slow ones once each: they wait out the 1.8 s timer.
  if (mode === "auto") unreadable.push(["no answer at all", { hang: true }], ["OK after 2.5 s", { status: "OK", lateMs: 2500 }]);
  for (const [what, how] of unreadable) {
    test(`${mode}: ${what} presses no key, and the next presses are keys from the start, with the game listing its actions again or not`, async () => {
      await setMode(mode);
      game.script = () => how;
      const m = mark();
      const lists = game.lists;
      const t0 = Date.now();
      deck.tap("fa-lights");
      await until("noanswer", () => deck.of("noanswer").length > 0 && deck.heard.length > m.heard, 6000);
      if (how.hang || how.lateMs) assert.ok(Date.now() - t0 >= 1700 && Date.now() - t0 < 2400, `told after ${Date.now() - t0} ms`);
      // Straight away: keys, and no request.
      const second = mark();
      deck.tap("fa-lights");
      await quiet(how.lateMs ? 1200 : 350); // past the late answer too
      assert.equal(since(second).calls.length, 0);
      assert.equal(since(second).downs, 1, "the next press is one key press");
      // And with the new connection up and the list there again: still keys. A game that
      // lists its actions and answers none would get every press otherwise, each one
      // waiting 1.8 s and pressing nothing.
      await listedAgain(lists);
      assert.equal(srv.link.actions, "paused");
      const third = mark();
      const t1 = Date.now();
      deck.tap("fa-lights");
      await until("the key press", () => since(third).downs > 0, 3000);
      assert.ok(Date.now() - t1 < 1000, `pressed after ${Date.now() - t1} ms`);
      await quiet();
      const got = since(m);
      assert.equal(got.calls.length, 1, "one request, never a second");
      assert.deepEqual(got.heard.filter((x) => x.t !== "state"), [{ t: "noanswer", id: "fa-lights" }]);
      assert.equal(got.downs, 2, "two key presses for the two later taps, none for the unanswered one");
      await unpause();
    });
  }

  for (const [what, how] of [["a refused stream", { refuse: true }], ["status 12 and nothing else", { grpc: 12 }]]) {
    test(`${mode}: ${what} proves the game did nothing: ${mode === "auto" ? "one key press" : "refused"}`, async () => {
      await setMode(mode);
      game.script = () => how;
      const m = mark();
      deck.tap("fa-lights");
      await until("the request", () => game.calls.length > m.calls);
      await quiet();
      const got = since(m);
      assert.equal(got.calls.length, 1);
      assert.equal(got.downs, mode === "auto" ? 1 : 0);
      assert.deepEqual(got.heard.filter((x) => x.t !== "state"), mode === "auto" ? [] : [{ t: "refused", id: "fa-lights", why: "nothing" }]);
    });
  }
}

test("keys: no request at all", async () => {
  await setMode("keys");
  const m = mark();
  deck.tap("fa-lights");
  await quiet();
  assert.equal(since(m).calls.length, 0);
  assert.equal(since(m).downs, 1);
  assert.equal(since(m).ups, 1);
});

test("never by action, in any mode: the dangerous ones, doors, on-foot maps, timed buttons and what the table or the game doesn't list", async () => {
  for (const mode of ["auto", "api"]) {
    await setMode(mode);
    for (const b of EXTRA.filter((x) => !/^t-(slow|twin|gone-\d)$/.test(x.id))) {
      const m = mark();
      deck.tap(b.id);
      await until(`${b.id}'s key`, () => since(m).ups > 0);
      await quiet(100);
      assert.equal(since(m).calls.length, 0, `${b.id} sent a request in ${mode}`);
      assert.equal(since(m).downs, 1, `${b.id} pressed its key once in ${mode}`);
    }
    // The layout's own buttons: Eject is a long press, Self-D and Engage Quantum are holds.
    const eject = mark();
    deck.tap("qt-eject");
    await until("Eject's key", () => since(eject).ups > 0, 4000);
    assert.equal(since(eject).calls.length, 0, `qt-eject sent a request in ${mode}`);
    for (const id of ["qt-self-destruct", "qt-engage"]) {
      const m = mark();
      deck.send({ t: "down", id });
      await sleep(150);
      deck.send({ t: "up", id });
      await until(`${id}'s release`, () => since(m).ups >= since(m).downs && since(m).downs > 0);
      assert.equal(since(m).calls.length, 0, `${id} sent a request in ${mode}`);
    }
  }
});

test("a tablet names a button, never an action", async () => {
  await setMode("auto");
  const m = mark();
  deck.send({ t: "tap", id: "fa-lights", action: "v_self_destruct", scAction: "v_self_destruct", via: { path: "api", action: "v_self_destruct" } });
  deck.send({ t: "set", name: "gameActions", value: "api" });
  deck.send({ t: "trigger", action: "v_self_destruct" });
  await until("the request", () => game.calls.length > m.calls);
  await quiet();
  assert.deepEqual(since(m).calls.map((c) => c.name), ["v_lights"]);
  assert.equal(srv.link.mode, "auto");
});

test("ten quick taps: at most ten requests, in order, and no key for any that the game took", async () => {
  await setMode("auto");
  const m = mark();
  for (let i = 0; i < 10; i++) deck.tap("fa-lights");
  await quiet(1200);
  const got = since(m);
  assert.ok(got.calls.length >= 1 && got.calls.length <= 10, `${got.calls.length} requests`);
  assert.ok(got.calls.every((c, i) => c.name === "v_lights" && (i === 0 || c.at >= got.calls[i - 1].at)));
  assert.equal(got.downs, 0);
  assert.equal(got.heard.filter((x) => x.t === "state").length, got.calls.length);
});

test("an action tap waits behind a key tap it could mix with", async () => {
  await setMode("auto");
  const m = mark();
  const t0 = Date.now();
  deck.tap("t-slow");   // keys, down for 500 ms
  deck.tap("t-twin");   // an action, with the same keys should it fall back
  await until("the request", () => game.calls.length > m.calls);
  const up = srv.keys.slice(m.keys).find((k) => k.dir === "u");
  assert.ok(up, "the key tap was released before the action went out");
  assert.ok(game.calls[m.calls].at - t0 >= 450, `sent after ${game.calls[m.calls].at - t0} ms`);
  await quiet();
  assert.equal(since(m).downs, 1);
  assert.deepEqual(since(m).calls.map((c) => c.name), ["v_lights_off"]);
});

test("gameActions changed while a tap waits: one path, one press", async () => {
  await setMode("auto");
  const m = mark();
  deck.tap("t-slow");
  deck.tap("t-twin");   // routed as an action now
  await sleep(100);
  srv.set("gameActions", "keys");
  await until("the tap to land", () => since(m).calls.length + since(m).downs >= 2, 4000);
  await quiet(500);
  // T Slow's key press, and exactly one of: T Twin's action, or T Twin's keys.
  assert.equal(since(m).calls.length + since(m).downs, 2);
  assert.equal(since(m).downs, since(m).ups);
});

// ---------- holds (Radar Ping) ----------

test("hold: down, 800 ms, up is one request with the time held, and no key", async () => {
  await setMode("auto");
  const m = mark();
  deck.send({ t: "down", id: "md-ping" });
  await sleep(800);
  assert.equal(since(m).calls.length, 0, "nothing is sent while the finger is down");
  deck.send({ t: "up", id: "md-ping" });
  await until("the request", () => game.calls.length > m.calls);
  await quiet();
  const got = since(m);
  assert.equal(got.calls.length, 1);
  assert.equal(got.calls[0].name, "v_invoke_ping");
  assert.ok(got.calls[0].holdMs >= 780 && got.calls[0].holdMs <= 1100, `hold_ms ${got.calls[0].holdMs}`);
  assert.equal(got.downs, 0);
});

test("hold: HOLD_NOT_ALLOWED in auto is one key press for the time held, and keys from then on", async () => {
  await setMode("auto");
  game.script = () => ({ status: "HOLD_NOT_ALLOWED" });
  const m = mark();
  deck.send({ t: "down", id: "md-ping" });
  await sleep(400);
  deck.send({ t: "up", id: "md-ping" });
  await until("the key to come up", () => since(m).ups > 0, 4000);
  const keys = srv.keys.slice(m.keys);
  assert.equal(since(m).calls.length, 1);
  assert.equal(since(m).downs, 1);
  const held = keys.find((k) => k.dir === "u").at - keys.find((k) => k.dir === "d").at;
  assert.ok(held >= 350 && held <= 700, `keys held for ${held} ms`);
  // Not holdable on this connection any more: an ordinary key hold, down and up.
  game.script = () => ({ status: "OK" });
  const again = mark();
  deck.send({ t: "down", id: "md-ping" });
  await until("the key to go down", () => since(again).downs > 0);
  deck.send({ t: "up", id: "md-ping" });
  await until("the key to come up", () => since(again).ups > 0);
  assert.equal(since(again).calls.length, 0);
});

test("hold: a second hold while the first one's keys are still down is skipped and the deck is told, not swallowed", async () => {
  // A new connection to the game, so Radar Ping is holdable again.
  await game.stop();
  await until("the link to notice", () => srv.link.actions !== "ready");
  await game.start();
  await srv.actionsReady();
  await setMode("auto");
  game.script = () => ({ status: "HOLD_NOT_ALLOWED" });
  const m = mark();
  deck.send({ t: "down", id: "md-ping" });
  await sleep(600);
  deck.send({ t: "up", id: "md-ping" });      // the game says no: the keys go down now, for 600 ms
  await until("the key to go down", () => since(m).downs > 0);
  await sleep(100);
  // The same button again, as a key hold now, while those keys are down. On its own it
  // would only raise the key's count: the game would see one press for two holds.
  deck.send({ t: "down", id: "md-ping" });
  await sleep(200);
  deck.send({ t: "up", id: "md-ping" });
  await until("the key to come up", () => since(m).ups > 0, 4000);
  await quiet(200);
  const got = since(m);
  assert.equal(got.calls.length, 1);
  assert.deepEqual([got.downs, got.ups], [1, 1], "one press reached the game");
  assert.deepEqual(got.heard.filter((x) => x.t === "blocked"), [{ t: "blocked", id: "md-ping" }], "and the deck knows the second didn't");
  const keys = srv.keys.slice(m.keys);
  const held = keys.find((k) => k.dir === "u").at - keys.find((k) => k.dir === "d").at;
  assert.ok(held >= 500 && held <= 900, `the first press's keys stayed down for their ${held} ms`);
  // Once they are up, the next hold is an ordinary key hold.
  const again = mark();
  deck.send({ t: "down", id: "md-ping" });
  await until("the key to go down", () => since(again).downs > 0);
  deck.send({ t: "up", id: "md-ping" });
  await until("the key to come up", () => since(again).ups > 0);
  assert.equal(since(again).calls.length, 0);
});

test("hold: a tablet that goes away mid-hold sends nothing and leaves nothing held", async () => {
  // A new connection to the game, so Radar Ping is holdable again.
  await game.stop();
  await until("the link to notice", () => srv.link.actions !== "ready");
  await game.start();
  await srv.actionsReady();
  const other = await tablet(srv);
  const m = mark();
  other.send({ t: "down", id: "md-ping" });
  await sleep(300);
  other.ws.close();
  await quiet(600);
  assert.equal(since(m).calls.length, 0);
  assert.equal(since(m).downs, 0);
});

test("hold: a tablet that falls silent for 5 s sends nothing", async () => {
  const other = await tablet(srv);
  const m = mark();
  other.send({ t: "down", id: "md-ping" });
  other.silent = true;
  await sleep(6500);
  assert.equal(since(m).calls.length, 0);
  assert.equal(since(m).downs, 0);
  other.close();
});

test("hold: the game goes away between down and up: one key press in auto, none in api", async () => {
  for (const mode of ["auto", "api"]) {
    await setMode(mode);
    const m = mark();
    deck.send({ t: "down", id: "md-ping" });
    await sleep(200);
    await game.stop();
    await until("the link to notice", () => srv.link.actions !== "ready");
    await sleep(200);
    deck.send({ t: "up", id: "md-ping" });
    await until("the tablet or the keys", () => since(m).ups > 0 || since(m).heard.some((x) => x.t === "refused"), 4000);
    await quiet(200);
    assert.equal(since(m).calls.length, 0);
    assert.equal(since(m).downs, mode === "auto" ? 1 : 0);
    assert.equal(since(m).ups, since(m).downs);
    if (mode === "api") assert.deepEqual(since(m).heard, [{ t: "refused", id: "md-ping", why: "nothing" }]);
    await game.start();
    await srv.actionsReady();
  }
});

test("hold: the game arrives between down and up: the keys go down and come up, and no request", async () => {
  await setMode("auto");
  await game.stop();
  await until("the link to notice", () => srv.link.actions !== "ready");
  const m = mark();
  deck.send({ t: "down", id: "md-ping" });
  await until("the key to go down", () => since(m).downs > 0);
  await game.start();
  await srv.actionsReady();
  deck.send({ t: "up", id: "md-ping" });
  await until("the key to come up", () => since(m).ups > 0);
  await quiet();
  assert.equal(since(m).calls.length, 0);
  assert.equal(since(m).downs, 1);
  assert.equal(since(m).ups, 1);
});

test("a Stream Deck hears blocked where a tablet hears refused or noanswer", async () => {
  await setMode("api");
  const sd = await tablet(srv, "&device=streamdeck");
  game.script = () => ({ status: "MAP_INACTIVE" });
  sd.tap("fa-lights");
  await until("blocked", () => sd.of("blocked", "fa-lights").length === 1);
  assert.equal(sd.of("refused").length + sd.of("noanswer").length, 0);
  sd.close();
});

test("a message that is the text null is passed over: the server runs on and the held key comes up", async () => {
  await setMode("keys");
  const m = mark();
  deck.send({ t: "down", id: "cm-ptt" });
  await until("the key going down", () => since(m).downs === 1);
  deck.ws.send("null");
  deck.ws.send("5");
  deck.ws.send("[]");
  await sleep(300);
  assert.equal(srv.proc.exitCode, null, `the server stopped: ${srv.err.slice(-300)}`);
  deck.send({ t: "up", id: "cm-ptt" });
  await until("the key coming up", () => since(m).ups === 1);
});

// What the first server can't show. This one runs from a copy with three things changed: a
// hold is let go after 1.5 s instead of 2 minutes, a made-up voice listener stands in for
// native/voice.exe (which is Windows' speech recognition), and one added line throws.
describe("a second server, from a changed copy", () => {
  const VOICE = `#!${process.execPath}
const fs = require("fs"), path = require("path");
const say = path.join(__dirname, "say.txt");
process.stdin.on("data", (d) => { if (/^ready$/m.test(String(d))) process.stdout.write("ready en-US\\n"); });
process.stdin.on("end", () => process.exit(0));
setInterval(() => { let text; try { text = fs.readFileSync(say, "utf8"); fs.unlinkSync(say); } catch { return; } process.stdout.write(text); }, 50);
`;
  const windows = process.platform === "win32" && "a script can't stand in for voice.exe on Windows";
  let copy, other, pad, sd;
  const change = (text, from, to) => { assert.equal(text.split(from).length, 2, `the line the test changes: ${from}`); return text.replace(from, to); };
  before(async () => {
    copy = fs.mkdtempSync(path.join(os.tmpdir(), "spoolup-routing-2-"));
    copyTree(copy);
    fs.copyFileSync(path.join(dir, "FakeCitizen.exe"), path.join(copy, "FakeCitizen.exe"));
    let text = fs.readFileSync(path.join(copy, "server.js"), "utf8");
    text = change(text, "const HOLD_LIMIT_MS = 120000;", "const HOLD_LIMIT_MS = 1500;");
    text = change(text, '    if (msg.t === "open") {', '    if (msg.t === "test-throw") throw new Error("thrown for the test");\n    if (msg.t === "open") {');
    fs.writeFileSync(path.join(copy, "server.js"), text);
    if (!windows) {
      fs.mkdirSync(path.join(copy, "native"));
      fs.writeFileSync(path.join(copy, "native", "voice.cs"), "// stands in\n");
      const old = new Date(Date.now() - 86400000);
      fs.utimesSync(path.join(copy, "native", "voice.cs"), old, old);
      fs.writeFileSync(path.join(copy, "native", "voice.exe"), VOICE, { mode: 0o755 });
    }
    await setMode("keys"); // the first server stays out of it
    other = await startServer(copy, game, "auto", true, { voice: !windows });
    pad = await tablet(other);
    sd = await tablet(other, "&device=streamdeck");
    await other.actionsReady();
  });
  after(async () => {
    for (const t of [pad, sd]) if (t) t.close();
    if (other && other.proc.exitCode === null) await other.stop();
    if (copy) fs.rmSync(copy, { recursive: true, force: true });
  });
  const pressWords = (t, from) => t.heard.slice(from).filter((x) => ["blocked", "refused", "noanswer", "released"].includes(x.t));

  test("a command spoken after push-to-talk on the PC, refused or unanswered: a Stream Deck hears blocked, a tablet refused or noanswer", { skip: windows }, async () => {
    await until("the voice listener", () => other.lines.some((l) => l.includes("Voice commands ready")), 8000);
    const say = (text) => fs.writeFileSync(path.join(copy, "native", "say.txt"), text);
    game.script = () => ({ status: "MAP_INACTIVE" });
    let calls = game.calls.length, p0 = pad.heard.length, s0 = sd.heard.length;
    say("ptt 1\nptt 0\nheard fa-lights 0.93 lights\n");
    await until("the refusal", () => pressWords(pad, p0).length > 0 && pressWords(sd, s0).length > 0, 5000);
    assert.equal(game.calls.length, calls + 1);
    assert.deepEqual(pressWords(pad, p0), [{ t: "refused", id: "fa-lights", why: "inactive" }]);
    assert.deepEqual(pressWords(sd, s0), [{ t: "blocked", id: "fa-lights" }]);
    game.script = () => ({ hang: true });
    calls = game.calls.length; p0 = pad.heard.length; s0 = sd.heard.length;
    say("ptt 1\nptt 0\nheard fa-lights 0.93 lights\n");
    await until("no answer", () => pressWords(pad, p0).length > 0 && pressWords(sd, s0).length > 0, 6000);
    assert.equal(game.calls.length, calls + 1);
    assert.deepEqual(pressWords(pad, p0), [{ t: "noanswer", id: "fa-lights" }]);
    assert.deepEqual(pressWords(sd, s0), [{ t: "blocked", id: "fa-lights" }]);
    assert.equal(other.downs(), 0);
    // Out of the pause that follows, for the next test.
    game.script = () => ({ status: "OK" });
    other.set("gameActions", "keys");
    await until("actions off", () => other.link.actions === "off");
    other.set("gameActions", "auto");
    await other.actionsReady();
  });

  test("a hold let go at the limit: an action hold says nothing was sent, a key hold says its keys were released", async () => {
    const calls = game.calls.length, p0 = pad.heard.length;
    pad.send({ t: "down", id: "md-ping" });
    await until("the action hold let go", () => pressWords(pad, p0).length > 0, 4000);
    assert.deepEqual(pressWords(pad, p0), [{ t: "released", id: "md-ping", reason: "limit", via: "api" }]);
    pad.send({ t: "up", id: "md-ping" });
    await quiet();
    assert.equal(game.calls.length, calls, "nothing was sent to the game");
    assert.equal(other.keys.length, 0, "and no key went down");
    const p1 = pad.heard.length;
    pad.send({ t: "down", id: "cm-ptt" });
    await until("the key hold let go", () => pressWords(pad, p1).length > 0, 4000);
    assert.deepEqual(pressWords(pad, p1), [{ t: "released", id: "cm-ptt", reason: "limit" }]);
    await until("the key coming up", () => other.keys.length === 2);
    assert.deepEqual(other.keys.map((k) => k.dir), ["d", "u"]);
  });

  test("an error nobody caught lets the held keys go before the server stops", async () => {
    const k0 = other.keys.length;
    pad.send({ t: "down", id: "cm-ptt" });
    await until("the key going down", () => other.keys.length === k0 + 1);
    pad.send({ t: "test-throw" });
    await until("the server stopping", () => other.proc.exitCode !== null, 5000);
    assert.equal(other.proc.exitCode, 1);
    assert.match(other.err, /thrown for the test/);
    assert.deepEqual(other.keys.slice(k0).map((k) => k.dir), ["d", "u"], other.lines.slice(-6).join(" | "));
  });
});

test("at the end, every key that went down came up", async () => {
  await quiet(500);
  const down = new Map();
  for (const k of srv.keys) down.set(k.key, (down.get(k.key) || 0) + (k.dir === "d" ? 1 : -1));
  assert.deepEqual([...down].filter(([, n]) => n !== 0), []);
  // Nothing went wrong on the way. (Away from Windows the server says its helpers can't be built.)
  assert.equal(srv.err.replace(/^.*(ExperimentalWarning|--trace-warnings|unavailable: ).*$/gm, "").trim(), "");
});
