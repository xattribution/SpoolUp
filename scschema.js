// Star Citizen's own description of the messages its local service sends, read from the
// player's StarCitizen.exe. The service has no way to ask for it, and SpoolUp ships no
// copy of the game's definitions, so this file finds them where protobuf's code generator
// leaves them: each .proto file's FileDescriptorProto, as one run of bytes in the exe
// (docs/research/gamelink/protocol.md, section 8). From them it builds a reader and a
// writer that go by field name, so a patch that renumbers or adds fields needs no update
// here, and keeps them in SpoolUp's settings folder until the exe changes.
//
// The exe is only ever read, in a worker thread with a time limit, so a slow disk can't
// hold up a key press.
//
// The server requires this (and the installer build inlines it, scripts/build.js), so it
// uses Node's built-in modules only. For the same reason it can't require grpcwire.js:
// reader() below is the same fields() with the same errors, and the tests hold the two
// against each other.
"use strict";
const fs = require("fs");
const path = require("path");
const crypto = require("crypto");

const NAMES = {
  folder: "sc/game/telemetry/v1/",
  pack: "sc.game.telemetry.v1",
  service: "GameTelemetryService",
};
const WINDOW = 4 << 20;       // the exe is read this much at a time ...
const OVERLAP = 1 << 20;      // ... plus this, far more than a definition file takes (11 KB)
const LIMIT_MS = 20000;       // the whole scan: projects report under half a second
const KEEP = 4;               // cached builds: LIVE, PTU and the one before each
const INDEX_READ = 32;        // entries of index.json that are looked at
const TMP_OLD_MS = 60000;     // another server's half-written file is a leftover after this long
const DEEP = 32;              // messages inside messages, before one counts as broken
const WORD = /^[A-Za-z_][A-Za-z0-9_]*$/;
const CACHE_FILE = /^schema-\d+-\d+\.bin$/;

class SchemaError extends Error {
  constructor(message) { super(message); this.name = "SchemaError"; }
}

// The wire format, as much as descriptors and messages need. Self-contained on purpose:
// its source is also the start of the scan worker's.
function reader() {
  class WireError extends Error {
    constructor(message) { super(message); this.name = "WireError"; }
    static [Symbol.hasInstance](err) { return Boolean(err) && err.name === "WireError"; }
  }
  // varints(buf, start, end, each): every varint in a run, as each(lo, hi, from, to) with
  // the value's low and high 32 bits and the bytes it took.
  function varint(buf, p, end, out) {
    let lo = 0;
    let hi = 0;
    for (let i = 0; i < 10; i++) {
      if (p >= end) throw new WireError("a varint cut short");
      const b = buf[p++];
      const bits = b & 0x7f;
      if (i < 4) lo |= bits << (7 * i);
      else if (i === 4) { lo |= (bits & 0x0f) << 28; hi |= bits >>> 4; }
      else hi |= bits << (7 * i - 32);
      if (b < 0x80) { out.lo = lo >>> 0; out.hi = hi >>> 0; return p; }
    }
    throw new WireError("a varint over 10 bytes");
  }
  // fields(buf, start, end): as in grpcwire.js.
  function fields(buf, start = 0, end = buf.length) {
    if (!(start >= 0 && end <= buf.length && start <= end)) throw new WireError("a range outside the buffer");
    const out = [];
    const v = { lo: 0, hi: 0 };
    let p = start;
    while (p < end) {
      p = varint(buf, p, end, v);
      if (v.hi !== 0) throw new WireError("a field number too large");
      const no = v.lo >>> 3;
      const wire = v.lo & 7;
      if (no === 0) throw new WireError("field number 0");
      if (wire === 0) {
        const pos = p;
        p = varint(buf, p, end, v);
        out.push({ no, wire, pos, len: p - pos, lo: v.lo, hi: v.hi });
      } else if (wire === 2) {
        p = varint(buf, p, end, v);
        if (v.hi !== 0 || v.lo > end - p) throw new WireError("a length past the end");
        out.push({ no, wire, pos: p, len: v.lo, lo: 0, hi: 0 });
        p += v.lo;
      } else if (wire === 1 || wire === 5) {
        const len = wire === 1 ? 8 : 4;
        if (len > end - p) throw new WireError("a number cut short");
        out.push({ no, wire, pos: p, len, lo: 0, hi: 0 });
        p += len;
      } else {
        throw new WireError(`wire type ${wire}`);
      }
    }
    return out;
  }
  return { fields, varint, WireError };
}
const { fields, varint, WireError } = reader();

// ---------------------------------------------------------------------------------------
// Finding the definition files in the exe.

