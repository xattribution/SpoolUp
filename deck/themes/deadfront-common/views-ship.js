// Deadfront views: quantum (the telegraph and its drums, hold-to-commit), power (system switches
// and spring-return assignment faders), shields (the plan and face keys), doors, opmode (a rotary
// selector), emergency (guarded pull handles), perf.
import { bay, cap, lamp, key, fader, rotary, readout, meter, drum, guard, pullHandle, levelTone, tx, isLive, shown, fit, ackFx } from "./parts.js";
import { telegraph, shieldPlan } from "./art.js";
import { SK } from "./skin.js";

const PH = { none: "off", off: "off", idle: "idle", spooling: "spool", ready: "ready", travel: "travel", cool: "cool" };

export function quantum(model, api) {
  const { h, t, fmt, setData, setText, setAttr } = api;
  const b = bay(api, model, "df-q");
  const tg = telegraph(api, SK.id);
  const dest = h("b", { class: "q-dest" }), phase = h("span", { class: "q-phase" });
  const pct = readout(api, "q-pct");
  const eta = drum(api, "q-eta"), dist = drum(api, "q-dist"), distU = h("span", { class: "q-du" });
  const fuel = meter(api, tx(api, "qtFuel"), { h: true, mark: 0.1 });
  // hold the handle to commit: quantum engage is a held action (down, then up after its time)
  const word = h("b", { class: "qe-w" }), sub = h("span", { class: "qe-s" });
  const fill = h("i", { class: "qe-fill" });
  const eng = h("button", { class: "df-qe", type: "button" }, h("span", { class: "qe-cap" }, word, sub), fill);
  if (model.actions.engage) {
    api.bind(eng, {
      mode: "arm", ms: 900, sound: false, haptic: false,
      onArmStart: () => { api.sound("arm"); api.haptic("arm"); },
      onProgress: (p) => api.setStyle(fill, "transform", `scaleX(${p.toFixed(3)})`),
      onFire: () => { api.haptic("armed"); api.sound(next === "jump" ? "qjump" : "armed"); model.commit("engage"); },
      onDone: () => setTimeout(() => api.setStyle(fill, "transform", "scaleX(0)"), 300),
      onCancel: () => api.setStyle(fill, "transform", "scaleX(0)"),
    });
    api.onAck(model.actions.engage.id, (r) => { setData(eng, "err", r.ok ? null : "1"); if (!r.ok) setTimeout(() => setData(eng, "err", null), 2600); });
  }
  const mode = key(api, model, "mode", { label: t("op.qnav") });
  b.body.append(
    h("div", { class: "q-head" }, h("span", { class: "q-dw" }, cap(api, t("q.dest")), dest), phase),
    h("div", { class: "q-mid" }, h("div", { class: "q-tg" }, tg.el, pct.el),
      h("div", { class: "q-read" },
        h("span", { class: "q-box" }, cap(api, t("q.eta")), eta.el),
        h("span", { class: "q-box" }, cap(api, t("q.dist")), h("span", { class: "q-dr" }, dist.el, distU)),
        fuel.el)),
    h("div", { class: "q-foot" }, eng, mode && mode.el));
  let next = null;
  model.on((v0) => {
    const live = isLive(v0);
    const v = live ? v0 : { ...v0, phase: "none", spool: null, cal: null, ready: null, dest: null, eta: null, dist: null, fuel: null, inQnav: null, next: null };
    next = v.next;
    setData(b.el, "phase", v.phase);
    tg.set(PH[v.phase] || "off", v.phase === "travel" ? 1 : v.spool, v.phase === "travel" ? 1 : v.cal, live && v.phase !== "none");
    setText(dest, !live ? tx(api, "noData") : v.dest || (v.phase === "idle" ? t("q.noDest") : "—"));
    setData(dest, "dim", v.dest ? null : "1");
    setText(phase, live ? t("q." + v.phase) : "");
    setData(phase, "tone", v.phase === "ready" ? "ok" : v.phase === "spooling" || v.phase === "cool" ? "caution" : v.phase === "travel" ? "info" : null);
    const sp = v.phase === "travel" ? 1 : v.spool, cl = v.phase === "travel" ? 1 : v.cal;
    pct.set(api.isNum(sp) && v.phase !== "none" ? { v: String(Math.round(Math.min(sp, cl ?? sp) * 100)), u: "%" } : null, v.ready ? "ok" : null);
    const e = v.eta == null ? null : fmt.duration(v.eta);
    eta.set(e ? e.v : "0:00"); setData(eta.el, "unknown", e ? null : "1");
    const d = fmt.distance(v.dist);
    dist.set(d.unknown ? "000" : d.v); setText(distU, d.unknown ? "" : d.u || ""); setData(dist.el, "unknown", d.unknown ? "1" : null);
    fuel.set(v.fuel, fmt.percent(v.fuel), levelTone(v.fuel, 0.1, 0.25));
    const can = !!(v.next && v.next !== "needNav");
    setAttr(eng, "aria-disabled", can || !live ? null : "true");
    setData(eng, "next", v.next || "none");
    setText(word, v.next === "spool" ? tx(api, "spool") : v.next === "cancel" ? tx(api, "cancel") : v.next === "jump" ? tx(api, "engage") : v.next === "needNav" ? tx(api, "navFirst") : live ? t("q." + v.phase) : tx(api, "engage"));
    setText(sub, can || !live ? tx(api, "holdIt") : "");
    mode && mode.update({ on: v.inQnav, known: v.inQnav != null }, v.inQnav ? t("on") : "");
    b.tag("");
  });
  return b.el;
}

