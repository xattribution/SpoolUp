// Ironclad views: countermeasures, weapons, vitals, location, contract, wallet, and the
// pushbutton banks (actions, emotes, comms, targeting, mining, salvage, scanning).
import { panel, box, seg, lamp, lcd, ladder, toggle, push, guard, levelTone, tx, isLive, shown } from "./parts.js";

export function countermeasures(model, api) {
  const { h, t, fmt, setData } = api;
  const p = panel(api, model);
  const col = (k, label) => {
    const n = seg(api, 2, "cm-n");
    const b = push(api, model, k, { label: t("cm.launch"), cls: "pb-fire" });
    return { n, b, el: h("div", { class: "cm-col" }, box(api, label, "cm-cnt", n.el), b && b.el) };
  };
  const d = col("decoy", t("cm.decoy")), n = col("noise", t("cm.noise"));
  const panic = push(api, model, "panic", { label: t("cm.panic"), cls: "pb-wide pb-panic", arm: 450 });
  const misl = lamp(api);
  p.body.append(h("div", { class: "cm-cols" }, d.el, n.el),
    h("div", { class: "cm-foot" }, h("span", { class: "cm-ml" }, misl.el, h("b", { text: tx(api, "missile") })), panic && guard(api, panic.el, { cls: "gd-wide", label: t("cm.panic") })));
  model.on((v0) => {
    const v = isLive(v0) ? v0 : { ...v0, decoy: null, noise: null, missile: false, has: false };
    d.n.update(fmt.count(v.decoy), v.decoy === 0 ? "danger" : v.decoy != null && v.decoy < 5 ? "caution" : null);
    n.n.update(fmt.count(v.noise), v.noise === 0 ? "danger" : null);
    d.b && d.b.update({ stateless: true }, ""); n.b && n.b.update({ stateless: true }, ""); panic && panic.update({ stateless: true }, "");
    misl.set(v.has || v.missile ? (v.missile ? "danger" : "off") : "unknown", v.missile);
    setData(p.el, "missile", v.missile ? "1" : null);
    p.tag(v.missile ? tx(api, "missile") : "", "danger");
  });
  return p.el;
}

export function weapons(model, api) {
  const { h, t, fmt, setText, setData } = api;
  const p = panel(api, model);
  const preset = lcd(api, "wp-preset");
  const cnt = seg(api, 3, "wp-cnt");
  const list = h("ul", { class: "wp-list" });
  const pwr = toggle(api, model, "power", { label: t("sys.weapons") });
  const gim = toggle(api, model, "gimbals", { on: t("w.locked"), off: t("w.free") });
  const stg = toggle(api, model, "stagger");
  const pips = push(api, model, "pips", { cls: "pb-mini" });
  const missile = push(api, model, "missile", { cls: "pb-mini" });
  const safe = lamp(api), cold = lamp(api);
  p.body.append(h("div", { class: "wp-head" }, preset.el, box(api, t("wpn.ready"), "wp-rd", cnt.el)), list,
    h("div", { class: "wp-sw" }, pwr && pwr.el, gim && gim.el, stg && stg.el,
      h("div", { class: "wp-side" }, h("span", { class: "wp-l" }, safe.el, h("b", { text: tx(api, "safe") })), h("span", { class: "wp-l" }, cold.el, h("b", { text: tx(api, "cold") })), pips && pips.el, missile && missile.el)));
  let sig = "";
  model.on((v0) => {
    const v = isLive(v0) ? v0 : { ...v0, has: false, presetName: null, rows: [], armistice: null, mm: null, power: null, gimbalsLocked: null, staggered: null };
    preset.set(v.presetName || (v.has || !v.live ? "—" : t("noShip")), v.presetName ? null : "dim");
    cnt.update(v.has ? { v: `${v.ready}`, u: "/" + v.total } : fmt.count(null), v.has && v.ready === v.total && v.total ? "ok" : null);
    const s2 = JSON.stringify(v.rows);
    if (s2 !== sig) {
      sig = s2; list.textContent = "";
      for (const r of v.rows) {
        const l = lamp(api);
        l.set(r.ready ? "on" : r.powered ? "caution" : r.ready == null ? "unknown" : "off");
        list.append(h("li", { data: { pre: r.inPreset ? "1" : "0" } }, l.el, h("span", { text: r.name }), r.n > 1 ? h("b", { text: "×" + r.n }) : null));
      }
    }
    safe.set(v.armistice == null ? "unknown" : v.armistice ? "on" : "off");
    cold.set(v.mm == null || v.power == null ? "unknown" : v.mm === "nav" && v.power ? "caution" : "off");
    pwr && pwr.update({ on: v.power, known: v.power != null });
    gim && gim.update({ on: v.gimbalsLocked, known: v.gimbalsLocked != null });
    stg && stg.update({ on: v.staggered, known: v.staggered != null });
    const ps = shown(v, v.act.pips);
    pips && pips.update(ps, ps && ps.on != null ? undefined : "");
    missile && missile.update({ stateless: true }, "");
    setData(p.el, "unknown", v.has ? null : "1");
  });
  return p.el;
}

