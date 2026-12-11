// Tests for --game-link-setup, the one thing in SpoolUp that writes Star Citizen's
// user.cfg (the app window's "Set up Star Citizen..." runs it).
//
//   node --test tools/test-setup.js
//
// Node alone, any system. It copies what the server needs into a temporary folder, points
// its config.json at a made-up StarCitizen folder there, and runs the command against it.
"use strict";
const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("fs");
const os = require("os");
const path = require("path");
const { spawnSync } = require("child_process");

const ROOT = path.join(__dirname, "..");
const BEGIN = '; >>> SpoolUp game connection. "Set up Star Citizen..." > Undo in SpoolUp removes these lines.';
const END = "; <<< SpoolUp game connection";
const TELEMETRY = "server.game.telemetry.enabled = 1";
const ACTIONS = "server.game.telemetry.trigger.actions.enabled";
const block = (eol, actions) => [BEGIN, TELEMETRY, ...(actions === null ? [] : [`${ACTIONS} = ${actions}`]), END].map((l) => l + eol).join("");

let dir, games;
const cfg = (channel = "LIVE") => path.join(games, channel, "user.cfg");
const read = (channel) => fs.readFileSync(cfg(channel));
const put = (bytes, channel) => fs.writeFileSync(cfg(channel), bytes);
// Runs the command; returns { code, out (the JSON), text, err }.
function run(...args) {
  const r = spawnSync(process.execPath, ["server.js", "--game-link-setup", ...args], { cwd: dir, encoding: "utf8" });
  const lines = r.stdout.trim().split("\n").filter(Boolean);
  let out = null;
  try { out = JSON.parse(lines[lines.length - 1]); } catch { /* usage errors print no JSON */ }
  return { code: r.status, out, text: r.stdout, err: r.stderr, lines };
}
// A clean made-up game folder for each test: LIVE and PTU, no user.cfg, no notes.
function fresh(settings = {}) {
  fs.rmSync(games, { recursive: true, force: true });
  fs.rmSync(path.join(dir, "gamelink"), { recursive: true, force: true });
  for (const ch of ["LIVE", "PTU"]) fs.mkdirSync(path.join(games, ch), { recursive: true });
  fs.writeFileSync(path.join(dir, "config.json"), JSON.stringify({
    port: 8765, token: "1a2b3c4d", layout: "layouts/hud.json", phoneLayout: "layouts/hud-phone.json", actionmaps: [], gameFolders: [games],
    tapMs: 60, onlyWhenGameFocused: true, voice: false, voiceLanguage: "en-US", voiceConfidence: 0.6, links: [], ...settings,
  }));
}

test.before(() => {
  dir = fs.mkdtempSync(path.join(os.tmpdir(), "spoolup-setup-"));
  for (const f of ["server.js", "qr.js", "gamelog.js", "discovery.js", "grpcwire.js", "scschema.js", "sclocal.js", "gamestate.js", "gamelink.js", "package.json"]) {
    fs.copyFileSync(path.join(ROOT, f), path.join(dir, f));
  }
  games = path.join(dir, "Made Up Games", "StarCitizen");
});
test.after(() => { if (dir) fs.rmSync(dir, { recursive: true, force: true }); });
test.beforeEach(() => fresh());

test("status lists the copies of the game and changes nothing", () => {
  put("r_displayinfo = 1\r\n");
  const r = run("status");
  assert.equal(r.code, 0);
  assert.equal(r.lines.length, 1, "one line of JSON");
  assert.deepEqual(r.out.channels.map((c) => c.channel), ["LIVE", "PTU"]);
  assert.equal(r.out.variable, "GRPC_CLIENT_SERVER_ENABLED");
  const [live, ptu] = r.out.channels;
  assert.deepEqual([live.exists, live.ours, live.changed, live.error], [true, null, false, ""]);
  assert.deepEqual(live.effective, { telemetry: null, actions: null, external: false, port: 0 });
  assert.equal(ptu.exists, false);
  assert.equal(read().toString(), "r_displayinfo = 1\r\n");
  assert.equal(fs.existsSync(cfg("PTU")), false);
  assert.deepEqual(r.out.settings, { liveState: true, gameActions: "keys" });
});

