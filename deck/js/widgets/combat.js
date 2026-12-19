// Combat widgets: weapons, countermeasures, targeting.
import { defineWidget, num, bool } from "./base.js";
import * as F from "../core/format.js";
import { t } from "../core/i18n.js";

defineWidget({
  kind: "weapons", title: "w.weapons",
  paths: ["weapons", "ship.power.weapons", "ship.mm", "me.loc.armistice"],
  actions: () => ({ power: "v_power_toggle_weapons", gimbals: "v_weapon_gimbals_state_toggle", stagger: "v_weapon_staggered_fire_toggle", pips: "v_weapon_pip_toggle_lead_lag", missile: "v_weapon_launch_missile" }),
  derive(get) {
    const w = get("weapons");
    const list = w && Array.isArray(w.list) ? w.list.map((x) => ({ name: x.name || "", powered: bool(x.powered), ready: bool(x.ready), inPreset: bool(x.inPreset) })) : [];
    // the same gun listed twice reads better as one row ×2
    const rows = [];
    for (const x of list) {
      const r = rows.find((y) => y.name === x.name && y.ready === x.ready && y.powered === x.powered && y.inPreset === x.inPreset);
      if (r) r.n++; else rows.push({ ...x, n: 1 });
    }
    return {
      has: !!w, preset: w ? num(w.preset) : null, presetName: w ? w.presetName || null : null,
      rows, total: list.length, ready: list.filter((x) => x.ready).length, powered: list.filter((x) => x.powered).length,
      gimbalsLocked: w ? bool(w.gimbalsLocked) : null, staggered: w ? bool(w.staggered) : null,
      power: bool(get("ship.power.weapons")), armistice: bool(get("me.loc.armistice")), mm: get("ship.mm") ?? null,
    };
  },
  describe: (v) => ({
    readouts: [{ label: t("wpn.preset"), text: v.presetName || "—" }, { label: t("wpn.ready"), text: v.has ? `${v.ready} / ${v.total}` : "—" }],
    list: v.rows.map((r) => ({ text: (r.n > 1 ? r.n + "× " : "") + r.name, tone: r.ready ? "ok" : r.powered ? "caution" : "dim" })),
    toggles: ["power", "gimbals", "stagger"], buttons: ["pips"],
  }),
});

defineWidget({
  kind: "countermeasures", title: "w.countermeasures",
  paths: ["weapons.cm", "ship.ann.misl"],
  actions: () => ({ decoy: "v_weapon_countermeasure_decoy_launch", noise: "v_weapon_countermeasure_noise_launch", panic: "v_weapon_countermeasure_decoy_launch_panic" }),
  derive(get) {
    const cm = get("weapons.cm");
    const misl = get("ship.ann.misl");
    return { has: !!cm, decoy: cm ? num(cm.decoy) : null, noise: cm ? num(cm.noise) : null, missile: typeof misl === "number" && misl >= 2 };
  },
  describe: (v) => ({ readouts: [{ label: t("cm.decoy"), fmt: F.count(v.decoy), big: true }, { label: t("cm.noise"), fmt: F.count(v.noise), big: true }], buttons: ["decoy", "noise", "panic"] }),
});

defineWidget({
  kind: "targeting", title: "w.targeting",
  actions: (spec) => {
    const ids = spec.actions || ["v_target_cycle_hostile_fwd", "v_target_cycle_hostile_back", "v_target_cycle_attacker_fwd", "v_target_cycle_subitem_fwd", "v_target_cycle_friendly_fwd", "v_target_toggle_pin_index_1", "v_target_unlock", "v_invoke_ping"];
    const o = {}; for (const id of ids) o[id] = id; return o;
  },
  derive: (get, spec, model) => ({ items: Object.keys(model.actions) }),
  describe: (v) => ({ buttons: v.items }),
});
