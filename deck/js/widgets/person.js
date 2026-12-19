// The player: vitals, location, contract, wallet.
import { defineWidget, num, bool } from "./base.js";
import * as F from "../core/format.js";
import { t } from "../core/i18n.js";

defineWidget({
  kind: "vitals", title: "w.vitals",
  paths: ["me"],
  derive(get) {
    const me = get("me");
    const n = (k) => (me ? num(me[k]) : null);
    const env = me && me.env ? me.env : null;
    return {
      has: !!me, hp: n("hp"), o2: n("o2"), food: n("food"), water: n("water"), temp: n("temp"), bpm: n("bpm"),
      grav: n("grav"), pres: n("pres"), tox: n("tox"), dead: me ? bool(me.dead) : null, downed: me ? bool(me.downed) : null,
      loco: me ? me.loco || null : null,
      env: { temp: env ? num(env.temp) : null, rad: env ? num(env.rad) : null, air: env ? bool(env.air) : null },
      // outside: in EVA, or where the air, the pressure or the gravity isn't a station's or a
      // ship's (a planet or a moon): then pressure, outside temperature, air, radiation and
      // gravity come first
      exposed: !!me && (me.loco === "eva" || (env && env.air === false) || (num(me.pres) != null && me.pres < 0.9) || (num(me.grav) != null && me.grav > 0.02 && me.grav < 0.9) || (env && num(env.rad) > 0.05)),
    };
  },
  describe: (v) => ({
    readouts: [
      { label: t("v.hp"), fmt: F.percent(v.hp), ratio: v.hp, tone: v.hp != null && v.hp < 0.35 ? "danger" : null },
      { label: t("v.o2"), fmt: F.percent(v.o2), ratio: v.o2 }, { label: t("v.food"), fmt: F.percent(v.food), ratio: v.food },
      { label: t("v.water"), fmt: F.percent(v.water), ratio: v.water }, { label: t("v.bpm"), fmt: F.bpm(v.bpm) },
      { label: t("v.temp"), fmt: F.temp(v.temp) }, { label: t("env.temp"), fmt: F.temp(v.env.temp) },
      { label: t("env.air"), text: v.env.air == null ? "—" : v.env.air ? t("env.breathable") : t("env.unbreathable"), tone: v.env.air === false ? "caution" : null },
      { label: t("v.pres"), fmt: F.pressure(v.pres) }, { label: t("v.grav"), fmt: F.gforce(v.grav) },
    ],
  }),
});

defineWidget({
  kind: "location", title: "w.location",
  paths: ["me.loc", "me.crime", "me.loco", "ship.name"],
  derive(get) {
    const loc = get("me.loc");
    const path = loc && Array.isArray(loc.path) ? loc.path.filter(Boolean) : [];
    return {
      has: !!loc && path.length > 0, path, here: path[path.length - 1] || null, system: path[0] || null,
      juris: loc ? loc.juris || null : null, armistice: loc ? bool(loc.armistice) : null, crime: num(get("me.crime")),
    };
  },
  describe: (v) => ({
    readouts: [{ label: t("loc.here"), text: v.here || "—", big: true }, { label: t("loc.path"), text: v.path.slice(0, -1).join(" › ") || "—" },
      { label: t("loc.juris"), text: v.juris || "—" }, { label: t("loc.armistice"), text: v.armistice == null ? "—" : v.armistice ? t("yes") : t("no"), tone: v.armistice ? "ok" : null },
      { label: "CrimeStat", fmt: F.count(v.crime), tone: v.crime > 0 ? "danger" : null }],
  }),
});

defineWidget({
  kind: "contract", title: "w.contract", tick: 1000,
  paths: ["me.contract"],
  derive(get) {
    const c = get("me.contract");
    const ends = c ? num(c.ends) : null;
    return {
      has: !!c, title: c ? c.title || "" : null, giver: c ? c.giver || null : null, obj: c ? c.obj || null : null,
      done: c ? num(c.done) : null, total: c ? num(c.total) : null, ends,
      left: ends != null ? Math.max(0, Math.round((ends - Date.now()) / 1000)) : null,
    };
  },
  describe: (v) => ({
    readouts: v.has ? [{ label: t("c.title"), text: v.title, big: true }, { label: t("c.obj"), text: v.obj || "—" },
      { label: t("c.progress"), text: v.total ? `${v.done} / ${v.total}` : "—", ratio: v.total ? v.done / v.total : null },
      { label: t("c.left"), fmt: F.duration(v.left) }] : [{ label: t("c.none"), text: "—" }],
  }),
});

defineWidget({
  kind: "wallet", title: "w.wallet",
  paths: ["me.uec"],
  derive: (get) => ({ uec: num(get("me.uec")) }),
  describe: (v) => ({ readouts: [{ label: t("wallet"), fmt: F.credits(v.uec), big: true }] }),
});
