// Deadfront views: countermeasures, weapons, vitals, location, contract, wallet, the key banks
// (actions, emotes, comms, targeting) and the tools (mining, salvage, scanning).
import { bay, cap, lamp, dot, key, fader, readout, meter, guard, levelTone, tx, isLive, shown, fit } from "./parts.js";

export function countermeasures(model, api) {
  const { h, t, fmt, setData } = api;
  const b = bay(api, model, "df-cm");
  const col = (k, label) => {
    const n = readout(api, "cm-n", label);
    const kk = key(api, model, k, { label: t("cm.launch"), cls: "ky-fire" });
    return { n, kk, el: h("div", { class: "cm-col" }, n.el, kk && kk.el) };
  };
  const d = col("decoy", t("cm.decoy")), n = col("noise", t("cm.noise"));
  const panic = key(api, model, "panic", { label: t("cm.panic"), cls: "ky-wide", arm: 450 });
  const misl = lamp(api, tx(api, "missile"), "cm-ml");
  b.body.append(h("div", { class: "cm-cols" }, d.el, n.el), h("div", { class: "cm-foot" }, misl.el, panic && guard(api, panic.el, { cls: "gd-wide" }).el));
  model.on((v0) => {
    const v = isLive(v0) ? v0 : { ...v0, decoy: null, noise: null, missile: false, has: false };
    d.n.set(fmt.count(v.decoy), v.decoy === 0 ? "danger" : v.decoy != null && v.decoy < 5 ? "caution" : null);
    n.n.set(fmt.count(v.noise), v.noise === 0 ? "danger" : null);
    d.kk && d.kk.update({ stateless: true }, ""); n.kk && n.kk.update({ stateless: true }, ""); panic && panic.update({ stateless: true }, tx(api, "holdIt"));
    misl.set(v.has || v.missile ? (v.missile ? "red" : "off") : "unknown", v.missile);
    setData(b.el, "missile", v.missile ? "1" : null);
    b.tag(v.missile ? tx(api, "missile") : "", "danger");
  });
  return b.el;
}

export function weapons(model, api) {
  const { h, t, fmt, setData, setText } = api;
  const b = bay(api, model, "df-wp");
  const preset = h("b", { class: "wp-pre" });
  const cnt = readout(api, "wp-cnt", t("wpn.ready"));
  const list = h("ul", { class: "wp-list" });
  const pwr = key(api, model, "power", { label: t("sys.weapons") });
  const gim = key(api, model, "gimbals");
  const stg = key(api, model, "stagger");
  const pips = key(api, model, "pips");
  const missile = key(api, model, "missile");
  const safe = lamp(api, tx(api, "safe"), "wp-l"), cold = lamp(api, tx(api, "cold"), "wp-l");
  b.body.append(h("div", { class: "wp-head" }, h("span", { class: "wp-pw" }, cap(api, t("wpn.preset")), preset), cnt.el), list,
    h("div", { class: "wp-lamps" }, safe.el, cold.el),
    h("div", { class: "df-kgrid wp-keys" }, pwr && pwr.el, gim && gim.el, stg && stg.el, pips && pips.el, missile && missile.el));
  let sig = "";
  model.on((v0) => {
    const v = isLive(v0) ? v0 : { ...v0, has: false, presetName: null, rows: [], armistice: null, mm: null, power: null, gimbalsLocked: null, staggered: null };
    setText(preset, v.presetName || (v.has || !v.live ? "—" : t("noShip")));
    cnt.set(v.has ? { v: `${v.ready}`, u: "/" + v.total } : null, v.has && v.ready === v.total && v.total ? "ok" : null);
    const s2 = JSON.stringify(v.rows);
    if (s2 !== sig) {
      sig = s2; list.textContent = "";
      for (const r of v.rows) {
        const l = dot(api);
        l.set(r.ready ? "green" : r.powered ? "amber" : r.ready == null ? "unknown" : "off");
        list.append(h("li", { data: { pre: r.inPreset ? "1" : "0" } }, l.el, h("span", { text: r.name }), r.n > 1 ? h("b", { text: "×" + r.n }) : null));
      }
      setData(list, "empty", v.rows.length ? null : "1");
    }
    safe.set(v.armistice == null ? "unknown" : v.armistice ? "green" : "off");
    cold.set(v.mm == null || v.power == null ? "unknown" : v.mm === "nav" && v.power ? "amber" : "off");
    pwr && pwr.update({ on: v.power, known: v.power != null });
    gim && gim.update({ on: v.gimbalsLocked, known: v.gimbalsLocked != null }, v.gimbalsLocked == null ? undefined : t(v.gimbalsLocked ? "w.locked" : "w.free"));
    stg && stg.update({ on: v.staggered, known: v.staggered != null });
    const ps = shown(v, v.act.pips);
    pips && pips.update(ps, ps && ps.on != null ? undefined : "");
    missile && missile.update({ stateless: true }, "");
    setData(b.el, "unknown", v.has ? null : "1");
  });
  return b.el;
}

