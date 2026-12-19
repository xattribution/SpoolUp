// A built-in simulated game that speaks the core's protocol, so the deck runs with no PC:
// on the website, opened from a file, or with ?demo. It answers `hello` with `snap`, streams
// `p` patches at 10 Hz, acks `act` the way the real game would react, and raises alerts by
// running data/alerts.json through the same rules.js the core uses.
//
// The story (about 2.5 minutes, looping): hangar in armistice → flight ready → take off →
// leave armistice → combat (hits, a shield face collapsing, a missile, low hull) → quantum
// escape → arrival → landing → on foot. ?demo=<scene> starts at a scene; &pause freezes there.
// The story moves the simulated world the way a player would; nothing here presses keys.
import { emitter, clamp, lerp } from "./util.js";
import { createEvaluator } from "./rules.js";

export const SCENES = [
  { id: "hangar", t: 1 }, { id: "takeoff", t: 19 }, { id: "combat", t: 51 }, { id: "missile", t: 59.5 },
  { id: "quantum", t: 80 }, { id: "travel", t: 93 }, { id: "arrival", t: 110 }, { id: "landing", t: 121 }, { id: "onfoot", t: 140 },
  { id: "mining", fixed: true }, { id: "salvage", fixed: true }, { id: "gunner", fixed: true },
  { id: "noquantum", fixed: true }, { id: "eva", fixed: true }, { id: "actionsoff", fixed: true },
  { id: "keys", fixed: true }, { id: "offline", fixed: true },
];
const LOOP = 152;
const DT = 0.1;
const Q_DEST = "Seraphim Station", Q_DIST = 18.62e9, Q_ETA = 22;

function weaponsFor(kind) {
  const gun = (name) => ({ name, powered: false, ready: false, inPreset: true });
  if (kind === "prospector") return { preset: 0, presetName: "Mining", gimbalsLocked: false, staggered: false, list: [], cm: { decoy: 8, noise: 4 } };
  return {
    preset: 0, presetName: "All Weapons", gimbalsLocked: false, staggered: false,
    // the game sends class names with an entity id; the deck reads "KLWE Laser Repeater S3" ×2
    list: [gun("KLWE_LaserRepeater_S3_1002346345188"), gun("KLWE_LaserRepeater_S3_1002346345190"), gun("M5A Laser Cannon"), gun("M5A Laser Cannon"), { ...gun("Behring S-38 Turret"), inPreset: false }],
    cm: { decoy: 24, noise: 8 },
  };
}

function cutlass() {
  return {
    name: "Drake Cutlass Black", cls: "DRAK_Cutlass_Black", mfr: "Drake Interplanetary", type: "ship",
    lights: false, doors: { open: true, locked: false }, landed: true, gear: "down", vtol: "up", xform: null,
    speed: 0, h2: 0.94, qt: 0.82, g: 1, gmax: 1, alt: 312, ralt: 0.4, vs: 0, atm: 1.08, hdg: 212,
    boost: { on: false, out: 0, res: 1, crit: false },
    power: { plants: true, engines: false, weapons: false, coolers: true, life: true, grav: true, sensors: true, shgen: false, shemit: false },
    shields: { level: 0, faces: [0, 0, 0, 0] }, hull: 1, mm: "nav", mmReady: true,
    q: { state: "idle", spool: 0, cal: 0, dest: null, eta: null, dist: null },
    ann: { pwr: 0, wpn: 1, thr: 1, shld: 1, cool: 0, qdrv: 0, radr: 0, prox: 0, hit: 0, misl: 0 },
    ifcs: { coupled: 1, esp: 1, gcomp: 1, gsafe: 1, cruise: 0, limiter: 1, prox: 1, proxland: 1, stability: 1, core: 1, wind: 1, command: -1, lamp: false },
  };
}

