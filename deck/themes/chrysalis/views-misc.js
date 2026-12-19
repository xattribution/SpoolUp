// Chrysalis views: countermeasures (hives), weapons, vitals (the flower), location (a chain),
// contract, wallet, targeting and emotes (bloom hubs), and the combs for plain action groups
// and the tools (mining, salvage, scanning).
import { cluster, cell, actCell, comb, stage, watch, hub, ackOn, tx, levelTone, HR } from "./parts.js";

/** Countermeasures: two hives; lit cells are what's left, the core launches. Panic is held. */
export function countermeasures(model, api) {
  const { h, s, t, fmt, setData, setText } = api;
  const p = cluster(api, model);
  const st = stage(api, 3.5, 2.05, "cm-stage");
  const SLOTS = 12;
  const hive = (k, label, cx) => {
    const minis = [];
    const g = s("g", { class: "hv-minis" });
    for (let i = 0; i < SLOTS; i++) {
      const [x, y] = api.polar(50, 50, 43, (i / SLOTS) * 360 + 15);
      const pts = Array.from({ length: 6 }, (_, j) => { const a = (j * 60) * Math.PI / 180; return (x + 6 * Math.cos(a)).toFixed(1) + "," + (y + 6 * Math.sin(a)).toFixed(1); }).join(" ");
      const m = s("polygon", { points: pts }); minis.push(m); g.append(m);
    }
    const svg = s("svg", { class: "hv-svg", viewBox: "0 0 100 100", "aria-hidden": "true" }, s("circle", { cx: 50, cy: 50, r: 43, class: "hv-orbit" }), g);
    const c = actCell(api, model, k, { label, icon: false, cls: "hv-core cx-hub" });
    st.add(svg, cx, 0.96, 1.62, 1);
    c && st.add(c.el, cx, 0.96, 0.98);
    return { minis, c, svg, maxSeen: 0 };
  };
  const d = hive("decoy", t("cm.decoy"), 0.88), n = hive("noise", t("cm.noise"), 2.62);
  const panic = actCell(api, model, "panic", { label: t("cm.panic"), guard: { mode: "arm", ms: 900 }, cls: "cx-em cm-panic" });
  panic && st.add(panic.el, 1.75, 1.5, 0.78);
  p.body.append(st.fit);
  // small hives drop the "Launch" word (the core is plainly the button) so the count stays clear
  watch(st.fit, (w, hh) => setData(p.el, "tight", Math.min(w / 3.5, hh / 2.05) < 125 ? "1" : null));
  const paint = (hv, count, tone) => {
    if (count != null) hv.maxSeen = Math.max(hv.maxSeen, count);
    const per = !count || hv.maxSeen <= SLOTS ? 1 : Math.ceil(hv.maxSeen / SLOTS);
    const lit = count == null ? 0 : Math.ceil(count / per);
    hv.minis.forEach((m, i) => setData(m, "on", i < lit ? "1" : null));
    setData(hv.svg, "unk", count == null ? "1" : null);
    setData(hv.svg, "tone", tone);
    if (hv.c) { const f = fmt.count(count); hv.c.set({ st: count == null ? "unk" : count > 0 ? "read" : "off", value: f.v, unit: "", tone, text: t("cm.launch") }); }
    return per;
  };
  model.on((v) => {
    paint(d, v.decoy, v.decoy === 0 ? "danger" : v.decoy != null && v.decoy < 5 ? "caution" : null);
    paint(n, v.noise, v.noise === 0 ? "danger" : null);
    panic && panic.update(null, t("hold"));
    setData(p.el, "missile", v.missile ? "1" : null);
  });
  return p.el;
}