export function vitals(model, api) {
  const { h, t, fmt, setData, setStyle } = api;
  const b = bay(api, model, "df-vt");
  const hp = meter(api, t("v.hp"), { h: true, mark: 0.35 }), o2 = meter(api, t("v.o2"), { h: true, mark: 0.3 });
  const food = readout(api, "vt-n", t("v.food")), water = readout(api, "vt-n", t("v.water")), bpm = readout(api, "vt-n", t("v.bpm")), temp = readout(api, "vt-n", t("v.temp"));
  const heart = dot(api, "vt-heart");
  bpm.el.append(heart.el);
  const out = readout(api, "vt-n", t("env.temp"));
  const air = lamp(api, tx(api, "air"), "vt-l"), rad = lamp(api, tx(api, "rad"), "vt-l");
  b.body.append(h("div", { class: "vt-big" }, hp.el, o2.el), h("div", { class: "vt-grid" }, food.el, water.el, bpm.el, temp.el),
    h("div", { class: "vt-env" }, out.el, air.el, rad.el));
  model.on((v0) => {
    const v = isLive(v0) ? v0 : { ...v0, has: false, hp: null, o2: null, food: null, water: null, temp: null, bpm: null, dead: false, downed: false, env: {} };
    hp.set(v.hp, fmt.percent(v.hp), levelTone(v.hp, 0.35, 0.6)); o2.set(v.o2, fmt.percent(v.o2), levelTone(v.o2, 0.3, 0.5));
    food.set(fmt.percent(v.food), levelTone(v.food, 0.15, 0.3)); water.set(fmt.percent(v.water), levelTone(v.water, 0.15, 0.3));
    bpm.set(fmt.bpm(v.bpm), v.bpm > 140 ? "caution" : null);
    // a heartbeat, never faster than 2 Hz
    heart.set(v.bpm ? (v.bpm > 140 ? "amber" : "red") : "unknown");
    setStyle(heart.el, "animation-duration", v.bpm ? Math.max(0.5, 60 / v.bpm).toFixed(2) + "s" : "0s");
    temp.set(fmt.temp(v.temp), v.temp != null && (v.temp > 38.5 || v.temp < 35) ? "caution" : null);
    out.set(fmt.temp(v.env && v.env.temp));
    air.set(v.env.air == null ? "unknown" : v.env.air ? "green" : "red", v.env.air === false);
    rad.set(v.env.rad == null ? "unknown" : v.env.rad > 0.2 ? "red" : v.env.rad > 0.05 ? "amber" : "off");
    setData(b.el, "unknown", v.has ? null : "1");
    b.tag(v.dead ? t("empty.dead") : v.downed ? tx(api, "downed") : "", "danger");
  });
  return b.el;
}

export function location(model, api) {
  const { h, t, fmt, setText, setData } = api;
  const b = bay(api, model, "df-lc");
  const path = h("div", { class: "lc-path" });
  const here = h("b", { class: "lc-here" });
  const juris = h("span", { class: "lc-juris" });
  const arm = lamp(api, t("loc.armistice"), "lc-l"), crime = lamp(api, "CrimeStat", "lc-l");
  const cs = readout(api, "lc-cs");
  b.body.append(path, here, juris, h("div", { class: "lc-foot" }, arm.el, crime.el, cs.el));
  let sig = "";
  model.on((v0) => {
    const v = isLive(v0) ? v0 : { ...v0, path: [], here: null, juris: null, armistice: null, crime: null };
    const up = (v.path || []).slice(0, -1);
    if (up.join("|") !== sig) { sig = up.join("|"); path.textContent = ""; up.forEach((x, i) => path.append(h("span", { style: { "--d": i }, text: x }))); }
    setText(here, v.here || t("unknown")); setData(here, "dim", v.here ? null : "1");
    setText(juris, v.juris ? `${t("loc.juris")} · ${v.juris}` : "");
    arm.set(v.armistice == null ? "unknown" : v.armistice ? "green" : "off");
    crime.set(v.crime == null ? "unknown" : v.crime > 0 ? "red" : "off", v.crime > 0);
    cs.set(fmt.count(v.crime), v.crime > 0 ? "danger" : null);
  });
  return b.el;
}