// scanner(wire, fs, names) -> scanFile(exePath, { window, overlap, deadline }). Kept in one
// function with nothing from outside it, because the worker thread is started from this
// function's own source: a packed SpoolUp is one script and has no file to start one from.
function scanner(wire, fs, names) {
  const NEEDLE = Buffer.from(names.folder, "latin1");
  const RESOURCE = Buffer.from("VS_VERSION_INFO", "utf16le");
  const FIXED = Buffer.from([0xbd, 0x04, 0xef, 0xfe]);
  // A FileDescriptorProto's own fields: 1 to 9 and 12 hold bytes, 10, 11 and 14 a number.
  const TOP = { 1: 2, 2: 2, 3: 2, 4: 2, 5: 2, 6: 2, 7: 2, 8: 2, 9: 2, 10: 0, 11: 0, 12: 2, 14: 0 };
  const PRINTABLE = /^[\x20-\x7e]+\.proto$/;

  // The definition file that starts at `at` (its 0a), or null. protoc writes a file's
  // fields in rising order and `syntax` (12) last, so the walk ends after 12, or at the
  // first byte that can't be the next field. Only a walk that got to `syntax` counts: a
  // file cut short is left out whole, never used in part.
  function fileAt(view, at) {
    const v = { lo: 0, hi: 0 };
    const deps = [];
    let p = at;
    let last = 0;
    let name = "";
    let pack = "";
    while (p < view.length && last !== 12) {
      let q;
      try { q = wire.varint(view, p, Math.min(view.length, p + 5), v); } catch { break; }
      const no = v.lo >>> 3;
      const type = v.lo & 7;
      if (v.hi !== 0 || TOP[no] !== type || no < last || (no === 1 && last >= 1)) break;
      // The field's number, or its length: either way cut off by the end of what was read
      // means the file isn't whole.
      try { q = wire.varint(view, q, view.length, v); } catch { return null; }
      if (type === 2) {
        if (v.hi !== 0 || v.lo > view.length - q) return null;
        const text = () => view.toString("latin1", q, q + v.lo);
        if (no === 1) name = text();
        else if (no === 2) pack = text();
        else if (no === 3) deps.push(text());
        q += v.lo;
      }
      last = no;
      p = q;
    }
    // A stray "0a 20 <name>" in the generated code walks as a file with nothing in it.
    if (last !== 12 || !name || pack !== names.pack) return null;
    return { name, deps, bytes: Buffer.from(view.subarray(at, p)) };
  }

  // The file version from the exe's version resource: VS_VERSION_INFO in UTF-16, then
  // the fixed part, which starts bd 04 ef fe and has the version 8 bytes on.
  function versionAt(view, at) {
    const from = at + RESOURCE.length;
    const f = view.subarray(from, from + 64).indexOf(FIXED);
    if (f < 0 || from + f + 16 > view.length) return "";
    const ms = view.readUInt32LE(from + f + 8);
    const ls = view.readUInt32LE(from + f + 12);
    const text = `${ms >>> 16}.${ms & 0xffff}.${ls >>> 16}.${ls & 0xffff}`;
    return text === "0.0.0.0" ? "" : text;
  }

  // Imports first, so a reader meets a type before the file that uses it.
  function ordered(found) {
    const left = [...found.values()].sort((a, b) => (a.name < b.name ? -1 : 1));
    const out = [];
    while (left.length) {
      let i = left.findIndex((f) => f.deps.every((d) => !left.some((o) => o !== f && o.name === d)));
      if (i < 0) i = 0;
      out.push(left.splice(i, 1)[0]);
    }
    return out.map((f) => f.bytes);
  }

  return async function scanFile(exePath, { window, overlap, deadline }) {
    const fh = await fs.promises.open(exePath, "r");
    try {
      const size = (await fh.stat()).size;
      const buf = Buffer.allocUnsafe(window + overlap);
      const found = new Map();
      let version = "";
      for (let pos = 0; pos < size; pos += window) {
        if (deadline && Date.now() > deadline) throw Object.assign(new Error("reading the exe took too long"), { code: "ETIMEDOUT" });
        let n = 0;
        while (n < buf.length) {
          const { bytesRead } = await fh.read(buf, n, buf.length - n, pos + n);
          if (!bytesRead) break;
          n += bytesRead;
        }
        const view = buf.subarray(0, n);
        const end = n < buf.length;          // the file's last bytes are in this window
        // A file that starts past `window` is whole in the next window, and read there.
        for (let p = view.indexOf(NEEDLE); p >= 0; p = view.indexOf(NEEDLE, p + 1)) {
          const at = p - 2;
          if (at < 0 || (at >= window && !end)) continue;
          const len = view[p - 1];
          if (view[at] !== 0x0a || len > 0x7f || p + len > n) continue;
          if (!PRINTABLE.test(view.toString("latin1", p, p + len))) continue;
          const file = fileAt(view, at);
          // The name is in the exe more than once; the longest read of it is the file.
          if (file && !(found.has(file.name) && found.get(file.name).bytes.length >= file.bytes.length)) found.set(file.name, file);
        }
        for (let p = view.indexOf(RESOURCE); p >= 0 && !version; p = view.indexOf(RESOURCE, p + 1)) {
          if (p < window || end) version = versionAt(view, p);
        }
        if (end) break;
      }
      return { files: found.size ? ordered(found) : null, version };
    } finally {
      await fh.close();
    }
  };
}

