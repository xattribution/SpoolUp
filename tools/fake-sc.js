// A made-up Star Citizen for the game link's tests: the local service the game offers on
// 127.0.0.1, with nothing of the game in it. It streams frames from a small world a test
// moves (menus, on foot, in a seat, gear, quantum travel, shields hit), lists actions and
// answers TriggerGameAction the way the test says: any status, late, never, a reset in
// the middle. It counts every request it gets.
//
// SpoolUp ships no copy of the game's data definitions, so this makes its own: the
// package, message and field names SpoolUp reads (gamestate.js names them), otherwise
// invented, with field and enum numbers shuffled from a seed. They go into a fake exe,
// which is the only place a client can learn the numbers from. Given real definitions
// (fromFixtures, from a folder outside the repository), it speaks those instead: frames
// are written by field name, and a field the definitions lack is left out, as an older
// build of the game would.
//
//   const fakeSc = require("./fake-sc");
//   const game = fakeSc.create({ generation: "C", seed: 3 });
//   await game.start();                       // game.port
//   game.writeExe(file);                      // then: node server.js --dry-run
//                                             //   --game-link-port <port> --game-exe <file>
//   game.scene("seated"); game.scene("gearUp"); game.world.lights = true;
//   game.answers.set("v_lights", { status: "FAILED" });   // see answerWith() for the rest
//   game.calls                                // the TriggerGameAction requests it got
//   await game.stop();
//
// By hand, with a deck to look at (it plays a loop of scenes and prints what it is asked):
//   node tools/fake-sc.js [--port 29420] [--build A|B|C] [--hz 15] [--seed 1]
//
// A development tool: it isn't packed into the installer.
"use strict";
const fs = require("fs");
const os = require("os");
const path = require("path");
const http2 = require("http2");
const fake = require("./fake-schema");
const { varint, key, num, len, str } = fake.wire;

const PACK = "sc.game.telemetry.v1";
const FOLDER = "sc/game/telemetry/v1/";
const SERVICE = "GameTelemetryService";
const HEALTH = "/grpc.health.v1.Health/Check";
const TABLE = path.join(__dirname, "..", "data", "sc-api-actions.json");

// What must never reach a tablet or the app window: the frames carry all of it.
const PRIVATE = {
  wallet: 987654321,
  player: "ExamplePilot",
  // Twelve digits, as the game ends a ship's, a seat's and a gun's name. Not rows of ones
  // and zeros: the app window's QR code is sent as those.
  ids: ["734926581273", "734926581274", "529673418862", "529673418863"],
  place: "Made Up Landing Zone",
  contract: "Made Up Delivery",
  shard: "made_up_shard_77",
};

// ---------------------------------------------------------------------------------------
// Made-up definitions.

const WARNINGS = ["pwr", "wpn", "thr", "shld", "cool", "qdrv", "radr", "prox", "hit", "misl"];
// One enum or message per line; value 0 of every enum is UNSPECIFIED. "+B" and "+C" mark
// what a later build added (A: the stream alone, B: actions too, C: numbered frames, the
// game's own state and quantum travel). Fields called made_up_* stand for the ones
// SpoolUp doesn't read.
const SHAPE = `
enum DeployState: retracted deploying deployed retracting
enum AnnunciatorState: nominal off minor_on major_on minor_flashing major_flashing
enum VehicleKind: spaceship ground gravlev boat
enum MasterMode: navigation scm stealth
enum Locomotion: on_foot eva seated
enum CrewRole: pilot gunner crew
enum OperatorMode: quantum_navigation inactive flight combat turret missile scanning mining refuel salvage
enum CountermeasureKind: decoy noise
enum OpenState: closed opened
enum LockState: unlocked locked
enum QuantumState: off idle aligning traveling cooldown
enum GameState: front_end loading in_game
Gauge: float current, float max
Toggle: bool enabled, bool active
VehicleAnnunciator: ${WARNINGS.map((w) => `AnnunciatorState ${w}`).join(", ")}
VehicleFlightState: bool is_landed, DeployState gear, DeployState vtol, bool made_up_docked
VehicleFlightSettings: Toggle ifcs_coupled, Toggle ifcs_esp, Toggle ifcs_g_safe, Toggle ifcs_speed_limiter, bool flight_light_amplification, Toggle made_up_assist
VehicleThrusterBoost: bool engaged, float output, float reserves, bool critical
VehicleFlightInstruments: float speed, float hydrogen_fuel, Gauge g_meter, VehicleThrusterBoost boost, float altitude, float radar_altitude, float heading, +C optional float quantum_fuel
VehicleFlight: VehicleFlightState state, VehicleFlightSettings settings, VehicleFlightInstruments instruments
VehiclePowerState: bool powerplants, bool engines, bool weapons, bool coolers, bool shield_generators
+B VehicleDoors: OpenState open_state, LockState lock_state
+B VehicleShields: float level, repeated float faces
+B VehicleMasterMode: MasterMode mode
+C VehicleQuantumTravel: QuantumState state, float spool_ratio, float calibration_ratio, optional float eta_seconds, string destination
VehicleState: string name, string class_name, VehicleKind type, bool lights_enabled, VehicleAnnunciator annunciators, VehicleFlight flight, VehiclePowerState power, string made_up_paint, +B VehicleDoors doors, +B VehicleShields shields, +B optional float health, +B VehicleMasterMode master_mode, +C VehicleQuantumTravel quantum_travel
VehicleFrame: VehicleState state
Weapon: string name, bool is_powered, bool ready_to_fire
Countermeasure: CountermeasureKind type, uint32 amount
WeaponsFrame: repeated Weapon weapons, repeated Countermeasure countermeasures, uint32 preset_index
ActorVitals: Gauge health, Gauge oxygen, Gauge hunger, Gauge thirst, Gauge body_temperature, float heart_rate
ActorState: Locomotion locomotion, CrewRole crew_role, string seat_name, int64 uec_balance, string player_name, +C OperatorMode operator_mode, +C string location, +C string contract, +C uint32 crime_stat, +C string shard
ActorFrame: ActorVitals vitals, ActorState state
TurretFrame: bool light_amplification, string made_up_mount
EventsFrame: repeated string made_up_events
+C NetworkStats: float ping_ms
+C GameDebugInfo: float fps, NetworkStats network
+C GameFrame: GameState state, GameDebugInfo debug
+C FrameHeader: uint64 sequence, uint64 game_time_unix_ms
TelemetryStreamRequest:
TelemetryStreamResponse: VehicleFrame vehicle, WeaponsFrame weapons, EventsFrame events, ActorFrame actor, TurretFrame turret, +C GameFrame game, +C FrameHeader header
+B enum TriggerGameActionStatus: ok unknown_action map_inactive rate_limited failed hold_not_allowed filtered
+B ListTriggerableActionsRequest:
+B TriggerableAction: string action_name, string category, bool holdable
+B ListTriggerableActionsResponse: repeated TriggerableAction actions
+B TriggerGameActionRequest: string action_name, optional uint32 hold_ms
+B TriggerGameActionResponse: TriggerGameActionStatus status, string message
`;
const SCALAR = { double: 1, float: 2, int64: 3, uint64: 4, int32: 5, fixed64: 6, fixed32: 7, bool: 8, string: 9, bytes: 12, uint32: 13, sfixed32: 15, sfixed64: 16, sint32: 17, sint64: 18 };
const API = /^(TelemetryStream|ListTriggerableActions|TriggerGameAction|TriggerableAction)/;
// As protoc names an enum's values: DeployState -> DEPLOY_STATE_.
const enumPrefix = (name) => name.replace(/([a-z0-9])([A-Z])/g, "$1_$2").toUpperCase() + "_";

