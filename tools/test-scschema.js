// Tests for scschema.js: node --test tools/test-scschema.js
// Node alone, any system. The definitions are made up (tools/fake-schema.js), with
// shuffled field numbers, and hidden in a fake exe: the repository holds none of the
// game's own. With SPOOLUP_SC_FIXTURES=<folder> set, the last tests also read real
// definitions and messages from that folder (docs/research/gamelink/protocol.md,
// section 12); they are skipped without it.
"use strict";
const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("fs");
const os = require("os");
const path = require("path");
const crypto = require("crypto");
const scschema = require("../scschema");
const grpcwire = require("../grpcwire");
const fake = require("./fake-schema");

const { num, len, str, f32, key, varint } = fake.wire;
const TMP = fs.mkdtempSync(path.join(os.tmpdir(), "spoolup-scschema-"));
test.after(() => fs.rmSync(TMP, { recursive: true, force: true }));
let made = 0;
const write = (bytes, name = `exe-${++made}.bin`) => {
  const file = path.join(TMP, name);
  fs.writeFileSync(file, bytes);
  return file;
};
const sha256 = (bytes) => crypto.createHash("sha256").update(bytes).digest("hex");
const SMALL = { window: 64 << 10, overlap: 16 << 10 };
const isSchemaError = (err) => err instanceof scschema.SchemaError && err.name === "SchemaError";

// ---------------------------------------------------------------------------------------
// The scan.

test("the scan finds both files among decoys, imports first", async () => {
  const defs = fake.defs({ seed: 3 });
  // api.proto comes first in the file and across a window boundary; types.proto later.
  const exe = write(fake.exe({
    size: 300 << 10,
    put: [
      [1000, fake.decoys.bare("types.proto")],
      [3000, fake.decoys.empty("types.proto")],
      [5000, fake.decoys.imported("types.proto")],
      [SMALL.window - 200, defs.api],
      [150000, fake.decoys.empty("api.proto")],
      [200000, defs.types],
      [290000, fake.decoys.bare("api.proto")],
    ],
  }));
  const found = await scschema.scan(exe, SMALL);
  assert.equal(found.length, 2);
  assert.deepEqual(found[0], defs.types);
  assert.deepEqual(found[1], defs.api);
  // The same in this thread, and with the windows the server uses.
  assert.deepEqual(await scschema.scan(exe, { ...SMALL, worker: false }), found);
  assert.deepEqual(await scschema.scan(exe), found);
});

test("a file at every place around a window boundary", async () => {
  const defs = fake.defs({ seed: 4 });
  const n = defs.types.length;
  for (const back of [0, 1, 2, 3, 4, 20, 21, 22, 23, 24, 25, 60, n >> 1, n - 2, n - 1, n, n + 1, n + 2]) {
    const exe = write(fake.exe({ size: 200 << 10, put: [[SMALL.window * 2 - back, defs.types], [150000, defs.api]] }), "slide.bin");
    const found = await scschema.scan(exe, { ...SMALL, worker: false });
    assert.deepEqual(found, [defs.types, defs.api], `${back} bytes before the boundary`);
  }
});

test("the server's own window size, and a file that ends the exe", async () => {
  const defs = fake.defs({ seed: 5 });
  const size = 9 << 20;
  const exe = write(fake.exe({ size, put: [[(4 << 20) - 300, defs.types], [size - defs.api.length, defs.api]] }));
  assert.deepEqual(await scschema.scan(exe), [defs.types, defs.api]);
  assert.deepEqual(await scschema.scan(exe, { worker: false }), [defs.types, defs.api]);
});

test("of two files with one name, the longest", async () => {
  const short = fake.defs({ seed: 6, extra: false });
  const long = fake.defs({ seed: 6, extra: true });
  assert.ok(long.types.length > short.types.length);
  for (const [first, second] of [[short.types, long.types], [long.types, short.types]]) {
    const exe = write(fake.exe({ put: [[10000, first], [90000, second], [170000, long.api]] }));
    assert.deepEqual(await scschema.scan(exe, SMALL), [long.types, long.api]);
  }
});

test("an exe with no definitions, an empty one, and decoys only", async () => {
  assert.equal(await scschema.scan(write(fake.exe({}))), null);
  assert.equal(await scschema.scan(write(Buffer.alloc(0))), null);
  const decoys = write(fake.exe({ put: [[100, fake.decoys.bare("api.proto")], [9000, fake.decoys.empty("api.proto")], [20000, fake.decoys.imported("types.proto")]] }));
  assert.equal(await scschema.scan(decoys, SMALL), null);
});

test("a file cut short is left out whole", async () => {
  const defs = fake.defs({ seed: 7 });
  const whole = fake.exe({ size: 100000, put: [[20000, defs.types], [60000, defs.api]] });
  const cuts = [1, 2, 30, 31, 60, defs.api.length >> 1, defs.api.length - 9, defs.api.length - 8, defs.api.length - 1];
  for (let c = 97; c < defs.api.length; c += 97) cuts.push(c);
  for (const cut of cuts) {
    const exe = write(whole.subarray(0, 60000 + cut), "cut.bin");
    for (const worker of [false, true]) {
      assert.deepEqual(await scschema.scan(exe, { ...SMALL, worker }), [defs.types], `api.proto cut after ${cut} bytes`);
    }
    if (cut % 5 === 0) assert.deepEqual(await scschema.load({ exe }), { error: "unknown-shape" });
  }
  // The bytes after the file are noise, and the very next byte could pass for one more
  // field: the file still ends at its `syntax`.
  for (const next of [0x0a, 0x62, 0x70, 0x00, 0xff]) {
    const exe = write(fake.exe({ put: [[20000, defs.types], [20000 + defs.types.length, Buffer.from([next, 0x01, 0x01])], [60000, defs.api]] }), "next.bin");
    assert.deepEqual(await scschema.scan(exe, { ...SMALL, worker: false }), [defs.types, defs.api]);
  }
});

test("the scan runs in a worker thread, and here when one can't be had", async () => {
  const defs = fake.defs({ seed: 8 });
  const exe = write(fake.exe({ put: [[5000, defs.types], [70000, defs.api]] }));
  const threads = require("worker_threads");
  const Real = threads.Worker;
  let started = 0;
  try {
    threads.Worker = class extends Real { constructor(...args) { super(...args); started++; } };
    assert.deepEqual(await scschema.scan(exe, SMALL), [defs.types, defs.api]);
    assert.equal(started, 1);
    await scschema.scan(exe, { ...SMALL, worker: false });
    assert.equal(started, 1);
    // No worker threads at all.
    threads.Worker = class { constructor() { throw new Error("no threads here"); } };
    assert.deepEqual(await scschema.scan(exe, SMALL), [defs.types, defs.api]);
    // A worker that breaks before it reads anything, and one that just stops.
    threads.Worker = class extends Real { constructor(source, options) { super("throw new Error('broken worker')", options); } };
    assert.deepEqual(await scschema.scan(exe, SMALL), [defs.types, defs.api]);
    threads.Worker = class extends Real { constructor(source, options) { super("process.exit(0)", options); } };
    assert.deepEqual(await scschema.scan(exe, SMALL), [defs.types, defs.api]);
  } finally {
    threads.Worker = Real;
  }
});