export function contract(model, api) {
  const { h, t, fmt, setText, setData } = api;
  const b = bay(api, model, "df-ct");
  const title = h("b", { class: "ct-t" }), obj = h("span", { class: "ct-o" });
  const steps = h("div", { class: "ct-steps" });
  const left = readout(api, "ct-left", t("c.left"));
  b.body.append(title, obj, h("div", { class: "ct-foot" }, h("span", { class: "ct-pg" }, cap(api, t("c.progress")), steps), left.el));
  let total = -1;
  model.on((v) => {
    setData(b.el, "none", v.has ? null : "1");
    setText(title, v.has ? v.title : t("c.none"));
    setText(obj, v.has ? [v.giver, v.obj].filter(Boolean).join(" — ") : "");
    if ((v.total || 0) !== total) { total = v.total || 0; steps.textContent = ""; for (let i = 0; i < total; i++) steps.append(dot(api, "ct-st").el); }
    [...steps.children].forEach((el, i) => setData(el, "s", i < (v.done || 0) ? "green" : "off"));
    left.set(v.left != null ? fmt.duration(v.left) : null, v.left != null && v.left < 300 ? "caution" : null);
    setData(left.el, "hide", v.has ? null : "1");
    b.tag(v.has && v.left == null ? t("c.noLimit") : "");
  });
  return b.el;
}

export function wallet(model, api) {
  const b = bay(api, model, "df-wl");
  const n = readout(api, "wl-n");
  b.body.append(n.el);
  model.on((v) => n.set(api.fmt.credits(isLive(v) ? v.uec : null)));
  return b.el;
}

/** A bank of illuminated pushbuttons for plain action groups. */
export function bank(model, api) {
  const { h, setData } = api;
  const b = bay(api, model, "df-bank");
  const grid = h("div", { class: "df-kgrid bk-grid" });
  const ks = model.value.items.map((k) => {
    const a = model.actions[k];
    if (!a) return null;
    const x = key(api, model, k, { label: a.short && a.short.length <= 16 ? a.short : a.label });
    if (!x) return null;
    grid.append(a.tone === "danger" ? guard(api, x.el).el : x.el);
    return [k, x];
  }).filter(Boolean);
  setData(grid, "n", String(ks.length));
  b.body.append(grid);
  model.on((v) => { for (const [k, x] of ks) { const st = shown(v, v.act[k]); x.update(st, st && st.known ? undefined : model.actions[k].mode === "hold" ? api.t("hold") : ""); } });
  return b.el;
}

// Paired up/down actions a tool offers become one spring-return fader.
const PAIRS = [["powerUp", "powerDown", "power"], ["spacingUp", "spacingDown", "spacing"], ["focusUp", "focusDown", "focus"]];
/** Mining, salvage, scanning: the mode switch, the big keys, a fader for a paired step, then the rest. */
export function tool(model, api) {
  const { h, t, setData } = api;
  const b = bay(api, model, "df-tool");
  const mode = key(api, model, "mode", { cls: "ky-big" });
  const prim = h("div", { class: "df-kgrid tl-prim" }), rest = h("div", { class: "df-kgrid tl-rest" }), fd = h("div", { class: "tl-fd" });
  const ks = [], faders = [];
  const paired = new Set();
  for (const [up, dn, word] of PAIRS) {
    if (!model.actions[up] || !model.actions[dn]) continue;
    paired.add(up); paired.add(dn);
    const f = fader(api, model, up, dn, { label: tx(api, "f." + word) });
    if (f) { fd.append(f.el); faders.push(f); }
  }
  for (const k of model.value.primary) { if (paired.has(k)) continue; const x = key(api, model, k, { cls: "ky-big" }); if (x) { prim.append(x.el); ks.push(x); } }
  for (const k of model.value.items) {
    if (paired.has(k)) continue;
    const x = key(api, model, k);
    if (!x) continue;
    rest.append(model.actions[k].tone === "danger" ? guard(api, x.el, { cls: "gd-stripes" }).el : x.el); ks.push(x);
  }
  setData(prim, "n", String(prim.children.length));
  setData(rest, "n", String(rest.children.length));
  b.body.append(h("div", { class: "tl-top" }, mode && mode.el), h("div", { class: "tl-main" + (faders.length ? " has-fd" : "") }, h("div", { class: "tl-keys" }, prim, rest), faders.length ? fd : null));
  model.on((v) => {
    mode && mode.update({ on: v.active, known: v.op != null || v.live }, v.active ? t("on") : v.op ? t("op." + v.op) : "");
    for (const x of ks) x.update({ stateless: true }, "");
    for (const f of faders) f.update();
    setData(b.el, "active", v.active ? "1" : null);
  });
  return b.el;
}
export { fit };
