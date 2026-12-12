// Tests for gamestate.js: lamps and readouts from scripted frames, with a made-up clock.
// The frames are written by hand in the shape scschema.js decodes to, so this file holds
// none of the game's definitions:
//   node --test tools/test-gamestate.js
// With SPOOLUP_SC_FIXTURES=<folder> set, one more test decodes real recorded frames from
// that folder (docs/research/gamelink/protocol.md, section 12). Those stay out of the
// repository.
"use strict";
const assert = require("assert");
const fs = require("fs");
const path = require("path");
const { test } = require("node:test");
const gs = require("../gamestate");
const FIX = process.env.SPOOLUP_SC_FIXTURES ? path.resolve(process.env.SPOOLUP_SC_FIXTURES) : "";

// Made-up frames in the decoded shape.
const veh = (o = {}) => ({ vehicle: { state: {
  name: "ANVL_C8_Pisces_100000000001", class_name: "ANVL_C8_Pisces", manufacturer: "", type: "spaceship", lights_enabled: o.lights || false,
  ...(o.doors ? { doors: o.doors } : {}),
  annunciators: { pwr: "nominal", wpn: "off", thr: o.thr || "off", shld: o.shld || "off", cool: "off", qdrv: "nominal", radr: "nominal", prox: "nominal", hit: "nominal", misl: "nominal" },
  flight: {
    state: { is_landed: o.landed ?? true, ...(o.gear === null ? {} : { gear: o.gear || "deployed" }), ...(o.vtol ? { vtol: o.vtol } : {}) },
    settings: { ifcs_coupled: { enabled: o.coupled ?? true, active: true }, ifcs_esp: { enabled: true, active: false }, ifcs_g_safe: { enabled: o.gsafe ?? true, active: false },
      ifcs_speed_limiter: { enabled: true, active: true }, flight_light_amplification: false },
    instruments: { speed: o.speed ?? 0, hydrogen_fuel: o.h2 ?? 0.5, g_meter: { current: 1.0003, max: 2.26 }, boost: { engaged: false, output: 0, reserves: 1, critical: false }, altitude: 3.4028234663852886e38,
      radar_altitude: o.alt ?? 3.61, vertical_speed_indicator: 0, atmospheric_density: 1.2, heading: o.hdg ?? 360, quantum_fuel: 0 },
  },
  ...(o.power === null ? {} : { power: { powerplants: true, engines: false, weapons: true, coolers: true, life_support: true, gravity_generators: false, sensors: true, shield_generators: false, shield_emitters: false, ...(o.power || {}) } }),
} } });
const act = (o = {}) => ({ actor: { vitals: { health: { current: 100, max: 100 }, oxygen: { current: 1, max: 1 }, hunger: { current: 73.05, max: 100 }, thirst: { current: 50.4, max: 100 }, body_temperature: { current: 36.5, max: 100 }, heart_rate: 59.36, gravity: 1, pressure: 1, intoxication_level: 0 },
  state: { locomotion: o.loc || "seated", crew_role: o.role || "pilot", seat_name: "Seat_Pilot_100000000002", uec_balance: 987654321, player_name: "ExamplePilot" } } });
const wep = (o = {}) => ({ weapons: { settings: {}, preset_index: 0, preset_name: "", weapons: [{ name: "ESPR_BallisticCannon_S4_100000000003", is_powered: true, ready_to_fire: o.ready ?? true, contained_in_preset: true }],
  countermeasures: [{ type: "decoy", amount: o.decoy ?? 12 }, { type: "noise", amount: 5 }] } });
function rig(schema) {
  let t = 1000000;
  const st = gs.create({ schema, now: () => t });
  const lampLog = []; const valueLog = [];
  st.onLamps((c) => lampLog.push({ t, ...c }));
  st.onValues((c) => valueLog.push({ t, ...c }));
  return { st, lampLog, valueLog, at: () => t, go: (ms) => { t += ms; }, feed(f, n = 1, step = 60) { for (let i = 0; i < n; i++) { t += step; st.frame(typeof f === "function" ? f(i) : f); } } };
}
const seated = (o) => ({ ...veh(o), ...act(), ...wep() });