test("bad arguments change nothing and exit 1", () => {
  for (const args of [[], ["apply"], ["undo"], ["frobnicate", "--channel", "LIVE"], ["apply", "--channel", "..\\..\\Windows"], ["apply", "--channel", games],
    ["apply", "--channel", "LIVE", "--actions", "maybe"], ["apply", "--channel", "LIVE", "--file", cfg()], ["apply", "--channel", "LIVE", "--external", "1"]]) {
    const r = run(...args);
    assert.equal(r.code, 1, args.join(" "));
    assert.equal(r.out, null);
  }
  assert.equal(fs.existsSync(cfg()), false);
});

test("a channel that isn't on this PC: exit 2, nothing written", () => {
  const r = run("apply", "--channel", "EPTU");
  assert.equal(r.code, 2);
  assert.deepEqual(r.out.channels, []);
  assert.deepEqual(r.out.missing, ["EPTU"]);
  assert.deepEqual(fs.readdirSync(path.join(games, "LIVE")), []);
});

test("no file: apply creates it with the block alone, and undo removes it again", () => {
  const r = run("apply", "--channel", "LIVE", "--actions", "off");
  assert.equal(r.code, 0);
  assert.equal(read().toString(), block("\r\n", 0));
  const [live] = r.out.channels;
  assert.deepEqual([live.changed, live.exists, live.backup, live.error], [true, true, "", ""]);
  assert.deepEqual(live.ours, { telemetry: true, actions: false });
  assert.deepEqual(live.effective, { telemetry: true, actions: false, external: false, port: 0 });
  assert.equal(fs.existsSync(cfg("PTU")), false, "only the channel that was named");
  const u = run("undo", "--channel", "LIVE");
  assert.equal(u.code, 0);
  assert.equal(fs.existsSync(cfg()), false);
  assert.deepEqual(fs.readdirSync(path.join(games, "LIVE")), [], "nothing left behind");
  // What the dialog words its report from: the file is gone, and there never was a copy.
  assert.deepEqual([u.out.channels[0].exists, u.out.channels[0].backup, u.out.channels[0].error], [false, "", ""]);
});

test("an empty file gets the block, and undo leaves it empty again", () => {
  put("");
  assert.equal(run("apply", "--channel", "LIVE").code, 0);
  assert.equal(read().toString(), block("\r\n", 0));
  assert.equal(run("undo", "--channel", "LIVE").code, 0);
  assert.equal(read().length, 0);
});

for (const [name, first] of [
  ["CRLF line ends", "r_displayinfo = 1\r\n; my notes\r\nr_vsync = 0\r\n"],
  ["LF line ends", "r_displayinfo = 1\n# my notes\nr_vsync = 0\n"],
  ["no line end on the last line (CRLF)", "r_displayinfo = 1\r\nr_vsync = 0"],
  ["no line end on the last line (LF)", "r_displayinfo = 1\nr_vsync = 0"],
  ["one line with no line end", "r_displayinfo = 1"],
  ["a byte-order mark", "﻿r_displayinfo = 1\r\nr_vsync = 0\r\n"],
  ["bytes that aren't UTF-8", Buffer.from([0x72, 0x5f, 0x78, 0x20, 0x3d, 0x20, 0x31, 0x20, 0x3b, 0x20, 0xe9, 0xff, 0x80, 0x0d, 0x0a])],
]) {
  test(`${name}: the player's bytes stay, apply twice is the same, undo gives the first bytes back`, () => {
    const before = Buffer.from(first);
    put(before);
    const a = run("apply", "--channel", "LIVE", "--actions", "on");
    assert.equal(a.code, 0);
    const after = read();
    const eol = before.includes("\r\n") || !before.includes("\n") ? "\r\n" : "\n";
    const kept = after.subarray(0, before.length);
    assert.ok(kept.equals(before), "the file starts with what was there");
    assert.equal(after.subarray(before.length).toString("latin1"), (/[\r\n]$/.test(before.toString("latin1")) ? "" : eol) + block(eol, 1));
    assert.ok(fs.readFileSync(`${cfg()}.spoolup-backup`).equals(before), "a copy of the first file is kept");
    assert.deepEqual(a.out.channels[0].ours, { telemetry: true, actions: true });
    const again = run("apply", "--channel", "LIVE", "--actions", "on");
    assert.equal(again.out.channels[0].changed, false);
    assert.ok(read().equals(after));
    const u = run("undo", "--channel", "LIVE");
    assert.equal(u.code, 0);
    assert.ok(read().equals(before), "the first bytes, exactly");
    assert.ok(fs.readFileSync(`${cfg()}.spoolup-backup`).equals(before), "undo leaves the copy");
    assert.equal(u.out.channels[0].ours, null);
    assert.equal(run("undo", "--channel", "LIVE").out.channels[0].changed, false, "a second undo finds nothing");
  });
}

