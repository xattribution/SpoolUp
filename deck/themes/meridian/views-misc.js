// Meridian views: countermeasures, weapons, vitals, location, contract, wallet, and the
// action grids (actions, emotes, comms, targeting, mining, salvage, scanning).
import { panel, key, bar, num, arc, levelTone } from "./parts.js";

export function countermeasures(model, api) {
  const { h, t, fmt, setData } = api;
  const p = panel(api, model);
  const col = (k, label) => {
    const n = num(api, "cm-n");
    const x = key(api, model, k, { label: t("cm.launch"), cls: "k-launch" });
    return { n, x, el: h("div", { class: "cm-col" }, h("span", { class: "cm-cap", text: label }), n.el, x && x.el) };
  };
  const d = col("decoy", t("cm.decoy")), n = col("noise", t("cm.noise"));
  const panic = key(api, model, "panic", { label: t("cm.panic"), cls: "k-panic" });
  p.body.append(h("div", { class: "cm-cols" }, d.el, n.el), panic && panic.el);
  model.on((v) => {
    d.n.update(fmt.count(v.decoy), v.decoy === 0 ? "danger" : v.decoy != null && v.decoy < 5 ? "caution" : null);
    n.n.update(fmt.count(v.noise), v.noise === 0 ? "danger" : null);
    d.x && d.x.update(null, ""); n.x && n.x.update(null, ""); panic && panic.update(null, "");
    setData(p.el, "missile", v.missile && v.live ? "1" : null);
  });
  return p.el;
}

export function weapons(model, api) {
  const { h, t, setText, setData } = api;
  const p = panel(api, model);
  const head = h("div", { class: "wp-head" }, h("b", { class: "wp-preset" }), h("span", { class: "wp-count" }));
  const list = h("ul", { class: "wp-list" });
  const note = h("p", { class: "wp-note" });
  const keys = [["power", t("sys.weapons")], ["gimbals", null], ["stagger", null], ["pips", null], ["missile", null]]
    .map(([k, label]) => [k, key(api, model, k, { cls: "k-tile wk-" + k, label: label || undefined })]).filter(([, x]) => x);
  p.body.append(head, list, note, h("div", { class: "wp-keys" }, keys.map(([, x]) => x.el)));
  let sig = "";
  model.on((v) => {
    setText(head.firstChild, v.presetName || (v.has || !v.live ? "—" : t("noShip")));
    setText(head.lastChild, v.has && v.live ? `${v.ready}/${v.total}` : "");
    setData(head.lastChild, "tone", v.has && v.live && v.ready === v.total && v.total ? "ok" : null);
    setData(list, "unknown", v.live ? null : "1");
    const s2 = JSON.stringify(v.rows);
    if (s2 !== sig) {
      sig = s2;
      list.textContent = "";
      for (const r of v.rows) list.append(h("li", { data: { s: r.ready ? "ready" : r.powered ? "powered" : "off", pre: r.inPreset ? "1" : "0" } }, h("i"), h("span", { text: r.name }), r.n > 1 ? h("b", { text: "×" + r.n }) : null));
    }
    setText(note, v.armistice ? t("wpn.safe") : v.mm === "nav" && v.power ? t("wpn.nav") : "");
    for (const [k, x] of keys) {
      if (k === "power") x.update({ on: v.power, known: v.power != null }, v.power == null ? "" : v.power ? t("on") : t("off"));
      else if (k === "gimbals") x.update({ on: v.gimbalsLocked, known: v.gimbalsLocked != null }, v.gimbalsLocked == null ? "" : v.gimbalsLocked ? t("w.locked") : t("w.free"));
      else if (k === "stagger") x.update({ on: v.staggered, known: v.staggered != null }, v.staggered == null ? "" : v.staggered ? t("on") : t("off"));
      else if (k === "pips") { const st = v.act.pips || {}; x.update(st, st.on == null ? "" : api.tt(st.on ? "lag" : "lead")); }
      else x.update(null, "");
    }
  });
  return p.el;
}