test("the time limit", async () => {
  const defs = fake.defs({ seed: 9 });
  const exe = write(fake.exe({ size: 6 << 20, put: [[(6 << 20) - 20000, defs.types], [(6 << 20) - 5000, defs.api]] }));
  // A worker that never answers is stopped when the time is up.
  const threads = require("worker_threads");
  const Real = threads.Worker;
  try {
    threads.Worker = class extends Real { constructor(source, options) { super("setInterval(() => {}, 1000)", options); } };
    const started = Date.now();
    await assert.rejects(scschema.scan(exe, { limitMs: 150 }), { code: "ETIMEDOUT" });
    assert.ok(Date.now() - started < 3000);
    const logged = [];
    assert.deepEqual(await scschema.load({ exe, limitMs: 150, log: (line) => logged.push(line) }), { error: "unreadable" });
    assert.equal(logged.length, 1);
  } finally {
    threads.Worker = Real;
  }
  // In this thread the limit is checked between windows: 1500 of them take over 1 ms.
  await assert.rejects(scschema.scan(exe, { window: 4096, overlap: 256, limitMs: 1, worker: false }), { code: "ETIMEDOUT" });
  // And with time enough, the same exe reads fine.
  assert.equal((await scschema.scan(exe)).length, 2);
});

test("an exe that isn't there", async () => {
  await assert.rejects(scschema.scan(path.join(TMP, "nothing-here.exe")), { code: "ENOENT" });
  await assert.rejects(scschema.scan(path.join(TMP, "nothing-here.exe"), { worker: false }), { code: "ENOENT" });
  assert.deepEqual(await scschema.load({ exe: path.join(TMP, "nothing-here.exe") }), { error: "no-exe" });
  assert.deepEqual(await scschema.load({ exe: "" }), { error: "no-exe" });
  assert.deepEqual(await scschema.load({ exe: TMP }), { error: "no-exe" });
  assert.deepEqual(await scschema.load(), { error: "no-exe" });
});

// ---------------------------------------------------------------------------------------
// load() and the cache.

const cacheFiles = (dir) => fs.readdirSync(dir).filter((f) => f.endsWith(".bin")).sort();
const index = (dir) => JSON.parse(fs.readFileSync(path.join(dir, "index.json"), "utf8")).entries;
const newDir = (name) => path.join(TMP, `${name}-${++made}`);

test("load: the errors", async () => {
  const dir = newDir("cache");
  assert.deepEqual(await scschema.load({ exe: write(fake.exe({})), cacheDir: dir }), { error: "not-found" });
  const none = fake.defs({ shape: "none" });
  const logged = [];
  assert.deepEqual(await scschema.load({ exe: write(fake.exe({ put: [[100, none.types], [50000, none.api]] })), cacheDir: dir, log: (l) => logged.push(l) }), { error: "unknown-shape" });
  assert.equal(logged.length, 1);
  assert.match(logged[0], /^Game connection: /);
  // Nothing is kept for an exe that gave nothing.
  assert.equal(fs.existsSync(dir), false);
});

