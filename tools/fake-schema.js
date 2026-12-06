// Made-up definitions for the game link's tests, and a fake exe to hide them in.
//
// SpoolUp ships no copy of Star Citizen's definitions (it reads them from the player's
// StarCitizen.exe), so the tests can't use the real ones. This builds its own: the same
// package and service name, the few message names scschema.js looks for, and otherwise
// invented messages that use every kind of field. Field numbers are shuffled from a seed,
// so a test that reads a value can only have found its number in the fake exe, by name.
//
//   const fake = require("./fake-schema");
//   const defs = fake.defs({ shape: "C", seed: 7 });
//   defs.files                       // [types.proto, api.proto] as FileDescriptorProtos
//   defs.no("Probe.speed")           // the number that field got
//   defs.msg("Probe", { speed: 2 })  // one message, written by field name
//   fake.exe({ size, put: [[offset, bytes], ...], seed })
//
// A development tool: it isn't packed into the installer.
"use strict";

// ---- the wire format, writing side ----
function varint(n) {
  let v = BigInt.asUintN(64, BigInt(n));
  const out = [];
  while (v >= 0x80n) {
    out.push(Number(v & 0x7fn) | 0x80);
    v >>= 7n;
  }
  out.push(Number(v));
  return Buffer.from(out);
}
const key = (no, wire) => varint(no * 8 + wire);
const num = (no, n) => Buffer.concat([key(no, 0), varint(n)]);
const len = (no, bytes) => Buffer.concat([key(no, 2), varint(bytes.length), bytes]);
const str = (no, text) => len(no, Buffer.from(text, "utf8"));
const f32 = (no, x) => { const b = Buffer.alloc(4); b.writeFloatLE(x); return Buffer.concat([key(no, 5), b]); };
const f64 = (no, x) => { const b = Buffer.alloc(8); b.writeDoubleLE(x); return Buffer.concat([key(no, 1), b]); };
const zig = (n) => { const v = BigInt(n); return v < 0n ? -v * 2n - 1n : v * 2n; };

// A small seeded generator (xorshift32), so a failing run can be run again.
function random(seed) {
  let s = (seed >>> 0) || 1;
  return () => {
    s ^= s << 13; s >>>= 0;
    s ^= s >>> 17;
    s ^= s << 5; s >>>= 0;
    return s / 4294967296;
  };
}

// ---- descriptor.proto, writing side ----
const TYPES = { double: 1, float: 2, int64: 3, uint64: 4, int32: 5, fixed64: 6, fixed32: 7, bool: 8, string: 9, bytes: 12, uint32: 13, sfixed32: 15, sfixed64: 16, sint32: 17, sint64: 18 };
const PACK = "sc.game.telemetry.v1";
const FOLDER = "sc/game/telemetry/v1/";

// "optional float level", "repeated Probe kids", "GearState gear": one field.
function parseField(line) {
  const words = line.trim().split(/\s+/);
  const name = words.pop();
  const type = words.pop();
  return { name, type, repeated: words.includes("repeated"), optional: words.includes("optional") };
}

