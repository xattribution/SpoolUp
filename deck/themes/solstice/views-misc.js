// Solstice views: countermeasures, weapons, vitals, location, contract, wallet, and the tile
// groups (actions, emotes, comms, targeting, mining, salvage, scanning).
import { L, sheet, numeral, hbar, levelTone, toggleRow, tile } from "./parts.js";

export function countermeasures(model, api) {
  const { h, t, fmt, setData } = api;
  const p = sheet(api, model);
  const col = (k, label) => {
    const n = numeral(api, "cm-n");
    const x = tile(api, model, k, { label: t("cm.launch") });
    return { n, x, el: h("div", { class: "cm-col" }, h("span", { class: "so-cap", text: label }), n.el, x && x.el) };
  };
  const d = col("decoy", t("cm.decoy")), n = col("noise", t("cm.noise"));
  const panic = tile(api, model, "panic", { label: t("cm.panic") });
  const pc = h("div", { class: "cm-col cm-panic" }, h("span", { class: "so-cap", text: t("cm.panic") }), h("span", { class: "cm-glyph", "aria-hidden": "true", text: "✳" }), panic && panic.el);
  p.body.append(h("div", { class: "cm-cols" }, d.el, n.el, panic ? pc : null));
  model.on((v) => {
    d.n.update(fmt.count(v.decoy), v.decoy === 0 ? "danger" : v.decoy != null && v.decoy < 5 ? "caution" : null);
    n.n.update(fmt.count(v.noise), v.noise === 0 ? "danger" : null);
    d.x && d.x.update(null); n.x && n.x.update(null); panic && panic.update(null);
    setData(p.el, "missile", v.missile ? "1" : null);
  });
  return p.el;
}

export function weapons(model, api) {
  const { h, t, setText, setData } = api;
  const p = sheet(api, model);
  const preset = h("b", { class: "wp-preset" }), count = numeral(api, "wp-count");
  const list = h("ul", { class: "wp-list" });
  const note = h("p", { class: "wp-note" });
  const power = toggleRow(api, model, "power", { label: t("sys.weapons"), cls: "tg-cell" });
  const gimbals = toggleRow(api, model, "gimbals", { words: [t("w.locked"), t("w.free")], cls: "tg-cell" });
  const stagger = toggleRow(api, model, "stagger", { cls: "tg-cell" });
  const pips = tile(api, model, "pips", { cls: "tl-text" }), missile = tile(api, model, "missile", { cls: "tl-text" });
  p.body.append(
    h("div", { class: "wp-head" }, h("div", null, h("span", { class: "so-cap", text: t("wpn.preset") }), preset), h("div", { class: "wp-ready" }, h("span", { class: "so-cap", text: t("wpn.ready") }), count.el)),
    list, note,
    h("div", { class: "tg-cells" }, power && power.el, gimbals && gimbals.el, stagger && stagger.el),
    h("div", { class: "so-tiles n2" }, pips && pips.el, missile && missile.el));
  let sig = "";
  model.on((v) => {
    setText(preset, v.presetName || (v.has || !v.live ? "—" : t("noShip")));
    count.update(v.has ? { v: `${v.ready}`, u: `/ ${v.total}` } : { v: "—", u: "", unknown: true }, v.has && v.total && v.ready === v.total ? "ok" : null);
    const s2 = JSON.stringify(v.rows);
    if (s2 !== sig) {
      sig = s2; list.textContent = "";
      for (const r of v.rows) list.append(h("li", { data: { s: r.ready ? "ready" : r.powered ? "powered" : "off", pre: r.inPreset ? "1" : "0" } }, h("i"), h("span", { text: r.name }), r.n > 1 ? h("b", { text: "×" + r.n }) : null));
    }
    setText(note, v.armistice ? t("wpn.safe") : v.mm === "nav" && v.power ? t("wpn.nav") : "");
    power && power.update({ ...v.act.power, on: v.power, known: v.power != null });
    gimbals && gimbals.update({ ...v.act.gimbals, on: v.gimbalsLocked, known: v.gimbalsLocked != null });
    stagger && stagger.update({ ...v.act.stagger, on: v.staggered, known: v.staggered != null });
    pips && pips.update(v.act.pips); missile && missile.update(v.act.missile);
    setData(p.el, "none", v.has ? null : "1");
  });
  return p.el;
}