// defs({ generation, seed }) -> { files: [types.proto, api.proto], generation, seed },
// the two files as FileDescriptorProtos, the way they sit in the game's exe.
function defs({ generation = "C", seed = 1 } = {}) {
  if (!["A", "B", "C"].includes(generation)) throw new Error(`fake-sc: no generation ${generation}`);
  const rnd = fake.random(seed * 7919 + generation.charCodeAt(0));
  const shuffled = (list) => {
    for (let i = list.length - 1; i > 0; i--) { const j = Math.floor(rnd() * (i + 1)); [list[i], list[j]] = [list[j], list[i]]; }
    return list;
  };
  const here = (text) => {
    const m = /^\+([BC]) (.*)$/.exec(text);
    return m ? (m[1] <= generation ? m[2] : "") : text;
  };
  const enums = new Map();     // name -> [[VALUE, number], ...]
  const messages = new Map();  // name -> [{ name, type, repeated, optional, no }, ...]
  for (const raw of SHAPE.trim().split("\n")) {
    const line = here(raw.trim());
    if (!line) continue;
    const [head, body] = line.split(":");
    if (head.startsWith("enum ")) {
      const name = head.slice(5).trim();
      const words = body.trim().split(/\s+/);
      // Numbers in an order of their own, with gaps.
      const numbers = shuffled(words.map((_, i) => i + 1)).map((n) => n + (n > 3 ? 4 : 0));
      enums.set(name, [["UNSPECIFIED", 0], ...words.map((w, i) => [w.toUpperCase(), numbers[i]])].map(([w, n]) => [enumPrefix(name) + w, n]));
      continue;
    }
    const fields = body.split(",").map((part) => here(part.trim())).filter(Boolean).map((part) => {
      const words = part.split(/\s+/);
      return { name: words.pop(), type: words.pop(), repeated: words.includes("repeated"), optional: words.includes("optional") };
    });
    // Some numbers take one byte on the wire (1 to 15), some two.
    const numbers = shuffled(Array.from({ length: Math.max(fields.length + 6, 24) }, (_, i) => i + 1));
    fields.forEach((f, i) => { f.no = numbers[i]; });
    messages.set(head.trim(), fields);
  }

  const enumBytes = (name) => Buffer.concat([str(1, name), ...enums.get(name).map(([n, v]) => len(2, Buffer.concat([str(1, n), num(2, v)])))]);
  const messageBytes = (name) => {
    const fields = messages.get(name);
    const optional = fields.filter((f) => f.optional);
    return Buffer.concat([
      str(1, name),
      ...fields.map((f) => len(2, Buffer.concat([
        str(1, f.name), num(3, f.no), num(4, f.repeated ? 3 : 1),
        num(5, SCALAR[f.type] || (enums.has(f.type) ? 14 : 11)),
        ...(SCALAR[f.type] ? [] : [str(6, `.${PACK}.${f.type}`)]),
        ...(f.optional ? [num(9, optional.indexOf(f)), num(17, 1)] : []),
      ]))),
      ...optional.map((f) => len(8, str(1, `_${f.name}`))),
    ]);
  };
  const method = (name, stream) => len(2, Buffer.concat([str(1, name), str(2, `.${PACK}.${name}Request`), str(3, `.${PACK}.${name}Response`), ...(stream ? [num(6, 1)] : [])]));
  const file = (name, deps, names, service) => Buffer.concat([
    str(1, FOLDER + name), str(2, PACK),
    ...deps.map((d) => str(3, FOLDER + d)),
    ...names.filter((n) => messages.has(n)).map((n) => len(4, messageBytes(n))),
    ...names.filter((n) => enums.has(n)).map((n) => len(5, enumBytes(n))),
    ...(service ? [len(6, service)] : []),
    str(12, "proto3"),
  ]);
  const all = [...enums.keys(), ...messages.keys()];
  const types = file("types.proto", [], all.filter((n) => !API.test(n)));
  const api = file("api.proto", ["types.proto"], all.filter((n) => API.test(n)), Buffer.concat([
    str(1, SERVICE), method("TelemetryStream", true),
    ...(generation === "A" ? [] : [method("TriggerGameAction", false), method("ListTriggerableActions", false)]),
  ]));
  return { files: [types, api], generation, seed };
}