test("the actions line follows --actions, and gameActions when it is left out", () => {
  put("r_vsync = 0\n");
  run("apply", "--channel", "LIVE", "--actions", "on");
  assert.equal(read().toString(), "r_vsync = 0\n" + block("\n", 1));
  // Applied again with another choice: the block is replaced where it stands.
  const r = run("apply", "--channel", "LIVE", "--actions", "off");
  assert.equal(r.out.channels[0].changed, true);
  assert.equal(read().toString(), "r_vsync = 0\n" + block("\n", 0));
  fresh({ gameActions: "auto" });
  run("apply", "--channel", "LIVE");
  assert.equal(read().toString(), block("\r\n", 1));
  fresh({ gameActions: "api" });
  run("apply", "--channel", "PTU");
  assert.equal(read("PTU").toString(), block("\r\n", 1));
  fresh({ gameActions: "keys" });
  run("apply", "--channel", "LIVE");
  assert.equal(read().toString(), block("\r\n", 0));
});

test("the player's own lines: SpoolUp's block goes last and wins, and theirs come back on undo", () => {
  const mine = "Server.Game.Telemetry.Enabled = 0\r\n";
  put(mine);
  const r = run("apply", "--channel", "LIVE", "--actions", "on");
  assert.equal(read().toString(), mine + block("\r\n", 1));
  assert.deepEqual(r.out.channels[0].effective, { telemetry: true, actions: true, external: false, port: 0 });
  run("undo", "--channel", "LIVE");
  assert.equal(read().toString(), mine);
  assert.equal(run("status").out.channels[0].effective.telemetry, false);
});

test("actions off never overrules the player's own actions line", () => {
  for (const line of [`${ACTIONS} = 1`, `${ACTIONS}=0`, `${ACTIONS.toUpperCase()} = 1 ; for my other tool`]) {
    fresh();
    put(`${line}\r\n`);
    const r = run("apply", "--channel", "LIVE", "--actions", "off");
    assert.equal(read().toString(), `${line}\r\n` + block("\r\n", null), line);
    assert.equal(r.out.channels[0].note, "actions-left");
    assert.equal(r.out.channels[0].ours.actions, null);
    assert.equal(r.out.channels[0].effective.actions, !/0/.test(line.split("=")[1]));
  }
  // A line that is only a comment decides nothing.
  fresh();
  put(`; ${ACTIONS} = 1\r\n-- ${ACTIONS} = 1\r\n# ${ACTIONS} = 1\r\n`);
  const r = run("apply", "--channel", "LIVE", "--actions", "off");
  assert.equal(r.out.channels[0].note, "");
  assert.ok(read().toString().endsWith(block("\r\n", 0)));
  // With actions on, SpoolUp's line is written and wins.
  fresh();
  put(`${ACTIONS} = 0\r\n`);
  assert.equal(run("apply", "--channel", "LIVE", "--actions", "on").out.channels[0].effective.actions, true);
});

test("lines the player adds after the block stay through another apply and through undo", () => {
  put("r_vsync = 0\r\n");
  run("apply", "--channel", "LIVE", "--actions", "off");
  fs.appendFileSync(cfg(), "r_displayinfo = 3\r\nserver.game.telemetry.enabled = 0\r\n");
  const r = run("apply", "--channel", "LIVE", "--actions", "on");
  assert.equal(read().toString(), "r_vsync = 0\r\n" + block("\r\n", 1) + "r_displayinfo = 3\r\nserver.game.telemetry.enabled = 0\r\n");
  // Their later line is the last one, so it is what the game takes, and the report says so.
  assert.equal(r.out.channels[0].effective.telemetry, false);
  run("undo", "--channel", "LIVE");
  assert.equal(read().toString(), "r_vsync = 0\r\nr_displayinfo = 3\r\nserver.game.telemetry.enabled = 0\r\n");
});

