// Ironclad views: quantum (spool gauge, drum counter, T-handle), power (rockers, assignment),
// shields (LED ladders round a ship plate), doors, opmode (rotary), emergency (guards), perf.
import { panel, box, seg, lamp, lcd, dial, drum, ladder, toggle, rocker, push, guard, rotary, levelTone, tx, isLive, shown } from "./parts.js";

export function quantum(model, api) {
  const { h, t, fmt, setData, setStyle, setText, setAttr } = api;
  const p = panel(api, model);
  const dest = lcd(api, "q-dest");
  const phL = [["spool", "caution"], ["ready", "on"], ["travel", "white"], ["cool", "caution"]].map(([k, tone]) => {
    const l = lamp(api);
    return { k, tone, l, el: h("span", { class: "q-ph" }, l.el, h("b", { text: tx(api, k) })) };
  });
  const steps = []; for (let i = 0; i <= 100; i += 5) steps.push(i);
  const g = dial(api, { cap: t("q.spool").toUpperCase(), unit: "▲ " + t("q.cal").toUpperCase(), n: 3, map: (v) => v / 100, ticks: () => steps, major: (v) => v % 25 === 0, label: String, bands: [[95, 100, "g"]], tell: true, cls: "q-dial" });
  const eta = seg(api, 5, "q-eta");
  const dist = drum(api, "q-drum");
  const distU = h("span", { class: "q-du" });
  const fuel = ladder(api, 12, "q-fuel"), fuelN = seg(api, 3, "q-fueln");
  const read = h("div", { class: "q-read" },
    box(api, tx(api, "eta"), "q-b", eta.el),
    box(api, tx(api, "dist"), "q-b", h("span", { class: "q-dr" }, dist.el, distU)),
    box(api, tx(api, "qt"), "q-b q-fb", fuel.el, fuelN.el));

  // the T-handle: slide it along its track to spool, engage or cancel. That is a confirm-style
  // gesture, so the press is a commit: quantum engage is a held action (down, up after its time).
  const grip = h("span", { class: "th-grip" }, h("i", { class: "th-bar" }), h("b", { class: "th-lg" }));
  const th = h("div", { class: "ic-thandle", role: "button" }, h("span", { class: "th-slot" }), h("span", { class: "th-arw", text: "▸▸▸" }), h("span", { class: "th-stop" }), grip);
  const gest = {
    mode: "slide", dir: "right", dist: 160, sound: false, haptic: false,
    onProgress: (x) => { th.classList.add("is-drag"); setStyle(th, "--p", x.toFixed(3)); },
    onFire: () => { api.haptic("armed"); api.sound(phase === "ready" ? "qjump" : "lever"); model.commit("engage"); },
    onDone: () => { th.classList.remove("is-drag"); setTimeout(() => setStyle(th, "--p", "0"), 380); },
    onCancel: () => { th.classList.remove("is-drag"); setStyle(th, "--p", "0"); },
  };
  th.addEventListener("pointerdown", () => { th.style.setProperty("--tw", th.clientWidth + "px"); gest.dist = Math.max(80, (th.clientWidth - grip.offsetWidth) * 0.92); });
  if (model.actions.engage) {
    api.bind(th, gest);
    api.onAck(model.actions.engage.id, (r) => { setData(th, "err", r.ok ? null : api.t("err." + (r.err || "unknown"))); if (!r.ok) setTimeout(() => setData(th, "err", null), 2600); });
  }
  // the star map and master mode are in the quick bar: the drive keeps its own mode key
  const mode = push(api, model, "mode", { label: t("op.qnav") });
  p.body.append(dest.el, h("div", { class: "q-phs" }, phL.map((x) => x.el)),
    h("div", { class: "q-mid" }, g.el, read), th,
    h("div", { class: "q-acts" }, mode && mode.el));

  let phase = "none";
  model.on((v0) => {
    // stale: the drive's readouts are unknown (the handle still works by keys)
    const v = isLive(v0) ? v0 : { ...v0, phase: "none", spool: null, cal: null, ready: null, dest: null, eta: null, dist: null, fuel: null, inQnav: null };
    phase = v.phase;
    setData(p.el, "phase", v.phase);
    dest.set(!isLive(v0) ? tx(api, "noData") : v.dest || (v.phase === "none" ? t("q.none") : v.phase === "idle" ? t("q.noDest") : t("q." + v.phase)), v.dest ? null : "dim");
    const lit = { spooling: "spool", ready: "ready", travel: "travel", cool: "cool" }[v.phase];
    for (const x of phL) x.l.set(v.phase === "none" ? "unknown" : lit === x.k ? x.tone : "off", lit === x.k && x.k === "spool");
    const sp = v.phase === "travel" ? 1 : v.spool, cal = v.phase === "travel" ? 1 : v.cal;
    g.set((sp ?? 0) * 100); g.tell((cal ?? 0) * 100);
    g.digits.update(api.isNum(sp) && v.phase !== "none" ? { v: String(Math.round(Math.min(sp, cal ?? sp) * 100)), u: "%" } : { v: "—", u: "%", unknown: true }, v.ready ? "ok" : null);
    g.flag(v.phase === "none" ? tx(api, "flagOff") : null);
    eta.update(v.eta == null ? { v: "--:--", u: "", unknown: true } : fmt.duration(v.eta));
    const d = fmt.distance(v.dist);
    dist.set(d.unknown ? "00.0" : d.v); setText(distU, d.unknown ? "" : d.u || "");
    setData(dist.el, "unknown", d.unknown ? "1" : null);
    fuel.set(v.fuel, levelTone(v.fuel, 0.1, 0.25)); fuelN.update(fmt.percent(v.fuel), levelTone(v.fuel, 0.1, 0.25));
    const can = v.next && v.next !== "needNav";
    setAttr(th, "aria-disabled", can ? null : "true");
    setData(th, "next", v.next || "none");
    setText(grip.lastChild, v.next === "spool" ? tx(api, "spool") : v.next === "cancel" ? tx(api, "cancel") : v.next === "jump" ? tx(api, "engage") : v.next === "needNav" ? tx(api, "navFirst") : t("q." + v.phase));
    mode && mode.update({ on: v.inQnav, known: v.inQnav != null }, v.inQnav ? t("on") : "");
    p.tag(v.phase === "spooling" ? t("q.spooling") : v.phase === "ready" ? t("q.ready") : "", v.phase === "ready" ? "ok" : "caution");
  });
  return p.el;
}

