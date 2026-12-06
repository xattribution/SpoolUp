// What the game link shows on the deck, worked out from the frames Star Citizen streams
// about your own ship and character: which button lamps are on (LAMPS) and the readouts
// (VALUES). Only what those two tables name is ever read from a frame, so the wallet, the
// player's name, the place and the ids of a ship, seat or gun can't come out of here.
//
// A frame is a snapshot of some parts (vehicle, weapons, actor, turret, game), not a list
// of changes, and three things make a raw frame a poor lamp:
//   - Single frames lie (a landed flag at touchdown, fuel reading 0), so a reading counts
//     once three frames in a row agree, and a warning light once it has held for half a
//     second: the ship tests two of them on every power-up.
//   - A part stops arriving (on foot, in a menu). After 3 s without it, everything read
//     from it is unknown, not off.
//   - A field this build of the game doesn't fill looks exactly like "off". A lamp marked
//     "prove" is used only after the field has shown both of its values; until then the
//     deck keeps what SpoolUp pressed.
//
// No I/O and no timers: frames and the clock are handed in, so recorded frames replay in
// tests. The frame is already decoded by field name (scschema.js): a part or an optional
// field that wasn't sent is missing, a plain field that wasn't sent is its default, and
// an enum is its lower-case name. Nothing here presses anything; it only reports.
//
// The server requires this (and the installer build inlines it, scripts/build.js), so it
// requires nothing.
"use strict";

const SETTLE_FRAMES = 3;     // frames in a row that must agree
const SETTLE_WARN_MS = 500;  // a warning light must hold this long
const STALE_MS = 3000;       // a part not seen for this long is unknown
const VALUES_MS = 250;       // readout changes go out at most this often
const NO_READING = 3.0e38;   // the game sends the largest float for "no reading"
const PARTS = ["vehicle", "weapons", "actor", "turret", "game"];

// ---------- reading a frame ----------

const dig = (obj, path) => {
  let at = obj;
  for (const key of path.split(".")) {
    if (at === null || typeof at !== "object") return undefined;
    at = at[key];
  }
  return at;
};
// An enum's word out of the ones this file knows, whether it arrives short ("deployed")
// or with the game's own prefix. Value 0 ("unspecified"), a number and anything else
// aren't a value.
const word = (v, known) => {
  if (typeof v !== "string") return undefined;
  const low = v.toLowerCase();
  return known.find((k) => low === k || low.endsWith(`_${k}`));
};
const flag = (v) => (v === true ? true : v === false ? false : null);
const num = (v) => (typeof v === "number" && Number.isFinite(v) && Math.abs(v) < NO_READING ? v : undefined);
const whole = (v) => (num(v) === undefined ? undefined : Math.round(v) + 0); // + 0: no -0
const tenth = (v) => (num(v) === undefined ? undefined : Math.round(v * 10) / 10 + 0);
const percent = (v) => (num(v) === undefined ? undefined : Math.min(100, Math.max(0, Math.round(v * 100))));
// A gauge is { current, max }: health is out of 100, oxygen out of 1.
const gauge = (g) => (g && typeof g === "object" && num(g.current) !== undefined
  ? percent(num(g.max) > 0 ? g.current / g.max : g.current / 100) : undefined);
// Text from the game is data: a small character set and 40 characters at most.
const text = (v) => (typeof v === "string" ? v.replace(/[^A-Za-z0-9 _-]/g, "").slice(0, 40) : "") || undefined;

const DEPLOY = ["retracted", "deploying", "deployed", "retracting"];
const WARN = { nominal: "ok", off: "off", minor_on: "minor", major_on: "major", minor_flashing: "minor-flash", major_flashing: "major-flash" };
const MASTER = { navigation: "nav", scm: "scm", stealth: "stealth" };
const OPERATOR = ["quantum_navigation", "inactive", "flight", "combat", "turret", "missile", "scanning", "mining", "refuel", "salvage"];

