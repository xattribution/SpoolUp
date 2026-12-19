// The Deadfront console, shared by Deadfront Steel and Deadfront Brass: one fixed console.
//   brow   the dead-front lamp row (the ten annunciators) either side of the message window
//   bays   the station's instruments and controls, set into one continuous surface
//   wing   the panel bus: the current station's window, the AUTO lamp, a legend plate with
//          every station and the bus dial (turn it, or tap where you want it); link lamps,
//          settings and the demo. On a phone the wing is a drawer opened from the dock at the
//          bottom (thumb reach); on a portrait tablet it is a strip along the bottom.
// The bus only changes what is shown: it presses nothing. Swipes page too, and press nothing.
import * as flight from "./views-flight.js";
import * as ship from "./views-ship.js";
import * as misc from "./views-misc.js";
import { rotary, lamp, tx, fit, fitLater } from "./parts.js";
import { ART } from "./art.js";
import { SK } from "./skin.js";

export const views = {
  status: flight.status, annunciators: flight.annunciators, instruments: flight.instruments, gear: flight.gear,
  mastermode: flight.mastermode, ifcs: flight.ifcs,
  quantum: ship.quantum, power: ship.power, shields: ship.shields, doors: ship.doors, opmode: ship.opmode,
  emergency: ship.emergency, perf: ship.perf,
  countermeasures: misc.countermeasures, weapons: misc.weapons, vitals: misc.vitals, location: misc.location,
  contract: misc.contract, wallet: misc.wallet,
  actions: misc.bank, emotes: misc.bank, comms: misc.bank, targeting: misc.bank,
  mining: misc.tool, salvage: misc.tool, scanning: misc.tool,
};

// Each station's arrangement on a landscape tablet: columns of bays, left to right, with their
// relative widths. The annunciators always go to the brow.
const PLAN = {
  pilot: [[0.95, ["status"]], [1.65, ["instruments"]], [1.4, ["gear", "mastermode", "ifcs"]]],
  combat: [[1.1, ["shields", "status"]], [1, ["weapons", "countermeasures"]], [1, ["targeting", "mastermode"]]],
  power: [[1.5, ["power"]], [0.95, ["status", "mastermode"]], [1.1, ["ifcs"]]],
  nav: [[1.7, ["quantum"]], [1, ["location", "contract", "mastermode"]]],
  mining: [[1.35, ["mining"]], [1.05, ["instruments", "status"]], [0.95, ["opmode"]]],
  salvage: [[1.4, ["salvage"]], [1, ["status", "mastermode"]], [0.95, ["opmode"]]],
  scanning: [[1.1, ["scanning", "status"]], [1, ["targeting"]], [0.95, ["opmode"]]],
  ship: [[1.25, ["doors", "actions"]], [1, ["opmode", "perf"]], [0.95, ["emergency"]]],
  foot: [[1.3, ["vitals", "wallet"]], [1, ["location", "contract"]], [1.05, ["actions"]]],
  social: [[2.4, ["emotes"]], [1, ["comms"]]],
};
const GROW = { instruments: 3, quantum: 3, power: 3, shields: 2.2, mining: 3, salvage: 3, scanning: 3, emotes: 3, vitals: 2, ifcs: 1.6, opmode: 1.5, doors: 2, actions: 2, targeting: 1.6, weapons: 1.6, emergency: 2, gear: 1.4 };
const WEIGHT = { s: 1, m: 2, l: 3, xl: 4 };

/** The console's scale: 1 at 1280×800 (or 800×1280), up to 1.7 on big screens. */
function scaleFor(size) {
  if (size.cls === "phone") return 1;
  const k = size.orient === "landscape" ? Math.min(size.w / 1280, size.h / 800) : Math.min(size.w / 800, size.h / 1280);
  return Math.max(0.8, Math.min(1.7, k));
}

/** Split groups into n contiguous columns, keeping the heaviest column as light as possible. */
function partition(groups, n) {
  if (groups.length <= n) return groups.map((g) => [g]);
  let best = null;
  const rec = (start, left, acc) => {
    if (left === 1) {
      const cols = [...acc, groups.slice(start)];
      const worst = Math.max(...cols.map((c) => c.reduce((a, g) => a + g.w, 0)));
      if (!best || worst < best.worst) best = { worst, cols };
      return;
    }
    for (let i = start + 1; i <= groups.length - left + 1; i++) rec(i, left - 1, [...acc, groups.slice(start, i)]);
  };
  rec(0, n, []);
  return best.cols;
}