test("undo keeps what the player changed since, also inside and around the block", () => {
  put("a = 1");                               // no line end: apply adds one
  run("apply", "--channel", "LIVE", "--actions", "on");
  const text = read().toString();
  // A line of their own inside the block, and one after it.
  put(text.replace(`${ACTIONS} = 1\r\n`, `${ACTIONS} = 1\r\nr_mine = 7\r\n`) + "b = 2\r\n");
  run("undo", "--channel", "LIVE");
  // SpoolUp's four lines are gone; theirs stay, and so does the line end before them.
  assert.equal(read().toString(), "a = 1\r\nr_mine = 7\r\nb = 2\r\n");
  assert.equal(run("undo", "--channel", "LIVE").out.channels[0].changed, false);
});

test("apply again keeps a line the player put inside the block", () => {
  put("a = 1\r\n");
  run("apply", "--channel", "LIVE", "--actions", "off");
  put(read().toString().replace(`${TELEMETRY}\r\n`, `${TELEMETRY}\r\nr_mine = 7\r\n`));
  run("apply", "--channel", "LIVE", "--actions", "on");
  assert.equal(read().toString(), "a = 1\r\n" + block("\r\n", 1) + "r_mine = 7\r\n");
});

test("a block the player cut short is still found, and only SpoolUp's lines go", () => {
  put(`a = 1\r\n${BEGIN}\r\n${TELEMETRY}\r\nb = 2\r\n`);
  run("undo", "--channel", "LIVE");
  assert.equal(read().toString(), "a = 1\r\nb = 2\r\n");
});

test("a file that opens the service to the network is left alone and reported", () => {
  for (const line of ["grpc.client.server.external = 1", "GRPC.Client.Server.External=true", "grpc.client.server.external = 2"]) {
    fresh();
    put(`${line}\r\n`);
    const r = run("apply", "--channel", "LIVE", "--actions", "on");
    assert.equal(r.code, 4, line);
    assert.deepEqual([r.out.channels[0].error, r.out.channels[0].changed, r.out.channels[0].effective.external], ["external", false, true]);
    assert.equal(read().toString(), `${line}\r\n`);
    assert.equal(fs.existsSync(`${cfg()}.spoolup-backup`), false);
  }
  // Set to 0, or only in a comment, it isn't open.
  for (const line of ["grpc.client.server.external = 0", "; grpc.client.server.external = 1"]) {
    fresh();
    put(`${line}\r\n`);
    assert.equal(run("apply", "--channel", "LIVE").code, 0, line);
  }
  // Undo still works on a file that was opened after SpoolUp's block went in.
  fs.appendFileSync(cfg(), "grpc.client.server.external = 1\r\n");
  assert.equal(run("undo", "--channel", "LIVE").code, 0);
  assert.equal(read().toString(), "; grpc.client.server.external = 1\r\ngrpc.client.server.external = 1\r\n");
});

test("a read-only file is reported and left alone", () => {
  put("r_vsync = 0\r\n");
  fs.chmodSync(cfg(), 0o444);
  const r = run("apply", "--channel", "LIVE", "--channel", "PTU");
  assert.equal(r.code, 4);
  const [live, ptu] = r.out.channels;
  assert.deepEqual([live.error, live.changed], ["read-only", true]);
  assert.equal(read().toString(), "r_vsync = 0\r\n");
  assert.deepEqual(fs.readdirSync(path.join(games, "LIVE")), ["user.cfg"]);
  // The other channel was done all the same.
  assert.equal(ptu.error, "");
  assert.equal(read("PTU").toString(), block("\r\n", 0));
});

