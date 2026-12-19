// Plain groups of actions: actions (titled), emotes, comms.
// Emotes may come in groups (spec.groups [{id, label, i18n, actions}]): value.groups lists
// them; a view shows one group at a time (its own choice, which presses nothing). The game
// refuses emotes in a seat: each emote key says why (value.act[k].why).
import { defineWidget } from "./base.js";
import { tr } from "../core/i18n.js";

for (const kind of ["actions", "emotes", "comms"]) {
  defineWidget({
    kind, title: "w." + kind,
    paths: kind === "emotes" ? ["me.loco"] : [],
    actions: (spec) => {
      const o = {};
      for (const id of spec.actions || []) o[id] = id;
      for (const g of spec.groups || []) for (const id of g.actions || []) o[id] = id;
      return o;
    },
    why: kind === "emotes" ? (get) => (get("me.loco") === "seat" ? "seat" : null) : undefined,
    derive: (get, spec, model) => ({
      items: Object.keys(model.actions), seated: get("me.loco") === "seat",
      groups: (spec.groups || []).map((g) => ({ id: g.id, label: tr(g, "label"), items: (g.actions || []).filter((id) => model.actions[id]) })),
    }),
    describe: (v, model) => ({ toggles: v.items.filter((k) => model.actions[k] && v.act[k]?.known), buttons: v.items.filter((k) => !v.act[k]?.known) }),
  });
}