export function vitals(model, api) {
  const { h, t, fmt, setData, setStyle } = api;
  const p = panel(api, model);
  const big = (label) => { const n = seg(api, 3, "vt-big"), l = ladder(api, 16, "vt-lad"); return { n, l, el: box(api, label, "vt-b", n.el, l.el) }; };
  const hp = big(t("v.hp")), o2 = big(t("v.o2"));
  const small = (label, d = 3) => { const n = seg(api, d, "vt-s"); return { n, el: box(api, label, "vt-sb", n.el) }; };
  const food = small(t("v.food")), water = small(t("v.water")), bpm = small(t("v.bpm")), temp = small(t("v.temp"), 3);
  const heart = lamp(api, "vt-heart");
  bpm.el.append(heart.el);
  const out = small(t("env.temp"), 3);
  const air = lamp(api), rad = lamp(api);
  const radN = h("b", { class: "vt-radn" });
  p.body.append(h("div", { class: "vt-top" }, hp.el, o2.el), h("div", { class: "vt-grid" }, food.el, water.el, bpm.el, temp.el),
    h("div", { class: "vt-env" }, out.el, h("span", { class: "vt-l" }, air.el, h("b", { text: tx(api, "air") })), h("span", { class: "vt-l" }, rad.el, h("b", { text: tx(api, "rad") }), radN)));
  model.on((v0) => {
    const v = isLive(v0) ? v0 : { ...v0, has: false, hp: null, o2: null, food: null, water: null, temp: null, bpm: null, dead: false, downed: false, env: {} };
    const set = (x, r, lo, mid) => { const tone = levelTone(r, lo, mid); x.n.update(fmt.percent(r), tone); x.l && x.l.set(r, tone); };
    set(hp, v.hp, 0.35, 0.6); set(o2, v.o2, 0.3, 0.5);
    food.n.update(fmt.percent(v.food), levelTone(v.food, 0.15, 0.3)); water.n.update(fmt.percent(v.water), levelTone(v.water, 0.15, 0.3));
    bpm.n.update(fmt.bpm(v.bpm), v.bpm > 140 ? "caution" : null);
    // a heartbeat lamp, never faster than 2 Hz
    heart.set(v.bpm ? (v.bpm > 140 ? "caution" : "danger") : "unknown");
    setStyle(heart.el, "animation-duration", v.bpm ? Math.max(0.5, 60 / v.bpm).toFixed(2) + "s" : "0s");
    temp.n.update(fmt.temp(v.temp), v.temp != null && (v.temp > 38.5 || v.temp < 35) ? "caution" : null);
    out.n.update(fmt.temp(v.env && v.env.temp));
    air.set(v.env.air == null ? "unknown" : v.env.air ? "on" : "danger", v.env.air === false);
    rad.set(v.env.rad == null ? "unknown" : v.env.rad > 0.2 ? "danger" : v.env.rad > 0.05 ? "caution" : "off");
    api.setText(radN, v.env.rad ? v.env.rad.toFixed(2) : "");
    setData(p.el, "unknown", v.has ? null : "1");
    p.tag(v.dead ? api.t("empty.dead") : v.downed ? tx(api, "downed") : "", "danger");
  });
  return p.el;
}

export function location(model, api) {
  const { h, t, setData, fmt } = api;
  const p = panel(api, model);
  const lines = h("div", { class: "lc-path" });
  const here = lcd(api, "lc-here");
  const juris = lcd(api, "lc-juris");
  const arm = lamp(api), crime = lamp(api);
  const cs = seg(api, 1, "lc-cs");
  p.body.append(h("div", { class: "lc-scr" }, lines, here.el), juris.el,
    h("div", { class: "lc-foot" }, h("span", { class: "lc-l" }, arm.el, h("b", { text: t("loc.armistice") })), h("span", { class: "lc-l" }, crime.el, h("b", { text: "CrimeStat" }), cs.el)));
  let sig = "";
  model.on((v0) => {
    const v = isLive(v0) ? v0 : { ...v0, path: [], here: null, juris: null, armistice: null, crime: null };
    const up = (v.path || []).slice(0, -1);
    if (up.join("|") !== sig) { sig = up.join("|"); lines.textContent = ""; up.forEach((x, i) => lines.append(h("span", { style: { "--d": i }, text: x }))); }
    here.set(v.here || t("unknown"), v.here ? null : "dim");
    juris.set(v.juris ? `${t("loc.juris")}: ${v.juris}` : "", "dim");
    setData(juris.el, "hide", v.juris ? null : "1");
    arm.set(v.armistice == null ? "unknown" : v.armistice ? "on" : "off");
    crime.set(v.crime == null ? "unknown" : v.crime > 0 ? "danger" : "off", v.crime > 0);
    cs.update(fmt.count(v.crime), v.crime > 0 ? "danger" : null);
  });
  return p.el;
}