// defs({ shape, seed, extra }): shape "A" has only the stream, "B" adds the two action
// calls, "C" also a frame header; "odd" streams something else, and "none" has no service
// at all. extra adds fields to a message, to stand in for a later build of the game.
function defs({ shape = "C", seed = 1, extra = true } = {}) {
  const numbers = new Map();       // "Probe.speed" -> field number
  const kinds = new Map();         // "Probe.speed" -> { type, repeated, optional }
  const enumNames = new Set();
  const messages = new Map();      // name -> [field, ...]
  const enums = new Map();         // name -> [[VALUE, number], ...]

  const addEnum = (name, values) => { enums.set(name, values); enumNames.add(name); };
  const addMessage = (name, lines) => {
    const fields = lines.map(parseField);
    // A field's number comes from the seed and its name, so the same field keeps its
    // number when a later "build" adds fields after it. Numbers 1 to 15 take one byte
    // for the key and 16 and up two: both occur.
    const taken = new Set();
    for (const f of fields) {
      let h = (seed * 2654435761) >>> 0;
      for (const ch of `${name}.${f.name}`) h = Math.imul(h ^ ch.charCodeAt(0), 16777619) >>> 0;
      f.no = 1 + (h % 60);
      while (taken.has(f.no)) f.no = 1 + (f.no % 60);
      taken.add(f.no);
      numbers.set(`${name}.${f.name}`, f.no);
      kinds.set(`${name}.${f.name}`, f);
    }
    messages.set(name, fields);
  };

  addEnum("GearState", [["GEAR_STATE_UNSPECIFIED", 0], ["GEAR_STATE_RETRACTED", 1], ["GEAR_STATE_DEPLOYED", 2], ["GEAR_STATE_MAJOR_ON", 7]]);
  addEnum("Paint", [["RED", 0], ["GREEN", 1]]);              // values without the usual prefix
  addEnum("Probe.Mood", [["MOOD_UNSPECIFIED", 0], ["MOOD_CALM", 1], ["MOOD_BELOW", -1]]);
  addMessage("Gauge", ["float current", "float max"]);
  addMessage("Probe", [
    "string name", "float speed", "double far", "int32 delta", "int64 balance", "uint32 count", "uint64 sequence",
    "bool lit", "GearState gear", "Paint paint", "Probe.Mood mood",
    "optional float level", "optional GearState door", "optional bool armed", "optional uint32 tally", "optional string tag",
    "Gauge fuel", "repeated Gauge tanks", "repeated float faces", "repeated int32 steps", "repeated string notes",
    "repeated GearState gears", "Probe child",
    "fixed32 mark", "sfixed32 offset", "fixed64 wide", "sfixed64 deep", "sint32 lean", "sint64 drift", "bytes raw",
    ...(extra ? ["string added_later", "Gauge added_part"] : []),
  ]);
  addMessage("Part", ["Probe state", "string label"]);
  addMessage("FrameHeader", ["uint64 sequence"]);
  // One field of each kind that travels differently, none of them nested or repeated.
  addMessage("Flat", ["string a", "float b", "double c", "uint64 d", "bytes e"]);
  addMessage("TelemetryStreamResponse", shape === "odd" ? ["Part cargo"] : ["Part vehicle", "Part actor", ...(shape === "C" ? ["FrameHeader header"] : [])]);
  addMessage("TelemetryStreamRequest", []);
  const actions = shape === "B" || shape === "C";
  if (actions) {
    addEnum("TriggerGameActionStatus", [["TRIGGER_GAME_ACTION_STATUS_UNSPECIFIED", 0], ["TRIGGER_GAME_ACTION_STATUS_OK", 1], ["TRIGGER_GAME_ACTION_STATUS_FAILED", 5]]);
    addMessage("TriggerGameActionRequest", ["string action_name", "optional uint32 hold_ms", "bool quiet"]);
    addMessage("TriggerGameActionResponse", ["TriggerGameActionStatus status", "string message"]);
    addMessage("ListTriggerableActionsRequest", []);
    addMessage("TriggerableAction", ["string action_name", "string category", "bool holdable"]);
    addMessage("ListTriggerableActionsResponse", ["repeated TriggerableAction actions"]);
  }

  // ---- as FileDescriptorProtos ----
  const enumBytes = (name) => Buffer.concat([
    str(1, name.split(".").pop()),
    ...enums.get(name).map(([n, v]) => len(2, Buffer.concat([str(1, n), num(2, v)]))),
  ]);
  const fieldBytes = (f, oneof) => Buffer.concat([
    str(1, f.name), num(3, f.no), num(4, f.repeated ? 3 : 1),
    num(5, TYPES[f.type] || (enumNames.has(f.type) ? 14 : 11)),
    ...(TYPES[f.type] ? [] : [str(6, `.${PACK}.${f.type}`)]),
    ...(f.optional ? [num(9, oneof), num(17, 1)] : []),
  ]);
  const messageBytes = (name) => {
    const fields = messages.get(name);
    const optional = fields.filter((f) => f.optional);
    return Buffer.concat([
      str(1, name),
      ...fields.map((f) => len(2, fieldBytes(f, optional.indexOf(f)))),
      ...[...enums.keys()].filter((e) => e.startsWith(`${name}.`)).map((e) => len(4, enumBytes(e))),
      ...optional.map((f) => len(8, str(1, `_${f.name}`))),
    ]);
  };
  const method = (name, input, output, stream) => len(2, Buffer.concat([
    str(1, name), str(2, `.${PACK}.${input}`), str(3, `.${PACK}.${output}`), ...(stream ? [num(6, 1)] : []),
  ]));
  const file = ({ name, deps = [], msgs = [], ens = [], service = null }) => Buffer.concat([
    str(1, FOLDER + name), str(2, PACK),
    ...deps.map((d) => str(3, FOLDER + d)),
    ...msgs.map((m) => len(4, messageBytes(m))),
    ...ens.map((e) => len(5, enumBytes(e))),
    ...(service ? [len(6, Buffer.concat([str(1, service.name), ...service.methods]))] : []),
    str(12, "proto3"),
  ]);

  const types = file({ name: "types.proto", msgs: ["Gauge", "Probe", "Part", "FrameHeader", "Flat"], ens: ["GearState", "Paint"] });
  const api = file({
    name: "api.proto",
    deps: ["types.proto"],
    msgs: ["TelemetryStreamResponse", "TelemetryStreamRequest", ...(actions ? ["TriggerGameActionRequest", "TriggerGameActionResponse", "ListTriggerableActionsRequest", "TriggerableAction", "ListTriggerableActionsResponse"] : [])],
    ens: actions ? ["TriggerGameActionStatus"] : [],
    service: shape === "none" ? null : {
      name: "GameTelemetryService",
      methods: [
        method("TelemetryStream", "TelemetryStreamRequest", "TelemetryStreamResponse", true),
        ...(actions ? [
          method("TriggerGameAction", "TriggerGameActionRequest", "TriggerGameActionResponse", false),
          method("ListTriggerableActions", "ListTriggerableActionsRequest", "ListTriggerableActionsResponse", false),
        ] : []),
      ],
    },
  });

  const no = (where) => {
    if (!numbers.has(where)) throw new Error(`fake-schema: no field ${where}`);
    return numbers.get(where);
  };

  // msg("Probe", { speed: 2, fuel: { current: 1 } }): one message by field name. Enum
  // values are numbers. A repeated number field is written packed, as protobuf does;
  // { unpacked: [..] } writes it one by one. Zeros are written when given, which is what
  // an `optional` field needs and what a reader must take from a plain one too.
  function msg(name, object) {
    const parts = [];
    for (const [k, value] of Object.entries(object)) {
      const f = kinds.get(`${name}.${k}`);
      if (!f) throw new Error(`fake-schema: no field ${name}.${k}`);
      const one = (v) => {
        switch (f.type) {
          case "float": return f32(f.no, v);
          case "double": return f64(f.no, v);
          case "string": return str(f.no, v);
          case "bytes": return len(f.no, v);
          case "bool": return num(f.no, v ? 1 : 0);
          case "fixed32": case "sfixed32": { const b = Buffer.alloc(4); b.writeInt32LE(v | 0); return Buffer.concat([key(f.no, 5), b]); }
          case "fixed64": case "sfixed64": { const b = Buffer.alloc(8); b.writeBigUInt64LE(BigInt.asUintN(64, BigInt(v))); return Buffer.concat([key(f.no, 1), b]); }
          case "sint32": case "sint64": return num(f.no, zig(v));
          default: return messages.has(f.type) ? len(f.no, msg(f.type, v)) : num(f.no, v);
        }
      };
      const packable = !messages.has(f.type) && f.type !== "string" && f.type !== "bytes";
      if (f.repeated && packable && Array.isArray(value)) {
        const body = Buffer.concat(value.map((v) => { const b = one(v); return b.subarray(key(f.no, 0).length); }));
        parts.push(len(f.no, body));
      } else if (f.repeated) {
        for (const v of (value.unpacked || value)) parts.push(one(v));
      } else {
        parts.push(one(value));
      }
    }
    return Buffer.concat(parts);
  }

  return { files: [types, api], types, api, no, msg, shape };
}

