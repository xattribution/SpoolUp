// Tests for the game link as a whole: a dry run of SpoolUp against a made-up Star Citizen
// (tools/fake-sc.js), with a tablet on /ws. They check what a player would see and what
// the game would get: the game's state reaches the deck, one tap is one press by either
// path, a lost answer presses nothing, a hold ends on the path it began, the link comes
// back after the game does, nothing private leaves the PC, and without the game's
// service everything is as it was in 2.2.1.
//
//   node --test tools/test-gamelink.js
//
// Node 22 alone, any system; it takes about a minute and a half. It copies what the server needs
// into a temporary folder, so your config.json is left alone. The made-up game's
// definitions are its own, with shuffled numbers, hidden in a fake exe. A dry run always
// counts as focused, so "no action while the game isn't in front" can't be shown here;
// tools/test-routing.js has every row of the answer table, this file the whole path.
//
// With SPOOLUP_SC_FIXTURES=<folder> set (docs/research/gamelink/protocol.md, section 12),
// the same checks also run against real definitions from that folder, which stay out of
// the repository. With SPOOLUP_OLD_TREE=<folder> set to a checkout of an earlier SpoolUp
// (2.2.1, say), the round of presses is also made there and held against this one.
// SPOOLUP_TEST_LOG=<file> keeps what the servers printed.
"use strict";
const { describe, test, before, after } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("fs");
const os = require("os");
const path = require("path");
const net = require("net");
const http2 = require("http2");
const vm = require("vm");
const { spawn } = require("child_process");
const fakeSc = require("./fake-sc");

const ROOT = path.join(__dirname, "..");
const FIX = process.env.SPOOLUP_SC_FIXTURES ? path.resolve(process.env.SPOOLUP_SC_FIXTURES) : "";
const OLD = process.env.SPOOLUP_OLD_TREE ? path.resolve(process.env.SPOOLUP_OLD_TREE) : "";
const TOKEN = "1a2b3c4d";
const MODULES = ["grpcwire.js", "scschema.js", "sclocal.js", "gamestate.js", "gamelink.js"];
const { PRIVATE } = fakeSc;
const SECRETS = [String(PRIVATE.wallet), PRIVATE.player, ...PRIVATE.ids, PRIVATE.place, PRIVATE.contract, PRIVATE.shard];
const noSocket = typeof WebSocket === "undefined" ? "needs Node 22 or newer, for its WebSocket" : false;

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
const freePort = () => new Promise((resolve) => {
  const s = net.createServer();
  s.listen(0, "127.0.0.1", () => { const { port } = s.address(); s.close(() => resolve(port)); });
});

// ---------- the dry-run server and a tablet ----------

const folders = new Map(); // a SpoolUp tree -> its copy in a temporary folder
const logs = [];
function workFolder(root = ROOT) {
  if (folders.has(root)) return folders.get(root);
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "spoolup-gamelink-"));
  folders.set(root, dir);
  // An earlier SpoolUp has fewer files.
  for (const f of ["server.js", "qr.js", "gamelog.js", "discovery.js", ...MODULES, "package.json"]) if (fs.existsSync(path.join(root, f))) fs.copyFileSync(path.join(root, f), path.join(dir, f));
  for (const d of ["public", "layouts", "keybinds", "data"]) if (fs.existsSync(path.join(root, d))) fs.cpSync(path.join(root, d), path.join(dir, d), { recursive: true });
  return dir;
}

// startServer({ game, mode, live, flags, config, root }): a dry run with the app window's
// lines on. flags false leaves out --game-link-port and --game-exe, as a player's dry run
// would. root: another SpoolUp tree to run instead of this one.
async function startServer({ game = null, gamePort = 0, exe = "", mode = "keys", live = true, flags = true, config = {}, root = ROOT } = {}) {
  const port = await freePort();
  const folder = workFolder(root);
  fs.writeFileSync(path.join(folder, "config.json"), JSON.stringify({
    port, token: TOKEN, layout: "layouts/hud.json", phoneLayout: "layouts/hud-phone.json", actionmaps: [], gameFolders: [], tapMs: 60,
    onlyWhenGameFocused: false, voice: false, voiceLanguage: "en-US", voiceConfidence: 0.6, links: [], gameLog: false, discovery: false,
    liveState: live, gameActions: mode, ...config,
  }));
  const args = ["server.js", "--dry-run", "--ui", "--port", String(port)];
  if (flags) args.push("--game-link-port", String(game ? game.port : gamePort), "--game-exe", exe || path.join(folder, "FakeCitizen.exe"));
  const proc = spawn(process.execPath, args, { cwd: folder, stdio: ["pipe", "pipe", "pipe"] });
  const srv = { proc, port, lines: [], keys: [], link: {}, links: [], err: "", ready: false };
  let pending = "";
  proc.stdout.on("data", (d) => {
    const lines = (pending + d).split(/\r?\n/);
    pending = lines.pop();
    for (const line of lines) {
      srv.lines.push(`${new Date().toISOString().slice(14, 23)} ${line}`);
      const key = /^ {2}key ([du]) (\w+ \d)$/.exec(line);
      if (key) srv.keys.push({ dir: key[1], key: key[2], at: Date.now() });
      if (!line.startsWith("@ui ")) continue;
      let ev = null;
      try { ev = JSON.parse(line.slice(4)); } catch { /* not ours */ }
      if (ev && ev.t === "gamelink") { srv.link = ev; srv.links.push(ev); }
      if (ev && ev.t === "ready") srv.ready = true;
    }
  });
  proc.stderr.on("data", (d) => { srv.err += d; });
  srv.set = (name, value) => proc.stdin.write(`set ${name} ${value}\n`);
  srv.stop = () => new Promise((resolve) => {
    logs.push(...srv.lines, srv.err, "");
    if (proc.exitCode !== null) { resolve(); return; }
    proc.once("exit", resolve);
    proc.stdin.write("quit\n");
    setTimeout(() => proc.kill(), 2000).unref();
  });
  srv.said = (text) => srv.lines.filter((l) => l.includes(text)).length;
  srv.live = () => until("the link to read frames", () => srv.link.state === "live", 15000);
  // Actions are ready: the game is connected and has listed them on this connection.
  srv.actionsReady = () => until("the game to list its actions", () => srv.link.state === "live" && srv.link.actions === "ready" && srv.link.listed > 0, 15000);
  await until(`the server to start (${srv.err})`, () => srv.ready || proc.exitCode !== null, 15000);
  assert.equal(proc.exitCode, null, `the server stopped: ${srv.err}`);
  return srv;
}