export function contract(model, api) {
  const { h, t, fmt, setData } = api;
  const p = panel(api, model);
  const title = lcd(api, "ct-title"), obj = lcd(api, "ct-obj");
  const steps = h("div", { class: "ct-steps" });
  const left = seg(api, 5, "ct-left");
  const leftBox = box(api, t("c.left"), "ct-lb", left.el);
  p.body.append(h("div", { class: "ct-scr" }, title.el, obj.el), h("div", { class: "ct-foot" }, box(api, t("c.progress"), "ct-pb", steps), leftBox));
  let total = -1;
  model.on((v) => {
    setData(p.el, "none", v.has ? null : "1");
    title.set(v.has ? v.title : t("c.none"), v.has ? null : "dim");
    obj.set(v.has ? [v.giver, v.obj].filter(Boolean).join(" — ") : "", "dim");
    if ((v.total || 0) !== total) { total = v.total || 0; steps.textContent = ""; for (let i = 0; i < total; i++) steps.append(lamp(api, "ct-st").el); }
    [...steps.children].forEach((el, i) => setData(el, "s", i < (v.done || 0) ? "on" : "off"));
    left.update(v.left != null ? fmt.duration(v.left) : { v: "--:--", u: "", unknown: true }, v.left != null && v.left < 300 ? "caution" : null);
    setData(leftBox, "hide", v.has ? null : "1");
    p.tag(v.has && v.left == null ? t("c.noLimit") : "");
  });
  return p.el;
}

export function wallet(model, api) {
  const { fmt } = api;
  const p = panel(api, model);
  const n = seg(api, 9, "wl-n");
  p.body.append(n.el);
  model.on((v) => n.update(fmt.credits(isLive(v) ? v.uec : null)));
  return p.el;
}

/** A bank of illuminated pushbuttons for plain action groups. */
export function bank(model, api) {
  const { h, setData } = api;
  const p = panel(api, model);
  const grid = h("div", { class: "pbk" });
  const ks = model.value.items.map((k) => {
    const a = model.actions[k];
    if (!a) return null;
    const x = push(api, model, k, { label: a.short && a.short.length <= 14 ? a.short : a.label, icon: true });
    if (!x) return null;
    grid.append(a.tone === "danger" ? guard(api, x.el, { label: a.short }) : x.el);
    return [k, x];
  }).filter(Boolean);
  setData(grid, "n", String(ks.length));
  p.body.append(grid);
  const ro = new ResizeObserver(() => {
    if (!grid.isConnected) { ro.disconnect(); return; }
    const cols = getComputedStyle(grid).gridTemplateColumns.split(" ").length || 1, rows = Math.ceil(ks.length / cols);
    api.setStyle(grid, "maxHeight", `calc(${rows} * 7.5rem + ${rows - 1} * .55rem)`);
  });
  ro.observe(grid);
  model.on((v) => { for (const [k, x] of ks) { const st = shown(v, v.act[k]); x.update(st, st && st.known ? undefined : model.actions[k].mode === "hold" ? api.t("hold") : ""); } });
  return p.el;
}

/** Mining, salvage, scanning: the mode button, big primary keys, then the rest. */
export function tool(model, api) {
  const { h, t, setData } = api;
  const p = panel(api, model);
  const mode = push(api, model, "mode", { cls: "pb-wide pb-mode" });
  const prim = h("div", { class: "tl-prim" }), rest = h("div", { class: "pbk tl-rest" });
  const ks = [];
  for (const k of model.value.primary) { const x = push(api, model, k, { cls: "pb-big", icon: true }); if (x) { prim.append(x.el); ks.push(x); } }
  for (const k of model.value.items) {
    const x = push(api, model, k, { icon: true });
    if (!x) continue;
    rest.append(model.actions[k].tone === "danger" ? guard(api, x.el, { stripes: true, label: model.actions[k].short }) : x.el); ks.push(x);
  }
  setData(prim, "n", String(model.value.primary.length));
  setData(rest, "n", String(model.value.items.length));
  p.body.append(mode && mode.el, prim, rest);
  model.on((v) => {
    mode && mode.update({ on: v.active, known: v.op != null || v.live }, v.active ? t("on") : v.op ? t("op." + v.op) : "");
    for (const x of ks) x.update({ stateless: true }, "");
    p.tag(v.active ? t("on") : "", "ok");
    setData(p.el, "active", v.active ? "1" : null);
  });
  return p.el;
}