test("three frames settle a lamp; nothing is listed before that; one odd frame changes nothing", () => {
  const r = rig();
  r.feed(seated(), 2);
  assert.deepEqual(r.st.lamps(), {});
  assert.equal(r.lampLog.length, 0);
  r.feed(seated(), 1);
  assert.deepEqual(r.st.lamps(), { gear: true, vtol: null, power: true, "weapons-power": true, "thruster-power": false, "shield-power": false });
  assert.equal(r.lampLog.length, 1);
  r.feed(seated({ gear: "retracted" }), 1);          // a single frame
  r.feed(seated(), 5);
  assert.equal(r.st.lamps().gear, true);
  assert.equal(r.lampLog.length, 1, "no change was reported");
  r.feed(seated({ gear: "retracting" }), 2);
  assert.equal(r.st.lamps().gear, true);
  r.feed(seated({ gear: "retracting" }), 1);
  assert.equal(r.st.lamps().gear, false);
  assert.deepEqual(r.lampLog[1], { t: r.at(), gear: false });
  r.feed(seated({ gear: "deploying" }), 3);
  assert.equal(r.st.lamps().gear, true, "deploying counts as down");
});

test("gear missing while the vehicle arrives is null; unspecified is no value; the power part missing is null", () => {
  const r = rig();
  r.feed(seated({ gear: null, vtol: "unspecified", power: null }), 4);
  assert.deepEqual(r.st.lamps(), { gear: null, vtol: null, power: null, "weapons-power": null, "thruster-power": null, "shield-power": null });
  r.feed(seated({ gear: null, power: { engines: true } }), 3);
  assert.equal(r.st.lamps()["thruster-power"], true);
  assert.equal(r.st.lamps()["shield-power"], false, "a flag missing inside the power part is off");
});

test("a part missing for 3 s turns its lamps to null and its values go; the actor's stay", () => {
  const r = rig();
  r.feed(seated(), 5);
  assert.equal(r.st.lamps().gear, true);
  assert.equal(r.st.values().speed, 0);
  r.feed(act({ loc: "on_foot", role: "unspecified" }), 40, 70);     // 2.8 s on foot
  assert.equal(r.st.lamps().gear, true, "not stale yet");
  r.feed(act({ loc: "on_foot", role: "unspecified" }), 5, 70);
  assert.deepEqual(r.st.lamps(), { gear: null, vtol: null, power: null, "weapons-power": null, "thruster-power": null, "shield-power": null });
  const v = r.st.values();
  assert.equal(v.speed, undefined); assert.equal(v["cm.decoy"], undefined); assert.equal(v.seat, "foot"); assert.equal(v["me.hp"], 100);
  // The same through tick() alone when frames stop altogether.
  const q = rig();
  q.feed(seated(), 5);
  q.go(2900); q.st.tick();
  assert.equal(q.st.lamps().gear, true);
  q.go(200); q.st.tick();
  assert.equal(q.st.lamps().gear, null);
  assert.deepEqual(Object.keys(q.st.values()), []);
  assert.ok(q.valueLog.at(-1).gone.includes("seat"));
  // Back in the seat: three frames and it's known again.
  q.feed(seated(), 3);
  assert.equal(q.st.lamps().gear, true);
});

test("lost(): every lamp leaves and every value goes, at once; the next frames bring them back", () => {
  const r = rig();
  r.feed(seated(), 5);
  r.st.lost();
  assert.deepEqual(r.st.lamps(), {});
  assert.deepEqual(r.st.values(), {});
  assert.deepEqual(r.lampLog.at(-1), { t: r.at(), gear: undefined, vtol: undefined, power: undefined, "weapons-power": undefined, "thruster-power": undefined, "shield-power": undefined });
  assert.ok(r.valueLog.at(-1).gone.includes("speed") && r.valueLog.at(-1).gone.includes("seat"));
  r.feed(seated(), 3);
  assert.equal(r.st.lamps().gear, true);
});