// fromFixtures(folder, generation): real definitions from a folder of test material kept
// outside the repository (SPOOLUP_SC_FIXTURES; docs/research/gamelink/protocol.md,
// section 12), and the list of actions a build of the game gave. Never copy them in here.
const REAL_SETS = { A: "live-4.10.201.48085.fds.binpb", B: "ptu-5.0-early-13248297.fds.desc", C: "ptu-5.0.202.35026.fds.desc" };
function fromFixtures(folder, generation = "A") {
  const set = fs.readFileSync(path.join(folder, "descriptors", REAL_SETS[generation]));
  const files = wireFields(set).filter((f) => f.no === 1 && f.wire === 2).map((f) => Buffer.from(f.bytes));
  let listed = null;
  try {
    listed = JSON.parse(fs.readFileSync(path.join(folder, "actions", "sokren-actions-5.0.202.22326.json"), "utf8")).actions
      .map((a) => ({ action_name: a.action_name, category: a.category, holdable: a.holdable === true }));
  } catch { /* no list in the folder: the table's names are listed */ }
  return { files, generation, seed: 0, listed };
}

// ---------------------------------------------------------------------------------------
// Reading definitions back, and writing messages by field name. This is the fake game's
// own reader and writer, apart from scschema.js and grpcwire.js, so the two sides check
// each other.

// One message's fields, in order: { no, wire, value (a varint, as a BigInt), bytes }.
function wireFields(buf) {
  const out = [];
  let p = 0;
  const vint = () => {
    let v = 0n;
    for (let shift = 0n; ; shift += 7n) {
      if (p >= buf.length) throw new Error("fake-sc: a message cut short");
      const b = buf[p++];
      v |= BigInt(b & 0x7f) << shift;
      if (b < 0x80) return v;
    }
  };
  while (p < buf.length) {
    const k = Number(vint());
    const f = { no: k >>> 3, wire: k & 7, value: 0n, bytes: null };
    if (f.wire === 0) f.value = vint();
    else if (f.wire === 2) { const n = Number(vint()); f.bytes = buf.subarray(p, p + n); p += n; }
    else if (f.wire === 1 || f.wire === 5) { const n = f.wire === 1 ? 8 : 4; f.bytes = buf.subarray(p, p + n); p += n; }
    else throw new Error(`fake-sc: wire type ${f.wire}`);
    if (p > buf.length) throw new Error("fake-sc: a message cut short");
    out.push(f);
  }
  return out;
}

// codec(files) -> { methods, has("Message.field"), encode(name, object), decode(name, buf),
// enumNumber(enumName, word) }. files: FileDescriptorProtos, or one FileDescriptorSet.
function codec(files) {
  if (Buffer.isBuffer(files)) files = wireFields(files).filter((f) => f.no === 1 && f.wire === 2).map((f) => f.bytes);
  const messages = new Map();  // "VehicleState" -> { fields (by number), byName }
  const enums = new Map();     // "DeployState" -> [{ name, number }, ...]
  const methods = {};
  const text = (f) => f.bytes.toString("utf8");
  const local = (t) => (t.startsWith(`.${PACK}.`) ? t.slice(PACK.length + 2) : t);
  const readEnum = (buf, prefix) => {
    let name = "";
    const values = [];
    for (const f of wireFields(buf)) {
      if (f.no === 1) name = text(f);
      else if (f.no === 2) {
        const v = { name: "", number: 0 };
        for (const g of wireFields(f.bytes)) { if (g.no === 1) v.name = text(g); else if (g.no === 2) v.number = Number(BigInt.asIntN(32, g.value)); }
        values.push(v);
      }
    }
    enums.set(prefix + name, values);
  };
  const readMessage = (buf, prefix) => {
    const m = { name: "", fields: [], byName: new Map(), byNo: new Map() };
    const inside = [];
    for (const f of wireFields(buf)) {
      if (f.no === 1) m.name = prefix + text(f);
      else if (f.no === 2) {
        const d = { name: "", no: 0, type: 0, typeName: "", repeated: false, optional: false };
        for (const g of wireFields(f.bytes)) {
          if (g.no === 1) d.name = text(g);
          else if (g.no === 3) d.no = Number(g.value);
          else if (g.no === 4) d.repeated = g.value === 3n;
          else if (g.no === 5) d.type = Number(g.value);
          else if (g.no === 6) d.typeName = local(text(g));
          else if (g.no === 9 || g.no === 17) d.optional = true;
        }
        m.fields.push(d);
      } else if (f.no === 3 || f.no === 4) inside.push(f);
    }
    m.fields.sort((a, b) => a.no - b.no);  // the order protobuf writes them in
    for (const d of m.fields) { m.byName.set(d.name, d); m.byNo.set(d.no, d); }
    messages.set(m.name, m);
    for (const f of inside) (f.no === 3 ? readMessage : readEnum)(f.bytes, `${m.name}.`);
  };
  for (const buf of files) {
    for (const f of wireFields(buf)) {
      if (f.no === 4) readMessage(f.bytes, "");
      else if (f.no === 5) readEnum(f.bytes, "");
      else if (f.no === 6) {
        for (const c of wireFields(f.bytes).filter((x) => x.no === 2)) {
          const call = { name: "", input: "", output: "", stream: false };
          for (const g of wireFields(c.bytes)) {
            if (g.no === 1) call.name = text(g);
            else if (g.no === 2) call.input = local(text(g));
            else if (g.no === 3) call.output = local(text(g));
            else if (g.no === 6) call.stream = g.value !== 0n;
          }
          methods[call.name] = { ...call, path: `/${PACK}.${SERVICE}/${call.name}` };
        }
      }
    }
  }

  // A value by its short word ("deployed"), its full name or its number; null when this
  // build has no such value.
  function enumNumber(name, v) {
    if (typeof v === "number") return v;
    const values = enums.get(name) || [];
    const w = String(v).toLowerCase();
    const hit = values.find((x) => x.name.toLowerCase() === w) || values.find((x) => x.name.toLowerCase().endsWith(`_${w}`));
    return hit ? hit.number : null;
  }
  const fixed = (bytes, write, v) => { const b = Buffer.alloc(bytes); b[write](v); return b; };
  // One value as { wire, bytes }, or null when it can't be said in this build.
  function value(d, v) {
    switch (d.type) {
      case 11: { const body = encode(d.typeName, v); return { wire: 2, bytes: Buffer.concat([varint(body.length), body]) }; }
      case 9: { const b = Buffer.from(String(v), "utf8"); return { wire: 2, bytes: Buffer.concat([varint(b.length), b]) }; }
      case 12: return { wire: 2, bytes: Buffer.concat([varint(v.length), v]) };
      case 2: return { wire: 5, bytes: fixed(4, "writeFloatLE", v) };
      case 1: return { wire: 1, bytes: fixed(8, "writeDoubleLE", v) };
      case 8: return { wire: 0, bytes: varint(v ? 1 : 0) };
      case 14: { const n = enumNumber(d.typeName, v); return n === null ? null : { wire: 0, bytes: varint(n) }; }
      case 7: return { wire: 5, bytes: fixed(4, "writeUInt32LE", Number(v) >>> 0) };
      case 15: return { wire: 5, bytes: fixed(4, "writeInt32LE", Number(v) | 0) };
      case 6: case 16: return { wire: 1, bytes: fixed(8, "writeBigUInt64LE", BigInt.asUintN(64, BigInt(v))) };
      case 17: case 18: { const n = BigInt(v); return { wire: 0, bytes: varint(n < 0n ? -n * 2n - 1n : n * 2n) }; }
      default: return { wire: 0, bytes: varint(BigInt(v)) };  // int32, int64, uint32, uint64
    }
  }
  // proto3 leaves a plain field out when it holds its default.
  const isDefault = (d, v) => (d.type === 14 ? enumNumber(d.typeName, v) === 0 : d.type === 9 ? v === "" : d.type === 12 ? !v.length
    : d.type === 8 ? !v : d.type === 11 ? false : Number(v) === 0);

  // encode(name, object): the message's bytes. A key the message doesn't have is skipped
  // (an older build), so one script serves every build.
  function encode(name, object) {
    const m = messages.get(name);
    if (!m) throw new Error(`fake-sc: no message ${name}`);
    const parts = [];
    for (const d of m.fields) {
      const v = (object || {})[d.name];
      if (v === undefined || v === null) continue;
      if (d.repeated) {
        const list = [].concat(v).map((x) => value(d, x)).filter(Boolean);
        // Numbers travel packed, one after another in a single value.
        if (list.length && list[0].wire !== 2) parts.push(len(d.no, Buffer.concat(list.map((x) => x.bytes))));
        else for (const x of list) parts.push(key(d.no, 2), x.bytes);
        continue;
      }
      const presence = d.optional || d.type === 11;
      if (!presence && isDefault(d, v)) continue;
      const x = value(d, v);
      if (x) parts.push(key(d.no, x.wire), x.bytes);
    }
    return Buffer.concat(parts);
  }
  // decode(name, buf): what was sent, by name; enough to read a request. A field that
  // wasn't sent is missing.
  function decode(name, buf) {
    const m = messages.get(name);
    if (!m) throw new Error(`fake-sc: no message ${name}`);
    const out = {};
    for (const f of wireFields(buf)) {
      const d = m.byNo.get(f.no);
      if (!d) { out[`#${f.no}`] = f.bytes || f.value; continue; }
      const v = d.type === 11 ? decode(d.typeName, f.bytes) : d.type === 9 ? f.bytes.toString("utf8") : d.type === 8 ? f.value !== 0n
        : f.wire === 0 ? Number(BigInt.asIntN(64, f.value)) : f.bytes;
      if (d.repeated) (out[d.name] = out[d.name] || []).push(v); else out[d.name] = v;
    }
    return out;
  }
  const has = (where) => { const [m, f] = String(where).split("."); return messages.has(m) && (f === undefined || messages.get(m).byName.has(f)); };
  return { methods, has, encode, decode, enumNumber };
}

