// Ship widgets: quantum, power, shields, doors, opmode, emergency, perf.
import { defineWidget, num, bool } from "./base.js";
import * as F from "../core/format.js";
import { t } from "../core/i18n.js";

// The star map and master mode sit in the quick bar, so the drive offers what it alone has.
defineWidget({
  kind: "quantum", title: "w.quantum",
  paths: ["ship.q", "ship.qt", "ship.mm", "ship.mmReady", "me.op", "ship.speed"],
  actions: () => ({ engage: "v_toggle_qdrive_engagement", mode: "v_set_quantum_mode" }),
  // a ship without a quantum drive (the Pitbull) has no quantum widget
  absent: (get) => get("ship") != null && get("ship.q") == null,
  derive(get) {
    const q = get("ship.q");
    const st = q ? q.state : null;
    const spool = q ? num(q.spool) : null, cal = q ? num(q.cal) : null;
    const ready = st === "align" && spool >= 0.999 && cal >= 0.999;
    // phase: none (no drive / no ship), off, idle, spooling, ready, travel, cool
    const phase = !q ? "none" : st === "align" ? (ready ? "ready" : "spooling") : st || "idle";
    return {
      has: !!q, phase, state: st, spool, cal, ready,
      dest: q ? q.dest || null : null, eta: q ? num(q.eta) : null, dist: q ? num(q.dist) : null,
      fuel: num(get("ship.qt")), mm: get("ship.mm") ?? null, mmReady: bool(get("ship.mmReady")),
      inQnav: get("me.op") === "qnav", speed: num(get("ship.speed")),
      // what pressing engage does now, for the view's wording
      next: phase === "idle" ? (get("ship.mm") === "scm" ? "needNav" : "spool") : phase === "spooling" ? "cancel" : phase === "ready" ? "jump" : null,
    };
  },
  describe: (v) => ({
    readouts: [
      { label: t("q.state"), text: t("q." + v.phase) },
      { label: t("q.dest"), text: v.dest || "—" },
      { label: t("q.spool"), fmt: F.percent(v.spool), ratio: v.spool },
      { label: t("q.cal"), fmt: F.percent(v.cal), ratio: v.cal },
      { label: t("q.eta"), fmt: F.duration(v.eta) }, { label: t("q.dist"), fmt: F.distance(v.dist) },
      { label: t("qt"), fmt: F.percent(v.fuel), ratio: v.fuel },
    ],
    buttons: ["engage", "mode"],
  }),
});

const ASSIGN = ["wUp", "wDown", "wMax", "wMin", "eUp", "eDown", "eMax", "eMin", "sUp", "sDown", "sMax", "sMin", "reset"];

// The three switches the game shows on its power screen, plus the rest of the toggle groups.
const SYSTEMS = [["weapons", "weapons", "weapons"], ["engines", "engines", "engines"], ["shields", "shgen", "shields"]];
defineWidget({
  kind: "power", title: "w.power",
  paths: ["ship.power"],
  // spec.part "assign": only the assignment (FIGHT); otherwise the switches too (SYSTEMS)
  actions: (spec) => {
    const all = {
    all: "v_power_toggle", ready: "v_flightready",
    weapons: "v_power_toggle_weapons", engines: "v_power_toggle_thrusters", shields: "v_power_toggle_shields",
    wUp: "v_engineering_assignment_weapons_increase", wDown: "v_engineering_assignment_weapons_decrease", wMax: "v_engineering_assignment_weapons_max", wMin: "v_engineering_assignment_weapons_min",
    eUp: "v_engineering_assignment_engine_increase", eDown: "v_engineering_assignment_engine_decrease", eMax: "v_engineering_assignment_engine_max", eMin: "v_engineering_assignment_engine_min",
    sUp: "v_engineering_assignment_shields_increase", sDown: "v_engineering_assignment_shields_decrease", sMax: "v_engineering_assignment_shields_max", sMin: "v_engineering_assignment_shields_min",
    reset: "v_engineering_assignment_reset",
    };
    if (spec.part !== "assign") return all;
    const o = {};
    for (const k of ASSIGN) o[k] = all[k];
    return o;
  },
  derive(get, spec) {
    const p = get("ship.power");
    const b = (k) => (p ? bool(p[k]) : null);
    return {
      has: !!p, plants: b("plants"), part: spec.part || "all",
      systems: SYSTEMS.map(([key, path, label]) => ({ key, label: t("sys." + label), on: b(path) })),
      others: ["coolers", "life", "grav", "sensors"].map((k) => ({ key: k, label: t("sys." + k), on: b(k) })),
    };
  },
  describe: (v) => (v.part === "assign" ? { buttons: ["wUp", "eUp", "sUp", "wDown", "eDown", "sDown", "wMax", "eMax", "sMax", "reset"] } : {
    readouts: v.others.map((o) => ({ label: o.label, text: o.on == null ? "—" : o.on ? t("on") : t("off"), tone: o.on ? "ok" : null })),
    toggles: ["all", "weapons", "engines", "shields"], buttons: ["wUp", "eUp", "sUp", "wDown", "eDown", "sDown", "reset"],
  }),
});

