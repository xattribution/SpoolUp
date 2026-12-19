// A stand-in core for working on the Bridge page without SpoolUp.exe: it serves deck/ at /
// (so the Bridge is at /bridge/ and the fonts at /fonts/) and answers every Bridge route in
// docs/PROTOCOL.md §8 with made-up, scriptable state, pushed over server-sent events.
// Node built-ins only. Not shipped: the core implements these routes for real.
//
//   node deck/bridge/dev-server.mjs [port]           (default 8804)
//   http://127.0.0.1:8804/bridge/?scenario=<name>     resets the state to a scenario:
//     fresh-install no-game telemetry-off live public-network pending-pair many-devices
//     keys-only denied admin
//   &fail=<route>[,<route>]   makes those POST routes fail (e.g. fail=network/fix,telemetry/enable)
//   &slow=<ms>                how long each POST takes (default 700)
//
// Scripting (curl or the screenshot tools):
//   GET /mock/scenario?name=live         same reset as above
//   GET /mock/do?ev=<event>              pair-request | device-online | device-offline | game-start
//                                        | game-stop | telemetry-live | update | log | sse-drop | stop
import http from "node:http";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const deckDir = path.join(here, "..");
const port = Number(process.argv.find((a) => /^\d+$/.test(a))) || 8804;
const QR = JSON.parse(fs.readFileSync(path.join(here, "dev", "qr.json"), "utf8"));
const TYPES = {
  ".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8", ".json": "application/json; charset=utf-8", ".svg": "image/svg+xml",
  ".woff2": "font/woff2", ".png": "image/png", ".ico": "image/x-icon",
};
// The core's Content-Security-Policy (internal/web), so the page is tried under the same rules.
const CSP = "default-src 'self'; connect-src 'self' ws: wss:; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; " +
  "font-src 'self'; media-src 'self' data: blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'self'; form-action 'self'";

const now = () => Date.now();
const ago = (s) => now() - s * 1000;
let qrIndex = 0;
let fail = new Set();
let slow = 700;
let state;
let stopped = false;

// ---- scenarios ----

function base() {
  return {
    core: "3.0.0", pc: { id: "pc-7f3a9c", name: "GAMING-PC" }, port: 8765,
    urls: ["http://192.168.1.20:8765", "http://10.0.0.5:8765"],
    pair: { ...QR[qrIndex] },
    game: {
      installs: [{ channel: "LIVE", version: "5.0.1", running: false }, { channel: "PTU", version: "5.1.0", running: false }],
      channel: "LIVE", version: "5.0.1", running: false,
    },
    telemetry: { state: "off", supported: true, enabledInFile: false, actionsInFile: false, hasPassphrase: false, triggerable: 0 },
    keys: { ok: true, binds: 241, custom: 12, cleared: 0, focus: false, adminMismatch: false, dryRun: false },
    devices: [], pending: [],
    network: { public: false, firewall: "ok", name: "Home Wi-Fi" },
    lights: { outputs: [] },
    settings: { language: "", discoverable: true, autostart: true, updateCheck: true, gameDir: "C:\\Program Files\\Roberts Space Industries\\StarCitizen" },
    update: { available: false, version: "" },
    log: [],
  };
}

function dev(id, name, kind, online, lastSeenAgo, local = false) {
  return { id, name, kind, local, online, lastSeen: ago(lastSeenAgo) };
}