// exe(files, { seed, version }): a fake StarCitizen.exe, 5 MiB of noise with the two files
// in it: the first early, among things that only look like one, the second across the
// 4 MiB line a reader takes the file in.
function exe(files, { seed = 1, version = "9.9.203.1" } = {}) {
  const line = 4 << 20;
  return fake.exe({
    size: line + (1 << 20) + 4096 * (1 + (seed % 7)),  // another seed, another size: another build
    seed,
    version,
    put: [
      [20000, fake.decoys.bare("types.proto")],
      [30000, fake.decoys.empty("api.proto")],
      [70000, files[0]],
      [200000, fake.decoys.imported("types.proto")],
      [line - Math.min(180, files[1].length >> 1), files[1]],
    ],
  });
}

// ---------------------------------------------------------------------------------------
// The world, and the frame that says how it stands.

function newWorld() {
  return {
    where: "menu",             // menu, loading, foot or seat
    role: "pilot",             // in a seat: pilot, gunner or crew
    ship: "MISC_Prospector",   // the ship's class; text from the game, so a test can make it hostile
    landed: true, gear: "deployed", vtol: "retracted",
    lights: false, lightAmp: false,
    power: { powerplants: false, engines: false, weapons: false, coolers: false, shield_generators: false },
    coupled: true, esp: true, gSafe: true, limiter: true,
    speed: 0, alt: 3.6, heading: 90, h2: 0.8, boost: 1, boosting: false, g: 1,
    warn: {},                  // pwr, wpn, ... -> a word of AnnunciatorState; the rest are nominal
    shields: 1, faces: [1, 1, 1, 1], hull: 1, masterMode: "scm",
    quantum: { state: "idle", spool: 0, cal: 0, eta: null },
    doors: null,               // { open: "closed", lock: "locked" } on a build that says
    decoys: 20, noise: 10, guns: [true, true],
    hp: 100, o2: 1, food: 80, drink: 70,
    fps: 61.4, ping: 38,
    drop: [],                  // parts left out of every frame: a part that stops arriving
    events: [],                // sent with the next frame only
    gearMs: 400,               // how long the gear takes
  };
}