export function mountShell(root, api) {
  const { h, t, setText, setData, setAttr } = api;
  const html = document.documentElement;
  const applyScale = () => html.style.setProperty("--k", scaleFor(api.size).toFixed(3));
  applyScale();
  // night: Brass's enamel turns to its evening colors; both skins dim their backlights
  const night = () => { if ((api.settings.get("dim") || 0) > 0) html.dataset.dfNight = "1"; else delete html.dataset.dfNight; };
  night();
  api.settings.on("dim", night);

  // ---- brow: lamps | message window | lamps ----
  const own = flight.lampRow(api);
  const lslot = h("div", { class: "df-lslot" }, own.el);
  const ownUpd = () => {
    const ann = api.store.get("ship.ann"), l = api.link();
    const known = !!ann && l.telemetry === "live" && l.conn === "open";
    own.set(flight.ANN.map((k) => api.lamp(ann ? ann[k] : null)), known);
  };
  for (const p of ["ship.ann", "link.telemetry", "deck.link"]) api.store.on(p, ownUpd);
  ownUpd();
  const msgSev = h("b", { class: "mg-sev" }), msgTxt = h("span", { class: "mg-t" }), msgN = h("span", { class: "mg-n" });
  const msgHint = h("span", { class: "mg-h" });
  const baseA = h("b", { class: "mg-a" }), baseB = h("span", { class: "mg-b" });
  const msg = h("div", { class: "df-msg", role: "button", "aria-live": "polite" },
    h("i", { class: "mg-glass", "aria-hidden": "true" }),
    h("span", { class: "mg-base" }, baseA, baseB),
    h("span", { class: "mg-alert" }, msgSev, h("span", { class: "mg-tw" }, msgTxt, msgHint), msgN),
    h("i", { class: "mg-flag", "aria-hidden": "true" }));
  const brow = h("header", { class: "df-brow" }, lslot, msg);

  // ---- bays ----
  const cols = h("div", { class: "df-cols" });
  const emptyHost = h("div", { class: "df-emptyhost" });
  const bays = h("main", { class: "df-bays" }, cols, emptyHost);
  api.swipe(bays, (d) => { api.sound("nav"); api.stations.step(d); });

  // ---- wing: the panel bus ----
  const list = api.stations.list;
  const stName = h("b", { class: "wg-name" }), stSub = h("span", { class: "wg-sub" });
  const autoBtn = h("button", { class: "df-auto", type: "button", "aria-label": t("set.follow") }, h("i", { class: "au-l" }), h("b", { text: "AUTO" }));
  api.bind(autoBtn, { mode: "tap", sound: false, onFire() { api.sound("detent"); api.settings.set("follow", !api.settings.get("follow")); } });
  const stWin = h("div", { class: "wg-st" }, h("span", { class: "wg-sw" }, h("span", { class: "wg-cap", text: tx(api, "bus") }), stName, stSub), autoBtn);
  const plate = h("div", { class: "wg-plate", role: "tablist" });
  const legends = new Map();
  list.forEach((st, i) => {
    const b = h("button", { class: "wg-k", type: "button", role: "tab", "aria-label": st.name, data: { id: st.id } },
      h("i", { class: "wk-n", text: String(i + 1) }), fit(h("b", { class: "wk-l", text: st.shortName }), 8), h("i", { class: "wk-bar" }), h("i", { class: "wk-sug" }));
    fitLater(b.querySelector(".wk-l"));
    api.bind(b, { mode: "tap", sound: false, onFire() { pick(st.id); } });
    legends.set(st.id, b); plate.append(b);
  });
  const n = list.length, ANG = list.map((_, i) => (n === 1 ? 0 : -150 + (300 * i) / (n - 1)));
  const dial = rotary(api, list.map((st, i) => ({ key: st.id, label: String(i + 1) })), ANG, (id) => pick(id), { cls: "ro-bus", label: tx(api, "bus"), center: true });
  const sugDot = h("i", { class: "wg-sugdot" });
  const dialWrap = h("div", { class: "wg-dial" }, dial.el);
  const lLink = lamp(api, tx(api, "lnk"), "wg-l"), lData = lamp(api, tx(api, "data"), "wg-l"), lFocus = lamp(api, tx(api, "focus"), "wg-l");
  const setBtn = h("button", { class: "df-setk", type: "button", "aria-label": t("settings") }, api.icon("settings", "sk-i"), h("b", { text: tx(api, "setShort") }));
  api.bind(setBtn, { mode: "tap", sound: false, onFire() { api.sound("nav"); closeSheet(); api.openSettings(); } });
  const foot = h("div", { class: "wg-foot" }, h("div", { class: "wg-lamps" }, lLink.el, lData.el, lFocus.el), h("div", { class: "wg-btns" }, api.demo ? demoControl(api) : null, setBtn));
  const wing = h("aside", { class: "df-wing" }, h("header", { class: "wg-sheeth" }, h("b", { text: tx(api, "bus") }), h("button", { class: "wg-close", type: "button", "aria-label": t("close"), text: "×" })), stWin, plate, dialWrap, foot);
  wing.querySelector(".wg-close").addEventListener("click", () => closeSheet());

  // ---- phone dock: previous, the bus window (opens the wing), next ----
  const dockName = h("b", { class: "dk-name" }), dockN = h("span", { class: "dk-n" });
  const dockMini = h("span", { class: "dk-mini" }, h("i", { class: "dk-ptr" }));
  const dockWin = h("button", { class: "dk-win", type: "button", "aria-label": tx(api, "bus") }, dockMini, h("span", { class: "dk-tw" }, dockName, dockN), h("i", { class: "dk-auto" }));
  const prev = h("button", { class: "dk-step", type: "button", "aria-label": "◀", text: "◀" }), next = h("button", { class: "dk-step", type: "button", "aria-label": "▶", text: "▶" });
  api.bind(prev, { mode: "tap", sound: false, onFire() { api.sound("nav"); api.haptic("nav"); api.stations.step(-1); } });
  api.bind(next, { mode: "tap", sound: false, onFire() { api.sound("nav"); api.haptic("nav"); api.stations.step(1); } });
  api.bind(dockWin, { mode: "tap", sound: false, onFire() { api.sound("detent"); setData(app, "sheet", app.dataset.sheet ? null : "1"); } });
  const dock = h("nav", { class: "df-dock" }, prev, dockWin, next);
  const scrim = h("div", { class: "df-scrim" });
  scrim.addEventListener("click", () => closeSheet());
  const closeSheet = () => setData(app, "sheet", null);

  const wash = h("div", { class: "df-wash", "aria-hidden": "true" });
  const app = h("div", { class: "df-app df-" + SK.id[0], data: { skin: SK.id } }, brow, bays, wing, dock, scrim, wash);
  root.append(app);

  function pick(id) {
    api.sound("detent"); api.haptic("detent");
    if (id !== (api.stations.current && api.stations.current.id)) api.stations.select(id, true);
    else updateBus();
  }
  function updateBus() {
    const cur = api.stations.current, sug = api.stations.suggested;
    const i = Math.max(0, list.findIndex((s) => s.id === (cur && cur.id)));
    dial.set(cur && cur.id, null);
    for (const [id, b] of legends) { setAttr(b, "aria-selected", String(cur && id === cur.id)); setData(b, "sug", id === sug && (!cur || id !== cur.id) ? "1" : null); }
    setText(stName, cur ? cur.name : "—");
    const follow = !!api.settings.get("follow");
    setText(stSub, follow ? (api.stations.following ? t("following") : t("manual")) : t("manual"));
    setData(autoBtn, "on", follow ? (api.stations.following ? "live" : "1") : null);
    setAttr(autoBtn, "aria-pressed", String(follow));
    setText(dockName, cur ? cur.name : "—"); setText(dockN, `${i + 1}/${n}`);
    api.setStyle(dockMini, "--a", ANG[i] + "deg");
    setData(dockWin, "auto", follow ? (api.stations.following ? "live" : "1") : null);
    setData(dockWin, "sug", sug && cur && sug !== cur.id ? "1" : null);
  }
  api.on("station", () => { updateBus(); closeSheet(); });
  api.on("following", updateBus);
  api.on("size", applyScale);

  function updateStatus() {
    const l = api.link();
    const me = api.store.get("me"), sh = api.store.get("ship");
    let state, txt;
    if (l.conn === "lost" || l.conn === "connecting") { state = "off"; txt = t("link." + l.conn); }
    else if (l.game && l.game !== "ingame") { state = "off"; txt = t("link.offline"); }
    else if (l.telemetry === "live") { state = "live"; txt = l.demo ? t("link.demo") : t("link.live"); }
    else if (l.keys) { state = "keys"; txt = t("link.keys"); }
    else { state = "off"; txt = t("link.offline"); }
    setData(app, "link", state);
    lLink.set(l.conn === "open" ? "green" : l.conn === "connecting" ? "amber" : "red", l.conn === "connecting");
    lData.set(state === "live" ? "green" : state === "keys" ? "white" : "unknown");
    const noFocus = l.game === "ingame" && l.keys && !l.actions && l.focus === false;
    lFocus.set(noFocus ? "amber" : l.game === "ingame" ? "off" : "unknown");
    const telOff = l.game === "ingame" && l.telemetry && l.telemetry !== "live" && l.conn === "open";
    setText(baseA, sh ? sh.name || sh.cls || "" : me && state === "live" ? (me.loco === "eva" ? "EVA" : t("scene.onfoot")) : txt);
    const path = me && me.loc && Array.isArray(me.loc.path) ? me.loc.path : [];
    setText(baseB, state === "live" ? [txt + (l.latency != null && !l.demo ? ` ${l.latency} ms` : ""), path.join(" › ")].filter(Boolean).join("  ·  ") : telOff ? t("link.telemetryOff") : noFocus ? t("link.focus") : l.game && l.game !== "ingame" ? t("empty.waiting") : "");
    setData(app, "q", sh && sh.q ? sh.q.state : null);
  }
  for (const p of ["link", "deck", "me.loc", "me.loco", "ship.name", "ship.q.state", "ship"]) api.store.on(p, updateStatus);
  updateStatus();
  updateBus();

  let current = null, layoutToken = 0;
  return {
    app, msg, msgSev, msgTxt, msgN, msgHint, wash, lamps: () => (lslot.firstChild && lslot.firstChild.querySelectorAll(".df-lamp")) || [],
    showStation(station, items) {
      const sz = api.size, phone = sz.cls === "phone", portrait = sz.orient === "portrait";
      const ncol = phone ? (portrait ? 1 : 2) : portrait ? 2 : 0;
      setData(app, "station", station.id);
      cols.textContent = "";
      // the station's lamp row goes up into the brow; without one the brow keeps its own
      const ann = items.find((it) => it.spec.kind === "annunciators");
      lslot.textContent = ""; lslot.append(ann ? ann.el : own.el);
      const rest = items.filter((it) => it !== ann);
      const grow = (it) => GROW[it.spec.kind] || WEIGHT[it.spec.size] || 1;
      let plan;
      if (ncol === 1) plan = [[1, rest.map((it, i) => ({ it, i })).sort((a, b) => (a.it.spec.prio || 2) - (b.it.spec.prio || 2) || a.i - b.i).map((x) => x.it)]];
      else if (!ncol && PLAN[station.id]) {
        const used = new Set();
        plan = PLAN[station.id].map(([w, kinds]) => [w, kinds.map((k) => rest.find((it) => it.spec.kind === k && !used.has(it) && used.add(it))).filter(Boolean)]);
        for (const it of rest) if (!used.has(it)) plan[plan.length - 1][1].push(it);
      } else {
        const n2 = ncol || 3;
        const groups = [];
        for (const it of rest) {
          const g = it.spec.group ?? groups.length + 1;
          let grp = groups.find((x) => x.id === g);
          if (!grp) groups.push((grp = { id: g, items: [], w: 0 }));
          grp.items.push(it); grp.w += WEIGHT[it.spec.size] || 2;
        }
        plan = partition(groups, n2).map((c) => [Math.max(1, c.reduce((a, g) => a + g.w, 0) / 3), c.flatMap((g) => g.items)]);
      }
      setData(cols, "n", String(plan.length));
      setData(cols, "port", null);
      const mkCol = (w, its, host) => {
        const col = h("div", { class: "df-col", style: { flexGrow: String(ncol === 1 ? 1 : w) } });
        for (const it of its) { it.el.style.flexGrow = String(grow(it)); col.append(it.el); }
        host.append(col);
      };
      // a portrait tablet: the station's wide instrument across the top, the rest in two columns
      const wide = !phone && portrait ? rest.filter((it) => it.spec.wide) : [];
      if (wide.length) {
        setData(cols, "port", "1");
        const top = h("div", { class: "df-row df-top" }), bot = h("div", { class: "df-row" });
        mkCol(1, wide, top);
        const others = rest.filter((it) => !it.spec.wide);
        const groups = [];
        for (const it of others) { const g = it.spec.group ?? groups.length + 1; let grp = groups.find((x) => x.id === g); if (!grp) groups.push((grp = { id: g, items: [], w: 0 })); grp.items.push(it); grp.w += WEIGHT[it.spec.size] || 2; }
        const gs = groups.length < 2 ? others.map((it, i) => ({ id: i, items: [it], w: WEIGHT[it.spec.size] || 2 })) : groups;
        for (const c of partition(gs, Math.min(2, gs.length))) mkCol(1, c.flatMap((g) => g.items), bot);
        cols.append(top);
        if (others.length) cols.append(bot);
      } else for (const [w, its] of plan) mkCol(w, its, cols);
      const token = ++layoutToken;
      requestAnimationFrame(() => { if (token === layoutToken) for (const c of cols.children) setData(c, "over", c.scrollHeight > c.clientHeight + 2 ? "1" : null); });
      if (current !== station.id) { bays.classList.remove("in"); void bays.offsetWidth; bays.classList.add("in"); bays.scrollTop = 0; }
      current = station.id;
      updateBus();
    },
    showEmpty(kind, el) {
      emptyHost.textContent = "";
      setData(bays, "empty", kind || null);
      if (el) emptyHost.append(h("div", { class: "df-placard" }, el));
    },
    destroy() { app.remove(); html.style.removeProperty("--k"); delete html.dataset.dfNight; },
  };
}