export function vitals(model, api) {
  const { h, s, t, fmt, setText, setData, setStyle } = api;
  const p = panel(api, model);
  const ring = (label, cls) => {
    const g = arc(api, 60, 60, 50, -135, 135, cls);
    const n = num(api, "vt-n");
    const el = h("div", { class: "vt-ring" }, s("svg", { viewBox: "0 0 120 120", "aria-hidden": "true" }, g.track, g.fill), h("div", { class: "vt-in" }, n.el, h("span", { class: "vt-cap", text: label })));
    return { g, n, el };
  };
  const hp = ring(t("v.hp"), "vt-hp"), o2 = ring(t("v.o2"), "vt-o2");
  const small = (label) => { const n = num(api), b = bar(api); return { n, b, el: h("div", { class: "vt-s" }, h("span", { class: "vt-cap", text: label }), n.el, b.el) }; };
  const food = small(t("v.food")), water = small(t("v.water"));
  const heart = h("i", { class: "vt-heart" });
  const nB = num(api), nT = num(api), nE = num(api);
  const air = h("span", { class: "vt-chip" });
  const rad = h("span", { class: "vt-chip" });
  p.body.append(
    h("div", { class: "vt-rings" }, hp.el, o2.el),
    h("div", { class: "vt-grid" }, food.el, water.el,
      h("div", { class: "vt-s" }, h("span", { class: "vt-cap", text: t("v.bpm") }), h("div", { class: "vt-hr" }, heart, nB.el)),
      h("div", { class: "vt-s" }, h("span", { class: "vt-cap", text: t("v.temp") }), nT.el)),
    h("div", { class: "vt-env" }, h("div", { class: "vt-s" }, h("span", { class: "vt-cap", text: t("env.temp") }), nE.el), air, rad));
  model.on((v) => {
    hp.g.set(v.live ? v.hp : null); hp.n.update(fmt.percent(v.hp), levelTone(v.hp, 0.35, 0.6)); setData(hp.g.fill, "tone", levelTone(v.hp, 0.35, 0.6));
    o2.g.set(v.live ? v.o2 : null); o2.n.update(fmt.percent(v.o2), levelTone(v.o2, 0.3, 0.5)); setData(o2.g.fill, "tone", levelTone(v.o2, 0.3, 0.5));
    food.n.update(fmt.percent(v.food), levelTone(v.food, 0.15, 0.3)); food.b.update(v.food, levelTone(v.food, 0.15, 0.3));
    water.n.update(fmt.percent(v.water), levelTone(v.water, 0.15, 0.3)); water.b.update(v.water, levelTone(v.water, 0.15, 0.3));
    nB.update(fmt.bpm(v.bpm), v.bpm > 140 ? "caution" : null);
    // one beat per heartbeat, but never faster than 2 Hz; still while not live
    setStyle(heart, "animation-duration", v.bpm && v.live ? Math.max(0.5, 60 / v.bpm).toFixed(2) + "s" : "0s");
    setData(heart, "off", v.bpm && v.live ? null : "1");
    nT.update(fmt.temp(v.temp), v.temp != null && (v.temp > 38.5 || v.temp < 35) ? "caution" : null);
    nE.update(fmt.temp(v.env.temp));
    setText(air, v.env.air == null || !v.live ? t("env.air") + " —" : v.env.air ? t("env.breathable") : t("env.unbreathable"));
    setData(air, "tone", !v.live ? null : v.env.air === false ? "caution" : v.env.air ? "ok" : null);
    setText(rad, v.env.rad == null ? "" : `${t("env.rad")} ${v.env.rad.toFixed(2)}`);
    setData(rad, "tone", v.env.rad > 0.2 ? "danger" : v.env.rad > 0.05 ? "caution" : null);
    setData(rad, "hide", v.env.rad && v.live ? null : "1");
  });
  return p.el;
}

export function location(model, api) {
  const { h, t, setText, setData } = api;
  const p = panel(api, model);
  // the hierarchy as a short vertical route: system, planet, moon… then where you are
  const crumbs = h("ol", { class: "lc-path" }), here = h("b", { class: "lc-here" }), juris = h("span", { class: "lc-juris" });
  const arm = h("span", { class: "chip" }), crime = h("span", { class: "chip" });
  p.body.append(crumbs, here, juris, h("div", { class: "lc-chips" }, arm, crime));
  let sig = "";
  model.on((v) => {
    const up = v.path.slice(0, -1);
    if (up.join("|") !== sig) { sig = up.join("|"); crumbs.textContent = ""; for (const x of up) crumbs.append(h("li", { text: x })); }
    setText(here, v.here || t("unknown"));
    setData(here, "unknown", v.here && v.live ? null : "1");
    setText(juris, v.juris ? `${t("loc.juris")} · ${v.juris}` : "");
    setText(arm, v.armistice == null ? "" : v.armistice ? t("loc.armistice") : "");
    setData(arm, "tone", v.armistice ? "ok" : null); setData(arm, "hide", v.armistice ? null : "1");
    setText(crime, v.crime > 0 ? `CrimeStat ${v.crime}` : "");
    setData(crime, "tone", v.crime > 0 ? "danger" : null); setData(crime, "hide", v.crime > 0 ? null : "1");
  });
  return p.el;
}