const NO_READING = 3.4028234663852886e38; // what the game sends for "out of range"
function frameOf(w, sequence) {
  const f = {
    header: { sequence, game_time_unix_ms: Date.now() },
    game: { state: w.where === "menu" ? "front_end" : w.where === "loading" ? "loading" : "in_game", debug: { fps: w.fps, network: { ping_ms: w.ping } } },
  };
  // Nothing about the player before the character has spawned.
  if (w.where !== "foot" && w.where !== "seat") return f;
  const seated = w.where === "seat";
  f.actor = {
    vitals: { health: { current: w.hp, max: 100 }, oxygen: { current: w.o2, max: 1 }, hunger: { current: w.food, max: 100 }, thirst: { current: w.drink, max: 100 },
      body_temperature: { current: 36.5, max: 100 }, heart_rate: 61.2 },
    state: { locomotion: seated ? "seated" : "on_foot", crew_role: seated ? w.role : 0, seat_name: seated ? `Seat_Pilot_${PRIVATE.ids[1]}` : "",
      uec_balance: PRIVATE.wallet, player_name: PRIVATE.player, operator_mode: seated ? (w.quantum.state === "idle" || w.quantum.state === "off" ? "flight" : "quantum_navigation") : "inactive",
      location: PRIVATE.place, contract: PRIVATE.contract, crime_stat: 2, shard: PRIVATE.shard },
  };
  if (seated) {
    const toggle = (enabled, active = enabled) => ({ enabled, active });
    f.vehicle = { state: {
      name: `${w.ship}_${PRIVATE.ids[0]}`, class_name: w.ship, type: "spaceship", lights_enabled: w.lights, made_up_paint: "made up",
      annunciators: Object.fromEntries(WARNINGS.map((name) => [name, w.warn[name] || "nominal"])),
      flight: {
        state: { is_landed: w.landed, gear: w.gear, vtol: w.vtol, made_up_docked: false },
        settings: { ifcs_coupled: toggle(w.coupled), ifcs_esp: toggle(w.esp, false), ifcs_g_safe: toggle(w.gSafe, w.gSafe && !w.boosting), ifcs_speed_limiter: toggle(w.limiter),
          flight_light_amplification: w.lightAmp, made_up_assist: toggle(true) },
        instruments: { speed: w.speed, hydrogen_fuel: w.h2, g_meter: { current: w.g, max: 2.5 }, boost: { engaged: w.boosting, output: w.boosting ? 1 : 0, reserves: w.boost, critical: false },
          altitude: NO_READING, radar_altitude: w.alt === null ? NO_READING : w.alt, heading: w.heading, quantum_fuel: 0 },
      },
      power: { ...w.power },
      ...(w.doors ? { doors: { open_state: w.doors.open, lock_state: w.doors.lock } } : {}),
      shields: { level: w.shields, faces: w.faces }, health: w.hull, master_mode: { mode: w.masterMode },
      quantum_travel: { state: w.quantum.state, spool_ratio: w.quantum.spool, calibration_ratio: w.quantum.cal, eta_seconds: w.quantum.eta, destination: PRIVATE.place },
    } };
    f.weapons = {
      weapons: w.guns.map((ready, i) => ({ name: `MadeUp_Cannon_S${i + 3}_${PRIVATE.ids[2 + (i % 2)]}`, is_powered: w.power.weapons, ready_to_fire: ready && w.power.weapons })),
      countermeasures: [{ type: "decoy", amount: w.decoys }, { type: "noise", amount: w.noise }],
    };
    if (w.role === "gunner") f.turret = { light_amplification: w.lightAmp, made_up_mount: `Turret_${PRIVATE.ids[3]}` };
    if (w.events.length) f.events = { made_up_events: w.events.splice(0) };
  }
  for (const part of w.drop) delete f[part];
  return f;
}

// What a test, or the loop, can make happen. Each takes the world and `after(ms, fn)`.
const SCENES = {
  menus: (w) => { w.where = "menu"; },
  loading: (w) => { w.where = "loading"; },
  onFoot: (w) => { w.where = "foot"; },
  // The pilot's seat of a cold ship on its gear.
  seated: (w) => {
    Object.assign(w, { where: "seat", role: "pilot", landed: true, gear: "deployed", speed: 0, alt: 3.6 });
    for (const k of Object.keys(w.power)) w.power[k] = false;
  },
  gunner: (w) => { Object.assign(w, { where: "seat", role: "gunner" }); },
  // The ship tests its warning lights for a moment on every power-up.
  powerUp: (w, after) => {
    for (const k of Object.keys(w.power)) w.power[k] = true;
    for (const name of WARNINGS) w.warn[name] = "major_on";
    after(300, () => { w.warn = {}; });
  },
  powerDown: (w) => { for (const k of Object.keys(w.power)) w.power[k] = false; },
  gearUp: (w, after) => { w.landed = false; w.gear = "retracting"; after(w.gearMs, () => { w.gear = "retracted"; }); },
  gearDown: (w, after) => { w.gear = "deploying"; after(w.gearMs, () => { w.gear = "deployed"; }); },
  flying: (w) => { Object.assign(w, { where: "seat", landed: false, gear: "retracted", speed: 187.4, alt: null, heading: 271, g: 1.6 }); for (const k of Object.keys(w.power)) w.power[k] = true; },
  landed: (w) => { Object.assign(w, { landed: true, gear: "deployed", speed: 0, alt: 3.6, g: 1 }); },
  quantum: (w, after) => {
    Object.assign(w, { masterMode: "navigation", quantum: { state: "aligning", spool: 0.4, cal: 0.25, eta: null } });
    after(600, () => { Object.assign(w, { speed: 2.0e8, quantum: { state: "traveling", spool: 1, cal: 1, eta: 42 } }); });
    after(1800, () => { Object.assign(w, { speed: 210, quantum: { state: "cooldown", spool: 0, cal: 0, eta: null } }); });
    after(2400, () => { Object.assign(w, { masterMode: "scm", quantum: { state: "idle", spool: 0, cal: 0, eta: null } }); });
  },
  shieldsHit: (w, after) => {
    Object.assign(w, { shields: 0.55, faces: [0.1, 0.8, 0.7, 0.6], hull: 0.92 });
    w.warn.hit = "major_flashing"; w.warn.shld = "minor_on";
    w.events.push("made up: hit from the left");
    after(1500, () => { delete w.warn.hit; delete w.warn.shld; });
  },
  leaveSeat: (w) => { w.where = "foot"; },
};
// One round of the loop the command line plays: [ms from the start, scene].
const DEMO = [[0, "menus"], [3000, "loading"], [5000, "onFoot"], [10000, "seated"], [13000, "powerUp"], [17000, "gearUp"], [19000, "flying"],
  [24000, "shieldsHit"], [29000, "quantum"], [35000, "gearDown"], [37000, "landed"], [40000, "powerDown"], [43000, "leaveSeat"], [48000, "menus"]];