const SCENARIOS = {
  "fresh-install"(s) {
    log(s, "info", "SpoolUp 3.0.0 started on port 8765");
    log(s, "info", "Found Star Citizen LIVE 5.0.1 and PTU 5.1.0");
    log(s, "info", "Loaded 241 binds (12 of your own)");
    log(s, "info", "Pairing code ready: scan it with your tablet or phone");
  },
  "no-game"(s) {
    s.game = { installs: [], channel: "", version: "", running: false };
    s.telemetry = { state: "off", supported: null, enabledInFile: false, actionsInFile: false, hasPassphrase: false, triggerable: 0 };
    s.keys = { ok: false, binds: 0, custom: 0, cleared: 0, focus: false, adminMismatch: false, dryRun: false };
    s.settings.gameDir = "";
    log(s, "info", "SpoolUp 3.0.0 started on port 8765");
    log(s, "warn", "Star Citizen wasn't found in the usual places");
  },
  "telemetry-off"(s) {
    s.game.running = true; s.game.installs[0].running = true;
    s.telemetry.state = "disabled";
    s.keys.focus = true;
    s.devices = [dev("d1", "iPad Pro", "deck", true, 2)];
    log(s, "info", "Star Citizen LIVE 5.0.1 started");
    log(s, "info", "Game data isn't turned on in user.cfg; pressing your keybinds instead");
    log(s, "info", "iPad Pro connected");
  },
  live(s) {
    live(s);
    s.devices = [
      dev("d1", "iPad Pro", "deck", true, 1),
      dev("d2", "Pixel 8", "deck", true, 4),
      dev("d3", "Stream Deck", "streamdeck", true, 0, true),
    ];
    s.lights.outputs = [
      { id: "l1", kind: "wled", name: "Desk strip", ok: true },
      { id: "l2", kind: "hue", name: "Office ceiling", ok: true },
    ];
    for (const [lv, t] of [["info", "Star Citizen LIVE 5.0.1 started"], ["info", "Live game data connected: 193 actions available"],
      ["info", "iPad Pro connected"], ["info", "Pixel 8 connected"], ["info", "Stream Deck plugin connected"],
      ["info", "Landing Gear pressed (game)"], ["info", "Quantum Drive pressed (game)"], ["warn", "Desk strip didn't answer once; retried"]]) log(s, lv, t);
  },
  "public-network"(s) {
    s.network = { public: true, firewall: "blocked", name: "Starbucks Wi-Fi" };
    s.telemetry.enabledInFile = true; s.telemetry.actionsInFile = true;
    log(s, "info", "SpoolUp 3.0.0 started on port 8765");
    log(s, "warn", "Windows marks “Starbucks Wi-Fi” as a Public network: devices can't reach this PC");
  },
  "pending-pair"(s) {
    s.telemetry.enabledInFile = true; s.telemetry.actionsInFile = true;
    s.pending = [{ id: "r1", name: "Pixel 8", kind: "deck", pin: "4821", addr: "192.168.1.34" }];
    log(s, "info", "SpoolUp 3.0.0 started on port 8765");
    log(s, "info", "Pixel 8 (192.168.1.34) asks to connect");
  },
  "many-devices"(s) {
    live(s);
    s.devices = [
      dev("d1", "iPad Pro", "deck", true, 1),
      dev("d2", "Pixel 8", "deck", true, 3),
      dev("d3", "Stream Deck", "streamdeck", true, 0, true),
      dev("d4", "Galaxy Tab S9", "deck", false, 3600 * 5),
      dev("d5", "iPhone 15", "deck", false, 86400 * 3),
      dev("d6", "Voice plugin", "plugin", true, 0, true),
      dev("d7", "Living room iPad mini", "deck", false, 86400 * 40),
    ];
    s.lights.outputs = [
      { id: "l1", kind: "wled", name: "Desk strip", ok: true },
      { id: "l2", kind: "hue", name: "Office ceiling", ok: true },
      { id: "l3", kind: "chroma", name: "Razer keyboard", ok: false },
    ];
    for (let i = 0; i < 40; i++) log(s, i % 9 === 4 ? "warn" : "info", ["Landing Gear pressed (game)", "Pixel 8 connected", "Shields Reset pressed (keys)", "Galaxy Tab S9 disconnected", "Quantum Drive pressed (game)", "Lights: warning scene"][i % 6]);
  },
  "keys-only"(s) {
    s.game.installs = [{ channel: "LIVE", version: "4.10.3", running: true }];
    s.game.version = "4.10.3"; s.game.running = true;
    s.telemetry = { state: "disabled", supported: false, enabledInFile: false, actionsInFile: false, hasPassphrase: false, triggerable: 0 };
    s.keys.focus = true;
    s.devices = [dev("d1", "iPad Pro", "deck", true, 1)];
    log(s, "info", "Star Citizen LIVE 4.10.3 started");
    log(s, "info", "This game version has no Game Telemetry: pressing your keybinds");
  },
  denied(s) {
    s.game.running = true; s.game.installs[0].running = true;
    s.telemetry = { state: "denied", supported: true, enabledInFile: true, actionsInFile: true, hasPassphrase: true, triggerable: 0 };
    s.devices = [dev("d1", "iPad Pro", "deck", true, 1)];
    log(s, "error", "Game data: Star Citizen refused the connection (passphrase)");
  },
  admin(s) {
    s.game.running = true; s.game.installs[0].running = true;
    s.telemetry.state = "disabled";
    s.keys.adminMismatch = true;
    s.devices = [dev("d1", "iPad Pro", "deck", true, 1)];
    log(s, "warn", "Star Citizen runs as administrator; Windows blocks key presses from SpoolUp");
  },
};