function demoControl(api) {
  const { h, t, setText, setData } = api;
  const label = h("b", { class: "dm-scene" });
  const btn = h("button", { class: "dm-btn", type: "button" }, h("span", { class: "dm-k", text: t("demo").toUpperCase() }), label);
  const menu = h("div", { class: "dm-menu", role: "menu" });
  const play = h("button", { class: "dm-item dm-play", type: "button" });
  menu.append(play);
  for (const id of api.demo.scenes) {
    const it = h("button", { class: "dm-item", type: "button", role: "menuitem", text: t("scene." + id), data: { id } });
    it.addEventListener("click", () => { api.demo.jump(id); menu.classList.remove("on"); });
    menu.append(it);
  }
  play.addEventListener("click", () => api.demo.setPlaying(!api.demo.playing));
  btn.addEventListener("click", () => menu.classList.toggle("on"));
  const wrap = h("div", { class: "df-demo" }, btn, menu);
  document.addEventListener("pointerdown", (e) => { if (!wrap.contains(e.target)) menu.classList.remove("on"); });
  const upd = () => {
    setText(label, t("scene." + api.demo.scene));
    setText(play, (api.demo.playing ? "❚❚  " : "▶  ") + t(api.demo.playing ? "demo.pause" : "demo.play"));
    for (const it of menu.querySelectorAll("[data-id]")) setData(it, "cur", it.dataset.id === api.demo.scene ? "1" : null);
  };
  api.demo.onScene(upd);
  upd();
  return wrap;
}

