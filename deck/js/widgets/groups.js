// Plain groups of actions: actions (titled), emotes, comms.
import { defineWidget } from "./base.js";

for (const kind of ["actions", "emotes", "comms"]) {
  defineWidget({
    kind, title: "w." + kind,
    paths: kind === "emotes" ? ["me.loco"] : [],
    actions: (spec) => { const o = {}; for (const id of spec.actions || []) o[id] = id; return o; },
    derive: (get, spec, model) => ({ items: Object.keys(model.actions), seated: get("me.loco") === "seat" }),
    describe: (v, model) => ({ toggles: v.items.filter((k) => model.actions[k] && v.act[k]?.known), buttons: v.items.filter((k) => !v.act[k]?.known) }),
  });
}