test("a user.cfg that is a link, or has a second name, is left as it is and reported", (t) => {
  // One user.cfg shared by two channels. The new file is renamed over the old one, which
  // would make LIVE's a file of its own and leave the shared one as it was.
  const shared = path.join(games, "shared.cfg");
  const theirs = "r_displayinfo = 1\r\n";
  for (const how of ["symlink", "link"]) {
    fresh();
    fs.writeFileSync(shared, theirs);
    try { if (how === "symlink") fs.symlinkSync(shared, cfg()); else fs.linkSync(shared, cfg()); } catch (err) { t.diagnostic(`no ${how} here (${err.code})`); continue; }
    const r = run("apply", "--channel", "LIVE", "--actions", "off");
    assert.equal(r.code, 4, how);
    assert.deepEqual([r.out.channels[0].error, r.out.channels[0].changed], ["linked", false], how);
    assert.equal(fs.readFileSync(shared, "utf8"), theirs, how);
    assert.equal(how === "symlink" ? fs.lstatSync(cfg()).isSymbolicLink() : fs.statSync(cfg()).nlink === 2, true, `${how}: still tied to the shared file`);
    assert.deepEqual(fs.readdirSync(path.join(games, "LIVE")), ["user.cfg"], "no backup and no temporary file");
    // The dry run says the same, so the dialog's test mode doesn't promise a change.
    assert.equal(run("apply", "--channel", "LIVE", "--dry-run").out.channels[0].error, "linked", how);
  }
});

test("two-byte text without its mark at the start is left alone, as with it", () => {
  for (const text of ["r_displayinfo = 1\r\ngrpc.client.server.external = 1\r\n", "r_x = 1\r\n"]) {
    const bytes = Buffer.from(text, "utf16le");
    put(bytes);
    const r = run("apply", "--channel", "LIVE", "--actions", "on");
    assert.equal(r.code, 4);
    assert.equal(r.out.channels[0].error, "unreadable");
    assert.deepEqual(read(), bytes);
    assert.equal(fs.existsSync(`${cfg()}.spoolup-backup`), false);
  }
});

test("the block in the file twice (two files pasted together): undo takes out both, and apply leaves one", () => {
  put("r_displayinfo = 1\r\n");
  run("apply", "--channel", "LIVE", "--actions", "off");
  const once = read().toString("latin1");
  put(once + "sys_spec = 3\r\n" + once);
  const undone = run("undo", "--channel", "LIVE");
  assert.equal(undone.code, 0);
  assert.deepEqual([undone.out.channels[0].changed, undone.out.channels[0].ours, undone.out.channels[0].effective.telemetry], [true, null, null]);
  assert.equal(read().toString("latin1"), "r_displayinfo = 1\r\nsys_spec = 3\r\nr_displayinfo = 1\r\n");
  put(once + "sys_spec = 3\r\n" + once);
  const again = run("apply", "--channel", "LIVE", "--actions", "on");
  assert.equal(again.code, 0);
  assert.equal(read().toString("latin1"), "r_displayinfo = 1\r\n" + block("\r\n", 1) + "sys_spec = 3\r\nr_displayinfo = 1\r\n");
  run("undo", "--channel", "LIVE");
  assert.ok(!read().toString("latin1").includes("SpoolUp"));
});

test("the block in the file twice, actions off: the second block's actions line is SpoolUp's, so it goes and nothing is reported as left", () => {
  // Set up once with actions on, then the file pasted after itself.
  put("r_displayinfo = 1\r\n");
  run("apply", "--channel", "LIVE", "--actions", "on");
  const once = read().toString("latin1");
  for (const twice of [once + once, "r_displayinfo = 1\r\n" + block("\r\n", null) + block("\r\n", 1)]) {
    put(twice);
    const r = run("apply", "--channel", "LIVE", "--actions", "off");
    assert.equal(r.code, 0);
    const text = read().toString("latin1");
    assert.equal(text.split(BEGIN).length - 1, 1, "one block stays");
    assert.ok(text.includes(block("\r\n", 0)), "and it says actions off");
    assert.equal(text.split(ACTIONS).length - 1, 1, "the second block's actions line is gone");
    assert.equal(r.out.channels[0].note || "", "", "so no line of the player's is reported as left");
    assert.deepEqual([r.out.channels[0].ours.actions, r.out.channels[0].effective.actions], [false, false]);
  }
  // A line of the player's own, outside both blocks, is still left and still reported.
  put(`${ACTIONS} = 1\r\n` + block("\r\n", 1) + block("\r\n", 1));
  const r = run("apply", "--channel", "LIVE", "--actions", "off");
  assert.equal(read().toString("latin1"), `${ACTIONS} = 1\r\n` + block("\r\n", null));
  assert.equal(r.out.channels[0].note, "actions-left");
  assert.equal(r.out.channels[0].effective.actions, true);
});