/** Weapons: the preset, each gun as a pip that fills when ready, then the toggles. */
export function weapons(model, api) {
  const { h, t, setText, setData } = api;
  const p = cluster(api, model);
  const name = h("b", { class: "wp-preset" }), count = h("span", { class: "wp-count" });
  const list = h("ul", { class: "wp-list" });
  const note = h("p", { class: "wp-note" });
  const ks = [["power", t("sys.weapons")], ["gimbals", null], ["stagger", null], ["pips", null], ["missile", null]].map(([k, label]) => [k, actCell(api, model, k, label ? { label } : {})]).filter(([, x]) => x);
  const cb = comb(api, ks.map(([, x]) => ({ el: x.el })), { min: 96, max: 5 });
  p.body.append(h("div", { class: "wp-head" }, name, count), list, note, cb.fit);
  let sig = "";
  model.on((v) => {
    setText(name, v.presetName || (v.has || !v.live ? "—" : t("noShip")));
    setText(count, v.has ? `${v.ready}/${v.total}` : "");
    setData(count, "tone", v.has && v.ready === v.total && v.total ? "ok" : null);
    const s2 = JSON.stringify(v.rows);
    if (s2 !== sig) {
      sig = s2;
      list.textContent = "";
      for (const r of v.rows) list.append(h("li", { data: { s: r.ready ? "ready" : r.powered ? "powered" : r.powered === false ? "off" : "unk", pre: r.inPreset ? "1" : "0" } }, h("i"), h("span", { text: r.name }), r.n > 1 ? h("b", { text: "×" + r.n }) : null));
    }
    setText(note, v.armistice ? t("wpn.safe") : v.mm === "nav" && v.power ? t("wpn.nav") : "");
    for (const [k, x] of ks) {
      if (k === "power") x.update({ on: v.power, known: v.power != null }, v.power == null ? "—" : v.power ? t("on") : t("off"));
      else if (k === "gimbals") x.update({ on: v.gimbalsLocked, known: v.gimbalsLocked != null }, v.gimbalsLocked == null ? "—" : v.gimbalsLocked ? t("w.locked") : t("w.free"));
      else if (k === "stagger") x.update({ on: v.staggered, known: v.staggered != null }, v.staggered == null ? "—" : v.staggered ? t("on") : t("off"));
      else x.update(null, "");
    }
  });
  return p.el;
}

/** Vitals: a seven-cell flower. The heart in the middle beats at the real rate. */
export function vitals(model, api) {
  const { t, fmt, setData, setStyle } = api;
  const p = cluster(api, model, "cy-hero");
  const st = stage(api, 2.54, 3 * HR + 0.04, "vt-flower");
  const C = [1.27, 1.5 * HR + 0.02], W = 0.98;
  const mk = (label, cls = "cx-lvl") => cell(api, { label, cls });
  const heart = mk(t("v.bpm"), "cx-heart cx-hub");
  const hp = mk(t("v.hp")), o2 = mk(t("v.o2")), water = mk(t("v.water")), food = mk(t("v.food")), temp = mk(t("v.temp"), "cx-read"), env = mk(t("env.temp"), "cx-read");
  const at = (c, dx, dy) => st.add(c.el, C[0] + dx, C[1] + dy, W);
  at(heart, 0, 0); at(hp, 0, -HR); at(o2, 0.75, -HR / 2); at(water, 0.75, HR / 2); at(temp, 0, HR); at(env, -0.75, HR / 2); at(food, -0.75, -HR / 2);
  p.body.append(st.fit);
  const lvl = (c, v, lo, mid) => { const f = fmt.percent(v); c.set(v == null ? { st: "unk", value: "—", unit: "" } : { st: "lvl", level: v, tone: levelTone(v, lo, mid), value: f.v, unit: f.u }); };
  model.on((v) => {
    lvl(hp, v.hp, 0.35, 0.6); lvl(o2, v.o2, 0.3, 0.5); lvl(food, v.food, 0.15, 0.3); lvl(water, v.water, 0.15, 0.3);
    const b = fmt.bpm(v.bpm);
    heart.set({ st: v.bpm ? "beat" : "unk", value: b.v, unit: "", tone: v.bpm > 140 ? "caution" : null });
    // the real rate, but never flashing faster than twice a second
    setStyle(heart.el, "--beat", v.bpm ? Math.max(0.5, 60 / v.bpm).toFixed(3) + "s" : "0s");
    const tf = fmt.temp(v.temp);
    temp.set({ st: v.temp == null ? "unk" : "read", value: tf.v, unit: tf.u, tone: v.temp != null && (v.temp > 38.5 || v.temp < 35) ? "caution" : null });
    const ef = fmt.temp(v.env.temp);
    const air = v.env.air == null ? "" : v.env.air ? t("env.breathable") : t("env.unbreathable");
    const rad = v.env.rad ? `${t("env.rad")} ${v.env.rad.toFixed(2)}` : "";
    env.set({ st: v.env.temp == null && v.env.air == null ? "unk" : "read", value: ef.v, unit: ef.u, text: rad || air, tone: v.env.rad > 0.2 ? "danger" : v.env.air === false || v.env.rad > 0.05 ? "caution" : null });
    setData(p.el, "down", v.dead ? "dead" : v.downed ? "downed" : null);
  });
  return p.el;
}