/**
 * Power: MAIN POWER and FLIGHT READY, then a column per system: its switch over its assignment
 * fader (one detent up or down is one step; MAX and MIN at the ends of the slot). The game does
 * not report the assignment, so the fader only echoes the step it sent. As a part (FIGHT) only
 * the assignment faders and RESET are there: the switches live on SYSTEMS.
 */
export function power(model, api) {
  const { h, t } = api;
  const assign = model.value.part === "assign";
  const b = bay(api, model, "df-pw" + (assign ? " is-assign" : ""));
  const main = assign ? null : key(api, model, "all", { label: tx(api, "mainPower"), cls: "ky-big" });
  const ready = assign ? null : key(api, model, "ready", { label: t("pw.ready"), cls: "ky-big" });
  const cols = h("div", { class: "pw-cols" });
  const sys = model.value.systems.map((x) => {
    const sw = assign ? null : key(api, model, x.key, { label: x.label });
    const pre = x.key[0];
    const fd = fader(api, model, pre + "Up", pre + "Down", { max: pre + "Max", min: pre + "Min", label: x.label });
    cols.append(h("div", { class: "pw-col" }, sw && sw.el, fd && fd.el));
    return { k: x.key, sw, fd };
  });
  const reset = key(api, model, "reset", { label: t("pw.reset"), cls: "ky-xs" });
  const others = h("div", { class: "pw-oth" });
  const oth = model.value.others.map((o) => { const l = lamp(api, o.label, "pw-o"); others.append(l.el); return l; });
  if (reset) b.el.querySelector(".df-bh").append(reset.el);
  if (assign) b.body.append(cols);
  else b.body.append(h("div", { class: "pw-top" }, main && main.el, ready && ready.el), cols, others);
  model.on((v) => {
    for (const x of sys) {
      const st = v.systems.find((y) => y.key === x.k);
      x.sw && x.sw.update(shown(v, { ...v.act[x.k], on: st.on, known: st.on != null, trans: false }));
      x.fd && x.fd.update();
    }
    main && main.update(shown(v, { on: v.plants, known: v.plants != null }));
    const rs = shown(v, v.act.ready);
    ready && ready.update(rs, rs && rs.on != null ? undefined : "");
    reset && reset.update({ stateless: true }, "");
    v.others.forEach((o, i) => oth[i].set(o.on == null || !isLive(v) ? "unknown" : o.on ? "green" : "white"));
    b.tag(v.has || !v.live ? "" : t("noShip"));
  });
  return b.el;
}