// What an action the game took does to the world, so a lamp can follow a press.
const flip = (name) => (w) => { w.power[name] = !w.power[name]; };
const EFFECTS = {
  v_lights: (w) => { w.lights = !w.lights; },
  v_lights_on: (w) => { w.lights = true; },
  v_lights_off: (w) => { w.lights = false; },
  v_toggle_landing_system: (w, after) => (w.gear === "deployed" || w.gear === "deploying" ? SCENES.gearUp : SCENES.gearDown)(w, after),
  v_vtol_toggle: (w) => { w.vtol = w.vtol === "deployed" ? "retracted" : "deployed"; },
  v_power_toggle: (w) => { const on = !w.power.powerplants; for (const k of Object.keys(w.power)) w.power[k] = on; },
  v_power_toggle_weapons: flip("weapons"),
  v_power_toggle_thrusters: flip("engines"),
  v_power_toggle_shields: flip("shield_generators"),
  v_ifcs_vector_decoupling_toggle: (w) => { w.coupled = !w.coupled; },
  v_ifcs_toggle_esp: (w) => { w.esp = !w.esp; },
  v_ifcs_toggle_gforce_safety: (w) => { w.gSafe = !w.gSafe; },
  v_light_amplification_toggle: (w) => { w.lightAmp = !w.lightAmp; },
};

// ---------------------------------------------------------------------------------------
// The service.

const framed = (body) => { const head = Buffer.alloc(5); head.writeUInt32BE(body.length, 1); return Buffer.concat([head, body]); };
const GRPC = { ":status": 200, "content-type": "application/grpc" };