test("a prove lamp stays off the list until both values were seen, each settled, and proof outlives lost()", () => {
  const r = rig();
  r.feed(seated({ lights: false }), 10);
  assert.ok(!("lights" in r.st.lamps()));
  r.feed(seated({ lights: true }), 2);     // not settled: no proof
  r.feed(seated({ lights: false }), 5);
  assert.ok(!("lights" in r.st.lamps()));
  r.feed(seated({ lights: true }), 3);
  assert.equal(r.st.lamps().lights, true);
  assert.deepEqual(r.lampLog.at(-1), { t: r.at(), lights: true });
  r.st.lost();
  r.feed(seated({ lights: false }), 3);
  assert.equal(r.st.lamps().lights, false);
  // Decoupled is the setting turned around; doors never arrive, so they never list.
  assert.ok(!("decoupled" in r.st.lamps()));
  r.feed(seated({ coupled: false }), 3);
  assert.equal(r.st.lamps().decoupled, true);
  r.feed(seated({ coupled: true }), 3);
  assert.equal(r.st.lamps().decoupled, false);
  assert.ok(!("doors" in r.st.lamps()) && !("door-lock" in r.st.lamps()));
  r.feed(seated({ doors: { open_state: "unspecified", lock_state: "locked" } }), 3);
  r.feed(seated({ doors: { open_state: "opened", lock_state: "unlocked" } }), 3);
  assert.ok(!("doors" in r.st.lamps()), "unspecified never counts as a value");
  assert.equal(r.st.lamps()["door-lock"], false);
  r.feed(seated({ doors: { open_state: "closed", lock_state: "unlocked" } }), 3);
  assert.equal(r.st.lamps().doors, false);
});

test("light amplification reads the turret while a turret part arrives, else the pilot's setting", () => {
  const r = rig();
  const f = (turret, pilot) => { const x = seated(); x.vehicle.state.flight.settings.flight_light_amplification = pilot; if (turret !== undefined) x.turret = { light_amplification: turret }; return x; };
  r.feed(f(undefined, false), 3); r.feed(f(undefined, true), 3);
  assert.equal(r.st.lamps()["light-amp"], true);
  r.feed(f(true, true), 3); r.feed(f(false, true), 3);
  assert.equal(r.st.lamps()["light-amp"], false, "the turret's flag wins while it arrives");
  r.feed(f(undefined, true), 60, 60);  // the turret part stops; after 3 s the pilot's setting again
  assert.equal(r.st.lamps()["light-amp"], true);
});

test("light amplification: each of its two fields proves itself, so a build that fills only the turret's doesn't answer for the pilot", () => {
  const r = rig();
  const f = (turret, pilot) => { const x = seated(); x.vehicle.state.flight.settings.flight_light_amplification = pilot; if (turret !== undefined) x.turret = { light_amplification: turret }; return x; };
  r.feed(f(undefined, false), 6);      // the pilot's flag, never filled on this build
  assert.ok(!("light-amp" in r.st.lamps()));
  r.feed(f(true, false), 3);           // a visit to a turret, light amplification on
  assert.ok(!("light-amp" in r.st.lamps()), "the pilot's off and the turret's on aren't proof of either field");
  r.feed(f(false, false), 3); r.feed(f(true, false), 3);
  assert.equal(r.st.lamps()["light-amp"], true, "the turret's flag has shown both values");
  r.feed(f(undefined, false), 60, 60); // back in the pilot's seat
  assert.ok(!("light-amp" in r.st.lamps()), "the pilot's flag has never shown on");
  r.feed(f(undefined, true), 3);
  assert.equal(r.st.lamps()["light-amp"], true, "and now it has");
  r.feed(f(undefined, false), 3);
  assert.equal(r.st.lamps()["light-amp"], false);
  // In the turret again with the same value as the pilot's: still the turret's proof.
  r.feed(f(false, false), 3);
  assert.equal(r.st.lamps()["light-amp"], false);
});

