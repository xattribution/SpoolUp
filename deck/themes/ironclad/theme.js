// Ironclad — the engineering console of a warship, built by people who distrust touchscreens.
// Physical hardware rendered with restraint: powder-coated plates, bat-handle toggles under
// guard covers, rotary selectors, round dials, seven-segment windows and a master caution /
// master warning pair. Implements the theme contract in deck/README.md.
import * as flight from "./views-flight.js";
import * as ship from "./views-ship.js";
import * as misc from "./views-misc.js";
import { tx } from "./parts.js";

export const meta = {
  id: "ironclad", name: "Ironclad", version: 1, by: "SpoolUp",
  description: "A warship's engineering console: gunmetal plates, toggle switches under guard covers, rotary selectors, analog dials and lamps.",
};

const BC = '"Barlow Condensed", "Saira SC", system-ui, sans-serif';
export const tokens = {
  bg: "#0e0f0d", bg2: "#1b1d19", panel: "#262923", "panel-solid": "#20231e",
  line: "rgba(236, 230, 208, .12)", "line-2": "rgba(236, 230, 208, .24)",
  text: "#ece6d2", "text-2": "#b6b09b", dim: "#7a7a6c", accent: "#7cf08a",
  ok: "#6df27d", caution: "#ffa51f", danger: "#ff4130", info: "#fff0d2",
  font: BC, "font-num": BC, radius: "5px",
};

// Synthesized mechanics: clicks, snaps, relays, a buzzer, a klaxon. No sound files.
const click = (at = 0, hi = 2400, lo = 140, lvl = 1) => [
  { wave: "square", f: [hi, hi * 0.35], len: 0.011, level: 0.15 * lvl, lp: 6000, at },
  { wave: "triangle", f: [lo * 1.6, lo], len: 0.05, level: 0.3 * lvl, at: at + 0.003 },
];
export const sounds = {
  tap: click(0, 2000, 150, 0.8),
  throw: [...click(0, 2600, 120), ...click(0.042, 3400, 220, 0.45)],
  rocker: [...click(0, 1500, 110), { wave: "triangle", f: [90, 60], len: 0.07, level: 0.18, at: 0.01 }],
  detent: [...click(0, 1100, 180, 0.7), ...click(0.03, 1300, 200, 0.4)],
  cover: [{ wave: "triangle", f: [150, 80], len: 0.1, level: 0.32 }, { wave: "sawtooth", f: [500, 1100], len: 0.14, level: 0.025, lp: 1400, at: 0.015 }],
  lever: [...click(0, 1800, 160, 0.6), ...click(0.06, 1800, 160, 0.6), ...click(0.12, 1800, 160, 0.6), { wave: "triangle", f: [110, 55], len: 0.14, level: 0.42, at: 0.17 }],
  refused: [{ wave: "square", f: 98, len: 0.24, level: 0.14, lp: 900 }, { wave: "square", f: 93, len: 0.24, level: 0.09, lp: 700 }],
  arm: [{ wave: "sawtooth", f: [70, 170], len: 0.6, level: 0.06, lp: [300, 1100], attack: 0.08 }],
  armed: [{ wave: "triangle", f: [210, 110], len: 0.08, level: 0.36 }, { wave: "square", f: 1400, len: 0.03, level: 0.05, at: 0.02, lp: 4000 }],
  nav: [...click(0, 1300, 130, 0.65)],
  ack: [...click(0, 900, 120), { wave: "triangle", f: [80, 50], len: 0.06, level: 0.2, at: 0.01 }],
  qjump: [{ wave: "sawtooth", f: [60, 900], len: 1.1, level: 0.12, attack: 0.05, lp: [300, 4000] }, { wave: "sine", f: [40, 30], len: 0.9, level: 0.2, at: 0.1 }],
  info: [{ wave: "sine", f: 1175, len: 0.45, level: 0.13 }, { wave: "sine", f: 2350, len: 0.25, level: 0.03 }],
  caution: [{ wave: "square", f: [300, 70], len: 0.035, level: 0.22, lp: 1800 }, { wave: "triangle", f: [120, 80], len: 0.06, level: 0.3 },
    { wave: "sine", f: 880, len: 0.7, level: 0.16, at: 0.07 }, { wave: "sine", f: 1760, len: 0.4, level: 0.04, at: 0.07 }],
  warning: [{ wave: "square", f: [300, 70], len: 0.035, level: 0.22, lp: 1800 }, { wave: "triangle", f: [120, 80], len: 0.06, level: 0.3 },
    { wave: "square", f: 660, len: 0.22, level: 0.1, lp: 2200, at: 0.07 }, { wave: "square", f: 520, len: 0.22, level: 0.1, lp: 2200, at: 0.32 }],
  critical: [0, 1, 2, 3].flatMap((i) => [
    { wave: "sawtooth", f: [430, 780], len: 0.27, level: 0.12, at: i * 0.31, lp: 2600, attack: 0.02 },
    { wave: "square", f: [215, 390], len: 0.27, level: 0.05, at: i * 0.31, lp: 1200, attack: 0.02 },
  ]),
  online: [...click(0, 1200, 120), ...click(0.08, 1200, 120), { wave: "sine", f: 660, len: 0.12, level: 0.12, at: 0.14 }, { wave: "sine", f: 990, len: 0.2, level: 0.12, at: 0.24 }],
  offline: [{ wave: "sine", f: [700, 260], len: 0.35, level: 0.15 }, ...click(0.36, 900, 100)],
};
export const haptics = {
  tap: [10], toggle: [14, 26, 9], cover: [22], lever: [8, 34, 8, 34, 28], refused: [40, 50, 40], arm: [6], armed: [30], nav: [8], ack: [14],
  info: [20], caution: [60], warning: [120, 80, 120], critical: [420, 120, 420, 120, 420],
};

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