// create({ generation, seed, files, listed, hz, port, rateLimitMs, log }) -> the game.
//   files      definitions to speak instead of made-up ones (fromFixtures().files)
//   listed     the actions it lists, [{ action_name, category, holdable }]; SpoolUp's own
//              table of names by default
//   port       0 picks a free one at the first start(); later starts keep it
function create({ generation = "C", seed = 1, files = null, listed = null, hz = 20, port = 0, rateLimitMs = 200, log = () => {} } = {}) {
  const table = JSON.parse(fs.readFileSync(TABLE, "utf8")).actions;
  const game = {
    port, hz, generation, seed, rateLimitMs,
    world: newWorld(),
    defs: null, codec: null,
    listed: listed || Object.entries(table).map(([name, a]) => ({ action_name: name, category: a.map, holdable: a.hold === true })),
    answers: new Map(),   // action name -> how, or (name, holdMs) => how: see answerWith()
    answer: null,         // (name, holdMs) => how, asked when `answers` has nothing
    listAnswer: null,     // how ListTriggerableActions is answered instead of with the list
    listDelayMs: 0,
    health: true,         // answers grpc.health.v1.Health/Check, as the game does
    split: true,          // every third frame goes out in two pieces
    paused: false,        // no frames: the game hangs, or loads
    // Frames before the character has spawned. No build has been seen to send any; one
    // that numbers its frames and tells the game's own state could.
    menuFrames: false,
    requests: [],         // every request: { call, at, name?, holdMs?, body }
    complaints: [],       // what a real gRPC server would have refused, and pings
    connections: 0, frames: 0, lists: 0,
    running: false,
  };
  let server = null;
  let ticker = null;
  let sequence = 0;
  const sessions = new Set();
  const streams = new Set();
  const timers = new Set();
  const lastTook = new Map(); // action -> when the game last took it, for the rate limit

  const after = (ms, fn) => {
    const t = setTimeout(() => { timers.delete(t); fn(); }, ms);
    timers.add(t);
  };
  function use(given) {
    game.defs = given;
    game.codec = codec(given.files);
    game.generation = given.generation;
  }
  use(files ? { files, generation, seed: 0 } : defs({ generation, seed }));

  // ---- frames ----
  // One stream's writes go out in order, also when a frame is cut in two.
  const write = (s, bytes, cut) => {
    s.line = s.line.then(() => new Promise((resolve) => {
      if (s.destroyed || s.closed) { resolve(); return; }
      // Like the game's gRPC library, the answer's headers go out with the first frame:
      // in the menus a client hears nothing at all.
      if (!s.headersSent) s.respond(GRPC, { waitForTrailers: true });
      if (!cut) { s.write(bytes); resolve(); return; }
      s.write(bytes.subarray(0, cut));
      setImmediate(() => { if (!s.destroyed && !s.closed) s.write(bytes.subarray(cut)); resolve(); });
    }));
  };
  function send(body) {
    game.frames++;
    const bytes = framed(body);
    const cut = game.split && game.frames % 3 === 0 ? 1 + (game.frames % (bytes.length - 1)) : 0;
    for (const s of streams) write(s, bytes, cut);
  }
  function tick() {
    if (game.paused) return;
    const spawned = game.world.where === "foot" || game.world.where === "seat";
    if (!spawned && !game.menuFrames) return;
    const body = game.codec.encode(game.codec.methods.TelemetryStream.output, frameOf(game.world, ++sequence));
    // A build with neither a frame header nor the game's own state has nothing to say there.
    if (body.length) send(body);
  }

  // ---- answers ----
  const trailersOnly = (stream, status) => { if (!stream.destroyed) stream.respond({ ...GRPC, "grpc-status": String(status) }, { endStream: true }); };
  const reply = (stream, body, status = 0) => {
    if (stream.destroyed || stream.closed) return;
    stream.respond(GRPC, { waitForTrailers: true });
    stream.on("wantTrailers", () => stream.sendTrailers({ "grpc-status": String(status) }));
    stream.end(framed(body));
  };
  // How one request is answered. `how`:
  //   { status: "OK" }            a status by name (also "FAILED", "MAP_INACTIVE", ...,
  //                               "UNSPECIFIED"); { noEffect: true } keeps the world as it is
  //   { number: 99 }              a status number the definitions don't name
  //   { raw: Buffer }             the answer's bytes as given (empty, or garbage)
  //   { message: "text" }         with any of the above: the game's own words
  //   { delayMs: 2500 }           with any of the above: late
  //   { hang: true }              no answer at all
  //   { refuse: true }            the request is refused unread (REFUSED_STREAM)
  //   { reset: 2 }                the call is reset with that HTTP/2 error code after the
  //                               request arrived; { headers: true } sends the answer's
  //                               headers first, so the reset lands in the middle
  //   { grpc: 12 }                a gRPC status and no message
  //   { goaway: true }            the game says it read nothing from this request on, as
  //                               a server does that shuts down, and then hangs up
  //   { hangUp: true }            the connection closes once the request is in
  function answerWith(stream, how, makeBody) {
    if (how.hang) return;
    if (how.refuse) { stream.close(http2.constants.NGHTTP2_REFUSED_STREAM); return; }
    if (how.hangUp) { stream.session.destroy(); return; }
    if (how.goaway) {
      const session = stream.session;
      session.goaway(0, Math.max(0, stream.id - 2));
      stream.close(http2.constants.NGHTTP2_REFUSED_STREAM);
      after(150, () => session.destroy());
      return;
    }
    if (how.reset !== undefined) {
      if (how.headers) stream.respond(GRPC);
      stream.close(how.reset);
      return;
    }
    if (how.grpc !== undefined) { trailersOnly(stream, how.grpc); return; }
    const go = () => reply(stream, how.raw || makeBody());
    if (how.delayMs) after(how.delayMs, go); else go();
  }
  // What the game itself would say, as far as anyone has seen it answer.
  function ownAnswer(name, holdMs) {
    const w = game.world;
    const listed = game.listed.find((a) => a.action_name === name);
    if (!listed) return { status: "UNKNOWN_ACTION" };
    if (holdMs !== undefined && !listed.holdable) return { status: "HOLD_NOT_ALLOWED" };
    if (lastTook.has(name) && Date.now() - lastTook.get(name) < game.rateLimitMs) return { status: "RATE_LIMITED" };
    // An action's map must be the active one: the ship's in a seat, the player's on foot.
    const onFootMap = /^player/.test(listed.category);
    if (w.where !== "seat" && w.where !== "foot") return { status: "MAP_INACTIVE" };
    if ((w.where === "seat") === onFootMap) return { status: "MAP_INACTIVE" };
    // The door and port actions failed on every ship they were tried on.
    if (table[name] && table[name].why === "failed") return { status: "FAILED" };
    return { status: "OK" };
  }
  function trigger(stream, req, body) {
    const c = game.codec;
    const call = c.methods.TriggerGameAction;
    let ask;
    try { ask = c.decode(call.input, body); } catch { game.complaints.push("a TriggerGameAction request that can't be read"); trailersOnly(stream, 13); return; }
    req.name = ask.action_name; req.holdMs = ask.hold_ms;
    log(`action ${req.name}${req.holdMs === undefined ? "" : ` held ${req.holdMs} ms`}`);
    const said = game.answers.has(req.name) ? game.answers.get(req.name) : game.answer;
    const how = (typeof said === "function" ? said(req.name, req.holdMs) : said) || ownAnswer(req.name, req.holdMs);
    req.how = how;
    const took = how.status === "OK" && !how.hang && !how.refuse && !how.hangUp && !how.goaway && how.reset === undefined && how.grpc === undefined && !how.raw;
    if (took) {
      lastTook.set(req.name, Date.now());
      if (!how.noEffect && EFFECTS[req.name]) EFFECTS[req.name](game.world, after);
    }
    answerWith(stream, how, () => c.encode(call.output, { status: how.number !== undefined ? how.number : String(how.status || "UNSPECIFIED"), message: how.message || "" }));
  }
  function list(stream) {
    const c = game.codec;
    const how = game.listAnswer || {};
    const spawned = game.world.where === "foot" || game.world.where === "seat";
    // The list is empty until the character has loaded into the world.
    const body = () => { game.lists++; return c.encode(c.methods.ListTriggerableActions.output, { actions: spawned ? game.listed : [] }); };
    answerWith(stream, { ...how, delayMs: how.delayMs || game.listDelayMs }, body);
  }

  function onStream(stream, headers) {
    stream.on("error", () => {});
    const callPath = String(headers[":path"] || "");
    const req = { call: callPath === HEALTH ? "Health" : callPath.split("/").pop(), path: callPath, at: Date.now() };
    game.requests.push(req);
    // What gRPC C++ wants of a request, noted so a test can say what was missing.
    if (headers[":method"] !== "POST") game.complaints.push(`${req.call}: not a POST`);
    if (headers["content-type"] !== "application/grpc") game.complaints.push(`${req.call}: content-type ${headers["content-type"]}`);
    if (headers.te !== "trailers") game.complaints.push(`${req.call}: no "te: trailers"`);
    if (headers[":authority"] !== `127.0.0.1:${game.port}`) game.complaints.push(`${req.call}: asked for ${headers[":authority"]}`);
    const chunks = [];
    stream.on("data", (chunk) => chunks.push(chunk));
    stream.on("end", () => {
      const all = Buffer.concat(chunks);
      // Every call takes one message, with its five-byte prefix, and then the end.
      if (all.length < 5 || all[0] !== 0 || all.readUInt32BE(1) !== all.length - 5) {
        game.complaints.push(`${req.call}: not one whole message`);
        trailersOnly(stream, 13);
        return;
      }
      req.body = all.subarray(5);
      const methods = game.codec.methods;
      if (callPath === HEALTH && game.health) { reply(stream, Buffer.from([0x08, 0x01])); return; }
      if (callPath === methods.TelemetryStream.path) {
        if (req.body.length) game.complaints.push("TelemetryStream: a request that isn't empty");
        stream.line = Promise.resolve();
        stream.endStatus = 0;
        stream.on("wantTrailers", () => stream.sendTrailers({ "grpc-status": String(stream.endStatus) }));
        streams.add(stream);
        stream.on("close", () => streams.delete(stream));
        log("a client reads the stream");
        return;
      }
      if (methods.ListTriggerableActions && callPath === methods.ListTriggerableActions.path) { list(stream); return; }
      if (methods.TriggerGameAction && callPath === methods.TriggerGameAction.path) { trigger(stream, req, req.body); return; }
      trailersOnly(stream, 12); // no such call in this build
    });
  }

  // ---- its life ----
  game.start = () => new Promise((resolve, reject) => {
    if (server) { resolve(game.port); return; }
    server = http2.createServer();
    server.on("session", (s) => {
      game.connections++;
      sessions.add(s);
      s.on("close", () => sessions.delete(s));
      s.on("error", () => {});
      // A gRPC server closes a connection that pings into a silent stream.
      s.on("ping", () => game.complaints.push("a PING"));
    });
    server.on("stream", onStream);
    server.once("error", (err) => { server = null; reject(err); });
    server.listen(game.port, "127.0.0.1", () => {
      game.port = server.address().port;
      game.running = true;
      ticker = setInterval(tick, Math.round(1000 / game.hz));
      resolve(game.port);
    });
  });
  // The game quits: every connection drops at once.
  game.stop = () => new Promise((resolve) => {
    clearInterval(ticker); ticker = null;
    for (const t of timers) clearTimeout(t);
    timers.clear();
    lastTook.clear();
    game.running = false;
    for (const s of sessions) s.destroy();
    streams.clear();
    if (!server) { resolve(); return; }
    const closing = server;
    server = null;
    closing.close(() => resolve());
  });
  // The connections drop while the game keeps listening.
  game.hangUp = () => { for (const s of sessions) s.destroy(); };
  // The game ends the stream itself, with a gRPC status, and keeps the connection.
  game.endStreams = (status = 0) => {
    for (const s of [...streams]) {
      streams.delete(s);
      s.line.then(() => {
        if (s.destroyed || s.closed) return;
        s.endStatus = status;
        if (!s.headersSent) s.respond(GRPC, { waitForTrailers: true });
        s.end();
      });
    }
  };
  // A patch: other definitions, as a new exe would hold them. Stop the game first.
  game.patch = (given) => { use(given.files ? given : defs({ generation: given.generation || game.generation, seed: given.seed })); };

  game.scene = (name) => {
    if (!SCENES[name]) throw new Error(`fake-sc: no scene ${name}`);
    log(`scene ${name}`);
    SCENES[name](game.world, after);
  };
  // play([[ms, scene or (world) => {}], ...]): scenes at their times from now.
  game.play = (script) => { for (const [ms, what] of script) after(ms, () => (typeof what === "function" ? what(game.world) : game.scene(what))); };
  // One frame now, written by field name, or bytes as they are.
  game.push = (frame) => send(Buffer.isBuffer(frame) ? frame : game.codec.encode(game.codec.methods.TelemetryStream.output, frame));
  game.exe = (opts = {}) => exe(game.defs.files, { seed: game.defs.seed || 1, ...opts });
  game.writeExe = (file, opts) => { fs.writeFileSync(file, game.exe(opts)); return file; };
  game.count = (call) => game.requests.filter((r) => r.call === call).length;
  Object.defineProperty(game, "calls", { get: () => game.requests.filter((r) => r.call === "TriggerGameAction") });
  Object.defineProperty(game, "streams", { get: () => streams.size });
  return game;
}