test("light amplification: a field that hasn't proven itself isn't shown while the other one settles", () => {
  const r = rig();
  const f = (turret, pilot) => { const x = seated(); x.vehicle.state.flight.settings.flight_light_amplification = pilot; if (turret !== undefined) x.turret = { light_amplification: turret }; return x; };
  r.feed(f(false, false), 3); r.feed(f(true, false), 3); // the turret's flag shows both values
  r.feed(f(undefined, false), 60, 60);                   // the pilot's seat: its flag is never filled
  assert.ok(!("light-amp" in r.st.lamps()));
  // Into the turret with light amplification on. Until the turret's flag has settled, the
  // lamp still holds the pilot's "off", which no one has proven: it isn't the game's word.
  const seen = [];
  for (let i = 0; i < 4; i++) { r.feed(f(true, false), 1); seen.push(r.st.lamps()["light-amp"]); }
  assert.deepEqual(seen, [undefined, undefined, true, true]);
  assert.ok(!r.lampLog.some((c) => JSON.stringify(c).includes('"light-amp":false') && c.t > r.at() - 300), "no \"off\" was told on the way");
  // The other way round: the turret's proven reading stays for the frames the pilot's takes
  // to settle, then the lamp goes back to the press record.
  seen.length = 0;
  r.go(3600);
  for (let i = 0; i < 4; i++) { r.feed(f(undefined, false), 1); seen.push(r.st.lamps()["light-amp"]); }
  assert.deepEqual(seen.slice(2), [undefined, undefined]);
});

test("the PC's clock set back an hour: a part that stops arriving still goes after 3 s", () => {
  const r = rig();
  r.feed(seated(), 5);
  assert.equal(r.st.lamps().gear, true);
  assert.equal(r.st.values().speed, 0);
  r.go(-3600000);
  // On foot: the actor arrives, the vehicle doesn't.
  r.feed(act({ loc: "standing", role: "none" }), 55, 60);
  assert.equal(r.st.lamps().gear, null, "the gear lamp isn't left lit for the hour");
  assert.equal(r.st.values().speed, undefined);
  // A warning light still settles after half a second with the clock back.
  r.feed(seated(), 5);
  r.feed(seated({ thr: "major_on" }), 2, 60);
  r.go(-3600000);
  r.feed(seated({ thr: "major_on" }), 12, 60);
  assert.equal(r.st.values()["warn.thr"], "major");
});

test("warning lights need half a second; a lamp test of 0.3 s changes nothing", () => {
  const r = rig();
  r.feed(seated(), 12);                              // 0.72 s
  assert.equal(r.st.values()["warn.shld"], "off");
  r.feed(seated({ shld: "major_on", thr: "minor_on" }), 5);   // 0.3 s
  r.feed(seated(), 10);
  assert.equal(r.st.values()["warn.shld"], "off");
  assert.ok(!r.valueLog.some((c) => c.set["warn.shld"] === "major" || c.set["warn.thr"] === "minor"));
  r.feed(seated({ shld: "major_on" }), 8);
  assert.equal(r.st.values()["warn.shld"], "off", "0.48 s isn't enough");
  r.feed(seated({ shld: "major_on" }), 2);
  assert.equal(r.st.values()["warn.shld"], "major");
  const all = r.st.values();
  assert.equal(all["warn.pwr"], "ok"); assert.equal(all["warn.wpn"], "off");
});