const FLIGHT = "state.flight";
const deploy = (name) => (p) => word(dig(p.vehicle, `${FLIGHT}.state.${name}`), DEPLOY);
const down = (name) => (p) => {
  const w = deploy(name)(p);
  return w === "deployed" || w === "deploying" ? true : w === "retracted" || w === "retracting" ? false : null;
};
// A power flag is read only while the power part is there; a flag missing inside it is off.
const power = (name) => (p) => {
  const pw = dig(p.vehicle, "state.power");
  return pw && typeof pw === "object" ? pw[name] === true : null;
};
// A flight setting is { enabled, active }. The lamp is the setting: "active" drops by
// itself (G-safety while boosting).
const setting = (name, invert) => (p) => {
  const on = flag(dig(p.vehicle, `${FLIGHT}.settings.${name}.enabled`));
  return on === null ? null : on !== Boolean(invert);
};
const door = (field, on, off) => (p) => {
  const w = word(dig(p.vehicle, `state.doors.${field}`), [off, on]);
  return w === on ? true : w === off ? false : null;
};

// ---------- the lamps ----------

// group -> where it is read from. `needs`: the schema must have one of these, or this
// build can't answer for the lamp. `trust`: "yes" when projects saw the field follow the
// game on a named build, else "prove". read(parts) -> true, false or null (no value now).
// Flight Ready and the approach switch have no field: they stay with what was pressed.
const LAMPS = {
  "gear": { parts: ["vehicle"], field: "vehicle.state.flight.state.gear", needs: ["VehicleFlightState.gear"], trust: "yes", read: down("gear") },
  "vtol": { parts: ["vehicle"], field: "vehicle.state.flight.state.vtol", needs: ["VehicleFlightState.vtol"], trust: "yes", read: down("vtol") },
  "power": { parts: ["vehicle"], field: "vehicle.state.power.powerplants", needs: ["VehiclePowerState.powerplants"], trust: "yes", read: power("powerplants") },
  "weapons-power": { parts: ["vehicle"], field: "vehicle.state.power.weapons", needs: ["VehiclePowerState.weapons"], trust: "yes", read: power("weapons") },
  "thruster-power": { parts: ["vehicle"], field: "vehicle.state.power.engines", needs: ["VehiclePowerState.engines"], trust: "yes", read: power("engines") },
  "shield-power": { parts: ["vehicle"], field: "vehicle.state.power.shield_generators", needs: ["VehiclePowerState.shield_generators"], trust: "yes", read: power("shield_generators") },
  "lights": { parts: ["vehicle"], field: "vehicle.state.lights_enabled", needs: ["VehicleState.lights_enabled"], trust: "prove",
    read: (p) => (dig(p.vehicle, "state") ? flag(p.vehicle.state.lights_enabled) : null) },
  "decoupled": { parts: ["vehicle"], field: "vehicle.state.flight.settings.ifcs_coupled.enabled", needs: ["VehicleFlightSettings.ifcs_coupled"], trust: "prove", read: setting("ifcs_coupled", true) },
  "esp": { parts: ["vehicle"], field: "vehicle.state.flight.settings.ifcs_esp.enabled", needs: ["VehicleFlightSettings.ifcs_esp"], trust: "prove", read: setting("ifcs_esp") },
  "g-safety": { parts: ["vehicle"], field: "vehicle.state.flight.settings.ifcs_g_safe.enabled", needs: ["VehicleFlightSettings.ifcs_g_safe"], trust: "prove", read: setting("ifcs_g_safe") },
  "speed-limiter": { parts: ["vehicle"], field: "vehicle.state.flight.settings.ifcs_speed_limiter.enabled", needs: ["VehicleFlightSettings.ifcs_speed_limiter"], trust: "prove", read: setting("ifcs_speed_limiter") },
  // In a turret the turret's own flag, else the pilot's. `src` says which, so that each
  // of the two fields has to prove itself: a build may fill one and not the other.
  "light-amp": { parts: ["turret", "vehicle"], field: "turret.light_amplification, else vehicle.state.flight.settings.flight_light_amplification",
    needs: ["TurretFrame.light_amplification", "VehicleFlightSettings.flight_light_amplification"], trust: "prove",
    src: (p) => (p.turret ? "turret" : "pilot"),
    read: (p) => (p.turret ? flag(p.turret.light_amplification)
      : dig(p.vehicle, `${FLIGHT}.settings`) ? flag(dig(p.vehicle, `${FLIGHT}.settings.flight_light_amplification`)) : null) },
  // No build has sent the doors yet, so these two wait for proof like the rest.
  "doors": { parts: ["vehicle"], field: "vehicle.state.doors.open_state", needs: ["VehicleState.doors"], trust: "prove", read: door("open_state", "opened", "closed") },
  "door-lock": { parts: ["vehicle"], field: "vehicle.state.doors.lock_state", needs: ["VehicleState.doors"], trust: "prove", read: door("lock_state", "locked", "unlocked") },
};