function live(s) {
  s.game.running = true; s.game.installs[0].running = true;
  s.telemetry = { state: "live", supported: true, enabledInFile: true, actionsInFile: true, hasPassphrase: false, triggerable: 193 };
  s.keys.focus = true;
}

let logSeq = 0;
function log(s, level, text) {
  s.log.push({ at: now() - 60000 + (logSeq++ % 600) * 90, level, text });
  if (s.log.length > 200) s.log.splice(0, s.log.length - 200);
}
function logNow(level, text) {
  state.log.push({ at: now(), level, text });
  if (state.log.length > 200) state.log.splice(0, state.log.length - 200);
}

function reset(name) {
  logSeq = 0;
  const s = base();
  (SCENARIOS[name] || SCENARIOS["fresh-install"])(s);
  state = s; stopped = false;
  push();
}
// ---- server-sent events ----

const clients = new Set();
function push() {
  const data = "data: " + JSON.stringify(state) + "\n\n";
  for (const res of clients) res.write(data);
}

reset("fresh-install");

// ---- routes ----

const wait = (ms) => new Promise((r) => setTimeout(r, ms));
const json = (res, code, o) => { res.writeHead(code, { "content-type": "application/json; charset=utf-8", "cache-control": "no-store" }); res.end(JSON.stringify(o)); };
const fails = (route) => fail.has(route);

let discovered = [
  { kind: "wled", name: "WLED-Shelf", host: "192.168.1.41" },
  { kind: "hue", name: "Philips Hue Bridge", host: "192.168.1.12" },
  { kind: "openrgb", name: "OpenRGB SDK server", host: "127.0.0.1", port: 6742 },
];