function baseWorld(now) {
  return {
    link: { game: "ingame", telemetry: "live", actions: true, keys: true, focus: true, channel: "LIVE", version: "4.10.3" },
    game: { mode: "SC_Default", menu: false, fps: 68, ping: 42, loss: 0, sfps: 29, shard: "USE1B-112" },
    me: {
      name: "Nova_Reyes", loco: "seat", role: "pilot", seat: "Pilot Seat", op: "flight", uec: 1284550, crime: 0, dead: false, downed: false,
      hp: 1, o2: 0.98, food: 0.71, water: 0.64, temp: 36.9, bpm: 74, grav: 1, pres: 1, tox: 0,
      env: { temp: 24, rad: 0, air: true },
      loc: { path: ["Stanton", "ArcCorp", "Area18", "Riker Memorial Spaceport"], id: "rmsp", juris: "ArcCorp", armistice: true },
      contract: { title: "Priority Delivery", giver: "Covalex Shipping", obj: "Deliver 4 SCU Medical Supplies to Seraphim Station", done: 1, total: 3, ends: now + 38 * 60000 },
    },
    ship: cutlass(),
    weapons: weaponsFor("cutlass"),
    assumed: {},
  };
}

/** The flat leaves of a tree: path → primitive or array. */
function flatten(o, pre = "", out = {}) {
  for (const k in o) {
    const v = o[k], p = pre ? pre + "." + k : k;
    if (v && typeof v === "object" && !Array.isArray(v)) flatten(v, p, out);
    else out[p] = Array.isArray(v) ? JSON.stringify(v) : v;
  }
  return out;
}
function getP(o, p) { for (const k of p.split(".")) { if (o == null || typeof o !== "object") return undefined; o = o[k]; } return o; }