test("a block with the earlier \"game link\" markers is SpoolUp's: status reads it, Turn on replaces it where it stands, Undo removes it", () => {
  const old = (actions) => ['; >>> SpoolUp game link. "Set up Star Citizen..." > Undo in SpoolUp removes these lines.', TELEMETRY, `${ACTIONS} = ${actions}`, "; <<< SpoolUp game link"].map((l) => l + "\r\n").join("");
  put("r_displayinfo = 1\r\n" + old(1) + "sys_spec = 3\r\n");
  assert.deepEqual(run("status").out.channels[0].ours, { telemetry: true, actions: true });
  const r = run("apply", "--channel", "LIVE", "--actions", "off");
  assert.equal(r.code, 0);
  assert.equal(read().toString("latin1"), "r_displayinfo = 1\r\n" + block("\r\n", 0) + "sys_spec = 3\r\n", "one block, with today's markers");
  put("r_displayinfo = 1\r\n" + old(0) + "sys_spec = 3\r\n");
  assert.equal(run("undo", "--channel", "LIVE").code, 0);
  assert.equal(read().toString("latin1"), "r_displayinfo = 1\r\nsys_spec = 3\r\n");
  // One of each, pasted together: one block stays.
  put(old(1) + block("\r\n", 1));
  run("apply", "--channel", "LIVE", "--actions", "on");
  assert.equal(read().toString("latin1"), block("\r\n", 1));
});

test("two copies with the same channel name: a copy is changed by its id, and the other one is left as it is", () => {
  // LIVE on two drives: an old copy left behind and the one in use.
  const other = path.join(dir, "Other Drive", "StarCitizen");
  fs.rmSync(other, { recursive: true, force: true });
  fs.mkdirSync(path.join(other, "LIVE"), { recursive: true });
  const theirs = path.join(other, "LIVE", "user.cfg");
  fs.writeFileSync(theirs, "b = 2\r\n");
  fresh({ gameFolders: [games, other] });
  put("a = 1\r\n");
  try {
    const copies = run("status").out.channels.filter((c) => c.channel === "LIVE");
    assert.equal(copies.length, 2);
    assert.ok(copies.every((c) => /^[0-9a-f]{12}$/.test(c.id)) && copies[0].id !== copies[1].id, "each copy has an id of its own");
    const mine = copies.find((c) => c.file === cfg());
    const r = run("apply", "--copy", mine.id, "--actions", "off");
    assert.equal(r.code, 0);
    assert.deepEqual(r.out.channels.map((c) => [c.file, c.changed]), [[cfg(), true]]);
    assert.equal(read().toString(), "a = 1\r\n" + block("\r\n", 0));
    assert.equal(fs.readFileSync(theirs, "utf8"), "b = 2\r\n", "the copy that wasn't named keeps its file");
    assert.deepEqual(fs.readdirSync(path.join(other, "LIVE")), ["user.cfg"], "and gets no backup");
    // The name alone fits both, so it changes neither and says so.
    const before = read().toString();
    for (const what of ["apply", "undo"]) {
      const n = run(what, "--channel", "LIVE");
      assert.equal(n.code, 4);
      assert.deepEqual(n.out.channels.map((c) => [c.error, c.changed]), [["several", false], ["several", false]]);
    }
    assert.equal(read().toString(), before);
    assert.equal(fs.readFileSync(theirs, "utf8"), "b = 2\r\n");
    // Undo by id, and an id that fits no copy.
    assert.equal(run("undo", "--copy", mine.id).code, 0);
    assert.equal(read().toString(), "a = 1\r\n");
    const none = run("apply", "--copy", "0123456789ab");
    assert.equal(none.code, 2);
    assert.deepEqual(none.out.missing, ["0123456789ab"]);
    for (const bad of ["LIVE", "0123456789AB", "0123456789abc", cfg(), "..\\..\\x"]) assert.equal(run("apply", "--copy", bad).code, 1, bad);
  } finally { fs.rmSync(other, { recursive: true, force: true }); }
});