const WORKER = `"use strict";
const { parentPort, workerData } = require("worker_threads");
const scanFile = (${scanner})((${reader})(), require("fs"), workerData.names);
scanFile(workerData.exe, workerData.opts).then(
  (res) => parentPort.postMessage({ res }),
  (err) => parentPort.postMessage({ err: { code: err.code || "", message: String(err.message) } }));
`;

const whole = (n, low, high, or) => (Number.isInteger(n) && n >= low && n <= high ? n : or);

// The scan with its time limit: { files: Buffer[] | null, version }. In a worker thread;
// where one can't be started the exe is read here instead, a window at a time with the
// event loop running in between.
function scanExe(exePath, { window, overlap, limitMs, worker = true } = {}) {
  const opts = {
    window: whole(window, 4096, 64 << 20, WINDOW),
    overlap: whole(overlap, 256, 16 << 20, OVERLAP),
    deadline: Date.now() + whole(limitMs, 1, 600000, LIMIT_MS),
  };
  const tidy = (res) => ({ files: res.files && res.files.map((f) => Buffer.from(f)), version: String(res.version || "") });
  const here = () => scanner({ fields, varint, WireError }, fs, NAMES)(exePath, opts).then(tidy);
  if (!worker) return here();
  return new Promise((resolve, reject) => {
    let thread;
    try {
      thread = new (require("worker_threads").Worker)(WORKER, { eval: true, workerData: { exe: exePath, opts, names: NAMES } });
    } catch {
      resolve(here());
      return;
    }
    let done = false;
    const end = (settle, value) => {
      if (done) return;
      done = true;
      clearTimeout(timer);
      thread.terminate().catch(() => {});
      settle(value);
    };
    const timer = setTimeout(() => end(reject, Object.assign(new Error("reading the exe took too long"), { code: "ETIMEDOUT" })), opts.deadline - Date.now());
    thread.unref();     // the timer keeps the wait alive; a stuck read mustn't keep SpoolUp from closing
    thread.once("message", (m) => (m && m.res ? end(resolve, tidy(m.res)) : end(reject, Object.assign(new Error((m && m.err && m.err.message) || "the scan failed"), { code: (m && m.err && m.err.code) || "" }))));
    // The worker itself broke (it never got to the exe): read here.
    const broke = () => { if (!done) end(resolve, here()); };
    thread.once("error", broke);
    thread.once("exit", broke);
  });
}

// scan(exePath, { window, overlap, limitMs }): the raw FileDescriptorProtos for
// sc/game/telemetry/v1/*.proto, imports first, or null when the exe holds none. Rejects
// when the exe can't be read (the error's code is fs's, or "ETIMEDOUT").
function scan(exePath, opts) {
  return scanExe(exePath, opts).then((res) => res.files);
}

// ---------------------------------------------------------------------------------------
// From definition files to a reader and a writer.

// descriptor.proto's field numbers, as far as they're read here.
const TYPE = { DOUBLE: 1, FLOAT: 2, INT64: 3, UINT64: 4, INT32: 5, FIXED64: 6, FIXED32: 7, BOOL: 8, STRING: 9, GROUP: 10, MESSAGE: 11, BYTES: 12, UINT32: 13, ENUM: 14, SFIXED32: 15, SFIXED64: 16, SINT32: 17, SINT64: 18 };
const TYPE_NAME = Object.fromEntries(Object.entries(TYPE).map(([k, v]) => [v, k.toLowerCase()]));
// The wire type each number type travels as.
const WIRE = { 1: 1, 2: 5, 3: 0, 4: 0, 5: 0, 6: 1, 7: 5, 8: 0, 13: 0, 14: 0, 15: 5, 16: 1, 17: 0, 18: 0 };

const big = (lo, hi) => (BigInt(hi) << 32n) | BigInt(lo);
const plain = (v) => (v >= -9007199254740991n && v <= 9007199254740991n ? Number(v) : v.toString());

// FileDescriptorSet: each file as field 1.
function pack(files) {
  const parts = [];
  for (const f of files) parts.push(Buffer.from([0x0a, ...varintBytes(f.length)]), f);
  return Buffer.concat(parts);
}
function unpack(set) {
  return fields(set).filter((x) => x.no === 1 && x.wire === 2).map((x) => set.subarray(x.pos, x.pos + x.len));
}
function varintBytes(n) {
  const bytes = [];
  while (n >= 0x80) {
    bytes.push((n % 0x80) | 0x80);
    n = Math.floor(n / 0x80);
  }
  bytes.push(n);
  return bytes;
}
const sha256 = (bytes) => crypto.createHash("sha256").update(bytes).digest("hex");