test("values: rounding, the altitude sentinel, heading 360, counts, at most every 250 ms, seat at once", () => {
  const r = rig();
  r.feed(seated({ speed: 211.6, alt: 3.61, h2: 0.4567 }), 3);
  let v = r.st.values();
  assert.deepEqual({ speed: v.speed, alt: v.alt, h2: v.h2, g: v.g, gmax: v["g.max"], hdg: v.hdg, boost: v.boost, decoy: v["cm.decoy"], noise: v["cm.noise"], guns: v.guns, ship: v.ship, type: v["ship.type"], gear: v.gear, seat: v.seat },
    { speed: 212, alt: 4, h2: 46, g: 1, gmax: 2.3, hdg: 0, boost: 100, decoy: 12, noise: 5, guns: [1, 1], ship: "ANVL_C8_Pisces", type: "spaceship", gear: "deployed", seat: "pilot" });
  assert.deepEqual([v["me.hp"], v["me.food"], v["me.drink"], v["me.o2"], v["me.temp"], v["me.hr"]], [100, 73, 50, 100, 37, 59]);
  assert.ok(!("landed" in v) && !("boosting" in v), "plain bools wait for proof");
  r.feed(seated({ alt: 3.4028234663852886e38, speed: 211.6 }), 6);
  assert.ok(!("alt" in r.st.values()));
  assert.ok(r.valueLog.some((c) => c.gone.includes("alt")));
  // A reading that jitters under its rounding sends nothing.
  r.feed(seated({ alt: 3.4028234663852886e38, speed: 211.6 }), 6);
  const before = r.valueLog.length;
  r.feed((i) => seated({ alt: 3.4028234663852886e38, speed: 211.6 + (i % 2) * 0.3 }), 20);
  assert.equal(r.valueLog.length, before);
  // A value changing every frame goes out at most every 250 ms.
  const start = r.valueLog.length; const t0 = r.at();
  r.feed((i) => seated({ alt: 3.4028234663852886e38, speed: 300 + i * 7 }), 50, 60);
  const sends = r.valueLog.slice(start);
  for (let i = 1; i < sends.length; i++) assert.ok(sends[i].t - sends[i - 1].t >= 250, `${sends[i].t - sends[i - 1].t} ms apart`);
  assert.ok(sends.length >= 10 && sends.length <= (r.at() - t0) / 250 + 1, `${sends.length} sends`);
  // The seat goes out at once, between rounds, and alone.
  r.feed((i) => ({ ...seated({ alt: 3.4028234663852886e38, speed: 900 + i }), ...act({ role: "gunner" }) }), 3, 10);
  assert.deepEqual(r.valueLog.at(-1).set, { seat: "gunner" });
  for (const c of r.valueLog) for (const k of [...Object.keys(c.set), ...c.gone]) assert.ok(k in gs.VALUES, k);
});