// ---------- the readouts ----------

const instruments = (p) => dig(p.vehicle, `${FLIGHT}.instruments`);
const vitals = (p) => dig(p.actor, "vitals");
const warn = (name) => ({
  parts: ["vehicle"], needs: [`VehicleAnnunciator.${name}`], settle: "warn",
  read: (p) => WARN[word(dig(p.vehicle, `state.annunciators.${name}`), Object.keys(WARN))],
});
const counter = (type) => (p) => {
  const list = dig(p.weapons, "countermeasures");
  const mine = Array.isArray(list) ? list.find((c) => c && word(c.type, ["decoy", "noise"]) === type) : null;
  return mine ? whole(Math.max(0, Number(mine.amount) || 0)) : undefined;
};

// key -> where it is read from; the only keys a deck can be sent. settle: "frames" (three
// in a row), "warn" (half a second) or none. `prove` as for the lamps. `now`: a change
// goes out at once instead of waiting for the next round. read(parts) -> a string, a
// whole or one-decimal number, a bool, at most six numbers, or undefined for unknown.
// The rows marked 5.0 have fields the 4.10 schema lacks; nobody has seen the last block
// (operator mode, quantum, game) in a stream, so those are read by name if they arrive.
const VALUES = {
  // Filled in by the server from the link's own state, not from a frame.
  "link": { from: "the link" },
  "seat": { parts: ["actor"], needs: ["ActorState.locomotion"], settle: "frames", now: true,
    read: (p) => {
      const at = word(dig(p.actor, "state.locomotion"), ["on_foot", "eva", "seated"]);
      if (at !== "seated") return at === "on_foot" ? "foot" : at;
      // Seated with no role is a seat that neither flies nor shoots.
      return word(dig(p.actor, "state.crew_role"), ["pilot", "gunner", "crew"]) || "crew";
    } },
  "ship": { parts: ["vehicle"], needs: ["VehicleState.class_name"], read: (p) => text(dig(p.vehicle, "state.class_name")) },
  "ship.type": { parts: ["vehicle"], needs: ["VehicleState.type"], read: (p) => word(dig(p.vehicle, "state.type"), ["spaceship", "ground", "gravlev", "boat"]) },
  "landed": { parts: ["vehicle"], needs: ["VehicleFlightState.is_landed"], settle: "frames", prove: true,
    read: (p) => (dig(p.vehicle, `${FLIGHT}.state`) ? flag(dig(p.vehicle, `${FLIGHT}.state.is_landed`)) ?? undefined : undefined) },
  "gear": { parts: ["vehicle"], needs: ["VehicleFlightState.gear"], settle: "frames", read: deploy("gear") },
  "vtol": { parts: ["vehicle"], needs: ["VehicleFlightState.vtol"], settle: "frames", read: deploy("vtol") },
  "warn.pwr": warn("pwr"), "warn.wpn": warn("wpn"), "warn.thr": warn("thr"), "warn.shld": warn("shld"), "warn.cool": warn("cool"),
  "warn.qdrv": warn("qdrv"), "warn.radr": warn("radr"), "warn.prox": warn("prox"), "warn.hit": warn("hit"), "warn.misl": warn("misl"),
  "speed": { parts: ["vehicle"], needs: ["VehicleFlightInstruments.speed"], read: (p) => (instruments(p) ? whole(instruments(p).speed) : undefined) },
  "h2": { parts: ["vehicle"], needs: ["VehicleFlightInstruments.hydrogen_fuel"], settle: "frames", read: (p) => (instruments(p) ? percent(instruments(p).hydrogen_fuel) : undefined) },
  "g": { parts: ["vehicle"], needs: ["VehicleFlightInstruments.g_meter"], read: (p) => tenth(dig(instruments(p), "g_meter.current")) },
  "g.max": { parts: ["vehicle"], needs: ["VehicleFlightInstruments.g_meter"], read: (p) => tenth(dig(instruments(p), "g_meter.max")) },
  // Meters above the ground; out of range the game sends its "no reading" number.
  "alt": { parts: ["vehicle"], needs: ["VehicleFlightInstruments.radar_altitude"], read: (p) => (instruments(p) ? whole(instruments(p).radar_altitude) : undefined) },
  "boost": { parts: ["vehicle"], needs: ["VehicleThrusterBoost.reserves"], read: (p) => percent(dig(instruments(p), "boost.reserves")) },
  "boosting": { parts: ["vehicle"], needs: ["VehicleThrusterBoost.engaged"], settle: "frames", prove: true,
    read: (p) => (dig(instruments(p), "boost") ? flag(dig(instruments(p), "boost.engaged")) ?? undefined : undefined) },
  "hdg": { parts: ["vehicle"], needs: ["VehicleFlightInstruments.heading"],
    read: (p) => (instruments(p) && whole(instruments(p).heading) !== undefined ? ((whole(instruments(p).heading) % 360) + 360) % 360 : undefined) },
  "cm.decoy": { parts: ["weapons"], needs: ["WeaponsFrame.countermeasures"], read: counter("decoy") },
  "cm.noise": { parts: ["weapons"], needs: ["WeaponsFrame.countermeasures"], read: counter("noise") },
  // [ready to fire, fitted]: counts only, a gun's name carries an id.
  "guns": { parts: ["weapons"], needs: ["WeaponsFrame.weapons"], settle: "frames",
    read: (p) => {
      const list = dig(p.weapons, "weapons");
      return Array.isArray(list) ? [list.filter((w) => w && w.ready_to_fire === true).length, list.length].map((n) => Math.min(n, 999)) : undefined;
    } },
  "me.hp": { parts: ["actor"], needs: ["ActorVitals.health"], read: (p) => gauge(dig(vitals(p), "health")) },
  "me.food": { parts: ["actor"], needs: ["ActorVitals.hunger"], read: (p) => gauge(dig(vitals(p), "hunger")) },
  "me.drink": { parts: ["actor"], needs: ["ActorVitals.thirst"], read: (p) => gauge(dig(vitals(p), "thirst")) },
  "me.o2": { parts: ["actor"], needs: ["ActorVitals.oxygen"], read: (p) => gauge(dig(vitals(p), "oxygen")) },
  "me.temp": { parts: ["actor"], needs: ["ActorVitals.body_temperature"], read: (p) => whole(dig(vitals(p), "body_temperature.current")) },
  "me.hr": { parts: ["actor"], needs: ["ActorVitals.heart_rate"], read: (p) => (vitals(p) ? whole(vitals(p).heart_rate) : undefined) },
  // 5.0
  "shield": { parts: ["vehicle"], needs: ["VehicleState.shields"], read: (p) => (dig(p.vehicle, "state.shields") ? percent(dig(p.vehicle, "state.shields.level")) : undefined) },
  // One number per face the ship has, in the game's order, which nobody has confirmed.
  "shield.faces": { parts: ["vehicle"], needs: ["VehicleState.shields"],
    read: (p) => {
      const faces = dig(p.vehicle, "state.shields.faces");
      if (!Array.isArray(faces) || !faces.length) return undefined;
      const out = faces.slice(0, 6).map(percent);
      return out.includes(undefined) ? undefined : out;
    } },
  // 0 isn't shown: on a build where the field keeps no presence, a hull the game didn't
  // send reads 0 too, and a ship that is really at 0 is gone.
  "hull": { parts: ["vehicle"], needs: ["VehicleState.health"], read: (p) => percent(dig(p.vehicle, "state.health")) || undefined },
  "mm": { parts: ["vehicle"], needs: ["VehicleState.master_mode"], settle: "frames",
    read: (p) => MASTER[word(dig(p.vehicle, "state.master_mode.mode"), Object.keys(MASTER))] },
  // Not seen in a stream yet.
  "op": { parts: ["actor"], needs: ["ActorState.operator_mode"], settle: "frames", read: (p) => word(dig(p.actor, "state.operator_mode"), OPERATOR) },
  "qt": { parts: ["vehicle"], needs: ["VehicleState.quantum_travel"], read: (p) => word(dig(p.vehicle, "state.quantum_travel.state"), ["off", "idle", "aligning", "traveling", "cooldown"]) },
  "qt.spool": { parts: ["vehicle"], needs: ["VehicleState.quantum_travel"], read: (p) => (dig(p.vehicle, "state.quantum_travel") ? percent(dig(p.vehicle, "state.quantum_travel.spool_ratio")) : undefined) },
  "qt.cal": { parts: ["vehicle"], needs: ["VehicleState.quantum_travel"], read: (p) => (dig(p.vehicle, "state.quantum_travel") ? percent(dig(p.vehicle, "state.quantum_travel.calibration_ratio")) : undefined) },
  "qt.eta": { parts: ["vehicle"], needs: ["VehicleQuantumTravel.eta_seconds"], read: (p) => { const s = whole(dig(p.vehicle, "state.quantum_travel.eta_seconds")); return s === undefined ? undefined : Math.max(0, s); } },
  "game": { parts: ["game"], needs: ["GameFrame.state"], read: (p) => word(dig(p.game, "state"), ["front_end", "loading", "in_game"]) },
  "fps": { parts: ["game"], needs: ["GameDebugInfo.fps"], read: (p) => (dig(p.game, "debug") ? whole(dig(p.game, "debug.fps")) : undefined) },
  "ping": { parts: ["game"], needs: ["NetworkStats.ping_ms"], read: (p) => (dig(p.game, "debug.network") ? whole(dig(p.game, "debug.network.ping_ms")) : undefined) },
};