test("undo --all takes the block out of every copy found, for the uninstaller; apply has no --all", () => {
  put("a = 1\r\n");
  run("apply", "--channel", "LIVE", "--channel", "PTU", "--actions", "off");
  assert.equal(read("PTU").toString(), block("\r\n", 0));
  assert.equal(run("apply", "--all").code, 1);
  const r = run("undo", "--all");
  assert.equal(r.code, 0);
  assert.deepEqual(r.out.channels.map((c) => [c.channel, c.changed, c.error]), [["LIVE", true, ""], ["PTU", true, ""]]);
  assert.equal(read().toString(), "a = 1\r\n");
  assert.equal(fs.existsSync(cfg("PTU")), false, "the file SpoolUp created is gone again");
  // Nothing of SpoolUp's left: it changes nothing and still exits 0.
  const again = run("undo", "--all");
  assert.equal(again.code, 0);
  assert.ok(again.out.channels.every((c) => !c.changed));
});

test("--dry-run says what it would write and writes nothing", () => {
  put("r_vsync = 0\r\n");
  const r = run("apply", "--channel", "LIVE", "--actions", "on", "--dry-run");
  assert.equal(r.code, 0);
  assert.equal(r.out.dryRun, true);
  assert.deepEqual(r.out.channels[0].lines, [BEGIN, TELEMETRY, `${ACTIONS} = 1`, END]);
  assert.equal(r.out.channels[0].changed, true);
  assert.equal(read().toString(), "r_vsync = 0\r\n");
  assert.deepEqual(fs.readdirSync(path.join(games, "LIVE")), ["user.cfg"]);
  assert.equal(fs.existsSync(path.join(dir, "gamelink")), false);
});

test("the backup is the first file, and is never written again", () => {
  put("first = 1\r\n");
  run("apply", "--channel", "LIVE");
  run("undo", "--channel", "LIVE");
  put("second = 2\r\n");
  run("apply", "--channel", "LIVE");
  assert.equal(fs.readFileSync(`${cfg()}.spoolup-backup`, "utf8"), "first = 1\r\n");
});

test("nothing it writes or says it writes opens the service, moves it or names an address", () => {
  // Every way in: both actions choices, each player line that could tempt it, twice over.
  const seen = [];
  for (const actions of ["on", "off"]) {
    for (const mine of ["", "grpc.client.server.port = 50051\r\n", "grpc.client.server.address = 0.0.0.0:2942\r\n", "grpc.client.server.external = 0\r\n", `${ACTIONS} = 1\r\n`]) {
      fresh({ gameActions: actions === "on" ? "auto" : "keys" });
      put(mine);
      for (const args of [["apply", "--channel", "LIVE", "--actions", actions], ["apply", "--channel", "LIVE"], ["apply", "--channel", "LIVE", "--dry-run"]]) {
        const r = run(...args);
        seen.push(...(r.out.channels[0].lines || []));
        const added = read().toString().slice(mine.length);
        seen.push(...added.split(/\r?\n/));
      }
    }
  }
  const allowed = new Set([BEGIN, END, TELEMETRY, `${ACTIONS} = 0`, `${ACTIONS} = 1`, ""]);
  assert.deepEqual([...new Set(seen)].filter((l) => !allowed.has(l)), []);
  assert.ok(seen.every((l) => !/external|address|port|0\.0\.0\.0|channel\.args/i.test(l)));
});

test("status reads what the newest Game.log says about the service", () => {
  fs.writeFileSync(path.join(games, "LIVE", "Game.log"), "<2026-11-29T15:18:20.000Z> Log started\nFileVersion: 4.10.201.48085\n<2026-11-29T15:18:22.955Z> [Notice] <GameTelemetry> Local services server is running on 127.0.0.1:2942\n");
  fs.writeFileSync(path.join(games, "PTU", "Game.log"), "FileVersion: 5.0.202.35026\n<2026-12-04T10:00:00.000Z> [Notice] <GRPC Server> No services configured\n");
  const [live, ptu] = run("status").out.channels;
  assert.deepEqual(live.log, { service: "running", build: "4.10.201.48085" });
  assert.deepEqual(ptu.log, { service: "none", build: "5.0.202.35026" });
});