const WEIGHT = { s: 1, m: 2, l: 3, xl: 4 };
const columnCount = (size) => (size.cls === "phone" ? (size.orient === "landscape" ? 2 : 1) : size.orient === "landscape" ? 3 : 2);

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

/** The scale of the whole console: 1 at 1280×800 (or 800×1280), larger on big screens. */
function scaleFor(size) {
  if (size.cls === "phone") return 1;
  const k = size.orient === "landscape" ? Math.min(size.w / 1280, size.h / 800) : Math.min(size.w / 800, size.h / 1280);
  return Math.max(1, Math.min(1.7, k));
}

export function mountShell(root, api) {
  const { h, t, setText, setData, setAttr } = api;
  const html = document.documentElement;
  const applyScale = () => html.style.setProperty("--k", scaleFor(api.size).toFixed(3));
  applyScale();

  // ---- top: AUTO lamp, the LCD message bar, master caution / master warning ----
  const autoBtn = h("button", { class: "ic-auto", type: "button", title: t("set.follow") }, h("i", { class: "ic-lamp au-l" }), h("b", { text: "AUTO" }));
  api.bind(autoBtn, { mode: "tap", onFire() { api.sound("detent"); api.settings.set("follow", !api.settings.get("follow")); } });
  const linkLamp = h("i", { class: "ic-lamp ms-ll" }), linkTxt = h("b", { class: "ms-lt" });
  const shipTxt = h("b", { class: "ms-ship" }), pathTxt = h("span", { class: "ms-path" });
  const chips = h("span", { class: "ms-chips" });
  const chArm = h("span", { class: "ms-chip", data: { tone: "ok" } }), chCrime = h("span", { class: "ms-chip", data: { tone: "danger" } }), chFocus = h("span", { class: "ms-chip", data: { tone: "caution" } });
  chips.append(chFocus, chArm, chCrime);
  const norm = h("span", { class: "ms-norm" }, shipTxt, pathTxt);
  const alertTxt = h("span", { class: "ms-at" }), alertN = h("span", { class: "ms-an" });
  const alertLine = h("span", { class: "ms-alert" }, h("span", { class: "ms-aw" }, alertTxt), alertN);
  const msg = h("div", { class: "ic-msg", "aria-live": "polite" }, h("span", { class: "ms-link" }, linkLamp, linkTxt), h("span", { class: "ms-main" }, norm, alertLine), chips);
  const master = (k) => h("button", { class: "ic-master", type: "button", data: { k }, "aria-label": tx(api, k) }, h("span", { class: "mr-cap" }, h("b", { text: tx(api, k) })));
  const mc = master("mc"), mw = master("mw");
  const top = h("header", { class: "ic-top" }, autoBtn, msg, api.demo ? demoControl(api) : null, h("div", { class: "ic-masters" }, mc, mw));

  // ---- stage ----
  const cols = h("div", { class: "ic-cols" });
  const emptyHost = h("div", { class: "ic-emptyhost" });
  const stage = h("div", { class: "ic-stage" }, cols, emptyHost);
  api.swipe(stage, (d) => { api.sound("nav"); api.stations.step(d); });

  // ---- bottom: backlit rocker tabs (phones: four and a MORE drawer) ----
  const tabs = new Map();
  const tabRow = h("div", { class: "ic-tabrow", role: "tablist" });
  const mkTab = (st) => {
    const b = h("button", { class: "ic-tab", type: "button", role: "tab", "aria-label": st.name, data: { id: st.id } },
      h("i", { class: "tb-bar" }), api.icon(st.icon || "dot", "tb-ico"), h("b", { class: "tb-l", text: st.shortName }), h("i", { class: "tb-sug" }));
    api.bind(b, { mode: "tap", onFire() { api.sound("nav"); api.haptic("nav"); closeDrawer(); api.stations.select(st.id, true); } });
    return b;
  };
  for (const st of api.stations.list) { const b = mkTab(st); tabs.set(st.id, b); tabRow.append(b); }
  const more = h("button", { class: "ic-tab ic-more", type: "button" }, h("i", { class: "tb-bar" }), api.icon("menu", "tb-ico"), h("b", { class: "tb-l", text: tx(api, "more") }));
  const setBtn = h("button", { class: "ic-tab ic-set", type: "button", "aria-label": t("settings") }, h("i", { class: "tb-bar" }), api.icon("settings", "tb-ico"), h("b", { class: "tb-l", text: t("settings") }));
  setBtn.addEventListener("click", () => api.openSettings());
  const nav = h("nav", { class: "ic-nav" }, tabRow, more, setBtn);

  // phone drawer: every station, settings and the demo
  const drawerGrid = h("div", { class: "dw-grid" });
  const drawerTabs = new Map();
  for (const st of api.stations.list) { const b = mkTab(st); drawerTabs.set(st.id, b); drawerGrid.append(b); }
  const dSet = h("button", { class: "ic-tab", type: "button" }, h("i", { class: "tb-bar" }), api.icon("settings", "tb-ico"), h("b", { class: "tb-l", text: t("settings") }));
  dSet.addEventListener("click", () => { closeDrawer(); api.openSettings(); });
  drawerGrid.append(dSet);
  const drawer = h("div", { class: "ic-drawer" }, h("div", { class: "dw-scrim" }), h("div", { class: "dw-panel" }, h("header", { class: "dw-h" }, h("b", { text: tx(api, "stations") })), drawerGrid, api.demo ? demoControl(api) : null));
  const closeDrawer = () => setData(drawer, "on", null);
  drawer.firstChild.addEventListener("click", closeDrawer);
  more.addEventListener("click", () => { api.sound("nav"); setData(drawer, "on", drawer.dataset.on ? null : "1"); });

  const wash = h("div", { class: "ic-wash", "aria-hidden": "true" });
  const app = h("div", { class: "ic-app" }, top, stage, nav, drawer, wash);
  root.append(app);

  function updateTabs() {
    const cur = api.stations.current && api.stations.current.id;
    const sug = api.stations.suggested;
    for (const m of [tabs, drawerTabs]) for (const [id, b] of m) {
      setAttr(b, "aria-selected", String(id === cur));
      setData(b, "sug", id === sug && id !== cur ? "1" : null);
    }
    // phones show four stations; the current one always among them
    const list = api.stations.list.map((s) => s.id);
    const shown = list.slice(0, 4);
    if (cur && !shown.includes(cur)) shown[3] = cur;
    for (const [id, b] of tabs) setData(b, "ph", shown.includes(id) ? "1" : null);
    setData(more, "sug", sug && sug !== cur && !shown.includes(sug) ? "1" : null);
    const follow = !!api.settings.get("follow");
    setData(autoBtn, "on", follow ? (api.stations.following ? "live" : "1") : null);
    setAttr(autoBtn, "aria-pressed", String(follow));
  }
  api.on("station", updateTabs);
  api.on("following", updateTabs);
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
    setData(msg, "link", state);
    setText(linkTxt, txt + (l.latency != null && state !== "off" && !l.demo ? ` ${l.latency}ms` : ""));
    const telOff = l.game === "ingame" && l.telemetry && l.telemetry !== "live" && l.conn === "open";
    setText(shipTxt, sh ? sh.name || sh.cls || "" : me ? (me.loco === "eva" ? "EVA" : t("scene.onfoot")) : telOff ? t("link.telemetryOff") : l.game && l.game !== "ingame" ? t("empty.waiting") : "");
    const path = me && me.loc && Array.isArray(me.loc.path) ? me.loc.path : [];
    setText(pathTxt, path.join(" › "));
    const arm = me && me.loc ? me.loc.armistice : null;
    setText(chArm, arm ? t("loc.armistice") : ""); setData(chArm, "hide", arm ? null : "1");
    const cs = me ? me.crime : 0;
    setText(chCrime, cs > 0 ? `CS ${cs}` : ""); setData(chCrime, "hide", cs > 0 ? null : "1");
    const noFocus = l.game === "ingame" && l.keys && !l.actions && l.focus === false;
    setText(chFocus, noFocus ? t("link.focus") : ""); setData(chFocus, "hide", noFocus ? null : "1");
    setData(app, "q", sh && sh.q ? sh.q.state : null);
  }
  for (const p of ["link", "deck", "me.loc", "me.crime", "me.loco", "ship.name", "ship.q.state", "ship"]) api.store.on(p, updateStatus);
  updateStatus();
  updateTabs();

  let current = null;
  return {
    app, mc, mw, msg, alertTxt, alertN, alertLine, wash,
    showStation(station, items) {
      const n = columnCount(api.size);
      cols.textContent = "";
      setData(app, "station", station.id);
      setData(cols, "n", String(n));
      let groups = [];
      for (const it of items) {
        const g = it.spec.group ?? groups.length + 1;
        let grp = groups.find((x) => x.id === g);
        if (!grp) groups.push((grp = { id: g, items: [], w: 0, wide: false }));
        grp.items.push(it); grp.w += WEIGHT[it.spec.size] || 2; grp.wide = grp.wide || !!it.spec.wide;
      }
      if (n === 1) {
        const all = items.map((it, i) => ({ it, i })).sort((a, b) => (a.it.spec.prio || 2) - (b.it.spec.prio || 2) || a.i - b.i).map((x) => x.it);
        groups = [{ id: 0, items: all, w: 1, wide: false }];
      }
      for (const colGroups of partition(groups, n)) {
        const wide = colGroups.some((g) => g.wide);
        const load = colGroups.reduce((a, g) => a + g.w, 0) * (wide ? 1.3 : 1);
        const col = h("div", { class: "ic-col", style: { flexGrow: n > 1 ? String(n === 2 ? Math.max(3.4, Math.min(5, load)) : Math.max(2.4, Math.min(6, load))) : "1" } });
        for (const g of colGroups) for (const it of g.items) { it.el.style.flexGrow = String(WEIGHT[it.spec.size] || 2); col.append(it.el); }
        cols.append(col);
      }
      if (current !== station.id) { stage.classList.remove("in"); void stage.offsetWidth; stage.classList.add("in"); stage.scrollTop = 0; }
      current = station.id;
      updateTabs();
    },
    showEmpty(kind, el) {
      emptyHost.textContent = "";
      setData(stage, "empty", kind || null);
      if (el) emptyHost.append(h("div", { class: "ic-placard" }, el));
    },
    destroy() { app.remove(); html.style.removeProperty("--k"); },
  };
}