module.exports = { create, defs, codec, exe, fromFixtures, frameOf, newWorld, SCENES, DEMO, EFFECTS, PRIVATE };

// ---------------------------------------------------------------------------------------
// From the command line: a game to look at a deck against.

if (require.main === module) {
  if (process.argv.includes("--help") || process.argv.includes("-h")) {
    console.log("node tools/fake-sc.js [--port 29420] [--build A|B|C] [--hz 15] [--seed 1]\n\n"
      + "A made-up Star Citizen for looking at a deck with no game: it plays a loop of scenes\n"
      + "and prints what it is asked. It prints the dry-run command that points SpoolUp at it.");
    process.exit(0);
  }
  const arg = (name, fallback) => { const i = process.argv.indexOf(name); return i > -1 ? process.argv[i + 1] : fallback; };
  const game = create({
    generation: String(arg("--build", "C")).toUpperCase(), seed: Number(arg("--seed", 1)) || 1, hz: Number(arg("--hz", 15)) || 15,
    port: Number(arg("--port", 29420)), log: (text) => console.log(`${new Date().toTimeString().slice(0, 8)}  ${text}`),
  });
  // Not named StarCitizen.exe: the server won't take the game's own exe with these flags.
  const file = path.join(fs.mkdtempSync(path.join(os.tmpdir(), "spoolup-fake-sc-")), "FakeCitizen.exe");
  game.start().then(() => {
    game.writeExe(file);
    console.log(`A made-up Star Citizen (build shape ${game.generation}) listens on 127.0.0.1:${game.port}.`);
    console.log("Point a dry run of SpoolUp at it:");
    console.log(`  node server.js --dry-run --port 8790 --game-link-port ${game.port} --game-exe "${file}"\n`);
    const round = () => { game.play(DEMO); setTimeout(round, DEMO[DEMO.length - 1][0] + 4000); };
    round();
  }, (err) => {
    console.error(err.code === "EADDRINUSE" ? `Port ${game.port} is taken. Try --port with another number.` : err.message);
    process.exit(1);
  });
  for (const signal of ["SIGINT", "SIGTERM"]) process.on(signal, () => { fs.rmSync(path.dirname(file), { recursive: true, force: true }); process.exit(0); });
}