/** Location: a chain of linked cells from the system down to where you are. */
export function location(model, api) {
  const { h, t, setText, setData } = api;
  const p = cluster(api, model);
  const chain = h("ol", { class: "lc-chain" }), juris = h("span", { class: "lc-juris" });
  const arm = h("span", { class: "cy-chip", data: { tone: "ok" } }), crime = h("span", { class: "cy-chip", data: { tone: "danger" } });
  p.body.append(chain, h("div", { class: "lc-foot" }, juris, arm, crime));
  let sig = "";
  model.on((v) => {
    const path = v.path.length ? v.path : [];
    const key = path.join("|");
    if (key !== sig) {
      sig = key;
      chain.textContent = "";
      if (!path.length) chain.append(h("li", { data: { unk: "1", here: "1" } }, h("span", { text: t("unknown") })));
      path.forEach((x, i) => chain.append(h("li", { data: { here: i === path.length - 1 ? "1" : null, i: String(i) }, style: { "--i": String(i) } }, h("i"), h("span", { text: x }))));
    }
    setText(juris, v.juris ? `${t("loc.juris")} · ${v.juris}` : "");
    setText(arm, v.armistice ? t("loc.armistice") : ""); setData(arm, "hide", v.armistice ? null : "1");
    setText(crime, v.crime > 0 ? `CrimeStat ${v.crime}` : ""); setData(crime, "hide", v.crime > 0 ? null : "1");
  });
  return p.el;
}

/** Contract: progress as lit cells and a countdown in a cell. */
export function contract(model, api) {
  const { h, t, fmt, setText, setData } = api;
  const p = cluster(api, model);
  const title = h("b", { class: "ct-title" }), giver = h("span", { class: "ct-giver" }), obj = h("p", { class: "ct-obj" });
  const steps = h("div", { class: "ct-steps" });
  const clock = cell(api, { cls: "cx-read ct-clock" });
  p.body.append(h("div", { class: "ct-top" }, h("div", { class: "ct-text" }, title, giver, obj), clock.el), steps);
  let total = -1;
  model.on((v) => {
    setData(p.el, "none", v.has ? null : "1");
    setText(title, v.has ? v.title : t("c.none"));
    setText(giver, v.giver || "");
    setText(obj, v.obj || "");
    if ((v.total || 0) !== total) { total = v.total || 0; steps.textContent = ""; for (let i = 0; i < total; i++) steps.append(h("i")); }
    [...steps.children].forEach((el, i) => setData(el, "done", i < (v.done || 0) ? "1" : null));
    const f = v.left != null ? fmt.duration(v.left) : { v: v.has ? "∞" : "—", u: "" };
    clock.set({ st: v.has ? "read" : "unk", value: f.v, unit: "", label: v.left != null ? t("c.left") : v.has ? t("c.noLimit") : "", tone: v.left != null && v.left < 300 ? "caution" : null });
  });
  return p.el;
}

/** Wallet: the balance in a wide lozenge. */
export function wallet(model, api) {
  const { h, s, fmt, setText, setData } = api;
  const p = cluster(api, model);
  const v = h("b"), u = h("small");
  const el = h("div", { class: "wl-loz" }, s("svg", { viewBox: "0 0 300 100", preserveAspectRatio: "none", "aria-hidden": "true" }, s("path", { d: "M30 3H270L297 50L270 97H30L3 50Z", "vector-effect": "non-scaling-stroke" })), h("span", { class: "wl-n" }, v, u));
  p.body.append(el);
  model.on((x) => { const f = fmt.credits(x.uec); setText(v, f.v); setText(u, f.u || ""); setData(el, "unk", x.uec == null ? "1" : null); });
  return p.el;
}

/** Targeting: the cycles bloom from a hub (a tap takes the first); the rest are cells around it. */
const RING = [[-0.75, -HR / 2], [0.75, -HR / 2], [-0.75, HR / 2], [0.75, HR / 2], [0, -HR], [0, HR]];
export function targeting(model, api) {
  const { t } = api;
  const p = cluster(api, model);
  const keys = model.value.items;
  const cyc = keys.filter((k) => /cycle/.test(k));
  const rest = keys.filter((k) => !cyc.includes(k));
  const hubKeys = cyc.length ? cyc : keys.slice(0, 1);
  const first = model.actions[hubKeys[0]];
  const around = rest.slice(0, 6);
  const used = [[0, 0], ...RING.slice(0, around.length)];
  const minX = Math.min(...used.map((u) => u[0])), maxX = Math.max(...used.map((u) => u[0])), minY = Math.min(...used.map((u) => u[1])), maxY = Math.max(...used.map((u) => u[1]));
  const st = stage(api, maxX - minX + 1.04, maxY - minY + HR + 0.04, "tg-stage");
  const at = (el, x, y) => st.add(el, x - minX + 0.52, y - minY + HR / 2 + 0.02, 0.98);
  const hc = cell(api, { tag: "button", cls: "cx-hub tg-hub", icon: first ? first.icon : null, aria: tx(api, "cycle") });
  at(hc.el, 0, 0);
  if (hubKeys.length > 1) hc.el.title = tx(api, "more");
  if (first) ackOn(api, hc.el, first.id, hc.st);
  hub(api, hc.el, {
    title: tx(api, "cycle"),
    primary: first ? () => { model.press(hubKeys[0]); } : null,
    petals: () => hubKeys.map((k) => ({ key: k, label: model.actions[k].short, icon: model.actions[k].icon, run: () => model.press(k) })),
  });
  // a `hold` action here (ping) is held for as long as the finger stays, like the game's key
  const cs = around.map((k, i) => { const c = actCell(api, model, k);if (c) at(c.el, RING[i][0], RING[i][1]); return c; }).filter(Boolean);
  p.body.append(st.fit);
  model.on((v) => {
    // the seeds at its foot say more blooms on a hold (the words are its tooltip and label)
    hc.set({ st: "off", label: first ? first.short : "", text: "" });
    for (const c of cs) c.update(v.act[c.key], "");
    void t;
  });
  return p.el;
}

