// Mining, salvage and scanning, and WORK, which holds the three as tabs. The game reports the
// operator mode but not the tools' readings, so these offer the actions and show whether their
// mode is active.
import { defineWidget } from "./base.js";
import { t } from "../core/i18n.js";

const TOOLS = {
  mining: ["mining", {
    mode: "v_set_mining_mode", fire: "v_toggle_mining_laser_fire", type: "v_toggle_mining_laser_type",
    powerUp: "v_increase_mining_throttle", powerDown: "v_decrease_mining_throttle",
    m1: "v_mining_use_consumable1", m2: "v_mining_use_consumable2", m3: "v_mining_use_consumable3", jettison: "v_jettison_volatile_cargo",
  }, ["fire", "type", "powerUp", "powerDown"]],
  salvage: ["salvage", {
    mode: "v_set_salvage_mode", fireL: "v_salvage_toggle_fire_left", fireR: "v_salvage_toggle_fire_right",
    focusL: "v_salvage_focus_left", focusAll: "v_salvage_focus_all_heads", focusR: "v_salvage_focus_right",
    spacingUp: "v_salvage_increase_beam_spacing", spacingDown: "v_salvage_decrease_beam_spacing", axis: "v_salvage_toggle_beam_spacing_axis",
    modL: "v_salvage_cycle_modifiers_left", modR: "v_salvage_cycle_modifiers_right", gimbal: "v_salvage_toggle_gimbal_mode", resetGimbal: "v_salvage_reset_gimbal",
  }, ["fireL", "fireR", "focusL", "focusAll", "focusR"]],
  scanning: ["scan", {
    mode: "v_set_scan_mode", ping: "v_invoke_ping", scan: "v_scanning_trigger_scan", focusUp: "v_inc_scan_focus_level", focusDown: "v_dec_scan_focus_level",
  }, ["ping", "scan"]],
};
// A compact tool (FIGHT's quick scan) keeps its mode and its primary keys.
const COMPACT = { scanning: ["mode", "ping", "scan"] };

for (const [kind, [op, ids, primary]] of Object.entries(TOOLS)) {
  defineWidget({
    kind, title: "w." + kind,
    paths: ["me.op", "ship.name"],
    actions: (spec) => {
      const o = {};
      const keep = spec.compact && COMPACT[kind];
      for (const [k, id] of Object.entries(spec.actionsByKey || ids)) if (!keep || keep.includes(k)) o[k] = id;
      return o;
    },
    // the game refuses a scan outside scan mode: the key says so
    why: kind === "scanning" ? (get, key) => (key === "scan" && get("me.op") && get("me.op") !== "scan" ? "scan" : null) : undefined,
    derive: (get, spec, model) => ({
      has: get("ship") != null, active: get("me.op") === op, op: get("me.op") || null, compact: !!spec.compact,
      primary: primary.filter((k) => model.actions[k]), items: Object.keys(model.actions).filter((k) => k !== "mode" && !primary.includes(k)),
    }),
    describe: (v) => ({ readouts: [{ label: t("mode"), text: v.active ? t("op." + op) : t("inactive"), tone: v.active ? "ok" : null }], toggles: ["mode"], buttons: [...v.primary, ...v.items] }),
  });
}

/** Which WORK tab an operator mode belongs to. */
export const TAB_OF = { mining: "mining", salvage: "salvage", scan: "scanning" };
export const WORK_TABS = ["mining", "salvage", "scanning"];

/**
 * WORK: mining, salvage and scanning as tabs. The tab follows the operator mode; one the
 * player picks (model.pick, which presses nothing) sticks until the mode changes. The view
 * draws the current tab's tool (api.subModel(tab)).
 */
defineWidget({
  kind: "work", title: "w.work",
  paths: ["me.op"],
  derive(get, spec, model) {
    const op = get("me.op") || null;
    const auto = TAB_OF[op] || null;
    if (model._manual && model._manual.op !== op) model._manual = null;
    const tab = (model._manual && model._manual.tab) || auto || model._last || "mining";
    model._last = tab;
    return { op, tab, auto, manual: !!model._manual, tabs: WORK_TABS.map((k) => ({ key: k, label: t("w." + k), on: k === tab, active: TAB_OF[op] === k })) };
  },
  describe: (v) => ({ readouts: [{ label: t("mode"), text: v.op ? t("op." + v.op) : "—" }] }),
});

/** Pick a WORK tab by hand (navigation only). */
export function pickTab(model, tab) {
  model._manual = { tab, op: model.value.op };
  model.refresh();
}
