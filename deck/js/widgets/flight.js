// Flight widgets: preflight, gear, mastermode, instruments, ifcs, status, annunciators.
import { defineWidget, num, bool } from "./base.js";
import * as F from "../core/format.js";
import { t } from "../core/i18n.js";

const DEPLOY = new Set(["up", "down", "lowering", "raising"]);
const dep = (v) => (DEPLOY.has(v) ? v : null);

// Before and after a flight: main power, flight ready, the doors. Flight ready's own state
// isn't reported; the engines' power is, and that is what it switches.
defineWidget({
  kind: "preflight", title: "w.preflight",
  paths: ["ship.power", "ship.doors"],
  actions: () => ({ power: "v_power_toggle", ready: "v_flightready", doors: "v_toggle_all_doors", locks: "v_toggle_all_doorlocks" }),
  derive(get) {
    const p = get("ship.power"), d = get("ship.doors");
    return {
      has: get("ship") != null, plants: p ? bool(p.plants) : null, engines: p ? bool(p.engines) : null,
      hasDoors: get("ship") != null ? d != null : null, open: d ? bool(d.open) : null, locked: d ? bool(d.locked) : null,
    };
  },
  describe: (v) => ({ toggles: ["power", "ready", ...(v.hasDoors === false ? [] : ["doors", "locks"])] }),
});

// The landing request lives in the quick bar (stations.json), so the gear offers what it alone has.
defineWidget({
  kind: "gear", title: "w.gear",
  paths: ["ship.gear", "ship.vtol", "ship.landed", "ship.ralt", "ship.speed", "ship.alt"],
  actions: () => ({ gear: "v_toggle_landing_system", vtol: "v_vtol_toggle", dock: "v_toggle_docking_request" }),
  derive(get) {
    const ship = get("ship");
    return {
      has: !!ship, gear: dep(get("ship.gear")), vtol: dep(get("ship.vtol")), hasVtol: ship ? ship.vtol != null : null,
      landed: bool(get("ship.landed")), ralt: num(get("ship.ralt")), speed: num(get("ship.speed")), nearGround: num(get("ship.alt")) != null,
    };
  },
  describe: (v) => ({
    readouts: [
      { label: t("gear"), text: v.gear ? t("dep." + v.gear) : "—", tone: v.gear === "down" ? "ok" : v.gear && v.gear !== "up" ? "caution" : null },
      ...(v.hasVtol ? [{ label: "VTOL", text: v.vtol ? t("dep." + v.vtol) : "—" }] : []),
      { label: t("ralt"), fmt: F.altitude(v.ralt) },
    ],
    toggles: ["gear", ...(v.hasVtol === false ? [] : ["vtol"])], buttons: ["dock"],
  }),
});

/**
 * Master mode positions the ship has: NAV is for quantum travel, so a ship without a quantum
 * drive shows SCM alone (and NAV only while it is in NAV, to get back). null: not known.
 */
export function mmOptions(get) {
  const ship = get("ship");
  if (!ship || ship.mm === undefined) return null;
  const live = get("link.telemetry") === "live";
  const noQuantum = live && ship.q == null;
  return noQuantum && ship.mm !== "nav" ? ["scm"] : ["nav", "scm"];
}

defineWidget({
  kind: "mastermode", title: "w.mastermode",
  paths: ["ship.mm", "ship.mmReady", "ship.q"],
  actions: () => ({ nav: "v_master_mode_set_nav", scm: "v_master_mode_set_scm" }),
  derive: (get) => ({ has: get("ship") != null && get("ship.mm") !== undefined, mm: get("ship.mm") ?? null, ready: bool(get("ship.mmReady")), options: mmOptions(get) || ["nav", "scm"] }),
  describe: (v) => ({ readouts: [{ label: t("mode"), text: v.mm ? v.mm.toUpperCase() + (v.ready === false ? " …" : "") : "—" }], toggles: v.options }),
});

defineWidget({
  kind: "instruments", title: "w.instruments",
  paths: ["ship.speed", "ship.alt", "ship.ralt", "ship.vs", "ship.hdg", "ship.g", "ship.gmax", "ship.atm", "ship.landed"],
  actions: () => ({ resetG: "v_ifcs_reset_gmeter_max" }),
  derive(get) {
    const alt = num(get("ship.alt"));
    return {
      has: get("ship") != null, speed: num(get("ship.speed")), alt, ralt: num(get("ship.ralt")), vs: num(get("ship.vs")),
      hdg: num(get("ship.hdg")), g: num(get("ship.g")), gmax: num(get("ship.gmax")), atm: num(get("ship.atm")),
      space: get("ship") != null && alt == null, landed: bool(get("ship.landed")),
    };
  },
  describe: (v) => ({
    readouts: [
      { label: t("speed"), fmt: F.speed(v.speed), big: true }, { label: t("alt"), fmt: F.altitude(v.space ? null : v.alt) },
      { label: t("ralt"), fmt: F.altitude(v.space ? null : v.ralt) }, { label: t("vs"), fmt: F.vspeed(v.vs) },
      { label: t("hdg"), fmt: F.heading(v.hdg) }, { label: "G", fmt: F.gforce(v.g) },
    ],
    buttons: ["resetG"],
  }),
});