const FACE_ACTIONS = { front: "v_shield_raise_level_forward", back: "v_shield_raise_level_back", left: "v_shield_raise_level_left", right: "v_shield_raise_level_right" };
defineWidget({
  kind: "shields", title: "w.shields",
  paths: ["ship.shields", "ship.ann.hit", "ship.ann.shld", "ship.power.shgen"],
  actions: () => ({ ...FACE_ACTIONS, reset: "v_shield_reset_level", power: "v_power_toggle_shields" }),
  absent: (get) => get("ship") != null && get("ship.shields") == null,
  derive(get, spec, model) {
    const sh = get("ship.shields");
    const faces = sh && Array.isArray(sh.faces) ? sh.faces.map(num) : null;
    // remember the last faces to tell which one just dropped (views flash it)
    const prev = model._faces || null;
    const drop = faces ? faces.map((f, i) => prev && prev[i] != null && f != null && f < prev[i] - 0.015) : [];
    model._faces = faces;
    const hit = get("ship.ann.hit");
    if (hit >= 2 && !(model._hit >= 2)) model._hits = (model._hits || 0) + 1;
    model._hit = hit;
    return {
      has: !!sh, level: sh ? num(sh.level) : null, faces, count: faces ? faces.length : 0, drop,
      hits: model._hits || 0, hit: typeof hit === "number" && hit >= 2, on: bool(get("ship.power.shgen")),
      fault: (get("ship.ann.shld") ?? 0) >= 4,
    };
  },
  describe: (v) => ({
    readouts: [{ label: t("shields"), fmt: F.percent(v.level), ratio: v.level },
      ...(v.faces || []).map((f, i) => ({ label: t("face." + ["front", "back", "left", "right"][i]), fmt: F.percent(f), ratio: f }))],
    buttons: ["front", "back", "left", "right", "reset"], toggles: ["power"],
  }),
});

// Doors, locks, port locks and light amplification. The ship's lights are in the quick bar.
// The port locks' state isn't reported and a guess drifts, so they are a plain key.
defineWidget({
  kind: "doors", title: "w.doors",
  paths: ["ship.doors", "ship.ifcs.lamp"],
  actions: () => ({ doors: "v_toggle_all_doors", locks: "v_toggle_all_doorlocks", ports: "v_toggle_all_portlocks", lamp: "v_light_amplification_toggle", open: "v_open_all_doors", close: "v_close_all_doors", lock: "v_lock_all_doors", unlock: "v_unlock_all_doors" }),
  derive(get) {
    const d = get("ship.doors");
    return {
      has: get("ship") != null, hasDoors: d != null, open: d ? bool(d.open) : null, locked: d ? bool(d.locked) : null,
      lamp: bool(get("ship.ifcs.lamp")),
    };
  },
  describe: () => ({ toggles: ["doors", "locks", "lamp"], buttons: ["ports", "open", "close", "lock", "unlock"] }),
});

const OPS = [["flight", "v_set_flight_mode"], ["combat", "v_set_guns_mode"], ["missile", "v_set_missile_mode"], ["qnav", "v_set_quantum_mode"], ["scan", "v_set_scan_mode"], ["mining", "v_set_mining_mode"], ["salvage", "v_set_salvage_mode"]];
// The game sets a mode on its own time (and not at all while the engines are off), so a
// mode is shown as current only once me.op says so; a view may mark the one asked for.
defineWidget({
  kind: "opmode", title: "w.opmode",
  paths: ["me.op", "me.loco", "me.seat"],
  actions: (spec) => {
    const o = {};
    for (const [k, id] of OPS) if (!spec.modes || spec.modes.includes(k)) o[k] = id;
    o.next = "v_operator_mode_cycle_forward";
    return o;
  },
  derive(get, spec) {
    const op = get("me.op");
    return {
      op: typeof op === "string" && op ? op : null, seated: get("me.loco") === "seat", seat: get("me.seat") || null,
      modes: OPS.filter(([k]) => !spec.modes || spec.modes.includes(k)).map(([k]) => ({ key: k, label: t("op." + k), on: op === k })),
    };
  },
  describe: (v) => ({ readouts: [{ label: t("mode"), text: v.op ? t("op." + v.op) : "—" }], toggles: v.modes.map((m) => m.key) }),
});

defineWidget({
  kind: "emergency", title: "w.emergency",
  actions: () => ({ exit: "v_emergency_exit", eject: "v_eject", destruct: "v_self_destruct" }),
  derive: (get) => ({ has: get("ship") != null }),
  describe: () => ({ guarded: ["exit", "eject", "destruct"] }),
});

defineWidget({
  kind: "perf", title: "w.perf",
  paths: ["game", "deck.latency", "link.channel", "link.version"],
  derive: (get) => ({
    fps: num(get("game.fps")), ping: num(get("game.ping")), loss: num(get("game.loss")), sfps: num(get("game.sfps")),
    shard: get("game.shard") || null, latency: num(get("deck.latency")), channel: get("link.channel") || null, version: get("link.version") || null,
  }),
  describe: (v) => ({
    readouts: [
      { label: "FPS", fmt: F.count(v.fps) }, { label: t("perf.ping"), fmt: F.ms(v.ping), tone: v.ping > 250 ? "caution" : null },
      { label: t("perf.sfps"), fmt: F.count(v.sfps) }, { label: t("perf.deck"), fmt: F.ms(v.latency) },
      { label: t("perf.shard"), text: v.shard || "—" },
    ],
  }),
});