test("load: the cache is used the second time", async () => {
  const defs = fake.defs({ seed: 11, shape: "B" });
  const dir = newDir("cache");
  const bytes = fake.exe({ put: [[30000, defs.types], [120000, defs.api]], version: "4.10.201.48085" });
  const exe = write(bytes);
  // A whole second, so the same time can be put back exactly further down.
  const when = Math.floor(Date.now() / 1000) - 3600;
  fs.utimesSync(exe, when, when);
  const logged = [];
  const first = await scschema.load({ exe, cacheDir: dir, log: (l) => logged.push(l) });
  assert.equal(first.fromCache, false);
  assert.equal(first.changed, null);
  assert.deepEqual(first.build, { size: bytes.length, mtimeMs: when * 1000, version: "4.10.201.48085" });
  assert.equal(first.schema.generation, "B");
  assert.equal(logged.length, 1);
  assert.match(logged[0], /^Game connection: read the game's definitions from exe-\d+\.bin 4\.10\.201\.48085 in \d+ ms\.$/);

  // What was kept: the two files as a FileDescriptorSet, under the exe's size and time.
  const name = `schema-${bytes.length}-${when * 1000}.bin`;
  assert.deepEqual(cacheFiles(dir), [name]);
  const set = fs.readFileSync(path.join(dir, name));
  assert.deepEqual(set, Buffer.concat([len(1, defs.types), len(1, defs.api)]));
  assert.equal(first.schema.id, sha256(set));
  const [entry] = index(dir);
  assert.deepEqual({ ...entry, used: 0 }, { file: name, exe, size: bytes.length, mtimeMs: when * 1000, version: "4.10.201.48085", id: first.schema.id, generation: "B", used: 0 });

  // The exe's bytes replaced by noise of the same size and time: only the cache can answer.
  fs.writeFileSync(exe, fake.exe({ seed: 99 }));
  fs.utimesSync(exe, when, when);
  const second = await scschema.load({ exe, cacheDir: dir, log: (l) => logged.push(l) });
  assert.equal(second.fromCache, true);
  assert.equal(second.schema.id, first.schema.id);
  assert.deepEqual(second.build, first.build);
  assert.equal(logged.length, 1);
  assert.equal(second.schema.decode("Gauge", defs.msg("Gauge", { max: 4 })).max, 4);
});

test("load: read again when the exe's size or time changes", async () => {
  const defs = fake.defs({ seed: 12 });
  const dir = newDir("cache");
  const exe = write(fake.exe({ put: [[30000, defs.types], [120000, defs.api]] }));
  assert.equal((await scschema.load({ exe, cacheDir: dir })).fromCache, false);
  assert.equal((await scschema.load({ exe, cacheDir: dir })).fromCache, true);
  const later = new Date(Date.now() + 60000);
  fs.utimesSync(exe, later, later);
  const touched = await scschema.load({ exe, cacheDir: dir });
  assert.equal(touched.fromCache, false);
  assert.equal(touched.changed, null);           // a new build with the same definitions
  assert.equal((await scschema.load({ exe, cacheDir: dir })).fromCache, true);
  fs.writeFileSync(exe, fake.exe({ size: 300000, put: [[30000, defs.types], [120000, defs.api]] }));
  assert.equal((await scschema.load({ exe, cacheDir: dir })).fromCache, false);
  assert.equal(cacheFiles(dir).length, 3);
});

test("load: a cache file that isn't what the index says is thrown away", async () => {
  const defs = fake.defs({ seed: 13 });
  const dir = newDir("cache");
  const exe = write(fake.exe({ put: [[30000, defs.types], [120000, defs.api]] }));
  const first = await scschema.load({ exe, cacheDir: dir });
  const [name] = cacheFiles(dir);
  const good = fs.readFileSync(path.join(dir, name));

  // One byte changed: still a readable set, with other numbers in it.
  const bad = Buffer.from(good);
  bad[bad.length - 20] ^= 1;
  fs.writeFileSync(path.join(dir, name), bad);
  const again = await scschema.load({ exe, cacheDir: dir });
  assert.equal(again.fromCache, false);
  assert.equal(again.schema.id, first.schema.id);
  assert.deepEqual(fs.readFileSync(path.join(dir, name)), good);

  // The index gone, or not JSON, or naming another id: the file can't be vouched for.
  fs.unlinkSync(path.join(dir, "index.json"));
  assert.equal((await scschema.load({ exe, cacheDir: dir })).fromCache, false);
  fs.writeFileSync(path.join(dir, "index.json"), "{ not json");
  assert.equal((await scschema.load({ exe, cacheDir: dir })).fromCache, false);
  const entries = index(dir);
  entries[0].id = "0".repeat(64);
  fs.writeFileSync(path.join(dir, "index.json"), JSON.stringify({ entries }));
  assert.equal((await scschema.load({ exe, cacheDir: dir })).fromCache, false);
  assert.equal((await scschema.load({ exe, cacheDir: dir })).fromCache, true);
  // An index that points outside the folder is not followed.
  fs.writeFileSync(path.join(dir, "index.json"), JSON.stringify({ entries: [{ ...index(dir)[0], file: "../exe-1.bin" }] }));
  assert.equal((await scschema.load({ exe, cacheDir: dir })).fromCache, false);
  assert.deepEqual(cacheFiles(dir), [name]);
});

test("load: the four builds used last are kept", async () => {
  const dir = newDir("cache");
  const exes = [];
  for (let i = 0; i < 6; i++) {
    const defs = fake.defs({ seed: 20 + i });
    exes.push(write(fake.exe({ size: 200000 + i * 4096, put: [[30000, defs.types], [120000, defs.api]] })));
  }
  for (const exe of exes.slice(0, 4)) await scschema.load({ exe, cacheDir: dir });
  assert.equal(cacheFiles(dir).length, 4);
  // The first is used again, so the second is now the one used longest ago.
  assert.equal((await scschema.load({ exe: exes[0], cacheDir: dir })).fromCache, true);
  await scschema.load({ exe: exes[4], cacheDir: dir });
  await scschema.load({ exe: exes[5], cacheDir: dir });
  assert.equal(cacheFiles(dir).length, 4);
  assert.deepEqual(index(dir).map((e) => e.exe), [exes[5], exes[4], exes[0], exes[3]]);
  assert.equal((await scschema.load({ exe: exes[0], cacheDir: dir })).fromCache, true);
  assert.equal((await scschema.load({ exe: exes[1], cacheDir: dir })).fromCache, false);
  // Nothing but the four files and the index is left in the folder.
  assert.equal(fs.readdirSync(dir).length, 5);
});

test("load: an index with 200000 entries is read past and written anew", async () => {
  const dir = newDir("cache");
  const defs = fake.defs({ seed: 31 });
  const exe = write(fake.exe({ put: [[30000, defs.types], [120000, defs.api]] }));
  assert.equal((await scschema.load({ exe, cacheDir: dir })).fromCache, false);
  const [mine] = index(dir);
  const many = [];
  for (let i = 0; i < 200000; i++) many.push({ file: `schema-${1000 + i}-${i}.bin`, id: mine.id, used: i, exe: "x" });
  fs.writeFileSync(path.join(dir, "index.json"), JSON.stringify({ entries: [...many, mine] }));
  const got = await scschema.load({ exe, cacheDir: dir });
  assert.ok(got.schema, JSON.stringify(got.error));
  assert.ok(index(dir).length <= 4, `${index(dir).length} entries are kept`);
  assert.equal((await scschema.load({ exe, cacheDir: dir })).fromCache, true);
});

test("load: another server's half-written file is left alone while it is fresh, and removed once it is old", async () => {
  const dir = newDir("cache");
  const defs = fake.defs({ seed: 32 });
  const exe = write(fake.exe({ put: [[30000, defs.types], [120000, defs.api]] }));
  fs.mkdirSync(dir, { recursive: true });
  // 99999999 is no process's id here: above the highest Linux and Windows hand out.
  const theirs = [path.join(dir, "index.json.99999999.tmp"), path.join(dir, "schema-5-5.bin.99999999.tmp")];
  const mine = path.join(dir, `index.json.${process.pid}.tmp`);
  for (const f of [...theirs, mine]) fs.writeFileSync(f, "half");
  assert.equal((await scschema.load({ exe, cacheDir: dir })).fromCache, false);
  for (const f of theirs) assert.ok(fs.existsSync(f), `${path.basename(f)} is still there`);
  assert.ok(!fs.existsSync(mine), "this process's own leftover goes");
  const old = new Date(Date.now() - 120000);
  for (const f of theirs) fs.utimesSync(f, old, old);
  fs.unlinkSync(path.join(dir, "index.json")); // so that the next load writes the index again
  await scschema.load({ exe, cacheDir: dir });
  for (const f of theirs) assert.ok(!fs.existsSync(f), `${path.basename(f)} is gone`);
});

test("load: without a cache folder nothing is written", async () => {
  const defs = fake.defs({ seed: 14 });
  const exe = write(fake.exe({ put: [[30000, defs.types], [120000, defs.api]] }));
  const before = fs.readdirSync(TMP).length;
  const a = await scschema.load({ exe });
  const b = await scschema.load({ exe, cacheDir: "" });
  assert.equal(a.fromCache, false);
  assert.equal(b.fromCache, false);
  assert.equal(fs.readdirSync(TMP).length, before);
});

test("load: a patch that changes the definitions is reported", async () => {
  const dir = newDir("cache");
  const old = fake.defs({ seed: 15, shape: "B", extra: false });
  const exe = write(fake.exe({ put: [[30000, old.types], [120000, old.api]], version: "5.0.202.10025" }));
  const first = await scschema.load({ exe, cacheDir: dir });
  assert.equal(first.changed, null);

  // The same path, a new build: a frame header, two more fields, the same numbers.
  const next = fake.defs({ seed: 15, shape: "C", extra: true });
  fs.writeFileSync(exe, fake.exe({ size: 280000, put: [[40000, next.types], [150000, next.api]], version: "5.0.202.35026" }));
  const logged = [];
  const second = await scschema.load({ exe, cacheDir: dir, log: (l) => logged.push(l) });
  assert.equal(second.fromCache, false);
  assert.equal(second.build.version, "5.0.202.35026");
  assert.deepEqual(second.changed.from, { version: "5.0.202.10025", id: first.schema.id, generation: "B" });
  assert.deepEqual(second.changed.removed, []);
  assert.deepEqual(second.changed.added, [
    `Probe.added_later = ${next.no("Probe.added_later")}: string`,
    `Probe.added_part = ${next.no("Probe.added_part")}: Gauge`,
    `TelemetryStreamResponse.header = ${next.no("TelemetryStreamResponse.header")}: FrameHeader`,
  ]);
  assert.equal(logged.length, 2);
  assert.equal(logged[1], "Game connection: this build of the game changed its definitions (5.0.202.10025 to 5.0.202.35026): 3 added, 0 removed."
    + " Added: Probe.added_later, Probe.added_part, TelemetryStreamResponse.header.");
  // Loading it again says nothing more.
  const third = await scschema.load({ exe, cacheDir: dir, log: (l) => logged.push(l) });
  assert.equal(third.fromCache, true);
  assert.equal(third.changed, null);
  assert.equal(logged.length, 2);
  // Another copy of the game (another path) is not a patch of this one.
  const other = write(fake.exe({ size: 310000, put: [[30000, old.types], [120000, old.api]] }));
  assert.equal((await scschema.load({ exe: other, cacheDir: dir })).changed, null);
  // Back to the old build at the first path: a change again, the other way.
  fs.writeFileSync(exe, fake.exe({ size: 290000, put: [[30000, old.types], [120000, old.api]] }));
  // What the index says about the old build is checked before it is passed on.
  const entries = index(dir).map((e) => (e.exe === exe ? { ...e, version: "<b>9</b>", generation: "<i>" } : e));
  fs.writeFileSync(path.join(dir, "index.json"), JSON.stringify({ entries }));
  const back = await scschema.load({ exe, cacheDir: dir });
  assert.deepEqual([back.changed.from.version, back.changed.from.generation], ["", "?"]);
  assert.deepEqual(back.changed.added, []);
  assert.equal(back.changed.removed.length, 3);
});

test("the version resource: found, across a window boundary, and absent", async () => {
  const defs = fake.defs({ seed: 16 });
  const put = [[30000, defs.types], [120000, defs.api]];
  const at = async (versionAt, version = "5.0.203.55743") => (await scschema.load({ exe: write(fake.exe({ put, version, versionAt }), "version.bin"), ...SMALL, worker: false })).build.version;
  assert.equal(await at(200000), "5.0.203.55743");
  // The resource is 90 bytes; every way it can lie across the end of a window.
  for (let back = -2; back <= 96; back++) assert.equal(await at(SMALL.window * 3 - back), "5.0.203.55743", `${back} bytes before the boundary`);
  assert.equal(await at((256 << 10) - 90), "5.0.203.55743");       // the exe's last bytes
  assert.equal(await at(1000, ""), "");
  assert.equal(await at(1000, "0.0.0.0"), "");
  assert.equal(await at(1000, "65535.65535.65535.65535"), "65535.65535.65535.65535");
});

// ---------------------------------------------------------------------------------------
// Reading and writing messages by name.

test("the calls, and which shape of the service it is", () => {
  const shapes = { A: ["TelemetryStream"], B: ["TelemetryStream", "TriggerGameAction", "ListTriggerableActions"], C: ["TelemetryStream", "TriggerGameAction", "ListTriggerableActions"] };
  for (const [shape, calls] of Object.entries(shapes)) {
    const s = scschema.parse(fake.defs({ shape, seed: 30 }).files);
    assert.equal(s.generation, shape);
    assert.deepEqual(Object.keys(s.methods), calls);
    assert.deepEqual(s.methods.TelemetryStream, {
      path: "/sc.game.telemetry.v1.GameTelemetryService/TelemetryStream", input: "TelemetryStreamRequest", output: "TelemetryStreamResponse", stream: true,
    });
    if (shape !== "A") assert.equal(s.methods.TriggerGameAction.stream, false);
    assert.equal(s.has("TelemetryStreamResponse.header"), shape === "C");
    assert.equal(s.has("TriggerGameActionRequest.hold_ms"), shape !== "A");
  }
  assert.equal(scschema.parse(fake.defs({ shape: "odd" }).files).generation, "?");
});

test("has() and empty()", () => {
  const s = scschema.parse(fake.defs({ seed: 31 }).files);
  assert.equal(s.has("Probe.speed"), true);
  assert.equal(s.has("Probe"), true);
  assert.equal(s.has("Probe.nothing"), false);
  assert.equal(s.has("Nothing"), false);
  assert.equal(s.has("Nothing.speed"), false);
  assert.equal(s.has(""), false);
  assert.equal(s.has("TelemetryStreamResponse.vehicle.state.fuel.current"), true);
  assert.equal(s.has("TelemetryStreamResponse.vehicle.state.fuel.nothing"), false);
  assert.equal(s.has("TelemetryStreamResponse.vehicle.label.more"), false);     // through a plain field
  assert.equal(s.has("Probe.child.child.child.speed"), true);
  assert.equal(s.has("Probe.Mood"), false);                                      // an enum, not a message
  assert.equal(s.has("TelemetryStream"), false);                                 // a call: methods has those
  assert.equal(s.empty("TelemetryStreamRequest"), true);
  assert.equal(s.empty("ListTriggerableActionsRequest"), true);
  assert.equal(s.empty("Probe"), false);
  assert.equal(s.empty("Nothing"), false);
  assert.equal(Object.isFrozen(s) && Object.isFrozen(s.methods), true);
});

test("decode by name, whatever the numbers", () => {
  const seen = new Set();
  for (const seed of [1, 2, 3, 4, 5, 6, 7, 8]) {
    const defs = fake.defs({ seed });
    const s = scschema.parse(defs.files);
    seen.add(defs.no("Probe.speed"));
    const bytes = defs.msg("Probe", {
      name: "ORIG_m80", speed: 212.5, far: 12500000000.5, delta: -7, balance: 1234567, count: 4000000000, sequence: 42,
      lit: true, gear: 2, paint: 1, mood: 1, fuel: { current: 0.5, max: 1 }, child: { name: "inner", child: { name: "innermost" } },
      mark: 0xfffffffe, offset: -5, wide: 2n ** 40n, deep: -(2n ** 40n), lean: -3, drift: -4000000000000n, raw: Buffer.from([0, 255, 7]),
    });
    const got = s.decode("Probe", bytes);
    assert.deepEqual({ ...got, child: null }, {
      name: "ORIG_m80", speed: 212.5, far: 12500000000.5, delta: -7, balance: 1234567, count: 4000000000, sequence: 42,
      lit: true, gear: "deployed", paint: "green", mood: "calm", fuel: { current: 0.5, max: 1 }, child: null,
      tanks: [], faces: [], steps: [], notes: [], gears: [],
      mark: 0xfffffffe, offset: -5, wide: 2 ** 40, deep: -(2 ** 40), lean: -3, drift: -4000000000000, raw: Buffer.from([0, 255, 7]),
      added_later: "",
    });
    assert.equal(got.child.name, "inner");
    assert.equal(got.child.child.name, "innermost");
    assert.equal("child" in got.child.child, false);
  }
  assert.ok(seen.size > 3, "the seeds gave the field different numbers");
});

test("what wasn't sent: a part is missing, a plain field is its default", () => {
  const defs = fake.defs({ seed: 40 });
  const s = scschema.parse(defs.files);
  const got = s.decode("Probe", Buffer.alloc(0));
  assert.deepEqual(got, {
    name: "", speed: 0, far: 0, delta: 0, balance: 0, count: 0, sequence: 0, lit: false, gear: "unspecified", paint: "red", mood: "unspecified",
    tanks: [], faces: [], steps: [], notes: [], gears: [], mark: 0, offset: 0, wide: 0, deep: 0, lean: 0, drift: 0, raw: Buffer.alloc(0), added_later: "",
  });
  for (const k of ["fuel", "child", "level", "door", "armed", "tally", "tag", "added_part"]) {
    assert.equal(k in got, false, k);
    assert.equal(got[k], undefined);
  }
  assert.deepEqual(s.decode("TelemetryStreamResponse", Buffer.alloc(0)), {});
  // A part that was sent with nothing in it is there, with its defaults.
  const frame = s.decode("TelemetryStreamResponse", defs.msg("TelemetryStreamResponse", { actor: {} }));
  assert.deepEqual(frame, { actor: { label: "" } });
  assert.equal("vehicle" in frame, false);
});

test("an explicit zero in an optional field is kept", () => {
  const defs = fake.defs({ seed: 41 });
  const s = scschema.parse(defs.files);
  const got = s.decode("Probe", defs.msg("Probe", { level: 0, door: 0, armed: false, tally: 0, tag: "" }));
  assert.equal(got.level, 0);
  assert.equal(got.door, "unspecified");
  assert.equal(got.armed, false);
  assert.equal(got.tally, 0);
  assert.equal(got.tag, "");
  const set = s.decode("Probe", defs.msg("Probe", { level: 0.25, door: 2, armed: true, tally: 9, tag: "x" }));
  assert.deepEqual([set.level, set.door, set.armed, set.tally, set.tag], [0.25, "deployed", true, 9, "x"]);
  // A plain field sent as zero reads the same as one that wasn't sent.
  assert.equal(s.decode("Probe", defs.msg("Probe", { speed: 0, gear: 0 })).speed, 0);
});

test("enums: short names, and numbers the definitions don't name", () => {
  const defs = fake.defs({ seed: 42 });
  const s = scschema.parse(defs.files);
  const one = (object) => s.decode("Probe", defs.msg("Probe", object));
  assert.equal(one({ gear: 1 }).gear, "retracted");
  assert.equal(one({ gear: 7 }).gear, "major_on");
  assert.equal(one({ gear: 99 }).gear, 99);
  assert.equal(one({ gear: -4 }).gear, -4);
  assert.equal(one({ mood: -1 }).mood, "below");            // an enum inside a message, a value below zero
  assert.equal(one({ paint: 0 }).paint, "red");             // a value that doesn't carry its enum's name stays whole
  assert.deepEqual(one({ gears: [1, 2, 0, 9] }).gears, ["retracted", "deployed", "unspecified", 9]);
  assert.deepEqual(one({ gears: { unpacked: [2, 1] } }).gears, ["deployed", "retracted"]);
  const answer = s.decode("TriggerGameActionResponse", defs.msg("TriggerGameActionResponse", { status: 1 }));
  assert.deepEqual(answer, { status: "ok", message: "" });
  assert.equal(s.decode("TriggerGameActionResponse", Buffer.alloc(0)).status, "unspecified");
  assert.equal(s.decode("TriggerGameActionResponse", defs.msg("TriggerGameActionResponse", { status: 99, message: "new" })).status, 99);
});

test("64-bit numbers: a number while safe, else text", () => {
  const defs = fake.defs({ seed: 43 });
  const s = scschema.parse(defs.files);
  const one = (object) => s.decode("Probe", defs.msg("Probe", object));
  assert.equal(one({ sequence: 2n ** 64n - 1n }).sequence, "18446744073709551615");
  assert.equal(one({ sequence: 2n ** 53n - 1n }).sequence, Number.MAX_SAFE_INTEGER);
  assert.equal(one({ sequence: 2n ** 53n }).sequence, "9007199254740992");
  assert.equal(one({ balance: -1 }).balance, -1);
  assert.equal(one({ balance: -(2n ** 63n) }).balance, "-9223372036854775808");
  assert.equal(one({ balance: 1795457942167 }).balance, 1795457942167);
  assert.equal(one({ delta: -2147483648 }).delta, -2147483648);
  assert.equal(one({ delta: -1 }).delta, -1);
  assert.equal(one({ drift: 2n ** 62n }).drift, "4611686018427387904");
  assert.equal(one({ deep: -(2n ** 63n) }).deep, "-9223372036854775808");
  assert.equal(one({ wide: 2n ** 64n - 1n }).wide, "18446744073709551615");
  assert.equal(one({ lean: -2147483648 }).lean, -2147483648);
  assert.equal(one({ lean: 2147483647 }).lean, 2147483647);
  // The same values through grpcwire's two helpers.
  for (const v of [0n, 1n, 2n ** 53n - 1n, 2n ** 53n, 2n ** 63n - 1n, 2n ** 63n, 2n ** 64n - 1n]) {
    const lo = Number(v & 0xffffffffn);
    const hi = Number(v >> 32n);
    assert.equal(one({ sequence: v }).sequence, grpcwire.u64(lo, hi));
    assert.equal(one({ balance: BigInt.asIntN(64, v) }).balance, grpcwire.i64(lo, hi));
  }
});

test("repeated fields: in order, packed and one by one", () => {
  const defs = fake.defs({ seed: 44 });
  const s = scschema.parse(defs.files);
  const one = (object) => s.decode("Probe", defs.msg("Probe", object));
  assert.deepEqual(one({ faces: [1, 0.25, 0, 0.75] }).faces, [1, 0.25, 0, 0.75]);
  assert.deepEqual(one({ faces: { unpacked: [1, 0.25, 0, 0.75] } }).faces, [1, 0.25, 0, 0.75]);
  assert.deepEqual(one({ faces: [] }).faces, []);
  assert.deepEqual(one({ steps: [-1, 5, 0, 2147483647, -2147483648] }).steps, [-1, 5, 0, 2147483647, -2147483648]);
  assert.deepEqual(one({ steps: { unpacked: [3, -3] } }).steps, [3, -3]);
  assert.deepEqual(one({ notes: ["a", "", "c"] }).notes, ["a", "", "c"]);
  assert.deepEqual(one({ tanks: [{ current: 1 }, {}, { max: 3 }] }).tanks, [{ current: 1, max: 0 }, { current: 0, max: 0 }, { current: 0, max: 3 }]);
  // Two packed runs and a single value of one field add up.
  const no = defs.no("Probe.faces");
  const two = Buffer.concat([defs.msg("Probe", { faces: [1, 2] }), f32(no, 3), defs.msg("Probe", { faces: [4] })]);
  assert.deepEqual(s.decode("Probe", two).faces, [1, 2, 3, 4]);
  // A packed run that isn't whole numbers of 4 bytes is a broken message.
  assert.throws(() => s.decode("Probe", len(no, Buffer.alloc(6))), grpcwire.WireError);
  assert.throws(() => s.decode("Probe", len(defs.no("Probe.steps"), Buffer.from([0x80]))), grpcwire.WireError);
});

test("fields the definitions don't have are skipped, and so is a value of the wrong kind", () => {
  const defs = fake.defs({ seed: 45 });
  const s = scschema.parse(defs.files);
  // Numbers no Probe field has, one of each kind of value.
  const unknown = [num(900, 5), len(901, Buffer.from("text")), f32(902, 1.5), Buffer.concat([key(903, 1), Buffer.alloc(8, 1)]), len(904, defs.msg("Gauge", { max: 2 }))];
  const bytes = Buffer.concat([unknown[0], defs.msg("Probe", { speed: 3 }), unknown[1], unknown[2], defs.msg("Probe", { name: "kept" }), unknown[3], unknown[4]]);
  const got = s.decode("Probe", bytes);
  assert.equal(got.speed, 3);
  assert.equal(got.name, "kept");
  assert.deepEqual(Object.keys(got).sort(), Object.keys(s.decode("Probe", Buffer.alloc(0))).sort());
  // The right number with the wrong kind of value.
  const wrong = Buffer.concat([
    num(defs.no("Probe.name"), 7), len(defs.no("Probe.speed"), Buffer.from("abcd")), f32(defs.no("Probe.count"), 1),
    num(defs.no("Probe.fuel"), 1), f32(defs.no("Probe.far"), 1), len(defs.no("Probe.lit"), Buffer.from([1])),
    f32(defs.no("Probe.notes"), 1), num(defs.no("Probe.tanks"), 1), num(defs.no("Probe.level"), 3),
  ]);
  assert.deepEqual(s.decode("Probe", wrong), s.decode("Probe", Buffer.alloc(0)));
  // A build that knows fewer fields reads a newer message: what it knows, it gets.
  const older = scschema.parse(fake.defs({ seed: 45, extra: false }).files);
  const newer = defs.msg("Probe", { added_later: "new", added_part: { max: 1 }, speed: 9 });
  assert.equal(older.decode("Probe", newer).speed, 9);
  assert.equal("added_later" in older.decode("Probe", newer), false);
});

test("sent twice: the last one counts", () => {
  const defs = fake.defs({ seed: 46 });
  const s = scschema.parse(defs.files);
  const twice = Buffer.concat([defs.msg("Probe", { speed: 1, name: "a", fuel: { current: 1, max: 5 }, level: 1 }), defs.msg("Probe", { speed: 2, name: "b", fuel: { current: 2 }, level: 0 })]);
  const got = s.decode("Probe", twice);
  assert.deepEqual([got.speed, got.name, got.level], [2, "b", 0]);
  assert.deepEqual(got.fuel, { current: 2, max: 0 });
});

test("a broken message is a WireError, whoever asks", () => {
  const defs = fake.defs({ seed: 47 });
  const s = scschema.parse(defs.files);
  const whole = defs.msg("TelemetryStreamResponse", {
    vehicle: { label: "ship", state: { name: "n", speed: 1, fuel: { current: 1 }, faces: [1, 2], tanks: [{ max: 1 }], notes: ["x"], balance: -1, child: { name: "c" } } },
    actor: { state: { level: 0, steps: [1, -1] } },
  });
  assert.equal(s.decode("TelemetryStreamResponse", whole).vehicle.state.child.name, "c");
  let threw = 0;
  for (let cut = 0; cut < whole.length; cut++) {
    try {
      s.decode("TelemetryStreamResponse", whole.subarray(0, cut));
    } catch (err) {
      threw++;
      assert.equal(err.name, "WireError", `cut at ${cut}: ${err.stack}`);
      assert.ok(err instanceof grpcwire.WireError);
      assert.ok(err instanceof scschema.WireError);
    }
  }
  assert.ok(threw > whole.length / 2);
  assert.equal(new Error("x") instanceof scschema.WireError, false);
  assert.equal(new grpcwire.WireError("x") instanceof scschema.WireError, true);
  for (const type of [3, 4, 6, 7]) assert.throws(() => s.decode("Probe", Buffer.from([0x08 | type, 0])), grpcwire.WireError);
  // Messages inside messages without end: broken, not a crash.
  let deep = Buffer.alloc(0);
  for (let i = 0; i < 20; i++) deep = len(defs.no("Probe.child"), deep);
  assert.equal(typeof s.decode("Probe", deep), "object");
  for (let i = 0; i < 5000; i++) deep = len(defs.no("Probe.child"), deep);
  assert.throws(() => s.decode("Probe", deep), grpcwire.WireError);
  assert.throws(() => s.decode("Nothing", Buffer.alloc(0)), isSchemaError);
});

test("scschema's own reader and grpcwire's agree on any bytes", () => {
  const defs = fake.defs({ seed: 48 });
  const s = scschema.parse(defs.files);
  const rnd = fake.random(4242);
  const pick = (n) => Math.floor(rnd() * n);
  const names = ["a", "b", "c", "d", "e"];
  const numbers = names.map((n) => defs.no(`Flat.${n}`));
  let broken = 0;
  let fine = 0;
  for (let round = 0; round < 4000; round++) {
    // Mostly well-formed fields, some with numbers Flat doesn't have, then some damage.
    const parts = [];
    for (let i = pick(6); i > 0; i--) {
      const no = rnd() < 0.8 ? numbers[pick(5)] : 1 + pick(3000);
      const kind = pick(4);
      if (kind === 0) parts.push(key(no, 0), varint(BigInt(pick(2 ** 31)) * BigInt(1 + pick(2 ** 31)) * BigInt(1 + pick(8))));
      else if (kind === 1) parts.push(key(no, 2), varint(pick(12)), Buffer.alloc(pick(12), 65 + pick(20)));
      else if (kind === 2) parts.push(key(no, 5), Buffer.alloc(4, pick(256)));
      else parts.push(key(no, 1), Buffer.alloc(8, pick(256)));
    }
    let bytes = Buffer.concat(parts);
    if (rnd() < 0.3 && bytes.length) bytes = bytes.subarray(0, pick(bytes.length));
    if (rnd() < 0.2 && bytes.length) bytes[pick(bytes.length)] = pick(256);
    let listed = null;
    let got = null;
    try { listed = grpcwire.fields(bytes); } catch (err) { assert.ok(err instanceof grpcwire.WireError); }
    try { got = s.decode("Flat", bytes); } catch (err) { assert.ok(err instanceof grpcwire.WireError, err.stack); }
    assert.equal(got === null, listed === null, bytes.toString("hex"));
    if (!listed) { broken++; continue; }
    fine++;
    const want = { a: "", b: 0, c: 0, d: 0, e: Buffer.alloc(0) };
    for (const f of listed) {
      const name = names[numbers.indexOf(f.no)];
      if (name === "a" && f.wire === 2) want.a = bytes.toString("utf8", f.pos, f.pos + f.len);
      else if (name === "b" && f.wire === 5) want.b = bytes.readFloatLE(f.pos);
      else if (name === "c" && f.wire === 1) want.c = bytes.readDoubleLE(f.pos);
      else if (name === "d" && f.wire === 0) want.d = grpcwire.u64(f.lo, f.hi);
      else if (name === "e" && f.wire === 2) want.e = Buffer.from(bytes.subarray(f.pos, f.pos + f.len));
    }
    assert.deepEqual(got, want, bytes.toString("hex"));
  }
  assert.ok(broken > 300 && fine > 300, `${broken} broken, ${fine} fine`);
});

test("encode: the requests, by name", () => {
  const defs = fake.defs({ seed: 49 });
  const s = scschema.parse(defs.files);
  const name = defs.no("TriggerGameActionRequest.action_name");
  const hold = defs.no("TriggerGameActionRequest.hold_ms");
  const quiet = defs.no("TriggerGameActionRequest.quiet");
  const inOrder = (...fields) => Buffer.concat(fields.sort((a, b) => a[0] - b[0]).map((f) => f[1]));
  assert.deepEqual(s.encode("TriggerGameActionRequest", { action_name: "v_lights" }), str(name, "v_lights"));
  assert.deepEqual(s.encode("TriggerGameActionRequest", { action_name: "v_invoke_ping", hold_ms: 1500 }),
    inOrder([name, str(name, "v_invoke_ping")], [hold, num(hold, 1500)]));
  // hold_ms is optional: a zero that is given is sent, one that isn't given isn't.
  assert.deepEqual(s.encode("TriggerGameActionRequest", { hold_ms: 0, action_name: "v_invoke_ping" }),
    inOrder([name, str(name, "v_invoke_ping")], [hold, num(hold, 0)]));
  assert.deepEqual(s.encode("TriggerGameActionRequest", { action_name: "x", hold_ms: undefined }), str(name, "x"));
  // A plain field at its default is left out, as protobuf does.
  assert.deepEqual(s.encode("TriggerGameActionRequest", { action_name: "", quiet: false }), Buffer.alloc(0));
  assert.deepEqual(s.encode("TriggerGameActionRequest", { quiet: true }), num(quiet, 1));
  assert.deepEqual(s.encode("TelemetryStreamRequest", {}), Buffer.alloc(0));
  assert.deepEqual(s.encode("TelemetryStreamRequest"), Buffer.alloc(0));
  assert.deepEqual(s.encode("TriggerGameActionRequest", { hold_ms: 0xffffffff }), num(hold, 0xffffffff));
  // What was written reads back.
  assert.deepEqual(s.decode("TriggerGameActionRequest", s.encode("TriggerGameActionRequest", { action_name: "v_invoke_ping", hold_ms: 800, quiet: true })),
    { action_name: "v_invoke_ping", hold_ms: 800, quiet: true });
  // Anything that doesn't fit is refused, not sent as something else.
  for (const bad of [{ action: "x" }, { action_name: 5 }, { hold_ms: -1 }, { hold_ms: 1.5 }, { hold_ms: "800" }, { hold_ms: 2 ** 32 }, { hold_ms: NaN }, { quiet: 1 }]) {
    assert.throws(() => s.encode("TriggerGameActionRequest", bad), isSchemaError, JSON.stringify(bad));
  }
  assert.throws(() => s.encode("Nothing", {}), isSchemaError);
  assert.throws(() => s.encode("Probe", { speed: 1 }), isSchemaError);       // a float: not a kind requests use
  assert.throws(() => s.encode("Probe", { notes: ["a"] }), isSchemaError);
  assert.throws(() => s.encode("Probe", { fuel: {} }), isSchemaError);
});

test("parse: definitions that aren't the service SpoolUp knows", () => {
  const defs = fake.defs({ seed: 50 });
  assert.throws(() => scschema.parse([]), isSchemaError);
  assert.throws(() => scschema.parse(null), isSchemaError);
  assert.throws(() => scschema.parse(["text"]), isSchemaError);
  assert.throws(() => scschema.parse([defs.types]), isSchemaError);                       // no service
  assert.throws(() => scschema.parse([defs.api]), isSchemaError);                         // the file it imports is missing
  assert.throws(() => scschema.parse(fake.defs({ shape: "none" }).files), isSchemaError);
  assert.throws(() => scschema.parse([defs.types, defs.api.subarray(0, defs.api.length - 30)]), isSchemaError);
  assert.throws(() => scschema.parse([Buffer.from([0xff, 0xff, 0xff])]), isSchemaError);
  // Another package, another service name, a stream of requests, no stream at all.
  const file = (pack, service, method) => Buffer.concat([
    str(1, "sc/game/telemetry/v1/api.proto"), str(2, pack),
    len(4, str(1, "TelemetryStreamRequest")), len(4, Buffer.concat([str(1, "TelemetryStreamResponse"), len(2, Buffer.concat([str(1, "actor"), num(3, 1), num(4, 1), num(5, 9)]))])),
    len(6, Buffer.concat([str(1, service), len(2, Buffer.concat([str(1, "TelemetryStream"), str(2, `.${pack}.TelemetryStreamRequest`), str(3, `.${pack}.TelemetryStreamResponse`), ...method]))])),
    str(12, "proto3"),
  ]);
  assert.equal(scschema.parse([file("sc.game.telemetry.v1", "GameTelemetryService", [num(6, 1)])]).generation, "A");
  assert.throws(() => scschema.parse([file("sc.game.telemetry.v2", "GameTelemetryService", [num(6, 1)])]), isSchemaError);
  assert.throws(() => scschema.parse([file("sc.game.telemetry.v1", "OtherService", [num(6, 1)])]), isSchemaError);
  assert.throws(() => scschema.parse([file("sc.game.telemetry.v1", "GameTelemetryService", [])]), isSchemaError);
  assert.throws(() => scschema.parse([file("sc.game.telemetry.v1", "GameTelemetryService", [num(5, 1), num(6, 1)])]), isSchemaError);
});

test("parse: names that can't be keys, and types from elsewhere", () => {
  const field = (name, no, type, typeName) => len(2, Buffer.concat([str(1, name), num(3, no), num(4, 1), num(5, type), ...(typeName ? [str(6, typeName)] : [])]));
  const file = (...fields) => Buffer.concat([
    str(1, "sc/game/telemetry/v1/api.proto"), str(2, "sc.game.telemetry.v1"),
    len(4, str(1, "TelemetryStreamRequest")), len(4, Buffer.concat([str(1, "TelemetryStreamResponse"), ...fields])),
    len(6, Buffer.concat([str(1, "GameTelemetryService"), len(2, Buffer.concat([str(1, "TelemetryStream"), str(2, ".sc.game.telemetry.v1.TelemetryStreamRequest"), str(3, ".sc.game.telemetry.v1.TelemetryStreamResponse"), num(6, 1)]))])),
    str(12, "proto3"),
  ]);
  assert.throws(() => scschema.parse([file(field("__proto__", 1, 9))]), isSchemaError);
  assert.throws(() => scschema.parse([file(field("bad name", 1, 9))]), isSchemaError);
  assert.throws(() => scschema.parse([file(field("a", 1, 9), field("a", 2, 9))]), isSchemaError);
  assert.throws(() => scschema.parse([file(field("a", 1, 9), field("b", 1, 9))]), isSchemaError);
  assert.throws(() => scschema.parse([file(field("a", 0, 9))]), isSchemaError);
  assert.throws(() => scschema.parse([file(field("a", 1, 11, ".sc.game.telemetry.v1.Missing"))]), isSchemaError);
  // A field of a type from another package is skipped; the rest reads.
  const s = scschema.parse([file(field("actor", 1, 9), field("when", 2, 11, ".google.protobuf.Timestamp"), field("kind", 3, 14, ".other.Kind"))]);
  assert.equal(s.has("TelemetryStreamResponse.when"), false);
  assert.deepEqual(s.decode("TelemetryStreamResponse", Buffer.concat([str(1, "x"), len(2, num(1, 5)), num(3, 2)])), { actor: "x" });
  // `constructor` and friends are plain keys of the object that comes back.
  const odd = scschema.parse([file(field("actor", 1, 9), field("constructor", 2, 9), field("toString", 3, 13))]);
  assert.deepEqual(odd.decode("TelemetryStreamResponse", Buffer.concat([str(2, "c"), num(3, 4)])), { actor: "", constructor: "c", toString: 4 });
});

test("parse: a message inside a message, a stray enum value, and a proto2 file", () => {
  const field = (name, no, type, typeName) => len(2, Buffer.concat([str(1, name), num(3, no), num(4, 1), num(5, type), ...(typeName ? [str(6, typeName)] : [])]));
  const value = (name, n) => len(2, Buffer.concat([str(1, name), num(2, n)]));
  const file = (syntax) => Buffer.concat([
    str(1, "sc/game/telemetry/v1/api.proto"), str(2, "sc.game.telemetry.v1"),
    len(4, str(1, "TelemetryStreamRequest")),
    len(4, Buffer.concat([
      str(1, "TelemetryStreamResponse"),
      field("actor", 1, 11, ".sc.game.telemetry.v1.TelemetryStreamResponse.Inner"), field("count", 2, 13), field("state", 3, 14, ".sc.game.telemetry.v1.TelemetryStreamResponse.Inner.SeatState"),
      len(3, Buffer.concat([
        str(1, "Inner"), field("label", 1, 9),
        len(4, Buffer.concat([str(1, "SeatState"), value("SEAT_STATE_UNSPECIFIED", 0), value("SEAT_STATE_PILOT", 1), value("LEFT_OVER", 2)])),
      ])),
    ])),
    len(6, Buffer.concat([str(1, "GameTelemetryService"), len(2, Buffer.concat([str(1, "TelemetryStream"), str(2, ".sc.game.telemetry.v1.TelemetryStreamRequest"), str(3, ".sc.game.telemetry.v1.TelemetryStreamResponse"), num(6, 1)]))])),
    ...(syntax ? [str(12, syntax)] : []),
  ]);
  const s = scschema.parse([file("proto3")]);
  assert.equal(s.has("TelemetryStreamResponse.Inner"), true);
  assert.equal(s.has("TelemetryStreamResponse.Inner.label"), true);
  assert.equal(s.has("TelemetryStreamResponse.actor.label"), true);
  assert.equal(s.has("TelemetryStreamResponse.Inner.nothing"), false);
  assert.deepEqual(s.decode("TelemetryStreamResponse.Inner", str(1, "x")), { label: "x" });
  const sent = Buffer.concat([len(1, str(1, "in")), num(3, 1)]);
  assert.deepEqual(s.decode("TelemetryStreamResponse", sent), { actor: { label: "in" }, count: 0, state: "pilot" });
  assert.equal(s.decode("TelemetryStreamResponse", num(3, 2)).state, "left_over");
  assert.equal(s.decode("TelemetryStreamResponse", Buffer.alloc(0)).state, "unspecified");
  // proto2: every field says whether it was sent, so none is filled in.
  const two = scschema.parse([file("")]);
  assert.deepEqual(two.decode("TelemetryStreamResponse", Buffer.alloc(0)), {});
  assert.deepEqual(two.decode("TelemetryStreamResponse", num(2, 0)), { count: 0 });
});

test("parse takes the scan's files or one set, and the id is the set's SHA-256", () => {
  const defs = fake.defs({ seed: 51 });
  const set = Buffer.concat([len(1, defs.types), len(1, defs.api)]);
  const a = scschema.parse(defs.files);
  const b = scschema.parse(set);
  assert.equal(a.id, sha256(set));
  assert.equal(b.id, a.id);
  assert.deepEqual(b.list(), a.list());
  assert.notEqual(scschema.parse(fake.defs({ seed: 52 }).files).id, a.id);
  assert.deepEqual(scschema.diff(a, b), { added: [], removed: [] });
  const d = scschema.diff(scschema.parse(fake.defs({ seed: 51, shape: "A" }).files), a);
  assert.ok(d.added.includes("rpc TriggerGameAction(TriggerGameActionRequest) returns (TriggerGameActionResponse)"));
  assert.ok(d.added.includes("enum TriggerGameActionStatus.TRIGGER_GAME_ACTION_STATUS_OK = 1"));
  assert.deepEqual(d.removed, []);
});

test("the module opens nothing and requires Node's own modules only", () => {
  const source = fs.readFileSync(require.resolve("../scschema"), "utf8");
  const required = [...source.matchAll(/\brequire\("([^"]+)"\)/g)].map((m) => m[1]);
  assert.deepEqual([...new Set(required)].sort(), ["crypto", "fs", "path", "worker_threads"]);
  assert.equal(/\brequire\((?!")/.test(source), false);
  assert.equal(/listen\(|createServer\(|connect\(/.test(source), false);
  // The exe is opened for reading and nothing else.
  assert.deepEqual([...source.matchAll(/\.open\(([^)]*)\)/g)].map((m) => m[1]), ['exePath, "r"']);
});

// ---------------------------------------------------------------------------------------
// Real definitions and messages, when a folder of them is at hand.

const FIX = process.env.SPOOLUP_SC_FIXTURES || "";
const real = { skip: FIX ? false : "SPOOLUP_SC_FIXTURES isn't set" };
const SETS = { A: "live-4.10.201.48085.fds.binpb", B: "ptu-5.0-early-13248297.fds.desc", C: "ptu-5.0.202.35026.fds.desc" };
const readSet = (g) => fs.readFileSync(path.join(FIX, "descriptors", SETS[g]));
const filesOf = (set) => grpcwire.fields(set).filter((f) => f.no === 1).map((f) => Buffer.from(set.subarray(f.pos, f.pos + f.len)));

// The official library's JSON against what decode() gives: it writes enum values by
// their full names and 64-bit numbers as text, and leaves out what wasn't sent.
function sameAsOfficial(got, want, where = "") {
  for (const [k, w] of Object.entries(want)) {
    const g = got[k];
    const at = `${where}.${k}`;
    if (Array.isArray(w)) {
      assert.ok(Array.isArray(g) && g.length === w.length, at);
      w.forEach((x, i) => (x && typeof x === "object" ? sameAsOfficial(g[i], x, `${at}[${i}]`) : sameValue(g[i], x, `${at}[${i}]`)));
    } else if (w && typeof w === "object") {
      assert.ok(g && typeof g === "object", `${at} is missing`);
      sameAsOfficial(g, w, at);
    } else {
      sameValue(g, w, at);
    }
  }
  for (const [k, g] of Object.entries(got)) {
    if (k in want) continue;
    assert.ok(g === 0 || g === false || g === "" || g === "unspecified" || (Array.isArray(g) && !g.length), `${where}.${k} is ${JSON.stringify(g)}, which nobody sent`);
  }
}
function sameValue(g, w, at) {
  if (typeof w === "number" && typeof g === "number") assert.ok(g === w || Math.fround(w) === g || Math.abs(g - w) <= 1e-6 * Math.abs(w), `${at}: ${g} for ${w}`);
  else if (typeof w === "string" && typeof g === "number") assert.equal(String(g), w, at);
  else if (typeof w === "string" && /^[A-Z][A-Z0-9_]+$/.test(w) && w !== g) assert.ok(w.toLowerCase().endsWith(`_${g}`), `${at}: ${g} for ${w}`);
  else assert.equal(g, w, at);
}

test("real definitions: the three known shapes", real, () => {
  for (const g of ["A", "B", "C"]) {
    const set = readSet(g);
    const s = scschema.parse(set);
    assert.equal(s.generation, g);
    assert.equal(s.id, sha256(set));
    assert.equal(s.empty("TelemetryStreamRequest"), true);
    assert.equal(scschema.parse(filesOf(set)).id, s.id);
    const meta = path.join(FIX, "descriptors", SETS[g].replace(/\.fds\..*$/, ".meta.json"));
    if (fs.existsSync(meta)) assert.equal(s.id, JSON.parse(fs.readFileSync(meta, "utf8")).schema_hash);
  }
  const d = scschema.diff(scschema.parse(readSet("B")), scschema.parse(readSet("C")));
  assert.ok(d.added.length > 20 && d.added.some((l) => l.startsWith("TelemetryStreamResponse.header = ")));
});

test("real definitions: found in a fake exe, byte for byte", real, async () => {
  for (const g of ["A", "B", "C"]) {
    const set = readSet(g);
    const [types, api] = filesOf(set);
    const size = 9 << 20;
    const exe = write(fake.exe({
      size,
      version: "4.10.201.48085",
      versionAt: size - 4096,
      put: [
        [1000, fake.decoys.bare("types.proto")], [3000, fake.decoys.empty("types.proto")], [5000, fake.decoys.imported("types.proto")],
        [(4 << 20) - 5000, types], [(4 << 20) + types.length, Buffer.alloc(1)], [(8 << 20) - 700, api], [(8 << 20) - 700 + api.length, Buffer.alloc(1)],
      ],
    }), "real.bin");
    const found = await scschema.scan(exe);
    assert.deepEqual(found, [types, api]);
    const loaded = await scschema.load({ exe, cacheDir: newDir("real") });
    assert.equal(loaded.schema.id, sha256(set));
    assert.equal(loaded.build.version, "4.10.201.48085");
  }
});

test("real messages: read the same as the official library reads them", real, () => {
  const S = { A: scschema.parse(readSet("A")), B: scschema.parse(readSet("B")), C: scschema.parse(readSet("C")) };
  const golden = (stem) => [fs.readFileSync(path.join(FIX, "golden", `${stem}.bin`)), JSON.parse(fs.readFileSync(path.join(FIX, "golden", `${stem}.json`), "utf8"))];
  const cases = [
    ["frame-on-foot-live-4.10", "A", "TelemetryStreamResponse"], ["frame-seated-live-4.10", "A", "TelemetryStreamResponse"],
    ["frame-seated-prospector-5.0-early", "B", "TelemetryStreamResponse"], ["frame-made-up-5.0.202.35026", "C", "TelemetryStreamResponse"],
    ["list-actions-112", "B", "ListTriggerableActionsResponse"], ["list-actions-112", "C", "ListTriggerableActionsResponse"],
    ["trigger-request-v_lights", "B", "TriggerGameActionRequest"], ["trigger-request-ping-hold-1500", "B", "TriggerGameActionRequest"], ["trigger-request-ping-hold-0", "C", "TriggerGameActionRequest"],
  ];
  for (const stem of fs.readdirSync(path.join(FIX, "golden")).filter((f) => /^trigger-response-.*\.bin$/.test(f))) cases.push([stem.slice(0, -4), "C", "TriggerGameActionResponse"]);
  for (const [stem, g, message] of cases) {
    const [bin, want] = golden(stem);
    sameAsOfficial(S[g].decode(message, bin), want, stem);
    // Requests: what encode() writes is the official library's bytes.
    if (message === "TriggerGameActionRequest") assert.deepEqual(S[g].encode(message, want), bin, stem);
  }
  assert.equal(S.B.decode("ListTriggerableActionsResponse", golden("list-actions-112")[0]).actions.length, 112);
  // Every status the game is known to answer has a name; one from the future stays a number.
  const status = (stem) => S.C.decode("TriggerGameActionResponse", golden(stem)[0]).status;
  assert.equal(status("trigger-response-0-unspecified"), "unspecified");
  assert.equal(status("trigger-response-1-ok"), "ok");
  assert.equal(status("trigger-response-99-future-status"), 99);
  // A newer frame through the oldest definitions, and the other way: no error, known fields kept.
  const newest = golden("frame-made-up-5.0.202.35026")[0];
  assert.equal(typeof S.A.decode("TelemetryStreamResponse", newest).actor, "object");
  assert.equal(typeof S.C.decode("TelemetryStreamResponse", golden("frame-seated-live-4.10")[0]).vehicle, "object");
  for (let cut = 0; cut < newest.length; cut++) {
    try { S.C.decode("TelemetryStreamResponse", newest.subarray(0, cut)); } catch (err) { assert.equal(err.name, "WireError"); }
  }
});