// "VehicleComponentDeploymentState" -> "VEHICLE_COMPONENT_DEPLOYMENT_STATE_", the prefix
// the style guide gives an enum's values.
const enumPrefix = (name) => name.replace(/([a-z0-9])([A-Z])/g, "$1_$2").replace(/([A-Z])([A-Z][a-z])/g, "$1_$2").toUpperCase() + "_";

// parse(files): files is the scan's result (or one FileDescriptorSet). Throws SchemaError
// when they aren't the service SpoolUp knows how to talk to.
function parse(files) {
  if (Buffer.isBuffer(files)) {
    try { files = unpack(files); } catch { throw new SchemaError("the definitions are broken"); }
  }
  if (!Array.isArray(files) || !files.length || !files.every(Buffer.isBuffer)) throw new SchemaError("no definition files");
  const messages = new Map();     // "VehicleState" -> { name, fields, byNo, byName }
  const enums = new Map();        // "VehicleAnnunciator.AnnunciatorState" -> { names: Map(number -> short name) }
  const methods = {};
  const lines = [];               // one per field, enum value and call: what diff() compares
  const text = (buf, x) => buf.toString("utf8", x.pos, x.pos + x.len);
  const word = (name, what) => {
    if (!WORD.test(name) || name === "__proto__") throw new SchemaError(`${what} with a name that can't be used`);
    return name;
  };
  // ".sc.game.telemetry.v1.Gauge" -> "Gauge"; a type from another package has no short name.
  const short = (typeName) => (typeName.startsWith(`.${NAMES.pack}.`) ? typeName.slice(NAMES.pack.length + 2) : "");

  function readEnum(buf, x, prefix) {
    const names = new Map();
    const values = [];
    let name = "";
    for (const f of fields(buf, x.pos, x.pos + x.len)) {
      if (f.no === 1 && f.wire === 2) name = text(buf, f);
      else if (f.no === 2 && f.wire === 2) {
        const v = { name: "", number: 0 };
        for (const g of fields(buf, f.pos, f.pos + f.len)) {
          if (g.no === 1 && g.wire === 2) v.name = text(buf, g);
          else if (g.no === 2 && g.wire === 0) v.number = g.lo | 0;
        }
        values.push(v);
      }
    }
    word(name, "an enum");
    // Values are told by short lower-case names: GEAR_STATE_DEPLOYED is "deployed". A
    // value that doesn't start with its enum's name keeps all of its own.
    const cut = enumPrefix(name);
    for (const v of values) {
      word(v.name, "an enum value");
      const cuts = v.name.startsWith(cut) && v.name.length > cut.length;
      if (!names.has(v.number)) names.set(v.number, (cuts ? v.name.slice(cut.length) : v.name).toLowerCase());
      lines.push(`enum ${prefix}${name}.${v.name} = ${v.number}`);
    }
    enums.set(prefix + name, { names });
  }

  function readMessage(buf, x, prefix, proto3) {
    const m = { name: "", fields: [], byNo: new Map(), byName: new Map() };
    const inside = [];
    for (const f of fields(buf, x.pos, x.pos + x.len)) {
      if (f.wire !== 2) continue;
      if (f.no === 1) m.name = prefix + text(buf, f);
      else if (f.no === 2) {
        const d = { name: "", no: 0, type: 0, typeName: "", repeated: false, presence: false, oneof: false, optional: false };
        for (const g of fields(buf, f.pos, f.pos + f.len)) {
          if (g.no === 1 && g.wire === 2) d.name = text(buf, g);
          else if (g.no === 3 && g.wire === 0) d.no = g.lo;
          else if (g.no === 4 && g.wire === 0) d.repeated = g.lo === 3;
          else if (g.no === 5 && g.wire === 0) d.type = g.lo;
          else if (g.no === 6 && g.wire === 2) d.typeName = text(buf, g);
          else if (g.no === 9 && g.wire === 0) d.oneof = true;
          else if (g.no === 17 && g.wire === 0) d.optional = Boolean(g.lo);
        }
        m.fields.push(d);
      } else if (f.no === 3 || f.no === 4) inside.push(f);
    }
    word(m.name.slice(prefix.length), "a message");
    for (const d of m.fields) {
      word(d.name, "a field");
      if (!(d.no >= 1 && d.no <= 0x1fffffff) || !TYPE_NAME[d.type] || m.byNo.has(d.no) || m.byName.has(d.name)) throw new SchemaError(`${m.name}.${d.name} can't be read`);
      // A sub-message, an `optional` field and a member of a oneof say whether they were
      // sent; a plain proto3 field doesn't, and reads as its default when it wasn't.
      d.presence = !d.repeated && (d.type === TYPE.MESSAGE || d.optional || d.oneof || !proto3);
      m.byNo.set(d.no, d);
      m.byName.set(d.name, d);
    }
    messages.set(m.name, m);
    for (const f of inside) {
      if (f.no === 3) readMessage(buf, f, `${m.name}.`, proto3);
      else readEnum(buf, f, `${m.name}.`);
    }
  }

  let served = false;
  try {
    for (const buf of files) {
      const top = fields(buf);
      const of = (no) => top.filter((x) => x.no === no && x.wire === 2);
      if (of(2).map((x) => text(buf, x)).pop() !== NAMES.pack) throw new SchemaError("a definition file from another package");
      const syntax = of(12).map((x) => text(buf, x)).pop() || "proto2";
      for (const x of of(4)) readMessage(buf, x, "", syntax !== "proto2");
      for (const x of of(5)) readEnum(buf, x, "");
      for (const x of of(6)) {
        const svc = fields(buf, x.pos, x.pos + x.len).filter((f) => f.wire === 2);
        if (!svc.some((f) => f.no === 1 && text(buf, f) === NAMES.service)) continue;
        served = true;
        for (const f of svc.filter((s) => s.no === 2)) {
          const c = { name: "", input: "", output: "", upload: false, stream: false };
          for (const g of fields(buf, f.pos, f.pos + f.len)) {
            if (g.no === 1 && g.wire === 2) c.name = text(buf, g);
            else if (g.no === 2 && g.wire === 2) c.input = short(text(buf, g));
            else if (g.no === 3 && g.wire === 2) c.output = short(text(buf, g));
            else if (g.no === 5 && g.wire === 0) c.upload = Boolean(g.lo);
            else if (g.no === 6 && g.wire === 0) c.stream = Boolean(g.lo);
          }
          word(c.name, "a call");
          lines.push(`rpc ${c.name}(${c.upload ? "stream " : ""}${c.input}) returns (${c.stream ? "stream " : ""}${c.output})`);
          // A call that wants a stream of requests can't be made the way SpoolUp calls.
          if (!c.upload) methods[c.name] = Object.freeze({ path: `/${NAMES.pack}.${NAMES.service}/${c.name}`, input: c.input, output: c.output, stream: c.stream });
        }
      }
    }
  } catch (err) {
    if (err instanceof WireError) throw new SchemaError("the definitions are broken");
    throw err;
  }
  if (!served) throw new SchemaError(`no ${NAMES.service} in the definitions`);
  if (!methods.TelemetryStream || !methods.TelemetryStream.stream) throw new SchemaError("no TelemetryStream call in the definitions");
  for (const c of Object.values(methods)) {
    if (!messages.has(c.input) || !messages.has(c.output)) throw new SchemaError("a call with messages that aren't defined");
  }

  // Tie each field to its type. A type of this package that isn't in the files means a
  // file is missing. A field of a type from somewhere else can't be read, and is skipped
  // like a field SpoolUp never heard of.
  for (const m of messages.values()) {
    for (const d of m.fields) {
      const t = short(d.typeName);
      if (d.type === TYPE.MESSAGE) d.message = messages.get(t) || null;
      else if (d.type === TYPE.ENUM) d.names = (enums.get(t) || {}).names || null;
      if (t && (d.type === TYPE.MESSAGE || d.type === TYPE.ENUM) && !d.message && !d.names) throw new SchemaError(`${m.name}.${d.name} is of a type that isn't defined`);
      d.skip = d.type === TYPE.GROUP || (d.type === TYPE.MESSAGE && !d.message) || (d.type === TYPE.ENUM && !d.names);
      d.wire = WIRE[d.type] === undefined ? 2 : WIRE[d.type];
      d.zero = d.type === TYPE.BOOL ? false : d.type === TYPE.STRING ? "" : d.type === TYPE.BYTES ? Buffer.alloc(0)
        : d.type === TYPE.ENUM && d.names && d.names.has(0) ? d.names.get(0) : 0;
      const label = d.repeated ? "repeated " : d.optional ? "optional " : "";
      lines.push(`${m.name}.${d.name} = ${d.no}: ${label}${d.type === TYPE.MESSAGE || d.type === TYPE.ENUM ? t || d.typeName : TYPE_NAME[d.type]}`);
    }
    m.fields.sort((a, b) => a.no - b.no);
  }
  lines.sort();

  function number(d, buf, x) {
    switch (d.type) {
      case TYPE.FLOAT: return buf.readFloatLE(x.pos);
      case TYPE.DOUBLE: return buf.readDoubleLE(x.pos);
      case TYPE.BOOL: return (x.lo | x.hi) !== 0;
      case TYPE.UINT32: return x.lo;
      case TYPE.INT32: return x.lo | 0;
      case TYPE.ENUM: { const n = x.lo | 0; return d.names.has(n) ? d.names.get(n) : n; }
      case TYPE.UINT64: return plain(big(x.lo, x.hi));
      case TYPE.INT64: return plain(BigInt.asIntN(64, big(x.lo, x.hi)));
      case TYPE.SINT32: return (x.lo >>> 1) ^ -(x.lo & 1);
      case TYPE.SINT64: { const v = big(x.lo, x.hi); return plain((v >> 1n) ^ -(v & 1n)); }
      case TYPE.FIXED32: return buf.readUInt32LE(x.pos);
      case TYPE.SFIXED32: return buf.readInt32LE(x.pos);
      case TYPE.FIXED64: return plain(big(buf.readUInt32LE(x.pos), buf.readUInt32LE(x.pos + 4)));
      default: return plain(BigInt.asIntN(64, big(buf.readUInt32LE(x.pos), buf.readUInt32LE(x.pos + 4))));   // sfixed64
    }
  }

  function read(m, buf, start, end, depth) {
    if (depth > DEEP) throw new WireError("messages nested too deep");
    const out = {};
    for (const d of m.fields) {
      if (d.skip) continue;
      if (d.repeated) out[d.name] = [];
      else if (!d.presence) out[d.name] = d.zero;
    }
    for (const x of fields(buf, start, end)) {
      const d = m.byNo.get(x.no);
      if (!d || d.skip) continue;                       // a field this build added, or one SpoolUp can't read
      let v;
      if (d.wire === 2) {
        if (x.wire !== 2) continue;                     // not the kind of value the field holds
        if (d.type === TYPE.MESSAGE) v = read(d.message, buf, x.pos, x.pos + x.len, depth + 1);
        else if (d.type === TYPE.STRING) v = buf.toString("utf8", x.pos, x.pos + x.len);
        else v = Buffer.from(buf.subarray(x.pos, x.pos + x.len));
      } else if (x.wire === d.wire) {
        v = number(d, buf, x);
      } else if (x.wire === 2 && d.repeated) {
        // Packed: the numbers one after another in one value.
        const stop = x.pos + x.len;
        if (d.wire === 0) {
          const one = { lo: 0, hi: 0 };
          for (let p = x.pos; p < stop;) {
            p = varint(buf, p, stop, one);
            out[d.name].push(number(d, buf, one));
          }
        } else {
          const size = d.wire === 1 ? 8 : 4;
          if (x.len % size) throw new WireError("packed numbers cut short");
          for (let p = x.pos; p < stop; p += size) out[d.name].push(number(d, buf, { pos: p }));
        }
        continue;
      } else {
        continue;
      }
      if (d.repeated) out[d.name].push(v);
      else out[d.name] = v;                             // sent twice: the last one counts
    }
    return out;
  }

  const message = (name) => {
    const m = messages.get(name);
    if (!m) throw new SchemaError(`no message ${name}`);
    return m;
  };

  // has("VehicleState.shields"), has("TelemetryStreamResponse.vehicle.state.shields"): a
  // message, then fields, each inside the one before. True only for what decode() gives.
  function has(where) {
    const parts = String(where).split(".");
    // A message inside a message is named "Outer.Inner": the longest name that is one.
    let k = parts.length;
    while (k > 0 && !messages.has(parts.slice(0, k).join("."))) k--;
    let m = messages.get(parts.slice(0, k).join("."));
    for (let i = k; m && i < parts.length; i++) {
      const d = m.byName.get(parts[i]);
      if (!d || d.skip) return false;
      if (i === parts.length - 1) return true;
      m = d.message;                                    // nothing is inside a plain field
    }
    return Boolean(m);
  }

  // encode(name, object): for the requests, so strings, bools and uint32 only. A value
  // that doesn't fit is an error rather than a different request.
  function encode(name, object) {
    const m = message(name);
    for (const k of Object.keys(object || {})) {
      if (!m.byName.has(k)) throw new SchemaError(`no field ${name}.${k}`);
    }
    const parts = [];
    for (const d of m.fields) {
      const v = (object || {})[d.name];
      if (v === undefined || v === null) continue;
      const key = (w) => varintBytes(d.no * 8 + w);
      const bad = () => new SchemaError(`${name}.${d.name} can't be written with that value`);
      if (d.repeated) throw bad();
      if (d.type === TYPE.STRING) {
        if (typeof v !== "string") throw bad();
        if (!v && !d.presence) continue;                // proto3 leaves defaults out
        const utf8 = Buffer.from(v, "utf8");
        parts.push(Buffer.from([...key(2), ...varintBytes(utf8.length)]), utf8);
      } else if (d.type === TYPE.BOOL) {
        if (typeof v !== "boolean") throw bad();
        if (!v && !d.presence) continue;
        parts.push(Buffer.from([...key(0), v ? 1 : 0]));
      } else if (d.type === TYPE.UINT32) {
        if (!Number.isInteger(v) || v < 0 || v > 0xffffffff) throw bad();
        if (!v && !d.presence) continue;
        parts.push(Buffer.from([...key(0), ...varintBytes(v)]));
      } else {
        throw bad();
      }
    }
    return Buffer.concat(parts);
  }

  // Which shape of the service this is, for the log and the app window only: A has no
  // actions (LIVE 4.10), B has them, C also numbers its frames. Code asks has().
  const frame = methods.TelemetryStream.output;
  const generation = !has(`${frame}.vehicle`) && !has(`${frame}.actor`) ? "?"
    : !methods.TriggerGameAction ? "A"
      : !has(`${frame}.header`) ? "B" : "C";

  return Object.freeze({
    id: sha256(pack(files)),
    methods: Object.freeze(methods),
    generation,
    has,
    empty: (name) => { const m = messages.get(name); return Boolean(m) && m.fields.length === 0; },
    decode: (name, buf) => { const m = message(name); return read(m, buf, 0, buf.length, 0); },
    encode,
    list: () => lines.slice(),
  });
}