// ---------- the state ----------

const same = (a, b) => a === b || (Array.isArray(a) && Array.isArray(b) && a.length === b.length && a.every((x, i) => x === b[i]));

// create({ schema, now }) -> State. schema.has("Message.field") says what this build of
// the game can send; without a schema everything in the tables is taken as there.
//   frame(decoded)  one decoded frame
//   tick()          ages the parts; call it about twice a second
//   lost()          the stream ended: every lamp leaves, every value goes
//   lamps()         { group: true | false | null } for the groups the game answers for now
//   values()        { key: value }
//   onLamps(fn)     fn({ group: true | false | null | undefined }), changes only; null: the
//                   game answers for the group but doesn't say now; undefined: no longer
//   onValues(fn)    fn({ set: { key: value }, gone: [key] }), at most every 250 ms
// What a lamp has proven is kept across lost(), so make one State per build of the game.
function create({ schema, now = Date.now } = {}) {
  const has = schema && typeof schema.has === "function"
    ? (needs) => needs.some((path) => { try { return Boolean(schema.has(path)); } catch { return false; } })
    : () => true;
  const fresh = {};           // part -> its last snapshot, while it isn't stale
  const seenAt = {};          // part -> when it last arrived
  let frames = 0;             // since the stream started or was lost
  let dropped = 0;
  // One cell per lamp and per readout: its settled reading and the one waiting to settle.
  // src: which field a row with two of them reads now ("" for the rest); proof: what each
  // field has shown, { src: { on, off } }.
  const cell = (key, row, none) => ({ key, row, none, v: none, vSrc: "", waiting: false, cand: none, candSrc: "", n: 0, since: 0, src: "", proof: {} });
  const lampCells = Object.entries(LAMPS).filter(([, row]) => has(row.needs)).map(([key, row]) => cell(key, row, null));
  const valueCells = Object.entries(VALUES).filter(([, row]) => row.read && has(row.needs)).map(([key, row]) => cell(key, row, undefined));
  const cells = [...lampCells, ...valueCells];
  const lampFns = [];
  const valueFns = [];
  let lampsSent = {};
  let valuesSent = {};
  let valuesAt = 0;

  // The same value from the row's other field settles anew, so it counts for that field.
  const settle = (c, raw, t) => {
    if (same(raw, c.v) && c.src === c.vSrc) { c.waiting = false; return; }
    if (!c.waiting || !same(raw, c.cand) || c.src !== c.candSrc) { c.waiting = true; c.cand = raw; c.candSrc = c.src; c.n = 1; c.since = t; } else c.n++;
    if (t < c.since) c.since = t; // the clock was set back: the half second counts from here
    const kind = c.none === null ? "frames" : c.row.settle;
    if (kind === "warn" ? t - c.since < SETTLE_WARN_MS : kind === "frames" ? c.n < SETTLE_FRAMES : false) return;
    c.v = raw; c.vSrc = c.src; c.waiting = false;
    if (raw === true || raw === false) (c.proof[c.src] || (c.proof[c.src] = {}))[raw ? "on" : "off"] = true;
  };
  const forget = (c) => { c.v = c.none; c.waiting = false; };
  // By the field the settled reading came from, not the one read now: for the frames a
  // new field takes to settle, the lamp still holds the other field's reading.
  const proven = (c) => Boolean(c.proof[c.vSrc] && c.proof[c.vSrc].on && c.proof[c.vSrc].off);

  function age(t) {
    for (const part of PARTS) {
      // The clock was set back: stale counts from here, not from when it has caught up.
      if (t < seenAt[part]) seenAt[part] = t;
      if (!(part in fresh) || t - seenAt[part] <= STALE_MS) continue;
      delete fresh[part];
      for (const c of cells) if (c.row.parts.includes(part) && !c.row.parts.some((p) => p in fresh)) forget(c);
    }
  }

  function lamps() {
    const out = {};
    // The first frames after the stream starts are still settling.
    if (frames < SETTLE_FRAMES) return out;
    for (const c of lampCells) if (c.row.trust === "yes" || proven(c)) out[c.key] = c.v;
    return out;
  }
  function values() {
    const out = {};
    for (const c of valueCells) if (c.v !== undefined && (!c.row.prove || proven(c))) out[c.key] = c.v;
    return out;
  }

  function tell(t) {
    const nowLamps = lamps();
    const changes = {};
    for (const g of new Set([...Object.keys(lampsSent), ...Object.keys(nowLamps)])) {
      if (nowLamps[g] !== lampsSent[g] || (g in nowLamps) !== (g in lampsSent)) changes[g] = g in nowLamps ? nowLamps[g] : undefined;
    }
    lampsSent = nowLamps;
    if (Object.keys(changes).length) for (const fn of lampFns) fn(changes);

    const nowValues = values();
    const due = t - valuesAt >= VALUES_MS || t < valuesAt;
    const set = {};
    const gone = [];
    for (const key of new Set([...Object.keys(valuesSent), ...Object.keys(nowValues)])) {
      if (same(nowValues[key], valuesSent[key]) || !(due || VALUES[key].now)) continue;
      if (key in nowValues) { set[key] = nowValues[key]; valuesSent[key] = nowValues[key]; } else { gone.push(key); delete valuesSent[key]; }
    }
    if (!Object.keys(set).length && !gone.length) return;
    if (due) valuesAt = t;
    for (const fn of valueFns) fn({ set, gone });
  }

  function frame(decoded) {
    if (decoded === null || typeof decoded !== "object") { dropped++; return; }
    const t = now();
    age(t);
    frames++;
    const here = PARTS.filter((part) => decoded[part] !== null && typeof decoded[part] === "object");
    for (const part of here) { fresh[part] = decoded[part]; seenAt[part] = t; }
    for (const c of cells) {
      if (!c.row.parts.some((part) => here.includes(part))) continue;
      let raw;
      try { raw = c.row.read(fresh); if (c.row.src) c.src = c.row.src(fresh); } catch { raw = undefined; dropped++; }
      settle(c, raw === undefined ? c.none : raw, t);
    }
    tell(t);
  }

  return {
    frame,
    tick() { const t = now(); age(t); tell(t); },
    lost() {
      frames = 0;
      for (const part of PARTS) delete fresh[part];
      for (const c of cells) forget(c);
      valuesAt = 0; // what is gone goes out now
      tell(now());
    },
    lamps,
    values,
    onLamps(fn) { lampFns.push(fn); },
    onValues(fn) { valueFns.push(fn); },
    dropped: () => dropped,
  };
}

module.exports = { create, LAMPS, VALUES };