export function vitals(model, api) {
  const { h, t, fmt, setText, setData, setStyle } = api;
  const p = sheet(api, model);
  const big = (label) => { const n = numeral(api, "vt-big"), b = hbar(api); return { n, b, el: h("div", { class: "vt-b" }, h("span", { class: "so-cap", text: label }), n.el, b.el) }; };
  const small = (label) => { const n = numeral(api, "vt-n"), b = hbar(api, "thin"); return { n, b, el: h("div", { class: "vt-s" }, h("span", { class: "so-cap", text: label }), n.el, b.el) }; };
  const hp = big(t("v.hp")), o2 = big(t("v.o2")), food = small(t("v.food")), water = small(t("v.water"));
  const heart = h("i", { class: "vt-heart" });
  const nB = numeral(api, "vt-n"), nT = numeral(api, "vt-n"), nE = numeral(api, "vt-n");
  const air = h("span", { class: "vt-chip" }), rad = h("span", { class: "vt-chip" });
  const state = h("p", { class: "vt-state" });
  p.body.append(
    h("div", { class: "vt-pair" }, hp.el, o2.el),
    h("div", { class: "vt-grid" }, food.el, water.el,
      h("div", { class: "vt-s" }, h("span", { class: "so-cap", text: t("v.bpm") }), h("div", { class: "vt-hr" }, nB.el, heart)),
      h("div", { class: "vt-s" }, h("span", { class: "so-cap", text: t("v.temp") }), nT.el)),
    h("div", { class: "vt-env" }, h("div", { class: "vt-out" }, h("span", { class: "so-cap", text: t("env.temp") }), nE.el), air, rad),
    state);
  model.on((v) => {
    hp.n.update(fmt.percent(v.hp), levelTone(v.hp, 0.35, 0.6)); hp.b.update(v.hp, levelTone(v.hp, 0.35, 0.6));
    o2.n.update(fmt.percent(v.o2), levelTone(v.o2, 0.3, 0.5)); o2.b.update(v.o2, levelTone(v.o2, 0.3, 0.5));
    food.n.update(fmt.percent(v.food), levelTone(v.food, 0.15, 0.3)); food.b.update(v.food, levelTone(v.food, 0.15, 0.3));
    water.n.update(fmt.percent(v.water), levelTone(v.water, 0.15, 0.3)); water.b.update(v.water, levelTone(v.water, 0.15, 0.3));
    nB.update(fmt.bpm(v.bpm), v.bpm > 140 ? "caution" : null);
    // the dot beats with the heart, but never faster than 2 Hz (a racing pulse would strobe)
    setStyle(heart, "animation-duration", v.bpm ? Math.max(0.5, 60 / v.bpm).toFixed(2) + "s" : "0s");
    setData(heart, "on", v.bpm ? "1" : null);
    nT.update(fmt.temp(v.temp), v.temp != null && (v.temp > 38.5 || v.temp < 35) ? "caution" : null);
    nE.update(fmt.temp(v.env.temp));
    setText(air, v.env.air == null ? `${t("env.air")} —` : v.env.air ? t("env.breathable") : t("env.unbreathable"));
    setData(air, "tone", v.env.air === false ? "caution" : v.env.air ? "ok" : null);
    setText(rad, v.env.rad ? `${t("env.rad")} ${v.env.rad.toFixed(2)}` : "");
    setData(rad, "tone", v.env.rad > 0.2 ? "danger" : v.env.rad > 0.05 ? "caution" : null);
    setData(rad, "hide", v.env.rad ? null : "1");
    setText(state, v.dead ? t("empty.dead") : v.downed ? t("downed") === "downed" ? "" : t("downed") : "");
  });
  return p.el;
}

// The location as a travel itinerary: each stop on a hairline, the last one set large.
export function location(model, api) {
  const { h, t, setText, setData } = api;
  const p = sheet(api, model);
  const stops = h("ol", { class: "lc-path" }), here = h("b", { class: "lc-here" });
  const juris = h("span", { class: "lc-juris" }), arm = h("span", { class: "so-chip" }), crime = h("span", { class: "so-chip" });
  p.body.append(h("div", { class: "lc-route" }, stops, h("div", { class: "lc-now" }, h("i", { class: "lc-pin" }), h("span", { class: "so-cap", text: L(api, "here") }), here)),
    h("div", { class: "lc-foot" }, juris, arm, crime));
  let sig = "";
  model.on((v) => {
    const up = v.path.slice(0, -1);
    if (up.join("|") !== sig) { sig = up.join("|"); stops.textContent = ""; for (const x of up) stops.append(h("li", null, h("i"), h("span", { text: x }))); }
    setText(here, v.here || t("unknown"));
    setData(here, "unknown", v.here ? null : "1");
    setText(juris, v.juris ? `${t("loc.juris")} · ${v.juris}` : "");
    setText(arm, v.armistice ? t("loc.armistice") : ""); setData(arm, "tone", v.armistice ? "ok" : null); setData(arm, "hide", v.armistice ? null : "1");
    setText(crime, v.crime > 0 ? `CrimeStat ${v.crime}` : ""); setData(crime, "tone", v.crime > 0 ? "danger" : null); setData(crime, "hide", v.crime > 0 ? null : "1");
  });
  return p.el;
}