// exe({ size, put, seed, version }): a file's worth of noise with `put` written into it,
// [[offset, bytes], ...], and a Windows version resource when `version` is "1.2.3.4".
function exe({ size = 256 << 10, put = [], seed = 1, version = "", versionAt = 4096 } = {}) {
  const rnd = random(seed);
  const out = Buffer.alloc(size);
  for (let i = 0; i + 4 <= size; i += 4) out.writeUInt32LE(Math.floor(rnd() * 4294967296), i);
  for (const [at, bytes] of put) bytes.copy(out, at);
  if (version) {
    const [a, b, c, d] = version.split(".").map(Number);
    const fixed = Buffer.alloc(52);
    fixed.writeUInt32LE(0xfeef04bd, 0);
    fixed.writeUInt32LE(0x00010000, 4);
    fixed.writeUInt32LE(((a << 16) | b) >>> 0, 8);
    fixed.writeUInt32LE(((c << 16) | d) >>> 0, 12);
    // wLength, wValueLength, wType, the key with its terminator, padding to 4 bytes.
    Buffer.concat([Buffer.from([0x5c, 0x03, 0x34, 0x00, 0x00, 0x00]), Buffer.from("VS_VERSION_INFO\0", "utf16le"), Buffer.alloc(2), fixed]).copy(out, versionAt);
  }
  return out;
}

// What the generated code leaves around the real files: the name as a bare string, and
// the name with a file's first two bytes in front and nothing after.
const decoys = {
  bare: (name) => Buffer.from(`/${PACK}.GameTelemetryService/TelemetryStream\0${FOLDER}${name}\0`, "latin1"),
  empty: (name) => Buffer.concat([Buffer.from([0x0a, (FOLDER + name).length]), Buffer.from(FOLDER + name, "latin1"), Buffer.alloc(2)]),
  imported: (name) => Buffer.concat([Buffer.from([0x1a, (FOLDER + name).length]), Buffer.from(FOLDER + name, "latin1")]),
};

module.exports = { defs, exe, decoys, random, wire: { varint, key, num, len, str, f32, f64 } };
