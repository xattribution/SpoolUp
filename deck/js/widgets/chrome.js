// The parts of the deck that stay on every station: the quick bar and the status strip.
// The deck makes one model of each for the whole session (api.chrome); themes draw them in
// their own frame.
import { defineWidget, num, bool } from "./base.js";
import { t } from "../core/i18n.js";
import { LAMPS, lamp, mmOptions } from "./flight.js";

// The operator modes a seat can be in; the quick bar's selector shows them.
export const OPS = [["flight", "v_set_flight_mode"], ["combat", "v_set_guns_mode"], ["missile", "v_set_missile_mode"], ["qnav", "v_set_quantum_mode"],
  ["scan", "v_set_scan_mode"], ["mining", "v_set_mining_mode"], ["salvage", "v_set_salvage_mode"]];

/**
 * The quick bar: what is used all the time, whatever the station. spec: stations.json's
 * `quickbar` {seat: [ids], foot: [ids]}. value.items: the keys for where the player is now
 * (seated or on foot); value.ops: the operator modes (only while seated; NAV-quantum only
 * with a quantum drive); value.mm: the master mode and its positions (only when the ship has
 * one). An operator mode the game hasn't confirmed is never shown as the current one.
 */
defineWidget({
  kind: "quickbar", title: "w.quickbar",
  paths: ["me.loco", "me.op", "me.seat", "ship.mm", "ship.mmReady", "ship.q"],
  actions(spec) {
    const o = {};
    for (const id of [...(spec.seat || []), ...(spec.foot || [])]) o[id] = id;
    for (const [k, id] of OPS) o["op." + k] = id;
    o["mm.nav"] = "v_master_mode_set_nav"; o["mm.scm"] = "v_master_mode_set_scm";
    return o;
  },
  derive(get, spec) {
    const loco = get("me.loco") || null;
    const seated = loco === "seat";
    const items = (seated ? spec.seat : loco ? spec.foot : spec.seat) || [];
    const op = get("me.op");
    const ship = get("ship");
    const noQuantum = ship && get("link.telemetry") === "live" && ship.q == null;
    const mmOpts = seated ? mmOptions(get) : null;
    return {
      loco, seated, items: [...items], seat: get("me.seat") || null,
      op: typeof op === "string" && op ? op : null,
      ops: seated ? OPS.filter(([k]) => !(k === "qnav" && noQuantum)).map(([k]) => ({ key: "op." + k, mode: k, label: t("op." + k), on: op === k })) : [],
      mm: mmOpts && mmOpts.length > 1 ? { cur: get("ship.mm") ?? null, ready: bool(get("ship.mmReady")), options: mmOpts.map((m) => ({ key: "mm." + m, mode: m, label: m.toUpperCase() })) } : null,
    };
  },
  describe: (v) => ({ buttons: v.items, toggles: [...v.ops.map((o) => o.key), ...(v.mm ? v.mm.options.map((o) => o.key) : [])] }),
});

/**
 * The status strip: the ten warning lamps (each a shortcut to the station that deals with
 * it: api.goto(key)), hull, shields and hydrogen at a glance, where the player is (once),
 * armistice and CrimeStat.
 */
defineWidget({
  kind: "strip", title: "w.strip",
  paths: ["ship.ann", "ship.hull", "ship.shields", "ship.h2", "ship.power.shgen", "ship.name", "ship.cls", "me.loc", "me.crime", "me.loco"],
  derive(get) {
    const ann = get("ship.ann"), ship = get("ship"), loc = get("me.loc");
    const path = loc && Array.isArray(loc.path) ? loc.path.filter(Boolean) : [];
    return {
      has: !!ship,
      lamps: LAMPS.map((k) => ({ key: k, label: t("ann." + k), v: ann && typeof ann[k] === "number" ? ann[k] : null, ...lamp(ann ? ann[k] : null) })),
      hasLamps: !!ann,
      hull: num(get("ship.hull")), shields: num(get("ship.shields.level")), hasShields: ship ? ship.shields != null : null,
      shieldsOn: bool(get("ship.power.shgen")), h2: num(get("ship.h2")),
      name: ship ? ship.name || ship.cls || "" : null,
      here: path[path.length - 1] || null, path, armistice: loc ? bool(loc.armistice) : null, crime: num(get("me.crime")),
      loco: get("me.loco") || null,
    };
  },
  describe: (v) => ({ lamps: v.lamps, readouts: [{ label: t("hull"), text: v.hull == null ? "—" : Math.round(v.hull * 100) + "%" }, { label: t("loc.here"), text: v.here || "—" }] }),
});