export function contract(model, api) {
  const { h, t, fmt, setText, setData } = api;
  const p = sheet(api, model);
  const title = h("b", { class: "ct-title" }), giver = h("span", { class: "ct-giver" }), obj = h("p", { class: "ct-obj" });
  const dots = h("div", { class: "ct-dots" }), left = numeral(api, "ct-left"), leftCap = h("span", { class: "so-cap", text: t("c.left") });
  const prog = h("span", { class: "so-cap ct-prog" });
  p.body.append(giver, title, obj, h("div", { class: "ct-foot" }, h("div", { class: "ct-steps" }, prog, dots), h("div", { class: "ct-time" }, leftCap, left.el)));
  let total = -1;
  model.on((v) => {
    setData(p.el, "none", v.has ? null : "1");
    setText(title, v.has ? v.title : t("c.none"));
    setText(giver, v.giver || "");
    setText(obj, v.obj || "");
    if ((v.total || 0) !== total) { total = v.total || 0; dots.textContent = ""; for (let i = 0; i < total; i++) dots.append(h("i")); }
    [...dots.children].forEach((el, i) => setData(el, "done", i < (v.done || 0) ? "1" : null));
    setText(prog, v.total ? `${t("c.progress")} · ${v.done || 0}/${v.total}` : "");
    left.update(v.left != null ? fmt.duration(v.left) : { v: v.has ? "∞" : "", u: "" }, v.left != null && v.left < 300 ? "caution" : null);
    setText(leftCap, v.left != null ? t("c.left") : v.has ? t("c.noLimit") : "");
  });
  return p.el;
}

export function wallet(model, api) {
  const { h, t, fmt } = api;
  const p = sheet(api, model);
  const n = numeral(api, "wl-n");
  p.body.append(h("span", { class: "so-cap", text: t("wallet") }), n.el);
  model.on((v) => n.update(fmt.credits(v.uec)));
  return p.el;
}

/** Plain action groups: a quiet grid of tiles. */
export function tiles(model, api) {
  const { h, setData } = api;
  const p = sheet(api, model);
  const box = h("div", { class: "so-tiles" });
  const ts = model.value.items.map((k) => { const x = tile(api, model, k, { cls: "tl-row" }); if (x) box.append(x.el); return x; }).filter(Boolean);
  setData(box, "n", String(ts.length));
  setData(p.el, "n", String(ts.length));
  p.body.append(box);
  model.on((v) => { model.value.items.forEach((k, i) => ts[i] && ts[i].update(v.act[k])); });
  return p.el;
}

/** Mining, salvage, scanning: the mode as a slider, large primary tiles, then the rest. */
export function tool(model, api) {
  const { h, t, setData, setText } = api;
  const p = sheet(api, model);
  const mode = toggleRow(api, model, "mode", { label: model.actions.mode ? model.actions.mode.label : model.title, cls: "tg-master" });
  const prim = h("div", { class: "so-tiles tl-prim" }), rest = h("div", { class: "so-tiles" });
  const ts = [];
  for (const k of model.value.primary) { const x = tile(api, model, k, { cls: "tl-big" }); if (x) { prim.append(x.el); ts.push([k, x]); } }
  for (const k of model.value.items) { const x = tile(api, model, k, { cls: "tl-row" }); if (x) { rest.append(x.el); ts.push([k, x]); } }
  setData(prim, "n", String(model.value.primary.length));
  p.body.append(mode && mode.el, prim, rest);
  model.on((v) => {
    mode && mode.update({ ...v.act.mode, on: v.live ? v.active : v.act.mode && v.act.mode.on, known: v.live });
    for (const [k, x] of ts) x.update(v.act[k]);
    setText(p.meta, v.active ? t("on") : v.op ? t("op." + v.op) : "");
    setData(p.el, "active", v.active ? "1" : null);
  });
  return p.el;
}
