// Mining, salvage and scanning. The game reports the operator mode but not the tools'
// readings, so these offer the actions and show whether their mode is active.
import { defineWidget } from "./base.js";
import { t } from "../core/i18n.js";

function tool(kind, op, ids, primary) {
  defineWidget({
    kind, title: "w." + kind,
    paths: ["me.op", "ship.name"],
    actions: (spec) => { const o = {}; for (const [k, id] of Object.entries(spec.actionsByKey || ids)) o[k] = id; return o; },
    derive: (get, spec, model) => ({
      has: get("ship") != null, active: get("me.op") === op, op: get("me.op") || null,
      primary: primary.filter((k) => model.actions[k]), items: Object.keys(model.actions).filter((k) => k !== "mode" && !primary.includes(k)),
    }),
    describe: (v) => ({ readouts: [{ label: t("mode"), text: v.active ? t("op." + op) : t("inactive"), tone: v.active ? "ok" : null }], toggles: ["mode"], buttons: [...v.primary, ...v.items] }),
  });
}

tool("mining", "mining", {
  mode: "v_set_mining_mode", fire: "v_toggle_mining_laser_fire", type: "v_toggle_mining_laser_type",
  powerUp: "v_increase_mining_throttle", powerDown: "v_decrease_mining_throttle",
  m1: "v_mining_use_consumable1", m2: "v_mining_use_consumable2", m3: "v_mining_use_consumable3", jettison: "v_jettison_volatile_cargo",
}, ["fire", "type", "powerUp", "powerDown"]);

tool("salvage", "salvage", {
  mode: "v_set_salvage_mode", fireL: "v_salvage_toggle_fire_left", fireR: "v_salvage_toggle_fire_right",
  focusL: "v_salvage_focus_left", focusAll: "v_salvage_focus_all_heads", focusR: "v_salvage_focus_right",
  spacingUp: "v_salvage_increase_beam_spacing", spacingDown: "v_salvage_decrease_beam_spacing", axis: "v_salvage_toggle_beam_spacing_axis",
  modL: "v_salvage_cycle_modifiers_left", modR: "v_salvage_cycle_modifiers_right", gimbal: "v_salvage_toggle_gimbal_mode", resetGimbal: "v_salvage_reset_gimbal",
}, ["fireL", "fireR", "focusL", "focusAll", "focusR"]);

tool("scanning", "scan", {
  mode: "v_set_scan_mode", ping: "v_invoke_ping", scan: "v_scanning_trigger_scan", focusUp: "v_inc_scan_focus_level", focusDown: "v_dec_scan_focus_level",
}, ["ping", "scan"]);