// diff(before, after): what a patch changed, as lines out of Schema.list().
function diff(before, after) {
  const was = new Set(before.list());
  const is = new Set(after.list());
  return { added: [...is].filter((l) => !was.has(l)), removed: [...was].filter((l) => !is.has(l)) };
}

// ---------------------------------------------------------------------------------------
// The cache, and load().

async function readIndex(dir) {
  try {
    const index = JSON.parse(await fs.promises.readFile(path.join(dir, "index.json"), "utf8"));
    // SpoolUp writes KEEP entries. A file with far more isn't its own, and isn't read on.
    const entries = Array.isArray(index.entries) ? index.entries.slice(0, INDEX_READ) : [];
    return entries.filter((e) => e && typeof e.file === "string" && CACHE_FILE.test(e.file) && typeof e.id === "string");
  } catch {
    return [];
  }
}

// Writes go to a file beside the real one first, so a crash never leaves half of one.
async function writeWhole(file, data) {
  const tmp = `${file}.${process.pid}.tmp`;
  await fs.promises.writeFile(tmp, data);
  await fs.promises.rename(tmp, file);
}

async function writeIndex(dir, entries) {
  entries.sort((a, b) => (b.used || 0) - (a.used || 0));
  const kept = entries.slice(0, KEEP);
  await writeWhole(path.join(dir, "index.json"), JSON.stringify({
    notes: "Star Citizen's data definitions as SpoolUp read them from StarCitizen.exe on this PC. Safe to delete: they are read again.",
    entries: kept,
  }, null, 2) + "\n");
  // Files no entry names: builds that dropped off the list, and leftovers. A half-written
  // file of another server sharing this folder (a dry run beside the app) is about to be
  // renamed: it is a leftover only once it is old.
  const names = new Set(kept.map((e) => e.file));
  for (const name of await fs.promises.readdir(dir)) {
    const tmp = /^(?:schema-\d+-\d+\.bin|index\.json)\.(\d+)\.tmp$/.exec(name);
    if (tmp && Number(tmp[1]) !== process.pid) {
      const st = await fs.promises.stat(path.join(dir, name)).catch(() => null);
      if (!st || Date.now() - st.mtimeMs < TMP_OLD_MS) continue;
    }
    if (tmp || (CACHE_FILE.test(name) && !names.has(name))) {
      await fs.promises.unlink(path.join(dir, name)).catch(() => {});
    }
  }
}