export function createDemoCore({ rules = [], catalog = [] } = {}) {
  const byId = new Map((Array.isArray(catalog) ? catalog : catalog.actions || []).map((a) => [a.id, a]));
  const ev = emitter();
  const params = new URLSearchParams(location.search);
  const evalr = createEvaluator(rules);
  let w = baseWorld(Date.now());
  let sim = {};       // targets and timers of the simulated flight
  let t = 0;           // story time
  let playing = !params.has("pause");
  let scene = "hangar";
  let fixedScene = null;
  let last = flatten(w);
  let open = false;
  let timer = 0;

  const send = (msg) => queueMicrotask(() => ev.emit("msg", msg));
  const resetSim = () => { sim = { speedT: 0, raltT: 0.4, space: false, timers: {}, regen: 0, boostUntil: 0, travelT: 0, hdgT: 212 }; };
  resetSim();

  // ---- reactions to presses (what the game would do) ----
  const after = (key, s, fn) => { sim.timers[key] = { left: s, fn }; };
  function deploy(key, to) {
    const s = w.ship; if (!s || s[key] == null) return false;
    const cur = s[key];
    const down = to ?? !(cur === "down" || cur === "lowering");
    if (key === "gear" && !down && s.landed) return true; // the game ignores it on the ground
    s[key] = down ? "lowering" : "raising";
    after(key, key === "gear" ? 2.5 : 1.5, () => { s[key] = down ? "down" : "up"; });
    return true;
  }
  function setMM(mm) {
    const s = w.ship; if (!s || s.mm === mm) return;
    s.mm = mm; s.mmReady = false;
    after("mm", 2.4, () => { s.mmReady = true; });
  }
  const flip = (o, k) => { if (o[k] === -1 || o[k] == null) return; o[k] = o[k] === 1 ? 0 : 1; };
  const OPS = { v_set_flight_mode: "flight", v_set_guns_mode: "combat", v_set_missile_mode: "missile", v_set_quantum_mode: "qnav", v_set_scan_mode: "scan", v_set_mining_mode: "mining", v_set_salvage_mode: "salvage", v_set_refuel_mode: "refuel" };
  const CYCLE = ["flight", "combat", "missile", "qnav", "scan"];
  const IFCS = { v_ifcs_vector_decoupling_toggle: "coupled", v_ifcs_toggle_esp: "esp", v_ifcs_toggle_gforce_safety: "gsafe", v_ifcs_speed_limiter_toggle: "limiter", v_ifcs_proximity_assist_toggle: "prox", v_ifcs_gravity_compensation_toggle: "gcomp", v_ifcs_stability_toggle: "stability", v_ifcs_core_toggle: "core", v_ifcs_wind_compensation_toggle: "wind", v_ifcs_command_toggle: "command" };
  const FACES = { forward: 0, back: 1, left: 2, right: 3 };

  function react(id) {
    const s = w.ship, me = w.me;
    if (w.link.game !== "ingame") return "offline";
    if (!w.link.actions && !w.link.focus) return "focus";
    if (id.startsWith("emote_") && me && me.loco === "seat") return "inactive";
    if (id.startsWith("v_") && !s && !/^v_(starmap)$/.test(id)) return "inactive";
    // the game refuses a scan outside scan mode
    if (id === "v_scanning_trigger_scan" && me && me.op !== "scan") return "inactive";
    // IFCS values are the pilot's switches (-1 not reported, 0 off, 1 on), engines on or off
    if (IFCS[id]) { flip(s.ifcs, IFCS[id]); return null; }
    // the game answers OK to a mode change and does nothing while the engines are off
    if (OPS[id]) { if (me && (!s || s.power.engines)) me.op = OPS[id]; return null; }
    if (id.startsWith("v_engineering_assignment") || id.startsWith("v_power_throttle")) return null;
    const m = id.match(/^v_shield_raise_level_(forward|back|left|right)$/);
    if (m && s.shields) { const f = s.shields.faces; f.forEach((v, i) => { f[i] = clamp(i === FACES[m[1]] ? v + 0.18 : v - 0.06); }); return null; }
    switch (id) {
      case "v_toggle_landing_system": deploy("gear"); break;
      case "v_deploy_landing_system": deploy("gear", true); break;
      case "v_retract_landing_system": deploy("gear", false); break;
      case "v_vtol_toggle": deploy("vtol"); break;
      case "v_vtol_on": deploy("vtol", true); break;
      case "v_vtol_off": deploy("vtol", false); break;
      case "v_lights": s.lights = !s.lights; break;
      case "v_lights_on": s.lights = true; break;
      case "v_lights_off": s.lights = false; break;
      case "v_power_toggle": s.power.plants = !s.power.plants; break;
      case "v_power_toggle_weapons": s.power.weapons = !s.power.weapons; break;
      case "v_power_toggle_thrusters": s.power.engines = !s.power.engines; break;
      case "v_power_toggle_shields": s.power.shgen = s.power.shemit = !s.power.shgen; break;
      case "v_flightready": { const on = !s.power.engines; s.power.engines = s.power.shgen = s.power.shemit = on; w.assumed["flight-ready"] = on; return null; }
      case "v_toggle_all_doors": if (s.doors) s.doors.open = !s.doors.open; break;
      case "v_open_all_doors": if (s.doors) s.doors.open = true; break;
      case "v_close_all_doors": if (s.doors) s.doors.open = false; break;
      case "v_toggle_all_doorlocks": if (s.doors) s.doors.locked = !s.doors.locked; break;
      case "v_lock_all_doors": if (s.doors) { s.doors.open = false; s.doors.locked = true; } break;
      case "v_unlock_all_doors": if (s.doors) s.doors.locked = false; break;
      case "v_light_amplification_toggle": s.ifcs.lamp = !s.ifcs.lamp; break;
      case "v_master_mode_set_nav": setMM("nav"); break;
      case "v_master_mode_set_scm": setMM("scm"); break;
      case "v_master_mode_cycle": case "v_master_mode_cycle_long": setMM(s.mm === "nav" ? "scm" : "nav"); break;
      case "v_operator_mode_cycle_forward": case "v_operator_mode_cycle_back": {
        const i = CYCLE.indexOf(me.op), d = id.endsWith("forward") ? 1 : -1;
        me.op = CYCLE[(i + d + CYCLE.length) % CYCLE.length]; break;
      }
      case "v_toggle_qdrive_engagement": return quantum();
      case "v_weapon_countermeasure_decoy_launch": if (w.weapons) w.weapons.cm.decoy = Math.max(0, w.weapons.cm.decoy - 1); break;
      case "v_weapon_countermeasure_decoy_launch_panic": if (w.weapons) w.weapons.cm.decoy = Math.max(0, w.weapons.cm.decoy - 4); break;
      case "v_weapon_countermeasure_noise_launch": if (w.weapons) w.weapons.cm.noise = Math.max(0, w.weapons.cm.noise - 1); break;
      case "v_weapon_gimbals_state_toggle": if (w.weapons) w.weapons.gimbalsLocked = !w.weapons.gimbalsLocked; break;
      case "v_weapon_staggered_fire_toggle": if (w.weapons) w.weapons.staggered = !w.weapons.staggered; break;
      case "v_shield_reset_level": if (s.shields) { const avg = s.shields.faces.reduce((a, b) => a + b, 0) / 4; s.shields.faces = s.shields.faces.map(() => avg); } break;
      case "v_ifcs_reset_gmeter_max": s.gmax = s.g; break;
      case "v_self_destruct": case "v_eject": return "filtered"; // the demo keeps its ship
      default: break;
    }
    assume(id);
    return null;
  }
  // Toggles the game doesn't report: flipped (or set) on a press, as the core does (PROTOCOL §4).
  function assume(id) {
    const st = byId.get(id)?.state;
    if (!st || !st.assumed) return;
    w.assumed[st.assumed] = "set" in st ? !!st.set : !w.assumed[st.assumed];
  }
  function quantum() {
    const s = w.ship, q = s && s.q;
    if (!q || q.state === "off") return "filtered";
    if (q.state === "idle") {
      if (s.mm !== "nav" || !s.mmReady) return "filtered";
      Object.assign(q, { state: "align", spool: 0, cal: 0, dest: Q_DEST });
      if (w.me) w.me.op = "qnav";
      return null;
    }
    if (q.state === "align") {
      if (q.spool >= 0.999 && q.cal >= 0.999) { Object.assign(q, { state: "travel", eta: Q_ETA, dist: Q_DIST }); sim.travelT = 0; }
      else Object.assign(q, { state: "idle", spool: 0, cal: 0, dest: null });
      return null;
    }
    return "filtered";
  }

  // ---- the story ----
  const story = [
    [6, () => { const p = w.ship.power; p.engines = p.shgen = p.shemit = true; w.assumed["flight-ready"] = true; }],
    [9, () => { w.ship.lights = true; }],
    [11, () => { Object.assign(w.ship.doors, { open: false, locked: true }); }],
    [16, () => { w.ship.landed = false; sim.raltT = 22; }],
    [21, () => deploy("gear", false)],
    [26, () => { sim.raltT = 420; sim.speedT = 120; sim.hdgT = 250; }],
    [31, () => { sim.raltT = 1600; sim.speedT = 230; }],
    [36, () => { Object.assign(w.me.loc, { path: ["Stanton", "ArcCorp"], id: "arccorp", armistice: false }); }],
    [42, () => { sim.space = true; w.ship.lights = false; }],
    [45, () => { setMM("scm"); w.me.op = "combat"; w.ship.power.weapons = true; sim.speedT = 185; w.game.ping = 64; }],
    [48, () => hit(0, 0.34, 0.06)], [49.2, () => hit(0, 0.3, 0.04)], [50.6, () => hit(0, 0.3, 0.05)], [52, () => hit(0, 0.3, 0.03)],
    [55, () => hit(1, 0.28, 0.12)],
    [58, () => { w.ship.ann.misl = 4; w.me.bpm = 128; }],
    [60, () => { w.weapons.cm.decoy -= 4; }], [61.2, () => { w.weapons.cm.noise -= 1; }], [62, () => { w.weapons.cm.decoy -= 2; }],
    [63.5, () => { w.ship.ann.misl = 0; }],
    [64, () => { sim.boostUntil = t + 5; sim.speedT = 330; }],
    [66, () => { hit(2, 0.4, 0.42); w.ship.ann.cool = 4; }],
    [70, () => { w.ship.ann.cool = 3; sim.speedT = 220; }],
    [72, () => { setMM("nav"); w.me.op = "flight"; w.ship.power.weapons = false; }],
    [74, () => { w.ship.hull = 0.38; w.ship.ann.cool = 0; }],
    [76, () => quantum()],
    [85, () => quantum()],
    [112, () => { Object.assign(w.me.loc, { path: ["Stanton", "Crusader", "Seraphim Station"], id: "seraphim", juris: "Crusader Industries", armistice: true }); w.game.ping = 44; }],
    [114, () => { sim.space = false; sim.raltT = 140; sim.speedT = 60; w.ship.alt = 140; w.ship.ralt = 140; w.ship.lights = true; w.me.contract.done = 2; w.me.contract.obj = "Drop off 4 SCU at Seraphim Station, Hangar 04"; }],
    [118, () => deploy("gear", true)],
    [121, () => { sim.raltT = 0.4; sim.speedT = 0; }],
    [132, () => { w.ship.landed = true; w.ship.speed = 0; w.ship.vs = 0; }],
    [134, () => { const p = w.ship.power; p.engines = p.shgen = p.shemit = false; Object.assign(w.ship.doors, { open: true, locked: false }); }],
    [137, () => { w.ship = null; w.weapons = null; Object.assign(w.me, { loco: "foot", role: "", seat: "", op: "", bpm: 82 }); w.me.loc.path = ["Stanton", "Crusader", "Seraphim Station", "Hangar 04"]; w.me.env = { temp: 21, rad: 0, air: true }; }],
  ];
  function hit(face, dmg, hull) {
    const s = w.ship; if (!s) return;
    s.ann.hit = 4; sim.timers.hit = { left: 1.6, fn: () => { s.ann.hit = 0; } };
    s.shields.faces[face] = clamp(s.shields.faces[face] - dmg);
    s.hull = clamp(s.hull - hull);
    sim.regen = 3.5;
  }

  // ---- the continuous world ----
  function tick(dt) {
    const prevT = t;
    if (playing && !fixedScene) {
      t += dt;
      for (const [at, fn] of story) if (at > prevT && at <= t) fn();
      if (t >= LOOP) { restart(0); return; }
      scene = [...SCENES].reverse().find((s) => !s.fixed && t >= s.t - 1)?.id || "hangar";
    }
    for (const k in sim.timers) { const tm = sim.timers[k]; tm.left -= dt; if (tm.left <= 0) { delete sim.timers[k]; tm.fn(); } }
    const s = w.ship, me = w.me, g = w.game;
    const n = (a) => (Math.random() - 0.5) * a;
    if (g && w.link.game === "ingame") { g.fps = clamp(g.fps + n(2), 52, 80); g.sfps = clamp(g.sfps + n(0.6), 18, 32); g.ping = clamp(g.ping + n(1.5), 30, 90); }
    if (me) {
      me.bpm = clamp(lerp(me.bpm, s && s.ann.hit ? 120 : 76, dt * 0.15) + n(0.6), 60, 150);
      me.food = clamp(me.food - dt * 0.00005); me.water = clamp(me.water - dt * 0.00008);
    }
    if (s) {
      const p = s.power, live = p.plants;
      // flight
      if (!s.landed) {
        const a = sim.boostUntil > t ? 60 : 22;
        const dv = clamp(sim.speedT - s.speed, -a * dt, a * dt);
        s.speed = Math.max(0, s.speed + dv);
        if (!sim.space) {
          const prev = s.ralt;
          s.ralt = Math.max(0.4, lerp(s.ralt, sim.raltT, clamp(dt * 0.35)));
          s.vs = lerp(s.vs, (s.ralt - prev) / dt, 0.3);
          s.alt = s.ralt + 108; s.atm = clamp(1.08 - s.alt / 20000, 0, 1.2);
        } else { s.alt = null; s.ralt = 0; s.vs = 0; s.atm = 0; }
        s.g = clamp(1 + Math.abs(dv / dt) / 9.81 * 0.6 + n(0.15), 0, 9);
        s.gmax = Math.max(s.gmax, s.g);
        const dh = ((sim.hdgT - s.hdg + 540) % 360) - 180;
        s.hdg = (s.hdg + clamp(dh, -8 * dt, 8 * dt) + n(0.3) + 360) % 360;
        if (scene === "combat" || scene === "missile") sim.hdgT = (sim.hdgT + 25 * dt) % 360;
        s.h2 = clamp(s.h2 - Math.min(s.speed, 400) * dt * 0.0000012);
      } else { s.speed = 0; s.vs = 0; s.g = 1; }
      // boost
      if (sim.boostUntil > t && s.boost.res > 0.02 && !s.boost.crit) { s.boost.on = true; s.boost.out = 1; s.boost.res = clamp(s.boost.res - dt * 0.2); }
      else { s.boost.on = false; s.boost.out = 0; s.boost.res = clamp(s.boost.res + dt * 0.05); }
      s.boost.crit = s.boost.res < 0.12 || (s.boost.crit && s.boost.res < 0.4);
      // shields
      if (s.shields) {
        const up = live && p.shgen;
        sim.regen = Math.max(0, sim.regen - dt);
        s.shields.faces = s.shields.faces.map((f) => clamp(up ? (sim.regen > 0 ? f : f + dt * 0.07) : f - dt * 0.5));
        s.shields.level = s.shields.faces.reduce((a, b) => a + b, 0) / 4;
      }
      // systems and annunciators
      const armistice = me && me.loc && me.loc.armistice;
      if (w.weapons) for (const wp of w.weapons.list) { wp.powered = live && p.weapons; wp.ready = wp.powered && !armistice && s.mm === "scm" && s.mmReady; }
      s.ann.wpn = live && p.weapons ? (s.ann.wpn >= 2 ? s.ann.wpn : 0) : 1;
      s.ann.thr = live && p.engines ? 0 : 1;
      s.ann.shld = live && p.shgen ? (s.shields && s.shields.faces.some((f) => f < 0.05) ? 3 : 0) : 1;
      s.ann.pwr = live ? 0 : 1;
      s.ann.prox = !s.landed && !sim.space && s.ralt < 12 && s.vs < -0.5 ? 2 : 0;
      // quantum
      const q = s.q;
      if (q) {
        if (q.state === "align") { q.spool = clamp(q.spool + dt / 3.5); q.cal = clamp(q.cal + dt / (q.spool > 0.25 ? 5 : 20)); }
        else if (q.state === "travel") {
          sim.travelT += dt;
          const k = clamp(sim.travelT / Q_ETA);
          q.eta = Math.max(0, Q_ETA - sim.travelT);
          q.dist = Q_DIST * (1 - (k * k * (3 - 2 * k)));
          s.speed = q.eta > 0 ? 0.2 * 299792458 * Math.sin(Math.PI * k) + 1000 : 200;
          s.qt = clamp(s.qt - dt * 0.004);
          if (q.eta <= 0) {
            Object.assign(q, { state: "cool", spool: 0, cal: 0, eta: null, dist: null, dest: null });
            s.speed = 180; sim.speedT = 160;
            if (me) me.op = "flight";
            after("qcool", 5, () => { q.state = "idle"; });
          }
        } else if (q.state !== "align") { q.spool = clamp(q.spool - dt * 0.5); q.cal = clamp(q.cal - dt * 0.5); }
      }
    }
    flush();
  }

  function flush() {
    const now = Date.now();
    const flat = flatten(w), d = {};
    let any = false;
    for (const p in flat) if (flat[p] !== last[p]) { d[p] = typeof flat[p] === "string" && flat[p][0] === "[" ? JSON.parse(flat[p]) : flat[p]; any = true; }
    for (const p in last) {
      if (p in flat) continue;
      // the highest ancestor that is gone
      const keys = p.split("."); let cut = p;
      for (let i = 1; i <= keys.length; i++) { const sub = keys.slice(0, i).join("."); const v = getP(w, sub); if (v == null || typeof v !== "object") { cut = sub; break; } }
      if (!(cut in flat)) { d[cut] = null; any = true; }
    }
    last = flat;
    if (open && any) send({ t: "p", d: roundAll(d) });
    for (const a of evalr.step(w, now)) if (open) send({ t: "alert", a });
  }
  // Analog values travel rounded, as the core sends them.
  function roundAll(d) {
    for (const k in d) if (typeof d[k] === "number" && !Number.isInteger(d[k])) d[k] = Math.round(d[k] * 1000) / 1000;
    return d;
  }

  function restart(toT) {
    w = baseWorld(Date.now()); resetSim(); t = 0; fixedScene = null;
    // fast-forward the story to toT without sending anything
    const wasOpen = open; open = false;
    while (t < toT) {
      const prevT = t; t += DT;
      for (const [at, fn] of story) if (at > prevT && at <= t) fn();
      const p = playing; playing = false; tick(DT); playing = p;
    }
    scene = [...SCENES].reverse().find((s) => !s.fixed && t >= s.t - 1)?.id || "hangar";
    evalr.reset();
    open = wasOpen;
    if (open) { last = flatten(w); send({ t: "snap", s: structuredClone(w), alerts: [] }); evalr.step(w, Date.now()); for (const a of evalr.active()) send({ t: "alert", a }); }
    else last = flatten(w);
    ev.emit("scene", scene);
  }

  function fixed(id) {
    restart(0);
    fixedScene = id; scene = id;
    const now = Date.now();
    if (id === "offline") {
      w = { link: { game: "offline", telemetry: "off", actions: false, keys: true, focus: false, channel: null, version: null }, game: null, me: null, ship: null, weapons: null, assumed: {} };
    } else if (id === "keys") {
      w = { link: { game: "ingame", telemetry: "disabled", actions: false, keys: true, focus: true, channel: "LIVE", version: "4.10.3" }, game: null, me: null, ship: null, weapons: null, assumed: {} };
    } else {
      w = baseWorld(now);
      const s = w.ship;
      Object.assign(s, { landed: false, gear: "up", speed: 4, ralt: 24, alt: 1180, vs: 0, lights: true });
      Object.assign(s.power, { engines: true, shgen: true, shemit: true });
      s.shields.faces = [0.92, 0.9, 0.94, 0.93]; s.shields.level = 0.92;
      Object.assign(s.doors, { open: false, locked: true });
      s.ann.wpn = 1; s.ann.thr = 0; s.ann.shld = 0;
      sim.raltT = 24; sim.speedT = 4;
      w.me.loc = { path: ["Stanton", "Hurston", "Aberdeen"], id: "aberdeen", juris: "Hurston Dynamics", armistice: false };
      if (id === "mining") {
        Object.assign(s, { name: "MISC Prospector", cls: "MISC_Prospector", mfr: "Musashi Industrial & Starflight Concern", vtol: null, doors: { open: false, locked: true } });
        w.me.op = "mining"; w.weapons = weaponsFor("prospector");
        w.me.env = { temp: 182, rad: 0.04, air: false };
      } else if (id === "salvage") {
        Object.assign(s, { name: "Drake Vulture", cls: "DRAK_Vulture", vtol: null, alt: null, ralt: 0, speed: 1 });
        sim.space = true; w.me.op = "salvage";
        w.me.loc = { path: ["Stanton", "Crusader", "Yela"], id: "yela", juris: "Crusader Industries", armistice: false };
      } else if (id === "gunner") {
        Object.assign(w.me, { role: "gunner", seat: "Remote Turret", op: "turret" });
        s.mm = "scm"; s.power.weapons = true; sim.space = true; s.alt = null;
      } else if (id === "noquantum") {
        // a ship without a quantum drive: no q, no quantum fuel; master mode stays in SCM
        Object.assign(s, { name: "Pitbull", cls: "Pitbull", mm: "scm", q: null, qt: null, vtol: null });
      } else if (id === "actionsoff") {
        // the game's Game Telemetry Actions option off: telemetry is live, presses go by keys
        Object.assign(w.link, { actions: false, actionsOff: "game" });
      } else if (id === "eva") {
        w.ship = null; w.weapons = null;
        Object.assign(w.me, { loco: "eva", role: "", seat: "", op: "", pres: 0, grav: 0, o2: 0.86, env: { temp: -235, rad: 0.08, air: false } });
        w.me.loc = { path: ["Stanton", "Crusader", "Yela"], id: "yela", juris: "Crusader Industries", armistice: false };
      }
    }
    last = {};
    if (open) send({ t: "snap", s: structuredClone(w), alerts: [] });
    last = flatten(w);
    evalr.reset();
    ev.emit("scene", scene);
  }

  function start() {
    const want = params.get("demo");
    const sc = SCENES.find((s) => s.id === want);
    if (sc && sc.fixed) fixed(sc.id); else restart(sc ? sc.t : 0);
    clearInterval(timer);
    // a theme card's mini deck is a still picture of the scene: no ticking in the background
    if (!params.has("preview")) timer = setInterval(() => tick(DT), DT * 1000);
  }
  start();

  return {
    on: ev.on,
    get state() { return "open"; }, latency: 4, pc: { id: "demo", name: "Demo" },
    send(msg) {
      if (msg.t === "hello") {
        open = true;
        send({ t: "hello", v: 3, core: "demo", pc: { id: "demo", name: "Demo" }, device: { id: "demo-device", name: msg.name } });
        last = flatten(w);
        send({ t: "snap", s: structuredClone(w), alerts: evalr.active() });
        queueMicrotask(() => ev.emit("status", { state: "open", latency: 4, pc: { id: "demo", name: "Demo" } }));
      } else if (msg.t === "act") {
        let err = null;
        if (msg.ph !== "up") { try { err = react(msg.id); } catch { err = "unknown"; } }
        const via = w.link.actions ? "game" : "keys";
        setTimeout(() => { send({ t: "ack", n: msg.n, ok: !err, via, err }); flush(); }, 30 + Math.random() * 25);
      } else if (msg.t === "hb") send({ t: "hb", n: msg.n });
      return true;
    },
    close() { clearInterval(timer); },
    demo: {
      scenes: SCENES.map((s) => s.id),
      get scene() { return scene; },
      get playing() { return playing && !fixedScene; },
      jump(id) { const sc = SCENES.find((s) => s.id === id); if (!sc) return; if (sc.fixed) fixed(id); else { playing = true; restart(sc.t); } },
      setPlaying(on) { if (fixedScene && on) { playing = true; restart(0); return; } playing = on; ev.emit("scene", scene); },
      onScene: (fn) => ev.on("scene", fn),
      /** Story time, for tests. */
      get t() { return t; },
    },
  };
}
