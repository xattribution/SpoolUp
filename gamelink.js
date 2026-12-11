// The game link: SpoolUp's connection to Star Citizen's own local service, from which the
// deck's lamps and readouts come, and later the actions a button may send instead of keys.
// This file runs the life of that connection: when to try, on which port, reading the
// game's definitions, the stream of frames, the list of actions, and one word for how it
// all stands (status()). The parts it uses are handed in (grpcwire.js, scschema.js,
// sclocal.js, gamestate.js): the installer build inlines each module into server.js, so
// they can't require each other, and a test can hand in made-up ones.
//
// Rules it keeps:
//   - What the game reports changes what the deck shows, never what is pressed. Nothing
//     here starts, repeats or holds back a press.
//   - A request is written once. A lost answer is reported as unknown, never sent again;
//     after one, actions pause for a while (ACTIONS_PAUSE_MS) and presses go by keys.
//   - It reaches this PC only (sclocal.js). From the log, the player's file and the
//     environment it takes a port number and nothing else.
//   - The player's StarCitizen.exe is opened (read only, by scschema.js) after a port has
//     answered as gRPC: the game's own (2942), or one the player set. With the service
//     off nothing answers there, and the exe stays closed.
//
// The server requires this (and the installer build inlines it, scripts/build.js), so it
// uses Node's built-in modules only.
"use strict";
const path = require("path");

const DEFAULT_PORT = 2942;       // where the game listens unless told otherwise
const TRY_MS = 3000;             // between tries in the first minute ...
const TRY_FIRST_MS = 60000;
const TRY_LATER_MS = 10000;      // ... after that ...
const TRY_RARELY_MS = 60000;     // ... and while the build offers no service, or said no
const REFUSALS = 3;              // tries on one port before the next one gets its turn
const BEAT_MS = 500;
const HZ_MS = 5000;              // the frame rate is worked out this often
const QUIET_MS = 3000;           // no frame for this long: waiting again
const STREAM_MAX = 8 << 10;      // a frame is under 1 KiB; a longer one than this isn't the game's
const FRAMES_READ = 120;         // frames read in one second; the game sends about 20
const FRAMES_FLOOD = 20000;      // this many in one second isn't the game: its fastest setting sends 1000
const LIST_MAX = 256 << 10;
const ANSWER_MS = 1500;          // what one request may take
const ACTIONS_PAUSE_MS = 30000;  // after an answer nobody can read, no action is sent for this long ...
const ACTIONS_PAUSE_MAX_MS = 480000; // ... twice as long each time it happens again, up to this
const SCHEMA_AGAIN_MS = 600000;  // an exe that couldn't be read is tried again this often
const LOG_GREW_MS = 60000;       // a Game.log that grew this recently means the game runs
const HEALTH = "/grpc.health.v1.Health/Check"; // any gRPC server answers it, served or not
const ACTION_NAME = /^[A-Za-z0-9_]{1,80}$/;

// What the game's answer to an action means for the press (DESIGN.md, section 8).
// "nothing": the game says it did nothing, so keys may follow. Anything not listed here,
// status 0 and unknown numbers included, is "unknown": no key.
const VERDICTS = { ok: "ok", unknown_action: "nothing", failed: "nothing", hold_not_allowed: "nothing", filtered: "nothing", map_inactive: "inactive", rate_limited: "limited" };

const validPort = (n) => Number.isInteger(n) && n >= 1024 && n <= 65535;

