// Ironclad — the engineering console of a warship, built by people who distrust touchscreens.
// Physical hardware rendered with restraint: powder-coated plates, bat-handle toggles under
// guard covers, rotary selectors, round dials, seven-segment windows and a master caution /
// master warning pair. Implements the theme contract in deck/README.md.
import * as flight from "./views-flight.js";
import * as ship from "./views-ship.js";
import * as misc from "./views-misc.js";
import { tx, push, seg, ladder } from "./parts.js";

// Legends Ironclad adds to the deck's own strings, in the deck's four languages (api.tt).
export const strings = {
  en: { mc: "Master caution", mw: "Master warning", more: "More", lift: "Lift", engage: "Engage", spool: "Spool", cancel: "Cancel", slide: "Slide", transit: "Transit", nose: "Nose", left: "Left", right: "Right", drag: "Drag", noData: "No data", raise: "Raise", fire: "Fire", cycle: "Cycle", hit: "Hit", fault: "Fault", missile: "Missile", flagOff: "Off", maxG: "Max", gen: "Shield gen", master: "Master", levels: "Levels not reported", navFirst: "NAV first", ready: "Ready", travel: "In QT", cool: "Cool", stations: "Stations", lampTest: "Lamp test", refused: "Refused", dist: "Dist", eta: "ETA", qt: "QT fuel", safe: "Safe", cold: "Cold", air: "Air", noAir: "No air", rad: "Rad", aUEC: "aUEC", ack: "Press to silence", downed: "Downed", h2: "Hydrogen", qtFuel: "QT fuel", boost: "Boost", setShort: "Settings" },
  es: { mc: "Precaución general", mw: "Alarma general", more: "Más", lift: "Alzar", engage: "Activar", spool: "Cargar", cancel: "Cancelar", slide: "Deslizar", transit: "Tránsito", nose: "Morro", left: "Izq.", right: "Der.", drag: "Arrastrar", noData: "Sin datos", raise: "Subir", fire: "Disparo", cycle: "Ciclar", hit: "Impacto", fault: "Fallo", missile: "Misil", flagOff: "Off", maxG: "Máx", gen: "Gen. escudo", master: "General", levels: "Niveles no informados", navFirst: "NAV antes", ready: "Listo", travel: "En QT", cool: "Enfriar", stations: "Estaciones", lampTest: "Prueba", refused: "Rechazado", dist: "Dist", eta: "Llegada", qt: "Comb. QT", safe: "Seguro", cold: "Frío", air: "Aire", noAir: "Sin aire", rad: "Rad", aUEC: "aUEC", ack: "Pulsa para silenciar", downed: "Abatido", h2: "Hidróg.", qtFuel: "Comb. QT", boost: "Impulso", setShort: "Ajustes" },
  fr: { mc: "Alerte générale", mw: "Alarme générale", more: "Plus", lift: "Lever", engage: "Engager", spool: "Charger", cancel: "Annuler", slide: "Glisser", transit: "Transit", nose: "Nez", left: "Gauche", right: "Droite", drag: "Tirer", noData: "Sans données", raise: "Renforcer", fire: "Tir", cycle: "Cycler", hit: "Impact", fault: "Panne", missile: "Missile", flagOff: "Off", maxG: "Max", gen: "Gén. bouclier", master: "Général", levels: "Niveaux non transmis", navFirst: "NAV d'abord", ready: "Prêt", travel: "En QT", cool: "Refroid.", stations: "Postes", lampTest: "Test", refused: "Refusé", dist: "Dist", eta: "Arrivée", qt: "Carb. QT", safe: "Sûreté", cold: "Froid", air: "Air", noAir: "Sans air", rad: "Rad", aUEC: "aUEC", ack: "Appuyer pour couper", downed: "À terre", h2: "Hydrog.", qtFuel: "Carb. QT", boost: "Post-comb.", setShort: "Réglages" },
  de: { mc: "Hauptvorsicht", mw: "Hauptwarnung", more: "Mehr", lift: "Heben", engage: "Starten", spool: "Laden", cancel: "Abbruch", slide: "Schieben", transit: "Fährt", nose: "Bug", left: "Links", right: "Rechts", drag: "Ziehen", noData: "Keine Daten", raise: "Stärken", fire: "Feuer", cycle: "Weiter", hit: "Treffer", fault: "Defekt", missile: "Rakete", flagOff: "Aus", maxG: "Max", gen: "Schildgen.", master: "Haupt", levels: "Stufen nicht gemeldet", navFirst: "Erst NAV", ready: "Bereit", travel: "Im QT", cool: "Kühlt", stations: "Stationen", lampTest: "Test", refused: "Abgelehnt", dist: "Dist", eta: "Ankunft", qt: "QT-Treibst.", safe: "Gesichert", cold: "Kalt", air: "Luft", noAir: "Keine Luft", rad: "Strahl.", aUEC: "aUEC", ack: "Drücken zum Quittieren", downed: "Kampfunfähig", h2: "Wasserst.", qtFuel: "QT-Treibst.", boost: "Boost", setShort: "Einstell." },
};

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
  mastermode: flight.mastermode, ifcs: flight.ifcs, preflight: flight.preflight, work: misc.work,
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
  const setBtn = h("button", { class: "ic-tab ic-set", type: "button", "aria-label": t("settings") }, h("i", { class: "tb-bar" }), api.icon("settings", "tb-ico"), h("b", { class: "tb-l", text: tx(api, "setShort") }));
  setBtn.addEventListener("click", () => api.openSettings());
  const nav = h("nav", { class: "ic-nav" }, tabRow, more, setBtn);

  // phone drawer: every station, settings and the demo
  const drawerGrid = h("div", { class: "dw-grid" });
  const drawerTabs = new Map();
  for (const st of api.stations.list) { const b = mkTab(st); drawerTabs.set(st.id, b); drawerGrid.append(b); }
  const dSet = h("button", { class: "ic-tab", type: "button", "aria-label": t("settings") }, h("i", { class: "tb-bar" }), api.icon("settings", "tb-ico"), h("b", { class: "tb-l", text: tx(api, "setShort") }));
  dSet.addEventListener("click", () => { closeDrawer(); api.openSettings(); });
  drawerGrid.append(dSet);
  const drawer = h("div", { class: "ic-drawer" }, h("div", { class: "dw-scrim" }), h("div", { class: "dw-panel" }, h("header", { class: "dw-h" }, h("b", { text: tx(api, "stations") })), drawerGrid, api.demo ? demoControl(api) : null));
  const closeDrawer = () => setData(drawer, "on", null);
  drawer.firstChild.addEventListener("click", closeDrawer);
  more.addEventListener("click", () => { api.sound("nav"); setData(drawer, "on", drawer.dataset.on ? null : "1"); });

  const wash = h("div", { class: "ic-wash", "aria-hidden": "true" });
  const strip = stripPanel(api);
  const quick = quickPanel(api);
  const app = h("div", { class: "ic-app" }, top, strip.el, stage, quick.el, nav, drawer, wash);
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
    else if (l.telemetry === "live" && l.actionsOff) { state = "keys"; txt = t("link.actionsOff"); }
    else if (l.telemetry === "live") { state = "live"; txt = l.demo ? t("link.demo") : t("link.live"); }
    else if (l.keys) { state = "keys"; txt = t("link.keys"); }
    else { state = "off"; txt = t("link.offline"); }
    setData(msg, "link", state);
    setText(linkTxt, txt + (l.latency != null && state !== "off" && !l.demo ? ` ${l.latency}ms` : ""));
    const telOff = l.game === "ingame" && l.telemetry && l.telemetry !== "live" && l.conn === "open";
    setText(shipTxt, sh ? sh.name || sh.cls || "" : me ? (me.loco === "eva" ? "EVA" : t("scene.onfoot")) : telOff ? t("link.telemetryOff") : l.game && l.game !== "ingame" ? t("empty.waiting") : "");
    // where the player is, once on the whole deck
    const path = me && me.loc && Array.isArray(me.loc.path) ? me.loc.path.filter(Boolean) : [];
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

  let current = null, layoutToken = 0;
  return {
    app, mc, mw, msg, alertTxt, alertN, alertLine, wash,
    highlight(els) {
      els[0].scrollIntoView({ block: "nearest", behavior: api.reducedMotion() ? "auto" : "smooth" });
      for (const el of els) { el.classList.remove("ic-hl"); void el.offsetWidth; el.classList.add("ic-hl"); clearTimeout(el.__hl); el.__hl = setTimeout(() => el.classList.remove("ic-hl"), 1900); }
    },
    showStation(station, items) {
      strip.station(items.map((it) => it.spec.kind));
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
      const place = (parts) => {
        cols.textContent = "";
        for (const colGroups of parts) {
          const wide = colGroups.some((g) => g.wide);
          const load = colGroups.reduce((a, g) => a + g.w, 0) * (wide ? 1.3 : 1);
          const col = h("div", { class: "ic-col", style: { flexGrow: n > 1 ? String(n === 2 ? Math.max(3.4, Math.min(5, load)) : Math.max(2.4, Math.min(6, load))) : "1" } });
          for (const g of colGroups) for (const it of g.items) { it.el.style.flexGrow = String(WEIGHT[it.spec.size] || 2); col.append(it.el); }
          cols.append(col);
        }
      };
      const parts = partition(groups, n);
      place(parts);
      // The size weights are a guess. If a column overflows, split the groups again by the plates'
      // measured heights (once per layout; column widths stay as the weights set them).
      const token = ++layoutToken;
      if (n > 1 && groups.length > n) requestAnimationFrame(() => {
        if (token !== layoutToken) return;
        const els = [...cols.children];
        if (!els.some((c) => c.scrollHeight > c.clientHeight + 2)) return;
        const gap = parseFloat(getComputedStyle(els[0]).rowGap) || 0;
        const tall = (it) => { const g = it.el.style.flexGrow; it.el.style.flex = "none"; const v = it.el.offsetHeight; it.el.style.flex = ""; it.el.style.flexGrow = g; return v + gap; };
        const hgt = new Map(groups.map((g) => [g.id, g.items.reduce((a, it) => a + tall(it), 0)]));
        const worst = (p) => Math.max(...p.map((c) => c.reduce((a, g) => a + hgt.get(g.id), 0)));
        const best = partition(groups.map((g) => ({ ...g, w: hgt.get(g.id) })), n).map((c) => c.map((m) => groups.find((g) => g.id === m.id)));
        if (worst(best) < worst(parts) - 4) place(best);
      });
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

/**
 * The status strip: the annunciator panel (ten lamps, each a button that opens the station
 * that deals with it: navigation only) and seven-segment windows for hull, shields and
 * hydrogen. A reading the station shows in full (the shields on FIGHT) leaves the strip.
 */
function stripPanel(api) {
  const { h, t, fmt, setData } = api;
  const m = api.chrome.strip;
  const grid = h("div", { class: "is-ann", role: "group", "aria-label": t("lamps") });
  const tiles = m.value.lamps.map((l) => {
    const b = h("button", { class: "an-t is-t", type: "button", data: { k: l.key }, "aria-label": l.label }, h("b", { text: l.label }));
    api.bind(b, { mode: "tap", sound: "detent", haptic: "nav", onFire: () => api.goto(l.key) });
    grid.append(b);
    return b;
  });
  const win = (k, label) => { const n = seg(api, 3, "is-sg"), lad = ladder(api, 8, "is-lad"); const el = h("div", { class: "is-w", data: { k } }, h("b", { class: "is-wl", text: label }), n.el, lad.el); return { el, n, lad }; };
  const hull = win("hull", t("hull")), shld = win("shields", t("shields")), h2 = win("h2", tx(api, "h2"));
  const el = h("div", { class: "ic-strip" }, grid, h("div", { class: "is-wins" }, hull.el, shld.el, h2.el));
  let kinds = [];
  const tone = (r, lo, mid) => (r == null ? null : r < lo ? "danger" : r < mid ? "caution" : null);
  const set = (x, r, tn, off) => { x.n.update(off ? { v: "OFF", u: "", unknown: true } : fmt.percent(r), r == null || off ? null : tn); x.lad.set(off ? null : r, r == null ? null : tn); };
  m.on((v) => {
    const known = v.hasLamps && v.live;
    setData(el, "none", v.has ? null : "1");
    setData(grid, "unknown", known ? null : "1");
    v.lamps.forEach((l, i) => { setData(tiles[i], "level", known ? l.level || "unk" : "unk"); setData(tiles[i], "flash", known && l.flash ? "1" : null); });
    set(hull, v.live ? v.hull : null, tone(v.hull, 0.3, 0.5));
    set(shld, v.live ? v.shields : null, tone(v.shields, 0.25, 0.4), v.live && v.shieldsOn === false);
    setData(shld.el, "hide", v.hasShields === false || kinds.includes("shields") ? "1" : null);
    set(h2, v.live ? v.h2 : null, tone(v.h2, 0.15, 0.3));
  });
  return { el, station(k) { kinds = k; m.refresh(); } };
}

/**
 * The quick bar: a row of illuminated pushbuttons for what is used all the time (seated or
 * on foot), the operator mode (an LCD button: press it for the selector) and master mode
 * (NAV / SCM, interlocked).
 */
function quickPanel(api) {
  const { h, t, setData, setText } = api;
  const m = api.chrome.quick;
  const row = h("div", { class: "qb-row" });
  const keys = new Map();
  const opLcd = h("b", { class: "qb-lcd" });
  const opBtn = h("button", { class: "ic-pb qb-op", type: "button", "aria-haspopup": "dialog" }, h("span", { class: "pb-cap" }, h("span", { class: "qb-opk", text: t("mode") }), opLcd));
  const mm = h("div", { class: "qb-mm" });
  const mmKeys = new Map();
  const el = h("nav", { class: "ic-quick", "aria-label": t("w.quickbar") }, row, h("div", { class: "qb-side" }, opBtn, mm));
  let pop = null, dispose = null;
  const close = () => { if (pop) { pop.remove(); pop = null; dispose && dispose(); dispose = null; } };
  api.bind(opBtn, {
    mode: "tap", sound: "detent", haptic: "toggle",
    onFire() {
      if (pop) { close(); return; }
      let sub;
      const [view, done] = api.scoped(() => { sub = api.subModel("opmode", { modes: m.value.ops.map((o) => o.mode) }); return api.view(sub); });
      dispose = done;
      const scrim = h("div", { class: "su-pop-scrim" });
      scrim.addEventListener("pointerdown", (e) => { e.preventDefault(); close(); });
      pop = h("div", { class: "ic-pop", role: "dialog" }, scrim, h("div", { class: "ic-popin" }, view));
      document.body.append(pop);
      sub.on((v, prev) => { if (prev && v.op && v.op !== prev.op) setTimeout(close, 500); });
    },
  });
  m.on((v) => {
    const sig = v.items.join(",");
    if (row.dataset.sig !== sig) {
      row.dataset.sig = sig; row.textContent = "";
      for (const id of v.items) {
        let x = keys.get(id);
        if (!x) { const a = m.actions[id]; x = push(api, m, id, { icon: true, label: a && a.short, cls: "qb-k" }); keys.set(id, x); }
        if (x) row.append(x.el);
      }
    }
    for (const id of v.items) { const x = keys.get(id); x && x.update(v.act[id], ""); }
    setData(opBtn, "hide", v.ops.length ? null : "1");
    setText(opLcd, v.op && v.live ? t("op." + v.op) : "- - -");
    setData(mm, "hide", v.mm ? null : "1");
    if (v.mm) {
      const sig2 = v.mm.options.map((o) => o.key).join(",");
      if (mm.dataset.sig !== sig2) {
        mm.dataset.sig = sig2; mm.textContent = "";
        for (const o of v.mm.options) { let x = mmKeys.get(o.key); if (!x) { x = push(api, m, o.key, { label: o.label, cls: "qb-mmk" }); mmKeys.set(o.key, x); } mm.append(x.el); }
      }
      for (const o of v.mm.options) {
        const x = mmKeys.get(o.key);
        const sel = v.live && v.mm.cur === o.mode;
        x.update({ on: v.mm.cur == null || !v.live ? null : sel, known: v.live && v.mm.cur != null }, sel ? (v.mm.ready === false ? "…" : api.t("on")) : "", sel && v.mm.ready === false ? "caution" : null);
      }
    }
    if (!v.ops.length) close();
  });
  return { el };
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
 * The warning system: MASTER CAUTION (amber) and MASTER WARNING (red) lamps. Pressing a lit one
 * silences the alerts it stands for: no more sound, vibration or flashing, but they stay listed
 * on the LCD bar while their condition holds, and the lamp drops to a steady, dimmer glow with a
 * notch in its frame until something new or worse comes in. Pressing it again while everything
 * it stands for is already silenced dismisses the momentary ones. Critical alerts sound a klaxon
 * (a few times at most) and bathe the console in steady red light until silenced. With Calm
 * alerts nothing flashes: lamps are steady.
 */
export function presentAlerts(api, shell) {
  const { setData, setText, setStyle } = api;
  const CAUTION = new Set(["info", "caution"]), WARN = new Set(["warning", "critical"]);
  let list = [], idx = 0, cycle = 0, klaxon = 0;
  const press = (set) => {
    const mine = list.filter((a) => set.has(a.sev));
    if (!mine.length) return;
    api.sound("ack"); api.haptic("ack");
    const loud = mine.filter((a) => !a.silenced);
    if (loud.length) for (const a of loud) api.alerts.silence(a.id);
    else for (const a of mine) if (!a.latched) api.alerts.ack(a.id);
  };
  api.bind(shell.mc, { mode: "tap", onFire: () => press(CAUTION) });
  api.bind(shell.mw, { mode: "tap", onFire: () => press(WARN) });

  function showLine() {
    const a = list[idx % Math.max(1, list.length)];
    setData(shell.msg, "alert", a ? a.sev : null);
    setData(shell.msg, "quiet", a && a.silenced ? "1" : null);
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
    const loud = (set) => list.some((a) => set.has(a.sev) && !a.silenced), any = (set) => list.some((a) => set.has(a.sev));
    const C = new Set(["caution"]);
    const critLoud = list.some((a) => a.sev === "critical" && !a.silenced);
    // lit: loud (glowing; the warning flashes) · quiet: silenced but still listed (steady, dimmer) · dim: info only
    setData(shell.mc, "lit", loud(C) ? "1" : any(C) ? "quiet" : list.some((a) => a.sev === "info") ? "dim" : null);
    setData(shell.mw, "lit", loud(WARN) ? (critLoud ? "crit" : "1") : any(WARN) ? "quiet" : null);
    setData(shell.app, "alert", list.length ? list[0].sev : null);
    setData(shell.wash, "on", critLoud ? "1" : null);
    showLine();
    clearInterval(cycle); cycle = 0;
    if (list.length > 1) cycle = setInterval(() => { idx = (idx + 1) % list.length; showLine(); }, 4200);
    if (!critLoud) { clearInterval(klaxon); klaxon = 0; }
  }
  api.alerts.on("change", render);
  api.alerts.on("silence", () => render(api.alerts.list()));
  api.alerts.on("raise", (a) => {
    const pref = api.alerts.pref(a.sev);
    idx = 0;
    if (pref.sound) api.sound(a.sev);
    if (pref.vibrate) api.haptic(a.sev);
    if (a.sev === "critical" && pref.sound && !klaxon) {
      let n = 0;
      klaxon = setInterval(() => {
        if (api.alerts.loud() !== "critical" || ++n > 3) { clearInterval(klaxon); klaxon = 0; return; }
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