const POSTS = {
  async "pair/new"() { qrIndex = (qrIndex + 1) % QR.length; state.pair = { ...QR[qrIndex] }; return { pair: state.pair }; },
  async "pair/approve"(b) {
    const p = state.pending.find((x) => x.id === b.id);
    if (!p) return [404, { error: "That request has expired. Ask the device to try again." }];
    state.pending = state.pending.filter((x) => x !== p);
    const id = "d" + Math.random().toString(36).slice(2, 7);
    state.devices.push({ id, name: p.name, kind: p.kind, local: false, online: false, lastSeen: now() });
    logNow("info", `${p.name} was allowed to connect`);
    setTimeout(() => { const d = state.devices.find((x) => x.id === id); if (d) { d.online = true; d.lastSeen = now(); logNow("info", `${p.name} connected`); push(); } }, 1200);
    return {};
  },
  async "pair/deny"(b) {
    const p = state.pending.find((x) => x.id === b.id);
    state.pending = state.pending.filter((x) => x.id !== b.id);
    if (p) logNow("info", `${p.name} was denied`);
    return {};
  },
  async "devices/revoke"(b) {
    const d = state.devices.find((x) => x.id === b.id);
    if (!d) return [404, { error: "That device is already gone." }];
    state.devices = state.devices.filter((x) => x !== d);
    logNow("info", `${d.name} was removed; it has to pair again`);
    return {};
  },
  async "devices/rename"(b) {
    const d = state.devices.find((x) => x.id === b.id);
    const name = String(b.name || "").trim();
    if (!d) return [404, { error: "That device is gone." }];
    if (!name || name.length > 40) return [400, { error: "Use a name of 1 to 40 characters." }];
    d.name = name;
    return {};
  },
  async "telemetry/enable"() {
    state.telemetry.enabledInFile = true; state.telemetry.actionsInFile = true; state.telemetry.hasPassphrase = false;
    if (state.telemetry.state === "denied" || state.telemetry.state === "disabled") state.telemetry.state = state.game.running ? "disabled" : "off";
    logNow("info", "Turned on game data in user.cfg (backup: user.cfg.spoolup-backup); takes effect when Star Citizen starts");
    return { backup: "user.cfg.spoolup-backup" };
  },
  async "telemetry/disable"() {
    state.telemetry.enabledInFile = false; state.telemetry.actionsInFile = false;
    logNow("info", "Removed SpoolUp's lines from user.cfg");
    return {};
  },
  async settings(b) {
    for (const k of ["language", "discoverable", "autostart", "updateCheck", "gameDir"]) if (k in b) state.settings[k] = b[k];
    if ("pcName" in b) {
      const name = String(b.pcName).trim();
      if (!name || name.length > 40) return [400, { error: "Use a name of 1 to 40 characters." }];
      state.pc.name = name;
    }
    return { settings: state.settings };
  },
  async "network/fix"() {
    await wait(1200); // the elevation prompt
    state.network.public = false; state.network.firewall = "ok";
    logNow("info", "Windows now allows SpoolUp on this network");
    return {};
  },
  async "lights/discover"() { await wait(1500); return { found: discovered }; },
  async "lights/save"(b) {
    if (!b.kind) return [400, { error: "Choose what kind of light this is." }];
    if (b.kind === "hue" && !b.id) {
      // A first save pairs with the bridge: pretend the link button was pressed.
      await wait(800);
    }
    const out = state.lights.outputs.find((o) => o.id === b.id);
    if (out) Object.assign(out, { name: b.name || out.name });
    else state.lights.outputs.push({ id: "l" + Math.random().toString(36).slice(2, 6), kind: b.kind, name: b.name || b.host || b.kind, ok: true });
    discovered = discovered.filter((d) => !(d.host === b.host && d.kind === b.kind));
    logNow("info", `Lights: ${b.name || b.kind} saved`);
    return {};
  },
  async "lights/remove"(b) { state.lights.outputs = state.lights.outputs.filter((o) => o.id !== b.id); return {}; },
  async "lights/test"(b) {
    const o = state.lights.outputs.find((x) => x.id === b.id);
    if (!o) return [404, { error: "That light is gone." }];
    if (!o.ok) return [502, { error: `${o.name} didn't answer. Check that it's on and on the same network.` }];
    logNow("info", `Lights: ${o.name} test (${b.scene || "identify"})`);
    return {};
  },
  async "game/locate"() {
    await wait(600);
    state.settings.gameDir = "D:\\Games\\StarCitizen";
    state.game = { installs: [{ channel: "LIVE", version: "5.0.1", running: false }], channel: "LIVE", version: "5.0.1", running: false };
    state.keys = { ...state.keys, ok: true, binds: 241, custom: 0 };
    logNow("info", "Found Star Citizen LIVE 5.0.1 in D:\\Games\\StarCitizen");
    return { gameDir: state.settings.gameDir };
  },
  async "deck/open"() { logNow("info", "Opened the deck on this PC"); return {}; },
  async quit() { setTimeout(() => { stopped = true; for (const r of clients) r.end(); clients.clear(); }, 200); return {}; },
};

const EVENTS = {
  "pair-request"() {
    const names = [["Pixel 8", "deck", "4821"], ["Galaxy Tab S9", "deck", "1937"], ["iPhone 15", "deck", "6604"]];
    const [name, kind, pin] = names[state.pending.length % names.length];
    state.pending.push({ id: "r" + Math.random().toString(36).slice(2, 6), name, kind, pin, addr: "192.168.1." + (30 + state.pending.length) });
    logNow("info", `${name} asks to connect`);
  },
  "device-online"() { const d = state.devices.find((x) => !x.online); if (d) { d.online = true; d.lastSeen = now(); logNow("info", `${d.name} connected`); } },
  "device-offline"() { const d = state.devices.find((x) => x.online && !x.local); if (d) { d.online = false; d.lastSeen = now(); logNow("info", `${d.name} disconnected`); } },
  "game-start"() { state.game.running = true; state.game.installs[0].running = true; state.telemetry.state = state.telemetry.enabledInFile ? "connecting" : "disabled"; logNow("info", "Star Citizen started"); },
  "game-stop"() { state.game.running = false; state.game.installs.forEach((i) => (i.running = false)); state.telemetry.state = "off"; state.keys.focus = false; logNow("info", "Star Citizen closed"); },
  "telemetry-live"() { live(state); logNow("info", "Live game data connected"); },
  update() { state.update = { available: true, version: "3.0.1" }; },
  log() { logNow(["info", "warn", "error"][Math.floor(Math.random() * 3)], "Test line " + new Date().toLocaleTimeString()); },
  "sse-drop"() { for (const r of clients) r.destroy(); clients.clear(); },
  stop() { stopped = true; for (const r of clients) r.destroy(); clients.clear(); },
};