/** Emotes: groups of eight bloom from their hubs. */
const GROUPS = { emote_wave: "g1", emote_cheer: "g2", emote_angry: "g3" };
export function emotes(model, api) {
  const { h } = api;
  const p = cluster(api, model);
  const items = model.value.items;
  const size = items.length > 8 ? 8 : items.length || 1;
  const groups = [];
  for (let i = 0; i < items.length; i += size) groups.push(items.slice(i, i + size));
  const hubs = groups.map((g) => {
    const a = model.actions[g[0]];
    const name = GROUPS[g[0]] ? tx(api, GROUPS[g[0]]) : a.short + (g.length > 1 ? " …" : "");
    const c = cell(api, { tag: "button", cls: "cx-hub em-hub", icon: a.icon, label: name, aria: name });
    c.set({ st: "off", text: g.map((k) => model.actions[k].short).slice(0, 2).join(" · ") + (g.length > 2 ? "\u00a0…" : "") });
    hub(api, c.el, { title: name, petals: () => g.map((k) => ({ key: k, label: model.actions[k].short, icon: model.actions[k].icon, run: () => model.press(k) })) });
    for (const k of g) ackOn(api, c.el, model.actions[k].id, null);
    return { el: c.el };
  });
  const cb = comb(api, hubs, { min: 150, max: 3, cls: "em-comb" });
  p.body.append(cb.fit, h("span", { class: "cy-tip", text: tx(api, "slide") }));
  return p.el;
}

/** Plain action groups (actions, comms): a comb of cells. */
export function grid(model, api) {
  const p = cluster(api, model);
  const cs = model.value.items.map((k) => actCell(api, model, k, { label: model.actions[k] && model.actions[k].label.length <= 16 ? model.actions[k].label : undefined })).filter(Boolean);
  const cb = comb(api, cs.map((c) => ({ el: c.el })), { min: 104, max: 5 });
  p.body.append(cb.fit);
  model.on((v) => { for (const c of cs) c.update(v.act[c.key], v.act[c.key] && v.act[c.key].known ? (v.act[c.key].on ? api.t("on") : api.t("off")) : ""); });
  return p.el;
}

/** Mining, salvage, scanning: the mode cell and the primary actions large, the rest smaller. */
export function tool(model, api) {
  const { t, setData, setText } = api;
  const p = cluster(api, model, "cy-hero");
  const label = (k, max = 15) => { const a = model.actions[k]; return a && (a.label.length <= max || api.lang() !== "en") ? a.label : undefined; };
  const mode = actCell(api, model, "mode", { cls: "tl-mode" });
  const prim = model.value.primary.map((k) => actCell(api, model, k, { label: label(k) })).filter(Boolean);
  const rest = model.value.items.map((k) => actCell(api, model, k, { label: label(k) })).filter(Boolean);
  const big = comb(api, [mode, ...prim].filter(Boolean).map((c) => ({ el: c.el })), { min: 112, max: 5, cls: "tl-prim" });
  const small = comb(api, rest.map((c) => ({ el: c.el })), { min: 92, max: 6, cls: "tl-rest" });
  p.body.append(big.fit);
  if (rest.length) p.body.append(small.fit);
  model.on((v) => {
    mode && mode.update({ on: v.active, known: v.op != null || v.live }, v.active ? t("on") : v.op ? t("op." + v.op) : "");
    for (const c of [...prim, ...rest]) c.update(null, "");
    setText(p.meta, v.active ? t("on") : "");
    setData(p.meta, "tone", v.active ? "ok" : null);
    setData(p.el, "active", v.active ? "1" : null);
  });
  return p.el;
}