/** The assignment: a row per system (MIN, −, LED column, +, MAX) and RESET. The game doesn't report the levels, so the LEDs only echo a step that went through. */
function assignBox(model, api) {
  const { h, t, setData } = api;
  const col = (pre, label) => {
    const leds = h("span", { class: "pa-leds" });
    for (let i = 0; i < 8; i++) leds.append(h("i", { style: { "--i": i } }));
    const up = push(api, model, pre + "Up", { label: "+", cls: "pb-sq" }), dn = push(api, model, pre + "Down", { label: "−", cls: "pb-sq" });
    const mx = push(api, model, pre + "Max", { label: "MAX", cls: "pb-mini" }), mn = push(api, model, pre + "Min", { label: "MIN", cls: "pb-mini" });
    for (const [b, dir] of [[up, "up"], [dn, "down"], [mx, "max"], [mn, "min"]]) {
      if (!b) continue;
      b.update({ stateless: true }, "");
      api.onAck(model.actions[pre + { up: "Up", down: "Down", max: "Max", min: "Min" }[dir]].id, (r) => {
        if (!r.ok) return;
        setData(leds, "chase", null); void leds.offsetWidth; setData(leds, "chase", dir);
      });
    }
    return h("div", { class: "pa-row" }, h("b", { class: "pa-lbl", text: label }), mn && mn.el, dn && dn.el, leds, up && up.el, mx && mx.el);
  };
  const reset = push(api, model, "reset", { label: t("pw.reset"), cls: "pb-mini" });
  reset && reset.update({ stateless: true }, "");
  return { rows: h("div", { class: "pa-rows" }, col("w", t("sys.weapons")), col("e", t("sys.engines")), col("s", t("sys.shields"))), reset };
}