async function body(req) {
  let s = "";
  for await (const c of req) s += c;
  try { return s ? JSON.parse(s) : {}; } catch { return null; }
}

http.createServer(async (req, res) => {
  const url = new URL(req.url, "http://x");
  const p = url.pathname;

  if (p === "/mock/scenario") { reset(url.searchParams.get("name")); return json(res, 200, { ok: true }); }
  if (p === "/mock/do") {
    if (stopped && url.searchParams.get("ev") === "start") { stopped = false; return json(res, 200, { ok: true }); }
    const ev = EVENTS[url.searchParams.get("ev")];
    if (!ev) return json(res, 404, { error: "no such event" });
    ev(); push(); return json(res, 200, { ok: true });
  }
  if (stopped && p.startsWith("/api/")) { req.socket.destroy(); return; }

  if (p === "/api/bridge/status" && req.method === "GET") return json(res, 200, state);
  if (p === "/api/bridge/events" && req.method === "GET") {
    res.writeHead(200, { "content-type": "text/event-stream", "cache-control": "no-store", connection: "keep-alive" });
    res.write("retry: 1500\n");
    res.write("data: " + JSON.stringify(state) + "\n\n");
    clients.add(res);
    req.on("close", () => clients.delete(res));
    return;
  }
  if (p.startsWith("/api/bridge/") && req.method === "POST") {
    const route = p.slice("/api/bridge/".length);
    const handler = POSTS[route];
    if (!handler) return json(res, 404, { error: "not found" });
    const b = await body(req);
    if (b === null) return json(res, 400, { error: "bad JSON" });
    await wait(slow);
    if (fails(route)) return json(res, 500, { error: route === "network/fix" ? "Windows didn't make the change: the permission prompt was canceled." : "Something went wrong (mock failure)." });
    const out = await handler(b);
    const [code, o] = Array.isArray(out) ? out : [200, { ok: true, ...out }];
    json(res, code, o);
    push();
    return;
  }
  if (p.startsWith("/api/")) return json(res, 404, { error: "not found" });

  // Opening the Bridge with ?scenario= resets the mock, so every state has a link.
  if (p === "/bridge/" || p === "/bridge/index.html") {
    if (url.searchParams.has("scenario")) reset(url.searchParams.get("scenario"));
    fail = new Set((url.searchParams.get("fail") || "").split(",").filter(Boolean));
    slow = Number(url.searchParams.get("slow") ?? 700);
  }
  if (p === "/") { res.writeHead(302, { location: "/bridge/" }); return res.end(); }

  const rel = decodeURIComponent(p.slice(1)) || "index.html";
  let file = path.normalize(path.join(deckDir, rel));
  if (!file.startsWith(deckDir)) { res.writeHead(403); return res.end(); }
  if (fs.existsSync(file) && fs.statSync(file).isDirectory()) file = path.join(file, "index.html");
  if (!fs.existsSync(file)) { res.writeHead(404, { "content-type": "text/plain" }); return res.end("not found"); }
  res.writeHead(200, { "content-type": TYPES[path.extname(file)] || "application/octet-stream", "cache-control": "no-store", "content-security-policy": CSP });
  fs.createReadStream(file).pipe(res);
}).listen(port, "127.0.0.1", () => console.log(`Bridge mock: http://127.0.0.1:${port}/bridge/?scenario=fresh-install`));