function demoControl(api) {
  const { h, t, setText, setData } = api;
  const label = h("b", { class: "dm-scene" });
  const btn = h("button", { class: "dm-btn", type: "button" }, h("span", { class: "dm-k", text: t("demo").toUpperCase() }), label, h("i", { class: "dm-car" }));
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
  const wrap = h("div", { class: "ic-demo" }, btn, menu);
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

/**
 * The warning system: MASTER CAUTION (amber) and MASTER WARNING (red) lamps; pressing one
 * silences and dismisses the alerts it stands for. The message runs on the LCD bar. Critical
 * alerts sound a klaxon (a few times at most) and bathe the console in steady red light.
 */
export function presentAlerts(api, shell) {
  const { setData, setText, setStyle } = api;
  const CAUTION = new Set(["info", "caution"]), WARN = new Set(["warning", "critical"]);
  let list = [], idx = 0, cycle = 0, klaxon = 0;
  const ackGroup = (set) => {
    const ids = list.filter((a) => set.has(a.sev)).map((a) => a.id);
    if (!ids.length) return;
    api.sound("ack"); api.haptic("ack");
    for (const id of ids) api.alerts.ack(id);
  };
  api.bind(shell.mc, { mode: "tap", onFire: () => ackGroup(CAUTION) });
  api.bind(shell.mw, { mode: "tap", onFire: () => ackGroup(WARN) });

  function showLine() {
    const a = list[idx % Math.max(1, list.length)];
    setData(shell.msg, "alert", a ? a.sev : null);
    setText(shell.alertTxt, a ? (a.sev === "info" ? "" : "▲ ") + (a.label || a.text) : "");
    setText(shell.alertN, list.length > 1 ? `${(idx % list.length) + 1}/${list.length}` : "");
    // long messages scroll slowly across the bar (never under reduced motion)
    setData(shell.alertLine, "scroll", null);
    requestAnimationFrame(() => {
      const w = shell.alertTxt.parentNode;
      const over = shell.alertTxt.scrollWidth - w.clientWidth;
      if (a && over > 4 && !api.reducedMotion()) { setStyle(shell.alertTxt, "--ov", -over - 12 + "px"); setData(shell.alertLine, "scroll", "1"); }
    });
  }
  function render(l) {
    list = l;
    if (idx >= list.length) idx = 0;
    const hasC = list.some((a) => a.sev === "caution"), hasW = list.some((a) => WARN.has(a.sev)), crit = list.some((a) => a.sev === "critical");
    setData(shell.mc, "lit", hasC ? "1" : list.some((a) => a.sev === "info") ? "dim" : null);
    setData(shell.mw, "lit", hasW ? (crit ? "crit" : "1") : null);
    setData(shell.app, "alert", list.length ? list[0].sev : null);
    setData(shell.wash, "on", crit ? "1" : null);
    showLine();
    clearInterval(cycle); cycle = 0;
    if (list.length > 1) cycle = setInterval(() => { idx = (idx + 1) % list.length; showLine(); }, 4200);
    if (!crit) { clearInterval(klaxon); klaxon = 0; }
  }
  api.alerts.on("change", render);
  api.alerts.on("raise", (a) => {
    const pref = api.alerts.pref(a.sev);
    idx = 0;
    if (pref.sound) api.sound(a.sev);
    if (pref.vibrate) api.haptic(a.sev);
    if (a.sev === "critical" && pref.sound && !klaxon) {
      let n = 0;
      klaxon = setInterval(() => {
        if (!api.alerts.list().some((x) => x.sev === "critical") || ++n > 3) { clearInterval(klaxon); klaxon = 0; return; }
        api.sound("critical");
        if (pref.vibrate) api.haptic("critical");
      }, 3400);
    }
  });
  render(api.alerts.list());
  return { destroy() { clearInterval(cycle); clearInterval(klaxon); } };
}

/** Ambient: when the ship's power plants are off the console goes cold and dark (backlights dim). */
export function ambient(api, root) {
  const upd = () => {
    const app = root.querySelector(".ic-app");
    if (!app) return;
    const p = api.store.get("ship.power.plants");
    api.setData(app, "cold", p === false ? "1" : null);
  };
  const un = api.store.on("ship.power", upd);
  upd();
  return { destroy() { un && un(); } };
}