export function contract(model, api) {
  const { h, t, fmt, setText, setData } = api;
  const p = panel(api, model);
  const title = h("b", { class: "ct-title" }), giver = h("span", { class: "ct-giver" }), obj = h("p", { class: "ct-obj" });
  const steps = h("div", { class: "ct-steps" }), left = num(api, "ct-left"), leftCap = h("span", { class: "ct-cap", text: t("c.left") });
  p.body.append(title, giver, obj, h("div", { class: "ct-foot" }, steps, h("div", { class: "ct-time" }, leftCap, left.el)));
  let total = -1;
  model.on((v) => {
    setData(p.el, "none", v.has ? null : "1");
    setText(title, v.has ? v.title : t("c.none"));
    setText(giver, v.giver || "");
    setText(obj, v.obj || "");
    if ((v.total || 0) !== total) { total = v.total || 0; steps.textContent = ""; for (let i = 0; i < total; i++) steps.append(h("i")); }
    [...steps.children].forEach((el, i) => setData(el, "done", i < (v.done || 0) ? "1" : null));
    left.update(v.left != null ? fmt.duration(v.left) : { v: v.has ? "∞" : "", u: "" }, v.left != null && v.left < 300 ? "caution" : null);
    setText(leftCap, v.left != null ? t("c.left") : v.has ? t("c.noLimit") : "");
  });
  return p.el;
}

export function wallet(model, api) {
  const { fmt } = api;
  const p = panel(api, model);
  const n = num(api, "wl-n");
  p.body.append(n.el);
  model.on((v) => n.update(fmt.credits(v.uec)));
  return p.el;
}

/** A grid of keys for plain action groups. */
export function grid(model, api) {
  const { h, setData } = api;
  const p = panel(api, model);
  const box = h("div", { class: "kg" });
  const ks = model.value.items.map((k) => { const a = model.actions[k]; const x = a && key(api, model, k, { label: a.label }); if (x) box.append(x.el); return [k, x]; }).filter(([, x]) => x);
  setData(box, "n", String(ks.length));
  p.body.append(box);
  model.on((v) => { for (const [k, x] of ks) x.update(v.act[k], v.act[k]?.known ? undefined : ""); });
  return p.el;
}

/** Mining, salvage, scanning: the mode, big primary keys, then the rest. */
export function tool(model, api) {
  const { h, t, setData, setText } = api;
  const p = panel(api, model);
  const mode = key(api, model, "mode", { cls: "k-row" });
  const prim = h("div", { class: "tl-prim" }), rest = h("div", { class: "kg" });
  const ks = [];
  const label = (k, max = 15) => { const a = model.actions[k]; return a && (a.label.length <= max || api.lang() !== "en") ? a.label : undefined; };
  for (const k of model.value.primary) { const x = key(api, model, k, { cls: "k-big", label: label(k, model.value.primary.length > 4 ? 12 : 15) }); if (x) { prim.append(x.el); ks.push(x); } }
  for (const k of model.value.items) { const x = key(api, model, k, { label: label(k) }); if (x) { rest.append(x.el); ks.push(x); } }
  setData(prim, "n", String(model.value.primary.length));
  api.setStyle(prim, "--rows", String(model.value.primary.length === 5 ? 2 : Math.ceil(model.value.primary.length / 2)));
  p.body.append(mode && mode.el, prim, rest);
  model.on((v) => {
    mode && mode.update({ on: v.active, known: v.op != null || v.live }, v.active ? t("on") : v.op ? t("op." + v.op) : "");
    for (const x of ks) x.update(null, "");
    const on = v.active && v.live;
    setText(p.meta, on ? t("on") : "");
    setData(p.meta, "tone", on ? "ok" : null);
    setData(p.el, "active", on ? "1" : null);
  });
  return p.el;
}