const FACES = ["front", "back", "left", "right"];
export function shields(model, api) {
  const { h, t, fmt, setData } = api;
  const b = bay(api, model, "df-sh");
  const plan = shieldPlan(api);
  const total = readout(api, "sh-tot");
  const faces = FACES.map((k) => {
    const n = readout(api, "sh-n");
    const kk = key(api, model, k, { label: t("face." + k), cls: "ky-s sh-k" });
    const el = h("div", { class: "sh-f sh-f-" + k }, kk && kk.el, n.el);
    return { k, n, kk, el };
  });
  const gen = key(api, model, "power", { label: tx(api, "gen") });
  // the plan in the middle is the RESET key: press the ship to even the faces out
  const ra = model.actions.reset;
  const mid = h(ra ? "button" : "div", { class: "sh-mid" + (ra ? " sh-reset" : ""), type: ra ? "button" : null, "aria-label": ra ? ra.label : null }, plan.el, total.el, ra ? h("b", { class: "sh-rl", text: t("pw.reset") }) : null);
  if (ra) { api.bind(mid, { mode: "tap", onFire: () => model.press("reset") }); ackFx(api, mid, ra.id); }
  const hitL = lamp(api, tx(api, "hit"), "sh-l"), faultL = lamp(api, tx(api, "fault"), "sh-l");
  b.body.append(h("div", { class: "sh-grid" }, faces[0].el, faces[2].el, mid, faces[3].el, faces[1].el),
    h("div", { class: "sh-foot" }, gen && gen.el, hitL.el, faultL.el));
  model.on((v0) => {
    const live = isLive(v0);
    const v = live ? v0 : { ...v0, level: null, faces: (v0.faces || []).map(() => null), hit: false, fault: false, on: null, drop: [] };
    const n = v.count;
    setData(b.el, "faces", String(n));
    total.set(fmt.percent(v.level), levelTone(v.level, 0.25, 0.45));
    plan.set(v.faces, live ? n : (v0.faces || []).length || 4, v.on, v.drop);
    faces.forEach((f, i) => {
      const val = n === 4 || (n === 2 && i < 2) ? v.faces[i] : null;
      setData(f.el, "off", n === 4 || (n === 2 && i < 2) || n === 0 ? null : "1");
      f.n.set(fmt.percent(val), levelTone(val, 0.2, 0.45));
      f.kk && f.kk.update({ stateless: true }, "");
    });
    hitL.set(v.has && live ? (v.hit ? "red" : "off") : "unknown", v.hit);
    faultL.set(v.has && live ? (v.fault ? "red" : "off") : "unknown");
    gen && gen.update({ on: v.on, known: v.on != null });
    b.tag(v.on === false ? t("off") : v.has || !v.live ? "" : t("noShip"), v.on === false ? "caution" : null);
  });
  return b.el;
}

export function doors(model, api) {
  const { h, t } = api;
  const b = bay(api, model);
  const sw = {
    doors: key(api, model, "doors"), locks: key(api, model, "locks"), ports: key(api, model, "ports"), lamp: key(api, model, "lamp"),
  };
  const row = h("div", { class: "df-kgrid dr-sw" });
  for (const k in sw) if (sw[k]) row.append(sw[k].el);
  const all = h("div", { class: "dr-all" });
  const mom = ["open", "close", "lock", "unlock"].map((k) => key(api, model, k, { cls: "ky-s" })).filter(Boolean);
  for (const x of mom) all.append(x.el);
  b.body.append(row, cap(api, tx(api, "allDoors"), "dr-cap"), all);
  model.on((v) => {
    const st = (on, extra) => shown(v, { on, known: on != null, trans: false, ...extra });
    sw.doors && sw.doors.update(st(v.open), v.open == null ? undefined : t(v.open ? "w.open" : "w.closed"), v.open ? "amber" : null);
    sw.locks && sw.locks.update(st(v.locked), v.locked == null ? undefined : t(v.locked ? "w.locked" : "w.unlocked"));
    sw.ports && sw.ports.update(shown(v, v.act.ports), "");
    sw.lamp && sw.lamp.update(shown(v, v.act.lamp || { on: v.lamp, known: v.lamp != null }));
    for (const x of mom) x.update({ stateless: true }, "");
    b.tag(v.has || !v.live ? (v.hasDoors === false && v.has ? "—" : "") : t("noShip"));
  });
  return b.el;
}