export function power(model, api) {
  if (model.spec.part === "assign") {
    // FIGHT: the assignment alone, RESET in the plate's header
    const p = panel(api, model, "is-assign");
    p.el.querySelector("h2").textContent = api.t("pw.assign");
    const { rows, reset } = assignBox(model, api);
    if (reset) p.el.firstChild.append(reset.el);
    p.body.append(rows);
    return p.el;
  }
  const { h, t, setData } = api;
  const p = panel(api, model);
  const master = rocker(api, model, "all", { label: tx(api, "master"), cls: "rk-big" });
  const ready = push(api, model, "ready", { label: t("pw.ready"), cls: "pb-wide" });
  const sysRow = h("div", { class: "pw-sys" }, master && h("div", { class: "pw-mb" }, guard(api, master.el, { label: t("pw.all") })));
  const sys = model.value.systems.map((x) => { const r = rocker(api, model, x.key, { label: x.label }); if (r) sysRow.append(r.el); return [x.key, r]; }).filter(([, r]) => r);
  const ab = assignBox(model, api);
  const assign = box(api, t("pw.assign"), "pw-as", ab.rows, h("div", { class: "pa-foot" }, ab.reset && ab.reset.el));
  const others = h("div", { class: "pw-oth" });
  const oth = model.value.others.map((o) => { const l = lamp(api); others.append(h("span", { class: "pw-o" }, l.el, h("b", { text: o.label }))); return l; });
  p.body.append(sysRow, ready && ready.el, assign, others);
  model.on((v) => {
    for (const [k, r] of sys) { const st = v.systems.find((y) => y.key === k); r.update(shown(v, { ...v.act[k], on: st.on, known: st.on != null, trans: false })); }
    master && master.update(shown(v, { on: v.plants, known: v.plants != null }));
    const rs = shown(v, v.act.ready);
    ready && ready.update(rs, rs && rs.on != null ? undefined : "");
    v.others.forEach((o, i) => oth[i].set(o.on == null || !isLive(v) ? "unknown" : o.on ? "on" : "off"));
    p.tag(v.has || !v.live ? "" : t("noShip"));
  });
  return p.el;
}