// One cached build: its Schema, or null when the file is missing, isn't the bytes the
// index names, or no longer parses.
async function cached(dir, entry) {
  try {
    const set = await fs.promises.readFile(path.join(dir, entry.file));
    if (sha256(set) !== entry.id) return null;
    return parse(set);
  } catch {
    return null;
  }
}

const samePath = (a, b) => String(a).toLowerCase() === String(b).toLowerCase();
// The index is a file anyone can edit: what is passed on from it is checked first.
const versionText = (v) => (/^\d{1,5}(\.\d{1,5}){3}$/.test(v) ? v : "");
const generationText = (g) => (["A", "B", "C"].includes(g) ? g : "?");
// "Probe.speed = 4: float" -> "Probe.speed", for the log: the first few, then a count.
const few = (lines) => {
  const names = [...new Set(lines.map((l) => l.replace(/^(enum|rpc) /, "").split(/[ (]/)[0]))];
  return names.slice(0, 6).join(", ") + (names.length > 6 ? ` and ${names.length - 6} more` : "");
};

// load({ exe, cacheDir, log }): the Schema for this exe, from the cache when the exe's
// size and time are the ones it was read at, else from the exe.
//   { schema, build: { size, mtimeMs, version }, fromCache, changed } or { error }
// error: "no-exe" (no such file), "unreadable" (it couldn't be read, or changed while it
// was), "not-found" (it holds no definitions), "unknown-shape" (they aren't the service
// SpoolUp knows). changed is null, or after a patch that changed the definitions
// { from: { version, id, generation }, added, removed } with lines such as
// "VehicleState.shields = 14: VehicleShields" (null when the old ones are gone).
async function load({ exe, cacheDir = "", log = () => {}, limitMs, worker, window, overlap } = {}) {
  if (!exe) return { error: "no-exe" };
  const stat = async () => {
    const st = await fs.promises.stat(exe);
    return st.isFile() ? { size: st.size, mtimeMs: Math.floor(st.mtimeMs) } : null;
  };
  let at;
  try {
    at = await stat();
  } catch (err) {
    return { error: err.code === "ENOENT" || err.code === "ENOTDIR" ? "no-exe" : "unreadable" };
  }
  if (!at) return { error: "no-exe" };
  const file = `schema-${at.size}-${at.mtimeMs}.bin`;
  let entries = cacheDir ? await readIndex(cacheDir) : [];
  // When each build was last used decides which four are kept, so two uses never tie.
  const now = entries.reduce((t, e) => Math.max(t, (Number(e.used) || 0) + 1), Date.now());

  const hit = entries.find((e) => e.file === file);
  if (hit) {
    const schema = await cached(cacheDir, hit);
    if (schema) {
      // Noting the use is what keeps this build among the four; once a minute is enough.
      const newest = entries.every((e) => e === hit || !(e.used > hit.used));
      if (!newest || !(now - hit.used < 60000) || !samePath(hit.exe, exe)) {
        hit.used = now;
        hit.exe = exe;
        await writeIndex(cacheDir, entries).catch(() => {});
      }
      return { schema, build: { ...at, version: versionText(hit.version) }, fromCache: true, changed: null };
    }
    entries = entries.filter((e) => e !== hit);
  }
  // A file the index doesn't vouch for is read again from the exe.
  if (cacheDir) await fs.promises.unlink(path.join(cacheDir, file)).catch(() => {});

  let found;
  const started = Date.now();
  try {
    found = await scanExe(exe, { limitMs, worker, window, overlap });
    const after = await stat();
    // The launcher replacing the exe mid-read: whatever was found belongs to neither build.
    if (!after || after.size !== at.size || after.mtimeMs !== at.mtimeMs) throw new Error("the exe changed while it was read");
  } catch (err) {
    log(`Game connection: couldn't read the game's definitions from ${path.basename(exe)} (${err.message}).`);
    return { error: "unreadable" };
  }
  if (!found.files) return { error: "not-found" };
  let schema;
  try {
    schema = parse(found.files);
  } catch (err) {
    log(`Game connection: the definitions in ${path.basename(exe)} aren't ones SpoolUp knows (${err.message}).`);
    return { error: "unknown-shape" };
  }
  const build = { ...at, version: found.version };
  log(`Game connection: read the game's definitions from ${path.basename(exe)}${build.version ? ` ${build.version}` : ""} in ${Date.now() - started} ms.`);

  // What this copy of the game had before, if SpoolUp read it then: a patch that changes
  // the definitions is worth a line in the log, with what came and went.
  let changed = null;
  const before = entries.filter((e) => samePath(e.exe, exe)).sort((a, b) => (b.used || 0) - (a.used || 0))[0];
  if (before && before.id !== schema.id) {
    const old = await cached(cacheDir, before);
    const d = old ? diff(old, schema) : { added: null, removed: null };
    changed = { from: { version: versionText(before.version), id: before.id, generation: generationText(before.generation) }, ...d };
    log(`Game connection: this build of the game changed its definitions${changed.from.version && build.version ? ` (${changed.from.version} to ${build.version})` : ""}`
      + `${old ? `: ${d.added.length} added, ${d.removed.length} removed` : ""}.`
      + `${old && d.added.length ? ` Added: ${few(d.added)}.` : ""}${old && d.removed.length ? ` Removed: ${few(d.removed)}.` : ""}`);
  }

  if (cacheDir) {
    try {
      await fs.promises.mkdir(cacheDir, { recursive: true });
      await writeWhole(path.join(cacheDir, file), pack(found.files));
      entries.push({ file, exe, size: at.size, mtimeMs: at.mtimeMs, version: build.version, id: schema.id, generation: schema.generation, used: now });
      await writeIndex(cacheDir, entries);
    } catch (err) {
      log(`Game connection: couldn't keep the game's definitions (${err.message}); they are read again next time.`);
    }
  }
  return { schema, build, fromCache: false, changed };
}

module.exports = { scan, parse, load, diff, SchemaError, WireError };