// IFCS: tri-state (-1 not reported, 0 off, 1 on: the pilot's switch, also while the engines
// are off). Each item names its toggle action. spec.lead: how many items always show; the
// rest sit in a group the view folds (value.more).
const IFCS = [
  ["coupled", "v_ifcs_vector_decoupling_toggle"], ["esp", "v_ifcs_toggle_esp"], ["gsafe", "v_ifcs_toggle_gforce_safety"],
  ["limiter", "v_ifcs_speed_limiter_toggle"], ["prox", "v_ifcs_proximity_assist_toggle"], ["gcomp", "v_ifcs_gravity_compensation_toggle"],
  ["stability", "v_ifcs_stability_toggle"], ["cruise", null], ["wind", "v_ifcs_wind_compensation_toggle"],
  ["command", "v_ifcs_command_toggle"], ["core", "v_ifcs_core_toggle"],
];
const IFCS_DEFAULT = ["coupled", "esp", "gsafe", "limiter", "prox", "cruise"];
defineWidget({
  kind: "ifcs", title: "w.ifcs",
  paths: ["ship.ifcs"],
  actions: (spec) => {
    const o = {};
    const want = spec.items || IFCS_DEFAULT; // offer what it shows, nothing hidden
    for (const [k, id] of IFCS) if (id && want.includes(k)) o[k] = id;
    return o;
  },
  derive(get, spec) {
    const ifcs = get("ship.ifcs");
    const want = spec.items || IFCS_DEFAULT;
    // in the spec's order: the first `lead` are the ones a pilot reaches for
    const items = want.map((k) => IFCS.find(([x]) => x === k)).filter(Boolean).map(([k, id]) => {
      const v = ifcs ? ifcs[k] : null;
      return { key: k, label: t("ifcs." + k), v: v === -1 || v === 0 || v === 1 ? v : null, action: id ? k : null };
    }).filter((i) => i.v !== -1);
    const lead = spec.lead ?? items.length;
    return { has: !!ifcs, items, lead: items.slice(0, lead).map((i) => i.key), more: items.slice(lead).map((i) => i.key) };
  },
  describe: (v) => ({ readouts: v.items.filter((i) => !i.action).map((i) => ({ label: i.label, text: i.v == null ? "—" : i.v ? t("on") : t("off") })), toggles: v.items.filter((i) => i.action).map((i) => i.key) }),
});

defineWidget({
  kind: "status", title: "w.status",
  paths: ["ship.hull", "ship.shields.level", "ship.h2", "ship.qt", "ship.boost", "ship.name", "ship.power.shgen"],
  derive(get) {
    const ship = get("ship");
    return {
      has: !!ship, name: ship ? ship.name || ship.cls || "" : null,
      hull: num(get("ship.hull")), shields: num(get("ship.shields.level")), hasShields: ship ? ship.shields != null : null, shieldsOn: bool(get("ship.power.shgen")),
      h2: num(get("ship.h2")), qt: num(get("ship.qt")), hasQt: ship ? ship.qt != null : null,
      boost: num(get("ship.boost.res")), boosting: bool(get("ship.boost.on")), boostCrit: bool(get("ship.boost.crit")),
    };
  },
  describe: (v) => ({
    readouts: [
      { label: t("hull"), fmt: F.percent(v.hull), ratio: v.hull, tone: v.hull != null && v.hull < 0.3 ? "danger" : null },
      { label: t("shields"), fmt: F.percent(v.shields), ratio: v.shields },
      { label: t("h2"), fmt: F.percent(v.h2), ratio: v.h2, tone: v.h2 != null && v.h2 < 0.15 ? "caution" : null },
      { label: t("qt"), fmt: F.percent(v.qt), ratio: v.qt },
      { label: t("boost"), fmt: F.percent(v.boost), ratio: v.boost, tone: v.boostCrit ? "caution" : null },
    ],
  }),
});

export const LAMPS = ["pwr", "wpn", "thr", "shld", "cool", "qdrv", "radr", "prox", "hit", "misl"];
export { bool, num };
/** Annunciator value → {level: "ok"|"off"|"minor"|"major", flash} (PROTOCOL §4). */
export function lamp(v) {
  if (v == null) return { level: null, flash: false };
  return { level: v === 0 ? "ok" : v === 1 ? "off" : v <= 3 ? "minor" : "major", flash: v === 2 || v === 4 };
}
defineWidget({
  kind: "annunciators", title: "w.annunciators",
  paths: ["ship.ann"],
  derive(get) {
    const ann = get("ship.ann");
    return { has: !!ann, lamps: LAMPS.map((k) => ({ key: k, label: t("ann." + k), v: ann && typeof ann[k] === "number" ? ann[k] : null, ...lamp(ann ? ann[k] : null) })) };
  },
  describe: (v) => ({ lamps: v.lamps }),
});