const FACES = ["front", "back", "left", "right"];
export function shields(model, api) {
  const { h, s, t, fmt, setData } = api;
  const p = panel(api, model);
  const faces = FACES.map((k) => {
    const lad = ladder(api, 10, "sh-lad sh-" + k);
    const n = seg(api, 3, "sh-n");
    const b = push(api, model, k, { label: t("face." + k), cls: "pb-mini sh-b" });
    const el = h("div", { class: "sh-face sh-f-" + k }, lad.el, h("div", { class: "sh-fr" }, n.el, b && b.el));
    return { k, lad, n, b, el };
  });
  const plate = h("div", { class: "sh-plate" },
    s("svg", { class: "sh-svg", viewBox: "0 0 120 140", "aria-hidden": "true" },
      s("path", { class: "sh-hull", d: "M60 8 C65 8 68 20 69 34 L71 56 L104 78 L106 96 L72 92 L70 108 L84 122 L83 130 L64 126 L60 134 L56 126 L37 130 L36 122 L50 108 L48 92 L14 96 L16 78 L49 56 L51 34 C52 20 55 8 60 8 Z" }),
      s("path", { class: "sh-det", d: "M60 26 L60 118 M49 56 L71 56 M44 86 L76 86" })),
    h("div", { class: "sh-tot" }));
  const total = seg(api, 3, "sh-total");
  plate.lastChild.append(total.el);
  // the ship plate is a pushbutton: press it to even the faces out (reset); press a face to raise it
  plate.append(h("span", { class: "sh-rst", text: t("pw.reset") }));
  if (model.actions.reset) {
    plate.setAttribute("role", "button"); plate.setAttribute("aria-label", model.actions.reset.label);
    api.bind(plate, { mode: "tap", onFire: () => model.press("reset") });
    api.onAck(model.actions.reset.id, (r) => { setData(plate, "ack", r.ok ? "ok" : "err"); clearTimeout(plate.__t); plate.__t = setTimeout(() => setData(plate, "ack", null), r.ok ? 380 : 2600); });
  }
  const grid = h("div", { class: "sh-grid" }, faces[0].el, faces[2].el, plate, faces[3].el, faces[1].el);
  const pow = toggle(api, model, "power", { label: tx(api, "gen") });
  const reset = null;
  const hitL = lamp(api), faultL = lamp(api);
  grid.append(h("span", { class: "sh-l sh-c1" }, hitL.el, h("b", { text: tx(api, "hit") })), h("span", { class: "sh-l sh-c2" }, faultL.el, h("b", { text: tx(api, "fault") })));
  if (pow) { pow.el.classList.add("sh-c3"); grid.append(pow.el); }
  if (reset) { reset.el.classList.add("sh-c4"); grid.append(reset.el); }
  p.body.append(grid);
  model.on((v0) => {
    const live = isLive(v0);
    const v = live ? v0 : { ...v0, level: null, faces: (v0.faces || []).map(() => null), hit: false, fault: false, on: null, drop: [] };
    const n = v.count;
    setData(p.el, "faces", String(n));
    total.update(fmt.percent(v.level), levelTone(v.level, 0.25, 0.45));
    faces.forEach((f, i) => {
      const val = n === 4 || (n === 2 && i < 2) ? v.faces[i] : n === 1 ? v.faces[0] : null;
      const show = n === 4 || (n === 2 && i < 2) || n === 1;
      setData(f.el, "off", show || n === 0 ? null : "1");
      const tone = levelTone(val, 0.2, 0.45);
      f.lad.set(v.on === false ? 0 : val, tone); f.n.update(fmt.percent(val), tone);
      if (f.b) { setData(f.b.el, "hide", n === 1 ? "1" : null); f.b.update({ stateless: true }, ""); }
      if (v.drop[i]) f.lad.flash();
    });
    hitL.set(v.has && live ? (v.hit ? "danger" : "off") : "unknown", v.hit);
    faultL.set(v.has && live ? (v.fault ? "danger" : "off") : "unknown");
    pow && pow.update({ on: v.on, known: v.on != null });
    reset && reset.update({ stateless: true }, "");
    p.tag(v.on === false ? t("off") : v.has || !v.live ? "" : t("noShip"), v.on === false ? "caution" : null);
  });
  return p.el;
}

export function doors(model, api) {
  const { h, t } = api;
  const p = panel(api, model);
  const sw = {
    doors: toggle(api, model, "doors", { on: t("w.open"), off: t("w.closed") }),
    locks: toggle(api, model, "locks", { on: t("w.locked"), off: t("w.unlocked") }),
    lamp: toggle(api, model, "lamp"),
  };
  const row = h("div", { class: "dr-sw" });
  for (const k in sw) if (sw[k]) row.append(sw[k].el);
  // the port locks' state isn't reported: a pushbutton, no position
  const ports = push(api, model, "ports", { cls: "pb-mini" });
  const all = h("div", { class: "dr-all" });
  if (ports) { ports.update({ stateless: true }, ""); all.append(ports.el); }
  for (const k of ["open", "close", "lock", "unlock"]) { const x = push(api, model, k, { cls: "pb-mini" }); if (x) { x.update({ stateless: true }, ""); all.append(x.el); } }
  p.body.append(row, box(api, "", "dr-box", all));
  model.on((v) => {
    const st = (on, extra) => shown(v, { on, known: on != null, trans: false, ...extra });
    sw.doors && sw.doors.update(st(v.open));
    sw.locks && sw.locks.update(st(v.locked));
    sw.lamp && sw.lamp.update(st(v.lamp));
    p.tag(v.has || !v.live ? (v.hasDoors === false && v.has ? "—" : "") : t("noShip"));
  });
  return p.el;
}