// create({ parts: { grpcwire, scschema, sclocal, gamestate }, settings, game, logFacts,
//          userPort, cacheDir, table, fake, onLamps, onValues, onStatus, log }) -> Link
//   settings()  { liveState, gameActions }
//   game()      { exe, dir, channel } of the running game; exe "" when it isn't running and
//               null when nothing can say (then a growing Game.log counts). `running`,
//               when given, overrides both.
//   logFacts()  what gamelog.js read about the service, or null
//   userPort()  the port in that channel's user.cfg, or 0
//   table       data/sc-api-actions.json, parsed: the actions SpoolUp may send
//   fake        { port, exe } for tests against a made-up game, else null
// The Link: start(), stop(), again() (a setting, the game or the folder changed),
// status(), lamps(), values(), action(name) -> null | { holdable }, and
// trigger(name, { holdMs }) -> Promise<{ result, status }>, which never rejects.
function create({ parts, settings, game = () => ({}), logFacts = () => null, userPort = () => 0, cacheDir = "", table = null, fake = null,
  onLamps = () => {}, onValues = () => {}, onStatus = () => {}, log = () => {}, now = Date.now, env = process.env }) {
  const { scschema, sclocal, gamestate } = parts;
  let started = false;
  let beat = null;
  let conn = null;              // the connection being made or in use
  let state = "off";
  let actions = "off";
  let hz = 0;
  let nextTry = 0;
  let runningSince = 0;         // when the game was first seen running, 0 while it isn't
  let portAt = 0;               // which candidate port is tried
  let fails = 0;                // tries on that port that brought no frame
  let allFails = 0;             // such tries since the game started, or since the last frame
  const told = new Set();       // ports whose "connected" line is in the log, until a frame comes
  let rarely = false;           // the last try ended in a way that won't change soon
  let schemaFail = null;        // { exe, at }: definitions that couldn't be read
  let gameKey = "";
  let live = true;              // liveState, as of the last look
  let lastStatus = "";
  let pausedUntil = 0;          // no action is sent before this time: see trigger()
  let pauseMs = ACTIONS_PAUSE_MS;
  const states = new Map();     // schema id -> gamestate State; what a lamp has proven is per build

  const want = () => {
    const s = settings() || {};
    return { live: s.liveState !== false, mode: ["auto", "api"].includes(s.gameActions) ? s.gameActions : "keys" };
  };
  const facts = () => { try { return logFacts() || null; } catch { return null; } };
  const theGame = () => { try { return game() || {}; } catch { return {}; } };
  const isRunning = (g, f) => {
    if (fake) return true;
    if (typeof g.running === "boolean") return g.running;
    if (typeof g.exe === "string") return g.exe !== "";
    return Boolean(f && f.grewAt && now() - f.grewAt < LOG_GREW_MS && !f.quit);
  };
  // Ports to try, best first: where the player moved the service (the log, their file,
  // the environment), then the game's own. That is the whole list, because what answers
  // as gRPC on one of them has the exe read. Only numbers pass.
  const ports = (f) => {
    if (fake) return [fake.port].filter(validPort);
    let mine = 0;
    try { mine = Number(userPort()) || 0; } catch { mine = 0; }
    const list = [f && f.port, mine, Number(env.GRPC_CLIENT_SERVER_PORT), DEFAULT_PORT];
    return [...new Set(list.filter(validPort))];
  };

  // A pause further ahead than any pause lasts means the clock was set back: over.
  const pausing = () => pausedUntil > now() && pausedUntil - now() <= ACTIONS_PAUSE_MAX_MS;

  function status() {
    const g = theGame();
    const f = facts();
    const c = conn;
    return {
      state,
      channel: String(g.channel || ""),
      build: String((c && c.build && c.build.version) || (f && f.build) || ""),
      generation: c && c.schema ? c.schema.generation : "",
      port: c && c.spoke ? c.port : 0,
      hz,
      actions,
      listed: c ? c.listed : 0,
      usable: c ? c.usable : 0,
      external: Boolean(f && f.external),
    };
  }
  function publish() {
    const s = status();
    const text = JSON.stringify(s);
    if (text === lastStatus) return;
    lastStatus = text;
    try { onStatus(s); } catch (err) { log(`Game connection: ${err.message}`); }
  }
  function setState(next) {
    if (next !== state) {
      state = next;
      if (next !== "live" && next !== "waiting") hz = 0;
    }
    publish();
  }

  // One State per build of the game, made the first time its definitions are read.
  function stateFor(schema) {
    let st = states.get(schema.id);
    if (!st) {
      st = gamestate.create({ schema, now });
      st.onLamps((changes) => { if (conn && conn.st === st) onLamps(changes); });
      st.onValues((change) => { if (conn && conn.st === st) onValues(change); });
      states.set(schema.id, st);
    }
    return st;
  }

  // Ends the connection, if any. The lamps leave first, while the State still reports.
  function drop() {
    const c = conn;
    if (!c) return;
    if (c.st) c.st.lost();
    conn = null;
    actions = want().mode === "keys" ? "off" : "none";
    if (c.stream) c.stream.cancel();
    c.link.close();
  }

  // A try that didn't reach the game: the next one comes later, and after a few on one
  // port the next port gets its turn.
  function failed(c, why) {
    if (conn !== c) return;
    drop();
    fails++; allFails++;
    if (fails >= REFUSALS) { fails = 0; portAt++; }
    rarely = false;
    plan();
    const f = facts();
    const noSign = f ? f.service !== "running" && !f.enabledBy : now() - runningSince > TRY_FIRST_MS;
    setState(f && f.service === "none" ? "no-service" : allFails >= REFUSALS && noSign ? "not-enabled" : "connecting");
    if (why && allFails === 1) log(`Game connection: no answer from Star Citizen on port ${c.port} yet (${why}).`);
  }
  // The game answered, but not in a way a new try would change soon.
  function gaveUp(c, next, text) {
    if (conn !== c) return;
    drop();
    rarely = true;
    plan();
    if (state !== next) log(`Game connection: ${text}`);
    setState(next);
  }
  function plan() {
    const f = facts();
    const wait = rarely || (f && f.service === "none") ? TRY_RARELY_MS : now() - runningSince < TRY_FIRST_MS ? TRY_MS : TRY_LATER_MS;
    nextTry = now() + wait;
  }

  function connect(g, f) {
    const list = ports(f);
    if (!list.length) { setState("connecting"); return; }
    const port = list[portAt % list.length];
    let link;
    try { link = sclocal.open({ port, log }); } catch (err) { log(`Game connection: ${err.message}`); nextTry = now() + TRY_LATER_MS; return; }
    const c = { link, port, spoke: false, schema: null, build: null, st: null, stream: null, frames: 0, bad: 0, lastFrame: 0, hzFrames: 0, hzAt: now(),
      secondAt: 0, secondFrames: 0,
      list: new Map(), listAsked: false, listAsks: 0, listInWorld: false, listed: 0, usable: 0 };
    conn = c;
    if (state === "off" || state === "no-game") setState("connecting"); else publish();
    link.onClose(({ why }) => {
      if (conn !== c) return;
      if (c.spoke) lost(c, why); else failed(c, why);
    });
    link.ready.then(() => greet(c, g), () => {});
  }

  // Something listens on the port. Is it a gRPC server? Only then are the definitions
  // read and the stream opened.
  async function greet(c, g) {
    await c.link.unary(HEALTH, Buffer.alloc(0), { timeoutMs: ANSWER_MS });
    if (conn !== c) return;
    if (!c.link.grpc()) { failed(c, "something else answers there"); return; }
    c.spoke = true;
    const exe = fake ? fake.exe : g.exe || (g.dir ? path.join(g.dir, "Bin64", "StarCitizen.exe") : "");
    if (schemaFail && schemaFail.exe === exe && Math.abs(now() - schemaFail.at) < SCHEMA_AGAIN_MS) { gaveUp(c, "no-schema", "the game's data definitions still can't be read."); return; }
    let res;
    try { res = await scschema.load({ exe, cacheDir, log }); } catch (err) { res = { error: err.message || "unreadable" }; }
    // Noted before asking whether the connection is still there: the result is about the
    // exe, and a peer that hangs up during the read would have it read again at each try.
    const unread = !res || res.error || !res.schema;
    if (unread) schemaFail = { exe, at: now() };
    if (conn !== c) return;
    if (unread) {
      gaveUp(c, "no-schema", `couldn't read the game's data definitions from ${exe || "StarCitizen.exe"} (${(res && res.error) || "unreadable"}).`);
      return;
    }
    schemaFail = null;
    c.schema = res.schema;
    c.build = res.build || null;
    const call = c.schema.methods.TelemetryStream;
    // A request with fields means this build wants something SpoolUp doesn't know. No guess.
    if (!c.schema.empty(call.input)) { gaveUp(c, "unsupported", "this build of Star Citizen asks for something SpoolUp doesn't know yet."); return; }
    c.st = stateFor(c.schema);
    // Once for a port until it has sent a frame: something that answers there and ends
    // the stream each time would fill the log otherwise.
    if (!told.has(c.port)) {
      told.add(c.port); c.told = true;
      log(`Game connection: connected to Star Citizen on port ${c.port}${c.build && c.build.version ? ` (${c.build.version})` : ""}. Waiting for the game to send.`);
    }
    setState("waiting");
    c.stream = c.link.stream(call.path, Buffer.alloc(0), {
      max: STREAM_MAX,
      onMessage: (buf) => frame(c, call.output, buf),
      onEnd: (end) => ended(c, end),
    });
  }

  function frame(c, type, buf) {
    if (conn !== c) return;
    // A frame is the whole state, not a change, so one left unread loses nothing. Past
    // what a second needs the rest are only counted, and a flood ends the connection:
    // reading every frame of one would hold up the key presses.
    const t = now();
    if (t - c.secondAt >= 1000 || t < c.secondAt) { c.secondAt = t; c.secondFrames = 0; }
    c.secondFrames++;
    if (c.secondFrames > FRAMES_FLOOD) { gaveUp(c, "unsupported", `what answers on port ${c.port} sends more frames than Star Citizen can; it isn't read.`); return; }
    if (c.secondFrames > FRAMES_READ) { c.frames++; c.hzFrames++; c.lastFrame = t; return; }
    let decoded;
    try { decoded = c.schema.decode(type, buf); } catch { c.bad++; return; }
    c.frames++; c.hzFrames++;
    c.lastFrame = now();
    // This port is the game's: the count of tries that brought nothing starts over.
    if (c.frames === 1) { fails = 0; allFails = 0; told.delete(c.port); }
    if (state !== "live") {
      if (c.frames === 1) log("Game connection: reading live state from Star Citizen.");
      setState("live");
    }
    if (live) c.st.frame(decoded);
    // The list is empty until the character is in the world. A build that streams in the
    // menus is asked too early, so an empty list is asked for once more, when the first
    // frame with the character in it arrives.
    const inWorld = Boolean(decoded && decoded.actor);
    if (!c.listAsked) { c.listInWorld = inWorld; void list(c); }
    else if (inWorld && !c.listInWorld && !c.listed) { c.listInWorld = true; void list(c); }
  }

  function ended(c, end) {
    if (conn !== c) return;
    if (end.grpc === 7 || end.grpc === 16) { gaveUp(c, "refused", "Star Citizen refused the connection."); return; }
    // No such call: a gRPC server, but not one that streams the game's state.
    if (end.grpc === 12) { c.spoke = false; failed(c, "no telemetry there"); return; }
    // Reading frames of that length, 120 a second, would hold up the key presses as a
    // flood does, so this ends the same way.
    if (end.why === "too-long") { gaveUp(c, "unsupported", `what answers on port ${c.port} sends longer frames than Star Citizen does; it isn't read.`); return; }
    lost(c, end.why);
  }
  // A connection that worked went away: the game closed, or the service restarted. One
  // that never brought a frame counts as a try that failed, so the next port gets its
  // turn after a few: what answers here may not be the game, whose own port is another.
  function lost(c, why) {
    if (conn !== c) return;
    const was = state;
    drop();
    rarely = false;
    nextTry = now() + TRY_MS;
    if (!c.frames) {
      fails++; allFails++;
      if (fails >= REFUSALS) { fails = 0; portAt++; }
    }
    if ((was === "live" || was === "waiting") && (c.frames || c.told)) log(`Game connection: the connection to Star Citizen ended (${why}).`);
    setState("connecting");
  }

  // ---------- actions ----------

  // Asks the game which actions it takes. Asked once per connection, after the first
  // frame, and once more if that came before the character was in the world: until then
  // the list is empty. Only the newest answer counts.
  async function list(c) {
    const call = c.schema.methods.ListTriggerableActions;
    if (want().mode === "keys") { actions = "off"; publish(); return; }
    c.listAsked = true;
    if (!call || !table || !table.actions) { actions = "none"; publish(); return; }
    const asked = ++c.listAsks;
    const out = await c.link.unary(call.path, Buffer.alloc(0), { timeoutMs: ANSWER_MS, max: LIST_MAX });
    if (conn !== c || asked !== c.listAsks) return;
    c.list.clear();
    if (out.handled === "yes") {
      try {
        for (const a of c.schema.decode(call.output, out.body).actions || []) {
          if (a && typeof a.action_name === "string" && ACTION_NAME.test(a.action_name)) c.list.set(a.action_name, { holdable: a.holdable === true });
        }
      } catch { c.list.clear(); }
    }
    c.listed = c.list.size;
    c.usable = [...c.list.keys()].filter((name) => sendable(name)).length;
    actions = want().mode === "keys" ? "off" : !c.listed ? "none" : pausing() ? "paused" : "ready";
    if (c.listed) log(`Game connection: Star Citizen lists ${c.listed} actions; SpoolUp sends ${c.usable} of them.`);
    publish();
  }
  const sendable = (name) => {
    const row = Object.prototype.hasOwnProperty.call(table.actions, name) ? table.actions[name] : null;
    return Boolean(row && row.route === "api");
  };

  // null unless the game listed `name` on this connection and SpoolUp's table sends it.
  function action(name) {
    const c = conn;
    if (!c || actions !== "ready" || want().mode === "keys" || !table || !table.actions) return null;
    const listed = c.list.get(name);
    if (!listed || !sendable(name)) return null;
    return { holdable: listed.holdable && table.actions[name].hold === true };
  }

  // One request, once. The answer decides: see VERDICTS.
  async function trigger(name, { holdMs } = {}) {
    const c = conn;
    const can = action(name);
    if (!c || !can) return { result: "nothing", status: "not-listed" };
    const call = c.schema.methods.TriggerGameAction;
    if (!call) return { result: "nothing", status: "not-listed" };
    const ask = { action_name: name };
    if (holdMs !== undefined && c.schema.has(`${call.input}.hold_ms`)) ask.hold_ms = Math.max(0, Math.round(Number(holdMs) || 0));
    let body;
    try { body = c.schema.encode(call.input, ask); } catch { return { result: "nothing", status: "not-sent" }; }
    const out = await c.link.unary(call.path, body, { timeoutMs: ANSWER_MS, max: STREAM_MAX });
    // "no": the request provably wasn't handled, so the caller may press the keys.
    if (out.handled === "no") return { result: "nothing", status: out.why };
    let word = out.why;
    if (out.handled === "yes") {
      try {
        const answer = c.schema.decode(call.output, out.body);
        word = typeof answer.status === "string" ? answer.status.toLowerCase() : `status ${Number(answer.status) || 0}`;
        // The game's own words go to the console only, cut down as all text from the game
        // is (letters, digits, space, _ and -, 40 at most), and no further.
        const said = typeof answer.message === "string" ? answer.message.replace(/[^A-Za-z0-9 _-]/g, "").slice(0, 40) : "";
        if (said) log(`Game connection: ${name}: ${said}`);
      } catch { word = "broken answer"; }
    }
    // Only the words in the table count: "constructor" is a name every object answers to.
    const result = (out.handled === "yes" && Object.prototype.hasOwnProperty.call(VERDICTS, word) && VERDICTS[word]) || "unknown";
    if (word === "unknown_action") { c.list.delete(name); c.usable = [...c.list.keys()].filter(sendable).length; publish(); }
    if (word === "hold_not_allowed" && c.list.has(name)) c.list.get(name).holdable = false;
    if (out.handled === "yes" && result !== "unknown") pauseMs = ACTIONS_PAUSE_MS;
    if (result === "unknown") {
      // Nobody can say whether the game took it. Stop sending for a while, so the next
      // presses go by keys instead of each waiting out a timeout. The connection is made
      // anew at once (the lamps need it), and its list doesn't end the pause: a game
      // that lists its actions and answers none would get every press otherwise.
      log(`Game connection: no clear answer to ${name} (${word}); actions pause for ${Math.round(pauseMs / 1000)} seconds.`);
      pausedUntil = now() + pauseMs;
      pauseMs = Math.min(pauseMs * 2, ACTIONS_PAUSE_MAX_MS);
      if (conn === c) {
        drop();
        actions = "paused";
        rarely = false;
        nextTry = now();
        setState("connecting");
      }
    }
    return { result, status: word };
  }

  // ---------- the beat ----------

  function look() {
    if (!started) return;
    const w = want();
    // Buttons set back to keys: a pause is over with it.
    if (w.mode === "keys") { pausedUntil = 0; pauseMs = ACTIONS_PAUSE_MS; }
    if (!w.live && w.mode === "keys") { drop(); actions = "off"; runningSince = 0; setState("off"); return; }
    const g = theGame();
    const f = facts();
    if (!isRunning(g, f)) { drop(); runningSince = 0; setState("no-game"); return; }
    // Another copy of the game, or the same one started again: begin anew.
    const key = `${g.exe || ""}|${g.dir || ""}|${g.channel || ""}`;
    if (key !== gameKey || !runningSince) {
      if (key !== gameKey && conn) drop();
      gameKey = key;
      runningSince = now(); nextTry = 0; portAt = 0; fails = 0; allFails = 0; rarely = false; schemaFail = null; told.clear();
      pausedUntil = 0; pauseMs = ACTIONS_PAUSE_MS;
    }
    const c = conn;
    if (c) {
      if (c.st) {
        // Live state turned off: the lamps go back to what was pressed. The stream stays,
        // since it is how the link knows the game is there.
        if (live && !w.live) c.st.lost();
        c.st.tick();
        // The clock was set back: quiet and the rate count from here.
        if (now() < c.lastFrame) c.lastFrame = now();
        if (now() < c.hzAt) { c.hzAt = now(); c.hzFrames = 0; }
        if (state === "live" && now() - c.lastFrame > QUIET_MS) setState("waiting");
        if (now() - c.hzAt >= HZ_MS) {
          hz = Math.round((c.hzFrames * 1000) / (now() - c.hzAt));
          c.hzFrames = 0; c.hzAt = now();
        }
        if (w.mode === "keys") { if (actions !== "off") { actions = "off"; c.listAsked = false; c.list.clear(); c.listed = 0; c.usable = 0; } }
        else if (actions === "off") actions = "none";
        else if (actions === "paused" && c.listAsked && !pausing()) actions = c.listed ? "ready" : "none";
      }
      live = w.live;
      publish();
      return;
    }
    live = w.live;
    if (w.mode === "keys") actions = "off"; else if (actions === "off" || (actions === "paused" && !pausing())) actions = "none";
    // A try further off than any wait is long means the clock was set back: try now.
    if (now() >= nextTry || nextTry - now() > TRY_RARELY_MS) connect(g, f); else publish();
  }

  return {
    start() {
      if (started) return;
      started = true;
      beat = setInterval(look, BEAT_MS);
      if (beat.unref) beat.unref();
      look();
    },
    stop() {
      started = false;
      clearInterval(beat); beat = null;
      drop();
      runningSince = 0;
      state = "off"; actions = "off"; hz = 0;
      publish();
    },
    again() { if (started) { if (!conn) nextTry = 0; look(); } },
    status,
    lamps: () => (conn && conn.st && live ? conn.st.lamps() : {}),
    values: () => (conn && conn.st && live ? conn.st.values() : {}),
    action,
    trigger,
  };
}

module.exports = { create, VERDICTS };