// Which brow lamp an alert belongs to: it lights (and rings) while the alert is loud.
const ALERT_LAMP = { missile: "misl", hit: "hit", "shields-low": "shld", "hull-critical": "hit", "fuel-low": "thr", "boost-critical": "thr", "qfuel-low": "qdrv", "q-ready": "qdrv", "gear-up-low": "prox", "gear-down-fast": "prox" };

/**
 * The warning system: the message window in the brow shows the alert (Steel: a backlit glass
 * window; Brass: a telegraph flag that drops), the brow lamp it belongs to rings, and a critical
 * alert floods the console in steady emergency light. Press the window to silence: no more
 * sound, vibration or flashing, the alert stays shown, steady, while its condition holds. Press
 * again once all are silenced to dismiss the momentary ones. With Calm alerts nothing flashes.
 */
export function presentAlerts(api, shell) {
  const { setData, setText } = api;
  let list = [], idx = 0, cycle = 0, klaxon = 0;
  api.bind(shell.msg, {
    mode: "tap", sound: false, haptic: false,
    onFire() {
      if (!list.length) return;
      api.sound("ack"); api.haptic("ack");
      const loud = list.filter((a) => !a.silenced);
      if (loud.length) for (const a of loud) api.alerts.silence(a.id);
      else for (const a of list) if (!a.latched) api.alerts.ack(a.id);
    },
  });
  function showLine() {
    const a = list[idx % Math.max(1, list.length)];
    setData(shell.msg, "sev", a ? a.sev : null);
    setData(shell.msg, "quiet", a && a.silenced ? "1" : null);
    setText(shell.msgSev, a ? api.t("sev." + a.sev) : "");
    setText(shell.msgTxt, a ? a.label || a.text : "");
    setText(shell.msgN, list.length > 1 ? `${(idx % list.length) + 1}/${list.length}` : "");
    setText(shell.msgHint, a ? (a.silenced ? (a.latched ? "" : api.t("ack")) : tx(api, "silence")) : "");
  }
  function render(l) {
    list = l;
    if (idx >= list.length) idx = 0;
    const critLoud = list.some((a) => a.sev === "critical" && !a.silenced);
    setData(shell.app, "alert", list.length ? list[0].sev : null);
    setData(shell.wash, "on", critLoud ? "1" : null);
    const ring = new Map();
    for (const a of list) { const k = ALERT_LAMP[a.key]; if (k && !ring.has(k)) ring.set(k, a.silenced ? "quiet" : a.sev); }
    for (const el of shell.lamps()) setData(el, "alert", ring.get(el.dataset.k) || null);
    showLine();
    clearInterval(cycle); cycle = 0;
    if (list.length > 1) cycle = setInterval(() => { idx = (idx + 1) % list.length; showLine(); }, 4200);
    if (!critLoud) { clearInterval(klaxon); klaxon = 0; }
  }
  api.alerts.on("change", render);
  api.alerts.on("silence", () => render(api.alerts.list()));
  api.on("station", () => render(api.alerts.list()));
  api.alerts.on("raise", (a) => {
    const pref = api.alerts.pref(a.sev);
    idx = 0;
    // the flag drops (Brass) / the window lights (Steel) again for a new alert
    shell.msg.classList.remove("is-new"); void shell.msg.offsetWidth; shell.msg.classList.add("is-new");
    if (pref.sound) api.sound(a.sev);
    if (pref.vibrate) api.haptic(a.sev);
    if (a.sev === "critical" && pref.sound && !klaxon) {
      let k = 0;
      klaxon = setInterval(() => {
        if (api.alerts.loud() !== "critical" || ++k > 3) { clearInterval(klaxon); klaxon = 0; return; }
        api.sound("critical");
        if (pref.vibrate) api.haptic("critical");
      }, 3600);
    }
  });
  render(api.alerts.list());
  return { destroy() { clearInterval(cycle); clearInterval(klaxon); } };
}

/** Ambient: with the power plants off the console goes cold: backlights down, glass dark. */
export function ambient(api, root) {
  const upd = () => {
    const app = root.querySelector(".df-app");
    if (app) api.setData(app, "cold", api.store.get("ship.power.plants") === false ? "1" : null);
  };
  const un = api.store.on("ship.power", upd);
  upd();
  return { destroy() { un && un(); } };
}

/** Everything a Deadfront skin exports, for its theme.js. */
export function makeTheme(skin) {
  return {
    views,
    presentAlerts, ambient,
    mountShell(root, api) { SK.id = skin; SK.art = ART[skin]; return mountShell(root, api); },
  };
}