test("a key outside VALUES can't be produced, and nothing personal leaves, whatever the frame holds", () => {
  const r = rig();
  const nasty = (i) => {
    const f = { ...seated({ lights: i % 8 < 4, speed: i }), ...act(), turret: { light_amplification: i % 6 < 3 }, game: { state: "in_game", menu_open: false, game_mode: "ExamplePilot", debug: { fps: 59.5, network: { ping_ms: 48 }, shard_id: "shard_example_1", shard_name: "shardname" } },
      header: { sequence: 987654321, game_time_unix_ms: 987654321 }, force_feedback: { gunfire: 987654321 }, events: { events: [{ type: "actor_enter_seat" }] }, secret: "987654321" };
    f.vehicle.state.class_name = "ANVL<script>alert(1)</script>_" + "x".repeat(80);
    f.vehicle.state.quantum_travel = { state: "traveling", spool_ratio: 1, calibration_ratio: 0.5, destination: { id: "d", display_name: "Example Station" }, eta_seconds: 42.5, remaining_distance_m: 1e10 };
    f.vehicle.state.shields = { level: 0.5, faces: [1, 0.25, 0, 0.75, 1, 1, 1, 1] }; f.vehicle.state.health = 0.987654321; f.vehicle.state.master_mode = { mode: "navigation", spooled: false };
    f.actor.state.operator_mode = "quantum_navigation"; f.actor.state.location = { hierarchy: [{ id: "sys", display_name: "Example System" }], armistice_zone: true }; f.actor.state.crime_stat = 5;
    f.actor.state.tracked_contract = { revision: 1, details: { title: "Example contract" } };
    return f;
  };
  r.feed(nasty, 60);
  const v = r.st.values();
  for (const k of Object.keys(v)) assert.ok(k in gs.VALUES, k);
  assert.equal(v.ship, ("ANVLscriptalert1script_" + "x".repeat(40)).slice(0, 40)); assert.equal(v.ship.length, 40);
  assert.deepEqual(v["shield.faces"], [100, 25, 0, 75, 100, 100]);
  assert.deepEqual([v.shield, v.hull, v.mm, v.op, v.qt, v["qt.spool"], v["qt.cal"], v["qt.eta"], v.game, v.fps, v.ping], [50, 99, "nav", "quantum_navigation", "traveling", 100, 50, 43, "in_game", 60, 48]);
  const out = JSON.stringify([r.lampLog, r.valueLog, r.st.values(), r.st.lamps()]);
  for (const bad of ["987654321", "ExamplePilot", "10000000000", "Seat_Pilot", "ESPR_", "Example", "shard", "<", "armistice", "contract"]) assert.ok(!out.includes(bad), bad);
  for (const val of Object.values(v)) assert.ok(typeof val === "string" || typeof val === "boolean" || (typeof val === "number" && Math.round(val * 10) === val * 10) || (Array.isArray(val) && val.length <= 6 && val.every((n) => Number.isInteger(n))), JSON.stringify(val));
  for (const s of Object.values(v).filter((x) => typeof x === "string")) assert.match(s, /^[A-Za-z0-9 _-]{1,40}$/);
});

test("the schema decides what a build can answer for; rubbish frames are dropped, nothing throws", () => {
  const r = rig({ has: () => true });
  r.feed(seated({ lights: true }), 3); r.feed(seated({ lights: false }), 3);
  assert.ok("lights" in r.st.lamps());
  const nohas = rig({ has: (p) => !/^VehicleState\.(lights_enabled|doors)$|^VehiclePowerState\./.test(p) });
  nohas.feed(seated({ lights: true }), 3); nohas.feed(seated({ lights: false }), 3);
  assert.deepEqual(Object.keys(nohas.st.lamps()).sort(), ["gear", "vtol"]);
  const broken = rig({ has: () => { throw new Error("no"); } });
  broken.feed(seated(), 4);
  assert.deepEqual(broken.st.lamps(), {});
  const x = rig();
  for (const junk of [null, undefined, 7, "x", [], {}, { vehicle: 5, actor: "no", weapons: [], turret: null }, { vehicle: { state: 9 } }, { vehicle: { state: { flight: { state: { gear: 3 }, instruments: { speed: "fast", g_meter: 2 } }, power: 1, annunciators: [] } }, weapons: { weapons: [null, 1], countermeasures: [null, { type: 9 }] }, actor: { vitals: { health: "x" }, state: {} } }]) x.feed(junk, 4);
  assert.ok(x.st.dropped() >= 12);
  x.st.tick(); x.st.lost();
  assert.deepEqual(x.st.values(), {});
});

test("the tables: every lamp and readout names its field, and a hull of 0 isn't a reading", () => {
  for (const [group, row] of Object.entries(gs.LAMPS)) {
    assert.ok(Array.isArray(row.parts) && row.parts.length && Array.isArray(row.needs) && row.needs.length && typeof row.read === "function", group);
    assert.ok(row.trust === "yes" || row.trust === "prove", group);
  }
  assert.deepEqual(Object.keys(gs.LAMPS).filter((g) => gs.LAMPS[g].trust === "yes").sort(), ["gear", "power", "shield-power", "thruster-power", "vtol", "weapons-power"]);
  for (const [key, row] of Object.entries(gs.VALUES)) assert.ok(key === "link" ? !row.read : typeof row.read === "function" && row.needs.length, key);
  for (const held of ["wallet", "uec", "name", "player", "location", "place", "crime", "contract", "shard"]) assert.ok(!Object.keys(gs.VALUES).some((k) => k.includes(held)), held);
  const r = rig();
  const hull = (h) => { const f = seated(); f.vehicle.state.health = h; return f; };
  r.feed(hull(0), 3);
  assert.ok(!("hull" in r.st.values()));
  r.feed(hull(0.42), 1);
  assert.equal(r.st.values().hull, 42);
});