/** Operator mode: a multi-position rotary switch; tap a position to turn the knob there. */
export function opmode(model, api) {
  const { h, t, setData } = api;
  const p = panel(api, model);
  const modes = model.value.modes.filter((m) => model.actions[m.key]);
  const n = modes.length;
  const angles = modes.map((_, i) => (n === 1 ? 0 : -135 + (270 * i) / (n - 1)));
  let cur = null, pend = null, timer = 0;
  const rot = rotary(api, modes.map((m) => ({ key: m.key, label: m.label })), angles, (k) => {
    // a set action: the position it already shows still presses (the deck may be behind the game)
    if (k !== cur) { pend = k; clearTimeout(timer); timer = setTimeout(() => { pend = null; rot.set(cur, null); }, 2400); }
    api.sound("detent"); api.haptic("toggle"); model.press(k); rot.set(cur, pend);
  }, "ro-n");
  setData(rot.el, "n", String(n));
  for (const m of modes) api.onAck(model.actions[m.key].id, (r) => { if (!r.ok && pend === m.key) { pend = null; rot.set(cur, null); } });
  const next = push(api, model, "next", { label: tx(api, "cycle"), cls: "pb-mini" });
  next && next.update({ stateless: true }, "");
  p.body.append(h("div", { class: "op-wrap" }, rot.el), next && h("div", { class: "op-foot" }, next.el));
  model.on((v) => {
    cur = isLive(v) ? v.op : null;
    if (pend && cur === pend) { pend = null; clearTimeout(timer); }
    rot.set(cur, pend);
    p.tag(v.seat || (v.op ? "" : t("unknown")));
  });
  return p.el;
}

export function emergency(model, api) {
  const { h } = api;
  const p = panel(api, model, "ic-danger");
  const row = h("div", { class: "em-row" });
  for (const k of ["exit", "eject", "destruct"]) {
    const x = push(api, model, k, { arm: k === "destruct" ? 900 : 600, cls: "pb-em" });
    if (!x) continue;
    x.update({ stateless: true }, api.t("hold"));
    row.append(guard(api, x.el, { stripes: k === "destruct", label: model.actions[k].short }));
  }
  p.body.append(row);
  return p.el;
}

export function perf(model, api) {
  const { h, t, fmt } = api;
  const p = panel(api, model);
  const cells = [["fps", "FPS", fmt.count], ["sfps", t("perf.sfps"), fmt.count], ["ping", t("perf.ping"), fmt.ms], ["latency", t("perf.deck"), fmt.ms]].map(([k, label, f]) => {
    const n = seg(api, 3, "pf-n");
    return { k, n, f, el: box(api, label, "pf-b", n.el) };
  });
  const shard = lcd(api, "pf-shard");
  p.body.append(h("div", { class: "pf-grid" }, cells.map((c) => c.el)), shard.el);
  model.on((v) => {
    const L = isLive(v);
    for (const c of cells) c.n.update(c.f(L || c.k === "latency" ? v[c.k] : null), c.k === "ping" && v.ping > 250 ? "caution" : c.k === "fps" && v.fps < 25 ? "caution" : null);
    shard.set([v.shard, v.channel, v.version].filter(Boolean).join("  ·  ") || "—", v.shard ? null : "dim");
  });
  return p.el;
}