/** Operator mode: a rotary selector; tap a legend or turn the knob to it (one press per choice). */
export function opmode(model, api) {
  const { h, t, setData } = api;
  const b = bay(api, model, "df-op");
  const modes = model.value.modes.filter((m) => model.actions[m.key]);
  const n = modes.length;
  const angles = modes.map((_, i) => (n === 1 ? 0 : -120 + (240 * i) / (n - 1)));
  let cur = null, pend = null, timer = 0;
  const rot = rotary(api, modes.map((m) => ({ key: m.key, label: m.label })), angles, (k) => {
    // a set action: the position it already shows still presses (the deck may be behind the game)
    if (k !== cur) { pend = k; clearTimeout(timer); timer = setTimeout(() => { pend = null; rot.set(cur, null); }, 2400); }
    api.sound("detent"); api.haptic("detent"); model.press(k); rot.set(cur, pend);
  }, { cls: "ro-op", label: model.title });
  setData(rot.el, "n", String(n));
  for (const m of modes) api.onAck(model.actions[m.key].id, (r) => { if (!r.ok && pend === m.key) { pend = null; rot.set(cur, null); } });
  const next = key(api, model, "next", { label: tx(api, "cycle"), cls: "ky-s" });
  const seat = h("b", { class: "op-seat" });
  b.body.append(h("div", { class: "op-wrap" }, rot.el), h("div", { class: "op-foot" }, seat, next && next.el));
  model.on((v) => {
    cur = isLive(v) ? v.op : null;
    if (pend && cur === pend) { pend = null; clearTimeout(timer); }
    rot.set(cur, pend);
    next && next.update({ stateless: true }, "");
    api.setText(seat, v.seat || "");
    b.tag(cur || isLive(v) ? "" : t("unknown"));
  });
  return b.el;
}

/** Emergency: each handle sits under its own guard. Lift the guard, then pull the handle down. */
export function emergency(model, api) {
  const { h } = api;
  const b = bay(api, model, "df-em");
  const row = h("div", { class: "em-row" });
  for (const k of ["exit", "eject", "destruct"]) {
    const p = pullHandle(api, model, k);
    if (!p) continue;
    const g = guard(api, p.el, { cls: k === "destruct" ? "gd-stripes" : "" });
    row.append(h("div", { class: "em-c" }, g.el, fit(h("b", { class: "em-l", text: model.actions[k].short }), 8)));
  }
  b.body.append(row);
  return b.el;
}

export function perf(model, api) {
  const { h, t, fmt } = api;
  const b = bay(api, model);
  const cells = [["fps", "FPS", fmt.count], ["sfps", t("perf.sfps"), fmt.count], ["ping", t("perf.ping"), fmt.ms], ["latency", t("perf.deck"), fmt.ms]]
    .map(([k, label, f]) => ({ k, f, n: readout(api, "pf-n", label) }));
  const shard = h("span", { class: "pf-shard" });
  b.body.append(h("div", { class: "pf-grid" }, cells.map((c) => c.n.el)), shard);
  model.on((v) => {
    const L = isLive(v);
    for (const c of cells) c.n.set(c.f(L || c.k === "latency" ? v[c.k] : null), c.k === "ping" && v.ping > 250 ? "caution" : c.k === "fps" && v.fps < 25 ? "caution" : null);
    api.setText(shard, [v.shard, v.channel, v.version].filter(Boolean).join("  ·  ") || "—");
  });
  return b.el;
}