// Real frames, only when a fixtures folder is given: a FileDescriptorSet per build under
// descriptors/ and one serialized frame per file under golden/.
test("real frames from SPOOLUP_SC_FIXTURES", { skip: !FIX && "SPOOLUP_SC_FIXTURES isn't set" }, () => {
  const scschema = require("../scschema");
  // A FileDescriptorSet is its files one after another, each as field 1 with a length.
  const filesOf = (set) => {
    const files = [];
    for (let p = 0; p < set.length;) {
      p++;
      let len = 0;
      for (let shift = 0; ; shift += 7) { const b = set[p++]; len |= (b & 0x7f) << shift; if (b < 0x80) break; }
      files.push(set.subarray(p, p + len));
      p += len;
    }
    return files;
  };
  const load = (name) => scschema.parse(filesOf(fs.readFileSync(path.join(FIX, "descriptors", name))));
  const frame = (schema, name) => schema.decode(schema.methods.TelemetryStream.output, fs.readFileSync(path.join(FIX, "golden", name)));
  const A = load("live-4.10.201.48085.fds.binpb");
  let r = rig(A);
  r.feed(frame(A, "frame-seated-live-4.10.bin"), 4);
  assert.deepEqual(r.st.lamps(), { gear: true, vtol: true, power: true, "weapons-power": true, "thruster-power": false, "shield-power": false });
  let v = r.st.values();
  assert.deepEqual([v.seat, v.ship, v["cm.decoy"], v["cm.noise"], v.alt, v.g, v.boost, v.speed], ["pilot", "ORIG_m80", 0, 5, 4, 1, 100, 0]);
  assert.ok(!("shield" in v) && !("hull" in v) && !("mm" in v), "4.10 has no shields, hull or master mode");
  r = rig(A);
  r.feed(frame(A, "frame-on-foot-live-4.10.bin"), 4);
  assert.deepEqual(r.st.lamps(), { gear: null, vtol: null, power: null, "weapons-power": null, "thruster-power": null, "shield-power": null });
  assert.equal(r.st.values().seat, "foot");
  const B = load("ptu-5.0-early-13248297.fds.desc");
  r = rig(B);
  r.feed(frame(B, "frame-seated-prospector-5.0-early.bin"), 4);
  v = r.st.values();
  assert.deepEqual([v.shield, v["shield.faces"], v.hull, v.mm, v["cm.decoy"], v.guns, v.alt], [100, [100], 100, "scm", 48, [2, 2], 4]);
  assert.equal(r.st.lamps()["shield-power"], true);
  const C = load("ptu-5.0.202.35026.fds.desc");
  r = rig(C);
  r.feed(frame(C, "frame-made-up-5.0.202.35026.bin"), 4);
  v = r.st.values();
  assert.deepEqual([v.shield, v["shield.faces"], v.hull, v.op, v.qt, v["qt.eta"], v.game, v.fps, v.ping], [50, [100, 25, 0, 75], undefined, "salvage", "traveling", 43, "in_game", 60, 48]);
  assert.equal(r.st.lamps().gear, null, "unspecified gear");
  const out = JSON.stringify([r.lampLog, r.valueLog, v]);
  for (const bad of ["Example", "100000000001", "c-1", "shard"]) assert.ok(!out.includes(bad), bad);
});