// A tablet: what it heard, and what its lamps and readouts would show from that.
function tablet(srv, query = "") {
  return new Promise((resolve, reject) => {
    const ws = new WebSocket(`ws://127.0.0.1:${srv.port}/ws?t=${TOKEN}${query}`);
    const t = { ws, heard: [], hello: null, lamps: new Map(), tele: {}, teles: [], closed: false };
    const shown = (msg) => {
      t.lamps.clear();
      for (const group of Object.keys(msg.states || {})) t.lamps.set(group, "on/press");
      for (const [group, src] of Object.entries(msg.stateSrc || {})) t.lamps.set(group, src === "unknown" ? "unknown" : `${(msg.states || {})[group] ? "on" : "off"}/game`);
    };
    ws.addEventListener("message", (e) => {
      const msg = JSON.parse(e.data);
      if (msg.t === "hb") return;
      t.heard.push(msg);
      if (msg.t === "hello") { t.hello = msg; shown(msg); resolve(t); }
      if (msg.t === "states") shown(msg);
      if (msg.t === "state") t.lamps.set(msg.group, msg.unknown ? "unknown" : `${msg.on ? "on" : "off"}/${msg.src}`);
      if (msg.t === "tele") {
        t.teles.push(msg);
        if (msg.full) t.tele = {};
        Object.assign(t.tele, msg.v);
        for (const k of msg.x || []) delete t.tele[k];
      }
    });
    ws.addEventListener("error", () => reject(new Error("the tablet couldn't connect")));
    ws.addEventListener("close", () => { t.closed = true; });
    t.send = (msg) => ws.send(JSON.stringify(msg));
    t.tap = (id) => t.send({ t: "tap", id });
    // "on/game", "off/press", "unknown", or undefined for a lamp nobody has touched.
    t.lamp = (group) => t.lamps.get(group);
    const beat = setInterval(() => { if (ws.readyState === 1) t.send({ t: "hb", n: 1 }); }, 1000);
    ws.addEventListener("close", () => clearInterval(beat));
    t.close = () => { clearInterval(beat); ws.close(); };
  });
}

// What one step did: requests the game saw, keys in the dry run, what the tablet heard.
const PRESS_WORDS = ["state", "states", "blocked", "refused", "noanswer", "unbound", "released"];
const mark = (srv, deck, game) => ({ calls: game ? game.calls.length : 0, keys: srv.keys.length, heard: deck.heard.length, at: Date.now() });
const since = (m, srv, deck, game) => {
  const keys = srv.keys.slice(m.keys);
  return {
    calls: game ? game.calls.slice(m.calls) : [],
    keys: keys.map((k) => `${k.dir} ${k.key}`),
    downs: keys.filter((k) => k.dir === "d").length,
    ups: keys.filter((k) => k.dir === "u").length,
    heard: deck.heard.slice(m.heard).filter((x) => PRESS_WORDS.includes(x.t)),
  };
};
const quiet = (ms = 400) => sleep(ms); // long enough for a tap's keys to go down and up again
function everyKeyCameUp(srv) {
  const down = new Map();
  for (const k of srv.keys) down.set(k.key, (down.get(k.key) || 0) + (k.dir === "d" ? 1 : -1));
  assert.deepEqual([...down].filter(([, n]) => n !== 0), [], "a key went down and didn't come up");
}
// Nothing the frames carried about the player is in anything a tablet, a Stream Deck or
// the app window was sent, nor in what the server printed.
function nothingPrivate(srv, clients) {
  const sent = [...srv.lines, ...clients.flatMap((c) => c.heard.map((m) => JSON.stringify(m)))];
  for (const secret of SECRETS) {
    const where = sent.find((line) => line.includes(secret));
    assert.equal(where, undefined, `"${secret}" left the server`);
  }
}

after(() => {
  if (process.env.SPOOLUP_TEST_LOG) fs.writeFileSync(process.env.SPOOLUP_TEST_LOG, logs.join("\n") + "\n");
  for (const dir of folders.values()) fs.rmSync(dir, { recursive: true, force: true });
});

// ---------- what needs no server ----------

test("the game link listens nowhere: none of its modules opens a port", () => {
  for (const f of MODULES) {
    const source = fs.readFileSync(path.join(ROOT, f), "utf8");
    assert.ok(!/\.listen\s*\(|createServer\s*\(|createSecureServer\s*\(/.test(source), `${f} opens a port`);
  }
});

test("the made-up game's definitions are its own: other numbers with every seed, and the same names", () => {
  const a = fakeSc.codec(fakeSc.defs({ generation: "C", seed: 1 }).files);
  const b = fakeSc.codec(fakeSc.defs({ generation: "C", seed: 2 }).files);
  const frame = { vehicle: { state: { lights_enabled: true, flight: { state: { gear: "deployed" } } } } };
  assert.notDeepEqual(a.encode("TelemetryStreamResponse", frame), b.encode("TelemetryStreamResponse", frame));
  for (const c of [a, b]) for (const field of ["VehicleFlightState.gear", "VehiclePowerState.powerplants", "TriggerGameActionRequest.hold_ms", "FrameHeader.sequence"]) assert.ok(c.has(field), field);
  const live = fakeSc.codec(fakeSc.defs({ generation: "A", seed: 1 }).files);
  assert.equal(live.methods.TriggerGameAction, undefined);
  assert.ok(!live.has("VehicleState.shields") && !live.has("FrameHeader"));
});

// ---------- live state ----------

// On a build like LIVE: frames, and no actions. makeGame() gives the game to run against.
function liveState(title, makeGame) {
  describe(title, { skip: noSocket }, () => {
    let game, srv, deck, pad;
    const exe = () => path.join(workFolder(), "FakeCitizen.exe");
    before(async () => {
      game = makeGame();
      await game.start();
      game.writeExe(exe());
      srv = await startServer({ game, mode: "keys" });
      deck = await tablet(srv);
      pad = await tablet(srv, "&device=streamdeck");
    });
    after(async () => {
      for (const c of [deck, pad]) if (c) c.close();
      if (srv) await srv.stop();
      if (game) await game.stop();
    });

    test("in the menus the game says nothing: the link waits, and every lamp is SpoolUp's own", async () => {
      await until("the link to wait", () => srv.link.state === "waiting");
      await until("the tablet to hear it", () => deck.tele.link === "waiting");
      assert.deepEqual(deck.hello.stateSrc, {});
      // The link says "waiting" as it opens the stream, a moment before the game sees it.
      await until("the stream to reach the game", () => game.count("TelemetryStream") >= 1);
      assert.equal(game.count("TelemetryStream"), 1);
      assert.equal(game.frames, 0);
      const m = mark(srv, deck, game);
      deck.tap("fa-lights");
      await until("the lamp", () => deck.lamp("lights") === "on/press");
      deck.tap("fa-lights");
      await until("the lamp", () => deck.lamp("lights") === "off/press");
      await quiet();
      assert.equal(since(m, srv, deck, game).downs, 2);
    });

    test("on foot: the character's readouts arrive, and the ship's lamps are unknown, not off", async () => {
      game.scene("onFoot");
      await srv.live();
      await until("the seat", () => deck.tele.seat === "foot");
      assert.equal(deck.tele.link, "live");
      assert.equal(deck.tele["me.hp"], 100);
      assert.equal(deck.tele["me.o2"], 100);
      assert.equal(deck.tele.speed, undefined);
      await until("the gear lamp to be unknown", () => deck.lamp("gear") === "unknown");
      assert.equal(deck.lamp("power"), "unknown");
    });

    test("in the seat: the game lights the lamps, and the ship's lamp test at power-up isn't a warning", async () => {
      game.scene("seated");
      await until("gear down", () => deck.lamp("gear") === "on/game");
      await until("power off", () => deck.lamp("power") === "off/game");
      game.scene("powerUp");
      await until("power on", () => ["power", "weapons-power", "thruster-power", "shield-power"].every((group) => deck.lamp(group) === "on/game"));
      await until("the readouts", () => deck.tele.seat === "pilot" && deck.tele.gear === "deployed" && deck.tele["cm.decoy"] === 20 && String(deck.tele.guns) === "2,2");
      assert.equal(deck.tele.ship, "MISC_Prospector");
      assert.equal(deck.tele["cm.noise"], 10);
      await sleep(900); // past the lamp test, and past the half second a real warning needs
      assert.deepEqual(deck.teles.filter((m) => Object.entries(m.v).some(([k, v]) => k.startsWith("warn.") && v !== "ok")), []);
    });

    test("the gear comes up in the game: the lamp follows, and nothing is pressed or sent", async () => {
      const m = mark(srv, deck, game);
      game.scene("gearUp");
      await until("gear up", () => deck.lamp("gear") === "off/game");
      await until("the readout", () => deck.tele.gear === "retracted");
      game.world.lights = true;
      game.world.power.weapons = false;
      await until("weapons off", () => deck.lamp("weapons-power") === "off/game");
      // Lights is a lamp the game must prove first: it has now been seen off and on.
      await until("lights on", () => deck.lamp("lights") === "on/game");
      const got = since(m, srv, deck, game);
      assert.deepEqual(got.keys, []);
      assert.deepEqual(got.calls, []);
    });

    test("a press of a lamp the game answers for: one key press, and the lamp waits for the game", async () => {
      const m = mark(srv, deck, game);
      deck.tap("pl-gear");
      await until("the key", () => srv.keys.length >= m.keys + 2);
      await quiet();
      const got = since(m, srv, deck, game);
      assert.equal(got.downs, 1);
      assert.equal(got.ups, 1);
      assert.deepEqual(got.heard, [], "the press didn't move the lamp");
      assert.equal(deck.lamp("gear"), "off/game");
      game.scene("gearDown");
      await until("gear down", () => deck.lamp("gear") === "on/game");
    });

    test("text from the game is data: a ship's name is cut to plain characters", async () => {
      game.world.ship = "<img src=x onerror=alert(1)>";
      await until("the name", () => deck.tele.ship === "img srcx onerroralert1");
      game.world.ship = "MISC_Prospector";
      await until("the name", () => deck.tele.ship === "MISC_Prospector");
      assert.ok(!deck.heard.some((msg) => JSON.stringify(msg).includes("<img")));
    });

    test("a Stream Deck hears the lamps and no readouts", async () => {
      assert.equal(pad.lamp("gear"), "on/game");
      assert.deepEqual(pad.heard.filter((msg) => msg.t === "tele"), []);
    });

    test("a tablet that connects now is told where things stand", async () => {
      const late = await tablet(srv);
      try {
        assert.equal(late.hello.stateSrc.gear, "game");
        assert.equal(late.hello.states.gear, true);
        assert.equal(late.lamp("weapons-power"), "off/game");
        await until("its first readouts", () => late.teles.length > 0);
        assert.equal(late.teles[0].full, true);
        assert.equal(late.teles[0].v.seat, "pilot");
        assert.equal(late.teles[0].v.link, "live");
      } finally { late.close(); }
    });

    test("leaving the seat: after three seconds the ship's lamps are unknown and its readouts gone", async () => {
      game.scene("leaveSeat");
      const left = Date.now();
      await until("the seat", () => deck.tele.seat === "foot");
      await until("the gear lamp to be unknown", () => deck.lamp("gear") === "unknown");
      assert.ok(Date.now() - left >= 2500, "a part is kept for three seconds");
      await until("the ship's readouts to go", () => deck.tele.speed === undefined && deck.tele.gear === undefined && deck.tele.ship === undefined);
      assert.equal(deck.tele["me.hp"], 100);
      game.scene("seated");
      game.scene("powerUp");
      await until("gear down", () => deck.lamp("gear") === "on/game");
    });

    test("the game quits and comes back: the lamps carry on from its last word, then follow it again", async () => {
      const lists = srv.said("read the game's definitions");
      await game.stop();
      await until("the link to notice", () => srv.link.state === "connecting");
      await until("the lamp to fall back", () => deck.lamp("gear") === "on/press");
      await until("the readouts to go", () => deck.tele.link === "connecting" && deck.tele.seat === undefined);
      // With the game gone a press moves the lamp, as it did before the game link.
      const m = mark(srv, deck, game);
      deck.tap("pl-gear");
      await until("the lamp", () => deck.lamp("gear") === "off/press");
      await quiet();
      assert.equal(since(m, srv, deck, game).downs, 1);
      await game.start();
      await srv.live();
      // The ship's gear is still down, whatever was pressed meanwhile.
      await until("the game's word", () => deck.lamp("gear") === "on/game");
      await until("the readouts", () => deck.tele.link === "live" && deck.tele.seat === "pilot");
      assert.equal(srv.said("read the game's definitions"), lists, "the same exe isn't read twice");
      assert.equal(game.connections, 2);
    });

    test("patch day: a new exe with other numbers is read anew, and the lamps are right", async () => {
      if (!game.defs.seed) return; // real definitions have one set of numbers
      const reads = srv.said("read the game's definitions");
      await game.stop();
      await until("the link to notice", () => srv.link.state === "connecting");
      game.patch({ seed: game.defs.seed + 1 });
      game.writeExe(exe());
      game.scene("gearUp");
      await game.start();
      await srv.live();
      await until("gear up", () => deck.lamp("gear") === "off/game");
      await until("the readouts", () => deck.tele.gear === "retracted" && deck.tele.seat === "pilot" && deck.tele["cm.decoy"] === 20);
      assert.equal(srv.said("read the game's definitions"), reads + 1);
      game.scene("gearDown");
      await until("gear down", () => deck.lamp("gear") === "on/game");
    });

    test("a frame nobody can read is dropped, and the stream goes on", async () => {
      game.push(Buffer.from([0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01]));
      game.push(Buffer.from([0x0a, 0x7f, 0x01]));
      game.world.decoys = 19;
      await until("the next readout", () => deck.tele["cm.decoy"] === 19);
      assert.equal(srv.link.state, "live");
      game.world.decoys = 20;
    });

    test("the game ends the stream and stays: the link connects again", async () => {
      const connections = game.connections;
      game.endStreams(0);
      await until("the link to notice", () => srv.link.state === "connecting");
      await until("the lamp to fall back", () => deck.lamp("gear") === "on/press");
      await srv.live();
      await until("the game's word", () => deck.lamp("gear") === "on/game");
      assert.equal(game.connections, connections + 1);
    });

    test("the game turns the stream down: the link says so, and tries again when a setting is changed", async () => {
      game.endStreams(7);
      await until("the link to say so", () => srv.link.state === "refused");
      await until("the tablet to hear it", () => deck.tele.link === "refused" && deck.lamp("gear") === "on/press");
      srv.set("liveState", "on");
      await srv.live();
      await until("the game's word", () => deck.lamp("gear") === "on/game" && deck.tele.seat === "pilot");
    });

    test("live state off: the lamps are SpoolUp's again; back on, the game's", async () => {
      assert.deepEqual([srv.link.mode, srv.link.actions, srv.link.liveState], ["keys", "off", true], "what the app window is told with buttons on keys");
      srv.set("liveState", "off");
      await until("the lamp to fall back", () => deck.lamp("gear") === "on/press");
      await until("the readouts to go", () => deck.tele.link === "off" && deck.tele.seat === undefined);
      const late = await tablet(srv);
      try { assert.deepEqual(late.hello.stateSrc, {}); assert.equal(late.hello.states.gear, true); } finally { late.close(); }
      srv.set("liveState", "on");
      await until("the game's word", () => deck.lamp("gear") === "on/game");
      await until("the readouts", () => deck.tele.link === "live" && deck.tele.seat === "pilot");
    });

    test("no tablet message changes a setting, and /ws without the pairing code hears nothing", async () => {
      for (const msg of [{ t: "set", name: "gameActions", value: "api" }, { t: "setting", gameActions: "api" }, { t: "gameActions", value: "api" }, { t: "set", name: "liveState", value: "off" }]) deck.send(msg);
      await sleep(300);
      const config = JSON.parse(fs.readFileSync(path.join(workFolder(), "config.json"), "utf8"));
      assert.equal(config.gameActions, "keys");
      assert.equal(config.liveState, true);
      assert.equal(srv.link.mode, "keys");
      const heard = await new Promise((resolve) => {
        const ws = new WebSocket(`ws://127.0.0.1:${srv.port}/ws?t=00000000`);
        const got = [];
        ws.addEventListener("message", (e) => got.push(e.data));
        ws.addEventListener("close", () => resolve(got));
        ws.addEventListener("error", () => resolve(got));
        setTimeout(() => { ws.close(); resolve(got); }, 1500);
      });
      assert.deepEqual(heard, []);
    });

    test("the deck's own copy of the readouts (public/tele.js) ends where the messages do", () => {
      const page = { window: {}, console };
      vm.runInNewContext(fs.readFileSync(path.join(ROOT, "public", "tele.js"), "utf8"), page);
      const seen = new Set();
      for (const msg of deck.teles) { page.window.DeckTele.feed(msg); for (const k of Object.keys(msg.v)) seen.add(k); }
      assert.ok(seen.size > 20, "the tablet heard readouts");
      for (const key of seen) assert.deepEqual(page.window.DeckTele.get(key), deck.tele[key], key);
      assert.equal(page.window.DeckTele.link(), "live");
      assert.equal(page.window.DeckTele.get("seat"), "pilot");
    });

    test("at the end: nothing private left the server, and the game was only read", () => {
      nothingPrivate(srv, [deck, pad]);
      assert.deepEqual(game.complaints, []);
      // With buttons on keys the game isn't even asked for its actions.
      assert.deepEqual([...new Set(game.requests.map((r) => r.call))].sort(), ["Health", "TelemetryStream"]);
      everyKeyCameUp(srv);
    });
  });
}

// ---------- actions ----------

// On a build that takes actions, with buttons set to "auto".
function actions(title, makeGame, real = false) {
  describe(title, { skip: noSocket }, () => {
    let game, srv, deck;
    const relisted = (lists) => until("the game to list its actions again", () => game.lists > lists && srv.link.state === "live" && srv.link.actions === "ready", 15000);
    // After an answer nobody could read: connected and listed again, and paused all the same.
    const relistedPaused = (lists) => until("the game to list its actions again", () => game.lists > lists && srv.link.state === "live" && srv.link.listed > 0 && srv.link.actions === "paused", 15000);
    // Setting buttons back to keys ends a pause, so the next test needn't wait half a minute.
    const unpause = async () => {
      srv.set("gameActions", "keys");
      await until("actions off", () => srv.link.actions === "off");
      srv.set("gameActions", "auto");
      await srv.actionsReady();
    };
    // One tap of Lights, and what came of it.
    const tapLights = async (wait = 400) => {
      const m = mark(srv, deck, game);
      deck.tap("fa-lights");
      await until("the request", () => game.calls.length > m.calls);
      await quiet(wait);
      return since(m, srv, deck, game);
    };
    before(async () => {
      game = makeGame();
      game.rateLimitMs = 0;
      game.scene("seated");
      game.scene("powerUp");
      await game.start();
      game.writeExe(path.join(workFolder(), "FakeCitizen.exe"));
      srv = await startServer({ game, mode: "auto" });
      deck = await tablet(srv);
      await srv.actionsReady();
      await until("the lamps", () => deck.lamp("gear") === "on/game");
    });
    after(async () => {
      if (deck) deck.close();
      if (srv) await srv.stop();
      if (game) await game.stop();
    });

    test("one tap by action: one request, no key, and the lamp follows the game", async () => {
      const first = await tapLights();
      assert.deepEqual(first.calls.map((c) => [c.name, c.holdMs]), [["v_lights", undefined]]);
      assert.deepEqual(first.keys, []);
      assert.equal(game.world.lights, true);
      // The game has now shown the lamp both ways, so it answers for it from here on.
      await until("the game's word", () => deck.lamp("lights") === "on/game");
      const second = await tapLights();
      assert.equal(second.calls.length, 1);
      assert.deepEqual(second.keys, []);
      await until("the game's word", () => deck.lamp("lights") === "off/game");
      assert.deepEqual(second.heard.filter((msg) => msg.src === "press"), [], "the press itself no longer moves the lamp");
    });

    test("the request is the bytes the official library writes", { skip: !real && "needs real definitions" }, async () => {
      const got = await tapLights();
      assert.deepEqual(got.calls[0].body, fs.readFileSync(path.join(FIX, "golden", "trigger-request-v_lights.bin")));
      await tapLights();
    });

    test("one tap by keys: a button the table keeps on keys sends the game nothing", async () => {
      const m = mark(srv, deck, game);
      deck.tap("cr-doors-toggle"); // ralt+o
      await until("the keys", () => srv.keys.length >= m.keys + 4);
      await quiet();
      const got = since(m, srv, deck, game);
      assert.deepEqual(got.calls, []);
      assert.equal(got.downs, 2);
      assert.equal(got.ups, 2);
    });

    test("the game says it did nothing: the keys are pressed once, and its words stay on the PC", async () => {
      game.answers.set("v_lights", { status: "FAILED", message: "made up words from the game" });
      const got = await tapLights();
      game.answers.clear();
      assert.equal(got.calls.length, 1);
      assert.equal(got.downs, 1);
      assert.equal(got.ups, 1);
      assert.ok(!deck.heard.some((msg) => JSON.stringify(msg).includes("made up words")));
    });

    test("on foot the game refuses a ship's action: no key, and the tablet is told", async () => {
      game.scene("onFoot");
      const got = await tapLights();
      assert.equal(got.calls.length, 1);
      assert.deepEqual(got.keys, []);
      assert.deepEqual(got.heard, [{ t: "refused", id: "fa-lights", why: "inactive" }]);
      game.scene("seated");
      game.scene("powerUp");
    });

    test("too soon again for the game: no key, and no second request", async () => {
      await tapLights();
      game.rateLimitMs = 5000;
      const got = await tapLights();
      game.rateLimitMs = 0;
      assert.equal(got.calls.length, 1);
      assert.deepEqual(got.keys, []);
      assert.deepEqual(got.heard, [{ t: "refused", id: "fa-lights", why: "limited" }]);
      await tapLights(); // the lamp back to off
    });

    const lost = [
      ["no answer in time", { hang: true }],
      ["an answer that comes too late", { status: "OK", delayMs: 2500, noEffect: true }],
      ["a reset in the middle of the call", { reset: http2.constants.NGHTTP2_INTERNAL_ERROR, headers: true }],
      ["a reset before any answer", { reset: http2.constants.NGHTTP2_CANCEL }],
      ["the connection closing with the request in", { hangUp: true }],
      ["a status no one knows", { number: 99 }],
    ];
    for (const [what, how] of lost) {
      test(`${what}: no key, "No answer from the game", the request is never sent again, and the next tap presses keys`, async () => {
        const lists = game.lists;
        game.answers.set("v_lights", how);
        const m = mark(srv, deck, game);
        deck.tap("fa-lights");
        await until("the tablet to hear", () => deck.heard.slice(m.heard).some((msg) => msg.t === "noanswer"), 5000);
        const took = Date.now() - m.at;
        if (how.hang || how.delayMs) assert.ok(took >= 1500 && took < 3000, `told after ${took} ms`);
        // Connected again, the actions listed again, and past the late answer: for half a
        // minute the next tap is keys from the start all the same, with the game still
        // answering as it did.
        await relistedPaused(lists);
        await sleep(how.delayMs ? 1200 : 300);
        assert.equal(since(m, srv, deck, game).downs, 0, "no key for the unanswered tap");
        deck.tap("fa-lights");
        await until("the keys", () => srv.keys.length >= m.keys + 2);
        await quiet();
        game.answers.clear();
        const got = since(m, srv, deck, game);
        assert.equal(got.calls.length, 1);
        assert.equal(got.downs, 1);
        assert.equal(got.ups, 1);
        assert.deepEqual(got.heard.filter((msg) => msg.t === "noanswer" || msg.t === "refused"), [{ t: "noanswer", id: "fa-lights" }]);
        await unpause();
      });
    }

    test("a refused request proves the game did nothing: one key press", async () => {
      game.answers.set("v_lights", { refuse: true });
      const got = await tapLights();
      game.answers.clear();
      assert.equal(got.calls.length, 1);
      assert.equal(got.downs, 1);
      assert.equal(got.ups, 1);
      assert.deepEqual(got.heard.filter((msg) => msg.t === "noanswer" || msg.t === "refused"), []);
    });

    test("the game says it stopped reading before the request: one key press, and the link comes back", async () => {
      const lists = game.lists;
      game.answers.set("v_lights", { goaway: true });
      const got = await tapLights();
      game.answers.clear();
      assert.equal(got.calls.length, 1);
      assert.equal(got.downs, 1);
      assert.equal(got.ups, 1);
      assert.deepEqual(got.heard.filter((msg) => msg.t === "noanswer" || msg.t === "refused"), []);
      await relisted(lists);
    });

    test("a hold that began as an action ends as one: one request with the time held, no key", async () => {
      const m = mark(srv, deck, game);
      deck.send({ t: "down", id: "md-ping" });
      await sleep(700);
      assert.equal(game.calls.length, m.calls, "nothing is sent while the finger is down");
      deck.send({ t: "up", id: "md-ping" });
      await until("the request", () => game.calls.length > m.calls);
      await quiet();
      const got = since(m, srv, deck, game);
      assert.equal(got.calls.length, 1);
      assert.equal(got.calls[0].name, "v_invoke_ping");
      assert.ok(got.calls[0].holdMs >= 600 && got.calls[0].holdMs <= 1500, `held ${got.calls[0].holdMs} ms`);
      assert.deepEqual(got.keys, []);
    });

    test("a hold that began on keys is released on keys, though the game came back meanwhile", async () => {
      await game.stop();
      await until("the link to notice", () => srv.link.state !== "live" && srv.link.actions !== "ready");
      const m = mark(srv, deck, game);
      deck.send({ t: "down", id: "md-ping" });
      await until("the key to go down", () => srv.keys.length === m.keys + 1);
      await game.start();
      await srv.actionsReady();
      assert.deepEqual(since(m, srv, deck, game).keys.map((k) => k[0]), ["d"], "the key is still down");
      deck.send({ t: "up", id: "md-ping" });
      await until("the key to come up", () => srv.keys.length === m.keys + 2);
      await quiet();
      const got = since(m, srv, deck, game);
      assert.deepEqual(got.calls, []);
      assert.deepEqual(got.keys.map((k) => k[0]), ["d", "u"]);
      assert.equal(got.keys[0].slice(2), got.keys[1].slice(2));
    });

    test("a hold that began as an action, with the game gone at the lift: one key press, let go again", async () => {
      const m = mark(srv, deck, game);
      deck.send({ t: "down", id: "md-ping" });
      await sleep(300);
      await game.stop();
      await until("the link to notice", () => srv.link.state !== "live");
      deck.send({ t: "up", id: "md-ping" });
      await until("the key to come up", () => srv.keys.length === m.keys + 2);
      const got = since(m, srv, deck, game);
      assert.deepEqual(got.calls, []);
      assert.deepEqual(got.keys.map((k) => k[0]), ["d", "u"]);
      await game.start();
      await srv.actionsReady();
    });

    test("quantum travel and a hit on the shields reach the deck, and move nothing", async () => {
      const m = mark(srv, deck, game);
      game.scene("flying");
      await until("gear up", () => deck.lamp("gear") === "off/game");
      game.scene("quantum");
      await until("the jump", () => deck.tele.qt === "traveling" && deck.tele["qt.eta"] === 42 && deck.tele.mm === "nav", 5000);
      await until("the jump's end", () => deck.tele.qt === "idle" && deck.tele.mm === "scm" && deck.tele["qt.eta"] === undefined, 5000);
      game.scene("shieldsHit");
      await until("the hit", () => deck.tele.shield === 55 && deck.tele["warn.hit"] === "major-flash" && deck.tele.hull === 92, 5000);
      assert.deepEqual(deck.tele["shield.faces"], [10, 80, 70, 60]);
      await until("the warning to clear", () => deck.tele["warn.hit"] === "ok", 5000);
      const got = since(m, srv, deck, game);
      assert.deepEqual(got.calls, [], "what the game reports never sends an action");
      assert.deepEqual(got.keys, [], "nor presses a key");
      game.scene("landed");
    });

    // gamelink.js asks for the list after the first frame. A build that streams in the
    // menus answers with an empty list there, so it is asked once more when the character
    // is in the world. No build has been seen to stream in the menus yet.
    test("a build that streams in the menus: the list is asked again once the character is in", async () => {
      await game.stop();
      await until("the link to notice", () => srv.link.state !== "live");
      game.menuFrames = true;
      game.scene("menus");
      const lists = game.lists;
      await game.start();
      try {
        await srv.live();
        // The first request has to reach the game while it is still in the menus: one that
        // arrives after the scene changes is answered with the full list, and no second follows.
        await until("the list to be asked in the menus", () => game.lists - lists === 1, 6000);
        game.scene("seated");
        game.scene("powerUp");
        await until("the game to list its actions", () => srv.link.actions === "ready" && srv.link.listed > 0, 6000);
        await sleep(1200);
        assert.equal(game.lists - lists, 2, "asked in the menus and once more in the world, and no more often");
      } finally {
        // Back to a game that is in the world before SpoolUp connects.
        await game.stop();
        game.menuFrames = false;
        game.scene("seated");
        game.scene("powerUp");
        await until("the link to notice", () => srv.link.state !== "live");
        await game.start();
        await srv.actionsReady();
      }
    });

    // With buttons on game actions the link stays up for them when live state is switched
    // off. The app window is told, so it doesn't show LIVE over buttons that follow taps.
    test("live state off with buttons on game actions: still connected, the window is told, and the deck's lamps are its own", async () => {
      assert.equal(srv.link.liveState, true);
      srv.set("liveState", "off");
      await until("the window to hear", () => srv.link.liveState === false);
      await until("the deck to hear", () => deck.tele.link === "off" && deck.lamp("gear").endsWith("/press"));
      assert.equal(srv.link.state, "live");
      assert.equal(srv.link.actions, "ready");
      srv.set("liveState", "on");
      await until("the window to hear", () => srv.link.liveState === true);
      await until("the game's word", () => deck.tele.link === "live" && deck.lamp("gear").endsWith("/game"));
    });

    test("at the end: every key came up, nothing private left the server, and every request was well formed", () => {
      everyKeyCameUp(srv);
      nothingPrivate(srv, [deck]);
      assert.deepEqual(game.complaints, []);
    });
  });
}

// ---------- without the game's service ----------

// A round of presses of every kind, and what each did: keys in the dry run and what the
// tablet heard, readouts aside.
async function round(srv, deck) {
  const out = [];
  const step = async (name, act, wait = 400) => {
    const m = mark(srv, deck, null);
    await act();
    await sleep(wait);
    const got = since(m, srv, deck, null);
    out.push({ name, keys: got.keys, heard: got.heard });
  };
  await step("Lights on", () => deck.tap("fa-lights"));
  await step("Lights off", () => deck.tap("fa-lights"));
  await step("Gear", () => deck.tap("pl-gear"));
  await step("Power", () => deck.tap("qt-pwr"));
  await step("Open doors", () => deck.tap("cr-doors-open"));
  await step("Close doors", () => deck.tap("cr-doors-close"));
  await step("Shields max, a long press", () => deck.tap("pw-shd-max"), 1300);
  await step("Radar Ping down", () => deck.send({ t: "down", id: "md-ping" }), 300);
  await step("Radar Ping up", () => deck.send({ t: "up", id: "md-ping" }));
  await step("Push to Talk down", () => deck.send({ t: "down", id: "cm-ptt" }), 300);
  await step("Push to Talk up", () => deck.send({ t: "up", id: "cm-ptt" }));
  await step("Lamps reset", () => deck.send({ t: "reset-states" }));
  return out;
}

describe("without the game's service everything is as it was", { skip: noSocket }, () => {
  let wanted = null;   // the round with the game link switched off entirely
  let game;
  before(async () => { game = fakeSc.create({ generation: "C", seed: 41 }); game.scene("seated"); await game.start(); game.writeExe(path.join(workFolder(), "FakeCitizen.exe")); });
  after(async () => { await game.stop(); });

  test("live state off and buttons on keys: the game is never connected to", async () => {
    const srv = await startServer({ game, mode: "keys", live: false });
    const deck = await tablet(srv);
    try {
      assert.deepEqual(deck.hello.states, {});
      assert.deepEqual(deck.hello.stateSrc, {});
      wanted = await round(srv, deck);
      // What 2.2.1 did, key by key.
      assert.deepEqual(wanted[0], { name: "Lights on", keys: ["d 26 0", "u 26 0"], heard: [{ t: "state", group: "lights", on: true, src: "press" }] });
      assert.deepEqual(wanted[1].heard, [{ t: "state", group: "lights", on: false, src: "press" }]);
      assert.deepEqual(wanted.find((s) => s.name === "Radar Ping down").keys.map((k) => k[0]), ["d"]);
      assert.deepEqual(wanted.find((s) => s.name === "Radar Ping up").keys.map((k) => k[0]), ["u"]);
      assert.equal(wanted.find((s) => s.name === "Lamps reset").heard[0].t, "states");
      assert.equal(srv.link.state, "off");
      assert.equal(game.connections, 0);
      assert.deepEqual(game.requests, []);
      assert.deepEqual(deck.teles.map((m) => m.v), [{ link: "off" }]);
      everyKeyCameUp(srv);
    } finally { deck.close(); await srv.stop(); }
  });

  for (const mode of ["keys", "auto", "api"]) {
    test(`no service on the port, buttons on "${mode}": the same keys and the same lamps, press for press`, async () => {
      const srv = await startServer({ gamePort: await freePort(), mode });
      const deck = await tablet(srv);
      try {
        assert.deepEqual(deck.hello.states, {});
        assert.deepEqual(deck.hello.stateSrc, {});
        const got = await round(srv, deck);
        assert.ok(wanted, "the round with the link off ran first");
        assert.deepEqual(got, wanted);
        assert.ok(["connecting", "not-enabled"].includes(srv.link.state), srv.link.state);
        // The readouts are one word, how the link stands, and nothing else.
        assert.deepEqual([...new Set(deck.teles.flatMap((m) => Object.keys(m.v)))], ["link"]);
        assert.deepEqual(deck.heard.filter((m) => ["refused", "noanswer", "blocked"].includes(m.t)), []);
        everyKeyCameUp(srv);
      } finally { deck.close(); await srv.stop(); }
    });
  }

  // The fields the game link added to what a tablet hears; an earlier SpoolUp has neither.
  const asBefore = (steps) => steps.map((s) => ({ ...s, heard: s.heard.map(({ src, stateSrc, ...rest }) => rest) }));
  test("an earlier SpoolUp, press for press (SPOOLUP_OLD_TREE)", { skip: !OLD && "SPOOLUP_OLD_TREE isn't set" }, async () => {
    const srv = await startServer({ root: OLD, flags: false });
    const deck = await tablet(srv);
    try {
      assert.deepEqual(asBefore(await round(srv, deck)), asBefore(wanted));
      assert.deepEqual(deck.teles, []);
    } finally { deck.close(); await srv.stop(); }
  });

  test("something else on the port (not gRPC): the same again, and the exe is never opened", async () => {
    const other = net.createServer((socket) => { socket.on("error", () => {}); socket.end("HTTP/1.1 400 Bad Request\r\n\r\n"); });
    await new Promise((resolve) => other.listen(0, "127.0.0.1", resolve));
    const srv = await startServer({ gamePort: other.address().port, mode: "auto" });
    const deck = await tablet(srv);
    try {
      assert.deepEqual(await round(srv, deck), wanted);
      assert.equal(srv.said("definitions"), 0);
    } finally { deck.close(); await srv.stop(); other.close(); }
  });
});

// ---------- a player's own dry run ----------

describe("a dry run without the test flags", { skip: noSocket }, () => {
  let game, srv, deck;
  before(async () => {
    game = fakeSc.create({ generation: "C", seed: 51 });
    game.scene("seated");
    game.scene("powerUp");
    await game.start();
    // A made-up copy of the game: its folder, its exe, and the port in its user.cfg.
    const live = path.join(workFolder(), "games", "StarCitizen", "LIVE");
    fs.mkdirSync(path.join(live, "Bin64"), { recursive: true });
    game.writeExe(path.join(live, "Bin64", "StarCitizen.exe"));
    fs.writeFileSync(path.join(live, "user.cfg"), `; made up\r\ngrpc.client.server.port = ${game.port}\r\nserver.game.telemetry.trigger.actions.enabled = 1\r\n`);
    srv = await startServer({ mode: "auto", flags: false, config: { gameFolders: [path.join(workFolder(), "games", "StarCitizen")] } });
    deck = await tablet(srv);
  });
  after(async () => {
    if (deck) deck.close();
    if (srv) await srv.stop();
    if (game) await game.stop();
  });

  test("it finds the game by its folder and the port in user.cfg, and reads its state", async () => {
    await srv.live();
    assert.equal(srv.link.channel, "LIVE");
    assert.equal(srv.link.port, game.port);
    await until("the lamps", () => deck.lamp("gear") === "on/game");
    // The lamp and the readout are two messages: the second may still be on its way.
    await until("the readouts", () => deck.tele.seat === "pilot");
  });

  test("it never sends an action: a tap is keys, whatever the game lists", async () => {
    await until("the list", () => srv.link.actions === "ready");
    const m = mark(srv, deck, game);
    deck.tap("fa-lights");
    await until("the keys", () => srv.keys.length >= m.keys + 2);
    deck.send({ t: "down", id: "md-ping" });
    await sleep(300);
    deck.send({ t: "up", id: "md-ping" });
    await quiet();
    const got = since(m, srv, deck, game);
    assert.deepEqual(got.calls, []);
    assert.equal(got.downs, 2);
    assert.equal(got.ups, 2);
    assert.equal(game.count("TriggerGameAction"), 0);
    assert.deepEqual(game.complaints, []);
  });

  // The app window's note "the actions setting and Star Citizen's file disagree" is worked
  // out when a setting arrives, not on every beat. "Set up Star Citizen..." sends the
  // setting once more after it has written the file, and the note follows.
  test("the note on the actions line follows user.cfg when the setting is sent again", async () => {
    const file = path.join(workFolder(), "games", "StarCitizen", "LIVE", "user.cfg");
    const text = fs.readFileSync(file, "utf8");
    const cfgNote = async (want) => {
      // Past the few seconds the folder's own answer is kept for.
      const seen = srv.lines.length;
      srv.set("gameActions", "auto");
      await until(`cfg ${want}`, () => srv.lines.length > seen && srv.link.cfg === want);
    };
    await cfgNote("ok");
    try {
      fs.writeFileSync(file, text.replace(/^server\.game\.telemetry\.trigger\.actions\.enabled.*$/m, "; no actions line"));
      await cfgNote("differs");
      fs.writeFileSync(file, text);
      await cfgNote("ok");
    } finally { fs.writeFileSync(file, text); }
  });
});

// ---------- the suites, on made-up definitions and on real ones ----------

liveState("live state, on a build without actions", () => fakeSc.create({ generation: "A", seed: 11 }));
actions("actions, on a build that takes them", () => fakeSc.create({ generation: "C", seed: 21 }));

if (FIX) {
  const real = (generation) => { const given = fakeSc.fromFixtures(FIX, generation); return fakeSc.create({ files: given.files, generation, listed: generation === "A" ? null : given.listed }); };
  liveState("real definitions (LIVE 4.10): live state", () => real("A"));
  actions("real definitions (5.0 PTU): actions", () => real("C"), true);

  test("real definitions: the made-up game writes messages as the official library does", () => {
    const golden = path.join(FIX, "golden");
    const cases = [["frame-on-foot-live-4.10", "A", "TelemetryStreamResponse"], ["frame-seated-live-4.10", "A", "TelemetryStreamResponse"],
      ["frame-seated-prospector-5.0-early", "B", "TelemetryStreamResponse"], ["frame-made-up-5.0.202.35026", "C", "TelemetryStreamResponse"],
      ["list-actions-112", "C", "ListTriggerableActionsResponse"], ["trigger-request-ping-hold-1500", "C", "TriggerGameActionRequest"], ["trigger-request-ping-hold-0", "C", "TriggerGameActionRequest"],
      ...fs.readdirSync(golden).filter((f) => /^trigger-response-.*\.bin$/.test(f)).map((f) => [f.slice(0, -4), "C", "TriggerGameActionResponse"])];
    for (const [stem, generation, type] of cases) {
      const codec = fakeSc.codec(fakeSc.fromFixtures(FIX, generation).files);
      const written = codec.encode(type, JSON.parse(fs.readFileSync(path.join(golden, `${stem}.json`), "utf8")));
      assert.deepEqual(written, fs.readFileSync(path.join(golden, `${stem}.bin`)), stem);
    }
  });
}
